// The wiring contract between installed recipe code and the
// composition root.
//
// Why a separate package: the engine (internal/recipe) must stay importable
// without the app's config/auth/store types, and the recipe packages must not
// import internal/server (that would be a cycle, since server imports them
// through the generated registration). This package is the one place both sides
// can name.
//
// The contract is deliberately small. A field here is a promise that every
// recipe may rely on it, so it grows by a decision, not by convenience.
package register

import (
	"context"
	"database/sql"
	"net/http"

	natsio "github.com/nats-io/nats.go"

	"github.com/calionauta/gogogo/config"
	"github.com/calionauta/gogogo/internal/auth"
	dbgen "github.com/calionauta/gogogo/internal/db/sqlcgen"
	"github.com/calionauta/gogogo/internal/events"
	"github.com/calionauta/gogogo/internal/llm"
	"github.com/calionauta/gogogo/internal/natswire"
	"github.com/calionauta/gogogo/internal/queue"
	"github.com/calionauta/gogogo/internal/recipe"
)

// Deps is what an installed recipe may ask the composition root for. The
// composition root builds it from the same values it hands its own handlers, so
// a recipe is not a special case at boot.
type Deps struct {
	Cfg     *config.Config
	Auth    *auth.Auth
	Queries *dbgen.Queries
	Hub     *queue.SSEHub
	// Queue is the goqite work queue the todo slice's suggest/retry handlers
	// register on, and the chat queue the AI slice posts through. Nil in
	// callers that offer no queue — Register must tolerate nil.
	Queue *queue.Queue
	// RealLLM is the provider client the todo slice's suggest, the chat
	// model leg, the review model action and the credits ledger meter.
	// Nil when GOAI_API_KEY is unset — Register must tolerate nil.
	RealLLM *llm.Client
	// SimulatedLLM is the keyless fake the demo paths serve through.
	SimulatedLLM *llm.Client
	// OnShutdown appends a hook the composition root runs at stop (ledger
	// close, actor host stop). Nil in callers with no shutdown — Register
	// must tolerate nil, same nil-safe rule as Slots.
	OnShutdown func(func())
	// SQLDB is the store the composition root migrates. A recipe that owns
	// tables reads it here; the recipe's migration set is applied by the root
	// (recipe.Migrator), never by the recipe itself.
	SQLDB *sql.DB
	// Slots is where a recipe declares its content for a page slot. It is
	// nil in a caller that offers no slots, and Add is nil-safe on the
	// registry, so a recipe registers unconditionally.
	Slots *recipe.SlotRegistry
	// Collab is the shared CRDT transport a collaborative recipe needs, or nil
	// when the product shipped without one. It is `any` on purpose.
	//
	// Why not the concrete types: this package is the seam CORE shares with
	// recipe code, and `internal/collab` is a SERVANT. Naming it here made a core
	// package import a servant, so a tree that dropped every collaborative
	// feature still failed `go mod tidy` with "finding module for package
	// .../internal/collab" — and kept loro-go, a CGO binding, pinning a C
	// toolchain onto every target that asked for none of it.
	//
	// A recipe that wants the transport type-asserts (see
	// internal/collab.Handoff): the value it receives IS the collab bundle, so
	// nothing changes for it, while a tree without collab compiles with this nil
	// and the recipe is not mounted at all.
	Collab any
	// TodoRef is the todo slice's handle holder: Register fills the
	// funcs so the composition root can wire JetStream, onboarding and
	// the DagNats worker without importing the handlers package (the
	// self-mounting gate forbids that import). Nil in callers that do
	// not need the handle — Register must tolerate nil.
	TodoRef *TodoRef
	// InboxRef is the inbox slice's handle holder: Register fills the bus
	// and the deliver funcs so the root can wire the session stream feed
	// and the DagNats worker without importing the handlers package.
	InboxRef *InboxRef
	// Notify is the embedded notify engine's mount, as a plain http.Handler:
	// the delivery transport calls it in this process rather than looping back
	// through the router. Nil means "no engine here", which keeps an external
	// deployment's transport on the URL path and a trimmed build off notify.
	Notify http.Handler
	// ChatRef lets the dashboard read per-owner message counts without
	// importing the chat store. Nil keeps the chat card off.
	ChatRef *ChatRef
	// CreditsRef lets the dashboard read the ledger balance without
	// importing the credits service. Nil keeps the credits card off.
	CreditsRef *CreditsRef
	// APIRef lets a slice answer the dashboard's `source: api` readings for
	// the surface it owns (the embedded engine's feed, say). Nil keeps those
	// readings off the page, which is what a build without the slice shows.
	APIRef *APIRef
	// Panels collects each recipe's PanelProvider (the genui panel
	// contract) in boot order. The root asserts them to the panel
	// interface and installs the registry once — as `any` so this
	// contract never imports a feature package (the same reason
	// InboxRef.Bus is `any`). Nil = no panels installed.
	Panels *[]any
	// Enabled is the runtime recipe switch. The generated registration calls a
	// recipe only when this returns true, so a disabled recipe neither mounts
	// routes nor starts its workers. Nil means "everything enabled" — the
	// tests and a tree with no state table.
	Enabled func(id string) bool
	// Installed is every recipe id the generated registration knows (bundled
	// units and installed receipts), for the admin Units table. A recipe that
	// is installed but disabled is not mounted, so the registry alone cannot
	// list it; this is the build fact.
	Installed []string
	// MountStatic registers a feature's OWN asset subtree on the composition
	// root's router. It exists so the root does not import the feature's
	// package to mount two lines: a slice that embeds assets claims its path
	// here, exactly like it claims routes through reg. Nil in callers with no
	// router (tests) — Register must tolerate nil.
	MountStatic func(prefix string, h http.Handler)
	// Events is the in-process domain-event bus. Emit is nil-safe, so a
	// caller with no bus (tests, a trimmed tree) emits into nothing. A recipe
	// publishes a fact after its write commits; it never subscribes to core
	// internals (see docs/hooks-analytics.md).
	Events *events.Bus
}

// Entry is one recipe the generated registration knows: the id is the switch
// key, Fn is the package's Register. A plain []Func could not be filtered by
// id, which is why the runtime toggle needs this shape.
type Entry struct {
	ID string
	Fn Func
}

// Allowed reports whether the id is enabled in this boot. A nil switch is the
// permissive default (tests, a store with no state row).
func (d Deps) Allowed(id string) bool {
	return d.Enabled == nil || d.Enabled(id)
}

// OnboardingResumer is what the todo create path needs from the onboarding
// flow, by method shape only (no import in either direction, same shape
// handlers/service already use). Register carries it as a func arg type
// so the root can wire onboarding without naming todo handlers.
type OnboardingResumer interface {
	ResumeOnboarding(owner string)
}

// TodoRef is the todo handle the Register publishes for the root. Funcs
// close over the handler, so the root never names the concrete type.
type TodoRef struct {
	CreateTodoForOnboarding func(ctx context.Context, title, owner string) error
	SetPublisher            func(pub *natswire.CrudPublisher)
	RunCrudConsumer         func(ctx context.Context, js natsio.JetStreamContext, appName, instanceID string) error
	HealSearch              func(ctx context.Context) error
	SetOnboarding           func(r OnboardingResumer)
}

// InboxRef is the inbox handle the Register publishes for the root. Bus is
// the *notifications.Bus as any so this contract omits the feature import
// (a trim would otherwise strip this file); the root asserts it.
type InboxRef struct {
	Bus           any
	Deliver       func(ctx context.Context, d any) error
	SetRunStarter func(r any)
	Wired         func() bool
	// Unread answers the rail's count from the store the page lists, so a
	// badge cannot drift from the rows. Nil leaves the rail without a bubble.
	Unread func(ctx context.Context, owner string) (int, error)
}

// ChatRef is the chat handle the dashboard reads message counts through.
// Funcs close over the handler's store, so the root never names it.
type ChatRef struct {
	Count func(ctx context.Context, owner string) (total, human int, err error)
}

// CreditsRef is the credits handle the dashboard reads the balance through.
type CreditsRef struct {
	Balance func(ctx context.Context, owner string) (int64, error)
}

// APIRef is the handle a slice lends the dashboard for its own api surface.
// Read answers false when the number cannot be produced (the engine is off, the
// path is not this slice's), which omits the reading rather than rendering a
// zero nobody can defend.
type APIRef struct {
	Read func(ctx context.Context, recipeID, path string) (int, bool)
}

// Func is what a recipe package exports as `Register`. The generated
// registration file calls it once per installed and not-removed receipt.
//
// A recipe builds its handler here and hands its provider to the seam; it never
// mounts anything itself, so collisions stay the registry's to report.
type Func func(reg *recipe.Registry, d Deps)
