package installer

import (
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReplaceBareNameKeepsIdentifiersValid is the guard for the hyphenated
// product name: an identifier that merely CONTAINS the template's name (the
// module-root package, the JS client-id global) must stay a valid identifier,
// while the bare name in prose, paths and module-qualified strings still takes
// the product name as written.
func TestReplaceBareNameKeepsIdentifiersValid(t *testing.T) {
	requireTemplateIdentity(t)
	in := strings.Join([]string{
		"package gogogofullstacktemplate",
		"window.__gogogoClientID",
		"const gogogo_auth = 1",
		"see gogogo and ./cmd/gogogo/main.go and gogogo-mcp",
	}, "\n")
	got := replaceBareName(in, "gogogo", "bussola-coletiva-gogogo")
	want := strings.Join([]string{
		"package bussolacoletivagogogofullstacktemplate",
		"window.__bussolacoletivagogogoClientID",
		"const bussolacoletivagogogo_auth = 1",
		"see bussola-coletiva-gogogo and ./cmd/bussola-coletiva-gogogo/main.go and bussola-coletiva-gogogo-mcp",
	}, "\n")
	if got != want {
		t.Fatalf("replaceBareName =\n%s\nwant\n%s", got, want)
	}
	// A name with no hyphen is a plain rename everywhere: the identifier form
	// and the written name are the same string.
	same := replaceBareName("gogogofullstacktemplate gogogo", "gogogo", "myapp")
	if same != "myappfullstacktemplate myapp" {
		t.Fatalf("hyphenless rename = %q", same)
	}
}

// TestPruneUnusedImportLinesDropsOnlyTheOrphaned keeps the pass surgical: a
// spec nothing names goes, a used one, a blank one and a dot import stay.
func TestPruneUnusedImportLinesDropsOnlyTheOrphaned(t *testing.T) {
	src := []string{
		"package server",
		"",
		"import (",
		"\t\"context\"",
		"\t\"github.com/calionauta/gogogo/internal/db\"",
		"\t_ \"embed\"",
		"\t. \"strings\"",
		"\tdbgen \"github.com/calionauta/gogogo/internal/db/sqlcgen\"",
		"\t\"github.com/go-chi/chi/v5\"",
		")",
		"",
		"func f() {",
		"\t_ = context.Background()",
		"\t_ = dbgen.New",
		"\t_ = chi.NewRouter",
		"}",
	}
	got := strings.Join(pruneUnusedImportLines(src), "\n")
	if strings.Contains(got, "internal/db\"") {
		t.Fatalf("orphaned import kept:\n%s", got)
	}
	// A `/vN` import is named after the segment before the suffix, not "v5".
	keep := []string{
		`"context"`, `_ "embed"`, `. "strings"`, `dbgen "github.com`,
		`"github.com/go-chi/chi/v5"`,
	}
	for _, want := range keep {
		if !strings.Contains(got, want) {
			t.Fatalf("live import %s dropped:\n%s", want, got)
		}
	}
	// A block whose every spec went goes whole: no empty `import ()` is left.
	only := []string{"package p", "", "import (", "\t\"os\"", ")", "", "func f() {}"}
	if got := strings.Join(pruneUnusedImportLines(only), "\n"); strings.Contains(got, "import") {
		t.Fatalf("empty import block left:\n%s", got)
	}
	// A file that does not parse is left alone rather than half-edited.
	broken := []string{"package p", "import (", "\t\"os\"", ""}
	if got := pruneUnusedImportLines(broken); strings.Join(got, "\n") != strings.Join(broken, "\n") {
		t.Fatalf("broken file rewritten: %q", got)
	}
}

// writeTidyFixture writes one file of a fixture tree.
func writeTidyFixture(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// tidyFixture builds a tree holding one kept feature and the leftovers of a
// dropped one: the registry row, its doc section and the stylesheet rules that
// only it named.
func tidyFixture(t *testing.T, root string) {
	t.Helper()
	writeTidyFixture(t, root, "features/kept/components/row.templ", `<div class="ui-row"></div>`)
	writeTidyFixture(t, root, "features/kept/handlers/chi.go", "package handlers\n")
	writeTidyFixture(t, root, "internal/queue/queue.go", "package queue\n")
	writeTidyFixture(t, root, "cmd/check-secrets-env/main.go",
		"package main\n\nvar ownerFiles = []string{\n\t\"internal/queue/queue.go\",\n\t\"cmd/gui/main.go\",\n}\n")
	writeTidyFixture(t, root, "docs/kit.md",
		"`is-kept` and `app-live` are named by the docs, so they stay live\n")
	writeTidyFixture(t, root, "internal/ui/registry.json", `{
  "version": 1,
  "note": "test",
  "entries": [
    {
      "id": "kept-row",
      "title": "Row",
      "when": "w",
      "avoid": "a",
      "source": "features/kept/components/row.templ",
      "shows": ["ui-row"],
      "doc": "docs/ui-compositions.md#1-kept-row"
    },
    {
      "id": "gone-row",
      "title": "Gone",
      "when": "w",
      "avoid": "a",
      "source": "features/gone/components/row.templ",
      "shows": ["ui-gone"],
      "doc": "docs/ui-compositions.md#2-gone-row"
    }
  ]
}
`)
	writeTidyFixture(t, root, "docs/ui-compositions.md", `# UI compositions

## 1. Kept row

Live prose.

## 2. Gone row

Dead prose.

## Why these and not others

Trailing prose.
`)
	writeTidyFixture(t, root, "web/resources/static/chrome.css", `/* kept rules */
.ui-row { padding: 0; }

.is-kept { color: red; }

.is-empty { display: none; }

.chat-layout.is-empty { justify-content: center; }

.chat-layout:not(.is-empty) .dock { margin-top: auto; }

.app-dead { color: blue; }
.app-dead::backdrop { color: blue; }
.app-live, .app-dead2 { color: green; }
`)
	writeTidyFixture(t, root, "cmd/check-flatdeps/main.go", `package main

var flatPackages = []string{
	"github.com/example/p/internal/queue",
	"github.com/example/p/features/kept/handlers",
	"github.com/example/p/features/gone/handlers",
}

var sqlOpenOwners = []string{"internal/queue/", "features/gone/"}

var serviceLayerFeatures = []string{"gone"}
`)
}

// assertTidyResult checks that the fixture's dangling references went and the
// live ones stayed.
func assertTidyResult(t *testing.T, root string) {
	t.Helper()
	read := func(rel string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	reg := read("internal/ui/registry.json")
	if strings.Contains(reg, "gone-row") || !strings.Contains(reg, "kept-row") {
		t.Fatalf("registry = %s", reg)
	}
	doc := read("docs/ui-compositions.md")
	if strings.Contains(doc, "## 2. Gone row") || !strings.Contains(doc, "## 1. Kept row") ||
		!strings.Contains(doc, "## Why these and not others") {
		t.Fatalf("doc =\n%s", doc)
	}
	css := read("web/resources/static/chrome.css")
	for _, gone := range []string{
		".is-empty {", ".chat-layout.is-empty {", ".app-dead {",
		".chat-layout:not(.is-empty) .dock {",
	} {
		if strings.Contains(css, gone) {
			t.Fatalf("dead rule %q kept:\n%s", gone, css)
		}
	}
	for _, live := range []string{".ui-row {", ".is-kept {", ".app-live {"} {
		if !strings.Contains(css, live) {
			t.Fatalf("live rule %q dropped:\n%s", live, css)
		}
	}
	ownerGate := read("cmd/check-secrets-env/main.go")
	if strings.Contains(ownerGate, "cmd/gui/main.go") || !strings.Contains(ownerGate, "internal/queue/queue.go") {
		t.Fatalf("secrets-env owner list not pruned to the files that exist:\n%s", ownerGate)
	}
	gate := read("cmd/check-flatdeps/main.go")
	if strings.Contains(gate, "features/gone") {
		t.Fatalf("gate list kept a deleted package:\n%s", gate)
	}
	if !strings.Contains(gate, "features/kept/handlers") ||
		!strings.Contains(gate, "internal/queue") {
		t.Fatalf("gate list dropped a live package:\n%s", gate)
	}
	if !strings.Contains(gate, `[]string{}`) {
		t.Fatalf("service-layer list not emptied:\n%s", gate)
	}
}

// TestTidyDroppedSurfacesRemovesDanglingReferences covers the shared surfaces a
// dropped slice leaves behind: a registry row whose source is gone, the doc
// composition only that row anchored, the stylesheet rule nothing names, and a
// gate's list entry for a package that no longer exists.
func TestTidyDroppedSurfacesRemovesDanglingReferences(t *testing.T) {
	root := t.TempDir()
	tidyFixture(t, root)
	if err := tidyDroppedSurfaces(root); err != nil {
		t.Fatalf("tidyDroppedSurfaces: %v", err)
	}
	assertTidyResult(t, root)
}

// TestTidyDroppedSurfacesIsANoOpOnACleanTree guards the pass against churning a
// tree that dropped nothing: byte-identical output, no rewrite.
func TestTidyDroppedSurfacesIsANoOpOnACleanTree(t *testing.T) {
	root := t.TempDir()
	css := ".is-empty { display: none; }\n"
	writeTidyFixture(t, root, "features/kept/components/row.templ", `<span class="is-empty"></span>`)
	writeTidyFixture(t, root, "web/resources/static/chrome.css", css)
	writeTidyFixture(t, root, "internal/ui/registry.json", `{
  "version": 1,
  "entries": [
    {
      "id": "kept-row",
      "title": "Row",
      "when": "w",
      "avoid": "a",
      "source": "features/kept/components/row.templ",
      "shows": ["is-empty"],
      "doc": "docs/ui-compositions.md#1-kept-row"
    }
  ]
}
`)
	writeTidyFixture(t, root, "docs/ui-compositions.md", "# UI compositions\n\n## 1. Kept row\n\nProse.\n")
	if err := tidyDroppedSurfaces(root); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(root, "web/resources/static/chrome.css"))
	if string(got) != css {
		t.Fatalf("clean stylesheet rewritten: %q", got)
	}
}

// TestRenameFormatsWidenedLiterals is the guard for the gofumpt failure the
// rename itself used to cause: a map literal aligned under `gogogo` stops
// lining up when the product name is longer, and the scaffolded tree failed its
// own lint gate on a file the installer had just rewritten.
func TestRenameFormatsWidenedLiterals(t *testing.T) {
	requireTemplateIdentity(t)
	root := t.TempDir()
	writeTidyFixture(t, root, "go.mod", "module github.com/calionauta/gogogo\n\ngo 1.27\n")
	writeTidyFixture(t, root, "app.go", `package app

var m = map[string]string{
	"a":                            "1",
	"github.com/calionauta/gogogo": "2",
}
`)
	if err := renameTree(root, "bussola-coletiva-gogogo", "calionauta"); err != nil {
		t.Fatalf("renameTree: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "app.go"))
	if err != nil {
		t.Fatalf("read app.go: %v", err)
	}
	want, err := format.Source(raw)
	if err != nil {
		t.Fatalf("renamed app.go does not parse: %v", err)
	}
	if string(want) != string(raw) {
		t.Fatalf("renamed app.go is not gofmt-clean:\n%s", raw)
	}
}

// TestPruneUnusedLifecycleCtxDropsTheOrphanedBootBlock pins the last build
// break a full trim left behind: once every lifecycleCtx user (dagnats,
// jetstream, presence federation) is dropped, the declaration, its defer and
// the comment documenting them leave together — and a file where one user
// survives keeps all three.
func TestPruneUnusedLifecycleCtxDropsTheOrphanedBootBlock(t *testing.T) {
	orphan := []string{
		"\tstack, err := server.BootChi(cfg)",
		"",
		"\t// lifecycleCtx bounds background boot work.",
		"\t// It stops with the process.",
		"\tlifecycleCtx, stopLifecycle := context.WithCancel(context.Background())",
		"\tdefer stopLifecycle()",
		"",
		"\tstack.Serve(addr)",
	}
	got := strings.Join(pruneUnusedLifecycleCtx(orphan), "\n")
	for _, dead := range []string{"lifecycleCtx", "stopLifecycle", "bounds background boot work"} {
		if strings.Contains(got, dead) {
			t.Errorf("pruned main.go still carries %q:\n%s", dead, got)
		}
	}
	if !strings.Contains(got, "stack.Serve(addr)") {
		t.Errorf("prune removed surrounding code:\n%s", got)
	}

	kept := []string{
		"\tlifecycleCtx, stopLifecycle := context.WithCancel(context.Background())",
		"\tdefer stopLifecycle()",
		"\tstack.AttachJetStream(lifecycleCtx, nc, js, false)",
	}
	if out := pruneUnusedLifecycleCtx(kept); strings.Join(out, "\n") != strings.Join(kept, "\n") {
		t.Errorf("a live lifecycleCtx user must keep the block:\n%s", strings.Join(out, "\n"))
	}
}
