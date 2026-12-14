package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// GuestCookieName holds the HMAC-signed anonymous visitor identity for public
// interactive rooms and opt-in pre-signup flows.
const GuestCookieName = "gogogo_guest"

const (
	guestKeyDomain = "gogogo-guest:"
	guestIDBytes   = 16
	guestCookieTTL = 30 * 24 * time.Hour
)

// GuestID validates the signed gogogo_guest cookie on r without writing headers.
func (a *Auth) GuestID(r *http.Request) (string, bool) {
	if r == nil {
		return "", false
	}
	c, err := r.Cookie(GuestCookieName)
	if err != nil || c.Value == "" {
		return "", false
	}
	id, macHex, ok := strings.Cut(c.Value, ".")
	if !ok || id == "" || macHex == "" {
		return "", false
	}
	gotMAC, err := hex.DecodeString(macHex)
	if err != nil {
		return "", false
	}
	wantMAC := a.guestMAC(id)
	if !hmac.Equal(gotMAC, wantMAC) {
		return "", false
	}
	return id, true
}

// EnsureGuest returns the verified gogogo_guest id on r, or mints a new signed
// HttpOnly SameSite=Lax cookie when missing or invalid. Call from public-room
// handlers when anonymous writes need a stable actor id.
func (a *Auth) EnsureGuest(w http.ResponseWriter, r *http.Request) string {
	if id, ok := a.GuestID(r); ok {
		return id
	}
	raw := make([]byte, guestIDBytes)
	if _, err := rand.Read(raw); err != nil {
		return ""
	}
	id := hex.EncodeToString(raw)
	val := id + "." + hex.EncodeToString(a.guestMAC(id))
	// #nosec G124 — Secure tracks environment config; HttpOnly + SameSite=Lax protect cookie.
	http.SetCookie(w, &http.Cookie{
		Name:     GuestCookieName,
		Value:    val,
		Path:     "/",
		MaxAge:   int(guestCookieTTL.Seconds()),
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteLaxMode,
	})
	return id
}

// OnGuestPromote registers a callback fired whenever an authenticated session
// is opened (password, magic link, OAuth, or TOTP) for a browser holding a
// valid gogogo_guest cookie.
func (a *Auth) OnGuestPromote(fn func(ctx context.Context, guestID, userID string) error) {
	a.mu.Lock()
	a.guestPromote = fn
	a.mu.Unlock()
}

// PromoteGuest invokes the registered promotion hook when r holds a verified
// guest cookie and clears the guest cookie afterwards. Promotion errors are
// logged and never block sign-in.
func (a *Auth) PromoteGuest(ctx context.Context, w http.ResponseWriter, r *http.Request, userID string) {
	guestID, ok := a.GuestID(r)
	if !ok || userID == "" {
		return
	}
	a.mu.Lock()
	fn := a.guestPromote
	a.mu.Unlock()
	if fn != nil {
		if err := fn(ctx, guestID, userID); err != nil {
			slog.Warn("auth: guest promote failed", "guestID", guestID, "error", err)
			return
		}
	}
	// #nosec G124 — expiring promoted guest cookie; Secure matches config.
	http.SetCookie(w, &http.Cookie{
		Name:     GuestCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// PromoteGuestForToken resolves userID from a freshly issued session token and
// runs PromoteGuest.
func (a *Auth) PromoteGuestForToken(ctx context.Context, w http.ResponseWriter, r *http.Request, sessionToken string) {
	if sessionToken == "" {
		return
	}
	sess, err := a.q.GetSession(ctx, tokenHash(sessionToken))
	if err != nil {
		return
	}
	a.PromoteGuest(ctx, w, r, sess.UserID)
}

func (a *Auth) guestMAC(id string) []byte {
	a.mu.Lock()
	key := a.guestKey
	a.mu.Unlock()
	mac := hmac.New(sha256.New, key[:])
	_, _ = mac.Write([]byte(id))
	return mac.Sum(nil)
}
