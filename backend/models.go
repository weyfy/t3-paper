package main

// Model choice for a new chat. T3's server config (server.getConfig, the same fetch as plan usage) lists
// every provider instance with its models; each model names its reasoning option (`effort` for Claude,
// `reasoningEffort` for Codex, `variant` for OpenCode). The tablet gets a flat list of the current models
// of the ready providers; it sends back instance, slug and effort, and the helper builds T3's
// modelSelection {instanceId, model, options}. Servers whose config has no provider instances (protocol
// v1) give an empty list, and new chats keep the project's model.

import (
	"encoding/json"
	"fmt"
)

type cfgOption struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	IsDefault bool   `json:"isDefault"`
}

type cfgModel struct {
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	SubProvider  string `json:"subProvider"`
	IsLegacy     bool   `json:"isLegacy"`
	Capabilities struct {
		OptionDescriptors []struct {
			ID           string          `json:"id"`
			Type         string          `json:"type"`
			Options      []cfgOption     `json:"options"`
			CurrentValue json.RawMessage `json:"currentValue"`
		} `json:"optionDescriptors"`
	} `json:"capabilities"`
}

// effortOptionIDs: the option that is the reasoning level, per driver family.
var effortOptionIDs = map[string]bool{"effort": true, "reasoningEffort": true, "variant": true}

type effortItem struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type modelItem struct {
	ProviderMark  string       `json:"mark"`
	Instance      string       `json:"instance"`
	Slug          string       `json:"slug"`
	Name          string       `json:"name"`
	Provider      string       `json:"provider"` // the instance's display name, e.g. "Claude (work)"
	EffortOption  string       `json:"-"`
	Efforts       []effortItem `json:"efforts"`
	DefaultEffort string       `json:"defaultEffort"`
}

// modelList: the current (not legacy) models of every enabled, ready provider instance, in T3's order.
func modelList(cfg *usageConfig) []modelItem {
	out := []modelItem{}
	for _, p := range cfg.Providers {
		if p.InstanceID == "" || !p.Enabled || (p.Status != "" && p.Status != "ready") {
			continue
		}
		for _, m := range p.Models {
			if m.IsLegacy || m.Slug == "" {
				continue
			}
			it := modelItem{Instance: p.InstanceID, Slug: m.Slug, Name: or(m.Name, m.Slug), Provider: or(p.DisplayName, p.InstanceID), Efforts: []effortItem{}}
			raw, _ := json.Marshal(map[string]string{"instanceId": p.InstanceID, "model": m.Slug})
			it.ProviderMark = providerOf(raw)
			if m.SubProvider != "" {
				it.Provider += " · " + m.SubProvider
			}
			for _, d := range m.Capabilities.OptionDescriptors {
				if !effortOptionIDs[d.ID] || d.Type != "select" || len(d.Options) == 0 {
					continue
				}
				it.EffortOption = d.ID
				var current string
				_ = json.Unmarshal(d.CurrentValue, &current)
				for _, o := range d.Options {
					it.Efforts = append(it.Efforts, effortItem{o.ID, or(o.Label, o.ID)})
					if o.IsDefault && it.DefaultEffort == "" {
						it.DefaultEffort = o.ID
					}
				}
				if it.DefaultEffort == "" {
					it.DefaultEffort = current
				}
				break
			}
			out = append(out, it)
		}
	}
	return out
}

type selection struct {
	InstanceID string `json:"instanceId"`
	Model      string `json:"model"`
	Options    []struct {
		ID    string          `json:"id"`
		Value json.RawMessage `json:"value"`
	} `json:"options"`
}

// choiceOf: the instance, model and reasoning level of a modelSelection, for the tablet's default.
func choiceOf(sel modelSelection) (instance, slug, effort string) {
	var s selection
	if json.Unmarshal(sel, &s) != nil {
		return "", "", ""
	}
	for _, o := range s.Options {
		if effortOptionIDs[o.ID] {
			_ = json.Unmarshal(o.Value, &effort)
		}
	}
	return s.InstanceID, s.Model, effort
}

// chosenModel builds the modelSelection for a new chat from the tablet's choice. Picking the project's
// own model keeps its other options (fast mode, thinking, agent); only the reasoning level changes.
func chosenModel(models []modelItem, instance, slug, effort string, projectDefault modelSelection) (modelSelection, error) {
	var m *modelItem
	for i := range models {
		if models[i].Instance == instance && models[i].Slug == slug {
			m = &models[i]
			break
		}
	}
	if m == nil {
		return nil, fmt.Errorf("%s is not offered by T3 any more", slug)
	}
	opts := []map[string]any{}
	var def selection
	if json.Unmarshal(projectDefault, &def) == nil && def.InstanceID == instance && def.Model == slug {
		for _, o := range def.Options {
			if o.ID != m.EffortOption {
				opts = append(opts, map[string]any{"id": o.ID, "value": o.Value})
			}
		}
	}
	if m.EffortOption != "" && effort != "" {
		ok := false
		for _, e := range m.Efforts {
			ok = ok || e.ID == effort
		}
		if !ok {
			return nil, fmt.Errorf("%s has no reasoning level %q", m.Name, effort)
		}
		opts = append(opts, map[string]any{"id": m.EffortOption, "value": effort})
	}
	return json.Marshal(map[string]any{"instanceId": instance, "model": slug, "options": opts})
}

// modelLabel: a chat's model as the top bar shows it, e.g. "Claude Opus 5.5 · High"; the slug when T3
// no longer offers the model (or the list is not fetched yet), "" when the chat has no model.
func modelLabel(models []modelItem, sel modelSelection) string {
	inst, slug, effort := choiceOf(sel)
	if slug == "" {
		var s struct {
			Model string `json:"model"`
		}
		if json.Unmarshal(sel, &s) != nil || s.Model == "" {
			return ""
		}
		return s.Model
	}
	name := slug
	for _, m := range models {
		if m.Instance == inst && m.Slug == slug {
			name = m.Name
			for _, e := range m.Efforts {
				if e.ID == effort {
					effort = e.Label
				}
			}
		}
	}
	if effort != "" {
		return name + " · " + effort
	}
	return name
}
