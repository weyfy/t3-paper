package main

// V2 adapter. Wire shapes come from T3 0.1.2's OrchestrationV2 schemas
// (client/assets/utils-BBD4QrsS.js and the bundled server). Keep the screen's
// small v1-shaped model stable; do not teach QML about server protocols.
import (
	"encoding/json"
	"sort"
	"strings"
)

type v2Head struct {
	threadHead
	Status                string  `json:"status"`
	ActivityRunStatus     string  `json:"activityRunStatus"`
	LatestRunID           string  `json:"latestRunId"`
	ActiveRunID           string  `json:"activeRunId"`
	LatestRunRequestedAt  *string `json:"latestRunRequestedAt"`
	LatestRunStartedAt    *string `json:"latestRunStartedAt"`
	LatestRunCompletedAt  *string `json:"latestRunCompletedAt"`
	LastError             *string `json:"lastError"`
	PendingRuntimeRequest *struct {
		Kind     string `json:"kind"`
		Blocking *bool  `json:"blocking"`
	} `json:"pendingRuntimeRequest"`
}

func v2State(status string) string {
	switch status {
	case "preparing", "waiting":
		return "running"
	case "failed":
		return "error"
	}
	return status
}

func (v v2Head) normalize() threadHead {
	h := v.threadHead
	h.LatestTurn = nil
	if v.LatestRunID != "" {
		h.LatestTurn = &latestTurn{TurnID: v.LatestRunID, State: v2State(v.Status), RequestedAt: v.LatestRunRequestedAt, StartedAt: v.LatestRunStartedAt, CompletedAt: v.LatestRunCompletedAt}
	}
	status := v2State(or(v.ActivityRunStatus, v.Status))
	h.Session = &session{Status: status, LastError: v.LastError}
	if v.ActiveRunID != "" && h.LatestTurn != nil && activeTurn[status] {
		h.LatestTurn.TurnID = v.ActiveRunID
	}
	if r := v.PendingRuntimeRequest; r != nil {
		h.HasPendingApprovals = r.Kind != "user_input" && r.Kind != "auth_refresh"
		h.HasPendingUserInput = r.Kind == "user_input" && (r.Blocking == nil || *r.Blocking || !activeTurn[status])
	}
	return h
}

type v2Run struct {
	ID          string  `json:"id"`
	Ordinal     int     `json:"ordinal"`
	Status      string  `json:"status"`
	QueueHeld   bool    `json:"queueHeld"`
	RequestedAt *string `json:"requestedAt"`
	StartedAt   *string `json:"startedAt"`
	CompletedAt *string `json:"completedAt"`
}

type v2Request struct {
	ID                 string `json:"id"`
	Kind               string `json:"kind"`
	Status             string `json:"status"`
	ResponseCapability struct {
		Type string `json:"type"`
	} `json:"responseCapability"`
}

type v2Item struct {
	ID           string            `json:"id"`
	Type         string            `json:"type"`
	RunID        *string           `json:"runId"`
	Ordinal      int64             `json:"ordinal"`
	Status       string            `json:"status"`
	Title        string            `json:"title"`
	StartedAt    string            `json:"startedAt"`
	UpdatedAt    string            `json:"updatedAt"`
	MessageID    string            `json:"messageId"`
	Text         string            `json:"text"`
	Streaming    bool              `json:"streaming"`
	Input        json.RawMessage   `json:"input"`
	ToolName     string            `json:"toolName"`
	FileName     string            `json:"fileName"`
	RequestID    string            `json:"requestId"`
	RequestKind  string            `json:"requestKind"`
	Prompt       string            `json:"prompt"`
	Reason       string            `json:"reason"`
	AppName      string            `json:"appName"`
	Options      []json.RawMessage `json:"options"`
	Questions    []json.RawMessage `json:"questions"`
	ResponseMode string            `json:"responseMode"`
	CompletedAt  string            `json:"completedAt"`
	Files        json.RawMessage   `json:"files"` // checkpoint: [{path, kind, additions, deletions}]
	Failure      *struct {
		Message string `json:"message"`
	} `json:"failure"`
}

type v2VisibleItem struct {
	Position       int    `json:"position"`
	Item           v2Item `json:"item"`
	Visibility     string `json:"visibility"`     // local: the chat's own item; else inherited from a fork's source
	SourceThreadID string `json:"sourceThreadId"` // the chat the item comes from
}

// restoreLocalItems: T3's compact snapshot (compactTurnItems) leaves the chat's own visible items out of
// turnItems; put them back, as T3's web app does (client: the bounded snapshot loader).
func (p *v2Projection) restoreLocalItems() {
	var own []v2Item
	for _, v := range p.VisibleTurnItems {
		if v.Visibility == "local" || v.SourceThreadID == p.Thread.ID {
			own = append(own, v.Item)
		}
	}
	p.TurnItems = append(own, p.TurnItems...)
}

type v2Projection struct {
	Thread           threadHead      `json:"thread"`
	Runs             []v2Run         `json:"runs"`
	Messages         []message       `json:"messages"`
	RuntimeRequests  []v2Request     `json:"runtimeRequests"`
	TurnItems        []v2Item        `json:"turnItems"`
	VisibleTurnItems []v2VisibleItem `json:"visibleTurnItems"`
}

// mergeTail: the whole chat old brought up to date with tail, T3's bounded snapshot (everything but the work items
// before its window, which it leaves out). Items before the window come from old; from the window on, tail is
// the truth, so an item changed or gone there is changed or gone here too. Work items join by their ordinal; the
// visible list joins at tail's first item, found by id (tail numbers its positions from its window). false: old
// does not reach the window, fetch the chat whole.
func mergeTail(old, tail *v2Projection) (*v2Projection, bool) {
	m := *tail
	// The runs and requests of the window only: older ones from old, by id (a run's span gives "Worked for").
	m.Runs = mergeByID(old.Runs, tail.Runs, func(r v2Run) string { return r.ID })
	m.RuntimeRequests = mergeByID(old.RuntimeRequests, tail.RuntimeRequests, func(r v2Request) string { return r.ID })
	if len(tail.TurnItems) > 0 {
		cut := tail.TurnItems[0].Ordinal
		for _, it := range tail.TurnItems {
			cut = min(cut, it.Ordinal)
		}
		var items []v2Item
		for _, it := range old.TurnItems {
			if it.Ordinal < cut {
				items = append(items, it)
			}
		}
		m.TurnItems = append(items, tail.TurnItems...)
	}
	if len(tail.VisibleTurnItems) > 0 {
		vis := append([]v2VisibleItem(nil), tail.VisibleTurnItems...)
		sort.SliceStable(vis, func(i, j int) bool { return vis[i].Position < vis[j].Position })
		prev := append([]v2VisibleItem(nil), old.VisibleTurnItems...)
		sort.SliceStable(prev, func(i, j int) bool { return prev[i].Position < prev[j].Position })
		at := -1
		for i := range prev {
			if prev[i].Item.ID == vis[0].Item.ID {
				at = i
				break
			}
		}
		if at < 0 {
			return nil, false
		}
		out := prev[:at:at]
		for i, it := range vis {
			it.Position = at + i
			out = append(out, it)
		}
		for i := range out[:at] {
			out[i].Position = i
		}
		m.VisibleTurnItems = out
	}
	return &m, true
}

// mergeByID: old's entries that tail lacks, then tail's.
func mergeByID[T any](old, tail []T, id func(T) string) []T {
	in := map[string]bool{}
	for _, x := range tail {
		in[id(x)] = true
	}
	var out []T
	for _, x := range old {
		if !in[id(x)] {
			out = append(out, x)
		}
	}
	return append(out, tail...)
}

func (p *v2Projection) normalize() *thread {
	t := &thread{threadHead: p.Thread, pendingV2: []pending{}, turns: map[string]turnSpan{}}
	var latest, running *v2Run
	for i := range p.Runs {
		r := &p.Runs[i]
		t.turns[r.ID] = turnSpan{StartedAt: or2(r.StartedAt, r.RequestedAt), CompletedAt: r.CompletedAt}
		if r.Status == "queued" && r.QueueHeld {
			continue
		}
		if latest == nil || r.Ordinal > latest.Ordinal {
			latest = r
		}
		if r.Status != "queued" && activeTurn[v2State(r.Status)] && (running == nil || r.Ordinal > running.Ordinal) {
			running = r
		}
	}
	chosen := latest
	if running != nil {
		chosen = running
	}
	if chosen != nil {
		t.LatestTurn = &latestTurn{TurnID: chosen.ID, State: v2State(chosen.Status), RequestedAt: chosen.RequestedAt, StartedAt: chosen.StartedAt, CompletedAt: chosen.CompletedAt}
		t.Session = &session{Status: v2State(chosen.Status)}
	}
	items := append([]v2Item(nil), p.TurnItems...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Ordinal < items[j].Ordinal })
	// The visible projection includes inherited history and excludes rolled-back
	// messages. An explicitly empty visible list must not reveal hidden messages.
	visible := append([]v2VisibleItem(nil), p.VisibleTurnItems...)
	sort.SliceStable(visible, func(i, j int) bool { return visible[i].Position < visible[j].Position })
	if p.VisibleTurnItems == nil {
		t.Messages = p.Messages
	} else {
		for _, v := range visible {
			it := v.Item
			role := ""
			if it.Type == "user_message" {
				role = "user"
			}
			if it.Type == "assistant_message" {
				role = "assistant"
			}
			if role != "" {
				run := ""
				if it.RunID != nil {
					run = *it.RunID
				}
				t.Messages = append(t.Messages, message{ID: or(it.MessageID, it.ID), Role: role, Text: it.Text, Streaming: it.Streaming, CreatedAt: or(it.StartedAt, it.UpdatedAt), TurnID: run})
			}
		}
	}
	requests := map[string]v2Request{}
	for _, r := range p.RuntimeRequests {
		requests[r.ID] = r
	}
	var requestActs []activity
	for _, it := range items {
		if it.Type == "error" && it.Failure != nil && t.LatestTurn != nil && it.RunID != nil && *it.RunID == t.LatestTurn.TurnID {
			t.Session.LastError = ptr(it.Failure.Message)
		}
		switch it.Type {
		case "approval_request", "user_input_request":
			r, ok := requests[it.RequestID]
			if !ok || r.Status != "pending" || r.ResponseCapability.Type == "not_resumable" {
				continue
			}
			kind := "approval.requested"
			mode := it.ResponseMode
			if r.ResponseCapability.Type == "message" {
				mode = "message"
			}
			if it.Type == "user_input_request" {
				kind = "user-input.requested"
				if mode != "message" || running == nil {
					t.HasPendingUserInput = true
				}
			} else {
				t.HasPendingApprovals = true
			}
			payload, _ := json.Marshal(rawPayload{RequestID: it.RequestID, RequestKind: it.RequestKind, Detail: strings.TrimSpace(strings.Join([]string{it.Prompt, it.Reason}, "\n")), AppName: it.AppName, Options: it.Options, Questions: it.Questions, ResponseMode: mode})
			requestActs = append(requestActs, activity{ID: it.ID, Kind: kind, Payload: payload, CreatedAt: it.UpdatedAt, Sequence: ptrInt(it.Ordinal)})
		case "command_execution", "dynamic_tool", "file_change", "file_search", "web_search":
			detail := it.Title
			if it.Type == "command_execution" {
				var input string
				if json.Unmarshal(it.Input, &input) == nil {
					detail = input
				}
			}
			if detail == "" {
				detail = or(it.ToolName, it.FileName)
			}
			payload, _ := json.Marshal(map[string]string{"title": it.Title, "detail": detail, "type": it.Type})
			t.Activities = append(t.Activities, activity{ID: it.ID, Kind: "tool.updated", Summary: detail, Payload: payload, CreatedAt: it.UpdatedAt, TurnID: it.RunID, Sequence: ptrInt(it.Ordinal)})
		case "checkpoint":
			if len(it.Files) > 2 { // not [] or null
				payload, _ := json.Marshal(map[string]json.RawMessage{"files": it.Files})
				t.Activities = append(t.Activities, activity{ID: it.ID, Kind: "work.checkpoint", Payload: payload, CreatedAt: it.UpdatedAt, TurnID: it.RunID, Sequence: ptrInt(it.Ordinal)})
			}
		case "subagent":
			payload, _ := json.Marshal(map[string]string{"title": it.Title})
			t.Activities = append(t.Activities, activity{ID: it.ID, Kind: "work.agent", Payload: payload, CreatedAt: it.UpdatedAt, TurnID: it.RunID, Sequence: ptrInt(it.Ordinal)})
		}
	}
	t.pendingV2 = pendingRequests(requestActs)
	return t
}

func ptrInt(v int64) *int64 { return &v }

// Preserve the existing UI command vocabulary at one boundary. V2 supplies
// timestamps on the server and uses runtime request IDs directly.
func v2Command(in map[string]any) map[string]any {
	cmd := make(map[string]any, len(in)+2)
	for k, v := range in {
		if k != "createdAt" {
			cmd[k] = v
		}
	}
	switch cmd["type"] {
	case "thread.create":
		cmd["createdBy"], cmd["creationSource"] = "user", "mobile"
	case "thread.turn.interrupt":
		cmd["type"] = "thread.stop"
		delete(cmd, "turnId")
	case "thread.approval.respond", "thread.user-input.respond":
		cmd["type"] = "runtime-request.respond"
	case "thread.meta.update":
		cmd["type"] = "thread.metadata.update"
	case "thread.unsettle":
		cmd["reason"] = "user"
	}
	return cmd
}
