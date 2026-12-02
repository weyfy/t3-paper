// Command demo is a stand-in for a T3 Code server with invented chats: enough of T3's protocol v2 for every
// page of T3 Paper. It runs no agent. For trying the app in the emulator without a T3 server and for the
// README's screenshots (`./build.sh demo`, `tools/emulate.sh demo`). All text and names in it are made up.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type obj = map[string]any

type server struct {
	mu      sync.Mutex
	start   time.Time
	heads   []obj          // the chat list, newest first
	threads map[string]obj // projections by chat id
	seq     int
	term    string // the terminal's history
}

func main() {
	addr := flag.String("addr", "127.0.0.1:37730", "listen address")
	flag.Parse()
	s := newServer(time.Now())
	log.Printf("T3 Paper demo server on http://%s (any bearer token; invented chats; no agent runs)", *addr)
	log.Fatal(http.ListenAndServe(*addr, s))
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if p != "/ws" && !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		http.Error(w, "missing bearer token", http.StatusUnauthorized)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case p == "/api/orchestration/shell":
		s.seq++
		writeJSON(w, obj{"schemaVersion": 2, "snapshotSequence": s.seq, "projects": projects, "archivedThreads": []any{}, "threads": s.heads})
	case p == "/api/auth/websocket-ticket":
		writeJSON(w, obj{"ticket": "demo"})
	case strings.HasPrefix(p, "/api/orchestration/threads/") && !strings.HasSuffix(p, "/bounded"):
		id := strings.TrimPrefix(p, "/api/orchestration/threads/")
		if s.head(id) == nil {
			http.Error(w, "chat not found", http.StatusNotFound)
			return
		}
		s.seq++
		writeJSON(w, obj{"snapshotSequence": s.seq, "projection": s.projection(id)})
	case p == "/ws":
		s.mu.Unlock()
		s.socket(w, r)
		s.mu.Lock()
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *server) head(id string) obj {
	for _, h := range s.heads {
		if h["id"] == id {
			return h
		}
	}
	return nil
}

// projection: the chat with its messages; a chat without a prepared one gets a short exchange from its title.
func (s *server) projection(id string) obj {
	if p, ok := s.threads[id]; ok {
		p["thread"] = s.head(id)
		return p
	}
	h := s.head(id)
	at, _ := h["updatedAt"].(string)
	run := "run-" + id
	p := obj{"thread": h, "messages": []any{}, "runtimeRequests": []any{}, "turnItems": []any{}, "checkpoints": []any{},
		"runs": []any{obj{"id": run, "ordinal": 1, "status": "completed", "requestedAt": at, "startedAt": at, "completedAt": at}},
		"visibleTurnItems": []any{
			visible(0, id, obj{"id": id + "-u", "type": "user_message", "runId": run, "text": fmt.Sprint(h["title"], "."), "startedAt": at}),
			visible(1, id, obj{"id": id + "-a", "type": "assistant_message", "runId": run, "text": "Done. This is a chat of the demo server: its text is invented and no agent runs behind it.", "startedAt": at}),
		}}
	s.threads[id] = p
	return p
}

func visible(pos int, thread string, item obj) obj {
	return obj{"position": pos, "visibility": "local", "sourceThreadId": thread, "sourceItemId": item["id"], "item": item}
}

// ---- WebSocket RPC (Effect RPC frames, as T3 sends them) ----

func (s *server) socket(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true, CompressionMode: websocket.CompressionContextTakeover})
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ctx := r.Context()
	send := func(v any) error {
		b, _ := json.Marshal(v)
		return ws.Write(ctx, websocket.MessageText, b)
	}
	for {
		_, b, err := ws.Read(ctx)
		if err != nil {
			return
		}
		var m struct {
			Tag     string `json:"_tag"`
			ID      string `json:"id"`
			Method  string `json:"tag"`
			Payload obj    `json:"payload"`
		}
		if json.Unmarshal(b, &m) != nil || m.Tag != "Request" {
			continue
		}
		if m.Method == "terminal.attach" {
			s.mu.Lock()
			history := s.term
			s.mu.Unlock()
			cwd, _ := m.Payload["cwd"].(string)
			_ = send(obj{"_tag": "Chunk", "requestId": m.ID, "values": []any{obj{"type": "snapshot", "snapshot": obj{"history": history, "status": "running", "cwd": cwd}}}})
			s.follow(ctx, len(history), func(out string) error {
				return send(obj{"_tag": "Chunk", "requestId": m.ID, "values": []any{obj{"type": "output", "data": out}}})
			})
			return
		}
		s.mu.Lock()
		value, fail := s.call(m.Method, m.Payload)
		s.mu.Unlock()
		exit := obj{"_tag": "Success", "value": value}
		if fail != "" {
			exit = obj{"_tag": "Failure", "cause": obj{"message": fail}}
		}
		if send(obj{"_tag": "Exit", "requestId": m.ID, "exit": exit}) != nil {
			return
		}
	}
}

// follow sends what is typed into the terminal after the snapshot, until the client leaves.
func (s *server) follow(ctx context.Context, from int, out func(string) error) {
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.mu.Lock()
			text := s.term
			s.mu.Unlock()
			if len(text) < from {
				from = 0
			}
			if len(text) > from {
				if out(text[from:]) != nil {
					return
				}
				from = len(text)
			}
		}
	}
}

func (s *server) call(method string, p obj) (any, string) {
	str := func(k string) string { v, _ := p[k].(string); return v }
	switch method {
	case "server.getConfig":
		return config(time.Now()), ""
	case "orchestration.dispatchCommand":
		return s.command(p)
	case "vcs.refreshStatus":
		return gitStatus, ""
	case "orchestration.getFullThreadDiff", "orchestration.getTurnDiff":
		return obj{"diff": patch}, ""
	case "projects.listEntries":
		return obj{"entries": entries(str("cwd")), "truncated": false}, ""
	case "projects.readFile":
		if text, ok := files[str("relativePath")]; ok {
			return obj{"contents": text, "truncated": false}, ""
		}
		return nil, "the demo server has no such file"
	case "terminal.write":
		// A shell that echoes: enough to try the keyboard and the key bar.
		data := strings.ReplaceAll(str("data"), "\r", "\r\n(the demo server runs no commands)\r\n$ ")
		s.term += data
		return obj{}, ""
	case "terminal.clear":
		s.term = "$ "
		return obj{}, ""
	case "terminal.close", "terminal.resize", "vcs.pull", "git.runStackedAction":
		return obj{}, ""
	}
	return nil, "the demo server does not know " + method
}

// command applies what the tablet sends, so the screen answers: a message gets a reply, an approval or an
// answer closes its card, a stop ends the turn, a new chat appears in the list, the chat menu pins, settles,
// renames and removes.
func (s *server) command(c obj) (any, string) {
	id, _ := c["threadId"].(string)
	now := time.Now().UTC().Format(time.RFC3339)
	h := s.head(id)
	if c["type"] == "thread.create" {
		h = obj{"id": id, "title": c["title"], "projectId": c["projectId"], "status": "idle", "createdAt": now, "updatedAt": now,
			"modelSelection": c["modelSelection"], "runtimeMode": c["runtimeMode"], "interactionMode": c["interactionMode"]}
		s.heads = append([]obj{h}, s.heads...)
		s.threads[id] = obj{"runs": []any{}, "messages": []any{}, "runtimeRequests": []any{}, "turnItems": []any{}, "checkpoints": []any{}, "visibleTurnItems": []any{}}
		return obj{"sequence": s.seq}, ""
	}
	if h == nil {
		return nil, "chat not found"
	}
	p := s.projection(id)
	h["updatedAt"] = now
	switch c["type"] {
	case "message.dispatch":
		items, _ := p["visibleTurnItems"].([]any)
		runs, _ := p["runs"].([]any)
		run := fmt.Sprintf("run-%s-%d", id, len(runs)+1)
		p["runs"] = append(runs, obj{"id": run, "ordinal": len(runs) + 1, "status": "completed", "requestedAt": now, "startedAt": now, "completedAt": now})
		p["visibleTurnItems"] = append(items,
			visible(len(items), id, obj{"id": fmt.Sprint(c["messageId"]), "type": "user_message", "runId": run, "text": c["text"], "startedAt": now}),
			visible(len(items)+1, id, obj{"id": fmt.Sprint(c["messageId"], "-a"), "type": "assistant_message", "runId": run, "text": "The demo server keeps your message but runs no agent. Connect the app to your own T3 Code server for real answers.", "startedAt": now}))
		h["latestUserMessageAt"], h["latestRunId"] = now, run
	case "runtime-request.respond":
		for _, r := range p["runtimeRequests"].([]any) {
			if r := r.(obj); r["id"] == c["requestId"] {
				r["status"] = "resolved"
			}
		}
		delete(h, "pendingRuntimeRequest")
		for _, r := range p["runs"].([]any) {
			if r := r.(obj); r["status"] == "running" {
				r["status"], r["completedAt"] = "completed", now
			}
		}
		h["status"] = "completed"
		delete(h, "activityRunStatus")
		delete(h, "activeRunId")
	case "thread.stop":
		for _, r := range p["runs"].([]any) {
			if r := r.(obj); r["status"] == "running" {
				r["status"], r["completedAt"] = "interrupted", now
			}
		}
		h["status"] = "interrupted"
		delete(h, "activityRunStatus")
		delete(h, "activeRunId")
	case "thread.pin":
		h["pinnedAt"] = now
	case "thread.unpin":
		delete(h, "pinnedAt")
	case "thread.settle":
		h["settledOverride"], h["settledAt"] = "settled", now
	case "thread.unsettle":
		delete(h, "settledOverride")
		delete(h, "settledAt")
	case "thread.metadata.update":
		if title, _ := c["title"].(string); title != "" {
			h["title"] = title
		}
	case "thread.archive", "thread.delete":
		for i, other := range s.heads {
			if other["id"] == id {
				s.heads = append(s.heads[:i:i], s.heads[i+1:]...)
				break
			}
		}
		delete(s.threads, id)
	case "thread.runtime-mode.set":
		h["runtimeMode"] = c["runtimeMode"]
	case "thread.interaction-mode.set":
		h["interactionMode"] = c["interactionMode"]
	}
	return obj{"sequence": s.seq}, ""
}

// entries: the files under cwd, as T3 lists them (recursive, paths relative to cwd).
func entries(cwd string) []obj {
	rel := strings.TrimPrefix(strings.TrimPrefix(path.Clean(cwd), root), "/")
	out := []obj{}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if rel == "" {
			out = append(out, obj{"path": name, "kind": "file"})
		} else if strings.HasPrefix(name, rel+"/") {
			out = append(out, obj{"path": strings.TrimPrefix(name, rel+"/"), "kind": "file"})
		}
	}
	return out
}
