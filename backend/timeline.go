package main

// The work log between a turn's messages, as in T3's web UI: "Worked for 2m 13s" with the commands, edits
// and tool calls of that turn; "Working for 12s" while it runs. Pure functions, unit-tested.
import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
)

type turnSpan struct {
	StartedAt   *string
	CompletedAt *string
}

type workPayload struct {
	Type     string `json:"type"`     // v2 item type
	ItemType string `json:"itemType"` // v1
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Files    []struct {
		Path      string `json:"path"`
		Additions int    `json:"additions"`
		Deletions int    `json:"deletions"`
	} `json:"files"`
}

// workEntry: one line of the log and its kind (command, edit, tool, search, agent, files); ok false for
// activities that are not work (approvals, plans, errors).
func workEntry(a activity) (kind string, lines []string, ok bool) {
	var p workPayload
	_ = json.Unmarshal(a.Payload, &p)
	// v2 has one tool.updated per item (with its type); v1 sends started, updated and completed per tool:
	// count its completed one only.
	switch {
	case a.Kind == "tool.updated" && p.Type != "", a.Kind == "tool.completed", a.Kind == "work.checkpoint", a.Kind == "work.agent":
	default:
		return "", nil, false
	}
	typ := or(p.Type, p.ItemType)
	detail := strings.TrimSpace(firstLine(or(p.Detail, p.Title)))
	switch {
	case a.Kind == "work.checkpoint":
		ins, del := 0, 0
		for _, f := range p.Files {
			ins += f.Additions
			del += f.Deletions
		}
		lines = append(lines, fmt.Sprintf("Changed %d %s  +%d −%d", len(p.Files), plural(len(p.Files), "file", "files"), ins, del))
		for i, f := range p.Files {
			if i == 8 {
				lines = append(lines, fmt.Sprintf("    … %d more", len(p.Files)-8))
				break
			}
			lines = append(lines, fmt.Sprintf("    %s  +%d −%d", shortPath(f.Path), f.Additions, f.Deletions))
		}
		return "files", lines, true
	case a.Kind == "work.agent":
		return "agent", []string{"Agent: " + clip(detail, 100)}, true
	case typ == "command_execution":
		return "command", []string{"Ran " + clip(shellCommand(detail), 100)}, true
	case typ == "file_change":
		return "edit", []string{"Edited " + shortPath(detail)}, true
	case typ == "web_search":
		if detail == "" || detail == "web_search" {
			return "search", []string{"Searched the web"}, true
		}
		return "search", []string{"Searched the web: " + clip(detail, 90)}, true
	case typ == "file_search":
		return "search", []string{"Searched " + clip(detail, 90)}, true
	}
	if detail == "" {
		return "", nil, false
	}
	return "tool", []string{clip(shortPaths(detail), 100)}, true
}

// shellCommand strips the wrapper Codex puts around every command: /bin/bash -lc '…'.
func shellCommand(s string) string {
	for _, pre := range []string{"/bin/bash -lc ", "bash -lc ", "/bin/sh -c ", "sh -c "} {
		if strings.HasPrefix(s, pre) {
			s = strings.TrimPrefix(s, pre)
			if len(s) >= 2 && (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0] {
				s = s[1 : len(s)-1]
			} else if len(s) >= 1 && (s[0] == '\'' || s[0] == '"') {
				s = s[1:]
			}
			break
		}
	}
	return strings.TrimSpace(s)
}

// shortPath keeps the last two parts of a long path: the screen is narrow.
func shortPath(p string) string {
	p = strings.TrimSpace(p)
	parts := strings.Split(strings.Trim(p, "/"), "/")
	if len(parts) <= 3 {
		return p
	}
	return "…/" + path.Join(parts[len(parts)-2:]...)
}

// shortPaths shortens every absolute path in a tool title ("Read /home/x/y/z/file.go").
func shortPaths(s string) string {
	f := strings.Fields(s)
	for i, w := range f {
		if strings.HasPrefix(w, "/") && strings.Count(w, "/") > 3 {
			f[i] = shortPath(w)
		}
	}
	return strings.Join(f, " ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// workDuration as T3's sidebar writes it: 12s, 4m, 1h 5m.
func workDuration(d time.Duration) string {
	s := int(d.Seconds())
	if s < 0 {
		s = 0
	}
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm", s/60)
	}
	return fmt.Sprintf("%dh %dm", s/3600, s/60%60)
}

// workedFor: "2m 13s" for a finished turn, finer than the sidebar's minutes (T3's "Worked for").
func workedFor(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", max(s, 0))
	case s < 3600:
		return fmt.Sprintf("%dm %ds", s/60, s%60)
	}
	return fmt.Sprintf("%dh %dm", s/3600, s/60%60)
}

func spanOf(start, end *string, at time.Time) (time.Duration, bool) {
	a, ok := ms(start)
	if !ok {
		return 0, false
	}
	b := at.UnixMilli()
	if e, ok := ms(end); ok {
		b = e
	}
	return time.Duration(b-a) * time.Millisecond, true
}

type workGroup struct {
	turn    string
	counts  map[string]int
	lines   []string
	running bool
}

const workLinesMax = 40

// workItem: the row for one turn's work.
func (g *workGroup) item(span turnSpan, known bool, at time.Time) msgItem {
	head := "Worked"
	if g.running {
		head = "Working"
	}
	if known {
		if d, ok := spanOf(span.StartedAt, span.CompletedAt, at); ok {
			if g.running {
				head += " for " + workDuration(d)
			} else {
				head += " for " + workedFor(d)
			}
		}
	}
	var sum []string
	add := func(kind, one, many string) {
		if n := g.counts[kind]; n > 0 {
			sum = append(sum, fmt.Sprintf("%d %s", n, plural(n, one, many)))
		}
	}
	add("command", "command", "commands")
	add("edit", "edit", "edits")
	add("tool", "tool call", "tool calls")
	add("search", "search", "searches")
	add("agent", "agent", "agents")
	lines := g.lines
	if len(lines) > workLinesMax {
		lines = append([]string{fmt.Sprintf("… %d earlier", len(lines)-workLinesMax)}, lines[len(lines)-workLinesMax:]...)
	}
	return msgItem{ID: "work:" + g.turn, Role: "work", Head: head, Summary: strings.Join(sum, "  ·  "),
		Lines: strings.Join(lines, "\n"), Streaming: g.running}
}

// withWork puts each turn's work row into the shown messages: above the turn's last answer when it is done
// (where T3's web UI folds it into "Worked for …"), after the turn's last message while it runs.
// turns of messages are given parallel to items.
func withWork(items []msgItem, turns []string, t *thread, at time.Time) []msgItem {
	groups := map[string]*workGroup{}
	for _, a := range t.Activities {
		if a.TurnID == nil || *a.TurnID == "" {
			continue
		}
		kind, lines, ok := workEntry(a)
		if !ok {
			continue
		}
		g := groups[*a.TurnID]
		if g == nil {
			g = &workGroup{turn: *a.TurnID, counts: map[string]int{}}
			groups[*a.TurnID] = g
		}
		g.counts[kind]++
		g.lines = append(g.lines, lines...)
	}
	if t.LatestTurn != nil && activeTurn[t.LatestTurn.State] {
		running := t.LatestTurn.TurnID
		if groups[running] == nil {
			groups[running] = &workGroup{turn: running, counts: map[string]int{}}
		}
		groups[running].running = true
	}
	span := func(id string) (turnSpan, bool) {
		if s, ok := t.turns[id]; ok {
			return s, true
		}
		if t.LatestTurn != nil && t.LatestTurn.TurnID == id {
			return turnSpan{StartedAt: or2(t.LatestTurn.StartedAt, t.LatestTurn.RequestedAt), CompletedAt: t.LatestTurn.CompletedAt}, true
		}
		return turnSpan{}, false
	}
	// Where each turn's row goes, as an index into items: the row goes before that item.
	type place struct {
		id  string
		pos int
	}
	var places []place
	for id, g := range groups {
		last, lastAnswer := -1, -1
		for i := range turns {
			if turns[i] == id {
				last = i
				if items[i].Role == "assistant" {
					lastAnswer = i
				}
			}
		}
		switch {
		case last < 0 && g.running:
			places = append(places, place{id, len(items)}) // just started: no message of it shown yet
		case last < 0:
			// its messages are on an earlier page
		case g.running || lastAnswer < 0:
			places = append(places, place{id, last + 1})
		default:
			places = append(places, place{id, lastAnswer})
		}
	}
	sort.Slice(places, func(i, j int) bool {
		if places[i].pos != places[j].pos {
			return places[i].pos < places[j].pos
		}
		return places[i].id < places[j].id
	})
	out := make([]msgItem, 0, len(items)+len(places))
	k := 0
	for i := 0; i <= len(items); i++ {
		for ; k < len(places) && places[k].pos == i; k++ {
			s, known := span(places[k].id)
			out = append(out, groups[places[k].id].item(s, known, at))
		}
		if i < len(items) {
			out = append(out, items[i])
		}
	}
	return out
}

func or2(a, b *string) *string {
	if a != nil {
		return a
	}
	return b
}

var (
	interactionModes = map[string]bool{"default": true, "plan": true}
	runtimeModes     = map[string]bool{"approval-required": true, "auto-accept-edits": true, "auto": true, "full-access": true}
)

// modeCmd: T3's own commands behind the web composer's Plan/Build toggle and its access picker.
func modeCmd(chatID, interaction, runtime string) (map[string]any, error) {
	switch {
	case interaction != "" && interactionModes[interaction]:
		return map[string]any{"type": "thread.interaction-mode.set", "threadId": chatID, "interactionMode": interaction}, nil
	case runtime != "" && runtimeModes[runtime]:
		return map[string]any{"type": "thread.runtime-mode.set", "threadId": chatID, "runtimeMode": runtime}, nil
	}
	return nil, fmt.Errorf("unknown mode %q", interaction+runtime)
}
