package installer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	shapekit "github.com/calionauta/gogogo/internal/shape"
)

// TestApplyShapePrunesEntrypointsAndChecks is the scaffold contract the CLI and
// MCP promise: `--shape web` leaves cmd/web only and writes a record the shape
// gate accepts. Without the prune the record would claim a removal that did not
// happen — exactly what `make check-shape` refuses.
func TestApplyShapePrunesEntrypointsAndChecks(t *testing.T) {
	requireTemplateIdentity(t)
	root := t.TempDir()
	for _, ep := range shapeEntrypoints {
		dir := filepath.Join(root, filepath.FromSlash(ep))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	cfg, err := applyShape(root, "web")
	if err != nil {
		t.Fatalf("applyShape: %v", err)
	}
	if cfg.Shape != shapekit.Web {
		t.Fatalf("shape = %q, want web", cfg.Shape)
	}
	for _, gone := range []string{"cmd/desktop", "cmd/gui", "cmd/mobile"} {
		if _, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(gone))); !os.IsNotExist(statErr) {
			t.Errorf("%s still exists after shape web", gone)
		}
	}
	if _, statErr := os.Stat(filepath.Join(root, "cmd", "web")); statErr != nil {
		t.Errorf("cmd/web was removed: %v", statErr)
	}
	problems, err := shapekit.Check(root)
	if err != nil {
		t.Fatalf("shape.Check: %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("shape record disagrees with the tree: %v", problems)
	}
	loaded, err := shapekit.Load(root)
	if err != nil {
		t.Fatalf("shape.Load: %v", err)
	}
	if !loaded.Declared || loaded.Shape != shapekit.Web {
		t.Fatalf("record = %+v, want a declared web shape", loaded)
	}
}

// TestApplyShapeFullKeepsEveryProductTarget pins what `full` keeps: every
// PRODUCT target and the consumer MCP. The evolution pair lives beside them as
// developer tooling in the checkout (kept out of product binaries by
// cmd/check-product-boundary, not by pruning the tree).
func TestApplyShapeFullKeepsEveryProductTarget(t *testing.T) {
	requireTemplateIdentity(t)
	root := t.TempDir()
	for _, ep := range shapeEntrypoints {
		dir := filepath.Join(root, filepath.FromSlash(ep))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := applyShape(root, "full")
	if err != nil {
		t.Fatalf("applyShape: %v", err)
	}

	// The shape keeps every PRODUCT target; the evolution pair is not a shape
	// decision and never appears in the shape's own record.
	if len(cfg.Removed) != 0 {
		t.Fatalf("full recorded removals %v, want none — the builder is not a shape decision", cfg.Removed)
	}
	for _, ep := range []string{"cmd/web", "cmd/desktop", "cmd/gui", "cmd/mobile", "cmd/product-mcp"} {
		if _, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(ep))); statErr != nil {
			t.Errorf("%s missing after full: %v", ep, statErr)
		}
	}
}

// TestShapeKeepsEvolutionPair pins the developer-tooling rule: a shape prunes
// product targets it does not ship, never the builder the product's own
// Makefile and recipe gates call (`./cmd/gogogo`).
func TestShapeKeepsEvolutionPair(t *testing.T) {
	requireTemplateIdentity(t)
	root := t.TempDir()
	for _, ep := range []string{"cmd/gogogo", "cmd/gogogo-mcp", "cmd/web", "cmd/desktop", "cmd/product-mcp"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(ep)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := applyShape(root, "web")
	if err != nil {
		t.Fatalf("applyShape: %v", err)
	}
	for _, kept := range []string{"cmd/gogogo", "cmd/gogogo-mcp", "cmd/web", "cmd/product-mcp"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(kept))); err != nil {
			t.Errorf("%s was removed; the builder and kept targets must survive: %v", kept, err)
		}
	}
	for _, removed := range cfg.Removed {
		if strings.HasPrefix(removed, "cmd/gogogo") {
			t.Errorf("shape record lists the evolution pair as removed: %v", cfg.Removed)
		}
	}
}
