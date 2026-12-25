// Installer CLI: per-verb help, compact index, and help never mutates.
package installer

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

// runCLI drives the installer CLI in-process and returns stdout.
func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err := RunTo(context.Background(), args, strings.NewReader(""), &out, &errOut)
	return out.String(), err
}

func TestPerVerbHelp(t *testing.T) {
	verbs := [][]string{
		{"scaffold"},
		{"default"},
		{"profile"},
		{"advise"},
		{"export"},
		{"new", "feature"},
		{"recipe"},
		{"recipe", "install"},
		{"recipe", "update"},
		{"recipe", "uninstall"},
		{"recipe", "status"},
		{"recipe", "outdated"},
		{"recipe", "list"},
		{"recipe", "describe"},
		{"recipe", "source"},
		{"recipe", "receipts"},
		{"recipe", "check"},
		{"recipe", "test"},
		{"recipe", "enable"},
		{"recipe", "disable"},
		{"recipe", "invoke"},
		{"generate"},
		{"doctor"},
		{"migrate"},
		{"locales"},
		{"verify"},
		{"shape", "check"},
	}
	for _, path := range verbs {
		label := strings.Join(path, " ")
		t.Run(label, func(t *testing.T) {
			viaHelp, err := runCLI(t, append([]string{"help"}, path...)...)
			if err != nil {
				t.Fatalf("help %s: %v", label, err)
			}
			viaFlag, err := runCLI(t, append(append([]string{}, path...), "--help")...)
			if err != nil {
				t.Fatalf("%s --help: %v", label, err)
			}
			if strings.TrimSpace(viaHelp) == "" || strings.TrimSpace(viaFlag) == "" {
				t.Fatal("per-verb help printed nothing")
			}
			if viaHelp != viaFlag {
				t.Errorf("help %s and %s --help differ", label, label)
			}
			for _, form := range []string{viaHelp, viaFlag} {
				if !strings.Contains(form, "gogogo") {
					t.Errorf("%s help does not name the binary:\n%s", label, form)
				}
				if strings.Contains(form, "go run ./cmd/gogogo") ||
					strings.Contains(form, "go run github.com/calionauta/gogogo") {
					t.Errorf("%s help is not binary-agnostic:\n%s", label, form)
				}
				if len(form) > 8192 {
					t.Errorf("%s help is %d bytes, want a per-verb page under 8 KB", label, len(form))
				}
			}
		})
	}
}

func TestHelpIndexAndErrors(t *testing.T) {
	// The index stays a compact one-screen list while keeping every top-level verb discoverable.
	index, err := runCLI(t, "--help")
	if err != nil {
		t.Fatalf("--help: %v", err)
	}
	viaHelp, err := runCLI(t, "help")
	if err != nil {
		t.Fatalf("help: %v", err)
	}
	if viaHelp != index {
		t.Error("gogogo --help and gogogo help print different indexes")
	}
	if len(index) > 4096 {
		t.Errorf("index is %d bytes, want a compact index under 4 KB", len(index))
	}
	for _, want := range []string{
		"gogogo help", "scaffold", "profile", "advise", "export", "new feature",
		"recipe", "generate", "doctor", "migrate", "locales",
	} {
		if !strings.Contains(index, want) {
			t.Errorf("index does not mention %q:\n%s", want, index)
		}
	}
	if strings.Contains(index, "go run ./cmd/gogogo") {
		t.Errorf("index examples are not binary-agnostic:\n%s", index)
	}

	// Unknown verb help fails with a hint instead of running or guessing.
	for _, args := range [][]string{
		{"help", "bogus"},
		{"bogus", "--help"},
		{"recipe", "bogus", "--help"},
	} {
		out, herr := runCLI(t, args...)
		if herr == nil {
			t.Errorf("%v exited 0; want an error with a hint\n%s", args, out)
			continue
		}
		if ExitCode(herr) == 0 || !strings.Contains(ErrorText(herr), "unknown help topic") ||
			!strings.Contains(ErrorText(herr), "gogogo help") {
			t.Errorf("%v error = %q (exit %d), want unknown-topic error with a hint",
				args, ErrorText(herr), ExitCode(herr))
		}
	}

	// --help on a mutating verb prints help and changes nothing.
	dir := t.TempDir()
	for _, args := range [][]string{
		{"recipe", "install", "/nonexistent/bundle", "--dir", dir, "--yes", "--help"},
		{"new", "feature", "reports", "--dir", dir, "--yes", "--help"},
		{"locales", "--dir", dir, "--set", "pt-BR", "--help"},
		{"profile", "--dir", "/nonexistent/tree", "--help"},
	} {
		out, herr := runCLI(t, args...)
		if herr != nil || strings.TrimSpace(out) == "" {
			t.Errorf("%v: err=%v output=%q", args, herr, out)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("--help mutated %s: %v", dir, entries)
	}
}
