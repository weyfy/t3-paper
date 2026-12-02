package main

// The open chat at rest, for the battery: a long chat is close to a megabyte, and the chat page used to fetch it
// every 15 s even when nothing happened. While the chat is not running, each tick fetches only the recent part of the
// chat list (about 12 KB; the whole list when the chat is older) and compares the chat's row with the row seen just before the last full fetch; the chat is
// fetched again only when that row changed, after an action (fast), or when the copy is five minutes old.
// The row is compared with an earlier row of the same list, never with the chat's own head, so the two shapes of
// T3's protocols cannot make every tick look like a change.

import (
	"encoding/json"
	"time"
)

const chatMaxAge = 5 * time.Minute

type chatCache struct {
	id      string
	t       *thread
	mark    string // the chat's list row from the list fetched before t; "" = none (fetch again)
	at      time.Time
	running bool // a running chat is fetched every tick anyway
}

// headMark: the chat's row in the list, as text; "" if the list does not hold it.
func headMark(s *shell, id string) string {
	for i := range s.Threads {
		if s.Threads[i].ID == id {
			b, err := json.Marshal(&s.Threads[i])
			if err != nil {
				return ""
			}
			return string(b)
		}
	}
	return ""
}

// cachedChat returns the kept copy of chat id when the fresh list says it has not changed, plus that list and the
// chat's row in it (the mark for the next full fetch). No list is fetched while the chat runs, after an action or
// without a copy: then all three are nil / "".
func (a *app) cachedChat(id string, fast bool) (*thread, *shell, string, error) {
	a.mu.Lock()
	c := a.chat
	a.mu.Unlock()
	if fast || c.t == nil || c.id != id || c.running {
		return nil, nil, "", nil
	}
	s, err := a.c.recentShell()
	if err != nil {
		return nil, nil, "", err
	}
	mark := headMark(s, id)
	if mark == "" { // an older settled chat or an idle subagent: only the whole list holds its row
		if s, err = a.getShell(0); err != nil {
			return nil, nil, "", err
		}
		mark = headMark(s, id)
	}
	if mark != "" && mark == c.mark && time.Since(c.at) < chatMaxAge {
		return c.t, s, mark, nil
	}
	return nil, s, mark, nil
}
