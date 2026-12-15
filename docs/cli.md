# CLI

The installer as scriptable commands. Same engine the MCP server calls
(`internal/installer`) — opinions first, preview second, mutation last.

This is the **evolution surface**, and it is one half of a pair: `gogogo` is the
CLI, `gogogo-mcp` is the same engine over MCP. Use whichever your caller speaks;
neither is more complete than the other.

It scaffolds, copies, updates and proves a checkout, so it belongs to the
developer's machine. A product's own users and agents do not run it.

A product ships its own pair instead, both over `internal/productapi` and both
under the product's session and policy:

| Surface | Binary | For |
|---|---|---|
| Consumer CLI | `cmd/<product>` | a shell script, a cron job, an agent without MCP |
| Consumer MCP | `cmd/<product>-mcp` | an agent that speaks MCP |

The names are not cosmetic. `cmd/<product>` is the bare name a user types, and
it is the slot the removed builder leaves free; `cmd/<product>-mcp` keeps the
suffix so the two are distinguishable in a `cmd/` listing and on a `PATH`. Both
are placeholders in the template (`cmd/product-cli`, `cmd/product-mcp`) and are
renamed with the product. Neither is more complete than the other: both reach
the product's own routes, including `POST /api/ext/invoke`.

`recipe invoke` is a *client* of that server, not a product surface: it reads
the receipt from a checkout, so it belongs to the evolution half and validates
against the receipt instead of the wire.
See [MCP: evolution vs consumer](mcp.md#evolution-surface-vs-consumer-surface).

Install once (binaries + Go toolchain when missing, curl + git only):

```bash
curl -sSfL https://raw.githubusercontent.com/calionauta/gogogo/master/install.sh | sh -s -- --run
```

## Commands

| Command | Changes anything? | What it does |
|---|---|---|
| `gogogo advise --need "..." [--intent <goal>] [--dir <path>]` | No | Which lib or language fits the use-case; how each capability switches off; and the ordered command ROUTE for `--intent update|migrate-app|port|new-feature|scaffold` (omitted = inferred from `--need`, and the answer says which). `--dir` is optional and adds one stat: a path that is not a gogogo checkout gets its own scope — the copy surface plus the export route |
| `gogogo --dry-run --format json` | No | The scaffold plan as one JSON document |
| `gogogo --name <name> --owner <org> --yes [--recipes none\|all\|<ids>] [--without <ids>] [--shape <shape>]` | Yes | Scaffold: clone when missing, drop the demo slices the tree no longer needs, rename, apply the shape, prove the build. `--name` and `--owner` are the two required arguments (the module becomes `github.com/<owner>/<name>`). `--recipes` names the demos to KEEP: `none` (default) removes `chat`, `kiosk`, `notes`, `review`, `room`, `whiteboard`; `<ids>` keeps only those; `all` keeps every demo. `--without` trims non-demo optional units in the same pass (`dagnats`, `nats`, `goakt`, `config-view`, `credits`, `sounds`, `genui`, `review`, `search`, `perf`, `offline-sync`). Both are gated on real imports, so a slice something still uses stays and the plan names the importer |
| `gogogo export <unit> --dir <pristine> --to <scratch> [--module <module>] [--format json]` | No | Port bundle for a tree that is NOT a gogogo checkout: copies the unit's owned files into `<scratch>` and writes `PORTING.md` (routes it registers, imports to rewrite, what you write by hand, the proof). Nothing in `--dir` changes, nothing outside `--to` |
| `gogogo recipe list [--dir <proj>] [--format json]` | No | Discover recipes: built-in capabilities plus user-installed recipes, with origin, kind, summary, installed/removed state, the durable `enabled`/`disabled` switch when the app database exists, dependencies, declared surface, invocable verbs, and the available lifecycle verbs |
| `gogogo recipe describe <id> [--dir <proj>] [--format json]` | No | Describe one recipe by id: kind, origin, summary, version, author and release date, `basedOn`, runtime switch, the components it ships, registration surface, dependencies, declared surface, invocable verbs with a description, path/body params and per-param help, why mutating routes are omitted, the metrics it already declares (activity counts and outcomes with their job, beneficiary, window and counterMetrics readings), and available lifecycle verbs |
| `gogogo recipe invoke <id> <verb> [--dir <proj>] [--server <loopback-url>] [--session <token>] [--param k=v] [--format json]` | Yes (mutating verbs) | Invoke one declared verb (read or mutating) against a running server (loopback only): the verb runs through the server's own session and policy stack under the operator session token (`GOGOGO_SESSION`). Unknown id/verb fails before any dial; a declared `{id}` verb takes `--param id=<uuid>` and validates it before building the URL; the token comes from a real login or `auth.OpenSession` |
| `gogogo shape check [--dir <proj>] [--quiet]` | No | Prove the app-shape record (`.gogogo/shape.yml`) agrees with the tree: a known shape, every kept entrypoint a `package main` that exists, every removed path gone. Text-only; CI builds the declared entrypoints. Same rules as `make check-shape` — see [App shape](shape.md) |
| `gogogo locales [--set en-US,pt-BR,es] [--dir <proj>] [--format text\|json]` | Only with `--set` | The product's language set, in one tracked record (`locales.yml`). Without `--set` it answers what the tree ships and names the source (`locales.yml` → `SUPPORTED_LOCALES` → template default). With `--set` it writes the record and seeds any missing `internal/i18n/locale/<tag>.json` from an existing catalog (short `en` is recorded as `en-US`). `new feature` writes one catalog per tag and `recipe check` grades coverage against it, so a product's language decision is not re-guessed by each command. A deployment still overrides with `SUPPORTED_LOCALES`. |
| `gogogo doctor [--json] [--only id]` | No | Read-only preflight for agents/CI: go version, toolchain pin, ripwire/sem/cymbal/xerj/lefthook/sqlc/docker (zig warn opt-in), desktop/sdk (xcode/GTK warn-only), mobile.sdk (skip unless `ANDROID_HOME`), `secrets.age`, `host.capacity`, `registry.fresh`, `generate.drift` (skip → `generate --check`). Exit 0 ok / 4 fail. |
| `gogogo generate [--check] [--json] [--only templ,sqlc,css,docs]` | Yes (`--check` is dry) | Deterministic codegen idempotente: templ + sqlc + css + docs regen. `--check` is the CI gate (exit 1 on `git diff`). No LLM in the path. |
| `gogogo recipe source <id> [--dir <proj>] [--version <v>] [--file <path>] [--src <dir>] [--format text\|json]` | No | Read-only: print a recipe's code without installing it. Resolves the receipt first (every installed file), then the catalog entry, so `recipe source todo` returns the whole slice; `--file` narrows to one path (exact or suffix). Reports each file as pristine or modified against the reviewed bytes. No receipt, no copy, no writes — the read half of `recipe install` |
| `gogogo recipe receipts [--dir <proj>] [--write] [--format text\|json]` | No (writes receipts with `--write`) | Does every declared hash still describe the tree? A `modified` file is a fork's edit and is none of this verb's business — but in the template every receipt describes a slice that ships, so a stale hash means the record rotted, and it rotted in 82 of 276 files before this gate existed. That matters beyond bookkeeping: `recipe install` copies by receipt, `--recipes` prunes by receipt, and `recipe test` derives its package scope from it, so a wrong hash leaves files behind on a removal and silently skips them in a test run. `--write` re-hashes in place, touching only the stale lines. Runs in `make check-recipes`. |
| `gogogo recipe install <dir> --dir <proj> [--yes] [--entry <catalog.yml>]` | Yes (`--yes`) | Install a packaged recipe into a gogogo checkout (copy, receipt, generated registration, schema/policy/codegen and proof). `--entry` takes the reviewed catalog entry plus the directory holding the bytes at its pinned `source.ref`; `<dir>` alone is an authoring bundle. Without `--yes` prints the plan and changes nothing |
| `gogogo recipe update <dir> --dir <proj> [--yes] [--entry <catalog.yml>]` | Yes (`--yes`) | Update one installed recipe from a directory or a catalog entry. Without `--yes` prints the plan and changes nothing |
| `gogogo recipe status [--dir <proj>] [id] [--catalog <dir>]` | No | Read-only recipe drift report: pristine vs edited files, generated/schema/policy state, plus the version verdict against the catalog (one id or all installed) |
| `gogogo recipe check [id] [--dir <proj>] [--format text\|json] [--locales en-US,pt-BR] [--strict-locales] [--strict-headless]` | No | Read-only recipe evaluator for humans and LLMs: healthy flag, score, errors, warnings, suggestions, complexity, declared metrics/panel cross-check, the derived test inventory (files and packages, read from the receipt — tests are never declared), locale coverage against the instance's supported tags (a partial catalog is an error; a recipe with none warns unless `--strict-locales`), and headless-surface warnings (mutating route with no action or declared omission, verb without a description, installed recipe without a summary); `--strict-headless` promotes the first two to errors for a headless-first recipe. A recipe that mounts routes but ships **no test files is blocked**, not warned: nothing pins its behavior. A data-only recipe (tables/metrics, no routes) only warns. An omission with a reason is shown as information, not a warning. Exit 1 when a recipe is blocked (errors, not warnings) |
| `gogogo recipe test [id] [--dir <proj>] [--race=false] [--run <re>] [--list]` | No (runs tests) | Run the tests ONE recipe owns, with the package scope derived from the receipt (`Files` + `Register`), through the module's own `go test -race`: `recipe test todo`. `--list` prints the derived packages instead of running them; `--race=false` is the fast TDD loop. A recipe with no `_test.go` fails the run, which is `recipe check`'s verdict arriving exactly when you asked for the tests. `make test-recipe R=<id>` wraps it |
| `gogogo recipe outdated [--dir <proj>] [id] [--catalog <dir>]` | No | Is an installed recipe behind the latest reviewed catalog version (`catalog/<id>/<version>.yaml`, default `<dir>/catalog`)? Examines every receipt or one id. Exit `3` means an outdated recipe exists; receipts without a recorded version report `unknown` |
| `gogogo recipe uninstall <id> --dir <proj> [--yes]` | Yes (`--yes`) | Remove one installed recipe by id. Removes only pristine files, keeps edited files, marks the receipt removed, updates registration/policy/schema surfaces, and prints what stays behind and why (declared tables/data because migrations are append-only; jobs stop with the code; metrics disappear with the declaration) |
| `gogogo recipe enable <id> --dir <proj> [--db <path>]` | Yes (writes `recipe_state`) | Enable a recipe's durable runtime switch without reinstalling it. The code stays in the tree; the next boot mounts its routes and starts its workers. The database defaults to `TURSO_DB_PATH` or `<proj>/data/app.db`; it must exist (boot the product once). |
| `gogogo recipe disable <id> --dir <proj> [--db <path>]` | Yes (writes `recipe_state`) | Disable a recipe without uninstalling it: code and data stay, the next boot skips its routes and workers. Same database rules as `enable`. |
| `gogogo new feature <name> --dir <proj>` | Yes (`--yes`) | Scaffold one feature: handler + page, a receipt, locale catalogs for the instance's `SUPPORTED_LOCALES`, composition-root wiring, capability unit, RBAC rows, the domain card (`docs/domain/<name>.md`), then templ generate + generated docs + registry conformance + flatdeps + check-domains + build (`--dry-run` previews) |
| `gogogo --check-update --dir <proj>` | No | Compares the **binary** and the project's recorded base against the latest release. Exit `3` means an update exists; exit `0` covers "nothing to do" and "could not check" |
| `gogogo migrate --dir <proj>` | No | Every release between the recorded base and the latest, plus the gates that prove a migrated tree. Flags: `--from`, `--to`, `--files`, `--changelog`, `--notes`, `--format`. `--files` adds the per-file impact, labelled by capability and by whether this tree kept the owning unit |
| `gogogo --run` | Takes the terminal | After a successful proof, `make dev` replaces this process (Ctrl-C stops dev; humans only) |
| `gogogo --version` | No | Prints the release version (or `dev`) |

### Headless discovery (recipes as agent commands)

A recipe does **not** add a per-recipe CLI verb. One dispatcher serves every
recipe: `recipe invoke <id> <verb>` (and MCP `recipe_invoke`). Discovery is
dynamic, so installing a recipe or running `new feature` needs no help-text
regeneration:

- `recipe list` reads capabilities plus `.recipes/*.yml` at call time and prints
the summary and invocable verbs.
- `recipe describe <id>` prints the declaration plus each verb's description,
its `{id}`/body params and `paramHelp`, which is what lets an LLM choose a verb
without reading the handler. It also prints the mutating routes the author
omitted and the reason, and the metrics the recipe already declares —
the first place an agent should look before proposing a second definition of
"how often this worked" (procedure: `skills/gogogo-recipe-authoring/references/
metrics.md`).
- `{id}` is the one supported path param, and it must be a UUID (the repo's id
shape). `recipe invoke <id> toggle --param id=<uuid>` fills it; the id is
removed from the body before the handler runs. A route with another placeholder
is refused until a typed format exists.
- `recipe check` warns when a mutating route has no action **and no declared
  omission**, when a verb has no description, and when an installed recipe has no
  summary. `omitted:` entries require a declared route and a non-empty reason.
  It **blocks** when a declared outcome names a counter signal the recipe's own
  code never mentions: the state the ratio is limited by does not exist, so the
  success count could never move for the reason the outcome claims. Boot never
  applies that rule — a legacy receipt must keep running.

With Go installed and no `curl | sh`: `go run github.com/calionauta/gogogo/cmd/gogogo@latest`
with the same flags (always tracks the latest commit; releases pin a version).

## Agent contract

- `--no-tui --yes --format json`: the scripted shape. `--dry-run` prints
  the plan and stops; apply prints one envelope
  (`plan, receipt, buildOk, buildError, next`). `new` follows the same rule:
  dry-run prints the plan, apply prints one envelope
  (`name, dir, created, edits, buildOk, buildError, next`).
- Exit codes: 0 ok/plan-only, 1 usage or apply error, 2 proof build failed,
  3 an update exists (`--check-update` only — a verdict, not a failure: the
  JSON answer prints either way, so an agent must read it before branching).
- `--check-update` and `migrate` are the two version-aware commands; both are
  read-only, both are opt-in, and neither ever runs in the background. See
  [Upgrading](upgrading.md).
- Never `--run` without a terminal: it never returns.
- `new`/`recipe` only touch scaffolded checkouts (`internal/server/chi.go`
  + `go.mod` must exist) — foreign Go codebases get the copy surface (`advise
  --dir`) plus `export`, which writes a bundle and never merges. Porting
  checklist: [Porting into an existing app](porting-into-an-existing-app.md).
  `new` also refuses before writing when a wiring anchor moved.
- Every mutating command refuses a toolchain that cannot build the tree.
  `go.mod`'s `go` directive is enforced at patch level, so a pinned
  `GOTOOLCHAIN` (`local` or `goX.Y.Z`) older than it fails fast — before the
  clone is written or a feature is added. `GOTOOLCHAIN=auto` fetches the
  version the tree asks for instead, and the run says so.
- Generated code follows [`skills/gogogo-coding-standards`](https://github.com/calionauta/gogogo/tree/master/skills/gogogo-coding-standards)
  (Go rules; `advise` output cites it).
- `advise` answers in ONE of four scopes. Three are chosen from `--need` alone
  (plus the opt-in `--dir` probe); the fourth is the probe itself. It knows the
  gogogo (Go) template and exactly one native exception — there is no ecosystem
  detector, so a need never gets a stack label:

  | Scope | When | What you get |
  |---|---|---|
  | `template` | a gogogo-shaped need (or anything the vocabulary does not match — the full map is shown instead of a guess) | the capability table + use-case presets. When nothing matched, the scaffold first-run is withheld and the text names the preset list to retry with |
  | `exception-to-go` | the need names **Zig**, the repo's one documented exception to Go-first | the exception-to-go gate (`pprof → SIMD → Zig`, Go baseline first) + the skill pointer; no capability table, nothing installs under the exception |
  | `go-standards` | a need that forbids dependencies ("stdlib only", "no deps", "single binary") | the Go-standards pointer; the capability table is omitted because each entry is or pulls a dependency the need rules out |
  | `foreign-tree` | `--dir` points at a path that is **not** a gogogo checkout | the capability table with the owned paths to **copy**, the not-checkout rules, and the route to `export` + the porting checklist. Nothing installs here; a unit can still be taken |

  The last two scopes exist for one reason: answering with rows the caller
  cannot use is worse than not answering. `go-standards` withholds the table
  because the spec forbids every dependency it would name; `foreign-tree`
  inverts it — nothing installs, so the same rows become a shopping list of
  owned paths instead of removal switches.

## Build targets (not subcommands)

`gogogo` scaffolds; the build recipes live in the repo and are printed by
`gogogo --help`:

- `make desktop` / `make desktop-smoke` — Wails shell (local, no CI).
- `make mobile` — Android APK (local, no CI; `cmd/mobile`, ncruces driver).
- `make gui` — native window (local, no CI).
- `make mygo` — MyGo loopback shell (local, no CI; `cmd/mygo`, tursogo; see [MyGo research](research/mygo-2026-11.md)).

The MCP `build_prerequisites` tool returns the same desktop/mobile text, so an
agent asked to build either target does not have to guess.

Engine internals (alternatives analysis, removal tables, flag matrix):
[`cmd/gogogo`](https://github.com/calionauta/gogogo/tree/master/cmd/gogogo).
MCP equivalent: [mcp](mcp.md). Guided tour: [getting-started](getting-started.md#0b-opinions-before-changes-advise).
