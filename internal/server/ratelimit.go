// In-process per-session request limiter.
//
// The login surface has its own tighter budget (internal/auth/ratelimit.go).
// This one bounds the authenticated dynamic surface so a stock single-box
// deployment is not an unbounded request sink; a fleet should still throttle
// at the edge, which is the documented primary. The key is the session
// cookie, never the client IP: behind the tunnel every request arrives from
// the same proxy address, so an IP bucket would throttle the whole site.
package server

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/calionauta/gogogo/internal/auth"
)

// rateBucket is a fixed one-minute window. A sliding log would be more
// precise and cost a slice per session; a minute is the granularity this
// limit is stated in.
type rateBucket struct {
	start time.Time
	count int
}

// rateLimiter is safe for concurrent use and bounded by lazy sweeping.
type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]rateBucket
	rpm     int
	now     func() time.Time
}

// rateLimitSweepAt bounds the map's growth; a sweep runs only past it.
// rateLimitMaxKeys is the hard cap: random cookie values must not turn the
// limiter itself into an unbounded memory sink.
const (
	rateLimitSweepAt = 4096
	rateLimitMaxKeys = 4096
)

func newRateLimiter(rpm int) *rateLimiter {
	return &rateLimiter{buckets: map[string]rateBucket{}, rpm: rpm, now: time.Now}
}

// allow counts one request and reports whether it fits the budget.
func (l *rateLimiter) allow(key string) bool {
	if l.rpm <= 0 {
		return true
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, exists := l.buckets[key]; !exists && len(l.buckets) >= rateLimitMaxKeys {
		l.sweep(now)
		if len(l.buckets) >= rateLimitMaxKeys {
			return false
		}
	}
	b := l.buckets[key]
	if b.start.IsZero() || now.Sub(b.start) >= time.Minute {
		b = rateBucket{start: now}
	}
	b.count++
	l.buckets[key] = b
	if len(l.buckets) > rateLimitSweepAt {
		l.sweep(now)
	}
	return b.count <= l.rpm
}

// sweep drops windows older than two minutes. Called only when the map grows,
// so the common path stays one map lookup and one assignment.
func (l *rateLimiter) sweep(now time.Time) {
	for k, b := range l.buckets {
		if now.Sub(b.start) >= 2*time.Minute {
			delete(l.buckets, k)
		}
	}
}

// rateLimitKey hashes the session cookie, guest cookie, or peer IP so
// guests and unauthenticated callers never bypass rate limits.
func rateLimitKey(r *http.Request) string {
	var raw string
	switch c, err := r.Cookie(auth.CookieName); {
	case err == nil && c.Value != "":
		raw = "s:" + c.Value
	default:
		if gc, gerr := r.Cookie(auth.GuestCookieName); gerr == nil && gc.Value != "" {
			raw = "g:" + gc.Value
		} else if ip := clientPeerIP(r); ip != "" {
			raw = "ip:" + ip
		}
	}
	if raw == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:16])
}

func clientPeerIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// rateLimit wraps dynamic requests with a per-session, per-guest, or per-IP budget.
func rateLimit(rpm int, next http.Handler) http.Handler {
	limiter := newRateLimiter(rpm)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rpm <= 0 {
			next.ServeHTTP(w, r)
			return
		}
		key := rateLimitKey(r)
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}
		if !limiter.allow(key) {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "rate limited", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
