// Installer engine: the toolchain pin proof.
//
// It lives beside the main proof (prove, in run.go) but in its own file because
// it is conditional: only a real template tree carries internal/toolchain_pin_test.go.
// The synthetic fixtures do not, and the proof must not invent a failure there.
package installer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// The pin test reads these files and compares their versions against go.mod.
// Kept as its own list on purpose (cmd/bump-go-toolchain says what to write,
// internal/toolchain_pin_test.go says what to verify, this says what the fast
// path checks without compiling); TestToolchainPinFastCheckCatchesDrift proves
// it still catches drift in the non-Go files the test names.
var (
	goPinDirectiveRE = regexp.MustCompile(`(?m)^go (\d+\.\d+(?:\.\d+)?)$`)
	goPinModuleRE    = regexp.MustCompile(`(?m)^module[ \t]+(\S+)[ \t]*$`)
	goPinVersionRE   = regexp.MustCompile(`GO_VERSION:-([0-9][0-9.]*)`)
	goPinImageRE     = regexp.MustCompile(`golang:([0-9][0-9.]*)-alpine`)
)

// proveToolchainPin runs the pin test when the tree carries it.
//
// The pin surface names files by PATH (cmd/<name>-mcp/go.mod,
// skills/<name>-coding-standards/SKILL.md), so a rename that rewrote the
// references but left the directories behind breaks it while the build above
// stays green. This is the cheapest check that can see the difference; the
// synthetic fixtures have no internal/ directory and skip it.
func proveToolchainPin(ctx context.Context, dir string, stdout io.Writer) error {
	present, err := pinSurfacePresent(dir)
	if err != nil {
		return err
	}
	if !present {
		return nil
	}
	fmt.Fprintln(stdout, "gogogo: prove: go test ./internal/ -run TestGoToolchainPin …")
	out, err := runIn(ctx, dir, "go", testVerb, countOnceFlag, "./internal/", "-run", "TestGoToolchainPin")
	if err != nil {
		return &ExitError{code: 2, msg: fmt.Sprintf(
			"toolchain pin proof failed (%v) - a path the pin surface names does not "+
				"exist, which is what a rename that rewrote paths without moving "+
				"directories leaves behind:\n%s",
			err, tailLines(string(out), proofBuildTailLines))}
	}
	return nil
}

// pinSurfacePresent reports whether the tree carries the pin test at all. A
// tree without it is a fixture, not a failure; anything else from Stat (a
// permission error, a missing --dir) must not be read as "no pin here", which
// would silently skip the proof.
func pinSurfacePresent(dir string) (bool, error) {
	switch _, err := os.Stat(filepath.Join(dir, "internal", "toolchain_pin_test.go")); {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("look for the toolchain pin surface: %w", err)
	}
	return true, nil
}

// proveToolchainPinFast is the fast proof's pin check: it reads the files
// internal/toolchain_pin_test.go asserts instead of compiling and running that
// test, so the fast path pays file reads rather than a go test build. --verify
// still runs proveToolchainPin (the real test).
func proveToolchainPinFast(dir string) error {
	present, err := pinSurfacePresent(dir)
	if err != nil {
		return err
	}
	if !present {
		return nil
	}
	goMod, err := readPinFile(dir, "go.mod")
	if err != nil {
		return err
	}
	directives := goPinDirectiveRE.FindAllStringSubmatch(goMod, -1)
	if len(directives) != 1 {
		return pinDrift("go.mod: found %d `go` directives, want exactly 1", len(directives))
	}
	full := directives[0][1]
	if strings.Count(full, ".") != 2 {
		return pinDrift("go.mod declares `go %s`: the pin surface assumes a full patch version (X.Y.Z)", full)
	}
	minor := full[:strings.LastIndex(full, ".")]

	for _, pin := range []struct {
		file string
		re   *regexp.Regexp
	}{
		{"bin/install-go-toolchain.sh", goPinVersionRE},
		{"Dockerfile", goPinImageRE},
		{"deploy/Dockerfile.prod", goPinImageRE},
	} {
		body, rerr := readPinFile(dir, pin.file)
		if rerr != nil {
			return rerr
		}
		matches := pin.re.FindAllStringSubmatch(body, -1)
		if len(matches) == 0 {
			return pinDrift("%s no longer declares a Go version (%s)", pin.file, pin.re)
		}
		for _, m := range matches {
			if m[1] != full {
				return pinDrift("%s declares Go %s, go.mod requires %s", pin.file, m[1], full)
			}
		}
	}

	skill, err := pinSkillPath(goMod)
	if err != nil {
		return err
	}
	claims := []struct {
		file string
		want string
	}{
		{skill, full},
		{"AGENTS.md", "Go " + minor},
		{"README.md", "Go " + minor},
		{"docs/stack-layers.md", "Go " + minor},
		{"docs/exception-to-go.md", "Go " + minor},
		{"scripts/desktop-build.sh", "Go " + minor},
	}
	for _, claim := range claims {
		body, rerr := readPinFile(dir, claim.file)
		if rerr != nil {
			return rerr
		}
		if !strings.Contains(body, claim.want) {
			return pinDrift("%s does not mention %q", claim.file, claim.want)
		}
	}
	return nil
}

// pinSkillPath names the skill file the pin surface checks: the directory
// carries the project name from the module path, so a rename that did not move
// it is exactly the drift this catches.
func pinSkillPath(goMod string) (string, error) {
	m := goPinModuleRE.FindStringSubmatch(goMod)
	if m == nil {
		return "", pinDrift("go.mod has no module line to name skills/<name>-coding-standards")
	}
	name := path.Base(m[1])
	if name == "." || name == ".." || name == "/" || strings.ContainsAny(name, `/\`) {
		return "", pinDrift("go.mod module path %q does not name a project directory", m[1])
	}
	return "skills/" + name + "-coding-standards/SKILL.md", nil
}

func readPinFile(dir, rel string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		return "", &ExitError{code: 2, msg: fmt.Sprintf(
			"toolchain pin check failed: read %s: %v - the pin surface names files "+
				"by path, so a missing one is what a rename that rewrote paths "+
				"without moving directories leaves behind", rel, err)}
	}
	return string(b), nil
}

func pinDrift(format string, args ...any) error {
	return &ExitError{code: 2, msg: fmt.Sprintf("toolchain pin check failed: "+format+
		" (same surface TestGoToolchainPin asserts; a Go bump has to reach every file)", args...)}
}
