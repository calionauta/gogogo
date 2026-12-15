package installer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A rule matches by substring, so a file that repeats the same marker pair
// (the todo handler has one per panel branch) must lose every pair, not just
// the first: the branches left behind call a deleted seam and the build fails.
func TestStripMarkedBlockRemovesEveryRepeat(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "x.go"), `package x

func a() {
	// trim:start
	one() // trim:end
	// trim:start
	two() // trim:end
	kept()
}

func b() {
	// trim:start
	three() // trim:end
	kept()
}
`)
	tree, err := openTree(root)
	if err != nil {
		t.Fatalf("openTree: %v", err)
	}
	defer func() { _ = tree.Close() }()

	err = stripMarkedBlock(tree, "x.go", stripRule{startMarker: "// trim:start", endMarker: "// trim:end"})
	if err != nil {
		t.Fatalf("stripMarkedBlock: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(root, "x.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, dead := range []string{"one()", "two()", "three()", "trim:"} {
		if strings.Contains(string(body), dead) {
			t.Errorf("x.go still has %q after the strip:\n%s", dead, body)
		}
	}
	if got := strings.Count(string(body), "kept()"); got != 2 {
		t.Errorf("kept() kept %d times, want 2:\n%s", got, body)
	}
}

// A capability's owned file leaves with the capability even when its imports
// still resolve — the todo panel seam (panel_action.go imports an existing
// package, so an import-only sweep never saw it as orphaned). A file shared
// with another capability (AlsoWhenDropped) stays while that one survives.
func TestDroppedUnitRemovesOwnedFilesUnlessSharedStill(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "features/todo/handlers/panel_action.go"), "package handlers\n")
	writeFile(t, filepath.Join(root, "internal/server/presence.go"), "package server\n")

	tree, err := openTree(root)
	if err != nil {
		t.Fatalf("openTree: %v", err)
	}
	defer func() { _ = tree.Close() }()

	// Chat dropped: the genui unit goes and takes its owned panel file.
	if err := removeUnitCapabilities(tree, builtinUnit{id: unitGenUI}, "chat", []string{"chat"}); err != nil {
		t.Fatalf("removeUnitCapabilities(genui): %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "features/todo/handlers/panel_action.go")); !os.IsNotExist(statErr) {
		t.Error("panel_action.go survived the genui drop even though genui owns it")
	}

	// Whiteboard dropped while notes is kept: presence.go is shared, so it stays.
	if err := removeUnitCapabilities(tree, builtinUnit{id: unitWhiteboard}, "", []string{"whiteboard"}); err != nil {
		t.Fatalf("removeUnitCapabilities(whiteboard): %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "internal/server/presence.go")); statErr != nil {
		t.Error("presence.go was removed while notes, its other consumer, is still kept")
	}
}
