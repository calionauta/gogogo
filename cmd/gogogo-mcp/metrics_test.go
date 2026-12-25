package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestAgentSurfaceMetrics records the byte size of the outputs an agent pays
// for on every gogogo-mcp session. It is a measurement instrument, not a
// behavioural gate: it logs the current numbers (the baseline lives in
// docs/research/go-agent-tooling-2026-12.md) and only fails on a runaway
// payload or a broken handler, so later optimization cards stay green.
func TestAgentSurfaceMetrics(t *testing.T) {
	root := templateRoot(t)
	ctx := context.Background()
	const ceiling = 1 << 20
	measure := func(name, text string) {
		t.Helper()
		t.Logf("%s_bytes=%d", name, len(text))
		if len(text) == 0 {
			t.Errorf("%s produced no output", name)
		}
		if len(text) > ceiling {
			t.Errorf("%s is %d bytes, over the %d-byte runaway ceiling", name, len(text), ceiling)
		}
	}
	run := func(name string, call func() (string, error)) {
		t.Helper()
		text, err := call()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		measure(name, text)
	}
	advise := func(name string, args adviseArgs) {
		run(name, func() (string, error) {
			res, _, err := handleAdvise(ctx, nil, args)
			if err != nil {
				return "", err
			}
			return toolText(t, res), nil
		})
	}
	profile := func(name string, args treeProfileArgs) {
		run(name, func() (string, error) {
			res, _, err := handleTreeProfile(ctx, nil, args)
			if err != nil {
				return "", err
			}
			return toolText(t, res), nil
		})
	}
	caps := func(name string, args capabilitiesArgs) {
		run(name, func() (string, error) {
			res, _, err := handleCapabilitiesList(ctx, nil, args)
			if err != nil {
				return "", err
			}
			return toolText(t, res), nil
		})
	}
	plan := func(name string, args scaffoldArgs) {
		run(name, func() (string, error) {
			res, _, err := handleScaffoldPlan(ctx, nil, args)
			if err != nil {
				return "", err
			}
			return toolText(t, res), nil
		})
	}
	advise("advise_stack", adviseArgs{Format: "json"})
	advise("advise_stack_preset", adviseArgs{Need: "todo list with login", Format: "json"})
	advise("advise_stack_dir_preset", adviseArgs{Need: "todo list with login", Dir: root, Format: "json"})
	advise("advise_stack_dir", adviseArgs{Dir: root, Format: "json"})
	profile("tree_profile", treeProfileArgs{Dir: root})
	profile("tree_profile_text", treeProfileArgs{Dir: root, Format: "text"})
	foreign := t.TempDir()
	if werr := os.WriteFile(filepath.Join(foreign, "go.mod"),
		[]byte("module example.com/legacy\n\ngo 1.22\n"), 0o600); werr != nil {
		t.Fatal(werr)
	}
	profile("tree_profile_foreign", treeProfileArgs{Dir: foreign})
	profile("tree_profile_foreign_text", treeProfileArgs{Dir: foreign, Format: "text"})
	caps("capabilities_list", capabilitiesArgs{})
	caps("capabilities_list_text", capabilitiesArgs{Format: "text"})
	plan("scaffold_plan", scaffoldArgs{
		Name: "metrics-probe", Shape: "web", Recipes: "none",
		Without: "credits,dagnats,genui,goakt,search,sounds,perf", Format: "json",
	})
	plan("scaffold_plan_dir", scaffoldArgs{
		Name: "metrics-probe", Dir: root, Shape: "web", Recipes: "none", Format: "json",
	})
	help, err := os.CreateTemp(t.TempDir(), "help-*.txt")
	if err != nil {
		t.Fatal(err)
	}
	printHelp(help)
	if cerr := help.Close(); cerr != nil {
		t.Fatal(cerr)
	}
	raw, err := os.ReadFile(help.Name())
	if err != nil {
		t.Fatal(err)
	}
	measure("mcp_help", string(raw))
}

// templateRoot walks up from the test's working directory to the checkout
// root, identified by cmd/web/main.go.
func templateRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "cmd", "web", "main.go")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("walked to the filesystem root without finding cmd/web/main.go")
		}
		dir = parent
	}
}
