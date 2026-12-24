// The tree_profile tool: a deterministic scan of a target project tree.
//
// It lives in its own file for the same reason capabilities_list does: it is
// one place the MCP surface reads the tree, and the installer owns the scan so
// the CLI (`gogogo profile`) and the MCP tool cannot answer differently.
package main

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/calionauta/gogogo/internal/installer"
)

type treeProfileArgs struct {
	Dir    string `json:"dir"`
	Format string `json:"format,omitempty" jsonschema:"text (compact summary: states, next) or json (default, compact; full facts)"`
}

func handleTreeProfile(
	_ context.Context, _ *mcp.CallToolRequest, args treeProfileArgs,
) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(args.Dir) == "" {
		return nil, nil, validationError("tree_profile needs dir")
	}
	format, err := resolveFormat(args.Format)
	if err != nil {
		return nil, nil, err
	}
	profile, err := installer.Profile(args.Dir)
	if err != nil {
		return nil, nil, err
	}
	if format == formatText {
		return textResult(installer.ProfileText(profile)), nil, nil
	}
	raw, err := json.Marshal(installer.ProfileView(profile))
	if err != nil {
		return nil, nil, err
	}
	return textResult(string(raw)), nil, nil
}
