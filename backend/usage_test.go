package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestUsageView(t *testing.T) {
	now := time.Date(2026, 10, 22, 9, 0, 0, 0, time.UTC)
	var cfg usageConfig
	err := json.Unmarshal([]byte(`{"providers":[
	 {"driver":"claudeAgent","displayName":"Claude (a)","enabled":true,"installed":true,"auth":{"label":"Max","email":"a@x"},
	  "usageLimits":{"checkedAt":"2026-10-22T08:59:00Z","windows":[
	   {"id":"seven_day","kind":"weekly","label":"Weekly","usedPercent":74,"resetsAt":"2026-10-25T11:00:00Z","windowDurationMins":10080},
	   {"id":"five_hour","kind":"session","label":"Session","usedPercent":20,"resetsAt":"2026-10-22T12:30:00Z","windowDurationMins":300}]}},
	 {"driver":"claudeAgent","displayName":"Claude (b)","enabled":true,"installed":true,"auth":{"label":"Max","email":"b@x"},
	  "usageLimits":{"checkedAt":"2026-10-22T08:59:00Z","windows":[
	   {"id":"five_hour","kind":"session","label":"Session","usedPercent":6,"resetsAt":"2026-10-22T11:00:00Z","windowDurationMins":300},
	   {"id":"seven_day","kind":"weekly","label":"Weekly","usedPercent":22,"resetsAt":"2026-10-27T21:00:00Z","windowDurationMins":10080}]}},
	 {"driver":"codex","displayName":"Codex","enabled":true,"installed":true,"auth":{"label":"Pro","email":"c@x"},
	  "usageLimits":{"checkedAt":"2026-10-22T08:59:00Z","windows":[
	   {"id":"primary","kind":"weekly","label":"Weekly","usedPercent":100,"resetsAt":"2026-10-27T11:20:00Z","windowDurationMins":10080}]}},
	 {"driver":"codex","displayName":"Codex again","enabled":true,"installed":true,"auth":{"label":"Pro","email":"C@x"},
	  "usageLimits":{"checkedAt":"2026-10-22T08:00:00Z","windows":[
	   {"id":"primary","kind":"weekly","label":"Weekly","usedPercent":10,"resetsAt":"2026-10-27T11:20:00Z","windowDurationMins":10080}]}},
	 {"driver":"grok","enabled":false,"installed":false,"usageLimits":null},
	 {"driver":"cursor","enabled":true,"installed":true,"usageLimits":{"checkedAt":"x","windows":[],"unavailable":{"reason":"unsupported"}}}
	]}`), &cfg)
	if err != nil {
		t.Fatal(err)
	}
	g := usageView(&cfg, now)
	if len(g) != 2 || g[0].Name != "Claude" || g[1].Name != "Codex" || g[0].Provider != "claude" || g[1].Provider != "codex" {
		t.Fatalf("groups: %+v", g)
	}
	c := g[0]
	if len(c.Windows) != 2 || c.Windows[0].Label != "Session" || c.Windows[0].Left != 87 || c.Windows[0].Resets != "resets in 2h 0m" {
		t.Errorf("claude session pool: %+v", c.Windows)
	}
	if c.Windows[1].Left != 52 || c.Windows[1].Resets != "resets in 3d 2h" {
		t.Errorf("claude weekly pool: %+v", c.Windows[1])
	}
	if len(c.Accounts) != 2 || c.Accounts[0].Name != "Claude (a)" || c.Accounts[0].Plan != "Max" || c.Accounts[0].Windows[0].Label != "Session" {
		t.Errorf("claude accounts: %+v", c.Accounts)
	}
	// The same Codex account twice (email case differs): the newer reading only.
	if len(g[1].Accounts) != 1 || g[1].Windows[0].Left != 0 || g[1].Windows[0].Pace != "ahead" {
		t.Errorf("codex: %+v", g[1])
	}
}

func TestResetsInBoundaries(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		want string
	}{
		{-time.Second, "resets now"}, {0, "resets now"}, {time.Second, "resets in 1m"},
		{time.Minute * 59, "resets in 59m"}, {time.Hour, "resets in 1h 0m"},
		{24 * time.Hour, "resets in 1d 0h"},
	} {
		if got := resetsIn(c.d); got != c.want {
			t.Errorf("%v: %s", c.d, got)
		}
	}
}
