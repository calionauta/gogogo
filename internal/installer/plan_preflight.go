package installer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
)

// targetDirState is the one-file preflight an agent needs before apply: the
// directory may already exist as an empty bb-created target, or carry a tree.
func targetDirState(dir string) string {
	if dir == "" {
		return "missing"
	}
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "missing"
	}
	if err != nil {
		return "unreadable"
	}
	if !info.IsDir() {
		return "not-a-directory"
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "unreadable"
	}
	if len(entries) == 0 {
		return "empty"
	}
	return targetExisting
}

func annotatePlanPreflight(p *scaffoldPlan, opt options) {
	raw := splitIDs(opt.without)
	seen := map[string]bool{}
	for _, id := range raw {
		if seen[id] {
			p.Warnings = append(p.Warnings,
				fmt.Sprintf("duplicate --without id %q is ignored", id))
			continue
		}
		seen[id] = true
		if slices.Contains(p.DropRecipes, id) {
			p.Warnings = append(p.Warnings, fmt.Sprintf(
				"--without %s is already dropped by --recipes %s; remove it from --without",
				id, p.Recipes))
		}
	}
	if p.TargetDirState == targetExisting {
		p.Warnings = append(p.Warnings,
			"target dir exists with files: clone is skipped and the tree is rewritten in place")
	}
	if p.TargetDirState == "empty" {
		p.Warnings = append(p.Warnings,
			"target dir exists and is empty: the clone writes into it (no need to rmdir first)")
	}
	p.derive(opt.verify)
}
