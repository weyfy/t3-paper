package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestServerSettings(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "other.json")
	if e := os.WriteFile(other, []byte(`{"url":"http://work.test","token":"fake"}`), 0600); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name, body string
		count      int
		bad        bool
	}{
		{"old", `{"url":"http://home.test","token":"fake","tz":"Europe/Berlin"}`, 1, false},
		{"both", `{"url":"http://home.test","token":"fake","servers":[{"name":"Home"},{"name":"Work","config":"` + other + `"}]}`, 2, false},
		{"missing", `{"servers":[{"name":"Missing","config":"` + dir + `/absent"}]}`, 1, true},
		{"bad json", `{`, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(dir, "config.json")
			os.WriteFile(p, []byte(tc.body), 0600)
			c, e := readConfig(p)
			if e != nil {
				if !tc.bad {
					t.Fatal(e)
				}
				return
			}
			ss, e := resolveServers(c)
			if e != nil {
				t.Fatal(e)
			}
			if len(ss) != tc.count {
				t.Fatal(len(ss))
			}
			if (ss[len(ss)-1].err != nil) != tc.bad {
				t.Fatal("wrong error state")
			}
			if tc.name == "both" && (ss[0].c.base != "http://home.test" || ss[1].c.base != "http://work.test") {
				t.Fatal("wrong resolution")
			}
		})
	}
	if _, e := readConfig(filepath.Join(dir, "absent")); e == nil {
		t.Fatal("missing file accepted")
	}
	os.WriteFile(other, []byte(`{`), 0600)
	ss, e := resolveServers(config{Servers: []serverEntry{{Name: "bad", Config: other}}})
	if e != nil || ss[0].err == nil {
		t.Fatal("malformed referenced file accepted")
	}
}
func TestAddServerPreservesSettings(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(p, []byte(`{"url":"http://home.test","token":"fake","tz":"UTC","future":{"enabled":true}}`), 0644)
	for _, other := range []string{"/old/config.json", "/new/config.json"} {
		if e := addServer(p, "Work", other, "Desk"); e != nil {
			t.Fatal(e)
		}
	}
	b, _ := os.ReadFile(p)
	var fields map[string]json.RawMessage
	json.Unmarshal(b, &fields)
	if string(fields["future"]) != "{\n    \"enabled\": true\n  }" {
		var v map[string]bool
		if json.Unmarshal(fields["future"], &v) != nil || !v["enabled"] {
			t.Fatal("lost unknown field")
		}
	}
	c, e := readConfig(p)
	if e != nil || len(c.Servers) != 2 || c.Servers[0].Name != "Desk" || c.Servers[1].Config != "/new/config.json" || c.Token != "fake" || c.TZ != "UTC" {
		t.Fatal("settings changed")
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0600 {
		t.Fatal("permissions", st.Mode())
	}
}
func TestServerCountsAndPollBudget(t *testing.T) {
	raw := fixture(t, "v2-shell.json")
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.Write(raw) }))
	defer srv.Close()
	m, e := newServerManager(config{URL: srv.URL, Token: "fake", Servers: []serverEntry{{Name: "Home"}, {Name: "Work"}}}, filepath.Join(t.TempDir(), "config.json"), func(uint32, any) {})
	if e != nil {
		t.Fatal(e)
	}
	m.selected = m.servers[0]
	now := time.Now()
	m.pollInactive(now)
	m.pollInactive(now.Add(inactivePoll - time.Second))
	if calls.Load() != 1 {
		t.Fatal("too many polls", calls.Load())
	}
	if s := m.servers[1]; s.info.Need != 2 || s.info.Working != 2 || s.info.Offline {
		t.Fatalf("counts %+v", s.info)
	}
	m.pollInactive(now.Add(inactivePoll))
	if calls.Load() != 2 {
		t.Fatal("poll missing")
	}
}
func TestSwitchIsolationAndPersistence(t *testing.T) {
	raw := fixture(t, "v2-shell.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/orchestration/shell" {
			w.Write(raw)
		} else {
			http.Error(w, "unavailable", 503)
		}
	}))
	defer srv.Close()
	var mu sync.Mutex
	var late bool
	out := func(typ uint32, v any) {
		mu.Lock()
		defer mu.Unlock()
		if typ == 999 {
			late = true
		}
	}
	cfg := config{URL: srv.URL, Token: "fake", Servers: []serverEntry{{Name: "Home"}, {Name: "Work"}}}
	p := filepath.Join(t.TempDir(), "config.json")
	m, _ := newServerManager(cfg, p, out)
	m.start()
	old := m.active
	m.switchTo("Work", true)
	old.out(999, nil)
	mu.Lock()
	if late {
		t.Error("retired output leaked")
	}
	mu.Unlock()
	if old.ctx.Err() == nil || m.active.c == old.c {
		t.Fatal("old session not isolated")
	}
	m.stop()
	next, _ := newServerManager(cfg, p, out)
	next.start()
	defer next.stop()
	if next.selected.info.Name != "Work" {
		t.Fatal("selection not restored")
	}
}

func TestIndependentProtocols(t *testing.T) {
	v2 := fixture(t, "v2-shell.json")
	modern := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(v2) }))
	defer modern.Close()
	legacy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"projects":[],"threads":[]}`)) }))
	defer legacy.Close()
	p := filepath.Join(t.TempDir(), "legacy.json")
	atomicJSON(p, config{URL: legacy.URL, Token: "fake"})
	ss, e := resolveServers(config{URL: modern.URL, Token: "fake", Servers: []serverEntry{{Name: "Home"}, {Name: "Work", Config: p}}})
	if e != nil {
		t.Fatal(e)
	}
	for i, s := range ss {
		if _, e := s.c.shell(); e != nil {
			t.Fatal(e)
		}
		if got := s.c.protocol.Load(); got != int32(2-i) {
			t.Fatal("wrong protocol", got)
		}
	}
}
func TestAddServerPreservesEntryFields(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(p, []byte(`{"servers":[{"name":"Work","config":"/old","future":42}]}`), 0600)
	if e := addServer(p, "Work", "/new", "Home"); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(p)
	var v struct {
		Servers []struct {
			Future int
			Config string
		}
	}
	json.Unmarshal(b, &v)
	if len(v.Servers) != 1 || v.Servers[0].Future != 42 || v.Servers[0].Config != "/new" {
		t.Fatal("entry fields lost")
	}
}
