package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTreeProfileHandlerReturnsMeasuredJSON(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"),
		[]byte("module example.com/legacy\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "db", "migrations"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "db", "migrations", "0001.sql"),
		[]byte("CREATE TABLE orders (id INT);\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, _, err := handleTreeProfile(context.Background(), nil, treeProfileArgs{Dir: root})
	if err != nil {
		t.Fatalf("handleTreeProfile: %v", err)
	}
	text := toolText(t, res)
	for _, want := range []string{`"tree":"foreign"`, `"module":"example.com/legacy"`, `"orders"`} {
		if !strings.Contains(text, want) {
			t.Errorf("result missing %q:\n%s", want, text)
		}
	}
}

func TestTreeProfileHandlerRequiresDir(t *testing.T) {
	if _, _, err := handleTreeProfile(context.Background(), nil, treeProfileArgs{}); err == nil {
		t.Error("empty dir must fail")
	}
	if _, _, err := handleTreeProfile(context.Background(), nil, treeProfileArgs{Dir: t.TempDir() + "/nope"}); err == nil {
		t.Error("missing dir must fail")
	}
}

// TestTreeProfileForeignSummary pins spec 3.4: a foreign tree answers with its
// measured facts, five state counts and a note, never the 54 per-unit rows.
func TestTreeProfileForeignSummary(t *testing.T) {
	ctx := context.Background()

	// Partial foreign tree with a go.mod and a migration: facts survive.
	foreign := t.TempDir()
	if err := os.WriteFile(filepath.Join(foreign, "go.mod"),
		[]byte("module example.com/legacy\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(foreign, "db", "migrations"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(foreign, "db", "migrations", "0001.sql"),
		[]byte("CREATE TABLE orders (id INT);\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc := foreignProfileJSON(ctx, t, foreign)
	checkProfileSummary(t, "foreign with go.mod", doc, true)
	if doc["module"] != "example.com/legacy" {
		t.Errorf("module = %v, want example.com/legacy", doc["module"])
	}
	if !strings.Contains(strings.Join(toStrings(doc["tables"]), ","), "orders") {
		t.Errorf("tables = %v, want orders", doc["tables"])
	}

	// Text form: counts and note, no unit ids.
	res, _, err := handleTreeProfile(ctx, nil, treeProfileArgs{Dir: foreign, Format: "text"})
	if err != nil {
		t.Fatalf("handleTreeProfile text: %v", err)
	}
	text := toolText(t, res)
	for _, want := range []string{
		"tree: foreign", "note: not a gogogo checkout",
		"present: 0", "partial: 0", "trimmed: 0", "absent: ", "unmeasured: ",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("foreign text missing %q:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"whiteboard", "next:"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("foreign text still contains %q:\n%s", unwanted, text)
		}
	}

	// Empty dir: a measured foreign summary, not an error.
	checkProfileSummary(t, "empty dir", foreignProfileJSON(ctx, t, t.TempDir()), true)
}

// TestTreeProfileTemplateAndErrors pins the template detail and the error
// cases: missing dirs and file paths stay errors, a template checkout keeps
// the per-unit detail and next list.
func TestTreeProfileTemplateAndErrors(t *testing.T) {
	ctx := context.Background()

	if _, _, herr := handleTreeProfile(ctx, nil, treeProfileArgs{Dir: filepath.Join(t.TempDir(), "nope")}); herr == nil {
		t.Error("missing dir must fail")
	}
	file := filepath.Join(t.TempDir(), "file.txt")
	if werr := os.WriteFile(file, []byte("x\n"), 0o600); werr != nil {
		t.Fatal(werr)
	}
	if _, _, herr := handleTreeProfile(ctx, nil, treeProfileArgs{Dir: file}); herr == nil {
		t.Error("a file path must fail")
	}

	root := templateRoot(t)
	res, _, err := handleTreeProfile(ctx, nil, treeProfileArgs{Dir: root})
	if err != nil {
		t.Fatalf("handleTreeProfile(template): %v", err)
	}
	var tmpl struct {
		Tree  string `json:"tree"`
		Units []struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"units"`
		Next []string `json:"next"`
	}
	if err := json.Unmarshal([]byte(toolText(t, res)), &tmpl); err != nil {
		t.Fatalf("template JSON: %v", err)
	}
	if tmpl.Tree != "template" || len(tmpl.Units) == 0 || tmpl.Units[0].ID == "" {
		t.Errorf("template profile lost detail: tree=%q units=%d", tmpl.Tree, len(tmpl.Units))
	}
	for _, u := range tmpl.Units {
		if !profileStateWords[u.State] {
			t.Errorf("template unit %s state %q outside the five-word vocabulary", u.ID, u.State)
		}
	}
}

func foreignProfileJSON(ctx context.Context, t *testing.T, dir string) map[string]any {
	t.Helper()
	res, _, err := handleTreeProfile(ctx, nil, treeProfileArgs{Dir: dir})
	if err != nil {
		t.Fatalf("handleTreeProfile(%s): %v", dir, err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(toolText(t, res)), &doc); err != nil {
		t.Fatalf("foreign JSON: %v", err)
	}
	return doc
}

func checkProfileSummary(t *testing.T, name string, doc map[string]any, wantNote bool) {
	t.Helper()
	if doc["tree"] != "foreign" {
		t.Errorf("%s tree = %v, want foreign", name, doc["tree"])
	}
	if _, rows := doc["units"]; rows {
		t.Errorf("%s still carries per-unit rows", name)
	}
	if _, next := doc["next"]; next {
		t.Errorf("%s must not carry a next list", name)
	}
	if wantNote {
		note, _ := doc["note"].(string)
		if !strings.Contains(note, "not a gogogo checkout") {
			t.Errorf("%s note = %q, want it to say this is not a gogogo checkout", name, note)
		}
	}
	counts, ok := doc["counts"].(map[string]any)
	if !ok {
		t.Fatalf("%s has no counts: %v", name, doc)
	}
	if len(counts) != len(profileStateWords) {
		t.Errorf("%s counts keys = %v, want exactly the five state words", name, counts)
	}
	total := 0
	for word := range profileStateWords {
		n, ok := counts[word].(float64)
		if !ok {
			t.Errorf("%s counts missing %q: %v", name, word, counts)
		}
		total += int(n)
	}
	if total == 0 {
		t.Errorf("%s counts sum to 0, want the measured registry units", name)
	}
}

func toStrings(v any) []string {
	raw, _ := v.([]any)
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
