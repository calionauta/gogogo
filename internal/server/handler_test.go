package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/calionauta/gogogo/config"
)

// TestHandlerServesWithoutAListener pins the seam the phone shell depends on:
// cmd/mygo hands this handler to the webview's own scheme, so the app has to be
// served with no port open and with the same routes a listener would give.
// A future refactor that makes the stack reachable only through Serve would
// leave every phone build with a blank window, and nothing else would notice.
func TestHandlerServesWithoutAListener(t *testing.T) {
	cfg := config.Load()
	cfg.Dev = true
	cfg.NATS.Enabled = false
	cfg.DagNats.Enabled = false
	cfg.GoAkt.Enabled = false
	cfg.Turso.DBPath = filepath.Join(t.TempDir(), "stack.db")
	cfg.DataDir = filepath.Join(t.TempDir(), "data")

	stack, err := BootChi(cfg)
	if err != nil {
		t.Fatalf("BootChi: %v", err)
	}
	h, stop := stack.Handler()
	defer stop()

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet,
		"gogogo://localhost/login", nil)
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /login through Handler = %d, want 200", rec.Code)
	}
	if rec.Body.Len() == 0 {
		t.Error("GET /login through Handler rendered nothing")
	}

	// The origin guard is the fence for unsafe methods, and a scheme origin has
	// no http(s) scheme — the branch that lets the shell write at all. Without it
	// every form and every Datastar POST on a phone is a 403. Proven by killing
	// both allow paths in sameOriginGuard: this turns 403 and the test names it.
	write := func(origin string) int {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
			"gogogo://localhost/api/auth/signin/credential", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	// 401 is the auth handler answering the empty credential: the request got
	// past the edge, which is the whole point.
	if code := write("gogogo://localhost"); code == http.StatusForbidden {
		t.Error("the shell's own scheme origin was refused: every phone write would 403")
	}
	if code := write("https://evil.example"); code != http.StatusForbidden {
		t.Errorf("a cross-site write returned %d, want 403", code)
	}
}
