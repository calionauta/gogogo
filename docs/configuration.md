# Configuration

Every environment variable and runtime constant lives in one place:
`config/config.go`. Change it once, every feature picks up the new value.

## Environment variables

Secrets can come from the environment directly, or — for local development —
from an age-encrypted file in `~/.secrets/` decrypted into the process
environment at boot. Production does not use age: the secrets file is rendered
from GitHub Actions secrets on every deploy. Full explanation, including the
two-file layout (`.env.age` is read, `.env` is the plaintext working copy):
[Getting started → Secrets setup](getting-started.md#secrets-setup).

### Core

| Variable | Default | Purpose |
|---|---|---|
| `PORT` | `8080` | HTTP listen port. `cmd/desktop` binds an ephemeral port unless `PORT` is set explicitly; the window loads the address the listener actually holds |
| `HOST` | `0.0.0.0` | HTTP bind address. `cmd/desktop` defaults to `127.0.0.1` (its only client is its own webview); set `HOST` to serve the desktop on the network |
| `ENVIRONMENT` | `development` | Anything other than `production` selects dev mode |
| `APP_NAME` | binary name | Project name (secrets scope); never empty |
| `APP_INSTANCE_ID` | hostname | Stable per-instance identity for cross-instance fan-out: names the JetStream CRUD durable and tags published events so an instance ignores its own echo. Set it when the hostname changes across restarts (StatefulSet, recreated containers) and you want the durable cursor to survive |
| `APP_SHAPE` | `.gogogo/shape.yml`, else `full` | Product shape at runtime. `api` makes `cmd/web` serve only `/api`, `/health`, `/_ui`, static assets and the auth API; page paths answer 404. Set it explicitly for a deployed API binary; a developer tree reads the shape record when no env is set. Other values (`full`, `web`, `desktop`, `gui`, `mobile`) keep pages on. See [App shape](shape.md) |
| `RECIPES_DISABLED` | unset | Comma-separated feature recipe ids that must not mount even though their code is installed. This is the deploy-time fallback; the durable switch is `recipe_state`, edited from `/config` → Units. A disabled recipe starts no routes and no workers; the change takes effect on the next boot |
| `LOG_LEVEL` | `INFO` | slog level |
| `HTTP_ACCESS_LOG` | `false` | Emit one structured `http: request` line per request (method, path, status, bytes, duration, stream). A stream is logged when it closes, with its real duration. Off by default: a busy SSE page logs a line per stream. A request owned by a mounted capability (every recipe and feature route) is logged **even when this is false**, with a `capability` field — the structural interaction log. The write is flusher-preserving, so enabling it never breaks an SSE handler. |
| `DATA_DIR` | `data` | Root for runtime data. The per-store defaults below (`TURSO_DB_PATH`, `NATS_STORE_DIR`, `DAGNATS_STORE_DIR`, `LICENSE_FILE`, the queue and credentials ledgers) live **under** it, so moving `DATA_DIR` moves all of them; an explicit per-store variable overrides its default. |
| `APP_URL` | unset | Public origin used to build links that leave the process (the magic-link email), e.g. `https://app.example.com`. Required for magic links: without it the endpoint fails closed rather than trusting the request `Host` (which a proxy may rewrite and an attacker may forge). Malformed values fail the boot. Magic, verification and reset links are built from this origin. |
| `RATE_LIMIT_RPM` | `1200` | Per-session dynamic-request budget per minute, falling back to the `gogogo_guest` cookie and then the peer IP for callers without a session so guests cannot bypass it. `0` disables the in-process limiter; the edge reverse proxy remains the primary throttle for a fleet. Behind a proxy the peer IP is the proxy's, so keep the limiter for signed-in/guest identities there. |
| `MAGIC_LINK_BIND_BROWSER` | `false` | Strict mode: a magic link only completes in the browser that requested it (cookie + `bind`). Off by default because email clients open links in another browser/webview; cross-device works either way, and the emailed GET is read-only. |
| `MAGIC_LINK_AUTO_SIGNUP` | `false` | Create a new account on a valid magic-link confirm for an unknown address instead of answering 404. Off by default: existing flows only sign in people who already have an account. |
| `REQUIRE_EMAIL_VERIFICATION` | `false` | Block password login until the address confirms the emailed verification link. OAuth-verified addresses bypass it. |
| `SESSION_IDLE_TIMEOUT` | `0` | Inactivity window (e.g. `30m`, `12h`). `0` keeps the absolute seven-day session TTL only. |
| `SMTP_ADDR` / `SMTP_FROM` | unset | SMTP relay and envelope sender for verification/reset mail, e.g. `smtp.example.com:587` / `no-reply@example.com`. Empty leaves those endpoints closed (503). |
| `DELIVERY_TRANSPORT` | `off` | Transport for the notifications feature's email channel: `off`, `smtp` or `notify`. `smtp` reuses `SMTP_ADDR`/`SMTP_FROM`; `notify` calls the embedded engine's mount in this process (the tenant key is derived), and an external engine needs `NOTIFY_URL` plus `NOTIFY_API_KEY`. An impossible combination fails the boot. |
| `NOTIFY_URL` / `NOTIFY_API_KEY` / `NOTIFY_API_KEY_FILE` | derived | Where `DELIVERY_TRANSPORT=notify` sends. Unset with `NOTIFY_ENABLED` on, the transport calls the mount in this process and signs with `$DATA_DIR/notify/api.key`, which the engine writes on boot. An external engine sets `NOTIFY_URL` and one credential. The adapter creates the workflow `gogogo-delivery` on its first send. See [Notifications](notifications.md). |
| `SMTP_USERNAME` / `SMTP_PASSWORD` | unset | Optional SMTP AUTH credentials; keep them in the age-encrypted secrets file, never in git. |
| `TURSO_DB_PATH` | `<DATA_DIR>/app.db` | Database file for the flat stack (used when `TURSO_DATABASE_URL` is empty). Web/desktop open it with tursogo; `cmd/gui` and the opt-in Android target open the same file with `ncruces/go-sqlite3`. |
| `CHI_ADDR` | unset | Listen-address override for the flat stack. Unset = `HOST:PORT`. `cmd/web` honors it since the flat-stack port (it used to be the staged-seam flag); `cmd/desktop` sets it itself from `HOST` plus `PORT` (or `:0` for an ephemeral port) |

| `SEARCH_MODE` | `substring` | **Default** todo search layer: `substring`, `fuzzy` or `bm25` (see [Search](search.md)). **All three are always wired** and the search box's `Match` picker switches between them per request, so this value only decides which one a tab starts on. `bm25` therefore always writes an index (one postings row per distinct term per mutation); set `SEARCH_MODE=substring` and leave the picker alone if you want searches that cost no writes. An unknown value logs a warning and falls back to `substring` rather than failing the boot — a typo must never make the server unbootable. On upgrade, a boot-time heal re-indexes rows that predate the index, because postings are a cache of a Go stemming function and SQL cannot rebuild them. |

### Localization

| Variable | Default | Purpose |
|---|---|---|
| `I18N_ENABLED` | `true` | Master switch for the localization servant. `true` resolves the request locale (query `lang`, the `gogogo_locale` cookie, then `Accept-Language`) and renders the translated strings in the account panel's language picker; `false` keeps English markup and hides the picker. |
| `SUPPORTED_LOCALES` | `locales.yml`, then the template's own set | Comma-separated locale tags the catalog loader must find. Invalid entries are skipped; the fallback must be in this list or it resets to `en-US`. |
| `DEFAULT_LOCALE` | the FIRST tag of `locales.yml` (`en-US`) | The language a page renders in when the request names none. Must be one of `SUPPORTED_LOCALES`; when unset it follows the record instead of a literal in Go, so the record stays the one place the default is decided. |
| `I18N_REQUIRE_RECIPE_COVERAGE` | `false` | Fail the boot when an installed recipe ships translations but misses one of `SUPPORTED_LOCALES` (or ships none). Off by default because the fallback still renders; `recipe check --strict-locales` applies the same rule before deploy. |

### Realtime and workflows

| Variable | Default | Purpose |
|---|---|---|
| `NATS_ENABLED` | `true` | Boot NATS JetStream for multi-instance broadcast. `false` disables the engine; consumers handle nil. |
| `NATS_STORE_DIR` | under `DATA_DIR` | JetStream storage directory |
| `NATS_LISTEN` | unset | `host:port` for the embedded NATS server. Unset keeps a random loopback port (unreachable from outside). A non-loopback listen is refused unless `NATS_TOKEN` is set. |
| `NATS_TOKEN` | unset | Token clients must present when the listener is exposed. With a private overlay (Tailscale/WireGuard) this is the credential; public exposure additionally needs TLS per connection type. The same token is the leaf credential. |
| `NATS_LEAFNODE_LISTEN` | unset | `host:port` the hub accepts **leaf nodes** on. NATS serves the leaf protocol on its own listener, so the client port cannot accept it. A non-loopback value is refused unless `NATS_TOKEN` is set. A desktop's `CLOUD_SYNC_URL` points here. |
| `NATS_LEAFNODE_URL` | unset | When set, the desktop boots as a NATS Leaf Node attached to your central server. Live CRUD ops cross on core NATS; each side's JetStream stream stays in its own domain, so offline CRUD replay on reconnect is not wired yet. |
| `DAGNATS_ENABLED` | `true` | Boot the DagNats durable workflow engine |
| `DAGNATS_HTTP_ADDR` | `127.0.0.1:8090` | DagNats HTTP API + console (loopback-only; browsers reach the console through the `/console/` reverse proxy on the app mux). The console is operator-only: the session must be `admin` **and** its address must be listed in `ADMIN_EMAILS`. An empty list closes `/console/` and `/dagnats/`. |
| `DAGNATS_NATS_PORT` | `4222` | Shared embedded JetStream port (DagNats boots it; the whiteboard SyncWorker attaches) |
| `DAGNATS_STORE_DIR` | under `DATA_DIR` | DagNats store directory |
| `DAGNATS_GREET_PACING` | `1500ms` | How long the onboarding **greet** step pauses before completing. Exists only so a human watching the stepper can read the "greeting" phase — it is deliberate product latency, so tune it rather than delete it. A non-positive or unparseable value falls back to `1500ms`. Set `0`-ish (e.g. `1ms`) for automated runs. |

### Events and analytics

Both are off by default and share one in-process bus; see [Hooks, events and analytics](hooks-analytics.md).

| Variable | Default | Purpose |
|---|---|---|
| `EVENTS_WEBHOOK_URL` | unset | Outbound webhook sink. Every domain event is POSTed as JSON with an HMAC signature header. Unset means no event leaves the process. The URL is never logged. |
| `EVENTS_WEBHOOK_SECRET` | unset | HMAC-SHA256 key for `X-Gogogo-Signature` (`sha256=<hex>`). Empty sends the event unsigned; a receiver should then treat the source as trusted-network-only. |
| `ANALYTICS_PROVIDER` | `none` | Provider seam: `none` or `posthog`. An unknown value warns and falls back to `none`, and a provider without `ANALYTICS_KEY` also stays `none`, so a typo never sends events. |
| `ANALYTICS_KEY` | unset | Provider project key (PostHog project API key). Server-side only; never rendered into a page. |
| `ANALYTICS_HOST` | `https://app.posthog.com` | Provider ingest origin. Set it for a self-hosted or EU instance. |

### Persistence

| Variable | Default | Purpose |
|---|---|---|

| `OFFLINE_SYNC_ENABLED` | `true` | Durable offline writes. `false` disables the app-shell cache (the service worker) and the NATS CRUD proxy, and retires a worker an earlier deployment installed (plus its caches) on the next page load. The page outbox is NOT disabled: it is the write path, it has always run on every page, and losing a queued write is worse than the cache it protects. |
| `COLLAB_SNAPSHOTS` | `turso` | CRDT snapshot store behind whiteboard/notes. `memory` keeps snapshots process-local (draw without persistence — docs start empty after restart). Unknown values fail closed at boot. |

### LLM

| Variable | Default | Purpose |
|---|---|---|
| `GOAI_API_KEY` | unset | Any OpenAI-compatible provider key. Unset → the AI suggest route is not registered and the button is hidden. |
| `GOAI_BASE_URL` | `https://api.openai.com/v1` | OpenAI-compatible base URL |
| `GOAI_MODEL` | `gpt-4o-mini` | Default model |
| `AI_PROVIDERS` | unset | JSON array of OpenAI-compatible providers (`[{id,label,baseUrl,key,model,timeoutSeconds}]`); when set it replaces the single `GOAI_*` provider and callers may pick one per request. `internal/llm.NewRegistryFromConfig` reads it |
| `AI_DEFAULT` | unset | Provider `id` used when a caller names none (falls back to the first declared provider) |
| `SIMULATE_LLM` | anything but `false` | In-process fake LLM scripting 500 → retry → slow → 200, so you can watch the retry toasts without a provider key. Enabled unless explicitly set to `false` — including in production |

### Review loop (jev judge)

| Variable | Default | Purpose |
|---|---|---|
| `JEV_API_URL` | HAL-X THX-02 (`https://api.hal-x.ai/v1/decide`) | Any jev-compatible endpoint (`POST {state,model,questions}`): THX-02, TypeSafe, self-hosted SimpleJev, tensai. Bare hosts expand to `/v1/systemone` |
| `JEV_MODEL` | `thx-02` | Judge model ID served by the endpoint |
| `JEV_API_KEY` | unset | Judge credential (age-encrypted secrets file). Empty = keyless free tier (60 decisions/min/IP), no `Authorization` header |
| `JEV_FALLBACK_API_URL` | SimpleJev keyless demo (`.../v1/classifier`) | Second endpoint, tried when the primary fails |
| `JEV_FALLBACK_MODEL` | SimpleJev demo classifier | Model ID served by the fallback endpoint |
| `JEV_FALLBACK_API_KEY` | unset | Fallback credential (age-encrypted). Empty = keyless |
| `JEV_TIMEOUT` | `10s` | Per-attempt judge HTTP timeout (both legs) |
| `JEV_CONFIDENCE_THRESHOLD` | `0.7` | Below this the verdict escalates to a human; recalibrate per backend (see [Review loop](review.md)) |
| `JEV_ROUTER_ENABLED` | `false` | Let the same jev-compatible endpoint choose which component a Chat answer leads with. Off = byte-identical prompt to the router-less one |
| `JEV_ROUTER_CONFIDENCE_THRESHOLD` | `0.7` | Below this the pick is ignored and the whole catalog is offered |
| `KIOSK_CLASSIFIER_ENABLED` | `true` | Let the same jev-compatible chain resolve the customer's FINAL order over the draft on screen in one typed call: additions, removals, retractions and "only the named drink". The parser stays the fast path; the engine chooses only among the menu's own IDs, so it can invent no item, size or price. `false` = parser only, additive (an offline counter) |
| `KIOSK_CLASSIFIER_CONFIDENCE_THRESHOLD` | `0.7` | Below this the classifier's choice is ignored and the parser's "missing" stands (the counter re-asks) |
| `GENUI_CHAT_SURFACES` | `catalog,custom,native` | Chat's answer surfaces: CSV of `catalog,custom,native` (every band toggles independently). `custom` is `html_block` (model-invented, sanitized markup). `native` is the app's own panels (real rows from the store). `none` is prose-only: the model answers in plain prose and the page still works. `catalog` alone is the strict showcase (unknown types fail closed). The tab toggles the same names per request from the composer. |

The router (`JEV_ROUTER_*`) and the kiosk's decision engine
(`KIOSK_CLASSIFIER_*`) are opt-in and reuse the primary→fallback chain
above — one chain serves the judge, the router and the order classifier.
Turning it on adds a leading hint to the prompt; it never removes a
component from what the model may emit, and every failure (endpoint down,
low confidence, a label
outside the catalog) falls back to the full catalog, so a leg answers
exactly as it did before. See [Chat](features.md).

### AI credits + BYOK

All dormant unless `CREDITS_ENABLED=true`.

| Variable | Default | Purpose |
|---|---|---|
| `CREDITS_ENABLED` | `false` | Master switch for the ai-credits servant |
| `CREDITS_MONTHLY_CREDITS` | `0` | Monthly entitlement per user |
| `CREDITS_DEFAULT_MODE` | `explicit` | Billing mode applied when a request does not name one |
| `CREDITS_ENC_KEY` | unset | 64 hex chars (`openssl rand -hex 32`). Encrypts user BYOK keys at rest. Anything else fails closed at BYOK configuration. |
| `CREDITS_MODEL` | `GOAI_MODEL`, else `gpt-4o-mini` | Model used for priced managed calls |
| `CREDITS_PRICING_FILE` | unset | Path to a pricing table |
| `BYOK_PROVIDERS` | unset | `openai=https://api.openai.com/v1,groq=https://api.groq.com/openai/v1` |
| `STRIPE_SECRET_KEY` | unset | Stripe top-ups |
| `STRIPE_WEBHOOK_SECRET` | unset | Stripe webhook signature verification |
| `STRIPE_SUCCESS_URL` / `STRIPE_CANCEL_URL` | unset | Redirect targets after top-up |
| `STRIPE_API_BASE` | unset (live Stripe) | Overrides the Stripe API base URL: a local emulator or tunnel, so a checkout is clickable with no key |

With `CREDITS_ENABLED=true`, authenticated users get `GET /api/credits`, the
real Todo **Suggest** path is metered in managed mode, and the app exposes
`POST /api/ai/request`. When both BYOK vars are present,
`POST /api/byok/{provider}/{path...}` injects the user's encrypted key
server-side and records upstream JSON/SSE token usage with
`billing_mode=byok` and `credits_charged=0`.

> The relay trusts the authenticated session user stamped by the app. **Do
> not expose `X-Auth-User` from an external proxy.**

### Auth and admin

| Variable | Default | Purpose |
|---|---|---|
| `SIGNUP_ENABLED` | `true` in dev, `false` in production | Public account creation: the `/signup` page + the `POST /api/auth/signup/credential` API, and first-login OAuth provisioning. Magic links never provision (they only log existing users in). Signup failures are precise (`422 password_too_short` / `invalid_email`, `409 email_taken`); login stays indistinguishable. Close it when `ADMIN_EMAILS` is set: promotion is by email, and anyone who claims an unowned admin address first would be promoted on the next boot. |
| `DEMO_ACCOUNTS_ENABLED` | `true` in dev, `false` in production | Seed `demo1@demo.app` (admin) and `demo2@demo.app` (viewer) with the published password, and prefill/advertise them on `/login`. When off, an existing demo pair is disabled on boot (unusable password, plain `user` role, sessions and magic links revoked), so an upgrade cannot leave the published credentials live. A public production demo must opt in explicitly; a real deployment should leave it off. |
| `PERF_ENABLED` | `true` in dev, `false` in production | Mount the optional operator diagnostics: statsviz at `/debug/statsviz` and the stdlib pprof index at `/debug/pprof`. Operator-only regardless of the flag: the session must be `admin` **and** its address listed in `ADMIN_EMAILS`, so an empty list closes both. |
| `LICENSE_MODE` | `none` | Distribution gate: `none` (install and use), `license` (owner-minted offline token) or `account` (token bound to a server user id, adopted on activation). `license`/`account` block every route except `/activate`, static assets and `/health` until a token is verified; `LICENSE_PUBLIC_KEY` is required. Mint with `go run ./cmd/license mint`. See [Desktop & Mobile](desktop-mobile.md#activation-distribution-gate). |
| `LICENSE_PUBLIC_KEY` | unset | Ed25519 public key (hex, 64 chars; base64 also accepted) that verifies activation tokens. `go run ./cmd/license keygen` prints it once; keep the private key offline. |
| `LICENSE_FILE` | `<DATA_DIR>/license.token` | Where the activated token is stored (0600). Deleting it re-gates the app; the token itself is not secret to the app but is a bearer credential for the entitlement. |
| `LICENSE_PRIVATE_KEY` | unset | Server-only: Ed25519 private key (hex, 64 bytes) used by `/account/device-token` to mint device tokens. The desktop ships only the public key. Set-but-malformed fails the boot. |
| `CLOUD_SYNC_URL` | unset | NATS leaf endpoint embedded in issued device tokens. The desktop writes it to `sync.json` during activation, so the user never types it. |
| `DEVICE_TOKEN_DAYS` | `365` | Lifetime of an issued device token (0 = perpetual). Offline revocation is impossible, so a bounded lifetime plus re-issue is the revocation story. |
| `CLOUD_SYNC_ALLOW` | unset | Optional comma list of hosts (or host:port) that `/account` may connect to. Empty allows any valid NATS URL; set it to stop a session from pointing the app at an arbitrary endpoint. |
| `AUTH_MODE` | `local` | `local` (login) or `open` (no login at all: one fixed local owner, every request already signed in). `open` is the no-authentication distribution; it refuses a non-loopback `HOST` unless `AUTH_OPEN_ALLOW_REMOTE=true`. |
| `AUTH_OPEN_ALLOW_REMOTE` | `false` | Explicit opt-in to serve `AUTH_MODE=open` beyond loopback. Without it, open mode only binds `127.0.0.1`/`::1`: a no-login app reachable from the network is an unauthenticated instance for anyone who can reach the port. |
| `AUTH_ENC_KEY` | auto-created `totp_seal.key` | 64 hex chars (`openssl rand -hex 32`). Seals TOTP secrets at rest (XChaCha20-Poly1305). Unset auto-creates a 0600 key file in the data dir (no operator action; backups must handle it like any secret). Set-but-malformed fails the boot. |
| `ADMIN_UNLOCK_TOKEN` | unset | Master-password token for the "Clear all" form. When present (in the age-encrypted secrets file), the todo UI shows the form; the handler compares constant-time. |
| `RBAC_ENABLED` | `true` in production, `false` in development | Enforce the embedded Casbin policy on every request (deny = login bounce for an anonymous page, 401 for an anonymous data request, 403 once signed in, each with a warn log). `false` is pass-through with identical wiring; production defaults to enforcing, so a deploy that wants the open single-tenant mode must opt out explicitly. When on: anonymous reaches only the public surface (login, auth endpoints, static, health, `/` which redirects); users reach everything except the operator surfaces (`/config`, `/console`, `/dagnats`, `/debug/statsviz`, `/debug/pprof`); admins reach all, but the console and the diagnostics still need an `ADMIN_EMAILS` match. |
| `RBAC_PERMISSIVE` | `false` | Audit-before-enforce rollout: would-be denies are warn-logged (`permissive=1`) and the request proceeds. Set for one deploy after adding a feature's paths, then turn off. Only meaningful with `RBAC_ENABLED=true`. See [RBAC](rbac.md). |
| `RBAC_POLICY_SOURCE` | `embedded` | Where the Casbin rules come from: `embedded` reads the compiled-in `policy.csv`; `db` loads the `casbin_rule` table (seeded from the embedded policy on first boot, then editable at runtime). Any other value falls back to `embedded`. |
| `ADMIN_EMAILS` | unset | Comma-separated addresses promoted to `admin` at boot (existing rows only — never provisions; keep public signup closed while set, anyone can claim an unowned address). Required to reach `/config` with `RBAC_ENABLED=true`, and the **operator allowlist** for `/console/`, `/dagnats/`, `/debug/statsviz` and `/debug/pprof`: those routes stay closed when the list is empty, even if `RBAC_ENABLED=false` and the account is an admin. In **development** with `DEMO_ACCOUNTS_ENABLED=true`, `demo1@demo.app` is appended automatically so the demo can show the console/stats menus; a production demo does not add it. |
| `VIEWER_EMAILS` | unset | Comma-separated addresses promoted to the restricted `viewer` role at boot (same existing-rows-only contract). Viewers read, create and toggle todos; deletes and paid actions deny with 403 under enforcement and render disabled with a message. An address in both lists ends `admin`. See the RBAC demo in [Admin & Dashboard](admin-dashboard.md). |

### Build metadata

| Variable | Default | Purpose |
|---|---|---|
| `BUILD_LABEL` | `dev` | Git tag baked in via `-ldflags="-X main.Version=..."`; shown on the sidebar build badge |
| `BUILD_COMMIT` | *(empty)* | Short SHA baked in via `-ldflags="-X main.CommitHash=..."`; shown next to the label |

The Makefile sets these automatically. See
[Deploy](deploy.md#build-pipeline-and-version-badge-metadata) for the
`docker buildx` version.

## Runtime constants

Not every tunable belongs in `config.go`. Runtime constants that are
implementation details of a single package stay in that package to keep
cohesion — `config/config.go` documents every env var and the most commonly
tuned runtime constants.

| Constant | Location | Default | Purpose |
|----------|----------|---------|---------|
| `DefaultReplayBufferSize` | `config/config.go` | `64` | Per-client SSE replay ring-buffer length |
| `DefaultClientQueueSize` | `config/config.go` | `64` | Per-client SSE channel buffer |
| `DefaultSSEHeartbeatInterval` | `config/config.go` | `15s` | SSE heartbeat to detect disconnection |
| `BuildLabel` | `config/config.go` | `dev` | Git tag on the sidebar build badge |
| `BuildCommit` | `config/config.go` | *(empty)* | Short SHA on the sidebar build badge |
| `DefaultBaseURL` (GoAI) | `internal/llm/goai.go` | `https://api.openai.com/v1` | OpenAI-compatible base URL |
| `DefaultModel` (GoAI) | `internal/llm/goai.go` | `gpt-4o-mini` | Default LLM model |
| `DEFAULT_VOLUME` | `web/resources/static/cuelume.js` | `0.4` | Sound playback volume (cuelume's mixer runs hotter than libraries tuned for 30%) |

## Related

- [Deploy](deploy.md) — the CI build pipeline and its ldflags.
- [Async layers](async-layers.md) — what each opt-out actually disables.