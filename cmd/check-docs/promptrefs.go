package main

// Prompt text is model-facing instruction: a CLI verb, flag or MCP tool name
// invented there sends the agent to a surface that does not exist, and the
// model reading the prompt cannot tell. checkCommands/checkCLIVerbs/
// checkCLIFlags guard docs/; prompts had no such gate.
//
// The catalogs are the source: the installer dispatch switch and flag
// registrations for the CLI, cmd/gogogo-mcp/catalog.go for the MCP tools.
// Prose mentions of the product ("gogogo ships no marketing page") are not
// commands; only code spans and indented/fenced code lines are command claims.
// MCP tool names are snake_case words, so the gate reads them from prose too
// and skips the vocabularies that legitimately share that shape: prompt
// placeholders, genui component names and panel display names.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// promptsFilesDir is the prompt library's path inside a tree.
const promptsFilesDir = "internal/prompts/files"

// genuiCatalogFile names the component catalog whose snake_case literals are
// UI vocabulary, not MCP tools.
const genuiCatalogFile = "features/genui/components/catalog.go"

// genuiComponents is that vocabulary when the catalog package is gone: a tree
// scaffolded without the genui slice drops features/genui, but the prompt
// library is never trimmed and still advertises these components. Sorted;
// checkPromptSurfaceRefs fails on drift while the catalog exists.
var genuiComponents = []string{
	"action_buttons", "bar_chart", "data_table", "html_block", "plan_cards", "text_note",
}

var (
	// dispatchCaseRE captures a case clause's labels, quoted literals and
	// constants alike; the identifiers resolve through the installer's consts.
	dispatchCaseRE   = regexp.MustCompile(`(?m)^\s*case\s+([^:\n]+):`)
	quotedLabelRE    = regexp.MustCompile(`"([^"]+)"`)
	installerConstRE = regexp.MustCompile(
		`(?m)(?:^\s*|\bconst\s+)([A-Za-z_][A-Za-z0-9_]*)\s*=\s*"([a-z][a-z0-9-]*)"`)
	cliFlagRE   = regexp.MustCompile(`--([a-z][a-z0-9-]*)`)
	promptVarRE = regexp.MustCompile(`\{\{[^}]*\}\}`)
	snakeWordRE = regexp.MustCompile(`\b[a-z][a-z0-9]*(?:_[a-z0-9]+)+\b`)
	// slashShorthandRE reads the `recipe_install/update/uninstall` shorthand.
	slashShorthandRE = regexp.MustCompile(`^(?:/[a-z][a-z0-9]*)+`)
	// snakeLiteralRE picks genui component names out of their catalog.
	snakeLiteralRE = regexp.MustCompile(`"([a-z][a-z0-9]*(?:_[a-z0-9]+)+)"`)
)

// cliBuiltinFlags are accepted by the CLI without a FlagSet registration.
var cliBuiltinFlags = map[string]bool{"version": true, "help": true}

// cliCommandPrefixes are the binary spellings a prompt example may use.
var cliCommandPrefixes = []string{
	"go run github.com/calionauta/gogogo/cmd/gogogo@latest ",
	"go run github.com/calionauta/gogogo/cmd/gogogo ",
	"go run ./cmd/gogogo ",
	"./cmd/gogogo ",
	"gogogo ",
}

type promptSurfaceCatalog struct {
	verbs       map[string]bool
	recipeVerbs map[string]bool
	flags       map[string]bool
	mcpTools    map[string]bool
	notMCP      map[string]bool
	hasMCP      bool
}

// checkPromptSurfaceRefs validates CLI verbs/flags and MCP tool names named
// inside internal/prompts/files/** against the real catalogs.
func checkPromptSurfaceRefs(root string) []string {
	cat, err := loadPromptSurfaceCatalog(root)
	if err != nil {
		return []string{err.Error()}
	}
	dir := filepath.Join(root, filepath.FromSlash(promptsFilesDir))
	if _, statErr := os.Stat(dir); errors.Is(statErr, fs.ErrNotExist) {
		return nil
	}
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		return []string{err.Error()}
	}
	defer func() { _ = rootFS.Close() }()
	var out []string
	walkErr := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".prompt") {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		raw, rerr := rootFS.ReadFile(rel)
		if rerr != nil {
			return rerr
		}
		body, offset := promptBody(string(raw))
		out = append(out, checkPromptFile(filepath.ToSlash(rel), body, offset, cat)...)
		return nil
	})
	if walkErr != nil {
		return append(out, fmt.Sprintf("%s: %v", promptsFilesDir, walkErr))
	}
	return out
}

// loadPromptSurfaceCatalog reads the CLI and MCP catalogs from the tree.
func loadPromptSurfaceCatalog(root string) (promptSurfaceCatalog, error) {
	cat := promptSurfaceCatalog{
		verbs:       map[string]bool{},
		recipeVerbs: map[string]bool{},
		flags:       map[string]bool{},
		mcpTools:    map[string]bool{},
		notMCP:      map[string]bool{},
	}
	consts, err := installerConsts(root)
	if err != nil {
		return cat, err
	}
	if err := fillSurfaceCLI(root, consts, &cat); err != nil {
		return cat, err
	}
	if err := fillSurfaceMCP(root, &cat); err != nil {
		return cat, err
	}
	return cat, nil
}

// fillSurfaceCLI records the installer's dispatch verbs and registered flags.
func fillSurfaceCLI(root string, consts map[string]string, cat *promptSurfaceCatalog) error {
	verbs, err := dispatchVerbs(root, "internal/installer/run.go", consts)
	if err != nil {
		return err
	}
	for _, v := range verbs {
		cat.verbs[v] = true
	}
	recipeVerbs, err := dispatchVerbs(root, "internal/installer/recipe_cli.go", consts)
	if err != nil {
		return err
	}
	for _, v := range recipeVerbs {
		cat.recipeVerbs[v] = true
	}
	flags, err := installerFlags(root)
	if err != nil {
		return err
	}
	for _, f := range flags {
		cat.flags[f] = true
	}
	return nil
}

// fillSurfaceMCP records the MCP tools and the snake_case vocabularies that
// are not MCP tools.
func fillSurfaceMCP(root string, cat *promptSurfaceCatalog) error {
	tools, err := mcpTools(root)
	if err != nil {
		return err
	}
	if len(tools) > 0 {
		cat.hasMCP = true
		for _, t := range tools {
			cat.mcpTools[t.name] = true
		}
	}
	// Panel prompt names and genui component names are snake_case UI
	// vocabulary, not MCP tools; a prompt naming them must pass.
	panels, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(promptsFilesDir), "panels", "*.prompt"))
	if err != nil {
		return fmt.Errorf("list panel prompts: %w", err)
	}
	for _, p := range panels {
		name := strings.TrimSuffix(filepath.Base(p), ".prompt")
		cat.notMCP[strings.ReplaceAll(name, "-", "_")] = true
	}
	for _, name := range genuiComponents {
		cat.notMCP[name] = true
	}
	raw, gerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(genuiCatalogFile)))
	if errors.Is(gerr, fs.ErrNotExist) {
		return nil
	}
	if gerr != nil {
		return fmt.Errorf("read %s: %w", genuiCatalogFile, gerr)
	}
	var found []string
	for _, m := range snakeLiteralRE.FindAllStringSubmatch(string(raw), -1) {
		found = append(found, m[1])
	}
	slices.Sort(found)
	found = slices.Compact(found)
	if !slices.Equal(found, genuiComponents) {
		return fmt.Errorf(
			"%s: genui component names %v do not match this gate's fallback %v",
			genuiCatalogFile, found, genuiComponents)
	}
	return nil
}

// installerConsts collects string constants under internal/installer so a
// dispatch label written as an identifier (`case testVerb:`) resolves.
func installerConsts(root string) (map[string]string, error) {
	paths, err := filepath.Glob(filepath.Join(root, "internal", "installer", "*.go"))
	if err != nil {
		return nil, fmt.Errorf("list installer sources: %w", err)
	}
	consts := map[string]string{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil, fmt.Errorf("read %s: %w", path, rerr)
		}
		for _, m := range installerConstRE.FindAllStringSubmatch(string(raw), -1) {
			consts[m[1]] = m[2]
		}
	}
	return consts, nil
}

// dispatchVerbs reads every label of the args[0] dispatch switch in rel,
// including aliases (`case "describe", "show":`) and resolved constants.
func dispatchVerbs(root, rel string, consts map[string]string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	block := dispatchSwitchBlock(string(raw))
	if block == "" {
		return nil, fmt.Errorf("%s: no args[0] dispatch switch — the parser broke", rel)
	}
	var out []string
	for _, m := range dispatchCaseRE.FindAllStringSubmatch(block, -1) {
		for part := range strings.SplitSeq(m[1], ",") {
			part = strings.TrimSpace(part)
			label := ""
			if q := quotedLabelRE.FindStringSubmatch(part); q != nil {
				label = q[1]
			} else if v, ok := consts[part]; ok {
				label = v
			}
			if label != "" && !slices.Contains(out, label) {
				out = append(out, label)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no dispatch verbs found — the parser broke", rel)
	}
	return out, nil
}

// dispatchSwitchBlock returns the body of the `switch args[0] {` block only:
// the same file carries other switches whose cases are not verbs.
func dispatchSwitchBlock(raw string) string {
	lines := strings.Split(raw, "\n")
	start := -1
	for i, line := range lines {
		if strings.Contains(line, "switch args[0] {") {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	indent := lines[start][:len(lines[start])-len(strings.TrimLeft(lines[start], " \t"))]
	var b strings.Builder
	for _, line := range lines[start+1:] {
		if line == indent+"}" {
			break
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// promptBody drops the YAML frontmatter; only the body reaches the model.
// The offset is the number of dropped lines, so reports cite the file line.
func promptBody(raw string) (string, int) {
	if !strings.HasPrefix(raw, "---\n") {
		return raw, 0
	}
	if i := strings.Index(raw[4:], "\n---\n"); i >= 0 {
		end := 4 + i + 5
		return raw[end:], strings.Count(raw[:end], "\n")
	}
	return raw, 0
}

// checkPromptFile scans one prompt body; offset is the file line the body starts on.
func checkPromptFile(rel, body string, offset int, cat promptSurfaceCatalog) []string {
	var out []string
	body = promptVarRE.ReplaceAllString(body, "")
	// Prefix-level MCP scan (prose and code spans alike) on the stripped body.
	out = append(out, checkPromptMCP(rel, body, offset, cat)...)
	inFence := false
	for i, line := range strings.Split(body, "\n") {
		lineNo := offset + i + 1
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		var commands []string
		for _, tick := range tickRE.FindAllStringSubmatch(line, -1) {
			if cmd := cliCommandBody(tick[1]); cmd != "" {
				commands = append(commands, cmd)
			}
		}
		// Indented (markdown code block) or fenced lines are commands even
		// without backticks; prose lines at column 0 are not.
		if inFence || (len(line) > 0 && (line[0] == ' ' || line[0] == '\t')) {
			if cmd := cliCommandBody(line); cmd != "" {
				commands = append(commands, cmd)
			}
		}
		for _, cmd := range commands {
			out = append(out, checkPromptCommand(rel, lineNo, cmd, cat)...)
		}
	}
	return out
}

// cliCommandBody strips the binary from a command, "" when s is not one.
func cliCommandBody(s string) string {
	s = strings.TrimSpace(s)
	for _, p := range cliCommandPrefixes {
		if strings.HasPrefix(s, p) {
			return strings.TrimSpace(s[len(p):])
		}
	}
	return ""
}

// stripCommandComment removes a trailing `# comment` from an example.
func stripCommandComment(s string) string {
	if i := strings.Index(s, "#"); i > 0 && (s[i-1] == ' ' || s[i-1] == '\t') {
		return strings.TrimSpace(s[:i])
	}
	return s
}

func checkPromptCommand(rel string, lineNo int, cmd string, cat promptSurfaceCatalog) []string {
	cmd = stripCommandComment(cmd)
	fields := strings.Fields(cmd)
	var out []string
	if len(fields) > 0 && !strings.HasPrefix(fields[0], "-") {
		out = append(out, checkPromptVerb(rel, lineNo, fields, cat)...)
	}
	for _, m := range cliFlagRE.FindAllStringSubmatch(cmd, -1) {
		if !cat.flags[m[1]] && !cliBuiltinFlags[m[1]] {
			out = append(out, fmt.Sprintf(
				"%s:%d: `--%s` is not a CLI flag the installer registers", rel, lineNo, m[1]))
		}
	}
	return out
}

// checkPromptVerb validates the verb (and a recipe sub-verb) of one example.
func checkPromptVerb(rel string, lineNo int, fields []string, cat promptSurfaceCatalog) []string {
	verb := fields[0]
	if !cat.verbs[verb] {
		return []string{fmt.Sprintf(
			"%s:%d: `gogogo %s` is not an installer CLI verb", rel, lineNo, verb)}
	}
	if verb != "recipe" || len(fields) < 2 || strings.HasPrefix(fields[1], "-") {
		return nil
	}
	if cat.recipeVerbs[fields[1]] {
		return nil
	}
	return []string{fmt.Sprintf(
		"%s:%d: `gogogo recipe %s` is not a recipe CLI verb", rel, lineNo, fields[1])}
}

func checkPromptMCP(rel, body string, offset int, cat promptSurfaceCatalog) []string {
	if !cat.hasMCP {
		// A product tree serves its own surface (internal/productapi), not
		// this catalog: nothing to validate against.
		return nil
	}
	var out []string
	for i, line := range strings.Split(body, "\n") {
		lineNo := offset + i + 1
		for _, loc := range snakeWordRE.FindAllStringIndex(line, -1) {
			token := line[loc[0]:loc[1]]
			// Paths and file names (`internal/toolchain_pin_test.go`) are not
			// tool references.
			if isPathFragment(line, loc[0], loc[1]) {
				continue
			}
			if cat.notMCP[token] {
				continue
			}
			if cat.mcpTools[token] {
				// `recipe_install/update/uninstall` shorthand: each suffix
				// belongs to the same tool family.
				prefix := token[:strings.LastIndex(token, "_")+1]
				if chain := slashShorthandRE.FindString(line[loc[1]:]); chain != "" {
					for part := range strings.SplitSeq(strings.TrimPrefix(chain, "/"), "/") {
						if !cat.mcpTools[prefix+part] {
							out = append(out, fmt.Sprintf(
								"%s:%d: `%s` is not an MCP tool in %s", rel, lineNo, prefix+part, mcpToolsFile))
						}
					}
				}
				continue
			}
			out = append(out, fmt.Sprintf(
				"%s:%d: `%s` is not an MCP tool in %s", rel, lineNo, token, mcpToolsFile))
		}
	}
	return out
}

func isPathFragment(line string, start, end int) bool {
	if start > 0 {
		switch line[start-1] {
		case '/', '.', '-':
			return true
		}
	}
	// `foo_bar.go`: a file name, not a tool reference.
	return end+1 < len(line) && line[end] == '.' && isAlphaNum(line[end+1])
}

func isAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}
