package installer

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/calionauta/gogogo/internal/capabilities"
)

// previewPlan mirrors what Run does before it prints a dry-run plan.
func previewPlan(t *testing.T, opt options) (scaffoldPlan, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "my-app")
	opt.dir = dir
	p := buildPlan("my-app", "acme", dir, "web", true)
	if err := applyRecipeSelection(&p, opt); err != nil {
		t.Fatalf("applyRecipeSelection: %v", err)
	}
	if err := applyWithoutSelection(&p, opt); err != nil {
		t.Fatalf("applyWithoutSelection: %v", err)
	}
	annotatePlanPreflight(&p, opt)
	return p, dir
}

// textAndJSON renders the plan both ways, so a parity assertion compares what
// an agent reading JSON sees with what a human reading text sees.
func textAndJSON(t *testing.T, p scaffoldPlan) (string, map[string]any) {
	t.Helper()
	var text bytes.Buffer
	printPlanText(&text, p)
	var doc bytes.Buffer
	if err := printPlanJSON(&doc, p); err != nil {
		t.Fatalf("printPlanJSON: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(doc.Bytes(), &parsed); err != nil {
		t.Fatalf("plan JSON is not JSON: %v\n%s", err, doc.String())
	}
	return text.String(), parsed
}

// TestScaffoldPlanSummaryAndChecks pins spec 1.4: the plan carries a summary
// (keep/drop counts), an explicit dropped list, the concrete next command, and
// a check split that never claims the fast proof ran gates it did not run.
func TestScaffoldPlanSummaryAndChecks(t *testing.T) {
	none, dir := previewPlan(t, options{recipes: recipesNone, without: "credits,dagnats"})
	assertPlanSummary(t, none, dir)
	assertPlanFastChecks(t, none, dir)

	// --verify moves the gate suite into verified, but never the full suite.
	ver, _ := previewPlan(t, options{recipes: recipesNone, verify: true})
	verVerified := strings.Join(ver.Checks.Verified, "\n")
	for _, want := range []string{"make check-docs", "generate --check", "generate --only css"} {
		if !strings.Contains(verVerified, want) {
			t.Errorf("--verify verified missing %q:\n%s", want, verVerified)
		}
	}
	if strings.Contains(verVerified, "go test ./...") {
		t.Errorf("--verify claims the full test suite ran:\n%s", verVerified)
	}
	if !slices.Equal(ver.Checks.Deferred, []string{"go test ./..."}) {
		t.Errorf("--verify deferred = %v, want only the full test suite", ver.Checks.Deferred)
	}
	if !strings.Contains(ver.Checks.DeferredCommand, "go test ./...") {
		t.Errorf("--verify deferredCommand = %q, want the full test suite", ver.Checks.DeferredCommand)
	}

	// Plan with every recipe kept: nothing dropped, and the JSON still carries
	// an explicit empty list rather than omitting or nulling it.
	all, _ := previewPlan(t, options{recipes: recipesAll})
	if all.Summary.KeepRecipes != len(demoSlices) || all.Summary.DropRecipes != 0 {
		t.Errorf("all-kept summary = keep %d / drop %d, want %d / 0",
			all.Summary.KeepRecipes, all.Summary.DropRecipes, len(demoSlices))
	}
	if all.Summary.DropUnits != 0 || len(all.Dropped) != 0 {
		t.Errorf("all-kept plan drops units: summary %+v, dropped %v", all.Summary, all.Dropped)
	}
	if !strings.Contains(all.Next, "--recipes all") {
		t.Errorf("all-kept next = %q, want --recipes all", all.Next)
	}
	if _, doc := textAndJSON(t, all); doc["dropped"] == nil {
		t.Error("dropped is missing from the all-kept JSON plan")
	}
}

func assertPlanSummary(t *testing.T, none scaffoldPlan, dir string) {
	t.Helper()
	total := len(capabilities.All)
	// Plan with none kept and two units trimmed by --without.
	if none.Summary.KeepUnits != len(none.Keep) {
		t.Errorf("summary.keepUnits = %d, want len(keepUnits) = %d", none.Summary.KeepUnits, len(none.Keep))
	}
	if none.Summary.KeepUnits+none.Summary.DropUnits != total {
		t.Errorf("keep+drop units = %d+%d, want %d capabilities",
			none.Summary.KeepUnits, none.Summary.DropUnits, total)
	}
	if none.Summary.DropUnits == 0 {
		t.Error("plan with every demo dropped reports dropUnits 0")
	}
	if none.Summary.DropRecipes != len(demoSlices) || none.Summary.KeepRecipes != 0 {
		t.Errorf("recipe summary = keep %d / drop %d, want 0 / %d",
			none.Summary.KeepRecipes, none.Summary.DropRecipes, len(demoSlices))
	}
	if none.Dropped == nil {
		t.Error("dropped is nil; an explicit list must marshal as []")
	}
	if !slices.IsSorted(none.Dropped) {
		t.Errorf("dropped is not sorted: %v", none.Dropped)
	}
	for _, want := range append(slices.Clone(demoSlices), "credits", "dagnats") {
		if !slices.Contains(none.Dropped, want) {
			t.Errorf("dropped missing %q: %v", want, none.Dropped)
		}
	}
	wantNext := "gogogo --name my-app --owner acme --dir " + dir +
		" --shape web --recipes none --without credits,dagnats --yes"
	if none.Next != wantNext {
		t.Errorf("next = %q, want %q", none.Next, wantNext)
	}
}

func assertPlanFastChecks(t *testing.T, none scaffoldPlan, dir string) {
	t.Helper()
	// Fast default: verified names only what proveWithTempl runs; the gate
	// suite is deferred behind a named command.
	verified := strings.Join(none.Checks.Verified, "\n")
	for _, want := range []string{"go mod tidy", "go build ./cmd/web", "TestGoToolchainPin"} {
		if !strings.Contains(verified, want) {
			t.Errorf("verified missing %q:\n%s", want, verified)
		}
	}
	for _, forbidden := range []string{
		"check-docs", "generate --check", "generate --only css",
		"check-surface", "go test ./...",
	} {
		if strings.Contains(verified, forbidden) {
			t.Errorf("fast proof claims %q as verified:\n%s", forbidden, verified)
		}
	}
	deferred := strings.Join(none.Checks.Deferred, "\n")
	for _, want := range []string{
		"make check-docs", "make check-shape", "make check-surface", "make check-recipes",
		"make check-locales", "generate --only css", "generate --check", "go test ./...",
	} {
		if !strings.Contains(deferred, want) {
			t.Errorf("deferred missing %q:\n%s", want, deferred)
		}
	}
	if !strings.Contains(none.Checks.DeferredCommand, "verify --dir "+dir) ||
		!strings.Contains(none.Checks.DeferredCommand, "go test ./...") {
		t.Errorf("deferredCommand does not name the deferred run: %q", none.Checks.DeferredCommand)
	}
}

// TestScaffoldPlanTextJSONParity pins dry-run JSON/text parity: the text and
// the JSON plan say the same thing for none, all and verify.
func TestScaffoldPlanTextJSONParity(t *testing.T) {
	none, _ := previewPlan(t, options{recipes: recipesNone, without: "credits,dagnats"})
	ver, _ := previewPlan(t, options{recipes: recipesNone, verify: true})
	all, _ := previewPlan(t, options{recipes: recipesAll})
	for name, p := range map[string]scaffoldPlan{"none": none, "all": all, "verify": ver} {
		assertPlanParity(t, name, p)
	}
}

func assertPlanParity(t *testing.T, name string, p scaffoldPlan) {
	t.Helper()
	text, doc := textAndJSON(t, p)
	for _, key := range []string{"summary", "dropped", "next", "checks"} {
		if _, ok := doc[key]; !ok {
			t.Errorf("%s: JSON plan missing top-level %q", name, key)
		}
	}
	if !strings.Contains(text, p.Next) {
		t.Errorf("%s: text plan does not print next %q", name, p.Next)
	}
	wantSummary := "keep " + strconv.Itoa(p.Summary.KeepUnits) + " units, drop " + strconv.Itoa(p.Summary.DropUnits) +
		"; keep " + strconv.Itoa(p.Summary.KeepRecipes) + " recipes, drop " + strconv.Itoa(p.Summary.DropRecipes)
	if !strings.Contains(text, wantSummary) {
		t.Errorf("%s: text plan does not print summary %q", name, wantSummary)
	}
	droppedLine := "none"
	if len(p.Dropped) > 0 {
		droppedLine = strings.Join(p.Dropped, ", ")
	}
	if !strings.Contains(text, "dropped:        "+droppedLine) {
		t.Errorf("%s: text dropped line disagrees with JSON %v", name, p.Dropped)
	}
	for _, cmd := range append(slices.Clone(p.Checks.Verified), p.Checks.Deferred...) {
		if !strings.Contains(text, cmd) {
			t.Errorf("%s: text plan omits check %q", name, cmd)
		}
	}
	if p.Checks.DeferredCommand != "" && !strings.Contains(text, p.Checks.DeferredCommand) {
		t.Errorf("%s: text plan omits deferred command %q", name, p.Checks.DeferredCommand)
	}
}
