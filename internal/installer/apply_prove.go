// Installer: the apply path — rename, prune, prove.
package installer

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/calionauta/gogogo/internal/projectlocales"
)

// applyAndProve renames, writes AGENTS.md, and proves the result.
func applyAndProve(ctx context.Context, opt options, plan scaffoldPlan, stdout io.Writer) error {
	// ORDER: prune while the receipts still describe the tree, then rename (it
	// rewrites every file, including the registration the prune regenerates).
	if err := pruneReferenceRecipes(opt, plan.DropRecipes, stdout); err != nil {
		return err
	}
	if err := pruneWithoutUnits(opt, plan.droppedUnitIDs(), stdout); err != nil {
		return err
	}
	// Once every slice and unit is gone: clean the shared files they left a
	// dangling mark in (registry row, dead stylesheet rule, a gate's list).
	// The language record lands BEFORE the proof: every later command
	// (new feature, recipe check) reads the operator's answer from here.
	if err := writeLocalesRecord(opt); err != nil {
		return err
	}
	// Prune and record BEFORE the rename, while every path still has the name
	// this binary was compiled against. The shape record is written to
	// `.gogogo/shape.yml`; the rename then moves the directory to `.<product>/`
	// and rewrites the entrypoint paths inside it in step with the directory
	// move. Recording after the rename recreates `.gogogo/` and leaves the real
	// tree without a record.
	if err := applyShapeIfNeeded(opt, stdout); err != nil {
		return err
	}
	// After the shape, not before: a shape prunes entrypoints (cmd/gui), and a
	// gate list that names one has to see it gone.
	if err := tidyDroppedSurfaces(opt.dir); err != nil {
		return err
	}
	if err := renameTree(opt.dir, opt.name, opt.owner); err != nil {
		return err
	}
	if err := writeAgentsForPlan(ctx, opt.dir, opt.name, plan); err != nil {
		return err
	}
	needTempl := len(plan.DropRecipes) > 0 || len(plan.droppedUnitIDs()) > 0
	if err := proveWithTempl(ctx, opt.dir, needTempl, opt.verify, stdout); err != nil {
		return err
	}
	printNextSteps(stdout, opt.dir, nil)
	if opt.run {
		return handoff(opt.dir, stdout)
	}
	return nil
}

// applyAndProveJSON is the machine-readable apply path: one envelope at
// the end carrying plan + receipt + proof result.
// writeAgentsForPlan writes the provenance for what this scaffold actually
// removed: the demo slices pruned by `--recipes`, plus the shape's entrypoints.
// A tree that dropped six slices and says `removed: none` is a lie the gates
// then act on — `--check` reports the (deliberate) absences as drift, and the
// registry conformance test looks for directories nobody meant to keep.
func writeAgentsForPlan(ctx context.Context, dir, projectName string, plan scaffoldPlan) error {
	ids := collectRemovedIDs(plan)
	paths := collectRemovedPaths(ids, plan)
	return writeAgentsWith(ctx, dir, projectName, ids, paths)
}

func collectRemovedIDs(plan scaffoldPlan) []string {
	seen := map[string]bool{}
	var ids []string
	for _, list := range [][]string{plan.DropRecipes, plan.Without, plan.AutoDrop} {
		for _, id := range list {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	sort.Strings(ids)
	return ids
}

func collectRemovedPaths(ids []string, plan scaffoldPlan) []string {
	seen := map[string]bool{}
	var paths []string
	add := func(items ...string) {
		for _, p := range items {
			if p != "" && !seen[p] {
				seen[p] = true
				paths = append(paths, p)
			}
		}
	}
	for _, id := range ids {
		if id == unitOfflineSync {
			add(offlineSyncStaticFiles...)
			continue
		}
		if dirs, files, ok := builtinUnitPaths(id); ok {
			add(dirs...)
			add(files...)
			continue
		}
		add("features/" + id)
	}
	add(plan.ShapeRemove...)
	add(plan.ShapeOrphans...)
	sort.Strings(paths)
	return paths
}

// builtinUnitPaths is the directories and files a unit owns, from the
// registry-backed metadata. `ok` is false when the id names no builtin unit.
func builtinUnitPaths(id string) (dirs, files []string, ok bool) {
	u, found := builtinUnitForCap(id)
	if !found {
		return nil, nil, false
	}
	m := u.meta()
	return m.dirs, m.files, true
}

// writeLocalesRecord records the operator's language answer in the new tree. An
// empty answer writes nothing: the template's own record (or its default) stays,
// because the scaffold must not invent a decision the operator did not take.
func writeLocalesRecord(opt options) error {
	if strings.TrimSpace(opt.locales) == "" {
		return nil
	}
	if _, err := projectlocales.Write(opt.dir, splitIDs(opt.locales)); err != nil {
		return fmt.Errorf("scaffold: recording locales: %w", err)
	}
	return nil
}

func applyAndProveJSON(ctx context.Context, opt options, stdout io.Writer, plan scaffoldPlan) error {
	if err := pruneReferenceRecipes(opt, plan.DropRecipes, io.Discard); err != nil {
		return err
	}
	if err := pruneWithoutUnits(opt, plan.droppedUnitIDs(), io.Discard); err != nil {
		return err
	}
	if err := writeLocalesRecord(opt); err != nil {
		return err
	}
	// Same order as applyAndProve: shape record, then the rename.
	if err := applyShapeIfNeeded(opt, io.Discard); err != nil {
		return err
	}
	if err := tidyDroppedSurfaces(opt.dir); err != nil {
		return err
	}
	if err := renameTree(opt.dir, opt.name, opt.owner); err != nil {
		return err
	}
	// Same record as the non-JSON path: a nil drop would write an EMPTY
	// removed-paths: line, and every doc naming a deleted unit would then be
	// reported as a dead path.
	if err := writeAgentsForPlan(ctx, opt.dir, opt.name, plan); err != nil {
		return err
	}
	// Silence prove chatter in JSON mode: discard its progress lines,
	// keep only the outcome for the envelope.
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer func() { _ = devNull.Close() }()
	needTempl := len(plan.DropRecipes) > 0 || len(plan.droppedUnitIDs()) > 0
	proveErr := proveWithTempl(ctx, opt.dir, needTempl, opt.verify, devNull)
	env := envelope{Plan: plan, BuildOk: proveErr == nil, Next: buildNextSteps(opt.dir, nil)}
	if proveErr != nil {
		env.BuildErr = proveErr.Error()
	}
	if err := printEnvelopeJSON(stdout, env); err != nil {
		return err
	}
	if proveErr != nil {
		return proveErr
	}
	if opt.run {
		return handoff(opt.dir, stdout)
	}
	return nil
}

func confirm(stdout io.Writer, stdin io.Reader, nDrop int) bool {
	if nDrop == 0 {
		fmt.Fprint(stdout, "Proceed with rename only? [y/N]: ")
	} else {
		fmt.Fprintf(stdout, "Scaffold the full template into %s and rename? [y/N]: ", "the target directory")
	}
	var answer [8]byte
	n, _ := stdin.Read(answer[:])
	resp := strings.ToLower(strings.TrimSpace(string(answer[:n])))
	return resp == "y" || resp == "yes"
}

// plan output format names.
const (
	planFormatText = "text"
	planFormatJSON = "json"
)

// prove output tails kept short for humans; full logs stay in the checkout.
const (
	proofTemplTailLines = 10
	proofTidyTailLines  = 20
	proofBuildTailLines = 30
)

// prove runs templ generate (only when .templ files were edited in place),
// go mod tidy, and the build. A failing proof exits 2 with compiler output.
func prove(ctx context.Context, dir string, stdout io.Writer) error {
	return proveWithTempl(ctx, dir, false, true, stdout)
}

// proveWithTempl runs templ generate (only when .templ files were edited in place),
// sqlc once (the drop loop skips per-recipe codegen), go mod tidy, the generated
// docs, the build, and the toolchain pin surface (read directly on the fast
// path; the tree's own pin test under verify). verify adds the generated tree's
// full gate suite; without it a failing proof still exits 2 with compiler
// output. The deferred gates can be run later on the tree with
// `gogogo verify --dir <tree>`.
func proveWithTempl(ctx context.Context, dir string, needTempl, verify bool, stdout io.Writer) error {
	if err := proveCodegen(ctx, dir, needTempl, stdout); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "gogogo: prove: go mod tidy …")
	if out, err := runIn(ctx, dir, "go", "mod", "tidy"); err != nil {
		return &ExitError{code: 2, msg: fmt.Sprintf(
			"go mod tidy failed (%v):\n%s", err, tailLines(string(out), proofTidyTailLines))}
	}
	// Regenerate the generated docs (route inventory + unit contract cards)
	// so a fast-scaffolded tree stays green on the doc-freshness tests; the
	// full gate suite (verify) treats a stale doc as fatal too.
	fmt.Fprintln(stdout, "gogogo: prove: generated docs …")
	// Warn-only here (failure is a stale doc, not a broken tree); the gate
	// suite below treats the same error as fatal.
	_ = proveAPIRoutesDoc(ctx, dir, stdout)
	fmt.Fprintln(stdout, "gogogo: prove: go build ./cmd/web …")
	tmp, err := os.CreateTemp("", "gogogo-proof-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(tmpPath)
	if out, err := runIn(ctx, dir, "go", verbBuild, "-o", tmpPath, "./cmd/web"); err != nil {
		return &ExitError{code: 2, msg: fmt.Sprintf(
			"proof build failed (%v) — the rename is applied but broken:\n%s",
			err, tailLines(string(out), proofBuildTailLines))}
	}
	fmt.Fprintln(stdout, "gogogo: prove: build OK")
	if !verify {
		// The fast path reads the pin surface directly; --verify runs the
		// tree's own pin test, which is the same surface with a compiler.
		return proveToolchainPinFast(dir)
	}
	if err := proveToolchainPin(ctx, dir, stdout); err != nil {
		return err
	}
	return proveScaffoldGates(ctx, dir, stdout)
}

// proveScaffoldGates runs the generated tree's own cheap gates, so a scaffold
// fails here instead of handing the operator a tree that is red on its first
// `make ci-local-fast`:
//   - check-docs regenerates the generated docs (client weight, index) and
//     then verifies no dead path or stale claim remains;
//   - check-surface refreshes the accepted-debt baselines after the trim and
//     then verifies both exports and methods;
//   - check-shape proves the shape record matches the tree.
//
// A fixture without the gate tools is skipped (unit tests scaffold synthetic
// trees); anything else is fatal with the gate's own output.
func proveScaffoldGates(ctx context.Context, dir string, stdout io.Writer) error {
	if _, err := os.Stat(filepath.Join(dir, "cmd", "check-shape", "main.go")); err != nil {
		return nil //nolint:nilerr // synthetic fixtures omit the gate tools and are skipped.
	}
	type gateStep struct {
		name string
		args []string
	}
	steps := []gateStep{
		// Trimming offline-sync/shape edits recipe-owned templates; templ
		// generate then rewrites the generated Go beside them, so the hashes
		// recorded in .recipes/*.yml must be refreshed before check-recipes.
		{"go", []string{"run", evolutionCLIPath, extRecipeKindName, "receipts", "--dir", ".", "--write"}},
		{"go", []string{"run", "./cmd/check-docs", "-write"}},
		{"go", []string{"run", "./cmd/check-surface", dirFlag, ".", "-methods", "-update-allow"}},
		{"go", []string{"run", "./cmd/check-shape"}},
		{"go", []string{"run", "./cmd/check-docs"}},
		{"go", []string{"run", "./cmd/check-surface", dirFlag, ".", "-methods"}},
		{makeCommand, []string{"check-recipes"}},
		{makeCommand, []string{"check-locales"}},
		{"go", []string{testVerb, "./internal/capabilities", countOnceFlag}},
		{"go", []string{testVerb, "./features/dashboard/handlers", "./features/authviews", countOnceFlag}},
		// Trimming changes which Tailwind classes remain in the tree; rebuild
		// the bundle, then verify every generated artifact is idempotent.
		{"go", []string{"run", evolutionCLIPath, generateCommand, "--only", "css"}},
		{"go", []string{"run", evolutionCLIPath, generateCommand, "--check"}},
	}
	for _, step := range steps {
		fmt.Fprintf(stdout, "gogogo: prove: %s %s\n", step.name, strings.Join(step.args, " "))
		if out, err := runIn(ctx, dir, step.name, step.args...); err != nil {
			return &ExitError{code: 2, msg: fmt.Sprintf(
				"scaffold gate failed: %s %s (%v):\n%s",
				step.name, strings.Join(step.args, " "), err,
				tailLines(string(out), proofBuildTailLines))}
		}
	}
	fmt.Fprintln(stdout, "gogogo: prove: scaffold gates OK")
	return nil
}

// proveTemplRun and proveSQLCRun are the fast proof's two generators, as
// seams: the pair runs concurrently and a test must observe the overlap and
// the cancellation without shelling out to tools the machine may not have.
func defaultProveTemplRun(ctx context.Context, dir string) ([]byte, error) {
	return runIn(ctx, dir, "go", "tool", "templ", generateCommand)
}

var proveTemplRun = defaultProveTemplRun

var proveSQLCRun = runSQLCGenerateContext

// proveCodegen runs the generators the fast proof needs: templ when the tree
// carries the tool, sqlc once (the drop loop skips per-recipe codegen, and a
// pass here heals every dropped migration's generated queries; absent sqlc is
// a skip).
func proveCodegen(ctx context.Context, dir string, needTempl bool, stdout io.Writer) error {
	if !needTempl {
		return nil
	}
	runTempl := hasTemplTool(dir)
	if runTempl {
		fmt.Fprintln(stdout, "gogogo: prove: go tool templ generate …")
	}
	return runCodegenPair(ctx, dir, runTempl)
}

// runCodegenPair runs templ and sqlc concurrently when both apply. Their
// outputs are disjoint — templ writes *_templ.go beside each .templ, sqlc
// writes internal/db/sqlcgen — so no shared file is raced. At most two
// goroutines run, a failure cancels the sibling, and errors are reported in a
// fixed order (templ first) so output does not depend on which finished first.
func runCodegenPair(ctx context.Context, dir string, runTempl bool) error {
	if !runTempl {
		if _, err := proveSQLCRun(ctx, dir); err != nil {
			return &ExitError{code: 2, msg: fmt.Sprintf("sqlc generate failed (%v)", err)}
		}
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var mu sync.Mutex
	var templOut []byte
	var templErr, sqlcErr error
	var templReal, sqlcReal bool
	wg.Add(2)
	go func() {
		defer wg.Done()
		templOut, templErr = proveTemplRun(runCtx, dir)
		if templErr != nil {
			mu.Lock()
			if runCtx.Err() == nil {
				templReal = true
			}
			mu.Unlock()
			cancel()
		}
	}()
	go func() {
		defer wg.Done()
		if _, err := proveSQLCRun(runCtx, dir); err != nil {
			mu.Lock()
			if runCtx.Err() == nil {
				sqlcReal = true
			}
			mu.Unlock()
			sqlcErr = err
			cancel()
		}
	}()
	wg.Wait()
	// A derivative error from our own cancel must not mask the failure that
	// caused it: report a genuine failure, templ before sqlc.
	if templReal || (!sqlcReal && templErr != nil) {
		return &ExitError{code: 2, msg: fmt.Sprintf(
			"templ generate failed (%v):\n%s", templErr, tailLines(string(templOut), proofTemplTailLines))}
	}
	if sqlcErr != nil {
		return &ExitError{code: 2, msg: fmt.Sprintf("sqlc generate failed (%v)", sqlcErr)}
	}
	return nil
}

func hasTemplTool(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "go.mod")) //nolint:gosec // dir is the operator's checkout path
	if err != nil {
		return false
	}
	return strings.Contains(string(raw), "a-h/templ")
}

func runIn(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

// proveAPIRoutesDoc regenerates the generated docs in the target tree: the
// route inventory and the unit contract cards. Both are pinned by tests, so a
// removal that deletes a unit without regenerating them leaves CI red.
// It returns the regen error (callers decide warn-only vs fatal) after
// printing the WARN with the manual regen command, so no failure mode is
// silent. Shared with the preset composition gate, which proves it on
// copies.
func proveAPIRoutesDoc(ctx context.Context, dir string, stdout io.Writer) error {
	if out, err := runIn(ctx, dir, "go", testVerb, "./internal/capabilities/",
		"-run", "Test(ApiRoutes|CapabilityContracts)DocFresh", "-update", countOnceFlag); err != nil {
		fmt.Fprintf(stdout,
			"gogogo: WARN: generated docs regen failed (%v) — run "+
				"`go test ./internal/capabilities/ -run 'Test(ApiRoutes|CapabilityContracts)DocFresh' -update` manually:\n%s\n",
			err, tailLines(string(out), proofTidyTailLines))
		return err
	}
	return nil
}

func tailLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// UnitView is one installer unit for display (matrix, menus, docs).
type UnitView struct {
	ID      string
	Kind    string
	Summary string
}

// Units lists installer units in manifest order.
func Units() []UnitView {
	out := make([]UnitView, 0, len(builtinUnits))
	for _, u := range builtinUnits {
		m := u.meta()
		summary := u.id
		if s := unitOneLiner(u); s != u.id {
			summary = s
		}
		out = append(out, UnitView{ID: u.id, Kind: string(m.kind), Summary: summary})
	}
	return out
}

// flagGiven reports whether a flag was passed explicitly. Split out of
// loadOptions because the closure pushed that function over the gocyclo gate,
// and the distinction ("--dir was named" vs "the default") is what keeps
// --check-update from inventing a target directory.
func flagGiven(fs *flag.FlagSet, name string) bool {
	given := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			given = true
		}
	})
	return given
}
