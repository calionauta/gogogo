# Go code-navigation MCPs: gopls, godoctor, gograph, goast

Reviewed: 2026-12-24

**Question.** Should gogogo integrate any of the Go-specific agent tooling
surfaced in 2026 — `hloiseau/mcp-gopls`, `danicat/godoctor`,
`ozgurcd/gograph`, `helsingin/goast`, and the rest of Daniela Petruzalek's
*Why Go Is Built for Coding Agents* — into its development tooling or its
shipped surfaces?

**Answer.** No integration. Every job these tools do is already owned here by
one tool or one gate, and each candidate either duplicates that owner,
conflicts with a house rule, or belongs to the harness rather than the
template. Nothing from this list ships in the binary or in `cmd/product-mcp`.

## Where each job already lives

The first four rows are **the developer's harness** — binaries installed on the
host and checked by `bin/check-agent-tools.sh`, not contents of this repo. They
are what an agent has while working on the template; they are not available to
`gogogo-mcp` when it runs inside someone else's project.

| Job | Owned today by |
|---|---|
| structural navigation: callers, impact, edit-check, post-diff tests | `ripwire` (host tool, required by AGENTS.md) |
| symbol index | `cymbal` (host tool) |
| docs and prose lookup | `xerj` (host tool), `llms.txt` |
| diff and history | `sem` (host tool) |
| compiler diagnostics, references, package API | `go build`/`go vet`; pinned `go tool` gates (`templ`, `deadcode`, `govulncheck`); `go/packages` in `cmd/check-surface` |
| test quality (does the test assert, not just run) | `make test-value` (gremlins, pinned in `go.mod`) and `cmd/check-test-value` |
| architecture boundaries | `check-flatdeps`, `check-domains`, `check-classes`, `check-surface`, `check-product-boundary` |
| lint | `scripts/golangci.sh`, `make lint-safe` on the shared host |

On the dev harness, adding a second source for any of the first four rows
breaks the one-home rule in AGENTS.md and gives agents two answers to the same
question. Inside the shipped engine the question is different — see the next
section.

## The candidates

| Tool | What it is | Overlap here | Verdict |
|---|---|---|---|
| **gopls MCP** (official, experimental) | `gopls` in MCP mode since v0.20.0: `go_context`, `go_diagnostics`, `go_file_context`, `go_file_metadata`, `go_package_api`, `go_references`, `go_rename_symbol`, `go_search`, `go_symbol_references`, `go_workspace`, `go_vulncheck` | type-checker answers for editing; `govulncheck` already pinned | Optional dev-harness server, not a dependency — see below |
| **hloiseau/mcp-gopls** | third-party stdio MCP wrapping `gopls` over LSP; adds go-to-definition, hover, completion, format, code actions, `go test`, coverage, `go mod tidy`, module graph | everything above plus shell commands the agent already runs | Rejected: a wrapper around a built-in for surface the harness already has |
| **danicat/godoctor** | MCP + CLI + skill: `smart_edit` (fuzzy edit, `go vet` rollback, "did you mean"), `smart_build` (`go mod tidy`, `modernize`, `gofmt`, build, tests+coverage, `golangci-lint`, `deadcode`), `smart_test` (4 levels, testquery SQLite), `test_query`, `selene` (mutation), `read_docs` | `smart_build` runs `golangci-lint ./...` (banned whole-repo on this host) and mutates `go.mod` (`tidy`/`modernize`) against pinned tooling; `smart_edit` bypasses the RED/GREEN/PROVE discipline and `make templ && make css`; `selene` duplicates gremlins; `read_docs` is `go doc` | Rejected: two conflicts with house rules, the rest duplicated |
| **ozgurcd/gograph** | AST + optional CHA/SSA call graph CLI and 70-tool MCP: callers, impact, test selection, Mermaid, CI architecture gates, `.gograph/` state | `ripwire` owns callers/impact/edit-check/situ; `check-*` own the architecture gates | Rejected: same jobs, second graph, second state dir |
| **helsingin/goast** | stdio MCP, 13 AST tools, cross-repository index, interface implementations, gRPC/configs; no language server | `ripwire` + `cymbal`; cross-repo focus is irrelevant to one module | Rejected: early (one star, 2026-06), overlapping, unproven |

## What `gopls mcp` would actually buy

The built-in `gopls mcp` gives an agent the compiler's own answers instead of
tree-sitter heuristics: diagnostics after an edit, go-to-definition and
references, real interface satisfaction, rename, package API. That is a real
edit-loop improvement for code the agent is typing.

It does **not** answer "which gogogo units fit this project": that question is
about product surface (routes, tables, templates, sessions, jobs, receipts),
not about symbol references. And it cannot be called *by* an MCP server — an
MCP client exposes its tools to the model, not to the server; `gogogo-mcp`
cannot invoke a client-configured `gopls mcp`. If the engine ever needs type
info, the same compiler is reachable in-process through `go/packages` — the
pattern `cmd/check-surface` already uses — with no external binary.

Measured on the shared server on 2026-12-24: `gopls` is not installed, so this
stays a documented option for the dev harness, not a wired tool.

## Inside gogogo, independent of the operator's tools

`gogogo-mcp` has to answer for a tree on a machine that has none of the dev
harness installed. It ships as one Go binary with pinned `go.mod` tools, so
anything new has to be a Go module dependency or part of the standard library.

| Candidate | As an in-repo dependency | Verdict |
|---|---|---|
| **ripwire** | a CLI (install script) with tree-sitter heuristics; no importable Go library, no type information | No: cannot embed, and weaker on Go than `go/packages` already in the tree |
| **gograph** | a CLI (`go install`/Homebrew) with `internal/` packages, a persisted `.gograph/graph.json` and an MCP server; 70 tools | No as a dependency; its contract (declarative queries, test selection) is worth copying, not its binary |
| **goast** | CLI/MCP, 13 AST tools, not a library | No |
| **gopls MCP** | external LSP/MCP process; cannot be driven by `gogogo-mcp` | No: use `go/packages` in-process if type info is needed |

What the engine actually lacks is a **target-tree profile**: what the project
already has (module, packages, routes, migrations/tables, templates, session
cookies, jobs, events, receipts, `scaffolded-from:`), matched against the
capability declarations that already carry `routes`/`tables`/`jobs`/`slots`/
`dirs`/`files`/`owns`. That is a `go/parser` scan (fast, no type check, no new
dependency) — the same mechanism `internal/installer/drop_wiring.go` and
`recipe_check_*` already use — plus the declaration side in the registry.
Call-graph tools answer "who calls what", which is not the decision; the
decision is "this app already has X, unit Y would collide here, unit Z fits
because it owns nothing the app has".

Keeping the probe a pure function of the tree, with no stack guessing and no
external binary, matches the deliberate no-stack-detector stance in
`internal/installer/advise.go`.

## Also in the article, also not adopted

- `modernize` / `go fix`: mechanical code mutation belongs in a reviewed PR
  (same rule as `make go-bump`), not a gate.
- `golangci-lint`, `goreleaser`, `deadcode`: already wired (CI, `release.yml`,
  pinned `go tool`).
- `selene`, `testquery`: gremlins + `go test -cover` already answer them.
- Google Developer Knowledge MCP, Gemini Docs MCP, Agent Skills MCP: Google
  Cloud/Gemini surfaces with nothing to integrate; gogogo's own agent docs are
  `llms.txt` and `docs/`.
- Plugins, sidecars, hooks: harness features, not libraries.

## Why nothing ships in the product

`cmd/product-mcp` and `/api/ext/invoke` are the consumer surface, fenced by
session and RBAC, and describe the product's domain. Code navigation for Go
source is a developer tool; AGENTS.md already says the evolution toolchain is
developer-only and never shipped to a product's users.

## Revisit when

- `ripwire` goes wrong on a type-level question often enough to cost sessions:
  add `gopls mcp` to the dev harness (built-in, not mcp-gopls).
- a generated product spans several modules or repositories: goast/gograph's
  cross-repo graph becomes worth a look (today one module).
- `make test-value` (gremlins) stops being enough to prove tests catch defects.

## Outcome (2026-12-24)

The in-engine half shipped as `gogogo profile --dir <proj>` and the MCP tool
`tree_profile` (`internal/installer/profile.go`): a read-only scan of go.mod,
migration SQL, `.templ` files, receipts and the registry's owned paths, with a
per-unit state (present/partial/trimmed/absent/unmeasured), missing dependsOn
and, on a gogogo tree, a `next` list of units addable now. A foreign tree
returns the measured facts plus the five state `counts` and a `note` that it
is not a gogogo checkout, never the per-unit rows. No new dependency;
`go/parser` and file walks only. Adding a CLI verb also meant listing `profile`
in `rename_evolution.go`'s protected verb set, or a scaffolded product's docs
would rename it to the product name and fail its own check-docs.

## Agent surface metrics

Baseline captured before any agent-surface optimization card. Sizes are bytes
of the JSON/text an agent receives from the tool call (no transport framing),
logged by `TestAgentSurfaceMetrics` in `cmd/gogogo-mcp/metrics_test.go`; `init_seconds` is the `time.Since` logged by `TestScaffoldLeanInitScenario` for the lean `web`/`recipes none` scaffold on this host (42–53 s across baseline runs, load-dependent). The "after" column is the state after every agent-surface card, re-measured at the final audit on 2026-12-24 (earlier after-values moved when later cards added fields).

| metric | before | after | how measured |
|---|---|---|---|
| advise_stack_bytes | 37073 | 31479 | `handleAdvise` with empty `need`, `format: json` (full map — kept full by design; 37691 pretty with the new `todo-app` preset row, 31479 after spec 1.2 compact JSON, re-measured at the final audit) |
| advise_stack_preset_bytes | 29406 | 1206 | `handleAdvise` with a matching need (`todo list with login`), `format: json`; before is the full map it used to return (`--full`), after is the preset-first keep/remove payload, compact |
| tree_profile_bytes | 11890 | 8891 | `handleTreeProfile` on the template checkout root, compact JSON (spec 1.2; 8891 at the final audit) |
| tree_profile_text_bytes | — | 2133 | `handleTreeProfile` with `format: text` — the ~2 KB agent summary (states, counts, next) |
| tree_profile_foreign_bytes | 7502 | 260 | `handleTreeProfile` on a foreign tree (a lone `go.mod`), compact JSON: the five state `counts` + `note` replacing the per-unit rows (spec 3.4) |
| tree_profile_foreign_text_bytes | 568 | 173 | same foreign tree with `format: text`: counts and note, no unit ids |
| capabilities_list_bytes | 33116 | 28794 | `handleCapabilitiesList` with no `dir` (registry only), compact JSON (spec 1.2; 28794 at the final audit) |
| capabilities_list_text_bytes | — | 4600 | `handleCapabilitiesList` with `format: text` — counts plus one line per unit |
| mcp_help_bytes | 11593 | 13256 | `printHelp` rendered to a file (MCP server help, logged as `mcp_help_bytes` by `TestAgentSurfaceMetrics`); grew with the per-tool schema params and `format` lines in the catalog |
| cli_help_bytes | 13200 | 2065 | `gogogo --help` stdout (`wc -c`): before the single help page, after the compact index (spec 1.6) plus the lean preset line (IN-01); per-verb pages come from `gogogo help <verb>` |
| init_seconds | 44.3 | 24.0 | `TestScaffoldLeanInitScenario`, cold lean init including build proof (44.3 baseline; 30.3 after the speed card, 24.0 re-measured at the final audit on this host — load-dependent; templ/sqlc codegen parallelized + one toolchain probe threaded through preflight) |
| scaffold_plan_bytes | 6240 | 5479 | `handleScaffoldPlan`, shape `web`, recipes `none`, `without` lean set, compact JSON (spec 1.2; 5479 at the final audit) |
| lean_units_count | — | 34 | units kept by the canonical lean preset (`--shape web --recipes none --without dagnats,credits,sounds,search,perf,offline-sync,analytics,graph`), `keepUnits` length from the dry-run plan; logged by `TestLeanPresetAdvertisedAndPlanned` (IN-01) |
| lean_plan_bytes | — | 6713 | same test, compact JSON bytes of `gogogo --name my-app --owner myorg --shape web --recipes none --without dagnats,credits,sounds,search,perf,offline-sync,analytics,graph --no-tui --dry-run --format json --dir ./my-app` (IN-01) |
| advise_stack_dir_preset_bytes | 10060 (tree_profile 8854 + advise_stack_preset 1206) | 1375 | `handleAdvise` with a matching need AND `dir`: the embedded `profile` summary (tree, module, counts, next) rides along, so the single-call decision replaces the two-call chain (spec 1.3) |
| advise_stack_dir_bytes | 31019 | 32623 | `handleAdvise` with empty `need` and `dir`: the full map plus the `profile` summary and each capability row's `state` (spec 1.3) |
| scaffold_plan_dir_bytes | — | 6180 | `handleScaffoldPlan` against an existing tree (`dir` = checkout root): the plan carries `profile`; a fresh path stays 5479 (spec 1.3) |
| pin_proof_ms | 660 | 1.2 | toolchain pin proof during the scaffold fast proof: before `go test -count=1 ./internal/ -run TestGoToolchainPin` on a warm cache (0.66 s wall on this checkout; more on a cold tree), after `proveToolchainPinFast` reading the same surface files in-process (avg of 100 calls on this checkout). The go test still runs under `--verify`. Spec 3.2 pin half |
| without_tree_bytes | 29278586 | 28802550 | representative trim on two rsync copies of the checkout: both scaffolded with `--shape web --recipes none`, the after copy with `--without analytics,graph,dagnats,credits,sounds,search,perf,offline-sync`; sum of regular-file bytes walked after the scaffold (1739 -> 1634 files; -476,036 B) |
| without_build_seconds | 185.84 | 85.33 | cold `GOCACHE` `go build -o /dev/null ./cmd/web` on each scaffolded tree above (6-core contabo host, separate empty caches); the trim removes the dropped unit packages and their dependencies from the build graph |

### Optional servants (spec 3.3 second half)

`--without` now covers two more servants, both proven by `TestOptionalServantsDroppable`:

- **`analytics`** — droppable. Removes `internal/analytics`, `internal/server/analytics.go` (+ its boot test), the `mountAnalytics` call, the sink/provider and page-middleware wiring in `event_sinks.go`/`operator.go`, the `/api/analytics` policy row and the analytics tests in `interaction_test.go`. It depends on the kept `events` bus, so `--without events` is not offered.
- **`graph`** — droppable. Removes `features/graph`, `internal/graph`, `mount_graph.go` and its dagnats/presence adapters, the `mountGraph` call, the `/graph` rail entry and controls link, the graph tests/contract row and the graph RBAC rows. `--shape web|api|desktop|mobile` prunes `cmd/gui` first and succeeds; `--shape full|gui` keeps `cmd/gui/views.go`, so the trim refuses and names that importer.

Evaluated and deliberately **not** offered by `--without` (registry `Droppable: false`):

- **`license` / `cloudcfg`** — core; never removed. Distribution gate stays runtime-off via `LICENSE_MODE`.
- **`notify`** — manual: `features/notifications` handlers, `internal/delivery/notify` and `config` read `internal/notifyapi`; runtime switch is `NOTIFY_ENABLED=false`.
- **`events`** — manual: the concrete `*events.Bus` is a core contract in `internal/recipe/register.Deps`, `route.go`, `interaction.go` and the config handlers; sinks stay opt-in (`EVENTS_WEBHOOK_URL` empty, `ANALYTICS_PROVIDER=none`).
- **`recipestate`** — manual: the config Units table/toggle and the MCP recipe enable/disable commands depend on it; without it every installed recipe mounts.

The registry carries `droppable` per capability; `advise` prints `--without <unit>` for optional servants and `plan` keeps `droppable` on each kept unit plus the optional-unit list in text. Unknown ids list every available id; a surviving importer refuses with the importer named.
