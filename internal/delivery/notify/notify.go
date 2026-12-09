// Package notify is the delivery transport that hands a message to the notify
// engine. The engine itself lives in cmd/web (it is a dagnats program); this
// package only knows the two calls a send needs.
package notify

import (
	"context"
	"net/http"
	"sync"

	"github.com/calionauta/gogogo/internal/delivery"
	"github.com/calionauta/gogogo/internal/notifyapi"
)

// TriggerName is the workflow's triggerIdentifier in notify. It is a constant
// rather than a setting: a configurable name would fail at the first send
// instead of at review time.
const TriggerName = "gogogo-delivery"

// deliverySteps are the steps the app's workflow carries: the inbox, which no
// provider can own, and the one channel the router registered this sender for.
// notify decides per subscriber whether the channel runs (its preferences), so
// the definition always names both and the wiring never guesses.
//
// shortcut: in_app here duplicates the row the app writes locally until the
// inbox reads notify's feed; that slice deletes the local copy, and the step
// stays because by then it is the inbox.
var deliverySteps = []notifyapi.Step{step("in_app", "in_app"), step("email", "email")}

// step renders the app's message as the workflow's own variables, so the
// definitions differ only in the channel they name.
func step(id, typ string) notifyapi.Step {
	return notifyapi.Step{StepID: id, Type: typ, ControlValues: map[string]any{
		"subject": "{{payload.subject}}",
		"body":    "{{payload.body}}",
	}}
}

// Client is the notify transport.
type Client struct {
	api *notifyapi.Client
	// mu guards ensured. The flag is set only after a successful create: a
	// failure (a tenant key that is not written yet, say) must be retried by the
	// next send rather than cached into permanence.
	mu      sync.Mutex
	ensured bool
}

// New signs with an explicit key, for an external deployment.
func New(baseURL, apiKey string) *Client {
	return &Client{api: notifyapi.New(baseURL, apiKey)}
}

// NewEmbedded speaks to the engine's mount in this process, signed with the
// tenant key the engine provisions on boot.
func NewEmbedded(h http.Handler, keyPath string) *Client {
	return &Client{api: notifyapi.NewInProcess(h, notifyapi.MountPath, keyPath)}
}

// Name returns the provider name recorded on the delivery row.
func (c *Client) Name() string { return "notify" }

// Send makes sure the subscriber and the workflow exist, then triggers one run.
//
// A 2xx means the run was accepted, not that the message arrived: notify
// delivers asynchronously, which is why the app's row says `sent` for
// acceptance and leaves the engine's own run records as the deeper evidence.
func (c *Client) Send(ctx context.Context, m delivery.Message) (delivery.Receipt, error) {
	if err := c.ensureWorkflow(ctx); err != nil {
		return receipt(delivery.StatusError, err), err
	}
	if err := c.api.EnsureSubscriber(ctx, notifyapi.Subscriber{
		SubscriberID: m.RecipientID,
		Email:        m.To,
	}); err != nil {
		return receipt(delivery.StatusError, err), err
	}
	tr := notifyapi.Trigger{Name: TriggerName, TransactionID: m.TransactionID}
	tr.To.SubscriberID = m.RecipientID
	tr.To.Email = m.To
	tr.Payload = map[string]any{"subject": m.Subject, "body": m.Body}
	if err := c.api.TriggerEvent(ctx, tr); err != nil {
		return receipt(delivery.StatusError, err), err
	}
	return receipt(delivery.StatusSent, nil), nil
}

// ensureWorkflow creates the app's workflow once per client.
//
// The create runs outside the lock: two concurrent first sends may both create,
// and notify answers the loser with the duplicate outcome EnsureWorkflow already
// treats as success. Holding the mutex across the call would serialize every
// send behind one HTTP round trip for no gain.
func (c *Client) ensureWorkflow(ctx context.Context) error {
	c.mu.Lock()
	ensured := c.ensured
	c.mu.Unlock()
	if ensured {
		return nil
	}
	if err := c.api.EnsureWorkflow(ctx, notifyapi.Workflow{
		Name:              TriggerName,
		TriggerIdentifier: TriggerName,
		Steps:             deliverySteps,
	}); err != nil {
		return err
	}
	c.mu.Lock()
	c.ensured = true
	c.mu.Unlock()
	return nil
}

// receipt mirrors a provider answer in the row vocabulary, so the feature
// records it without translating.
func receipt(status string, err error) delivery.Receipt {
	return delivery.Receipt{Provider: "notify", Status: status, Err: err}
}
