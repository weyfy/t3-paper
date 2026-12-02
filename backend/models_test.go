package main

import (
	"encoding/json"
	"testing"
)

const modelsCfg = `{"providers":[
 {"instanceId":"claudeAgent","driver":"claudeAgent","displayName":"Claude (a)","enabled":true,"status":"ready","models":[
  {"slug":"claude-opus-5-5","name":"Claude Opus 5.5","capabilities":{"optionDescriptors":[
   {"id":"effort","label":"Reasoning","type":"select","options":[{"id":"low","label":"Low"},{"id":"medium","label":"Medium","isDefault":true},{"id":"high","label":"High"}]},
   {"id":"fastMode","label":"Fast Mode","type":"boolean"}]}},
  {"slug":"claude-opus-4-5","name":"Claude Opus 4.5","isLegacy":true,"capabilities":{"optionDescriptors":[]}},
  {"slug":"claude-haiku-4-5","name":"Claude Haiku 4.5","capabilities":{"optionDescriptors":[{"id":"thinking","type":"boolean","currentValue":true}]}}]},
 {"instanceId":"codex","driver":"codex","displayName":"Codex","enabled":true,"status":"ready","models":[
  {"slug":"gpt-6-astra","name":"GPT-6-Astra","capabilities":{"optionDescriptors":[
   {"id":"reasoningEffort","type":"select","options":[{"id":"low","label":"Low"},{"id":"high","label":"High"}],"currentValue":"high"}]}}]},
 {"instanceId":"opencode","driver":"opencode","displayName":"OpenCode","enabled":true,"status":"ready","models":[
  {"slug":"ollama/q","name":"Q (local)","subProvider":"Local GPU","capabilities":{"optionDescriptors":[
   {"id":"variant","type":"select","options":[{"id":"low","label":"Low"},{"id":"high","label":"High"}]}]}}]},
 {"instanceId":"grok","driver":"grok","enabled":false,"status":"disabled","models":[{"slug":"grok-5","name":"Grok 5"}]},
 {"instanceId":"cursor","driver":"cursor","enabled":true,"status":"error","models":[{"slug":"c","name":"C"}]},
 {"driver":"codex","displayName":"v1 server: no instance id","enabled":true,"models":[{"slug":"old","name":"Old"}]}
]}`

func loadModels(t *testing.T) []modelItem {
	t.Helper()
	var cfg usageConfig
	if err := json.Unmarshal([]byte(modelsCfg), &cfg); err != nil {
		t.Fatal(err)
	}
	return modelList(&cfg)
}

func TestModelList(t *testing.T) {
	m := loadModels(t)
	got := []string{}
	for _, it := range m {
		got = append(got, it.Instance+"/"+it.Slug+"/"+it.DefaultEffort)
	}
	want := []string{"claudeAgent/claude-opus-5-5/medium", "claudeAgent/claude-haiku-4-5/", "codex/gpt-6-astra/high", "opencode/ollama/q/"}
	if len(got) != len(want) {
		t.Fatalf("models: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("model %d: %s, want %s", i, got[i], want[i])
		}
	}
	if m[0].EffortOption != "effort" || len(m[0].Efforts) != 3 || m[1].EffortOption != "" || len(m[1].Efforts) != 0 {
		t.Errorf("effort options: %+v %+v", m[0], m[1])
	}
	if m[2].EffortOption != "reasoningEffort" || m[3].EffortOption != "variant" || m[3].Provider != "OpenCode · Local GPU" {
		t.Errorf("codex/opencode: %+v %+v", m[2], m[3])
	}
}

func TestChosenModel(t *testing.T) {
	m := loadModels(t)
	def := modelSelection(`{"instanceId":"claudeAgent","model":"claude-opus-5-5","options":[{"id":"effort","value":"medium"},{"id":"fastMode","value":true}]}`)

	// The project's own model: other options stay, the reasoning level is the tablet's.
	sel, err := chosenModel(m, "claudeAgent", "claude-opus-5-5", "high", def)
	if err != nil || string(sel) != `{"instanceId":"claudeAgent","model":"claude-opus-5-5","options":[{"id":"fastMode","value":true},{"id":"effort","value":"high"}]}` {
		t.Errorf("same model: %s %v", sel, err)
	}
	// Another model: only its reasoning level, under its own option id.
	sel, err = chosenModel(m, "codex", "gpt-6-astra", "low", def)
	if err != nil || string(sel) != `{"instanceId":"codex","model":"gpt-6-astra","options":[{"id":"reasoningEffort","value":"low"}]}` {
		t.Errorf("other model: %s %v", sel, err)
	}
	// A model without a reasoning level.
	sel, err = chosenModel(m, "claudeAgent", "claude-haiku-4-5", "", def)
	if err != nil || string(sel) != `{"instanceId":"claudeAgent","model":"claude-haiku-4-5","options":[]}` {
		t.Errorf("no effort: %s %v", sel, err)
	}
	if _, err := chosenModel(m, "codex", "gpt-6-astra", "max", def); err == nil {
		t.Error("an effort the model lacks must fail")
	}
	if _, err := chosenModel(m, "grok", "grok-5", "", def); err == nil {
		t.Error("a disabled provider's model must fail")
	}

	inst, slug, effort := choiceOf(def)
	if inst != "claudeAgent" || slug != "claude-opus-5-5" || effort != "medium" {
		t.Errorf("choiceOf: %s %s %s", inst, slug, effort)
	}
	if inst, _, _ := choiceOf(modelSelection(`{"provider":"codex","model":"x"}`)); inst != "" {
		t.Errorf("v1 selection has no instance: %q", inst)
	}

	if got := modelLabel(m, def); got != "Claude Opus 5.5 · Medium" {
		t.Errorf("modelLabel: %q", got)
	}
	if got := modelLabel(m, modelSelection(`{"instanceId":"x","model":"gone-1"}`)); got != "gone-1" {
		t.Errorf("modelLabel of a model T3 dropped: %q", got)
	}
	if got := modelLabel(m, modelSelection(`{"provider":"codex","model":"gpt-5"}`)); got != "gpt-5" {
		t.Errorf("modelLabel v1: %q", got)
	}
	if got := modelLabel(m, nil); got != "" {
		t.Errorf("modelLabel nil: %q", got)
	}
}
