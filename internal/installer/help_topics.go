// Installer CLI: the per-verb help pages behind `gogogo help <verb>`.
package installer

type helpTopic struct {
	key     string
	title   string
	summary string
	usage   string
	body    string
	group   string
	hidden  bool
}

const helpTopicCapacity = 32

var helpTopics = func() []helpTopic {
	all := make([]helpTopic, 0, helpTopicCapacity)
	all = append(all, []helpTopic{
		{
			key:     intentScaffold,
			title:   intentScaffold,
			summary: "scaffold a product from the template (default when no verb is given)",
			usage:   "gogogo --name <name> [--owner <org>] --no-tui --yes [flags]",
			body: `Scaffolds a new checkout: clones the template when --dir is missing, drops
unselected demo slices, renames the module/binary, applies --shape, writes
AGENTS.md, and proves the build.

Examples:
  gogogo                                          interactive (humans)
  gogogo --name my-app --owner myorg --no-tui --yes --dir ./my-app
  gogogo --name my-app --no-tui --dry-run --format json --dir ./my-app
  gogogo --name my-app --no-tui --yes --verify --dir ./my-app
  ` + leanStartCommand() + `   (lean preset: core only)

Flags:
  --name <name>       new project name (required with --no-tui)
  --owner <org>       GitHub owner/org for the module path (default calionauta)
  --no-tui            non-interactive mode
  --dir <dir>         target checkout directory (default ./<name>)
  --yes               apply without asking (agents: always pin this)
  --dry-run           print the plan and stop; changes nothing
  --verify            also run the generated tree's full gate suite
  --run               hand over to make dev after the proof (terminal; humans only)
  --check-update      compare this binary and the project base with latest (exit 3 = update exists)
  --format text|json  plan format (default text)
  --locales <tags>    languages to ship, comma-separated (e.g. en-US,pt-BR)
  --recipes none|all|<ids>  demo slices to keep (default none; read one with: gogogo recipe source <id>)
  --without <ids>     optional units to trim, comma-separated: ` + withoutUsage() + `
                      core units are never removed (see: gogogo advise)
  --shape full|web|api|desktop|gui|mobile  entrypoints the tree ships

Shapes: full (every target); web (cmd/web only); api (cmd/web, no other
target); desktop (cmd/desktop + cmd/web); gui (cmd/gui only); mobile
(cmd/mobile + cmd/web). A shape prunes entrypoints; it never changes what a
page shows.

Agent contract: --format json emits stable field names. --dry-run prints the
plan; apply prints one envelope {plan, receipt, buildOk, buildError, next}.
A fast scaffold defers tree gates; finish them with: gogogo verify --dir <tree>
Exit codes: 0 ok/plan-only, 1 usage or apply error, 2 proof build failed,
3 update exists (--check-update only).`,
		},
		{
			key:     helpTopicNewFeature,
			title:   helpTopicNewFeature,
			summary: "scaffold one feature slice inside an existing checkout",
			usage:   "gogogo new feature <name> [--dir <proj>] [--dry-run] [--yes] [--format text|json]",
			body: `Writes handler + page, a receipt, locale catalogs for the product's language
set, wiring, a capability unit and RBAC rows, then proves templ, docs, gates
and build. The leading word "feature" is optional (gogogo new reports works).

Flags:
  --dir <proj>        project checkout (default .)
  --dry-run           print the plan and stop; changes nothing
  --yes               apply without asking (agents: always pin this)
  --format text|json  plan format (default text)

Example:
  gogogo new feature reports --dir ./my-app --yes`,
		},
		{
			key:     extRecipeKindName,
			title:   extRecipeKindName,
			summary: "install, inspect and remove reusable recipe slices",
			usage:   "gogogo recipe <verb> [flags]",
			body: `Lifecycle verbs (some mutate only with --yes):
  install <dir>       install a recipe bundle or catalog entry into a checkout
  update <dir>        update an installed recipe from a bundle or catalog entry
  uninstall <id>      remove pristine files of one installed recipe
  enable <id>         enable a recipe's durable runtime switch
  disable <id>        disable a recipe without uninstalling it

Inspection and discovery verbs (read-only unless noted):
  status [id]         pristine vs edited files and drift report
  outdated [id]       version verdict against the reviewed catalog (exit 3 = behind)
  list                discover built-in and installed recipes
  describe <id>       full declaration, verbs, metrics and params (alias: show)
  source <id>         read a recipe's code without installing it
  receipts            verify declared hashes (--write re-hashes stale lines)
  check [id]          evaluate health, locales and headless surface
  test [id]           run the tests one recipe owns
  invoke <id> <verb>  call a declared verb against a running server (loopback)

Per-verb help: gogogo help recipe <verb>   (or: gogogo recipe <verb> --help)`,
		},
		{
			key:     verbAdvise,
			title:   verbAdvise,
			summary: "opinions, not changes: which units/routes fit a need (read-only)",
			usage:   "gogogo advise --need <use-case> [--intent <goal>] [--dir <tree>] [--full] [--format text|json]",
			body: `Preset-first: a matching --need returns that preset's keep/remove units
only; zero match returns the closest presets plus a slim capability index.
An empty --need or --full returns the whole map (rules, removal path, off
switch and owned dirs). --intent (update|migrate-app|port|new-feature|scaffold)
prints the ordered commands for that goal; omitted, it is inferred from --need.
A --dir that is not a gogogo checkout answers with the copy surface and the
export route.

Flags:
  --need <text>       use-case in a few words (empty lists every preset)
  --intent <goal>     update|migrate-app|port|new-feature|scaffold
  --dir <tree>        optional path to inspect (may be a foreign tree)
  --full              opt in to the full map
  --format text|json  output format (default text)

Examples:
  gogogo advise --need "offline-first todo with AI" --format json
  gogogo advise --intent update --dir ./my-app`,
		},
		{
			key:     verbProfile,
			title:   verbProfile,
			summary: "measure what a checkout already has (read-only)",
			usage:   "gogogo profile --dir <tree> [--format text|json]",
			body: `Scans go.mod, migrations/*.sql, *.templ, recipe receipts and the registry's
owned paths, then reports one state per capability: present, partial, trimmed
(recorded in AGENTS.md), absent, or unmeasured, with the dependsOn neighbours
still missing. On a gogogo tree, next names units whose dependencies are present.

Flags:
  --dir <tree>        tree to profile (required)
  --format text|json  output format (default text)

Example:
  gogogo profile --dir ./my-app --format json`,
		},
		{
			key:     extExportAction,
			title:   extExportAction,
			summary: "port one unit into a non-gogogo app (read-only bundle + PORTING.md)",
			usage:   "gogogo export <unit> --dir <pristine-template> --to <scratch> [--module <module>] [--format text|json]",
			body: `Copies the unit's owned files into <scratch> and writes PORTING.md
(routes it registers, imports to rewrite, what you write by hand, the proof).
Nothing in --dir changes, nothing outside --to changes.

Flags:
  --dir <tree>        pristine template checkout to copy FROM (required)
  --to <scratch>      scratch directory to write INTO (required; empty or absent)
  --module <path>     your project's module path, filled into the import rewrite
  --format text|json  output format (default text)

Example:
  gogogo export whiteboard --dir ~/gogogo --to /tmp/port-whiteboard --module example.com/my-app`,
		},
		{
			key:     generateCommand,
			title:   generateCommand,
			summary: "deterministic codegen: templ, sqlc, css and docs (CI: --check)",
			usage:   "gogogo generate [--check] [--json] [--only templ,sqlc,css,docs]",
			body: `Regenerates deterministic outputs. --check is the CI gate: it rewrites
nothing and exits 1 when generated files differ (git diff). No LLM in the path.

Flags:
  --check             fail on drift (CI); leaves files untouched
  --json              machine-readable result
  --only <list>       comma-separated subset: templ,sqlc,css,docs

Examples:
  gogogo generate
  gogogo generate --check`,
		},
		{
			key:     verbDoctor,
			title:   verbDoctor,
			summary: "read-only preflight checks for agents and CI",
			usage:   "gogogo doctor [--json] [--only <id>]",
			body: `Checks host tools and tree health: go version, toolchain pin, code-nav tools,
sqlc/docker, desktop/mobile SDKs, secrets, host capacity, registry freshness
and generate drift. Read-only. Exit 0 ok, exit 4 when a check fails.

Flags:
  --json              machine-readable JSON
  --only <id>         run only this check id (repeat via comma)

Example:
  gogogo doctor --json`,
		},
		{
			key:     verbMigrate,
			title:   verbMigrate,
			summary: "read-only: releases between your base and latest, plus proof gates",
			usage: "gogogo migrate [--dir <proj>] [--from <tag>] [--to <tag>] [--files] " +
				"[--changelog <path>] [--notes <path>] [--format text|json]",
			body: `Prints every release between the project's recorded base and the target,
and the gates that prove a migrated tree conforms. There is no --apply; the
template never merges into your tree.

Flags:
  --dir <proj>        project checkout to read the base marker from (default .)
  --from <tag>        base revision to start after (default: recorded base)
  --to <tag>          newest revision to include (default: latest release)
  --files             list upstream-changed files labelled by capability and kept unit
  --changelog <path>  read the changelog from a file instead of the network
  --notes <path>      read the migration notes from a file instead of the network
  --format text|json  output format (default text)

Examples:
  gogogo migrate --dir ./my-app
  gogogo migrate --from v0.50.0 --to v0.53.0 --format json
  gogogo migrate --dir . --files`,
		},
		{
			key:     verbLocales,
			title:   verbLocales,
			summary: "read or write the product's language set (locales.yml)",
			usage:   "gogogo locales [--set en-US,pt-BR,es] [--dir <proj>] [--format text|json]",
			body: `Without --set: prints what the tree ships and names the source
(locales.yml -> SUPPORTED_LOCALES -> template default).
With --set: records locales.yml and seeds missing internal/i18n/locale/<tag>.json
catalogs (short en is recorded as en-US).

Flags:
  --set <tags>        comma-separated locale tags to record
  --dir <proj>        checkout to read or write (default .)
  --format text|json  output format (default text)

Examples:
  gogogo locales
  gogogo locales --set en-US,pt-BR`,
		},
		{
			key:     verbVerify,
			title:   verbVerify,
			summary: "finish the gates a fast scaffold defers on an existing checkout",
			usage:   "gogogo verify --dir <proj>",
			body: `Refreshes derived files invalidated by trim/rename (receipt hashes, generated
docs, accepted-surface allowlists, css), then proves the tree passes check-docs,
check-surface, check-recipes, check-locales, the capabilities tests and
generate --check. Refuses a tree without cmd/check-shape.

Flags:
  --dir <proj>        checkout to verify (required)

Example:
  gogogo verify --dir ./my-app`,
		},
		{
			key:     helpTopicShapeCheck,
			title:   helpTopicShapeCheck,
			summary: "prove .gogogo/shape.yml agrees with the tree",
			usage:   "gogogo shape check [--dir <proj>] [--quiet]",
			body: `Checks the app-shape record: a known shape, every kept entrypoint a
package main that exists, every removed path gone. Text-only; CI builds the
declared entrypoints. Same rules as make check-shape.

Flags:
  --dir <proj>        tree to check (default .)
  --quiet             print only failures

Example:
  gogogo shape check --dir ./my-app`,
		},
	}...)
	all = append(all, recipeHelpTopics...)
	all = append(all, []helpTopic{
		{
			key:     verbHelp,
			title:   verbHelp,
			summary: "compact index or per-verb help",
			usage:   "gogogo help [verb]",
			hidden:  true,
			body: `gogogo help                prints the compact index
gogogo help <verb>         prints one verb's flags and examples
gogogo <verb> --help       same as gogogo help <verb>, never runs the command
gogogo help recipe <verb>  one recipe subverb (install, status, source, ...)

An unknown verb exits non-zero with a hint naming gogogo help.`,
		},
		{
			key:     verbBuild,
			title:   verbBuild,
			summary: "native build targets: desktop, gui, mobile and mygo prerequisites",
			usage:   "gogogo help build",
			hidden:  true,
			group:   "meta",
		},
		{
			key:     verbCheckUpdate,
			title:   verbCheckUpdate,
			summary: "compare this binary and the project base with the latest release",
			usage:   "gogogo --check-update [--dir <proj>] [--format text|json]",
			hidden:  true,
			group:   "meta",
			body: `Read-only: compares the binary AND the revision your AGENTS.md records
(scaffolded-from:) against the latest release. Exit 3 means an update exists;
exit 0 covers nothing to do and could not check. Never runs on its own.

Example:
  gogogo --check-update --dir ./my-app`,
		},
	}...)
	return all
}()

var helpTopicSet = func() map[string]bool {
	set := make(map[string]bool, len(helpTopics))
	for _, t := range helpTopics {
		set[t.key] = true
	}
	return set
}()
