package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func sp(s string) *string { return &s }

var at = time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)

func testShell() *shell {
	return &shell{
		Projects: []project{
			{ID: "p1", Title: "server-maintenance", DefaultModelSelection: json.RawMessage(`{"model":"m1"}`)},
			{ID: "p2", Title: "gone", DeletedAt: sp("2026-10-01T00:00:00Z")},
			{ID: "p3", Title: "philosophy"},
		},
		Threads: []threadHead{
			{ID: "old", Title: "old idle", ProjectID: "p1", CreatedAt: "2026-10-01T12:00:00Z", UpdatedAt: "2026-10-20T12:00:00Z"},
			{ID: "new", Title: "new idle", ProjectID: "p1", CreatedAt: "2026-10-22T09:00:00Z", UpdatedAt: "2026-10-22T11:30:00Z",
				LatestUserMessageAt: sp("2026-10-22T11:20:00Z"), LatestTurn: &latestTurn{TurnID: "t0", State: "completed", CompletedAt: sp("2026-10-22T11:30:00Z")}},
			{ID: "run", Title: "running", ProjectID: "p3", CreatedAt: "2026-10-05T12:00:00Z", UpdatedAt: "2026-10-22T11:59:00Z", LatestTurn: &latestTurn{TurnID: "t", State: "running"},
				ModelSelection: json.RawMessage(`{"model":"m3"}`)},
			{ID: "ask", Title: "asks", ProjectID: "p1", CreatedAt: "2026-10-03T12:00:00Z", UpdatedAt: "2026-10-19T12:00:00Z", HasPendingUserInput: true},
			{ID: "drag", Title: "dragged", ProjectID: "p1", CreatedAt: "2026-10-22T10:00:00Z", UpdatedAt: "2026-10-22T10:00:00Z", ActiveOrderKey: sp("m")},
			{ID: "back", Title: "unsettled again", ProjectID: "p1", CreatedAt: "2026-09-01T12:00:00Z", UpdatedAt: "2026-10-21T12:00:00Z", UnsettledAt: sp("2026-10-21T12:00:00Z")},
			{ID: "pin", Title: "pinned", ProjectID: "p1", CreatedAt: "2026-10-21T12:00:00Z", UpdatedAt: "2026-10-18T12:00:00Z", PinnedAt: sp("x")},
			{ID: "pin1", Title: "pinned first", ProjectID: "p1", CreatedAt: "2026-09-21T12:00:00Z", UpdatedAt: "2026-10-18T12:00:00Z", PinnedAt: sp("x"), PinOrderKey: sp("b")},
			{ID: "nap", Title: "snoozed", ProjectID: "p1", CreatedAt: "2026-10-22T11:00:00Z", UpdatedAt: "2026-10-22T11:00:00Z", SnoozedUntil: sp("2026-10-23T08:00:00Z")},
			{ID: "woke", Title: "snooze over", ProjectID: "p1", CreatedAt: "2026-10-02T12:00:00Z", UpdatedAt: "2026-10-02T12:00:00Z", SnoozedUntil: sp("2026-10-22T08:00:00Z")},
			{ID: "set", Title: "settled", ProjectID: "p1", CreatedAt: "2026-10-01T12:00:00Z", UpdatedAt: "2026-10-22T11:59:00Z", SettledOverride: sp("settled"), SettledAt: sp("2026-10-22T11:00:00Z")},
			{ID: "set2", Title: "settled later", ProjectID: "p1", CreatedAt: "2026-10-01T12:00:00Z", UpdatedAt: "2026-10-22T11:59:00Z", SettledOverride: sp("settled"), SettledAt: sp("2026-10-22T11:50:00Z")},
			{ID: "arc", Title: "archived", ProjectID: "p1", UpdatedAt: "2026-10-22T11:59:00Z", ArchivedAt: sp("x")},
			{ID: "del", Title: "in deleted project", ProjectID: "p2", UpdatedAt: "2026-10-22T11:59:00Z"},
		},
	}
}

func ids(items []chatItem) string {
	var s []string
	for _, it := range items {
		s = append(s, it.ID)
	}
	return strings.Join(s, ",")
}

// T3's sidebar order: pinned (dragged by key, then newest created), active (never dragged first,
// newest created or unsettled; then dragged by key), snoozed by wake time. State never moves a chat.
func TestChatListOrderAndFilter(t *testing.T) {
	got := chatList(testShell(), false, 0, at)
	if ids(got) != "pin1,pin,new,back,run,ask,woke,old,drag,nap" {
		t.Fatalf("order: %s", ids(got))
	}
	byID := map[string]chatItem{}
	for _, it := range got {
		byID[it.ID] = it
	}
	if byID["ask"].State != "needs-you" || byID["run"].State != "running" || byID["new"].When != "30 min" || byID["run"].Project != "philosophy" {
		t.Fatalf("fields: %+v", got)
	}
	if s := chatList(testShell(), true, 0, at); ids(s) != "set2,set" {
		t.Fatalf("settled: %s", ids(s))
	}
	if n := settledCount(testShell(), at); n != 2 {
		t.Fatalf("settled count: %d", n)
	}
	if s := chatList(testShell(), true, 1, at); len(s) != 1 {
		t.Fatal("the settled list must respect its display limit")
	}
}

// Subagents and side chats sit under their parent in T3's sidebar; one waiting for an answer keeps its own row.
func TestChatListHidesNestedChats(t *testing.T) {
	s := testShell()
	base := s.Threads[0]
	sub, side, asking := base, base, base
	sub.ID, sub.Lineage = "sub", &lineage{RelationshipToParent: "subagent"}
	side.ID, side.Lineage = "side", &lineage{SideChat: true}
	asking.ID, asking.Lineage, asking.HasPendingUserInput = "asking", &lineage{RelationshipToParent: "subagent"}, true
	fork := base
	fork.ID, fork.Lineage = "fork", &lineage{RelationshipToParent: "fork"}
	s.Threads = append(s.Threads, sub, side, asking, fork)
	got := "," + ids(chatList(s, false, 0, at)) + ","
	for _, id := range []string{"sub", "side"} {
		if strings.Contains(got, ","+id+",") {
			t.Fatalf("%s must be nested, not listed: %s", id, got)
		}
	}
	for _, id := range []string{"asking", "fork"} {
		if !strings.Contains(got, ","+id+",") {
			t.Fatalf("%s must keep its row: %s", id, got)
		}
	}
}

func TestProjectsAndModel(t *testing.T) {
	s := testShell()
	ps := projectList(s)
	if len(ps) != 2 || ps[0].ID != "p1" || ps[1].ID != "p3" {
		t.Fatalf("projects: %+v", ps)
	}
	if string(newChatModel(s, "p3")) != `{"model":"m3"}` || string(newChatModel(s, "p1")) != `{"model":"m1"}` {
		t.Fatal("model fallback")
	}
}

func act(kind, created string, payload string) activity {
	return activity{ID: created, Kind: kind, CreatedAt: created, Payload: json.RawMessage(payload)}
}

func TestPendingRequests(t *testing.T) {
	acts := []activity{
		act("approval.requested", "1", `{"requestId":"a1","requestKind":"command","detail":"rm -rf /tmp/x"}`),
		act("approval.requested", "2", `{"requestId":"a2","requestType":"apply_patch_approval","options":[{"decision":"accept","label":"Yes"},{"decision":"bogus","label":"x"}]}`),
		act("approval.resolved", "3", `{"requestId":"a1","decision":"accept"}`),
		act("user-input.requested", "4", `{"requestId":"q1","responseMode":"message","questions":[{"id":"0","header":"H","question":"Which?","options":[{"label":"A","description":""},{"label":"B","description":"","value":"b"}],"multiSelect":false}]}`),
		act("provider.user-input.respond.failed", "5", `{"requestId":"q1","detail":"network"}`),
		act("approval.requested", "6", `{"requestId":"a3","requestType":"tool_user_input"}`),
		act("user-input.requested", "7", `{"requestId":"q2","questions":[{"id":"0","header":"H","question":"?","options":[]}]}`),
		act("provider.user-input.respond.failed", "8", `{"requestId":"q2","detail":"Stale pending user-input request"}`),
	}
	p := pendingRequests(acts)
	if len(p) != 2 {
		t.Fatalf("want a2,q1: %+v", p)
	}
	if p[0].RequestID != "a2" || p[0].Title != "Change files?" || len(p[0].Options) != 1 || p[0].Options[0].Value != "accept" {
		t.Fatalf("approval: %+v", p[0])
	}
	q := p[1]
	if q.RequestID != "q1" || !q.Dismissible || q.LastFailure != "network" || q.Questions[0].Options[1].Value != "b" || q.Questions[0].Options[0].Value != "A" || !q.Questions[0].AllowCustom {
		t.Fatalf("question: %+v", q)
	}
	none := pendingRequests([]activity{act("approval.requested", "1", `{"requestId":"x"}`)})
	if len(none) != 1 || len(none[0].Options) != 4 {
		t.Fatalf("default options: %+v", none)
	}
}

func TestBuildChat(t *testing.T) {
	th := &thread{
		threadHead: threadHead{ID: "c", Title: " ", LatestTurn: &latestTurn{TurnID: "t2", State: "running"}, HasPendingApprovals: true},
		Activities: []activity{
			{Kind: "tool.started", TurnID: sp("t1"), Payload: json.RawMessage(`{"detail":"Bash: old"}`)},
			{Kind: "tool.started", TurnID: sp("t2"), Payload: json.RawMessage(`{"detail":"Bash: ls -la\nmore"}`)},
			{Kind: "tool.started", TurnID: sp("t2"), Payload: json.RawMessage(`{"detail":"Bash: {}","title":"Command run"}`)},
		},
	}
	for i := 0; i < 25; i++ {
		th.Messages = append(th.Messages, message{ID: string(rune('a' + i)), Role: "assistant", Text: "**hi**"})
	}
	th.Messages = append(th.Messages, message{Role: "system", Text: "x"}, message{Role: "user", Text: strings.Repeat("y", 1600) + "<b>"})
	v := buildChat(th, "proj", 20, at)
	if w := v.Messages[len(v.Messages)-1]; w.Role != "work" || w.ID != "work:t2" || w.Head != "Working" {
		t.Fatalf("work row: %+v", w)
	}
	v.Messages = v.Messages[:len(v.Messages)-1]
	if v.Title != "Untitled chat" || v.State != "running" || v.Earlier != 6 || len(v.Messages) != 20 {
		t.Fatalf("view: %+v", v)
	}
	if v.Activity != "Command run" {
		t.Fatalf("activity: %q", v.Activity)
	}
	last := v.Messages[len(v.Messages)-1]
	if last.Role != "user" || strings.Contains(last.HTML, "<b>") || !strings.Contains(last.HTML, "103 more characters") {
		t.Fatalf("user msg: %s", last.HTML[len(last.HTML)-80:])
	}
	if !strings.Contains(v.Messages[0].HTML, "<strong>hi</strong>") {
		t.Fatalf("markdown: %s", v.Messages[0].HTML)
	}
}

func TestMarkdownHTMLSafe(t *testing.T) {
	h := markdownHTML("# T\n\n<script>x</script>\n\n![cat](http://x/c.png) [l](http://e)\n\n- [x] done\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n```\ncode\n```")
	for _, bad := range []string{"<script>", "<img", "href=", "<input"} {
		if strings.Contains(h, bad) {
			t.Fatalf("%s in %s", bad, h)
		}
	}
	for _, good := range []string{"<h1>T</h1>", "[image: cat]", "[x] done", `<table border="1"`, "<pre"} {
		if !strings.Contains(h, good) {
			t.Fatalf("missing %s in %s", good, h)
		}
	}
}

func TestProviderIdentity(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{`{"instanceId":"claude-main","model":"opus"}`, "claude"},
		{`{"instanceId":"opaque-id","model":"gpt-6-astra"}`, "codex"},
		{`{"instanceId":"codex-main","model":"custom"}`, "codex"},
		{`{"instanceId":"other","model":"custom"}`, "other"},
		{`{`, "other"},
	} {
		if got := providerOf(modelSelection(c.raw)); got != c.want {
			t.Errorf("%s: %s", c.raw, got)
		}
	}
}

func TestDoneStateOnlyCompletedUnsettled(t *testing.T) {
	h := threadHead{LatestTurn: &latestTurn{State: "completed"}}
	if chatState(&h) != "done" {
		t.Fatal("completed chat lacks Done")
	}
	h.SettledOverride = ptr("settled")
	if chatState(&h) != "idle" {
		t.Fatal("settled chat shows Done")
	}
	h.SettledOverride = nil
	h.LatestTurn.State = "cancelled"
	if chatState(&h) != "idle" {
		t.Fatal("cancelled chat shows Done")
	}
	h.LatestTurn.State = "completed"
	h.HasPendingApprovals = true
	if chatState(&h) != "needs-you" {
		t.Fatal("Done hides approval")
	}
}

// Every relative time turns over at the start of a minute, together, not each at its own second.
func TestAgoTurnsOnTheMinute(t *testing.T) {
	sent := []string{"2026-11-18T20:00:05Z", "2026-11-18T20:00:50Z", "2026-11-18T19:58:30Z"}
	labels := func(at string) string {
		now, _ := time.Parse(time.RFC3339, at)
		var out []string
		for _, s := range sent {
			out = append(out, ago(s, now))
		}
		return strings.Join(out, ",")
	}
	if a, b := labels("2026-11-18T20:03:01Z"), labels("2026-11-18T20:03:59Z"); a != b || a != "2 min,2 min,4 min" {
		t.Fatalf("within one minute: %q then %q", a, b)
	}
	if got := labels("2026-11-18T20:04:00Z"); got != "3 min,3 min,5 min" {
		t.Fatalf("next minute: %q", got)
	}
	if got := labels("2026-11-18T20:00:55Z"); got != "now,now,1 min" {
		t.Fatalf("first minute: %q", got)
	}
}

// A header must not come back further down: the open list keeps T3's order, not last activity.
func TestOpenListGroupsDoNotRepeat(t *testing.T) {
	s := testShell()
	old := s.Threads[len(s.Threads)-1]
	old.ID, old.CreatedAt = "newest-but-quiet", "2099-01-01T00:00:00Z" // created last, active long ago
	s.Threads = append(s.Threads, old)
	for _, settled := range []bool{false, true} {
		seen, prev := map[string]bool{}, ""
		for _, it := range chatList(s, settled, 0, at) {
			if it.Group != prev && seen[it.Group] {
				t.Fatalf("settled=%v: group %q comes back after %q", settled, it.Group, prev)
			}
			seen[it.Group], prev = true, it.Group
		}
	}
	for _, it := range chatList(s, false, 0, at) {
		if it.Group == "Today" || it.Group == "Earlier" {
			t.Fatalf("open list uses T3's sections, got %q", it.Group)
		}
	}
}
