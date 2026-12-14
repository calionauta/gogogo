// Installer CLI: `recipe uninstall` argument parsing and the small line edits
// its wiring pass does.
package installer

import (
	"flag"
	"io"
	"strings"
)

// dropNolintAbove removes the `//nolint:` comment lines attached to the line
// about to be dropped: gofmt hoists a trailing directive onto its own line, so
// an entry removed from a list leaves its suppression behind and `nolintlint`
// fails the tree on a directive that no longer applies.
func dropNolintAbove(out []string) []string {
	for len(out) > 0 && strings.HasPrefix(strings.TrimSpace(out[len(out)-1]), "//nolint:") {
		out = out[:len(out)-1]
	}
	return out
}

// blockEntryEnd returns the closing line of the multi-line entry that starts at
// i when that entry names id, or -1. Keeping the scan here leaves the caller a
// loop with one branch instead of a nested one.
func blockEntryEnd(lines []string, i int, id string) int {
	end := i + 1
	for end < len(lines) && !strings.HasSuffix(strings.TrimSpace(lines[end]), "},") {
		end++
	}
	block := strings.Join(lines[i:min(end+1, len(lines))], "\n")
	if strings.Contains(block, `ID:        "`+id+`",`) || strings.Contains(block, `ID: "`+id+`",`) {
		return end
	}
	return -1
}

// dropMapKey removes one `"id": true` pair from a one-line map literal and
// keeps the DECLARATION: deleting `var viewerModules = map[string]bool{...}`
// when its last entry goes leaves every reader of the map undefined, which is a
// compile error introduced by a removal that was supposed to delete a link.
// An empty map is the honest result.
func dropMapKey(line, id string) (string, bool) {
	const marker = "map[string]bool{"
	open := strings.Index(line, marker)
	closeIdx := strings.LastIndex(line, "}")
	if open < 0 || closeIdx < open {
		return line, false
	}
	var keep []string
	removed := false
	for part := range strings.SplitSeq(line[open+len(marker):closeIdx], ",") {
		entry := strings.TrimSpace(part)
		if entry == "" {
			continue
		}
		key, _, ok := strings.Cut(entry, ":")
		if ok && strings.Trim(strings.TrimSpace(key), `"`) == id {
			removed = true
			continue
		}
		keep = append(keep, entry)
	}
	if !removed {
		return line, false
	}
	return line[:open] + marker + strings.Join(keep, ", ") + "}" + line[closeIdx+1:], true
}

// parseRecipeUninstallArgs accepts the id before or after the flags.
func parseRecipeUninstallArgs(args []string) (recipeUninstallArgs, error) {
	opt := recipeUninstallArgs{}
	fs := flag.NewFlagSet("recipe uninstall", flag.ContinueOnError)
	fs.StringVar(&opt.dir, "dir", ".", "checkout to uninstall from")
	fs.BoolVar(&opt.yes, "yes", false, "apply the removal (without it the command prints and changes nothing)")
	fs.SetOutput(io.Discard)

	rest := args
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		opt.id = rest[0]
		rest = rest[1:]
	}
	if err := fs.Parse(rest); err != nil {
		return opt, &ExitError{code: 1, msg: "recipe uninstall: " + err.Error()}
	}
	if opt.id == "" && fs.NArg() > 0 {
		opt.id = fs.Arg(0)
	}
	if opt.id == "" {
		return opt, &ExitError{code: 1, msg: "recipe uninstall needs a recipe id " +
			"(`recipe uninstall timer`); `recipe status` lists what is installed"}
	}
	if fs.NArg() > 1 {
		return opt, &ExitError{code: 1, msg: "recipe uninstall takes one recipe id"}
	}
	return opt, nil
}
