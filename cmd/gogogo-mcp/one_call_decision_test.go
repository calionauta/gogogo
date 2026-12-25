package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// profileStateWords is the one unit-state vocabulary: the same five words in a
// profile summary, on an advise capability row, and in tree_profile.
var profileStateWords = map[string]bool{
	"present": true, "partial": true, "trimmed": true, "absent": true, "unmeasured": true,
}

// TestOneCallDecisionSurfaces pins spec 1.3: one call is one decision. Passing
// `dir` embeds the compact profile summary in advise_stack and scaffold_plan,
// so an agent does not chain tree_profile + advise_stack + scaffold_plan; the
// summary is counts-only (never the 54-row unit table), and both surfaces
// speak the five-word state vocabulary.
func TestOneCallDecisionSurfaces(t *testing.T) {
	root := templateRoot(t)
	ctx := context.Background()
	checkAdviseCheckout(ctx, t, root)
	checkAdviseForeign(ctx, t)
	checkAdviseEmptyNeed(ctx, t, root)
	checkScaffoldPlanProfile(ctx, t)
}

func handleAdviseDoc(ctx context.Context, t *testing.T, args adviseArgs) map[string]any {
	t.Helper()
	res, _, err := handleAdvise(ctx, nil, args)
	if err != nil {
		t.Fatalf("advise_stack(%+v): %v", args, err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(toolText(t, res)), &doc); err != nil {
		t.Fatalf("unmarshal advise_stack: %v", err)
	}
	return doc
}

// profileSummaryOf asserts parent[key] is a counts-only summary speaking the
// five state words, and returns it.
func profileSummaryOf(t *testing.T, parent map[string]any) map[string]any {
	t.Helper()
	const key = "profile"
	p, ok := parent[key].(map[string]any)
	if !ok {
		t.Fatalf("%s carries no %s summary: %v", key, key, parent)
	}
	if _, rows := p["units"]; rows {
		t.Errorf("%s summary must carry no per-unit rows (tree_profile is the detail view)", key)
	}
	counts, ok := p["counts"].(map[string]any)
	if !ok {
		t.Fatalf("%s summary has no counts: %v", key, p)
	}
	if len(counts) != len(profileStateWords) {
		t.Errorf("%s counts keys = %v, want exactly the five state words", key, counts)
	}
	total := 0
	for word := range profileStateWords {
		n, ok := counts[word].(float64)
		if !ok {
			t.Errorf("%s counts missing %q: %v", key, word, counts)
		}
		total += int(n)
	}
	if total == 0 {
		t.Errorf("%s counts sum to 0, want the measured registry units", key)
	}
	return p
}

// checkCapabilityStates asserts the table is present and every row carries one
// of the five state words; wantRemove also requires the removal path (the
// empty-need full map).
func checkCapabilityStates(t *testing.T, doc map[string]any, wantRemove bool) {
	t.Helper()
	raw, _ := doc["capabilities"].([]any)
	if len(raw) == 0 {
		t.Fatal("expected the capability table")
	}
	for _, c := range raw {
		row, _ := c.(map[string]any)
		state, _ := row["state"].(string)
		if !profileStateWords[state] {
			t.Errorf("capability %v state %q outside the five-word vocabulary", row["id"], state)
		}
		if wantRemove && row["remove"] == nil {
			t.Errorf("empty-need row %v lost its removal path", row["id"])
		}
	}
}

// checkAdviseCheckout: the preset decision on a gogogo checkout carries the
// measured summary in the same response; no dir means nothing measured.
func checkAdviseCheckout(ctx context.Context, t *testing.T, root string) {
	t.Helper()
	doc := handleAdviseDoc(ctx, t, adviseArgs{Need: "todo list with login", Dir: root, Format: "json"})
	p := profileSummaryOf(t, doc)
	if p["tree"] != "template" {
		t.Errorf("profile.tree = %v, want template", p["tree"])
	}
	if p["module"] == nil || p["module"] == "" {
		t.Errorf("profile.module missing: %v", p)
	}
	if next, ok := p["next"]; ok {
		if _, isList := next.([]any); !isList {
			t.Errorf("profile.next must be a list: %v", next)
		}
	}

	doc = handleAdviseDoc(ctx, t, adviseArgs{Need: "todo list with login", Format: "json"})
	if _, ok := doc["profile"]; ok {
		t.Error("advise_stack without dir must omit profile")
	}
}

// checkAdviseForeign: a foreign tree gets the counts summary with no per-unit
// rows, and its copy-surface rows speak the same five words.
func checkAdviseForeign(ctx context.Context, t *testing.T) {
	t.Helper()
	foreign := t.TempDir()
	if err := os.WriteFile(filepath.Join(foreign, "go.mod"),
		[]byte("module example.com/workshop\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc := handleAdviseDoc(ctx, t, adviseArgs{Need: "realtime whiteboard", Dir: foreign, Format: "json"})
	if got := profileSummaryOf(t, doc)["tree"]; got != "foreign" {
		t.Errorf("foreign profile.tree = %v, want foreign", got)
	}
	checkCapabilityStates(t, doc, false)
}

// checkAdviseEmptyNeed: an empty need still returns the full map, plus the
// summary and a state on every row.
func checkAdviseEmptyNeed(ctx context.Context, t *testing.T, root string) {
	t.Helper()
	doc := handleAdviseDoc(ctx, t, adviseArgs{Dir: root, Format: "json"})
	profileSummaryOf(t, doc)
	if _, ok := doc["rules"]; !ok {
		t.Error("empty need must stay the full map")
	}
	checkCapabilityStates(t, doc, true)
}

// checkScaffoldPlanProfile: scaffold_plan embeds the same summary on an
// existing tree and omits it on a fresh path.
func checkScaffoldPlanProfile(ctx context.Context, t *testing.T) {
	t.Helper()
	existing := t.TempDir()
	if err := os.WriteFile(filepath.Join(existing, "go.mod"),
		[]byte("module example.com/existing\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := scaffoldPlanDoc(ctx, t, existing)
	if err != nil {
		t.Fatalf("scaffold_plan existing: %v", err)
	}
	if got := profileSummaryOf(t, plan)["tree"]; got != "foreign" {
		t.Errorf("plan profile.tree = %v, want foreign", got)
	}
	if _, ok := plan["keepUnits"]; !ok {
		t.Errorf("profile summary replaced the plan body: %v", plan)
	}

	fresh := filepath.Join(t.TempDir(), "not-there-yet")
	plan, err = scaffoldPlanDoc(ctx, t, fresh)
	if err != nil {
		t.Fatalf("scaffold_plan fresh: %v", err)
	}
	if _, ok := plan["profile"]; ok {
		t.Error("scaffold_plan on a fresh path must omit profile (nothing to measure)")
	}
}

func scaffoldPlanDoc(ctx context.Context, t *testing.T, dir string) (map[string]any, error) {
	t.Helper()
	res, _, err := handleScaffoldPlan(ctx, nil, scaffoldArgs{
		Name: "probe", Dir: dir, Recipes: "none", Format: "json",
	})
	if err != nil {
		return nil, err
	}
	var plan map[string]any
	if uerr := json.Unmarshal([]byte(toolText(t, res)), &plan); uerr != nil {
		t.Fatalf("unmarshal scaffold_plan: %v", uerr)
	}
	return plan, nil
}
