// Scaffold-time shape application: the clone ships every target, and the
// declared shape is what turns it into a web app, an API, a desktop shell, or
// the full template.
package installer

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	shapekit "github.com/calionauta/gogogo/internal/shape"
)

// shapeEntrypoints are the dirs a shape may keep. They are the only targets the
// clone carries, so "remove what the shape does not ship" is a closed walk.
//
// The evolution pair is deliberately NOT here. `cmd/gogogo` and `cmd/gogogo-mcp`
// stay in the developer checkout (the tree's own Makefile targets and recipe
// proof call them); they are kept out of product binaries by
// `cmd/check-product-boundary`, not by deleting the developer tooling. The
// consumer pair keeps its placeholders and is renamed to the product's name.
var shapeEntrypoints = []string{
	"cmd/web", "cmd/desktop", "cmd/gui", "cmd/mobile",
	shapekit.CmdProductMCP, shapekit.CmdProductCLI,
}

// evolutionEntrypoints are the builder's two surfaces, by the names they carry
// in the TEMPLATE and keep in every generated checkout. The rename protects
// these paths from both the content pass and the path move, so
// `go run ./cmd/gogogo ...` in the product's Makefile, docs and recipe checks
// stays real.
var evolutionEntrypoints = []string{"cmd/gogogo", "cmd/gogogo-mcp"}

// applyShapeIfNeeded prunes entrypoints the chosen shape does not ship and
// records it. The evolution pair stays: a product's developer checkout needs
// the builder its own Makefile calls (`check-recipes`, `check-locales`,
// `new feature`), while product binaries stay free of it by the boundary gate.
func applyShapeIfNeeded(opt options, stdout io.Writer) error {
	if opt.shape == "" {
		opt.shape = string(shapekit.Full)
	}
	orphans := shapeOrphanDirs(opt.dir, opt.shape)
	cfg, err := pruneShapeEntrypoints(opt.dir, opt.shape)
	if err != nil {
		return err
	}
	// Provenance: an orphan pruned below (features/app, internal/desktopboot)
	// is a shape removal like the entrypoint directories, so `shape.yml` names
	// it. Otherwise the gate and docs would claim a path the shape removed
	// without recording the decision.
	cfg.Removed = append(cfg.Removed, orphans...)
	// `api` is the one shape with a runtime consequence, so the operator hears
	// how it is enforced: the same cmd/web answers 404 for page paths.
	if cfg.Shape == shapekit.API {
		fmt.Fprintln(stdout, "gogogo: shape api — entrypoints pruned; page routes answer 404 at runtime")
		fmt.Fprintln(stdout, "        (set APP_SHAPE=api for a deployed binary; the record is read otherwise)")
	}
	// Recorded here, not by the caller: the record is the contract the gate
	// reads, and a caller that pruned without recording would leave the tree
	// claiming `full` while three entrypoints were gone — exactly the failure
	// `make check-shape` exists to catch.
	if err := writeShapeRecord(opt.dir, cfg); err != nil {
		return err
	}
	return removeAllPresent(opt.dir, orphans)
}

func shapeNames() string {
	names := make([]string, 0, len(shapekit.All))
	for _, s := range shapekit.All {
		names = append(names, string(s))
	}
	return strings.Join(names, "|")
}

// applyShape prunes the entrypoints the shape does not ship and writes the
// record. It returns the config it wrote, so the plan and the report print the
// same answer the gate will read.
//
// A shape never deletes non-entrypoint code: `web` drops cmd/desktop|gui|mobile
// but keeps features/ and internal/. Page routes are not conditional on a shape
// yet (`api` needs the server.PageRoutes seam), so the caller warns about that
// instead of pretending the shape removed them.
// pruneShapeEntrypoints removes the dirs the shape does not ship and returns
// what it removed, WITHOUT writing the record. `writeShapeRecord` does that
// later, after the rename: the record must name the paths the tree has NOW, so
// `product` is the name the consumer MCP carries once scaffolding finishes.
func pruneShapeEntrypoints(root, raw string) (shapekit.Config, error) {
	cfg, err := shapekit.Parse(shapekit.Config{Shape: shapekit.Shape(raw)})
	if err != nil {
		return shapekit.Config{}, err
	}
	// The record may name the consumer MCP by its PLACEHOLDER
	// (`cmd/product-mcp`, written by shapekit.Parse) or by the product's own
	// name, depending on whether this runs before or after the rename. Compare
	// by ROLE, not by string: a literal comparison silently kept nothing and
	// then reported the survivor in `removed:`, which left the same path in
	// `entrypoints:` and `removed:` at once.
	keep := map[string]bool{}
	for _, ep := range cfg.Entrypoints {
		keep[ep] = true
		// Both consumer surfaces are placeholders in the template and carry the
		// product's name in a generated tree. Compare by ROLE, not by string,
		// or the prune drops whichever spelling it did not expect.
		if sameEntrypointRole(ep, shapekit.CmdProductMCP) {
			keep[shapekit.CmdProductMCP] = true
		}
		if ep == shapekit.CmdProductCLI {
			keep[shapekit.CmdProductCLI] = true
		}
	}
	var removed []string
	for _, ep := range shapeEntrypoints {
		if keep[ep] || keep[placeholderOf(ep)] {
			continue
		}
		dir := filepath.Join(root, filepath.FromSlash(ep))
		if _, statErr := os.Stat(dir); os.IsNotExist(statErr) {
			continue
		}
		if rmErr := os.RemoveAll(dir); rmErr != nil {
			return shapekit.Config{}, fmt.Errorf("shape %s: remove %s: %w", cfg.Shape, ep, rmErr)
		}
		removed = append(removed, placeholderOf(ep))
	}
	cfg.Removed = removed
	return cfg, nil
}

// writeShapeRecord persists the shape the tree actually ended up with. Called
// after the rename, so the paths it records are the ones on disk.
func writeShapeRecord(root string, cfg shapekit.Config) error {
	return shapekit.Write(root, cfg)
}

// applyShape is prune-then-record, for callers that are not scaffolding a
// product (a shape applied to an already-renamed tree).
func applyShape(root, raw string) (shapekit.Config, error) {
	orphans := shapeOrphanDirs(root, raw)
	cfg, err := pruneShapeEntrypoints(root, raw)
	if err != nil {
		return shapekit.Config{}, err
	}
	cfg.Removed = append(cfg.Removed, orphans...)
	if err := writeShapeRecord(root, cfg); err != nil {
		return shapekit.Config{}, err
	}
	if err := removeAllPresent(root, orphans); err != nil {
		return shapekit.Config{}, err
	}
	return cfg, nil
}

// sameEntrypointRole reports whether two entrypoint paths address the consumer
// MCP, whatever name each carries: `cmd/product-mcp` before the rename,
// `cmd/<product>-mcp` after.
func sameEntrypointRole(a, b string) bool {
	return strings.HasSuffix(a, "-mcp") && path.Base(a) != "gogogo-mcp" &&
		strings.HasSuffix(b, "-mcp")
}

// placeholderOf normalizes an entrypoint path to the template's own spelling,
// so the record a scaffold writes never names the product's variant.
func placeholderOf(ep string) string {
	if sameEntrypointRole(ep, shapekit.CmdProductMCP) {
		return shapekit.CmdProductMCP
	}
	return ep
}

// removeAllPresent deletes the paths that exist and ignores the rest.
func removeAllPresent(root string, paths []string) error {
	for _, ep := range paths {
		dir := filepath.Join(root, filepath.FromSlash(ep))
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("remove %s: %w", ep, err)
		}
	}
	return nil
}

// shapeOrphanCandidates are desktop/GUI-only packages that live outside cmd/*
// and become unreferenced when the native targets are pruned.
var shapeOrphanCandidates = []string{"features/app", "internal/desktopboot"}

// shapeOrphanDirs returns desktop-only directories with zero surviving Go
// importers under web or api shapes.
func shapeOrphanDirs(root, rawShape string) []string {
	if root == "" {
		return nil
	}
	cfg, err := shapekit.Parse(shapekit.Config{Shape: shapekit.Shape(rawShape)})
	if err != nil || (cfg.Shape != shapekit.Web && cfg.Shape != shapekit.API) {
		return nil
	}
	if _, statErr := os.Stat(filepath.Join(root, "go.mod")); statErr != nil {
		return nil
	}
	mod, err := modulePath(root)
	if err != nil || mod == "" {
		return nil
	}
	skip := append(removedPrefixes(string(cfg.Shape)), evolutionEntrypoints...)
	var out []string
	for _, cand := range shapeOrphanCandidates {
		info, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(cand)))
		if statErr != nil || !info.IsDir() {
			continue
		}
		users, impErr := targetImporters(root, mod+"/"+cand, cand, skip, nil)
		if impErr == nil && len(users) == 0 {
			out = append(out, cand)
		}
	}
	return out
}
