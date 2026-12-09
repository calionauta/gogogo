# DagNats durable workflows

Pinned: DagNats v0.0.66 (go.mod). Bump procedure: `bin/check-dagnats-pin.sh`
fails when these drift — then diff upstream `CHANGELOG.md` between the two
tags, update the capability table below, and move the pin in the same commit.

DagNats (`internal/dagnats/`, a `servant` capability row) is the durable multi-step
engine: declarative JSON workflows, state on the JetStream the binary
already runs, console on `:8090` (`DAGNATS_HTTP_ADDR`), opt-out via
`DAGNATS_ENABLED=false`. The browser-facing console is `/console/`
(alias `/dagnats/`), and it is operator-only: admin **and** an
`ADMIN_EMAILS` match, always on regardless of `RBAC_ENABLED`. An empty
list closes it. The reference workflow is onboarding
(`internal/dagnats/workflow.go` + `features/onboarding/`): greet →
await-first-todo (signal) → 3× create-todo → finalize. A second reference is
the reminder (`internal/dagnats/reminder.go`): seed → sleep until `due_at` →
deliver to the inbox, the durable-delay path described in
[Notifications](notifications.md).

Remove via the `dagnats` row in `internal/capabilities` (package +
`cmd/web/dagnats.go` + wiring calls).

## Capability table (DagNats v0.0.66)

Verified against the pinned module, not marketing prose. "Bounded
dynamism" is the design position (upstream ADRs `adr-001`, `adr-002`,
`adr-021`): every dynamic surface carries a numeric bound + validation.

| Capability | Mechanism | Evidence |
|---|---|---|
| Linear multi-step, durable | JSON DAG, `depends_on`, per-step output persisted | `OnboardingWorkflowJSON` survives handler refactors (names, not Go symbols) |
| Branch on result | `skip_if: ParentCond` — `==,!=,<,>,<=,>=` on parent step JSON output; pure, validated | `dag/condition.go`, `types.go`, `stepref.go:49` |
| Durable delay | `sleep` steps: fixed `duration`, `until_input_path`, or `cron` with `cron_timezone`/`cron_timezone_input_path`; the engine owns the timer, no worker involved | `dag/config.go` (`SleepConfig`), `dag/builder.go` (`Sleep`) |
| Dedupe at the trigger | `idempotency_key` names an input path whose value dedups run starts | `dag/types.go` (`WorkflowDef.IdempotencyKey`) |
| Bounded loop | `StepTypeAgentLoop` + `Continue()/Checkpoint()` per iteration; `MaxIterations`/`MaxDuration` enforced | `internal/engine/step_handlers.go` (`checkLoopBounds`), ADR-002 |
| Retry/backoff | fixed / linear / exponential per step | `dag/retry.go` |
| Rate limits | per-step `rate_limit` (per task type) or `keyed_rate_limit` (`key` dot-path, `limit`/`period`/`units`); mutually exclusive and validated | `dag/ratelimit.go` (`RateLimit`, `KeyedRateLimit`) |
| Fan-out | `map` steps: one task per input item, `MaxItems` caps the array | `dag/types.go` (`StepTypeMap`, `MapConfig`) |
| Runtime-planned sub-DAG | planner steps emitting validated fragments (`MaxSteps` 1–100, `MaxDepth` 0–10, `AllowedTasks`) | `dag/planner.go`, `dag/dynamic.go` (`ValidateFragment`) |
| Agent-spawned runs | bounded `ControlPlane` capability + audit KV | ADR-021 (accepted, Phase A shipped) |
| Human/event gates | approval steps, `waitforevent` with match/dotpaths, `WaitForSignal` resume | `approval.go`, `waitforevent.go`; onboarding step 2 |
| Scheduled starts | cron triggers, with `backfill` replaying missed minutes | `internal/trigger/registrar_cron.go` |
| Subworkflows | child runs from KV defs | `dag/subworkflow.go` |
| Multi-node cluster + leases | replicated JetStream, route/leaf config, `api.leases.*` request/reply, leader-routed loads | `server/config.go`, `internal/lease/`, `dagnatstest/cluster_test.go` |
| Observability | OpenTelemetry traces/metrics/logs, OTLP export | `internal/observe/`, `server/config.go` (`OTLPEndpoint`) |
| Embedded programs | a second binary registers over NATS, proves possession of its own NKey, then logs in as a per-program user whose permissions derive from its manifest: declared task types, workflows, its own streams and buckets. The engine grants the storage at registration; `program.Run`/`Attach` do the handshake | `program/run.go`, `programs.UserPermissions`; notify ([notify](notify.md)) runs exactly this way |
| Host-owned shutdown | `server.Config.IgnoreSignals` stops `Run` from installing its own SIGINT/SIGTERM handler, so the embedding host stops programs first and then the engine | `server/config.go`, upstream #998 |
| No free-form expressions | comparisons + dotpaths only; no CEL/eval | closed `validOps` set in `dag/condition.go` |
| No unbounded loops | every loop surface has a static ceiling | `checkLoopBounds`, planner bounds |

## Behavior changes between v0.0.30 and v0.0.66

Same rule as below: verified against `CHANGELOG.md`, and each one changes what a
running system does without a workflow def changing.

- **Embedding a second binary is a first-class feature (0.0.42–0.0.66).** A
  program registers over NATS as an anonymous client, is held pending until it
  proves possession of its NKey, and then logs in as its own user with
  permissions derived from its manifest on every node. Its worker reaches step
  events, journal records, checkpoints, signals and agent inputs through the
  engine relay (`api.p.<name>.*`) instead of writing the engine's buckets, so a
  program that called the global `api.workflows.register` or `api.runs.*` must
  move to the scoped subjects. notify is exactly this case; gogogo's own
  registration is unaffected because it uses root credentials, not a program.
- **`server.Config.IgnoreSignals` (0.0.63, #998).** `Run` used to install its
  own SIGINT/SIGTERM handler, so an embedding host and the engine drained
  concurrently and a deferred cleanup could be skipped. gogogo sets it and owns
  the order: notify stops, then the engine.
- **A program refuses to attach to an engine that cannot answer it (0.0.42).**
  `program.Run` fails with `ErrRelayUnavailable` instead of attaching a worker
  whose runs would stall — which is why the boot waits for `NATSURL()` and logs
  the failure instead of hanging.
- **A run is readable and cancellable as soon as the start returns (0.0.65,
  #1006).** Before, both answered "not found" for the tens of milliseconds
  before the orchestrator wrote the snapshot, and a cancel in that window was
  lost while the run went on to execute.
- **A program's connection survives a node restart (0.0.47).** The first dial and
  every reconnect retry through authorization refusals for
  `Options.AuthRetryWindow` (two minutes) instead of closing for good after two
  refusals.
- **Program permissions are guardrails, not isolation (0.0.43, #909).** A program
  can still write arbitrary data into the account through JetStream reply
  reflection. Run only trusted programs.

## Behavior changes between the template's old pin and v0.0.30

Verified against the module's `CHANGELOG.md`, not prose. Each one changes
engine behavior under an UNCHANGED workflow def, which is why it is written
down here rather than left to the reader of the release notes:

- **`OutputSchema` is now enforced (0.0.30).** When a run completes, each
  terminal step's output is validated against it; a mismatch fails the run
  with the violation as the failing step's error plus a `workflow.failed`
  event, and an unparseable schema is rejected at register time. A def that
  carried an aspirational schema and produced loose output used to pass; it
  now fails. Defs without a schema behave as before.
- **A step is no longer stranded when the engine dies mid-dispatch
  (0.0.30).** The dispatch save marks the step as not-yet-sent and a second
  save clears it once the publish lands, so a redelivered event (or the
  reconciler's pass) sends every step still marked. Cost: one extra snapshot
  write per dispatch.
- **Cron `backfill: true` now replays (0.0.28).** A missed fire replays once
  per matching minute since the last run, oldest first, capped at 100 per
  trigger. It used to be stored and ignored, so a restarted engine silently
  skipped the window.
- **Subject-trigger `debounce` now takes effect (0.0.28).** A burst inside
  `period` starts ONE run with the last payload; `timeout` caps how long a
  window extends. It used to be validated and ignored, so every message
  started a run — a def relying on that accidental behavior now sees fewer,
  later runs.
- **`SetupAll` provisions `triggers`, `trigger_state`, `signals`,
  `checkpoints`, `concurrency_runs` (0.0.28)** and `dagnats-engine` /
  `dagnats-api` create them too, instead of depending on `dagnats serve`
  having run first.
- **KV buckets created outside `SetupAll` are no longer single-replica in a
  cluster (0.0.28)**, and provisioning never LOWERS an existing stream's or
  bucket's replica count (0.0.29) — a lower factor keeps the existing count
  and logs a warning; reduce replicas with the `nats` CLI if you mean it.
- **Replica factor comes from the cluster, not a guess (0.0.29).**
  `dagnats-engine` and `dagnats-api` read
  `DAGNATS_NATS_JETSTREAM_REPLICAS` like `dagnats serve` and derive it from
  the cluster when unset; a booting cluster that refuses three replicas
  fails startup naming that variable instead of silently falling back to one.
- **A run whose pinned def was deleted can be cancelled (0.0.29).** It used
  to fail with "pinned to workflow def version ... which no longer exists",
  go to the dead-letter stream and stay `running`; it is now cancelled like
  any other, releasing its tasks, waiters, locks and child runs.
- **Malformed defs fail validation instead of panicking** at run start, and
  an incomplete `cancel_on` entry is rejected upfront (0.0.28).

## Gotchas learned here (not upstream)

- Per-step `config` is NOT delivered to workers (engine dispatch omits
  it); per-step `metadata` IS (restored v0.0.22). Data rides the
  input/output chain instead — see `ExampleTodoTexts` in
  `internal/dagnats/workflow.go`.
- `QueueSnapshotInterval` must be non-zero (upstream panics) — defaulted
  in `NewServer`.
- **Sharing the JetStream store changes how streams must be ensured.** Adding a
  stream that already exists is not a no-op: the server checks the storage
  reservation on `AddStream` BEFORE it notices the stream, so the re-add counts
  `MaxBytes` twice and fails with "insufficient storage resources" once a
  program's grant fills the store. `EnsureStreamOn` therefore looks the stream up
  first and updates an existing one — the red-proof is
  `internal/nats/stream_ensure_order_test.go`.
- **That update must not happen when nothing changed.** nats-server's stream
  update rewrites the file store's config without the lock its consumer-create
  path holds, so an unconditional update at boot races a consumer being created
  on the same stream, which the race detector reports inside nats-server
  (`fileStore.UpdateConfig` vs `fileStore.ConsumerStore`). `EnsureStreamOn`
  compares the stored config first and writes only when a field a caller sets
  differs; zero means "the caller said nothing", because the server answers an
  unset bound as `-1` and fills its own defaults. A field added to the struct
  without a corresponding comparison is a skipped write, which
  `TestStreamConfigFieldsAreAccountedFor` fails on.

## For LLM agents: how to add a workflow

1. Write the JSON def in `internal/dagnats/` (names as task contracts,
   data in the I/O chain, branches as `skip_if`, loops as agent-loop
   steps with explicit bounds).
2. Register task handlers on the queue worker (same names).
3. Validate through the engine (`make ci-local` runs the onboarding
   e2e; a red-proofed test per new workflow).
4. Upstream references (read before inventing): the module's `AGENTS.md`
   (TigerStyle rules), `docs/architecture/adr-002-durable-agent-loop.md`,
   `docs/architecture/adr-021-ad-hoc-agent-runtimes.md`,
   `docs/workflow-schema.json`. Operator surface: console (`:8090`),
   `cli/`, REST + NATS-micro control plane.

## Related

- [Stack in layers](stack-layers.md) — why DagNats and not Temporal.
- [Async layers](async-layers.md) — where workflows sit among the seven.
