// Installer engine: advise routing (which command runs next)
package installer

import (
	"fmt"
	"slices"
	"strings"
)

// The routing intents. advise answers "which units fit a use case", but the
// question an agent usually receives is "what do I do now": keep this project
// current, port a capability into an app that already exists, restore a unit I
// trimmed, add a feature. Those are different commands, and naming the wrong
// one costs a refuse-and-retry cycle — which is why the answer carries an
// ordered route for the intent, and never a command that would refuse in the
// tree it just probed.
//
// The intent is an INPUT first (--intent / the MCP `intent` arg): the model
// knows what the user asked for better than any keyword list. Detection from
// the need text is the convenience path, and the answer always says which one
// it used, so "I detected update from the wording" is distinguishable from
// "you told me update".
const (
	intentNone       = ""
	intentUpdate     = "update"
	intentMigrateApp = "migrate-app"
	intentPort       = "port"
	intentNewFeature = "new-feature"
	intentScaffold   = "scaffold"
)

// intentNames is the accepted vocabulary, in the order --help prints it.
var intentNames = []string{intentUpdate, intentMigrateApp, intentPort, intentNewFeature, intentScaffold}

// intentSignals is the detection table: the FIRST intent with a hit wins, so
// the order is the tie-break when a need names two ("update my gogogo project"
// is an update, not a scaffold).
var intentSignals = []struct {
	intent  string
	signals []string
}{
	// Full-app migration phrases must match BEFORE single-word "migrate" in
	// intentUpdate so "migrate from Node/Express" routes to a clean scaffold +
	// slice build instead of `gogogo migrate`.
	{intentMigrateApp, []string{
		"migrate from", "rewrite from", "convert from", "replace existing", "strangler",
	}},
	// "behind"/"stale"/"current" are how people describe an update without
	// saying "update"; "migrate" is the command they half-remember; "up to
	// date" is the phrase, matched as a phrase.
	{intentUpdate, []string{
		"update", "upgrade", "behind", "stale", "outdated",
		verbMigrate, "sync", "current", "up to date", "out of date",
	}},
	// Porting is named by the TREE ("my existing app"), never by a capability
	// name, so the signal has to be the phrase people use for a codebase that
	// predates gogogo.
	{intentPort, []string{targetExisting, "brownfield", "adopt", "retrofit", "already"}},
	{intentNewFeature, []string{"feature", "slice", "endpoint"}},
	{intentScaffold, []string{intentScaffold, "greenfield", "template", "bootstrap", "start"}},
}

// validIntent reports whether want names a route.
func validIntent(want string) bool {
	return want == intentNone || slices.Contains(intentNames, want)
}

// resolveIntent picks the route and records where it came from: what the
// caller said ("given"), what the wording implies ("detected"), or — on a path
// that is not a gogogo checkout — porting ("default"), because that is the
// only route that can work there. The source is reported, so an agent can tell
// "the user said update" from "the words looked like update".
func resolveIntent(need, given, tree string) (intent, source string) {
	if given != "" {
		return given, "given"
	}
	if d := detectIntent(need); d != "" {
		return d, "detected"
	}
	if tree == treeNotCheckout {
		return intentPort, "default"
	}
	return intentNone, ""
}

// detectIntent classifies a need by its wording. Empty need means "nobody
// said", never "guess": guessing an intent from silence is how an agent gets
// sent to the wrong command with confidence.
//
// Single words go through wordHit (the same prefix rules presets use, which is
// what stops "back" from matching "backend"). Phrases go through the
// normalized need as substrings, exactly like the stdlib signals: "up to date"
// tokenizes to three words that must not match anything on their own.
func detectIntent(need string) string {
	if strings.TrimSpace(need) == "" {
		return intentNone
	}
	words := needWords(need)
	joined := needWordsJoined(need)
	for _, row := range intentSignals {
		for _, sig := range row.signals {
			if isPhrase(sig) {
				if strings.Contains(joined, sig) {
					return row.intent
				}
				continue
			}
			if wordHit(words, sig) {
				return row.intent
			}
		}
	}
	return intentNone
}

// isPhrase reports whether a signal must be matched as a phrase instead of a
// single word (the stdlib-signal rule, shared so the two tables cannot drift).
func isPhrase(sig string) bool {
	return strings.Contains(sig, " ") || strings.Contains(sig, "-")
}

// routeFor resolves the ordered steps for one intent in one probed tree.
//
// The tree decides which commands are LEGAL, not merely preferable: `add` and
// `new` refuse a non-checkout, `export` writes a scratch bundle and leaves the
// target alone. A route that names a command the tree would refuse is worse
// than no route, so every (intent, tree) pair below is one of the three states
// it can actually be in. dir is substituted into the command when the caller
// gave one, so the line is copy-pasteable instead of a template.
func routeFor(intent, tree, dir string) []adviseStep {
	where := dir
	if where == "" {
		where = "<dir>"
	}
	checkout := tree == treeCheckout || tree == treeUnknown
	switch intent {
	case intentUpdate:
		if tree == treeNotCheckout {
			return []adviseStep{{Why: "this path records no scaffolded-from: line, so there " +
				"is nothing to compare — a tree you ported into by hand has no base to be " +
				"behind. Note the upstream tag you copied from in your own README; " +
				"--check-update only speaks for a scaffolded checkout."}}
		}
		return []adviseStep{
			{
				Run: binName + " --check-update --dir " + where,
				Why: "read-only verdict on the tool AND the project; exit 3 means an " +
					"update exists, which is a verdict, not an error",
			},
			{
				Run: binName + " migrate --dir " + where,
				Why: "every release between the recorded base and the latest, plus the " +
					"curated notes and the gates",
			},
			{
				Run: "cd " + where + " && " + binName + " generate --check",
				Why: "after applying: is the generated output still in sync with its source",
			},
		}
	case intentMigrateApp:
		return migrateAppRoute(tree, dir)
	case intentPort:
		if !checkout {
			return portRoute()
		}
		return []adviseStep{
			{
				Run: binName + " export <unit> --dir " + where + " --to <scratch> --module <your-module>",
				Why: "export writes a scratch bundle (files) plus PORTING.md for the " +
					"unit and its dependency closure, and never touches --dir — the " +
					"hand-restore lines are listed verbatim in the bundle",
			},
			{
				Run: "cd " + where + " && " + binName + " generate --check",
				Why: "confirms generated output is in sync in the ported tree",
			},
		}
	case intentNewFeature:
		if !checkout {
			return []adviseStep{
				{Why: "new scaffolds INTO a gogogo checkout (it rewires the router and " +
					"the capability registry), so it refuses a foreign tree"},
				{
					Run: binName + " recipe source todo --dir <template>",
					Why: "READ the reference slice first: the whole file set, no receipt, " +
						"no copy. Adapt the pattern into your own packages",
				},
				{
					Run: binName + " export todo --dir <template> --to /tmp/port-todo",
					Why: "or take the port bundle with its measured wiring (routes, " +
						"imports to rewrite, what you write by hand) and a proof command",
				},
			}
		}
		return []adviseStep{
			{
				Run: binName + " recipe source todo --dir " + where,
				Why: "read the reference slice before writing one (a slice is consulted, " +
					"not installed: no receipt, no copy)",
			},
			{
				Run: binName + " new feature <name> --dir " + where + " --dry-run --format json",
				Why: "preview the plan: handler + page, wiring, capability unit, RBAC rows",
			},
			{
				Run: binName + " new feature <name> --dir " + where + " --yes",
				Why: "apply, then the built-in proof runs templ, docs, registry " +
					"conformance, flatdeps and the build",
			},
		}
	case intentScaffold:
		return scaffoldRoute()
	}
	return nil
}

// portRoute is the foreign-tree route: export handles every built-in unit;
// full core-stack adoption uses --intent migrate-app instead.
func portRoute() []adviseStep {
	return []adviseStep{
		{
			Run: exportCloneHint() + " && " + binName + " export <unit> --dir " +
				exportTemplateDir + " --to /tmp/port-<unit>",
			Why: "export copies OUT of a template checkout, so clone one first (depth 1, " +
				"seconds; skip the clone if you already have a checkout to point --dir at). " +
				"It exports one of the " + builtinUnitCountPhrase() + " (" + strings.Join(builtinUnitIDs(), ", ") + ") + wiring " +
				"into a scratch dir. Core infra (auth, queue, rbac, llm, ui, database) " +
				"is not exportable standalone — use --intent migrate-app to scaffold fresh",
		},
		{Why: "then docs/porting-into-an-existing-app.md — the wiring is yours to " +
			"write (chi mount, session check, module entry, RBAC row)"},
		{
			Run: "go build ./...",
			Why: "the proof is YOUR app's build, not the template's",
		},
	}
}

func migrateAppRoute(tree, dir string) []adviseStep {
	where := "<new-dir>"
	if dir != "" && tree == treeCheckout {
		where = dir
	}
	steps := []adviseStep{
		{Why: "freeze the legacy app as a read-only parity oracle " +
			"(record commit SHA, routes, auth rules, and realtime/job flows)"},
		{
			Run: binName + " --name <app> --owner <owner> --shape web --recipes none " +
				"--without dagnats,credits,sounds,search,perf,offline-sync --no-tui --dry-run --format json --dir " + where,
			Why: "preview a lean web scaffold without heavy servants; " +
				"apply with --yes after confirming name/owner/locales with the operator",
		},
	}
	if tree == treeNotCheckout {
		steps = append(steps, adviseStep{
			Why: "inside the newly scaffolded checkout, create domain slices (`new feature <domain>`) " +
				"and reuse core primitives: auth.GuestSession, rbac.RegisterPublicWrite, " +
				"ui.FocusShell, queue.SSEHub.NotifyDoc, and llm.NewRegistryFromConfig",
		})
	} else {
		steps = append(steps, adviseStep{
			Run: binName + " new feature <domain> --dir " + where + " --yes",
			Why: "add domain slices inside the scaffold, reusing core auth/GuestSession, " +
				"rbac/PublicWrite, ui.FocusShell, queue/NotifyDoc, and llm.Registry",
		})
	}
	steps = append(steps, adviseStep{
		Run: "go test -race ./...",
		Why: "verify parity against the legacy oracle, then run cutover",
	})
	return steps
}

// scaffoldRoute is the greenfield route, and the only one that rewrites a module
// path and creates a repository. It has four steps so that step 2 can be
// advice: an agent that jumps from the preview to the apply writes a project
// name, an owner and a locale set it invented into the module path, the
// repository and every import. The plan is the deliverable of that step, not a
// prelude to guessing.
func scaffoldRoute() []adviseStep {
	where := "<the path they chose>"
	name := "<the name they gave>"
	owner := "<the owner they gave>"
	return []adviseStep{
		{
			Run: binName + " --name " + name + " --owner " + owner +
				" --no-tui --dry-run --format json --dir " + where,
			Why: "preview the plan: every capability the scaffold ships, with its " +
				"removal class; nothing is written",
		},
		{
			// Advice only, no command, and it must stay that way: a route that
			// prints a command the operator would have to correct is worse than
			// no route. A static or landing page is another tool either way —
			// GET / redirects a guest to /login and no marketing page ships.
			Why: "ASK THE USER before applying: the project name, the GitHub " +
				"owner, the target directory, the shape and the languages " +
				"(" + binName + " locales --set). Quote the slices this plan drops " +
				"and the ones it keeps. Never apply on your own.",
		},
		{
			Run: binName + " --name " + name + " --owner " + owner +
				" --no-tui --yes --dir " + where,
			Why: "apply: clone, rename, tidy, build proof — only with the values " +
				"the user just gave",
		},
		{
			Run: binName + " recipe uninstall <id> --dir " + where + " --yes",
			Why: "remove a feature you do not want, once the tree exists — the " +
				"receipt decides what is safe to delete",
		},
	}
}

// builtinUnitCountPhrase names the exportable unit count from the unit table
// itself, so adding a unit cannot leave the advice quoting a stale number.
func builtinUnitCountPhrase() string {
	return fmt.Sprintf("%d built-in units", len(builtinUnits))
}

func builtinUnitIDs() []string {
	out := make([]string, 0, len(builtinUnits))
	for _, u := range builtinUnits {
		out = append(out, u.id)
	}
	return out
}
