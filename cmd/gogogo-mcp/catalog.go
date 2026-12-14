package main

import "github.com/modelcontextprotocol/go-sdk/mcp"

// toolCatalog is the served surface AND the description of it. The runtime
// description is what an agent reads at call time; `params` and `effect` are
// what the documentation tables carry.
//
// The three facts live together on purpose. A tool whose params mention
// `confirm` mutates the tree, and a tool whose effect says it mutates takes
// that confirmation: the catalog test pins the pairing, so the safety column
// in the docs cannot drift away from the guard in the code. The tables in
// docs/mcp.md and cmd/gogogo-mcp/README.md are generated from this file, so a
// description that changes here cannot leave the prose behind.
// literal (cmd/check-docs refuses a const here); the identical string is the
// point — seven mutating tools carry one safety sentence.
//
//nolint:goconst // the effect column is DATA the docs generator reads as a
var toolCatalog = []toolDef{
	{
		name: "capabilities_list",
		desc: "Registry JSON: every template capability with id, kind, summary, and off-switch. Without `dir` " +
			"it is the registry only, so it answers from anywhere. Pass `dir` (a gogogo checkout) and each " +
			"feature also carries `owns` — the one-line boundary from its docs/domain card, so a client " +
			"choosing a unit sees what the slice is for, not just its id. Use it to look up an id or " +
			"off-switch; use advise_stack to decide WHICH ones apply.",
		params: "`dir?`",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleCapabilitiesList) },
	},
	{
		name: "build_prerequisites",
		desc: "Read-only: how to build the desktop shell or the Android target on this " +
			"host. Pass `platform` desktop|mobile (empty returns both). Covers " +
			"prerequisites, the build/smoke commands, the Android driver swap " +
			"(tursogo -> ncruces) and the mobile limits. Same text as `gogogo --help`.",
		params: "`platform?`",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleBuildPrerequisites) },
	},
	{
		name: "sync_prerequisites",
		desc: "Read-only: what a desktop build needs to sync with a server (a reachable " +
			"NATS leaf listener, NATS_TOKEN, CLOUD_SYNC_URL, account identity, a " +
			"private overlay first). Same guidance as `gogogo --help`; the normative " +
			"recipe is docs/desktop-mobile.md#cloud-sync. Takes no arguments and " +
			"changes nothing.",
		params: "—",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleSyncPrerequisites) },
	},
	{
		name: "version_status",
		desc: "Read-only version check: compares this tool AND the project's recorded " +
			"template revision (the scaffolded-from: line in its AGENTS.md) against " +
			"the latest release. Pass `dir` to get the project half — without it, only " +
			"the tool is compared, which reports a months-old tree as current. An " +
			"update existing is a VERDICT, not a failure. Never runs on its own: nothing " +
			"here phones home unless you call it. To see what actually changed, use " +
			"CLI `gogogo migrate`.",
		params: "`dir?`, `format?`",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleVersionStatus) },
	},
	{
		name: "scaffold_plan",
		desc: "Preview scaffolding a checkout (validates name and owner, shows the " +
			"plan envelope). Changes nothing. `recipes` (none|all|<ids>) names the demo " +
			"slices to keep (default none; non-kept demos are removed unless surviving code " +
			"imports them). `without` names comma-separated optional units to trim " +
			"(dagnats,goakt,whiteboard,config-view,credits,sounds,genui,review,search,perf,offline-sync). " +
			"Read a slice with recipe_source; copy one with recipe_install. " +
			"Requires a gogogo checkout at `dir` unless it does not exist yet (then it " +
			"previews the clone) — on an unrelated project it cannot preview anything, " +
			"so call advise_stack for guidance instead. `shape` prunes entrypoints " +
			"(web/api/desktop/gui/mobile); `full` keeps every target.",
		params: "`name`, `owner?`, `dir?`, `format?`, `shape?`, `recipes?`, `without?`",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleScaffoldPlan) },
	},
	{
		name: "scaffold_apply",
		desc: "Scaffold a checkout (drop unkept demo slices and `without` units, " +
			"rename, apply the shape, prove with templ/tidy/build). Requires confirm:true. " +
			"Mutates the target tree; " +
			"only for a gogogo checkout or a path to scaffold into.",
		params: "`name`, `owner?`, `dir?`, `format?`, `shape?`, `recipes?`, `without?`, `confirm: true`",
		effect: "Yes (`confirm:true`)",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleScaffoldApply) },
	},
	{
		name: "migrate_plan",
		desc: "Read-only migration list: every release between the project's recorded " +
			"base revision (the scaffolded-from: line in its AGENTS.md) and the latest, " +
			"plus the gates that prove a migrated tree conforms. This is the AI-readable " +
			"diff between 'the template you copied' and 'the template now' — apply it " +
			"deliberately; nothing here edits the tree. CLI equivalent: `gogogo migrate`.",
		params: "`from?`, `to?`, `dir?`, `changelog?`, `files?`, `format?`",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleMigratePlan) },
	},
	{
		name: "export_unit",
		desc: "Read-only PORT BUNDLE for a tree that is not a gogogo checkout " +
			"(a tree this build does not scaffold): copies the unit's owned files " +
			"into the scratch `to` directory and writes PORTING.md with the measured " +
			"wiring — routes it registers, imports to rewrite, what YOU must write " +
			"by hand — plus the proof commands. Changes nothing in `dir` and nothing " +
			"outside `to`; apply it deliberately, it is a copy and not an installer.",
		params: "`unit`, `dir`, `to`, `module?`, `format?`",
		effect: "Only writes `to`",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleExportUnit) },
	},
	{
		name: "new_feature",
		desc: "Scaffold one new feature inside a gogogo checkout: handler + page, " +
			"composition-root wiring, capability unit, RBAC rows, then templ generate, " +
			"generated docs, registry conformance, check-flatdeps and a build proof. Requires " +
			"confirm:true (or dryRun:true to preview). Needs `dir` (a scaffolded " +
			"checkout) and `name` (kebab-case, unused).",
		params: "`name`, `dir`, `confirm: true`, `dryRun?`",
		effect: "Yes (`confirm:true`)",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleNewFeature) },
	},
	{
		name: "locales",
		desc: "READ or RECORD the languages this product ships. Without `set` it answers what the tree " +
			"declares (locales.yml, else SUPPORTED_LOCALES, else the template set) and names the source. " +
			"With `set` it writes the tracked record and prints it — ask the operator once, before " +
			"scaffolding features or checking recipes, because `recipe check` and `new feature` grade " +
			"against this answer. Every product ships English; anything else is the operator's call.",
		params: "`dir?`, `set?`, `confirm: true`, `format?`",
		effect: "Only with `set`, needs `confirm`",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleLocales) },
	},
	{
		name: "recipe_source",
		desc: "READ a recipe's code without installing it: the receipt's file set (or a catalog entry, " +
			"or --src bundle) printed file by file, plus whether each still matches the reviewed bytes. " +
			"Use this to adapt a slice into your own feature; use recipe_install only when the operator " +
			"wants the copy owned (receipt + update debt). Changes nothing, anywhere.",
		params: "`id`, `dir?`, `version?`, `file?`, `src?`, `format?`",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeSource) },
	},
	{
		name: "recipe_receipts",
		desc: "Do every recipe's declared hashes still describe the tree? Reports per-recipe stale paths; `write` " +
			"re-hashes in place (the fix). Not the same question as recipe_status: `modified` is a fork's edit and " +
			"is fine, but a receipt that no longer matches breaks install, `--recipes` pruning and `recipe test`'s " +
			"package scope — all of which read the hash. Runs in `make check-recipes`.",
		params: "`dir?`, `write?`, `confirm: true`, `format?`",
		effect: "Only with `write`, needs `confirm`",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeReceipts) },
	},
	{
		name: "recipe_install",
		desc: "Install a recipe package (tree plus .recipe.yml) into a gogogo checkout: copy, " +
			"receipt, generated registration, schema/policy/codegen and proof. Mutates the target directory. " +
			"Requires confirm:true plus src (recipe directory or id) and dir; use dryRun:true to preview. " +
			"For a catalog entry, also provide entry and the pristine contents directory.",
		params: "`src`, `dir`, `confirm: true`, `dryRun?`, `entry?`, `format?`",
		effect: "Yes (`confirm:true`)",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeInstall) },
	},
	{
		name: "recipe_update",
		desc: "Update an already-installed recipe from a recipe directory or catalog entry. Same guards as recipe_install: " +
			"requires confirm:true (or dryRun:true to preview), plus src and dir.",
		params: "`src`, `dir`, `confirm: true`, `dryRun?`, `entry?`, `format?`",
		effect: "Yes (`confirm:true`)",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeUpdate) },
	},
	{
		name: "recipe_uninstall",
		desc: "Uninstall one installed recipe by id: removes only pristine files, keeps edited or derived state, " +
			"updates registration/policy/schema surfaces and marks the receipt removed. Requires confirm:true; " +
			"without it returns the removal plan.",
		params: "`id`, `dir`, `confirm: true`, `format?`",
		effect: "Yes (`confirm:true`)",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeUninstall) },
	},
	{
		name: "recipe_enable",
		desc: "Enable one installed recipe's durable runtime switch (recipe_state). The code stays in the tree; " +
			"the next boot mounts its routes and starts its workers. Requires confirm:true.",
		params: "`id`, `dir`, `confirm: true`, `db?`, `format?`",
		effect: "Yes (`confirm:true`)",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeEnable) },
	},
	{
		name: "recipe_disable",
		desc: "Disable one installed recipe's durable runtime switch (recipe_state) without uninstalling it. " +
			"The code and its data stay; the next boot skips its routes and workers. Requires confirm:true.",
		params: "`id`, `dir`, `confirm: true`, `db?`, `format?`",
		effect: "Yes (`confirm:true`)",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeDisable) },
	},
	{
		name: "recipe_status",
		desc: "Read-only recipe drift report: pristine vs edited copy, generated/schema/policy state, or one recipe by id. " +
			"Changes nothing and needs no confirmation.",
		params: "`dir`, `id?`, `catalog?`, `format?`",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeStatus) },
	},
	{
		name:   "recipe_outdated",
		desc:   "Read-only recipe version check: compares each installed recipe's recorded version against the latest catalog version (catalog/<id>/<version>.yaml, default <dir>/catalog). A recipe behind the latest is a verdict, not an error; receipts without a version or recipes without a catalog entry report unknown.",
		params: "`dir`, `id?`, `catalog?`, `format?`",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeOutdated) },
	},
	{
		name: "recipe_list",
		desc: "Read-only recipe discovery: every built-in capability plus every user-installed recipe, with " +
			"origin, kind, summary, installed/removed state and the invocable verbs. Dynamic: an install " +
			"appears here without a help edit. Changes nothing.",
		params: "`dir?`, `format?`",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeList) },
	},
	{
		name: "recipe_describe",
		desc: "Describe one recipe by id: kind, origin, summary, registration surface, dependencies, " +
			"invocable verbs with a description, per-param help, and the metrics it already " +
			"declares (activity counts and outcome ratios with their counterMetrics). Read this before recipe_invoke so you choose " +
			"a verb the recipe actually declares, and before proposing instrumentation so you extend an " +
			"existing count instead of inventing a second one. Changes nothing.",
		params: "`id`, `dir?`, `format?`",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeDescribe) },
	},
	{
		name: "recipe_check",
		desc: "Read-only recipe evaluator: the report `gogogo recipe check` prints — healthy flag, score, errors, " +
			"warnings, suggestions, complexity, the declared metrics/panel cross-check, the derived test " +
			"inventory and the headless-surface warnings. A blocked recipe comes back as a failed call " +
			"carrying the report: the verdict is the point, and the transcript says why. Omit `id` to check " +
			"every installed recipe. Changes nothing.",
		params: "`id?`, `dir`, `format?`",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeCheck) },
	},
	{
		name: "recipe_test",
		desc: "Run the tests ONE recipe owns, with the package scope derived from its receipt (Files + Register), " +
			"through the module's own `go test`: the same run as `gogogo recipe test`. `noRace` is the fast " +
			"TDD loop, `run` selects one test by name, `list` prints the derived packages instead of running " +
			"them. A recipe that ships no test file fails the run. Runs the toolchain in the target checkout, " +
			"so it needs Go on PATH; the CLI equivalent is `gogogo recipe test`.",
		params: "`id?`, `dir`, `noRace?`, `run?`, `list?`",
		effect: "No (runs the recipe's own tests)",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeTest) },
	},
	{
		name: "recipe_invoke",
		desc: "Invoke one declared verb (read or mutating) of a recipe against a running server " +
			"(loopback only): runs it through the server's own session and policy stack with the " +
			"operator token. This is the developer/operator path; a product's own clients use the " +
			"server's API. A mutating verb changes server state, so read recipe_describe first.",
		params: "`id`, `verb`, `server`, `session`, `params?`, `dir?`, `format?`",
		effect: "Server state (mutating verbs only)",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleRecipeInvoke) },
	},
	{
		name: "advise_stack",
		desc: "Opinions, not changes: which units to keep for a use-case, how each " +
			"switches off, and the exact command ROUTE for the goal. " +
			"Empty need returns the full map; no preset matched means decide from the " +
			"capabilities table or retry with broader terms. Business-language fit per " +
			"unit: https://calionauta.github.io/gogogo/docs/use-cases/. Start here when " +
			"deciding. Pass `intent` (update|migrate-app|port|new-feature|scaffold) to get " +
			"the ordered commands for that goal; omitted = inferred from `need`, and the " +
			"answer says which it used. Pass `dir` so the answer can say whether that " +
			"path is a gogogo checkout: a tree that is NOT one gets its own scope with " +
			"the copy surface (owned paths) and the export route, instead of 'cannot'. " +
			"Answers in one of four scopes: `template` (a gogogo-shaped need, or " +
			"anything unmatched — the full map instead of a guess), " +
			"`exception-to-go` (a Zig need — the gate, nothing installs under it), " +
			"`go-standards` (a need that forbids dependencies), " +
			"`foreign-tree` (dir is not a gogogo checkout — port, do not install). " +
			"The Go coding standards it enforces are the gogogo-coding-standards skill — " +
			"https://github.com/calionauta/gogogo (install: " +
			"npx skills add calionauta/gogogo); it is not shipped in this binary.",
		params: "`need?`, `intent?`, `dir?`, `format?`",
		effect: "No",
		add:    func(s *mcp.Server, t *mcp.Tool) { mcp.AddTool(s, t, handleAdvise) },
	},
}
