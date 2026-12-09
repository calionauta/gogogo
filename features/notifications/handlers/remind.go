// Notifications: scheduling a reminder.
//
// The handler schedules and reports; it never waits. The delay belongs to the
// engine (a DagNats `sleep` step), so a restart between "schedule" and "deliver"
// loses nothing — which a goroutine and a timer here would.
package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	sdk "github.com/starfederation/datastar-go/datastar"

	"github.com/calionauta/gogogo/internal/dbschema"
	"github.com/calionauta/gogogo/internal/delivery"
	"github.com/calionauta/gogogo/internal/observability"

	"github.com/calionauta/gogogo/features/notifications"
	ic "github.com/calionauta/gogogo/internal/components"
	dshelpers "github.com/calionauta/gogogo/internal/datastar"
)

const (
	// maxReminderBody bounds the text that goes into a delivery row. The form
	// is the only writer, so this is a guard against a hand-made request.
	maxReminderBody = 280

	// workflowReminder is the DagNats workflow this feature starts. It is a
	// constant because the definition lives in internal/dagnats and the two
	// spellings must match or every schedule 404s at the engine.
	workflowReminder = "reminder"
)

// reminderInput is the run input. `due_at` is RFC3339 and feeds the workflow's
// `until_input_path` sleep; `transaction_id` feeds `idempotency_key`, so a
// double-submit starts one run.
type reminderInput struct {
	User string `json:"user"`
	//nolint:tagliatelle // DagNats workflow input uses snake_case (idempotency_key path).
	TransactionID string `json:"transaction_id"`
	Body          string `json:"body"`
	//nolint:tagliatelle // DagNats `until_input_path` reads this exact key.
	DueAt string `json:"due_at"`
	// Channels and Recipients ride the run input so the worker can hand the
	// message to the transports without a second user lookup. Recipients maps
	// channel -> address (email address, phone, chat id).
	Channels   []string          `json:"channels,omitempty"`
	Recipients map[string]string `json:"recipients,omitempty"`
}

// handleRemind schedules one reminder and patches the inbox with a notice.
//
// The form sends `text`, `delay` (1m, 1h, 24h) and zero or more `channels`.
// An unknown delay is a 400, never a silent default: a reminder that fires at a
// time the user did not pick is worse than an error.
func (h *Handler) handleRemind(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	sess, err := h.auth.Session(r)
	if err != nil || sess == nil || sess.User == nil {
		http.Error(w, "auth required", http.StatusUnauthorized)
		return
	}
	if !h.Wired() {
		http.Error(w, "durable workflows are not wired in this build", http.StatusServiceUnavailable)
		return
	}
	body := strings.TrimSpace(r.FormValue("text"))
	if body == "" {
		http.Error(w, "empty reminder", http.StatusBadRequest)
		return
	}
	if len(body) > maxReminderBody {
		body = body[:maxReminderBody]
	}
	dueAt, ok := reminderDueAt(r.FormValue("delay"), time.Now())
	if !ok {
		http.Error(w, "unknown delay", http.StatusBadRequest)
		return
	}
	// Only channels the router has a transport for are honoured, and the
	// address comes from the session, never from the form. An unconfigured
	// checkbox cannot smuggle a channel into the run.
	channels, recipients := h.selectedChannels(r.Form["channels"], sess.User.Email)
	if _, serr := h.runs.StartRun(r.Context(), workflowReminder, reminderInput{
		User:          sess.User.ID,
		TransactionID: "reminder:" + dbschema.NewID(),
		Body:          body,
		DueAt:         dueAt,
		Channels:      channels,
		Recipients:    recipients,
	}); serr != nil {
		observability.Error(r.Context(), "notifications: start reminder run",
			append(observability.WithComponent("notifications", "feature"), "error", serr)...)
		http.Error(w, "could not schedule", http.StatusBadGateway)
		return
	}
	data, derr := h.pageData(r.Context(), sess.User.ID)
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
	// The confirmation is transient, so it is a toast: the shell renders the
	// stack once, this appends one, and the toast removes itself. An inline
	// Notice region would stay on the page and push the list down for a fact
	// the user already knows.
	//nolint:contextcheck // datastar-go sink boundary: RenderAndPatch renders through templ; the SDK takes no ctx.
	if terr := scheduleToast(sse); terr != nil {
		h.logError(r, "notifications: patch toast", terr)
	}
}

// scheduleToast appends the "scheduled" confirmation to the shell's toast
// stack. The component owns its own dismiss timer, so no server state tracks it.
func scheduleToast(sse *sdk.ServerSentEventGenerator) error {
	return dshelpers.RenderAndPatch(sse,
		ic.Toast("Reminder scheduled.", "success", ic.NewToastID()),
		sdk.WithSelectorID("toast-container"), sdk.WithModeAppend())
}

// reminderDueAt turns the form's delay into an RFC3339 instant. It is a pure
// function so the boundary cases are testable without a clock.
func reminderDueAt(delay string, now time.Time) (string, bool) {
	var d time.Duration
	switch delay {
	case "1m":
		d = time.Minute
	case "1h":
		d = time.Hour
	case "24h":
		d = 24 * time.Hour
	default:
		return "", false
	}
	return now.Add(d).UTC().Format(time.RFC3339), true
}

// Delivery is an alias for the shared contract so existing imports
// (cmd/web, tests) keep working while the canonical type lives in
// features/notifications.
type Delivery = notifications.Delivery

// statusPending is the external-channel state between "row written" and "the
// provider answered". A crash in that window leaves a visible pending row
// instead of a lost message.
// selectedChannels maps the form's checked values to the channels the router
// can actually serve, with the address taken from the session. An unconfigured
// or unaddressable channel is dropped here, not logged later as a skip.
func (h *Handler) selectedChannels(raw []string, email string) ([]string, map[string]string) {
	var channels []string
	recipients := map[string]string{}
	for _, v := range raw {
		ch := delivery.Channel(v)
		if !delivery.External(ch) {
			continue
		}
		addr := h.addressFor(ch, email)
		if addr == "" {
			continue
		}
		if _, ok := h.delivery.For(ch); !ok {
			continue
		}
		channels = append(channels, string(ch))
		recipients[string(ch)] = addr
	}
	return channels, recipients
}

// addressFor is the address book. Email comes from the session's user; a new
// channel needs a place to read its address (a column or a table), which is the
// one piece the transport seam cannot invent.
func (h *Handler) addressFor(ch delivery.Channel, email string) string {
	if ch == delivery.ChannelEmail {
		return email
	}
	return ""
}

// Deliver is the worker body: it puts the message in the owner's inbox, wakes
// the owner's open streams, and hands the message to every requested external
// channel.
//
// The engine dedupes on (subscriber, transaction), so a retried run posts
// nothing twice — the app keeps no row to remember that any more.
func (h *Handler) Deliver(ctx context.Context, d Delivery) error {
	if h.inbox == nil {
		// A build without the engine has nowhere to put the message. Failing is
		// the honest answer: the worker retries, and nothing is silently lost.
		return errors.New("notifications: no inbox is wired")
	}
	if err := h.inbox.Post(ctx, notifications.Post{
		Owner:         d.Owner,
		Email:         d.Recipients[delivery.ChannelEmail],
		TransactionID: d.TransactionID,
		Subject:       d.Subject,
		Body:          d.Body,
	}); err != nil {
		return err
	}
	h.bus.Publish(notifications.Event{Owner: d.Owner})
	for _, ch := range d.Channels {
		if !delivery.External(ch) {
			continue
		}
		h.deliverChannel(ctx, d, ch)
	}
	return nil
}

// deliverChannel is best-effort by design: the inbox copy is the contract, and
// the engine records the channel's own run — status and error included — so the
// app keeps no second ledger of a send.
func (h *Handler) deliverChannel(ctx context.Context, d Delivery, ch delivery.Channel) {
	sender, ok := h.delivery.For(ch)
	if !ok {
		h.logDelivery(ctx, "no transport for the channel", ch, nil)
		return
	}
	addr := d.Recipients[ch]
	if addr == "" {
		h.logDelivery(ctx, "no address for the channel", ch, nil)
		return
	}
	// A provider that dedupes on transaction+recipient would otherwise treat the
	// second channel of the same delivery as a retry and drop it.
	receipt, serr := sender.Send(ctx, delivery.Message{
		RecipientID:   d.Owner,
		To:            addr,
		Subject:       d.Subject,
		Body:          d.Body,
		TransactionID: d.TransactionID + ":" + string(ch),
	})
	if serr != nil {
		h.logDelivery(ctx, "send failed", ch, serr)
		return
	}
	if receipt.Status == delivery.StatusError || receipt.Err != nil {
		h.logDelivery(ctx, "provider reported an error", ch, receipt.Err)
	}
}

// logDelivery is the app's own trace of an external send. It is not a store:
// the engine's console is where an operator reads the run.
func (h *Handler) logDelivery(ctx context.Context, msg string, ch delivery.Channel, err error) {
	fields := append(observability.WithComponent("notifications", "feature"), "channel", string(ch))
	if err != nil {
		fields = append(fields, "error", err)
		observability.Error(ctx, "notifications: "+msg, fields...)
		return
	}
	observability.Warn(ctx, "notifications: "+msg, fields...)
}
