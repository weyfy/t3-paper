package main

// Plan usage, as T3's browser shows it (client UsageLimits): per provider, each limit window's share left,
// averaged over that provider's accounts, when it resets and whether use runs ahead of the clock.
// The numbers live only in T3's server config, which is served over its WebSocket RPC, not over HTTP:
// POST /api/auth/websocket-ticket, then /ws?wsTicket=…, one Effect RPC request `server.getConfig`.

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

type usageWindow struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"` // session | weekly | monthly | other
	Label       string  `json:"label"`
	UsedPercent float64 `json:"usedPercent"`
	ResetsAt    string  `json:"resetsAt"`
	DurationMin float64 `json:"windowDurationMins"`
}

type usageLimits struct {
	CheckedAt   string        `json:"checkedAt"`
	Windows     []usageWindow `json:"windows"`
	Unavailable *struct{}     `json:"unavailable"`
}

type usageConfig struct {
	Providers []struct {
		InstanceID  string       `json:"instanceId"`
		Status      string       `json:"status"`
		Models      []cfgModel   `json:"models"`
		Driver      string       `json:"driver"`
		DisplayName string       `json:"displayName"`
		Enabled     bool         `json:"enabled"`
		Installed   bool         `json:"installed"`
		UsageLimits *usageLimits `json:"usageLimits"`
		Auth        struct {
			Label string `json:"label"`
			Email string `json:"email"`
		} `json:"auth"`
	} `json:"providers"`
	Sources []struct {
		Accounts []struct {
			ID          string       `json:"id"`
			Driver      string       `json:"driver"`
			Email       string       `json:"email"`
			Plan        string       `json:"plan"`
			UsageLimits *usageLimits `json:"usageLimits"`
		} `json:"accounts"`
	} `json:"usageLimitSources"`
}

func (c *client) usageConfig() (*usageConfig, error) {
	var cfg usageConfig
	err := c.rpc("server.getConfig", map[string]any{}, &cfg)
	return &cfg, err
}

// ---- what the tablet shows ----

type usagePool struct {
	Label  string `json:"label"`
	Left   int    `json:"left"`   // percent
	Resets string `json:"resets"` // "resets in 3h 40m", "" if unknown
	Pace   string `json:"pace"`   // ahead | on | under | ""
}

type usageAccount struct {
	Name    string      `json:"name"`
	Plan    string      `json:"plan"`
	Windows []usagePool `json:"windows"`
}

type usageGroup struct {
	Name     string         `json:"name"`
	Provider string         `json:"provider"` // claude | codex | the driver: the screen's mark and bar colour
	Windows  []usagePool    `json:"windows"`
	Accounts []usageAccount `json:"accounts"`
}

var kindOrder = map[string]int{"session": 0, "weekly": 1, "monthly": 2, "other": 3}

var driverNames = map[string]string{"claudeAgent": "Claude", "codex": "Codex", "cursor": "Cursor", "grok": "Grok", "opencode": "OpenCode", "antigravity": "Antigravity"}

// usageProvider: the key the screen picks the provider's mark and colour by (as providerOf for chats).
func usageProvider(driver string) string {
	d := strings.ToLower(driver)
	switch {
	case strings.Contains(d, "claude"):
		return "claude"
	case strings.Contains(d, "codex"):
		return "codex"
	}
	return "other"
}

type usageAcct struct {
	driver, name, email, plan string
	limits                    *usageLimits
}

// usageView groups the accounts by provider and pools each window over them, like the browser.
func usageView(cfg *usageConfig, now time.Time) []usageGroup {
	var accts []usageAcct
	for _, p := range cfg.Providers {
		if p.Enabled && p.Installed && p.UsageLimits != nil {
			accts = append(accts, usageAcct{p.Driver, strings.TrimSpace(p.DisplayName), p.Auth.Email, p.Auth.Label, p.UsageLimits})
		}
	}
	for _, s := range cfg.Sources {
		for _, a := range s.Accounts {
			name := a.Email
			if name == "" {
				name = strings.TrimSuffix(a.ID, ".json")
			}
			accts = append(accts, usageAcct{a.Driver, name, a.Email, a.Plan, a.UsageLimits})
		}
	}
	// One account signed in twice counts once: the newer reading wins.
	seen := map[string]int{}
	var uniq []usageAcct
	for _, a := range accts {
		if a.limits == nil || a.limits.Unavailable != nil || len(a.limits.Windows) == 0 {
			continue
		}
		if a.name == "" {
			a.name = a.email
		}
		if a.email != "" {
			k := a.driver + ":" + strings.ToLower(a.email)
			if i, ok := seen[k]; ok {
				if a.limits.CheckedAt > uniq[i].limits.CheckedAt {
					uniq[i] = a
				}
				continue
			}
			seen[k] = len(uniq)
		}
		uniq = append(uniq, a)
	}

	var groups []usageGroup
	byDriver := map[string]int{}
	pools := map[string]map[string][]usageWindow{} // driver -> kind:id -> windows
	for _, a := range uniq {
		i, ok := byDriver[a.driver]
		if !ok {
			name := driverNames[a.driver]
			if name == "" {
				name = a.driver
			}
			i = len(groups)
			byDriver[a.driver] = i
			groups = append(groups, usageGroup{Name: name, Provider: usageProvider(a.driver)})
			pools[a.driver] = map[string][]usageWindow{}
		}
		acc := usageAccount{Name: a.name, Plan: a.plan}
		for _, w := range sortedWindows(a.limits.Windows) {
			acc.Windows = append(acc.Windows, pool(w.Label, []usageWindow{w}, now))
			k := w.Kind + ":" + w.ID
			pools[a.driver][k] = append(pools[a.driver][k], w)
		}
		groups[i].Accounts = append(groups[i].Accounts, acc)
	}
	for d, i := range byDriver {
		var keys []string
		for k := range pools[d] {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(x, y int) bool {
			kx, ky := pools[d][keys[x]][0], pools[d][keys[y]][0]
			if kindOrder[kx.Kind] != kindOrder[ky.Kind] {
				return kindOrder[kx.Kind] < kindOrder[ky.Kind]
			}
			return keys[x] < keys[y]
		})
		for _, k := range keys {
			ws := pools[d][k]
			groups[i].Windows = append(groups[i].Windows, pool(ws[0].Label, ws, now))
		}
	}
	return groups
}

func sortedWindows(ws []usageWindow) []usageWindow {
	out := append([]usageWindow(nil), ws...)
	sort.SliceStable(out, func(i, j int) bool { return kindOrder[out[i].Kind] < kindOrder[out[j].Kind] })
	return out
}

// pool is the browser's pooled window: average use, the soonest reset, pace from the windows that know their clock.
func pool(label string, ws []usageWindow, now time.Time) usagePool {
	var used, paceUsed, elapsed float64
	var timed int
	var soonest time.Time
	for _, w := range ws {
		used += w.UsedPercent
		at, err := time.Parse(time.RFC3339, w.ResetsAt)
		if err != nil {
			continue
		}
		if soonest.IsZero() || at.Before(soonest) {
			soonest = at
		}
		if d := w.DurationMin * float64(time.Minute); d > 0 {
			paceUsed += w.UsedPercent
			elapsed += math.Max(0, math.Min(1, (d-float64(at.Sub(now)))/d))
			timed++
		}
	}
	p := usagePool{Label: label, Left: int(math.Round(100 - used/float64(len(ws))))}
	if !soonest.IsZero() {
		p.Resets = resetsIn(soonest.Sub(now))
	}
	if timed > 0 {
		switch diff := paceUsed/float64(timed) - elapsed/float64(timed)*100; {
		case diff > 5:
			p.Pace = "ahead"
		case diff < -5:
			p.Pace = "under"
		default:
			p.Pace = "on"
		}
	}
	return p
}

func resetsIn(d time.Duration) string {
	if d <= 0 {
		return "resets now"
	}
	days, hours, mins := int(d/(24*time.Hour)), int(d/time.Hour)%24, int(d/time.Minute)%60
	switch {
	case days > 0:
		return fmt.Sprintf("resets in %dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("resets in %dh %dm", hours, mins)
	}
	return fmt.Sprintf("resets in %dm", max(1, mins))
}
