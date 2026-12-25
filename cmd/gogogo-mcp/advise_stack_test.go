package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestAdviseStackPresetOnlyPayload pins the MCP surface of the preset-first
// answer: a matching need returns that preset's keep/remove units only.
func TestAdviseStackPresetOnlyPayload(t *testing.T) {
	ctx := context.Background()
	res, _, err := handleAdvise(ctx, nil, adviseArgs{Need: "todo list with login", Format: "json"})
	if err != nil {
		t.Fatalf("advise_stack: %v", err)
	}
	text := toolText(t, res)
	var doc map[string]any
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, ok := doc["rules"]; ok {
		t.Error("preset-only payload must omit rules")
	}
	if _, ok := doc["capabilities"]; ok {
		t.Error("preset-only payload must omit the capability dump")
	}
	presets, _ := doc["presets"].([]any)
	if len(presets) == 0 {
		t.Fatalf("preset-only payload carries no presets: %s", text)
	}
	first, _ := presets[0].(map[string]any)
	if first["name"] != "todo-app" {
		t.Errorf("first preset = %v, want todo-app", first["name"])
	}
	if keep, _ := first["keep"].([]any); len(keep) == 0 {
		t.Error("preset must carry keep units")
	}
	if remove, _ := first["remove"].([]any); len(remove) == 0 {
		t.Error("preset must carry remove units")
	}
}

// TestAdviseStackZeroMatchClosest pins the zero-match recovery: closest
// presets plus the slim capability index (id + summary, no removal paths).
func TestAdviseStackZeroMatchClosest(t *testing.T) {
	ctx := context.Background()
	res, _, err := handleAdvise(ctx, nil, adviseArgs{Need: "reconectando quando voltar", Format: "json"})
	if err != nil {
		t.Fatalf("advise_stack: %v", err)
	}
	text := toolText(t, res)
	var doc struct {
		Closest      []struct{ Name string } `json:"closest"`
		Capabilities []map[string]any        `json:"capabilities"`
		Rules        []string                `json:"rules"`
	}
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(doc.Closest) == 0 || doc.Closest[0].Name != "offline-first" {
		t.Fatalf("closest = %+v, want offline-first first", doc.Closest)
	}
	if len(doc.Capabilities) == 0 {
		t.Fatal("zero match must still list the slim capability index")
	}
	for _, c := range doc.Capabilities {
		if _, ok := c["remove"]; ok {
			t.Errorf("slim row %v carries a removal path", c["id"])
		}
		if c["id"] == "" || c["summary"] == "" {
			t.Errorf("slim row must carry id + summary: %v", c)
		}
	}
	if len(doc.Rules) != 0 {
		t.Errorf("zero-match default carries %d rules, want none", len(doc.Rules))
	}
}

// TestAdviseStackPTBraAliases pins the PT-BR and common-word aliases through
// the MCP handler: "tarefas" (todo) and "login" surface todo-app.
func TestAdviseStackPTBraAliases(t *testing.T) {
	ctx := context.Background()
	for _, need := range []string{"tarefas", "login", "lista de tarefas com login"} {
		res, _, err := handleAdvise(ctx, nil, adviseArgs{Need: need, Format: "json"})
		if err != nil {
			t.Fatalf("advise_stack(%q): %v", need, err)
		}
		text := toolText(t, res)
		var doc struct {
			Presets []struct{ Name string } `json:"presets"`
		}
		if err := json.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatalf("unmarshal(%q): %v", need, err)
		}
		found := false
		for _, p := range doc.Presets {
			if p.Name == "todo-app" {
				found = true
			}
		}
		if !found {
			t.Errorf("%q did not surface todo-app: %s", need, text)
		}
	}
}

// TestAdviseStackFullOptIn pins full:true and the empty-need full map.
func TestAdviseStackFullOptIn(t *testing.T) {
	ctx := context.Background()
	res, _, err := handleAdvise(ctx, nil, adviseArgs{Need: "todo list with login", Format: "json", Full: true})
	if err != nil {
		t.Fatalf("advise_stack full: %v", err)
	}
	full := toolText(t, res)
	var doc struct {
		Rules        []string         `json:"rules"`
		Capabilities []map[string]any `json:"capabilities"`
	}
	if uerr := json.Unmarshal([]byte(full), &doc); uerr != nil {
		t.Fatalf("unmarshal: %v", uerr)
	}
	if len(doc.Rules) == 0 {
		t.Error("full:true must restore the global rules")
	}
	withRemove := 0
	for _, c := range doc.Capabilities {
		if c["remove"] != "" && c["remove"] != nil {
			withRemove++
		}
	}
	if withRemove == 0 {
		t.Error("full:true must restore the removal paths")
	}

	// Empty need is the full map, so existing callers keep their answer.
	res, _, err = handleAdvise(ctx, nil, adviseArgs{Format: "json"})
	if err != nil {
		t.Fatalf("advise_stack empty need: %v", err)
	}
	empty := toolText(t, res)
	if !strings.Contains(empty, `"rules"`) || !strings.Contains(empty, `"remove"`) {
		t.Error("empty need must stay the full map")
	}
}

// TestAdviseStackCatalogReflectsFull pins the served catalog: the tool's
// params name the opt-in and the description tells the agent it exists.
func TestAdviseStackCatalogReflectsFull(t *testing.T) {
	for _, d := range toolCatalog {
		if d.name != "advise_stack" {
			continue
		}
		if !strings.Contains(d.params, "`full?`") {
			t.Errorf("advise_stack params %q must list the full opt-in", d.params)
		}
		if !strings.Contains(d.desc, "full:true") {
			t.Errorf("advise_stack desc must name full:true: %s", d.desc)
		}
		if strings.Contains(d.params, "confirm") {
			t.Error("advise_stack is read-only; it must not take confirm")
		}
		return
	}
	t.Fatal("advise_stack missing from the catalog")
}
