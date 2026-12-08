package desktopboot

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// SchemeCookieJar holds the cookie state of a webview that loads the app over
// its own scheme instead of a loopback port.
//
// Why it exists: the shell's session is a cookie, and WebKit does not persist
// cookies set on a custom scheme — the signed-in state never came back, which
// is why cmd/mygo served a loopback origin in the first place (see its header
// comment). A phone cannot use that origin: Android refuses cleartext to
// 127.0.0.1 unless the app's manifest names the host, and MyGo generates that
// manifest with no field for it. Carrying the cookies here keeps both working
// with no port at all, and the jar never leaves the process that serves the
// scheme — the same trust a loopback origin already needed, without a port any
// other local process could reach.
type SchemeCookieJar struct {
	mu   sync.Mutex
	vals map[string]string
}

// NewSchemeCookieJar returns an empty jar.
func NewSchemeCookieJar() *SchemeCookieJar {
	return &SchemeCookieJar{vals: map[string]string{}}
}

// Wrap returns h with the jar's cookies on every request and the handler's
// Set-Cookie in the jar. Streaming survives: Write and Flush go straight
// through, so an SSE body is never buffered.
func (j *SchemeCookieJar) Wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		j.attach(r)
		sw := &jarWriter{ResponseWriter: w, jar: j}
		h.ServeHTTP(sw, r)
		// A handler that only sets a cookie and returns never calls Write or
		// WriteHeader — the 200 is implied — so the Set-Cookie is read here.
		sw.once()
	})
}

// attach puts the jar's cookies on r. The webview sends none of its own, so the
// jar is the whole cookie state of that origin.
func (j *SchemeCookieJar) attach(r *http.Request) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for name, value := range j.vals {
		//nolint:gosec // a replay of the cookie the app itself set: it is read
		// by this process's handlers, never serialized back to a webview.
		r.AddCookie(&http.Cookie{Name: name, Value: value})
	}
}

// store reads the response's Set-Cookie headers: a value replaces the jar's, an
// expired or deleted one removes it (sign-out is a MaxAge of -1).
func (j *SchemeCookieJar) store(lines []string) {
	if len(lines) == 0 {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, line := range lines {
		c, err := http.ParseSetCookie(line)
		if err != nil {
			continue
		}
		if c.MaxAge < 0 || hasZeroMaxAge(line) || (!c.Expires.IsZero() && c.Expires.Before(time.Now())) {
			delete(j.vals, c.Name)
			continue
		}
		j.vals[c.Name] = c.Value
	}
}

// hasZeroMaxAge reports a Max-Age of 0. Go's SetCookie writes Max-Age=0 for a
// MaxAge of -1 (a delete) and ParseSetCookie reads it back as 0 — the same as
// an absent Max-Age — so the raw attribute is what tells a delete from a plain
// cookie.
func hasZeroMaxAge(line string) bool {
	lower := strings.ToLower(line)
	return strings.Contains(lower, "max-age=0;") || strings.HasSuffix(lower, "max-age=0")
}

// jarWriter stores Set-Cookie exactly once, on the first header or body write,
// and forwards everything so a streamed body is not held back.
type jarWriter struct {
	http.ResponseWriter
	jar   *SchemeCookieJar
	wrote bool
}

func (w *jarWriter) WriteHeader(code int) {
	w.once()
	w.ResponseWriter.WriteHeader(code)
}

func (w *jarWriter) Write(p []byte) (int, error) {
	w.once()
	return w.ResponseWriter.Write(p)
}

// Flush keeps the shell's SSE patches live through the scheme handler.
func (w *jarWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *jarWriter) once() {
	if w.wrote {
		return
	}
	w.wrote = true
	w.jar.store(w.Header()["Set-Cookie"])
}
