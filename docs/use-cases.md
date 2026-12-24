# Use cases — what each core / servant / recipe is for

Who this is for: you (or your agent) described a product need and want to
know which pieces of the template carry it — before running `advise`,
and in business language rather than registry ids. Each entry names
canonical cases it **enables** and one line it **is not for**.
Switch-off mechanics (env flag vs deletion) are in
[scope-taxonomy](scope-taxonomy.md#removing-a-component); this page is
about *fit*, not removal.

Conventions: **core** is load-bearing (customize, never remove);
**servant** (`Kind: servant` — a wired library) serves other
capabilities (nothing user-facing disappears, but something stops working);
**feature** (`Kind: feature` — a terminal user surface, shipped as a recipe)
is a page or a journey that disappears when the recipe is uninstalled.

## Core

### `queue` — background jobs, retry, SSE fan-out (core)

What: goqite-backed persistent jobs + worker pool with retry
classification, plus the SSE hub that pushes updates to browsers.

- Nightly email reports, webhook retries with backoff, thumbnail
  generation, CSV exports — anything over ~50ms that must survive
  a restart.
- Live progress bars and toasts ("export at 60%") via SSE.

Not for: multi-step processes with state between steps (that is
`dagnats`); timers bound to one specific entity (no owner here).

### `database` — app data in Turso/SQLite (core)

What: sqlc queries, migrations, and seeds. No admin UI, no separate service.

- Todos, users, credits ledger, any CRUD the product owns.

Not for: realtime fan-out (that is `nats` + SSE Hub record-sync);
offline-first conflict resolution (that is `offline-sync` + `collab`).

### `auth` — cookie sessions + middleware (core)

What: login flow, session cookies, route gating. The middleware stays;
the login page itself is removable UI.

- Any product with accounts, per-user data scoping, auth-gated pages.

Not for: API-token auth for machines (not included); BYOK accounting
(that is `credits`).

### Plumbing (core, not a decision)

`server` (shared boot), `secrets` (age env loader),
`app` (deps bundle). You never keep-or-drop these;
skip this section when deciding.

## Servants (`Kind: servant`)

### `nats` — cross-process messaging (servant, env-blessed)

What: embedded NATS JetStream — broadcast, KV, streams, leaf nodes.
Runtime off: `NATS_ENABLED=false` (in-memory hub fallback).

- Second web instance behind a load balancer sharing live updates.
- Desktop edge syncing offline edits to the server (leaf nodes).
- Durable streams any consumer can replay (`app.sync.*`, `app.crud.*`).

Not for: single-process deployments (the hub covers fan-out; see
"Topology profiles" below). Deletion is manual (15+ importers carry
NATS types) — toggle, don't remove.

### `dagnats` — durable multi-step workflows (servant)

What: DAG engine over JetStream: retries, timeouts, signals
(suspend/resume), cron/webhook/NATS/HTTP triggers, DLQ with replay,
operator console at `/dagnats/`. Runtime off: `DAGNATS_ENABLED=false`.

- Onboarding drip that pauses until the user's first todo, then resumes.
- Nightly pipeline: fetch → transform → notify, each step retried.
- Approval flows that wait days for a human signal.
- Agent pipelines (plan → code → test → review loops).

Not for: single fire-and-forget jobs (that is `queue`); per-step undo
on failure — DagNats retries and replays, it does not compensate
(see saga note below); timers owned by one entity (no owner here).

### `delivery` — transport seam (servant)

What: one `Sender` per channel (`internal/delivery`). `DELIVERY_TRANSPORT`
selects `off` (default), the in-process `smtp`, or the embedded `notify` engine
(an engine elsewhere needs `NOTIFY_URL`). The inbox is the engine's, not a
transport's: the slice triggers notify's own in-app workflow and the engine
stores the message, so no transport can become a second owner of it.

- Sending email without running a service (`smtp` reuses the auth relay).
- Handing every external channel to the engine that already owns providers,
  preferences, retries and the retry dedupe (`notify`).

Not for: deciding channels or addresses. The template ships `in_app` and
`email`; anything else is the provider's business (see
`docs/research/notify-2026-10.md`).

### `goakt` — entity actors with supervision (servant)

What: one addressable grain per room (connection-scoped roster plus an
exactly-one presenter lock), supervised with restart budget, idle
passivation. Standalone: no network, no discovery, no cluster.
Runtime off: `GOAKT_ENABLED=false`.

- Presenter/turn arbitration exactly one can win (KV stores and
  pub/sub cannot arbitrate — concurrent acquirers race there).
- Per-entity timers and connection-driven membership that rebuilds
  after a restart (soft state, never persisted).
- Supervised workers that must come back after a panic, with a
  retry budget instead of unbounded restarts.

Not for: converging data across replicas (that is `collab`/Loro);
fire-and-forget jobs (that is `queue`); multi-step DAGs with replay
(that is `dagnats`); cross-process placement (standalone only —
cluster mode is out of scope for this unit).

### `llm` — model calls (servant)

What: GoAI client behind an injectable interface (any OpenAI-compatible
provider), streaming, function-field injection for tests.
Runtime off: unset `GOAI_API_KEY` (suggest button hides).

- "Suggest a better title" buttons, streaming completions, BYOK
  metering via `credits`.
- Generative UI: the model picks cards/tables/sections from a fixed
  catalog and the server renders them (`features/genui`, demo at
  `/chat`). Unknown component types fail closed — the model never
  emits markup.

Not for: orchestration, memory, tool loops, supervision — single
calls only. Multi-step agent behavior is `dagnats` (pipelines), not this.

### `collab` — realtime convergence (servant, bundled with whiteboard)

What: Loro CRDT DocStore, sync workers, presence transport.
Never standalone (needs a producing feature: canvas, notes).

- Two cursors drawing at once, offline edits that merge without a
  server round-trip.

Not for: ownership or turn-taking (CRDTs converge data; they don't
elect owners — no locks, no presenter token).

### `credits` — AI metering + BYOK ledger (servant)

What: per-key usage accounting for metered LLM features.
Runtime off: `CREDITS_ENABLED=false` (default; unmetered but working).

- Pay-per-use AI features, customer API keys with quotas.

Not for: the model call itself (that is `llm`); subscriptions and
invoicing (not included).

### `entity-store` — where entities live (core)

What: Turso rows (server authority) vs Loro CRDT docs (converge without
a round-trip). One store per entity — picked at design time, not a
runtime switch.

- `sql`: accounts, billing, anything needing server truth.
- `crdt`: canvases and docs edited offline on flaky networks.

Not for: both at once per entity — one strategy per store.

### `offline-sync` — offline edits that arrive later (servant)

What: service-worker outbox + NATS CRUD proxy + idempotency.
Runtime off: `OFFLINE_SYNC_ENABLED=false`.

- Field techs selling with no signal; edits replay on reconnect.
- Desktop edge queuing CRUD while disconnected (leaf nodes).

Not for: conflict *resolution* on merge (that is `collab`); pure
read-only offline pages (a cached shell needs none of this).

### `sounds`, `datastar`, `components` (servants)

Small surface: UI sound cues (`sounds`, offered), rendering helpers and shared UI plumbing
(`datastar`, `components` — manual removal). Audible feedback and
theming only; no business logic depends on them.

## Features (user surfaces)

### `todo` — reference CRUD (feature, manual removal)

What: the MVC demo every pattern in this repo points at. Keep it as
the implementation reference; delete it manually when done reading.

### `notifications` — inbox + durable reminders (feature, manual removal)

What: the inbox page and its live stream, plus a reminder that survives a
restart. The delay is a DagNats `sleep` (`seed` → `wait` → `deliver`), and
`deliver` triggers the engine's in-app workflow: the engine stores the message
and its read flags, and this slice keeps no row of its own.

- Reminders, "tell the user later", and the per-message delivery record the
  engine keeps (`status`, `provider`, `errorClass`) — not a table of ours.
- A second producer is a `Deliver` call, not a new table: the onboarding
  welcome uses the same path.

Not for: per-channel addresses or preferences. Those belong to the external
provider (see `delivery`); the app keeps `users.email` and the inbox.

### Decision pairs (same need, different unit — pick once)

- **One job vs a workflow:** fire-and-forget with retry ("send this
  email", "resize that upload") → `queue`. Steps with state between
  them, waits, or fan-out ("onboard, then pause for first todo, then
  create three examples") → `dagnats`.
- **Live update plumbing:** same-process browser push → SSE hub (via
  `queue`). Cross-instance or desktop-edge delivery → `nats`. Merging
  offline edits without a server round-trip → `collab` (+`offline-sync`
  for the outbox).
- **Where entities live:** server truth, billing, accounts → `entity-store`
  `sql`. Shared canvas/docs edited offline → `crdt`.
- **Shared text: CRDT merge vs OT serialization:** every keystroke must
  survive concurrent typing with no central lock → `notes`
  (server-owned Loro Text over `collab`). Plain text with explicit
  unconfirmed states, refusal handling, and caret sharing instead → OT in
  the style of the [Datastar collab demo](https://datastar-collab-edit-demo.ndyg.cross.stream/)
  (`ot.js` by Tim Baumann) — deliberately no unit for it. Do not scaffold
  a second editor on your own; if a need genuinely requires OT semantics,
  open an issue first.
- **Public vs operator surface:** unauthenticated entry → `/login` (`/` redirects);
  auth-gated env inspection → `config-view`.

### No unit for these (yet) — advise answers the capability index

Real needs with no registry entry, verified against `advise` (no preset
matched — closest presets plus the slim capability index, or `--full` for
the whole map; decide from the table or build custom; do not force-fit):

- Online store (menu, orders, pickup, checkout) — menu display is a page you
  write; orders/payments have no unit.
- Reservations and booking (clinic slots, restaurant tables) — the admin
  side is `config-view`; booking itself has no unit.
- Support chat and chatbots — `llm` makes the call, but conversation
  memory, routing, and supervision have no unit.
- Photo galleries, donations, volunteer rotas — static display is a page you
  write; the workflows behind them have no unit.
- Per-entity timers and single-owner locks (one cart, one room owner) —
  presenter locks are `goakt`; per-entity timers and conversation
  supervision remain evaluation triggers (no unit yet).

### `whiteboard` — shared canvas (feature, offered)

What: Loro canvas + Rough.js + presence (pulls in `collab`).

Stack pick: server-owned Loro Map (shape ops POSTed, resolved shapes
broadcast) over Yjs-in-browser (a JS CRDT + bundler for a canvas that
merges fine server-side) and over OT (shape conflicts resolve by
versioned overwrite, not character transforms — OT buys nothing here).
Pro: zero client deps beyond Rough.js, offline replay converges, and
peers watch a stroke grow live (the in-progress shape rides the ephemeral
presence channel and is committed on release). Con: every committed
stroke round-trips; no live draft while offline.

- Brainstorm boards, seating charts, any shared drawing surface.

Sharing: the index lists every board with its author, any signed-in user
opens and draws on any of them, and deleting is author-or-admin
(`canDeleteDoc`, per-board) — delete drops the metadata row and the
snapshot together. Editing open + deleting narrow is the demo: demo2
(viewer) draws on demo1's board and cannot delete it; demo1 (admin) can.

Not for: owner arbitration (no presenter lock); canvas and notes share
`collab` today.

### `room` — presence demo page (feature, offered, bundled with `goakt`)

What: the `/room/` page exercising the `goakt` engine (roster,
presenter lock, crash hook). A reference implementation like `todo`,
for entity actors.

Stack pick: GoAkt grains (addressable owners with supervision and
restart budgets) over NATS request-reply with manual locking (no single
owner, races on failover) and over record polling (polling, no
supervision). Pro: exactly-one presenter survives crashes by design.
Con: an actor runtime to learn and boot for what starts as a counter.

- Seeing supervised restart recovery live; the pattern to copy for
  per-entity features. The page renders only the actions the lock allows
  (Take while it is free, Release for the holder), Leave drops the
  connection — and the tab's card then says "you left" and offers Rejoin,
  so leaving is both visible and reversible.

Not for: production rooms (no persistence, single process) — copy
the grain pattern into your own feature instead.

### `notes` — shared plain text (feature, manual removal, rides the whiteboard unit)

What: the `/notes/` pages exercising server-owned Loro Text (character
ops merge, resolved text streams to peers, typing presence). A reference implementation
like `todo`, for collaborative editing without a JS CRDT library.

Stack pick: server-owned Loro Text over Yjs-in-browser (second CRDT
system + bundler + a sync protocol that fits websockets better than
this SSE + NATS transport) and over OT à la the Datastar collab demo
(server-serialized, plain-text-only, no offline merge — honest, but less
than the CRDT already in the box gives). Pro: 3KB of vanilla JS, every
keystroke converges, offline batches replay. Con: no client-local
editing (round-trip per batch), no rich text, and peer presence is
plain-text carets plus selection highlights (no comments or mentions).

- Meeting notes, shared scratchpads, any plain-text surface where
  concurrent typing must never lose characters.

Sharing: same rule as the whiteboard — the index lists every note with
its author, anyone signed in edits any note, and only the author (or an
admin) deletes one.

Not for: rich text (no marks); offline-first editing
(ops need the server — a dropped connection holds text in the tab only).

### A public homepage — yours to write, not a unit

The template has **no** public marketing page: `GET /` is a core redirect —
a guest to `/login`, a session to its home (`internal/server/home.go`). A
product that wants a homepage writes one; nothing in the tree is a placeholder
for it.

### `config-view` — ops visibility (feature, offered)

What: admin-only `/config` (env view, user roles/sessions, audit panel and CSV).

- Dashboards for admins, environment inspection without SSH.

## Topology profiles (when the stack shape changes)

One process (web binary only, no desktop, no second instance) never
needs cross-process transport. That profile runs today via runtime
switches, no rebuild: `NATS_ENABLED=false` (hub fallback),
`DAGNATS_ENABLED=false` (workflows no-op), don't ship desktop.
Degradations to know: onboarding pauses (DagNats no-op — rewrite as
`queue` job chains for full parity), whiteboard sync and presence KV
expect NATS (verify before relying on them switched off).

Multi-process (desktop edges, second instance, external workers)
is the connected profile: NATS on, leaf nodes, crud proxy —
the default you scaffolded. The cut is exactly this: **does any
second process need shared state?** No → single profile. Yes →
connected profile. A hard installer variant (clean single-process
tree, no dead code) does not exist yet; the switches above are the
blessed path until one is demanded.
