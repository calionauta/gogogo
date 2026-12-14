// Per-session request limiter red-proof.
package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/calionauta/gogogo/internal/auth"
)

func TestRateLimitPerSession(t *testing.T) {
	h := rateLimit(2, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	hits := func(token string) int {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/todo", nil)
		// #nosec G124 — test-only request cookie; never traverses a network.
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := hits("session-a"); got != http.StatusOK {
		t.Fatalf("first request = %d", got)
	}
	if got := hits("session-a"); got != http.StatusOK {
		t.Fatalf("second request = %d", got)
	}
	if got := hits("session-a"); got != http.StatusTooManyRequests {
		t.Fatalf("third request = %d, want 429", got)
	}
	if got := hits("session-b"); got != http.StatusOK {
		t.Fatalf("another session = %d, want 200 (budget is per session)", got)
	}
}

func TestRateLimitPerGuestAndClientIP(t *testing.T) {
	h := rateLimit(1, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Same anonymous IP shares one bucket and hits 429 on second call.
	doIP := func(addr string) int {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := doIP("198.51.100.10:1234"); got != http.StatusOK {
		t.Fatalf("first anonymous IP request = %d, want 200", got)
	}
	if got := doIP("198.51.100.10:5678"); got != http.StatusTooManyRequests {
		t.Fatalf("second anonymous IP request = %d, want 429", got)
	}
	if got := doIP("198.51.100.11:1234"); got != http.StatusOK {
		t.Fatalf("different anonymous IP = %d, want 200", got)
	}

	// Guests sharing one proxy/IP get distinct per-guest-cookie buckets.
	doGuest := func(guest string) int {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		req.RemoteAddr = "198.51.100.10:9999"
		// #nosec G124 — test-only request cookie; never traverses a network.
		req.AddCookie(&http.Cookie{Name: auth.GuestCookieName, Value: guest})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := doGuest("g-1"); got != http.StatusOK {
		t.Fatalf("first guest-1 = %d, want 200", got)
	}
	if got := doGuest("g-1"); got != http.StatusTooManyRequests {
		t.Fatalf("second guest-1 = %d, want 429", got)
	}
	if got := doGuest("g-2"); got != http.StatusOK {
		t.Fatalf("first guest-2 on same IP = %d, want 200", got)
	}
}

func TestRateLimiterCapsKeyMap(t *testing.T) {
	l := newRateLimiter(1)
	for i := range rateLimitMaxKeys {
		if !l.allow(fmt.Sprintf("key-%d", i)) {
			t.Fatalf("key %d refused before the cap", i)
		}
	}
	if l.allow("one-too-many") {
		t.Fatal("new key accepted past the hard cap")
	}
}
