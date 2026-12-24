// Tests for the prompt surface-reference gate: every CLI verb/flag and MCP
// tool name a model-facing prompt names must exist in the catalogs the
// binaries serve.
package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestPromptSurfaceRefs pins the gate: an invented verb, flag or MCP tool name
// in internal/prompts/files/** must be rejected; real ones (including aliases,
// subcommand-only flags and underscore tool names) must be accepted, and
// prose mentions, prompt placeholders, docs URLs and component/panel
// vocabulary must not be mistaken for surface references.
func TestPromptSurfaceRefs(t *testing.T) {
	goodBody := strings.Join([]string{
		"gogogo is a product foundation in Go; gogogo ships no marketing page.",
		"",
		"Run `gogogo new feature reports --name x --yes` first, then",
		"`gogogo recipe show todo` (an alias) and `gogogo recipe test --race`",
		"(a flag that exists only on a subcommand), then `gogogo advise --intent update --dir .`",
		"or its top-level alias `gogogo opinion --dir .`.",
		"",
		"    gogogo verify --dir .    # indented example with a trailing comment",
		"",
		"MCP tools: capabilities_list, recipe_list, recipe_describe, and",
		"recipe_install/update/uninstall; `recipe_describe` in a code span too.",
		"Prompt placeholders {{template_ref}} and {{removed_paths}} are not tools.",
		"See https://calionauta.github.io/gogogo/docs/unit_contracts/start and internal/toolchain_pin_test.go.",
		"Components text_note and panel todo_list are not MCP tools either.",
	}, "\n")

	t.Run("accepts known verbs, flags and MCP tools", func(t *testing.T) {
		root := promptRefsTree(t, goodBody)
		if problems := checkPromptSurfaceRefs(root); len(problems) != 0 {
			t.Fatalf("checkPromptSurfaceRefs rejected real surface refs: %v", problems)
		}
	})

	t.Run("rejects an invented verb", func(t *testing.T) {
		root := promptRefsTree(t, "Run `gogogo frobnicate --dir .` or `gogogo recipe teleport`.\n")
		assertPromptProblems(t, checkPromptSurfaceRefs(root), "frobnicate", "teleport")
	})

	t.Run("rejects an invented flag", func(t *testing.T) {
		root := promptRefsTree(t, "Run `gogogo doctor --bogus-flag`.\n")
		assertPromptProblems(t, checkPromptSurfaceRefs(root), "--bogus-flag")
	})

	t.Run("rejects an unknown MCP tool name", func(t *testing.T) {
		root := promptRefsTree(t, "Call `scaffold_invented`, then recipe_list.\nAlso recipe_install/frobnicate.\n")
		assertPromptProblems(t, checkPromptSurfaceRefs(root), "scaffold_invented", "recipe_frobnicate")
	})

	// A tree scaffolded without the genui slice has no catalog.go, but the
	// prompt library is never trimmed and still advertises those components.
	t.Run("accepts genui component names in a tree trimmed of genui", func(t *testing.T) {
		root := promptRefsTree(t, "Lead with html_block or use action_buttons and text_note.\n")
		if err := os.Remove(filepath.Join(root, "features", "genui", "components", "catalog.go")); err != nil {
			t.Fatal(err)
		}
		if problems := checkPromptSurfaceRefs(root); len(problems) != 0 {
			t.Fatalf("checkPromptSurfaceRefs rejected genui components in a trimmed tree: %v", problems)
		}
	})

	// The fallback vocabulary must be the template catalog's, not a stale copy.
	t.Run("fallback genui vocabulary matches the template catalog", func(t *testing.T) {
		root, err := moduleRoot()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(genuiCatalogFile)))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, m := range snakeLiteralRE.FindAllStringSubmatch(string(raw), -1) {
			names = append(names, m[1])
		}
		slices.Sort(names)
		names = slices.Compact(names)
		if !slices.Equal(names, genuiComponents) {
			t.Fatalf("catalog genui names = %v, gate fallback = %v", names, genuiComponents)
		}
	})
}

// assertPromptProblems requires exactly the wanted count and one problem per
// substring, so a fix cannot pass by over-reporting.
func assertPromptProblems(t *testing.T, problems []string, want ...string) {
	t.Helper()
	if len(problems) != len(want) {
		t.Fatalf("got %d problems, want %d: %v", len(problems), len(want), problems)
	}
	for _, w := range want {
		found := false
		for _, p := range problems {
			if strings.Contains(p, w) {
				found = true
			}
		}
		if !found {
			t.Errorf("no problem mentions %q: %v", w, problems)
		}
	}
}

// promptRefsTree builds the smallest tree the gate reads: installer dispatch
// and flag registrations, the MCP tool catalog, the genui/panel vocabulary,
// and one prompt file carrying body.
func promptRefsTree(t *testing.T, body string) string {
	t.Helper()
	files := map[string]string{
		"internal/installer/run.go": `package installer

func runSubcommand(fs *flag.FlagSet, args []string) {
	switch args[0] {
	case "new":
	case "recipe":
	case "doctor":
	case "verify":
	case "advise", "opinion":
	}
	fs.StringVar(&opt.name, "name", "", "")
	fs.BoolVar(&opt.yes, "yes", false, "")
	fs.BoolVar(&opt.noTUI, "no-tui", false, "")
	fs.BoolVar(&opt.verify, "verify", false, "")
	fs.StringVar(&opt.dir, "dir", "", "")
	fs.String("intent", "", "")
}
`,
		"internal/installer/recipe_cli.go": `package installer

func runRecipe(args []string) {
	switch args[0] {
	case "install", "update":
	case "describe", "show":
	case "list":
	case testVerb:
	case "uninstall":
	}
}
`,
		"internal/installer/cli_tokens.go": `package installer

const (
	testVerb = "test"
)
`,
		// Registered outside run.go's top-level flags: valid only on a subcommand.
		"internal/installer/recipe_test_cmd.go": `package installer

func recipeTestFlags(fs *flag.FlagSet) {
	fs.BoolVar(&opt.race, "race", true, "")
}
`,
		"cmd/gogogo-mcp/catalog.go": `package main

var toolCatalog = []toolDef{
	{name: "capabilities_list", desc: "List.", params: "none", effect: "No"},
	{name: "recipe_list", desc: "List.", params: "dir?", effect: "No"},
	{name: "recipe_describe", desc: "Describe.", params: "id", effect: "No"},
	{name: "recipe_install", desc: "Install.", params: "dir", effect: "Yes"},
	{name: "recipe_update", desc: "Update.", params: "dir", effect: "Yes"},
	{name: "recipe_uninstall", desc: "Uninstall.", params: "id", effect: "Yes"},
	{name: "advise_stack", desc: "Advise.", params: "need", effect: "No"},
}
`,
		"features/genui/components/catalog.go": `package components

const textNoteName = "text_note"
const planCardsName = "plan_cards"
const dataTableName = "data_table"
const barChartName = "bar_chart"
const actionButtonsName = "action_buttons"
const htmlBlockName = "html_block"
`,
		"internal/prompts/files/panels/todo-list.prompt": `---
name: panels/todo-list
description: "Panel."
version: 1
output: json
variables: []
---
todo_list {filter: open|done} whenever the user asks for their todos.
`,
		"internal/prompts/files/mcp/fixture.prompt": "---\nname: mcp/fixture\ndescription: \"Fixture.\"\n" +
			"version: 1\noutput: text\nvariables: []\n---\n" + body,
	}
	root := t.TempDir()
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
