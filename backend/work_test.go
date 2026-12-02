package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// Explicit opt-in: read-only live contract probe, never run by the default suite.
func TestWorkLive(t *testing.T) {
	if os.Getenv("T3_WORK_LIVE") == "" {
		t.Skip("opt-in live contract probe")
	}
	cfg, e := loadConfig()
	if e != nil {
		t.Fatal(e)
	}
	c := newClient(cfg)
	s, e := c.shell()
	if e != nil {
		t.Fatal(e)
	}
	id := os.Getenv("T3_WORK_THREAD")
	if id == "" {
		for _, th := range s.Threads {
			if strings.Contains(strings.ToLower(th.Title), "paper") {
				t.Log(th.ID, th.Title)
			}
		}
		return
	}
	var p map[string]json.RawMessage
	if e = c.do("GET", "/api/orchestration/threads/"+url.PathEscape(id), nil, &p); e != nil {
		t.Fatal(e)
	}
	var projection map[string]json.RawMessage
	json.Unmarshal(p["projection"], &projection)

	var checkpoints []struct {
		Status             string
		AppRunOrdinal      int
		OrdinalWithinScope int
	}
	json.Unmarshal(projection["checkpoints"], &checkpoints)
	t.Logf("checkpoints: %+v", checkpoints)
	a := newApp(c, func(uint32, any) {})
	n, e := a.workTurns(id)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("ready turns", n)
	if n == 0 {
		return
	}

	cwd := workDir(s, id)
	for _, q := range []struct {
		tag     string
		payload any
	}{
		{"projects.listEntries", map[string]any{"cwd": cwd}},
		{"projects.readFile", map[string]any{"cwd": cwd, "relativePath": "docs/handoffs/t3paper-work-spec.md"}},
		{"vcs.refreshStatus", map[string]any{"cwd": cwd}},
		{"orchestration.getFullThreadDiff", map[string]any{"threadId": id, "toTurnCount": n}},
		{"orchestration.getTurnDiff", map[string]any{"threadId": id, "fromTurnCount": max(0, n-1), "toTurnCount": n}},
	} {
		var out json.RawMessage
		e = c.rpc(q.tag, q.payload, &out)
		if e != nil {
			t.Log(q.tag, e)
			continue
		}
		var shape map[string]json.RawMessage
		json.Unmarshal(out, &shape)
		keys := []string{}
		for k := range shape {
			keys = append(keys, k)
		}
		t.Log(q.tag, "bytes", len(out), "keys", keys)
		if d, ok := shape["diff"]; ok {
			var patch string
			json.Unmarshal(d, &patch)
			fs := parsePatch(patch)
			page, _ := diffPage(fs, 0)
			b, _ := json.Marshal(page)
			t.Log("diff files", len(fs), "page bytes", len(b))
		}
	}
}

func TestWorkPatch(t *testing.T) {
	patch := "diff --git a/old.txt b/new.txt\nsimilarity index 90%\nrename from old.txt\nrename to new.txt\n--- a/old.txt\n+++ b/new.txt\n@@ -2,2 +2,2 @@\n old\n-gone\n+new\n\\ No newline at end of file\ndiff --git a/new b/new\nnew file mode 100644\n--- /dev/null\n+++ b/new\n@@ -0,0 +1 @@\n+created\ndiff --git a/deleted b/deleted\ndeleted file mode 100644\n--- a/deleted\n+++ /dev/null\n@@ -1 +0,0 @@\n-removed\ndiff --git a/image.png b/image.png\nBinary files a/image.png and b/image.png differ\n"
	fs := parsePatch(patch)
	if len(fs) != 4 || fs[0].Path != "new.txt" || fs[0].Ins != 1 || fs[0].Del != 1 || fs[1].Ins != 1 || fs[2].Path != "deleted" || fs[2].Del != 1 || fs[3].Lines[0].Kind != "meta" {
		t.Fatalf("%+v", fs)
	}
	ls := fs[0].Lines
	if ls[3].Old != 2 || ls[3].New != 2 || ls[4].Old != 3 || ls[5].New != 3 || ls[6].Kind != "meta" {
		t.Fatalf("%+v", ls)
	}
	quoted := parsePatch("diff --git \"a/a b\" \"b/a b\"\n--- \"a/a b\"\n+++ \"b/a b\"\n@@ -1 +1 @@\n-a\n+b")
	if quoted[0].Path != "a b" {
		t.Fatal(quoted)
	}
}
func TestWorkPaging(t *testing.T) {
	fs := []diffFile{{Path: "large", Lines: make([]workLine, workPageSize+2)}, {Path: "binary", Lines: []workLine{}}}
	a, more := diffPage(fs, 0)
	if !more || len(a) != 1 || len(a[0].Lines) != workPageSize {
		t.Fatal(a, more)
	}
	b, more := diffPage(fs, 1)
	if more || len(b) != 2 || len(b[0].Lines) != 2 {
		t.Fatal(b, more)
	}
	b, more = diffPage(fs, 99)
	if more || len(b) != 0 {
		t.Fatal(b, more)
	}
	lines, page, pages := filePage(strings.Repeat("x\n", 100), 1)
	if page != 1 || pages != 2 || lines[0].New != 81 || len(lines) != 21 {
		t.Fatal(lines, page, pages)
	}
	lines, _, _ = filePage(strings.Repeat("x", 100000), 0)
	if len(lines[0].Text) > workLineLimit+4 {
		t.Fatal("unbounded line")
	}
}
func TestWorkFolders(t *testing.T) {
	for _, p := range []string{"/etc", "../outside", "x/../../outside", "a\\b"} {
		if _, e := safeRelative(p); e == nil {
			t.Fatal(p)
		}
	}
	es := folderEntries([]fileEntry{{"a/b", "file"}, {"a", "directory"}, {"z", "file"}, {"../bad", "file"}}, "src")
	if len(es) != 2 || es[0].Path != "src/a" || es[0].Kind != "directory" || es[1].Path != "src/z" {
		t.Fatal(es)
	}
}
func TestWorkStatus(t *testing.T) {
	var s gitStatus
	if e := json.Unmarshal([]byte(`{"refName":"feat/work","hasWorkingTreeChanges":true,"hasUpstream":true,"aheadCount":2,"behindCount":1,"workingTree":{"insertions":9,"deletions":3,"files":[{"path":"x","insertions":9,"deletions":3}]},"pr":null}`), &s); e != nil {
		t.Fatal(e)
	}
	v := s.summary()
	if v["branch"] != "feat/work" || v["ins"] != 9 || v["ahead"] != 2 || !s.Dirty || s.Tree.Files[0].Del != 3 {
		t.Fatal(v)
	}
}

func TestWorkRPC(t *testing.T) {
	for _, action := range []string{"pull", "commit", "commit_push"} {
		t.Run(action, func(t *testing.T) {
			calls := []string{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/auth/websocket-ticket" {
					fmt.Fprint(w, `{"ticket":"test"}`)
					return
				}
				ws, e := websocket.Accept(w, r, nil)
				if e != nil {
					t.Error(e)
					return
				}
				defer ws.CloseNow()
				ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
				defer cancel()
				_, b, e := ws.Read(ctx)
				if e != nil {
					t.Error(e)
					return
				}
				var q struct {
					Tag     string
					Payload map[string]any
				}
				json.Unmarshal(b, &q)
				calls = append(calls, q.Tag)
				if q.Payload["cwd"] != "/scratch" {
					t.Errorf("cwd: %s", b)
				}
				if q.Tag == "git.runStackedAction" {
					if q.Payload["action"] != action || q.Payload["actionId"] == "" {
						t.Errorf("action payload: %s", b)
					}
					if _, ok := q.Payload["commitMessage"]; ok {
						t.Error("empty message must be omitted")
					}
					ws.Write(ctx, websocket.MessageText, []byte(`{"_tag":"Chunk","requestId":"1","values":[{"kind":"phase_started","label":"Committing..."}]}`))
					_, ack, e := ws.Read(ctx)
					if e != nil || !strings.Contains(string(ack), `"Ack"`) {
						t.Errorf("missing ack: %s %v", ack, e)
					}
				}
				value := `{}`
				if q.Tag == "vcs.refreshStatus" {
					value = `{"refName":"main","workingTree":{"files":[]}}`
				}
				ws.Write(ctx, websocket.MessageText, []byte(`{"_tag":"Exit","requestId":"1","exit":{"_tag":"Success","value":`+value+`}}`))
				ws.Close(websocket.StatusNormalClosure, "")
			}))
			defer srv.Close()
			c := newClient(config{URL: srv.URL})
			c.protocol.Store(2)
			var progress []map[string]any
			a := newApp(c, func(typ uint32, v any) {
				if typ == outGitProgress {
					progress = append(progress, v.(map[string]any))
				}
			})
			a.chatID = "chat"
			a.view = "work"
			root := "/scratch"
			a.shell = &shell{Threads: []threadHead{{ID: "chat", WorktreePath: &root}}}
			a.shellAt = time.Now()
			if e := a.gitAction("chat", action, ""); e != nil {
				t.Fatal(e)
			}
			if len(calls) != 2 || calls[1] != "vcs.refreshStatus" {
				t.Fatal(calls)
			}
			if len(progress) < 2 || progress[len(progress)-1]["done"] != true {
				t.Fatal(progress)
			}
			if action != "pull" && progress[1]["text"] != "Committing..." {
				t.Fatal(progress)
			}
			if e := a.gitAction("chat", "erase", ""); e == nil {
				t.Fatal("unknown action accepted")
			}
		})
	}
}

func TestWorkTurnsAndStale(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"projection":{"runs":[{"ordinal":4}],"checkpoints":[{"appRunOrdinal":1,"status":"ready"},{"appRunOrdinal":3,"status":"ready"},{"appRunOrdinal":4,"status":"pending"}]}}`)
	}))
	defer srv.Close()
	c := newClient(config{URL: srv.URL})
	c.protocol.Store(2)
	a := newApp(c, func(uint32, any) { t.Fatal("stale output") })
	n, e := a.workTurns("chat")
	if e != nil || n != 3 {
		t.Fatal(n, e)
	}
	a.chatID = "new"
	a.view = "work"
	a.workEmit("old", outDiff, nil)
	a.work.gitAt, a.work.gitID = time.Now(), "new"
	a.tickGit("new") // No call within the 30-second window.
}

func TestGitDuePerChat(t *testing.T) {
	a := newApp(newClient(config{URL: "http://127.0.0.1:1"}), func(uint32, any) {})
	if !a.gitDue("one") {
		t.Fatal("the first reading of a chat is due")
	}
	if a.gitDue("one") {
		t.Fatal("the same chat is not due again within 30 seconds")
	}
	if !a.gitDue("two") {
		t.Fatal("another chat is due at once")
	}
	a.work.gitAt = time.Now().Add(-31 * time.Second)
	if !a.gitDue("two") {
		t.Fatal("due again after 30 seconds")
	}
}
