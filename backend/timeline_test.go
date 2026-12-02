package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestWorkEntry(t *testing.T) {
	act := func(kind, payload string) activity { return activity{Kind: kind, Payload: json.RawMessage(payload)} }
	cases := []struct {
		a     activity
		kind  string
		lines string
	}{
		{act("tool.updated", `{"type":"command_execution","detail":"/bin/bash -lc 'git status'"}`), "command", "Ran git status"},
		{act("tool.updated", `{"type":"file_change","detail":"/home/x/projects/t3-paper/backend/models.go"}`), "edit", "Edited …/backend/models.go"},
		{act("tool.updated", `{"type":"dynamic_tool","title":"Read /home/x/a/b/c.png","detail":"Read /home/x/a/b/c.png"}`), "tool", "Read …/b/c.png"},
		{act("tool.updated", `{"type":"web_search","detail":"web_search"}`), "search", "Searched the web"},
		{act("work.checkpoint", `{"files":[{"path":"a.go","additions":3,"deletions":1},{"path":"b.go","additions":2,"deletions":0}]}`), "files", "Changed 2 files  +5 −1\n    a.go  +3 −1\n    b.go  +2 −0"},
		{act("work.agent", `{"title":"Map the code"}`), "agent", "Agent: Map the code"},
		{act("tool.completed", `{"itemType":"command_execution","detail":"ls"}`), "command", "Ran ls"},
	}
	for _, c := range cases {
		kind, lines, ok := workEntry(c.a)
		if !ok || kind != c.kind || strings.Join(lines, "\n") != c.lines {
			t.Errorf("%s: got %v %q %q", c.a.Payload, ok, kind, strings.Join(lines, "\n"))
		}
	}
	for _, a := range []activity{act("tool.updated", `{"detail":"v1 update"}`), act("tool.started", `{"detail":"x"}`), act("approval.requested", `{}`)} {
		if _, _, ok := workEntry(a); ok {
			t.Errorf("not work: %s %s", a.Kind, a.Payload)
		}
	}
}

func TestWorkDurations(t *testing.T) {
	for d, want := range map[time.Duration]string{12 * time.Second: "12s", 4*time.Minute + 5*time.Second: "4m", 65 * time.Minute: "1h 5m"} {
		if got := workDuration(d); got != want {
			t.Errorf("workDuration(%v) = %q", d, got)
		}
	}
	if got := workedFor(2*time.Minute + 13*time.Second); got != "2m 13s" {
		t.Errorf("workedFor = %q", got)
	}
}

func TestWithWork(t *testing.T) {
	at := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	s := func(v string) *string { return &v }
	tool := func(turn, cmd string) activity {
		return activity{Kind: "tool.updated", TurnID: s(turn), Payload: json.RawMessage(`{"type":"command_execution","detail":"` + cmd + `"}`)}
	}
	th := &thread{
		threadHead: threadHead{LatestTurn: &latestTurn{TurnID: "r2", State: "running"}},
		Activities: []activity{tool("r0", "hidden"), tool("r1", "ls"), tool("r1", "pwd"), tool("r2", "make")},
		turns: map[string]turnSpan{
			"r1": {StartedAt: s("2026-11-13T11:00:00Z"), CompletedAt: s("2026-11-13T11:02:13Z")},
			"r2": {StartedAt: s("2026-11-13T11:59:48Z")},
		},
	}
	items := []msgItem{{ID: "u1", Role: "user"}, {ID: "a1", Role: "assistant"}, {ID: "a2", Role: "assistant"}, {ID: "u2", Role: "user"}}
	turns := []string{"r1", "r1", "r1", "r2"}
	out := withWork(items, turns, th, at)
	var ids []string
	for _, m := range out {
		ids = append(ids, m.ID)
	}
	if got := strings.Join(ids, " "); got != "u1 a1 work:r1 a2 u2 work:r2" {
		t.Fatalf("order: %s", got)
	}
	if w := out[2]; w.Head != "Worked for 2m 13s" || w.Summary != "2 commands" || w.Lines != "Ran ls\nRan pwd" || w.Streaming {
		t.Fatalf("done row: %+v", w)
	}
	if w := out[5]; w.Head != "Working for 12s" || !w.Streaming || w.Lines != "Ran make" {
		t.Fatalf("running row: %+v", w)
	}
	// A turn that has just started has no message on screen yet: its row goes last.
	th.LatestTurn = &latestTurn{TurnID: "r3", State: "running"}
	out = withWork(items[:3], turns[:3], th, at)
	if last := out[len(out)-1]; last.ID != "work:r3" || last.Head != "Working" {
		t.Fatalf("new turn row: %+v", last)
	}
}

func TestModeCmd(t *testing.T) {
	c, err := modeCmd("c", "plan", "")
	if err != nil || c["type"] != "thread.interaction-mode.set" || c["interactionMode"] != "plan" {
		t.Fatalf("plan: %v %v", c, err)
	}
	c, err = modeCmd("c", "", "auto-accept-edits")
	if err != nil || c["type"] != "thread.runtime-mode.set" || c["runtimeMode"] != "auto-accept-edits" {
		t.Fatalf("runtime: %v %v", c, err)
	}
	if _, err := modeCmd("c", "yolo", ""); err == nil {
		t.Fatal("bad mode accepted")
	}
}
