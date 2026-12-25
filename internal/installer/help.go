// Installer CLI: compact help index and per-verb help.
//
// `gogogo help` (and `gogogo --help`) print a short index; `gogogo help <verb>`
// and `<verb> --help` print one verb's flags and examples. Help is resolved
// before any flag parser runs, so --help on a mutating verb never executes it.
package installer

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// PrintUsage is the compact index. Kept with the old signature so FlagSet
// Usage hooks and callers stay simple; the full reference moved to per-verb
// help (gogogo help <verb>).
func PrintUsage(w io.Writer, _ *flag.FlagSet) {
	printHelpIndex(w)
}

func printHelpIndex(w io.Writer) {
	fmt.Fprintf(w, "gogogo %s — scaffold and evolve a gogogo product.\n\n", Version)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  gogogo [flags]          scaffold a product (same as: gogogo help scaffold)")
	fmt.Fprintln(w, "  gogogo help [verb]      this index, or one verb's flags and examples")
	fmt.Fprintln(w, "  gogogo <verb> [flags]   a verb listed below")
	fmt.Fprintln(w, "\nVerbs:")
	for _, t := range helpTopics {
		if t.hidden || t.group != "" {
			continue
		}
		fmt.Fprintf(w, "  %-18s %s\n", t.title, t.summary)
	}
	fmt.Fprintln(w, "\nRecipe verbs: install, update, uninstall, status, outdated, list,")
	fmt.Fprintln(w, "  describe, source, receipts, check, test, enable, disable, invoke")
	fmt.Fprintln(w, "\nLean preset (core only; preview — switch --dry-run to --yes to apply):")
	fmt.Fprintln(w, "  "+leanStartCommand())
	fmt.Fprintln(w, "\nPer-verb help: gogogo help <verb>   (or: gogogo <verb> --help)")
	fmt.Fprintln(w, "  e.g. gogogo help scaffold · gogogo help recipe install · gogogo help build")
	fmt.Fprintln(w, "Global: --version prints the version; --check-update compares this binary")
	fmt.Fprintln(w, "  and the project base with the latest release (exit 3 = update exists).")
	fmt.Fprintln(w, "Exit codes: 0 ok/plan-only, 1 usage or apply error, 2 proof build failed,")
	fmt.Fprintln(w, "  3 update exists, 4 doctor check failed.")
	fmt.Fprintln(w, "Docs: docs/cli.md · MCP equivalent: gogogo-mcp --help")
}

func printVerbHelp(w io.Writer, key string) {
	for _, t := range helpTopics {
		if t.key != key {
			continue
		}
		fmt.Fprintf(w, "gogogo %s — %s\n\n%s\n", t.title, t.summary, t.usage)
		if strings.TrimSpace(t.body) != "" {
			fmt.Fprintf(w, "\n%s\n", strings.TrimRight(t.body, "\n"))
		}
		if key == verbBuild {
			printBuildGuidance(w)
		}
		return
	}
}

func runHelpCommand(args []string, stdout io.Writer) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		printHelpIndex(stdout)
		return nil
	}
	words := make([]string, 0, 2)
	for _, a := range args {
		if strings.HasPrefix(a, "-") || len(words) == 2 {
			break
		}
		words = append(words, a)
	}
	key, ok := resolveHelpKey(words)
	if !ok {
		return unknownHelpError(words)
	}
	if key == helpIndexKey {
		printHelpIndex(stdout)
		return nil
	}
	printVerbHelp(stdout, key)
	return nil
}

// handleHelpArgs intercepts `help`, `--help` and `-h` before any dispatch or
// flag parsing. It reports whether the request was help.
func handleHelpArgs(args []string, stdout io.Writer) (bool, error) {
	if len(args) == 0 {
		return false, nil
	}
	if args[0] == verbHelp {
		return true, runHelpCommand(args[1:], stdout)
	}
	if !hasHelpFlag(args) {
		return false, nil
	}
	if strings.HasPrefix(args[0], "-") {
		if hasScaffoldFlag(args) {
			printVerbHelp(stdout, intentScaffold)
			return true, nil
		}
		printHelpIndex(stdout)
		return true, nil
	}
	words := make([]string, 0, 2)
	for _, a := range args {
		if strings.HasPrefix(a, "-") || len(words) == 2 {
			break
		}
		words = append(words, a)
	}
	key, ok := resolveHelpKey(words)
	if !ok {
		return true, unknownHelpError(words)
	}
	printVerbHelp(stdout, key)
	return true, nil
}

func resolveHelpKey(words []string) (string, bool) {
	if len(words) == 0 {
		return helpIndexKey, true
	}
	first := words[0]
	switch first {
	case verbHelp:
		return helpIndexKey, true
	case intentScaffold, "default":
		return intentScaffold, true
	case "new":
		return helpTopicNewFeature, true
	case verbShape:
		return helpTopicShapeCheck, true
	case extRecipeKindName:
		if len(words) > 1 {
			sub := words[1]
			if sub == "show" {
				sub = "describe"
			}
			key := "recipe " + sub
			if helpTopicSet[key] {
				return key, true
			}
			return "", false
		}
		return extRecipeKindName, true
	}
	if helpTopicSet[first] {
		return first, true
	}
	return "", false
}

func unknownHelpError(words []string) error {
	name := strings.Join(words, " ")
	hint := "run: gogogo help"
	if len(words) > 0 && words[0] == extRecipeKindName {
		hint = "run: gogogo help recipe"
	}
	return &ExitError{code: 1, msg: fmt.Sprintf("unknown help topic %q — %s", name, hint)}
}

// hasHelpFlag finds a standalone -h/--help while skipping values of
// value-taking flags (so `--param title=--help` is payload, not help).
func hasHelpFlag(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return false
		}
		if a == "--help" || a == "-help" || a == "-h" {
			return true
		}
		if strings.HasPrefix(a, "-") && !strings.Contains(a, "=") &&
			!helpBoolFlags[strings.TrimLeft(a, "-")] {
			i++
		}
	}
	return false
}

var helpBoolFlags = map[string]bool{
	"no-tui": true, "yes": true, "dry-run": true, verbVerify: true,
	verbCheckUpdate: true, "run": true, "full": true, "json": true,
	verbCheck: true, "files": true, "quiet": true, "write": true,
	"race": true, verbList: true, "strict-locales": true, "strict-headless": true,
}

var helpScaffoldFlags = map[string]bool{
	"name": true, "owner": true, "no-tui": true, "dir": true, "yes": true,
	"dry-run": true, verbVerify: true, verbCheckUpdate: true, "run": true,
	"format": true, verbLocales: true, "recipes": true, "without": true, verbShape: true,
}

func hasScaffoldFlag(args []string) bool {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if helpScaffoldFlags[name] {
			return true
		}
	}
	return false
}
