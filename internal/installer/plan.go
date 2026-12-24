// Installer engine: plan preview, receipts, and JSON envelopes
package installer

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/calionauta/gogogo/internal/capabilities"
	shapekit "github.com/calionauta/gogogo/internal/shape"
)

// keptUnit is what ships: id + kind + one-line summary, so deciders
// reading --format json see what each capability is, not just its id.
type keptUnit struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
	// Droppable mirrors capabilities.Capability.Droppable: an optional unit
	// `--without <unit>` can trim, distinct from core (never removed) and
	// manual-removal servants.
	Droppable bool `json:"droppable,omitempty"`
}

// scaffoldPlan is the full preview of what the installer will do. Scaffold
// starts from the whole tree and then drops the demo slices the operator did
// not keep; Keep lists the remaining capabilities, each with its removal class
// so an agent reading --format json has the same three words the registry uses.
//
// Removal of a shipped slice is NOT a scaffold decision: the bundled demos are
// wired into core (chi.go, desktopboot, sqlc queries), so dropping one is a core
// edit, not a file delete. The plan says so once, via RecipePolicy.
type scaffoldPlan struct {
	Name   string     `json:"name"`
	Owner  string     `json:"owner"`
	Module string     `json:"module"`
	Dir    string     `json:"dir"`
	Keep   []keptUnit `json:"keepUnits"`
	// Shape is the product shape the scaffold will apply, and ShapeRemove the
	// entrypoints it prunes. `full` means "every target" — a plain clone.
	Shape        string   `json:"shape"`
	ShapeRemove  []string `json:"shapeRemoves,omitempty"`
	ShapeOrphans []string `json:"shapeOrphans,omitempty"`
	DryRun       bool     `json:"dryRun"`
	// Recipes is the selector the operator gave (none|all|<ids>).
	Recipes string `json:"recipes"`
	// DropRecipes leave the tree before the proof build; KeepRecipes stay, and
	// a keep with a Why is a slice the scaffold could not remove safely.
	DropRecipes []string    `json:"dropRecipes,omitempty"`
	KeepRecipes []recipePin `json:"keepRecipes,omitempty"`
	// Without lists non-recipe units trimmed at scaffold time (--without).
	Without []string `json:"without,omitempty"`
	// AutoDrop lists servant units the dropped recipes own (crudwire with todo).
	AutoDrop []string `json:"autoDrop,omitempty"`
	// TargetDirState is the preflight answer for --dir: missing, empty,
	// existing (clone skipped, scaffold in place). Warnings name redundant
	// flags before an apply fails or surprises.
	TargetDirState string `json:"targetDirState,omitempty"`
	// Summary is the size of the decision (what the plan keeps and drops),
	// Dropped every unit id it removes (always a list, empty when none), and
	// Next the concrete apply command that matches this plan.
	Summary planSummary `json:"summary"`
	Dropped []string    `json:"dropped"`
	Next    string      `json:"next"`
	// Profile is the measured tree-profile summary when `dir` already holds a
	// tree: tree kind, module, per-state counts and addable-now units, so the
	// preview answers "scaffold into this?" without a separate tree_profile.
	Profile  *ProfileSummary `json:"profile,omitempty"`
	Warnings []string        `json:"warnings,omitempty"`
	Checks   planChecks      `json:"checks"`
}

// planSummary counts what the plan keeps and drops: capability units and demo
// slices, so an agent reads the size of the decision before the lists.
type planSummary struct {
	KeepUnits   int `json:"keepUnits"`
	DropUnits   int `json:"dropUnits"`
	KeepRecipes int `json:"keepRecipes"`
	DropRecipes int `json:"dropRecipes"`
}

// planChecks splits the tree's checks into what the proof actually ran and
// what it deferred. Verified is a claim about what executed before the apply
// returned, so it names only what proveWithTempl runs; the gate suite (and the
// full test suite) stays in Deferred behind DeferredCommand.
type planChecks struct {
	Verified        []string `json:"verified"`
	Deferred        []string `json:"deferred"`
	DeferredCommand string   `json:"deferredCommand,omitempty"`
	Hint            string   `json:"hint,omitempty"`
}

func buildPlan(name, owner, dir, shapeName string, dryRun bool) scaffoldPlan {
	p := scaffoldPlan{
		Name:           name,
		Owner:          owner,
		Module:         "github.com/" + owner + "/" + name,
		Dir:            dir,
		Keep:           []keptUnit{},
		DryRun:         dryRun,
		Shape:          shapeName,
		Recipes:        recipesNone,
		TargetDirState: targetDirState(dir),
	}
	if p.TargetDirState == targetExisting {
		p.Profile, _ = ProfileSummaryOfDir(dir)
	}
	if shapeName == "" {
		p.Shape = string(shapekit.Full)
	}
	if cfg, err := shapekit.Parse(shapekit.Config{Shape: shapekit.Shape(p.Shape)}); err == nil {
		keep := map[string]bool{}
		for _, ep := range cfg.Entrypoints {
			keep[ep] = true
		}
		for _, ep := range shapeEntrypoints {
			if !keep[ep] {
				p.ShapeRemove = append(p.ShapeRemove, ep)
			}
		}
	}
	for _, capability := range capabilities.All {
		p.Keep = append(p.Keep, keptUnit{
			ID:        capability.ID,
			Kind:      string(capability.Kind),
			Summary:   capability.Summary,
			Droppable: capability.Droppable,
		})
	}
	if orphans := shapeOrphanDirs(dir, p.Shape); len(orphans) > 0 {
		p.ShapeOrphans = orphans
		for _, o := range orphans {
			if o == "features/app" {
				p.withoutUnitIDs([]string{"app"})
			}
			if o == "internal/desktopboot" {
				p.withoutUnitIDs([]string{"desktopboot"})
			}
		}
	}
	p.derive(false)
	return p
}

// fastProofChecks are the commands the default proof (proveWithTempl) runs
// before a fast apply returns. Nothing else is claimed as verified.
var fastProofChecks = []string{
	"go mod tidy",
	"go build ./cmd/web",
	"toolchain pin surface check (TestGoToolchainPin)",
}

// deferredGateChecks are the tree gates proveScaffoldGates runs, which only
// --verify or `gogogo verify` executes.
var deferredGateChecks = []string{
	"make check-docs",
	"make check-shape",
	"make check-surface",
	"make check-recipes",
	"make check-locales",
	"go run ./cmd/" + binName + " generate --only css",
	"go run ./cmd/" + binName + " generate --check",
}

// fullSuiteChecks is deferred even under --verify: the scaffold proof never
// runs the whole test suite.
var fullSuiteChecks = []string{"go test ./..."}

// planChecksFor names what runs and what waits. verify is the operator's
// --verify flag: with it the gate suite runs inside the apply proof, but the
// full test suite is still deferred.
func planChecksFor(dir string, verify bool) planChecks {
	c := planChecks{Verified: slices.Clone(fastProofChecks)}
	if verify {
		c.Verified = append(c.Verified, deferredGateChecks...)
		c.Deferred = slices.Clone(fullSuiteChecks)
		c.DeferredCommand = strings.Join(fullSuiteChecks, " && ")
		return c
	}
	c.Deferred = append(slices.Clone(deferredGateChecks), fullSuiteChecks...)
	tree := dir
	if tree == "" {
		tree = "<tree>"
	}
	c.DeferredCommand = fmt.Sprintf("%s verify --dir %s && %s",
		binName, tree, strings.Join(fullSuiteChecks, " && "))
	c.Hint = fmt.Sprintf("fast proof only — tree gates deferred; verify with --verify or "+
		"make ci-local-fast (or: %s)", c.DeferredCommand)
	return c
}

// derive recomputes summary, dropped, next and the check split from the plan's
// current lists. Both selections mutate Keep/DropRecipes/Without, so it runs
// after each of them and at the end of buildPlan.
func (p *scaffoldPlan) derive(verify bool) {
	kept := make(map[string]bool, len(p.Keep))
	for _, u := range p.Keep {
		kept[u.ID] = true
	}
	droppedSet := map[string]bool{}
	for _, id := range p.DropRecipes {
		droppedSet[id] = true
	}
	for _, id := range p.Without {
		droppedSet[id] = true
	}
	dropUnits := 0
	for _, c := range capabilities.All {
		if !kept[c.ID] {
			dropUnits++
			droppedSet[c.ID] = true
		}
	}
	dropped := make([]string, 0, len(droppedSet))
	for id := range droppedSet {
		dropped = append(dropped, id)
	}
	sort.Strings(dropped)
	p.Dropped = dropped
	p.Summary = planSummary{
		KeepUnits:   len(p.Keep),
		DropUnits:   dropUnits,
		KeepRecipes: len(p.KeepRecipes),
		DropRecipes: len(p.DropRecipes),
	}
	p.Next = p.applyCommand()
	p.Checks = planChecksFor(p.Dir, verify)
}

// applyCommand is the concrete apply that matches this plan: the flags the
// preview was resolved from, plus --yes.
func (p *scaffoldPlan) applyCommand() string {
	parts := []string{binName, "--name", p.Name}
	if p.Owner != "" {
		parts = append(parts, "--owner", p.Owner)
	}
	if p.Dir != "" {
		parts = append(parts, "--dir", p.Dir)
	}
	if p.Shape != "" {
		parts = append(parts, "--shape", p.Shape)
	}
	if p.Recipes != "" {
		parts = append(parts, "--recipes", p.Recipes)
	}
	if len(p.Without) > 0 {
		parts = append(parts, "--without", strings.Join(p.Without, ","))
	}
	return strings.Join(append(parts, "--yes"), " ")
}

// The selector's two shorthands: drop every demo slice, or keep them all. Any
// other value is a comma-separated list of demo ids to keep.
const (
	recipesNone = "none"
	recipesAll  = "all"
)

// demoSlices are the bundled slices a fresh product does not need. They are
// reference material: read one with `recipe source`, copy one with
// `recipe install`. Platform surfaces (account, dashboard, config, credits,
// license, notifications, auth views) are NOT here — the shell calls them, so
// removing one is a product decision, not a demo trim.
//
// `todo` IS here, on purpose. It is the reference implementation, but "keep the
// reference" is a default, not a law: a product that ships its own domain has
// no reason to carry it. The import gate decides — and today it keeps todo
// because internal/desktopboot and cmd/gui import it, which the plan prints.
// Silently refusing the id would hide that; naming the importers is the answer
// an operator can act on (`--shape web` first, then drop it).
var demoSlices = []string{
	recipeChat, recipeKiosk, recipeNotes, recipeReview, recipeRoom, recipeTodo, recipeWhiteboard,
}

// recipePin is one slice the scaffold keeps, with the reason when the reason is
// not "you asked for it".
type recipePin struct {
	ID  string `json:"id"`
	Why string `json:"why,omitempty"`
}

func printPlanText(w io.Writer, p scaffoldPlan) {
	fmt.Fprintf(w, "gogogo: scaffolding %s\n", p.Module)
	fmt.Fprintf(w, "  dir:            %s (%s)\n", p.Dir, p.TargetDirState)
	fmt.Fprintf(w, "  capabilities:   %s\n", kindLists(p.Keep))
	if p.Shape != "" && p.Shape != string(shapekit.Full) {
		drops := append([]string(nil), p.ShapeRemove...)
		drops = append(drops, p.ShapeOrphans...)
		fmt.Fprintf(w, "  shape:          %s (drops %s)\n", p.Shape, strings.Join(drops, ", "))
	}
	fmt.Fprintf(w, "  recipes:        %s\n", p.Recipes)
	if len(p.Without) > 0 {
		fmt.Fprintf(w, "  without:        %s\n", strings.Join(p.Without, ", "))
	}
	if len(p.AutoDrop) > 0 {
		fmt.Fprintf(w, "  auto drop:      %s (follows the dropped recipes)\n", strings.Join(p.AutoDrop, ", "))
	}
	if len(p.DropRecipes) > 0 {
		fmt.Fprintf(w, "  drop recipes:   %s (read any of them in the template with `recipe source <id>`)\n",
			strings.Join(p.DropRecipes, ", "))
	}
	for _, keep := range p.KeepRecipes {
		if keep.Why != "" {
			fmt.Fprintf(w, "  keeps %-9s %s\n", keep.ID+":", keep.Why)
		}
	}
	for _, warning := range p.Warnings {
		fmt.Fprintf(w, "  warning:        %s\n", warning)
	}
	fmt.Fprintf(w, "  summary:        keep %d units, drop %d; keep %d recipes, drop %d\n",
		p.Summary.KeepUnits, p.Summary.DropUnits, p.Summary.KeepRecipes, p.Summary.DropRecipes)
	dropped := keepNone
	if len(p.Dropped) > 0 {
		dropped = strings.Join(p.Dropped, ", ")
	}
	fmt.Fprintf(w, "  dropped:        %s\n", dropped)
	fmt.Fprintf(w, "  next:           %s\n", p.Next)
	fmt.Fprintf(w, "  checks run:     %s\n", strings.Join(p.Checks.Verified, ", "))
	if len(p.Checks.Deferred) > 0 {
		fmt.Fprintf(w, "  checks deferred: %s\n", strings.Join(p.Checks.Deferred, ", "))
		verifyWith := p.Checks.DeferredCommand
		if p.Checks.Hint != "" {
			verifyWith = p.Checks.Hint
		}
		fmt.Fprintf(w, "  verify with:    %s\n", verifyWith)
	}
	fmt.Fprintf(w, "  removal:        core is never removed; optional units (--without): %s; "+
		"other servants by hand; `recipe uninstall` for a recipe\n", strings.Join(validWithoutIDs(), ", "))
}

// kindLists renders the kept units grouped by removal class, in the class
// order core → servant → feature. It reads the plan's own Kind values, so the
// text cannot disagree with the JSON.
func kindLists(units []keptUnit) string {
	order := []capabilities.Kind{capabilities.KindCore, capabilities.KindServant, capabilities.KindFeature}
	var parts []string
	for _, kind := range order {
		var ids []string
		for _, u := range units {
			if u.Kind == string(kind) {
				ids = append(ids, u.ID)
			}
		}
		if len(ids) > 0 {
			parts = append(parts, string(kind)+": "+strings.Join(ids, ", "))
		}
	}
	return strings.Join(parts, "; ")
}

func applyRecipeSelection(p *scaffoldPlan, opt options) error {
	selector := strings.TrimSpace(opt.recipes)
	if selector == "" {
		selector = recipesNone
	}
	p.Recipes, p.DropRecipes, p.KeepRecipes, p.AutoDrop = selector, nil, nil, nil
	if selector == recipesAll {
		for _, id := range demoSlices {
			p.KeepRecipes = append(p.KeepRecipes, recipePin{ID: id})
		}
		p.derive(opt.verify)
		return nil
	}
	keepSet := map[string]bool{}
	if selector != recipesNone {
		for _, id := range splitIDs(selector) {
			if !slices.Contains(demoSlices, id) {
				return fmt.Errorf("unknown demo slice %q (removable: %s; everything else is a platform "+
					"surface the shell calls)", id, strings.Join(demoSlices, ", "))
			}
			keepSet[id] = true
		}
	}
	for _, id := range demoSlices {
		if keepSet[id] {
			p.KeepRecipes = append(p.KeepRecipes, recipePin{ID: id})
			continue
		}
		users, err := sliceImporters(opt.dir, id, removedPrefixes(p.Shape))
		if err != nil {
			return err
		}
		if len(users) > 0 {
			why := "still imported by " + strings.Join(firstN(users, 3), ", ")
			if len(users) > 3 {
				why += fmt.Sprintf(" (+%d more)", len(users)-3)
			}
			p.KeepRecipes = append(p.KeepRecipes, recipePin{ID: id, Why: why})
			continue
		}
		p.DropRecipes = append(p.DropRecipes, id)
	}
	p.AutoDrop = autoDroppedWith(p.DropRecipes)
	p.withoutDroppedUnits()
	p.derive(opt.verify)
	return nil
}

// autoDroppedWith names the servant units that leave with a dropped recipe:
// todo is the only consumer of crudwire, so the wire package and its root
// wiring go when todo goes. Keeping todo (explicit `--recipes todo`/`all` or a
// surviving importer) keeps crudwire.
func autoDroppedWith(drop []string) []string {
	if slices.Contains(drop, recipeTodo) {
		return []string{unitCrudwire}
	}
	return nil
}

// withoutDroppedUnits takes the removed slices out of the capabilities list, so
// the plan cannot say "feature: kiosk" and "drop recipes: kiosk" at once.
//
// It deliberately does NOT cascade to servants. DependsOn records the edges a
// unit's own code needs to compile — it is not a reachability graph for "is this
// still wanted": components, datastar, nats and events are depended on by
// almost nobody yet are load-bearing for everything. A cascade over this graph
// dropped 30 capabilities on a `--recipes none` run (measured), including the
// Datastar runtime and the component library, so inferring removal from it is
// how a template silently guts itself. Dropping a servant is a decision, and it
// stays one: it needs an explicit request.
func (p *scaffoldPlan) withoutDroppedUnits() {
	if len(p.DropRecipes) == 0 && len(p.AutoDrop) == 0 {
		return
	}
	var ids []string
	for _, r := range p.DropRecipes {
		ids = append(ids, r)
		if u, ok := builtinUnitForCap(r); ok {
			ids = append(ids, u.caps()...)
		}
	}
	ids = append(ids, withoutRemovedCapabilities(p.AutoDrop)...)
	p.withoutUnitIDs(ids)
}

func (p *scaffoldPlan) withoutUnitIDs(ids []string) {
	if len(ids) == 0 || len(p.Keep) == 0 {
		return
	}
	dropped := make(map[string]bool, len(ids))
	for _, id := range ids {
		dropped[id] = true
	}
	kept := p.Keep[:0]
	for _, u := range p.Keep {
		if !dropped[u.ID] {
			kept = append(kept, u)
		}
	}
	p.Keep = kept
}

// sliceImporters lists the kept Go files that import the slice. It is the
// removal gate: deleting a package while something still imports it produces a
// tree that does not compile, and the proof build would only say so after the
// files are gone.
func sliceImporters(root, id string, skipPrefixes []string) ([]string, error) {
	if root == "" {
		return nil, nil
	}
	if _, statErr := os.Stat(filepath.Join(root, "go.mod")); statErr != nil {
		if errors.Is(statErr, fs.ErrNotExist) {
			// A directory the scaffold will clone: nothing here can import it yet.
			return nil, nil
		}
		return nil, statErr
	}
	mod, err := modulePath(root)
	if err != nil {
		return nil, err
	}
	if mod == "" {
		return nil, nil
	}
	return targetImporters(root, mod+"/features/"+id, "features/"+id, skipPrefixes, nil)
}

func targetImporters(root, targetPkg, ownRelDir string, skipPrefixes, skipFiles []string) ([]string, error) {
	own := filepath.Join(root, filepath.FromSlash(ownRelDir)) + string(filepath.Separator)
	tree, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tree.Close() }()
	skipFileSet := make(map[string]bool, len(skipFiles))
	for _, sf := range skipFiles {
		skipFileSet[filepath.ToSlash(filepath.Clean(sf))] = true
	}
	var users []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if skippedScanDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if hasAnyPrefix(path, root, skipPrefixes) {
			return nil
		}
		rel, hit, ferr := fileImportsSlice(tree, root, path, own, targetPkg)
		if ferr != nil {
			return ferr
		}
		if hit && !skipFileSet[rel] {
			users = append(users, rel)
		}
		return nil
	})
	sort.Strings(users)
	return users, err
}

// removedPrefixes names the directories a shape will delete. The import scan
// runs on the tree BEFORE the shape is applied, so without this a `--shape web`
// tree would keep a slice only because cmd/gui — which the shape removes —
// imports it. Scanning what survives is the honest question.
func removedPrefixes(shapeName string) []string {
	cfg, err := shapekit.Parse(shapekit.Config{Shape: shapekit.Shape(shapeName)})
	if err != nil || cfg.Shape == shapekit.Full {
		return nil
	}
	keep := map[string]bool{}
	for _, ep := range cfg.Entrypoints {
		keep[ep] = true
	}
	var out []string
	for _, ep := range shapeEntrypoints {
		if !keep[ep] {
			out = append(out, ep)
		}
	}
	return out
}

// fileImportsSlice answers for one file: does it import the slice? It reads
// through the tree root, so a symlink cannot point the gate at a file the
// removal will not touch.
func fileImportsSlice(tree *os.Root, root, path, own, target string) (string, bool, error) {
	if !strings.HasSuffix(path, ".go") || strings.HasPrefix(path, own) {
		return "", false, nil
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", false, err
	}
	f, err := tree.Open(rel)
	if err != nil {
		return "", false, err
	}
	src, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil {
		return "", false, err
	}
	// A generated file names its slice only until the generator runs again;
	// prune regenerates the registration itself, so its import is not a reason
	// to keep the slice.
	if generatedFile(src) {
		return "", false, nil
	}
	hit, err := importsSlice(rel, src, target)
	return filepath.ToSlash(rel), hit, err
}

// The directories a tree-scanning gate must not read. Named once because three
// gates (the import scan, the drift scan, the rename walk) skip the same noise.
const (
	dirNodeModules = "node_modules"
	dirData        = "data"
	dirSite        = "site"
	dirVendor      = "vendor"
	dirTmp         = "tmp"
)

// skippedScanDir is the noise a removal gate must not read: VCS data, installed
// packages, runtime data, generated site output, vendored code, scratch copies.
func skippedScanDir(name string) bool {
	switch name {
	case gitDirName, dirNodeModules, dirData, dirSite, dirVendor, dirTmp:
		return true
	}
	return false
}

// hasAnyPrefix reports whether path lives under one of the directories the
// shape is about to delete.
func hasAnyPrefix(path, root string, prefixes []string) bool {
	if len(prefixes) == 0 {
		return false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	for _, prefix := range prefixes {
		if rel == prefix || strings.HasPrefix(rel, prefix+"/") {
			return true
		}
	}
	return false
}

// importsSlice reports whether one file imports the slice package or any of its
// subpackages.
func importsSlice(rel string, src []byte, target string) (bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), rel, src, parser.ImportsOnly)
	if err != nil {
		return false, err
	}
	for _, imp := range file.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if path == target || strings.HasPrefix(path, target+"/") {
			return true, nil
		}
	}
	return false, nil
}

// generatedHeaderBytes bounds the header scan: every generator in this tree
// writes its marker in the first lines.
const generatedHeaderBytes = 512

// generatedFile reports the "Code generated ... DO NOT EDIT." header. Those
// files are rewritten, not kept.
func generatedFile(src []byte) bool {
	if len(src) > generatedHeaderBytes {
		src = src[:generatedHeaderBytes]
	}
	text := string(src)
	return strings.Contains(text, "Code generated") && strings.Contains(text, "DO NOT EDIT")
}

// splitIDs is the comma list without the empty entries a trailing comma makes.
func splitIDs(selector string) []string {
	var out []string
	for id := range strings.SplitSeq(selector, ",") {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// firstN caps an error message at the files that make the point.
func firstN(items []string, n int) []string {
	if len(items) <= n {
		return items
	}
	return items[:n]
}
