// Notifications: the inbox page and its actions.
//
// The inbox lives in the notify engine (the same program that carries the
// external channels), so this file is only the HTTP surface: the page, the live
// stream, scheduling a reminder, and moving read flags. It reads and writes
// through notifications.Inbox, which the composition root points at the engine
// — the feature owns no storage of its own.
package handlers

import (
	"context"
	"net/http"

	"github.com/calionauta/gogogo/internal/notifyapi"

	"github.com/go-chi/chi/v5"
	sdk "github.com/starfederation/datastar-go/datastar"

	"github.com/calionauta/gogogo/config"
	dshelpers "github.com/calionauta/gogogo/internal/datastar"
	"github.com/calionauta/gogogo/internal/delivery"
	"github.com/calionauta/gogogo/internal/demo"

	"github.com/calionauta/gogogo/features/notifications"
	"github.com/calionauta/gogogo/features/notifications/components"
	"github.com/calionauta/gogogo/internal/auth"
)

// listLimit bounds the inbox page. Each listed notification costs one call to
// the engine (see notifyInbox.List), so the number is also a latency budget.
const listLimit = 20

// RunStarter is an alias for the shared contract so existing imports keep
// working; the canonical type lives in features/notifications.
type RunStarter = notifications.RunStarter

// Handler serves the notifications feature on chi.
type Handler struct {
	auth     *auth.Auth
	cfg      *config.Config
	bus      *notifications.Bus
	delivery *delivery.Router
	inbox    notifications.Inbox
	runs     RunStarter
}

// NewHandler builds the chi handler. Nil deps panic: wire errors surface at
// boot, not per request. The engine-backed inbox and the workflow client are
// injected later (SetInbox, SetRunStarter) because both are built where the
// engine is, in cmd/web.
func NewHandler(
	a *auth.Auth, cfg *config.Config,
	bus *notifications.Bus, router *delivery.Router,
) *Handler {
	if a == nil {
		panic("notifications chi: NewHandler with nil auth")
	}
	if cfg == nil {
		panic("notifications chi: NewHandler with nil config")
	}
	if bus == nil {
		panic("notifications chi: NewHandler with nil bus")
	}
	if router == nil {
		panic("notifications chi: NewHandler with nil delivery router")
	}
	return &Handler{auth: a, cfg: cfg, bus: bus, delivery: router}
}

// SetInbox points the feature at the store the inbox lives in. Without it the
// page renders nothing and Deliver refuses, which is what a trimmed build
// should show instead of an inbox that silently loses messages.
func (h *Handler) SetInbox(inbox notifications.Inbox) { h.inbox = inbox }

// SetRunStarter wires the workflow client. Without it the reminder form is not
// rendered and the endpoint refuses, which is what keeps a trimmed engine from
// leaving a button that always fails.
func (h *Handler) SetRunStarter(r RunStarter) { h.runs = r }

// Wired reports whether scheduling is possible: the engine was started in
// THIS binary and handed over a run client. It is the single truth the page,
// the endpoint and the shell's console link share.
func (h *Handler) Wired() bool { return h.runs != nil }

// Routes returns the chi router. Every path is absolute, so MountFeature
// flattens it onto the root without a prefix.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/notifications", h.handlePage)
	r.Get("/api/notifications/stream", h.handleStream)
	r.Post("/api/notifications/remind", h.handleRemind)
	r.Post("/api/notifications/read-all", h.handleReadAll)
	r.Post("/api/notifications/{id}/read", h.handleRead)
	r.Post("/api/notifications/{id}/unread", h.handleUnread)
	r.Get("/api/notifications/badge", h.handleBadge)
	return r
}

// handlePage renders the inbox for a signed-in user; guests bounce to login.
func (h *Handler) handlePage(w http.ResponseWriter, r *http.Request) {
	sess, err := h.auth.Session(r)
	if err != nil || sess == nil || sess.User == nil {
		http.Redirect(w, r, "/login?next=/notifications&auth=required", http.StatusSeeOther)
		return
	}
	data, err := h.pageData(r.Context(), sess.User.ID)
	if err != nil {
		h.logError(r, "notifications: load inbox", err)
		http.Error(w, "inbox unavailable", http.StatusInternalServerError)
		return
	}
	// The form's channel list belongs to the page render only: the stream and
	// the read actions patch #inbox, which does not contain the form.
	data.Channels = h.offeredChannels(sess.User.Email)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = components.Page(sess.User.Email, sess.Role, h.cfg.BuildLabel, h.cfg.BuildCommit, demo.On(r), data).
		Render(r.Context(), w)
}

// handleRead marks one message read and patches the inbox region. A message
// that belongs to someone else moves nothing: the engine scopes by subscriber,
// and that subscriber is the session owner, never a client-supplied id.
func (h *Handler) handleRead(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, "read", func(ctx context.Context, owner string) error {
		return h.inbox.MarkRead(ctx, owner, chi.URLParam(r, "id"), true)
	})
}

// handleUnread is the reverse of handleRead: it clears the read flag so a
// misread item returns to the unread pile. Same owner scoping, same patch.
func (h *Handler) handleUnread(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, "unread", func(ctx context.Context, owner string) error {
		return h.inbox.MarkRead(ctx, owner, chi.URLParam(r, "id"), false)
	})
}

// handleReadAll marks every unread message read for the session owner.
func (h *Handler) handleReadAll(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, "read-all", func(ctx context.Context, owner string) error {
		return h.inbox.MarkAllRead(ctx, owner)
	})
}

// handleBadge answers the shell's refresh affordance: one signal patch with
// the owner's count, no markup. Pages that already hold a feature stream use
// this instead of opening a second SSE connection for the rail badge.
func (h *Handler) handleBadge(w http.ResponseWriter, r *http.Request) {
	sess, err := h.auth.Session(r)
	if err != nil || sess == nil || sess.User == nil {
		http.Error(w, "auth required", http.StatusUnauthorized)
		return
	}
	if h.inbox == nil {
		http.Error(w, "inbox engine not running", http.StatusServiceUnavailable)
		return
	}
	n, cerr := h.inbox.Unread(r.Context(), sess.User.ID)
	if cerr != nil {
		h.logError(r, "notifications: count unread", cerr)
		http.Error(w, "count unavailable", http.StatusInternalServerError)
		return
	}
	sse := sdk.NewSSE(w, r)
	if perr := dshelpers.MergeSignals(sse, map[string]any{signalInboxUnread: n}); perr != nil {
		h.logError(r, "notifications: patch badge", perr)
	}
}

// mutate is the shared body of the read/unread actions: session check, the
// owner-scoped write, one patch of the inbox region for the clicker, and one
// bus event for every other tab of the same owner.
func (h *Handler) mutate(w http.ResponseWriter, r *http.Request, action string,
	write func(ctx context.Context, owner string) error,
) {
	sess, err := h.auth.Session(r)
	if err != nil || sess == nil || sess.User == nil {
		http.Error(w, "auth required", http.StatusUnauthorized)
		return
	}
	owner := sess.User.ID
	if h.inbox == nil {
		http.Error(w, "inbox engine not running", http.StatusServiceUnavailable)
		return
	}
	if werr := write(r.Context(), owner); werr != nil {
		h.logError(r, "notifications: mark "+action, werr)
		http.Error(w, "write failed", http.StatusInternalServerError)
		return
	}
	data, derr := h.pageData(r.Context(), owner)
	if derr != nil {
		h.logError(r, "notifications: reload inbox", derr)
		http.Error(w, "inbox unavailable", http.StatusInternalServerError)
		return
	}
	sse := sdk.NewSSE(w, r)
	//nolint:contextcheck // datastar-go sink boundary: RenderAndPatch renders through templ; the SDK takes no ctx.
	if perr := h.patchInboxData(sse, data); perr != nil {
		h.logError(r, "notifications: patch inbox", perr)
		return
	}
	// Wake the owner's other tabs. The clicker is excluded: its own response
	// already carried the same patch, and a second one would be a no-op frame.
	h.bus.Publish(notifications.Event{Owner: owner, Except: r.URL.Query().Get("clientID")})
}

// pageData reads the rows and the unread count for one owner. Both come from
// the engine, which counts and lists the same store, so the badge cannot drift
// from the rows the page shows.
func (h *Handler) pageData(ctx context.Context, owner string) (components.PageData, error) {
	if h.inbox == nil {
		// No engine in this build: the page says so instead of 500ing, which is
		// the same rule the rest of the app follows for an opt-out layer.
		return components.PageData{Wired: h.Wired(), EngineDown: true}, nil
	}
	items, err := h.inbox.List(ctx, owner, listLimit)
	if notifyapi.IsEngineDown(err) {
		return components.PageData{Wired: h.Wired(), EngineDown: true}, nil
	}
	if err != nil {
		return components.PageData{}, err
	}
	unread, err := h.inbox.Unread(ctx, owner)
	if err != nil {
		return components.PageData{}, err
	}
	rows := make([]components.Item, 0, len(items))
	for _, it := range items {
		rows = append(rows, components.Item{
			ID:      it.ID,
			Subject: it.Subject,
			Body:    it.Body,
			When:    it.When,
			Unread:  it.Unread,
		})
	}
	return components.PageData{Items: rows, Unread: unread, Wired: h.Wired()}, nil
}

// offeredChannels is the form's channel list: configured in the router AND
// addressable for this user. A channel with no transport or no address is not
// offered, so a control never ends as skipped because of the form.
func (h *Handler) offeredChannels(userEmail string) []components.ChannelOption {
	if userEmail == "" {
		return nil
	}
	if _, ok := h.delivery.For(delivery.ChannelEmail); !ok {
		return nil
	}
	return []components.ChannelOption{{
		Channel: string(delivery.ChannelEmail),
		Label:   "Also send by e-mail",
	}}
}

// patchInboxData renders the inbox region and patches the shell's unread
// signal. It is the one place the stream and the read actions share, so a live
// push and a click cannot drift, and the sidebar count moves with the rows it
// counts on every page (session.js carries the same value to other tabs).
func (h *Handler) patchInboxData(sse *sdk.ServerSentEventGenerator, data components.PageData) error {
	if err := dshelpers.RenderAndPatch(sse, components.Inbox(data), sdk.WithSelector("#inbox")); err != nil {
		return err
	}
	return dshelpers.MergeSignals(sse, map[string]any{signalInboxUnread: data.Unread})
}
