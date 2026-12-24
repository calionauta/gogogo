package installer

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fastScaffoldArgs is the shared argument vector for the honest-scaffold
// integration test: fast path, minimal shape, explicit directory and format.
func fastScaffoldArgs(name, dir, format string, extra ...string) []string {
	out := make([]string, 0, 16+len(extra))
	out = append(out,
		"--name", name,
		"--owner", "calionauta",
		"--no-tui", "--yes",
		"--shape", "web",
		"--recipes", "none",
		"--without", "credits,dagnats,genui,goakt,search,sounds,perf",
		"--dir", dir,
		"--format", format,
	)
	return append(out, extra...)
}

// TestFastScaffoldHonesty pins spec 3.1: the default fast scaffold separates
// what it ran from what it deferred, prints one verify hint without corrupting
// the JSON envelope, and leaves a tree that passes those deferred gates when
// they are run.
func TestFastScaffoldHonesty(t *testing.T) {
	requireTemplateIdentity(t)
	if testing.Short() {
		t.Skip("real scaffold: fast proof plus the deferred gate suite")
	}
	repo := templateRootDir(t)
	work := t.TempDir()
	dst := filepath.Join(work, "honest-app")
	if err := copyTree(repo, dst); err != nil {
		t.Fatalf("copy tree: %v", err)
	}
	args := fastScaffoldArgs("honest-app", dst, "json")
	var buf bytes.Buffer
	if err := Run(t.Context(), args, strings.NewReader(""), &buf); err != nil {
		t.Fatalf("fast scaffold failed: %v\n%s", err, buf.String())
	}
	var env struct {
		BuildOk bool `json:"buildOk"`
		Plan    struct {
			Checks struct {
				Verified        []string `json:"verified"`
				Deferred        []string `json:"deferred"`
				DeferredCommand string   `json:"deferredCommand"`
				Hint            string   `json:"hint"`
			} `json:"checks"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(buf.Bytes(), &env); err != nil {
		t.Fatalf("fast scaffold envelope is not JSON (a human line leaked outside?): %v\n%s",
			err, buf.String())
	}
	if !env.BuildOk {
		t.Fatalf("fast scaffold buildOk=false:\n%s", buf.String())
	}
	verified := strings.Join(env.Plan.Checks.Verified, "\n")
	for _, forbidden := range []string{
		"check-docs", "check-shape", "check-surface", "check-recipes",
		"check-locales", "generate --check", "generate --only css", "go test ./...",
	} {
		if strings.Contains(verified, forbidden) {
			t.Errorf("fast proof claims deferred gate %q as verified:\n%s", forbidden, verified)
		}
	}
	deferred := strings.Join(env.Plan.Checks.Deferred, "\n")
	for _, want := range []string{
		"make check-docs", "make check-shape", "make check-surface",
		"make check-recipes", "make check-locales",
		"generate --only css", "generate --check", "go test ./...",
	} {
		if !strings.Contains(deferred, want) {
			t.Errorf("fast plan deferred list missing %q:\n%s", want, deferred)
		}
	}
	hint := env.Plan.Checks.Hint
	if !strings.Contains(hint, "--verify") || !strings.Contains(hint, "make ci-local-fast") {
		t.Errorf("fast hint = %q, want it to name --verify and make ci-local-fast", hint)
	}
	if strings.Contains(hint, "\n") {
		t.Errorf("fast hint must be one line: %q", hint)
	}
	if n := strings.Count(buf.String(), "make ci-local-fast"); n != 1 {
		t.Errorf("JSON envelope carries %d human verify hints, want 1:\n%s", n, buf.String())
	}

	// The cheap generated docs are regenerated in the fast path, not just
	// deferred: the freshness test passes before any gate writer runs.
	if out, err := runIn(t.Context(), dst, "go", "test",
		"./internal/capabilities/", "-run",
		"Test(ApiRoutes|CapabilityContracts)DocFresh", "-count=1"); err != nil {
		t.Fatalf("fast scaffold left generated docs stale: %v\n%s", err, out)
	}

	// Observed, not assumed: the fast-scaffolded tree passes the deferred gates.
	var verifyOut bytes.Buffer
	if err := Verify(t.Context(), dst, &verifyOut); err != nil {
		t.Fatalf("deferred gates failed on the fast-scaffolded tree: %v\n%s", err, verifyOut.String())
	}
	if !strings.Contains(verifyOut.String(), "tree gates OK") {
		t.Errorf("verify did not report the tree gates OK:\n%s", verifyOut.String())
	}
}

// TestFastScaffoldVerifyPlanReporting pins the --verify and text reporting:
// --verify moves every tree gate into verified and leaves only the full test
// suite deferred; the text path prints the same one-line hint, exactly once.
func TestFastScaffoldVerifyPlanReporting(t *testing.T) {
	requireTemplateIdentity(t)
	work := t.TempDir()
	var planBuf bytes.Buffer
	planArgs := fastScaffoldArgs("verify-plan", filepath.Join(work, "verify-plan"), "json", "--dry-run", "--verify")
	if err := Run(t.Context(), planArgs, strings.NewReader(""), &planBuf); err != nil {
		t.Fatalf("verify dry-run plan: %v\n%s", err, planBuf.String())
	}
	var planDoc struct {
		Checks struct {
			Verified        []string `json:"verified"`
			Deferred        []string `json:"deferred"`
			DeferredCommand string   `json:"deferredCommand"`
			Hint            string   `json:"hint"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(planBuf.Bytes(), &planDoc); err != nil {
		t.Fatalf("verify plan not JSON: %v\n%s", err, planBuf.String())
	}
	vVerified := strings.Join(planDoc.Checks.Verified, "\n")
	for _, want := range []string{
		"make check-docs", "make check-shape", "make check-surface",
		"make check-recipes", "make check-locales",
		"generate --only css", "generate --check",
	} {
		if !strings.Contains(vVerified, want) {
			t.Errorf("--verify verified list missing %q:\n%s", want, vVerified)
		}
	}
	if !slices.Equal(planDoc.Checks.Deferred, fullSuiteChecks) {
		t.Errorf("--verify deferred = %v, want only %v", planDoc.Checks.Deferred, fullSuiteChecks)
	}
	if planDoc.Checks.Hint != "" {
		t.Errorf("--verify plan still carries the fast hint: %q", planDoc.Checks.Hint)
	}

	var textBuf bytes.Buffer
	textArgs := fastScaffoldArgs("text-plan", filepath.Join(work, "text-plan"), "text", "--dry-run")
	if err := Run(t.Context(), textArgs, strings.NewReader(""), &textBuf); err != nil {
		t.Fatalf("text plan: %v\n%s", err, textBuf.String())
	}
	if n := strings.Count(textBuf.String(), "make ci-local-fast"); n != 1 {
		t.Errorf("text plan carries %d verify hints, want 1:\n%s", n, textBuf.String())
	}
}
