package main

import (
	"os"
	"strings"
	"testing"
)

// TestAdoptRuleSingleOwner pins the ask-before-scaffold rule to one owner:
// skills/gogogo-adopt/SKILL.md carries the full procedure, and every surface
// an agent reads first (MCP instructions, llms.txt, repo AGENTS.md) links to
// that skill instead of keeping a copy that can drift from it.
func TestAdoptRuleSingleOwner(t *testing.T) {
	read := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile("../../" + rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(data)
	}

	const skillPath = "skills/gogogo-adopt/SKILL.md"
	skill := read(skillPath)

	for _, want := range []struct{ name, needle string }{
		{"the rule itself", "Never scaffold a product without asking the operator first."},
		{"the three-step route", "advise_stack"},
		{"the preview step", "scaffold_plan"},
		{"the ask step", "ASK THE USER"},
		{"the apply step", "scaffold_apply"},
		{"confirm is not consent", "**not** a substitute for"},
		{"the same rule for features and recipes", "new_feature"},
		{"the same rule for recipe installs", "recipe_install"},
	} {
		if !strings.Contains(skill, want.needle) {
			t.Errorf("%s is missing %s (%q) — it is the rule's single owner", skillPath, want.name, want.needle)
		}
	}

	// The skill path agents load is the same file: .agents/skills/gogogo-adopt
	// is a symlink into skills/, and a broken link would orphan the rule.
	linked := read(".agents/skills/gogogo-adopt/SKILL.md")
	if linked != skill {
		t.Errorf(".agents/skills/gogogo-adopt/SKILL.md differs from %s — agents load a stale copy", skillPath)
	}

	// Surfaces that must point at the skill, not restate its procedure.
	linkers := []string{
		"internal/prompts/files/mcp/server-instructions.prompt",
		"llms.txt",
		"AGENTS.md",
	}
	for _, rel := range linkers {
		text := read(rel)
		if !strings.Contains(text, "gogogo-adopt") {
			t.Errorf("%s never links to the gogogo-adopt skill — an agent reading it learns no owner for the rule", rel)
		}
		for _, copied := range []struct{ name, needle string }{
			{"the rule sentence", "Never scaffold a product without asking the operator first."},
			{"the confirm disclaimer", "not a substitute for asking"},
			{"the quote-the-plan step", "dropped slices and the kept ones"},
		} {
			if strings.Contains(text, copied.needle) {
				t.Errorf("%s restates %s from %s — link to the skill instead of copying it", rel, copied.name, skillPath)
			}
		}
	}
}
