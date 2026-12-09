package main

import (
	"context"
	"testing"

	"github.com/calionauta/gogogo/features/notifications"
)

func TestNativeInboxAndSearch(t *testing.T) {
	s := newNativeState(t)
	signInNative(t, s)

	// Search narrows the todo list in memory (same snapshot the view reads).
	s.setDraft("buy oat milk")
	s.add()
	s.setDraft("call bank")
	s.add()
	s.setSearch("oat")
	snap := s.snapshot()
	if got := visibleItems(snap.items, snap.search); len(got) != 1 || got[0].Title != "buy oat milk" {
		t.Fatalf("search filter = %v, want only oat milk", got)
	}
	if got := visibleItems(snap.items, ""); len(got) != 2 {
		t.Fatalf("empty search = %d, want identity", len(got))
	}

	// The inbox comes from the slice that owns it: the native boot has no
	// engine, so the store is handed the reading here.
	s.st.inbox = stubInbox{items: []notifications.Item{
		{ID: "msg-1", Subject: "Reminder", Body: "standup at 9", When: "09:00", Unread: true},
	}}
	s.refresh()
	snap = s.snapshot()
	if len(snap.notifs) != 1 || snap.unread != 1 {
		t.Fatalf("notifs = %d unread = %d, want 1/1", len(snap.notifs), snap.unread)
	}
	if !snap.notifs[0].Unread || snap.notifs[0].Subject != "Reminder" {
		t.Fatalf("notif = %+v", snap.notifs[0])
	}
}

// stubInbox is the store's reading in a native boot: one fixed list.
type stubInbox struct{ items []notifications.Item }

func (s stubInbox) Post(context.Context, notifications.Post) error { return nil }
func (s stubInbox) List(context.Context, string, int) ([]notifications.Item, error) {
	return s.items, nil
}

func (s stubInbox) Unread(context.Context, string) (int, error) {
	n := 0
	for _, item := range s.items {
		if item.Unread {
			n++
		}
	}
	return n, nil
}
func (s stubInbox) MarkRead(context.Context, string, string, bool) error { return nil }
func (s stubInbox) MarkAllRead(context.Context, string) error            { return nil }
