package installer

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// writeProfileScaffold writes the AGENTS.md a scaffold writes: the base marker
// plus the trim record, so the fixture is a realistic scaffolded tree.
func writeProfileScaffold(t *testing.T, root, removed, removedPaths string) {
	t.Helper()
	body := "# app\n\n## Trim provenance\n\n" +
		"scaffolded-from: calionauta/gogogo@v0.53.0\n" +
		"template-commit: abc1234\n" +
		"removed: " + removed + "\n"
	if removedPaths != "" {
		body += "removed-paths: " + removedPaths + "\n"
	}
	writeFile(t, root+"/AGENTS.md", body)
}

func TestProfileScaffoldReportsMeasuredTree(t *testing.T) {
	root := t.TempDir()
	writeProfileScaffold(t, root, "", "")
	writeFile(t, root+"/go.mod", `module github.com/me/app

go 1.27

require (
	github.com/go-chi/chi/v5 v5.2.1
	golang.org/x/tools v0.43.0 // indirect
)
`)
	writeFile(t, root+"/internal/queue/hub.go", "package queue\n")
	writeFile(t, root+"/internal/server/chi.go", "package server\n")
	writeFile(t, root+"/internal/dbschema/migrations/0001_init.sql",
		"CREATE TABLE IF NOT EXISTS users (id TEXT);\ncreate table todo_items (id TEXT);\n")
	writeFile(t, root+"/features/todo/components/page.templ", "<div>hi</div>\n")
	writeFile(t, root+"/.recipes/timer.yml", "id: timer\n")

	p, err := Profile(root)
	if err != nil {
		t.Fatalf("Profile: %v", err)
	}
	if p.Tree != profileScaffold || p.ScaffoldedFrom != "calionauta/gogogo@v0.53.0" {
		t.Errorf("tree = (%q, %q), want scaffold with the base", p.Tree, p.ScaffoldedFrom)
	}
	if p.Module != "github.com/me/app" || p.GoVersion != "1.27" {
		t.Errorf("module = (%q, %q)", p.Module, p.GoVersion)
	}
	if !slices.Equal(p.Requires, []string{"github.com/go-chi/chi/v5"}) {
		t.Errorf("requires = %v, want the direct dependency only", p.Requires)
	}
	if !slices.Equal(p.Receipts, []string{"timer"}) {
		t.Errorf("receipts = %v", p.Receipts)
	}
	if !slices.Equal(p.Tables, []string{"todo_items", "users"}) {
		t.Errorf("tables = %v", p.Tables)
	}
	if p.TemplFiles != 1 {
		t.Errorf("templ files = %d, want 1", p.TemplFiles)
	}
	states := map[string]string{}
	for _, u := range p.Units {
		states[u.ID] = u.State
	}
	if states["queue"] != unitPresent || states["server"] != unitPresent {
		t.Errorf("queue/server states = %q/%q, want present", states["queue"], states["server"])
	}
	if states["whiteboard"] != unitAbsent {
		t.Errorf("whiteboard state = %q, want absent (no owned path in the fixture)", states["whiteboard"])
	}
	// An absent unit whose dependsOn is absent must say so.
	for _, u := range p.Units {
		if u.ID == "notes" && (u.State != unitAbsent || len(u.BlockedBy) == 0) {
			t.Errorf("notes = %q blockedBy=%v, want absent with missing dependencies", u.State, u.BlockedBy)
		}
	}
	// Next never names a unit the scan found present, and never a blocked one.
	blocked := map[string]bool{}
	for _, u := range p.Units {
		if len(u.BlockedBy) > 0 {
			blocked[u.ID] = true
		}
	}
	for _, id := range p.Next {
		if states[id] == unitPresent || states[id] == unitPartial || blocked[id] {
			t.Errorf("next names %q (state %q, blocked %v)", id, states[id], blocked[id])
		}
	}
	if len(p.Next) == 0 {
		t.Error("next is empty on a tree that lacks most units")
	}
}

func TestProfileTrimmedUnitFromRecord(t *testing.T) {
	root := t.TempDir()
	// todo is a dependency-free feature, so a trimmed todo is directly
	// re-addable: state trimmed and named by next.
	writeProfileScaffold(t, root, "todo", "features/todo")
	writeFile(t, root+"/cmd/web/main.go", "package main\n")

	p, err := Profile(root)
	if err != nil {
		t.Fatalf("Profile: %v", err)
	}
	for _, u := range p.Units {
		if u.ID == "todo" && u.State != unitTrimmed {
			t.Errorf("todo state = %q, want trimmed", u.State)
		}
	}
	if !slices.Contains(p.Next, "todo") {
		t.Errorf("next = %v, want the trimmed todo offered back", p.Next)
	}
}

func TestProfileForeignTreeGivesFactsAndNoNext(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root+"/go.mod", "module example.com/legacy\n\ngo 1.22\n\nrequire github.com/labstack/echo/v4 v4.12.0\n")
	writeFile(t, root+"/pkg/handlers/orders.go", "package handlers\n")
	writeFile(t, root+"/db/migrations/0001.sql", "CREATE TABLE orders (id INT);\n")
	writeFile(t, root+"/legacy/notes.sql", "CREATE TABLE outside_migrations (id INT);\n")

	p, err := Profile(root)
	if err != nil {
		t.Fatalf("Profile: %v", err)
	}
	if p.Tree != profileForeign {
		t.Errorf("tree = %q, want foreign", p.Tree)
	}
	if !slices.Equal(p.Requires, []string{"github.com/labstack/echo/v4"}) {
		t.Errorf("requires = %v", p.Requires)
	}
	if !slices.Equal(p.Tables, []string{"orders"}) {
		t.Errorf("tables = %v, want only the migrations file", p.Tables)
	}
	if len(p.Next) != 0 {
		t.Errorf("next = %v, want empty on a foreign tree", p.Next)
	}
}

func TestProfileTemplateCheckoutIsMeasured(t *testing.T) {
	p, err := Profile(templateRootDir(t))
	if err != nil {
		t.Fatalf("Profile: %v", err)
	}
	if p.Tree != profileTemplate {
		t.Errorf("tree = %q, want template", p.Tree)
	}
	if p.Module == "" || p.GoVersion == "" || len(p.Requires) == 0 {
		t.Errorf("module facts missing: %+v", p)
	}
	if p.TemplFiles == 0 || len(p.Tables) == 0 {
		t.Errorf("scan found no templ/sql in the template: templ=%d tables=%v", p.TemplFiles, p.Tables)
	}
	var present int
	for _, u := range p.Units {
		if u.State == unitPresent {
			present++
		}
	}
	if present == 0 {
		t.Error("no unit reported present on the template")
	}
}

func TestProfileRefusesMissingOrFileDir(t *testing.T) {
	if _, err := Profile(""); err == nil {
		t.Error("empty dir must fail")
	}
	if _, err := Profile(t.TempDir() + "/nope"); err == nil {
		t.Error("missing dir must fail")
	}
	file := t.TempDir() + "/file.txt"
	writeFile(t, file, "x\n")
	if _, err := Profile(file); err == nil {
		t.Error("a file is not a tree")
	}
}

func TestProfileTextRendersStatesAndNext(t *testing.T) {
	p := TreeProfile{
		Tree: profileScaffold, ScaffoldedFrom: "calionauta/gogogo@v0.53.0",
		Module: "github.com/me/app", GoVersion: "1.27",
		Requires: []string{"github.com/go-chi/chi/v5"}, Receipts: []string{"timer"},
		Tables: []string{"users"}, TemplFiles: 3,
		Units: []UnitState{
			{ID: "queue", Kind: "core", State: unitPresent, Summary: "queue"},
			{ID: "whiteboard", Kind: "feature", State: unitTrimmed, Summary: "whiteboard"},
			{ID: "notes", Kind: "feature", State: unitAbsent, Summary: "notes", BlockedBy: []string{"collab"}},
		},
		Next: []string{"whiteboard"},
	}
	out := ProfileText(p)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for _, want := range []string{
		"tree: scaffold (scaffolded-from: calionauta/gogogo@v0.53.0)",
		"module: github.com/me/app  go 1.27",
		"tables: users",
		"templ files: 3",
		"present: queue",
		"trimmed: whiteboard",
		"absent: notes",
		"next: whiteboard",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("text missing line %q:\n%s", want, out)
		}
	}
}

func TestReadGoModSkipsCommentsAndIndirect(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root+"/go.mod", `module example.com/x

go 1.24

require (
	// a comment line inside the block
	github.com/real/dep v1.0.0
	github.com/indirect/dep v0.1.0 // indirect
)

require github.com/single/dep v2.0.0
`)
	module, goVer, requires := readGoMod(root)
	if module != "example.com/x" || goVer != "1.24" {
		t.Errorf("module = (%q, %q)", module, goVer)
	}
	if !slices.Equal(requires, []string{"github.com/real/dep", "github.com/single/dep"}) {
		t.Errorf("requires = %v", requires)
	}
}

func TestRunProfileFormats(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFile(t, root+"/go.mod", "module example.com/app\n\ngo 1.24\n")
	writeFile(t, root+"/cmd/web/main.go", "package main\n")

	var text bytes.Buffer
	if err := runProfile([]string{"--dir", root}, &text); err != nil {
		t.Fatalf("runProfile text: %v", err)
	}
	if !strings.Contains(text.String(), "tree: ") || !strings.Contains(text.String(), "module: example.com/app") {
		t.Errorf("text output missing facts: %q", text.String())
	}

	var js bytes.Buffer
	if err := runProfile([]string{"--dir", root, "--format", "json"}, &js); err != nil {
		t.Fatalf("runProfile json: %v", err)
	}
	var p TreeProfile
	if err := json.Unmarshal(js.Bytes(), &p); err != nil {
		t.Fatalf("json output not decodable: %v", err)
	}
	if p.Module != "example.com/app" {
		t.Errorf("json module = %q", p.Module)
	}

	if err := runProfile([]string{"--dir", root, "--format", "xml"}, &text); err == nil {
		t.Error("runProfile with bad format = nil, want error")
	}
	if err := runProfile(nil, &text); err == nil {
		t.Error("runProfile without dir = nil, want error")
	}
}
