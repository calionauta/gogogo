package main

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestToolSchemasExposeOwnParams pins the per-tool wire schemas: each tool
// exposes only its real parameters, marks the truly required ones, keeps
// confirm optional (runtime guard), and constrains shape/intent/format.
func TestToolSchemasExposeOwnParams(t *testing.T) {
	ctx := context.Background()
	server := buildServer()
	clientTrans, serverTrans := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTrans, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "schema-test"}, nil)
	session, err := client.Connect(ctx, clientTrans, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	list, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	tools := map[string]*jsonschema.Schema{}
	for _, tl := range list.Tools {
		raw, merr := json.Marshal(tl.InputSchema)
		if merr != nil {
			t.Fatalf("%s: marshal input schema: %v", tl.Name, merr)
		}
		var schema jsonschema.Schema
		if uerr := json.Unmarshal(raw, &schema); uerr != nil {
			t.Fatalf("%s: decode input schema: %v", tl.Name, uerr)
		}
		tools[tl.Name] = &schema
	}
	assertSchemaParams(t, tools)
	assertSchemaEnums(t, tools)
	assertSchemaRuntimeGuard(ctx, t, session)
}

func schemaProps(t *testing.T, tools map[string]*jsonschema.Schema, name string) []string {
	t.Helper()
	schema, ok := tools[name]
	if !ok {
		t.Fatalf("tool %s not served", name)
	}
	out := make([]string, 0, len(schema.Properties))
	for p := range schema.Properties {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

func schemaRequire(t *testing.T, tools map[string]*jsonschema.Schema, name string, want ...string) {
	t.Helper()
	schema, ok := tools[name]
	if !ok {
		t.Fatalf("tool %s not served", name)
	}
	for _, w := range want {
		if !slices.Contains(schema.Required, w) {
			t.Errorf("%s: %q not required (required=%v)", name, w, schema.Required)
		}
	}
}

func schemaNoExtra(t *testing.T, tools map[string]*jsonschema.Schema, name string, want ...string) {
	t.Helper()
	got := schemaProps(t, tools, name)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s: properties = %v, want %v", name, got, want)
	}
}

func assertSchemaParams(t *testing.T, tools map[string]*jsonschema.Schema) {
	t.Helper()
	if slices.Contains(tools["capabilities_list"].Required, "dir") {
		t.Error("capabilities_list: dir must be optional")
	}
	schemaNoExtra(t, tools, "recipe_status", "catalog", "dir", "format", "id")
	schemaRequire(t, tools, "recipe_status", "dir")
	schemaNoExtra(t, tools, "recipe_outdated", "catalog", "dir", "format", "id")
	schemaRequire(t, tools, "recipe_outdated", "dir")
	schemaNoExtra(t, tools, "recipe_check", "dir", "format", "id")
	schemaRequire(t, tools, "recipe_check", "dir")
	schemaNoExtra(t, tools, "recipe_test", "dir", "id", "list", "noRace", "run")
	schemaRequire(t, tools, "recipe_test", "dir")
	schemaNoExtra(t, tools, "recipe_invoke", "dir", "format", "id", "params", "server", "session", "verb")
	schemaRequire(t, tools, "recipe_invoke", "id", "verb", "server", "session")
	schemaNoExtra(t, tools, "recipe_uninstall", "confirm", "dir", "format", "id")
	schemaRequire(t, tools, "recipe_uninstall", "id", "dir")
	schemaNoExtra(t, tools, "recipe_enable", "confirm", "db", "dir", "format", "id")
	schemaRequire(t, tools, "recipe_enable", "id", "dir")
	schemaNoExtra(t, tools, "recipe_disable", "confirm", "db", "dir", "format", "id")
	schemaRequire(t, tools, "recipe_disable", "id", "dir")
	schemaNoExtra(t, tools, "recipe_install", "confirm", "dir", "dryRun", "entry", "format", "src")
	schemaRequire(t, tools, "recipe_install", "src", "dir")
	schemaNoExtra(t, tools, "recipe_update", "confirm", "dir", "dryRun", "entry", "format", "src")
	schemaRequire(t, tools, "recipe_update", "src", "dir")
	schemaNoExtra(t, tools, "scaffold_plan", "dir", "format", "name", "owner", "recipes", "shape", "without")
	schemaRequire(t, tools, "scaffold_plan", "name")
	schemaNoExtra(t, tools, "scaffold_apply", "confirm", "dir", "format", "name", "owner", "recipes", "shape", "verify", "without")
	schemaRequire(t, tools, "scaffold_apply", "name")
	schemaRequire(t, tools, "new_feature", "name", "dir")
	schemaRequire(t, tools, "export_unit", "unit", "dir", "to")
	if slices.Contains(tools["new_feature"].Required, "confirm") ||
		slices.Contains(tools["scaffold_apply"].Required, "confirm") ||
		slices.Contains(tools["recipe_uninstall"].Required, "confirm") {
		t.Error("confirm must stay optional in the schema (validated at runtime)")
	}
}

func schemaWantEnum(t *testing.T, tools map[string]*jsonschema.Schema, tool, prop string, want []string) {
	t.Helper()
	p := tools[tool].Properties[prop]
	if p == nil {
		t.Fatalf("%s has no %s property", tool, prop)
	}
	got := make([]string, len(p.Enum))
	for i, v := range p.Enum {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("%s.%s enum value %v is not a string", tool, prop, v)
		}
		got[i] = s
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s.%s enum = %v, want %v", tool, prop, got, want)
	}
}

func assertSchemaEnums(t *testing.T, tools map[string]*jsonschema.Schema) {
	t.Helper()
	for name, schema := range tools {
		if _, ok := schema.Properties["format"]; ok {
			schemaWantEnum(t, tools, name, "format", []string{"json", "text"})
		}
	}
	schemaWantEnum(t, tools, "scaffold_plan", "shape", []string{"full", "web", "api", "desktop", "gui", "mobile"})
	schemaWantEnum(t, tools, "scaffold_apply", "shape", []string{"full", "web", "api", "desktop", "gui", "mobile"})
	schemaWantEnum(t, tools, "advise_stack", "intent", []string{"update", "migrate-app", "port", "new-feature", "scaffold"})
}

func assertSchemaRuntimeGuard(ctx context.Context, t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	// Enum rejection is clean at the transport, and confirm stays a runtime guard.
	bad := map[string]any{"dir": t.TempDir(), "format": "yaml"}
	if res, cerr := session.CallTool(ctx, &mcp.CallToolParams{Name: "recipe_status", Arguments: bad}); cerr == nil && !res.IsError {
		t.Error("recipe_status accepted format=yaml")
	}
	refusal, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "recipe_uninstall", Arguments: map[string]any{"id": "timer", "dir": t.TempDir()},
	})
	if err != nil {
		t.Fatalf("unexpected transport error: %v", err)
	}
	if !refusal.IsError {
		t.Error("recipe_uninstall without confirm must refuse at runtime")
	}
}
