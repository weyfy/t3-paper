package main

// What the screen shows, built from T3's data. Pure functions, unit-tested.

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

var activeTurn = map[string]bool{"pending": true, "queued": true, "starting": true, "running": true}

type chatItem struct {
	Provider string `json:"provider"`
	Branch   string `json:"branch"`
	Group    string `json:"group"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Project  string `json:"project"`
	When     string `json:"when"`
	State    string `json:"state"`   // needs-you | running | error | idle
	Working  string `json:"working"` // running: for how long ("4m"), as T3's sidebar shows it
	Need     string `json:"need"`    // needs-you: "Approval" or "Input"
	Pinned   bool   `json:"pinned"`
	Section  string `json:"section"` // pinned | active | snoozed | settled
}

func chatState(t *threadHead) string {
	switch {
	case t.HasPendingApprovals || t.HasPendingUserInput:
		return "needs-you"
	case t.LatestTurn != nil && activeTurn[t.LatestTurn.State], t.Session != nil && (t.Session.Status == "running" || t.Session.Status == "starting"):
		return "running"
	case t.LatestTurn != nil && t.LatestTurn.State == "error", t.Session != nil && t.Session.Status == "error":
		return "error"
	}
	if t.LatestTurn != nil && t.LatestTurn.State == "completed" && (t.SettledOverride == nil || *t.SettledOverride != "settled") {
		return "done"
	}
	return "idle"
}

func liveProjects(s *shell) map[string]*project {
	m := map[string]*project{}
	for i := range s.Projects {
		if s.Projects[i].DeletedAt == nil {
			m[s.Projects[i].ID] = &s.Projects[i]
		}
	}
	return m
}

func ms(iso *string) (int64, bool) {
	if iso == nil {
		return 0, false
	}
	t, err := time.Parse(time.RFC3339Nano, *iso)
	if err != nil {
		return 0, false
	}
	return t.UnixMilli(), true
}

// activityTime: the time T3's sidebar shows (threadSort's last-activity): when it was settled,
// else the newest of the last user message and the last turn's request, start and end.
func activityTime(t *threadHead) string {
	if _, ok := ms(t.SettledAt); ok {
		return *t.SettledAt
	}
	cands := []*string{t.LatestUserMessageAt}
	if t.LatestTurn != nil {
		cands = append(cands, t.LatestTurn.RequestedAt, t.LatestTurn.StartedAt, t.LatestTurn.CompletedAt)
	}
	best, bestMs := "", int64(0)
	for _, c := range cands {
		if v, ok := ms(c); ok && (best == "" || v > bestMs) {
			best, bestMs = *c, v
		}
	}
	if best == "" {
		return t.UpdatedAt
	}
	return best
}

func snoozed(t *threadHead, at time.Time) bool {
	v, ok := ms(t.SnoozedUntil)
	return ok && v > at.UnixMilli()
}

// sortPinned: T3's pinned section. Dragged chats by their key, then the others newest-created first.
func sortPinned(ts []*threadHead) {
	sort.SliceStable(ts, func(i, j int) bool {
		a, b := ts[i], ts[j]
		if (a.PinOrderKey == nil) != (b.PinOrderKey == nil) {
			return a.PinOrderKey != nil
		}
		if a.PinOrderKey != nil && *a.PinOrderKey != *b.PinOrderKey {
			return *a.PinOrderKey < *b.PinOrderKey
		}
		if a.PinOrderKey == nil {
			ca, _ := ms(&a.CreatedAt)
			cb, _ := ms(&b.CreatedAt)
			if ca != cb {
				return ca > cb
			}
		}
		return a.ID < b.ID
	})
}

// sortActive: T3's active section. Chats never dragged first, newest created or unsettled first;
// then the dragged ones by their key.
func sortActive(ts []*threadHead) {
	fresh := func(t *threadHead) int64 {
		c, _ := ms(&t.CreatedAt)
		if u, ok := ms(t.UnsettledAt); ok && u > c {
			return u
		}
		return c
	}
	sort.SliceStable(ts, func(i, j int) bool {
		a, b := ts[i], ts[j]
		if (a.ActiveOrderKey == nil) != (b.ActiveOrderKey == nil) {
			return a.ActiveOrderKey == nil
		}
		if a.ActiveOrderKey != nil {
			if *a.ActiveOrderKey != *b.ActiveOrderKey {
				return *a.ActiveOrderKey < *b.ActiveOrderKey
			}
		} else if fa, fb := fresh(a), fresh(b); fa != fb {
			return fa > fb
		}
		return a.ID < b.ID
	})
}

// sections sorts the live chats into T3's sidebar sections; done holds the settled ones.
func sections(s *shell, projects map[string]*project, at time.Time) (pinned, active, sleeping, done []*threadHead) {
	for i := range s.Threads {
		t := &s.Threads[i]
		if t.DeletedAt != nil || t.ArchivedAt != nil || projects[t.ProjectID] == nil {
			continue
		}
		// T3 nests subagents and side chats under their parent; one that waits for an answer keeps a row here.
		if t.child() && chatState(t) != "needs-you" {
			continue
		}
		switch sectionOf(t, at) {
		case "snoozed":
			sleeping = append(sleeping, t)
		case "settled":
			done = append(done, t)
		case "pinned":
			pinned = append(pinned, t)
		default:
			active = append(active, t)
		}
	}
	return
}

// sectionOf: the sidebar section a chat is in; a snoozed chat stays snoozed even when settled or pinned.
func sectionOf(t *threadHead, at time.Time) string {
	switch {
	case snoozed(t, at):
		return "snoozed"
	case t.SettledOverride != nil && *t.SettledOverride == "settled":
		return "settled"
	case t.PinnedAt != nil:
		return "pinned"
	}
	return "active"
}

// openOrder: the open chats in T3's sidebar order: pinned, active, snoozed (soonest awake first).
func openOrder(s *shell, at time.Time) []*threadHead {
	pinned, active, sleeping, _ := sections(s, liveProjects(s), at)
	sortPinned(pinned)
	sortActive(active)
	sort.SliceStable(sleeping, func(i, j int) bool {
		a, _ := ms(sleeping[i].SnoozedUntil)
		b, _ := ms(sleeping[j].SnoozedUntil)
		return a < b
	})
	return append(append(pinned, active...), sleeping...)
}

// settledCount: how many chats the Settled tab holds, all of them, not only the ones shown.
func settledCount(s *shell, at time.Time) int {
	_, _, _, done := sections(s, liveProjects(s), at)
	return len(done)
}

// chatList: the open chats in T3's sidebar order (pinned, active, snoozed), or with settled=true
// the settled ones, last activity first. Running or waiting does not move a chat, as in T3.
func chatList(s *shell, settled bool, limit int, at time.Time) []chatItem {
	projects := liveProjects(s)
	var heads []*threadHead
	if settled {
		_, _, _, heads = sections(s, projects, at)
		sort.SliceStable(heads, func(i, j int) bool {
			a, _ := ms(ptr(activityTime(heads[i])))
			b, _ := ms(ptr(activityTime(heads[j])))
			if a != b {
				return a > b
			}
			return heads[i].ID < heads[j].ID
		})
	} else {
		heads = openOrder(s, at)
	}
	if limit > 0 && len(heads) > limit {
		heads = heads[:limit]
	}
	out := make([]chatItem, 0, len(heads))
	for _, t := range heads {
		it := chatItem{ID: t.ID, Title: or(strings.TrimSpace(t.Title), "Untitled chat"), Project: projects[t.ProjectID].Title,
			When: ago(activityTime(t), at), State: chatState(t), Pinned: t.PinnedAt != nil, Section: sectionOf(t, at)}
		it.Provider = providerOf(t.ModelSelection)
		if t.Branch != nil {
			it.Branch = *t.Branch
		}
		// Day headers only where the list runs by last activity (Settled). The open list keeps
		// T3's own order, so a day header there could read Today, Earlier, Today.
		switch {
		case !settled:
			it.Group = map[string]string{"pinned": "Pinned", "snoozed": "Snoozed"}[it.Section]
			if it.Group == "" {
				it.Group = "Active"
			}
		case it.Pinned:
			it.Group = "Pinned"
		default:
			it.Group = "Earlier"
			if dt, err := time.Parse(time.RFC3339Nano, activityTime(t)); err == nil && dt.In(at.Location()).Format("2006-01-02") == at.Format("2006-01-02") {
				it.Group = "Today"
			}
		}
		switch {
		case it.State == "running" && t.LatestTurn != nil:
			if d, ok := spanOf(or2(t.LatestTurn.StartedAt, t.LatestTurn.RequestedAt), nil, at); ok {
				it.Working = workDuration(d)
			}
		case it.State == "needs-you" && t.HasPendingApprovals:
			it.Need = "Approval"
		case it.State == "needs-you":
			it.Need = "Input"
		}
		out = append(out, it)
	}
	return out
}

func ptr(s string) *string { return &s }

func ago(iso string, at time.Time) string {
	t, err := time.Parse(time.RFC3339Nano, iso)
	if err != nil {
		return ""
	}
	// From the start of the minute, so every label on the screen turns over at once, once a minute: counted from
	// the second, each label turned at its own second, and a running chat with ten of them redrew about every
	// 3 seconds (battery, 2026-11-18).
	d := at.Truncate(time.Minute).Sub(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	case d < 14*24*time.Hour:
		return fmt.Sprintf("%d d", int(d.Hours()/24))
	}
	return t.Local().Format("2 Jan")
}

type projectItem struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// The project's own model, preselected on the tablet (models.go).
	Instance string `json:"instance"`
	Slug     string `json:"slug"`
	Effort   string `json:"effort"`
}

// projectList: live projects that can start a chat (they have a model), most recently used first.
func projectList(s *shell) []projectItem {
	last := map[string]string{}
	for i := range s.Threads {
		t := &s.Threads[i]
		if a := activityTime(t); a > last[t.ProjectID] {
			last[t.ProjectID] = a
		}
	}
	var out []projectItem
	for _, p := range s.Projects {
		model := newChatModel(s, p.ID)
		if p.DeletedAt != nil || model == nil {
			continue
		}
		instance, slug, effort := choiceOf(model)
		out = append(out, projectItem{p.ID, p.Title, instance, slug, effort})
	}
	sort.SliceStable(out, func(i, j int) bool { return last[out[i].ID] > last[out[j].ID] })
	return out
}

// newChatModel: the project's default model, else the model of its newest chat.
func newChatModel(s *shell, projectID string) modelSelection {
	for _, p := range s.Projects {
		if p.ID == projectID && len(p.DefaultModelSelection) > 0 && string(p.DefaultModelSelection) != "null" {
			return p.DefaultModelSelection
		}
	}
	var best *threadHead
	for i := range s.Threads {
		t := &s.Threads[i]
		if t.ProjectID == projectID && len(t.ModelSelection) > 0 && string(t.ModelSelection) != "null" && (best == nil || t.UpdatedAt > best.UpdatedAt) {
			best = t
		}
	}
	if best == nil {
		return nil
	}
	return best.ModelSelection
}

// ---- one chat ----

type msgItem struct {
	ID        string `json:"id"`
	Role      string `json:"role"` // user | assistant | work (timeline.go)
	HTML      string `json:"html"`
	Streaming bool   `json:"streaming"`
	When      string `json:"when"`
	Head      string `json:"head"`    // work: "Worked for 2m 13s"
	Summary   string `json:"summary"` // work: "12 commands  ·  3 edits"
	Lines     string `json:"lines"`   // work: one entry per line
}

type option struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Value       string `json:"value"`
}

type question struct {
	ID          string   `json:"id"`
	Header      string   `json:"header"`
	Question    string   `json:"question"`
	Options     []option `json:"options"`
	MultiSelect bool     `json:"multiSelect"`
	AllowCustom bool     `json:"allowCustom"`
}

type pending struct {
	Kind        string     `json:"kind"` // approval | question
	RequestID   string     `json:"requestId"`
	Title       string     `json:"title"`
	Detail      string     `json:"detail"`
	Options     []option   `json:"options,omitempty"` // approval decisions: Value = decision
	Questions   []question `json:"questions,omitempty"`
	Dismissible bool       `json:"dismissible,omitempty"`
	LastFailure string     `json:"lastFailure,omitempty"`
}

type chatView struct {
	Provider string    `json:"provider"`
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Project  string    `json:"project"`
	State    string    `json:"state"`
	Activity string    `json:"activity"`
	Error    string    `json:"error"`
	TurnID   string    `json:"turnId"`
	Messages []msgItem `json:"messages"`
	Earlier  int       `json:"earlier"`
	Pending  []pending `json:"pending"`
	Pinned   bool      `json:"pinned"`
	Section  string    `json:"section"` // pinned | active | snoozed | settled; from the chat list
	Model    string    `json:"model"`   // e.g. "Claude Opus 5.5 · High"
	Working  string    `json:"working"` // how long the running turn has worked: "12s", "4m"
	Branch   string    `json:"branch"`
	// The composer's modes, as in T3's web UI: default (Build) | plan; approval-required | auto-accept-edits |
	// auto | full-access.
	InteractionMode string `json:"interactionMode"`
	RuntimeMode     string `json:"runtimeMode"`
}

const userMsgMax = 1500

func buildChat(t *thread, projectTitle string, limit int, at time.Time) chatView {
	pend := pendingRequests(t.Activities)
	if t.pendingV2 != nil {
		pend = t.pendingV2
	}
	v := chatView{ID: t.ID, Title: or(strings.TrimSpace(t.Title), "Untitled chat"), Project: projectTitle, Pending: pend}
	// The pending flags lag behind; the activities are the truth.
	h := t.threadHead
	if t.pendingV2 == nil {
		h.HasPendingApprovals, h.HasPendingUserInput = len(pend) > 0, false
	}
	v.State = chatState(&h)
	v.Provider = providerOf(t.ModelSelection)
	if t.LatestTurn != nil {
		v.TurnID = t.LatestTurn.TurnID
	}
	if t.Session != nil && t.Session.LastError != nil && v.State == "error" {
		v.Error = clip(*t.Session.LastError, 300)
	}
	if v.State == "running" {
		v.Activity = lastActivity(t)
	}
	var msgs []message
	for _, m := range t.Messages {
		if (m.Role == "user" || m.Role == "assistant") && (strings.TrimSpace(m.Text) != "" || m.Streaming) {
			msgs = append(msgs, m)
		}
	}
	if limit > 0 && len(msgs) > limit {
		v.Earlier = len(msgs) - limit
		msgs = msgs[len(msgs)-limit:]
	}
	v.Messages = make([]msgItem, 0, len(msgs))
	turns := make([]string, 0, len(msgs))
	for _, m := range msgs {
		turns = append(turns, m.TurnID)
		var html string
		if m.Role == "user" {
			html = plainHTML(m.Text, userMsgMax)
		} else {
			html = markdownHTML(m.Text)
		}
		v.Messages = append(v.Messages, msgItem{ID: m.ID, Role: m.Role, HTML: html, Streaming: m.Streaming, When: ago(m.CreatedAt, at)})
	}
	v.Messages = withWork(v.Messages, turns, t, at)
	v.InteractionMode, v.RuntimeMode = or(t.InteractionMode, "default"), or(t.RuntimeMode, "full-access")
	if t.Branch != nil {
		v.Branch = *t.Branch
	}
	if v.State == "running" && t.LatestTurn != nil {
		if d, ok := spanOf(or2(t.LatestTurn.StartedAt, t.LatestTurn.RequestedAt), nil, at); ok {
			v.Working = workDuration(d)
		}
	}
	return v
}

// lastActivity: the newest work-log line of the running turn ("Ran: ls -la").
func lastActivity(t *thread) string {
	for i := len(t.Activities) - 1; i >= 0; i-- {
		a := t.Activities[i]
		if t.LatestTurn != nil && (a.TurnID == nil || *a.TurnID != t.LatestTurn.TurnID) {
			continue
		}
		if a.Kind == "tool.started" || a.Kind == "tool.completed" || a.Kind == "tool.updated" {
			var p struct {
				Title  string `json:"title"`
				Detail string `json:"detail"`
			}
			_ = json.Unmarshal(a.Payload, &p)
			// detail reads "Bash: ls -la"; a started tool may still say "Bash: {}".
			if d := strings.TrimSpace(firstLine(p.Detail)); d != "" && !strings.HasSuffix(d, "{}") {
				return clip(d, 140)
			}
			return clip(strings.TrimSpace(or(p.Title, a.Summary)), 140)
		}
	}
	return ""
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// ---- pending approvals and questions ----
// A port of the bridge's derivePendingRequests (requests.js), which mirrors T3's own
// packages/client-runtime/src/pendingRequests.ts, so the tablet shows what T3 shows as open.

var approvalDecisions = map[string]bool{"accept": true, "acceptForSession": true, "acceptAlways": true, "decline": true, "cancel": true}

var defaultApprovalOptions = []option{
	{Label: "Approve", Value: "accept"},
	{Label: "Always allow this session", Value: "acceptForSession"},
	{Label: "Decline", Value: "decline"},
	{Label: "Cancel", Value: "cancel"},
}

var staleFailures = map[string][]string{
	"provider.approval.respond.failed": {"stale pending approval request", "unknown pending approval request",
		"unknown pending permission request", "unknown pending codex approval request"},
	"provider.user-input.respond.failed": {"stale pending user-input request", "unknown pending user-input request",
		"unknown pending user input request", "unknown pending codex user input request"},
}

var requestTitles = map[string]string{"command": "Run a command?", "file-read": "Read a file?", "file-change": "Change files?",
	"mcp-elicitation": "A tool asks for permission", "permission": "Allow this action?"}

func requestKind(kind, typ string) string {
	if requestTitles[kind] != "" {
		return kind
	}
	switch typ {
	case "file_read_approval":
		return "file-read"
	case "file_change_approval", "apply_patch_approval":
		return "file-change"
	case "mcp_elicitation_approval":
		return "mcp-elicitation"
	}
	return "command"
}

type rawPayload struct {
	RequestID    string            `json:"requestId"`
	RequestType  string            `json:"requestType"`
	RequestKind  string            `json:"requestKind"`
	Detail       string            `json:"detail"`
	AppName      string            `json:"appName"`
	Decision     string            `json:"decision"`
	ResponseMode string            `json:"responseMode"`
	Options      []json.RawMessage `json:"options"`
	Questions    []json.RawMessage `json:"questions"`
}

func pendingRequests(acts []activity) []pending {
	sorted := append([]activity(nil), acts...)
	bySeq := true
	for _, a := range sorted {
		if a.Sequence == nil {
			bySeq = false
			break
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		if bySeq {
			return *sorted[i].Sequence < *sorted[j].Sequence
		}
		return sorted[i].CreatedAt < sorted[j].CreatedAt
	})
	open := map[string]*pending{}
	var order []string
	closed := map[string]bool{}
	for _, a := range sorted {
		var p rawPayload
		if json.Unmarshal(a.Payload, &p) != nil || p.RequestID == "" || p.RequestID != strings.TrimSpace(p.RequestID) {
			continue
		}
		key := "approval:" + p.RequestID
		if strings.HasPrefix(a.Kind, "user-input") || a.Kind == "provider.user-input.respond.failed" {
			key = "question:" + p.RequestID
		}
		switch a.Kind {
		case "approval.requested":
			if closed[key] || p.RequestType == "tool_user_input" || p.RequestType == "auth_tokens_refresh" {
				continue
			}
			var opts []option
			for _, raw := range p.Options {
				var o struct {
					Decision string `json:"decision"`
					Label    string `json:"label"`
				}
				if json.Unmarshal(raw, &o) == nil && approvalDecisions[o.Decision] && strings.TrimSpace(o.Label) != "" {
					opts = append(opts, option{Label: o.Label, Value: o.Decision})
				}
			}
			if len(opts) == 0 {
				opts = defaultApprovalOptions
			}
			kind := requestKind(p.RequestKind, p.RequestType)
			title := requestTitles[kind]
			if p.AppName != "" {
				title += " (" + p.AppName + ")"
			}
			if open[key] == nil {
				order = append(order, key)
			}
			open[key] = &pending{Kind: "approval", RequestID: p.RequestID, Title: title, Detail: clip(p.Detail, 1200), Options: opts}
		case "user-input.requested":
			if closed[key] {
				continue
			}
			qs := parseQuestions(p.Questions)
			if len(qs) == 0 {
				continue
			}
			if open[key] == nil {
				order = append(order, key)
			}
			open[key] = &pending{Kind: "question", RequestID: p.RequestID, Title: "Question", Questions: qs, Dismissible: p.ResponseMode == "message"}
		case "approval.resolved", "user-input.resolved":
			closed[key] = true
			delete(open, key)
		case "provider.approval.respond.failed", "provider.user-input.respond.failed":
			if isStale(a.Kind, p.Detail) {
				closed[key] = true
				delete(open, key)
			} else if o := open[key]; o != nil {
				o.LastFailure = clip(or(p.Detail, "Reply failed"), 200)
			}
		}
	}
	out := []pending{}
	for _, k := range order {
		if p := open[k]; p != nil {
			out = append(out, *p)
		}
	}
	return out
}

func isStale(kind, detail string) bool {
	d := strings.ToLower(detail)
	for _, f := range staleFailures[kind] {
		if strings.Contains(d, f) {
			return true
		}
	}
	return false
}

func parseQuestions(raw []json.RawMessage) []question {
	var out []question
	for _, r := range raw {
		var q struct {
			ID          *string `json:"id"`
			Header      *string `json:"header"`
			Question    *string `json:"question"`
			MultiSelect bool    `json:"multiSelect"`
			AllowCustom *bool   `json:"allowCustomAnswer"`
			Options     []struct {
				Label       *string `json:"label"`
				Description *string `json:"description"`
				Value       *string `json:"value"`
			} `json:"options"`
		}
		if json.Unmarshal(r, &q) != nil || q.ID == nil || q.Header == nil || q.Question == nil || q.Options == nil {
			continue
		}
		var opts []option
		for _, o := range q.Options {
			if o.Label == nil || o.Description == nil {
				continue
			}
			v := *o.Label
			if o.Value != nil {
				v = *o.Value
			}
			opts = append(opts, option{Label: *o.Label, Description: *o.Description, Value: v})
		}
		// T3 allows a custom answer unless the provider says no.
		allow := q.AllowCustom == nil || *q.AllowCustom
		if len(opts) == 0 && !allow {
			continue
		}
		out = append(out, question{ID: *q.ID, Header: *q.Header, Question: *q.Question, Options: opts, MultiSelect: q.MultiSelect, AllowCustom: allow})
	}
	return out
}

// Provider identity uses model metadata, never a chat title.
func providerOf(sel modelSelection) string {
	instance, model, _ := choiceOf(sel)
	s := strings.ToLower(instance + " " + model)
	if strings.Contains(s, "claude") {
		return "claude"
	}
	if strings.Contains(s, "codex") || strings.HasPrefix(strings.ToLower(model), "gpt-") {
		return "codex"
	}
	return "other"
}
