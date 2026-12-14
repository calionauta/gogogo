package installer

import (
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
	if got := replaceBareName("gogogofullstacktemplate gogogo", "gogogo", "myapp"); got != "myappfullstacktemplate myapp" {
		t.Fatalf("hyphenless rename = %q", got)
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
	for _, keep := range []string{`"context"`, `_ "embed"`, `. "strings"`, `dbgen "github.com`, `"github.com/go-chi/chi/v5"`} {
		if !strings.Contains(got, keep) {
			t.Fatalf("live import %s dropped:\n%s", keep, got)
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

// TestTidyDroppedSurfacesRemovesDanglingReferences covers the shared surfaces a
// dropped slice leaves behind: a registry row whose source is gone, the doc
// composition only that row anchored, the stylesheet rule nothing names, and a
// gate's list entry for a package that no longer exists.
func TestTidyDroppedSurfacesRemovesDanglingReferences(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("features/kept/components/row.templ", `<div class="ui-row"></div>`)
	write("docs/kit.md", "`is-kept` and `app-live` are named by the docs, so they stay live\n")
	write("internal/ui/registry.json", `{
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
	write("docs/ui-compositions.md", `# UI compositions

## 1. Kept row

Live prose.

## 2. Gone row

Dead prose.

## Why these and not others

Trailing prose.
`)
	write("web/resources/static/chrome.css", `/* kept rules */
.ui-row { padding: 0; }

.is-kept { color: red; }

.is-empty { display: none; }

.chat-layout.is-empty { justify-content: center; }

.chat-layout:not(.is-empty) .dock { margin-top: auto; }

.app-dead { color: blue; }
.app-dead::backdrop { color: blue; }
.app-live, .app-dead2 { color: green; }
`)
	write("cmd/check-flatdeps/main.go", `package main

var flatPackages = []string{
	"github.com/example/p/internal/queue",
	"github.com/example/p/features/kept/handlers",
	"github.com/example/p/features/gone/handlers",
}
`)
	write("features/kept/handlers/chi.go", "package handlers\n")
	write("internal/queue/queue.go", "package queue\n")

	if err := tidyDroppedSurfaces(root); err != nil {
		t.Fatalf("tidyDroppedSurfaces: %v", err)
	}

	reg, err := os.ReadFile(filepath.Join(root, "internal/ui/registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(reg), "gone-row") || !strings.Contains(string(reg), "kept-row") {
		t.Fatalf("registry = %s", reg)
	}
	doc, _ := os.ReadFile(filepath.Join(root, "docs/ui-compositions.md"))
	if strings.Contains(string(doc), "## 2. Gone row") || !strings.Contains(string(doc), "## 1. Kept row") {
		t.Fatalf("doc = %s", doc)
	}
	if !strings.Contains(string(doc), "## Why these and not others") {
		t.Fatalf("trailing prose dropped:\n%s", doc)
	}
	css, _ := os.ReadFile(filepath.Join(root, "web/resources/static/chrome.css"))
	for _, gone := range []string{".is-empty {", ".chat-layout.is-empty {", ".app-dead {"} {
		if strings.Contains(string(css), gone) {
			t.Fatalf("dead rule %q kept:\n%s", gone, css)
		}
	}
	for _, live := range []string{".ui-row {", ".is-kept {", ".chat-layout:not(.is-empty) .dock {"} {
		if !strings.Contains(string(css), live) {
			t.Fatalf("live rule %q dropped:\n%s", live, css)
		}
	}
	if !strings.Contains(string(css), ".app-live {") {
		t.Fatalf("live selector of a mixed list dropped:\n%s", css)
	}
	gate, _ := os.ReadFile(filepath.Join(root, "cmd/check-flatdeps/main.go"))
	if strings.Contains(string(gate), "features/gone/handlers") {
		t.Fatalf("gate list kept a deleted package:\n%s", gate)
	}
	if !strings.Contains(string(gate), "features/kept/handlers") || !strings.Contains(string(gate), "internal/queue") {
		t.Fatalf("gate list dropped a live package:\n%s", gate)
	}
}

// TestTidyDroppedSurfacesIsANoOpOnACleanTree guards the pass against churning a
// tree that dropped nothing: byte-identical output, no rewrite.
func TestTidyDroppedSurfacesIsANoOpOnACleanTree(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	css := ".is-empty { display: none; }\n"
	write("features/kept/components/row.templ", `<span class="is-empty"></span>`)
	write("web/resources/static/chrome.css", css)
	write("internal/ui/registry.json", `{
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
	write("docs/ui-compositions.md", "# UI compositions\n\n## 1. Kept row\n\nProse.\n")
	if err := tidyDroppedSurfaces(root); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(root, "web/resources/static/chrome.css"))
	if string(got) != css {
		t.Fatalf("clean stylesheet rewritten: %q", got)
	}
}
