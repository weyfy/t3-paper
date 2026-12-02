package main

// Moving a chat in the open list and the long-press menu's actions, as T3 commands.
// The drop rules are T3's (client: the sidebar's drop handler), on a list without section headers.

import (
	"errors"
	"time"
)

type command = map[string]any

func threadCmd(typ, id string) command { return command{"type": typ, "threadId": id} }

// planMove: the commands that move chat movedID to just below afterID ("" = the top) in the open list.
// The section it lands in: the one around the drop point; between two sections it keeps its own,
// else the active one; at the very top the one below. Snoozed chats keep T3's wake-time order.
func planMove(s *shell, at time.Time, movedID, afterID string) ([]command, error) {
	list := openOrder(s, at)
	var moved *threadHead
	var rest []*threadHead
	for _, t := range list {
		if t.ID == movedID {
			moved = t
		} else {
			rest = append(rest, t)
		}
	}
	if moved == nil {
		return nil, errors.New("that chat is no longer in the list")
	}
	pos := 0
	if afterID != "" {
		pos = -1
		for i, t := range rest {
			if t.ID == afterID {
				pos = i + 1
			}
		}
		if pos < 0 {
			return nil, errors.New("the list changed, try again")
		}
	}
	own, above, below := sectionOf(moved, at), "", ""
	if pos > 0 {
		above = sectionOf(rest[pos-1], at)
	}
	if pos < len(rest) {
		below = sectionOf(rest[pos], at)
	}
	var target string
	switch {
	case above == below || above == "":
		target = below
	case below == "":
		target = above
	case own == above || own == below:
		target = own
	case above == "active" || below == "active":
		target = "active"
	default:
		target = above
	}
	if target == "" {
		target = own
	}
	if target == "snoozed" {
		return nil, errors.New("snoozed chats stay in wake-up order")
	}

	newList := append(append(append([]*threadHead{}, rest[:pos]...), moved), rest[pos:]...)
	var ordered, before []string
	for _, t := range newList {
		if t == moved || sectionOf(t, at) == target {
			ordered = append(ordered, t.ID)
		}
	}
	for _, t := range list {
		if sectionOf(t, at) == target {
			before = append(before, t.ID)
		}
	}
	if own == target && equalIDs(ordered, before) {
		return nil, nil
	}
	keys := map[string]string{}
	for i := range s.Threads {
		t := &s.Threads[i]
		k := t.ActiveOrderKey
		if target == "pinned" {
			k = t.PinOrderKey
		}
		if t.DeletedAt == nil && k != nil {
			keys[t.ID] = *k
		}
	}
	assigned := assignKeys(ordered, keys, movedID)

	var cmds []command
	reorder := "thread.active.reorder"
	if target == "pinned" {
		reorder = "thread.pin.reorder"
		if own != "pinned" {
			pin := threadCmd("thread.pin", movedID)
			for _, a := range assigned {
				if a.ID == movedID {
					pin["orderKey"] = a.Key
				}
			}
			cmds = append(cmds, pin)
		}
	} else {
		if own == "pinned" {
			cmds = append(cmds, threadCmd("thread.unpin", movedID))
		}
		if own == "snoozed" {
			cmds = append(cmds, command{"type": "thread.unsnooze", "threadId": movedID, "reason": "user"})
		}
	}
	for _, a := range assigned {
		if target == "pinned" && own != "pinned" && a.ID == movedID {
			continue // set by thread.pin
		}
		cmds = append(cmds, command{"type": reorder, "threadId": a.ID, "orderKey": a.Key})
	}
	return cmds, nil
}

func equalIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// chatActions: the long-press menu's actions; rename also takes a title.
var chatActions = map[string]string{
	"pin": "thread.pin", "unpin": "thread.unpin", "settle": "thread.settle", "unsettle": "thread.unsettle",
	"wake": "thread.unsnooze", "archive": "thread.archive", "delete": "thread.delete", "rename": "thread.meta.update",
}

var actionNames = map[string]string{"pin": "Pin", "unpin": "Unpin", "settle": "Settle", "unsettle": "Un-settle",
	"wake": "Wake", "archive": "Archive", "delete": "Delete", "rename": "Rename"}

func actionCmd(id, action, title string) (command, error) {
	typ, ok := chatActions[action]
	if !ok || id == "" {
		return nil, errors.New("unknown action")
	}
	c := threadCmd(typ, id)
	switch action {
	case "wake":
		c["reason"] = "user"
	case "rename":
		if title == "" {
			return nil, errors.New("the name is empty")
		}
		c["title"] = title
	}
	return c, nil
}
