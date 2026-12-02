package main

import (
	"errors"
	"time"
)

// workDir is the folder a chat works in on the T3 host: its own worktree, else its project's folder;
// "" when neither is known. Terminal, files, diffs and git all start from it.
func workDir(s *shell, chatID string) string {
	if s == nil {
		return ""
	}
	for i := range s.Threads {
		t := &s.Threads[i]
		if t.ID != chatID {
			continue
		}
		if t.WorktreePath != nil && *t.WorktreePath != "" {
			return *t.WorktreePath
		}
		if p := liveProjects(s)[t.ProjectID]; p != nil {
			return p.WorkspaceRoot
		}
	}
	return ""
}

// openWorkDir: workDir of the chat open on screen. From the chat's own head (each chat fetch renews it) and the
// cached chat list for its project's folder, so the git line's 30-second refresh does not fetch the whole list
// (battery, 2026-11-18: on a busy T3 that was 8.7 MB every minute while a chat was open). Else from a list at
// most a minute old.
func (a *app) openWorkDir() (string, error) {
	a.mu.Lock()
	id, head, cached := a.chatID, a.head, a.shell
	a.mu.Unlock()
	if id == "" {
		return "", errNoChat
	}
	if head != nil && head.ID == id {
		if head.WorktreePath != nil && *head.WorktreePath != "" {
			return *head.WorktreePath, nil
		}
		if cached != nil {
			if p := liveProjects(cached)[head.ProjectID]; p != nil && p.WorkspaceRoot != "" {
				return p.WorkspaceRoot, nil
			}
		}
	}
	s, err := a.getShell(time.Minute)
	if err != nil {
		return "", err
	}
	if d := workDir(s, id); d != "" {
		return d, nil
	}
	s, err = a.getShell(0) // a chat made moments ago is not in the cached list yet
	if err != nil {
		return "", err
	}
	if d := workDir(s, id); d != "" {
		return d, nil
	}
	return "", errNoWorkDir
}

var (
	errNoChat    = errors.New("no chat is open")
	errNoWorkDir = errors.New("T3 has no folder for this chat")
)
