package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// A v1 T3 with one chat; `updated` and `state` change what both the list row and the chat say.
type fakeChatT3 struct {
	mu                           sync.Mutex
	updated, state               string
	shellCalls, recent, chatCall int
}

func (f *fakeChatT3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	head := fmt.Sprintf(`"id":"x","title":"T","projectId":"p","createdAt":"2026-11-17T10:00:00.000Z","updatedAt":%q,`+
		`"latestTurn":{"turnId":"t1","state":%q}`, f.updated, f.state)
	switch {
	case r.URL.Path == "/api/orchestration/shell":
		f.shellCalls++
		if r.URL.Query().Get("omitOlderSettled") == "1" {
			f.recent++
		}
		fmt.Fprintf(w, `{"projects":[{"id":"p","title":"P"}],"threads":[{%s}]}`, head)
	case strings.HasPrefix(r.URL.Path, "/api/orchestration/threads/"):
		f.chatCall++
		fmt.Fprintf(w, `{"thread":{%s,"messages":[{"id":"m","role":"assistant","text":"hi","createdAt":"2026-11-17T10:00:00.000Z"}],"activities":[]}}`, head)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeChatT3) set(updated, state string) {
	f.mu.Lock()
	f.updated, f.state = updated, state
	f.mu.Unlock()
}

func (f *fakeChatT3) chats() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.chatCall
}

func TestChatAtRestFetchesOnlyTheList(t *testing.T) {
	f := &fakeChatT3{updated: "1", state: "completed"}
	srv := httptest.NewServer(f)
	defer srv.Close()
	a := newApp(newClient(config{URL: srv.URL, Token: "fixture"}), func(uint32, any) {})
	a.view, a.chatID = "chat", "x"
	tick := func() {
		t.Helper()
		if _, err := a.refreshChat("x", pageSize, false); err != nil {
			t.Fatal(err)
		}
	}
	tick() // first open: the chat itself
	tick() // no mark yet: the list, then the chat, marked
	if n := f.chats(); n != 2 {
		t.Fatalf("chat fetches after open: %d, want 2", n)
	}
	f.mu.Lock()
	recent0, all0 := f.recent, f.shellCalls
	f.mu.Unlock()
	for i := 0; i < 5; i++ {
		tick()
	}
	if n := f.chats(); n != 2 {
		t.Fatalf("an unchanged chat was fetched again: %d fetches", n)
	}
	f.mu.Lock()
	recent, all := f.recent-recent0, f.shellCalls-all0
	f.mu.Unlock()
	if recent != 5 || all != 5 {
		t.Fatalf("each at-rest tick must fetch the short list once: %d short of %d list fetches", recent, all)
	}
	f.set("2", "completed") // something happened in the chat
	tick()
	if n := f.chats(); n != 3 {
		t.Fatalf("a changed chat was not fetched: %d fetches", n)
	}
	tick()
	if n := f.chats(); n != 3 {
		t.Fatalf("fetched again after the change was seen: %d", n)
	}
	if _, err := a.refreshChat("x", pageSize, true); err != nil { // after an action: always the chat
		t.Fatal(err)
	}
	if n := f.chats(); n != 4 {
		t.Fatalf("an action did not fetch the chat: %d", n)
	}
	a.mu.Lock()
	a.chat.at = time.Now().Add(-chatMaxAge - time.Second) // old copy
	a.chat.running = false
	a.mu.Unlock()
	before := f.chats()
	tick()
	tick()
	if f.chats() == before {
		t.Fatal("a copy older than chatMaxAge was kept")
	}
}

func TestRunningChatIsFetchedEveryTick(t *testing.T) {
	f := &fakeChatT3{updated: "1", state: "running"}
	srv := httptest.NewServer(f)
	defer srv.Close()
	a := newApp(newClient(config{URL: srv.URL, Token: "fixture"}), func(uint32, any) {})
	a.view, a.chatID = "chat", "x"
	for i := 0; i < 4; i++ {
		if _, err := a.refreshChat("x", pageSize, false); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.chats(); n != 4 {
		t.Fatalf("a running chat must be fetched every tick: %d of 4", n)
	}
}

// A T3 that refuses the list options gets the plain list.
func TestRecentShellFallsBackOn400(t *testing.T) {
	var plain int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			http.Error(w, "unknown option", http.StatusBadRequest)
			return
		}
		plain++
		fmt.Fprint(w, `{"projects":[],"threads":[]}`)
	}))
	defer srv.Close()
	if _, err := newClient(config{URL: srv.URL, Token: "fixture"}).recentShell(); err != nil || plain != 1 {
		t.Fatalf("err %v, plain fetches %d", err, plain)
	}
}
