package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestV2Views(t *testing.T) {
	sh := fixture(t, "v2-shell.json")
	th := fixture(t, "v2-thread.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-t3-orchestration-protocol") != "2" {
			t.Error("missing protocol header")
		}
		if r.URL.Path == "/api/orchestration/shell" {
			w.Write(sh)
		} else {
			w.Write(th)
		}
	}))
	defer srv.Close()
	c := newClient(config{URL: srv.URL, Token: "test"})
	s, err := c.shell()
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, it := range chatList(s, false, 0, time.Now()) {
		states[it.ID] = it.State
	}
	want := map[string]string{"running": "running", "approval": "needs-you", "question": "needs-you", "background-question": "running", "failed": "error"}
	if !reflect.DeepEqual(states, want) {
		t.Fatalf("states %v", states)
	}
	done := chatList(s, true, 0, time.Now())
	if len(done) != 1 || done[0].ID != "settled" {
		t.Fatalf("settled %v", done)
	}
	if len(projectList(s)) != 1 || newChatModel(s, "project") == nil {
		t.Fatal("new-chat model missing")
	}
	chat, err := c.thread("running")
	if err != nil {
		t.Fatal(err)
	}
	v := buildChat(chat, "Example", 20, time.Now())
	work := v.Messages[len(v.Messages)-1]
	if work.Role != "work" || !work.Streaming || work.Lines != "Ran printf ok" || work.Summary != "1 command" || !strings.HasPrefix(work.Head, "Working for ") {
		t.Fatalf("work row %+v", work)
	}
	v.Messages = v.Messages[:len(v.Messages)-1]
	if v.State != "needs-you" || v.TurnID != "run-2" || len(v.Pending) != 2 || len(v.Messages) != 2 {
		t.Fatalf("view %+v", v)
	}
	if v.Messages[0].Role != "user" || !v.Messages[1].Streaming || strings.Contains(v.Messages[1].HTML, "Rolled back") {
		t.Fatalf("messages %+v", v.Messages)
	}
	if v.Pending[0].Title != "Allow this action?" || len(v.Pending[0].Options) != 2 || !v.Pending[1].Dismissible || v.Pending[1].Questions[0].Options[0].Value != "one" {
		t.Fatalf("requests %+v", v.Pending)
	}
	// Nonblocking questions stay answerable without masking a running turn.
	chat.HasPendingApprovals = false
	v = buildChat(chat, "Example", 20, time.Now())
	if v.State != "running" || v.Activity != "printf ok" {
		t.Fatalf("activity %+v", v)
	}
	var raw struct {
		Projection v2Projection `json:"projection"`
	}
	if err := json.Unmarshal(th, &raw); err != nil {
		t.Fatal(err)
	}
	raw.Projection.VisibleTurnItems = []v2VisibleItem{}
	if len(raw.Projection.normalize().Messages) != 0 {
		t.Fatal("empty visible history leaked hidden messages")
	}
	raw.Projection.Runs[1].Status = "failed"
	raw.Projection.TurnItems = append(raw.Projection.TurnItems, v2Item{Type: "error", RunID: ptr("run-2"), Failure: &struct {
		Message string `json:"message"`
	}{Message: "Example failure"}})
	raw.Projection.RuntimeRequests = nil
	v = buildChat(raw.Projection.normalize(), "", 20, time.Now())
	if v.State != "error" || v.Error != "Example failure" {
		t.Fatalf("failed view %+v", v)
	}
}

func TestProtocolSelection(t *testing.T) {
	for _, version := range []int{1, 2} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				header := ""
				if n == 1 || version == 2 {
					header = "2"
				}
				if r.Header.Get("x-t3-orchestration-protocol") != header {
					t.Errorf("request %d header %q", n, r.Header.Get("x-t3-orchestration-protocol"))
				}
				if version == 1 {
					fmt.Fprint(w, `{"projects":[],"threads":[]}`)
				} else {
					fmt.Fprint(w, `{"schemaVersion":2,"projects":[],"threads":[]}`)
				}
			}))
			defer srv.Close()
			c := newClient(config{URL: srv.URL})
			for i := 0; i < 3; i++ {
				if _, err := c.shell(); err != nil {
					t.Fatal(err)
				}
			}
			if int(c.protocol.Load()) != version {
				t.Fatal("wrong version")
			}
		})
	}
	for _, status := range []int{400, 401, 403, 500} {
		t.Run(fmt.Sprintf("error%d", status), func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(status) }))
			defer srv.Close()
			c := newClient(config{URL: srv.URL})
			if _, err := c.shell(); err == nil {
				t.Fatal("expected failure")
			}
			if c.protocol.Load() != 0 || calls.Load() != 1 {
				t.Fatal("error silently downgraded/retried")
			}
		})
	}
}

func TestWireCommandsAndUsage(t *testing.T) {
	for _, version := range []int{1, 2} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			commands := make(chan map[string]any, 20)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/orchestration/shell":
					fmt.Fprintf(w, `{"schemaVersion":%d,"projects":[],"threads":[]}`, version)
				case "/api/orchestration/dispatch":
					if version != 1 {
						t.Error("v2 used HTTP dispatch")
					}
					var cmd map[string]any
					json.NewDecoder(r.Body).Decode(&cmd)
					commands <- cmd
					fmt.Fprint(w, `{}`)
				case "/api/auth/websocket-ticket":
					if r.Method != "POST" || r.Header.Get("authorization") != "Bearer test" {
						t.Error("invalid ticket request")
					}
					fmt.Fprint(w, `{"ticket":"test-ticket"}`)
				case "/ws":
					want := ""
					if version == 2 {
						want = "2"
					}
					if r.URL.Query().Get("orchestrationProtocol") != want || r.URL.Query().Get("wsTicket") != "test-ticket" {
						t.Error("invalid websocket query")
					}
					ws, err := websocket.Accept(w, r, nil)
					if err != nil {
						t.Error(err)
						return
					}
					defer ws.CloseNow()
					ctx, cancel := context.WithTimeout(r.Context(), time.Second*3)
					defer cancel()
					_, b, err := ws.Read(ctx)
					if err != nil {
						t.Error(err)
						return
					}
					var req struct {
						Tag     string         `json:"tag"`
						Payload map[string]any `json:"payload"`
					}
					json.Unmarshal(b, &req)
					result := `{"sequence":44}`
					if req.Tag == "orchestration.dispatchCommand" {
						commands <- req.Payload
					} else if req.Tag == "server.getConfig" {
						result = `{"providers":[{"driver":"codex","displayName":"Example","enabled":true,"installed":true,"usageLimits":{"windows":[{"id":"weekly","kind":"weekly","label":"Weekly","usedPercent":25}]}}]}`
					} else {
						t.Errorf("tag %s", req.Tag)
					}
					ws.Write(ctx, websocket.MessageText, []byte(`{"_tag":"Exit","requestId":"other","exit":{"_tag":"Success","value":{}}}`))
					ws.Write(ctx, websocket.MessageText, []byte(`{"_tag":"Exit","requestId":"1","exit":{"_tag":"Success","value":`+result+`}}`))
					ws.Close(websocket.StatusNormalClosure, "")
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			c := newClient(config{URL: srv.URL, Token: "test"})
			model := json.RawMessage(`{"instanceId":"codex","model":"example"}`)
			id, err := c.createThread("project", model, "full-access", "default", "Example")
			if err != nil {
				t.Fatal(err)
			}
			h := threadHead{ID: id}
			actions := []func() error{
				func() error { return c.startTurn(&h, "reply only: ok") },
				func() error {
					h.LatestTurn = &latestTurn{TurnID: "run", State: "running"}
					return c.startTurn(&h, "next")
				},
				func() error { return c.interrupt(id, "run") },
				func() error { return c.respondApproval(id, "approval", "accept") },
				func() error { return c.respondUserInput(id, "question", map[string]any{"choice": "one"}) },
				func() error { cmd, _ := actionCmd(id, "rename", "Renamed"); return c.dispatch(cmd) },
				func() error { cmd, _ := actionCmd(id, "unsettle", ""); return c.dispatch(cmd) },
			}
			for _, action := range actions {
				if err := action(); err != nil {
					t.Fatal(err)
				}
			}
			types := []string{"thread.create", "thread.turn.start", "thread.turn.start", "thread.turn.interrupt", "thread.approval.respond", "thread.user-input.respond", "thread.meta.update", "thread.unsettle"}
			if version == 2 {
				types = []string{"thread.create", "message.dispatch", "message.dispatch", "thread.stop", "runtime-request.respond", "runtime-request.respond", "thread.metadata.update", "thread.unsettle"}
			}
			for i, typ := range types {
				cmd := <-commands
				if cmd["type"] != typ || cmd["commandId"] == nil || cmd["threadId"] != id {
					t.Errorf("command %d: %v", i, cmd)
				}
				if version == 1 {
					if cmd["createdAt"] == nil {
						t.Error("missing v1 time")
					}
					continue
				}
				if cmd["createdAt"] != nil {
					t.Error("v2 client time")
				}
				if i == 0 && (cmd["createdBy"] != "user" || cmd["creationSource"] != "mobile") {
					t.Error("missing creation fields")
				}
				if i == 1 || i == 2 {
					mode := cmd["dispatchMode"].(map[string]any)
					want := "start_immediately"
					if i == 2 {
						want = "steer_active"
					}
					if mode["type"] != want || cmd["messageId"] == nil || cmd["attachments"] == nil {
						t.Errorf("message %v", cmd)
					}
				}
				if i == 3 && cmd["turnId"] != nil {
					t.Error("v1 turn ID on stop")
				}
				if i == 4 && cmd["decision"] != "accept" {
					t.Error("approval answer lost")
				}
				if i == 5 && cmd["answers"].(map[string]any)["choice"] != "one" {
					t.Error("question answer lost")
				}
				if i == 7 && cmd["reason"] != "user" {
					t.Error("unsettle reason missing")
				}
			}
			cfg, err := c.usageConfig()
			if err != nil {
				t.Fatal(err)
			}
			view := usageView(cfg, time.Now())
			if len(view) != 1 || view[0].Windows[0].Left != 75 {
				t.Fatalf("usage %v", view)
			}
		})
	}
}

func TestV1ThreadStillDecodes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/orchestration/shell" {
			fmt.Fprint(w, `{"projects":[],"threads":[]}`)
			return
		}
		if r.Header.Get("x-t3-orchestration-protocol") != "" {
			t.Error("v2 header on v1 thread")
		}
		fmt.Fprint(w, `{"thread":{"id":"legacy","title":"Legacy","latestTurn":{"turnId":"turn","state":"running"},"messages":[{"id":"m","role":"assistant","text":"ok"}],"activities":[{"id":"a","kind":"tool.started","turnId":"turn","payload":{"detail":"printf ok"}}]}}`)
	}))
	defer srv.Close()
	c := newClient(config{URL: srv.URL})
	th, err := c.thread("legacy")
	if err != nil {
		t.Fatal(err)
	}
	v := buildChat(th, "", 20, time.Now())
	if len(v.Messages) != 2 || v.Messages[1].Role != "work" || v.Messages[1].Head != "Working" {
		t.Fatalf("legacy work row %+v", v.Messages)
	}
	if v.State != "running" || v.TurnID != "turn" || v.Activity != "printf ok" {
		t.Fatalf("legacy view %+v", v)
	}
}

func TestRPCFailure(t *testing.T) {
	for _, refuseUpgrade := range []bool{false, true} {
		t.Run(fmt.Sprint(refuseUpgrade), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/orchestration/shell":
					fmt.Fprint(w, `{"schemaVersion":2,"projects":[],"threads":[]}`)
				case "/api/auth/websocket-ticket":
					fmt.Fprint(w, `{"ticket":"private-test-ticket"}`)
				case "/ws":
					if refuseUpgrade {
						w.WriteHeader(403)
						return
					}
					ws, err := websocket.Accept(w, r, nil)
					if err != nil {
						t.Error(err)
						return
					}
					defer ws.CloseNow()
					ctx, cancel := context.WithTimeout(r.Context(), time.Second*3)
					defer cancel()
					if _, _, err := ws.Read(ctx); err != nil {
						t.Error(err)
						return
					}
					ws.Write(ctx, websocket.MessageText, []byte(`{"_tag":"Exit","requestId":"1","exit":{"_tag":"Failure","cause":{"message":"Example rejected command"}}}`))
					ws.Close(websocket.StatusNormalClosure, "")
				}
			}))
			defer srv.Close()
			c := newClient(config{URL: srv.URL})
			err := c.respondApproval("thread", "request", "accept")
			if err == nil {
				t.Fatal("RPC failure reported success")
			}
			if strings.Contains(err.Error(), "private-test-ticket") {
				t.Fatal("ticket leaked")
			}
			if !refuseUpgrade && !strings.Contains(err.Error(), "Example rejected command") {
				t.Fatalf("error detail lost: %v", err)
			}
		})
	}
}

func TestV2StateMapping(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"preparing", "running"}, {"waiting", "running"}, {"failed", "error"},
		{"queued", "queued"}, {"completed", "completed"},
	} {
		if got := v2State(c.in); got != c.want {
			t.Errorf("%s: %s", c.in, got)
		}
	}
}

// Chats T3 imported from a provider have ids with ':' and '%' (1,680 of 4,336 on one server,
// 2026-11-12); the id must reach the server as one escaped path segment, or it answers 404.
func TestThreadIDIsEscaped(t *testing.T) {
	const id = "thread:provider:claudeAgent:native-thread:provider-thread%3Apending%253Arun"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/orchestration/shell" {
			fmt.Fprint(w, `{"projects":[],"threads":[]}`)
			return
		}
		if r.URL.Path != "/api/orchestration/threads/"+id {
			t.Errorf("thread path %q (raw %q)", r.URL.Path, r.URL.RawPath)
			w.WriteHeader(404)
			return
		}
		fmt.Fprint(w, `{"thread":{"id":"x","title":"Imported"}}`)
	}))
	defer srv.Close()
	if _, err := newClient(config{URL: srv.URL}).thread(id); err != nil {
		t.Fatal(err)
	}
}

func TestMergeTail(t *testing.T) {
	item := func(id string, ord int64, text string) v2Item {
		return v2Item{ID: id, Ordinal: ord, Type: "assistant_message", Text: text}
	}
	old := &v2Projection{Runs: []v2Run{{ID: "r1", Status: "completed"}, {ID: "r2", Status: "running"}}}
	for i := int64(1); i <= 10; i++ {
		it := item(fmt.Sprint("i", i), i, "old")
		old.TurnItems = append(old.TurnItems, it)
		old.VisibleTurnItems = append(old.VisibleTurnItems, v2VisibleItem{Position: int(i - 1), Item: it})
	}
	// T3's window from item 7: item 8 changed, item 9 gone, item 11 new; positions count from the window.
	tail := &v2Projection{Runs: []v2Run{{ID: "r2", Status: "completed"}, {ID: "r3", Status: "running"}}}
	for i, it := range []v2Item{item("i7", 7, "old"), item("i8", 8, "new"), item("i10", 10, "old"), item("i11", 11, "new")} {
		tail.TurnItems = append(tail.TurnItems, it)
		tail.VisibleTurnItems = append(tail.VisibleTurnItems, v2VisibleItem{Position: i, Item: it})
	}
	m, ok := mergeTail(old, tail)
	if !ok {
		t.Fatal("old reaches the window")
	}
	var ids, vis, runs []string
	for _, it := range m.TurnItems {
		ids = append(ids, it.ID+"="+it.Text)
	}
	for _, v := range m.VisibleTurnItems {
		vis = append(vis, fmt.Sprintf("%d:%s", v.Position, v.Item.ID))
	}
	for _, r := range m.Runs {
		runs = append(runs, r.ID+"="+r.Status)
	}
	if got := strings.Join(ids, ","); got != "i1=old,i2=old,i3=old,i4=old,i5=old,i6=old,i7=old,i8=new,i10=old,i11=new" {
		t.Fatalf("items: %s", got)
	}
	if got := strings.Join(vis, ","); got != "0:i1,1:i2,2:i3,3:i4,4:i5,5:i6,6:i7,7:i8,8:i10,9:i11" {
		t.Fatalf("visible: %s", got)
	}
	if got := strings.Join(runs, ","); got != "r1=completed,r2=completed,r3=running" {
		t.Fatalf("runs: %s", got)
	}
	if len(old.VisibleTurnItems) != 10 || old.VisibleTurnItems[6].Item.ID != "i7" {
		t.Fatal("the merge must not change the old copy")
	}
	// A window that starts after everything the old copy holds: fetch whole.
	tail.VisibleTurnItems[0].Item.ID = "i99"
	if _, ok := mergeTail(old, tail); ok {
		t.Fatal("an old copy that does not reach the window must not merge")
	}
}

// liveThread: whole first, then the bounded snapshot merged in; a T3 without it is asked whole from then on.
func TestLiveThread(t *testing.T) {
	for _, bounded := range []bool{true, false} {
		var paths []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			paths = append(paths, strings.TrimPrefix(r.URL.Path, "/api/orchestration/threads/c1"))
			switch {
			case strings.HasSuffix(r.URL.Path, "/bounded") && !bounded:
				http.NotFound(w, r)
			case strings.HasSuffix(r.URL.Path, "/bounded"):
				fmt.Fprint(w, `{"hasMoreHistory":true,"projection":{"thread":{"id":"c1"},"runs":[{"id":"r2","status":"running"}],
					"turnItems":[{"id":"b","ordinal":2,"type":"assistant_message","text":"B2"}],
					"visibleTurnItems":[{"position":0,"item":{"id":"b","ordinal":2,"type":"assistant_message","text":"B2"}}]}}`)
			default:
				fmt.Fprint(w, `{"projection":{"thread":{"id":"c1"},"runs":[{"id":"r1","status":"completed"},{"id":"r2","status":"running"}],
					"turnItems":[{"id":"a","ordinal":1,"type":"user_message","text":"A"},{"id":"b","ordinal":2,"type":"assistant_message","text":"B"}],
					"visibleTurnItems":[{"position":0,"item":{"id":"a","ordinal":1,"type":"user_message","text":"A"}},{"position":1,"item":{"id":"b","ordinal":2,"type":"assistant_message","text":"B"}}]}}`)
			}
		}))
		c := newClient(config{URL: srv.URL})
		c.protocol.Store(2)
		var texts []string
		for i := 0; i < 3; i++ {
			th, err := c.liveThread("c1")
			if err != nil {
				t.Fatal(err)
			}
			var m []string
			for _, msg := range th.Messages {
				m = append(m, msg.Text)
			}
			texts = append(texts, strings.Join(m, "+"))
		}
		srv.Close()
		wantPaths, wantTexts := ",/bounded,/bounded", "A+B,A+B2,A+B2"
		if !bounded {
			wantPaths, wantTexts = ",/bounded,,", "A+B,A+B,A+B"
		}
		if got := strings.Join(paths, ","); got != wantPaths {
			t.Fatalf("bounded=%v paths %q", bounded, got)
		}
		if got := strings.Join(texts, ","); got != wantTexts {
			t.Fatalf("bounded=%v texts %q", bounded, got)
		}
	}
}

// compactTurnItems: the chat's own visible items come back into the work items; inherited ones do not.
func TestRestoreLocalItems(t *testing.T) {
	p := &v2Projection{Thread: threadHead{ID: "c1"}, TurnItems: []v2Item{{ID: "hidden"}},
		VisibleTurnItems: []v2VisibleItem{{Item: v2Item{ID: "fork-src"}, Visibility: "inherited", SourceThreadID: "c0"},
			{Item: v2Item{ID: "own"}, Visibility: "local"}, {Item: v2Item{ID: "own2"}, SourceThreadID: "c1"}}}
	p.restoreLocalItems()
	var ids []string
	for _, it := range p.TurnItems {
		ids = append(ids, it.ID)
	}
	if got := strings.Join(ids, ","); got != "own,own2,hidden" {
		t.Fatalf("items: %s", got)
	}
}
