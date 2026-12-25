// Installer engine: upstream-first AGENTS.md generation
package installer

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/calionauta/gogogo/internal/prompts"
)

// shippedClaim is one entry in the generated AGENTS.md's "This tree ships"
// sentence. ids are the recipe/unit ids whose removal makes the claim false,
// so a lean tree never advertises a trimmed unit. Empty ids are template core
// and always remain. Unknown or foreign ids match nothing, leaving the
// sentence untouched.
type shippedClaim struct {
	text string
	ids  []string
}

// shippedClaims is ordered: the generated sentence must stay stable for tests
// and diffs across scaffolds.
var shippedClaims = []shippedClaim{
	{text: "auth (owned argon2id + sessions)"},
	{text: "todo + realtime", ids: []string{recipeTodo}},
	{text: "background jobs + retry (goqite + retry-go)"},
	{text: "durable workflows (DagNats over JetStream)", ids: []string{unitDagnats}},
	{text: "collaborative whiteboard (Loro CRDT)", ids: []string{unitWhiteboard}},
	{
		text: "durable offline writes (page outbox + NATS Leaf Node + idempotency)",
		ids:  []string{unitOfflineSync},
	},
	{text: "DaisyUI + themes"},
	{text: "AI suggest (GoAI)", ids: []string{recipeTodo}},
	{text: "credits/BYOK ledger (ai-credits)", ids: []string{unitCredits}},
	{text: "admin surfaces", ids: []string{unitConfigView}},
}

// shippedUnits renders the kept highlights for the generated AGENTS.md from
// the tree's merged removal provenance.
func shippedUnits(removed []string) string {
	gone := make(map[string]bool, len(removed))
	for _, id := range removed {
		gone[strings.TrimSpace(id)] = true
	}
	parts := make([]string, 0, len(shippedClaims))
	for _, c := range shippedClaims {
		kept := true
		for _, id := range c.ids {
			if gone[id] {
				kept = false
				break
			}
		}
		if kept {
			parts = append(parts, c.text)
		}
	}
	return joinAnd(parts)
}

// joinAnd renders a comma list with "and" before the last entry.
func joinAnd(items []string) string {
	switch len(items) {
	case 0:
		return "the core shell only"
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + ", and " + items[len(items)-1]
}

// writeAgents writes the generated AGENTS.md for a drop list of builtin units,
// deriving each unit's paths from the registry instead of a `features/<id>`
// convention: a unit can own directories outside its feature folder
// (`whiteboard` also owns `internal/collab`), and a convention-derived list
// recorded only the feature directory — which made every doc mentioning the
// other one look like a dead path in a tree that had deliberately deleted it.
//
// ctx reaches the one subprocess this needs: reading the tree's HEAD commit.
func writeAgents(ctx context.Context, dir string, drop []builtinUnit) error {
	paths := droppedPaths(drop)
	if paths == nil {
		paths = []string{}
	}
	return writeAgentsWith(ctx, dir, "my-app", removedIDs(drop), paths)
}

// writeAgentsWith writes the generated AGENTS.md for an explicit removal set.
//
// It takes the ids AND paths directly rather than a []builtinUnit because the
// scaffold's demo slices (`--recipes`) are receipts dropped by id and have no
// builtinUnit to read paths from. Writing `removed: none`
// for them — which is what the first implementation did — makes the tree claim
// it is whole, so `--check` reports the dropped slices as manifest drift and the
// registry conformance test looks for directories the operator deliberately
// removed.
func writeAgentsWith(ctx context.Context, dir, projectName string, removedIDs, removedPaths []string) error {
	// A re-scaffold in place (a product checkout copied as a template in
	// installer tests, or an operator re-running scaffold) must not lose the
	// provenance of paths an earlier trim removed: docs and skills still name
	// them, and check-docs exempts only what the ledger records.
	oldIDs, oldPaths := readProvenance(dir)
	removedIDs = mergeProvenance(oldIDs, removedIDs)
	removedPaths = mergeProvenance(oldPaths, removedPaths)
	list := joinOrNone(removedIDs)
	paths := joinOrNone(removedPaths)
	out := prompts.MustRender("installer/agents-md", map[string]string{
		"project":         projectName,
		"toolchain":       toolchainLine(treeGoVersion(dir)),
		"template_ref":    templateRef(),
		"template_commit": gitHead(ctx, dir),
		"removed":         list,
		"removed_paths":   paths,
		"shipped":         shippedUnits(removedIDs),
	})
	t, err := openTree(dir)
	if err != nil {
		return err
	}
	defer t.Close()
	return t.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(out), scaffoldFileMode)
}

// goDirectiveRE captures the `go 1.27.3` line of a go.mod.
var goDirectiveRE = regexp.MustCompile(`(?m)^go (\d+\.\d+(?:\.\d+)?)$`)

// treeGoVersion reads the Go version the target tree's go.mod pins, or "" when
// there is nothing to read (a synthetic fixture, a tree mid-rename).
//
// It is read from the target, not from this binary, because the proof runs
// INSIDE that tree: the version the scaffolded go.mod declares is the one its
// own pin test will demand.
func treeGoVersion(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return ""
	}
	if m := goDirectiveRE.FindSubmatch(raw); m != nil {
		return string(m[1])
	}
	return ""
}

// toolchainLine is the sentence the generated AGENTS.md opens its Toolchain
// section with. Without a version it still says where the pin lives, because a
// scaffold must not fail over a line it cannot know.
func toolchainLine(version string) string {
	if version == "" {
		return "This tree builds with the Go version `go.mod` declares"
	}
	return "This tree builds with Go " + version + " — the pin `go.mod` declares"
}

// templateRef is the recorded base reference: "owner/repo@tag", or
// "owner/repo@dev" for a binary built without a release tag (go run, plain
// go build). The tag keeps its v prefix because that is what the upstream tag
// and the raw-file URLs actually are; comparison strips it.
func templateRef() string {
	tag := strings.TrimSpace(Version)
	switch tag {
	case "", "dev":
		tag = "dev"
	default:
		if !strings.HasPrefix(tag, "v") {
			tag = "v" + tag
		}
	}
	return templateOwner + "/" + templateRepo + "@" + tag
}

// gitHead reads the tree's HEAD commit, or "unknown" when the tree is not a
// git checkout (a plain copy, a tarball). "unknown" is written rather than the
// line being omitted, so the marker stays parseable and says exactly what it
// knows.
func gitHead(ctx context.Context, dir string) string {
	out, err := runIn(ctx, dir, "git", "rev-parse", "HEAD")
	if err != nil {
		return markerUnknown
	}
	head := strings.TrimSpace(string(out))
	if head == "" {
		return markerUnknown
	}
	return head
}

var (
	removedLineRE      = regexp.MustCompile(`(?m)^removed:[ \t]*(\S.*)$`)
	removedPathsLineRE = regexp.MustCompile(`(?m)^removed-paths:[ \t]*(\S.*)$`)
)

func readProvenance(dir string) (ids, paths []string) {
	raw, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		return nil, nil
	}
	ids = parseProvenanceLine(removedLineRE, raw)
	paths = parseProvenanceLine(removedPathsLineRE, raw)
	return ids, paths
}

func parseProvenanceLine(re *regexp.Regexp, raw []byte) []string {
	m := re.FindSubmatch(raw)
	if m == nil {
		return nil
	}
	value := strings.TrimSpace(string(m[1]))
	if value == "" || value == keepNone {
		return nil
	}
	var out []string
	for item := range strings.SplitSeq(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func mergeProvenance(old, add []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, list := range [][]string{old, add} {
		for _, item := range list {
			if item != "" && !seen[item] {
				seen[item] = true
				out = append(out, item)
			}
		}
	}
	sort.Strings(out)
	return out
}
