// Installer engine: the generated AGENTS.md must keep the pin.
package installer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGeneratedAgentsKeepsTheToolchainPin is the regression test for a proof
// that fails on every real scaffold. writeAgents REPLACES the template's
// AGENTS.md, and internal/toolchain_pin_test.go requires that file to name the
// Go version go.mod pins. The generated file said nothing about the toolchain,
// so the proof ran a test its own output had just broken — and the failure read
// as "the trim broke the build", which is the false positive Spike 7 recorded.
func TestGeneratedAgentsKeepsTheToolchainPin(t *testing.T) {
	const version = "1.27.3"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"),
		[]byte("module example.com/app\n\ngo "+version+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeAgents(context.Background(), dir, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	// The pin test asks for the MINOR form ("Go 1.27", the level AGENTS.md
	// speaks elsewhere); a full patch contains it. Assert the same form, so
	// this test fails for exactly the reason the proof would.
	minor := version[:strings.LastIndex(version, ".")]
	if !strings.Contains(string(raw), "Go "+minor) {
		t.Fatalf("generated AGENTS.md does not name Go %s.\n"+
			"internal/toolchain_pin_test.go fails a tree whose AGENTS.md omits the "+
			"pin, so every real scaffold would fail its own proof.\n---\n%s", minor, raw)
	}
}

// TestGeneratedAgentsWithoutGoMod pins the fixture path: a synthetic tree has no
// go.mod, and writeAgents must still succeed rather than fail the scaffold over a
// line it cannot know.
func TestGeneratedAgentsWithoutGoMod(t *testing.T) {
	dir := t.TempDir()
	if err := writeAgents(context.Background(), dir, nil); err != nil {
		t.Fatalf("a tree without go.mod must still get AGENTS.md: %v", err)
	}
}

// TestGeneratedAgentsCommandsAndSkills pins the agent-facing half of the
// generated AGENTS.md: the Commands block (the evolution CLI install line, the
// make targets, the --verify flow) and the skills reading order. None of it is
// decoration — an agent dropped into the tree needs the command sequence and
// which skill to read first. The renamed-project and no-go.mod/no-skills cases
// are asserted too, because a rename moves skills/gogogo-ui to
// skills/<name>-ui and a fixture without a go.mod must still render.
func TestGeneratedAgentsCommandsAndSkills(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"),
		[]byte("module example.com/app\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeAgents(context.Background(), dir, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)

	for _, want := range []string{
		"## Commands",
		"go install github.com/calionauta/gogogo/cmd/gogogo@latest",
		"make dev",
		"make ci-local-fast",
		"make verify-local",
		"--verify",
		"gogogo verify --dir .",
		"## Skills",
		".agents/skills/",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("generated AGENTS.md missing %q\n---\n%s", want, doc)
		}
	}

	// Reading order: ui -> coding standards -> recipe authoring.
	order := []string{
		"skills/my-app-ui/SKILL.md",
		"skills/my-app-coding-standards/SKILL.md",
		"skills/my-app-recipe-authoring/SKILL.md",
	}
	last := -1
	for _, name := range order {
		at := strings.Index(doc, name)
		if at < 0 {
			t.Fatalf("generated AGENTS.md does not point at %s\n---\n%s", name, doc)
		}
		if at < last {
			t.Errorf("%s appears out of order (at %d, previous at %d)", name, at, last)
		}
		last = at
	}

	// A renamed project carries its own skill names, not the template's.
	renamed := t.TempDir()
	if werr := writeAgentsWith(context.Background(), renamed, "acme-shop", nil, nil); werr != nil {
		t.Fatal(werr)
	}
	raw, err = os.ReadFile(filepath.Join(renamed, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	shop := string(raw)
	for _, want := range []string{
		"skills/acme-shop-ui/SKILL.md",
		"skills/acme-shop-coding-standards/SKILL.md",
		"skills/acme-shop-recipe-authoring/SKILL.md",
		"acme-shop-mcp",
	} {
		if !strings.Contains(shop, want) {
			t.Errorf("renamed AGENTS.md missing %q\n---\n%s", want, shop)
		}
	}
	if strings.Contains(shop, "my-app") || strings.Contains(shop, "gogogo-ui") {
		t.Errorf("renamed AGENTS.md still names the template's project or skills\n---\n%s", shop)
	}

	// No go.mod and no skills/ directory: the tree has neither, and the
	// generated file must still be valid and carry both sections.
	bare := t.TempDir()
	if werr := writeAgentsWith(context.Background(), bare, "bare-app", nil, nil); werr != nil {
		t.Fatalf("a tree without go.mod or skills/ must still get AGENTS.md: %v", werr)
	}
	raw, err = os.ReadFile(filepath.Join(bare, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Commands", "## Skills", "bare-app-ui"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("bare-tree AGENTS.md missing %q", want)
		}
	}
}

// TestGeneratedAgentsNamesOnlyKeptUnits: the upstream-first paragraph must
// describe THIS tree. A lean scaffold (default `--recipes none`, each
// `--without` unit) must not claim whiteboard, offline-sync, credits or
// DagNats exist, while a full tree still names them. Foreign provenance names
// are ignored for the sentence and the output stays deterministic.
func TestGeneratedAgentsNamesOnlyKeptUnits(t *testing.T) {
	phrases := agentClaimPhrases()
	full := renderAgents(t, nil)
	assertAgentFullPhrases(t, full, phrases)
	assertAgentLeanRecipesNone(t)
	assertAgentAllRecipes(t)
	assertAgentWithoutLoop(t, phrases)
	assertAgentFullyTrimmed(t)
	assertAgentForeignProvenance(t, phrases)
	assertAgentRescaffoldHonesty(t, phrases)
}

func agentClaimPhrases() map[string]string {
	// #nosec G101 -- fixture phrases for generated AGENTS.md, not credentials.
	return map[string]string{
		unitDagnats:     "durable workflows (DagNats over JetStream)",
		unitWhiteboard:  "collaborative whiteboard (Loro CRDT)",
		unitOfflineSync: "durable offline writes",
		unitCredits:     "credits/BYOK ledger (ai-credits)",
		unitConfigView:  "admin surfaces",
	}
}

func renderAgents(t *testing.T, removed []string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"),
		[]byte("module example.com/app\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeAgentsWith(context.Background(), dir, "my-app", removed, nil); err != nil {
		t.Fatalf("writeAgentsWith(%v): %v", removed, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func assertAgentFullPhrases(t *testing.T, full string, phrases map[string]string) {
	t.Helper()
	// All recipes kept: every highlight is claimed, and the pointer to the
	// full inventory is present.
	if again := renderAgents(t, nil); again != full {
		t.Error("generated AGENTS.md is not deterministic")
	}
	for id, phrase := range phrases {
		if !strings.Contains(full, phrase) {
			t.Errorf("full tree does not name %s (%s)\n---\n%s", id, phrase, full)
		}
	}
	for _, want := range []string{
		"todo + realtime",
		"AI suggest (GoAI)",
		"auth (owned argon2id + sessions)",
		"docs/unit-contracts.md",
	} {
		if !strings.Contains(full, want) {
			t.Errorf("full tree is missing %q\n---\n%s", want, full)
		}
	}
}

func assertAgentLeanRecipesNone(t *testing.T) {
	t.Helper()
	// Default `--recipes none` over a clean fixture: every demo slice leaves,
	// so the sentence must not name todo or whiteboard.
	root := demoTree(t)
	leanPlan := scaffoldPlan{Keep: []keptUnit{{ID: "chat"}, {ID: "account"}}}
	if err := applyRecipeSelection(&leanPlan, options{dir: root}); err != nil {
		t.Fatalf("applyRecipeSelection: %v", err)
	}
	if err := writeAgentsForPlan(context.Background(), root, "my-app", leanPlan); err != nil {
		t.Fatalf("writeAgentsForPlan: %v", err)
	}
	lean := readOrEmpty(t, root, "AGENTS.md")
	for _, absent := range []string{
		"todo + realtime",
		"AI suggest (GoAI)",
		"collaborative whiteboard (Loro CRDT)",
	} {
		if strings.Contains(lean, absent) {
			t.Errorf("--recipes none tree claims trimmed %q\n---\n%s", absent, lean)
		}
	}
	for _, want := range []string{
		"durable workflows (DagNats over JetStream)",
		"durable offline writes",
		"credits/BYOK ledger (ai-credits)",
		"docs/unit-contracts.md",
	} {
		if !strings.Contains(lean, want) {
			t.Errorf("--recipes none tree lost kept %q\n---\n%s", want, lean)
		}
	}
}

func assertAgentAllRecipes(t *testing.T) {
	t.Helper()
	// `--recipes all`: demo slices stay, so todo/whiteboard are claimed again.
	allRoot := demoTree(t)
	allPlan := scaffoldPlan{}
	if err := applyRecipeSelection(&allPlan, options{dir: allRoot, recipes: recipesAll}); err != nil {
		t.Fatalf("applyRecipeSelection all: %v", err)
	}
	if err := writeAgentsForPlan(context.Background(), allRoot, "my-app", allPlan); err != nil {
		t.Fatalf("writeAgentsForPlan all: %v", err)
	}
	all := readOrEmpty(t, allRoot, "AGENTS.md")
	for _, want := range []string{"todo + realtime", "collaborative whiteboard (Loro CRDT)", "AI suggest (GoAI)"} {
		if !strings.Contains(all, want) {
			t.Errorf("--recipes all tree is missing %q\n---\n%s", want, all)
		}
	}
}

func assertAgentWithoutLoop(t *testing.T, phrases map[string]string) {
	t.Helper()
	// Each optional `--without` unit: a claim tied to the trimmed unit
	// disappears and the rest stay; trimming an unnamed unit leaves every
	// claim intact. Output is deterministic in every case.
	for _, id := range validWithoutIDs() {
		doc := renderAgents(t, []string{id})
		if again := renderAgents(t, []string{id}); again != doc {
			t.Errorf("trimming %s produced non-deterministic output", id)
		}
		phrase, named := phrases[id]
		if named && strings.Contains(doc, phrase) {
			t.Errorf("--without %s still claims %q\n---\n%s", id, phrase, doc)
		}
		for otherID, otherPhrase := range phrases {
			if otherID == id {
				continue
			}
			if !strings.Contains(doc, otherPhrase) {
				t.Errorf("--without %s dropped unrelated %s\n---\n%s", id, otherID, doc)
			}
		}
		if !named && !strings.Contains(doc, "todo + realtime") {
			t.Errorf("--without %s dropped unrelated todo claim\n---\n%s", id, doc)
		}
	}
}

func assertAgentFullyTrimmed(t *testing.T) {
	t.Helper()
	// Everything optional trimmed at once: only template core remains.
	allRemoved := append(append([]string{}, demoSlices...), validWithoutIDs()...)
	stripped := renderAgents(t, allRemoved)
	for _, gone := range []string{
		"todo + realtime",
		"AI suggest (GoAI)",
		"durable workflows (DagNats over JetStream)",
		"collaborative whiteboard (Loro CRDT)",
		"durable offline writes",
		"credits/BYOK ledger (ai-credits)",
		"admin surfaces",
	} {
		if strings.Contains(stripped, gone) {
			t.Errorf("fully trimmed tree still claims %q\n---\n%s", gone, stripped)
		}
	}
	for _, want := range []string{
		"auth (owned argon2id + sessions)",
		"background jobs + retry (goqite + retry-go)",
		"DaisyUI + themes",
		"docs/unit-contracts.md",
	} {
		if !strings.Contains(stripped, want) {
			t.Errorf("fully trimmed tree lost core %q\n---\n%s", want, stripped)
		}
	}
}

func assertAgentForeignProvenance(t *testing.T, phrases map[string]string) {
	t.Helper()
	// Foreign/unknown names never remove a claim, are still recorded as
	// provenance, and do not disturb determinism.
	foreign := renderAgents(t, []string{"foreign.widget", "not-a-real-unit"})
	if again := renderAgents(t, []string{"foreign.widget", "not-a-real-unit"}); again != foreign {
		t.Error("foreign provenance produced non-deterministic output")
	}
	for id, phrase := range phrases {
		if !strings.Contains(foreign, phrase) {
			t.Errorf("unknown provenance dropped known claim %s (%s)\n---\n%s", id, phrase, foreign)
		}
	}
	if !strings.Contains(foreign, "foreign.widget") || !strings.Contains(foreign, "not-a-real-unit") {
		t.Errorf("foreign provenance names were not recorded\n---\n%s", foreign)
	}
	mixed := renderAgents(t, []string{unitWhiteboard, "foreign.widget"})
	if strings.Contains(mixed, phrases[unitWhiteboard]) {
		t.Errorf("a real removal was lost beside a foreign name\n---\n%s", mixed)
	}
	if !strings.Contains(mixed, phrases[unitDagnats]) {
		t.Errorf("a foreign name dropped an unrelated claim\n---\n%s", mixed)
	}
}

func assertAgentRescaffoldHonesty(t *testing.T, phrases map[string]string) {
	t.Helper()
	// Re-scaffolding in place keeps the earlier trim's honesty.
	dir := t.TempDir()
	if err := writeAgentsWith(context.Background(), dir, "my-app", []string{unitWhiteboard}, nil); err != nil {
		t.Fatal(err)
	}
	if err := writeAgentsWith(context.Background(), dir, "my-app", nil, nil); err != nil {
		t.Fatal(err)
	}
	re := readOrEmpty(t, dir, "AGENTS.md")
	if strings.Contains(re, phrases[unitWhiteboard]) {
		t.Errorf("re-scaffold re-claimed a previously trimmed unit\n---\n%s", re)
	}
}

// TestGeneratedAgentsGoNavigation pins the Go navigation guidance: the
// generated AGENTS.md points an agent at the stdlib toolchain (`go doc`,
// `go list`) and mentions host gopls/Go MCP only as optional dev tools, never
// as something shipped in the product or a new dependency.
func TestGeneratedAgentsGoNavigation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"),
		[]byte("module example.com/app\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeAgentsWith(context.Background(), dir, "my-app", nil, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	for _, want := range []string{
		"## Navigating Go code",
		"go doc",
		"go list",
		"gopls",
		"optional",
		"not shipped",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("generated AGENTS.md missing Go navigation guidance %q\n---\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "go get gopls") || strings.Contains(doc, "add gopls") {
		t.Errorf("Go navigation guidance tells the reader to add a dependency\n---\n%s", doc)
	}
}
