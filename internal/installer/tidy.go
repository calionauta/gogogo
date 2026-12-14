// Installer: what a drop leaves behind in the files it does not own.
//
// A dropped slice keeps its marks in shared places — imports in a test file, a
// row in the UI registry, a rule in the shared stylesheet, an entry in a gate's
// own list. The slice's receipt cannot name those lines, so the leftovers show
// up as gate failures in the tree the drop just produced (`go vet`,
// `check-classes`, `check-flatdeps`). Everything here runs once, after the last
// slice or unit is gone, and only removes what points at something that no
// longer exists.
package installer

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/calionauta/daisyui-lint/daisyui"

	"github.com/calionauta/gogogo/internal/uiregistry"
)

// chromeCSS is the shared stylesheet whose `app-*`/`ui-*`/`is-*` vocabulary
// `make check-classes` holds to "every selector still has a consumer".
const chromeCSS = "web/resources/static/chrome.css"

// pruneUnusedImportLines drops the import specs a line drop orphaned.
//
// Stripping a test block removes the only caller of an import and leaves the
// import behind, and `go vet` then refuses the tree the drop just produced: the
// room test was the last user of db, dbgen, dbschema, recipe and register in
// chi_test.go. A file that no longer parses is left alone — a syntax error is
// not this pass's to hide.
func pruneUnusedImportLines(lines []string) []string {
	src := strings.Join(lines, "\n")
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return lines
	}
	used := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.GenDecl:
			if node.Tok == token.IMPORT {
				return false // the import names themselves are not uses
			}
		case *ast.Ident:
			used[node.Name] = true
		}
		return true
	})
	drop := map[int]bool{}
	for _, spec := range file.Imports {
		names := importLocalNames(spec)
		if names[0] == "_" || names[0] == "." {
			continue
		}
		// The package name is the compiler's to know, not the import path's
		// (`chi/v5` is package chi, `yaml.v3` is package yaml): the import goes
		// only when NONE of the plausible names is used in the file.
		if slices.ContainsFunc(names, func(n string) bool { return used[n] }) {
			continue
		}
		for l := fset.Position(spec.Pos()).Line; l <= fset.Position(spec.End()).Line; l++ {
			drop[l] = true
		}
	}
	if len(drop) == 0 {
		return lines
	}
	// A parenthesized block whose every spec went goes with them, or the file
	// keeps an empty `import ()`.
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT || !gd.Lparen.IsValid() {
			continue
		}
		all := true
		for _, spec := range gd.Specs {
			if !drop[fset.Position(spec.Pos()).Line] {
				all = false
				break
			}
		}
		if all {
			for l := fset.Position(gd.Pos()).Line; l <= fset.Position(gd.End()).Line; l++ {
				drop[l] = true
			}
		}
	}
	out := make([]string, 0, len(lines))
	for i, line := range lines {
		if !drop[i+1] {
			out = append(out, line)
		}
	}
	return out
}

// importLocalNames lists the names an import spec can be referenced by: the
// explicit name when it has one, else the last path segment plus the two shapes
// that segment usually stands in for — a `/v5` major suffix and a `.v3`
// gopkg.in suffix — and the hyphenated form with its last word.
func importLocalNames(spec *ast.ImportSpec) []string {
	if spec.Name != nil {
		return []string{spec.Name.Name}
	}
	parts := strings.Split(strings.Trim(spec.Path.Value, `"`), "/")
	base := parts[len(parts)-1]
	names := []string{base}
	if len(parts) > 1 && isMajorSuffix(base) {
		names = append(names, parts[len(parts)-2])
	}
	if stem, _, ok := strings.Cut(base, "."); ok {
		names = append(names, stem)
	}
	if i := strings.LastIndexAny(base, "-_."); i >= 0 && i+1 < len(base) {
		names = append(names, base[i+1:])
	}
	return names
}

// isMajorSuffix reports whether a path segment is a Go major-version suffix.
func isMajorSuffix(seg string) bool {
	if len(seg) < 2 || seg[0] != 'v' {
		return false
	}
	for _, r := range seg[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// tidyDroppedSurfaces removes what the dropped slices left in the tree's shared
// surfaces: the UI registry (and the compositions doc that anchors it), the
// shared stylesheet's dead rules, and the gates' own lists. Each pass keys on
// absence — a registry row whose source file is gone, a selector nothing names
// — so a tree that dropped nothing comes out untouched.
func tidyDroppedSurfaces(root string) error {
	if err := pruneStaleRegistry(root); err != nil {
		return err
	}
	if err := pruneDeadChromeSelectors(root); err != nil {
		return err
	}
	return pruneGateLists(root)
}

// pruneStaleRegistry drops the registry entries whose source file is gone, and
// then the numbered compositions those entries were the only anchor for: the
// gate checks the doc and the registry in both directions, so an entry cannot
// outlive its doc and a doc cannot outlive its entry.
func pruneStaleRegistry(root string) error {
	reg, err := uiregistry.Load(root)
	if err != nil {
		return nil // a tree without a registry has nothing to stale
	}
	kept := make([]uiregistry.Entry, 0, len(reg.Entries))
	for _, e := range reg.Entries {
		if _, serr := os.Stat(filepath.Join(root, filepath.FromSlash(e.Source))); serr != nil {
			continue
		}
		kept = append(kept, e)
	}
	if len(kept) == len(reg.Entries) {
		return nil
	}
	reg.Entries = kept
	raw, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	regPath := filepath.Join(root, filepath.FromSlash(uiregistry.Path))
	if err := os.WriteFile(regPath, append(raw, '\n'), sourceFileMode); err != nil { //nolint:gosec // tracked source file under the scaffold root
		return err
	}
	return pruneStaleCompositions(root, kept)
}

// numberedHeading is one numbered composition of the doc (`## 3. Empty state`).
var numberedHeading = regexp.MustCompile(`^## \d+\. `)

// pruneStaleCompositions removes the numbered doc sections no remaining
// registry entry anchors.
func pruneStaleCompositions(root string, entries []uiregistry.Entry) error {
	docPath := filepath.Join(root, "docs", "ui-compositions.md")
	raw, err := os.ReadFile(docPath)
	if err != nil {
		return nil
	}
	anchored := map[string]bool{}
	for _, e := range entries {
		if _, anchor, ok := strings.Cut(e.Doc, "#"); ok {
			anchored[anchor] = true
		}
	}
	lines := strings.Split(string(raw), "\n")
	out := make([]string, 0, len(lines))
	changed := false
	for i := 0; i < len(lines); i++ {
		if !numberedHeading.MatchString(lines[i]) {
			out = append(out, lines[i])
			continue
		}
		end := i + 1
		for end < len(lines) && !strings.HasPrefix(lines[end], "## ") {
			end++
		}
		if anchored[uiregistry.Slug(strings.TrimPrefix(lines[i], "## "))] {
			out = append(out, lines[i:end]...)
		} else {
			changed = true
		}
		i = end - 1
	}
	if !changed {
		return nil
	}
	body := strings.Join(out, "\n")
	for strings.Contains(body, "\n\n\n") {
		body = strings.ReplaceAll(body, "\n\n\n", "\n\n")
	}
	return os.WriteFile(docPath, []byte(body), sourceFileMode) //nolint:gosec // tracked source file under the scaffold root
}

// pruneDeadChromeSelectors removes the rules of the shared stylesheet whose
// `app-*`/`ui-*`/`is-*` selectors no longer appear anywhere a consumer can be —
// the same mention index `cmd/check-classes` reads (markup, docs, scripts), so
// the gate that runs after the scaffold agrees with the pass that shaped it.
func pruneDeadChromeSelectors(root string) error {
	cssPath := filepath.Join(root, filepath.FromSlash(chromeCSS))
	raw, err := os.ReadFile(cssPath)
	if err != nil {
		return nil
	}
	css := string(raw)
	mentioned := chromeMentions(root)
	var dead []string
	for name := range daisyui.CSSClasses(css) {
		if isLocalKitClass(name) && !mentioned[name] {
			dead = append(dead, name)
		}
	}
	if len(dead) == 0 {
		return nil
	}
	trimmed := dropDeadRules(css, dead)
	if trimmed == css {
		return nil
	}
	return os.WriteFile(cssPath, []byte(trimmed), sourceFileMode) //nolint:gosec // tracked source file under the scaffold root
}

// isLocalKitClass reports whether the repo's own kit owns the class name.
func isLocalKitClass(name string) bool {
	return strings.HasPrefix(name, "app-") || strings.HasPrefix(name, "ui-") || strings.HasPrefix(name, "is-")
}

// mentionRE is the permissive "did anyone name this class" probe of the gate:
// comments, docs and scripts all count.
var mentionRE = regexp.MustCompile(`\b(?:app|ui|is)-[a-z0-9-]+`)

// chromeMentions indexes the kit class names the tree still names, on the same
// paths `cmd/check-classes` reads: `.templ` under features/, internal/ and web/,
// and the static scripts plus docs that toggle or describe state classes.
func chromeMentions(root string) map[string]bool {
	mentioned := map[string]bool{}
	for _, dir := range []string{"features", "internal", "web"} {
		walkExts(root, dir, mentioned, ".templ")
	}
	for _, dir := range []string{"web/resources/static", "docs"} {
		walkExts(root, dir, mentioned, ".js", ".mjs", ".md")
	}
	return mentioned
}

// walkExts adds the mentionRE hits of every file under dir with one of exts.
func walkExts(root, dir string, mentioned map[string]bool, exts ...string) {
	_ = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !slices.Contains(exts, filepath.Ext(p)) {
			return nil
		}
		raw, rerr := os.ReadFile(p) //nolint:gosec // walk of the scaffold root
		if rerr != nil {
			return nil
		}
		for _, m := range mentionRE.FindAllString(string(raw), -1) {
			mentioned[m] = true
		}
		return nil
	})
}

// dropDeadRules removes the top-level rules whose every selector names a dead
// class, and trims a dead selector out of a list that still has a live one. A
// `:not(.dead)` guard is not a use, so that rule stays: it styles a live
// element. Comments are left alone — the gate judges selectors, and a comment
// that names a class keeps it alive on purpose.
func dropDeadRules(css string, dead []string) string {
	lines := strings.Split(css, "\n")
	out := make([]string, 0, len(lines))
	inComment := false
	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if inComment {
			inComment = !strings.Contains(line, "*/")
			out = append(out, line)
			i++
			continue
		}
		if strings.HasPrefix(trimmed, "/*") {
			inComment = !strings.Contains(trimmed, "*/")
			out = append(out, line)
			i++
			continue
		}
		// Only a top-level rule head starts with a selector: an at-rule, a
		// declaration inside a block, a stray brace or a blank line passes.
		if trimmed == "" || strings.HasPrefix(trimmed, "@") ||
			strings.HasPrefix(trimmed, "}") || strings.HasPrefix(trimmed, "*") ||
			!ruleHeadChar(trimmed) {
			out = append(out, line)
			i++
			continue
		}
		start := i
		var sel []string
		for i < len(lines) && !strings.Contains(lines[i], "{") {
			sel = append(sel, strings.TrimSpace(lines[i]))
			i++
		}
		if i >= len(lines) {
			out = append(out, lines[start:]...)
			break
		}
		head, _, _ := strings.Cut(lines[i], "{")
		sel = append(sel, strings.TrimSpace(head))
		selector := strings.Join(sel, " ")
		depth, end := 0, i
		for ; end < len(lines); end++ {
			depth += countBraceDelta(lines[end])
			if depth <= 0 {
				break
			}
		}
		if depth != 0 || end >= len(lines) {
			out = append(out, lines[start:end]...)
			i = end + 1
			continue
		}
		live := keepLiveSelectors(selector, dead)
		switch {
		case live == "":
			// the whole rule was dead
		case live != strings.Join(strings.Fields(selector), " "):
			out = append(out, live+" {")
			out = append(out, lines[i+1:end+1]...)
		default:
			out = append(out, lines[start:end+1]...)
		}
		i = end + 1
	}
	return strings.Join(out, "\n")
}

// ruleHeadChar reports whether a line can start a selector (`.a`, `#id`,
// `[attr]`, `:root`, or an element name).
func ruleHeadChar(trimmed string) bool {
	if trimmed == "" {
		return false
	}
	c := trimmed[0]
	return c == '.' || c == '#' || c == '[' || c == ':' || (c >= 'a' && c <= 'z')
}

// keepLiveSelectors drops the selectors that name a dead class and keeps the
// live ones in their written order, returning "" when none survives.
func keepLiveSelectors(selector string, dead []string) string {
	var live []string
	for _, part := range strings.Split(selector, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if !namesDeadClass(p, dead) {
			live = append(live, p)
		}
	}
	return strings.Join(live, ", ")
}

// namesDeadClass reports whether a selector positively styles a dead class: a
// `.dead` inside `:not()` is a guard, not a use.
func namesDeadClass(selector string, dead []string) bool {
	for _, name := range dead {
		for _, loc := range regexp.MustCompile(`\.`+regexp.QuoteMeta(name)+`\b`).FindAllStringIndex(selector, -1) {
			if !insideNot(selector, loc[0]) {
				return true
			}
		}
	}
	return false
}

// insideNot reports whether the offset sits inside a `:not(...)` argument.
func insideNot(selector string, offset int) bool {
	open := strings.LastIndex(selector[:offset], ":not(")
	if open < 0 {
		return false
	}
	return strings.Index(selector[open:], ")") > offset-open
}

// pruneGateLists removes the lines the gates' own lists keep for a dropped
// slice: `cmd/check-flatdeps` names `features/todo/handlers` among the packages
// that must stay framework-free, and the package it names is gone.
func pruneGateLists(root string) error {
	gatePath := filepath.Join(root, "cmd", "check-flatdeps", "main.go")
	raw, err := os.ReadFile(gatePath)
	if err != nil {
		return nil
	}
	var out []string
	changed := false
	for _, line := range strings.Split(string(raw), "\n") {
		if m := gateListPackageRE.FindStringSubmatch(line); m != nil {
			if _, serr := os.Stat(filepath.Join(root, filepath.FromSlash(m[1]))); os.IsNotExist(serr) {
				changed = true
				continue
			}
		}
		out = append(out, line)
	}
	if !changed {
		return nil
	}
	return os.WriteFile(gatePath, []byte(strings.Join(out, "\n")), sourceFileMode) //nolint:gosec // tracked source file under the scaffold root
}

// gateListPackageRE matches a quoted module-relative feature module path in a
// Go list.
var gateListPackageRE = regexp.MustCompile(`"[^"]*?/((?:features|internal)/[a-z0-9_/-]+)"`)
