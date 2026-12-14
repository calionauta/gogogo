package main

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/calionauta/gogogo/internal/delivery"
	"github.com/calionauta/gogogo/internal/delivery/notify"
	"github.com/calionauta/gogogo/internal/notifyapi"
)

// The inbox will read the engine's feed instead of a table of its own, so the
// four calls it needs are pinned here against the real engine: list, messages,
// count, and the read flag. A shape that drifts in the engine fails here rather
// than in a page nobody re-read.
func TestNotifyFeedCallsMatchTheEngine(t *testing.T) {
	if testing.Short() {
		t.Skip("boots the notify engine")
	}
	cfg, _, mount := notifyHarness(t)
	keyPath := filepath.Join(filepath.Dir(cfg.Notify.DBPath), "api.key")
	ctx := context.Background()

	// One delivery produces the feed this test reads.
	sender := notify.NewEmbedded(mount, keyPath)
	if _, err := sender.Send(ctx, delivery.Message{
		RecipientID:   "ada",
		To:            "ada@example.com",
		Subject:       "Prazo hoje",
		Body:          "O item vence hoje.",
		TransactionID: "feed:1",
	}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	client := notifyapi.NewInProcess(mount, notifyapi.MountPath, keyPath)
	feed := waitForFeed(t, client, "ada")
	first := feed.Items[0]
	if first.ID == "" || first.SubscriberID != "ada" {
		t.Fatalf("notification = %+v, want an id owned by ada", first)
	}

	messages := waitForMessages(t, client, first.ID)
	msg := messages[0]

	// The in-app badge count defaults to the in-app channel, so the email-only
	// send above does not move it — that default is what keeps a badge from
	// counting delivery records for every channel.
	count, err := client.UnreadCount(ctx, "ada")
	if err != nil {
		t.Fatalf("UnreadCount: %v", err)
	}
	if count != 0 {
		t.Fatalf("UnreadCount = %d, want 0 for an email-only send", count)
	}

	// The badge reading is the engine's own cheap count: in-app rows still
	// unread, one call, no page walk.
	if uerr := client.EnsureWorkflow(ctx, notifyapi.Workflow{
		Name: "gogogo-inbox", TriggerIdentifier: "gogogo-inbox",
		Steps: []notifyapi.Step{{
			StepID: "in_app", Type: "in_app",
			ControlValues: map[string]any{"subject": "{{payload.subject}}", "body": "{{payload.body}}"},
		}},
	}); uerr != nil {
		t.Fatalf("EnsureWorkflow: %v", uerr)
	}
	trigger := notifyapi.Trigger{
		Name: "gogogo-inbox", TransactionID: "feed:badge",
		Payload: map[string]any{"subject": "Badge", "body": "Count me"},
	}
	trigger.To.SubscriberID = "ada"
	if terr := client.TriggerEvent(ctx, trigger); terr != nil {
		t.Fatalf("TriggerEvent: %v", terr)
	}
	waitForUnread(t, client, "ada", 1) // the one in-app message just triggered

	if msg.Read {
		t.Fatal("the message starts read; the flag below would prove nothing")
	}
	if err := client.MarkMessage(ctx, msg.ID, "ada", notifyapi.MessageRead); err != nil {
		t.Fatalf("MarkMessage(read): %v", err)
	}
	marked, merr := client.Messages(ctx, first.ID)
	if merr != nil {
		t.Fatalf("Messages after the mark: %v", merr)
	}
	if !marked[0].Read {
		t.Fatal("MarkMessage(read) left the message unread")
	}
	// The engine's own vocabulary, proven in both directions: read is not
	// monotonic, and "archived" is NOT an action (the engine names five).
	if err := client.MarkMessage(ctx, msg.ID, "ada", notifyapi.MessageUnread); err != nil {
		t.Fatalf("MarkMessage(unread): %v", err)
	}
	for _, state := range []notifyapi.MessageState{notifyapi.MessageArchive, notifyapi.MessageUnarchive} {
		if err := client.MarkMessage(ctx, msg.ID, "ada", state); err != nil {
			t.Fatalf("MarkMessage(%s): %v", state, err)
		}
	}
	if err := client.MarkMessage(ctx, msg.ID, "ada", notifyapi.MessageState("nonsense")); err == nil {
		t.Fatal("an unknown state was accepted")
	}

	// Ownership is the store's, not the caller's: the same id under another
	// subscriber answers 404, which is what lets the app treat a stale or
	// foreign id as "nothing to move" instead of a failure.
	if err := client.MarkMessage(ctx, msg.ID, "bob", notifyapi.MessageRead); !notifyapi.IsNotFound(err) {
		t.Fatalf("marking someone else's message = %v, want not-found", err)
	}

	// The bulk route is the page's read-all: one call, scoped by subscriber.
	if err := client.MarkAllRead(ctx, "ada"); err != nil {
		t.Fatalf("MarkAllRead: %v", err)
	}
	waitForUnread(t, client, "ada", 0) // read-all is one call, and it reached the count
}

func waitForMessages(t *testing.T, client *notifyapi.Client, notificationID string) []notifyapi.Message {
	t.Helper()
	ctx := context.Background()
	const deadline = 15 * time.Second
	for start := time.Now(); time.Since(start) < deadline; {
		messages, err := client.Messages(ctx, notificationID)
		if err == nil && len(messages) > 0 {
			return messages
		}
		time.Sleep(100 * time.Millisecond) // waits on the engine's run, not on a caller
	}
	t.Fatalf("notification %q produced no message after %s", notificationID, deadline)
	return nil
}

func waitForFeed(t *testing.T, client *notifyapi.Client, subscriberID string) notifyapi.Feed {
	t.Helper()
	ctx := context.Background()
	const deadline = 15 * time.Second
	for start := time.Now(); time.Since(start) < deadline; {
		feed, err := client.Notifications(ctx, subscriberID, 10)
		if err == nil && len(feed.Items) > 0 {
			return feed
		}
		time.Sleep(100 * time.Millisecond) // a test may sleep: it waits on the engine, not on a caller
	}
	t.Fatalf("the feed for %q stayed empty after %s", subscriberID, deadline)
	return notifyapi.Feed{}
}

// waitForUnread polls the engine's badge count: the run that writes the message
// is asynchronous, so the reading lags the trigger.
func waitForUnread(t *testing.T, client *notifyapi.Client, subscriberID string, want int) {
	t.Helper()
	ctx := context.Background()
	const deadline = 15 * time.Second
	last := -1
	for start := time.Now(); time.Since(start) < deadline; {
		n, err := client.UnreadCount(ctx, subscriberID)
		if err == nil {
			if n == want {
				return
			}
			last = n
		}
		time.Sleep(100 * time.Millisecond) // waits on the engine's run, not on a caller
	}
	t.Fatalf("unread count for %q = %d after %s, want %d", subscriberID, last, deadline, want)
}

// The remind endpoint reads the feed from inside a POST, which is the shape the
// page never shows: same client, same URL, a caller method the engine's router
// must not inherit.
func TestNotifyFeedReadsFromInsideAPost(t *testing.T) {
	if testing.Short() {
		t.Skip("boots the notify engine")
	}
	cfg, _, mount := notifyHarness(t)
	keyPath := filepath.Join(filepath.Dir(cfg.Notify.DBPath), "api.key")
	client := notifyapi.NewInProcess(mount, notifyapi.MountPath, keyPath)

	rctx := chi.NewRouteContext()
	rctx.RouteMethod = http.MethodPost
	rctx.RoutePath = "/api/notifications/remind"
	ctx := context.WithValue(context.Background(), chi.RouteCtxKey, rctx)

	if _, err := client.Notifications(ctx, "ada", 20); err != nil {
		t.Fatalf("read from inside a POST: %v", err)
	}
}
