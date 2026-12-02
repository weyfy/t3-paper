package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func get(t *testing.T, url, token string) (int, obj) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body obj
	_ = json.NewDecoder(res.Body).Decode(&body)
	return res.StatusCode, body
}

func TestShellAndThread(t *testing.T) {
	s := newServer(time.Now())
	ts := httptest.NewServer(s)
	defer ts.Close()
	if code, _ := get(t, ts.URL+"/api/orchestration/shell", ""); code != http.StatusUnauthorized {
		t.Fatalf("without a key: status %d, want 401", code)
	}
	code, shell := get(t, ts.URL+"/api/orchestration/shell", "demo")
	if code != 200 || shell["schemaVersion"] != float64(2) {
		t.Fatalf("shell: status %d, schemaVersion %v", code, shell["schemaVersion"])
	}
	threads, _ := shell["threads"].([]any)
	if len(threads) != len(s.heads) || len(threads) == 0 {
		t.Fatalf("shell lists %d chats, the server has %d", len(threads), len(s.heads))
	}
	// Every chat of the list opens, also one without prepared messages.
	for _, h := range threads {
		id := h.(obj)["id"].(string)
		code, body := get(t, ts.URL+"/api/orchestration/threads/"+id, "demo")
		p, _ := body["projection"].(obj)
		if items, _ := p["visibleTurnItems"].([]any); code != 200 || len(items) == 0 {
			t.Errorf("chat %s: status %d, %d items", id, code, len(items))
		}
	}
	if code, _ := get(t, ts.URL+"/api/orchestration/threads/nothing", "demo"); code != http.StatusNotFound {
		t.Errorf("unknown chat: status %d, want 404", code)
	}
}

func TestCommandsChangeTheChats(t *testing.T) {
	s := newServer(time.Now())
	items := func(id string) int { v, _ := s.projection(id)["visibleTurnItems"].([]any); return len(v) }

	before := items("wind")
	if _, fail := s.command(obj{"type": "message.dispatch", "threadId": "wind", "messageId": "m1", "text": "hello"}); fail != "" {
		t.Fatal(fail)
	}
	if got := items("wind"); got != before+2 {
		t.Errorf("a message adds %d items, want 2 (the message and a reply)", got-before)
	}

	if s.head("sensor")["pendingRuntimeRequest"] == nil {
		t.Fatal("the sensor chat has no open approval")
	}
	s.command(obj{"type": "runtime-request.respond", "threadId": "sensor", "requestId": "req-sensor", "decision": "accept"})
	if s.head("sensor")["pendingRuntimeRequest"] != nil {
		t.Error("the approval is still open after the answer")
	}

	s.command(obj{"type": "thread.stop", "threadId": "wind"})
	if got := s.head("wind")["status"]; got != "interrupted" {
		t.Errorf("after stop the chat is %v, want interrupted", got)
	}

	n := len(s.heads)
	s.command(obj{"type": "thread.create", "threadId": "new", "projectId": "weather", "title": "A new chat"})
	if len(s.heads) != n+1 || s.heads[0]["id"] != "new" {
		t.Errorf("a new chat is not first in the list")
	}
	s.command(obj{"type": "thread.metadata.update", "threadId": "new", "title": "Renamed"})
	if s.head("new")["title"] != "Renamed" {
		t.Error("rename did not change the title")
	}
	s.command(obj{"type": "thread.delete", "threadId": "new"})
	if s.head("new") != nil || len(s.heads) != n {
		t.Error("delete left the chat in the list")
	}
	if _, fail := s.command(obj{"type": "thread.pin", "threadId": "nothing"}); fail == "" {
		t.Error("a command for an unknown chat must fail")
	}
}

func TestFilesAndDiffBelongTogether(t *testing.T) {
	for _, name := range []string{"charts/wind.py", "dashboard.py", "tests/test_wind.py"} {
		if _, ok := files[name]; !ok {
			t.Errorf("the diff names %s, the file list has no such file", name)
		}
	}
	if got := entries(root + "/charts"); len(got) == 0 {
		t.Error("no entries under charts/")
	}
}
