# notify: the delivery engine, embedded

notify is the template's **outbound** half: workflows of `email`, `push`,
`chat`, `sms`, `delay`, `digest` and `http_request` steps, subscribers with
per-channel preferences, and a console. It runs inside this binary as a
[DagNats program](dagnats.md) — it registers with the engine the binary already
owns, which grants it storage and its own credentials — so there is no second
process, no second engine and no extra port.

The **inbound** half stays gogogo's: the local inbox
([Notifications](notifications.md)) owns the page, the stream and the reminder; the messages and their read flags are notify’s. notify
is an engine behind the [delivery seam](#the-delivery-seam), never a second
owner of the inbox.

Pinned: notify v0.0.0-20261208180757-8d8becc42efd (go.mod — no tags upstream
yet). `bin/check-notify-pin.sh` fails when this page and go.mod drift.

## What ships

| Surface | Where | Who it is for |
|---|---|---|
| Console | `/notify/console/` | Operators: workflows, subscribers, runs, credentials |
| API | `/notify/v1/...` | A machine holding one of notify's API keys |
| Health | `/notify/readyz`, `/notify/metrics` | Operators, scrapers |
| Program | inside the process | The engine it registers with |

The console is also linked from the account menu, for an operator only, and
only while `NOTIFY_ENABLED` is on **and** the engine this binary started is
wired — the same two facts the fence checks. A link to a 404 is worse than no
link.

`NOTIFY_ENABLED` (default **on**) is the switch. Off, the paths answer 404 and
nothing is started; with `DAGNATS_ENABLED=false` notify stays off too, with a
warning, because a program without an engine has nothing to attach to.

| Variable | Default | Meaning |
|---|---|---|
| `NOTIFY_ENABLED` | `true` | Start the program and mount `/notify` |
| `NOTIFY_DB` | `$DATA_DIR/notify/notify.db` | notify's own SQLite file |
| `NOTIFY_MASTER_KEY_HEX` | unset | 64 hex chars; wins over the key file below |
| `NOTIFY_MASTER_KEY_FILE` | `$DATA_DIR/notify/master.key` | Generated on first boot, mode 0600 |
| `NOTIFY_SEED` | `$DATA_DIR/notify/notify.seed` | notify's NKey seed, created on first start |
| `NOTIFY_API_KEY_FILE` | `$DATA_DIR/notify/api.key` | The app's own tenant key, written on first boot; the delivery transport signs with it and the console broker exchanges it for a session |
| `NOTIFY_CONSOLE_URL` | `/console/` | What the console links to for the engine console |

Everything lives under `DATA_DIR`, so a backup of the data directory carries
notify's database, key and seed together.

## Two fences, because it serves two clients

The mount is composed on the router, like every other route, so the edge
middleware (security headers, CSP nonce, rate limit, same-origin guard) applies.
Inside it:

- **`/notify/console/`** rides the same operator fence as the engine console:
  session + `ADMIN_EMAILS` + the admin role. The demo seed publishes `demo1`'s
  password, so "is an admin" is not an operator identity on its own.
  **The console's login page is brokered**: an operator who already proved who
  they are to gogogo is never asked for the tenant key. The app reads
  `$DATA_DIR/notify/api.key`, runs notify's own double-submit handshake in
  process and replays the resulting session cookie, so the page a browser would
  have to fill in is never the one it lands on. A broker failure answers 503,
  not the form, because the form is the dead end this exists to remove.
- **Everything else** is authenticated by notify's own API keys
  (`Authorization: ApiKey <key>`). The session fence does not apply there
  because the caller is a server-side delivery client, not a browser. Without a
  key those paths answer 401.

`/notify` on its own redirects to `/notify/`.

The RBAC policy carries the same split (`internal/rbac/casbin/policy.csv` and
`publicRoutes` in `internal/rbac/policy_intent.go`): `/notify`, `/notify/readyz`,
`/notify/metrics` and `/notify/v1/*` are anonymous at gogogo's layer because
notify authenticates them itself; the console stays on `p, admin, /*, .*`.
Without those rows the session gate answered notify's own health check with
`sign-in required`, which is how the first boot of this feature failed.

**The console costs one CSP relaxation.** notify's console bootstraps with an
INLINE `<script type="module">` importing its assets (`internal/console/templates/layout.html`)
and has no nonce concept. Under the strict `script-src 'self' 'nonce-…'` the page
renders and never runs, so `cspPolicyFor` (`internal/server/edge.go`) emits
`script-src 'self' 'unsafe-inline'` for `/notify/console` and its subtree — exact
paths, not a prefix, so `/notify/consoleish` keeps the strict policy. Every other
header is unchanged and the subtree is operator-only. A nonce-aware console
upstream would let this go.

## The delivery seam

`DELIVERY_TRANSPORT` stays the seam's switch, and notify backs it with one
value — the client talks to the mount in this process, so there is no URL or
key to paste:

```sh
DELIVERY_TRANSPORT=notify
```

The key file (`$DATA_DIR/notify/api.key`) is written on the first boot that
provisions a tenant: the app makes itself notify's first tenant
(`EnsureTenant`, idempotent), so a fresh clone needs no CLI step. `NOTIFY_URL`
still wins when a deployment points the transport at a *different* engine.

`in_app` is delivered through notify too. The inbox slice triggers the
`gogogo-inbox` workflow with the delivery's `transactionId`, and the engine
stores the message the page renders — there is no second record here. The table
this app used to keep was dropped (`0019_drop_notifications.sql`) because two
rows for one message is exactly the drift the split exists to prevent.

## What the app calls

Five calls, all against the mount in this process and all signed with the tenant
key. The shapes below were read off the running program and are pinned by
`TestNotifyFeedCallsMatchTheEngine`, which boots it:

| Call | Path | Shape |
|---|---|---|
| feed | `GET /v1/notifications?subscriberId=…&limit=…` | envelope `{items, totalCount}`, newest first |
| messages | `GET /v1/notifications/{id}/messages` | a **bare array**, not an envelope |
| count | `GET /v1/messages/count?subscriberId=…&unread=true` | `{count}` — what the badge shows; the channel defaults to `in_app` |
| mark | `POST /v1/messages/{id}/{seen\|read\|unread\|archive\|unarchive}` | body carries `subscriberId`; a foreign id answers **404** |
| mark-all | `POST /v1/messages/mark` | `{subscriberId, all:true, as:"read"}` — the page's read-all, one call |

## Removing it

`NOTIFY_ENABLED=false` is the runtime path. Deletion is small and leaves no
migration behind, because notify's state is files under `$DATA_DIR/notify`:
delete `cmd/web/notify.go`, `internal/server/notify.go`, `config/notify_env.go`,
the `notify` row in `internal/capabilities`, the `mountNotify`/`NotifyMount`
pair in `internal/server/chi.go`, the `startNotify`/`stopNotify` calls in
`cmd/web/main.go` and the `Notify` field in `config/types.go`. See the
capability row for the authoritative list.

## Cost, measured

Measured on the pinned versions (arm64, Go 1.27.4), same commit, `./cmd/web`
built twice:

| Build | Without notify | With notify | Delta |
|---|---|---|---|
| `go build` (default) | 136.5 MB | 178.9 MB | **+42.4 MB** |
| `-s -w -trimpath` (what `deploy/Dockerfile.prod` ships) | 102.5 MB | 131.1 MB | **+28.6 MB (+28%)** |

28 modules enter `go.mod`, but the *code* is a small part of that: notify 1.75 MB,
ncruces 2.77 MB, the two model SDKs 2.20 MB, minio 0.59 MB, parquet 0.52 MB —
about **8 MB of linked non-stdlib code**. The rest of the growth is Go's own
`.gopclntab`/`.dynsym`/debug sections, which `-s -w` only partly removes. Most
transitive modules (go-geom, msgp, go-smtp, webpush) never survive the linker.
A standalone stub of the same graph is 43 MB, 32 MB of which is Go's FIPS DRBG
blob that every binary already carries.

Two costs stay real:

- **A second SQLite engine.** notify opens its own file with ncruces, the
  driver `cmd/gui` and mobile already link; `cmd/web` reaches it through notify.
  Two files, two engines, one writer each — deliberate, because the two schemas
  collide on `schema_migrations` and `notifications`.
- **JetStream budget.** notify's grant reserves ~650 MB of the engine's store
  (10 GiB by default). The budget is accounting, not allocated disk, but it
  bounds growth: `DAGNATS_MAX_STORE_BYTES` dials it down on a small host, and a
  budget too small for notify refuses its registration (`budget_exceeded`) at
  boot instead of evicting app streams. Size it above what the app already
  holds plus notify's reserve.

  It cannot go *below* what the existing streams already reserve, and it fails
  hard rather than trimming: a data dir whose 11 streams reserve 9.1 GiB makes
  a 3 GiB budget refuse to boot (`cannot shrink these ceilings under the new
  budget`), and with the engine down notify never attaches — the console
  answers `notify is not running`. The knob is for a fresh install, not for
  tightening a running one.

  The low-disk warning threshold is `max(DAGNATS_DISK_FREE_MIN_BYTES, 2x
  budget)`, so it is 20 GiB at the default and no floor lowers it. The
  "disk space low" error on a small host is expected and does not stop
  JetStream; the engine shipped without one for months.

## Proving it works

Two tests, two different questions.

`cmd/web/notify_integration_test.go` boots the engine this binary starts,
attaches notify as a program, provisions the app's own tenant, and drives the
real API end to end: publish an `in_app` workflow, add a subscriber, trigger an
event, then read the message back from
`/v1/notifications/{id}/messages` and the run from the engine's own
`/runs/{id}`. The delivery is the assertion — a stopped worker, a wrong task
type and a second dagnats all look green from the wiring alone. It runs in about
a second, so `go test ./cmd/web` covers it.

The boot smoke (`/notify/readyz`, the two fences, the CSP header) stays
separate, because it has to pass on a host with no engine at all.

## Trust

Upstream is explicit that program permissions are guardrails against mistakes,
not an isolation boundary: a program can still write arbitrary data into the
account through JetStream reply reflection (dagnats#909). notify is a trusted
in-process component here — the same trust the engine already has — and it does
not become a place to run untrusted third-party code.
