// Installer: the Go-import cleanup a dropped slice leaves behind.
// Each helper answers one question about a file whose lines were just dropped:
// which import spec no identifier names, and which empty block leaves with it.
package installer

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
)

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

// pruneUnusedLifecycleCtx drops the boot-scope declaration a full trim
// orphaned. cmd/web/main.go declares lifecycleCtx for the dagnats, jetstream
// and presence-federation calls; a tree where every one of them was dropped
// fails on `declared and not used: lifecycleCtx`. The declaration, its defer
// and its doc comment go together — leaving the comment would be prose about
// code that no longer exists.
func pruneUnusedLifecycleCtx(lines []string) []string {
	mentions := 0
	decl := -1
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "//") || !strings.Contains(line, "lifecycleCtx") {
			continue
		}
		mentions++
		decl = i
	}
	if mentions != 1 || !strings.Contains(lines[decl], "lifecycleCtx, stopLifecycle :=") {
		return lines
	}
	end := decl
	if end+1 < len(lines) && strings.Contains(lines[end+1], "defer stopLifecycle()") {
		end++
	}
	start := decl
	for start > 0 && strings.HasPrefix(strings.TrimSpace(lines[start-1]), "//") {
		start--
	}
	return slices.Concat(lines[:start], lines[end+1:])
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
