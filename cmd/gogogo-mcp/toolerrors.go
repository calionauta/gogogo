// Tool errors: one bounded, structured envelope shared by every MCP tool.
//
// An agent pays for every byte it reads, and a failed build prints a whole log
// where only the tail (the compiler or test errors) answers the question. The
// envelope keeps the answer, drops the progress lines, and gives the caller a
// stable code plus a next step instead of a raw CLI transcript.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/calionauta/gogogo/internal/installer"
)

// The tail is capped twice: by lines (a log is lines) and by bytes (one
// minified JSON line from a toolchain can still be huge).
const (
	maxToolErrorLines        = 60
	maxToolErrorBytes        = 4096
	maxToolErrorMessageBytes = 1024
)

// toolError is the error payload: a stable code (validation, confirm_required,
// exit_<n>), the CLI's own message, an actionable hint, and the bounded tail
// of the transcript. Error() renders it as JSON so the MCP transport's tool
// error carries the structure as text.
type toolError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	Hint       string `json:"hint"`
	Transcript string `json:"transcript,omitempty"`
}

func (e toolError) Error() string {
	b, err := json.Marshal(e)
	if err != nil {
		return e.Message
	}
	return string(b)
}

// validationError rejects bad arguments before any CLI runs.
func validationError(msg string) error {
	return toolError{
		Code:    "validation",
		Message: msg,
		Hint:    "fix the arguments named in the message (each tool's argument schema is in gogogo-mcp --help) and retry",
	}
}

// confirmRequired rejects a mutating call until the caller confirms it.
func confirmRequired(msg string) error {
	return toolError{
		Code:    "confirm_required",
		Message: msg,
		Hint:    "preview first (scaffold_plan, or dryRun:true where supported), then repeat the call with confirm:true",
	}
}

// runCLI executes one installer CLI call. stdout and stderr stay separate on
// success so a warning cannot corrupt the JSON body; on failure they join
// because half a failure lives on each stream — `go test` prints compile
// errors to stderr while the rest prints to stdout.
func runCLI(ctx context.Context, cli []string) (string, error) {
	var out, errOut bytes.Buffer
	err := installer.RunTo(ctx, cli, strings.NewReader(""), &out, &errOut)
	if err != nil {
		return joinTranscript(out.String(), errOut.String()), err
	}
	return out.String(), nil
}

func joinTranscript(stdout, stderr string) string {
	switch {
	case stdout == "":
		return stderr
	case stderr == "":
		return stdout
	}
	if strings.HasSuffix(stdout, "\n") {
		return stdout + stderr
	}
	return stdout + "\n" + stderr
}

// runResult maps installer outcomes to tool results: exit-2 proof failures
// and validation errors surface as tool errors carrying the bounded tail of
// the transcript, so the LLM sees the error a human would see on the terminal.
func runResult(out string, err error) (*mcp.CallToolResult, any, error) {
	if err == nil {
		return textResult(out), nil, nil
	}
	code := fmt.Sprintf("exit_%d", installer.ExitCode(err))
	msg := clip(err.Error(), maxToolErrorMessageBytes)
	if msg == "" {
		msg = "gogogo failed without a message"
	}
	hint := installer.ErrorHint(err)
	if hint == "" {
		hint = exitHint(code)
	}
	return nil, nil, toolError{
		Code:       code,
		Message:    msg,
		Hint:       hint,
		Transcript: tailTranscript(out),
	}
}

// clip bounds a string to max bytes without leaving half a UTF-8 rune.
func clip(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return strings.ToValidUTF8(s[:max], "") + "… (truncated)"
}

func exitHint(code string) string {
	switch code {
	case "exit_2":
		return "the proof failed: read the transcript tail (compile/test errors), fix what it reports, and retry"
	case "exit_4":
		return "the check reported problems: fix every one the transcript names, then rerun"
	}
	return "read the transcript tail for the reported error, fix it, and retry the same call"
}

// tailTranscript keeps the END of a CLI transcript: the last maxToolErrorLines
// lines and at most maxToolErrorBytes bytes. Compiler and test errors print
// last, so the tail is the part that answers the failure.
func tailTranscript(s string) string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > maxToolErrorLines {
		lines = lines[len(lines)-maxToolErrorLines:]
	}
	out := strings.Join(lines, "\n")
	if len(out) > maxToolErrorBytes {
		out = out[len(out)-maxToolErrorBytes:]
		// Start at a line boundary so the tail does not open mid-line.
		if i := strings.IndexByte(out, '\n'); i >= 0 && i < len(out)-1 {
			out = out[i+1:]
		}
	}
	return out
}

func textResult(out string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: out}},
	}
}
