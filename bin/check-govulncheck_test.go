// Contract test for the govulncheck pre-commit/pre-push gate.

package bin_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The scan peaks at 4.7 GB RSS (measured on the deployment host, 119 packages,
// 2026-12-08). Two properties of the guard are load-bearing and easy to break
// by "simplifying" it, which is why they are pinned here:
//
//  1. It bounds the scan with a cgroup, not with GOMEMLIMIT. GOMEMLIMIT is a GC
//     target: measured, a 2048MiB target still reached 2.5 GB RSS, and the scan
//     inside MemoryMax=3500M was OOM-killed at 108s. A guard that believes it
//     bounded the run when it did not is how the daemon sharing the host ends
//     up starved.
//  2. It sizes itself from the headroom that actually binds the process. On
//     Linux that is the cgroup when the scan cannot escape it, and the host
//     when it runs in its own sibling scope. A host-only MemAvailable probe
//     reads "plenty" while the process lives under a 3.5 GB MemoryHigh.
//
// The assertions go through the environment so no host measurement decides the
// outcome, and they never run the real scan (which needs the full 4.7 GB).
//
//  3. It must run under `sh`, not just bash. lefthook invokes hooks without
//     bash, and bash-only syntax dies there: `mapfile` failed under sh with
//     "mapfile: command not found", so the gate then ran
//     `go tool govulncheck` with no patterns and the push was blocked by the
//     gate's own bug. That regression is pinned below.

func govulncheckPath(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	path := filepath.Join(wd, "check-govulncheck.sh")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("gate script missing: %v", err)
	}
	return path
}

// runGovulncheck executes the gate with extra env and returns output + exit code.
// It runs from the repo root, because the gate's first check is `[ -f go.mod ]`
// and the hook that invokes it works in the worktree root.
func runGovulncheck(t *testing.T, extraEnv ...string) (string, int) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join(".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	// #nosec G204 -- both arguments are test-owned: a literal "bash" and a
	// path derived from this package's own working directory.
	cmd := exec.CommandContext(t.Context(), "bash", govulncheckPath(t))
	cmd.Dir = root
	cmd.Env = append(os.Environ(), extraEnv...)
	out, err := cmd.CombinedOutput()
	code := 0
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("run script: %v", err)
	}
	return string(out), code
}

// TestGovulncheckRefusesClosedOnLowHeadroom pins the security invariant: when
// the box cannot carry the scan, the gate must FAIL, never pass quietly. A
// silent pass would report "no vulnerabilities" for a scan that never ran.
func TestGovulncheckRefusesClosedOnLowHeadroom(t *testing.T) {
	out, code := runGovulncheck(t, "GOVULNCHECK_HOST_AVAIL_MB=64")
	if code == 0 {
		t.Fatalf("exit = 0, want non-zero: a scan that cannot run must not read as clean\n%s", out)
	}
	if !contains(out, "cannot carry the scan") {
		t.Errorf("the refusal must say the box cannot carry the scan, got:\n%s", out)
	}
}

// TestGovulncheckRefusalNamesMeasuredNumbers pins the evidence rule: a refusal
// with no numbers is indistinguishable from a broken script.
func TestGovulncheckRefusalNamesMeasuredNumbers(t *testing.T) {
	out, _ := runGovulncheck(t, "GOVULNCHECK_HOST_AVAIL_MB=64")
	for _, want := range []string{"usable", "peak", "host"} {
		if !contains(out, want) {
			t.Errorf("refusal must report %q, got:\n%s", want, out)
		}
	}
}

// TestGovulncheckRefusalNamesTheOverride pins discoverability: whoever hits the
// refusal must learn how to proceed without reading the source.
func TestGovulncheckRefusalNamesTheOverride(t *testing.T) {
	out, _ := runGovulncheck(t, "GOVULNCHECK_HOST_AVAIL_MB=64")
	if !contains(out, "GOVULNCHECK_FORCE=1") {
		t.Errorf("refusal must name GOVULNCHECK_FORCE=1, got:\n%s", out)
	}
}

// TestGovulncheckForceOverridesTheRefusal pins that the override actually
// overrides. It uses the dry run: the point is the DECISION, and letting the
// real scan run here would spend 4.7 GB and ~100s of a CI shard to learn
// nothing further — the earlier version did exactly that and failed on a
// message, not on behaviour.
func TestGovulncheckForceOverridesTheRefusal(t *testing.T) {
	out, code := runGovulncheck(t,
		"GOVULNCHECK_HOST_AVAIL_MB=64",
		"GOVULNCHECK_FORCE=1",
		"GOVULNCHECK_NO_CGROUP=1",
		"GOVULNCHECK_DRY_RUN=1",
	)
	if code != 0 {
		t.Fatalf("FORCE=1 with DRY_RUN must exit 0, got %d:\n%s", code, out)
	}
	if contains(out, "cannot carry the scan") {
		t.Errorf("FORCE=1 must not print a refusal while it runs anyway, got:\n%s", out)
	}
	if !contains(out, "forcing past capacity") {
		t.Errorf("FORCE=1 must say it is forcing, got:\n%s", out)
	}
}

func contains(haystack, needle string) bool { return strings.Contains(haystack, needle) }

// TestGovulncheckRunsUnderPlainSh pins the interpreter, not the behaviour: the
// gate must parse and produce a package list under `sh`, which is what lefthook
// actually uses. Bash-only syntax parses fine under `bash -n` and then fails at
// push time, which is how a broken gate reaches the remote.
func TestGovulncheckRunsUnderPlainSh(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh on this host")
	}
	shPath, err := exec.LookPath("sh")
	if err != nil {
		t.Fatalf("lookpath sh: %v", err)
	}
	if out, err := exec.CommandContext(t.Context(), shPath, "-n", govulncheckPath(t)).CombinedOutput(); err != nil {
		t.Fatalf("gate does not parse under sh: %v\n%s", err, out)
	}

	root, err := filepath.Abs(filepath.Join(".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	// Refuse on capacity, but AFTER the package list is built: an empty list is
	// reported as its own failure, and that is exactly what a bashism under sh
	// produced ("govulncheck: no package patterns provided").
	// #nosec G204 -- test-owned arguments: a literal interpreter path and a
	// path derived from this package's own working directory.
	cmd := exec.CommandContext(t.Context(), shPath, govulncheckPath(t))
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOVULNCHECK_HOST_AVAIL_MB=64")
	out, _ := cmd.CombinedOutput()
	body := string(out)
	if contains(body, "no package patterns") || contains(body, "mapfile") {
		t.Fatalf("gate lost its package list under sh:\n%s", body)
	}
	if contains(body, "syntax error") {
		t.Fatalf("gate has bash-only syntax that sh rejects:\n%s", body)
	}
}
