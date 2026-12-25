package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Tooling installs skills directly under .agents/skills/<name> (Kanvas does).
// A self-contained SKILL.md there is a loaded skill, not stale registry drift;
// an entry with nothing behind it must still fail.
func TestCheckRegistrySelfContainedSkill(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("skills/core/SKILL.md", "---\nname: core\ndescription: \"Core.\"\n---\n")
	write(".agents/skills/kanvas/SKILL.md", "---\nname: kanvas\ndescription: \"Board.\"\n---\n")
	if err := os.Symlink("../../skills/core", filepath.Join(root, ".agents/skills/core")); err != nil {
		t.Fatal(err)
	}

	if got := checkRegistry(root, []string{filepath.Join(root, "skills/core/SKILL.md")}); len(got) != 0 {
		t.Fatalf("self-contained skill reported as stale: %v", got)
	}

	if err := os.MkdirAll(filepath.Join(root, ".agents/skills/stale"), 0o750); err != nil {
		t.Fatal(err)
	}
	got := checkRegistry(root, []string{filepath.Join(root, "skills/core/SKILL.md")})
	if len(got) != 1 {
		t.Fatalf("problems = %v, want one stale-entry problem", got)
	}
}
