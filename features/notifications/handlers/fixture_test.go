// Shared fixtures for the notifications slice: the fake inbox, the handler
// under test, and a user that can hold a session.
//
// The inbox lives in the notify engine now, so these tests supply the Inbox
// interface instead of a database table: the feature's job is the HTTP surface
// and the delivery contract, and a fake keeps that contract visible (it dedupes
// on owner+transaction and counts what it lists) without an engine per test.
// The engine's own shapes are pinned by cmd/web's integration tests.
package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/calionauta/gogogo/config"
	"github.com/calionauta/gogogo/internal/auth"
	dbpkg "github.com/calionauta/gogogo/internal/db"
	dbgen "github.com/calionauta/gogogo/internal/db/sqlcgen"
	"github.com/calionauta/gogogo/internal/dbschema"
	"github.com/calionauta/gogogo/internal/delivery"

	"github.com/calionauta/gogogo/features/notifications"
)

// fakeInbox is notifications.Inbox in memory.
type fakeInbox struct {
	mu    sync.Mutex
	next  int
	items map[string][]notifications.Item // owner -> newest first
	taken map[string]bool                 // owner + transaction, the engine's dedupe
	posts []notifications.Post
	attempts int
}

func newFakeInbox() *fakeInbox {
	return &fakeInbox{items: map[string][]notifications.Item{}, taken: map[string]bool{}}
}

func (f *fakeInbox) Post(_ context.Context, p notifications.Post) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	key := p.Owner + "\x00" + p.TransactionID
	if f.taken[key] {
		return nil // a retried run posts nothing, exactly like the engine
	}
	f.taken[key] = true
	f.next++
	f.posts = append(f.posts, p)
	f.items[p.Owner] = append([]notifications.Item{{
		ID:      fmt.Sprintf("msg-%d", f.next),
		Subject: p.Subject,
		Body:    p.Body,
		When:    "02 Jan 15:04",
		Unread:  true,
	}}, f.items[p.Owner]...)
	return nil
}

func (f *fakeInbox) List(_ context.Context, owner string, limit int) ([]notifications.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items := f.items[owner]
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return append([]notifications.Item(nil), items...), nil
}

func (f *fakeInbox) Unread(_ context.Context, owner string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, it := range f.items[owner] {
		if it.Unread {
			n++
		}
	}
	return n, nil
}

func (f *fakeInbox) MarkRead(_ context.Context, owner, itemID string, read bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, it := range f.items[owner] {
		if it.ID == itemID {
			f.items[owner][i].Unread = !read
		}
	}
	return nil
}

func (f *fakeInbox) MarkAllRead(ctx context.Context, owner string) error {
	items, err := f.List(ctx, owner, 0)
	if err != nil {
		return err
	}
	for _, it := range items {
		if err := f.MarkRead(ctx, owner, it.ID, true); err != nil {
			return err
		}
	}
	return nil
}

// tries counts the Post calls, duplicates included: it is how a test tells "the
// app asked twice and the engine deduped" from "the app asked once".
func (f *fakeInbox) tries() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.attempts
}

// sent is stored messages, one per accepted transaction, for a test that
// asserts what the engine kept rather than what it would render.
func (f *fakeInbox) sent() []notifications.Post {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]notifications.Post(nil), f.posts...)
}

// newFixture builds a migrated temp database (users and sessions still live
// there), the bus, the fake inbox, and the handler. The handler has no run
// starter: the tests that schedule inject a stub, and the ones that read stay on
// the read path.
func newFixture(t *testing.T) (*Handler, *fakeInbox, *dbgen.Queries) {
	t.Helper()
	h, inbox, q, _ := newFixtureWith(t, delivery.NewRouter(nil))
	return h, inbox, q
}

// newFixtureWith is the same fixture with a chosen transport.
func newFixtureWith(
	t *testing.T, router *delivery.Router,
) (*Handler, *fakeInbox, *dbgen.Queries, *sql.DB) {
	t.Helper()
	sqlDB, err := dbpkg.OpenAt(filepath.Join(t.TempDir(), "notifications.db"))
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if merr := dbschema.Migrate(sqlDB); merr != nil {
		t.Fatalf("db migrate: %v", merr)
	}
	q := dbgen.New(sqlDB)
	a, aerr := auth.New(q, false)
	if aerr != nil {
		t.Fatalf("auth new: %v", aerr)
	}
	bus := notifications.NewBus()
	inbox := newFakeInbox()
	h := NewHandler(a, &config.Config{AppName: "gogogo"}, bus, router)
	h.SetInbox(inbox)
	return h, inbox, q, sqlDB
}

// createUser writes a real user row, because a session needs one.
func createUser(t *testing.T, q *dbgen.Queries, email string) dbgen.User {
	t.Helper()
	now := dbschema.Now()
	u, err := q.CreateUser(context.Background(), dbgen.CreateUserParams{
		ID:           dbschema.NewID(),
		Email:        email,
		PasswordHash: "hash",
		Name:         "Demo",
		Created:      now,
		Updated:      now,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

// fakeSender records calls so a test can prove the provider was (or was not)
// used, without a network.
type fakeSender struct {
	calls   int
	last    delivery.Message
	receipt delivery.Receipt
	err     error
}

func (f *fakeSender) Name() string { return "fake" }

func (f *fakeSender) Send(_ context.Context, m delivery.Message) (delivery.Receipt, error) {
	f.calls++
	f.last = m
	return f.receipt, f.err
}
