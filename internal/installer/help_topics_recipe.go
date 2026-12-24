package installer

var recipeHelpTopics = []helpTopic{
	{
		key:     "recipe install",
		title:   "recipe install",
		summary: "install a recipe (or update it) into a checkout",
		usage:   "gogogo recipe install <dir> --dir <proj> [--yes] [--entry <catalog.yml>] [--format text|json]",
		group:   extRecipeKindName,
		body: `Copies the recipe files, writes .recipes/<id>.yml, regenerates the
registration and proves the tree. Without --yes it prints the plan and changes
nothing. --entry takes the reviewed catalog entry plus the directory holding
the bytes at its pinned source.ref; <dir> alone is an authoring bundle.

Flags:
  --dir <proj>        target checkout to install into (default .)
  --yes               apply the plan (without it nothing changes)
  --entry <yml>       catalog entry; the positional argument is then the contents dir
  --format text|json  output format (default text)

Examples:
  gogogo recipe install ./path/to/bundle --dir ./my-app
  gogogo recipe install ./path/to/bundle --dir ./my-app --yes
  gogogo recipe install --entry catalog/todo/v1.0.0.yaml ./downloaded/todo --dir ./my-app --yes`,
	},
	{
		key:     "recipe update",
		title:   "recipe update",
		summary: "update one installed recipe from a bundle or catalog entry",
		usage:   "gogogo recipe update <dir> --dir <proj> [--yes] [--entry <catalog.yml>] [--format text|json]",
		group:   extRecipeKindName,
		body: `Same flags and proof as recipe install; without --yes it prints the plan and
changes nothing.

Flags:
  --dir <proj>        target checkout to update (default .)
  --yes               apply the plan (without it nothing changes)
  --entry <yml>       catalog entry; the positional argument is then the contents dir
  --format text|json  output format (default text)

Example:
  gogogo recipe update ./path/to/bundle --dir ./my-app --yes`,
	},
	{
		key:     "recipe uninstall",
		title:   "recipe uninstall",
		summary: "remove pristine files of one installed recipe (keeps edited files)",
		usage:   "gogogo recipe uninstall <id> --dir <proj> [--yes]",
		group:   extRecipeKindName,
		body: `Removes only pristine files, keeps edited files, marks the receipt removed,
updates registration/policy/schema surfaces and reports what stays behind and
why. Without --yes it prints the plan and changes nothing.

Flags:
  --dir <proj>  checkout to uninstall from (default .)
  --yes         apply the removal

Example:
  gogogo recipe uninstall todo --dir ./my-app --yes`,
	},
	{
		key:     "recipe status",
		title:   "recipe status",
		summary: "read-only drift report for one or all installed recipes",
		usage:   "gogogo recipe status [id] [--dir <proj>] [--catalog <dir>] [--format text|json]",
		group:   extRecipeKindName,
		body: `Shows pristine vs edited files, generated/schema/policy state and the version
verdict against the catalog.

Flags:
  --dir <proj>        checkout to inspect (default .)
  --catalog <dir>     catalog directory (default <checkout>/catalog)
  --format text|json  output format (default text)

Example:
  gogogo recipe status --dir ./my-app`,
	},
	{
		key:     "recipe outdated",
		title:   "recipe outdated",
		summary: "is an installed recipe behind the latest reviewed catalog version?",
		usage:   "gogogo recipe outdated [id] [--dir <proj>] [--catalog <dir>] [--format text|json]",
		group:   extRecipeKindName,
		body: `Compares every installed receipt (or one id) with catalog/<id>/<version>.yaml.
Exit 3 means an outdated recipe exists; receipts without a version report
unknown. Read-only.

Flags:
  --dir <proj>        checkout to inspect (default .)
  --catalog <dir>     catalog directory (default <checkout>/catalog)
  --format text|json  output format (default text)

Example:
  gogogo recipe outdated --dir ./my-app`,
	},
	{
		key:     "recipe list",
		title:   "recipe list",
		summary: "discover built-in and installed recipes",
		usage:   "gogogo recipe list [--dir <proj>] [--format text|json]",
		group:   extRecipeKindName,
		body: `Lists built-in capabilities plus installed recipes with origin, kind, summary,
installed/removed state, runtime switch, dependencies, declared surface and
invocable verbs. Read-only.

Flags:
  --dir <proj>        target checkout directory (default .)
  --format text|json  output format (default text)

Example:
  gogogo recipe list --dir ./my-app --format json`,
	},
	{
		key:     "recipe describe",
		title:   "recipe describe",
		summary: "describe one recipe: declaration, verbs, params and metrics",
		usage:   "gogogo recipe describe <id> [--dir <proj>] [--format text|json]",
		group:   extRecipeKindName,
		body: `Prints kind, origin, summary, version, registration surface, declared routes/
tables/jobs/metrics, invocable verbs with descriptions and per-param help, and
why mutating routes are omitted. Alias: gogogo recipe show <id>.

Flags:
  --dir <proj>        target checkout directory (default .)
  --format text|json  output format (default text)

Example:
  gogogo recipe describe timer --dir ./my-app --format json`,
	},
	{
		key:     "recipe source",
		title:   "recipe source",
		summary: "read a recipe's code without installing it (no receipt, no copy)",
		usage: "gogogo recipe source <id> [--dir <proj>] [--version <v>] " +
			"[--file <path>] [--src <dir>] [--format text|json]",
		group: extRecipeKindName,
		body: `Resolves the receipt first (every installed file), then the catalog entry, so
gogogo recipe source todo returns the whole slice; --file narrows to one path
(exact or suffix). Reports each file as pristine or modified. Read-only.

Flags:
  --dir <proj>        checkout or catalog root to read from (default .)
  --version <v>       catalog version to read (default latest)
  --file <path>       only this file (exact path or suffix)
  --src <dir>         read a recipe bundle directory instead of the catalog
  --format text|json  output format (default text)

Examples:
  gogogo recipe source todo
  gogogo recipe source todo --file handlers/recipe.go
  gogogo recipe source todo --format json`,
	},
	{
		key:     "recipe receipts",
		title:   "recipe receipts",
		summary: "verify declared recipe hashes (--write re-hashes stale lines)",
		usage:   "gogogo recipe receipts [--dir <proj>] [--write] [--format text|json]",
		group:   extRecipeKindName,
		body: `Checks that every declared hash still describes the tree. --write re-hashes
stale files in place, touching only the stale lines. A modified file is a
user edit, not a stale hash. Runs in make check-recipes.

Flags:
  --dir <proj>        checkout whose receipts to verify (default .)
  --write             re-hash the stale files in place (the fix)
  --format text|json  output format (default text)

Example:
  gogogo recipe receipts --dir ./my-app`,
	},
	{
		key:     helpTopicRecipeCheck,
		title:   helpTopicRecipeCheck,
		summary: "read-only recipe evaluator: health, locales and headless surface",
		usage: "gogogo recipe check [id] [--dir <proj>] [--format text|json] " +
			"[--locales en-US,pt-BR] [--strict-locales] [--strict-headless]",
		group: extRecipeKindName,
		body: `Reports healthy flag, score, errors, warnings, suggestions, complexity,
declared metrics, derived test inventory, locale coverage and headless-surface
warnings. A recipe that mounts routes with no test files is blocked.
Exit 1 when a recipe is blocked.

Flags:
  --dir <proj>        checkout to evaluate (default .)
  --format text|json  output format (default text)
  --locales <tags>    comma-separated locale tags required by this tree
  --strict-locales    treat a recipe with no locale catalog as an error
  --strict-headless   promote invisible mutating routes and undescribed verbs to errors

Example:
  gogogo recipe check timer --dir ./my-app --format json`,
	},
	{
		key:     "recipe test",
		title:   "recipe test",
		summary: "run the tests one recipe owns (package scope from its receipt)",
		usage:   "gogogo recipe test [id] [--dir <proj>] [--race=false] [--run <re>] [--list]",
		group:   extRecipeKindName,
		body: `Runs the packages derived from the receipt's Files + Register through the
module's own go test. A recipe with no _test.go fails the run.

Flags:
  --dir <proj>      checkout to test (default .)
  --race            run with race detector (default true; --race=false is the TDD loop)
  --run <regexp>    pass -run <regexp> to the test run
  --list            print the derived packages instead of running them

Examples:
  gogogo recipe test todo
  gogogo recipe test todo --race=false --run TestToggle`,
	},
	{
		key:     "recipe enable",
		title:   "recipe enable",
		summary: "enable a recipe's durable runtime switch without reinstalling",
		usage:   "gogogo recipe enable <id> --dir <proj> [--db <path>] [--format text|json]",
		group:   extRecipeKindName,
		body: `Writes the recipe_state row so the next boot mounts its routes and starts its
workers. The database defaults to TURSO_DB_PATH or <proj>/data/app.db; it must
exist (boot the product once).

Flags:
  --dir <proj>        checkout whose app database holds the switch (default .)
  --db <path>         database path
  --format text|json  output format (default text)

Example:
  gogogo recipe enable todo --dir ./my-app`,
	},
	{
		key:     "recipe disable",
		title:   "recipe disable",
		summary: "disable a recipe without uninstalling it",
		usage:   "gogogo recipe disable <id> --dir <proj> [--db <path>] [--format text|json]",
		group:   extRecipeKindName,
		body: `Code and data stay; the next boot skips its routes and workers. Same database
rules as recipe enable.

Flags:
  --dir <proj>        checkout whose app database holds the switch (default .)
  --db <path>         database path
  --format text|json  output format (default text)

Example:
  gogogo recipe disable todo --dir ./my-app`,
	},
	{
		key:     "recipe invoke",
		title:   "recipe invoke",
		summary: "invoke one declared recipe verb against a running loopback server",
		usage: "gogogo recipe invoke <id> <verb> [--dir <proj>] [--server <loopback-url>] " +
			"[--session <token>] [--param k=v] [--format text|json]",
		group: extRecipeKindName,
		body: `Calls one declared verb through the server's own session and policy stack.
Unknown id/verb fails before any dial; a {id} path verb takes --param id=<uuid>.
Loopback only; the session token comes from a login or auth.OpenSession.

Flags:
  --dir <proj>        target checkout directory (default .)
  --server <url>      running server base URL (loopback only)
  --session <token>   operator session token (or GOGOGO_SESSION)
  --param k=v         form field k=v (repeatable)
  --format text|json  output format (default text)

Example:
  gogogo recipe invoke todo create --server http://127.0.0.1:18099 --session "$GOGOGO_SESSION" --param title="Ship it"`,
	},
}
