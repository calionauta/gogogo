# Architecture — LLM Entrypoint

> This file is the **canonical entrypoint for LLM agents** navigating the template.
> Each row describes one component: where it lives, what it depends on, and how to remove or replace it.

---

## Principles

- **Unified build.** One `go build ./cmd/web` compiles everything — no build tags. The database drivers (Turso `turso`, ncruces `sqlite3`) are always compiled in, so nothing is gated behind a tag. Opt out at runtime with env vars (`NATS_ENABLED=false`, `DAGNATS_ENABLED=false`).
- **Features in `features/`**, infrastructure in `internal/`. Features depend on infra, never the reverse.
- **Wiring in `internal/server/chi.go` → `BootChi` + `buildChiMux`**. Every feature exposes `Routes()`; `buildChiMux` flattens each capability's router onto one chi router with a single `MountFeature` call.
- **Startup order in `cmd/web/main.go`** (see diagram below).

---

> **Removal class in the registry.** Every removable-or-toggleable unit is one row in `internal/capabilities`, and the row declares its class on a **single axis**: `Kind` = `core` | `servant` | `feature` — the same three words everywhere (code, JSON, docs, UI). The class says what happens if you delete it (binary breaks, binary loses capability, or pure demo). The **directory is the layer** — `internal/` is infrastructure, `features/` is product — so there is no separate `layer` axis to keep in sync. See `docs/scope-taxonomy.md` (normative); the registry is the only place the class is written.

> The registry's coverage test walks `internal/` and `features/` and fails when a package no row owns, when a row's `Dirs`/`Files` do not exist, and when a self-mounting unit (`Capability.Register`) is also imported by the composition root. A per-file removal-class header coming back fails the no-legacy guard.

> **Security map.** Sessions, RBAC, step-up, audit retention, CSP reporting, secrets/email and the residual risks are in [docs/security.md](docs/security.md). The normative agent checklist is in [AGENTS.md](AGENTS.md#security-invariants-agent-gate).

> **Native boundary (not a layer).** `native` is a reserved implementation boundary, not a fourth removal class. There is no Zig code or toolchain in this repo. If a justified case ever arrives, the Go API lives in its normal package (`internal/<thing>/` with its capability row) and Zig sources stay inside it behind a small C ABI — see `docs/exception-to-go.md`. Do not create a top-level `native/` directory speculatively.

## Decision log

Decisions that were expensive to reach and would be expensive to re-derive.
Each entry says what was decided, why, what it now constrains, what it costs,
and the condition that would overturn it. **Delete an entry when it stops being
true** — a stale decision is worse than no decision. The narrative history stays
in [docs/architecture-decision.md](docs/architecture-decision.md) and
[docs/stack-tradeoffs.md](docs/stack-tradeoffs.md); this log is the current
answer.

### The notification engine stores the messages; the app keeps no second row

**Why** two rows for one fact drift apart, and only the store can dedupe a
retried trigger by `transactionId`. **Constrains** every read and write of the
inbox goes through `features/notifications.Inbox`; there is no `notifications`
table, and the slice declares no table-backed metric. **Costs** the list is
feed + one message call per item, and delivering `in_app` now means running a
notify workflow. **Revisit if** the engine grows a feed that carries read flags
and bodies in one answer.

### The notify client talks to the mount in this process

**Why** the mount is a handler on this app's router, not a listener; loopback
would need a URL, a port and a second HTTP stack to be correct.
**Constrains** the engine must live in the same binary as the mount;
`NOTIFY_URL` is the only door for a different engine. **Costs** the client and
the engine share a process, so a panic in one is a panic in both. **Revisit if**
the engine becomes a separate deployment for one product.

### Delivery stays a three-transport seam, and `off` is the default

**Why** a channel that did not happen must stay visible as "not sent" rather
than be silently delivered by a template default. **Constrains** a new channel
is a `Sender` implementation plus one row in the recipe's declared channels.
**Costs** two ways to send email (`smtp` here, `notify` in the engine) that
differ in who owns the retry. **Revisit if** every product ends up on
`notify`, at which point `smtp` is dead weight.

### A metric may read a fact this app does not store

**Why** mirroring the engine's counts into a local table would recreate the
second writer the storage rule forbids. **Constrains** `recipe.Count` may set
`Source: api` with a relative path; the slice that owns the surface fills
`register.APIRef`, resolved at render because registration order is
alphabetical. **Costs** a dashboard card that disappears when the engine is off,
and a metric that is only as fresh as its endpoint. **Revisit if** a reading
needs to survive the engine being off.

### An opt-out layer degrades in the page, never into a 500

**Why** `NATS_ENABLED=false` and friends are documented ways to run this
template; a route that 500s turns a supported configuration into a broken one.
**Constrains** every slice that depends on an engine renders the "not running"
state and keeps its region id, title and patch targets intact. **Costs** each
such slice carries a degraded branch and its own copy in two locales. **Revisit
if** a layer becomes non-optional in every shape.

### Two surfaces, and the evolution one never ships

**Why** an operator rewriting a checkout and a product's user asking a question
are different trust boundaries. **Constrains** `cmd/gogogo` + `cmd/gogogo-mcp`
are developer-only; product access is `cmd/product-mcp`, the web routes and
`POST /api/ext/invoke`, fenced by session and RBAC. `cmd/check-product-boundary`
fails if either half imports the other. **Costs** the product surface needs its
own descriptors and tests. **Revisit if** a product ships the toolchain to its
users, which the boundary check exists to prevent.

### One schema, a driver chosen by target, one loader

**Why** two engines would need two migrations and two ways to be wrong.
**Constrains** tursogo for web/desktop, ncruces for gui/mobile; all driver
loading, cache repair and the cross-process lock live in `internal/dbload`.
**Costs** a driver swap is a DSN plus one build-tagged file, not a config knob.
**Revisit if** a target's engine cannot express the schema.

### A recipe is read before it is installed, and its receipt pins what it copies

**Why** a slice that is copied blind stops being upgradable and its declaration
drifts from the file. **Constrains** `recipe source <id>` prints without
writing; installing writes a receipt with content hashes, and editing a
recipe-owned file requires `recipe receipts --write`. **Costs** a deliberate
two-step for every reuse. **Revisit if** receipts become generated at build
time instead of committed.

### Auth is owned, not delegated

**Why** a template that outsources identity cannot state what it audits.
**Constrains** sessions, Casbin policies, step-up proof for sensitive mutations
and the audit columns (event, reason, subject, actor) are this repo's.
**Costs** password/TOTP/reset flows are code we maintain. **Revisit if** a
deployment must federate, which is an addition, not a replacement.

### i18n is on, and the default language is data

**Why** a literal default in Go drifts from the catalog and silently ships
English. **Constrains** strings come from `internal/i18n.T`, catalogs are named
after the tag, and the default is the first tag of `locales.yml`. **Costs** two
catalog entries for every new string. **Revisit if** a shape ships with one
language and no switcher — the switch stays, the default is still data.

### The two consoles stay separate, both operator-fenced

**Why** notify's console answers delivery questions (workflows it owns,
subscribers, integrations, analytics) and DagNats' answers engine questions
(runs, steps, the app's own DAGs). Neither is a superset: notify's runs appear
in both, the reminder DAG appears only in DagNats. **Constrains** each console
is fenced by session + admin + `ADMIN_EMAILS`, and neither is a product feature.
**Costs** two operator URLs and two audit surfaces. **Revisit if** notify's
console grows a full engine view, or the app's own DAGs move into notify.

---

## Layer taxonomy

Every component belongs to one of three removal classes, declared by its capability row:

| Class | Meaning | You would… |
|:------|:--------|:-----------|
| **Core** 🔴 `Kind: core` | Binary does not work without it. | Customize, never remove. |
| **Servant** 🟡 `Kind: servant` | Binary works but loses capability if removed. The row names what goes with it. | Swap for an equivalent, or delete + remove wiring call. |
| **Feature** 🟢 `Kind: feature` | A demo/add-on. Depends on other packages (listed on the row). | Delete the package + dependent packages + remove wiring call. |

---

## Features (features/)

These are **product-level demos** — what the end user sees. All are Feature layer: you can remove, replace, or keep them.

| Feature | Package | Class | Router wiring | Remove by |
|---------|---------|:-----:|---------------|-----------|
| **Auth** | `internal/auth/` + `features/authviews/` | 🟢/🔴 | `a.Handler()` mounted at `/api/auth/` in `buildChiMux` | Delete the login UI package; the middleware stays |
| **Config + admin users + audit** | `features/config/` | 🟢 FEATURE | Mounted at `/config` in `buildChiMux` | Delete package + remove call. Page is auth-gated; secrets are masked via `mask.go`; user roles, session revocation and the `security_events` panel/CSV are admin-only. |
| **Todo** | `features/todo/` | 🟢 FEATURE | `todoH` mounted at `/todo` + `/api/todos` in `buildChiMux` | Delete package + remove block |
| **Whiteboard** | `features/whiteboard/` + `internal/collab/` | 🟢 FEATURE | `wbH` mounted at `/whiteboard` + `/api/whiteboard/` in `buildChiMux` (one argument per line, so a removal drops exactly its lines) | Delete both dirs + remove call |
| **Notes** | `features/notes/` (shares `internal/collab/`) | 🟢 FEATURE | `notesH` mounted at `/notes` + `/api/notes` in `buildChiMux` | Delete dir + remove call (+ sidebar entry in `internal/ui/modules.go`, seed, capability entry) |
| **Onboarding** | `features/onboarding/` + `internal/dagnats/` | 🟡 SERVANT (bundle) | `mountOnboarding` after the composition (no-op when `DAGNATS_ENABLED=false`) | Delete both + remove call (the registry's `dagnats` unit owns both) |
| **Room demo** | `features/room/` + `internal/goakt/` | 🟢 FEATURE | `roomH` mounted at `/room` in `buildChiMux` (nil-able; no-op when `GOAKT_ENABLED=false`) | Delete both dirs + remove call |
| **Chat demo** | `features/genui/` (catalog) + `features/chat/` (conversation) | 🟡 SERVANT (bundle) | `chatH` mounted at `/chat` + `/api/chat/` in `buildChiMux` (one argument per line) | the `genui` installer unit (dropped by the `minimal`/`no-ai` presets) — or delete both dirs + remove calls + the `chat` entry in `internal/ui/modules.go` + mux-table elements + `genui_stubs_test.go`) |
| **Persistence (single store)** | `internal/db/` (migrations + sqlc queries) | 🔴 CORE | `db.Open(cfg)` in `BootChi` | Core data layer; customize, never remove |

> **⚠️ Auth is a mixed package.** The **login UI** (login page, shell controls) is 🟢 FEATURE — replace with OAuth, SSO, etc. The **auth middleware** (`LoadAuthFromCookie`) is 🔴 CORE — the app's security model depends on it. They live in the same package for cohesion; if you replace the UI, keep the middleware functions.

---

## Infrastructure (internal/)

These are the **plumbing layers**. Each is independently replaceable.

| Component | Package | Class | Startup | Swap / Remove by |
|-----------|---------|:-----:|---------|------------------|
| **Database + Auth** (Turso/SQLite + owned sessions) | `internal/db/` + `internal/auth/` | 🔴 CORE | `db.Open(cfg)` + `auth.New(...)` in `BootChi` | Replace with your own DB + auth stack |
| **Config** | `config/` | 🔴 CORE | `config.Load()` in `main.go` | Add/remove env vars |
| **Queue + SSE Hub** (goqite) | `internal/queue/` | 🔴 CORE | Built in `BootChi` (chi queue + workers) | Replace goqite with Redis; SSE Hub is in `ssehub.go` |
| **Event bus: NATS JetStream** | `internal/nats/` | 🟡 SERVANT | `startNATS(cfg)` in `main.go` | Remove `startNATS` call; falls back to in-memory fan-out via SSE Hub |
| **CRUD proxy (offline sync)** | `internal/nats/` + `internal/natswire/` | 🟡 SERVANT | Installed by `AttachJetStream` (publisher + consumer) | Detach call; toggle via `OFFLINE_SYNC_ENABLED=false` (default on) |
| **DagNats** (workflows) | `internal/dagnats/` | 🟡 SERVANT | `startDagNats(cfg, ...)` in `main.go` | Remove call + delete package |
| **CRDT + Sync** (Loro) | `internal/collab/` | 🟡 SERVANT | Wired in `BootChi` (persister + DocStore shared by whiteboard/notes) | Delete with the whiteboard unit (whiteboard+collab+notes) |
| **SSE helpers** (Datastar) | `internal/datastar/` | 🟡 SERVANT | Imported by handlers | Replace with your own SSE rendering |
| **Secrets** (age) | `internal/secrets/` | 🔴 CORE | `secrets.Load(appName)` in `config.Load()` | Remove call; env vars work without it |
| **LLM client** (GoAI) | `internal/llm/` | 🟡 SERVANT | Built in `BootChi` | Remove env var; UI auto-hides the Suggest button. *The package stays if you add your own AI feature — only the demo Suggest route is removable.* |
| **UI shell + assets** | `internal/ui/` (one shell), `internal/components/assets.templ` | ✅ CORE | Every page renders the one DaisyUI asset block; visual variety is DaisyUI themes | Remove the theme picker from the shell footer to drop theme switching. See [UI themes](docs/ui-themes.md). |

> **🔴 CORE** = keep or replace the whole stack.  
> **🟡 SERVANT** = you could remove it and still serve pages, but lose cross-instance broadcast, async jobs, etc.  
> **🟢 FEATURE** = pure demo. Delete the package, remove the wiring call, nothing breaks.

## Offline strategy for record features (todo, CRUD rows)

Turso/SQLite is a server-side database — it **cannot work offline natively.** Features like the todo app that hit it directly fail when the client loses connectivity. Here is the recommended strategy for our stack:

### Recommended: Service Worker + Background Sync (Web)

```
Browser                          Server
┌──────────────────┐            ┌──────────────────────┐
│  IndexedDB cache │            │  Turso/SQLite         │
│  (Dexie.js)      │  ◄── HTTP ─┤  (source of truth)    │
│                  │            │                       │
│  Service Worker  │  ── POST ─►│  Record SSE           │
│  (Background     │  (replay   │  (when online)        │
│   Sync API)      │   offline) │                       │
└──────────────────┘            └──────────────────────┘
```

**How it works:**
1. A **Service Worker** intercepts all fetch requests to the app API
2. Online: requests pass through normally; responses are cached in an **IndexedDB** store
3. Offline: GET requests read from the cache; POST/PUT/DELETE requests are queued in IndexedDB
4. On reconnect, the Service Worker uses the **Background Sync API** to replay queued mutations
5. The record SSE stream auto-reconnects; the SW re-subscribes on the `online` event

**Pros:** ✅ Preserves record sync when online | ✅ Zero backend changes | ✅ SW survives tab close
**Cons:** ❌ Requires client-side JS (not available in all Wails webviews) | ❌ Conflict resolution is LWW only

### Alternative: Loro CRDT as sync layer (like the whiteboard)

For features that need **conflict-free offline editing** (not just offline queuing), use the same Loro CRDT architecture the whiteboard uses:

1. Store the feature's data as a Loro document (JSON-like map/list)
2. Persist Loro snapshots to Turso (the collab Persister)
3. Use SSE Hub (in-process) + NATS (cross-instance) for realtime sync
4. Loro CRDT handles merge conflicts automatically

**Pros:** ✅ True offline-first (edit anywhere, merge automatically) | ✅ CRDT convergence
**Cons:** ❌ Loses per-record push for record-level events | ❌ Data not directly queryable row-by-row via HTTP

### Decision: When to use each

| Scenario | Strategy | Why |
|----------|----------|-----|
| Simple CRUD (todo, forms) | SW + Background Sync | Record SSE works; LWW is fine for single-owner data |
| Collaborative editing (whiteboard, docs) | Loro CRDT | Conflict-free merge is essential for multi-user |
| Read-heavy, write-rare (catalog, settings) | SW cache-only | No offline writes needed; stale-while-revalidate is fine |

The **whiteboard already uses Loro CRDT**. For the **todo feature**, SW + Background Sync is the implemented path — `web/resources/static/sw.js` intercepts `/api/*` mutations, queues them in IndexedDB, and replays them via Background Sync on reconnect; the shared **`OfflineBanner`** (`internal/components/`) surfaces the offline/syncing/online state to the user. This preserves record sync while keeping the KISS offline-queue option.

**Replay dedup (unique `(owner, idem_key)` index).** The server generates row IDs, so a naive replay of a queued POST creates a duplicate. The fix: `createForm` sends a fresh `idem_key` UUID in the form body, and the create path looks up an existing row with the same `(idem_key, owner)` and returns it in place of the inbound create. The unique index `(owner, idem_key)` is the race-condition safety net: two concurrent requests racing the lookup see the second one fail at the DB layer. UPDATE/DELETE handlers are not covered: toggles are naturally idempotent (two flips cancel out), and delete-on-already-deleted is a benign 404. Onboarding start (DagNats workflow trigger) accepts a small duplicate-cost on replay — the second run creates a second set of example todos, but the durable workflow tracks them as separate runs.

---

### The three async layers — how they compose

```
                ┌──────────────────────────────────┐
                │  goqite queue (SQLite-backed)     │  ← Core: background jobs
                └─────────┬────────────┬───────────┘
                          │            │
                          ▼            ▼
              ┌──────────────────┐  ┌───────────────────┐
              │    SSE Hub       │  │  DagNats workflows│
              │ (in-process fan) │  │  (Servant 🟡, :8090)  │
              └────────┬─────────┘  └────────┬──────────┘
                       │                     │
                       ▼                     ▼
              ┌──────────────────────────────────┐
              │         Browser SSE               │
              │        (Datastar)                 │
              └──────────────────────────────────┘

              ┌──────────────────────────────────┐
              │   NATS JetStream                 │  ← Servant 🟡: cross-instance event bus
              │                                   │
              │  ▲ WebSyncWorker publishes ops    │
              │  ▲ DagNats persists workflow      │
              │  ▼ SyncWorker receives ops         │
              └──────────────────────────────────┘
```

- **goqite** (Core 🔴): every feature's async work. Worker pool streams progress via SSE Hub.
- **SSE Hub** (Core 🔴, in `internal/queue/ssehub.go`): in-process fan-out to browser tabs via Go channels. Per-client channels, replay buffer, backpressure. **Does not cross the NATS boundary** — it is purely in-process.
- **NATS JetStream** (Servant 🟡): cross-instance event bus. Used by:
  - Whiteboard sync — shapes published directly via `WebSyncWorker.nc.Publish()` to subject `app.sync.<docID>` (bypasses SSE Hub entirely)
  - DagNats — workflow engine uses JetStream for durable state
  - Ephemeral hub signals — `SSEHub.AttachEphemeral` bridges `Send`/`Broadcast` (chat answers, progress, toasts) on `app.ephemeral` (core NATS, best-effort); record and doc fan-out stay on their own wires
  - Desktop Leaf Node — optional edge sync
  - Todos — one fact published through `features/todo/bus.go`: the SSE hub locally and the APP_CRUD stream for other instances (one durable per instance, origin-tagged so an instance ignores its own echo).
- **DagNats** (Servant 🟡): durable multi-step workflows as declarative JSON. Uses NATS JetStream for state.
- **GoAkt** (Servant 🟡): entity actors (one grain per room: roster + presenter lock, supervised). Standalone, no network.

---

## UI (DaisyUI + themes)

DaisyUI v5 is compiled into the binary; the visual variety is a set of DaisyUI
themes (`light`, `dark`, `lofi`, `dim`). The shell's sidebar carries the theme
picker, which sets the `$theme` signal (`docs/ui-themes.md`).

**One markup, one vocabulary.** Pages render inside `internal/ui.Shell` with
the one asset block (`internal/components.Assets()`); DaisyUI classes style
every page and an SSE patch renders the same components everywhere. Themes
are palettes over that single markup — never a second bundle, never forked
templates.

---

## Startup order (cmd/web/main.go)

```
main.go
  ├─ config.Load()              ← 🔴 Core: reads env vars + age secrets
  ├─ server composition (BootChi) ← 🔴 Core: Turso + queue + mux
  │   └─ buildChiMux(...)         # flattens one router per capability; GET / redirects (home.go)
  │       ├─ static files         🔴 Core
  │       ├─ auth routes          🟢 FEATURE UI + 🔴 CORE middleware
  │       ├─ todo routes          🟢 FEATURE
  │       ├─ onboarding mount     🟢 FEATURE (after the composition)
  │       ├─ whiteboard routes    🟢 FEATURE (shares DocStore + persister)
  │       └─ notes/room/chat/credits routes (room nil-able)
  ├─ startDagNats(cfg, ...) ← 🟡 SERVANT: boots engine (NATS on :4222)
  ├─ startGoAkt(cfg)            ← 🟡 SERVANT: boots room actors (standalone, no network)
  ├─ startNATS(cfg)             ← 🟡 SERVANT: connects or starts embedded NATS
  └─ Serve(addr)                ← 🔴 Core: serves HTTP
```

> **OfflineSync toggle.** The entire offline sync stack is gated by `cfg.OfflineSync.Enabled`. When `false`: the CRUD publisher stays nil, the CRUD consumer no-ops, and no NATS CRUD stream is created. Set `OFFLINE_SYNC_ENABLED=false` in production for an always-online deployment with zero overhead.

> **Note on startup order:** the flat stack boots the database and queue before the optional engines, so JetStream-dependent wiring attaches after `startNATS`, not during the initial composition. The whiteboard's `WebSyncWorker` publishes to NATS directly, which is why it works regardless of boot order.

---

## Adding a new feature

0. Scaffold it — never copy a slice by hand:
   `go run ./cmd/gogogo new feature <name>`. It writes `features/<name>/handlers/chi.go`
   + `components/page.templ`, wires `BootChi`, registers the capability unit, adds
   the RBAC rows, regenerates the generated docs, and proves the build
   (`templ` → docs → registry conformance → `check-flatdeps` → `go build ./cmd/web`).
   Read the unit's card in [`docs/unit-contracts.md`](docs/unit-contracts.md) first:
   it lists the routes and generated queries the unit already owns.
1. Grow the slice in `features/<name>/handlers/` + `components/` (Templ), calling
   `dbgen.*` directly and streaming through the SSE Hub.
2. A feature never imports another feature's domain: only `features/authviews`,
   `features/sounds` and `features/genui/components` are shared leaves — the rest
   fails `cmd/check-flatdeps` (so a removal never breaks a neighbour).
3. Add the unit's row in `internal/capabilities` (`Kind`, `Dirs`/`Files`, and
   `Register` when it mounts itself) — `TestRegistryCoversPackages` fails a
   package no row owns.
4. Add the RBAC row for each route in `internal/rbac/casbin/policy.csv`; the
   coverage lint walks the real handlers and fails a route with no `user` row.
5. Add a row to the Features table above and, if the unit is offered to the
   installer, a removable unit with its strips.

New infra goes in `internal/<name>/`. Same pattern: create the package, wire it
in `main.go` or `chi.go`, add the registry row (`internal/capabilities`), and
state there whether it is core, servant, or feature — `internal/` alone does not
answer that (about half of it is servant).

---

## File tree

```
cmd/web/main.go            Entry point (chi flat stack + goqite + SSE Hub + DagNats + NATS)
cmd/gui/main.go            Native window (gogpu/ui over the same Turso/sqlc store, no HTTP) 🟢 FEATURE
config/config.go           Env-based config (incl. BUILD_LABEL/COMMIT)
internal/db/               Turso open + migrate + sqlc queries
features/                  Demo features (🟢 FEATURE, except auth middleware 🔴)
  authviews/                 Login page + shell controls (theme, user menu, palette; middleware in internal/auth 🔴)
  app/                       AppContext bundle for cmd/gui only (🟡 SERVANT — cmd/web never links it)
  config/                    Admin-only /config: masked env, user roles/sessions, audit panel/CSV (🟢 FEATURE)
  todo/                      Todo MVC (the reference implementation)
    handlers/                  HTTP routes + SSE stream + onboarding
    components/                Templ components (layout, todo_item, todo_list) — offline indicator is the shared `OfflineBanner` in `internal/components/`
  whiteboard/                Collaborative canvas
internal/                  Infrastructure
  queue/                     goqite + SSE Hub + workers + retry + handler registry
  nats/                      Embedded NATS + JetStream handle + CRUD wire
  dagnats/                   DagNats client + workflow definitions
  collab/                    Loro CRDT + DocStore + sync workers + presence
  llm/                       GoAI LLM client + simulated client (SSE-streaming suggest)
  components/                Shared UI helpers (Toast + OfflineBanner offline indicator)
  datastar/                  Datastar SSE rendering helpers
  secrets/                   age-decrypted secrets loader
internal/server/chi.go       BootChi + buildChiMux (composition root)
web/
  resources/static/          Embedded JS/CSS assets (app.min.css, chrome.css, sw.js, theme.js)
```

### Routing notes

- **One router, flattened feature tables.** Each capability exposes `Routes() chi.Router` with absolute patterns; `MountFeature` (`internal/server/route.go`) flattens it onto the root. A duplicate method+pattern panics at boot naming both owners, and a known path with an unknown method answers 405.
- **`MountSubtree` keeps the full request path** (`/api/auth`, `/static`, `/static/wb`, `/static/notes`): those handlers trim their own prefix, so chi must not rewrite it.
- **Feature assets stay on their own subtree** (`/static/wb/`, `/static/notes/`): each feature embeds and serves its own bundle, and the core `/static` mount never carries it.
- **No catch-all page.** An unmatched URL is a 404 from the router — register a page route inside its feature's `Routes()`, never at the composition site, or it is invisible to the duplicate guard and the route inventory. `/` is a core redirect (`internal/server/home.go`), not a page.
