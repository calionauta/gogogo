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
	"errors"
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
	used := usedIdents(file)
	drop := unusedImportLines(file, used, fset)
	if len(drop) == 0 {
		return lines
	}
	dropEmptyImportBlocks(file, drop, fset)
	out := make([]string, 0, len(lines))
	for i, line := range lines {
		if !drop[i+1] {
			out = append(out, line)
		}
	}
	return out
}

// usedIdents collects every identifier the file names outside its own import
// declarations: the import names themselves are not uses.
func usedIdents(file *ast.File) map[string]bool {
	used := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.GenDecl:
			if node.Tok == token.IMPORT {
				return false
			}
		case *ast.Ident:
			used[node.Name] = true
		}
		return true
	})
	return used
}

// unusedImportLines maps the 1-based source lines of every import spec that no
// identifier in the file names.
func unusedImportLines(file *ast.File, used map[string]bool, fset *token.FileSet) map[int]bool {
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
	return drop
}

// dropEmptyImportBlocks adds a parenthesized block whose every spec went to the
// drop set, or the file keeps an empty `import ()`.
func dropEmptyImportBlocks(file *ast.File, drop map[int]bool, fset *token.FileSet) {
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
		if !all {
			continue
		}
		for l := fset.Position(gd.Pos()).Line; l <= fset.Position(gd.End()).Line; l++ {
			drop[l] = true
		}
	}
}

// importLocalNames lists the names an import spec can be referenced by: the
// explicit name when it has one, else the last path segment plus the shapes
// that segment usually stands in for — a `/v5` major suffix, a `.v3` gopkg.in
// suffix, and the last word of a hyphenated path.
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
		if errors.Is(err, fs.ErrNotExist) {
			return nil // a tree without a registry has nothing to stale
		}
		return err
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
	if err := os.WriteFile(regPath, append(raw, '\n'), sourceFileMode); err != nil {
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
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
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
	//nolint:gosec // tracked source file under the scaffold root
	return os.WriteFile(docPath, []byte(collapseBlanks(strings.Join(out, "\n"))), sourceFileMode)
}

// collapseBlanks shrinks the blank-line run a deletion leaves behind, so the
// result still reads like prose someone wrote.
func collapseBlanks(body string) string {
	for strings.Contains(body, "\n\n\n") {
		body = strings.ReplaceAll(body, "\n\n\n", "\n\n")
	}
	return body
}

// pruneDeadChromeSelectors removes the rules of the shared stylesheet whose
// `app-*`/`ui-*`/`is-*` selectors no longer appear anywhere a consumer can be —
// the same mention index `cmd/check-classes` reads (markup, docs, scripts), so
// the gate that runs after the scaffold agrees with the pass that shaped it.
func pruneDeadChromeSelectors(root string) error {
	cssPath := filepath.Join(root, filepath.FromSlash(chromeCSS))
	raw, err := os.ReadFile(cssPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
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
	//nolint:gosec // tracked source file under the scaffold root
	return os.WriteFile(cssPath, []byte(trimmed), sourceFileMode)
}

// isLocalKitClass reports whether the repo's own kit owns the class name.
func isLocalKitClass(name string) bool {
	return strings.HasPrefix(name, "app-") || strings.HasPrefix(name, "ui-") ||
		strings.HasPrefix(name, "is-")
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
		walkMentions(root, dir, mentioned, ".templ")
	}
	for _, dir := range []string{"web/resources/static", "docs"} {
		walkMentions(root, dir, mentioned, ".js", ".mjs", ".md")
	}
	return mentioned
}

// walkMentions adds the mentionRE hits of every file under dir with one of exts.
func walkMentions(root, dir string, mentioned map[string]bool, exts ...string) {
	base := filepath.Join(root, filepath.FromSlash(dir))
	_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			//nolint:nilerr // a tree without docs has nothing to mention
			return nil
		}
		if d.IsDir() || !slices.Contains(exts, filepath.Ext(p)) {
			return nil
		}
		raw, rerr := os.ReadFile(p) //nolint:gosec // walk of the scaffold root
		if rerr != nil {
			//nolint:nilerr // an unreadable file names no class
			return nil
		}
		for _, hit := range mentionRE.FindAllString(string(raw), -1) {
			mentioned[hit] = true
		}
		return nil
	})
}

// cssRule is one top-level rule of the stylesheet: its selector list and the
// lines it spans.
type cssRule struct {
	start, end int
	selector   string
}

// dropDeadRules removes the top-level rules whose every selector names a dead
// class, and trims a dead selector out of a list that still has a live one. A
// `:not(.dead)` guard is not a use: the gate reads it as a definition, so a
// rule mentioning a dead class goes whole. Comments are left alone — they are
// prose, not selectors.
func dropDeadRules(css string, dead []string) string {
	lines := strings.Split(css, "\n")
	rules := scanCSSRules(lines)
	out := make([]string, 0, len(lines))
	cursor := 0
	for _, r := range rules {
		out = append(out, lines[cursor:r.start]...)
		cursor = r.end
		live := keepLiveSelectors(r.selector, dead)
		switch {
		case live == "":
			// the whole rule was dead
		case live != normaliseSelector(r.selector):
			out = append(out, live+" {")
			out = append(out, lines[r.start+1:r.end]...)
		default:
			out = append(out, lines[r.start:r.end]...)
		}
	}
	out = append(out, lines[cursor:]...)
	return collapseBlanks(strings.Join(out, "\n"))
}

// normaliseSelector collapses a selector list's whitespace the way the rewrite
// does, so the comparison tells an edited list from an untouched one.
func normaliseSelector(selector string) string {
	return strings.Join(strings.Fields(selector), " ")
}

// scanCssRules finds every top-level rule of the stylesheet: a selector head
// outside comments and blocks, and the block it opens. At-rules, stray braces
// and prose are skipped.
func scanCSSRules(lines []string) []cssRule {
	var rules []cssRule
	inComment := false
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if inComment {
			inComment = !strings.Contains(lines[i], "*/")
			continue
		}
		if strings.HasPrefix(trimmed, "/*") {
			inComment = !strings.Contains(trimmed, "*/")
			continue
		}
		if !ruleHeadChar(trimmed) {
			continue
		}
		rule, next, ok := readCSSRule(lines, i)
		if !ok {
			continue
		}
		rules = append(rules, rule)
		i = next - 1
	}
	return rules
}

// readCssRule reads the rule that starts at lines[start], returning it and the
// index just past its closing line.
func readCSSRule(lines []string, start int) (cssRule, int, bool) {
	var sel []string
	i := start
	for i < len(lines) && !strings.Contains(lines[i], "{") {
		sel = append(sel, strings.TrimSpace(lines[i]))
		i++
	}
	if i >= len(lines) {
		return cssRule{}, start, false
	}
	head, _, _ := strings.Cut(lines[i], "{")
	sel = append(sel, strings.TrimSpace(head))
	depth := 0
	for end := i; end < len(lines); end++ {
		depth += countBraceDelta(lines[end])
		if depth <= 0 {
			if depth != 0 {
				return cssRule{}, start, false
			}
			return cssRule{start: start, end: end + 1, selector: strings.Join(sel, " ")}, end + 1, true
		}
	}
	return cssRule{}, start, false
}

// ruleHeadChar reports whether a line can start a selector (`.a`, `#id`,
// `[attr]`, `:root`, or an element name) and is not an at-rule or a brace.
func ruleHeadChar(trimmed string) bool {
	if trimmed == "" || strings.HasPrefix(trimmed, "@") || strings.HasPrefix(trimmed, "}") ||
		strings.HasPrefix(trimmed, "*") {
		return false
	}
	c := trimmed[0]
	return c == '.' || c == '#' || c == '[' || c == ':' || (c >= 'a' && c <= 'z')
}

// keepLiveSelectors drops the selectors that name a dead class and keeps the
// live ones in their written order, returning "" when none survives.
func keepLiveSelectors(selector string, dead []string) string {
	var live []string
	for part := range strings.SplitSeq(selector, ",") {
		p := strings.TrimSpace(part)
		if p != "" && !namesDeadClass(p, dead) {
			live = append(live, p)
		}
	}
	return strings.Join(live, ", ")
}

// namesDeadClass reports whether a selector names a dead class anywhere — a
// `:not(.dead)` guard included: the gate counts it as a definition, so keeping
// the rule keeps the dead-CSS finding.
func namesDeadClass(selector string, dead []string) bool {
	for _, name := range dead {
		if regexp.MustCompile(`\.` + regexp.QuoteMeta(name) + `\b`).MatchString(selector) {
			return true
		}
	}
	return false
}

// pruneGateLists removes the entries the gates' own lists keep for a dropped
// slice: `cmd/check-flatdeps` names `features/todo/handlers` among the packages
// that must stay framework-free, `todo` among the service-layer features and
// `features/credits/` among the sql.Open owners — and the paths are gone.
func pruneGateLists(root string) error {
	// Two gates carry a hand-kept list of paths: the flat-stack guard names the
	// packages the stack may import, and the secrets-env guard names the files
	// that must read a secret from the environment. A dropped slice leaves rows
	// naming packages and files that no longer exist, and both gates then fail
	// on the tree the drop just produced.
	for _, rel := range []string{
		"cmd/check-flatdeps/main.go",
		"cmd/check-secrets-env/main.go",
	} {
		if err := pruneGateList(root, filepath.FromSlash(rel)); err != nil {
			return err
		}
	}
	return nil
}

// pruneGateList rewrites one gate's path list in place.
func pruneGateList(root, rel string) error {
	gatePath := filepath.Join(root, rel)
	raw, err := os.ReadFile(gatePath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	var out []string
	changed := false
	// The service-layer list holds bare feature ids, not paths: the rule is
	// the same, the token shape is not.
	inFeatureIDs := false
	for line := range strings.SplitSeq(string(raw), "\n") {
		if strings.Contains(line, "serviceLayerFeatures") && strings.Contains(line, "[]string{") {
			inFeatureIDs = true
		}
		next, drop, lineChanged := pruneGateListLine(root, line, inFeatureIDs)
		if inFeatureIDs && strings.Contains(next, "}") {
			inFeatureIDs = false
		}
		if lineChanged {
			changed = true
		}
		if !drop {
			out = append(out, next)
		}
	}
	if !changed {
		return nil
	}
	return os.WriteFile(gatePath, []byte(strings.Join(out, "\n")), sourceFileMode)
}

// gatePathToken matches one quoted token of a Go list.
var gatePathToken = regexp.MustCompile(`"[^"]*"`)

// gateRelPath pulls a repo-relative path out of a token: either a plain path
// (`internal/server/boot_helpers.go`) or the tail of a module import path
// (`github.com/x/y/features/todo/handlers`). Only known top-level dirs match, so
// a MIME type or a regex in the same file is never read as a path.
var gateRelPath = regexp.MustCompile(
	`^(?:[a-z0-9./-]+/)?((?:cmd|config|docs|features|internal|scripts|web)/[a-z0-9_/.-]+)$`)

// featureIDToken matches a bare recipe id, the shape the service-layer list
// holds.
var featureIDToken = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// pruneGateListLine drops every quoted path token of one line whose directory
// is gone, plus the comma that joined it. A line left empty goes whole.
func pruneGateListLine(root, line string, featureIDs bool) (string, bool, bool) {
	locs := gatePathToken.FindAllStringIndex(line, -1)
	if len(locs) == 0 {
		return line, false, false
	}
	out := line
	changed := false
	for _, loc := range slices.Backward(locs) {
		tok := out[loc[0]+1 : loc[1]-1]
		rel := ""
		if m := gateRelPath.FindStringSubmatch(tok); m != nil && !featureIDs {
			rel = m[1]
		} else if featureIDs && featureIDToken.MatchString(tok) {
			rel = "features/" + tok
		} else {
			continue
		}
		//nolint:gosec // path token from the gate's own list, relative to the scaffold root
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			continue
		}
		out = removeToken(out, loc[0], loc[1])
		changed = true
	}
	if !changed {
		return line, false, false
	}
	if strings.TrimSpace(out) == "" {
		return "", true, true
	}
	return out, false, true
}

// removeToken deletes out[start:end] and one adjacent comma so the list stays
// well formed.
func removeToken(out string, start, end int) string {
	for end < len(out) && out[end] == ' ' {
		end++
	}
	if end < len(out) && out[end] == ',' {
		end++
		for end < len(out) && out[end] == ' ' {
			end++
		}
		return out[:start] + out[end:]
	}
	for start > 0 && out[start-1] == ' ' {
		start--
	}
	if start > 0 && out[start-1] == ',' {
		start--
	}
	return out[:start] + out[end:]
}
