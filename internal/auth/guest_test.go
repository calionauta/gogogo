package auth

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestGuestSessionRoundTripAndTamperRejection(t *testing.T) {
	a := pluginAuth(t)

	// Fresh request mints signed HttpOnly SameSite=Lax guest cookie.
	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	guestID := a.EnsureGuest(rec1, req1)
	if guestID == "" {
		t.Fatal("EnsureGuest returned empty guestID")
	}
	var guestCookie *http.Cookie
	for _, c := range rec1.Result().Cookies() {
		if c.Name == GuestCookieName {
			guestCookie = c
		}
	}
	if guestCookie == nil || !guestCookie.HttpOnly || guestCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected guest cookie attributes: %+v", guestCookie)
	}

	// Valid cookie reuses the exact same guestID without re-minting.
	req2 := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	req2.AddCookie(guestCookie)
	gotID, ok := a.GuestID(req2)
	if !ok || gotID != guestID {
		t.Fatalf("GuestID = (%q, %v), want (%q, true)", gotID, ok, guestID)
	}
	rec2 := httptest.NewRecorder()
	if got2 := a.EnsureGuest(rec2, req2); got2 != guestID {
		t.Fatalf("EnsureGuest on valid cookie = %q, want %q", got2, guestID)
	}
	if len(rec2.Result().Cookies()) != 0 {
		t.Fatalf("EnsureGuest minted a duplicate cookie when existing was valid")
	}

	// Tampered cookie signature fails closed and mints a fresh guestID.
	reqTampered := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	// #nosec G124 — test-only tampered request cookie.
	reqTampered.AddCookie(&http.Cookie{Name: GuestCookieName, Value: guestID + ".deadbeef"})
	if _, ok := a.GuestID(reqTampered); ok {
		t.Fatal("tampered guest cookie verified")
	}
	rec3 := httptest.NewRecorder()
	freshID := a.EnsureGuest(rec3, reqTampered)
	if freshID == "" || freshID == guestID {
		t.Fatalf("tampered cookie must rotate to fresh guestID, got %q (old %q)", freshID, guestID)
	}
}

func TestGuestKeySurvivesRestartWithSameEncKey(t *testing.T) {
	a1 := pluginAuth(t)
	a2 := pluginAuth(t)
	key := bytes.Repeat([]byte{0x42}, 32)
	if err := a1.SetTOTPEncKey(key); err != nil {
		t.Fatalf("a1 key: %v", err)
	}
	if err := a2.SetTOTPEncKey(key); err != nil {
		t.Fatalf("a2 key: %v", err)
	}
	rec := httptest.NewRecorder()
	id1 := a1.EnsureGuest(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	for _, c := range rec.Result().Cookies() {
		req.AddCookie(c)
	}
	if id2, ok := a2.GuestID(req); !ok || id2 != id1 {
		t.Fatalf("second instance GuestID = (%q, %v), want (%q, true)", id2, ok, id1)
	}
}

func TestGuestPromoteOnSignupAndMagicLink(t *testing.T) {
	ctx := context.Background()
	a := pluginAuth(t)
	if err := a.SetAppURL("https://app.example"); err != nil {
		t.Fatalf("app url: %v", err)
	}
	var promoted []string
	a.OnGuestPromote(func(_ context.Context, guestID, userID string) error {
		promoted = append(promoted, guestID+"->"+userID)
		return nil
	})
	var sentLink string
	a.SetMagicAutoSignup(true)
	a.SetMagicConfirmPage(magicPageStub)
	a.SetMagicSender(func(_, link string) error { sentLink = link; return nil })
	mux := securityMux(a)

	// Mint a guest cookie, then complete signup via /api/auth/signup/credential.
	recGuest := httptest.NewRecorder()
	gid1 := a.EnsureGuest(recGuest, httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))
	gc1 := recGuest.Result().Cookies()[0]

	pw := "Correct-" + "horse-99!"
	signupRec := postJSON(t, mux, "/api/auth/signup/credential", map[string]string{
		"email": "promote-signup@example.com", "password": pw,
	}, gc1)
	if signupRec.Code != http.StatusOK {
		t.Fatalf("signup = %d (%s)", signupRec.Code, signupRec.Body.String())
	}
	if len(promoted) != 1 || !strings.HasPrefix(promoted[0], gid1+"->") {
		t.Fatalf("signup promotion = %v, want %s->...", promoted, gid1)
	}
	var expired bool
	for _, c := range signupRec.Result().Cookies() {
		if c.Name == GuestCookieName && c.MaxAge < 0 {
			expired = true
		}
	}
	if !expired {
		t.Fatal("promoted guest cookie was not cleared")
	}

	// Second flow: guest completes magic-link login.
	recGuest2 := httptest.NewRecorder()
	gid2 := a.EnsureGuest(recGuest2, httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))
	gc2 := recGuest2.Result().Cookies()[0]

	_ = postJSON(t, mux, "/api/auth/magic/request", map[string]string{
		"email": "promote-magic@example.com",
	})
	u, _ := url.Parse(sentLink)
	form := url.Values{"token": {u.Query().Get("token")}}
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/auth/magic", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(gc2)
	magicRec := httptest.NewRecorder()
	mux.ServeHTTP(magicRec, req)
	if magicRec.Code != http.StatusSeeOther {
		t.Fatalf("magic complete = %d", magicRec.Code)
	}
	if len(promoted) != 2 || !strings.HasPrefix(promoted[1], gid2+"->") {
		t.Fatalf("magic promotion = %v, want second entry for %s", promoted, gid2)
	}
}
