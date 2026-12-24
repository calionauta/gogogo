package installer

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPlanPreflightNamesDirStateWarningsAndRealChecks(t *testing.T) {
	empty := t.TempDir()
	plan := buildPlan("my-app", "acme", empty, "web", true)
	if plan.TargetDirState != "empty" {
		t.Errorf("empty target dir state = %q, want empty", plan.TargetDirState)
	}
	joined := strings.Join(append(slices.Clone(plan.Checks.Verified), plan.Checks.Deferred...), "\n")
	for _, want := range []string{
		"go test ./...", "make check-docs", "make check-surface", "go run ./cmd/gogogo generate --check",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("checks missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "gogogo --check ") {
		t.Errorf("checks cite the retired --check:\n%s", joined)
	}

	plan.DropRecipes = []string{"review", "whiteboard"}
	annotatePlanPreflight(&plan, options{recipes: recipesNone, without: "review,review,whiteboard"})
	warnings := strings.Join(plan.Warnings, "\n")
	for _, want := range []string{`duplicate --without id "review"`, "--without review is already dropped", "empty"} {
		if !strings.Contains(warnings, want) {
			t.Errorf("warnings missing %q:\n%s", want, warnings)
		}
	}

	filled := t.TempDir()
	if err := os.WriteFile(filepath.Join(filled, "keep.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	existing := buildPlan("my-app", "acme", filled, "web", true)
	if existing.TargetDirState != targetExisting {
		t.Errorf("filled dir state = %q, want existing", existing.TargetDirState)
	}
}
