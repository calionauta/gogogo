package desktopboot

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// sessionCookie is the shape the shell actually uses: the jar only has to carry
// it, but gosec asks every literal to say it is the secure kind.
func sessionCookie(name, value string) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}

// TestSchemeCookieJarCarriesTheSession: the webview never keeps a cookie on a
// custom scheme, so a session set on one response has to come back on the next
// request. Without this the shell signs in and is immediately anonymous again.
func TestSchemeCookieJarCarriesTheSession(t *testing.T) {
	jar := NewSchemeCookieJar()
	seen := ""
	h := jar.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("gogogo_auth"); err == nil {
			seen = c.Value
			return
		}
		http.SetCookie(w, sessionCookie("gogogo_auth", "tok-1"))
		w.WriteHeader(http.StatusNoContent)
	}))

	first := httptest.NewRecorder()
	h.ServeHTTP(first, httptest.NewRequestWithContext(t.Context(), http.MethodGet,
		"gogogo://localhost/login", nil))
	if seen != "" {
		t.Fatalf("the first request carried %q before anything set it", seen)
	}

	second := httptest.NewRecorder()
	h.ServeHTTP(second, httptest.NewRequestWithContext(t.Context(), http.MethodGet,
		"gogogo://localhost/todos", nil))
	if seen != "tok-1" {
		t.Errorf("the next request carried %q, want tok-1", seen)
	}
}

// TestSchemeCookieJarForgetsOnSignOut: sign-out is a MaxAge of -1, and the jar
// must honour it or the shell stays signed in after signing out.
func TestSchemeCookieJarForgetsOnSignOut(t *testing.T) {
	jar := NewSchemeCookieJar()
	jar.vals["gogogo_auth"] = "tok-1"
	var sawCookie bool
	h := jar.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := r.Cookie("gogogo_auth")
		sawCookie = err == nil
		killed := sessionCookie("gogogo_auth", "") //nolint:gosec // attributes are on the helper
		killed.MaxAge = -1
		http.SetCookie(w, killed)
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(),
		http.MethodPost, "gogogo://localhost/logout", nil))
	if !sawCookie {
		t.Fatal("the sign-out request carried no cookie to clear")
	}
	if len(jar.vals) != 0 {
		t.Errorf("the jar still holds %v after a MaxAge of -1", jar.vals)
	}
}

// TestSchemeCookieJarKeepsStreaming: the shell's live updates are SSE, so the
// wrapper must forward Flush — buffering it would freeze every Datastar patch.
func TestSchemeCookieJarKeepsStreaming(t *testing.T) {
	jar := NewSchemeCookieJar()
	h := jar.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		http.SetCookie(w, sessionCookie("gogogo_auth", "tok-2"))
		_, _ = w.Write([]byte("event: datastar-patch-elements\n\n"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}))

	rec := &flusherRecorder{header: http.Header{}, body: &countingWriter{}}
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet,
		"gogogo://localhost/events", nil))

	if rec.flushes == 0 {
		t.Error("Flush never reached the underlying writer: an SSE body would be buffered")
	}
	if got := jar.vals["gogogo_auth"]; got != "tok-2" {
		t.Errorf("a streamed response's Set-Cookie was not kept: %q", got)
	}
}

// flusherRecorder is the minimum ResponseWriter that can prove Flush arrival.
type flusherRecorder struct {
	header  http.Header
	body    *countingWriter
	flushes int
	status  int
}

func (r *flusherRecorder) Header() http.Header         { return r.header }
func (r *flusherRecorder) WriteHeader(code int)        { r.status = code }
func (r *flusherRecorder) Write(p []byte) (int, error) { return r.body.Write(p) }
func (r *flusherRecorder) Flush()                      { r.flushes++ }

type countingWriter struct{ n int }

func (w *countingWriter) Write(p []byte) (int, error) {
	w.n += len(p)
	return len(p), nil
}
