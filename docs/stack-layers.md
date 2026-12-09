# Stack in layers, not silos

Everything you need to build a modern web app, in a single binary. This page is
the **benefits side**: what is in the box and what each piece buys you. The
honest other half — what was rejected, what each choice costs, and when to
revisit — lives in [Costs, tradeoffs & comparisons](stack-tradeoffs.md). For the
layered async topology see [Seven async layers](async-layers.md).

| Layer | Choice | What it buys |
|-------|--------|--------------|
| **Language** | Go 1.27 | Fast compilation, easy deploy, lean runtime |
| **Database** | Turso Database (SQLite-compatible, sqlc) | Zero-config Turso, owned queries, file-local storage — no separate service. See [Turso vs SQLite vs the server databases](stack-tradeoffs.md#database-turso-and-the-server-databases-it-replaces). |
| **Auth** | owned argon2id sessions (`gogogo_auth`) | Cookie sessions in your database; no auth service, no framework surface. |
| **Authz / RBAC** | [Casbin](https://casbin.org) | Roles and policy in one model, enforced on routes and UI (`admin` / `user`), embedded policy by default and DB-backed when evolving — see [RBAC](rbac.md). |
| **Routing** | [chi](https://go-chi.io) v5 | Zero deps, stdlib-shaped middleware chains, URL params and router-level 405s — chosen for ergonomics, not speed ([why](stack-tradeoffs.md#routers-chi-for-ergonomics-not-speed)). |
| **Templating** | [Templ](https://templ.guide) | Type-safe Go components, generated at build time |
| **Reactive UI** | [Datastar](https://data-star.dev) (SSE) | Server-rendered over SSE, single ~12 KiB client. CSS built once via the Tailwind v4 CLI; no JS framework build step. |
| **CSS / themes** | [DaisyUI v5](https://daisyui.com) + TailwindCSS, four palettes | One bundle; a palette switch is a theme, not a second bundle. See [UI themes](ui-themes.md). |
| **Diagrams** | [Pele](https://pele.run) (vendored, Mermaid syntax) | Mermaid fences in a Chat answer render to themeable SVG in the browser: synchronous, no runtime dependencies, coloured by the app's CSS variables. Progressive enhancement — without the script the source stays readable as code — and only the chat page loads it (sizes in [client weight](features.md#client-weight)). The vendored copy is pinned by `web/resources/pele_version_test.go` |
| **Task queue** | [goqite](https://github.com/maragudk/goqite) + SSE Hub | goqite executes with backoff; SSE Hub streams progress to the browser, no Redis |
| **Retries** | [avast/retry-go v4](https://github.com/avast/retry-go) | Exponential backoff with jitter, no boilerplate |
| **Durable workflows** | [DagNats](https://github.com/danmestas/dagnats) | Multi-step durable workflows as declarative JSON over NATS JetStream |
| **Notifications** | [notify](https://github.com/danmestas/notify) (embedded) | The inbox and its delivery: notify stores the messages and their read flags, runs one workflow per delivery and dedupes a retried trigger by transaction id, behind its own console. Embedded as a program on the DagNats this app already runs — no second service, and no second row for a message this app would then have to keep in step. `NOTIFY_ENABLED=false` leaves the app with no inbox instead of a copy of one. See [Notify](notify.md). |
| **LLM SDK** | [GoAI](https://github.com/zendev-sh/goai) | Any provider: OpenAI, Anthropic, Groq, Ollama…; provider-aware retry and streaming |
| **Typed AI flows** | [Genkit](https://genkit.dev) (Go, zero provider plugins) | Flows wrap model calls with validated schemas, streaming, OTel traces and a Dev UI — generation reaches providers only through the injectable LLM client, so the billing choke point holds |
| **Classifier judge** | [go-jev](https://github.com/mattn/go-jev) + any Jev-compatible API | Decisions as typed choices with confidence instead of prose verdicts; orders of magnitude cheaper than a generative judge, most accurate on prose |
| **AI credits + BYOK** | [ai-credits](https://github.com/calionauta/ai-credits) | Optional SQLite ledger: managed LLM reserve/settle billing, monthly entitlements, Stripe top-ups, encrypted per-user BYOK relay metering |
| **Real-time** | [NATS JetStream](https://nats.io) | Multi-user realtime, cross-instance broadcast |
| **Offline sync** | page outbox (write-ahead + idempotency receipt) + app-shell cache + NATS Leaf Node | The page keeps ACCEPTING WRITES offline: each mutation is stored in the browser BEFORE the request and replays on reconnect, deduped server-side (creates by `idem_key`, the toggle by an `op_receipts` receipt). Reads stay server-authoritative (the page cache serves the last visited view); the desktop Leaf Node makes them local. `OFFLINE_SYNC_ENABLED=false` turns off the app-shell cache and the CRUD proxy, not the write path |
| **Collaboration (CRDT)** | [loro-go](https://github.com/aholstenson/loro-go) | Conflict-free merging of whiteboard/notes state; converges offline edits with no last-write-wins data loss |
| **Room ownership** | [GoAkt](https://github.com/Tochemey/goakt) | One addressable owner per room: connection-scoped roster pushed over SSE plus exactly-one presenter lock, supervised |
| **Hand-drawn canvas** | [Rough.js](https://roughjs.com) (embedded) | Minimalist sketchy whiteboard rendering, embedded in the binary so it is removed with the whiteboard feature |
| **Date picker** | [Cally](https://wicky.nillia.ms/cally/) + DaisyUI's `calendar` styles | A web component that defines `<calendar-date>`: keyboard- and screen-reader-accessible, localized through `Intl`, themed through CSS parts (no React — DaisyUI's other calendar targets are React Day Picker and Vanilla Calendar Pro). Loaded as a module by the one page with the filter, so its 38 KB never reach the shell; the presets keep the filter usable if the script fails. Pinned by `web/resources/cally_version_test.go` |
| **Localization (servant)** | `internal/i18n` seam (embedded JSON catalogs) + `golang.org/x/text` | Request locale from query `lang`, cookie, or `Accept-Language`; lookup and plural behind one `Translator` interface; localized numbers/dates via the text printer. Off by default (`I18N_ENABLED=false`). No CLDR depth until the trigger in the research note. See [Internationalization](research/i18n-2026-11.md). |
| **Secrets** | [age](https://age-encryption.org) + `~/.secrets/` | Local encryption, no vault, no cloud |
| **IDs** | [google/uuid](https://github.com/google/uuid) | Stable request/job IDs |
| **Observability** | `log/slog` + [OpenTelemetry](https://opentelemetry.io) | Structured logs and traces from one wiring point (`internal/observability`) — no vendor SDK in the build |
| **Live reload** | [Air](https://github.com/air-verse/air) | `make dev` regenerates templ and restarts the binary |
| **Native window (PoC)** | [gogpu/ui](https://github.com/gogpu/ui) (pure Go, zero CGO) | `cmd/gui`: a second frontend over the same Turso/sqlc store — no HTTP, no webview. See [Desktop & Mobile](desktop-mobile.md). |
| **Linting** | [golangci-lint](https://golangci-lint.run) + [datastar-lint](https://github.com/calionauta/datastar-lint) | The linters pinned in `.golangci.yml`, across correctness, errors, resources, cancellation, tests, complexity and style — categories and what each catches in [Code quality](code-quality.md). Datastar attribute/signal mistakes are caught by `datastar-lint` (`make datastar-lint`); project-specific footguns are `ruleguard` rules in [`rules/rules.go`](https://github.com/calionauta/gogogo/blob/master/rules/rules.go), which CI fails on. |
| **CI/CD** | GitHub Actions | `ci.yml` (lint + test + build) + `deploy.yml` (cross-compiles the prod binary and ships it to the server on `master`; `make docker-image` pushes a multi-arch image to ghcr.io, locally, when you want one). Two off-path maintenance workflows: `stelow-drift.yml` (weekly, fails when the vendored stelow standards pin is stale) and `stelow-auto-bump.yml` (weekly, opens the bump PR). The native targets (`cmd/desktop`, `cmd/gui`, `cmd/mobile`) are built locally, never in CI |

## How the pieces combine

The layers are not independent choices — they are designed to work together:

- A handler returns a **Templ** component; **Datastar** decides whether the
  response is a full page or an SSE patch.
- Background work goes to **goqite**; the worker streams a **toast** back to
  the originating browser through the **SSE Hub**, addressed by `clientID`.
- Multi-step processes go to **DagNats**, whose state is durable on **JetStream**.
- Collaborative state goes through **Loro CRDT**, so offline edits merge
  without last-write-wins data loss.
- Record changes fan out through the SSE Hub record event, scoped by row
  visibility (private rows to the owner's tabs, shared rows to every login).
- Single-owner decisions go to **GoAkt grains**: one addressable owner per room
  (roster, locks, supervision).
- Access decisions go to **Casbin**: one model, one policy, enforced before the
  handler runs ([RBAC](rbac.md)).
- Multi-role AI runs go to a **Genkit flow**: writer and critic generate
  through `llm.Client` (metered once per call), a Jev-compatible judge
  classifies terminally, and the verdict streams back over ephemeral SSE,
  discarded — per-role cost visible in the trace.

## Why no frontend framework?

Datastar gives you reactivity with no client-side framework and no build step.
The client is a single ~12 KiB script; state lives in signals that the server
reads and writes over SSE. You get the ergonomics of a reactive UI without a
`node_modules` tree, a bundler, or hydration — and the HTML that arrives over
the wire is the same HTML the server rendered, so there is no second source of
truth to drift.

CSS is the one build step, and it is a build step you run explicitly
(`make css`), not one your users pay for at runtime: the compiled
`app.min.css` is embedded into the binary with `//go:embed`.

The rule behind the lightness: **the backend is the source of truth and
the browser holds ephemeral intent plus cache, never authority.** Records
live in Turso, documents in Loro snapshots, jobs in goqite — the
client renders what the server ships and reports what the user did. That
is what keeps every feature between 0 and ~48 KB of JS (measured per
feature: [Client weight](features.md#client-weight)). The honest boundary:
offline outboxes and textarea drafts do live client-side, but as cache to
be reconciled, never as truth to be defended.

The alternative, and what it would cost, is in
[Datastar vs htmx vs a JS framework](stack-tradeoffs.md#datastar-and-not-htmx-and-not-a-js-framework).

## Native dependencies: pure Go first

A native dependency is anything that is not pure Go: a C library via
CGO, a shared object loaded through `purego`, a WASM engine like the
one inside ncruces. The ladder, in order — stop at the first rung that
works:

1. **Pure Go.** No toolchain beyond `go`, no link-time surprises.
2. **Toolchain-free FFI.** `purego` (dlopen of a C ABI, like tursogo
   uses) or a WASM runtime (like ncruces). `go build` stays
   compiler-free and `CGO_ENABLED=0` keeps working.
3. **CGO, with a written justification.** `loro-go` lives here today —
   there is no pure-Go CRDT of its quality, so the repo pays for gcc in
   CI (`ci.yml`) and documents it. A new CGO dependency must say who
   installs the compiler (CI, every dev machine, cross-compile), whether
   the link is static, and what the alpine runtime has to provide.

This is a ladder, not a ban: rung 3 exists because rung 2 cannot cover
everything (inline C, unstable ABIs, libraries with no dlopen story).
What the ladder forbids is reaching rung 3 *first* out of familiarity.

Two hard rules once native code is in:

- **One FFI runtime per binary.** `purego`'s `fakecgo` collides with
  goffi's at CGO-less link time (measured: `cmd/gui` + tursogo, fixed by
  opening through ncruces instead — see `internal/dbschema`). A binary
  that links goffi (gui, desktop) cannot also link purego without CGO.
- **New native surface updates the local build recipe.** CGO additions touch
  the `make desktop` / `make gui` / `make mobile` prerequisites (gcc, GTK/WebKit, the macOS SDK, Android SDK/NDK),
  the cross story (`GOOS=linux` from mac must still work), and the package-audit
  scan — never just `go.mod`. No CI job compiles either target, so the recipe in
  [Desktop & Mobile](desktop-mobile.md) is the only place that stays true.

### Database driver by target

The schema, migrations and sqlc queries are one; only the driver changes.

| Target | Driver | Why |
|---|---|---|
| `cmd/web` (server) | `tursogo` (`turso`, Turso Database) | the default engine; purego, no CGO |
| `cmd/desktop` | `tursogo` | boots the same `internal/server.StartChi` stack |
| `cmd/gui` (gogpu/ui) | `ncruces/go-sqlite3` (`sqlite3`) | tursogo's purego/fakecgo collides with goffi at `CGO_ENABLED=0`; ncruces is pure Go |
| `cmd/mobile` (Android) | `ncruces` | tursogo embeds no Android library; same schema and migrations |

`cmd/gui` bypasses `internal/db` and opens the file itself with ncruces. The
Android target selects ncruces behind `android` build tags for `internal/db`,
`internal/queue` and the credits ledger. Web and desktop keep tursogo; the
credits ledger there also uses tursogo.

ncruces is a driver, not a second database: same SQLite file format, same
schema. Being cgo-free also keeps the production cross-compile
(`GOOS=linux` from any runner) clean.

#### Swapping the driver

Everything driver-specific about *loading* a driver lives in `internal/dbload`,
behind one call. `internal/db` and every `TestMain` call it; nothing else names a
driver. Swapping to ncruces, or to another driver, is therefore:

1. `internal/db/driver_*.go` — the driver name and the DSN spelling (already
   split per platform: tursogo on web/desktop, ncruces on Android).
2. `internal/dbload/ensure_*.go` — the loader. A driver with nothing to extract
   uses `ensure_none.go`'s shape (`ineffective = true`, a no-op `lock`), which
   is what the Android build already compiles. A driver that extracts a native
   library keeps the posix/windows files; if its extraction is atomic, delete
   them and make `Ensure` a plain load.
3. `internal/dbload/dbload_test.go` — `TestNothingToLoadOnAndroid` already pins
   the split, so an `android` build that forgets step 2 fails instead of
   silently taking a lock to extract a library that does not exist.

The extraction race this guards against is not hypothetical: tursogo writes its
embedded library with `os.Create` → copy → verify, so two processes starting
together corrupt the shared cache and both fail with a hash mismatch. That is
the normal case under `go test ./...` (one binary per package, concurrently) and
it took the ai-credits suite red three runs in a row. `internal/dbload`'s
package doc carries the measurements.

A cache left half-written by a killed process heals at the next boot: `Ensure`
recognises the mismatch, discards the tree and reloads once. It cannot retry
within a single process — tursogo's `InitLibrary` is a `sync.Once` and panics on
failure, so one attempt per process is all the driver offers. With
`restart: unless-stopped`, the repaired cache means the restart succeeds.

### Why `ncruces/go-sqlite3`?

It is the pure-Go (no cgo) SQLite driver for the targets above — registered as
the `sqlite3` `database/sql` driver. The extension surface is documented below;
nothing loads an extension today.

#### Extensions: available, none loaded

The ncruces tree ships extensions (`fts5`, `rtree`, `vec1` — SQLite's own
vector extension — `bloom`, `unicode`, …), but nothing in this repo
registers or loads any of them (verified: no `LoadExtension`, no
`USING fts5/vec1` anywhere). The door is open — semantic search over
todos via `vec1` would be one `Register` call away — but until a feature
needs it, no extension loads. If you add one, document it here and pin
a test that queries through it: an unloaded extension directory is not
a capability.

The native-dependency cost — Turso's ~124 MB platform-lib module, the
dlopen/`scratch` trap, the musl build tag — is documented in
[Turso Database: the cost, stated plainly](stack-tradeoffs.md#turso-database-the-cost-stated-plainly).

## Why the flat stack?

Every data path is owned code with no framework between the handler and
Turso: sqlc-generated queries called directly (a wrong query is a
compile error, not a runtime mismatch), an explicit schema in
`internal/dbschema/migrations`, owned argon2id sessions behind a single
`gogogo_auth` cookie, and visibility scoping in the queries themselves.
Nothing is configured through a dashboard, a rule language, or a hook
chain — there is less to learn because there is less there. The
decision record and the removal narrative live where history lives
([architecture-decision.md](architecture-decision.md), CHANGELOG
version sections); this page describes only what runs today.

The cost side of that decision — what we own, what Turso is pre-1.0, and
which framework surface was rejected — is in
[The flat stack — the cost](stack-tradeoffs.md#the-flat-stack-the-cost).

## Related

- [Costs, tradeoffs & comparisons](stack-tradeoffs.md) — what was rejected and
  what each choice costs.
- [Features](features.md) — every capability and its runtime opt-out.
- [Async layers](async-layers.md) — the seven layers and why each exists.
- [Code quality for LLM agents](code-quality.md) — the lint set behind these choices.
