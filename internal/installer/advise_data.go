// Installer engine: advise data (presets, rules, stack signals)
package installer

import "strings"

// leanStartWithout is the canonical lean preset's trim list: optional
// servants safe to drop on a web/API shape (TOG-14 evaluated license/cloudcfg,
// notify, events, recipestate and kept them; goakt/whiteboard ride the
// --recipes none drop). help, advise, llms.txt and getting-started print the
// same line from here.
var leanStartWithout = []string{
	unitDagnats, unitCredits, unitSounds, unitSearch,
	unitPerf, unitOfflineSync, unitAnalytics, unitGraph,
}

// leanStartFlags is the flag half of the lean preset, shared with the
// migrate-app route so neither copy drifts.
func leanStartFlags() string {
	return "--shape web --recipes none --without " + strings.Join(leanStartWithout, ",")
}

// leanStartCommand is the ONE advertised lean scaffold command: a dry-run
// preview; switch --dry-run to --yes to apply.
func leanStartCommand() string {
	return "gogogo --name my-app --owner myorg " + leanStartFlags() +
		" --no-tui --dry-run --format json --dir ./my-app"
}

var advisePresets = []advisePreset{
	{
		Name: "realtime-collab",
		Idea: "presence plus shared state over a persistent connection, converged with a CRDT",
		Match: []string{
			"realtime", "collaborat", "canvas", unitWhiteboard,
			"presence", "cursor", "multi-user", "multiplayer", "shared",
			"notes", "document",
			// "chat" and "live" are lay words AND cross-language loanwords
			// (EN/PT/ES/FR/DE): "live chat", "live score", "fazer uma live".
			"chat", "live",
			// PT-BR (accent-folded by needWords).
			"colaboracao", "quadro", "prancheta", "compartilhado",
			"compartilhada", "presenca", "anotacoes", "documento",
		},
		Keep: []string{unitWhiteboard},
		Note: "Single binary embeds NATS; multi-instance points at shared " +
			"JetStream (docs/async-layers.md). Todo record sync stays " +
			"regardless (SSE hub + stream re-list).",
	},
	{
		Name: "realtime-transport",
		Idea: "records via SSE stream re-list, ephemeral via SSE hub, " +
			"cross-instance via JetStream — pick by traffic type",
		Match: []string{
			"transport", "broadcast", "websocket", "websockets",
			"fanout", "fan-out", "pubsub", "pub-sub",
			"server-sent", "sse", "polling", "eventsource",
			// PT-BR.
			"transmissao", "difusao", "eventos", "atualizacao",
		},
		Keep: []string{"(runtime switches — nothing to remove)"},
		Note: "No single transport switch exists on purpose (records need " +
			"per-user scoping, ephemeral needs fan-out). Matrix: " +
			"docs/async-layers.md (Transport matrix). NATS_ENABLED=false " +
			"is the cross-instance off switch; the SSE record stream is always on.",
	},
	{
		Name: "background-jobs",
		Idea: "durable queue with retry and backoff; progress streamed to the originator",
		Match: []string{
			"background", "job", "queue", "async", "email",
			extExportAction, "retry", "worker", "cron", "scheduled",
			// "remind" is the lay word for scheduled notifications
			// ("reminder emails"); EN-only, other languages fall back
			// to the full map.
			"remind",
			// PT-BR.
			"fundo", "filas", "agendado", "agendada", "processamento", "reenvio",
		},
		Keep: []string{"queue (core — always in)"},
		Note: "Nothing to remove: goqite + SSE hub are core. Write jobs like " +
			"the todo handlers; >50ms of work never runs inline.",
	},
	{
		Name: "durable-workflows",
		Idea: "event-sourced steps with replay; every step idempotent",
		Match: []string{
			"workflow", "durable", "saga", "onboarding",
			unitDagnats, "steps", "orchestrat",
			// PT-BR.
			"fluxo", "fluxos", "duravel", "etapas", "orquestracao",
		},
		Keep: []string{unitDagnats},
		Note: "Console at /dagnats/. The onboarding demo is the reference " +
			"workflow; keep the engine, replace the demo with your own.",
	},
	{
		Name: "notifications",
		Idea: "a message that reaches a person later, with a record of whether it arrived",
		Match: []string{
			"notif", "reminder", "digest", "inbox", "delivery", "alert",
			// PT-BR.
			"notificacao", "notificacoes", "lembrete", "lembretes",
			"aviso", "avisos", "alerta", "alertas", "entrega",
		},
		Keep: []string{"notifications", "delivery", unitDagnats},
		Note: "The inbox is local (owner-scoped rows + SSE); the delay is a " +
			"DagNats sleep; DELIVERY_TRANSPORT=off keeps the inbox and only skips " +
			"external sends. Per-channel addresses and preferences belong to the " +
			"provider (docs/research/notify-2026-10.md).",
	},
	{
		Name: "offline-first",
		Idea: "offline-capable writes queued in an outbox, replayed with idempotency keys",
		Match: []string{
			"offline", "flaky", "airplane", "outbox", "sync",
			"reconnect", "pwa",
			// Lay connectivity words; "internet" and "wifi" are universal
			// loanwords (EN/PT/ES/FR/DE), "connectivity" covers EN.
			// ("signal" deliberately excluded: it would also match
			// Datastar-signal needs.)
			"internet", "wifi", "connectivity",
			// PT-BR.
			"sincronizacao", "sincronizar", "reconectar", "conexao",
		},
		Keep: []string{
			"offline-sync (runtime — enabled by default)",
		},
		Note: "No removal involved: OFFLINE_SYNC_ENABLED=false is the off " +
			"switch.",
	},
	{
		Name: "ai-features",
		Idea: "async LLM calls off the request path; usage metered per key",
		Match: []string{
			"ai", "llm", "suggest", "chatbot", "agent", "byok",
			unitCredits, "openai", "anthropic",
			"generative", "genui", "assistant", "copilot",
			// PT-BR. "ia" is two letters, so wordHit matches it exactly
			// only — never a prefix of "iaque" or anything else.
			"ia", "inteligencia", "assistente", "sugestao", "sugestoes", "creditos",
		},
		Keep: []string{unitCredits, unitGenUI},
		Note: "LLM itself is runtime (set GOAI_API_KEY); credits unit is " +
			"the BYOK accounting, genui unit is the Chat demo. Trim " +
			"both (or the no-ai preset) for a tree with no model surface: " +
			"catalog-constrained components over SSE, keyless demo via " +
			"SIMULATE_LLM. " +
			"Never commit a key — age file locally, " +
			"provider secrets in prod.",
	},
	{
		Name: "admin-inspect",
		Idea: "read-only env and data views behind auth",
		Match: []string{
			"admin", "config", "inspect", "dashboard", "observab", "painel",
			"administracao", "configuracao", "inspecao", "monitoramento",
		},
		Keep: []string{unitConfigView},
		Note: "Surfaces: /config (auth-gated env view), /api/session/stream " +
			"(session banner stream), /dagnats/ (workflow console).",
	},
	{
		Name: "marketing-site",
		Idea: "static public pages, no auth, no app state",
		Match: []string{
			"marketing", "homepage", "site", "hero", "landing", "lander",
			"waitlist", "squeeze",
			// "website" and "blog" are THE lay words for a public site and
			// universal loanwords (EN/PT/ES/FR/DE).
			"website", "blog",
			// PT-BR.
			"pagina", "paginas", "divulgacao",
		},
		Keep: []string{"(a landing page is yours to write — the template has none)"},
		Note: "A visitor-facing page with no accounts is another tool's job: GET / " +
			"redirects a guest to /login, so there is no page here to fill in. " +
			"The app behind a login is this template.",
	},
	{
		Name: "content-model",
		Idea: "a CMS-shaped area (articles, pages, editorial) with no CMS dependency",
		Match: []string{
			"cms", "content", "article", "editorial", "publish", "draft",
			// "blog" already routes marketing-site; here it means posts with a
			// model behind them, which is the CMS-shaped reading of the same word.
			"blog", "post", "posts",
			// PT-BR (accent-folded by needWords).
			"conteudo", "conteudos", "artigo", "artigos", "publicacao",
			"rascunho", "postagem", "postagens",
		},
		Keep:   []string{"(core: auth, queue, router)"},
		Remove: []string{unitWhiteboard, unitGoAkt, unitSounds, unitGenUI},
		Note: "No CMS unit, on purpose: a content model is a vertical slice you own, " +
			"not a dependency to install. `gogogo new feature articles` scaffolds " +
			"handler + page + wiring + RBAC rows + proof; features/todo is the " +
			"pattern to copy (DB, SSE stream, optimistic UI).",
	},
	{
		Name: "todo-app",
		Idea: "a signed-in CRUD app: accounts, owner-scoped rows, one SSE-streamed list — " +
			"the todo slice is the reference",
		Match: []string{
			"todo", "todos", "task", "tasks", verbList, "crud",
			"login", "logout", "signin", "signup", "auth", "account", "accounts",
			// PT-BR (accent-folded by needWords).
			"tarefa", "tarefas", "lista", "listas", "afazer", "afazeres",
			"entrar", "cadastro", "contas", "usuario", "usuarios", "senha",
			"sessao", "autenticacao",
		},
		Keep: []string{"(core: auth/sessions/RBAC, queue, router, features/todo — the reference slice)"},
		Remove: []string{
			unitWhiteboard, unitGoAkt, unitSounds, unitGenUI,
			unitCredits, unitReview, unitSearch, unitPerf,
		},
		Note: "Todo is the pattern to copy: DB rows, SSE stream re-list, optimistic UI. " +
			"Auth, sessions and RBAC are core — there are no accounts units to install.",
	},
	{
		Name: "lean",
		Idea: "smallest web foundation: core services only, every optional servant trimmed",
		Match: []string{
			"lean", "minimal", "minimalist", "tiny", "slim", "smallest", "lightweight",
			// PT-BR (accent-folded by needWords).
			"enxuto", "enxuta", "minimalista",
		},
		Keep:   []string{"(core: auth, rbac, queue, server, database, shell, recipe)"},
		Remove: leanStartWithout,
		Note: "Lean preset — one line (preview; switch --dry-run to --yes to apply): " +
			leanStartCommand() + ". Add units back as needed (gogogo advise).",
	},
	{
		Name: "quiet-api",
		Idea: "delete the demo surfaces; keep auth, queue, router",
		Match: []string{
			"api", "headless", "backend", "embed", "library",
			"servidor", "embutido", "biblioteca",
		},
		Keep:   []string{"(core only — auth middleware, queue, router)"},
		Remove: []string{unitWhiteboard, unitSounds, unitGenUI},
		Note:   "Todo stays as the reference implementation — delete features/todo/ manually when done reading it.",
	},
	{
		Name: "room-authority",
		Idea: "one addressable owner per room: roster, locks, and timers live in the entity, not in rows",
		Match: []string{
			"presenter", "room", "turn", "arbitrat", "supervis", "lobby",
			// PT-BR. ("salas" not "sala": a 4-letter keyword would prefix-match "salary".)
			"salas", "turnos", "arbitragem", "supervisao",
		},
		Keep: []string{unitGoAkt},
		Note: "One grain per room (turn-based: exactly one lock winner), " +
			"supervised with restart budget, roster rebuilt from heartbeats. " +
			"Demo page at /room/ with a crash hook.",
	},
	{
		Name:  "sound-feedback",
		Idea:  "tiny client-side cues with mute and reduced-motion respect",
		Match: []string{"sound", "audio", "feedback", "cue", "toggle", "som", "sons", "retorno"},
		Keep:  []string{unitSounds},
		Note:  "Zero-test client-side plugin; removal checklist is in the sounds row. Mute toggle + reduced motion included.",
	},
	{
		Name: "public-rooms",
		Idea: "public anonymous/guest rooms with optional account promotion, chromeless focus shell, " +
			"per-doc SSE fan-out, and explicit PublicWrite RBAC opt-ins",
		Match: []string{
			"anonymous", "guest", "workshop", "facilitation", "facilitat",
			"voting", "poll", "survey", "retrospective", "bussola",
			// PT-BR.
			"anonimo", "anonima", "convidado", "convidados", "oficina",
			"votacao", "enquete", "retrospectiva", "facilitacao",
		},
		Keep: []string{"(core: auth.GuestSession, ui.FocusShell, queue.SSEHub NotifyDoc, " +
			"rbac.RegisterPublicWrite, llm.Registry)"},
		Remove: []string{
			unitDagnats, unitGoAkt, unitWhiteboard, unitCredits,
			unitSounds, unitGenUI, unitReview, unitSearch, unitPerf,
		},
		Note: "Start from the lean preset: " + leanStartCommand() + ". " +
			"Use auth.EnsureGuest + OnGuestPromote, rbac.RegisterPublicWrite, ui.FocusShell, " +
			"queue.SSEHub.NotifyDoc, and llm.NewRegistryFromConfig.",
	},
}

// adviseRules are the global opinions, printed before everything else.
// They encode docs/exception-to-go.md and the runtime-vs-removal rule in one place
// so an LLM gets them without reading the whole site.
var adviseRules = []string{
	// The shape is the first decision and it is not a unit decision: a user
	// picking "only an API" is picking entrypoints, not deleting features.
	"Pick the shape first (`--shape full|web|api|desktop|gui|mobile`): it selects " +
		"which entrypoints the tree ships. It does not remove pages — a recipe or " +
		"`recipe uninstall` does that.",
	"Go for everything; Zig only for a profiled hot kernel, codec, or OS " +
		"integration (docs/exception-to-go.md). A speedup claim without a Go " +
		"baseline benchmark is not a reason.",
	"Prefer runtime switches over removal when unsure: NATS_ENABLED=false, " +
		"DAGNATS_ENABLED=false, OFFLINE_SYNC_ENABLED=false, unset " +
		"GOAI_API_KEY. Removal deletes; " +
		"switches flip back.",
	"Decide by SHAPE, not by the word the user chose: accounts and state " +
		"behind a session is a product (this template); a page that only " +
		"converts is not. 'A landing page AND the app behind it' fits — the " +
		"public page is theirs to write, and it is not a unit here.",
	"Never add a dependency before checking the registry below and " +
		"https://calionauta.github.io/gogogo/llms.txt — todo is the " +
		"reference implementation.",
	"Adoption, not authoring: read skills/gogogo-adopt before proposing a " +
		"scaffold — it holds the ask-first rule (name, owner, directory, " +
		"shape and locales are the operator's call), MCP vs CLI, and the port " +
		"path for a tree this build did not create.",
	"Go coding standards live in the gogogo-coding-standards skill " +
		"(https://github.com/calionauta/gogogo — install: " +
		"npx skills add calionauta/gogogo): Go idioms plus the concurrency, " +
		"testing and profiling deltas this template holds itself to. " +
		"Universal principles (KISS/DRY/YAGNI, sizes) are delegated to " +
		"stelow-workflow-coding-standards, which is vendored into the skill " +
		"tree (skills/stelow-workflow-coding-standards/) and pinned to an " +
		"upstream commit in its UPSTREAM_SHA — vendored rather than linked " +
		"because a skill's references/ only resolve as relative paths to a " +
		"locally present skill. Audit new deps with `go mod why` + " +
		"`govulncheck ./...` before adding.",
	"Fitting units to a use-case: docs/use-cases.md maps every " +
		"core/servant/feature to business-language cases, decision pairs " +
		"(jobs vs workflows, sql rows vs crdt docs), and what has no unit yet " +
		"(https://calionauta.github.io/gogogo/docs/use-cases/).",
	"UI work reads the gogogo-ui skill first (skills/gogogo-ui/SKILL.md in " +
		"the gogogo repo — install: npx skills add calionauta/gogogo): one " +
		"DaisyUI components, semantic colors, compiled app.min.css. The component " +
		"vocabulary is the vendored daisyui skill " +
		"(skills/daisyui/SKILL.md, byte-identical to " +
		"https://daisyui.com/SKILL.md and pinned in its UPSTREAM_SHA); the " +
		"guide is docs/ui-themes.md and the theme catalog is internal/themes. " +
		"Read both before any .templ/CSS edit.",
}

// notApplicableHint is the single honest answer for needs nothing in the
// registry matches: this tool only knows the gogogo (Go) template, so it
// shows the capability index instead of guessing. Folded into the template
// text path ("no preset matched — available: ..."); kept here so the sentence
// stays identical everywhere it renders.
var notApplicableHint = "this tool only knows the gogogo (Go) template — " +
	"nothing above matched, so the capability index (id + summary) is shown " +
	"instead of a guess; pass --full for the removal paths and owned dirs. " +
	"Take the Idea lines as portable patterns; nothing here installs outside " +
	"a scaffolded checkout."

// stdlibRules replace the template rules when a need rules the template
// out with its own constraint (stdlib-only, no dependencies, single
// binary). The capability table is not merely unhelpful there — every
// capability ships a dependency the need forbids — so this document is a
// few opinions plus a pointer to the Go standards, and nothing else.
//
// Deliberately NOT silent about the mismatch: a caller that asked for
// opinions must be told the template does not apply and why, or it will
// assume the empty answer means "nothing to say".
var stdlibRules = []string{
	"This need forbids dependencies (stdlib-only / no deps / single " +
		"binary), which rules the gogogo template out: every capability " +
		"would add or belongs to a dependency the need forbids. Nothing from " +
		"this toolchain installs here — read the Go standards instead. " +
		"(This tool only knows the Go template, so the pointer below is " +
		"Go either way.)",
	"Go coding standards: skills/gogogo-coding-standards/SKILL.md in the " +
		"gogogo repo (https://github.com/calionauta/gogogo). The parts that " +
		"apply without the template are references/go-concurrency-deltas.md " +
		"(goroutine ownership, lifecycle, context), the Core Go Rules and " +
		"Testing sections, and stelow-workflow-coding-standards for the " +
		"universal principles (KISS/DRY/YAGNI, 50/400 sizes; Go override " +
		"100/500). Install either with `npx skills add calionauta/gogogo` " +
		"— both skills ship in the repo, stelow vendored under " +
		"skills/stelow-workflow-coding-standards/.",
	"Still true without the template: `strconv` over `fmt` on hot paths, " +
		"`log/slog` over `log`, errors wrapped with `%w` at the call site, " +
		"`go test -race`, and no goroutine without an owner, an exit and a " +
		"wait.",
}

// notCheckoutRules replace the template rules when --dir points at something
// that is NOT a gogogo checkout. Distinct from stdlibRules because the cause is
// different: the need did not rule the template out, the PATH did — there is no
// builtin extension index to act on, so the advice is about what can still be reused
// rather than about dependencies.
var notCheckoutRules = []string{
	"The path given with --dir is not a gogogo checkout (no cmd/web/main.go " +
		"or internal/installer/run.go), so the capability table and the removal " +
		"tooling do not apply to it. Nothing was installed and nothing changed.",
	"To get the template: scaffold a project with this tool, or `npx skills " +
		"add calionauta/gogogo` to read the Go standards " +
		"(https://github.com/calionauta/gogogo — Go idioms plus the " +
		"concurrency, testing and profiling deltas the template holds itself " +
		"to). The parts that apply without the template are " +
		"references/go-concurrency-deltas.md and the Core Go Rules and Testing " +
		"sections; universal principles (KISS/DRY/YAGNI, sizes) are delegated " +
		"to stelow-workflow-coding-standards, which ships vendored in the " +
		"repo under skills/stelow-workflow-coding-standards/.",
	"To adopt ONE capability in an existing project, read its dirs/files (given " +
		"per capability in the registry) and copy the pattern — `add` only " +
		"merges into a scaffolded checkout.",
}

// Stack labels: deliberately none. This tool only knows the gogogo (Go)
// template plus its one documented native exception (Zig, below), so there
// is no ecosystem detector to label anything with. A need that matches
// nothing gets the capability index instead of a guessed stack (see
// templateAdvice, and pass --full for the whole map).
const (
	// scopeTemplate is the answer shape for a need evaluated against the
	// template: presets, rules, the capability table, and a first run.
	scopeTemplate = "template"
	// scopeExceptionToGo is the second answer shape: the need names Zig, the
	// repo's one documented exception to the Go rule (docs/exception-to-go.md).
	// Capabilities do not install under an exception, so the answer is the
	// Exception-to-go gate plus the skill pointer — never removal mechanics, never a
	// foreign label.
	scopeExceptionToGo = "exception-to-go"
	// scopeGoStdlib is the third answer shape: a need whose own constraint
	// forbids dependencies (reasonStdlibOnly). The template cannot apply, and
	// the answer is the Go standards pointer instead of a capability table full
	// of dependencies the need already ruled out.
	scopeGoStdlib = "go-standards"
	// scopeForeignTree is the fourth answer shape: --dir points at a tree that
	// is NOT a gogogo checkout. It used to share scopeGoStdlib under
	// reasonNotCheckout, which was wrong in the one way that matters to a
	// caller: the Go-standards answer says "the template does not apply, here
	// are the rules", while this one has a PATH FORWARD — the capability table
	// with the owned paths to copy, and the route to export + the porting doc.
	// Two different next steps belong in two different scopes.
	scopeForeignTree = "foreign-tree"

	reasonStdlibOnly  = "stdlib-only"
	reasonNotCheckout = "not-a-gogogo-checkout"

	// treeUnknown / treeNotCheckout / treeCheckout are the three values of the
	// `tree` field, so a reader can always tell whether a path was examined.
	treeUnknown     = ""
	treeNotCheckout = "not-a-gogogo-checkout"
	treeCheckout    = "gogogo-checkout"
)

// stdlibSignals are the constraints that make the template unusable for a
// need. A need matching one gets the go-standards pointer instead of the
// capability table — every capability ships a dependency the constraint
// forbids.
//
// Every entry must be checkable from the need's own wording — no inference
// about the reader's intent — because the answer changes shape based on it.
var stdlibSignals = []string{
	"stdlib", "standard library", "std only",
	"no dependencies", "no dependency", "no deps", "no external",
	"dependency-free", "dependency free", "zero deps", "zero dependencies",
	"single binary", "single executable", "single file",
	"no packages", "no third-party", "no third party", "pure go", "vanilla go",
	// PT-BR: the same constraints written in Portuguese. Without these a
	// PT-BR stdlib-only need would fall through to the template scope.
	"sem dependencias", "sem dependencia", "zero dependencias",
	"biblioteca padrao", "sem pacotes", "sem terceiros", "sem dependencia externa",
}

// wantsStdlibOnly reports whether need constrains itself to the standard
// library (so nothing in the capability table can be used).
//
// Multi-word signals are matched as substrings of the normalized need, not as
// tokens: "no dependencies" tokenizes to [no dependencies] and would never
// match either word alone, while "dependency-free" splits on the hyphen.
func wantsStdlibOnly(need string) bool {
	words := needWords(need)
	for _, s := range stdlibSignals {
		if strings.Contains(s, " ") || strings.Contains(s, "-") {
			if strings.Contains(needWordsJoined(need), s) {
				return true
			}
			continue
		}
		if wordHit(words, s) {
			return true
		}
	}
	return false
}

// needWordsJoined is need lowercased and whitespace-normalized, so a
// multi-word signal can be found as a substring without a tokenizer that
// would split it apart (needWords drops separators entirely).
func needWordsJoined(need string) string {
	return strings.Join(needWords(need), " ")
}

// exceptionToGoRules is the whole opinion for a Zig-shaped need: the gate,
// the pointer to the standards that hold it, and the normative doc. No
// capability table (nothing installs into a kernel), no presets (a kernel
// need matches template vocabulary only by accident).
var exceptionToGoRules = []string{
	"Go for everything; Zig only for a profiled hot kernel, codec, or OS " +
		"integration (docs/exception-to-go.md). A speedup claim without a Go " +
		"baseline benchmark is not a reason. Order: pprof, then SIMD " +
		"(`GOEXPERIMENT=simd` + `archsimd`), then Zig — with a benchmark " +
		"proving Go is the bottleneck at each step.",
	"Go coding standards: skills/gogogo-coding-standards/SKILL.md in the " +
		"gogogo repo (https://github.com/calionauta/gogogo) — the exception-to-go " +
		"section states the evidence bar; universal principles " +
		"(KISS/DRY/YAGNI) are delegated to stelow-workflow-coding-standards, " +
		"vendored under skills/stelow-workflow-coding-standards/.",
	"Still true without the template: one package, small C ABI, " +
		"caller-owned buffers, pure-Go fallback from day one, removable in " +
		"minutes. Byte-exact kernels are compared by checksum, not by vibes.",
	"SIMD verbs check first: grep portable `simd` for widen/shuffle/shift/" +
		"narrow — an absent verb is a documented skip, not an attempt. Price " +
		"both loaders when calls are frequent (the measured CGO-vs-purego " +
		"gap is an order of magnitude at small payloads).",
	"Measured cases: FNV-1a tie → Go; grayscale survivor (Zig 2.2x scalar " +
		"Go) still owes the arch-specific attempt, the purego story, a " +
		"fallback, and the human gate. Full tables: " +
		"docs/research/native-kernels-2026-10.md. Check the local toolchain " +
		"version before writing FFI calls — stale recall fails at seams.",
}

// zigSignals is the tool's entire non-Go vocabulary: one entry, the one
// documented exception. It is deliberately NOT a stack detector — anything
// else the tool does not name, and an unnamed need gets the full map rather
// than a guessed label. "zig" is 3 letters, so wordHit's prefix rule cannot
// engage for it in either direction, and "zigzag" (codec vocabulary)
// matches neither "zig" nor "ziglang" (pinned by test).
var zigSignals = []string{
	"zig", "ziglang",
}
