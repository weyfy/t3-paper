package main

import (
	"fmt"
	"strings"
	"testing"
)

// The open list in testShell: pin1 pin | new back run ask woke old drag | nap.
func cmdsString(cmds []command) string {
	var s []string
	for _, c := range cmds {
		x := fmt.Sprint(c["type"], " ", c["threadId"])
		if k, ok := c["orderKey"]; ok {
			x += fmt.Sprint(" ", k)
		}
		s = append(s, strings.TrimPrefix(x, "thread."))
	}
	return strings.Join(s, "; ")
}

func TestPlanMove(t *testing.T) {
	cases := []struct{ moved, after, want string }{
		{"pin", "", "pin.reorder pin an"},                                      // top of the pinned
		{"pin", "drag", "unpin pin; active.reorder pin t"},                     // pinned to the end of the active ones
		{"nap", "drag", "unsnooze nap; active.reorder nap t"},                  // a snoozed chat woken by moving it up
		{"old", "pin1", "pin old nb; pin.reorder pin1 gn; pin.reorder pin tn"}, // between pinned chats: pin it
		{"drag", "old", ""}, // dropped where it was
	}
	for _, c := range cases {
		cmds, err := planMove(testShell(), at, c.moved, c.after)
		if err != nil {
			t.Fatalf("%s after %q: %v", c.moved, c.after, err)
		}
		if got := cmdsString(cmds); got != c.want {
			t.Errorf("%s after %q:\n got %s\nwant %s", c.moved, c.after, got, c.want)
		}
	}
	// Between pinned and active it keeps its section: an active chat to the top of the active ones.
	// Its neighbours were never dragged, so the whole section gets keys, in the new order.
	cmds, err := planMove(testShell(), at, "drag", "pin")
	if err != nil || len(cmds) != 7 {
		t.Fatalf("drag to the top of active: %v %s", err, cmdsString(cmds))
	}
	order := []string{"drag", "new", "back", "run", "ask", "woke", "old"}
	for i, c := range cmds {
		if c["type"] != "thread.active.reorder" || c["threadId"] != order[i] || i > 0 && c["orderKey"].(string) <= cmds[i-1]["orderKey"].(string) {
			t.Fatalf("re-key: %s", cmdsString(cmds))
		}
	}
	if _, err := planMove(testShell(), at, "old", "nap"); err == nil {
		t.Fatal("dropped among the snoozed chats should be refused")
	}
	if _, err := planMove(testShell(), at, "gone", ""); err == nil {
		t.Fatal("an unknown chat")
	}
}

func TestActionCmd(t *testing.T) {
	if c, err := actionCmd("x", "rename", "New name"); err != nil || c["type"] != "thread.meta.update" || c["title"] != "New name" {
		t.Fatal(c, err)
	}
	if c, _ := actionCmd("x", "wake", ""); c["type"] != "thread.unsnooze" || c["reason"] != "user" {
		t.Fatal(c)
	}
	if _, err := actionCmd("x", "rm -rf", ""); err == nil {
		t.Fatal("unknown action")
	}
}
