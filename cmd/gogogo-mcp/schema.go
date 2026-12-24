package main

import (
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The wire vocabularies the tool schemas constrain to enums. Struct tags can
// describe a property but cannot express an enum, so toolSchema applies these
// to the inferred schema.
var (
	formatValues = []string{formatJSON, formatText}
	shapeValues  = []string{"full", "web", "api", "desktop", "gui", "mobile"}
	intentValues = []string{"update", "migrate-app", "port", "new-feature", "scaffold"}
)

// toolSchema pins a tool's input to its own arg struct: only the fields that
// struct declares are exposed, fields without omitempty become required, and
// the format/shape/intent vocabularies become enums. The handler type is
// separate so old internal callers can keep passing a superset struct while
// the transport shows the caller only the real parameters.
func toolSchema[T any](t *mcp.Tool, enums map[string][]string) *mcp.Tool {
	schema, err := jsonschema.For[T](nil)
	if err != nil {
		panic(err)
	}
	setEnum := func(name string, values []string) {
		prop, ok := schema.Properties[name]
		if !ok {
			panic("toolSchema: no property " + name)
		}
		prop.Enum = make([]any, len(values))
		for i, v := range values {
			prop.Enum[i] = v
		}
	}
	if _, ok := schema.Properties["format"]; ok {
		setEnum("format", formatValues)
	}
	for name, values := range enums {
		setEnum(name, values)
	}
	t.InputSchema = schema
	return t
}

var (
	shapeEnum  = map[string][]string{"shape": shapeValues}
	intentEnum = map[string][]string{"intent": intentValues}
)
