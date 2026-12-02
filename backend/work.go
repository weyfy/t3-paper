package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const workPageSize = 80
const workLineLimit = 1000 // Bound even a single minified source line sent to QML.

type workLine struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	Old  int    `json:"old"`
	New  int    `json:"new"`
}
type diffFile struct {
	Path  string     `json:"path"`
	Ins   int        `json:"ins"`
	Del   int        `json:"del"`
	Lines []workLine `json:"lines"`
}
type workState struct {
	mu    sync.Mutex // Serializes work requests, including mutation streams.
	files []diffFile
	turns int
	turn  int
	gitAt time.Time // guarded by app.mu
	gitID string    // the chat the last git reading was for; guarded by app.mu
}

var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

func patchPath(s string) string {
	s = strings.TrimSuffix(s, "\r")
	if strings.HasPrefix(s, "\"") {
		if v, e := strconv.Unquote(s); e == nil {
			s = v
		}
	}
	s = strings.TrimPrefix(strings.TrimPrefix(s, "a/"), "b/")
	return s
}
func parsePatch(patch string) []diffFile {
	files := []diffFile{}
	old, newN := 0, 0
	inHunk := false
	for _, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			name := line[strings.LastIndex(line, " b/")+1:]
			if strings.HasPrefix(line, "diff --git \"") {
				parts := strings.Split(line, "\" \"")
				if len(parts) == 2 {
					name = "\"" + parts[1]
				}
			}
			files = append(files, diffFile{Path: patchPath(name), Lines: []workLine{}})
			inHunk = false
			continue
		}
		if len(files) == 0 {
			continue
		}
		f := &files[len(files)-1]
		if m := hunkHeader.FindStringSubmatch(line); m != nil {
			old, _ = strconv.Atoi(m[1])
			newN, _ = strconv.Atoi(m[2])
			inHunk = true
			f.Lines = append(f.Lines, workLine{Kind: "hunk", Text: clip(line, workLineLimit)})
			continue
		}
		if !inHunk {
			if strings.HasPrefix(line, "+++ ") && line != "+++ /dev/null" {
				f.Path = patchPath(line[4:])
			}
			if strings.HasPrefix(line, "--- ") && line != "--- /dev/null" {
				f.Path = patchPath(line[4:])
			}
			if strings.HasPrefix(line, "rename to ") {
				f.Path = patchPath(line[10:])
			}
			if strings.HasPrefix(line, "Binary files ") || line == "GIT binary patch" || strings.HasPrefix(line, "rename from ") || strings.HasPrefix(line, "rename to ") || strings.HasPrefix(line, "new file mode") || strings.HasPrefix(line, "deleted file mode") {
				f.Lines = append(f.Lines, workLine{Kind: "meta", Text: clip(line, workLineLimit)})
			}
			continue
		}
		l := workLine{}
		switch {
		case strings.HasPrefix(line, "+"):
			l = workLine{Kind: "add", Text: clip(line[1:], workLineLimit), New: newN}
			newN++
			f.Ins++
		case strings.HasPrefix(line, "-"):
			l = workLine{Kind: "del", Text: clip(line[1:], workLineLimit), Old: old}
			old++
			f.Del++
		case strings.HasPrefix(line, " "):
			l = workLine{Kind: "ctx", Text: clip(line[1:], workLineLimit), Old: old, New: newN}
			old++
			newN++
		case strings.HasPrefix(line, "\\ No newline"):
			l = workLine{Kind: "meta", Text: line}
		default:
			continue
		}
		f.Lines = append(f.Lines, l)
	}
	return files
}

// Each file header costs one slot too, so thousands of empty/binary files stay bounded.
func diffPage(files []diffFile, page int) ([]diffFile, bool) {
	total := 0
	for _, f := range files {
		total += max(1, len(f.Lines))
	}
	page = max(0, page)
	if page >= (total+workPageSize-1)/workPageSize {
		return []diffFile{}, false
	}
	skip := page * workPageSize
	left := workPageSize
	out := []diffFile{}
	for _, f := range files {
		cost := max(1, len(f.Lines))
		if skip >= cost {
			skip -= cost
			continue
		}
		if left == 0 {
			return out, true
		}
		n := min(cost-skip, left)
		g := f
		g.Lines = []workLine{}
		if len(f.Lines) > 0 {
			g.Lines = f.Lines[skip : skip+n]
		}
		out = append(out, g)
		left -= n
		if skip+n < cost {
			return out, true
		}
		skip = 0
	}
	return out, false
}

type fileEntry struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}

func safeRelative(p string) (string, error) {
	if strings.Contains(p, "\x00") || strings.Contains(p, "\\") || path.IsAbs(p) {
		return "", fmt.Errorf("invalid relative path")
	}
	p = path.Clean(p)
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", fmt.Errorf("path leaves chat folder")
	}
	if p == "." {
		p = ""
	}
	return p, nil
}
func folderEntries(entries []fileEntry, folder string) []fileEntry {
	out := []fileEntry{}
	seen := map[string]bool{}
	for _, e := range entries {
		p, err := safeRelative(e.Path)
		if err != nil || p == "" {
			continue
		}
		// listEntries is recursive; cwd is the selected folder.
		name := strings.Split(p, "/")[0]
		kind := e.Kind
		if strings.Contains(p, "/") {
			kind = "directory"
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, fileEntry{Path: path.Join(folder, name), Kind: kind})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind == "directory"
		}
		return out[i].Path < out[j].Path
	})
	return out
}
func filePage(contents string, page int) ([]workLine, int, int) {
	lines := strings.Split(contents, "\n")
	pages := max(1, (len(lines)+workPageSize-1)/workPageSize)
	page = max(0, min(page, pages-1))
	start := page * workPageSize
	out := []workLine{}
	for i := start; i < min(start+workPageSize, len(lines)); i++ {
		out = append(out, workLine{Kind: "ctx", Text: clip(lines[i], workLineLimit), New: i + 1})
	}
	return out, page, pages
}

type gitFile struct {
	Status string `json:"status"`
	Path   string `json:"path"`
	Ins    int    `json:"insertions"`
	Del    int    `json:"deletions"`
}
type gitStatus struct {
	Branch   string          `json:"refName"`
	Dirty    bool            `json:"hasWorkingTreeChanges"`
	Upstream bool            `json:"hasUpstream"`
	Ahead    int             `json:"aheadCount"`
	Behind   int             `json:"behindCount"`
	PR       json.RawMessage `json:"pr"`
	Tree     struct {
		Files []gitFile `json:"files"`
		Ins   int       `json:"insertions"`
		Del   int       `json:"deletions"`
	} `json:"workingTree"`
}

func (s gitStatus) summary() map[string]any {
	files := s.Tree.Files
	if files == nil {
		files = []gitFile{}
	}
	return map[string]any{"branch": s.Branch, "dirty": s.Dirty, "ins": s.Tree.Ins, "del": s.Tree.Del, "ahead": s.Ahead, "behind": s.Behind, "upstream": s.Upstream, "files": files, "pr": s.PR}
}
func (a *app) workEmit(id string, typ uint32, v any) {
	a.mu.Lock()
	still := a.chatID == id && (a.view == "chat" || a.view == "work")
	a.mu.Unlock()
	if still {
		a.out(typ, v)
	}
}
func (a *app) refreshGit(id string) error {
	cwd, err := a.workCWD(id)
	if err != nil {
		return err
	}
	var s gitStatus
	if err = a.c.rpc("vcs.refreshStatus", map[string]any{"cwd": cwd}, &s); err != nil {
		return err
	}
	a.workEmit(id, outGit, s.summary())
	return nil
}

// gitDue: a git reading for this chat is due. Every 30 seconds for the open chat; at once for another chat,
// so its header does not show the numbers as missing for the rest of the first chat's 30 seconds.
func (a *app) gitDue(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	due := a.work.gitID != id || time.Since(a.work.gitAt) >= 30*time.Second
	if due {
		a.work.gitAt, a.work.gitID = time.Now(), id
	}
	return due
}
func (a *app) tickGit(id string) {
	if a.gitDue(id) {
		go func() {
			if err := a.refreshGit(id); err != nil {
				fmt.Fprintln(os.Stderr, "git summary:", err)
			}
		}()
	}
}
func (a *app) workTurns(id string) (int, error) {
	var w struct {
		Projection *struct {
			Checkpoints []struct {
				Status  string `json:"status"`
				Ordinal int    `json:"appRunOrdinal"`
			} `json:"checkpoints"`
		} `json:"projection"`
	}
	if err := a.c.do("GET", "/api/orchestration/threads/"+url.PathEscape(id), nil, &w); err != nil {
		return 0, err
	}
	if w.Projection == nil {
		return 0, fmt.Errorf("Diff checkpoints require T3 protocol v2")
	}
	n := 0
	for _, cp := range w.Projection.Checkpoints {
		if cp.Status == "ready" {
			n = max(n, cp.Ordinal)
		}
	}
	return n, nil
}
func (a *app) loadDiff(id string, turn int) error {
	n, err := a.workTurns(id)
	if err != nil {
		return err
	}
	turn = max(0, min(turn, n))
	a.work.turns = n
	a.work.turn = turn
	a.work.files = []diffFile{}
	if n > 0 {
		tag := "orchestration.getFullThreadDiff"
		p := map[string]any{"threadId": id, "toTurnCount": n}
		if turn > 0 {
			tag = "orchestration.getTurnDiff"
			p["fromTurnCount"] = turn - 1
			p["toTurnCount"] = turn
		}
		var r struct {
			Diff string `json:"diff"`
		}
		if err = a.c.rpc(tag, p, &r); err != nil {
			return err
		}
		a.work.files = parsePatch(r.Diff)
	}
	a.sendDiff(id, 0)
	return nil
}
func (a *app) sendDiff(id string, page int) {
	files, more := diffPage(a.work.files, page)
	a.workEmit(id, outDiff, map[string]any{"turns": a.work.turns, "turn": a.work.turn, "files": files, "more": more, "page": max(0, page)})
}
func (a *app) browse(id, p string) error {
	p, err := safeRelative(p)
	if err != nil {
		return err
	}
	cwd, err := a.workCWD(id)
	if err != nil {
		return err
	}
	var r struct {
		Entries   []fileEntry `json:"entries"`
		Truncated bool        `json:"truncated"`
	}
	if err = a.c.rpc("projects.listEntries", map[string]any{"cwd": path.Join(cwd, p)}, &r); err != nil {
		return err
	}
	a.workEmit(id, outFolder, map[string]any{"path": p, "entries": folderEntries(r.Entries, p), "truncated": r.Truncated})
	return nil
}
func (a *app) readWorkFile(id, p string, page int) error {
	p, err := safeRelative(p)
	if err != nil {
		return err
	}
	cwd, err := a.workCWD(id)
	if err != nil {
		return err
	}
	var r struct {
		Contents  string `json:"contents"`
		Truncated bool   `json:"truncated"`
	}
	if err = a.c.rpc("projects.readFile", map[string]any{"cwd": cwd, "relativePath": p}, &r); err != nil {
		return err
	}
	lines, page, pages := filePage(r.Contents, page)
	a.workEmit(id, outFile, map[string]any{"path": p, "lines": lines, "page": page, "pages": pages, "truncated": r.Truncated})
	return nil
}
func (a *app) gitAction(id, action, message string) error {
	if action != "pull" && action != "commit" && action != "commit_push" {
		return fmt.Errorf("unknown git action")
	}
	cwd, err := a.workCWD(id)
	if err != nil {
		return err
	}
	progress := func(text string, done bool, err bool) {
		a.workEmit(id, outGitProgress, map[string]any{"text": clip(text, 4000), "done": done, "error": err})
	}
	progress("Starting "+action+"…", false, false)
	if action == "pull" {
		err = a.c.rpc("vcs.pull", map[string]any{"cwd": cwd}, nil)
	} else {
		p := map[string]any{"actionId": uuid(), "cwd": cwd, "action": action}
		if strings.TrimSpace(message) != "" {
			p["commitMessage"] = message
		}
		ctx, cancel := context.WithTimeout(a.ctx, 5*time.Minute)
		defer cancel()
		err = a.c.stream(ctx, "git.runStackedAction", p, func(v json.RawMessage) error {
			if text := gitProgressText(v); text != "" {
				progress(text, false, false)
			}
			return nil
		})
	}
	if err != nil {
		progress(friendly(err), true, true)
		return err
	}
	progress("Done", true, false)
	return a.refreshGit(id)
}
func (a *app) handleWork(typ uint32, body string) {
	var m struct {
		Turn    int    `json:"turn"`
		Path    string `json:"path"`
		Page    int    `json:"page"`
		Action  string `json:"action"`
		Message string `json:"message"`
	}
	if json.Unmarshal([]byte(body), &m) != nil {
		return
	}
	a.mu.Lock()
	id := a.chatID
	if typ == inOpenWork && id != "" {
		a.view = "work"
	}
	a.mu.Unlock()
	if id == "" {
		a.notice(errNoChat.Error(), true)
		return
	}
	go func() {
		a.work.mu.Lock()
		defer a.work.mu.Unlock()
		a.mu.Lock()
		still := a.chatID == id
		a.mu.Unlock()
		if !still {
			return
		}
		var err error
		switch typ {
		case inOpenWork:
			// Independent results: a missing checkpoint must not hide Files or Git.
			if e := a.loadDiff(id, 0); e != nil {
				a.workEmit(id, outNotice, map[string]any{"text": friendly(e), "error": true})
			}
			if e := a.browse(id, ""); e != nil {
				a.workEmit(id, outNotice, map[string]any{"text": friendly(e), "error": true})
			}
			err = a.refreshGit(id)
		case inWorkDiff:
			err = a.loadDiff(id, m.Turn)
		case inWorkFolder:
			err = a.browse(id, m.Path)
		case inWorkFile:
			err = a.readWorkFile(id, m.Path, m.Page)
		case inWorkAction:
			err = a.gitAction(id, m.Action, m.Message)
		case inWorkMore:
			a.sendDiff(id, m.Page)
		}
		if err != nil {
			if typ == inWorkAction {
				a.workEmit(id, outGitProgress, map[string]any{"text": friendly(err), "done": true, "error": true})
			}
			a.workEmit(id, outNotice, map[string]any{"text": friendly(err), "error": true})
		}
	}()
}

// Only human-facing stream fields belong on the tablet.
func gitProgressText(v json.RawMessage) string {
	var e struct {
		Kind   string
		Label  string
		Text   string
		Result struct {
			Toast struct {
				Title       string
				Description string
			}
		}
	}
	if json.Unmarshal(v, &e) != nil {
		return ""
	}
	switch e.Kind {
	case "phase_started":
		return e.Label
	case "hook_output":
		return e.Text
	case "action_finished":
		return strings.TrimSpace(e.Result.Toast.Title + " " + e.Result.Toast.Description)
	}
	return ""
}

// Resolve through the shared helper, then reject navigation that happened during its shell fetch.
func (a *app) workCWD(id string) (string, error) {
	cwd, err := a.openWorkDir()
	a.mu.Lock()
	same := a.chatID == id
	a.mu.Unlock()
	if !same {
		return "", fmt.Errorf("the open chat changed")
	}
	return cwd, err
}
