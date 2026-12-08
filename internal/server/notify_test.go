// Notify mount tests (red-proof).
package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/calionauta/gogogo/config"
	"github.com/calionauta/gogogo/internal/auth"
	"github.com/calionauta/gogogo/internal/db"
	dbgen "github.com/calionauta/gogogo/internal/db/sqlcgen"
	"github.com/calionauta/gogogo/internal/dbschema"
)

func newNotifyTestAuth(t *testing.T) *auth.Auth {
	t.Helper()
	sqlDB, err := db.OpenAt(t.TempDir() + "/notify-mount.db")
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	if merr := dbschema.Migrate(sqlDB); merr != nil {
		t.Fatalf("db migrate: %v", merr)
	}
	a, aerr := auth.New(dbgen.New(sqlDB), false)
	if aerr != nil {
		t.Fatalf("auth new: %v", aerr)
	}
	return a
}

// The mount IS the security decision of this feature, so it is pinned here:
// notify's machine API answers without a gogogo session (it authenticates with
// its own API keys), its console does not (operator surface), and until the
// program attaches every path answers 503 — a 404 would read as "not mounted"
// and hide an engine that failed to start.
//
// Red-proof: route the whole mount through the session fence and the machine
// API assertions go 401; skip the fence and the console ones go 200.
func TestMountNotifyFencesConsoleButNotTheMachineAPI(t *testing.T) {
	a := newNotifyTestAuth(t)
	reached := make(chan string, 4)
	program := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached <- r.URL.Path
		w.WriteHeader(http.StatusOK)
	})

	cfg := &config.Config{}
	cfg.Notify.Enabled = true

	m := &NotifyMount{}
	mux := chi.NewRouter()
	mountNotify(mux, a, cfg, m)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/notify/v1/subscribers", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("before Set: /notify/v1/subscribers = %d, want 503", rec.Code)
	}

	m.Set(program)

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/notify/v1/subscribers", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("machine API = %d, want 200 (notify owns its authentication)", rec.Code)
	}
	select {
	case path := <-reached:
		if path != "/notify/v1/subscribers" {
			t.Fatalf("program saw path %q, want the full /notify path", path)
		}
	default:
		t.Fatal("machine API never reached the program")
	}

	for _, path := range []string{"/notify/console/", "/notify/console/events"} {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous %s = %d, want 401 (operator fence)", path, rec.Code)
		}
		select {
		case p := <-reached:
			t.Fatalf("%s reached the program anonymously (path %q)", path, p)
		default:
		}
	}
}

// Disabled means the prefix does not exist at all: no route, no 503, nothing
// for a route scanner to mistake for a surface.
func TestMountNotifyAbsentWhenDisabled(t *testing.T) {
	cfg := &config.Config{}
	cfg.Notify.Enabled = false

	mux := chi.NewRouter()
	mountNotify(mux, newNotifyTestAuth(t), cfg, &NotifyMount{})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/notify/readyz", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/notify/readyz with NOTIFY_ENABLED=false = %d, want 404", rec.Code)
	}
}

// notify's console bootstraps with an INLINE <script type="module"> (its
// layout.html imports datastar from inside the page) and has no nonce
// concept, so the strict policy would render it dead. The relaxation must
// stay on that subtree: every other path keeps the nonce and never gets
// 'unsafe-inline' for scripts.
func TestCSPRelaxedOnlyForNotifyConsole(t *testing.T) {
	scriptSrc := func(policy string) string {
		for part := range strings.SplitSeq(policy, ";") {
			if strings.HasPrefix(strings.TrimSpace(part), "script-src") {
				return part
			}
		}
		return ""
	}

	console := scriptSrc(cspPolicyFor("/notify/console/agents", "abc"))
	if !strings.Contains(console, "'unsafe-inline'") || strings.Contains(console, "nonce-") {
		t.Fatalf("console script-src = %q, want 'unsafe-inline' and no nonce", console)
	}

	for _, path := range []string{"/dashboard", "/notify/v1/subscribers", "/notify/consoleish"} {
		strict := scriptSrc(cspPolicyFor(path, "abc"))
		if !strings.Contains(strict, "'nonce-abc'") || strings.Contains(strict, "'unsafe-inline'") {
			t.Fatalf("%s script-src = %q, want the nonce and no 'unsafe-inline'", path, strict)
		}
	}
}
