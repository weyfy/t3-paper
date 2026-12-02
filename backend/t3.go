package main

// T3 Code HTTP API:
// GET /api/orchestration/shell (every chat, no messages; ~3.5 MB, ~350 KB gzipped),
// GET /api/orchestration/threads/:id (one chat with messages and activities),
// POST /api/orchestration/dispatch (commands). Bearer token from `t3 auth session issue`.

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type client struct {
	base       string
	token      string
	http       *http.Client
	protocol   atomic.Int32
	negotiate  sync.Mutex
	shellBytes atomic.Int64
	shellMS    atomic.Int64
	tailMu     sync.Mutex
	tail       tailBase    // the open chat as last fetched whole (v2), for liveThread
	noBounded  atomic.Bool // this T3 has no bounded chat snapshot
}

func newClient(cfg config) *client {
	return &client{base: strings.TrimRight(cfg.URL, "/"), token: cfg.Token, http: &http.Client{Timeout: 20 * time.Second}}
}

type httpError struct {
	status int
	body   string
}

func (e *httpError) Error() string { return fmt.Sprintf("T3 answered %d: %s", e.status, e.body) }

func (c *client) do(method, path string, in, out any) error {
	return c.doProtocol(method, path, in, out, int(c.protocol.Load()))
}

func (c *client) doProtocol(method, path string, in, out any, protocol int) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("authorization", "Bearer "+c.token)
	req.Header.Set("accept", "application/json")
	if protocol == 2 && strings.HasPrefix(path, "/api/orchestration/") {
		req.Header.Set("x-t3-orchestration-protocol", "2")
	}
	if in != nil {
		req.Header.Set("content-type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 300))
		return &httpError{res.StatusCode, strings.TrimSpace(string(b))}
	}
	if out == nil {
		_, err = io.Copy(io.Discard, res.Body)
		return err
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// ---- wire types (only the fields we read) ----

type modelSelection = json.RawMessage

type project struct {
	ID                    string         `json:"id"`
	Title                 string         `json:"title"`
	DeletedAt             *string        `json:"deletedAt"`
	DefaultModelSelection modelSelection `json:"defaultModelSelection"`
	WorkspaceRoot         string         `json:"workspaceRoot"` // the project's folder on the T3 host
}

type latestTurn struct {
	TurnID      string  `json:"turnId"`
	State       string  `json:"state"`
	RequestedAt *string `json:"requestedAt"`
	StartedAt   *string `json:"startedAt"`
	CompletedAt *string `json:"completedAt"`
}

type session struct {
	Status    string  `json:"status"`
	LastError *string `json:"lastError"`
}

type threadHead struct {
	ID                  string         `json:"id"`
	Title               string         `json:"title"`
	ProjectID           string         `json:"projectId"`
	CreatedAt           string         `json:"createdAt"`
	UpdatedAt           string         `json:"updatedAt"`
	LatestUserMessageAt *string        `json:"latestUserMessageAt"`
	ArchivedAt          *string        `json:"archivedAt"`
	DeletedAt           *string        `json:"deletedAt"`
	SettledOverride     *string        `json:"settledOverride"`
	PinnedAt            *string        `json:"pinnedAt"`
	PinOrderKey         *string        `json:"pinOrderKey"`
	ActiveOrderKey      *string        `json:"activeOrderKey"`
	SettledAt           *string        `json:"settledAt"`
	UnsettledAt         *string        `json:"unsettledAt"`
	SnoozedUntil        *string        `json:"snoozedUntil"`
	HasPendingApprovals bool           `json:"hasPendingApprovals"`
	HasPendingUserInput bool           `json:"hasPendingUserInput"`
	LatestTurn          *latestTurn    `json:"latestTurn"`
	Session             *session       `json:"session"`
	ModelSelection      modelSelection `json:"modelSelection"`
	RuntimeMode         string         `json:"runtimeMode"`
	InteractionMode     string         `json:"interactionMode"`
	Branch              *string        `json:"branch"`       // the chat's git branch, if T3 set one
	WorktreePath        *string        `json:"worktreePath"` // the chat's own checkout, if it has one
	Lineage             *lineage       `json:"lineage"`      // v2: a subagent's or side chat's parent
}

// lineage: T3 shows a subagent or a side chat under its parent chat, not as a row of its own.
type lineage struct {
	RelationshipToParent string `json:"relationshipToParent"`
	SideChat             bool   `json:"sideChat"`
}

// child: a subagent or side chat, nested under its parent in T3's sidebar.
func (t *threadHead) child() bool {
	return t.Lineage != nil && (t.Lineage.RelationshipToParent == "subagent" || t.Lineage.SideChat)
}

type shell struct {
	SchemaVersion int          `json:"schemaVersion"`
	Projects      []project    `json:"projects"`
	Threads       []threadHead `json:"threads"`
}

type message struct {
	ID        string `json:"id"`
	Role      string `json:"role"`
	Text      string `json:"text"`
	Streaming bool   `json:"streaming"`
	CreatedAt string `json:"createdAt"`
	TurnID    string `json:"turnId"` // the turn (v2: run) it belongs to
}

type activity struct {
	ID        string          `json:"id"`
	Kind      string          `json:"kind"`
	Summary   string          `json:"summary"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt string          `json:"createdAt"`
	TurnID    *string         `json:"turnId"`
	Sequence  *int64          `json:"sequence"`
}

type thread struct {
	threadHead
	Messages   []message  `json:"messages"`
	Activities []activity `json:"activities"`
	pendingV2  []pending
	turns      map[string]turnSpan // v2: each run's start and end, for "Worked for …"
}

// Negotiate only on a successful, recognizable shell. V1 ignores the extra
// request header and returns its old shell shape; auth/network errors never
// downgrade the protocol. A mutex serializes the initial probe with UI actions.
func (c *client) shell() (*shell, error) {
	started := time.Now()
	defer func() { c.shellMS.Store(time.Since(started).Milliseconds()) }()
	return c.shellFrom("/api/orchestration/shell", true)
}

// recentShell: the chat list without the older settled chats and idle subagents (T3 keeps active, pinned,
// snoozed and the 25 latest settled). On a busy T3 (4,000 chats) about 12 KB on the wire instead of 470 KB; a T3 that does
// not know the options sends the whole list. Only for the open chat's at-rest check (chatcache.go).
func (c *client) recentShell() (*shell, error) {
	s, err := c.shellFrom("/api/orchestration/shell?omitOlderSettled=1&omitIdleSubagents=1", false)
	var he *httpError
	if errors.As(err, &he) && he.status == 400 { // a T3 that refuses the options
		return c.shell()
	}
	return s, err
}

func (c *client) shellFrom(path string, stats bool) (*shell, error) {
	c.negotiate.Lock()
	defer c.negotiate.Unlock()
	protocol := int(c.protocol.Load())
	probe := protocol
	if probe == 0 {
		probe = 2
	}
	var raw json.RawMessage
	if err := c.doProtocol("GET", path, nil, &raw, probe); err != nil {
		return nil, err
	}
	if stats {
		c.shellBytes.Store(int64(len(raw)))
	}
	var s shell
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	if s.Threads == nil || s.Projects == nil {
		return nil, fmt.Errorf("unrecognized T3 shell")
	}
	version := s.SchemaVersion
	if version == 0 {
		version = 1
	}
	if version != 1 && version != 2 {
		return nil, fmt.Errorf("unsupported T3 protocol %d", version)
	}
	if protocol != 0 && protocol != version {
		return nil, fmt.Errorf("T3 protocol changed; reopen the app")
	}
	if version == 2 {
		var v struct {
			Threads []v2Head `json:"threads"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		for i := range v.Threads {
			s.Threads[i] = v.Threads[i].normalize()
		}
	}
	c.protocol.Store(int32(version))
	return &s, nil
}

func (c *client) ensureProtocol() error {
	if c.protocol.Load() != 0 {
		return nil
	}
	// shell locks and chooses the version; concurrent callers may perform one
	// extra read but can never send a command before negotiation succeeds.
	_, err := c.shell()
	return err
}

func (c *client) thread(id string) (*thread, error) {
	if err := c.ensureProtocol(); err != nil {
		return nil, err
	}
	var w struct {
		Thread     *thread       `json:"thread"`
		Projection *v2Projection `json:"projection"`
	}
	if err := c.do("GET", "/api/orchestration/threads/"+url.PathEscape(id), nil, &w); err != nil {
		return nil, err
	}
	if c.protocol.Load() == 2 && w.Projection != nil {
		c.tailMu.Lock()
		c.tail = tailBase{id: id, p: w.Projection, at: time.Now()}
		c.tailMu.Unlock()
		return w.Projection.normalize(), nil
	}
	if w.Thread == nil {
		return nil, fmt.Errorf("chat not found")
	}
	return w.Thread, nil
}

// tailWhole: how old the whole copy under liveThread may get. Work items older than the bounded window rarely
// change (a long command still running, a late tool result); the next whole fetch picks that up.
const tailWhole = 5 * time.Minute

type tailBase struct {
	id string
	p  *v2Projection
	at time.Time // when it was last fetched whole
}

// liveThread: the running chat for the chat page's 3-second tick (battery, 2026-11-18). T3's bounded snapshot,
// which T3's web app loads, holds the chat's newest work items only: about a third of the whole chat
// (a long chat: 390 KB instead of 1.25 MB, every 3 seconds). It is merged into the whole chat fetched before, so the
// screen gets the same chat as from a whole fetch. Fetched whole when there is no such copy, it is older than
// tailWhole, or the T3 has no bounded snapshot.
func (c *client) liveThread(id string) (*thread, error) {
	c.tailMu.Lock()
	base := c.tail
	c.tailMu.Unlock()
	if c.protocol.Load() != 2 || c.noBounded.Load() || base.id != id || base.p == nil || time.Since(base.at) > tailWhole {
		return c.thread(id)
	}
	// compactTurnItems: the work items that are also visible come once, not twice (a third less); T3's web app
	// asks the same and rebuilds them as below.
	var w struct {
		Projection       *v2Projection `json:"projection"`
		HasMoreHistory   bool          `json:"hasMoreHistory"`
		OmitLocalVisible bool          `json:"turnItemsOmitLocalVisible"`
	}
	err := c.do("GET", "/api/orchestration/threads/"+url.PathEscape(id)+"/bounded?compactTurnItems=1", nil, &w)
	var he *httpError
	if errors.As(err, &he) && (he.status == 404 || he.status == 400) {
		c.noBounded.Store(true)
		return c.thread(id)
	}
	if err != nil {
		return nil, err
	}
	if w.Projection == nil {
		return c.thread(id)
	}
	if w.OmitLocalVisible {
		w.Projection.restoreLocalItems()
	}
	p := w.Projection
	if w.HasMoreHistory {
		var ok bool
		if p, ok = mergeTail(base.p, p); !ok {
			return c.thread(id)
		}
	}
	c.tailMu.Lock()
	if c.tail.id == id && c.tail.at.Equal(base.at) {
		c.tail.p = p
	}
	c.tailMu.Unlock()
	return p.normalize(), nil
}

func uuid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func (c *client) dispatch(cmd map[string]any) error {
	if err := c.ensureProtocol(); err != nil {
		return err
	}
	if c.protocol.Load() == 2 {
		cmd = v2Command(cmd)
		cmd["commandId"] = uuid()
		return c.rpc("orchestration.dispatchCommand", cmd, nil)
	}
	cmd["commandId"] = uuid()
	cmd["createdAt"] = now()
	return c.do("POST", "/api/orchestration/dispatch", cmd, nil)
}

func (c *client) startTurn(t *threadHead, text string) error {
	if err := c.ensureProtocol(); err != nil {
		return err
	}
	if c.protocol.Load() == 2 {
		mode := map[string]any{"type": "start_immediately"}
		if t.LatestTurn != nil && activeTurn[t.LatestTurn.State] && t.LatestTurn.State != "queued" {
			mode = map[string]any{"type": "steer_active", "targetRunId": t.LatestTurn.TurnID}
		}
		return c.dispatch(map[string]any{"type": "message.dispatch", "threadId": t.ID, "messageId": uuid(), "text": text, "attachments": []any{}, "createdBy": "user", "creationSource": "mobile", "dispatchMode": mode})
	}

	return c.dispatch(map[string]any{
		"type": "thread.turn.start", "threadId": t.ID,
		"runtimeMode": or(t.RuntimeMode, "full-access"), "interactionMode": or(t.InteractionMode, "default"),
		"message": map[string]any{"messageId": uuid(), "role": "user", "text": text, "attachments": []any{}},
	})
}

func (c *client) interrupt(threadID, turnID string) error {
	cmd := map[string]any{"type": "thread.turn.interrupt", "threadId": threadID}
	if turnID != "" {
		cmd["turnId"] = turnID
	}
	return c.dispatch(cmd)
}

func (c *client) respondApproval(threadID, requestID, decision string) error {
	return c.dispatch(map[string]any{"type": "thread.approval.respond", "threadId": threadID, "requestId": requestID, "decision": decision})
}

func (c *client) respondUserInput(threadID, requestID string, answers map[string]any) error {
	return c.dispatch(map[string]any{"type": "thread.user-input.respond", "threadId": threadID, "requestId": requestID, "answers": answers})
}

// createThread makes an empty chat in a project; the first message follows as a normal turn.
func (c *client) createThread(projectID string, model modelSelection, runtimeMode, interactionMode, title string) (string, error) {
	id := uuid()
	return id, c.dispatch(map[string]any{
		"type": "thread.create", "threadId": id, "projectId": projectID, "title": title,
		"modelSelection": model, "runtimeMode": runtimeMode, "interactionMode": interactionMode,
		"branch": nil, "worktreePath": nil,
	})
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
