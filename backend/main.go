// T3 Paper backend: the AppLoad helper of the T3 Paper app. It does all networking and JSON work for
// the QML screen, so xochitl's own JavaScript engine never parses T3's 3.5 MB chat list.
// It polls only what is on screen and exits when the app closes.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Frontend -> backend.
const (
	inSwitchServer   = 27 // {name}
	inReady          = 1  // {}
	inShowChats      = 2  // {settled}
	inOpenChat       = 3  // {id}
	inCloseChat      = 4  // {}
	inSend           = 5  // {text}
	inStop           = 6  // {}
	inApprove        = 7  // {requestId, decision}
	inAnswer         = 8  // {requestId, answers}
	inProjects       = 9  // {}
	inNewChat        = 10 // {projectId, text, instance, slug, effort}; no instance = the project's model
	inEarlier        = 11 // {}
	inRefresh        = 12 // {}
	inMove           = 13 // {id, afterId}: a chat dragged in the open list; afterId "" = the top
	inAction         = 14 // {id, action, title}: the long-press menu (move.go: chatActions)
	inLight          = 15 // {percent}: set the frontlight (light.go)
	inTerminalOpen   = 16 // {cols, rows}: attach or resize
	inTerminalWrite  = 17 // {data}
	inTerminalLeave  = 18 // {}
	inTerminalAction = 19 // {what: restart|clear}
	inOpenWork       = 20 // {}
	inWorkDiff       = 21 // {turn}
	inWorkFolder     = 22 // {path}
	inWorkFile       = 23 // {path, page}
	inWorkAction     = 24 // {action, message}
	inWorkMore       = 25 // {page}
	inMode           = 26 // {interactionMode} or {runtimeMode}: the composer's Plan/Build and access switch
	inIdle           = 28 // {idle}: no touch for a while; pause all fetching (idle.go)
)

// Backend -> frontend.
const (
	outServers        = 119 // {items, active}
	outStatus         = 101 // {state: ok|offline|setup, text}
	outChats          = 102 // {settled, items, settledCount}
	outChat           = 103 // chatView
	outProjects       = 104 // {items}
	outNotice         = 105 // {text, error}
	outSent           = 106 // {}
	outOpened         = 107 // {id}
	outUsage          = 108 // {groups}: plan usage (usage.go)
	outModels         = 109 // {items}: models a new chat can use (models.go)
	outLight          = 110 // {available, percent}: the frontlight (light.go)
	outClock          = 111 // {time, date}: once a minute (light.go)
	outTerminal       = 112 // {rows, cursorRow, cursorCol, status, cwd}
	outTerminalNotice = 113 // {text, error}
	outDiff           = 114 // {turns, turn, files, more, page}
	outFolder         = 115 // {path, entries, truncated}
	outFile           = 116 // {path, lines, page, pages, truncated}
	outGit            = 117 // {branch, dirty, ins, del, ahead, behind, upstream, files}
	outGitProgress    = 118 // {text, error, done}
)

const (
	pageSize     = 20
	settledShown = 40
)

type config struct {
	Servers []serverEntry `json:"servers,omitempty"`
	URL     string        `json:"url"`
	Token   string        `json:"token"`
	TZ      string        `json:"tz"` // the clock's zone, e.g. "Europe/Berlin"; empty = the tablet's own
}

func configPath() string {
	if p := os.Getenv("T3PAPER_CONFIG"); p != "" {
		return p
	}
	return "/home/root/.config/" + appID() + "/config.json"
}

// appID is the AppLoad app folder this helper runs from (<id>/backend/entry), so one build can be
// installed twice under different ids, each with its own settings file (README, A second app).
func appID() string {
	if exe, err := os.Executable(); err == nil {
		if id := filepath.Base(filepath.Dir(filepath.Dir(exe))); id != "" && id != "." && id != "/" {
			return id
		}
	}
	return "t3paper"
}

func loadConfig() (config, error) {
	return readConfig(configPath())
}

type app struct {
	ctx      context.Context
	cancel   context.CancelFunc
	onShell  func(*shell, error)
	terminal *terminalSession
	c        *client
	out      func(typ uint32, v any)

	work      workState
	mu        sync.Mutex
	view      string // chats | chat
	settled   bool
	chatID    string
	limit     int
	head      *threadHead // of the open chat, from its last fetch
	shell     *shell
	shellAt   time.Time
	sent      map[uint32]string // last body per type, to skip unchanged redraws (e-ink)
	fastUntil time.Time
	failures  int
	usageAt   time.Time   // last plan-usage fetch started; zero = fetch now
	models    []modelItem // from the same server config; nil until fetched
	tz        string      // the clock's zone from the settings file
	chat      chatCache   // the open chat's last full fetch (chatcache.go)
	wake      chan struct{}
}

func newApp(c *client, out func(uint32, any)) *app {
	ctx, cancel := context.WithCancel(context.Background())
	return &app{ctx: ctx, cancel: cancel, c: c, out: out, view: "chats", limit: pageSize, sent: map[uint32]string{}, wake: make(chan struct{}, 1)}
}

func (a *app) poke() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// emit sends v unless it equals what was last sent with that type (force skips the check).
func (a *app) emit(typ uint32, v any, force bool) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	a.mu.Lock()
	same := a.sent[typ] == string(b)
	a.sent[typ] = string(b)
	a.mu.Unlock()
	if !same || force {
		a.out(typ, json.RawMessage(b))
	}
}

func (a *app) notice(text string, isErr bool) {
	a.out(outNotice, map[string]any{"text": text, "error": isErr})
}

func friendly(err error) string {
	var he *httpError
	var ne net.Error
	switch {
	case errors.As(err, &he) && (he.status == 401 || he.status == 403):
		return "T3 refused the tablet's key. A new key is needed (see README)."
	case errors.As(err, &he):
		return clip(he.Error(), 200)
	case errors.As(err, &ne) && ne.Timeout():
		return "T3 does not answer (timeout). Is the tablet on the home Wi-Fi?"
	case strings.Contains(err.Error(), "connection refused"):
		return "T3 is not running at the address in the settings."
	case strings.Contains(err.Error(), "no route") || strings.Contains(err.Error(), "unreachable") || strings.Contains(err.Error(), "dial"):
		return "No network to T3. Is the tablet on the home Wi-Fi?"
	}
	return clip(err.Error(), 200)
}

func (a *app) getShell(maxAge time.Duration) (*shell, error) {
	a.mu.Lock()
	s, at := a.shell, a.shellAt
	a.mu.Unlock()
	if s != nil && time.Since(at) < maxAge {
		return s, nil
	}
	s, err := a.c.shell()
	if a.onShell != nil {
		a.onShell(s, err)
	}
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.shell, a.shellAt = s, time.Now()
	a.mu.Unlock()
	return s, nil
}

// shellWith: the cached chat list when it knows project pid and no action here has changed the list since
// (projects seldom change; a running chat used to fetch the whole list every 10 minutes for its project's name).
func (a *app) shellWith(pid string) (*shell, error) {
	a.mu.Lock()
	s, at := a.shell, a.shellAt
	a.mu.Unlock()
	if s != nil && !at.IsZero() && liveProjects(s)[pid] != nil {
		return s, nil
	}
	return a.getShell(10 * time.Minute)
}

// tick refreshes what is on screen and returns how long to wait before the next refresh.
func (a *app) tick() time.Duration {
	a.mu.Lock()
	view, id, limit, settled, fast := a.view, a.chatID, a.limit, a.settled, time.Now().Before(a.fastUntil)
	a.mu.Unlock()
	var delay time.Duration
	var err error
	if view == "chat" {
		delay, err = a.refreshChat(id, limit, fast)
		a.tickGit(id)
	} else if view == "work" {
		delay = 30 * time.Second
		a.tickGit(id)
	} else {
		delay, err = a.refreshChats(settled)
		a.refreshUsage()
	}
	a.mu.Lock()
	if err != nil {
		a.failures++
	} else {
		a.failures = 0
	}
	failures := a.failures
	a.mu.Unlock()
	if err != nil {
		if a.onShell != nil {
			a.onShell(nil, err)
		}
		a.emit(outStatus, map[string]any{"state": "offline", "text": friendly(err)}, false)
		return []time.Duration{5, 10, 20, 30}[min(failures, 4)-1] * time.Second
	}
	a.emit(outStatus, map[string]any{"state": "ok", "text": ""}, false)
	return delay
}

func (a *app) refreshChats(settled bool) (time.Duration, error) {
	var s *shell
	var err error
	if settled {
		s, err = a.getShell(0)
	} else {
		// The open chats need only T3's recent list, as T3's web app loads it: on a busy T3 about 12 KB
		// instead of 2 MB, every 30 seconds while a chat runs (battery, 2026-11-18).
		s, err = a.c.recentShell()
		if a.onShell != nil {
			a.onShell(s, err)
		}
	}
	if err != nil {
		return 0, err
	}
	// The Settled tab's count needs the whole list: at most every 15 minutes, or after an action here.
	count := -1
	if settled {
		count = settledCount(s, time.Now())
	} else if full, err := a.getShell(15 * time.Minute); err == nil {
		count = settledCount(full, time.Now())
	}
	limit := 0
	if settled {
		limit = settledShown
	}
	items := chatList(s, settled, limit, time.Now())
	a.mu.Lock()
	still := a.view == "chats" && a.settled == settled
	a.mu.Unlock()
	if still {
		a.emit(outChats, map[string]any{"settled": settled, "items": items, "settledCount": count}, false)
	}
	for _, it := range items {
		if it.State == "running" || it.State == "needs-you" {
			return 30 * time.Second, nil
		}
	}
	return 60 * time.Second, nil
}

// refreshUsage fetches plan usage in the background, at most every 5 minutes (the config is ~1 MB).
// A failure keeps the last numbers on screen; the chat list's own errors already say when T3 is away.
func (a *app) refreshUsage() {
	a.mu.Lock()
	due := time.Since(a.usageAt) > 5*time.Minute
	if due {
		a.usageAt = time.Now()
	}
	a.mu.Unlock()
	if !due {
		return
	}
	go func() {
		if _, err := a.fetchConfig(); err != nil {
			fmt.Fprintln(os.Stderr, "usage:", err)
		}
	}()
}

// fetchConfig reads T3's server config once for both plan usage and the model list.
func (a *app) fetchConfig() ([]modelItem, error) {
	cfg, err := a.c.usageConfig()
	if err != nil {
		return nil, err
	}
	models := modelList(cfg)
	a.mu.Lock()
	a.models, a.usageAt = models, time.Now()
	a.mu.Unlock()
	a.emit(outUsage, map[string]any{"groups": usageView(cfg, time.Now())}, false)
	a.emit(outModels, map[string]any{"items": models}, false)
	return models, nil
}

// modelsNow: the model list, fetched now if the helper has none yet.
func (a *app) modelsNow() ([]modelItem, error) {
	a.mu.Lock()
	models := a.models
	a.mu.Unlock()
	if models != nil {
		return models, nil
	}
	return a.fetchConfig()
}

func (a *app) refreshChat(id string, limit int, fast bool) (time.Duration, error) {
	t, s, mark, err := a.cachedChat(id, fast)
	if err != nil {
		return 0, err
	}
	fetched := t == nil
	if fetched {
		if t, err = a.c.liveThread(id); err != nil { // the newest part only, when the chat was fetched whole before
			return 0, err
		}
	}
	if s == nil {
		if s, err = a.shellWith(t.ProjectID); err != nil { // for the project's name (v1: also the pin state)
			return 0, err
		}
	}
	// Copy the shell before updating the open chat's count; cached readers may share it.
	updated := *s
	updated.Threads = append([]threadHead(nil), s.Threads...)
	for i := range updated.Threads {
		if updated.Threads[i].ID == id {
			updated.Threads[i] = t.threadHead
		}
	}
	if a.onShell != nil {
		a.onShell(&updated, nil)
	}
	title := ""
	if p := liveProjects(s)[t.ProjectID]; p != nil {
		title = p.Title
	}
	v := buildChat(t, title, limit, time.Now())
	// Pin and settle buttons: the section as the chat list shows it. On v2 the chat's own head carries
	// pin, settle and snooze, fresher than the cached list.
	if a.c.protocol.Load() == 2 {
		v.Pinned, v.Section = t.PinnedAt != nil, sectionOf(&t.threadHead, time.Now())
	} else {
		for i := range s.Threads {
			if s.Threads[i].ID == id {
				v.Pinned, v.Section = s.Threads[i].PinnedAt != nil, sectionOf(&s.Threads[i], time.Now())
			}
		}
	}
	a.mu.Lock()
	if fetched {
		a.chat = chatCache{id: id, t: t, mark: mark, at: time.Now(), running: fast || v.State == "running"}
	}
	v.Model = modelLabel(a.models, t.ModelSelection) // the cached list only; the chat page polls every few seconds
	still := a.view == "chat" && a.chatID == id
	if still {
		h := t.threadHead
		a.head = &h
	}
	a.mu.Unlock()
	if still {
		a.emit(outChat, v, false)
	}
	switch {
	case fast:
		return 2 * time.Second, nil
	case v.State == "running":
		return 3 * time.Second, nil
	}
	return 15 * time.Second, nil
}

func (a *app) loop(quit <-chan struct{}) {
	for {
		select {
		case <-quit:
			return
		default:
		}
		d := time.Hour // paused (idle.go): wait for the touch that pokes
		if !idle.Load() {
			d = a.tick()
		}
		select {
		case <-quit:
			return
		case <-a.wake:
		case <-time.After(d):
		}
	}
}

// act runs a T3 command off the message loop, then refreshes quickly to show its effect.
func (a *app) act(what string, f func() error, after func()) {
	go func() {
		if err := f(); err != nil {
			a.notice(what+" failed: "+friendly(err), true)
			return
		}
		if after != nil {
			after()
		}
		a.mu.Lock()
		a.fastUntil = time.Now().Add(20 * time.Second)
		a.mu.Unlock()
		a.poke()
	}()
}

func (a *app) handle(typ uint32, body string) {
	if typ >= inOpenWork && typ <= inWorkMore {
		a.handleWork(typ, body)
		return
	}
	var m struct {
		ID        string         `json:"id"`
		Settled   bool           `json:"settled"`
		Text      string         `json:"text"`
		RequestID string         `json:"requestId"`
		Decision  string         `json:"decision"`
		Answers   map[string]any `json:"answers"`
		ProjectID string         `json:"projectId"`
		AfterID   string         `json:"afterId"`
		Action    string         `json:"action"`
		Title     string         `json:"title"`
		Instance  string         `json:"instance"`
		Slug      string         `json:"slug"`
		Effort    string         `json:"effort"`
		Cols      int            `json:"cols"`
		Rows      int            `json:"rows"`
		Data      string         `json:"data"`
		What      string         `json:"what"`
		Percent   int            `json:"percent"`
		Interact  string         `json:"interactionMode"`
		Runtime   string         `json:"runtimeMode"`
		Idle      bool           `json:"idle"`
	}
	_ = json.Unmarshal([]byte(body), &m)
	a.mu.Lock()
	chatID, head := a.chatID, a.head
	a.mu.Unlock()
	switch typ {
	case inReady, inRefresh:
		a.mu.Lock()
		a.sent = map[uint32]string{}
		a.shellAt = time.Time{}
		a.usageAt = time.Time{}
		a.mu.Unlock()
		a.emit(outLight, readLight(), false)
		a.emit(outClock, clockView(time.Now(), clockZone(a.tz)), false)
		a.poke()
	case inIdle:
		a.setIdle(m.Idle)
	case inTerminalOpen:
		a.openTerminal(m.Cols, m.Rows)
	case inTerminalWrite:
		a.terminalCommand(terminalCommand{what: "write", data: m.Data})
	case inTerminalLeave:
		a.leaveTerminal()
	case inTerminalAction:
		if m.What == "restart" || m.What == "clear" {
			a.terminalCommand(terminalCommand{what: m.What})
		}
	case inLight:
		l, err := setLight(m.Percent)
		if err != nil {
			a.notice(err.Error(), true)
		}
		a.emit(outLight, l, true)
	case inShowChats:
		a.leaveTerminal()
		a.mu.Lock()
		a.view, a.settled, a.chatID, a.head = "chats", m.Settled, "", nil
		delete(a.sent, outChats)
		a.mu.Unlock()
		a.poke()
	case inOpenChat:
		a.leaveTerminal()
		a.mu.Lock()
		a.view, a.chatID, a.limit, a.head = "chat", m.ID, pageSize, nil
		delete(a.sent, outChat)
		a.mu.Unlock()
		a.poke()
	case inCloseChat:
		a.handle(inShowChats, `{"settled":false}`)
	case inEarlier:
		a.mu.Lock()
		a.limit += pageSize
		a.mu.Unlock()
		a.poke()
	case inSend:
		text := strings.TrimSpace(m.Text)
		if text == "" || head == nil {
			return
		}
		h := *head
		a.act("Sending", func() error { return a.c.startTurn(&h, text) }, func() { a.out(outSent, map[string]any{}) })
	case inStop:
		if head == nil {
			return
		}
		turn := ""
		if head.LatestTurn != nil {
			turn = head.LatestTurn.TurnID
		}
		a.act("Stop", func() error { return a.c.interrupt(chatID, turn) }, nil)
	case inApprove:
		if !approvalDecisions[m.Decision] || m.RequestID == "" {
			return
		}
		a.act("Answer", func() error { return a.c.respondApproval(chatID, m.RequestID, m.Decision) }, nil)
	case inAnswer:
		if m.RequestID == "" || len(m.Answers) == 0 {
			return
		}
		a.act("Answer", func() error { return a.c.respondUserInput(chatID, m.RequestID, m.Answers) }, nil)
	case inMode:
		if chatID == "" {
			return
		}
		cmd, err := modeCmd(chatID, m.Interact, m.Runtime)
		if err != nil {
			a.notice(err.Error(), true)
			return
		}
		a.act("Mode", func() error { return a.c.dispatch(cmd) }, nil)
	case inMove:
		a.act("Move", func() error {
			s, err := a.getShell(0) // the list as it is now, not as it was on screen
			if err != nil {
				return err
			}
			cmds, err := planMove(s, time.Now(), m.ID, m.AfterID)
			for _, c := range cmds {
				if err == nil {
					err = a.c.dispatch(c)
				}
			}
			a.mu.Lock()
			a.shellAt = time.Time{}
			a.mu.Unlock()
			return err
		}, nil)
	case inAction:
		c, err := actionCmd(m.ID, m.Action, strings.TrimSpace(m.Title))
		if err != nil {
			a.notice(err.Error(), true)
			return
		}
		a.act(actionNames[m.Action], func() error {
			err := a.c.dispatch(c)
			a.mu.Lock()
			a.shellAt = time.Time{}
			a.mu.Unlock()
			return err
		}, nil)
	case inProjects:
		go func() {
			s, err := a.getShell(time.Minute)
			if err != nil {
				a.notice(friendly(err), true)
				return
			}
			a.emit(outProjects, map[string]any{"items": projectList(s)}, true)
			a.mu.Lock()
			models := a.models
			a.mu.Unlock()
			if models != nil {
				a.emit(outModels, map[string]any{"items": models}, true)
			}
			if _, err := a.fetchConfig(); err != nil && models == nil {
				fmt.Fprintln(os.Stderr, "models:", err)
				a.emit(outModels, map[string]any{"items": []modelItem{}}, true)
			}
		}()
	case inNewChat:
		text := strings.TrimSpace(m.Text)
		if text == "" || m.ProjectID == "" {
			return
		}
		go func() {
			s, err := a.getShell(time.Minute)
			if err != nil {
				a.notice("New chat failed: "+friendly(err), true)
				return
			}
			model := newChatModel(s, m.ProjectID)
			if m.Instance != "" {
				models, err := a.modelsNow()
				if err == nil {
					model, err = chosenModel(models, m.Instance, m.Slug, m.Effort, model)
				}
				if err != nil {
					a.notice("New chat failed: "+friendly(err), true)
					return
				}
			}
			if model == nil {
				a.notice("That project has no model set in T3.", true)
				return
			}
			id, err := a.c.createThread(m.ProjectID, model, "full-access", "default", clip(firstLine(text), 60))
			if err == nil {
				err = a.c.startTurn(&threadHead{ID: id, RuntimeMode: "full-access", InteractionMode: "default"}, text)
			}
			if err != nil {
				a.notice("New chat failed: "+friendly(err), true)
				return
			}
			a.mu.Lock()
			a.view, a.chatID, a.limit, a.head = "chat", id, pageSize, nil
			a.fastUntil = time.Now().Add(20 * time.Second)
			a.shellAt = time.Time{}
			delete(a.sent, outChat)
			a.mu.Unlock()
			a.out(outOpened, map[string]any{"id": id})
			a.poke()
		}()
	}
}

func (a *app) stop() { a.cancel(); a.leaveTerminal() }

func main() {
	for _, arg := range os.Args[1:] {
		if arg == "--add-server" {
			os.Exit(cliAddServer(os.Args[1:]))
		}
	}
	if len(os.Args) == 3 && os.Args[1] == "--chat" {
		os.Exit(cliChat(os.Args[2]))
	}
	if len(os.Args) == 2 && os.Args[1] == "--check" {
		os.Exit(cliCheck())
	}
	if len(os.Args) != 2 || strings.HasPrefix(os.Args[1], "-") {
		fmt.Fprintln(os.Stderr, "usage: entry <appload-socket> | --check | --chat <id> | --add-server NAME PATH [--self-name NAME]")
		os.Exit(2)
	}
	c, err := dialAppLoad(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "t3paper: cannot reach AppLoad:", err)
		os.Exit(1)
	}
	out := func(typ uint32, v any) {
		b, _ := json.Marshal(v)
		if err := c.send(typ, string(b)); err != nil {
			fmt.Fprintln(os.Stderr, "t3paper: send:", err)
		}
	}
	// Messages sent before the screen's AppLoad endpoint exists are lost, so all output waits for inReady.
	cfg, cfgErr := loadConfig()
	var manager *serverManager
	if cfgErr == nil {
		manager, cfgErr = newServerManager(cfg, configPath(), out)
	}
	started := false
	quit := make(chan struct{})
	buf := make([]byte, maxPacket)
	for {
		typ, body, err := c.recv(buf)
		if err != nil || typ == msgSystemTerminate {
			close(quit)
			if manager != nil {
				manager.stop()
			}
			os.Exit(0)
		}
		switch {
		case typ > 1000: // AppLoad's own system messages (new/lost frontend)
		case cfgErr != nil:
			if typ == inReady {
				out(outStatus, map[string]any{"state": "setup", "text": cfgErr.Error()})
			}
		case !started && typ == inReady:
			started = true
			manager.start()
			go manager.pollLoop(quit)
		case started:
			manager.handle(typ, body)
		}
	}
}

// ---- command line, for checks over SSH ----

func cliCheck() int {
	cfg, e := loadConfig()
	if e != nil {
		fmt.Println("error:", e)
		return 1
	}
	servers, e := resolveServers(cfg)
	if e != nil {
		fmt.Println("error:", e)
		return 1
	}
	code := 0
	for _, s := range servers {
		host := "-"
		protocol := int32(0)
		err := s.err
		if s.c != nil {
			u, _ := url.Parse(s.c.base)
			host = u.Host
			var full *shell
			full, err = s.c.shell()
			protocol = s.c.protocol.Load()
			if err == nil {
				defer fmt.Println(s.info.Name, "active list from the recent shell:", sameActive(s.c, full))
			}
		}
		status := "ok"
		if err != nil {
			status = "error"
			code = 1
		}
		if s.c != nil {
			fmt.Printf("%s %s protocol=%d %s bytes=%d ms=%d\n", s.info.Name, host, protocol, status, s.c.shellBytes.Load(), s.c.shellMS.Load())
		} else {
			fmt.Printf("%s %s protocol=%d %s\n", s.info.Name, host, protocol, status)
		}
	}
	return code
}

// sameActive: whether the short list (recentShell) gives the same Active tab as the whole one.
func sameActive(c *client, full *shell) string {
	recent, err := c.recentShell()
	if err != nil {
		return "error: " + friendly(err)
	}
	at := time.Now()
	a, b := chatList(full, false, 0, at), chatList(recent, false, 0, at)
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) == string(jb) {
		return fmt.Sprintf("same (%d chats; whole list %d threads, recent %d)", len(a), len(full.Threads), len(recent.Threads))
	}
	return fmt.Sprintf("DIFFERENT: whole %d chats, recent %d chats", len(a), len(b))
}

func cliChat(id string) int {
	cfg, err := loadConfig()
	if err != nil {
		fmt.Println("FAIL", err)
		return 1
	}
	c := newClient(cfg)
	t, err := c.thread(id)
	if err != nil {
		fmt.Println("FAIL", friendly(err))
		return 1
	}
	v := buildChat(t, "", pageSize, time.Now())
	b, _ := json.Marshal(v)
	fmt.Printf("OK %s: state %s, %d messages shown (%d earlier), %d pending, %d bytes to the screen\n", v.Title, v.State, len(v.Messages), v.Earlier, len(v.Pending), len(b))
	return 0
}
