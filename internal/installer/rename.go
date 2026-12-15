// Installer engine: project rename (module path + references)
package installer

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/calionauta/gogogo/internal/recipe"
	shapekit "github.com/calionauta/gogogo/internal/shape"
)

// binarySniffLen bounds the binary sniff: NUL bytes past this window do not
// matter because the rewrite only touches text-like tracked sources.
const binarySniffLen = 8192

// renameIdentity answers "what is this tree called?" from the tree itself.
//
// It used to be three compile-time constants. That worked exactly once: a
// scaffold rewrites those constants, so the SECOND hop was correct only if the
// rewrite happened to catch every one of them — and it did not catch the owner,
// so a fork's tool cloned the template's org instead of its own. Reading
// `go.mod` makes the answer true for any tree, on any hop, without a constant
// that has to remember to rewrite itself.
//
// A tree with no readable module (a unit-test fixture) falls back to the
// template constants, which is what those fixtures assume.
func renameIdentity(root string) (owner, name, module string) {
	if raw, err := os.ReadFile(filepath.Join(root, "go.mod")); err == nil {
		for line := range strings.SplitSeq(string(raw), "\n") {
			mod, ok := strings.CutPrefix(strings.TrimSpace(line), "module ")
			if !ok {
				continue
			}
			if o, n, ok := splitModulePath(strings.TrimSpace(mod)); ok {
				return o, n, "github.com/" + o + "/" + n
			}
		}
	}
	return templateOwner, templateRepo, templateModulePath
}

// splitModulePath accepts `<host>/<owner>/<repo>` and nothing deeper: a test
// binary's main package is four segments (…/internal/installer), which is not a
// product identity.
func splitModulePath(mod string) (owner, repo string, ok bool) {
	parts := strings.Split(mod, "/")
	if len(parts) != 3 || !strings.Contains(parts[0], ".") {
		return "", "", false
	}
	return parts[1], parts[2], true
}

// renameTree ports the scripts/rename-project.py rules: module path first,
// bare name second, Pages host only on owner change, and then the paths.
// Shields sibling repos, skips generated site/docs output. Operates on tracked
// files when inside a git checkout, otherwise walks the tree skipping .git.
func renameTree(root, newName, newOwner string) error {
	oldOwner, oldName, oldModule := renameIdentity(root)
	newModule := "github.com/" + newOwner + "/" + newName

	foreign := []string{
		"github.com/calionauta/ai-credits",
		"github.com/calionauta/datastar-lint",
		"github.com/calionauta/pi-leakguard",
	}

	t, err := openTree(root)
	if err != nil {
		return err
	}
	defer t.Close()
	files, err := collectRenameFiles(root)
	if err != nil {
		return err
	}

	for _, p := range files {
		if err := rewriteRenameFile(t, p, oldModule, newModule, oldOwner, oldName, newOwner, newName, foreign); err != nil {
			return err
		}
	}

	// The content pass rewrote every REFERENCE to a name-bearing path
	// (`./cmd/gogogo` became `./cmd/my-app`, the pin surface became
	// `cmd/my-app-mcp/go.mod`). Leaving the directories named gogogo makes each
	// of those references point at nothing -- and the build proof stays green,
	// because it never opens them.
	if err := moveRenamePaths(t, root, oldName, newName); err != nil {
		return err
	}
	if err := repointRenameSymlinks(t, root, oldName, newName); err != nil {
		return err
	}
	// The rename changes string widths: a map or struct literal written to line
	// up under `gogogo` no longer lines up under a longer name, and the tree
	// ships gofumpt-dirty (the lint gate reads it). Format what the pass wrote.
	if err := gofmtRenamedFiles(t, root, files); err != nil {
		return err
	}
	// The receipts record a hash per copied file. Every rewrite above changed
	// those bytes, so a tree that skipped this step ships receipts whose hashes
	// no longer describe anything — and then `recipe install` copies wrong,
	// `--recipes` prunes wrong and `recipe test` derives the wrong scope. The
	// template's own receipts had rotted this way in 82 of 276 files.
	return rehashReceipts(root)
}

// gofmtRenamedFiles re-formats the Go files the rename rewrote. A file that no
// longer parses is left alone: go vet is the right gate to name that, not a
// formatter that quietly drops the error.
func gofmtRenamedFiles(t *treeFS, root string, files []string) error {
	for _, p := range files {
		if !strings.HasSuffix(p, ".go") {
			continue
		}
		// collectRenameFiles walks with an absolute root, so p is absolute; a
		// relative p still resolves under root.
		abs := p
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(root, filepath.FromSlash(p))
		}
		raw, err := t.ReadFile(abs)
		if err != nil {
			continue
		}
		out, ferr := format.Source(raw)
		if ferr != nil || bytes.Equal(out, raw) {
			continue
		}
		if err := t.WriteFile(abs, out, sourceFileMode); err != nil {
			return err
		}
	}
	return nil
}

// rehashReceipts rewrites the recorded hashes of the files that still exist.
// A path the rename moved is not present any more; it is dropped from the
// receipt rather than recorded with a hash of nothing, because a receipt that
// claims a file nobody can open is the kind of lie `recipe receipts` exists to
// catch.
func rehashReceipts(root string) error {
	ids, err := recipe.ListReceipts(root)
	if err != nil {
		return err
	}
	for _, id := range ids {
		r, lerr := recipe.LoadReceipt(root, id)
		if lerr != nil {
			return lerr
		}
		if r.Removed != "" {
			continue // a tombstone describes data, not bytes
		}
		files := make(map[string]string, len(r.Files))
		for path := range r.Files {
			full := filepath.Join(root, filepath.FromSlash(path))
			raw, rerr := os.ReadFile(full)
			if rerr != nil {
				continue // moved away by the rename: the path is gone
			}
			files[path] = recipe.Hash(raw)
		}
		r.Files = files
		if err := recipe.SaveReceipt(root, r); err != nil {
			return err
		}
	}
	return nil
}

func walkRenameTree(root string, fn func(rel string, info os.FileInfo) error) error {
	return filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return relErr
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == gitDirName || strings.HasPrefix(rel, gitDirName+"/") {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		// Generated by site/build.mjs: never hand-edited, so never moved
		// either. Same skip list as the content pass and as
		// scripts/rename-project.py's GENERATED_PREFIXES, so the two ports stay
		// interchangeable.
		if isVendoredSkill(rel) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == "site/docs" || strings.HasPrefix(rel, "site/docs/") {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == "site/llms.txt" || rel == "site/llms-full.txt" || rel == "site/sitemap.xml" {
			return nil
		}
		return fn(rel, info)
	})
}

func collectRenameFiles(root string) ([]string, error) {
	var files []string
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if info.IsDir() {
			if rel == gitDirName || strings.HasPrefix(rel, gitDirName+string(filepath.Separator)) {
				return filepath.SkipDir
			}
			if rel == "site/docs" || strings.HasPrefix(rel, "site/docs"+string(filepath.Separator)) {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == "site/llms.txt" || rel == "site/llms-full.txt" || rel == "site/sitemap.xml" {
			return nil
		}
		// Vendored upstream skills are byte-identical pins (UPSTREAM_SHA);
		// never rewrite them here. Dirs skip the subtree; files skip the write.
		if isVendoredSkill(filepath.ToSlash(rel)) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == filepath.Join("cmd", "gogogo", "rename.go") {
			return nil
		}
		// Skip symlinks and other non-regular files. .agents/skills/*
		// are symlinks to dirs inside skills/; Walk reports the link
		// itself (IsDir false), and reading through it fails with
		// "is a directory". The link target is walked via its real
		// path, so nothing is missed by skipping the link.
		if !info.Mode().IsRegular() {
			return nil
		}
		files = append(files, p)
		return nil
	})
	return files, err
}

func rewriteRenameFile(
	t *treeFS,
	path, oldModule, newModule string,
	oldOwner, oldName, newOwner, newName string,
	foreign []string,
) error {
	raw, err := t.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if len(raw) > 0 && isBinary(raw) {
		return nil
	}
	text := string(raw)
	orig := text
	placeholders := map[string]string{}
	for i, repo := range foreign {
		token := "\x00FOREIGN" + string(rune('0'+i)) + "\x00"
		if strings.Contains(text, repo) {
			placeholders[token] = repo
			text = strings.ReplaceAll(text, repo, token)
		}
	}
	// The evolution pair and its upstream distribution stay named `gogogo`
	// in every generated checkout: the tree's Makefile, docs and recipe gates
	// call `./cmd/gogogo`, while the consumer CLI owns the product's bare name.
	// The module path inside those packages still follows the product (Go
	// imports are rewritten below), only the literal path/binary/tool names
	// are pinned.
	text = protectEvolutionRefs(text, path, placeholders)
	text = strings.ReplaceAll(text, oldModule, newModule)
	if newOwner != oldOwner {
		text = strings.ReplaceAll(text, oldOwner+"/"+oldName, newOwner+"/"+newName)
		text = strings.ReplaceAll(text, oldOwner+".github.io", newOwner+".github.io")
		// The tool's own owner constant is what a FORK reads next: left alone,
		// a product's tool clones the template's org (`calionauta/<product>`)
		// instead of its own. The repo half follows the bare-name pass.
		text = ownerConstantRE(oldOwner).ReplaceAllString(text, "${1}"+newOwner+"${2}")
	}
	// The consumer MCP's name is a PLACEHOLDER (`product-mcp`), not a project
	// name, so the bare-name pass above does not touch it — and it must not:
	// substituting `oldName` would miss it entirely. Rewriting the placeholder
	// keeps every REFERENCE consistent with the directory the move step renames
	// (the shape enum, the boundary check, the docs). Without this, a generated
	// product's own gates look for `cmd/product-mcp`, which no longer exists,
	// and `make check-shape` fails inside the product.
	if shapekit.CmdProductMCPBase != oldName+"-mcp" {
		text = strings.ReplaceAll(text, shapekit.CmdProductMCPBase, newName+"-mcp")
	}
	// The consumer CLI takes the product's BARE name; the evolution pair keeps
	// its `gogogo` names (protected above) so the two never collide. When a
	// product is re-scaffolded in place (its tests run the installer against the
	// product checkout), the placeholder constants already carry the old
	// product name; the bare-name pass below moves them and sanitizes
	// identifiers, so the raw replace must not run first.
	if shapekit.CmdProductCLIBase != oldName {
		text = strings.ReplaceAll(text, shapekit.CmdProductCLIBase, newName)
	}
	// TOOL names carry the same placeholder: `product_describe` and
	// `product_invoke` are what an MCP client sees in its tool list. Left
	// alone, two products an agent connects to would advertise identically
	// named tools and the client could not route a call to the right one.
	text = strings.ReplaceAll(text, `"product_`, `"`+newName+`_`)
	// The identity the server reports to an MCP client is the BARE product
	// name — no `-mcp` suffix — so it is rewritten from the placeholder and
	// not from whatever the CmdProductMCP pass produced above.
	text = strings.ReplaceAll(text, `Name:    "product"`, `Name:    "`+newName+`"`)
	// The bare-name pass below runs LAST, so a newName that ENDS in oldName
	// (`gogogo` -> `bussola-coletiva-gogogo`) would have its own suffix
	// rewritten a second time — the module path and every reference written
	// above would come out doubled. Mask the finished newName, run the pass,
	// restore it. For a newName that does not contain oldName this is a no-op.
	finished := map[string]string{}
	if strings.Contains(newName, oldName) {
		const token = "\x00NEWNAME\x00"
		if strings.Contains(text, newName) {
			finished[token] = newName
			text = strings.ReplaceAll(text, newName, token)
		}
	}
	text = replaceBareName(text, oldName, newName)
	for token, repo := range placeholders {
		text = strings.ReplaceAll(text, token, repo)
	}
	for token, name := range finished {
		text = strings.ReplaceAll(text, token, name)
	}
	if text != orig {
		if err := t.WriteFile(path, []byte(text), scaffoldFileMode); err != nil {
			return err
		}
	}
	return nil
}

func isNameNeighbor(b byte) bool {
	return b == '/' || b == '.' || b == '-' || b == '_' ||
		(b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func protectCommandGogogo(text string, placeholders map[string]string) string {
	matches := evolutionCommandRE.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for i, m := range matches {
		start, end := m[2], m[3]
		token := fmt.Sprintf("\x00EVOLC%d\x00", i)
		placeholders[token] = "gogogo"
		b.WriteString(text[last:start])
		b.WriteString(token)
		last = end
	}
	b.WriteString(text[last:])
	return b.String()
}

// replaceBareName rewrites the template's bare name everywhere the pass used
// to, except inside a longer identifier: there a hyphenated newName
// (`bussola-coletiva-gogogo`) is a syntax error — the module-root package
// (`gogogofullstacktemplate`) and the JS globals (`__gogogoClientID`) take the
// name with its hyphens removed instead. For a newName with no hyphen the two
// forms are identical.
func replaceBareName(text, oldName, newName string) string {
	ident := strings.ReplaceAll(newName, "-", "")
	var b strings.Builder
	for i := 0; i < len(text); {
		j := strings.Index(text[i:], oldName)
		if j < 0 {
			b.WriteString(text[i:])
			break
		}
		j += i
		b.WriteString(text[i:j])
		end := j + len(oldName)
		if (j > 0 && isIdentByte(text[j-1])) || (end < len(text) && isIdentByte(text[end])) {
			b.WriteString(ident)
		} else {
			b.WriteString(newName)
		}
		i = end
	}
	return b.String()
}

// isIdentByte reports whether b continues a Go/JS identifier.
func isIdentByte(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// ownerConstantRE matches the tool's owner constant declaration, whatever the
// spacing, so the rewrite does not depend on how the file is formatted.
func ownerConstantRE(oldOwner string) *regexp.Regexp {
	return regexp.MustCompile(`(templateOwner\s*=\s*")` + regexp.QuoteMeta(oldOwner) + `(")`)
}

func isBinary(chunk []byte) bool {
	if len(chunk) > binarySniffLen {
		chunk = chunk[:binarySniffLen]
	}
	return slices.Contains(chunk, 0)
}
