package installer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureExistingNonEmptyDirTouchesNothing(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opt := options{dir: dir}
	if err := ensureCheckoutDir(context.Background(), opt, devNull(t), devNull(t)); err != nil {
		t.Fatalf("existing non-empty dir should pass untouched: %v", err)
	}
}

func TestEnsureExistingEmptyDirClonesIntoIt(t *testing.T) {
	old := gitClone
	defer func() { gitClone = old }()
	cloned := ""
	gitClone = func(_ context.Context, dir string) error {
		cloned = dir
		return nil
	}
	dir := t.TempDir() // exists and is empty, as bb/IDE project dirs are
	opt := options{dir: dir, yes: true}
	var out strings.Builder
	if err := ensureCheckoutDir(context.Background(), opt, devNull(t), &out); err != nil {
		t.Fatalf("empty existing dir should clone into it: %v", err)
	}
	if cloned != dir {
		t.Errorf("cloned into %q, want %q", cloned, dir)
	}
}

func TestEnsureMissingDirAbortsWithoutConsent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nope")
	opt := options{dir: dir}
	in := strings.NewReader("n\n")
	var out strings.Builder
	err := ensureCheckoutDir(context.Background(), opt, in, &out)
	if err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("expected a --yes hint refusal, got %v", err)
	}
	if _, stat := os.Stat(dir); !os.IsNotExist(stat) {
		t.Error("refused clone must not create the directory")
	}
}

func TestEnsureMissingDirClonesWithYes(t *testing.T) {
	old := gitClone
	defer func() { gitClone = old }()
	cloned := ""
	gitClone = func(_ context.Context, dir string) error {
		cloned = dir
		return os.MkdirAll(dir, 0o755)
	}
	dir := filepath.Join(t.TempDir(), "my-app")
	opt := options{dir: dir, yes: true}
	var out strings.Builder
	if err := ensureCheckoutDir(context.Background(), opt, devNull(t), &out); err != nil {
		t.Fatalf("consented clone should succeed: %v", err)
	}
	if cloned != dir {
		t.Errorf("cloned into %q, want %q", cloned, dir)
	}
	if !strings.Contains(out.String(), "cloning") {
		t.Error("clone should narrate itself on stdout")
	}
}

func TestEnsureCloneFailureExplainsItself(t *testing.T) {
	old := gitClone
	defer func() { gitClone = old }()
	gitClone = func(_ context.Context, _ string) error {
		return os.ErrNotExist
	}
	dir := filepath.Join(t.TempDir(), "my-app")
	opt := options{dir: dir, yes: true}
	var out strings.Builder
	err := ensureCheckoutDir(context.Background(), opt, devNull(t), &out)
	if err == nil || !strings.Contains(err.Error(), "git clone failed") {
		t.Fatalf("expected a wrapped clone failure, got %v", err)
	}
}
