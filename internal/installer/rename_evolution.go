package installer

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// protectEvolutionRefs pins the evolution tool's names and upstream distribution
// URLs before the module/owner/bare-name passes run. Without this, a generated
// product's Makefile and docs call `go run ./cmd/<product> recipe check` — the
// consumer CLI, which has no recipe verb — and the upstream install URL points
// at a repository that does not exist.
func protectEvolutionRefs(text, path string, placeholders map[string]string) string {
	seq := 0
	add := func(val string) {
		if !strings.Contains(text, val) {
			return
		}
		seq++
		token := fmt.Sprintf("\x00EVOLP%d\x00", seq)
		placeholders[token] = val
		text = strings.ReplaceAll(text, val, token)
	}
	base := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(path))
	docLike := ext == ".md" || ext == ".txt" || base == "Makefile" || base == "LICENSE"
	if docLike {
		// Upstream distribution references live in docs: a product tree still
		// points at the gogogo release, not at itself. Longest references first
		// so a shorter token never splits a longer URL.
		for _, ref := range []string{
			"github.com/calionauta/gogogo/cmd/gogogo-mcp",
			"github.com/calionauta/gogogo/cmd/gogogo",
			"raw.githubusercontent.com/calionauta/gogogo",
			"https://github.com/calionauta/gogogo",
			"http://github.com/calionauta/gogogo",
			"calionauta.github.io/gogogo",
			// Only the template-repo reference in `--template <owner>/<repo>`;
			// a bare owner/repo is left alone so module-path examples in docs
			// follow the product module the tree actually carries.
			"template calionauta/gogogo",
		} {
			add(ref)
		}
	}
	// Paths and binary names exist in Go sources too (check-product-boundary,
	// command flags): pin them on every file, longest first.
	add("cmd/gogogo-mcp")
	add("cmd/gogogo")
	add("gogogo-mcp")
	if strings.Contains("/"+strings.TrimPrefix(filepath.ToSlash(path), "/"), "/cmd/check-") {
		// Repository gates inspect the evolution surface by its own name: the
		// docs reference names `gogogo <verb>`, the product ships that binary
		// beside the product CLI. A standalone token stays; module paths
		// (github.com/.../gogogo/...) are rewritten by the module pass instead.
		text = protectStandaloneGogogo(text, placeholders)
	}
	if !strings.HasSuffix(path, ".go") && ext != ".sum" && ext != ".mod" {
		text = protectCommandGogogo(text, placeholders)
	}
	return text
}

// evolutionCommandRE matches the tool name used as a command (`gogogo doctor`,
// `gogogo --name ...`, `gogogo locales --set`). Those are the evolution CLI's
// invocations and must survive the product rename; prose about the product is
// still renamed.
var evolutionCommandRE = regexp.MustCompile(
	`\b(gogogo)(\s+(?:help|recipe|locales|doctor|generate|shape|new|export|migrate|advise|profile|verify)\b|\s+--?[a-z])`)

// protectStandaloneGogogo pins the evolution CLI's own name inside a gate's
// source (cmd/check-*): not part of a module path, file path, cookie or
// identifier — only the standalone token the gate matches against docs.
func protectStandaloneGogogo(text string, placeholders map[string]string) string {
	const word = "gogogo"
	var b strings.Builder
	last, seq := 0, 0
	for i := 0; i < len(text); {
		j := strings.Index(text[i:], word)
		if j < 0 {
			break
		}
		pos := i + j
		prev, next := byte(0), byte(0)
		if pos > 0 {
			prev = text[pos-1]
		}
		if pos+len(word) < len(text) {
			next = text[pos+len(word)]
		}
		if isNameNeighbor(prev) || isNameNeighbor(next) {
			i = pos + len(word)
			continue
		}
		seq++
		token := fmt.Sprintf("\x00EVOLG%d\x00", seq)
		placeholders[token] = word
		b.WriteString(text[last:pos])
		b.WriteString(token)
		last = pos + len(word)
		i = last
	}
	b.WriteString(text[last:])
	return b.String()
}
