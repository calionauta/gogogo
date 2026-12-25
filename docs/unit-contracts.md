# Unit contracts

> Generated from `internal/capabilities/registry.go` and the sources
> each unit owns — do not edit by hand.
> Regenerate: `go test ./internal/capabilities/ -run TestCapabilityContractsDocFresh -update`
> Classes and removal rules: [Scope taxonomy](scope-taxonomy.md).

One card per unit: what surface it serves, which routes it registers,
which generated queries it calls, how it is hidden at runtime, and what
removing it takes. Cards are the first thing to read after the registry
row of the unit you are about to touch.

## Registry at a glance

- **Units:** 54 — 17 core · 26 servant · 11 feature
- **Manual removal:** 37 (core units are never removed)
- **Source of truth:** `internal/capabilities/registry.go`; this doc is
  regenerated from it, so the counts above cannot drift.

## `appconfig` — core

env config (single source of truth for vars + defaults)

- **Owned:** `config`
- **Note:** Core: every env var is documented here.

## `auth` — core

cookie sessions + middleware (flat auth + shared login UI)

- **Owned:** `internal/auth`, `internal/authpages`, `features/authviews`
- **Routes:** `/api/auth/magic`, `/api/auth/magic/request`, `/api/auth/oauth/{provider}`, `/api/auth/oauth/{provider}/callback`, `/api/auth/password`, `/api/auth/password/reset`, `/api/auth/password/reset/request`, `/api/auth/sessions`, `/api/auth/sessions/revoke-all`, `/api/auth/sessions/{id}`, `/api/auth/signin/credential`, `/api/auth/signout`, `/api/auth/signup/credential`, `/api/auth/totp/begin`, `/api/auth/totp/disable`, `/api/auth/totp/login`, `/api/auth/totp/recovery`, `/api/auth/totp/verify`, `/api/auth/verify`, `/api/auth/verify/request`, `/login`, `/logout`, `/signup`
- **Store calls:** `dbgen.ClearTOTP`, `dbgen.ConsumeRecoveryCode`, `dbgen.CreateMagicToken`, `dbgen.CreateRecoveryCode`, `dbgen.CreateSession`, `dbgen.CreateUser`, `dbgen.DeleteExpiredMagicTokens`, `dbgen.DeleteExpiredSessions`, `dbgen.DeleteMagicToken`, `dbgen.DeleteMagicTokensForUser`, `dbgen.DeleteMagicTokensForUserPurpose`, `dbgen.DeleteRecoveryCodesForUser`, `dbgen.DeleteSession`, `dbgen.DeleteSessionByID`, `dbgen.DeleteUserSessions`, `dbgen.GetMagicToken`, `dbgen.GetOAuthAccount`, `dbgen.GetSession`, `dbgen.GetUser`, `dbgen.GetUserByEmail`, `dbgen.InsertSecurityEvent`, `dbgen.LatestMagicTokenForUser`, `dbgen.LatestMagicTokenForUserPurpose`, `dbgen.LinkOAuthAccount`, `dbgen.ListSessionsByUser`, `dbgen.SetEmailVerified`, `dbgen.SetTOTPSecret`, `dbgen.UpdateSessionLastSeen`, `dbgen.UpdateUserPassword`, `dbgen.VerifyTOTPFlag`
- **Note:** Core middleware; the login page is a removable UI (manual). internal/auth is the owned argon2id stack (gogogo_auth cookie); features/authviews holds the login page and shell controls; internal/authpages is the HTTP glue that mounts them, so a product that drops a demo still signs people in. No framework middleware remains; the owned stack is the whole story.

## `cloudcfg` — core

local cloud-connection settings (sync.json, 0600)

- **Owned:** `internal/cloudcfg`
- **Note:** Core: the desktop reads sync.json at boot when NATS_LEAFNODE_URL is unset; it is a credential, not app data. Never offered by --without.

## `database` — core

flat data layer: Turso Database connection + migrations + sqlc queries

- **Owned:** `internal/db`, `internal/dbload`, `internal/dbschema`
- **Note:** Core: handlers call the generated dbgen.* functions directly; migrations under internal/dbschema/migrations are the schema (driver-free so zero-CGO targets share it; internal/db owns only the tursogo open).

## `demo-seed` — core

fresh-install demo account (one idempotent Signup)

- **Owned:** `internal/demo`
- **Store calls:** `dbgen.DeleteMagicTokensForUser`, `dbgen.DeleteUserSessions`, `dbgen.GetUserByEmail`, `dbgen.SetEmailVerified`, `dbgen.SetUserRole`, `dbgen.UpdateUserPassword`
- **Note:** Core contract: a fresh clone has a way in. Boot (internal/server) and the native window both call it; Signup is idempotent.

## `hostgate` — core

host-capacity gate for heavy Go tests (skip on saturated boxes)

- **Owned:** `internal/hostgate`
- **Note:** Core test support: heavy suites (removal-proof repo copies + forked vets) skip with reason off-CI when the box is constrained, instead of wedging a shared host. CI never skips. Customize thresholds via HOSTGATE_* env, never remove.

## `instance` — core

stable instance identity for cross-instance durables and event origins

- **Owned:** `internal/instance`
- **Note:** Core: the CRUD consumer's durable and every published event carry it (APP_INSTANCE_ID, else the hostname).

## `license` — core

offline entitlement tokens (Ed25519 license/account activation)

- **Owned:** `internal/license`
- **Note:** Core: the distribution gate (LICENSE_MODE) verifies locally and never phones home; LICENSE_MODE=none leaves it out of the chain. Never offered by --without; LICENSE_MODE=none is the runtime switch.

## `observability` — core

core observability (slog + tracing)

- **Owned:** `internal/observability`
- **Note:** core infra, removal=core

## `productapi` — core

the product's consumer client: call a running product headless

- **Owned:** `internal/productapi`, `cmd/product-mcp`
- **Note:** Core, not servant: this is the half a generated product SHIPS. It talks HTTP to a running product and knows nothing about a checkout — no receipts, no capability registry — which is what lets a product offer its users an MCP without the evolution toolchain installed. cmd/check-product-boundary enforces both directions: the product owes nothing to internal/installer, and this client cannot import internal/server or internal/installer.

## `prompts` — core

prompt library: .prompt files (Dotprompt shape) and their loader

- **Owned:** `internal/prompts`
- **Why that class:** Every model-facing surface (genui, review, llm suggest, the installer's AGENTS.md) loads its instructions from these files. Removing the loader leaves the prompts with nowhere to live; the check-prompts gate keeps the tree honest.

## `queue` — core

SSE Hub (realtime fan-out) + goqite jobs + workers + retry

- **Owned:** `internal/queue`
- **Note:** Core, and the Hub is the load-bearing half: every streaming handler (todo, genui, chat, notes, whiteboard, review, room) names *queue.SSEHub in its constructor, so no tree that removed it compiles without it — even with NATS off. The job queue shares the package because workers stream through the same hub.

## `rbac` — core

RBAC with Casbin (embedded model + policy, enforced at the mux)

- **Owned:** `internal/rbac`
- **Store calls:** `dbgen.CountCasbinRules`, `dbgen.DeleteAllCasbinRules`, `dbgen.DeleteCasbinRule`, `dbgen.DeleteCasbinRuleByID`, `dbgen.InsertCasbinRule`, `dbgen.ListCasbinRules`
- **Note:** Wired middleware, not a dormant package: BootChi builds one enforcer and wraps the whole mux (pass-through when RBAC_ENABLED=false, enforced denies with 403 + warn log when true). Roles come from users.role (migration 0008, ADMIN_EMAILS promotes existing rows at boot). /config is admin-only in the handler too (rbac.RequireAdmin), so RBAC_ENABLED=false does not expose it; the console adds an ADMIN_EMAILS allowlist. The policy test pins every mux route for user-or-admin.

## `recipe` — core

recipe engine: declaration seam, receipt and drift check for installable extensions

- **Owned:** `internal/recipe`
- **Note:** Core: every route-owning unit mounts through recipe.Registry (plus an installed recipe's generated registration), so deleting it breaks the web build too. docs/research/extensibility-2026-11.md records why it stays.

## `secrets` — core

age-decrypted env loader

- **Owned:** `internal/secrets`
- **Note:** Core: config.Load reads through it. Customize, never remove.

## `server` — core

flat backend boot (Turso + auth + handlers + queues + workers)

- **Owned:** `internal/server`
- **Routes:** `/`, `/_ui/demo`, `/_ui/locale`, `/api/ext/invoke`, `/health`, `/sw.js`
- **Store calls:** `dbgen.CountUsers`, `dbgen.DeleteOpReceiptsBatchBefore`, `dbgen.DeleteSecurityEventsBatchBefore`, `dbgen.GetUserByEmail`, `dbgen.SetUserRole`
- **Note:** Core: cmd/web and cmd/desktop both boot through BootChi/StartChi. attach JetStream, then serve.

## `shell` — core

one app shell (sidebar + module header + work area), the theme catalog, and the DaisyUI asset block every page renders

- **Owned:** `internal/ui`, `internal/uiregistry`, `internal/icon`, `internal/themes`, `internal/demo`
- **Store calls:** `dbgen.DeleteMagicTokensForUser`, `dbgen.DeleteUserSessions`, `dbgen.GetUserByEmail`, `dbgen.SetEmailVerified`, `dbgen.SetUserRole`, `dbgen.UpdateUserPassword`
- **Note:** Core: every module page renders a body inside ui.Shell, and the shell renders the DaisyUI asset block on every page. Visual variants are DaisyUI themes (docs/ui-themes.md), not bundles.

## `analytics` — servant

analytics provider sink for the event bus (off by default)

- **Owned:** `internal/analytics`, `internal/server/analytics.go`, `internal/server/analytics_boot_test.go`
- **Runtime off:** `ANALYTICS_PROVIDER=none`
- **Depends on:** events
- **Why that class:** --without analytics drops internal/analytics, the beacon route (internal/server/analytics.go), its sink and page middleware wiring, and the /api/analytics policy row. It needs the events servant: without a bus there is no event to capture, which is why the dependency points that way. The ANALYTICS_* config keys stay inert.
- **Note:** Off by default and key-gated: a provider with no key falls back to none, so a typo never sends events somewhere unexpected.

## `app` — servant

AppContext (dependency bundle for the native window)

- **Owned:** `features/app`
- **Note:** Servant, not core: cmd/web never links it — handlers take their deps directly, so only cmd/gui (the gogpu/ui proof) reads Context. Deleting the package drops that second frontend, never the web app.

## `capabilities` — servant

capability registry + installer engine (CLI and MCP share it)

- **Owned:** `internal/capabilities`, `internal/installer`, `internal/shape`
- **Store calls:** `dbgen.ListRecipeStates`, `dbgen.SetRecipeState`
- **Note:** Meta-capability: deleting it breaks cmd/gogogo, not the web binary. internal/shape reads the shape record from the developer CLI, never cmd/web.

## `collab` — servant

Loro CRDT transport: DocStore, sync workers, presence

- **Owned:** `internal/collab`, `internal/server/presence_test.go`, `internal/server/collab_fixture_test.go`
- **Store calls:** `dbgen.DeleteSnapshot`, `dbgen.GetSnapshot`, `dbgen.UpsertSnapshot`
- **Why that class:** Bundled into the whiteboard unit: whiteboard embeds collab types (no-compile without it) and collab without whiteboard was dead until notes arrived as the second consumer (features/notes shares the transport on its own subject space). Split trigger met — see the notes entry: removing the whiteboard bundle removes collab, which notes needs.
- **Note:** Shared by whiteboard + notes on the flat stack (their chi slices wire the transport). Snapshot durability is runtime: COLLAB_SNAPSHOTS=memory keeps snapshots process-local (draw without Turso writes; docs start empty after a restart). Files is empty on purpose: the importers outside internal/collab are EDITED (line drops), never deleted — internal/server/chi.go is core.

## `components` — servant

shared UI helpers (Toast + OfflineBanner)

- **Owned:** `internal/components`, `features/todo/components`
- **Why that class:** Every page layout calls into it; deletion is manual.

## `credits` — servant

AI credits + BYOK ledger (ai-credits)

- **Owned:** `features/credits`
- **Routes:** `/api/ai/request`, `/api/byok/*`, `/api/credits`, `/api/credits/checkout`, `/api/credits/stripe-webhook`
- **Runtime off:** `CREDITS_ENABLED=false (already the default)`
- **Note:** If Stripe top-ups were the only stripe-go user, `go mod tidy` drops stripe-go too.
- **Warning:** Todo AI Suggest becomes unmetered (still works with GOAI_API_KEY, no ledger).

## `crudwire` — servant

todo CRUD wire protocol (subjects + payloads + publisher)

- **Owned:** `internal/natswire`
- **Note:** Servant: only the todo slice and its CRUD bridge use it. Dropped automatically with the todo recipe, or by --without crudwire when nothing surviving imports internal/natswire.

## `dagnats` — servant

durable workflows (DagNats over JetStream) + onboarding worker

- **Owned:** `internal/dagnats`, `features/onboarding`, `internal/nats/single_nats_test.go`, `cmd/web/dagnats.go`, `cmd/web/notify.go`, `internal/server/onboarding.go`, `internal/server/mount_graph_dagnats.go`, `cmd/web/dagnats_reminder_test.go`, `cmd/web/start_nats_test.go`, `cmd/web/notify_feed_integration_test.go`, `cmd/web/notify_integration_test.go`
- **Routes:** `/api/onboarding/start`
- **Runtime off:** `DAGNATS_ENABLED=false`
- **UI signal:** `todo.Signals.DagNatsEnabled`
- **Note:** Deletion removes the engine + onboarding worker. The workflow tab, button, and hints auto-hide via the dagnatsUIEnabled signal (registration truth, not config truth).
- **Warning:** Runtime alternative (no deletion): DAGNATS_ENABLED=false.

## `datastar` — servant

Datastar rendering helpers

- **Owned:** `internal/datastar`
- **Why that class:** Every .templ page renders through it; deletion is manual.

## `delivery` — servant

delivery transport seam: channels (email today) carried by a provider (smtp, or the embedded notify engine — an external one via NOTIFY_URL)

- **Owned:** `internal/delivery`, `internal/server/delivery.go`
- **Runtime off:** `DELIVERY_TRANSPORT=off`
- **Note:** Without it the inbox still works: the form drops the external channel checkbox, and a delivery that asked for one is recorded skipped/provider. The template ships in_app and email only; other channel values are data a provider may know, not a gogogo surface. in_app is never a sender, which keeps one owner for the inbox.

## `desktopboot` — servant

shared native-shell boot (migrations, auth+TOTP, demo, instance-id, webview URL)

- **Owned:** `internal/desktopboot`
- **Note:** Servant, not core: only cmd/desktop (Wails) and cmd/gui (gogpu/ui) and future native shells read it — cmd/web boots through internal/server. Deleting it drops the shared boot, not the web app.

## `events` — servant

in-process domain event bus + outbound sinks (webhook, analytics)

- **Owned:** `internal/events`, `internal/server/event_sinks.go`
- **Why that class:** Not offered by --without: the bus type is a core contract in internal/recipe/register.Deps, internal/server/route.go and interaction.go, and features/config handlers emit through it. Manual removal deletes the bus, internal/server/event_sinks.go, those wiring lines and EVENTS_* in config/events.go. Outbound sinks are opt-in at runtime (empty EVENTS_WEBHOOK_URL / ANALYTICS_PROVIDER=none), so events stay in-process and security_events remains the durable audit trail.
- **Note:** Best-effort delivery in this cut: a durable outbox is the next step, and this package is the seam that turns that into a sink, not a rewrite (docs/hooks-analytics.md).

## `genkit` — servant

typed AI flows (Genkit Go): orchestration + traces above internal/llm

- **Why that class:** Single consumer (review): removing the review unit plus `go mod tidy` drops github.com/firebase/genkit/go from the build. Generation reaches providers only through llm.Client, so no provider SDK rides along. Runtime-off needs no flag — without GOAI_API_KEY the flows 503 and the UI hides.

## `genui` — servant

generative UI: the Chat demo renders LLM answers as Templ directives over the SSE hub

- **Owned:** `features/genui`, `features/todo/handlers/genui_panel.go`, `features/todo/handlers/genui_panel_test.go`, `features/todo/handlers/genui_owner_test.go`, `features/todo/handlers/panel_action.go`, `features/todo/handlers/panel_action_test.go`, `features/config/components/safe_view_catalog_test.go`, `features/notifications/handlers/genui_panel.go`, `features/todo/panel.go`, `features/todo/panel_filter_test.go`, `features/todo/components/panel.templ`, `features/todo/components/panel_templ.go`, `features/todo/components/panel_delete_test.go`, `web/resources/static/pele.global.js`, `web/resources/static/diagram.js`, `web/resources/pele_version_test.go`
- **Store calls:** `dbgen.ListTodosByOwner`
- **Note:** Deletion removes the Chat demo (one bundle: chat imports genui components, so chat without genui does not compile — same honest shape as whiteboard+collab+notes). The Chat sidebar entry is stripped automatically.
- **Warning:** ci-local smoke: export SMOKE_FEATURES without genui (e.g. SMOKE_FEATURES=todo,room,login) or the harness fails on the removed route.

## `goakt` — servant

entity actors (GoAkt: room lease + collaborative presence)

- **Owned:** `internal/goakt`, `features/room`, `cmd/web/goakt.go`, `cmd/web/goakt_test.go`, `internal/server/mount_graph_presence.go`, `internal/server/presence_test.go`
- **Routes:** `/room`, `/room/acquire`, `/room/crash`, `/room/heartbeat`, `/room/join`, `/room/leave`, `/room/release`, `/room/roster`, `/room/stream`
- **Runtime off:** `GOAKT_ENABLED=false`
- **Note:** Deletion removes the engine + room demo; collaborative presence (whiteboard AND notes) falls back to the in-process PeerSet behind the same seam, so the cross-instance roster still works. The Room sidebar entry is stripped automatically; main.go boot lines go with the unit's mainStrips.
- **Warning:** Runtime alternative (no deletion): GOAKT_ENABLED=false.

## `graph` — servant

panorama graph (capabilities + recipes)

- **Owned:** `features/graph`, `internal/graph`, `internal/server/mount_graph.go`, `internal/server/mount_graph_dagnats.go`, `internal/server/mount_graph_presence.go`
- **Routes:** `/api/graph/dagnats`, `/api/graph/panorama`, `/api/graph/ping`, `/api/graph/presence`, `/graph`
- **Depends on:** sounds
- **Why that class:** --without graph drops the dirs, the mount call, both adapter files, the /graph menu entry, the controls.templ link and the graph RBAC rows. On gui/full shapes cmd/gui/views.go still imports the graph packages, so the trim refuses and names that importer; web, api, desktop and mobile shapes prune cmd/gui first.

## `i18n` — servant

localization seam (embedded catalogs, locale resolution, number/date formatting)

- **Owned:** `internal/i18n`, `internal/projectlocales`
- **Runtime off:** `I18N_ENABLED=false`
- **Why that class:** Phase one owns lookup and formatting; CLDR depth is a documented revisit trigger, not an upfront dependency.
- **Note:** Removable seam: delete internal/i18n and internal/projectlocales plus this entry and the I18n config; the shell keeps rendering the English fallback and `gogogo locales` goes with the record it reads. Runtime-off is the blessed path until a phase converts markup.
- **Warning:** With the servant off, markup stays on English strings and the account panel offers no language picker (there is no catalog to offer), so no page depends on the locale context to render.

## `license-activation` — servant

standalone /activate page for a license or account token

- **Owned:** `features/license`
- **Routes:** `/activate`
- **Store calls:** `dbgen.CreateUser`, `dbgen.GetUser`
- **Why that class:** Activation page; the gate is runtime-off with LICENSE_MODE=none. Removal is manual (drop the route and the page).

## `llm` — servant

GoAI LLM client behind an injectable interface

- **Owned:** `internal/llm`
- **Runtime off:** `Unset GOAI_API_KEY (suggest button hides)`
- **UI signal:** `todo.Signals.LLMEnabled`
- **Why that class:** Load-bearing in core structs: features/app AppContext holds LLM *llm.Client (plus llm.Cfg/llm.Queue globals), TodoHandler calls llm methods directly, and credits implements llm.Biller (cascade). The goai dependency is shared with credits and internal/queue, so deletion saves source only, never deps. Runtime-off is the blessed path.

## `nats` — servant

NATS JetStream: cross-instance broadcast + CRUD proxy + leaf nodes

- **Owned:** `internal/nats`
- **Runtime off:** `NATS_ENABLED=false (in-memory fallback)`
- **Why that class:** 15+ importers carry NATS types in signatures; deletion is a manual refactor, not line strips.

## `notify` — servant

delivery engine: workflows of email/push/chat/sms/delay/digest steps, subscribers and preferences, console

- **Owned:** `internal/notifyapi`, `cmd/web/notify.go`, `internal/server/notify.go`, `config/notify_env.go`, `internal/notifyapi/client.go`
- **Runtime off:** `NOTIFY_ENABLED=false`
- **Depends on:** dagnats
- **Why that class:** Not offered by --without: features/notifications handlers and internal/delivery/notify import internal/notifyapi, and the config Notify block feeds both the engine and the delivery transport. Removal is manual: delete those files, drop the mountNotify/notifyMount pair and startNotify/stopNotify calls and the Notify field. All notify state lives under $DATA_DIR/notify, so no migration is left behind.
- **Note:** It is an engine, not an inbox: in_app is written by the notifications feature, and outbound delivery stays behind the delivery seam, so turning notify off still leaves a working app. /notify/console/ is fenced like the engine console; /notify/v1/ authenticates with notify's own API keys.

## `offline-sync` — servant

durable page outbox + app-shell cache (idempotent replay, NATS CRUD proxy)

- **Owned:** `web/resources/static/offline-outbox.js`, `web/resources/static/sw.js`
- **Runtime off:** `OFFLINE_SYNC_ENABLED=false`
- **Why that class:** Spans a config struct field, the outbox, the worker, and templ registration; deletion is manual.

## `perf` — servant

opt-in operator diagnostics: statsviz dashboard + stdlib pprof

- **Owned:** `internal/perf`, `internal/server/perf.go`, `internal/server/perf_test.go`, `internal/ui/perf.go`
- **Routes:** `/debug/pprof`, `/debug/pprof/*`, `/debug/statsviz`, `/debug/statsviz/*`, `/debug/statsviz/ws`
- **Runtime off:** `PERF_ENABLED=false (default off in production)`
- **Note:** Fenced like /console: session + admin + an ADMIN_EMAILS match. statsviz is net/http only (no second HTTP stack); pprof is stdlib. The installer drops the dependency with the unit.
- **Warning:** One-way removal: it is a hand edit and re-adding is manual.

## `recipestate` — servant

runtime recipe enable/disable: the one reader of recipe_state

- **Owned:** `internal/recipestate`
- **Store calls:** `dbgen.ListRecipeStates`
- **Depends on:** recipe
- **Why that class:** Not offered by --without: features/config/handlers reads the state for the Units table and toggle, and the boot switch plus the recipe enable/disable MCP commands depend on it. Manual removal deletes the reader, internal/server/recipe_state.go, the toggle and SetRecipeState; the recipe_state migration stays as append-only residue. Without it every installed recipe mounts, the pre-switch behavior.
- **Note:** The boot switch and the admin Units table read the same predicate, so a disabled recipe cannot be shown as enabled. Evaluated once at boot on purpose: a disabled unit must not start its workers or tickers.

## `search` — servant

search layers (substring, fuzzy, BM25) behind one seam

- **Owned:** `internal/search`, `features/todo/handlers/search_source.go`, `features/todo/handlers/search_source_test.go`, `features/todo/handlers/search_test.go`, `features/todo/handlers/search_mode_test.go`, `features/todo/handlers/search_heal.go`, `features/todo/handlers/search_heal_test.go`, `internal/search/sqlindex_inventory.go`, `features/todo/handlers/register.go`
- **Store calls:** `dbgen.ListTodosForIndex`, `dbgen.ListVisibleTodos`, `dbgen.SearchTodosVisible`
- **Note:** No external engine on purpose: this driver ships no FTS5 and no Turso native FTS (tursogo v0.8.2/v0.8.3/v0.9.0-pre.1), and a second index store would put a row's truth in two places.
- **Warning:** A consumer that loses this keeps the SQL substring layer: it holds a search.Searcher and degrades (that is why it is swappable).

## `sounds` — servant

UI sound feedback (cuelume, vendored)

- **Owned:** `features/sounds`, `web/resources/static/cuelume`, `web/resources/static/cuelume.js`
- **Note:** Call sites are stripped automatically (this used to be manual).
- **Warning:** data-cuelume-* attributes stay in the markup but are inert without cuelume.js.
- **Warning:** The installer re-runs `go tool templ generate`; if that fails, run `make templ` manually before building.

## `account` — feature

authenticated /account security page

- **Owned:** `features/account`
- **Routes:** `/account`, `/account/cloud`, `/account/cloud/disconnect`, `/account/device-token`, `/account/password`, `/account/sessions/revoke`, `/account/sessions/revoke-all`, `/account/totp/begin`, `/account/totp/disable`, `/account/totp/recovery`, `/account/totp/verify`, `/account/verify`
- **Store calls:** `dbgen.ListSessionsByUser`
- **Depends on:** sounds
- **Note:** Core identity UX; remove manually with the menu link in features/authviews/controls.templ.

## `chat` — feature

conversation demo (persisted history + catalog answers on genui)

- **Owned:** `features/chat`
- **Routes:** `/api/chat/ask`, `/api/chat/clear`, `/api/chat/messages`, `/api/chat/stream`, `/chat`
- **Depends on:** genui
- **Why that class:** Bundled into the genui unit: chat imports genui components (no-compile without it) — one unit is the honest shape, same as whiteboard+collab+notes.

## `config-view` — feature

admin-only /config view + user role/session actions

- **Owned:** `features/config`
- **Routes:** `/config`, `/config/audit.csv`, `/config/recipes/toggle`, `/config/users/revoke`, `/config/users/role`
- **Store calls:** `dbgen.CountAdmins`, `dbgen.GetUserByEmail`, `dbgen.ListSecurityEventNames`, `dbgen.ListSecurityEventsByEvent`, `dbgen.ListSecurityEventsPage`, `dbgen.ListUsers`, `dbgen.SecurityEventCountsSince`, `dbgen.SetRecipeState`, `dbgen.SetUserRole`
- **Depends on:** sounds
- **Why that class:** Delete the dir and its routes with the account-menu Config entry.
- **Warning:** The Config rail and account-menu entries are removed by hand with the unit.

## `dashboard` — feature

signed-in summary page; the dashboard.card slot host

- **Owned:** `features/dashboard`
- **Routes:** `/admin/dashboard`, `/dashboard`
- **Depends on:** sounds
- **Why that class:** Host page for dashboard.card: one unit mounts itself through the recipe seam. Remove manually (delete the unit, its policy rows, its Modules entry).

## `kiosk` — feature

voice-first kiosk order demo (closed menu, on-device voice, one declared outcome)

- **Owned:** `features/kiosk`
- **Routes:** `/api/kiosk/confirm`, `/api/kiosk/preview`, `/kiosk`
- **Store calls:** `dbgen.CreateKioskOrder`, `dbgen.ListKioskOrders`
- **Depends on:** genui
- **Why that class:** Bundled like the other demos: the code lives in features/kiosk and the receipt in .recipes/kiosk.yml, so it mounts through the same seam and `recipe uninstall kiosk` removes it. Its chat panel renders through genui — remove it with genui.
- **Note:** The declared outcome (orders that needed no repair over orders confirmed) is the worked example of a declared measurement — docs/scope-taxonomy.md.

## `notes` — feature

shared plain-text notes (server-owned Loro Text + SSE)

- **Owned:** `features/notes`
- **Routes:** `/api/notes`, `/api/notes/fragment`, `/api/notes/{docID}`, `/api/notes/{docID}/caret`, `/api/notes/{docID}/delete`, `/api/notes/{docID}/leave`, `/api/notes/{docID}/op`, `/api/notes/{docID}/stream`, `/api/notes/{docID}/typing`, `/notes`, `/notes/new`, `/notes/{docID}`
- **Store calls:** `dbgen.DeleteNote`, `dbgen.GetNoteMeta`, `dbgen.ListNotes`, `dbgen.UpsertNote`
- **Depends on:** collab, sounds
- **Why that class:** Delete the dir, the routes it mounts through the seam, and the Notes entry in internal/ui/modules.go.
- **Warning:** The Notes sidebar entry is removed by hand with the unit.

## `notifications` — feature

inbox + durable reminders (DagNats sleep → notify message)

- **Owned:** `features/notifications`, `internal/server/inbox_badge.go`
- **Routes:** `/api/notifications/badge`, `/api/notifications/read-all`, `/api/notifications/remind`, `/api/notifications/stream`, `/api/notifications/{id}/read`, `/api/notifications/{id}/unread`, `/notifications`
- **Depends on:** sounds
- **Why that class:** Removal is manual: delete this unit, the sidebar entry in internal/ui/modules.go (Pinned), the rail count middleware and the session-stream feed in internal/server/inbox_badge.go plus their r.Use / SetSessionStreamExtras lines in internal/server/chi.go and internal/server/delivery.go, the operator middleware's engine argument in chi.go (the console link reads this handler's Wired), the badge refresh button in internal/ui/inbox.templ and its route in the handler, the reminder definition in internal/dagnats/reminder.go, the reminder-seed and notification-deliver workers plus the onboarding welcome call and the startDagNats argument in cmd/web/dagnats.go. Migrations 0015 and 0019 stay (append-only): 0019 already dropped the table once the engine took the inbox over, so there is nothing left to drop. The transport seam is the separate `delivery` servant.

## `review` — feature

review loop demo (writer → critic → classifier judge, streamed verdict)

- **Owned:** `features/review`
- **Routes:** `/api/review/run`, `/api/review/verdict`, `/review`
- **Depends on:** genkit
- **Note:** No UISignal claim by design: the run UI gates on the todo.Signals ReviewEnabled field at runtime (keyless hides it), but the only .templ reader ships inside features/review — claiming it would fail the removed-tree conformance, the same reason SimulatedLLM is unclaimed. Removal drops the sidebar entry, so no dead UI either way. DependsOn lists genkit only: llm is never removed (runtime-off is blessed), so declaring it would break a bundle restore (no unit provides the dep) for zero mechanical gain — the LLM requirement rides the Summary and docs instead.
- **Warning:** The Review sidebar entry is stripped automatically.
- **Warning:** ci-local smoke: export SMOKE_FEATURES without review (e.g. SMOKE_FEATURES=todo,room,login) or the harness fails on the removed route.

## `room` — feature

room presence demo (one grain per room, crash hook included)

- **Owned:** `features/room`
- **Routes:** `/room`, `/room/acquire`, `/room/crash`, `/room/heartbeat`, `/room/join`, `/room/leave`, `/room/release`, `/room/roster`, `/room/stream`
- **Depends on:** sounds
- **Why that class:** Delete the dir, the routes it mounts through the seam, and the Room entry in internal/ui/modules.go.
- **Warning:** The Room sidebar entry is removed by hand with the unit.

## `todo` — feature

Todo MVC demo (reference implementation)

- **Owned:** `features/todo`
- **Routes:** `/api/todos`, `/api/todos/completed/delete`, `/api/todos/events`, `/api/todos/fragment`, `/api/todos/retry-demo`, `/api/todos/search`, `/api/todos/stream`, `/api/todos/suggest`, `/api/todos/suggest-simulated`, `/api/todos/{id}/confirm-delete`, `/api/todos/{id}/delete`, `/api/todos/{id}/toggle`, `/todo`
- **Store calls:** `dbgen.ClaimOpReceipt`, `dbgen.CreateTodo`, `dbgen.DeleteCompletedByOwner`, `dbgen.DeleteTodo`, `dbgen.DeleteTodoByID`, `dbgen.GetTodo`, `dbgen.GetTodoByIdemKey`, `dbgen.GetTodoVisible`, `dbgen.GetUser`, `dbgen.ListCompletedIDsByOwner`, `dbgen.ListTodosByOwner`, `dbgen.ListTodosForIndex`, `dbgen.ListVisibleTodos`, `dbgen.SearchTodosVisible`, `dbgen.SetTodoCompletedByID`
- **Why that class:** Reference implementation — remove manually later per docs/scope-taxonomy.md.

## `whiteboard` — feature

collaborative canvas (Loro + Rough.js + presence)

- **Owned:** `features/whiteboard`, `internal/server/presence.go`
- **Routes:** `/api/whiteboard/{docID}/delete`, `/api/whiteboard/{docID}/presence`, `/api/whiteboard/{docID}/snapshot`, `/api/whiteboard/{docID}/stream`, `/api/whiteboard/{docID}/update`, `/api/whiteboards`, `/api/whiteboards/fragment`, `/whiteboard`, `/whiteboard/new`, `/whiteboard/{docID}`
- **Store calls:** `dbgen.BumpBoardVersion`, `dbgen.DeleteBoard`, `dbgen.GetBoardMeta`, `dbgen.ListBoards`, `dbgen.UpsertBoard`
- **Depends on:** collab, sounds
- **Why that class:** Delete the dir plus internal/server/presence.go and the Whiteboard entry in internal/ui/modules.go (notes falls back to the in-process PeerSet presence seam). presence.go goes only when notes is also absent: it is the shared seam, so removing it while notes survives breaks the build.
- **Warning:** The Whiteboard sidebar entry is removed by hand with the unit.
- **Warning:** ci-local smoke: export SMOKE_FEATURES without whiteboard (e.g. SMOKE_FEATURES=todo,room,login) or the harness fails on the removed route.

