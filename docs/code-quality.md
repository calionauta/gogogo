# Code quality

The template ships a strict `golangci-lint` configuration (the list is `.golangci.yml`)
designed to catch the kinds of mistakes LLMs make most often: unchecked errors,
insecure patterns, broken context propagation, resource leaks, and inconsistent
error wrapping. The goal is not to block development but to redirect agents
toward correct Go idioms automatically.

Rules the project learned by hand live in `rules/rules.go` and are loaded by
`gocritic`'s `ruleguard` check (see [Custom rules](#custom-rules-ruleguard)
below) — prose guidance that a linter can enforce is enforced instead.

The rules an **agent** is meant to load — Go idioms, concurrency, testing, the
exception-to-go gate — live in
[`skills/gogogo-coding-standards`](https://github.com/calionauta/gogogo/tree/master/skills/gogogo-coding-standards)
(install with `npx skills add calionauta/gogogo`). Its frontmatter is validated
by `make check-skill-frontmatter`, because the skill *host* parses that YAML and
this repo's build never does.

## What the linters enforce

| Category | Linters | What they catch |
|----------|---------|-----------------|
| Correctness | `govet`, `staticcheck`, `errcheck`, `ineffassign`, `unused` | Shadowed variables, dead code, unchecked returns |
| Error handling | `errorlint`, `nilerr`, `gosec` | Wrong `%w` formatting, returning nil inside an error path, hardcoded credentials |
| Resource safety | `bodyclose`, `noctx`, `fatcontext`, `prealloc` | HTTP bodies and contexts not closed or propagated, nested `context.With*` inside loops, slices grown without a capacity hint |
| Cancellation | `forbidigo` (no bare `time.Sleep`), `contextcheck` | A wait that cannot be interrupted: `time.Sleep` holds its goroutine — and any `wg.Wait()` draining it at shutdown — for its full duration. Three real sites shipped this way (the queue worker's 1s receive-error backoff, the onboarding-greet pause, and its retry loop); all three are now `select` on a context. Test files are exempt, because asserting an ABSENCE sometimes needs a fixed window. |
| Test quality | `thelper`, `testifylint`, `sloglint`, `containedctx`, `cmd/check-test-value` | Missing `t.Helper()`, `assert` vs `require` misuse, context embedded in structs, vacuous or err-only Tests (no wire-symptom assert) |
| Complexity | `gocyclo`, `gocognit`, `funlen` | Functions too long or too nested to hold in working memory |
| YAGNI | `unparam` | A parameter that is constant (or a result that is unused) at every call site: a constant wearing a parameter’s clothes, or a return nobody reads. Removing it is the fix — a placeholder `_` return is not. |
| Style | `revive`, `gocritic`, `tagliatelle`, `goconst`, `mnd`, `dupl`, `lll`, `modernize`, `perfsprint`, `usestdlibvars`, `nolintlint` | Non-idiomatic patterns, magic numbers, duplicated code, long lines, slow `fmt.Sprintf`, literal `"200"`/`"GET"` instead of `http.StatusOK`/`http.MethodGet`, and ill-formed or unexplained `//nolint` directives |
| Completeness | `exhaustive` | A `switch` on a named type that omits a declared constant. The omitted value falls into `default:` (or off the end) and reads as "handled" while nothing handles it — the failure mode is a state that silently disappears from a report (it shipped one here: `PlanResult.Counts` had no bucket for `gone`, so an install's JSON counts came up short of its plan). A deliberate omission is written down, never implied: `default:` for "the rest is ignored on purpose", or a named `case` for the value that does nothing. |
| Formatting | `gofumpt` + `goimports` (formatters, not linters) | Compulsory consistent layout and import ordering |

The configuration lives in `.golangci.yml` at the project root — read it if you
need to understand what each linter expects.

**If a lint forces you to restructure code, that is usually a sign the original
approach had a deeper issue.**

## Running each layer

| Command | What it checks |
|---|---|
| `make lint` | `go vet` + `golangci-lint` over the web packages — `scripts/web-packages.sh` excludes `cmd/desktop`, `cmd/gui` and `cmd/mobile` |
| `make lint-safe` | Host-aware lint: sizes the run to free RAM/cores, scopes to changed packages when memory is tight, caps the run in a cgroup (`scripts/lint-safe.sh`). Prefer over `make lint` on a shared host. |
| `make datastar-lint` | Datastar anti-patterns in `.templ` files and the Go SDK calls behind them (`bin/datastar-lint` runs the pinned `go tool datastar-lint` with the html, templ and go analyzers) |
| `make daisyui-lint` | DaisyUI class vocabulary in `.templ`/HTML: a typo'd or retired class renders with no styles and no error anywhere else. Runs the pinned `go tool daisyui-lint --strict` (version in `go.mod`) over `features/` + `internal/` and reads `chrome.css`/`app.css`, so classes this repo defines are not reported as foreign |
| `make check-classes` | The integrity half of the same vocabulary: a `ui-*`/`app-*`/`is-*` class used in a `.templ` but absent from `chrome.css`, a kit-table class in `docs/ui-shell.md` that no longer exists, a dead selector with no consumer, or a DaisyUI part (`join-item`, `dropdown-content`, `toggle`) on the wrong host element |
| `make fmt` | `gofumpt` + `goimports` formatting only |
| `make ci-local` | Full local gate, identical to CI: check-host-capacity → reap-stale → check-browser-cleanup → check-generated → check-shape → check-recipes → check-sizes → datastar-lint → css-check → check-no-jsx → check-ci-scripts → check-classes → daisyui-lint → check-flatdeps → check-product-boundary → check-typed-states → check-surface → check-surface-methods → check-domains → check-secrets-env → check-dagnats-pin → check-skill-frontmatter → install-sh-guard → check-prompts → check-docs → check-mcp → golangci-lint → race tests → build → binary boot smoke → Playwright smoke |
| `make check-stelow-drift` | Verifies the vendored `stelow-workflow-coding-standards` copy still matches its pinned upstream commit AND that upstream `main` has not moved. Advisory in pre-commit (never blocks on a network call); `--strict` here and in the weekly `stelow-drift` workflow. Update with `scripts/refresh-stelow.sh` — never by hand. |

We deliberately keep `gofumpt` and `goimports` as **formatters** (not linters)
so `golangci-lint run` never auto-formats your files — formatting is a separate
explicit step. `ci-local` uses `golangci-lint` as the authoritative formatter
gate rather than the standalone `gofumpt` binary, which can be a newer release
than the one golangci-lint bundles and would otherwise produce false-positive
listings.

## Never run `golangci-lint run ./...`

It is not merely slow (below) — on a host without the Wails webview headers it
**hides findings instead of reporting them**. `./...` includes `cmd/desktop`,
whose package fails to load, and the failure ABORTS the analysis, so the run
reports exactly:

```
1 issues:
* typecheck: 1
```

and everything else is lost. Measured on this tree: `./...` reported **0**
`exhaustive` findings where the real package set reported **9**. A run that
looks like a verdict without being one, which is worse than an error.

So the package set has one definition, `scripts/web-packages.sh`, and one
entrypoint, `scripts/golangci.sh`, which `make lint`, `make ci-local` and the
CI lint step all call. It refuses to run when the package list comes back
empty, because an empty argument list is `golangci-lint run` — i.e. `./...`
again. Adding a package outside `features/` or `internal/` needs a change to
`web-packages.sh`, not to a `golangci-lint` invocation.

## Scope your lint runs

After that, scope further to the packages you touched. Always scope:

```bash
golangci-lint run ./features/todo/... ./internal/server/...
```

On a host that also runs other work (agents, production, a co-tenant daemon),
use `make lint-safe` instead. It measures free RAM and cores at run time, runs
the full repo only when there is headroom, otherwise scopes to the changed
packages, and caps the run in a cgroup. It also **never** runs
`golangci-lint cache clean` — the cache is what keeps a run cheap, and a cold
run re-type-checks the whole module and spikes memory.

## Custom rules (ruleguard)

Some footguns are project-specific — no off-the-shelf linter covers them, so
instructing an agent about them in prose is the only alternative. Instead they
are encoded in **`rules/rules.go`** and loaded by `gocritic`'s built-in
`ruleguard` engine (`.golangci.yml` →
`linters.settings.gocritic.settings.ruleguard.rules`). CI fails on a hit, so
the rule is enforced rather than merely documented.

The current rules flag `<-time.After(...)` used directly as a `select` case,
`for range <ticker>.C` loops with no exit, 500 bodies concatenating
`err.Error()`, and the `sqlite` driver name — each documents its own bitten
precedent and reference fix inline. Matching narrow shapes (the *receive*
form of `time.After`, the 500-only error text) keeps legitimate neighbours
unflagged.

Structural boundaries live one level up, in **`cmd/check-flatdeps`**
(`make check-flatdeps`, same gate in CI and pre-commit): no banned framework
in the dependency closure, no cross-feature domain imports (shared UI leaves
`authviews`, `sounds`, `genui/components` excepted), and `sql.Open` only in
owner packages (`internal/db/`, `internal/queue/`, `features/credits/`).

Secret plumbing has its own gate, **`cmd/check-secrets-env`**
(`make check-secrets-env`, same gate in CI and pre-commit):
`os.Getenv`/`LookupEnv`/`Setenv` with secret-shaped names (`*_KEY`,
`*_TOKEN`, `*_SECRET`, `*_PASSWORD`, …) may only run in owner files —
`config/` (single source of truth), `internal/secrets/` (age loader),
and the narrowly reasoned call sites listed in the tool. Values stay
gitleaks' job; this tool guards *sites*, so a new credential either
lands in config (documented, masked on `/config`, age-sourced) or fails
with the file and line named.

Adding a rule:

- Patterns are **expressions**, not statements — `select { case ... }` does not
  parse. Match the call and constrain with `.Where()` when context matters.
- The file needs the `//go:build ruleguard` tag; `github.com/quasilyte/go-ruleguard/dsl`
  is a build-time dependency declared in `go.mod`.
- **Never duplicate a stock linter** — `perfsprint` already covers
  `fmt.Sprintf` → `strconv`, so a rule for it would be pure noise.
- Keep the set small. A rule with false positives teaches people to ignore the
  linter. Verify a new rule against the real tree (`make lint`) before
  committing it — never `golangci-lint run ./...`, which hides findings.

Full-repo lint is reserved for `make lint` and `make ci-local`; on a
memory-tight host prefer `make lint-safe`, which decides full vs scoped from
the machine's free RAM.

## Git hooks

The lefthook hooks (`make setup`) run `gofumpt`, `goimports`, `datastar-lint`,
`daisyui-lint`, `check-classes`, a CSS staleness check, `go mod tidy`, the
registry-conformance check, and a host-aware `golangci-lint`
(`scripts/lint-safe.sh`) on every commit — so formatting and lint violations
never reach the remote. Jobs are glob-filtered (only run when matching files are
staged) and executed in parallel.

Run **`make signoff`** for the full gate before pushing. See
[Local CI](local-ci.md) for the tier ladder and why it beats waiting on remote
runners.

## Datastar-specific rules

`make datastar-lint` catches mistakes `golangci-lint` cannot see, because they
live in `.templ` markup rather than Go:

- A `PatchElements` whose top-level element lacks an `id` and a
  `WithSelector` selector throws `PatchElementsNoTargetsFound` in the client.
  Pair `internal/datastar.RenderAndPatch` with an explicit selector.
- Prefer Datastar attributes (`data-on:*`, signals, expressions,
  `__window`/`__document` modifiers) over vanilla JS for client-side logic.
  Inline JS only when unavoidable, kept adjacent to the markup so the behavior
  stays local.
- `<html data-signals>` is JSON, and the pre-paint theme bootstrap
  (`authviews.ThemeHead`) MERGES its `theme` key into it — never writes a fresh
  object, which drops every seed on the page before Datastar reads the
  attribute. A page that seeds state there (`review_pending`, `genui_pending`,
  `chat_thinking`) must emit valid JSON for the merge to work.
- **A template that owns `<html>` must wire `$theme`, or the picker looks
  broken.** Inside the app that is not a page's problem any more: module pages
  render a body through `internal/ui.Shell`, which spreads the helper itself.
  The one surface outside the shell (login) owns the document, so it spreads it
  by hand:

  ```templ
  <html lang="en" { authviews.ThemeRootAttrs("")... }>
  <!-- or, keeping the page's own seeds: -->
  <html lang="en" { authviews.ThemeRootAttrs(MarshalSignals(signals))... }>
  ```

  `ThemeRootAttrs` supplies `data-signals` + `data-attr:data-theme` +
  `data-class:dark` + `data-theme-dark` (the dark-palette list the pre-paint
  bootstrap and `theme.js` read). The copy-per-page form is what diverged:
  `/config` and `/room` once shipped a toggle with none of
  the bindings, and it silently did nothing. `features/authviews/theme_test.go`
  scans every template that owns `<html>` and fails on one that forgets.
- **Icons are inline SVG (`internal/icon.Icon`), not a web component.** There
  used to be an `<iconify-icon>` tag that laid out at 0×0 without its script,
  so every icon was simply missing on a page that forgot it and a swapping
  toggle looked like it vanished. The glyphs are vendored in
  `internal/icon/icons.go`; no script, no flash, no per-page obligation.
- A signal that never reached the store is read as `""`, and Datastar's
  `data-attr:disabled` sets the attribute for everything that is not `false` or
  `null` — `""` AND `undefined` included — so a wiped seed is a control born
  disabled. Only its own submit handler clears it, so the page cannot recover. A
  stream handshake that re-seeds the signal (Chat merges `pending: false` on
  connect) can hide the loss; don't rely on it.

  The same trap fires WITHOUT anyone wiping a seed, which is why every
  `data-attr:*` expression is written `!!(...)`. An unset signal reads `""`, and
  `"" && !x` returns `""` — not `false` — so the natural conjunction disables its
  control on first paint. `Run durable workflow` and the delete-confirm `Delete`
  on `/todo` were both permanently disabled
  (`$onboardingActive && !$workflowCompleted` and `$deleting`, both steppers the
  page deliberately leaves unset). A Go test cannot see this: the render is
  correct and only the browser's evaluation is wrong.
  `features/todo/components/disabled_attrs_test.go` renders the page and fails
  on any `data-attr:disabled` value that is not `!!`-prefixed — keep the rule
  uniform (`!!($a || $b.trim())`, not bare comparisons) so the check needs no JS
  parser.
- **A `data-bind` signal is client-owned: never write it from a server merge.**
  The bound element is the source of truth while the user types, and the
  server's copy always lags (a value only arrives after a debounced
  round-trip). A background merge — stream handshake, record-event re-list,
  workflow re-list, mutation re-list — therefore overwrites live input, and the
  debounced request then reads the clobbered value and the feature silently does
  nothing (lived bug: `searchQuery` was written from six call sites — the
  stream handshake, both list endpoints, the mutation re-list, and the `/search`
  response echoing its own `?q=` — and the search box lost its text mid-typing;
  the smoke caught it only intermittently). The composers carried the same
  write: the create response cleared `newTitle` and both ask acks cleared
  `chatPrompt`/`genuiPrompt`, erasing text typed while a slow answer was still
  in flight. The counts are `datastar-lint`'s, not a hand tally: 9 findings on
  the pre-fix tree (7 mentioning `$searchQuery`, one of which was the missing
  `omitempty` on the struct), and **0 after**.
  The struct field must also be `omitempty` **or excluded**: without
  `omitempty` the zero value still marshals (`"x":""`), so removing the field
  from the merge *call* does not stop the write — which is why the first fix
  attempt was a no-op. `CLIENT_BOUND_SIGNAL_NO_OMITEMPTY` (error) and
  `CLIENT_BOUND_SIGNAL_WRITTEN` (error) gate both halves, and since
  datastar-lint v0.16.0 the write check reads **three doors** — a Go merge, a
  `data-signals:key`, a `data-signals={obj}` — because a server-rendered
  signals attribute re-applies on every morph.
  **The zero finding is not a suppression.** `Signals.SearchQuery` is
  `json:"-"`, so it never reaches `data-signals`; the input seeds
  `$searchQuery` from its own `value=` (bind.ts merges with `{ifMissing:
  true}`). The seed therefore never writes a client-owned signal, and there is
  nothing to silence. Reach for `json:"-"` + `value=` before reaching for a
  suppression: the lint reports `SUPPRESS_UNUSED` the moment a write is gone,
  so an escape hatch cannot outlive its subject. This repo goes further:
  `.datastar-lint.yaml` lists `CLIENT_BOUND_SIGNAL_WRITTEN` under
  `suppressions.forbidden`, so a `// datastar-lint:ignore` for it is rejected
  outright (`SUPPRESS_BLOCKED`) even with a reason. The lock is safe precisely
  because the idiom above needs no suppression — a reviewer cannot be talked
  past a comment the linter refuses to accept.
- **A response that echoes the request's own signal is the same clobber.**
  `/search` derives no display value from `?q=` for that reason: the box is
  seeded once, by the input's own `value=` on first render, and every later
  response patches rows only. A response that re-emits what its request carried lands
  late and re-imposes an older value (`?q=kes` overwriting "kestrel"), so the
  rule is not "don't write it in background paths" but "don't write it in any
  response".
- **A tab/scope click carries no search of its own**, so its URL must append
  `&q=$searchQuery`: the list handler reads a missing `q` as "clear the stored
  search", and omitting it drops the active search while the box still shows
  the text.

The lint runs with `-only-errors` in CI, which means only ERROR-severity
findings ever gate. That is why the bound-signal write is ERROR: as a warning it
was invisible to both gates, and the bug it describes shipped with the rule
already in the tree. Custom attributes (the cuelume `data-cuelume-*` set and the
project's own markers) are noise at that severity, so they live in
`.datastar-lint.yaml` under `attributes.allowed` — each verified to have a
consumer before listing, since an entry also hides a misspelling of a real
attribute (`data-variant` was listed long after nothing read it).

## DaisyUI-specific rules

`make daisyui-lint` is the other vocabulary gate, and the one `golangci-lint`
cannot replace: a retired or misspelled class is valid HTML, valid Templ and
valid Go, so nothing fails — the element just renders with no styles. Two
layers divide the job:

- **`check-classes` (integrity).** Three directions of one invariant: every
  `app-*`/`ui-*`/`is-*` class used in a `.templ` is defined in `chrome.css`;
  every class a kit table in `docs/ui-shell.md` lists is still defined; every
  selector in `chrome.css` has a consumer. It also enforces the DaisyUI part
  rules a compiler cannot see (`toggle`/`checkbox`/`radio` on an `<input>`,
  `join-item` under a `join`, `dropdown-content` under a `dropdown`).
- **`daisyui-lint` (vocabulary).** The pinned `go tool daisyui-lint --strict`
  (`go.mod` `tool` directive) validates the class names against the DaisyUI
  release it embeds, over `features/` + `internal/`. `chrome.css` and
  `app.css` are inputs, so a class this repo defines is not reported as
  foreign; `--strict` makes a warning fail the commit.

The split in the Descent page follows the code: `daisyui-lint` guards the
DaisyUI vocabulary every page shares, owned by the `shell` core unit (the theme
catalog and the asset block) and consumed by every feature. `datastar-lint`
guards the Datastar attributes in `.templ`; the `datastar` servant unit
(`internal/datastar`) is the Go seam those pages render through, not the lint
target. Details: [UI shell](ui-shell.md#the-same-rules-travel-daisyui-lint) and
[UI themes](ui-themes.md).

## Concurrency and resources

These are the mistakes `go test -race` alone does not catch (a leak is not a
race). Each has bitten this template; each now has a rule and, where useful, a
linter or a test.

**Background goroutines need a shutdown path.** A `go func()` that loops on
`time.NewTicker` with no exit case survives process shutdown and leaks for the
life of the parent — and if it is started once per request, it leaks per
request. Every long-lived loop selects on a cancellation signal:

```go
for {
    select {
    case <-ctx.Done():  // required
        return
    case <-ticker.C:
        work(ctx)       // pass ctx, not context.Background()
    }
}
```

- Bind the lifetime at WIRING time, not per request. In the composition root the
  shape is `ctx, cancel := context.WithCancel(context.Background())` bound to the
  stack's shutdown and drained via the `stop` func `Serve` returns,
  then hand `ctx` to the worker. See the credits Register in `features/credits/handlers/register.go`,
  `AttachJetStream`, and `internal/queue/` (worker stop path).
- **Never** store `context.Context` in a struct: the `containedctx` linter
  rejects it, and it is the usual cause of a context outliving its scope. Pass
  `ctx` as a parameter or hold a `done chan struct{}` + `sync.Once` (see
  `internal/queue.WorkerPool`, `OnboardingHandler.shutdown`).
- A loop that must survive the client (a durable workflow poll) still must NOT
  use `c.Request.Context()`. Derive from `context.Background()` and cancel on
  app termination, as `OnboardingHandler` does.
- `errgroup` is the right tool when fanning out N tasks that should fail
  together: `g, ctx := errgroup.WithContext(ctx)` then `g.Go(func() error {...})`.
  Do not hand-roll `WaitGroup` + error channel.

**Channels.** A buffer of 0 or 1 around a producer that must not block is a
deadlock waiting to happen; the SSE hub buffers per client
(`config.DefaultClientQueueSize`) and drops on a full channel rather than
blocking the worker pool (`internal/queue/ssehub.go`). Drop deliberately and
log it — never block a shared producer on one slow consumer.

**Test concurrency deterministically with `testing/synctest` (Go 1.24+).**
It runs the code in a bubble where `time` is virtual: a 1-minute ticker fires
instantly, and a leaked goroutine fails the test as a deadlock instead of
hanging CI. See `features/credits/settlement_synctest_test.go`:

```go
synctest.Test(t, func(t *testing.T) {
    go settlementLoop(ctx, time.Minute, drain)
    synctest.Sleep(time.Minute) // virtual — no real wait
    synctest.Wait()             // blocks until the bubble is quiescent
})
```

Use it for timers, tickers, and retry backoffs; use `-race` for data races.
`t.Context()` (Go 1.24+) is the default context in tests — it is cancelled at
cleanup, so it is already the right parent for a test goroutine.

**Assert leaks with `goleak`, never `runtime.NumGoroutine()`.** The count is
process-global and races sibling tests (it can even go *down* mid-test). Use
`defer goleak.VerifyNone(t, goleak.IgnoreCurrent())`, plus
`goleak.IgnoreTopFunction("database/sql.(*DB).connectionOpener")` when the test
opens a DB. See `features/credits/lifecycle_test.go`.

**Timeouts must exceed SQLite's `busy_timeout`.** The repo sets
`busy_timeout(10000)` on the DB DSN, so a writer blocks up to 10s for the lock.
A test or request timeout shorter than that cancels the request while the
database is still legitimately waiting — an intermittent `context deadline
exceeded` that looks like flakiness and is really lock contention. `busyTimeoutMS`
in `internal/db/db.go` is the single source for that value; keep any test HTTP
client's timeout above it (`internal/queue/dsn_test.go` exercises the contention
directly). Every SQLite DSN needs `busy_timeout`
+ `journal_mode(WAL)` **in the DSN**; a `PRAGMA` statement does not cover pooled
connections (`internal/queue/goqite.go` once omitted it).

**Allocating and formatting.** `strconv.Itoa`/`FormatInt` are several times
cheaper than `fmt.Sprintf` on the hot path — reach for `strconv` when the
argument is a single value, and reserve `fmt` for formatting that actually
needs verbs. Preallocate when the size is known: `make([]T, 0, n)` and
`make(map[K]V, n)`. Build strings in a loop with `strings.Builder`, never with
`+=` (each `+=` reallocates and copies the whole string). Do not chase struct
field alignment: `fieldalignment` is intentionally disabled, because padding
the struct hurts readability more than it saves on modern hardware.

**Confining file writes to a directory tree.** When writing into a path that
may come from an untrusted or user-controlled tree, a lexical check
(`filepath.Join` + `HasPrefix`) is not enough — a symlink planted inside the
tree passes it and the write escapes. Use `os.Root` (Go 1.24+):
`r, _ := os.OpenRoot(dir)` then `r.WriteFile(rel, ...)`, `r.MkdirAll(rel, ...)`.
Every operation is resolved against the directory handle and a symlink that
would leave the root is refused. See `internal/installer/tree.go`.

**Resolve the caller's path before deriving the root-relative name.** A
relative `--dir` (the installer's default is `./<name>`) makes every path the
caller builds CWD-relative, and `filepath.Rel` refuses to mix those with the
root's absolute path: each confined operation then fails with
`can't make X relative to Y` while the swallowed-error sites do nothing.

## Export surface

A package exports a name so another package can call it. When nothing outside
ever does, the export is a promise nobody redeemed — the surface reads wide and
the package is shallow behind it. `golangci-lint` cannot see this: `unused`
skips exported names on purpose, because for a library it cannot prove an
importer is absent. `make check-surface` loads the whole module at once and
proves it.

It is deliberately narrower than it could be, because the wider version reports
hundreds of findings nobody would act on (measured on this tree: 233 `internal`
plus 259 `test-only`):

| Class | Meaning | Gates? |
|---|---|---|
| dead | No package — this one, a sibling, or a test — names it. | ✓ |
| internal | Exported, but only its own package names it. | only with `-include-internal` |
| test-only | Only another package's `_test.go` names it. | only with `-include-internal` |

`-depth` also names the **harness-only** exports: names whose only outside
consumer is a `cmd/` main package. They count as used — a command-line shell
really does call them, and `deadcode` is right to keep them reachable — but a
harness is the one caller that can keep an entire file alive while no product
path renders it. That is how a whole deprecated presence implementation
survived three gates: reachable from `cmd/desktop`'s demo, rendered by nothing.
Reported, never gated: a shell calling a package is legitimate; a file nobody
renders is the part a reviewer wants to see.

`test-only` is a stronger signal than its "review" tier suggests. A whole
deprecated presence implementation (~180 lines, superseded by the
`PresenceSeam` interface) was deleted on the first run of `-methods`, and every
one of its exports had already been sitting in this class — the gate had been
saying "only tests name this" about code nothing else used. A `test-only` export
with no production consumer is usually either a seam that should be unexported
or a file nobody removed; `-methods` is what made someone read it.

### Methods are the sibling gap: `-methods`

The original version of this page said methods were out of scope because "a
method's consumer is an interface, and that is `iface`'s question". Measured, it
is not: `iface` reads *interface* method sets. An exported method on a concrete
type that nothing selects and no interface requires is invisible to all three
falgships at once:

| Tool | Why it misses |
|---|---|
| `golangci-lint` `unused` | skips exported names (it cannot prove no importer exists) |
| `iface` | reads interface method sets, never concrete ones |
| `deadcode` | answers for functions reachable from a main, not methods |

`make check-surface-methods` runs it and closes the gap. Its first run found two
real orphans — a `DemoHref` whose behaviour had been replaced by an
inline `fetch()` in the template, and a `HandleIncoming` superseded by
`presenceReader` — both with a comment claiming a caller that no longer existed.

Crediting is real satisfaction (`types.Implements` over the receiver), never a
name match: a name match credits every `Close` in the module the moment one
interface declares one. The one unavoidable approximation is test usage — the
loader runs without `Tests`, so a method named only by its own package's
`_test.go` is credited by name plus receiver, the fail-open direction. Two
shapes are deliberately spared for the same reason: an empty interface
(`any` satisfies everything, so crediting it would make the report always
empty) and generated files.

**Why it is a separate target, and why it is not in the fast gate.** Proving an
exported method unreachable needs the interface types from the *dependencies*,
and type-checking those costs 2.5 s of the 4 s it takes (measured on this tree:
1.03 s for a plain load, 3.55 s with `NeedDeps`). A node-enriched cache would
buy that back at the price of serialising `types.Type` across runs, which is a
worse trade than the seconds. So the export gate stays at 1.6 s in
`ci-local-fast`, and `check-surface-methods` runs in `ci-local` and CI — the
full gate is where a 4 s question belongs.

`package main` (it cannot be imported, so its exports are linker handles like
`-ldflags -X main.BuildTime`) and generated files remain out of scope for the
export question, the latter detected with `ast.IsGenerated` rather than a
`_templ.go`/`.pb.go` suffix list so the next generator someone adopts needs no
gate change.

**The baseline is `.surface-allow`**, one module-relative entry per line. Keeping
it in text is the point: accepting an export is a diff a reviewer reads.
`-update-allow` rewrites it. An entry that no longer matches is an error — a
baseline that tolerates ghosts would let a removed export return unnoticed.

**`-depth` is the same measurement read the other way round**, and it is a
report, never a gate (`-depth` exits 0 always, so wiring it into CI cannot turn
it into a verdict). It answers the question the shallow-module rule actually
asks — how much surface does this package offer, and how much of it does anyone
walk through:

```bash
go run ./cmd/check-surface -depth -min-export 15 | head -8
  4%    1/ 23  features/review/handlers
 29%    7/ 24  internal/queue
 33%   11/ 33  config
```

Read it as a question, not a score: a handlers package scores low because its
surface is routes the framework calls, and that is what it is for. `internal/`
scoring low is worth a look — that is a wide interface with a thin module behind
it, which is the one thing this whole page is about. The columns after the ratio
say WHY the rest is unused (own-package only, test only, nobody), so a low number
can be read instead of distrusted.

`go test ./cmd/check-surface/` carries the rule in fixtures whose answer is
known by construction, so the gate is not "green because this tree happens to
be".

Two implementation notes that are load-bearing, both learned by watching the
gate lie:

- **The loader runs with `Tests: false`.** With `Tests: true` it type-checks the
  plain and the in-package-test variant of a package on concurrent goroutines
  that share `*types.Named`, which trips the race detector inside `go/types`
  itself (intermittently — the worst kind). Test files are read from the AST
  instead, in the same pass that reads build-tag-excluded files.
- **That AST pass reads two use shapes**, because a test uses an export both
  ways: qualified (`nats.StartEmbedded`, another package's test) and
  unqualified (`LoadUnpublished()`, the owner package's own test). Reading only
  selectors reported every tested-but-uncalled export as dead.

The fallback is deliberately one-directional: an AST use can only SUPPRESS a
finding, never create one, so an approximation is safe where an exact answer is
not available. Paths are made absolute and the module prefix carries no trailing
slash — a relative `--dir` once produced `module//catalog`, matched nothing, and
reported a perfectly clean tree.

## File size limits

The pre-commit hook runs a `file-sizes` check. Large files are a smell in this
template specifically because they are usually a sign that a feature grew
monolithically — split by concern rather than raising the limit.

## Related

- [Local CI](local-ci.md) — the tier ladder and `make signoff`.
- [Scope taxonomy](scope-taxonomy.md) — the other structural gate (the
  registry's coverage test).