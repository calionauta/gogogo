// Docs claim guard: no drifting counts, dead paths, or invented commands.
//
// Prose is the one place the repo's generated docs do not reach. Three drifts
// shipped and were only caught by hand: "24 capabilities" (the registry had
// 35), "all nine slices" (there were ten), and `gogogo trim <unit>` (a
// subcommand that never existed). None of them breaks a build, so only a
// mechanical scan keeps them out.
//
// The rules, each cheap and deterministic:
//
//  1. No hand-written counts of capabilities/slices/units/linters — the
//     generated docs/unit-contracts.md#registry-at-a-glance is the only place
//     unit counts live (and its freshness test pins them); the linter set is
//     .golangci.yml, which a number in prose only drifts from.
//  2. Every concrete repo path in backticks must exist (a moved package
//     otherwise keeps being recommended for months).
//  3. Every `gogogo <subcommand>` in backticks must be a real subcommand.
//  4. Every docs/*.md must be published by the site MANIFEST — or listed in
//     unpublishedDirs as deliberately repo-facing — because a page that is
//     neither reaches no reader.
//  5. The README page index is generated from that MANIFEST, never hand-kept:
//     `-write` regenerates it, and any other edit to the block fails here.
//  6. Every Client weight row adds up: the scripts it names are summed from
//     disk, because hand-measured numbers drifted while nothing checked them.
//  7. Every CLI verb/flag and MCP tool name in internal/prompts/files/** must
//     exist in the installer dispatch/flag registrations or the MCP catalog:
//     a prompt is model-facing instruction, so an invented surface sends the
//     agent to a command that fails.
//
// Decision records (docs/architecture-decision.md) are exempt from rule 2:
// they exist to record what was removed, so naming dead paths is their job.
// Migration notes (docs/migrations/) are exempt for the same reason and are
// repository-facing by design: they describe trees that no longer exist.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/calionauta/gogogo/internal/capabilities"
)

// rootDocs are the prose entrypoints outside docs/.
var rootDocs = []string{
	"README.md", "AGENTS.md", "ARCHITECTURE.md", "CONTRIBUTING.md", "llms.txt",
	".github/PULL_REQUEST_TEMPLATE.md",
}

// generatedDocs carry computed counts; their freshness tests pin them.
var generatedDocs = []string{"docs/api-routes.md", "docs/unit-contracts.md"}

// historyDocs may name removed paths and commands on purpose.
var historyDocs = []string{"docs/architecture-decision.md"}

// unpublishedDirs hold pages that are deliberately repo-facing: migration notes
// describe trees that no longer exist, so they name dead paths and are linked
// from upgrading/cli rather than published on the docs site. The list is closed
// on purpose — a new directory is either published or declared here with its
// reason, never silently absent from both.
//
// docs/domain/ is the same kind of page for a different reason: one card per
// feature slice, read while editing that slice and gated by check-domains. The
// contract that explains them (docs/domain-cards.md) is published; the cards
// themselves are working notes, not chapters of the manual.
var unpublishedDirs = []string{"docs/migrations/", "docs/domain/"}

// unpublishedDir reports a page that is exempt from the publication rule.
func unpublishedDir(rel string) bool {
	for _, dir := range unpublishedDirs {
		if strings.HasPrefix(rel, dir) {
			return true
		}
	}
	return false
}

// externalDocs describe another project's tree (DagNats internals), so their
// `internal/...` paths are not claims about this repo.
var externalDocs = []string{"docs/dagnats.md"}

// skipPathFiles exempts decision records and migration notes from the existence
// rule: naming removed paths is exactly their job.
func skipPathFiles(rel string) bool {
	return slices.Contains(historyDocs, rel) || unpublishedDir(rel)
}

// countRE matches a number immediately followed by a PLURAL drifting noun.
// Singular phrases ("restores one unit") are ordinary English; the drift that
// shipped was "24 capabilities", "nine slices" and "33 linters" (the config
// enables 37).
var countRE = regexp.MustCompile(
	`(?i)\b(\d+|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|dozen)\s+(capabilities|slices|units|linters)\b`)

// countHint names the source to use instead of a hand count: unit counts have
// a generated table, and the linter set is the config file.
func countHint(match string) string {
	if strings.Contains(match, "linters") {
		return "name `.golangci.yml` instead"
	}
	return "link docs/unit-contracts.md#registry-at-a-glance instead"
}

// tickRE extracts inline code spans.
var tickRE = regexp.MustCompile("`([^`\n]+)`")

// repoRoots are the top-level directories a concrete path can start with.
// `catalog` and `skills` are here because a name under them is an address
// (`catalog/todo/v1.0.0.yaml`), not a phrase — the difference between a dead
// reference and prose is whether the root is an address space.
var repoRoots = []string{
	"features", "internal", "cmd", "web", "config", "scripts", "bin", "deploy",
	"site", "docs", "catalog", "skills",
}

// pathSegmentRE is one directory segment (a dot means package.Symbol
// notation, e.g. internal/datastar.RenderAndPatch, not a path).
var pathSegmentRE = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// trackedFileExts is the extension set a path may end with to count as a claim
// about a file this repo tracks (a hypothetical app.min.css.map is not one).
const trackedFileExts = `go|md|sh|sql|templ|js|css|json|ya?ml|toml`

// fileSegmentRE is a last segment that may be a file, but only of a type this
// repo actually tracks.
var fileSegmentRE = regexp.MustCompile(`^[A-Za-z0-9_-]+\.(?:` + trackedFileExts + `)$`)

// generatedPath reports paths that exist only after a build (site output is
// gitignored), so a clean checkout does not have them and docs may still
// name them.
func generatedPath(path string) bool {
	if path == "site/docs" || strings.HasPrefix(path, "site/docs/") {
		return true
	}
	switch path {
	case "site/llms.txt", "site/llms-full.txt", "site/sitemap.xml":
		return true
	}
	return false
}

// exampleSegments mark illustrative paths (`internal/foo/`) that need not exist.
var exampleSegments = map[string]bool{
	"foo": true, "bar": true, "baz": true, "x": true, "y": true,
	"name": true, "example": true, "yourpkg": true, "mypkg": true,
}

// commandRE matches an invocation of the installer CLI inside backticks,
// including the `go run ./cmd/gogogo …` form (the path puts a slash before the
// binary name).
var commandRE = regexp.MustCompile(`(?:^|[\s/])gogogo\s+([a-z][a-z-]*)`)

// flagRE names a long flag cited inside a command span.
var flagRE = regexp.MustCompile(`--([a-z][a-z0-9-]*)`)

func main() {
	flag.Parse()
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "check-docs:", err)
		os.Exit(1)
	}
}

// writeIndex regenerates what the guard treats as generated: the README page
// index (from the site MANIFEST), the measured numbers (from the files) and
// the MCP tool tables (from the catalog the server serves).
var writeIndex = flag.Bool("write", false,
	"regenerate the README + llms.txt page indexes, the Client weight numbers and the MCP tool tables")

// writeGenerated runs every writer the guard mirrors. Adding a generated
// artifact means adding one line here, not another if-block in run().
func writeGenerated(root string) error {
	for _, w := range []func(string) error{
		writeReadmeIndex, writeClientWeight, writeMCPTools, writePageIndex,
	} {
		if err := w(root); err != nil {
			return err
		}
	}
	return nil
}

func run() error {
	root, err := moduleRoot()
	if err != nil {
		return err
	}
	if *writeIndex {
		// One call instead of a nesting level per artifact: the flag has one
		// meaning ("regenerate everything generated"), so the writers are a
		// list, not a growing if-block.
		if werr := writeGenerated(root); werr != nil {
			return werr
		}
		fmt.Fprintln(os.Stdout, "check-docs: page indexes, measured numbers and the MCP tool tables regenerated")
	}
	files, err := docFiles(root)
	if err != nil {
		return err
	}
	subs, err := knownSubcommands(root)
	if err != nil {
		return err
	}
	recipeVerbsList, err := recipeVerbs(root)
	if err != nil {
		return err
	}
	problems := checkCounts(root, files)
	problems = append(problems, checkLineCounts(root, files)...)
	problems = append(problems, checkTierLists(root)...)
	problems = append(problems, checkRetiredTerms(root, files)...)
	trimmed := capabilities.TrimmedPathSet(root)
	problems = append(problems, checkPaths(root, files, trimmed)...)
	problems = append(problems, checkBarePaths(root, files, trimmed)...)
	problems = append(problems, checkCommands(root, files, subs)...)
	problems = append(problems, checkCLIVerbs(root, subs, recipeVerbsList)...)
	problems = append(problems, checkCLIFlags(root)...)
	problems = append(problems, checkMCPTools(root)...)
	problems = append(problems, checkPromptSurfaceRefs(root)...)
	problems = append(problems, checkManifest(root)...)
	problems = append(problems, checkReadmeIndex(root)...)
	problems = append(problems, checkClientWeight(root)...)
	if len(problems) > 0 {
		return fmt.Errorf("docs claims drifted (%d):\n  %s", len(problems), strings.Join(problems, "\n  "))
	}
	fmt.Fprintln(os.Stdout, "check-docs: counts are generated, paths and commands exist, client weight matches the files")
	return nil
}

// docFiles lists the prose files the guard owns, repo-relative.

// fileLines reads rel under root and returns its lines.
func fileLines(root, rel string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	return strings.Split(string(raw), "\n"), nil
}

// checkCounts rejects hand-written counts in prose. Generated docs are
// excluded: their numbers are computed and pinned by a freshness test.
func checkCounts(root string, files []string) []string {
	var out []string
	for _, rel := range files {
		if slices.Contains(generatedDocs, rel) {
			continue
		}
		lines, err := fileLines(root, rel)
		if err != nil {
			out = append(out, rel+": "+err.Error())
			continue
		}
		for i, line := range lines {
			if m := countRE.FindString(line); m != "" {
				out = append(out, fmt.Sprintf(
					"%s:%d: hand-written count %q — %s",
					rel, i+1, m, countHint(m)))
			}
		}
	}
	return out
}

// checkPaths rejects concrete repo paths that do not exist. Paths a scaffold
// removed on purpose are exempt: a generated project's docs still describe
// the template's units, and AGENTS.md records what was trimmed.
func checkPaths(root string, files []string, trimmed map[string]bool) []string {
	var out []string
	for _, rel := range files {
		if skipPathFiles(rel) || slices.Contains(externalDocs, rel) {
			continue
		}
		lines, err := fileLines(root, rel)
		if err != nil {
			continue
		}
		for i, line := range lines {
			for _, tick := range tickRE.FindAllStringSubmatch(line, -1) {
				if bad := deadPath(root, tick[1], trimmed); bad != "" {
					out = append(out, fmt.Sprintf("%s:%d: dead path `%s`", rel, i+1, bad))
				}
			}
		}
	}
	return out
}

// deadPath returns the path when it is a concrete repo path that does not
// exist; empty when the token is not a path or is an illustrative example.
func deadPath(root, token string, trimmed map[string]bool) string {
	token = strings.TrimSpace(token)
	if strings.ContainsAny(token, "<>{}$*") || strings.Contains(token, "..") {
		return ""
	}
	path := strings.TrimSuffix(token, "/")
	segments := strings.Split(path, "/")
	if len(segments) < 2 || !slices.Contains(repoRoots, segments[0]) {
		return ""
	}
	if exampleSegments[segments[1]] || exampleSegments[segments[len(segments)-1]] {
		return ""
	}
	for i, seg := range segments[1:] {
		last := i == len(segments)-2
		if last && fileSegmentRE.MatchString(seg) {
			continue
		}
		if !pathSegmentRE.MatchString(seg) {
			return ""
		}
	}
	if trimmedPath(trimmed, path) || generatedPath(path) {
		return ""
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
		return token
	}
	return ""
}

// trimmedPath reports whether path (or a parent of it) was deliberately
// removed by the scaffold. Same provenance the registry conformance tests
// read, so docs and registry agree about a trimmed tree.
func trimmedPath(trimmed map[string]bool, path string) bool {
	for t := range trimmed {
		if path == t || strings.HasPrefix(path, t+"/") || strings.HasPrefix(t, path+"/") {
			return true
		}
	}
	return false
}

// checkCommands rejects `gogogo <word>` invocations naming a subcommand the
// CLI does not dispatch.
func checkCommands(root string, files, known []string) []string {
	flags, ferr := installerFlags(root)
	if ferr != nil {
		return []string{ferr.Error()}
	}
	var out []string
	for _, rel := range files {
		if slices.Contains(historyDocs, rel) || rel == glossaryPage {
			continue
		}
		lines, err := fileLines(root, rel)
		if err != nil {
			continue
		}
		for i, line := range lines {
			for _, tick := range tickRE.FindAllStringSubmatch(line, -1) {
				span := tick[1]
				if !strings.Contains(span, "gogogo") {
					continue
				}
				if isGogogoCommand(span) {
					for _, fm := range flagRE.FindAllStringSubmatch(span, -1) {
						if !slices.Contains(flags, fm[1]) && fm[1] != "help" {
							out = append(out, fmt.Sprintf(
								"%s:%d: `--%s` is not a CLI flag (known: --%s)",
								rel, i+1, fm[1], strings.Join(flags, ", --")))
						}
					}
				}
				m := commandRE.FindStringSubmatch(span)
				if m == nil {
					continue
				}
				if !slices.Contains(known, m[1]) {
					out = append(out, fmt.Sprintf(
						"%s:%d: `gogogo %s` is not a subcommand (known: %s)",
						rel, i+1, m[1], strings.Join(known, ", ")))
				}
			}
		}
	}
	return out
}

// isGogogoCommand says the inline span asks the reader to run the CLI, not
// merely mention a word or path containing gogogo.
func isGogogoCommand(span string) bool {
	s := strings.TrimSpace(span)
	for _, prefix := range []string{
		"gogogo ", "go run ./cmd/gogogo ", "./cmd/gogogo ",
		"go run github.com/calionauta/gogogo/cmd/gogogo ",
	} {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

// knownSubcommands reads the dispatch list from the installer entrypoint.
func knownSubcommands(root string) ([]string, error) {
	consts, err := installerConsts(root)
	if err != nil {
		return nil, err
	}
	out, err := dispatchVerbs(root, "internal/installer/run.go", consts)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("no subcommands found in internal/installer/run.go — the dispatch parser broke")
	}
	slices.Sort(out)
	return out, nil
}

// checkManifest proves every page under docs/ is either published by the site
// build or declared repo-facing: an orphan page exists in git and nowhere a
// reader can reach it.
//
// The manifest moved to site/docsite.config.mjs when the site engine became a
// vendored package (calionauta/docsite); site/build.mjs is the engine and no
// longer names pages. Both are read so a half-migrated tree still gets checked.
func checkManifest(root string) []string {
	var raw []byte
	for _, name := range []string{"site/docsite.config.mjs", "site/build.mjs"} {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err == nil {
			raw = append(raw, b...)
			raw = append(raw, '\n')
		}
	}
	if len(raw) == 0 {
		return []string{"site/docsite.config.mjs: manifest not found"}
	}
	published := map[string]bool{}
	for _, m := range regexp.MustCompile(`file:\s*"([^"]+)"`).
		FindAllStringSubmatch(string(raw), -1) {
		published[m[1]] = true
	}
	files, err := walkMarkdown(root, "docs")
	if err != nil {
		return []string{"docs: " + err.Error()}
	}
	var out []string
	for _, rel := range files {
		if unpublishedDir(rel) {
			continue
		}
		// Compare the path under docs/, not the bare filename: a nested page is
		// named `research/index.md` in the manifest, and matching on "index.md"
		// would let any second index.md pass as published.
		key := strings.TrimPrefix(rel, "docs/")
		if !published[key] {
			out = append(out, "site/docsite.config.mjs: docs/"+key+
				" is neither in the MANIFEST (never published) nor in unpublishedDirs (repo-facing by design)")
		}
	}
	return out
}

// moduleRoot walks up from the working directory to the module root.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found above %s", dir)
		}
		dir = parent
	}
}
