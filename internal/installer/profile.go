// Installer engine: deterministic profile of a target tree.
//
// The evolve tools so far walk a tree only by its receipts, its trim record and
// two stat probes. That answers "what did the scaffold record" — not "what does
// this app actually contain", which is the question in front of an agent
// choosing the next unit to add or port. This scan reads files (go.mod, *.sql,
// *.templ, the registry's owned paths) and asserts only what it measured: no
// build, no type check, no stack guess. Every state is one of five words, and
// "absent" means the scan found no owned path, never that the app lacks the
// capability in spirit.
package installer

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/calionauta/gogogo/internal/capabilities"
	"github.com/calionauta/gogogo/internal/recipe"
)

// The tree vocabulary, one word per fact: the template checkout itself, a
// project scaffolded from it (it records the marker), or anything else.
const (
	profileTemplate = "template"
	profileScaffold = intentScaffold
	profileForeign  = "foreign"
)

// The unit states. The order is also the order the text render prints them:
// what is here, what is half here, what was deliberately dropped, what was
// never here, what owns no path to measure.
const (
	unitPresent    = "present"
	unitPartial    = "partial"
	unitTrimmed    = "trimmed"
	unitAbsent     = "absent"
	unitUnmeasured = "unmeasured"
)

var unitStateOrder = []string{unitPresent, unitPartial, unitTrimmed, unitAbsent, unitUnmeasured}

// TreeProfile is the scan's answer. Every field is measured from files; an
// omitted field means the scan found nothing to report, not that the project
// lacks it.
type TreeProfile struct {
	Dir  string `json:"dir"`
	Tree string `json:"tree"`
	// ScaffoldedFrom is the recorded base ("owner/repo@ref") when the tree
	// carries the marker; empty for the template itself and for foreign trees.
	ScaffoldedFrom string      `json:"scaffoldedFrom,omitempty"`
	Module         string      `json:"module,omitempty"`
	GoVersion      string      `json:"goVersion,omitempty"`
	Requires       []string    `json:"requires,omitempty"`
	Receipts       []string    `json:"receipts,omitempty"`
	Tables         []string    `json:"tables,omitempty"`
	TemplFiles     int         `json:"templFiles,omitempty"`
	Units          []UnitState `json:"units,omitempty"`
	// Counts is the five-word summary a foreign tree returns instead of the
	// per-unit rows; gogogo checkouts carry Units and leave Counts unset.
	Counts map[string]int `json:"counts,omitempty"`
	Note   string         `json:"note,omitempty"`
	// Next is the decision list for a gogogo tree: registry units that are not
	// here and whose declared dependsOn are all present. Empty on a foreign
	// tree — there is no wiring to install into, so naming candidates would be
	// a guess; the agent reads Units and picks what to port.
	Next []string `json:"next,omitempty"`
}

// ProfileSummary is the one-decision form of a TreeProfile: the tree kind, the
// module, the per-state counts and the units addable now. It carries no
// per-unit row (summary, dependsOn, blockedBy): tree_profile prints those when
// details are needed. Every count key and every unit state is one of the five
// words in unitStateOrder.
type ProfileSummary struct {
	Tree   string         `json:"tree"`
	Module string         `json:"module,omitempty"`
	Counts map[string]int `json:"counts"`
	Next   []string       `json:"next,omitempty"`
}

// SummarizeProfile reduces a measured profile to its decision summary.
func SummarizeProfile(p TreeProfile) ProfileSummary {
	counts := make(map[string]int, len(unitStateOrder))
	for _, state := range unitStateOrder {
		counts[state] = 0
	}
	for _, u := range p.Units {
		counts[u.State]++
	}
	return ProfileSummary{Tree: p.Tree, Module: p.Module, Counts: counts, Next: p.Next}
}

// ProfileSummaryOfDir scans dir and returns the summary plus the unit → state
// map callers stamp on their own rows. A path that cannot be scanned returns
// (nil, nil): the caller answers without a measurement rather than guessing.
func ProfileSummaryOfDir(dir string) (*ProfileSummary, map[string]string) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	p, err := Profile(dir)
	if err != nil {
		return nil, nil
	}
	states := make(map[string]string, len(p.Units))
	for _, u := range p.Units {
		states[u.ID] = u.State
	}
	s := SummarizeProfile(p)
	return &s, states
}

// UnitState is one registry capability against the measured tree.
type UnitState struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	State     string   `json:"state"`
	Summary   string   `json:"summary"`
	DependsOn []string `json:"dependsOn,omitempty"`
	// BlockedBy is the subset of DependsOn that is missing (absent, partial
	// or trimmed), so an agent does not pick a unit whose neighbour is gone.
	// An unmeasured dependency owns no path, so it never blocks.
	BlockedBy []string `json:"blockedBy,omitempty"`
}

// profileSkipDirs are the directories no scan enters: dependencies and VCS
// metadata, never the project's own surface.
var profileSkipDirs = map[string]bool{
	".git": true, "vendor": true, "node_modules": true, "testdata": true,
	"dist": true, "tmp": true,
}

// createTableRE reads the table names out of a SQL migration. It is the one
// pattern every driver gogogo supports spells the same way.
var createTableRE = regexp.MustCompile(
	`(?i)create\s+table\s+(?:if\s+not\s+exists\s+)?[` + "`" + `"[]?([A-Za-z_][A-Za-z0-9_]*)`)

// Profile scans dir and returns what it measured. It never writes.
func Profile(dir string) (TreeProfile, error) {
	if strings.TrimSpace(dir) == "" {
		return TreeProfile{}, &ExitError{code: 1, msg: "profile: --dir is required"}
	}
	info, err := os.Stat(dir)
	if err != nil {
		return TreeProfile{}, &ExitError{code: 1, msg: "profile: " + err.Error()}
	}
	if !info.IsDir() {
		return TreeProfile{}, &ExitError{code: 1, msg: "profile: " + dir + " is not a directory"}
	}
	p := TreeProfile{Dir: dir}
	// The scaffold marker wins over the template probe: a scaffolded project
	// is a renamed copy and still carries cmd/web/main.go and
	// internal/installer/run.go.
	if marker := readTemplateMarker(dir); marker.Found {
		p.Tree = profileScaffold
		p.ScaffoldedFrom = marker.Ref
	} else if looksLikeTemplate(dir) {
		p.Tree = profileTemplate
	} else {
		p.Tree = profileForeign
	}
	p.Module, p.GoVersion, p.Requires = readGoMod(dir)
	if ids, rerr := recipe.ListReceipts(dir); rerr == nil {
		p.Receipts = ids
	}
	tables, templ, err := scanTreeFiles(dir)
	if err != nil {
		return TreeProfile{}, &ExitError{code: 1, msg: "profile: " + err.Error()}
	}
	p.Tables = tables
	p.TemplFiles = templ
	p.Units = scanUnits(dir)
	p.Next = nextUnits(p.Tree, p.Units)
	return p, nil
}

// readGoMod reads the three facts a profile needs without importing x/mod:
// the module path, the go line and the DIRECT requires (indirect entries are
// the toolchain's business, not the app's surface).
func readGoMod(root string) (module, goVer string, requires []string) {
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", "", nil
	}
	add := func(line string) {
		if strings.Contains(line, "// indirect") {
			return
		}
		if fields := strings.Fields(line); len(fields) > 0 {
			requires = append(requires, fields[0])
		}
	}
	inBlock := false
	for line := range strings.SplitSeq(string(raw), "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "//") {
			continue
		}
		if inBlock {
			if trim == ")" {
				inBlock = false
				continue
			}
			add(trim)
			continue
		}
		switch {
		case strings.HasPrefix(trim, "module "):
			module = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trim, "module ")), `"`)
		case strings.HasPrefix(trim, "go "):
			goVer = strings.TrimSpace(strings.TrimPrefix(trim, "go "))
		case strings.HasPrefix(trim, "require"):
			rest := strings.TrimSpace(strings.TrimPrefix(trim, "require"))
			if rest == "(" {
				inBlock = true
			} else {
				add(rest)
			}
		}
	}
	slices.Sort(requires)
	return module, goVer, slices.Compact(requires)
}

// scanTreeFiles walks the tree once for the two surface facts that are cheap
// and unambiguous: table names in migration SQL, and how much .templ UI exists.
func scanTreeFiles(root string) (tables []string, templ int, err error) {
	tree, err := openTree(root)
	if err != nil {
		return nil, 0, err
	}
	defer tree.Close()
	seen := map[string]bool{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if profileSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".templ") {
			templ++
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".sql") {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil || !strings.Contains(filepath.ToSlash(rel), "/migrations/") &&
			filepath.Base(filepath.Dir(path)) != "migrations" {
			return rerr
		}
		raw, rerr := tree.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		for _, m := range createTableRE.FindAllStringSubmatch(string(raw), -1) {
			name := strings.ToLower(m[1])
			if !seen[name] {
				seen[name] = true
				tables = append(tables, name)
			}
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	slices.Sort(tables)
	return tables, templ, nil
}

// scanUnits checks each registry capability against the tree's own paths. A
// unit with no owned path is unmeasured — the scan has nothing to look for,
// and saying present or absent would be a guess.
func scanUnits(root string) []UnitState {
	prov := capabilities.ReadTrimProvenance(root)
	out := make([]UnitState, 0, len(capabilities.All))
	stateOf := map[string]string{}
	for _, c := range capabilities.All {
		u := UnitState{
			ID:        c.ID,
			Kind:      string(c.Kind),
			Summary:   c.Summary,
			DependsOn: append([]string(nil), c.DependsOn...),
		}
		u.State = unitStateFor(root, c, prov)
		stateOf[c.ID] = u.State
		out = append(out, u)
	}
	for i := range out {
		for _, dep := range out[i].DependsOn {
			// unmeasured is not missing: a unit that owns no path (the
			// registry is compiled in) cannot be asserted absent, and
			// blocking on it would hide every dependent from next.
			switch stateOf[dep] {
			case unitPresent, unitUnmeasured:
			default:
				out[i].BlockedBy = append(out[i].BlockedBy, dep)
			}
		}
	}
	return out
}

// unitStateFor is the five-word verdict for one capability.
func unitStateFor(root string, c capabilities.Capability, prov capabilities.TrimProvenance) string {
	owned := append(append([]string(nil), c.Dirs...), c.Files...)
	if len(owned) == 0 {
		return unitUnmeasured
	}
	existing := 0
	for _, path := range owned {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err == nil {
			existing++
		}
	}
	switch {
	case existing == len(owned):
		return unitPresent
	case existing > 0:
		return unitPartial
	case prov.Removed[c.ID] || prov.CoversAll(c.Dirs):
		return unitTrimmed
	default:
		return unitAbsent
	}
}

// nextUnits names what a gogogo tree can add now: registry units that are not
// here (absent or deliberately trimmed) and whose declared dependencies are
// already present. Foreign trees get none — nothing installs there.
func nextUnits(tree string, units []UnitState) []string {
	if tree == profileForeign {
		return nil
	}
	var out []string
	for _, u := range units {
		if u.State == unitPresent || u.State == unitPartial || u.State == unitUnmeasured {
			continue
		}
		if len(u.BlockedBy) > 0 {
			continue
		}
		out = append(out, u.ID)
	}
	return out
}

// ProfileView is the profile as the CLI and the MCP tool return it: a gogogo
// checkout keeps every measured fact, unit row and next list; a foreign tree
// replaces the per-unit rows with the five counts and a note that it is not a
// gogogo checkout (no 54-row dump). The measurement itself is unchanged.
func ProfileView(p TreeProfile) TreeProfile {
	if p.Tree != profileForeign {
		return p
	}
	if len(p.Counts) == 0 {
		p.Counts = SummarizeProfile(p).Counts
	}
	p.Units = nil
	p.Next = nil
	p.Note = "not a gogogo checkout: unit states are summary counts only"
	return p
}

// ProfileText renders the profile for a human or a shell agent. The JSON form
// (ProfileJSON via --format json, or the MCP tool) carries the same facts.
func ProfileText(p TreeProfile) string {
	p = ProfileView(p)
	var b strings.Builder
	fmt.Fprintf(&b, "tree: %s", p.Tree)
	if p.ScaffoldedFrom != "" {
		fmt.Fprintf(&b, " (scaffolded-from: %s)", p.ScaffoldedFrom)
	}
	b.WriteString("\n")
	if p.Module != "" {
		fmt.Fprintf(&b, "module: %s", p.Module)
		if p.GoVersion != "" {
			fmt.Fprintf(&b, "  go %s", p.GoVersion)
		}
		b.WriteString("\n")
	}
	if len(p.Requires) > 0 {
		fmt.Fprintf(&b, "requires: %s\n", strings.Join(p.Requires, ", "))
	}
	if len(p.Receipts) > 0 {
		fmt.Fprintf(&b, "receipts: %s\n", strings.Join(p.Receipts, ", "))
	}
	if len(p.Tables) > 0 {
		fmt.Fprintf(&b, "tables: %s\n", strings.Join(p.Tables, ", "))
	}
	if p.TemplFiles > 0 {
		fmt.Fprintf(&b, "templ files: %d\n", p.TemplFiles)
	}
	if p.Note != "" {
		fmt.Fprintf(&b, "note: %s\n", p.Note)
	}
	if len(p.Counts) > 0 {
		for _, state := range unitStateOrder {
			fmt.Fprintf(&b, "%s: %d\n", state, p.Counts[state])
		}
	}
	byState := map[string][]string{}
	for _, u := range p.Units {
		byState[u.State] = append(byState[u.State], u.ID)
	}
	for _, state := range unitStateOrder {
		if ids := byState[state]; len(ids) > 0 {
			fmt.Fprintf(&b, "%s: %s\n", state, strings.Join(ids, ", "))
		}
	}
	if len(p.Next) > 0 {
		fmt.Fprintf(&b, "next: %s\n", strings.Join(p.Next, ", "))
	}
	return b.String()
}

// runProfile is the CLI half of Profile: read-only, one flag for the tree and
// one for the format.
func runProfile(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet(verbProfile, flag.ContinueOnError)
	dir := fs.String("dir", "", "the tree to profile (required)")
	format := fs.String("format", planFormatText, "output format: text|json")
	fs.SetOutput(stdout)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *format != planFormatText && *format != planFormatJSON {
		return fmt.Errorf("unknown --format %q (want text|json)", *format)
	}
	p, err := Profile(*dir)
	if err != nil {
		return err
	}
	p = ProfileView(p)
	if *format == planFormatJSON {
		raw, merr := json.MarshalIndent(p, "", "  ")
		if merr != nil {
			return merr
		}
		fmt.Fprintln(stdout, string(raw))
		return nil
	}
	fmt.Fprint(stdout, ProfileText(p))
	return nil
}
