package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/hinshun/vt10x"
)

const terminalInterval = 400 * time.Millisecond

type terminalRun struct {
	T   string `json:"t"`
	FG  string `json:"fg"`
	B   bool   `json:"b"`
	Inv bool   `json:"inv"`
}
type terminalScreen struct {
	Runs      [][]terminalRun `json:"rows"`
	Rows      []string        `json:"textRows"`
	CursorRow int             `json:"cursorRow"`
	CursorCol int             `json:"cursorCol"`
	Status    string          `json:"status"`
	Cwd       string          `json:"cwd"`
}
type terminalEvent struct {
	Type     string `json:"type"`
	Data     string `json:"data"`
	Message  string `json:"message"`
	Snapshot struct {
		History string `json:"history"`
		Status  string `json:"status"`
		Cwd     string `json:"cwd"`
	} `json:"snapshot"`
}
type terminalCommand struct {
	what, data string
	cols, rows int
}
type terminalSession struct {
	ctx      context.Context
	cancel   context.CancelFunc
	commands chan terminalCommand
	id       string
}
type terminalDisplay struct {
	vt                vt10x.Terminal
	status, cwd, last string
	emitted           time.Time
}

func newTerminalDisplay(cols, rows int) *terminalDisplay {
	return &terminalDisplay{vt: vt10x.New(vt10x.WithSize(cols, rows)), status: "connecting"}
}
func (d *terminalDisplay) event(raw json.RawMessage) error {
	var e terminalEvent
	if err := json.Unmarshal(raw, &e); err != nil {
		return err
	}
	switch e.Type {
	case "snapshot":
		cols, rows := d.vt.Size()
		d.vt = vt10x.New(vt10x.WithSize(cols, rows))
		d.status, d.cwd = e.Snapshot.Status, e.Snapshot.Cwd
		_, _ = d.vt.Write([]byte(e.Snapshot.History))
	case "output":
		_, _ = d.vt.Write([]byte(e.Data))
	case "cleared", "restarted":
		cols, rows := d.vt.Size()
		d.vt = vt10x.New(vt10x.WithSize(cols, rows))
		if e.Type == "restarted" {
			d.status = "running"
		}
	case "exited", "closed":
		d.status = e.Type
	case "error":
		d.status = "error"
		if e.Message == "" {
			e.Message = "Terminal error"
		}
		return fmt.Errorf("%s", e.Message)
	case "activity": // No visible change.
	}
	return nil
}
func (d *terminalDisplay) screen() terminalScreen {
	cols, rows := d.vt.Size()
	s := terminalScreen{Rows: make([]string, rows), Runs: make([][]terminalRun, rows), Status: d.status, Cwd: d.cwd, CursorRow: -1, CursorCol: -1}
	for y := 0; y < rows; y++ {
		var b strings.Builder
		for x := 0; x < cols; x++ {
			cell := d.vt.Cell(x, y)
			r := cell.Char
			if r == 0 {
				r = ' '
			}
			b.WriteRune(r)
			fg := "ink"
			switch cell.FG {
			case 1, 9:
				fg = "red"
			case 2, 10:
				fg = "green"
			case 3, 11:
				fg = "amber"
			case 4, 12:
				fg = "blue"
			}
			run := terminalRun{T: string(r), FG: fg, B: cell.Mode&4 != 0, Inv: cell.Mode&1 != 0}
			line := s.Runs[y]
			if len(line) > 0 && line[len(line)-1].FG == run.FG && line[len(line)-1].B == run.B && line[len(line)-1].Inv == run.Inv {
				line[len(line)-1].T += run.T
			} else {
				line = append(line, run)
			}
			s.Runs[y] = line
		}
		s.Rows[y] = b.String()
	}
	if d.vt.CursorVisible() {
		c := d.vt.Cursor()
		s.CursorRow = c.Y
		s.CursorCol = c.X
	}
	return s
}

// Polling the visible state also suppresses non-visible ANSI changes.
func (d *terminalDisplay) frame(now time.Time) (terminalScreen, bool) {
	s := d.screen()
	b, _ := json.Marshal(s)
	if string(b) == d.last || (!d.emitted.IsZero() && now.Sub(d.emitted) < terminalInterval) {
		return s, false
	}
	d.last, d.emitted = string(b), now
	return s, true
}
func (a *app) terminalNotice(err error) {
	a.out(outTerminalNotice, map[string]any{"text": friendly(err), "error": true})
}
func (a *app) leaveTerminal() {
	a.mu.Lock()
	if a.terminal != nil {
		a.terminal.cancel()
		a.terminal = nil
	}
	a.mu.Unlock()
}

// reopenTerminal ends session s and attaches a new one for the same chat (Restart).
func (a *app) reopenTerminal(s *terminalSession, cols, rows int) {
	a.mu.Lock()
	if a.terminal != s {
		a.mu.Unlock()
		return
	}
	s.cancel()
	a.terminal = nil
	a.mu.Unlock()
	a.openTerminal(cols, rows)
}
func (a *app) terminalCommand(cmd terminalCommand) {
	a.mu.Lock()
	s := a.terminal
	a.mu.Unlock()
	if s == nil {
		return
	}
	select {
	case s.commands <- cmd:
	case <-s.ctx.Done():
	default:
		a.terminalNotice(fmt.Errorf("Terminal input queue is full; wait before typing"))
	}
}
func (a *app) openTerminal(cols, rows int) {
	cols = max(2, min(cols, 300))
	rows = max(2, min(rows, 150))
	a.mu.Lock()
	if a.terminal != nil {
		a.mu.Unlock()
		a.terminalCommand(terminalCommand{what: "resize", cols: cols, rows: rows})
		return
	}
	if a.chatID == "" {
		a.mu.Unlock()
		a.terminalNotice(errNoChat)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &terminalSession{ctx: ctx, cancel: cancel, id: a.chatID, commands: make(chan terminalCommand, 256)}
	a.terminal = s
	a.mu.Unlock()
	go a.runTerminal(s, cols, rows)
}
func (a *app) runTerminal(s *terminalSession, cols, rows int) {
	defer func() {
		s.cancel()
		a.mu.Lock()
		if a.terminal == s {
			a.terminal = nil
		}
		a.mu.Unlock()
	}()
	cwd, err := a.openWorkDir()
	if err != nil {
		if s.ctx.Err() == nil {
			a.terminalNotice(err)
		}
		return
	}
	if s.ctx.Err() != nil {
		return
	}
	d := newTerminalDisplay(cols, rows)
	d.cwd = cwd
	payload := func() map[string]any { return map[string]any{"threadId": s.id, "terminalId": "term-1"} }
	events := make(chan json.RawMessage, 64)
	done := make(chan error, 1)
	p := payload()
	p["cwd"] = cwd
	p["cols"] = cols
	p["rows"] = rows
	go func() {
		done <- a.c.stream(s.ctx, "terminal.attach", p, func(v json.RawMessage) error {
			select {
			case events <- v:
				return nil
			case <-s.ctx.Done():
				return s.ctx.Err()
			}
		})
	}()
	// One ordered RPC worker keeps slow writes from blocking the VT/throttle loop.
	rpcJobs := make(chan terminalCommand, 256)
	rpcErrors := make(chan error, 1)
	go func() {
		for {
			select {
			case <-s.ctx.Done():
				return
			case cmd := <-rpcJobs:
				if s.ctx.Err() != nil {
					return
				}
				p := payload()
				switch cmd.what {
				case "write":
					p["data"] = cmd.data
				case "resize":
					p["cols"] = cmd.cols
					p["rows"] = cmd.rows
				case "restart":
					// T3 has no terminal.restart (0.1.9): close the shell, then attach anew, which starts one.
					p["deleteHistory"] = true
					if err := a.c.rpc("terminal.close", p, nil); err != nil {
						select {
						case rpcErrors <- err:
						case <-s.ctx.Done():
						}
						continue
					}
					a.reopenTerminal(s, cmd.cols, cmd.rows)
					return
				}
				if err := a.c.rpc("terminal."+cmd.what, p, nil); err != nil {
					select {
					case rpcErrors <- err:
					case <-s.ctx.Done():
						return
					}
				}
			}
		}
	}()
	tick := time.NewTicker(terminalInterval)
	defer tick.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case err := <-done:
			if s.ctx.Err() != nil {
				return
			}
			if err != nil {
				a.terminalNotice(err)
				d.status = "disconnected"
			} else {
				d.status = "closed"
			}
			done = nil
		case err := <-rpcErrors:
			a.terminalNotice(err)
		case raw := <-events:
			if err := d.event(raw); err != nil {
				a.terminalNotice(err)
			}
		case cmd := <-s.commands:
			if cmd.what == "write" && cmd.data == "" {
				continue
			}
			if cmd.what == "resize" {
				if cmd.cols == cols && cmd.rows == rows {
					continue
				}
				cols, rows = cmd.cols, cmd.rows
				d.vt.Resize(cols, rows)
			}
			if cmd.what == "restart" {
				cmd.cols, cmd.rows = cols, rows
			}
			select {
			case rpcJobs <- cmd:
			default:
				a.terminalNotice(fmt.Errorf("Terminal input queue is full"))
			}
		case now := <-tick.C:
			if frame, changed := d.frame(now); changed && s.ctx.Err() == nil {
				a.out(outTerminal, frame)
			}
		}
	}
}
