package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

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

	count, err := client.MessageCount(ctx, "ada")
	if err != nil {
		t.Fatalf("MessageCount: %v", err)
	}
	if count < 1 {
		t.Fatalf("MessageCount = %d, want at least the one just sent", count)
	}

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
	if err := client.MarkMessage(ctx, msg.ID, "ada", notifyapi.MessageState("nonsense")); err == nil {
		t.Fatal("an unknown state was accepted")
	}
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
