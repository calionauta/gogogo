package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMcpCompactOutput pins spec 1.2: the MCP tools answer compact JSON by
// default (no indentation bloat), format:"text" is the smaller agent summary,
// an unknown format is refused cleanly, and the JSON field names stay the ones
// MCP clients already parse.
func TestMcpCompactOutput(t *testing.T) {
	root := templateRoot(t)
	ctx := context.Background()
	answers := collectCompactAnswers(ctx, t, root)
	assertCompactJSONFields(t, answers)
	assertCompactText(t, answers)
	assertCompactPartialTree(ctx, t)
	assertCompactRejectsUnknownFormat(ctx, t, root)
}

type compactAnswer struct{ json, text string }

func collectCompactAnswers(ctx context.Context, t *testing.T, root string) map[string]compactAnswer {
	t.Helper()
	answers := map[string]compactAnswer{}
	collect := func(name string, call func(format string) (string, error)) {
		t.Helper()
		compact, err := call("")
		if err != nil {
			t.Fatalf("%s default: %v", name, err)
		}
		text, err := call("text")
		if err != nil {
			t.Fatalf("%s text: %v", name, err)
		}
		if strings.Contains(compact, "\n  ") || strings.Contains(compact, "\n\t") {
			t.Errorf("%s default JSON is indented; compact is the transport default: %.120s", name, compact)
		}
		if !allJSONDocs(compact) {
			t.Errorf("%s default answer is not JSON: %.120s", name, compact)
		}
		if len(text) == 0 {
			t.Errorf("%s text answer is empty", name)
		}
		if len(text) > len(compact) {
			t.Errorf("%s text (%d B) is larger than json (%d B)", name, len(text), len(compact))
		}
		answers[name] = compactAnswer{json: compact, text: text}
	}
	collect("tree_profile", func(format string) (string, error) {
		res, _, err := handleTreeProfile(ctx, nil, treeProfileArgs{Dir: root, Format: format})
		if err != nil {
			return "", err
		}
		return toolText(t, res), nil
	})
	collect("capabilities_list", func(format string) (string, error) {
		res, _, err := handleCapabilitiesList(ctx, nil, capabilitiesArgs{Format: format})
		if err != nil {
			return "", err
		}
		return toolText(t, res), nil
	})
	collect("advise_stack", func(format string) (string, error) {
		res, _, err := handleAdvise(ctx, nil, adviseArgs{Need: "todo list with login", Format: format})
		if err != nil {
			return "", err
		}
		return toolText(t, res), nil
	})
	collect("scaffold_plan", func(format string) (string, error) {
		res, _, err := handleScaffoldPlan(ctx, nil, scaffoldArgs{
			Name: "compact-probe", Shape: "web", Recipes: "none",
			Without: "credits,dagnats,genui,goakt,search,sounds,perf", Format: format,
		})
		return toolText(t, res), err
	})
	collect("recipe_list", func(format string) (string, error) {
		res, _, err := handleRecipeList(ctx, nil, recipeListArgs{Dir: root, Format: format})
		if err != nil {
			return "", err
		}
		return toolText(t, res), nil
	})
	collect("recipe_describe", func(format string) (string, error) {
		res, _, err := handleRecipeDescribe(ctx, nil, recipeDescribeArgs{ID: "todo", Dir: root, Format: format})
		if err != nil {
			return "", err
		}
		return toolText(t, res), nil
	})
	collect("recipe_status", func(format string) (string, error) {
		res, _, err := handleRecipeStatus(ctx, nil, recipeArgs{ID: "account", Dir: root, Format: format})
		if err != nil {
			return "", err
		}
		return toolText(t, res), nil
	})
	return answers
}

func assertCompactJSONFields(t *testing.T, answers map[string]compactAnswer) {
	t.Helper()
	// JSON field names and shapes stay what clients parse.
	var prof struct {
		Tree  string `json:"tree"`
		Units []struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"units"`
	}
	if err := json.Unmarshal([]byte(answers["tree_profile"].json), &prof); err != nil {
		t.Fatalf("tree_profile JSON shape broke: %v", err)
	}
	if prof.Tree == "" || len(prof.Units) == 0 || prof.Units[0].State == "" {
		t.Errorf("tree_profile lost tree/units/state fields: %+v", prof)
	}
	var caps []struct {
		ID   string `json:"id"`
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal([]byte(answers["capabilities_list"].json), &caps); err != nil {
		t.Fatalf("capabilities_list JSON shape broke: %v", err)
	}
	if len(caps) == 0 || caps[0].ID == "" || caps[0].Kind == "" {
		t.Errorf("capabilities_list lost id/kind fields: %+v", caps)
	}
	var plan struct {
		Name   string `json:"name"`
		DryRun bool   `json:"dryRun"`
	}
	if err := json.Unmarshal([]byte(answers["scaffold_plan"].json), &plan); err != nil {
		t.Fatalf("scaffold_plan JSON shape broke: %v", err)
	}
	if plan.Name != "compact-probe" || !plan.DryRun {
		t.Errorf("scaffold_plan lost name/dryRun fields: %+v", plan)
	}
	var recipes []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(answers["recipe_list"].json), &recipes); err != nil {
		t.Fatalf("recipe_list JSON shape broke: %v", err)
	}
	foundTodo := false
	for _, r := range recipes {
		foundTodo = foundTodo || r.ID == "todo"
	}
	if !foundTodo {
		t.Errorf("recipe_list JSON lost the todo row: %d rows", len(recipes))
	}
	var desc struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(answers["recipe_describe"].json), &desc); err != nil || desc.ID != "todo" {
		t.Errorf("recipe_describe JSON shape broke: id=%q err=%v", desc.ID, err)
	}
}

func assertCompactText(t *testing.T, answers map[string]compactAnswer) {
	t.Helper()
	// Text stays informative enough to act on: states, counts, next.
	if tp := answers["tree_profile"].text; !strings.Contains(tp, "tree: template") ||
		!strings.Contains(tp, "present:") || !strings.Contains(tp, "templ files:") {
		t.Errorf("tree_profile text lost tree/states/counts: %.300s", tp)
	}
	if cl := answers["capabilities_list"].text; !strings.Contains(cl, "capabilities:") ||
		!strings.Contains(cl, "feature=") || !strings.Contains(cl, "todo\tfeature\t") {
		t.Errorf("capabilities_list text lost counts/rows: %.300s", cl)
	}
	if sc := answers["scaffold_plan"].text; !strings.Contains(sc, "compact-probe") {
		t.Errorf("scaffold_plan text does not name the plan: %.300s", sc)
	}
	if rl := answers["recipe_list"].text; !strings.Contains(rl, "todo") {
		t.Errorf("recipe_list text does not name todo: %.300s", rl)
	}
	if rd := answers["recipe_describe"].text; !strings.Contains(rd, "todo") {
		t.Errorf("recipe_describe text does not name todo: %.300s", rd)
	}
}

func assertCompactPartialTree(ctx context.Context, t *testing.T) {
	t.Helper()
	// A partial template checkout still reads states and a next list in text.
	minDir := t.TempDir()
	for _, f := range []struct{ path, body string }{
		{"cmd/web/main.go", "package main\n"},
		{"internal/installer/run.go", "package installer\n"},
		{"go.mod", "module example.com/demo\n\ngo 1.27\n"},
	} {
		full := filepath.Join(minDir, filepath.FromSlash(f.path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(minDir, ".recipes"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, _, err := handleTreeProfile(ctx, nil, treeProfileArgs{Dir: minDir, Format: "text"})
	if err != nil {
		t.Fatalf("partial checkout text: %v", err)
	}
	partial := toolText(t, res)
	if !strings.Contains(partial, "absent:") || !strings.Contains(partial, "next:") {
		t.Errorf("partial tree_profile text lost absent/next: %.300s", partial)
	}
}

func assertCompactRejectsUnknownFormat(ctx context.Context, t *testing.T, root string) {
	t.Helper()
	// An unknown format fails with the tool's own clean message, before any work.
	bad := []struct {
		name string
		call func() error
	}{
		{"tree_profile", func() error {
			_, _, err := handleTreeProfile(ctx, nil, treeProfileArgs{Dir: root, Format: "yaml"})
			return err
		}},
		{"capabilities_list", func() error {
			_, _, err := handleCapabilitiesList(ctx, nil, capabilitiesArgs{Format: "yaml"})
			return err
		}},
		{"advise_stack", func() error {
			_, _, err := handleAdvise(ctx, nil, adviseArgs{Need: "x", Format: "yaml"})
			return err
		}},
		{"scaffold_plan", func() error {
			_, _, err := handleScaffoldPlan(ctx, nil, scaffoldArgs{Name: "x", Format: "yaml"})
			return err
		}},
		{"recipe_list", func() error {
			_, _, err := handleRecipeList(ctx, nil, recipeListArgs{Dir: root, Format: "yaml"})
			return err
		}},
		{"recipe_describe", func() error {
			_, _, err := handleRecipeDescribe(ctx, nil, recipeDescribeArgs{ID: "todo", Dir: root, Format: "yaml"})
			return err
		}},
		{"recipe_status", func() error {
			_, _, err := handleRecipeStatus(ctx, nil, recipeArgs{Dir: root, Format: "yaml"})
			return err
		}},
	}
	for _, tc := range bad {
		err := tc.call()
		if err == nil {
			t.Errorf("%s accepted format yaml", tc.name)
			continue
		}
		if !strings.Contains(err.Error(), `unknown format "yaml"`) || !strings.Contains(err.Error(), "want text|json") {
			t.Errorf("%s format error is not clean: %v", tc.name, err)
		}
	}
}

// allJSONDocs reports whether s is one or more concatenated JSON documents
// (recipe_status prints one per recipe).
func allJSONDocs(s string) bool {
	dec := json.NewDecoder(strings.NewReader(s))
	n := 0
	for {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return errors.Is(err, io.EOF) && n > 0
		}
		n++
	}
}
