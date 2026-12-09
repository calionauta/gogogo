package notifyapi_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/calionauta/gogogo/internal/notifyapi"
)

// keyFile writes a tenant key so the client signs without touching the engine.
func keyFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "api.key")
	if err := os.WriteFile(path, []byte("tenant-key"), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	return path
}

// An in-process call is a NEW request in another router, not a continuation of
// the caller's. chi keeps its routing state in the request context, so a call
// made from inside one of our handlers used to hand the engine's router the
// caller's method and path: the remind endpoint is a POST, every read it made
// arrived as POST /v1/notifications, and the engine answered 405 because GET is
// the method that route allows.
func TestInProcessCallDropsTheCallersRoutingContext(t *testing.T) {
	rctx := chi.NewRouteContext()
	rctx.RouteMethod = http.MethodPost
	rctx.RoutePath = "/api/notifications/remind"
	ctx := context.WithValue(context.Background(), chi.RouteCtxKey, rctx)

	var seen any
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Context().Value(chi.RouteCtxKey)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[]}`))
	})

	client := notifyapi.NewInProcess(h, "/notify", keyFile(t))
	if _, err := client.Notifications(ctx, "ada", 20); err != nil {
		t.Fatalf("Notifications: %v", err)
	}
	if seen != nil {
		t.Errorf("the engine's handler saw the caller's routing context: %+v", seen)
	}
}

// Dropping values must not drop the deadline: a read still has to be bounded by
// the request that asked for it. The client caps every call at 10s, so the
// parent deadline here is 5s and it must be the one the engine sees.
func TestInProcessCallKeepsTheDeadline(t *testing.T) {
	deadline := time.Now().Add(5 * time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()

	var got time.Time
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = r.Context().Deadline()
		_, _ = w.Write([]byte(`{"items":[]}`))
	})

	client := notifyapi.NewInProcess(h, "/notify", keyFile(t))
	if _, err := client.Notifications(ctx, "ada", 20); err != nil {
		t.Fatalf("Notifications: %v", err)
	}
	if got.IsZero() {
		t.Fatal("the engine saw no deadline: the caller's bound was dropped with its values")
	}
	if got.After(deadline) {
		t.Errorf("deadline at the engine = %v, want at most %v", got, deadline)
	}
}
