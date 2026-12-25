---
name: gogogo-adopt
description: "Decide whether gogogo is the right base, and adopt it without guessing. Triggers when: the user asks for a new system, product, app or internal tool to be built; asks whether to use gogogo, what stack to start from, or how to adopt it in an existing app; or has the gogogo MCP/CLI available and no checkout yet. Covers the one question that must be asked before any mutation, what gogogo is and is NOT for (a static or conversion page is another tool), MCP vs CLI, and where the project's own skills come from after scaffolding."
---

# Adopting gogogo

This skill is the **entry point**: what gogogo is for, and the order to run it
in. The three sibling skills own everything after the tree exists —
`gogogo-coding-standards` (Go/template rules), `gogogo-ui` (DaisyUI, Templ,
signals), `gogogo-recipe-authoring` (the copy-and-evolve slice contract).

## The rule that matters

This file is the single owner of the ask-before-scaffold rule; every other
surface (MCP server instructions, llms.txt, AGENTS.md, docs) links here instead
of copying the procedure.

**Never scaffold a product without asking the operator first.** Name, owner
(GitHub org/user) and the languages the product ships are the operator's
decisions, and a wrong one becomes a Go module path, a repo and a rename
problem. Preview, then ask, then apply:

```
advise_stack   need=<what the user wants in their words> [intent=<update|migrate-app|port|new-feature|scaffold>] [dir=<path>]
scaffold_plan  name=<proposal>, owner=<proposal>, dir=<path>, shape=<full|web|api|desktop|gui|mobile>, recipes=<none|all|kept ids>, without=<units>
               → returns the plan. Nothing is written.
            ← ASK THE USER: name, owner, dir, shape, languages. Quote the plan's
              dropped slices and the kept ones. Do not decide for them.
scaffold_apply name=…, owner=…, dir=…, confirm=true [verify=true]
               → clones, renames, trims, proves the build.
```

Pass `dir` and `advise_stack` / `scaffold_plan` carry the tree-profile summary
inline (`profile`), so one decision takes one call. `tree_profile` (CLI
`gogogo profile --dir <path>`) is the detail view: per-unit rows
(`present|partial|trimmed|absent|unmeasured`), missing `dependsOn`, migration
tables, `.templ` count and `next` (units addable now); `format:"text"` is the
~2 KB summary. On a foreign tree it answers with the five state counts plus a
`note`, no per-unit rows.

`recipes` names the demos to KEEP (`none` is the default — drop `chat, kiosk,
notes, review, room, todo` (when nothing surviving imports it) and
`whiteboard`; `all` = keep every demo). `without` trims optional units in the
same pass (`analytics, config-view, credits, crudwire, dagnats, genui, goakt,
graph, offline-sync, perf, review, search, sounds, whiteboard`); dropping
`todo` also auto-drops `crudwire` (`internal/natswire`). Core units are never
offered, and the unknown-id error lists the available ids. Both flags are
gated on real imports, so something surviving code still imports stays and the
plan names the importer. A heavy default is the operator's call, not yours:
propose a lean set, show the plan, let them change it.

The default apply proof is **fast**: `go mod tidy`, `go build ./cmd/web` and
the toolchain-pin surface. The plan's `checks.verified` names what actually
ran and `checks.deferred` lists the gates it did not — `checks.deferredCommand`
is the one command that closes them (`gogogo verify --dir <tree> && go test
./...`), and `checks.hint` prints the one-line reminder (`--verify` or `make
ci-local-fast`). `--verify` / `verify:true` moves the gate suite into `verified`
inside the apply, leaving only `go test ./...` deferred; either way, a tree
already on disk runs `gogogo verify --dir <tree>` later to finish them.

`confirm:true` is a guard against an accidental write, **not** a substitute for
asking. The same order applies to `new_feature` (preview with `dryRun`) and to
every `recipe_install` / `recipe_uninstall`.

Record the languages once, before scaffolding slices:
`locales` (MCP) or `gogogo locales --set en-US,pt-BR` (CLI). `new feature`,
`recipe check` and `make check-locales` all grade against that answer.

## Facts the planner needs

Keep these facts in the plan so you do not rediscover them mid-scaffold:

- **Navigation** joins through the recipe `nav.sidebar` slot (`entries`: label,
  root-relative href, optional `internal/icon` key). Never hand-edit `nav.go`.
- **Public write routes** need RBAC policy + `rbac.RegisterPublicWrite(pattern,
  reason)` at boot + the policy test; public reads still go through the allowlist.
- **Locales** use full tags (`en-US`, `pt-BR`); the first tag in `locales.yml` is
  the default, `locales --set` records it, canonicalizes bare `en` to `en-US`, and
  seeds a missing `internal/i18n/locale/<tag>.json` from an existing catalog.
- **Trim semantics**: `--shape` prunes entrypoints only (never what a page shows);
  `--recipes none` drops demo slices unless surviving code imports them; `--without`
  trims built-in units by id. The proof runs check-docs/surface/shape/recipes/locales
  and the focused tests before apply returns; `cmd/gogogo` remains in the checkout as
  dev-only tooling for those commands.

## What gogogo is for — and what it is not

It is a **product foundation**: one Go binary with a database, owned auth,
background jobs, realtime (SSE), durable workflows, an admin surface and a
private app area behind a session. Fit it when the user is building something
**people sign into**: an internal tool, a SaaS backend, a dashboard, a
collaborative app, an API with accounts.

It is **not** a static-site or landing-page generator. `GET /` is a redirect:
a guest goes to `/login` (see `internal/server/home.go`), and the tree ships no
marketing page on purpose. So:

| The ask | Answer |
|---|---|
| "a landing page", "a one-page promo", "a conversion page" | Another tool. gogogo has no page to fill in. |
| "a static site", "a blog with no accounts" | Another tool (or `marketing-site` + `content-model` presets if an app is coming behind it). |
| "an app with a login", "a dashboard", "a product", "a SaaS", "an internal tool" | gogogo. |
| "a landing page **and** the app behind it" | gogogo for the app; the public page is yours to write, and it is not a unit. |

The distinction is **shape, not vocabulary**: accounts and state behind a
session is a product; a page that only converts is not. Do not refuse a need
because it used the word "site", and do not scaffold one because it used the
word "app".

## MCP or CLI

Same engine (`internal/installer`), same plans, same proofs. Pick by what the
agent has:

- **MCP (`gogogo-mcp`, stdio)** — the agent calls tools directly, no shell
  quoting, structured JSON back. Best first step when nothing is on disk:
  `advise_stack` answers "does this fit?" from any directory, and
  `capabilities_list` / `recipe_describe` / `recipe_source` let the agent read
  before it writes. Wire it per client (Claude Code `.mcp.json`, Codex
  `~/.codex/config.toml` `[mcp_servers.gogogo]`, `opencode mcp add gogogo -- …`,
  `pi mcp add gogogo -- …`); see `docs/mcp.md`. If the agent runs in a
  container that cannot spawn a host process, see its “Agents that cannot
  spawn a local process” section: the stdio→HTTP bridge lives in the runtime's
  host stack, never in the product repository.
- **CLI (`gogogo`)** — one verb, scriptable, same output with
  `--format json`. Use it when the agent has a shell and prefers one command to
  a tool call, or when a human is typing.

Either way the verbs are the same names: `advise` ↔ `advise_stack`,
`--dry-run` ↔ `scaffold_plan`, `--yes` ↔ `confirm:true`, `profile --dir` ↔
`tree_profile`; `gogogo verify --dir <tree>` closes the gates a fast scaffold
deferred.

## Scope rails (for gateways and shared machines)

The operator — not the model — decides how much power the tools have, by
environment variable:

- `GOGOGO_READONLY=1` — every mutation refuses; `advise`, plans, `check` and
  `doctor` keep working. Use it when the agent should advise but not build.
- `GOGOGO_ALLOWED_ROOTS=/abs/path[:/abs/path2]` — confines `--dir`/`--from` to
  those roots.

Both are unset by default, which is local-CLI behavior.

## Already have an app? Two honest paths, and only one of them is `export`

Nothing installs into a tree gogogo did not create. Which path is right depends
on **how much of the core the user wants**, and the `export` list is short:

1. **Keep their stack, take a slice** — `export_unit` works for the 10 built-in
   units only (`dagnats`, `goakt`, `whiteboard`, `config-view`, `credits`,
   `sounds`, `genui`, `review`, `search`, `perf`). It writes a bundle with the
   files, the exact wiring, the import rewrites and the proof into a scratch
   directory; their tree is never touched. Core infra (`auth`, `database`,
   `queue`, `rbac`, `llm`, `ui`, `account`) is **not** exportable standalone —
   `docs/porting-into-an-existing-app.md` says so explicitly.
2. **Adopt the whole core** — measure first with `gogogo profile --dir <proj>`
   (`tree_profile`), then `advise_stack` with `intent=migrate-app`: freeze
   the legacy app as a parity oracle, scaffold fresh with the lean preset
   (preview command: docs/getting-started.md#print-the-lean-preset, or
   `advise --need lean`), then build domain
   slices with `new_feature` on top of the core primitives
   (`auth.EnsureGuest`/`OnGuestPromote`/GuestSession, `rbac.RegisterPublicWrite`,
   `ui.FocusShell`, `queue.SSEHub.NotifyDoc`, `llm.NewRegistryFromConfig`).
   This is a rewrite with a measurement gate, not a port — say so before
   starting.

`recipe source <id>` reads a slice's code with no receipt and no copy — use it
when the user wants the pattern, not the files.

## After scaffolding: the project's skills

The new tree carries `skills/` (renamed: `<project>-coding-standards`, plus
`gogogo-ui`, `gogogo-adopt`, and the vendored pins) but **the scaffold does not
re-register them**. A host loads a skill by name from `.agents/skills/<name>`;
if the project has no such link, the agent sees prose at best.

So after `scaffold_apply`, either:

- `npx skills add <owner>/<repo>` — installs the skills the host understands, or
- link one by hand: `ln -sfn ../../skills/<name> .agents/skills/<name>` (keep
  the skill directory and the link name identical, or `cmd/check-skill-frontmatter`
  fails).

Say this out loud once per project; it is the difference between an agent that
follows the house rules and one that improvises.

## Proof, then report

A scaffold is not done when the files exist. Read what the tool proved:
`gogogo doctor --json` (preflight), `gogogo generate --check` (owned-file
drift), the build output from `scaffold_apply`, and `recipe check <id>` for
each slice. Read `checks.verified` against `checks.deferred`: the fast default
proves tidy + build + the pin surface, and the deferred gates stay unclaimed
until `gogogo verify --dir <tree>` (or `--verify` at scaffold time) and
`go test ./...` run. Report what passed — never claim a build or gate you did
not see.
