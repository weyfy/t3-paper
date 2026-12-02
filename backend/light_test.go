package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLight(t *testing.T) {
	root := t.TempDir()
	t.Setenv("T3PAPER_BACKLIGHT", root)
	if l := readLight(); l.Available {
		t.Fatalf("no device: %+v", l)
	}
	if _, err := setLight(50); err == nil {
		t.Fatal("setting a missing light must fail")
	}
	for _, name := range []string{"other", "rm_frontlight"} {
		d := filepath.Join(root, name)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "max_brightness"), []byte("2047\n"), 0o644)
		os.WriteFile(filepath.Join(d, "brightness"), []byte("1024\n"), 0o644)
	}
	if l := readLight(); !l.Available || l.Percent != 50 {
		t.Fatalf("read: %+v", l)
	}
	l, err := setLight(84)
	if err != nil || l.Percent != 84 {
		t.Fatalf("set: %+v %v", l, err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "rm_frontlight", "brightness")); string(b) != "1719" {
		t.Errorf("frontlight level %q, want 1719", b)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "other", "brightness")); string(b) != "1024\n" {
		t.Errorf("the other light changed: %q", b)
	}
	if l, _ := setLight(150); l.Percent != 100 {
		t.Errorf("clamp: %+v", l)
	}
}

func TestClock(t *testing.T) {
	at := time.Date(2026, 11, 12, 23, 5, 0, 0, time.UTC)
	if v := clockView(at, clockZone("Europe/Berlin")); v["time"] != "00:05" || v["date"] != "Fri 13 Nov" {
		t.Errorf("Berlin: %v", v)
	}
	if clockZone("Nowhere/Nothing") != time.Local {
		t.Error("a bad zone falls back to the tablet's own")
	}
}
