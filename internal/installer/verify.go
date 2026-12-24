// Installer engine: verify runs the scaffold's deferred gate suite on an
// existing checkout.
//
// A fast scaffold (the default) writes a product-specific tree and proves it
// builds, but skips the gate suite that refreshes derived files invalidated by
// trimming and renaming (recipe receipt hashes, generated docs, accepted
// surface baselines, the Tailwind bundle). This command runs exactly that
// suite on a tree that already exists, so a fast-init tree has a one-command
// path to green without re-scaffolding.
package installer

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Verify refreshes the derived files a trim or rename invalidates and then
// proves the tree passes the same checks the scaffold's --verify runs. It
// rewrites only derived files (docs, receipts hashes, allowlists, css).
func Verify(ctx context.Context, dir string, stdout io.Writer) error {
	if strings.TrimSpace(dir) == "" {
		return &ExitError{code: 1, msg: "verify: --dir is required"}
	}
	info, err := os.Stat(dir)
	if err != nil {
		return &ExitError{code: 1, msg: "verify: " + err.Error()}
	}
	if !info.IsDir() {
		return &ExitError{code: 1, msg: "verify: " + dir + " is not a directory"}
	}
	if _, serr := os.Stat(filepath.Join(dir, "cmd", "check-shape", "main.go")); serr != nil {
		return &ExitError{
			code: 1,
			msg:  "verify: " + dir + " is not a gogogo checkout (cmd/check-shape missing)",
		}
	}
	if gerr := proveScaffoldGates(ctx, dir, stdout); gerr != nil {
		return gerr
	}
	fmt.Fprintln(stdout, "gogogo: verify: tree gates OK")
	return nil
}

// runVerify is the CLI half of Verify.
func runVerify(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet(verbVerify, flag.ContinueOnError)
	dir := fs.String("dir", "", "the checkout to verify (required)")
	fs.SetOutput(stdout)
	if err := fs.Parse(args); err != nil {
		return err
	}
	return Verify(ctx, *dir, stdout)
}
