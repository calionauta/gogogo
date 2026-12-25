// Capability registry entries (data only), split from capabilities.go.
package capabilities

// All is the full capability map. Installer units cover a subset (see
// Offered); the rest are env-blessed, core, or manual-removal with the
// reason recorded.
const idGenui = "genui" // the unit id kiosk depends on

var baseUnits = []Capability{
	{
		ID:      "capabilities",
		Kind:    KindServant,
		Summary: "capability registry + installer engine (CLI and MCP share it)",
		Dirs:    []string{"internal/capabilities", "internal/installer", "internal/shape"},
		Note: "Meta-capability: deleting it breaks cmd/gogogo, not the web binary. " +
			"internal/shape reads the shape record from the developer CLI, never cmd/web.",
	},
	{
		ID:      "recipe",
		Kind:    KindCore,
		Summary: "recipe engine: declaration seam, receipt and drift check for installable extensions",
		Dirs:    []string{"internal/recipe"},
		Note: "Core: every route-owning unit mounts through recipe.Registry " +
			"(plus an installed recipe's generated registration), so deleting it " +
			"breaks the web build too. docs/research/extensibility-2026-11.md records why it stays.",
	},
	{
		ID:      "queue",
		Kind:    KindCore,
		Summary: "SSE Hub (realtime fan-out) + goqite jobs + workers + retry",
		Dirs:    []string{"internal/queue"},
		Note: "Core, and the Hub is the load-bearing half: every streaming " +
			"handler (todo, genui, chat, notes, whiteboard, review, room) " +
			"names *queue.SSEHub in its constructor, so no tree that removed it " +
			"compiles without it — even with NATS off. The job queue shares " +
			"the package because workers stream through the same hub.",
	},
	{
		ID:   "shell",
		Kind: KindCore,
		Summary: "one app shell (sidebar + module header + work area), the theme " +
			"catalog, and the DaisyUI asset block every page renders",
		Dirs: []string{
			"internal/ui", "internal/uiregistry", "internal/icon",
			"internal/themes", "internal/demo",
		},
		Note: "Core: every module page renders a body inside ui.Shell, and the " +
			"shell renders the DaisyUI asset block on every page. " +
			"Visual variants are DaisyUI themes (docs/ui-themes.md), not bundles.",
	},
	{
		ID:      "secrets",
		Kind:    KindCore,
		Summary: "age-decrypted env loader",
		Dirs:    []string{"internal/secrets"},
		Note:    "Core: config.Load reads through it. Customize, never remove.",
	},
	{
		ID:      "server",
		Kind:    KindCore,
		Summary: "flat backend boot (Turso + auth + handlers + queues + workers)",
		Dirs:    []string{"internal/server"},
		Note: "Core: cmd/web and cmd/desktop both boot through BootChi/StartChi. " +
			"attach JetStream, then serve.",
	},
	{
		ID:      "database",
		Kind:    KindCore,
		Summary: "flat data layer: Turso Database connection + migrations + sqlc queries",
		Dirs:    []string{"internal/db", "internal/dbload", "internal/dbschema"},
		Note: "Core: handlers call the generated dbgen.* functions directly; " +
			"migrations under internal/dbschema/migrations are the schema (driver-free " +
			"so zero-CGO targets share it; internal/db owns only the tursogo open).",
	},
	{
		ID:      "appconfig",
		Kind:    KindCore,
		Summary: "env config (single source of truth for vars + defaults)",
		Dirs:    []string{"config"},
		Note:    "Core: every env var is documented here.",
	},
	{
		ID:      "app",
		Kind:    KindServant,
		Summary: "AppContext (dependency bundle for the native window)",
		Dirs:    []string{"features/app"},
		Note: "Servant, not core: cmd/web never links it — handlers take " +
			"their deps directly, so only cmd/gui (the gogpu/ui proof) reads " +
			"Context. Deleting the package drops that second frontend, never " +
			"the web app.",
	},
	{
		ID:      "demo-seed",
		Kind:    KindCore,
		Summary: "fresh-install demo account (one idempotent Signup)",
		Dirs:    []string{"internal/demo"},
		Note: "Core contract: a fresh clone has a way in. Boot (internal/server) " +
			"and the native window both call it; Signup is idempotent.",
	},
	{
		ID:      "instance",
		Kind:    KindCore,
		Summary: "stable instance identity for cross-instance durables and event origins",
		Dirs:    []string{"internal/instance"},
		Note: "Core: the CRUD consumer's durable and every published event carry " +
			"it (APP_INSTANCE_ID, else the hostname).",
	},
	{
		ID:      "auth",
		Kind:    KindCore,
		Summary: "cookie sessions + middleware (flat auth + shared login UI)",
		Dirs:    []string{"internal/auth", "internal/authpages", "features/authviews"},
		Note: "Core middleware; the login page is a removable UI (manual). " +
			"internal/auth is the owned argon2id stack (gogogo_auth cookie); " +
			"features/authviews holds the login page and shell controls; " +
			"internal/authpages is the HTTP glue that mounts them, so a product " +
			"that drops a demo still signs people in. " +
			"No framework middleware remains; the owned stack is the whole story.",
	},
	{
		ID:      "productapi",
		Kind:    KindCore,
		Summary: "the product's consumer client: call a running product headless",
		Dirs:    []string{"internal/productapi", "cmd/product-mcp"},
		Note: "Core, not servant: this is the half a generated product SHIPS. " +
			"It talks HTTP to a running product and knows nothing about a " +
			"checkout — no receipts, no capability registry — which is what lets " +
			"a product offer its users an MCP without the evolution toolchain " +
			"installed. cmd/check-product-boundary enforces both directions: the " +
			"product owes nothing to internal/installer, and this client cannot " +
			"import internal/server or internal/installer.",
	},
	{
		ID:        "crudwire",
		Droppable: true,
		Kind:      KindServant,
		Summary:   "todo CRUD wire protocol (subjects + payloads + publisher)",
		Dirs:      []string{"internal/natswire"},
		Note: "Servant: only the todo slice and its CRUD bridge use it. " +
			"Dropped automatically with the todo recipe, or by --without crudwire " +
			"when nothing surviving imports internal/natswire.",
	},
	{
		ID:      "hostgate",
		Kind:    KindCore,
		Summary: "host-capacity gate for heavy Go tests (skip on saturated boxes)",
		Dirs:    []string{"internal/hostgate"},
		Note: "Core test support: heavy suites (removal-proof repo copies + " +
			"forked vets) skip with reason off-CI when the box is constrained, " +
			"instead of wedging a shared host. CI never skips. Customize " +
			"thresholds via HOSTGATE_* env, never remove.",
	},
	{
		ID:         "nats",
		Kind:       KindServant,
		Summary:    "NATS JetStream: cross-instance broadcast + CRUD proxy + leaf nodes",
		RuntimeOff: "NATS_ENABLED=false (in-memory fallback)",
		Dirs:       []string{"internal/nats"},
		Reason:     "15+ importers carry NATS types in signatures; deletion is a manual refactor, not line strips.",
	},
	{
		ID:         "dagnats",
		Droppable:  true,
		Kind:       KindServant,
		Summary:    "durable workflows (DagNats over JetStream) + onboarding worker",
		RuntimeOff: "DAGNATS_ENABLED=false",
		UISignal:   "DagNatsEnabled",
		Dirs:       []string{"internal/dagnats", "features/onboarding"},
		Files: []string{
			// Every file that imports internal/dagnats: removing the unit
			// must remove them too — otherwise the proof build fails with a
			// dangling import (`module .../internal/dagnats: not found`).
			// The todo slice keeps only its wire constants and renderers,
			// which import nothing from the engine, so it needs no entry.
			"internal/nats/single_nats_test.go",
			"cmd/web/dagnats.go",
			"cmd/web/notify.go",
			// The boot/mount helpers split out of the composition root; they
			// import features/onboarding, which leaves with Dirs above.
			"internal/server/onboarding.go",
			"internal/server/mount_graph_dagnats.go",
			// The reminder worker's payload/port tests reference symbols the
			// engine owns, so they go with it or the tree fails vet after removal.
			"cmd/web/dagnats_reminder_test.go",
			"cmd/web/start_nats_test.go",
			"cmd/web/notify_feed_integration_test.go",
			"cmd/web/notify_integration_test.go",
		},
		Warns: []string{
			"Runtime alternative (no deletion): DAGNATS_ENABLED=false.",
		},
		Note: "Deletion removes the engine + onboarding worker. " +
			"The workflow tab, button, and hints auto-hide via the " +
			"dagnatsUIEnabled signal (registration truth, not config " +
			"truth).",
	},
	{
		ID:   "notify",
		Kind: KindServant,
		Summary: "delivery engine: workflows of email/push/chat/sms/delay/digest steps, " +
			"subscribers and preferences, console",
		RuntimeOff: "NOTIFY_ENABLED=false",
		DependsOn:  []string{"dagnats"},
		// The client is the app's half of the engine: it knows the mount, the
		// tenant key file and the four calls, so it leaves with the engine.
		Dirs: []string{"internal/notifyapi"},
		Files: []string{
			// notify runs as a dagnats PROGRAM, so it leaves with the engine
			// above; these three files are the whole wiring, and the test that
			// boots the engine leaves with them.
			"cmd/web/notify.go",
			"internal/server/notify.go",
			"config/notify_env.go",
			"internal/notifyapi/client.go",
		},
		Reason: "Not offered by --without: features/notifications handlers and " +
			"internal/delivery/notify import internal/notifyapi, and the config " +
			"Notify block feeds both the engine and the delivery transport. Removal " +
			"is manual: delete those files, drop the mountNotify/notifyMount pair " +
			"and startNotify/stopNotify calls and the Notify field. All notify state " +
			"lives under $DATA_DIR/notify, so no migration is left behind.",
		Note: "It is an engine, not an inbox: in_app is written by the " +
			"notifications feature, and outbound delivery stays behind the " +
			"delivery seam, so turning notify off still leaves a working app. " +
			"/notify/console/ is fenced like the engine console; /notify/v1/ " +
			"authenticates with notify's own API keys.",
	},
	{
		ID:         "llm",
		Kind:       KindServant,
		Summary:    "GoAI LLM client behind an injectable interface",
		RuntimeOff: "Unset GOAI_API_KEY (suggest button hides)",
		UISignal:   "LLMEnabled",
		Dirs:       []string{"internal/llm"},
		Reason: "Load-bearing in core structs: features/app AppContext holds " +
			"LLM *llm.Client (plus llm.Cfg/llm.Queue globals), TodoHandler calls " +
			"llm methods directly, and credits implements llm.Biller (cascade). " +
			"The goai dependency is shared with credits and internal/queue, so " +
			"deletion saves source only, never deps. Runtime-off is the blessed path.",
	},
	{
		ID:        "genkit",
		Droppable: true,
		Kind:      KindServant,
		Summary:   "typed AI flows (Genkit Go): orchestration + traces above internal/llm",
		Reason: "Single consumer (review): removing the review unit plus " +
			"`go mod tidy` drops github.com/firebase/genkit/go from the " +
			"build. Generation reaches providers only through llm.Client, " +
			"so no provider SDK rides along. Runtime-off needs no flag — " +
			"without GOAI_API_KEY the flows 503 and the UI hides.",
	},
	{
		ID:        "collab",
		Droppable: true,
		Kind:      KindServant,
		Summary:   "Loro CRDT transport: DocStore, sync workers, presence",
		Dirs:      []string{"internal/collab"},
		// The presence wiring's test imports the seam type from this package,
		// so a tree without internal/collab cannot compile it. Deleted with
		// the transport; the goakt unit deletes it too (either removal alone
		// breaks the file, and removal deletes are idempotent).
		Files: []string{
			"internal/server/presence_test.go",
			// The shared test fixture builds this bundle; it goes with it, so the
			// tests that only need a Deps value keep compiling in a trimmed tree.
			"internal/server/collab_fixture_test.go",
		},
		Note: "Shared by whiteboard + notes on the flat stack (their chi " +
			"slices wire the transport). Snapshot durability is runtime: " +
			"COLLAB_SNAPSHOTS=memory keeps snapshots process-local (draw " +
			"without Turso writes; docs start empty after a restart). " +
			"Files is empty on purpose: the " +
			"importers outside internal/collab are EDITED (line drops), " +
			"never deleted — internal/server/chi.go is core.",
		Reason: "Bundled into the whiteboard unit: whiteboard embeds collab " +
			"types (no-compile without it) and collab without whiteboard " +
			"was dead until notes arrived as the second consumer " +
			"(features/notes shares the transport on its own subject " +
			"space). Split trigger met — see the notes entry: removing " +
			"the whiteboard bundle removes collab, which notes needs.",
	},
	{
		ID:      "datastar",
		Kind:    KindServant,
		Summary: "Datastar rendering helpers",
		Dirs:    []string{"internal/datastar"},
		Reason:  "Every .templ page renders through it; deletion is manual.",
	},
	{
		ID:        idGenui,
		Droppable: true,
		Kind:      KindServant,
		Summary:   "generative UI: the Chat demo renders LLM answers as Templ directives over the SSE hub",
		Dirs:      []string{"features/genui"},
		// Owned by no dir: the todo feature's half of the panel seam
		// (all of them would otherwise outlive the unit and trip the
		// deadcode or import gate).
		Files: []string{
			// The panel seam: four files that exist ONLY to let the app answer
			// with its own todos through this catalog. Nothing else in
			// features/todo references them, so without genui they are dead code
			// (the deadcode gate would report them, the repo forbids legacy, and
			// the provider they implement has no registry left to register
			// into). Their one caller (`NewTodoPanel` in bootAI) is removed by
			// this unit's strip rule, which is what makes deleting them compile.
			"features/todo/handlers/genui_panel.go",
			"features/todo/handlers/genui_panel_test.go",
			"features/todo/handlers/genui_owner_test.go",
			// Panel interactivity (real toggle/delete forms posting with
			// _target, answered in place): same reason as the seam above —
			// without genui no panel renders anywhere, so the actions that
			// only panels post are dead code with no registry to serve.
			"features/todo/handlers/panel_action.go",
			"features/todo/handlers/panel_action_test.go",
			// The config page's answer-components section is wired from the
			// catalog: its wiring test asserts a section the removed page
			// does not render.
			"features/config/components/safe_view_catalog_test.go",
			// The inbox's native panel implements the genui panel contract;
			// without genui no registry renders it, so it leaves with the unit.
			"features/notifications/handlers/genui_panel.go",
			"features/todo/panel.go",
			"features/todo/panel_filter_test.go",
			"features/todo/components/panel.templ",
			"features/todo/components/panel_templ.go",
			"features/todo/components/panel_delete_test.go",
			// Diagram rendering is this unit's asset: the Pele bundle plus
			// the mount helper serve only GenuiDiagram (Chat). A
			// removed tree drops them so the binary does not carry 690KB
			// of unused JS.
			"web/resources/static/pele.global.js",
			"web/resources/static/diagram.js",
			// The pin test asserts the bundle's banner and diagram.js's mount
			// helper: with both assets gone it can only fail.
			"web/resources/pele_version_test.go",
		},
		Warns: []string{
			"ci-local smoke: export SMOKE_FEATURES without genui " +
				"(e.g. SMOKE_FEATURES=todo,room,login) or the harness fails on the removed route.",
		},
		Note: "Deletion removes the Chat demo (one bundle: chat " +
			"imports genui components, so chat without genui does not " +
			"compile — same honest shape as whiteboard+collab+notes). " +
			"The Chat sidebar entry is stripped automatically.",
	},
	{
		ID:      "components",
		Kind:    KindServant,
		Summary: "shared UI helpers (Toast + OfflineBanner)",
		Dirs:    []string{"internal/components", "features/todo/components"},
		Reason:  "Every page layout calls into it; deletion is manual.",
	},
	{
		ID:         "credits",
		Droppable:  true,
		Kind:       KindServant,
		Summary:    "AI credits + BYOK ledger (ai-credits)",
		RuntimeOff: "CREDITS_ENABLED=false (already the default)",
		Dirs:       []string{"features/credits"},
		Register:   "features/credits/handlers",
		Actions:    []string{verbAIReq, verbCheck},
		ActionParams: map[string][]string{
			verbAIReq: {paramBody},
			verbCheck: {paramBody},
		},
		ActionRawBody: map[string]string{
			verbAIReq: paramBody,
			verbCheck: paramBody,
		},
		Warns: []string{
			"Todo AI Suggest becomes unmetered (still works with " +
				"GOAI_API_KEY, no ledger).",
		},
		Note: "If Stripe top-ups were the only stripe-go user, " +
			"`go mod tidy` drops stripe-go too.",
	},
	{
		ID:        depSounds,
		Droppable: true,
		Kind:      KindServant,
		Summary:   "UI sound feedback (cuelume, vendored)",
		Dirs:      []string{"features/sounds", "web/resources/static/cuelume"},
		Files:     []string{"web/resources/static/cuelume.js"},
		Warns: []string{
			"data-cuelume-* attributes stay in the markup but are inert " +
				"without cuelume.js.",
			"The installer re-runs `go tool templ generate`; if that " +
				"fails, run `make templ` manually before building.",
		},
		Note: "Call sites are stripped automatically (this used to be manual).",
	},
	{
		ID:        "search",
		Droppable: true,
		Kind:      KindServant,
		Summary:   "search layers (substring, fuzzy, BM25) behind one seam",
		Dirs:      []string{"internal/search"},
		// Every file that imports internal/search goes here, or removing
		// leaves a dangling import: the consumer half of the seam, its test,
		// the boot heal, and the composition-root wiring. The handler's search
		// SLICE (features/todo/handlers/search.go) deliberately does NOT — it
		// holds a stdlib-only interface, so it survives and the endpoint
		// keeps answering with the unfiltered list (the degrade path).
		Files: []string{
			"features/todo/handlers/search_source.go",
			"features/todo/handlers/search_source_test.go",
			"features/todo/handlers/search_test.go",
			"features/todo/handlers/search_mode_test.go",
			"features/todo/handlers/search_heal.go",
			"features/todo/handlers/search_heal_test.go",
			"internal/search/sqlindex_inventory.go",
			"features/todo/handlers/register.go",
		},
		Warns: []string{
			"A consumer that loses this keeps the SQL substring layer: it " +
				"holds a search.Searcher and degrades (that is why it is swappable).",
		},
		Note: "No external engine on purpose: this driver ships no FTS5 and no " +
			"Turso native FTS (tursogo v0.8.2/v0.8.3/v0.9.0-pre.1), and a " +
			"second index store would put a row's truth in two places.",
	},
	{
		ID:         "offline-sync",
		Droppable:  true,
		Kind:       KindServant,
		Summary:    "durable page outbox + app-shell cache (idempotent replay, NATS CRUD proxy)",
		RuntimeOff: "OFFLINE_SYNC_ENABLED=false",
		// The unit owns both halves: the outbox stores the intent before the
		// request leaves, and the worker caches navigations only. The banner
		// and the SW registration live in internal/components, owned by that
		// unit too.
		Files:  []string{"web/resources/static/offline-outbox.js", "web/resources/static/sw.js"},
		Reason: "Spans a config struct field, the outbox, the worker, and templ registration; deletion is manual.",
	},
}
