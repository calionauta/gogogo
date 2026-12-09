// The engine's inbox, as the notifications feature needs it.
//
// This adapter is the only place the two vocabularies meet: the feature speaks
// owner/message, the engine speaks subscriber/notification/message. It lives in
// the feature (not in internal/notifyapi) because the interface is the
// consumer's, and so a trimmed build can supply a fake without the engine.
package handlers

import (
	"context"
	"sync"
	"time"

	"github.com/calionauta/gogogo/features/notifications"
	"github.com/calionauta/gogogo/internal/notifyapi"
)

// inboxWorkflow is the workflow this app owns on the engine, and it carries one
// step: the in-app message. The external channels live in their own workflow
// (the transport's), so a delivery writes each copy exactly once.
const inboxWorkflow = "gogogo-inbox"

// channelInApp is the engine's name for the copy the inbox renders. The other
// messages of a notification belong to a provider, not to this page.
const channelInApp = "in_app"

// whenLayout is the inbox's timestamp format; friendlyTime falls back to the raw
// string for data that came from the old table.
const whenLayout = "02 Jan 15:04"

// notifyInbox is notifications.Inbox backed by the embedded engine.
type notifyInbox struct {
	client *notifyapi.Client

	// mu guards ensured. Only a successful create sets it: a key file written
	// after the features mounted must be retried, not cached into permanence.
	mu      sync.Mutex
	ensured bool
}

// newNotifyInbox adapts one client. The caller owns the client's lifetime.
func newNotifyInbox(client *notifyapi.Client) *notifyInbox {
	return &notifyInbox{client: client}
}

// Post puts one message in the owner's inbox: the subscriber is upserted (the
// engine needs the address for the channels it may run) and the workflow is
// triggered with the message as its payload.
func (n *notifyInbox) Post(ctx context.Context, p notifications.Post) error {
	if err := n.ensureWorkflow(ctx); err != nil {
		return err
	}
	if err := n.client.EnsureSubscriber(ctx, notifyapi.Subscriber{SubscriberID: p.Owner, Email: p.Email}); err != nil {
		return err
	}
	trigger := notifyapi.Trigger{
		Name:          inboxWorkflow,
		TransactionID: p.TransactionID, // the engine dedupes a retried run on it
		Payload:       map[string]any{"subject": p.Subject, "body": p.Body},
	}
	trigger.To.SubscriberID = p.Owner
	return n.client.TriggerEvent(ctx, trigger)
}

// ensureWorkflow creates the workflow once per adapter. The create runs outside
// the lock: two concurrent first posts may both create, and the loser's 409 is
// the outcome the create wanted.
func (n *notifyInbox) ensureWorkflow(ctx context.Context) error {
	n.mu.Lock()
	ensured := n.ensured
	n.mu.Unlock()
	if ensured {
		return nil
	}
	err := n.client.EnsureWorkflow(ctx, notifyapi.Workflow{
		Name:              inboxWorkflow,
		TriggerIdentifier: inboxWorkflow,
		Steps: []notifyapi.Step{{
			StepID: "in_app",
			Type:   "in_app",
			ControlValues: map[string]any{
				"subject": "{{payload.subject}}",
				"body":    "{{payload.body}}",
			},
		}},
	})
	if err != nil {
		return err
	}
	n.mu.Lock()
	n.ensured = true
	n.mu.Unlock()
	return nil
}

// List reads one page of the owner's inbox.
//
// shortcut: one feed call plus one per notification, because the feed carries
// the envelope and not the messages. The page limit bounds it; the upgrade is
// an engine route that returns messages inside the feed.
func (n *notifyInbox) List(ctx context.Context, owner string, limit int) ([]notifications.Item, error) {
	feed, err := n.client.Notifications(ctx, owner, limit)
	if err != nil {
		return nil, err
	}
	items := make([]notifications.Item, 0, len(feed.Items))
	for _, notif := range feed.Items {
		messages, mErr := n.client.Messages(ctx, notif.ID)
		if mErr != nil {
			return nil, mErr
		}
		if m, ok := inApp(messages); ok {
			items = append(items, notifications.Item{
				ID:      m.ID,
				Subject: m.Subject,
				Body:    m.Content,
				When:    whenOf(m.CreatedAt),
				Unread:  !m.Read,
			})
		}
	}
	return items, nil
}

// inApp picks the one message the inbox renders. A notification may carry the
// channel copies too; the page is about the in-app one.
func inApp(messages []notifyapi.Message) (notifyapi.Message, bool) {
	for _, m := range messages {
		if m.Channel == channelInApp {
			return m, true
		}
	}
	return notifyapi.Message{}, false
}

// Unread is the badge's number, counted by the engine so it cannot drift from
// the rows the page lists.
func (n *notifyInbox) Unread(ctx context.Context, owner string) (int, error) {
	return n.client.UnreadCount(ctx, owner)
}

// MarkRead moves one message's read flag in the direction asked. false is the
// engine's `unread`, which is why "mark unread" survives the migration.
func (n *notifyInbox) MarkRead(ctx context.Context, owner, itemID string, read bool) error {
	state := notifyapi.MessageUnread
	if read {
		state = notifyapi.MessageRead
	}
	return n.client.MarkMessage(ctx, itemID, owner, state)
}

// MarkAllRead moves every unread message of one owner.
//
// shortcut: one mark per message, because the engine's bulk route is not proven
// here and a wrong body would move nothing silently. The page lists at most
// listLimit items, so this is bounded by the same number.
func (n *notifyInbox) MarkAllRead(ctx context.Context, owner string) error {
	items, err := n.List(ctx, owner, listLimit)
	if err != nil {
		return err
	}
	for _, item := range items {
		if !item.Unread {
			continue
		}
		if mErr := n.MarkRead(ctx, owner, item.ID, true); mErr != nil {
			return mErr
		}
	}
	return nil
}

// whenOf renders the engine's timestamp the way the page shows it.
func whenOf(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format(whenLayout)
}
