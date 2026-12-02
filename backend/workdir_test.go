package main

import "testing"

func TestWorkDir(t *testing.T) {
	wt := "/w/tree"
	s := &shell{
		Projects: []project{{ID: "p", WorkspaceRoot: "/proj"}},
		Threads:  []threadHead{{ID: "a", ProjectID: "p"}, {ID: "b", ProjectID: "p", WorktreePath: &wt}, {ID: "c", ProjectID: "gone"}},
	}
	for id, want := range map[string]string{"a": "/proj", "b": "/w/tree", "c": "", "x": ""} {
		if got := workDir(s, id); got != want {
			t.Errorf("workDir(%q) = %q, want %q", id, got, want)
		}
	}
	if workDir(nil, "a") != "" {
		t.Error("nil shell")
	}
}
