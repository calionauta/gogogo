# Research, comparisons and tradeoff decisions

This is the single entry point for every research note, comparison and
tradeoff decision in the repo. Each page records what was evaluated, when, and
what was chosen, so a later reader can tell a current decision from a past one.

Use this hub when you are about to change a foundational choice, or when you
need the reasoning behind one. The implementation docs are linked from the
individual notes.

## UI and frontend

| page | reviewed | answers |
|---|---|---|
| [UI engine research](ui-engine-research.md) | 2026-10-21 | templ vs gsx vs quicktemplate vs gomponents vs html/template: render performance, diagnostics and forkability |
| [UI components comparison](ui-components-2026-10-21.md) | 2026-10-21 | DaisyUI vs Starbase vs datastar-ui vs dsx: Datastar/SSE fit, lightness, functionality, maintainability |
| [Generative-UI schemas](genui-schema-patterns-2026-11.md) | 2026-11-12 | OpenUI Lang vs A2UI catalogs measured against this catalog: what is worth copying (per-component fixtures, prompt↔validator parity) and why neither format is adopted |
| [Skill reading policy](skill-reading-policy.md) | 2026-10-25 | must an agent read the whole vendored DaisyUI skill before a `.templ` edit, or the component sections plus the linter? Two arms, same task: +36% tokens and +74% wall clock for the full read, identical markup and gates |
| [Linter vocabulary source](daisyui-vocabulary-source.md) | 2026-10-25 | where a linter's class vocabulary lives (authored map vs derived snapshot), how it stays true, and why `daisyui-lint` embeds a generated snapshot |
| [UI themes](../ui-themes.md) | living | the DaisyUI + themes architecture (single component library, palette catalog) |

## Stack and runtime tradeoffs

| page | reviewed | answers |
|---|---|---|
| [Stack tradeoffs](../stack-tradeoffs.md) | living | what each core choice rejected, what it costs to keep, and when to revisit it |
| [Native language tradeoffs](../native-language-tradeoffs.md) | living | when a native kernel is worth it, and how to decide without preference |
| [Exception to Go](../exception-to-go.md) | living | the Go-first rule, the Zig exception, and the benchmark bar |
| [DB concurrency](../db-concurrency.md) | living | Turso single-writer stance, the probed MVCC path, and revisit triggers |
| [Auth libraries](auth-libraries-2026-10.md) | 2026-10-21 | limen against owning argon2id and sessions: schema ownership, version skew, and the trigger that flips the choice |
| [Supply-chain scanning](supply-chain-scanning-2026.md) | 2026-10-24 | Syft+Grype vs Trivy vs Docker Scout vs OSV-Scanner for SBOM and image CVEs; SBOM-first, pinned actions, fixable-high gate |
| [Native kernel PoCs](native-kernels-2026-10.md) | 2026-10-25 | FNV-1a tie (Go wins) vs grayscale survivor (Zig 2.2x, SIMD verbs gap), loader prices, Rust/Odin probes; procedure held, no threshold change |
| [notify](notify-2026-10.md) | 2026-10-27 | a delivery engine adopted, embedded or mined for its contract: why the inbox stays local, delivery becomes a per-channel seam, and the DagNats engine is never shared |
| [Desktop auth and sync](desktop-auth-sync-2026-10.md) | 2026-10-30 | license gate vs account pairing vs cloud-only vs remote DB: offline-first matrix, why one identity per profile, and the staged `LICENSE_MODE` + sync plan |
| [Mobile Android: the database is the gate](mobile-android-2026-10.md) | 2026-10-30 | the 2026-10-30 emulator spike: tursogo has no Android library, ncruces keeps SQL/migrations shared, cmd/gui chose ncruces explicitly, and a separate the mobile entrypoint is the mobile strategy |

## Scaffolding and installer

| page | reviewed | answers |
|---|---|---|
| [App shapes](app-shapes-2026-11.md) | 2026-11-12 | one template, six products: the closed shape enum (`web`/`api`/`desktop`/`gui`/`mobile`/`full`), where it is recorded, the `shape check` gate, the phase order, and why `api` is the only expensive shape |
| [Scaffold choice](scaffold-choice-2026-10.md) | 2026-10-30 | why the prompt offers only the installer units, the three lists that disagree, and the `Scaffold` class that makes every capability an explicit keep-or-drop |
| [Extensibility](extensibility-2026-11.md) | 2026-11-01 | recipe extensions: why `buildmode=plugin` is out, why a copied-and-owned recipe (not a pinned package) is the right unit, what breaks when code is meant to be edited, why schema must be declared rather than copied, and the ordered spikes that can falsify the idea |
| [Recipe metrics and panel spec](recipe-metrics-panel-2026-11.md) | 2026-11-09 | declarative dashboard metrics (one COUNT per entry) and chat panel spec (name/prompt/writable): what was adopted vs. rejected, the SlicePanel base, the recipe-check evaluator, and the in-repo catalog decision |
| [Recipe outcomes](recipe-outcomes-2026-11.md) | 2026-11-12 | an outcome as two declared counts (success over eligible) instead of an event stream: the validation rules, runtime warnings, what the dashboard shows, why not a Taguchi S/N, and the propose/confirm authorship rule |
| [MyGo shell](mygo-2026-11.md) | 2026-11-08 | MyGo peer shell over the flat stack: webview cookie + SSE proof with `ENVIRONMENT=dev`, loopback vs native `ui.View`/`Bind`, driver matrix, and the `cmd/mygo` build recipe |
| [Internationalization](i18n-2026-11.md) | 2026-11-08 | UI localization: own the seam on the text package, rent CLDR depth only on a trigger — the libraries evaluated, mitigations for their gaps, and the phased plan that deletes cleanly |
| [Headless CMS in Go](headless-cms-go-2026-11.md) | 2026-11-11 | the Go CMS ecosystem probed against the two-month window: ocms-go and ridu as the finalists, why neither is adopted as a dependency (GPL-3.0; Bun + Svelte admin, one maintainer), the four GitHub-as-CMS models and what "issues as pages" actually means, and why the content surface belongs in a recipe |

## Testing and host capacity

| page | reviewed | answers |
|---|---|---|
| [Browser automation on a shared host](browser-automation-2026-10.md) | 2026-10-28 | chrome-headless-shell vs Lightpanda vs happy-dom vs remote CDP on a 4-vCPU / 8 GB box that also runs co-tenant agents; why the engine was never the failure and the lifecycle was |
| [CI wall-clock](ci-wall-clock-2026-10.md) | 2026-10-29 | measured per-job and per-package cost of CI: sharding by measured cost instead of count, PR-only test selection over the dependent closure, narrow caches behind `continue-on-error`, and why the installer suite and the browser suites stay on the pre-merge gate |
| [The Boardy CI playbook](ci-playbook-boardy-2026-10.md) | 2026-10-30 | the 20x/40min-to-2min claim cross-checked against this repo: eight of nine levers already shipped, the paid lever rejected, the untested skip classifier extracted into a tested pure function (`make check-ci-scripts`), and the wall-clock reality that three jobs tie within 5s so a single-job win buys nothing |
| [Moving CI off GitHub](ci-provider-move-2026-10.md) | 2026-10-31 | CircleCI, Dagger, Woodpecker and self-hosted against this repo's own numbers: minutes are already free (public repo), the runner queue is 12s not 11min, and more cores cannot beat a 42s package tail — so a migration is cost without wall-clock |

## Agent tooling

| page | reviewed | answers |
|---|---|---|
| [Go agent tooling](go-agent-tooling-2026-12.md) | 2026-12-24 | mcp-gopls, godoctor, gograph, goast and the rest of the 2026 Go-agent-tooling article: dev harness versus shipped engine, why nothing is embedded (ripwire/gograph are CLIs, gopls MCP is a harness tool), and the target-tree profile as an in-process `go/parser` scan |

## Decisions and rationale

| page | reviewed | answers |
|---|---|---|
| [Domain-first gogogo](domain-first-2026-11.md) | 2026-11-12 | what of DDD actually helps an AI contributor — the domain card (language, boundary, invariants) and its gate, why aggregates/repositories/domain events are ceremony here, and the one testable claim to check after adoption |
| [Architecture decision](../architecture-decision.md) | living | the flat-stack decision record: what it serves, what it replaced, and the migration it completed |
| [Inspirations](../inspirations.md) | living | what this project learned from other projects, credited rather than vendored |
| [Motivation](../motivation.md) | living | the thesis behind the stack and how to choose without hype |

## Decision records and status

[Architecture decision](../architecture-decision.md) is the record of what the
stack is, why, and what it replaced. Two rules keep it readable years later.

- **Status line first.** `Status: accepted (YYYY-MM-DD)`, then `revised
  (YYYY-MM-DD)` when a decided area changes again. A decision a later change
  reverses is marked `superseded by <link> (YYYY-MM-DD)` rather than rewritten,
  so the reversal stays visible instead of disappearing into the current text.
- **Alternatives are argued here, not there.** The record states the choice, the
  evidence and what it replaced, and links to this hub for the comparison. An
  evaluation of something that never shipped is a research page; a comparison of
  what does ship belongs in [stack tradeoffs](../stack-tradeoffs.md). That split
  is what keeps the record short and the reasoning findable.

## How to add a research page

1. Put the file under `docs/research/` when the subject is an evaluation,
   comparison or tradeoff; put implementation docs next to the thing they
   document.
2. Start with a title and a `Reviewed: YYYY-MM-DD` line (or `living` when the
   page is maintained instead of dated).
3. Add the page to this hub and to the site MANIFEST in `site/docsite.config.mjs`.
4. Record the decision and its revisit trigger, not only the winner. A
   comparison without a trigger becomes stale silently.
