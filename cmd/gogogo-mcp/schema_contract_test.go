package main

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestToolSchemaRuntimeContract pins spec 2.2 on both halves of the MCP
// surface: the JSON schema tools/list emits for every tool, and what the
// served handlers do with payloads that schema accepts or rejects.
//
// The contract table owns every tool, so a field leaked from a shared handler
// struct (recipeArgs on a read-only verb, scaffoldArgs on scaffold_plan)
// fails here even if a particular handler ignores it.
func TestToolSchemaRuntimeContract(t *testing.T) {
	wantFormats := []string{"json", "text"}
	wantShapes := []string{"full", "web", "api", "desktop", "gui", "mobile"}
	wantIntents := []string{"update", "migrate-app", "port", "new-feature", "scaffold"}
	contracts := schemaContractTable(wantShapes, wantIntents)

	ctx := context.Background()
	session, schemas := connectSchemaContract(ctx, t, contracts)
	for name, want := range contracts {
		t.Run("schema/"+name, func(t *testing.T) {
			assertSchemaContract(t, wantFormats, name, want, schemas[name])
		})
	}
	t.Run("runtime/required_fields_rejected_by_transport", func(t *testing.T) {
		assertRequiredFieldsRejected(ctx, t, session, contracts)
	})
	t.Run("runtime/capabilities_list_dir_omitted", func(t *testing.T) {
		assertCapabilitiesListDirOmitted(ctx, t, session)
	})
	t.Run("runtime/enums", func(t *testing.T) {
		assertRuntimeEnums(ctx, t, session)
	})
	t.Run("runtime/scaffold_apply_required_and_confirm", func(t *testing.T) {
		assertScaffoldApplyGuard(ctx, t, session)
	})
	t.Run("runtime/new_feature_required_fields", func(t *testing.T) {
		assertNewFeatureRequired(ctx, t, session)
	})
	t.Run("runtime/export_unit_required_fields", func(t *testing.T) {
		assertExportUnitRequired(ctx, t, session)
	})
	t.Run("runtime/recipe_minimal_payloads", func(t *testing.T) {
		assertRecipeMinimalPayloads(ctx, t, session)
	})
}

type schemaContract struct {
	required []string
	optional []string
	enums    map[string][]string
}

func schemaContractTable(wantShapes, wantIntents []string) map[string]schemaContract {
	return map[string]schemaContract{
		"capabilities_list":   {optional: []string{"dir", "format"}},
		"build_prerequisites": {optional: []string{"platform"}},
		"sync_prerequisites":  {},
		"version_status":      {optional: []string{"dir", "format"}},
		"scaffold_plan": {
			required: []string{"name"},
			optional: []string{"owner", "dir", "format", "shape", "recipes", "without"},
			enums:    map[string][]string{"shape": wantShapes},
		},
		"scaffold_apply": {
			required: []string{"name"},
			optional: []string{"owner", "dir", "format", "shape", "recipes", "without", "confirm", "verify"},
			enums:    map[string][]string{"shape": wantShapes},
		},
		"migrate_plan": {optional: []string{"from", "to", "dir", "changelog", "files", "format"}},
		"export_unit": {
			required: []string{"unit", "dir", "to"},
			optional: []string{"module", "format"},
		},
		"new_feature": {
			required: []string{"name", "dir"},
			optional: []string{"format", "confirm", "dryRun"},
		},
		"locales": {optional: []string{"dir", "set", "confirm", "format"}},
		"recipe_source": {
			required: []string{"id"},
			optional: []string{"dir", "version", "file", "src", "format"},
		},
		"recipe_receipts": {optional: []string{"dir", "write", "confirm", "format"}},
		"recipe_install": {
			required: []string{"src", "dir"},
			optional: []string{"entry", "format", "confirm", "dryRun"},
		},
		"recipe_update": {
			required: []string{"src", "dir"},
			optional: []string{"entry", "format", "confirm", "dryRun"},
		},
		"recipe_uninstall": {
			required: []string{"id", "dir"},
			optional: []string{"format", "confirm"},
		},
		"recipe_enable": {
			required: []string{"id", "dir"},
			optional: []string{"db", "format", "confirm"},
		},
		"recipe_disable": {
			required: []string{"id", "dir"},
			optional: []string{"db", "format", "confirm"},
		},
		"recipe_status": {
			required: []string{"dir"},
			optional: []string{"id", "catalog", "format"},
		},
		"recipe_outdated": {
			required: []string{"dir"},
			optional: []string{"id", "catalog", "format"},
		},
		"recipe_list":     {optional: []string{"dir", "format"}},
		"recipe_describe": {required: []string{"id"}, optional: []string{"dir", "format"}},
		"recipe_check":    {required: []string{"dir"}, optional: []string{"id", "format"}},
		"recipe_test": {
			required: []string{"dir"},
			optional: []string{"id", "noRace", "run", "list"},
		},
		"recipe_invoke": {
			required: []string{"id", "verb", "server", "session"},
			optional: []string{"params", "dir", "format"},
		},
		"tree_profile": {required: []string{"dir"}, optional: []string{"format"}},
		"advise_stack": {
			optional: []string{"need", "intent", "format", "dir", "full"},
			enums:    map[string][]string{"intent": wantIntents},
		},
	}
}

func connectSchemaContract(ctx context.Context, t *testing.T, contracts map[string]schemaContract) (*mcp.ClientSession, map[string]*jsonschema.Schema) {
	t.Helper()
	server := buildServer()
	clientTrans, serverTrans := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTrans, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "schema-contract"}, nil)
	session, err := client.Connect(ctx, clientTrans, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	list, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	schemas := map[string]*jsonschema.Schema{}
	for _, tl := range list.Tools {
		raw, merr := json.Marshal(tl.InputSchema)
		if merr != nil {
			t.Fatalf("%s: marshal input schema: %v", tl.Name, merr)
		}
		var schema jsonschema.Schema
		if uerr := json.Unmarshal(raw, &schema); uerr != nil {
			t.Fatalf("%s: decode input schema: %v", tl.Name, uerr)
		}
		if _, dup := schemas[tl.Name]; dup {
			t.Errorf("tool %q listed twice", tl.Name)
		}
		schemas[tl.Name] = &schema
	}
	if len(schemas) != len(contracts) {
		t.Errorf("served %d tools, contract table has %d", len(schemas), len(contracts))
	}
	for name := range contracts {
		if _, ok := schemas[name]; !ok {
			t.Errorf("contract names tool %q, but the server does not serve it", name)
		}
	}
	for name := range schemas {
		if _, ok := contracts[name]; !ok {
			t.Errorf("server serves tool %q with no contract entry", name)
		}
	}
	return session, schemas
}

func assertSchemaContract(t *testing.T, wantFormats []string, name string, want schemaContract, schema *jsonschema.Schema) {
	t.Helper()
	if overlap := overlapOf(want.required, want.optional); len(overlap) > 0 {
		t.Fatalf("contract lists %v as both required and optional", overlap)
	}
	wantProps := slices.Concat(want.required, want.optional)
	slices.Sort(wantProps)
	gotProps := make([]string, 0, len(schema.Properties))
	for prop := range schema.Properties {
		gotProps = append(gotProps, prop)
	}
	slices.Sort(gotProps)
	if !slices.Equal(gotProps, wantProps) {
		t.Errorf("properties = %v, want %v (leaked or missing field)", gotProps, wantProps)
	}

	gotRequired := slices.Clone(schema.Required)
	slices.Sort(gotRequired)
	wantRequired := slices.Clone(want.required)
	slices.Sort(wantRequired)
	if !slices.Equal(gotRequired, wantRequired) {
		t.Errorf("required = %v, want %v", gotRequired, wantRequired)
	}

	wantEnums := map[string][]string{}
	maps.Copy(wantEnums, want.enums)
	if slices.Contains(wantProps, "format") {
		wantEnums["format"] = wantFormats
	}
	for prop, propSchema := range schema.Properties {
		wantValues, constrained := wantEnums[prop]
		if !constrained {
			if len(propSchema.Enum) > 0 {
				t.Errorf("%s.%s unexpectedly constrained to enum %v", name, prop, propSchema.Enum)
			}
			continue
		}
		gotValues := make([]string, 0, len(propSchema.Enum))
		for _, v := range propSchema.Enum {
			s, ok := v.(string)
			if !ok {
				t.Errorf("%s.%s enum value %v is not a string", name, prop, v)
				continue
			}
			gotValues = append(gotValues, s)
		}
		if !slices.Equal(gotValues, wantValues) {
			t.Errorf("%s.%s enum = %v, want %v", name, prop, gotValues, wantValues)
		}
	}
	for prop := range wantEnums {
		if _, ok := schema.Properties[prop]; !ok {
			t.Errorf("expected enum property %s.%s is not in the schema", name, prop)
		}
	}
}

func schemaCall(ctx context.Context, t *testing.T, session *mcp.ClientSession, name string, args map[string]any) (*mcp.CallToolResult, string) {
	t.Helper()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: transport error: %v", name, err)
	}
	if res == nil {
		t.Fatalf("%s: nil result", name)
	}
	text := ""
	if len(res.Content) > 0 {
		if tc, ok := res.Content[0].(*mcp.TextContent); ok {
			text = tc.Text
		}
	}
	return res, text
}

func schemaAccept(ctx context.Context, t *testing.T, session *mcp.ClientSession, name string, args map[string]any, wantSubstr string) string {
	t.Helper()
	res, text := schemaCall(ctx, t, session, name, args)
	if res.IsError {
		t.Fatalf("%s rejected a schema-valid payload %v: %s", name, args, text)
	}
	if wantSubstr != "" && !strings.Contains(text, wantSubstr) {
		t.Errorf("%s output missing %q:\n%.1000s", name, wantSubstr, text)
	}
	return text
}

func schemaReject(ctx context.Context, t *testing.T, session *mcp.ClientSession, name string, args map[string]any, wantField string) {
	t.Helper()
	res, text := schemaCall(ctx, t, session, name, args)
	if !res.IsError || !strings.Contains(text, `validating "arguments"`) {
		t.Fatalf("%s did not reject %v at the schema boundary: isError=%v text=%s", name, args, res.IsError, text)
	}
	if wantField != "" && !strings.Contains(text, wantField) {
		t.Errorf("%s schema rejection text = %q, want it to name %q", name, text, wantField)
	}
}

// assertRequiredFieldsRejected pins that every tool with a required property
// is rejected by the transport before its handler can run when the payload
// omits it.
func assertRequiredFieldsRejected(ctx context.Context, t *testing.T, session *mcp.ClientSession, contracts map[string]schemaContract) {
	t.Helper()
	for name, want := range contracts {
		if len(want.required) == 0 {
			continue
		}
		res, text := schemaCall(ctx, t, session, name, map[string]any{})
		if !res.IsError || !strings.Contains(text, `validating "arguments"`) {
			t.Errorf("%s accepted %v without required fields %v: isError=%v text=%s",
				name, map[string]any{}, want.required, res.IsError, text)
			continue
		}
		for _, field := range want.required {
			if !strings.Contains(text, field) {
				t.Errorf("%s rejection text %q does not name missing field %q", name, text, field)
			}
		}
	}
}

func assertCapabilitiesListDirOmitted(ctx context.Context, t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	// The registry-only answer works from anywhere: no dir is a valid call,
	// not a half-answer that demands a checkout.
	schemaAccept(ctx, t, session, "capabilities_list", map[string]any{}, "dagnats")
	schemaAccept(ctx, t, session, "capabilities_list", map[string]any{"format": "text"}, "capabilities:")
}

func assertRuntimeEnums(ctx context.Context, t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	schemaAccept(ctx, t, session, "capabilities_list", map[string]any{"format": "text"}, "capabilities:")
	schemaReject(ctx, t, session, "capabilities_list", map[string]any{"format": "yaml"}, "enum")

	planDir := filepath.Join(t.TempDir(), "probe")
	schemaAccept(ctx, t, session, "scaffold_plan", map[string]any{
		"name": "probe", "dir": planDir, "shape": "web", "recipes": "none", "format": "text",
	}, "probe")
	schemaReject(ctx, t, session, "scaffold_plan", map[string]any{"name": "probe", "shape": "hexagon"}, "enum")

	schemaAccept(ctx, t, session, "advise_stack", map[string]any{"intent": "scaffold", "format": "json"}, "")
	schemaReject(ctx, t, session, "advise_stack", map[string]any{"intent": "rewrite"}, "enum")
}

func assertScaffoldApplyGuard(ctx context.Context, t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	// name is the schema-required field; confirm stays a runtime guard, so
	// the schema-valid minimal payload reaches the handler and is refused
	// there without touching the tree.
	schemaReject(ctx, t, session, "scaffold_apply", map[string]any{}, "name")
	res, text := schemaCall(ctx, t, session, "scaffold_apply", map[string]any{"name": "probe"})
	if !res.IsError || strings.Contains(text, `validating "arguments"`) || !strings.Contains(text, "confirm_required") {
		t.Errorf("scaffold_apply without confirm must reach the handler guard, got isError=%v text=%s", res.IsError, text)
	}
}

func assertNewFeatureRequired(ctx context.Context, t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	fixture := t.TempDir()
	writeNewFeatureFixture(t, fixture)
	schemaReject(ctx, t, session, "new_feature", map[string]any{"name": "reports"}, "dir")
	schemaReject(ctx, t, session, "new_feature", map[string]any{"dir": fixture}, "name")
	// The schema-valid dry-run payload reaches the engine and plans the
	// feature without writing.
	schemaAccept(ctx, t, session, "new_feature", map[string]any{
		"name": "reports", "dir": fixture, "dryRun": true,
	}, "reports")
}

func assertExportUnitRequired(ctx context.Context, t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "bundle")
	schemaReject(ctx, t, session, "export_unit", map[string]any{"unit": "todo", "dir": repoRoot}, "to")
	schemaReject(ctx, t, session, "export_unit", map[string]any{"unit": "todo", "to": bundle}, "dir")
	schemaReject(ctx, t, session, "export_unit", map[string]any{"dir": repoRoot, "to": bundle}, "unit")

	// A schema-valid payload reaches the handler: the answer is the
	// installer's domain verdict, not a schema wall.
	res, text := schemaCall(ctx, t, session, "export_unit", map[string]any{
		"unit": "todo", "dir": repoRoot, "to": bundle,
	})
	if !res.IsError || strings.Contains(text, `validating "arguments"`) || !strings.Contains(text, "unknown unit") {
		t.Errorf("export_unit valid payload should reach the installer: isError=%v text=%s", res.IsError, text)
	}
}

func assertRecipeMinimalPayloads(ctx context.Context, t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	// recipe_status needs only dir: an empty template checkout is a valid
	// answer (nothing installed), not a refusal.
	checkout := t.TempDir()
	for _, f := range []struct{ path, body string }{
		{"cmd/web/main.go", "package main\n"},
		{"internal/installer/run.go", "package installer\n"},
		{"go.mod", "module example.com/demo\n\ngo 1.27\n"},
	} {
		full := filepath.Join(checkout, filepath.FromSlash(f.path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(checkout, ".recipes"), 0o755); err != nil {
		t.Fatal(err)
	}
	schemaAccept(ctx, t, session, "recipe_status", map[string]any{"dir": checkout}, "nothing is installed yet")
	schemaAccept(ctx, t, session, "recipe_list", map[string]any{}, `"todo"`)
	schemaAccept(ctx, t, session, "recipe_describe", map[string]any{"id": "todo"}, "todo")
}

// overlapOf returns the names present in both lists, in a's order.
func overlapOf(a, b []string) []string {
	var out []string
	for _, name := range a {
		if slices.Contains(b, name) {
			out = append(out, name)
		}
	}
	return out
}
