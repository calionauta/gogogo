// Output format handling shared by the tools that answer in text or JSON.
//
// Compact JSON is the default on the MCP transport: an agent pays for every
// byte, and pretty-printing costs 2-5x with no extra information. `format:
// "text"` answers in the even smaller agent summary; the CLI keeps its own
// default (human text).
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// resolveFormat applies the MCP default and rejects an unknown format with the
// tool's own vocabulary instead of a CLI flag message.
func resolveFormat(format string) (string, error) {
	switch format {
	case "":
		return defaultFormat, nil
	case formatText, formatJSON:
		return format, nil
	}
	return "", fmt.Errorf("unknown format %q (want text|json)", format)
}

// compactResult is the common tail of a tool that printed through the
// installer: compact the JSON body when the call asked for json.
func compactResult(out string, err error, format string) (*mcp.CallToolResult, any, error) {
	if err == nil && format == defaultFormat {
		out = compactJSON(out)
	}
	return runResult(out, err)
}

// compactJSON strips indentation from the JSON documents the installer prints,
// leaving a non-JSON transcript (plain text answers, errors) untouched.
func compactJSON(out string) string {
	dec := json.NewDecoder(strings.NewReader(out))
	var b bytes.Buffer
	for {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			if errors.Is(err, io.EOF) && b.Len() > 0 {
				return b.String()
			}
			return out
		}
		if err := json.Compact(&b, raw); err != nil {
			return out
		}
		b.WriteByte('\n')
	}
}
