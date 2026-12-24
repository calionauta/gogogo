# Scope taxonomy

> **Removal vs distribution: two axes, never two names per level.** This page
> answers *what disappears if I delete this* — the removal class (`Kind`) on the
> registry row, whose three values are **`core` / `servant` / `feature`** and
> those are the only names for them in code, JSON, docs and UI. It is **not**
> the distribution model: *recipe* names how code is copied and owned (receipt +
> declaration, [Extensibility](research/extensibility-2026-11.md), authoring
> contract [`skills/gogogo-recipe-authoring`](../skills/gogogo-recipe-authoring/SKILL.md)),
> and it is never a removal class — a `feature` happens to ship as a recipe, but
> so could anything else.

Every removable-or-toggleable piece of the template is one row in
`internal/capabilities`, and the removal class is a field on that row. There is
no per-file header and no second table: a package's class comes from the row
that owns it, and a package no row owns fails the registry's coverage test. That
is the rule that makes the template safely removable — you never have to guess
whether a directory is load-bearing.

## Where things live (three directories, three questions)

The tree keeps three places that say "recipe" in some sense. They answer three
different questions, and mixing them up is the fastest way to build the wrong
thing:

| Place | Question it answers | Who writes it | Who reads it |
|---|---|---|---|
| `features/<id>/` | **What is compiled into this app.** A bundled feature: in-tree, mounted by the registry (`units.gen.go`). | the template | the binary |
| `.recipes/<id>.yml` | **What is installed HERE.** The receipt: declaration + pristine hashes. Bundled features have one too (ownership, not an install record). | `recipe install` / the bundling commit | `recipe status`, `recipe uninstall`, the drift check |
| `catalog/<id>/<version>.yaml` | **What can be installed, and what was reviewed.** Source repo + ref, file hashes, license, `author`, `released`, `minCore`. This is the installable set; there is no second directory of bundles. `catalog/unpublished.yml` records the bundled recipes deliberately NOT published, with the reason — so `catalog/` covers every installed recipe by decision. `recipe install --entry` also takes the directory holding the pinned bytes (a checkout of `source.ref`), because the entry reviews hashes, not content. | the catalog maintainer | `recipe install --entry`, `recipe outdated` |

Two traps worth naming:

- **`servant` is a removal class, not a recipe.** It means the binary still
  runs, but a capability stops working. A *recipe* is the installable,
  copied-and-owned slice — a different axis. `internal/nats` is a `servant`;
  `features/todo` is a `feature` (and ships as a recipe).

## The three removal classes

The row carries a single axis — the removal class (`Kind`) — with three values,
and each value has exactly one name:

| Class | Meaning | You would… |
|------------|---------|-----------|
| `core` 🔴 | The web binary **or its gates** do not work without it. Some have a runtime opt-out via env vars. Includes the recipe engine (`internal/recipe`). | Customize, never remove. |
| `servant` 🟡 | Binary works but loses a capability. A servant serves other capabilities (jobs, metering, sounds) — no page disappears, but something stops working. | Swap for another implementation, or delete the package + wiring call (e.g. `BootChi` in `internal/server/chi.go`, `cmd/web/main.go`). |
| `feature` 🟢 | A terminal user surface — a page or journey disappears (todo, whiteboard, config). Bundled features mount through the same seam installed recipes use (`recipes.gen.go` / `units.gen.go`). | Keep as a reference while building your own, then remove, or `recipe uninstall` it. |

Three clarifications the table alone does not carry:

- **Core includes gate support.** `internal/hostgate` never links into the web
  binary, but every heavy suite and `ci-local` depends on it, so deleting it
  breaks the gates that ship the binary. That is the "or its gates" clause.
- **A servant does not promise a one-line delete.** `internal/nats`,
  `internal/llm` and `internal/collab` are named in signatures, so removing one
  is a manual refactor that touches its consumers; the class answers *what
  disappears*, not *how mechanical the removal is*. A `core` unit is the one
  where removal is not coherent at all.
- **The servant wins ties.** A unit that both powers other surfaces and ships a
  page is a `servant` when the capability is the servant and the page is its
  demo. `features/genui` is the precedent: the Chat page disappears with it,
  but the unit exists to render answers for chat, todo panels and review, so it
  is classified `servant` (and bundled with `features/chat`).

## Reference slices (what to read, not what to install)

ONE file answers "which bundled slice should I read first":
[`catalog/reference.yml`](../catalog/reference.yml) — a list of `{id, why}`
pairs, embedded by the `catalog` package. It used to be a bool on each
capability row **and** a `recommended:` field on every catalog entry; two
switches for one decision meant the scaffold and the catalog could disagree, so
both were removed.

This is a reading list, not an install list. `gogogo recipe source <id>` prints
a recipe's code (and `recipe_source` does the same over MCP) so an agent can
adapt the pattern into new code without copying the slice. Copying is a separate
decision: `recipe install <id>` writes a receipt and an update debt, which only
makes sense when the operator intends to keep editing that exact code.

Scaffold drops the demo slices by default. `--recipes` names what is KEPT, not
what is dropped: `--recipes none` (the default) keeps no demo and removes
`chat`, `kiosk`, `notes`, `review`, `room` and `whiteboard`; `--recipes <ids>`
keeps exactly those and drops the rest; `--recipes all` keeps the tree whole.
Optional units that are not demos (`analytics`, `config-view`, `credits`,
`dagnats`, `genui`, `goakt`, `graph`, `offline-sync`, `perf`, `review`,
`search`, `sounds`, `whiteboard`, `crudwire`) are trimmed with
`--without <ids>`, in the same pass and under the same import gate; the plan
lists every trim before it applies and `advise`/the registry mark each
capability core, optional-droppable or manual. Core units (`auth`, `rbac`,
`ui`, `database`, `llm`, `license`/`cloudcfg`) and the still-manual servants
(`notify`, `events`, `recipestate`) are not offered: their wiring crosses core
contracts, so they stay runtime-off or hand-edited.
A slice leaves as a unit: its receipt's file set, its policy block, its nav
entry, its domain card and its generated registration entry — the receipt is
the file set, so `TestDemoReceiptsCoverTheirSlice` fails when one file under
`features/<id>` is not declared.

Removal is gated on real imports, not on a list of names. Before anything is
deleted, `sliceImporters` parses every kept Go file (generated files exempt,
because the prune regenerates them); a demo slice something still imports stays
in the tree with the importer named, and asking to drop a slice a kept file
imports is an error. That is what makes the default safe: the product always builds, and
the reason a slice stayed is printed rather than guessed.

Two seams keep the core from importing a slice: routes mount through the
generated `units.gen.go`, and a slice's own asset subtree mounts through
`Deps.MountStatic` in `register`. Platform surfaces (`account`, `dashboard`,
`config`, `credits`, `license`, notifications, auth views) are not demos — the
shell calls them, so they are not in the removable set.

## Installer scope (scaffold prompt retired)

Removal class answers *what disappears*. The former scaffold prompt
(`default`/`opt-in`/`manual`, see [Scaffold choice](research/scaffold-choice-2026-10.md))
is **retired**: recipes are installed from the catalog / local directories
(`gogogo recipe install`), not chosen at scaffold time. Every non-core unit
now carries a manual-removal `Reason` in the registry — that text is the
installer surface (`gogogo recipe describe` / MCP `capabilities_list`).

## Where the class lives

In the registry, next to the unit's identity:

```go
{ID: "review", Kind: KindFeature, Dirs: []string{...}},
```

The class is one value: `core` = the binary or its shipped gates won't compile
or boot; `servant` = binary works but loses a capability; `feature` = a terminal
user surface. The **directory is
the layer** — `internal/` is infrastructure, `features/` is product — so there
is no separate `layer` axis to keep in sync (a two-axis `layer=…,removal=…` form was considered and rejected for exactly that reason, and so was the per-file header that carried one).

**`internal/` is Go's import boundary, not a removal class.** It keeps a package
out of the public API; it says nothing about whether the app survives without
it. Roughly half the packages under `internal/` are servants — `nats`, `dagnats`,
`goakt`, `collab`, `natswire`, `search`, `llm`, `datastar`, `components` — each removable
with the capability it serves (its row says so). The other half is
core because core wiring names it: `auth`, `db`, `dbschema`, `queue` (the SSE
Hub), `rbac`, `server`, `secrets`, `observability`. Read the row,
never the directory.

**Enforcement.** The registry is data and its consumers are generated or
checked: a package under `internal/` or `features/` that no row owns fails
`internal/capabilities`, a row whose `Dirs`/`Files` do not exist fails too, and
a unit that mounts itself is reached through the generated
`internal/server/units.gen.go` (`Capability.Register`), so the composition root
never names it. A per-file removal-class header coming back fails the no-legacy
guard — the class is not written twice.

## Rule of thumb for agents

Look the package up in `internal/capabilities` (or ask `gogogo`/`docs/unit-contracts.md`
for the row). **Never delete a `core` row without asking. Never keep a
`feature` row in production if the domain doesn't need it.**

`feature` and `servant` rows are free to delete: the row names the dirs and files
the unit owns, and a unit that mounts itself (`Register`) has no line in the
composition root to chase. A unit that does not is removed with its wiring call
(`BootChi` in `internal/server/chi.go`, `cmd/web/main.go`).

## Demo-only markup

Some surfaces exist only to advertise the template itself: the
`TechStack` stack key the State/Stack panel renders (the Stack button), and the demo-accounts
block on `/login` (the seeded pair, their roles, and the Casbin
exercise). They teach gogogo's architecture and say nothing about a
product's own domain, so a product that removed the demos must delete them.

The machine handle is a `data-demo="<name>"` attribute on the element's
wrapper. Two ship: `data-demo="stack-key"` (every `TechStack`) and
`data-demo="demo-accounts"` (the login card). To strip them from a
product build:

```
grep -rn 'data-demo=' features/ internal/ web/
```

Delete each matched element (or the template branch around it). Tests
(`internal/components/techbadge_test.go`,
`features/authviews/login_test.go`) pin the handles, so an accidental
rename fails CI instead of shipping quietly.

## Removing a component

The flat stack composes every capability in two places, both inside
`internal/server/chi.go`: `BootChi` builds each handler, `buildChiMux` flattens
its routes onto the root with one `MountFeature` call.

`MountFeature` takes a `recipe.Provider`, not `(owner, router)`. A unit cannot
put routes on the tree without handing over the `Declaration` that says what
they are, so a mounted surface is always a graded one — the compiler enforces it.
The one escape hatch is `MountInfra(owner, reason, router)`, for a mount that
serves files or tooling rather than claiming a product surface (the sign-in
forms, pprof); it logs its reason at boot and a test pins the exact set of
callers. `auth` is neither: it declares `RoleAuthServer` because it issues the
credential every other surface is reached with.

A Feature is removed by `recipe uninstall <id>` (pristine files only); a servant
or core unit is a hand edit, because its consumers name it:

1. Delete the package directory (e.g. `features/todo/`).
2. Delete dependent packages listed in the `Depends on:` comment.
3. Drop the handler construction and `r.MountFeature(...)` line from
   `internal/server/chi.go` (and its test fixtures).
4. If it was a servant, also remove the `start*` call in `cmd/web/main.go`.
5. Run `go build ./cmd/web` (and the registry's tests) to catch anything left behind.

## Graceful degradation (UI rule)

Optional capabilities with UI must degrade through **signals, never 404s**:
the tab/button/hint renders only when a `todo.Signals` bool is true, and
that bool is registration truth (`config enabled && handler wired`), not
config truth. Precedents: `DagNatsEnabled` (tab + container + empty-state hints), `LLMEnabled` (AI tab). When you add a
removable capability with UI: add the signal, gate every page that renders it, record it
as `UISignal` in `internal/capabilities` — the conformance test fails if
the field or a `.templ` reader goes missing.

## What ships as what

The class is written once, as `Kind` in `internal/capabilities`, and the table
below is a reading aid, not a second source: a package's class is whatever the
row that owns it declares, and the registry's coverage test fails when a
package under `internal/` or `features/` has no owning row (it walks
recursively, so a subpackage like `features/chat/handlers` is covered by its
top-level unit's dirs).

| Package | Class | Remove by |
|---|---|---|
| `cmd/web/` | 🔴 CORE | Never — entry point |
| `config/` | 🔴 CORE | Never — env config |
| `internal/db/` | 🔴 CORE | Never — platform driver open (tursogo on desktop/server, ncruces on Android); importing it links the driver |
| `internal/dbschema/` | 🔴 CORE | Never — driver-free migrations + IDs/timestamps; shared with zero-CGO targets |
| `internal/secrets/` | 🔴 CORE | Never — age loader |
| `internal/queue/` | 🔴 CORE | Never — SSE Hub (every streaming handler names `*queue.SSEHub`) + goqite jobs + workers + retry |
| `internal/server/` | 🔴 CORE | Never — flat stack composition (BootChi + buildChiMux) |
| `internal/auth/` | 🔴 CORE | Never — argon2id + sessions (owned auth) |
| `internal/rbac/` | 🔴 CORE | Never — Casbin enforcer wired into the whole mux (`RBAC_ENABLED` decides whether it enforces) |
| `internal/natswire/` | 🟡 SERVANT | Dropped automatically with the todo recipe; also `--without crudwire` (refused while surviving code imports it) |
| `internal/demo/` | 🔴 CORE | Never — the fresh-clone way in (one idempotent seed) |
| `internal/observability/` | 🔴 CORE | Never — slog + tracing |
| `internal/hostgate/` | 🔴 CORE | Never — test-capacity gate (tune with `HOSTGATE_*`) |
| `internal/ui/`, `internal/uiregistry/`, `internal/icon/`, `internal/themes/` | 🔴 CORE | Never — one shell, the module registry, the icon set and the DaisyUI theme catalog |
| `internal/instance/` | 🔴 CORE | Never — instance identity used by the runtime |
| `features/app/` | 🟡 SERVANT | Delete it to drop `cmd/gui`'s dependency bundle; `cmd/web` never links it (handlers take their deps directly) |
| `features/authviews/` | 🔴 CORE | Holds the shared shell controls (theme, user menu, palette) every page renders; the login page itself is manual removal |
| `web/resources/` | 🔴 CORE | Never — embedded static assets |
| `internal/datastar/` | 🟡 SERVANT | Swap for another implementation, or delete + the wiring call in every page (manual) |
| `internal/components/` | 🟡 SERVANT | Shared UI (Toast, SessionBanner, OfflineBanner, RealtimeResync) — 14 importers, so removal is manual |
| `internal/nats/` | 🟡 SERVANT | Delete + wiring call (or `NATS_ENABLED=false`) |
| `internal/dagnats/` | 🟡 SERVANT | Delete `features/onboarding/` + `cmd/web/dagnats.go` too (or `DAGNATS_ENABLED=false`) |
| `internal/llm/` | 🟡 SERVANT | Delete + wiring call (or unset `GOAI_API_KEY`) |
| `internal/collab/` | 🟡 SERVANT | Delete `features/whiteboard/` too |
| `internal/goakt/` | 🟡 SERVANT | Delete `features/room/` + `cmd/web/goakt.go` too (or `GOAKT_ENABLED=false`) |
| `internal/search/` | 🟡 SERVANT | Delete the package + the search wiring; the SQL substring layer degrades rather than disappearing (the seam is swappable) |
| `web/resources/static/offline-outbox.js` + `sw.js` + `config/config.go` (offline-sync) | 🟡 SERVANT | Manual; `OFFLINE_SYNC_ENABLED=false` disables the page outbox and the NATS CRUD proxy together. On the async axis this is a mode, not one of the seven layers |
| `features/review/` (Genkit flows) | 🟡 SERVANT | The flow runtime behind the Review feature; `go mod tidy` drops Genkit + go-jev when the feature goes |
| `internal/capabilities/`, `internal/installer/` | 🟡 SERVANT | The installer itself: deleting breaks `cmd/gogogo`, not the web binary |
| `features/sounds/` | 🟡 SERVANT | Delete the package + its consumers (the checklist lives in `features/sounds/sounds.go`) |
| `features/credits/` | 🟡 SERVANT | Optional ledger (`CREDITS_ENABLED=false` already the default) |
| `features/onboarding/` | 🟡 SERVANT | The workflow engine side of the durable run — goes with `internal/dagnats/` |
| `features/genui/` | 🟡 SERVANT | The rendering capability behind Chat; one bundle with `features/chat/` — delete both |
| `features/todo/` | 🟢 FEATURE | Delete package + wiring call |
| `features/chat/` | 🟢 FEATURE | Bundled into the `genui` unit (chat imports genui components, so both go together) |
| `features/review/` | 🟢 FEATURE | Delete package (its Register) + regenerate `internal/server/units.gen.go` + `go mod tidy` (drops genkit + go-jev) |
| `features/whiteboard/` | 🟢 FEATURE | Delete package + `internal/collab/` |
| `features/notes/` | 🟢 FEATURE | Manual: delete the dir + its roots in `buildChiMux` + the `[]Module` entry in `internal/ui/modules.go` |
| `features/room/` | 🟢 FEATURE | The room demo page; the engine behind it is the `goakt` servant (either class is accepted for this dir — both units own it) |
| `features/config/` | 🟢 FEATURE | Delete package + wiring call |
| `features/account/` | 🟢 FEATURE | Delete package + wiring call |


## The unit registry

The generated [unit contracts](unit-contracts.md) is the canonical per-unit map:
it is rendered from `internal/capabilities` and pins each unit's kind, dirs,
routes, runtime off and removal path. The table above is the directory view; a
directory can host more than one unit (for example `features/review/` holds
the `review` feature and the `genkit` servant).

- **Core:** `appconfig`, `auth`, `database`, `demo-seed`,
  `hostgate`, `instance`, `observability`, `queue`, `rbac`, `recipe`, `secrets`,
  `server`, `shell` (plus `cloudcfg`, `license` — see registry).
- **Servant:** `app`, `capabilities`, `collab`, `components`, `credits`, `crudwire`,
  `dagnats`, `datastar`, `delivery`, `desktopboot`, `genkit`, `genui`, `goakt`, `graph`, `i18n`, `llm`, `nats`,
  `offline-sync`, `perf`, `search`, `sounds`.
- **Feature:** `account`, `chat`, `config-view`, `dashboard`, `notes`, `notifications`, `review`,
  `room`, `todo`, `whiteboard` (all self-mounting via `Capability.Register`).
  `graph` and `license-activation` are servants (manual mounts, not installable recipes: the panorama host and the standalone activation page).

## Bundled receipts (ownership, not installed registrations)

Every self-mounting bundled unit carries a receipt in `.recipes/<id>.yml`
(front-matter declaration + pristine hashes of its `features/<id>/` tree).
`gogogo recipe status` reports each one as pristine when the tree matches;
`gogogo recipe uninstall <id> --yes` removes the pristine files, drops its
policy block, its sidebar entry in `internal/ui/modules.go` (plus the viewer
lookup beside it) and its `docs/domain/<id>.md` card, regenerates
`recipes.gen.go` and `units.gen.go`, and leaves a building tree. Because the bundled set mounts via `units.gen.go` (registry),
`recipes.gen.go` deliberately skips bundled Register paths: bundling them
there would double-mount and panic at the route-claim gate. `config-view`
is the one bundled unit without a `<id>.yml` receipt: its routes are
admin-only (`p, admin, /config…`), so the user-owned recipe policy block
cannot express them; its declaration is documented in the registry instead.
`graph` is a servant (the panorama is a wired capability over the registry,
not a copyable slice), and `dashboard` is a recipe by kind but a host by role:
hosts are recipes too (they mount via `Register`). `dashboard` hosts
`dashboard.card` — it knows its numbers from
`ListTodosByOwner` (open/total) and `CountUnreadInApp` (unread inbox), lists one
card per installed recipe (its rail destination), then renders
`SlotRegistry.Fragments(SlotDashboardCard)` for out-of-tree contributions;
`graph` renders the capability/recipe map itself. There is no example bundle
directory: the worked recipes are the bundled ones in `features/`, which carry
their own receipts, and a bundle is something you point `recipe install` at. Kiosk is the worked instrumentation
example — a closed-menu parser with
on-device voice and one declared outcome (a success/total pair over its own
table, `recipe describe kiosk`). It ships **bundled**, like the other demos:
the code lives in `features/kiosk`, the receipt in `.recipes/kiosk.yml`, and
the registry row is what says it is a feature — so it mounts by default and
`recipe uninstall kiosk` removes it like any other. `features/todo` stays the
in-tree reference slice. New cost: none — deleting a bundled unit is
`recipe uninstall <id>` (see `docs/features.md`).

## Recipes vs a copy-paste registry: what shadcn does and what we do

shadcn's registry is distribution only: `add` copies files and records
deps; there is **no uninstall** (remove = delete files by hand) and no hash
receipt — an update is an overwrite (`--overwrite`), so local edits are
clobbered without a three-way merge. gogogo goes further on purpose: the
receipt stores pristine hashes, the drift check classifies pristine /
modified / deleted, and `update` keeps user edits (three-way via git) while
`uninstall` removes only pristine. That ownership is why bundled receipts
must live in `.recipes/` even for in-tree units.

What gogogo does that a copy-paste library does not — the same ownership
pillar ("traditional libraries create dependency relationships; shadcn/ui
creates ownership relationships"), taken further:

1. **A vertical slice, not a fragment.** shadcn copies one UI component;
   a recipe is a vertical slice — page + handlers + components + tables +
   queue jobs + policy rows: an owned product surface, not files dropped
   in a pile. And the declaration is *applied* by the engine (schema via
   seal, policy rows), not merely shipped: receipt/code drift fails the
   build (no anchors).
2. **Receipt + drift.** shadcn has no hash check and no notion of what
   changed after the copy; `recipe status` answers pristine / modified /
   deleted per file, so "your edit vs upstream's edit" is never a guess,
   and `update` keeps your edits instead of overwriting them.
3. **A lifecycle, not add-only.** `recipe uninstall` (pristine-only),
   `recipe status`, `recipe outdated` (the version verdict, exit 3) and
   `recipe list` / `describe` / `invoke` — discovery and exit under the
   same noun that installs. shadcn's own docs name the cost of ownership
   (manual updates, you're the maintainer): gogogo prices it in. The
   receipt stays when the recipe is removed, because the data still has
   an owner.

Removal is **not** the recipe mechanism, and it is not scaffold-time either:
the keep/drop list ("trim") was retired — `gogogo new` copies the whole
template, and `.gogogo/shape.yml` only narrows the *entrypoints* a tree ships
(`full`/`web`/`api`/`desktop`/`gui`/`mobile`, gated by `make check-shape`; see
[Scaffold choice](research/scaffold-choice-2026-10.md)). So a servant or core
unit is removed **by hand** — delete the dirs the row owns and the wiring line
it names (`BootChi`, `cmd/web/main.go`) — while a Feature goes through
`recipe uninstall <builtin>`, which removes only pristine files and
regenerates the registration.

`graph` is a servant, not a recipe: it renders the recipe map, so making the
panorama itself installable would be recursive, and it carries no receipt, so
`recipe uninstall graph` could never honor a feature contract. Servant fits —
the binary works without it and loses the panorama capability — and it is the
kind of unit a product deletes by hand when it does not want the map. The rail
lists recipes only; servant/core surfaces (graph, config, dashboard-the-host)
live in the account menu.

A scaffolded `AGENTS.md` may still carry a `## Trim provenance` section with a
`removed:` line: it is read (`gogogo migrate` labels per-file impact by whether
the owning unit survived) for trees written while the scaffold trimmed. A new
scaffold records `removed: none`, which no longer means "nothing to delete" —
the class on the row is what answers that.

## Cross-package test dependencies

Tests come along with the package you remove, **except** when a test in
another package imports the deleted one. Check these when you remove a unit:

| If you remove… | Delete these packages | Watch for |
|---|---|---|
| **Todo** | `features/todo/`, `internal/natswire/` (auto-dropped crudwire servant) | its own tests come automatically |
| **Whiteboard** | `features/whiteboard/` (including `static/`), `internal/collab/` | its own tests come automatically |
| **DagNats** | `internal/dagnats/`, `features/onboarding/` | ⚠️ `features/todo/handlers/onboarding_test.go` and `internal/capabilities` reference it |
| **NATS** | `internal/nats/` | ⚠️ `internal/collab` may depend on NATS |
| **OfflineSync** | `config/config.go` (`OFFLINE_SYNC_ENABLED`), `sw.js`, `features/todo/handlers/bridge.go` | `internal/natswire/wire_test.go` + `features/todo/handlers/bridge_test.go` cover create/toggle/delete/clear_completed e2e with JetStream |
| **LLM** | `internal/llm/` | ⚠️ `features/todo/handlers/suggest_test.go` |
| **Turso queries** | (only layer) | There is no strategy switch anymore: handlers call `dbgen.*` directly |
| **Idempotency** | `internal/dbschema/migrations/0001_init.sql` (`todos_idem_key_unique`) + `features/todo/handlers/mutations.go` | Drop the partial unique index and the `GetTodoByIdemKey` dedupe branch, then the `idem_key` query param from `todo_list.templ` |
| **Sounds** | `features/sounds/`, `web/resources/static/cuelume.js`, `web/resources/static/cuelume/` | Drop `@sounds.SoundAssets()` from page layouts and `@sounds.SoundSwitch()` from each page's `*Sound()` wrapper. |

**After any removal, run `make test`** (not a bare `go test ./...` — that
compiles `cmd/desktop`/`cmd/gui`/`cmd/mobile`, which need GTK + WebKit or the Android SDK; see
[desktop & mobile](desktop-mobile.md)). If a compilation error mentions the
deleted package in a test file, delete that test file too. Cross-package tests
that import a removed package are the usual culprit; `make check-flatdeps` and
`make check-surface` catch the wiring half before you build.

## Related

- [Architecture](architecture.md)
- [Features](features.md)
- [Native boundary](exception-to-go.md) — why `native` is an implementation boundary, not a fourth layer.