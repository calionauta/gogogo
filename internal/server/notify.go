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
	"net/http"
	"strings"
	"sync"

	"github.com/calionauta/gogogo/internal/notifyapi"

	"github.com/go-chi/chi/v5"

	"github.com/calionauta/gogogo/config"
	"github.com/calionauta/gogogo/internal/auth"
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
	console := a.RequireSession(operator(rbac.RequireAdmin(a)(m)))
	r.Mount(NotifyBasePath, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, NotifyBasePath+"/console") {
			console.ServeHTTP(w, req)
			return
		}
		m.ServeHTTP(w, req)
	}))
	r.Get(NotifyBasePath, func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, NotifyBasePath+"/", http.StatusMovedPermanently)
	})
}
