package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type serverEntry struct {
	Name   string `json:"name"`
	Config string `json:"config,omitempty"`
}
type serverInfo struct {
	Name    string `json:"name"`
	Active  bool   `json:"active"`
	Need    int    `json:"need"`
	Working int    `json:"working"`
	Offline bool   `json:"offline"`
}
type server struct {
	info   serverInfo
	c      *client
	err    error
	polled time.Time
}

func readConfig(path string) (config, error) {
	var c config
	b, e := os.ReadFile(path)
	if e != nil {
		return c, fmt.Errorf("cannot read settings file %s", path)
	}
	if json.Unmarshal(b, &c) != nil {
		return c, fmt.Errorf("settings file %s is not valid JSON", path)
	}
	return c, nil
}
func resolveServers(c config) ([]*server, error) {
	entries := c.Servers
	if len(entries) == 0 {
		entries = []serverEntry{{Name: "Home"}}
	}
	seen := map[string]bool{}
	result := []*server{}
	for _, entry := range entries {
		if strings.TrimSpace(entry.Name) == "" || seen[entry.Name] {
			return nil, fmt.Errorf("server names must be nonempty and unique")
		}
		seen[entry.Name] = true
		cfg := c
		var err error
		if entry.Config != "" {
			if !filepath.IsAbs(entry.Config) {
				err = fmt.Errorf("server config path must be absolute")
			} else {
				cfg, err = readConfig(entry.Config)
			}
		}
		if err == nil {
			u, e := url.Parse(cfg.URL)
			if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || cfg.Token == "" {
				err = fmt.Errorf("settings need an HTTP url and token")
			}
		}
		s := &server{info: serverInfo{Name: entry.Name, Offline: err != nil}, err: err}
		if err == nil {
			s.c = newClient(cfg)
		}
		result = append(result, s)
	}
	return result, nil
}
func atomicJSON(path string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".t3-settings-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(append(b, '\n'))
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func addServer(path, name, other, self string) error {
	if strings.TrimSpace(name) == "" || !filepath.IsAbs(other) {
		return fmt.Errorf("--add-server needs a name and absolute config path")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return fmt.Errorf("cannot read settings")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(b, &fields) != nil || fields == nil {
		return fmt.Errorf("invalid settings JSON")
	}
	var entries []map[string]json.RawMessage
	if raw, ok := fields["servers"]; ok {
		if json.Unmarshal(raw, &entries) != nil {
			return fmt.Errorf("invalid servers")
		}
	}
	rawName, _ := json.Marshal(name)
	rawPath, _ := json.Marshal(other)
	rawSelf, _ := json.Marshal(self)
	if len(entries) == 0 {
		entries = []map[string]json.RawMessage{{"name": rawSelf}}
	}
	found := false
	for _, entry := range entries {
		var entryName string
		if json.Unmarshal(entry["name"], &entryName) != nil || entryName == "" {
			return fmt.Errorf("invalid server entry")
		}
		if entryName == name {
			entry["config"] = rawPath
			found = true
		}
	}
	if !found {
		entries = append(entries, map[string]json.RawMessage{"name": rawName, "config": rawPath})
	}
	fields["servers"], _ = json.Marshal(entries)
	return atomicJSON(path, fields)
}
func cliAddServer(args []string) int {
	self := "Home"
	name, other := "", ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--self-name":
			if i+1 >= len(args) {
				return 2
			}
			i++
			self = args[i]
		case "--add-server":
			if i+2 >= len(args) {
				return 2
			}
			name, other = args[i+1], args[i+2]
			i += 2
		default:
			return 2
		}
	}
	if self == "" {
		return 2
	}
	if e := addServer(configPath(), name, other, self); e != nil {
		fmt.Println("error:", e)
		return 1
	}
	return 0
}
func serverCounts(s *shell) (need, working int) {
	for _, it := range chatList(s, false, 0, time.Now()) {
		switch it.State {
		case "needs-you":
			need++
		case "running":
			working++
		}
	}
	return
}

// A fresh app owns each selection. Its client never changes underneath asynchronous commands.
// The output gate drops late replies from retired apps, even when chat IDs match across servers.
type serverManager struct {
	mu       sync.Mutex
	servers  []*server
	active   *app
	selected *server
	quit     chan struct{}
	out      func(uint32, any)
	path, tz string
}

func newServerManager(c config, path string, out func(uint32, any)) (*serverManager, error) {
	ss, e := resolveServers(c)
	if e != nil {
		return nil, e
	}
	return &serverManager{servers: ss, path: path, tz: c.TZ, out: out}, nil
}
func (m *serverManager) statePath() string {
	return filepath.Join(filepath.Dir(m.path), "server-state.json")
}
func (m *serverManager) start() {
	var state struct {
		Active string `json:"active"`
	}
	if b, e := os.ReadFile(m.statePath()); e == nil {
		_ = json.Unmarshal(b, &state)
	}
	name := m.servers[0].info.Name
	for _, s := range m.servers {
		if s.info.Name == state.Active {
			name = state.Active
		}
	}
	m.switchTo(name, false)
}
func (m *serverManager) emitLocked() {
	items := []serverInfo{}
	active := ""
	for _, s := range m.servers {
		i := s.info
		i.Active = s == m.selected
		if i.Active {
			active = i.Name
		}
		items = append(items, i)
	}
	m.out(outServers, map[string]any{"items": items, "active": active})
}
func (m *serverManager) switchTo(name string, persist bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var s *server
	for _, v := range m.servers {
		if v.info.Name == name {
			s = v
		}
	}
	if s == nil {
		return
	}
	if s == m.selected {
		m.emitLocked()
		return
	}
	if m.active != nil {
		m.active.stop()
		close(m.quit)
	}
	m.selected = s
	m.active = nil
	m.emitLocked()
	if persist {
		if e := atomicJSON(m.statePath(), map[string]string{"active": name}); e != nil {
			m.out(outNotice, map[string]any{"text": "Could not remember the selected server.", "error": true})
		}
	}
	if s.err != nil {
		m.out(outStatus, map[string]any{"state": "offline", "text": s.err.Error()}) // not "setup": that page hides the switch, and the choice is remembered
		return
	}
	a := newApp(s.c, nil)
	m.active = a
	m.quit = make(chan struct{})
	a.tz = m.tz
	a.out = func(t uint32, v any) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.active == a {
			m.out(t, v)
		}
	}
	a.onShell = func(sh *shell, err error) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.active != a {
			return
		}
		m.updateLocked(s, sh, err)
	}
	go a.loop(m.quit)
	go a.runClock(clockZone(m.tz), m.quit)
	go a.emit(outLight, readLight(), true)
}
func (m *serverManager) updateLocked(s *server, sh *shell, err error) {
	old := s.info
	s.info.Offline = err != nil
	if err == nil {
		s.info.Need, s.info.Working = serverCounts(sh)
	}
	if old != s.info {
		m.emitLocked()
	}
}

// inactivePoll: how often the other servers' "needs you" counts are fetched (battery, 2026-11-17: every 10 minutes,
// not 2). Each fetch is the recent part of that server's chat list; a T3 without that option sends all of it
// (a busy server's: about 2 MB).
const inactivePoll = 10 * time.Minute

func (m *serverManager) pollInactive(now time.Time) {
	if idle.Load() { // paused (idle.go)
		return
	}
	for _, s := range m.servers {
		m.mu.Lock()
		due := s != m.selected && s.c != nil && (s.polled.IsZero() || now.Sub(s.polled) >= inactivePoll)
		if due {
			s.polled = now
		}
		m.mu.Unlock()
		if !due {
			continue
		}
		sh, e := s.c.recentShell() // the counts need only the active chats
		m.mu.Lock()
		if s != m.selected {
			m.updateLocked(s, sh, e)
		}
		m.mu.Unlock()
	}
}
func (m *serverManager) pollLoop(quit <-chan struct{}) {
	timer := time.NewTicker(inactivePoll)
	defer timer.Stop()
	for {
		m.pollInactive(time.Now())
		select {
		case <-quit:
			return
		case <-timer.C:
		}
	}
}
func (m *serverManager) handle(t uint32, b string) {
	if t == inSwitchServer {
		var v struct {
			Name string `json:"name"`
		}
		if json.Unmarshal([]byte(b), &v) == nil {
			m.switchTo(v.Name, true)
		}
		return
	}
	m.mu.Lock()
	a := m.active
	if t == inReady {
		m.emitLocked()
	}
	m.mu.Unlock()
	if a != nil {
		a.handle(t, b)
	}
}
func (m *serverManager) stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != nil {
		m.active.stop()
		close(m.quit)
		m.active = nil
	}
}
