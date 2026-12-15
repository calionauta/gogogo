// Installer engine: --run requirement checks (make+air)
package installer

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// lookPath is a seam for tests. The host keeps its agent tools in ~/.local/bin
// and ~/bin, which an interactive login puts on PATH but an agent's
// non-interactive shell often does not; probe them explicitly instead of
// reporting an installed tool as missing.
var lookPath = hostLookPath

func hostLookPath(name string) (string, error) {
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	home, herr := os.UserHomeDir()
	if herr != nil {
		return "", exec.ErrNotFound
	}
	for _, dir := range []string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, "bin"),
		filepath.Join(home, "go", "bin"),
	} {
		path := filepath.Join(dir, name)
		if info, serr := os.Stat(path); serr == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return path, nil
		}
	}
	return "", exec.ErrNotFound
}

// lookGit reports whether git resolves (clone needs it).
var lookGit = func() error { _, err := lookPath("git"); return err }

// preflightRun verifies the two tools the --run handoff needs. Called up
// front with the rest of preflight: failing after a minutes-long
// scaffold+prove would be cruel.
func preflightRun(w io.Writer) error {
	for _, tool := range []struct{ name, hint string }{
		{makeCommand, "install make (macOS: xcode-select --install; " +
			"Windows: choco install make, or use WSL)"},
		{"air", "go install github.com/air-verse/air@latest"},
	} {
		if _, err := lookPath(tool.name); err != nil {
			return &ExitError{code: 1, msg: "gogogo: " + tool.name +
				" not found — needed for --run (`make dev`). " +
				"Install it: " + tool.hint}
		}
	}
	if runtime.GOOS == "windows" {
		fmt.Fprintln(w, "gogogo: note: --run on Windows keeps a supervisor "+
			"process (no exec); Ctrl-C still stops dev")
	}
	return nil
}
