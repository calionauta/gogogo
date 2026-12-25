// Tests for the compact preset-first advise payload (spec 1.1).
package installer

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestAdvisePresetOnlyPayload pins the preset-first contract: a need that
// matches a preset answers with that preset's keep/remove units only — no
// 54-row capability dump, no repeated global rules.
func TestAdvisePresetOnlyPayload(t *testing.T) {
	out, err := Advise("todo list with login", planFormatJSON, "", "")
	if err != nil {
		t.Fatalf("Advise: %v", err)
	}
	var doc adviseDoc
	if uerr := json.Unmarshal([]byte(out), &doc); uerr != nil {
		t.Fatalf("unmarshal: %v", uerr)
	}
	if doc.Scope != scopeTemplate {
		t.Fatalf("scope = %q, want template", doc.Scope)
	}
	if len(doc.Presets) == 0 || doc.Presets[0].Name != "todo-app" {
		t.Fatalf("presets = %+v, want todo-app first", doc.Presets)
	}
	if len(doc.Presets[0].Keep) == 0 || len(doc.Presets[0].Remove) == 0 {
		t.Errorf("preset must carry keep/remove units: %+v", doc.Presets[0])
	}
	if len(doc.Rules) != 0 {
		t.Errorf("preset-only payload carries %d rules, want none", len(doc.Rules))
	}
	if len(doc.Capabilities) != 0 {
		t.Errorf("preset-only payload carries %d capabilities, want none", len(doc.Capabilities))
	}
	if strings.Contains(out, `"rules"`) || strings.Contains(out, `"capabilities"`) {
		t.Errorf("preset-only JSON must omit rules and capabilities:\n%s", out)
	}

	text, err := Advise("todo list with login", planFormatText, "", "")
	if err != nil {
		t.Fatalf("Advise text: %v", err)
	}
	if !strings.Contains(text, "keep [") || !strings.Contains(text, "remove [") {
		t.Errorf("text must name the preset's keep/remove units:\n%s", text)
	}
	if strings.Contains(text, "capabilities (id") || strings.Contains(text, "rules:") {
		t.Errorf("text must not print the capability table or the rules:\n%s", text)
	}
	if !strings.Contains(text, "--full") {
		t.Errorf("text must point at the --full opt-in:\n%s", text)
	}
}

// TestAdviseZeroMatchClosestPresets pins the zero-match recovery: the closest
// presets (alias stem) plus the slim capability index (id + summary), with the
// full rows behind the opt-in.
func TestAdviseZeroMatchClosestPresets(t *testing.T) {
	doc := buildAdvise("reconectando quando voltar")
	if len(doc.Presets) != 0 {
		t.Fatalf("reconectando matched %+v, want zero exact matches", doc.Presets)
	}
	if len(doc.Closest) == 0 || doc.Closest[0].Name != "offline-first" {
		t.Fatalf("closest = %+v, want offline-first first", doc.Closest)
	}
	if len(doc.Capabilities) == 0 {
		t.Fatal("zero match must still show the slim capability index")
	}
	for _, c := range doc.Capabilities {
		if c.Kind != "" || c.Remove != "" || c.RuntimeOff != "" || len(c.Dirs) != 0 || len(c.Files) != 0 {
			t.Errorf("slim row %q carries full-map fields: %+v", c.ID, c)
		}
		if c.ID == "" || c.Summary == "" {
			t.Errorf("slim row must carry id + summary: %+v", c)
		}
	}
	if len(doc.Rules) != 0 {
		t.Errorf("zero-match default carries %d rules, want none (opt-in only)", len(doc.Rules))
	}
	if doc.FirstRun != nil {
		t.Error("zero match must omit the scaffold first-run")
	}

	text, err := Advise("reconectando quando voltar", planFormatText, "", "")
	if err != nil {
		t.Fatalf("Advise text: %v", err)
	}
	for _, want := range []string{"no preset matched", "closest: offline-first", "--full"} {
		if !strings.Contains(text, want) {
			t.Errorf("zero-match text missing %q:\n%s", want, text)
		}
	}

	// A need with nothing stem-close stays honest: no invented closest.
	if got := buildAdvise("quantum toaster firmware").Closest; len(got) != 0 {
		t.Errorf("quantum toaster firmware invented closest presets: %+v", got)
	}
}

// TestAdviseFullOptInRestoresTheMap pins --full / full:true: rules and the
// full capability rows (removal path, off switch, owned dirs) come back, and
// the empty need keeps the full map.
func TestAdviseFullOptInRestoresTheMap(t *testing.T) {
	out, err := AdviseFull("todo list with login", planFormatJSON, "", "", true)
	if err != nil {
		t.Fatalf("AdviseFull: %v", err)
	}
	var full adviseDoc
	if uerr := json.Unmarshal([]byte(out), &full); uerr != nil {
		t.Fatalf("unmarshal: %v", uerr)
	}
	if len(full.Rules) == 0 {
		t.Error("full payload must carry the global rules")
	}
	if len(full.Capabilities) == 0 {
		t.Fatal("full payload must carry the capability rows")
	}
	withRemove := 0
	for _, c := range full.Capabilities {
		if c.Remove != "" && c.Kind != "" {
			withRemove++
		}
	}
	if withRemove == 0 {
		t.Error("full rows must carry the removal path and kind")
	}
	if len(full.Presets) == 0 {
		t.Error("full payload must still name the matched presets")
	}

	// The zero-match default stays slim; --full widens it.
	slim, err := Advise("quantum toaster firmware", planFormatJSON, "", "")
	if err != nil {
		t.Fatalf("Advise: %v", err)
	}
	if strings.Contains(slim, `"remove"`) {
		t.Error("default zero-match payload must not carry removal paths")
	}
	wide, err := AdviseFull("quantum toaster firmware", planFormatJSON, "", "", true)
	if err != nil {
		t.Fatalf("AdviseFull: %v", err)
	}
	if !strings.Contains(wide, `"remove"`) || !strings.Contains(wide, `"rules"`) {
		t.Error("--full zero-match payload must carry rules and removal paths")
	}
}

// TestAdvisePTBraAndCommonAliases pins the alias vocabulary: PT-BR words
// (accents folded) and the common words todo/list/login surface a preset
// instead of zero-matching into a dump.
func TestAdvisePTBraAndCommonAliases(t *testing.T) {
	cases := []struct{ need, preset string }{
		{"lista de tarefas", "todo-app"},
		{"login com contas", "todo-app"},
		{"tarefas do time", "todo-app"},
		{"quadro colaborativo", "realtime-collab"},
		{"notificação por email", "notifications"},
		{"sincronização offline", "offline-first"},
		{"sem internet", "offline-first"},
		{"painel de administração", "admin-inspect"},
		{"conteúdo com rascunho", "content-model"},
		{"oficina com convidados", "public-rooms"},
		{"fluxo durável com etapas", "durable-workflows"},
		{"assistente de ia", "ai-features"},
		{"som de retorno", "sound-feedback"},
	}
	for _, tc := range cases {
		found := false
		for _, p := range buildAdvise(tc.need).Presets {
			if p.Name == tc.preset {
				found = true
			}
		}
		if !found {
			t.Errorf("%q did not match %s: %+v", tc.need, tc.preset, buildAdvise(tc.need).Presets)
		}
	}
}

// TestAdvisePTBraAliasesDoNotHijackScopes pins the scope edge cases: a PT-BR
// stdlib-only need still lands on go-standards, and a PT-BR need pointed at a
// foreign tree still lands on foreign-tree with its copy surface.
func TestAdvisePTBraAliasesDoNotHijackScopes(t *testing.T) {
	std := buildAdvise("servidor em Go sem dependências")
	if std.Scope != scopeGoStdlib {
		t.Errorf("PT-BR stdlib need → %q, want go-standards", std.Scope)
	}
	if len(std.Capabilities) != 0 {
		t.Errorf("PT-BR stdlib need carries %d capabilities, want none", len(std.Capabilities))
	}

	foreign := t.TempDir()
	writeFile(t, foreign+"/go.mod", "module example.com/x\n\ngo 1.22\n")
	doc := buildAdviseIn("colaboração em tempo real", foreign)
	if doc.Scope != scopeForeignTree {
		t.Fatalf("PT-BR need on a foreign tree → %q, want foreign-tree", doc.Scope)
	}
	copyPaths := 0
	for _, c := range doc.Capabilities {
		copyPaths += len(c.Dirs) + len(c.Files)
	}
	if copyPaths == 0 {
		t.Error("foreign tree must keep its copy surface")
	}
}

// TestAdviseShortWordsNeverPrefixMatch pins the short-word rule against the
// new PT-BR aliases: "ia" (2 letters) and "som" (3) only match exactly.
func TestAdviseShortWordsNeverPrefixMatch(t *testing.T) {
	if doc := buildAdvise("ajuda com iaque"); len(doc.Presets) != 0 {
		for _, p := range doc.Presets {
			if p.Name == "ai-features" {
				t.Error(`"iaque" matched ai-features via the 2-letter alias "ia"`)
			}
		}
	}
	for _, p := range buildAdvise("salary report").Presets {
		if p.Name == "room-authority" {
			t.Error(`"salary" matched room-authority via a PT-BR prefix`)
		}
	}
}

// TestAdviseFullRejectsUnknownFormat keeps the format gate: adding the opt-in
// must not widen what the command accepts.
func TestAdviseFullRejectsUnknownFormat(t *testing.T) {
	if _, err := AdviseFull("todo", "yaml", "", "", true); err == nil {
		t.Fatal("AdviseFull must reject an unknown format")
	}
	if _, err := AdviseFull("todo", planFormatJSON, "", "yolo", true); err == nil {
		t.Fatal("AdviseFull must reject an unknown intent")
	}
}
