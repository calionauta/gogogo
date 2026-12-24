// Installer engine: --without unit trimming and wiring helpers.
package installer

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/calionauta/gogogo/internal/capabilities"
	"github.com/calionauta/gogogo/internal/recipe"
)

const unitOfflineSync = "offline-sync"

var offlineSyncStaticFiles = []string{
	"web/resources/static/offline-policy.js",
	"web/resources/static/offline-views.js",
	"web/resources/static/offline-outbox.js",
}

var offlineSyncAssetLines = []string{
	"offline-policy.js",
	"offline-views.js",
	"offline-outbox.js",
}

var offlineSyncShellLines = []string{
	"@components.OfflineSyncScript(d.OfflineSync)",
	"@components.OfflineBanner(d.OfflineSync, d.Email)",
	"@components.OutboxRetireScript(d.OfflineSync)",
}

// validWithoutIDs returns every unit accepted by --without.
func validWithoutIDs() []string {
	out := make([]string, 0, len(builtinUnits)+1)
	for _, u := range builtinUnits {
		out = append(out, u.id)
	}
	out = append(out, unitOfflineSync)
	return out
}

// withoutUsage is the ids list shown in CLI help, the --without flag usage and
// the plan; it stays derived from the unit table so it cannot drift.
func withoutUsage() string { return strings.Join(validWithoutIDs(), ", ") }

func isValidWithoutID(id string) bool {
	if id == unitOfflineSync {
		return true
	}
	_, ok := builtinUnitByID(id)
	return ok
}

// builtinUnitForCap looks up a builtinUnit by its primary id OR any capability
// id it owns (e.g. "room" -> unitGoAkt, "chat" -> unitGenUI).
func builtinUnitForCap(id string) (builtinUnit, bool) {
	for _, u := range builtinUnits {
		if u.id == id || slices.Contains(u.caps(), id) {
			return u, true
		}
	}
	return builtinUnit{}, false
}

// applyReplaces rewrites r.old -> r.newStr inside every line matching
// r.matchSubstr. Missing target files are skipped cleanly.
func applyReplaces(tree *treeFS, u builtinUnit) error {
	for _, r := range u.replaces {
		if err := applyOneReplace(tree, u.id, r); err != nil {
			return err
		}
	}
	return nil
}

func applyOneReplace(tree *treeFS, unitID string, r fileReplace) error {
	path := filepath.Join(tree.root, filepath.FromSlash(r.path))
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("%s: read %s: %w", unitID, r.path, err)
	}
	lines := strings.Split(string(raw), "\n")
	changed := false
	for i, line := range lines {
		if strings.Contains(line, r.matchSubstr) && strings.Contains(line, r.old) {
			lines[i] = strings.Replace(line, r.old, r.newStr, 1)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if err := writeSourceLines(tree, path, lines); err != nil {
		return fmt.Errorf("%s: %w", unitID, err)
	}
	return nil
}

// collectMissingBundleImports marks bundled imports in internal/server/units.gen.go
// whose package directory no longer exists on disk (e.g. non-receipted units
// like config-view removed via --without).
func collectMissingBundleImports(root string, lines []string, removed map[string]bool) {
	mod, err := modulePath(root)
	if err != nil || mod == "" {
		return
	}
	tree, err := os.OpenRoot(root)
	if err != nil {
		return
	}
	defer func() { _ = tree.Close() }()
	prefix := mod + "/"
	for _, line := range lines {
		s := strings.TrimSpace(line)
		start := strings.IndexByte(s, '"')
		end := strings.LastIndexByte(s, '"')
		if start < 0 || end <= start {
			continue
		}
		imp := s[start+1 : end]
		if !strings.HasPrefix(imp, prefix) {
			continue
		}
		rel := strings.TrimPrefix(imp, prefix)
		if !strings.HasPrefix(rel, "features/") && !strings.HasPrefix(rel, "internal/") {
			continue
		}
		if _, statErr := tree.Stat(filepath.FromSlash(rel)); os.IsNotExist(statErr) {
			removed[rel] = true
		}
	}
}

// applyWithoutSelection validates --without unit IDs, enforces strict importer
// safety against surviving packages, and removes trimmed capabilities from plan.Keep.
func applyWithoutSelection(p *scaffoldPlan, opt options) error {
	rawIDs := splitIDs(opt.without)
	var ids []string
	if len(rawIDs) > 0 {
		seen := map[string]bool{}
		for _, id := range rawIDs {
			if !isValidWithoutID(id) {
				return fmt.Errorf("unknown --without unit %q (available: %s)",
					id, strings.Join(validWithoutIDs(), ", "))
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
	}
	p.Without = ids
	allIDs := mergeUnitIDs(ids, p.AutoDrop)
	if len(allIDs) == 0 {
		p.derive(opt.verify)
		return nil
	}

	if err := validateWithoutImporters(p, opt.dir, allIDs); err != nil {
		return err
	}
	p.withoutUnitIDs(withoutRemovedCapabilities(allIDs))
	p.derive(opt.verify)
	return nil
}

// droppedUnitIDs is every unit the apply removes: explicit --without plus the
// auto-drops that follow a dropped recipe.
func (p *scaffoldPlan) droppedUnitIDs() []string {
	return mergeUnitIDs(p.Without, p.AutoDrop)
}

func mergeUnitIDs(lists ...[]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, list := range lists {
		for _, id := range list {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	sort.Strings(out)
	return out
}

func validateWithoutImporters(p *scaffoldPlan, root string, ids []string) error {
	if root == "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	mod, err := modulePath(root)
	if err != nil || mod == "" {
		return err
	}
	skipPrefixes, skipFiles := withoutSkipSets(p, ids)
	byID := capabilities.ByID()
	for _, id := range ids {
		u, ok := builtinUnitByID(id)
		if !ok {
			continue
		}
		for _, capID := range u.caps() {
			c, cok := byID[capID]
			if !cok {
				continue
			}
			for _, dir := range c.Dirs {
				users, uerr := targetImporters(root, mod+"/"+dir, dir, skipPrefixes, skipFiles)
				if uerr != nil {
					return uerr
				}
				if len(users) > 0 {
					return fmt.Errorf("cannot remove %s (--without): %s is still imported by %s",
						id, dir, strings.Join(firstN(users, 3), ", "))
				}
			}
		}
	}
	return nil
}

func withoutSkipSets(p *scaffoldPlan, ids []string) (prefixes, files []string) {
	prefixes = append(prefixes, removedPrefixes(p.Shape)...)
	prefixes = append(prefixes, p.ShapeOrphans...)
	prefixes = append(prefixes, evolutionEntrypoints...)
	byID := capabilities.ByID()
	for _, r := range p.DropRecipes {
		prefixes = append(prefixes, "features/"+r)
		if u, ok := builtinUnitForCap(r); ok {
			for _, capID := range u.caps() {
				if c, cok := byID[capID]; cok {
					prefixes = append(prefixes, c.Dirs...)
					files = append(files, c.Files...)
				}
			}
		}
	}
	for _, id := range ids {
		u, ok := builtinUnitByID(id)
		if !ok {
			continue
		}
		for _, capID := range u.caps() {
			if c, cok := byID[capID]; cok {
				prefixes = append(prefixes, c.Dirs...)
				for _, f := range c.Files {
					// When todo is kept, todo/handlers/register.go stays (not deleted).
					if f == todoRegisterFile && !slices.Contains(p.DropRecipes, recipeTodo) {
						continue
					}
					files = append(files, f)
				}
			}
		}
		for target := range unitEditTargets(u) {
			if target == todoRegisterFile && !slices.Contains(p.DropRecipes, recipeTodo) {
				continue
			}
			files = append(files, target)
		}
	}
	return prefixes, files
}

func withoutRemovedCapabilities(ids []string) []string {
	var out []string
	for _, id := range ids {
		if id == unitOfflineSync {
			out = append(out, unitOfflineSync)
			continue
		}
		if u, ok := builtinUnitByID(id); ok {
			out = append(out, u.caps()...)
		}
	}
	return out
}

func pruneWithoutUnits(opt options, without []string, stdout io.Writer) error {
	for _, id := range without {
		if id == unitOfflineSync {
			if err := pruneOfflineSync(opt.dir, stdout); err != nil {
				return err
			}
			continue
		}
		u, ok := builtinUnitByID(id)
		if !ok {
			continue
		}
		if err := pruneOneBuiltinUnit(opt.dir, u, stdout); err != nil {
			return err
		}
	}
	return nil
}

func pruneOfflineSync(root string, stdout io.Writer) error {
	tree, err := openTree(root)
	if err != nil {
		return fmt.Errorf("scaffold: %w", err)
	}
	defer func() { _ = tree.Close() }()

	if err := dropLinesContaining(tree, "internal/components/assets.templ", offlineSyncAssetLines); err != nil {
		return fmt.Errorf("scaffold: offline-sync assets: %w", err)
	}
	if err := dropLinesContaining(tree, shellTempl, offlineSyncShellLines); err != nil {
		return fmt.Errorf("scaffold: offline-sync shell: %w", err)
	}
	for _, rel := range offlineSyncStaticFiles {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if rerr := tree.Remove(path); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
			return fmt.Errorf("scaffold: removing %s: %w", rel, rerr)
		}
	}
	if stdout != nil {
		fmt.Fprintln(stdout, "scaffold: removed unit offline-sync")
	}
	return nil
}

func pruneOneBuiltinUnit(root string, u builtinUnit, stdout io.Writer) error {
	if err := removeUnitReceipts(root, u); err != nil {
		return err
	}
	tree, err := openTree(root)
	if err != nil {
		return fmt.Errorf("scaffold: %w", err)
	}
	defer func() { _ = tree.Close() }()

	if err := applyDropEdits(tree, u); err != nil {
		return fmt.Errorf("scaffold: removing wiring of %s: %w", u.id, err)
	}
	if err := removeWithoutOwnedPaths(tree, root, u); err != nil {
		return fmt.Errorf("scaffold: %s: %w", u.id, err)
	}
	if err := removeOrphanedOwnedFiles(tree); err != nil {
		return fmt.Errorf("scaffold: %s: %w", u.id, err)
	}
	if _, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(recipeRegistrationFile))); statErr == nil {
		if err := regenerateRegistration(root); err != nil {
			return err
		}
	} else if !os.IsNotExist(statErr) {
		return statErr
	}
	if err := regenerateBundledUnits(root); err != nil {
		return err
	}
	if stdout != nil {
		fmt.Fprintf(stdout, "scaffold: removed unit %s\n", u.id)
	}
	return nil
}

func removeUnitReceipts(root string, u builtinUnit) error {
	for _, capID := range u.caps() {
		if _, err := os.Stat(filepath.Join(root, recipe.ReceiptPath(capID))); os.IsNotExist(err) {
			continue
		}
		r, err := recipe.LoadReceipt(root, capID)
		if err != nil {
			return fmt.Errorf("scaffold: reading receipt for %s: %w", capID, err)
		}
		if r.Removed != "" {
			continue
		}
		res, err := recipe.RemoveAll(root, r)
		if err != nil {
			return fmt.Errorf("scaffold: removing %s: %w", capID, err)
		}
		if _, err := removeDerived(root, capID, res.Removed, r, false); err != nil {
			return fmt.Errorf("scaffold: removing derived surfaces of %s: %w", capID, err)
		}
		if err := r.MarkRemoved(time.Now()); err != nil {
			return fmt.Errorf("scaffold: marking %s removed: %w", capID, err)
		}
		if err := recipe.SaveReceipt(root, r); err != nil {
			return fmt.Errorf("scaffold: writing receipt for %s: %w", capID, err)
		}
		removeEmptyFeatureDirs(root, capID)
	}
	return nil
}

func removeWithoutOwnedPaths(tree *treeFS, root string, u builtinUnit) error {
	byID := capabilities.ByID()
	editTargets := unitEditTargets(u)
	for _, capID := range u.caps() {
		_, _ = removeDomainCard(root, capID)
		c, ok := byID[capID]
		if !ok {
			continue
		}
		for _, dir := range c.Dirs {
			if err := tree.RemoveAll(filepath.Join(root, filepath.FromSlash(dir))); err != nil {
				return fmt.Errorf("removing %s: %w", dir, err)
			}
		}
		for _, f := range c.Files {
			if f == todoRegisterFile && editTargets[f] {
				continue
			}
			if err := tree.Remove(filepath.Join(root, filepath.FromSlash(f))); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("removing %s: %w", f, err)
			}
		}
	}
	return nil
}

func unitEditTargets(u builtinUnit) map[string]bool {
	out := map[string]bool{}
	for _, list := range [][]fileDrop{u.extraDrops, u.testDrops} {
		for _, d := range list {
			out[d.path] = true
		}
	}
	for _, s := range u.extraStrips {
		if s.path != "" {
			out[s.path] = true
		}
		for _, r := range s.rules {
			if r.path != "" {
				out[r.path] = true
			}
		}
	}
	for _, r := range u.replaces {
		out[r.path] = true
	}
	for _, r := range u.blockStrips {
		p := r.path
		if p == "" {
			p = chiGoFile
		}
		out[p] = true
	}
	for _, r := range u.mainStrips {
		p := r.path
		if p == "" {
			p = desktopWebMainFile
		}
		out[p] = true
	}
	if len(u.desktopDropLines) > 0 || len(u.desktopStrips) > 0 {
		out[desktopMainFile] = true
	}
	return out
}
