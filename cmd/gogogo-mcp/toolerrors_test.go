package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// TestToolErrorEnvelopeBounded pins the error contract an agent depends on:
// a failed CLI call answers with a structured {code, message, hint} envelope
// whose transcript is the TAIL (the part carrying compiler and test errors)
// and never the whole build log. It also covers the refusal paths that fail
// before any CLI runs.
func TestToolErrorEnvelopeBounded(t *testing.T) {
	// A real exit-2 failure from the CLI (validation happens before any I/O),
	// so the envelope's code is the CLI's exit code, not a made-up one.
	out, cliErr := runCLI(context.Background(), []string{cliRecipe, "source", "--format", "bogus"})
	if cliErr == nil {
		t.Fatal("recipe source --format bogus must fail")
	}

	// A huge transcript: thousands of progress lines, one minified line larger
	// than the whole ceiling, then the lines that actually answer the failure.
	var b strings.Builder
	for i := range 2000 {
		fmt.Fprintf(&b, "progress line %04d: compiling package %d\n", i, i)
	}
	b.WriteString(strings.Repeat("x", 20000) + "\n")
	b.WriteString("# github.com/calionauta/gogogo/features/todo\n")
	b.WriteString("features/todo/handler.go:42:12: undefined: missingSymbol\n")
	b.WriteString("--- FAIL: TestTodo (0.01s)\n")
	huge := b.String()

	_, _, err := runResult(huge+out, cliErr)
	if err == nil {
		t.Fatal("a failed CLI call must return an error")
	}
	if len(err.Error()) > 16*1024 {
		t.Errorf("error payload not bounded: %d bytes", len(err.Error()))
	}
	var env toolError
	if jsonErr := json.Unmarshal([]byte(err.Error()), &env); jsonErr != nil {
		t.Fatalf("tool error is not the JSON envelope: %v\n%.300s", jsonErr, err.Error())
	}
	if env.Code != "exit_2" {
		t.Errorf("code = %q, want exit_2 (proof/CLI failure)", env.Code)
	}
	if env.Message == "" || env.Hint == "" {
		t.Errorf("envelope needs message and hint: %+v", env)
	}
	for _, want := range []string{"undefined: missingSymbol", "--- FAIL: TestTodo"} {
		if !strings.Contains(env.Transcript, want) {
			t.Errorf("transcript lost the tail %q:\n%s", want, env.Transcript)
		}
	}
	if strings.Contains(env.Transcript, "progress line 0000") {
		t.Error("transcript kept the head of a huge log instead of its tail")
	}
	if n := len(env.Transcript); n > maxToolErrorBytes {
		t.Errorf("transcript = %d bytes, want <= %d", n, maxToolErrorBytes)
	}
	if n := strings.Count(env.Transcript, "\n") + 1; n > maxToolErrorLines {
		t.Errorf("transcript = %d lines, want <= %d", n, maxToolErrorLines)
	}

	// stderr-only failure: `go test` prints a compile error on stderr and
	// nothing on stdout; the transcript must still carry it.
	stderrOnly := joinTranscript("", "pkg/x.go:7: undefined: Foo\n")
	_, _, err = runResult(stderrOnly, cliErr)
	if err == nil || !strings.Contains(err.Error(), "undefined: Foo") {
		t.Errorf("stderr-only failure lost its message: %v", err)
	}

	// stdout+stderr mix: both halves survive in the transcript.
	mixed := joinTranscript("running tests\n", "compile error: boom\n")
	for _, want := range []string{"running tests", "compile error: boom"} {
		if !strings.Contains(mixed, want) {
			t.Errorf("mixed transcript dropped %q: %q", want, mixed)
		}
	}

	// Empty transcript: the envelope still names the code, message and hint.
	_, _, err = runResult("", cliErr)
	if err == nil {
		t.Fatal("empty transcript must still be an error")
	}
	var emptyEnv toolError
	if jsonErr := json.Unmarshal([]byte(err.Error()), &emptyEnv); jsonErr != nil {
		t.Fatalf("empty-transcript error is not JSON: %v", jsonErr)
	}
	if emptyEnv.Code != "exit_2" || emptyEnv.Message == "" || emptyEnv.Hint == "" || emptyEnv.Transcript != "" {
		t.Errorf("empty transcript envelope wrong: %+v", emptyEnv)
	}

	// Validation before exec: no CLI runs, code is validation.
	_, _, err = handleNewFeature(context.Background(), nil, newFeatureArgs{})
	if err == nil {
		t.Fatal("missing name/dir must be a validation error")
	}
	_ = assertEnvelopeCode(t, err, "validation")

	// Confirm refusal: code is confirm_required and the hint says how to proceed.
	_, _, err = handleScaffoldApply(context.Background(), nil, scaffoldArgs{Name: "x", Dir: t.TempDir()})
	if err == nil {
		t.Fatal("scaffold_apply without confirm must refuse")
	}
	var confirmEnv toolError
	if jsonErr := json.Unmarshal([]byte(err.Error()), &confirmEnv); jsonErr != nil {
		t.Fatalf("confirm refusal is not JSON: %v", jsonErr)
	}
	if confirmEnv.Code != "confirm_required" || !strings.Contains(confirmEnv.Hint, "confirm:true") {
		t.Errorf("confirm refusal envelope wrong: %+v", confirmEnv)
	}
}

func assertEnvelopeCode(t *testing.T, err error, want string) toolError {
	t.Helper()
	var env toolError
	if jsonErr := json.Unmarshal([]byte(err.Error()), &env); jsonErr != nil {
		t.Fatalf("error is not the JSON envelope: %v\n%s", jsonErr, err.Error())
	}
	if env.Code != want {
		t.Errorf("code = %q, want %q (message: %s)", env.Code, want, env.Message)
	}
	return env
}
