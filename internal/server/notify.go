// The embedded notify delivery engine, served from this process at /notify.
//
// WHY A MOUNT AND NOT A PROXY. notify runs as a dagnats program inside the
// binary, so its handler is a plain http.Handler — exactly like the engine
// console at /console/, which is proxied only because the engine listens on
// its own loopback port. Mounting at the router (not in front of the edge
// wrappers) is deliberate: security headers, the CSP nonce, the rate limit and
// the same-origin guard apply to these paths like every other one.
//
// TWO FENCES, because notify serves two kinds of client:
//
//   - /notify/console/... is a human console. It rides the same operator fence
//     as the engine console (session + ADMIN_EMAILS + admin role), and notify's
//     own sign-in sits behind it. The demo seed makes demo1 an admin with
//     published credentials, so "is admin" alone is not an operator identity.
//   - everything else (/notify/v1/..., /notify/readyz, /notify/metrics) is a
//     machine API authenticated by notify's own API keys. Putting the session
//     fence there would break the delivery client, which is a server-side call
//     carrying an ApiKey header. Without a key these paths answer 401, so they
//     are not an open door — and they are listed in the capability row and
//     docs/notify.md so the route gate knows they exist.
package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"

	"github.com/calionauta/gogogo/internal/notifyapi"

	"github.com/go-chi/chi/v5"

	"github.com/calionauta/gogogo/config"
	"github.com/calionauta/gogogo/internal/auth"
	"github.com/calionauta/gogogo/internal/observability"
	"github.com/calionauta/gogogo/internal/rbac"
)

// NotifyBasePath is where notify's handler is mounted, and must equal the
// BasePath the program is built with: notify strips the prefix itself.
const NotifyBasePath = notifyapi.MountPath

// NotifyMount holds notify's handler across the boot seam. Composition
// (BootChi) happens before the engine exists, so cmd/web installs the handler
// after building the program; until then every request answers 503 instead of
// 404, which is what a temporarily-down engine looks like everywhere else.
type NotifyMount struct {
	mu sync.RWMutex
	h  http.Handler
}

// Set installs the program's handler. Safe to call before Serve.
func (m *NotifyMount) Set(h http.Handler) {
	m.mu.Lock()
	m.h = h
	m.mu.Unlock()
}

func (m *NotifyMount) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.RLock()
	h := m.h
	m.mu.RUnlock()
	if h == nil {
		http.Error(w, "notify is not running", http.StatusServiceUnavailable)
		return
	}
	h.ServeHTTP(w, r)
}

// mountNotify exposes the engine at /notify when NOTIFY_ENABLED is on. With it
// off the path stays a plain 404: a feature that is off should not answer.
func mountNotify(r chi.Router, a *auth.Auth, cfg *config.Config, m *NotifyMount) {
	if !cfg.Notify.Enabled || m == nil {
		return
	}
	operator := operatorGate(cfg.AdminEmails)
	fence := func(h http.Handler) http.Handler {
		return a.RequireSession(operator(rbac.RequireAdmin(a)(h)))
	}
	console := fence(m)
	// The login page is brokered: an operator who already proved who they are
	// to gogogo must not be asked for the engine's tenant key, which the app
	// holds anyway. Every other console path keeps notify's own session.
	login := fence(consoleLogin(cfg.Notify.APIKeyPath, cfg.Auth.SecureCookies, m))
	r.Mount(NotifyBasePath, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, NotifyBasePath+"/console") {
			if req.URL.Path == consoleLoginPath {
				login.ServeHTTP(w, req)
				return
			}
			console.ServeHTTP(w, req)
			return
		}
		m.ServeHTTP(w, req)
	}))
	r.Get(NotifyBasePath, func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, NotifyBasePath+"/", http.StatusMovedPermanently)
	})
}

// The console's own names: the broker plays the browser's part and must use the
// vocabulary notify documents, not a copy that drifts.
const (
	consoleLoginPath   = NotifyBasePath + "/console/login"
	consoleHomePath    = NotifyBasePath + "/console/"
	consoleSessionCk   = "notify_console_session"
	consoleLoginCSRFCk = "notify_console_login_csrf"
)

// consoleLogin exchanges the operator's gogogo session for a notify console
// session. The fence in front of it is the whole trust argument: by the time it
// runs, the caller is a signed-in admin this process vouched for, so handing
// them the key's worth of access is what the key was for.
//
// A failure answers 503 rather than the login form: the form is the one thing
// an operator cannot complete here, so offering it would be a dead end.
func consoleLogin(keyPath string, secure bool, m *NotifyMount) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := brokerConsoleSession(r.Context(), keyPath, secure, m)
		if err != nil {
			observability.Error(r.Context(), "notify: console broker", "err", err)
			http.Error(w, "notify console is not available", http.StatusServiceUnavailable)
			return
		}
		http.SetCookie(w, cookie)
		http.Redirect(w, r, consoleHomePath, http.StatusSeeOther)
	}
}

// brokerConsoleSession runs notify's login handshake in process with the tenant
// key the program wrote. The GET is not decoration: the login is a double
// submit, so the POST must carry the cookie that GET minted and the same token
// in the form.
func brokerConsoleSession(ctx context.Context, keyPath string, secure bool, m *NotifyMount) (*http.Cookie, error) {
	tenantKey, err := notifyapi.ReadTenantKey(keyPath)
	if err != nil {
		return nil, err
	}

	mint := httptest.NewRecorder()
	m.ServeHTTP(mint, httptest.NewRequestWithContext(ctx, http.MethodGet, consoleLoginPath, nil))
	token := cookieValue(mint.Result().Cookies(), consoleLoginCSRFCk)
	if token == "" {
		return nil, errors.New("the console minted no login csrf cookie")
	}

	form := url.Values{"api_key": {tenantKey}, "csrf_token": {token}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, consoleLoginPath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: consoleLoginCSRFCk, Value: token}) //nolint:gosec // a request cookie, compared only
	m.ServeHTTP(rec, req)
	// The console answers its login with a redirect, so the cookie is the only
	// success signal: its absence is the failure, whatever the status says.
	//
	// The attributes are rebuilt rather than replayed: notify decided Secure
	// from the request it saw, and the one it saw was this process's plain-http
	// GET. The browser's request is what decides here, exactly as it does for
	// every other cookie the app sets.
	for _, c := range rec.Result().Cookies() {
		if c.Name == consoleSessionCk {
			return &http.Cookie{ //nolint:gosec // Secure is cfg.Auth.SecureCookies, not a literal
				Name:     consoleSessionCk,
				Value:    c.Value,
				Path:     c.Path,
				MaxAge:   c.MaxAge,
				HttpOnly: true,
				Secure:   secure,
				SameSite: http.SameSiteLaxMode,
			}, nil
		}
	}
	return nil, fmt.Errorf("the console login answered %d with no session cookie", rec.Code)
}

// cookieValue reads one cookie out of a Set-Cookie list.
func cookieValue(cookies []*http.Cookie, name string) string {
	for _, c := range cookies {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}
