// Notifications handler contract.
package handlers

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/calionauta/gogogo/internal/auth"
	"github.com/calionauta/gogogo/internal/delivery"

	"github.com/calionauta/gogogo/features/notifications"
)

// TestReminderDueAt pins the delay mapping, including the refusal to guess.
// An unknown delay must be rejected, never defaulted: a reminder that fires at
// a time the user did not pick is worse than a 400.
func TestReminderDueAt(t *testing.T) {
	now := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		delay string
		want  string
		ok    bool
	}{
		{delay: "1m", want: "2026-10-27T12:01:00Z", ok: true},
		{delay: "1h", want: "2026-10-27T13:00:00Z", ok: true},
		{delay: "24h", want: "2026-10-28T12:00:00Z", ok: true},
		{delay: "", want: "", ok: false},
		{delay: "2m", want: "", ok: false},
	}
	for _, tc := range cases {
		got, ok := reminderDueAt(tc.delay, now)
		if ok != tc.ok || got != tc.want {
			t.Errorf("reminderDueAt(%q) = (%q, %v), want (%q, %v)", tc.delay, got, ok, tc.want, tc.ok)
		}
	}
}

// TestDeliverPostsOncePerAttemptAndTheEngineDedupes pins the split that
// replaced the app's own dedupe: every attempt posts to the engine with the
// SAME transaction id — that is the key the engine dedupes on — and the owner
// sees one message however often the worker retries. The end-to-end half
// (both triggers answered with one notification id) is pinned in cmd/web,
// where the real engine runs.
func TestDeliverPostsOncePerAttemptAndTheEngineDedupes(t *testing.T) {
	h, inbox, q := newFixture(t)
	owner := createUser(t, q, "ada@demo.app").ID

	d := Delivery{
		Owner:         owner,
		TransactionID: "reminder:1",
		Workflow:      "reminder",
		Subject:       "Reminder",
		Body:          "Drink water",
	}
	if err := h.Deliver(context.Background(), d); err != nil {
		t.Fatalf("first deliver: %v", err)
	}
	if err := h.Deliver(context.Background(), d); err != nil {
		t.Fatalf("retried deliver: %v", err)
	}

	if got := inbox.tries(); got != 2 {
		t.Fatalf("attempts = %d, want 2 (both attempts reach the engine)", got)
	}
	posts := inbox.sent()
	if len(posts) != 1 {
		t.Fatalf("posts = %d, want 1 (the engine dedupes on the transaction id)", len(posts))
	}
	if posts[0].TransactionID != "reminder:1" {
		t.Fatalf("transactions = %q, %q; both attempts must carry the same id",
			posts[0].TransactionID, posts[1].TransactionID)
	}
	if posts[0].Subject != "Reminder" || posts[0].Body != "Drink water" {
		t.Fatalf("post = %+v, want the subject and body preserved", posts[0])
	}
	items, err := inbox.List(context.Background(), owner, 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("messages = %d, %v, want exactly one for the owner", len(items), err)
	}
}

// TestBusDeliversEveryEventAndCancelStops pins the bus contract the stream
// relies on: publish reaches every current subscriber, and a cancelled
// subscription receives nothing more.
func TestBusDeliversEveryEventAndCancelStops(t *testing.T) {
	bus := notifications.NewBus()
	got := make(chan notifications.Event, 4)
	cancel := bus.Subscribe(func(ev notifications.Event) { got <- ev })

	bus.Publish(notifications.Event{Owner: "ada"})
	bus.Publish(notifications.Event{Owner: "bob"})
	for _, want := range []string{"ada", "bob"} {
		select {
		case ev := <-got:
			if ev.Owner != want {
				t.Fatalf("event owner = %q, want %q", ev.Owner, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("no event for %q", want)
		}
	}

	cancel()
	bus.Publish(notifications.Event{Owner: "ada"})
	select {
	case ev := <-got:
		t.Fatalf("cancelled subscription received %+v", ev)
	case <-time.After(50 * time.Millisecond):
	}
}

// TestWakeForFiltersOwnerAndExcludedTab pins the stream's routing rule: an
// event wakes the owner's tabs, never another owner's, and never the tab whose
// own request already rendered the change.
func TestWakeForFiltersOwnerAndExcludedTab(t *testing.T) {
	cases := []struct {
		name     string
		ev       notifications.Event
		owner    string
		clientID string
		want     bool
	}{
		{
			name: "same owner", ev: notifications.Event{Owner: "ada"},
			owner: "ada", clientID: "tab-1", want: true,
		},
		{
			name: "other owner", ev: notifications.Event{Owner: "bob"},
			owner: "ada", clientID: "tab-1", want: false,
		},
		{
			name: "origin tab excluded", ev: notifications.Event{Owner: "ada", Except: "tab-1"},
			owner: "ada", clientID: "tab-1", want: false,
		},
		{
			name: "other tab of same owner", ev: notifications.Event{Owner: "ada", Except: "tab-2"},
			owner: "ada", clientID: "tab-1", want: true,
		},
	}
	for _, tc := range cases {
		if got := wakeFor(tc.ev, tc.owner, tc.clientID); got != tc.want {
			t.Errorf("%s: wakeFor = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestAnonymousRequestsAreRefused pins that the slice guards itself: RBAC can
// be disabled, so a policy row is never the only check.
func TestAnonymousRequestsAreRefused(t *testing.T) {
	h, _, _ := newFixture(t)
	router := h.Routes()

	cases := []struct {
		method string
		path   string
		want   int
	}{
		{method: http.MethodPost, path: "/api/notifications/read-all", want: http.StatusUnauthorized},
		{method: http.MethodPost, path: "/api/notifications/abc/read", want: http.StatusUnauthorized},
		{method: http.MethodPost, path: "/api/notifications/abc/unread", want: http.StatusUnauthorized},
		{method: http.MethodPost, path: "/api/notifications/remind", want: http.StatusUnauthorized},
		{method: http.MethodGet, path: "/api/notifications/stream", want: http.StatusUnauthorized},
		{method: http.MethodGet, path: "/api/notifications/badge", want: http.StatusUnauthorized},
		{method: http.MethodGet, path: "/notifications", want: http.StatusSeeOther},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), tc.method, tc.path, nil))
		if rec.Code != tc.want {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
		if tc.want == http.StatusSeeOther && !strings.Contains(rec.Header().Get("Location"), "/login") {
			t.Errorf("%s location = %q, want a /login redirect", tc.path, rec.Header().Get("Location"))
		}
	}
}

// TestDeliverSendsEmailThroughTheProvider proves the transport seam: the same
// Delivery that writes the inbox row reaches the configured Sender once, is
// recorded with the provider's name, and a retried run does not send twice.
func TestDeliverSendsEmailThroughTheProvider(t *testing.T) {
	sender := &fakeSender{receipt: delivery.Receipt{Provider: "fake", Status: delivery.StatusSent}}
	router := delivery.NewRouter(map[delivery.Channel]delivery.Sender{delivery.ChannelEmail: sender})
	h, inbox, q := newFixtureWith(t, router)
	owner := createUser(t, q, "ada@demo.app").ID

	d := Delivery{
		Owner: owner, TransactionID: "txn-email", Workflow: "reminder",
		Subject: "Prazo", Body: "Vence hoje",
		Channels:   []delivery.Channel{delivery.ChannelEmail},
		Recipients: map[delivery.Channel]string{delivery.ChannelEmail: "ada@demo.app"},
	}
	if err := h.Deliver(context.Background(), d); err != nil {
		t.Fatalf("first deliver: %v", err)
	}
	if err := h.Deliver(context.Background(), d); err != nil {
		t.Fatalf("retried deliver: %v", err)
	}
	// The provider is the dedupe point for the external channel: every attempt
	// carries the same per-channel key, so a provider that dedupes on it sends
	// once. The key also keeps two channels of one delivery apart.
	if sender.calls != 2 {
		t.Fatalf("provider calls = %d, want 2 (one per attempt)", sender.calls)
	}
	if sender.last.TransactionID != "txn-email:email" {
		t.Fatalf("provider transaction = %q, want txn-email:email", sender.last.TransactionID)
	}

	if got := inbox.tries(); got != 2 {
		t.Fatalf("attempts = %d, want 2 (both attempts reach the engine)", got)
	}
	posts := inbox.sent()
	if len(posts) != 1 || posts[0].Email != "ada@demo.app" {
		t.Fatalf("inbox posts = %+v, want one post carrying the address", posts)
	}
	if items, ierr := inbox.List(context.Background(), owner, 10); ierr != nil || len(items) != 1 {
		t.Fatalf("messages = %d, %v, want exactly one", len(items), ierr)
	}
}

// TestDeliverWithoutProviderStillFillsTheInbox pins the honest no-transport
// path: asking for email with no transport configured still reaches the inbox
// (the user has the message) instead of failing the whole delivery.
func TestDeliverWithoutProviderStillFillsTheInbox(t *testing.T) {
	h, inbox, q := newFixtureWith(t, delivery.NewRouter(nil))
	owner := createUser(t, q, "bob@demo.app").ID

	if err := h.Deliver(context.Background(), Delivery{
		Owner: owner, TransactionID: "txn-skip", Workflow: "reminder",
		Subject: "S", Body: "B",
		Channels:   []delivery.Channel{delivery.ChannelEmail},
		Recipients: map[delivery.Channel]string{delivery.ChannelEmail: "bob@demo.app"},
	}); err != nil {
		t.Fatalf("deliver: %v", err)
	}
	if posts := inbox.sent(); len(posts) != 1 {
		t.Fatalf("inbox posts = %d, want 1 (the in-app copy is the contract)", len(posts))
	}
}

// TestDeliverRefusesWithoutAnInbox pins the degraded build: no inbox means the
// delivery fails, so the worker retries instead of a message vanishing.
func TestDeliverRefusesWithoutAnInbox(t *testing.T) {
	h, _, q := newFixture(t)
	owner := createUser(t, q, "none@demo.app").ID
	h.SetInbox(nil)
	if err := h.Deliver(context.Background(), Delivery{
		Owner: owner, TransactionID: "txn-none", Workflow: "reminder",
		Subject: "S", Body: "B",
	}); err == nil {
		t.Fatal("Deliver succeeded with no inbox: the message would be lost")
	}
}

// TestDeliverChannelGuards pins the channel model's two refusals: in_app in the
// requested list is ignored (the inbox copy is posted above the loop), and a
// channel with no address never reaches the provider.
func TestDeliverChannelGuards(t *testing.T) {
	sender := &fakeSender{receipt: delivery.Receipt{Provider: "fake", Status: delivery.StatusSent}}
	router := delivery.NewRouter(map[delivery.Channel]delivery.Sender{
		delivery.ChannelEmail:   sender,
		delivery.Channel("sms"): sender,
	})
	h, inbox, q := newFixtureWith(t, router)
	owner := createUser(t, q, "guard@demo.app").ID

	if err := h.Deliver(context.Background(), Delivery{
		Owner: owner, TransactionID: "txn-guard", Workflow: "reminder",
		Subject: "S", Body: "B",
		Channels:   []delivery.Channel{delivery.ChannelInApp, delivery.Channel("sms")},
		Recipients: map[delivery.Channel]string{delivery.Channel("sms"): ""},
	}); err != nil {
		t.Fatalf("deliver: %v", err)
	}
	if sender.calls != 0 {
		t.Fatalf("provider calls = %d, want 0 (no channel was deliverable)", sender.calls)
	}
	if posts := inbox.sent(); len(posts) != 1 {
		t.Fatalf("inbox posts = %d, want exactly 1 (in_app is not a transport)", len(posts))
	}
}

// stubRunStarter accepts every schedule; the reminder handler only needs the
// start to succeed, because the durable engine owns the wait.
type stubRunStarter struct{}

func (stubRunStarter) StartRun(context.Context, string, any) (string, error) {
	return "run-test", nil
}

// signedInServer wires the real auth routes so a test can obtain a session
// cookie the same way a browser does; the handler's own routes are mounted at
// the root.
func signedInServer(t *testing.T, h *Handler, email string) (*httptest.Server, *http.Cookie) {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("/api/auth/", h.auth.Routes())
	mux.Handle("/", h.Routes())
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	body := `{"email":"` + email + `","password":"[LEAKGUARD_REDACTED] — Password Assignment"}` //betterleaks:allow
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		server.URL+"/api/auth/signup/credential", strings.NewReader(body))
	if err != nil {
		t.Fatalf("build signup: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("signup: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("signup status = %d", resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Name == auth.CookieName {
			return server, c
		}
	}
	t.Fatal("signup returned no session cookie")
	return nil, nil
}

// postForm sends one authenticated form POST and returns the SSE transcript.
func postForm(t *testing.T, server *httptest.Server, cookie *http.Cookie, path, form string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		server.URL+path, strings.NewReader(form))
	if err != nil {
		t.Fatalf("build POST %s: %v", path, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST %s status = %d (%s)", path, resp.StatusCode, raw)
	}
	return string(raw)
}
