package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// Opt-in only, against a live T3: T3_TERMINAL_PROBE=1, T3_TERMINAL_THREAD=<a throwaway chat's id> and
// T3_TERMINAL_CWD=<its project folder>; it attaches to that chat's terminal (and clears it with T3_TERMINAL_ACTIONS=1).
func TestTerminalLiveProbe(t *testing.T) {
	thread, cwd := os.Getenv("T3_TERMINAL_THREAD"), os.Getenv("T3_TERMINAL_CWD")
	if os.Getenv("T3_TERMINAL_PROBE") != "1" || thread == "" || cwd == "" {
		t.Skip("live probe disabled")
	}
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	c := newClient(cfg)
	c.protocol.Store(2)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	go func() {
		time.Sleep(time.Second)
		if os.Getenv("T3_TERMINAL_ACTIONS") == "1" {
			for _, action := range []string{"clear"} { // Restart is close + attach (terminal.go), tried in the emulator
				err := c.rpc("terminal."+action, map[string]any{"threadId": thread, "terminalId": "term-1", "cwd": cwd, "cols": 80, "rows": 35}, nil)
				t.Logf("%s: %v", action, err)
				if err != nil {
					t.Error(err)
				}
				time.Sleep(time.Second)
			}
		}
		for _, data := range []string{"e", "c", "h", "o", " ", "h", "e", "l", "l", "o", "\r", "pwd\r", "ls\r"} {
			start := time.Now()
			err := c.rpc("terminal.write", map[string]any{"threadId": thread, "terminalId": "term-1", "data": data}, nil)
			t.Logf("write latency %s error %v", time.Since(start), err)
		}
	}()
	err = c.stream(ctx, "terminal.attach", map[string]any{"threadId": thread, "terminalId": "term-1", "cwd": cwd, "cols": 100, "rows": 35}, func(v json.RawMessage) error { t.Log(string(v)); return nil })
	if err != nil && ctx.Err() == nil {
		t.Fatal(err)
	}
}

func TestTerminalANSIAndEvents(t *testing.T) {
	sample, err := os.ReadFile("testdata/terminal/ansi.txt")
	if err != nil {
		t.Fatal(err)
	}
	d := newTerminalDisplay(20, 4)
	raw, _ := json.Marshal(map[string]any{"type": "snapshot", "snapshot": map[string]any{"history": string(sample), "status": "running", "cwd": "/work"}})
	if err := d.event(raw); err != nil {
		t.Fatal(err)
	}
	s := d.screen()
	if s.Rows[0] != "echo hello          " || s.Rows[1] != "hello               " || s.Rows[2] != "user$               " || s.CursorRow != 2 || s.CursorCol != 6 || s.Cwd != "/work" {
		t.Fatalf("%+v", s)
	}
	if err := d.event(json.RawMessage(`{"type":"output","data":"abc\r\u001b[2Kok"}`)); err != nil {
		t.Fatal(err)
	}
	if d.screen().Rows[2] != "ok                  " {
		t.Fatal(d.screen())
	}
	for _, kind := range []string{"exited", "closed", "restarted", "cleared", "activity"} {
		if err := d.event(json.RawMessage(`{"type":"` + kind + `"}`)); err != nil {
			t.Fatal(err)
		}
	}
	if d.screen().Rows[0] != "                    " {
		t.Fatal("clear left text")
	}
	if d.event(json.RawMessage(`{"type":"error","message":"failed"}`)) == nil {
		t.Fatal("missing error")
	}
	if d.event(json.RawMessage(`{`)) == nil {
		t.Fatal("invalid event accepted")
	}
}
func TestTerminalThrottle(t *testing.T) {
	d := newTerminalDisplay(10, 2)
	now := time.Now()
	if _, ok := d.frame(now); !ok {
		t.Fatal("initial frame")
	}
	_ = d.event(json.RawMessage(`{"type":"output","data":"a"}`))
	if _, ok := d.frame(now.Add(399 * time.Millisecond)); ok {
		t.Fatal("early redraw")
	}
	if _, ok := d.frame(now.Add(400 * time.Millisecond)); !ok {
		t.Fatal("lost trailing update")
	}
	if _, ok := d.frame(now.Add(time.Second)); ok {
		t.Fatal("unchanged redraw")
	}
	_ = d.event(json.RawMessage(`{"type":"output","data":"\u001b[31m"}`))
	if _, ok := d.frame(now.Add(2 * time.Second)); ok {
		t.Fatal("invisible ANSI redraw")
	}
}

func TestTerminalPaletteRuns(t *testing.T) {
	d := newTerminalDisplay(12, 2)
	_, _ = d.vt.Write([]byte("\x1b[31mR\x1b[1;32mG\x1b[33mY\x1b[34mB\x1b[35mM\x1b[7mI"))
	runs := d.screen().Runs[0]
	if len(runs) < 6 {
		t.Fatalf("runs: %+v", runs)
	}
	for i, want := range []string{"red", "green", "amber", "blue", "ink", "ink"} {
		if runs[i].FG != want {
			t.Fatalf("run %d: %+v", i, runs[i])
		}
	}
	if runs[0].B || !runs[1].B || !runs[5].Inv {
		t.Fatalf("attributes: %+v", runs)
	}
}

func TestTerminalWireRowsAreRuns(t *testing.T) {
	d := newTerminalDisplay(2, 1)
	_, _ = d.vt.Write([]byte("a"))
	raw, err := json.Marshal(d.screen())
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Rows [][]terminalRun `json:"rows"`
	}
	if err = json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	if len(wire.Rows) != 1 || wire.Rows[0][0].T != "a " {
		t.Fatalf("%s", raw)
	}
}
