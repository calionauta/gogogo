package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// planProbe returns a scaffold_plan caller pinned to one temp probe dir.
func planProbe(t *testing.T) func(format string, args scaffoldArgs) (string, map[string]any) {
	t.Helper()
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "probe")
	return func(format string, args scaffoldArgs) (string, map[string]any) {
		t.Helper()
		args.Name, args.Owner, args.Dir, args.Shape, args.Format = "probe", "acme", dir, "web", format
		res, _, err := handleScaffoldPlan(ctx, nil, args)
		if err != nil {
			t.Fatalf("scaffold_plan(%+v): %v", args, err)
		}
		out := toolText(t, res)
		if format == "text" {
			return out, nil
		}
		var doc map[string]any
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatalf("scaffold_plan JSON: %v\n%s", err, out)
		}
		return out, doc
	}
}

// TestScaffoldPlanSummary pins spec 1.4 on the MCP surface: scaffold_plan
// answers with summary counts, an explicit dropped list, the concrete next
// command, and checks split into what the fast proof ran vs what it deferred.
func TestScaffoldPlanSummary(t *testing.T) {
	call := planProbe(t)
	_, doc := call("", scaffoldArgs{Recipes: "none", Without: "credits,dagnats"})
	summary, ok := doc["summary"].(map[string]any)
	if !ok {
		t.Fatalf("plan has no summary object: %v", doc["summary"])
	}
	keepAny, _ := doc["keepUnits"].([]any)
	keepUnits := len(keepAny)
	summaryKeep, _ := summary["keepUnits"].(float64)
	if int(summaryKeep) != keepUnits {
		t.Errorf("summary.keepUnits = %v, want %d (len(keepUnits))", summary["keepUnits"], keepUnits)
	}
	summaryDrop, _ := summary["dropUnits"].(float64)
	if summaryDrop <= 0 {
		t.Errorf("summary.dropUnits = %v, want > 0 for --recipes none", summary["dropUnits"])
	}
	droppedRecipes, _ := doc["dropRecipes"].([]any)
	summaryDropRecipes, _ := summary["dropRecipes"].(float64)
	if int(summaryDropRecipes) != len(droppedRecipes) {
		t.Errorf("summary.dropRecipes = %v, want len(dropRecipes)", summary["dropRecipes"])
	}

	dropped, ok := doc["dropped"].([]any)
	if !ok {
		t.Fatalf("plan has no explicit dropped list: %v", doc["dropped"])
	}
	ids := make([]string, 0, len(dropped))
	for _, d := range dropped {
		s, _ := d.(string)
		ids = append(ids, s)
	}
	for _, want := range []string{"chat", "credits", "dagnats"} {
		if !slices.Contains(ids, want) {
			t.Errorf("dropped missing %q: %v", want, ids)
		}
	}

	next, _ := doc["next"].(string)
	for _, want := range []string{"--name probe", "--yes", "--recipes none", "--without credits,dagnats"} {
		if !strings.Contains(next, want) {
			t.Errorf("next = %q, want it to carry %q", next, want)
		}
	}

	checks, ok := doc["checks"].(map[string]any)
	if !ok {
		t.Fatalf("plan has no checks object: %v", doc["checks"])
	}
	verified := strings.Join(stringsOf(checks["verified"]), "\n")
	if !strings.Contains(verified, "go build ./cmd/web") {
		t.Errorf("verified missing the build proof:\n%s", verified)
	}
	for _, forbidden := range []string{"check-docs", "generate --check", "generate --only css", "go test ./..."} {
		if strings.Contains(verified, forbidden) {
			t.Errorf("fast proof claims %q as verified:\n%s", forbidden, verified)
		}
	}
	deferred := strings.Join(stringsOf(checks["deferred"]), "\n")
	for _, want := range []string{"make check-docs", "make check-surface", "generate --check", "generate --only css", "go test ./..."} {
		if !strings.Contains(deferred, want) {
			t.Errorf("deferred missing %q:\n%s", want, deferred)
		}
	}
	deferredCmd, _ := checks["deferredCommand"].(string)
	if !strings.Contains(deferredCmd, "verify --dir") || !strings.Contains(deferredCmd, "go test ./...") {
		t.Errorf("deferredCommand = %q, want the verify run named", deferredCmd)
	}
}

// TestScaffoldPlanTextAndAllRecipes pins the dry-run text/JSON parity and the
// all-recipes-kept shape: an explicit empty dropped list, never omitted.
func TestScaffoldPlanTextAndAllRecipes(t *testing.T) {
	call := planProbe(t)
	_, doc := call("", scaffoldArgs{Recipes: "none", Without: "credits,dagnats"})
	next, _ := doc["next"].(string)
	checks, _ := doc["checks"].(map[string]any)
	deferredCmd, _ := checks["deferredCommand"].(string)

	// format:"text" says the same thing (dry-run JSON/text parity).
	text, _ := call("text", scaffoldArgs{Recipes: "none", Without: "credits,dagnats"})
	for _, want := range append([]string{next, deferredCmd, "chat", "credits"}, stringsOf(checks["verified"])...) {
		if !strings.Contains(text, want) {
			t.Errorf("text plan omits %q:\n%s", want, text)
		}
	}

	_, all := call("", scaffoldArgs{Recipes: "all"})
	allSummary, _ := all["summary"].(map[string]any)
	dropRecipes, _ := allSummary["dropRecipes"].(float64)
	keepRecipes, _ := allSummary["keepRecipes"].(float64)
	if dropRecipes != 0 || keepRecipes == 0 {
		t.Errorf("all-kept summary = %v, want dropRecipes 0 and keepRecipes > 0", allSummary)
	}
	if list, ok := all["dropped"].([]any); !ok || len(list) != 0 {
		t.Errorf("all-kept dropped = %v, want an explicit empty list", all["dropped"])
	}
	allNext, _ := all["next"].(string)
	if !strings.Contains(allNext, "--recipes all") {
		t.Errorf("all-kept next = %q, want --recipes all", allNext)
	}
}

func stringsOf(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
