---
name: gogogo-coding-standards
description: "Go backend standards for the gogogo template — Turso/SQLite, Templ, Datastar, NATS JetStream, goqite, slog, goroutines/channels/mutex/errgroup, context propagation, golangci-lint, race/synctest/goleak tests, datastar-lint on .templ, pprof/simd/exception-to-go gates. Triggers when: editing .go files, spawning goroutines, creating channels, wiring context, running lint/tests, touching .templ, profiling, proposing native code, building the native targets (cmd/desktop with Wails, cmd/gui with gogpu/ui, cmd/mobile with Wails Android — no CI compiles any of them), choosing a chart library (interactive vs server-rendered). Delegates universal principles to stelow-workflow-coding-standards."
---

# gogogo-coding-standards

Go + template rules only. Universal principles (KISS, DRY, LoB/SoC, YAGNI, sizes) live in `stelow-workflow-coding-standards` and are not repeated here.

- **Local copy (read this):** `../stelow-workflow-coding-standards/SKILL.md`, with
  `../stelow-workflow-coding-standards/references/file-function-sizes.md` and
  `../stelow-workflow-coding-standards/references/ci-enforcement.md`.
  Read the local path, not a URL: a skill's `references/` resolve only as relative
  paths to a locally present skill, so a URL link cannot reach them.
- Upstream: https://github.com/calionauta/stelow/tree/main/skills/stelow-workflow-coding-standards
- **Vendored, pinned, and checked.** The local copy is byte-identical to upstream
  `main` at the commit in `../stelow-workflow-coding-standards/UPSTREAM_SHA`. Never
  edit it in place — a local edit makes the pin a lie. `bin/check-stelow-drift.sh`
  (advisory in pre-commit, `--strict` in the weekly `stelow-drift` workflow) fails
  when the copy diverges from the pin or upstream has moved. To UPDATE it, run
  `scripts/refresh-stelow.sh` (or `make refresh-stelow`) — never copy by hand; the
  scheduled `stelow-auto-bump` workflow opens the bump as a PR.
- Go override (copied, stable): max 100 lines/function, 500 lines/file. Universal default is 50/400.
- This skill covers only what stelow does not: Go idioms, gogogo gates, Datastar, perf, exception-to-go gate.

## When to Use

Activate when: editing any `.go` file, spawning a goroutine, creating a channel, touching `context.Context`, running `golangci-lint`/`go test`, touching `.templ`, profiling, proposing SIMD/Zig, or spawning an actor / writing a supervision policy. Do not activate for copy writing, landing-page CSS, or release notes.

## Start here (this file is long; read only what you need)

| Your task | Section |
|---|---|
| Writing or reviewing ordinary Go | **Core Go Rules** |
| Goroutines, channels, `context`, shutdown, lifecycle | **Concurrency (deltas)** + `references/go-concurrency-deltas.md` |
| Spawning actors, supervision, per-entity state | **Entity actors (GoAkt)** |
| Hot path, allocation, SIMD, "should this be native?" | **Performance** + `references/go-perf.md` |
| A chart or plot | `references/charts.md` |
| Runtime diagnostics (statsviz + pprof), the opt-in `perf` unit | [`docs/admin-dashboard.md`](../../docs/admin-dashboard.md) |
| Any test, fixture, or flake | **Testing** + `references/go-testing.md` |
| A `.templ` file, Datastar, SSE fragments | **Datastar (.templ)** + `references/datastar.md` |
| Genui/chat answers, the component catalog, repair/fallback | `references/genui.md` |
| Writing or changing a model-facing prompt | [`docs/prompts.md`](../../docs/prompts.md) — a prompt is a `.prompt` file, never a Go string |
| Lint failing, adding a rule, CI red | **Enforcement** |
| Proposing Zig (the native exception), or a NATIVE DESKTOP UI | **Exception-to-go gate** + `references/exception-to-go.md` (a native UI means `nanoui`) |
| Building the desktop shell (`cmd/desktop`) or the native window (`cmd/gui`) | `references/desktop-native.md` — no CI job compiles either, so the build is the gate |
| `doctor` / `generate` preflight and codegen gates | `references/doctor-generate.md` — read-only preflight, deterministic generate |
| Building the Android target (`cmd/mobile`) | `references/mobile-android.md` — driver matrix, entrypoint, insets, local-only build |
| Adding a feature or a `.go` file | **Where new code goes** + [`docs/unit-contracts.md`](../../docs/unit-contracts.md) (`gogogo new feature <name>`) |
| Choosing which units fit a use-case | [docs/use-cases.md](../../docs/use-cases.md) + `advise` |
| stdlib-only task (no template deps) | **Toolchain / stdlib-only** (below) |

## Read the doc before answering

`docs/*.md` is the **source of truth**; this skill carries the rules, the doc
carries the why, the switch, and the full recipe. When a question touches
behavior, open the matching page instead of reconstructing it from code. When
code and doc disagree, the doc is the bug you fix in the same commit.

| The question is about | Read |
|---|---|
| What the template is, and what it deliberately is not | `docs/overview.md`, `docs/motivation.md` |
| Env vars, defaults, feature flags | `docs/configuration.md` |
| Auth, sessions, magic links, TOTP, RBAC | `docs/security.md`, `docs/rbac.md` |
| Realtime, SSE, NATS, offline writes, CRDT | `docs/realtime-recipe.md`, `docs/async-layers.md` |
| Routing, wiring, capabilities, unit ownership | `docs/architecture.md`, `docs/unit-contracts.md` |
| A gate failing, or adding one | `docs/local-ci.md`, `docs/code-quality.md` |
| Desktop shell or native window | `docs/desktop-mobile.md` + `references/desktop-native.md` |
| UI vocabulary, themes, components | `docs/ui-themes.md` (and the `gogogo-ui` skill) |
| Deploying, containers, the server | `docs/deploy.md` |
| Packages, native floor, a new dependency | `docs/dependency-principles.md`, `docs/exception-to-go.md` |

Not every page is on this list — `docs/` is the index of record, and the site
map (`site/docsite.config.mjs`) groups all of them.

## Toolchain / stdlib-only

This skill requires **Go 1.27.5 or newer**. `go.mod` declares the minimum
(`go 1.27.5`, no `toolchain` pin), so later releases satisfy it with no skill
update — and the version tags below (`wg.Go` 1.25, `B.Loop` 1.26, `new(expr)`
1.26) are minimums too, valid on every newer toolchain. Everything below
assumes at least 1.27.5. Do not write fallback code for older toolchains; if
a task pins an older `go`, bump the pin instead of downgrading the code
(`make go-bump` moves the whole pin surface in one command — patch automatic;
a minor needs `MINOR=1` and the doc pass `docs/local-ci.md` describes).

If the task forbids dependencies (or the tree is not a gogogo checkout):
only **Core Go Rules**, the **Testing** table-driven + `-race` parts, the
100/500 size limits, and the **exception-to-go** order (correct first, no native
code without evidence) apply. **Concurrency deltas** (`errgroup`, `wg.Go`,
`goleak`, `synctest`), the **pprof → SIMD → Zig ladder**, **Datastar**, and
database/`httptest` seams have nothing to attach to in a
single-threaded dependency-free CLI — rejecting them is correct, not a
failure. Record the rejection and why.

Universal principles (KISS, DRY, LoB/SoC, YAGNI, file/function sizes) are NOT
repeated here — they live in the vendored
[`stelow-workflow-coding-standards`](../stelow-workflow-coding-standards/SKILL.md)
(upstream: https://github.com/calionauta/stelow), with the Go override stated
under **Core Go Rules**. Everything below is the delta this project adds on top.

## Core Go Rules

1. Errors are values: handle at call site, wrap with `%w`. See `errorlint`, `nilerr` in `.golangci.yml`.
2. Interfaces at consumer, 1–3 methods. Prefer `io.Reader`/`io.Writer` over custom.
3. `ctx context.Context` first param on I/O/cancellable paths. Never store in struct (`containedctx`, `contextcheck`, `noctx` enforce).
4. `log/slog` only. No `fmt.Print*`, no bare `log.Printf`. In HTTP slices (`features/*/handlers`, non-test), `slog.Error/Warn` is banned — use `internal/observability` with the request ctx (`ruleguard` enforces; helpers take ctx as a param for this reason).
5. DI via constructors. No `init()` deps, no package-level service vars. No goroutines in `init()` — expose `Start`/`Stop`.
   - **A service handle is the case this rule is really about.** `internal/nats` had three exported globals (`NS`, `NC`, `JS`): two concurrent starts wrote the same variables (a real data race) and any `Stop()` cleared state another caller was still using — which is also why its tests could not run in parallel. Return a handle (`*Handle, error`) with a `Close()` that frees only what it owns; keep at most ONE accessor behind a `sync.RWMutex` for call sites that genuinely cannot thread the value. Pattern: `references/go-testing.md`.
6. Naming: short receivers (`s`, `h`), acronyms `userID`/`httpClient`, no stutter, document exports.
7. No `any` in business logic. Generics or concrete types; `any` only at JSON/plugin boundary.
8. Resources: `defer Close()` immediately. HTTP bodies closed on callers (`bodyclose`).
9. Modernize: `slices.Contains`, `min`/`max`, `range-int`, `errors.AsType` (Go 1.26+). Run `go fix` modernizers before hand-rolling (`atomictypes`, `embedlit`, `slicesbackward`, `unsafefuncs`).
10. `new(expr)` (Go 1.26) only for optional pointer fields (e.g. `*int` JSON). Sparingly.

## Concurrency (deltas)

Full table: `references/go-concurrency-deltas.md`.

- Owner + exit + wait for every `go`. Use `wg.Go` (Go 1.25), never `Add` inside the goroutine.
- **Constructors build, callers start.** `New` never spawns; expose `Start(ctx)` and bind `cancel` to the stack's shutdown (see the credits Register in `features/credits/handlers/register.go`). A worker started in `New` on `Background` can never be stopped.
- **Whatever you start, you must make stoppable — and hold it.** A function that starts something long-lived owns its lifecycle: store the handle on the owner inside the starter (as `Queue.StartWorkers` does), not in a return value a caller can drop. `pool := Start(); _ = pool` is how a pool ran with no reachable `Stop()` while `Close()` shut the database out from under it.
- **Only one component owns the process signal.** A dependency may register its own `signal.Notify` (DagNats does; any second owner races the same way). The runtime delivers a signal to EVERY channel, so two handlers race and whichever finishes first ends the process — skipping the other's deferred cleanup. Drive shutdown yourself via the library's explicit `Stop()`, and never write "shutdown is handled internally" without reading the code that does it. Verify by the EFFECTS (the cleanup actually ran), never by exit code alone.
- Work that outlives the request (durable workflow poll) must NOT use `c.Request.Context()`. Derive from `Background` + a `done chan struct{}` (`synctest`-friendly, and `containedctx` forbids storing `ctx` in a struct). See `features/onboarding/onboarding.go` (`shutdownCtx`).
- Fan-out with errors: `errgroup.WithContext` + `SetLimit(n)` instead of hand pools.
- Channel direction at boundaries (`chan<-`, `<-chan`). Buffer 0 or 1; justify larger.
- Every long `select` has `<-ctx.Done()`. No `time.After` in hot loops (`NewTimer` + `Reset`).
  - **`for range t.C` is an exit-free loop.** `defer t.Stop()` stops the TICKER, not the goroutine parked on it — nothing can wake it. Not a data race (so `-race` is silent) and not a dead machine (so tests pass); only a leak checker or a shutdown assertion sees it. Select on `ctx.Done()`/`done` as well. **Ruleguard-enforced** (`TickerLoopWithoutExit` in `rules/rules.go`) because the repo has zero legitimate uses.
- **No bare `time.Sleep` in production code — it cannot be cancelled.** A sleep on a retry/backoff path blocks its goroutine through shutdown, and it is also unauditable latency in front of a user. `select` on `ctx.Done()` vs `time.After`/`time.NewTimer` instead; a `ticker` loop selects on `ctx.Done()`. Three real sites shipped this way (the queue worker's 1s receive-error backoff, the onboarding-greet pause and its register retry loop) and all three are now context waits. **`forbidigo` enforces this** (`.golangci.yml`, tests exempt) — so a new bare sleep fails CI rather than appearing in review.
  - **Careful with the context you reach for.** A step/handler context supplied by a third-party engine is often trace-only: DagNats builds `TaskContext.Context()` from the message's trace headers, i.e. from `context.Background()`, so it is never cancelled on shutdown. Join it with your own lifecycle context (`context.AfterFunc`) rather than assuming it cancels. Check the constructor, not the parameter name.
- Mutex zero value, unexported `mu`, short sections, never across I/O. Counters/flags: typed `atomic.*`.
- **Server-serialized op endpoints need base + 409, never blind apply.** Positions computed against one replica state are wrong on another: require the client's base revision, refuse mismatches with 409 + authoritative state, and let the client recompute (bounded retry). Applying stale batches "because CRDT merges anyway" is how characters silently went missing (`features/notes` `handleOp` + `TestNotesStaleBaseRejected` are the reference). Loro converges concurrent *valid* ops; it cannot fix positions evaluated on old text.
- Writes into a tree you don't fully control: `os.Root` (`os.OpenRoot`), not a lexical path check — a planted symlink defeats `filepath.Join` + `HasPrefix`. See `internal/installer/tree.go`.
- Tests: `goleak` for leaks (never `runtime.NumGoroutine()`), `synctest.Test`/`Wait`/`Sleep` for timers. Prod leaks: `goroutineleak` pprof (GA 1.27), not a test substitute.

## Entity actors (GoAkt)

Reference implementation: `internal/goakt/` (room grains) + demo page
`features/room/`. Business fit: `docs/use-cases.md` (`goakt`, `room`
entries); discovery: `room-authority` advise preset.

- One grain per entity, turn-based: no mutex inside `Receive`, ever.
- State is soft unless persisted on purpose: roster rebuilds from
  heartbeats after a restart — generation counter proves it.
- Supervision is explicit: `WithAnyErrorDirective` + `WithRetry` budget
  at spawn; budget exhaustion stops (fail-closed), it never retries
  forever. Crash hooks (`RoomCrash`-style) must exist to prove it.
- Standalone only: no placement, no cluster, no grain persistence
  claims. Cross-process entities are out of scope for this unit.
- **Presence is the exception to "standalone only", and it needs two wires.**
  A per-document grain owns the LOCAL roster (or `PeerSet` when the engine is
  removed), and two NATS families make it cross-instance: `app.docbridge.<doc>`
  for the frames and `app.roster.<doc>` for the roster union. Either alone
  produces a plausible bug — frames-only under-reports the count, roster-only
  never delivers a leave. Whiteboard and notes share ONE seam. Full contract,
  rules and red-proof checklist: `references/presence-multi-instance.md`.

## Performance

Full runbook: `references/go-perf.md`.

- pprof before SIMD before Zig. No evidence, no native code.
- The template's own diagnostics are opt-in and operator-only: `PERF_ENABLED`
  (dev on, prod off) mounts statsviz at `/debug/statsviz` and pprof at
  `/debug/pprof` behind the same admin + `ADMIN_EMAILS` fence (`internal/perf`,
  [`docs/admin-dashboard.md`](../../docs/admin-dashboard.md)). Use them before
  adding an APM; statsviz answers "now", pprof "why".
- `strconv` over `fmt` on hot paths. Pre-allocate slice/map. `strings.Builder` + `Grow`.
- Do not set `GOMAXPROCS` (container-aware default since 1.25). Do not add `automaxprocs` without measurement.
- `encoding/json` is v2-backed in 1.27 (faster decode, error text may differ). Do not migrate APIs manually.

## Testing

Full strategy: `references/go-testing.md`.

- **A Playwright suite owns its browser and must close it in a `finally`.** A throw before the happy-path `close()` abandons a Chromium tree at ~600 MB per renderer; on this shared host those pages fill swap, and once swap is empty the kernel parks co-tenant daemons in `D`-state **while they still accept TCP** — which is how 2026-10-28 presented (`swap 0 B free`, bb daemon unreachable from the UI, one leaked tree still alive 20 h later). Use `withBrowser` from `scripts/lib/browser.mjs` instead of hand-rolling the lifecycle: it closes in a finally by construction. `make check-browser-cleanup` (part of `ci-local`, and it self-tests that it can fail) rejects a raw `chromium.launch()` whose handle is never closed in a finally. The two suites that had the identical defect were `notes-caret` and `whiteboard-client`, each carrying its own copy of the lifecycle — that duplication is the root cause, not the missing line.
- **`check-host-capacity` only guards what enters through `make ci-local`.** An agent running `node scripts/<suite>.test.mjs` straight from a worktree bypasses it entirely, along with `reap-stale` — and that is exactly how the 2026-10-28 outage got past every repo-level guard while the box was already at 4.5/8 GB. Never treat the repo's capacity or reaper scripts as host protection: the authoritative guardrail is OS-level. `~/bin/reap-playwright-orphans.sh` runs on a systemd `--user` timer every 5 min (age + orphan detection, whole-tree kill), and `~/bin/browser-test-scope.sh` runs one suite inside a cgroup with `MemoryMax`/`MemorySwapMax` that kills every descendant on exit — prefer it for anything heavy.

- Always `go test -race ./...` scoped; `make ci-local-fast` while iterating (changed packages only), full `make ci-local` (= CI) before push, `make signoff` stamps.
- **A delay that exists for a HUMAN must be injectable, and a test must assert an event, not a gap.** Demonstration pacing (`"visible pace"`, 1.5s retry gaps, 2s retry backoff) is invisible to a test; leaving it hard-coded cost this suite ~20s. Expose `Set…Delay`/`With…Delay`, keep the production default, dial it down in the fixture. A fixed `time.Sleep` (or Playwright nap) before an assertion is one of three things, and only the first converts: (a) **waiting for an event** — replace with a deadline-bounded poll (`waitForFunction`/`waitForResponse` on the exact predicate the assertion needs); (b) **an ABSENCE check** ("an unguarded X would have fired by now") — keep the sleep, it IS the assertion; (c) **the mechanism itself** (injected lag, the sample instant) — keep, removing it removes what is tested. When converting (a), wait for the mechanism's effect to have LANDED, not merely for the screen to look right — a wait that passes before a held stale response arrives is green-but-vacuous (lived bug: `waitForInk` passing pre-fulfill in the whiteboard harness).
- **Prove a negative assertion can fail before trusting it.** Inject the thing it forbids and confirm it goes red; a predicate matching a string the wire never carries is green forever and was already found once (`broadcast_probe_test.go`).
- **Every Test must pin behavior, not just plumbing.** `go run ./cmd/check-test-value` (loud; `make check-test-value` is the `-quiet` gate form, blocking on vacuous only): a Test with no failure call fails only on panic — add the wire-symptom assert (status/body/patch); a Test that only guards `err != nil` warns as err-only. Helpers that fail inside count as pins; `_ *testing.T` is the explicit race/leak-checker exemption. The added-lines half is `make cover-diff` (uncovered new production lines + test-value on the changed packages, advisory).
- `t.Parallel()` is the biggest single lever on wall-clock (per-test fixtures like the temp-dir database are the fixed cost). Audit first: no `t.Setenv`, no shared package global, no shared connection/server singleton — otherwise it is a red race, not a speed-up.
- **Test/request timeouts must exceed SQLite's `busy_timeout`** (10s here), or a request cancels while the DB is still legitimately waiting for the lock — the "intermittent `context deadline exceeded`" that is really lock contention.
- Test servers bind EPHEMERAL ports (`127.0.0.1:0`, NATS `-1`) and read the real address back from the server; a fixed port lets another package's test steal it under `-p N`, which reads as "needs `-p 1`" but is a collision.
- **Fixtures outlive features.** A helper used by more than one test file belongs
  in a fixture file (`*_fixture_test.go`), not beside one feature's
  implementation: deleting or moving the feature must not orphan those call
  sites. During the phase-4 retirement, `writeFile`, `mustOpenTree`,
  `captureStdout`, `repoRoot` and `findUnit` were moved from four deleted
  feature-adjacent files into a shared installer fixture file.
- **Constructors build, callers start; tests own the listener.** `BootChi` builds the stack without listening; `serveChiOnListener` serves an already-bound listener. Tests bind `127.0.0.1:0`, read the port back, and drive real HTTP through it — the automated preflight. Never add a serve path tests cannot borrow (a second constructor that binds its own port is untestable without a fixed port, which the rule above forbids).
- Table-driven for multi-case logic. `t.Helper()` in helpers (`thelper`).
- Turso/SQLite: temp-dir file + `Migrate()`, drive via `httptest`. LLM points: function-field injection, no VCR server.
- `B.Loop` style for benchmarks (1.26 inlining fix). `AllocsPerRun` panics under `-parallel`.

## Storage and durability

- Stores (each crash-recoverable; backup = files): `data/app.db` (Turso truth),
  `data/queue.db` (jobs), JetStream files (streams/KV), browser IndexedDB
  (outbox). Full table + retention: `docs/async-layers.md#durability-and-retention-per-store`.
- **No truth in two places.** Snapshots derive one way, outboxes drain one
  way, grain rosters rebuild from heartbeats. A second writer to the same
  truth is a design bug, not a sync problem.
- Ephemeral coordination gets bounds, not hope: a stream that nobody
  replays gets `MaxAge`+`MaxBytes` (APP_CRUD 7d/512MB). Pin bounds in tests
  against `StreamInfo` (see `internal/natswire/wire_test.go`).
- Backup/restore: `scripts/backup.sh` (`.backup` + `integrity_check` per
  `.db`, JetStream when the `nats` CLI reaches the server) and
  `scripts/restore.sh --dry-run` (monthly drill). Never `cp` a live
  SQLite file; move `-wal`/`-shm` aside on restore.

## Datastar (.templ)

Full rules: `references/datastar.md`.

- Gate: `make datastar-lint` = `bin/datastar-lint -only-errors -r ./features ./internal`. Two trees because the **Go analyzer** checks backend SDK calls (`sse.PatchElements`) under `internal/`; the HTML analyzer covers `.templ` under `features/`. CI pins the version (`.github/workflows/ci.yml`, currently `@v0.16.2`), not `@latest` — a release can raise a rule to ERROR and fail the build with no code change. Local wrapper forwards `"$@"` and supplies `--analyzers html,go,templ`.
- **The SDK is method-only.** `sse.PatchElements(html, datastar.WithSelector("#id"))` — there is no `datastar.PatchElements(sse, …)` in any 1.x release (it does not compile). `PatchElementf`/`RemoveElementf`/`RemoveElementByID` take no options, so they cannot lack a selector. A wrapper forwarding `opts ...PatchElementOption` is correct and must not be flagged.
- `PatchElements` top element needs `id` + `WithSelector` (else `PatchElementsNoTargetsFound`). Use `internal/datastar.RenderAndPatch`.
- Prefer Datastar attrs (`data-on:*`, signals, `__window`/`__document`) over vanilla JS. Intentional attrs go in `.datastar-lint.yaml` (`attributes.allowed`).
- **A `data-bind` signal is client-owned — never write it from a server response.** Linted by `datastar-lint` (`CLIENT_BOUND_SIGNAL_*`), not prose: all six write forms are checked (four Go, two mark-up). Preferred fix: keep the field off the wire (`json:"-"`) and seed the signal from the input's `value=`. The two traps the lint cannot see are in `references/datastar.md` § Rules 7.
- `site/` and `docs/` are outside the Tailwind scan (`features/`, `web/`, `internal/` only). Landing edits cannot stale `app.min.css`.
- **The service worker never touches `/api/*`.** It caches navigations only, so a stream cannot be swallowed and there is no skip list to maintain (`TestServiceWorkerNeverInterceptsAPI`). Offline writes belong to `web/resources/static/offline-outbox.js`: store the intent BEFORE the request, send its key as `Idempotency-Key`, and let the server's `applyOnce` receipt dedupe the replay. A second queue — in the worker or a page — is the failure mode that design removed.
- **One drainer per queue, and a store failure is a dropped change.** Every local queue is per-browser, so two tabs share it: take `GogogoOffline.withLock` and re-read the store under the lock (todo outbox, notes ops, whiteboard ops). A local write that fails (quota, blocked storage) is the user's work dying with the tab — report it (`GogogoOffline.reportStorageDrop`), never `catch () {}`.
- **A background `@get` carries no state.** Pass `{filterSignals: {exclude: /.*/}}` on list/resync/badge/stream actions: the URL already carries the query, and Datastar's default appends the whole signal set (todos included) to every request. Add `retryMaxCount: 0` only where every answer is definitive (an optional surface a role can only 403). Guard event-triggered refetches with `navigator.onLine` — an offline cold start otherwise logs a `fetch_failed` for a request that cannot succeed.
- **Offline reads are cached fragments, not a replica.** `web/resources/static/offline-views.js` keeps the last render of a view, bounded and labelled with its age; the next server render replaces it. Do not add a second read path (client DB, cached API JSON) without a decision record.
- **Presence is never queued.** Caret, typing and draft frames carry nothing a peer needs after the fact, so they go out only while `navigator.onLine`: offline, each one is a failed POST per keystroke against the edge that just dropped the connection, and the console fills with network errors for a signal no peer can receive. Gate the beacon, keep the durable path (op batch, shape op) on the outbox — that is what must survive the outage.
- **rough.js takes points as `[x, y]` tuples, not `{x, y}` objects.** Handed objects, `curve()` matches the other branch of its own overload (a LIST of curves), skips every element that is not an array, and paints nothing — no throw, no console line, and the op still saves. The same applies to `linearPath`/`polygon`. Canvas primitives (`line`, `rectangle`, `ellipse`) take numbers and are unaffected.

## Where new code goes (read this before creating a file)

- **`src/css/` is the Tailwind input directory, not Go source.** It holds
  `input.css`, which compiles to
  `web/resources/static/*.min.css`. The name is a legacy of the CSS
  convention and reads wrong in a Go repo; renaming it to `assets/css/`
  touches `Makefile`, `package.json`, `docs/` and the CI workflow, so it
  waits for a session that is not editing those files.
- **Scaffold a feature instead of copying one by hand.** `go run ./cmd/gogogo
  new feature <name>` writes `features/<name>/handlers/chi.go` + `components/
  page.templ`, wires the composition root, registers the capability unit, adds
  the RBAC rows, regenerates the docs and proves the build. Read the unit's
  card in [`docs/unit-contracts.md`](../../docs/unit-contracts.md) first: it
  lists the routes and generated queries the unit already owns.
- **A capability entry is data, not a scaffold choice.** Every entry in
  `internal/capabilities` ships in the tree; what a scaffold keeps is decided by
  `--shape` (entrypoints only), `--recipes` (demo slices to keep, `none` by
  default) and `--without` (optional units by id, including `crudwire`, which
  also drops automatically with `todo`). Every trim is gated on real imports: a
  slice surviving code still imports stays and the plan names the importer. The
  row's `Kind` (`core`/`servant`/`feature`) says what disappears with the unit; a
  `feature` goes through `gogogo recipe uninstall <id>` (or `recipe_uninstall`
  over MCP) and a `servant` is deleted by hand along with its wiring call.
  `recipe install` / `recipe_update` / `recipe_status` and their MCP twins are
  the same engine.
- **New feature code goes in `features/<feature>/handlers/`.** That package is
  the live surface: chi routes, owned auth, `dbgen` queries called directly, the
  same Templ components, the same SSE wire. The entry file is `chi.go` in every
  slice (todo, chat, genui, credits, whiteboard, notes, room, review, landing,
  config). Split a slice into more files by concern (`mutations.go`,
  `stream.go`, `worker.go`) once `chi.go` passes ~200 lines, the way
  `features/todo/handlers/` already is.
- **Never make a feature import another feature's domain for shared code.**
  `cmd/check-flatdeps` allows exactly three shared UI leaves —
  `features/authviews`, `features/sounds`, `features/genui/components` — and
  fails the gate on anything else (so a removal never breaks a neighbour).
  Shared *wire* code goes in a framework-free `internal/` package, or is copied
  feature-locally: the step vocabulary duplicated between
  `features/onboarding` and `features/todo/handlers` is that trade, made
  deliberately.
- **`internal/` packages are closed by the gate too.** `cmd/check-flatdeps`
  lists the flat-stack packages that must stay framework-free; adding one
  means adding it to that list, which is the review moment the guarantee
  needs. Do not create an `internal/foo/` with a single file before checking
  whether it is a file of an existing package.
- **A user-facing message goes through the notifications slice.** Write the row
  with `notifications/handlers.Deliver` (owner, transaction id, channel); never
  call a provider from a handler. The transport is `internal/delivery`
  (`DELIVERY_TRANSPORT=off|smtp|notify`), and `in_app` is never a transport —
  the inbox has one owner.
- **A package with zero importers is opt-in, not dead.** State that in the
  package doc with the two exits: the trigger that wires it, and the exact
  removal step if it never fires.
- **A prompt is a file, not a string.** Model-facing text lives in
  `internal/prompts/files/<domain>/<name>.prompt` (Dotprompt shape: YAML
  frontmatter with name/description/version/variables, body with `{{var}}`)
  and is loaded with `internal/prompts` — `prompts.Text` for prose,
  `prompts.MustRender` when data is spliced in. Never inline it in Go:
  `make check-prompts` fails a prompt-shaped literal, and the separation is
  what lets a prompt be instrumented by id/version and optimized (GEPA)
  without parsing code. Composition logic stays in Go; the prose does not.
  [`docs/prompts.md`](../../docs/prompts.md) has the format, the gate and the
  optimizer workflow.
- **Frontend strings go through the localization seam.** UI text is looked
  up with `internal/i18n.T(ctx, "dominio.chave", nil)` against the catalog
  in ctx; never hardcode a user-facing string in new markup, and never add a
  second translation library. The seam owns locale resolution, lookup,
  plural and number/date formatting — see
  [`docs/research/i18n-2026-11.md`](../../docs/research/i18n-2026-11.md) and
  the `I18N_*` rows in [`docs/configuration.md`](../../docs/configuration.md).
  i18n is ON: the default language is the FIRST tag of `locales.yml`
  (`en-US`), a catalog file is named after its tag, and
  `config.I18NConfig.Default` follows the record instead of carrying a
  literal of its own. Adding a language is a tag plus a catalog, not a switch.
- **An exported name is a promise, so `check-surface` judges it.** A name
  nobody outside its package names (`make check-surface`; baseline in
  `.surface-allow`) is a door left open, and a new one blocks the commit —
  unexport it, or add it to the baseline as a deliberate "not yet". The gate
  only fails on exports with NO consumer at all; `-include-internal` lists the
  review-only tail (own-package-only, test-only) and is not a gate because 435
  + 55 findings on this tree is a number nobody acts on. `package main`,
  methods and fields are out of scope: a `main` cannot be imported, and a
  method's consumer is an interface.

## Two failure shapes

Both were shipped and neither `golangci-lint` nor `go vet` noticed. Full
narrative with the two code shapes (error-cause replacement, wrong
`default`) lives in `references/failure-shapes.md`. Rules:

- **The cause reaches the caller or the log.** If you deliberately replace
  it, a test must assert the replacement still separates the causes.
- **When a value selects a UI target, ask which values own one instead of
  defaulting the rest to a target.** A `default` that performs an action is
  a bet that every future value wants it.

## Exception-to-go gate

Full gate: `references/exception-to-go.md` (summary) + `docs/exception-to-go.md` (normative).

- Zero Zig in tree today. No vendored Zig skill until the first kernel passes the gate.
- Bans: "Zig is faster", manual memory, low-level, speculation, preference, avoiding a Go dep.
- SIMD verbs first: grep portable `simd` for widen/shuffle/shift/narrow — an absent verb is a documented skip, not an attempt. Price CGO vs purego when calls are frequent.
- When vendoring: exactly 1 pinned skill matching the toolchain (`zig-0.16` or `0.17`), never floating latest.
- **API truth is ZLS, never a skill.** No Zig-team skill exists; `zigcc/skills` is a community project. Confirm signatures with ZLS or the local std sources (`zig env`) before writing a call.
- **A native UI written in Zig is [`justrach/nanoui`](https://github.com/justrach/nanoui)** — name it instead of re-deriving the choice. Native UI on the GPU (Metal, macOS) or the CPU rasterizer (Linux/Windows), optional system-webview pages with a generated typed TS client, headless `ui.Tester`. ~0.7 MB/app, zero deps, MIT. It is a SEPARATE binary (peer of `cmd/desktop` on Wails), never a Zig kernel behind a C ABI in `cmd/web`, and it does not waive the Go-baseline-or-profile rule. Pre-1.0: pin a release tag. Details: `references/exception-to-go.md` ("If the answer IS a UI").

## Enforcement (authoritative)

| Check | Command |
|---|---|
| Format | `golangci-lint` gate (not bare `gofumpt`; versions differ) |
| Lint | `make lint-safe` — sizes to the host's free RAM/cores, scopes to changed packages when memory is tight, caps the run in a cgroup (`scripts/lint-safe.sh`). Manual: `golangci-lint run <changed-pkgs>` (the `.golangci.yml` set) |
| Custom rules | `rules/rules.go` via `ruleguard` (`.golangci.yml` → `gocritic.settings.ruleguard`) — project footguns, CI-blocking |
| Templ | `make templ && make datastar-lint` (when `.templ` changed) |
| Sizes/scope | pre-commit `file-sizes` + the registry's coverage test |
| Tests | `go test -race <pkgs>`; full `make ci-local`; stamp `make signoff` |
| Scaffold proof | default is **fast** — tidy, build and the toolchain-pin surface; the plan's `checks.deferred` names what did not run. Pass `--verify` on the scaffold (`verify:true` over MCP), or run `gogogo verify --dir <proj>` later on an existing tree, to close the gate suite (only `go test ./...` stays deferred) |
| Vuln/deadcode | pre-push `govulncheck`, `deadcode -test` |
| Secrets | pre-commit + CI `gitleaks` (`bin/check-secrets.sh`); keys in `~/.secrets/` (600) or age `.env.age` via `bin/init-secrets` — never in git, chat-visible commands, or fixtures; never print values (lengths/names only); `go run ./cmd/check-secrets-env` gates secret-env *sites* (config loader, secrets loader, narrow allowlist) |
| Uninterruptible waits | `forbidigo` (no `time.Sleep` in production; tests exempt) |
| Deps | `go mod tidy && git diff --exit-code go.mod go.sum`; audit adds with `go mod why` |
| Secrets | `~/.secrets/` (600) or age `.env.age` via `bin/init-secrets` — never in git (gitleaks pre-commit + CI), chat-visible commands, or fixtures; never print values (lengths/names only); rotate on suspicion (`expires_at` on provider keys) |

### Working with the linters (three layers, in the order they fire)

**1. `golangci-lint` — the baseline.** `.golangci.yml` is the single source for
which linters run and how they are configured; **read it, do not trust a list in
prose** (this file used to spell out the membership by role, and it drifted).
Do NOT run `golangci-lint run ./...` for a small change — scope it
(`golangci-lint run <changed-pkgs>`); the full repo is ~10x slower and ~2.6 GB
heavier. On a host that also runs other work (agents, production, a co-tenant
daemon), use `make lint-safe`: it measures free RAM and cores at run time, runs
the full repo only when there is headroom, otherwise scopes to changed packages,
and caps the run in a cgroup.

```bash
golangci-lint help linters                      # everything available
golangci-lint linters | grep -A1 '^enabled'     # what this config turns on
```

Adding a linter: enable it under `linters.enable` in `.golangci.yml`, then run
`golangci-lint run <pkgs>` and fix what it reports **before** committing — a
newly enabled linter that fails CI is worse than not enabling it. A rule with
false positives here teaches people to add `//nolint`, which is the opposite of
the intent.

`//nolint` is a last resort, almost never used. CI enforces this through
`nolintlint` (`require-specific` + `require-explanation` in `.golangci.yml`):
a bare directive or one without a reason fails the gate. Before suppressing,
work through this order — each step eliminated a real suppression on the
flat-stack migration (Oct 2026):

1. **Split the ctx-free path out.** If the flagged call threads `ctx` into a
   branch that never touches I/O (signals + DOM patch only), extract that
   branch into a function that takes no `ctx`. No `ctx` in scope, no finding,
   no suppression. (3 `contextcheck` hits in `features/todo/handlers/dispatch.go`
   became 1 this way.)
2. **Replace error-as-skip with a bool.** `if err != nil { return nil }` reads
   as swallowed failure (`nilerr`). When the error is really a skip signal
   (anonymous stream, no tenant), pass `hasOwner bool` instead — the skip is
   visible in the signature and the suppression disappears.
3. **Check whether the API is yours.** A sink you own (`SSEHub.Broadcast`,
   26 caller files) can grow a `ctx` parameter — but that is a repo-wide
   refactor, out of scope for the slice at hand; suppress with the reason and
   move on. A third-party sink (`datastar-go`, `RenderAndPatch`) cannot change:
   suppress at the narrowest call site with the boundary named.
4. **Match the existing handler.** If the same call already carries the same
   suppression with the same reason elsewhere in the repo, copy that pattern
   — consistency beats novelty. If it does not, that is a signal your code
   may be shaped wrong; go back to step 1.

Never suppress to make a red gate green without doing steps 1–4 first. A
suppression that states the boundary (`//nolint:contextcheck // SSE-sink
boundary: …`) is a decision; one without a reason is a bypass, and CI treats
it as such.

**2. `ruleguard` — project-specific footguns (`rules/rules.go`).** Wired through
`gocritic` (`settings.gocritic.settings.ruleguard.rules`), so it runs inside the
same `golangci-lint` pass and is CI-blocking. Use it for a footgun that no stock
linter covers — i.e. something this project got wrong at least once. Current
rules (see the file for the full text and the reasoning behind each):

- `TimeAfterInSelect` — a timer allocated per loop iteration
- `BlockingReadBehindDeadline` — a parked `Read` outliving its deadline
- `TickerLoopWithoutExit` — `for range <ticker>.C` has no exit
  (`defer t.Stop()` stops the ticker, not the goroutine on it). ONE arm covers
  both receiver shapes (`ticker.C` and `time.NewTicker(d).C`), which was
  measured rather than assumed: a second arm adds no diagnostic in either
  ordering of a mixed file. Pin it with `rules/rules_test.go`, not by reading
  the pattern.

Writing one — the DSL has traps that all fail silently or confusingly, so
verify with a probe file before trusting the rule:

- Variadic group is `$*name`, **not** `$$$name` (does not parse). It needs a
  name because `Where()` refers to it.
- A metavariable cannot be a selector receiver: `$x.Read($*_)` does not parse;
  `$x.Read($_)` does.
- **Only the FIRST `m.Match` in a rule function is applied.** Two patterns need
  two functions, not two calls — and a single-arm version can look obviously
  correct while silently missing half the cases.
- Patterns match **expressions**, not statements — `for`/`select` bodies need the
  `$*body` form shown above, and `m.File().Text` does not exist.
- A rule that matches nothing is indistinguishable from a rule that is broken:
  confirm it fires on a deliberately bad fixture, then confirm it stays quiet on
  the corrected code. A **typecheck error anywhere in the package also
  suppresses every ruleguard result**, which reads as "the rule never fires".

A rule that fails to load surfaces in `golangci-lint` as the generic
`ruleguard: execution error: used Run() with an empty rule set`, which does not
name the real parse error. Debug it in a scratch module instead:

```bash
go run github.com/quasilyte/go-ruleguard/cmd/ruleguard@v0.4.5 -rules rules/rules.go .
```

`golangci-lint` caches results. **Never run `golangci-lint cache clean` as part
of the normal flow** — the cache is exactly what keeps a run cheap. A cold run
re-type-checks the whole module, spikes memory (600 MB → 2 GB+ in practice), and
is what tips a shared host into swap. Clear it **only** to debug a `ruleguard`
rule change that appears to have had no effect — and note that a test which
needs a fresh compile should point `GOLANGCI_LINT_CACHE` at its own directory
instead (see `rules/rules_test.go`), so it never has to touch the shared one.

**3. `datastar-lint` — the Datastar surface** (`.templ` attributes + Go SDK
calls). See `references/datastar.md`; the client-side rules `golangci-lint`
structurally cannot see. Note it only **blocks** on `ERROR`-severity findings —
warnings print and exit 0.

## Examples

### Example 1: Review concurrent code

**Input:** "Review this handler that spawns goroutines per item."

**Steps:**
1. Read `references/go-concurrency-deltas.md`.
2. Check every `go` has exit + wait (`wg.Go` or `errgroup`), `select` has `ctx.Done()`, channel dirs set.
3. Run scoped `go test -race` + `golangci-lint run <pkg>`.

**Output:** "2 fire-and-forget `go` without wait — converted to `errgroup.SetLimit(8)`, added `ctx.Done()` case, race clean."

### Example 2: .templ change

**Input:** "Added a Datastar morph fragment."

**Steps:**
1. Run `make templ && make datastar-lint`.
2. Verify top element has `id` + `WithSelector` via `RenderAndPatch`.
3. Run `make css` if classes changed, so `css-check` stays green.

**Output:** "datastar-lint clean, CSS rebuilt, `ci-local` gate unaffected."

### Example 3: Perf question

**Input:** "Should this parser go to Zig?"

**Steps:**
1. Follow `references/go-perf.md` then `references/exception-to-go.md`.
2. Demand Go baseline + 30s CPU pprof + `GOEXPERIMENT=simd` evaluation first.

**Output:** "No Zig — pprof shows 80% in SQLite query, not CPU kernel. Fix query first."

## Edge Cases

- `_templ.go` files: excluded from `funlen`/`gocyclo`/`dupl`/`lll` (generated).
- `_test.go`: excluded from `goconst`/`mnd`/`funlen`/`gocyclo`/`bodyclose` (do not close httptest bodies) and `forbidigo` (a test legitimately sleeps to assert absence, pace a fixture, or let a watcher catch up). Read the exclusion list from `.golangci.yml` rather than trusting this line — it is the single source and this prose has drifted before.
- cuelume `data-cuelume-*` attrs: intentional, keep `-only-errors`; add truly shared ones to `.datastar-lint.yaml`.
- `site/**`, `docs/**`: not scanned by Tailwind, not deployed in binary. Never gate them with `css-check`.
- `cmd/desktop`, `cmd/gui`, `cmd/mobile`: separate targets, excluded from web gate (`scripts/web-packages.sh`). Full lint manual (`make lint-gui`); mobile is android-tagged.
- Go 1.27 `gofmt` alignment churn: expect a one-time whitespace diff on old files.

## Test Cases

### Should activate
- "Fix this goroutine leak in the SSE hub"
- "Add context to this repository method"
- "Why does datastar-lint fail on this fragment?"
- "Write a benchmark for this codec"
- "Is this hot path a Zig candidate?"

### Should NOT activate
- "Write landing-page copy" (content, not Go)
- "Design the pricing page CSS" (theme concern, see `docs/ui-themes.md`)
- "Create a Zig kernel because it might be faster" (speculation — gate refuses without profile)
- "Add Zig to cmd/web so it draws the UI" (wrong direction — a native UI is a separate nanoui binary, see the gate)
- "Bump the marketing site Tailwind" (`site/` has its own stylesheet)

## References

| File | What |
|---|---|
| `references/go-concurrency-deltas.md` | wg.Go, errgroup, channels, timers, goleak/synctest/goroutineleak |
| `references/go-perf.md` | pprof runbook, alloc, GOMAXPROCS, jsonv2, simd gate, demonstration-delay latency |
| `references/charts.md` | go-echarts (interactive, browser) vs go-analyze/charts (server-rendered PNG/SVG) |
| `references/go-testing.md` | race, synctest, httptest, B.Loop, SQLite strategy, fix modernizers |
| `references/datastar.md` | wrapper, scope, PatchElements, whitelist, CSS scan roots |
| `references/presence-multi-instance.md` | collaborative presence: seam, doc bridge, federated roster, lease, red-proof checklist |
| `references/exception-to-go.md` | bans, decision, pin policy, what to vendor and when |
| `references/email-secrets.md` | APP_URL + SMTP config, project-scoped age secrets, Mailpit vs real provider |
