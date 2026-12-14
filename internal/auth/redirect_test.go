package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSanitizeNext(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", "/"},
		{"   ", "/"},
		{"/", "/"},
		{"/r/abc-123?tab=vote", "/r/abc-123?tab=vote"},
		{"//evil.example/phish", "/"},
		{"///evil.example", "/"},
		{"https://evil.example/phish", "/"},
		{"http://evil.example", "/"},
		{"javascript:alert(1)", "/"},
		{`/\evil.example`, "/"},
		{"/good\r\nHost: evil", "/"},
		{"no-leading-slash", "/"},
	}
	for _, tc := range cases {
		if got := SanitizeNext(tc.in); got != tc.want {
			t.Errorf("SanitizeNext(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMagicLinkHonorsNextAndAutoSignup(t *testing.T) {
	ctx := context.Background()
	a := pluginAuth(t)
	if err := a.SetAppURL("https://app.example"); err != nil {
		t.Fatalf("set app url: %v", err)
	}
	a.SetMagicConfirmPage(magicPageStub)
	var sentLink string
	a.SetMagicSender(func(_, link string) error { sentLink = link; return nil })
	mux := securityMux(a)

	// Default auto-signup off: unknown email returns 200 without sending mail.
	rec := postJSON(t, mux, "/api/auth/magic/request", map[string]string{
		"email": "newguest@example.com", "next": "/r/demo",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("magic request = %d, want 200", rec.Code)
	}
	if sentLink != "" {
		t.Fatalf("auto-signup disabled sent mail: %q", sentLink)
	}

	// Opt-in auto-signup on: provisions unverified user, carries next, verifies on consume, redirects to next.
	a.SetMagicAutoSignup(true)
	rec = postJSON(t, mux, "/api/auth/magic/request", map[string]string{
		"email": "newguest@example.com", "next": "/r/demo?tab=1",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("auto-signup magic request = %d, want 200", rec.Code)
	}
	if sentLink == "" {
		t.Fatal("auto-signup enabled sent no magic link")
	}
	u, err := url.Parse(sentLink)
	if err != nil {
		t.Fatalf("parse link: %v", err)
	}
	if got := u.Query().Get("next"); got != "/r/demo?tab=1" {
		t.Fatalf("magic link next = %q, want /r/demo?tab=1", got)
	}

	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/auth/magic",
		strings.NewReader(url.Values{"token": {u.Query().Get("token")}, "next": {"/r/demo?tab=1"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	confirm := httptest.NewRecorder()
	mux.ServeHTTP(confirm, req)
	if confirm.Code != http.StatusSeeOther {
		t.Fatalf("magic complete = %d (%s)", confirm.Code, confirm.Body.String())
	}
	if loc := confirm.Header().Get("Location"); loc != "/r/demo?tab=1" {
		t.Fatalf("magic complete Location = %q, want /r/demo?tab=1", loc)
	}
	row, err := a.q.GetUserByEmail(ctx, "newguest@example.com")
	if err != nil {
		t.Fatalf("provisioned user missing: %v", err)
	}
	if row.EmailVerifiedAt == "" {
		t.Fatal("magic completion did not verify email")
	}
}

func TestOAuthCallbackRedirectsToSafeNextNotTodo(t *testing.T) {
	a := pluginAuth(t)
	idp := stubIDP(t, "oauth-next@example.com", true)
	a.SetOAuthProviders(map[string]OAuthProvider{
		"stub": {
			Name: "stub", ClientID: "id", ClientSecret: "secret",
			RedirectURL:  "http://x.test/api/auth/oauth/stub/callback",
			AuthURL:      idp.URL + "/auth",
			TokenURL:     idp.URL + "/token",
			UserInfoURL:  idp.URL + "/userinfo",
			Scopes:       []string{"email"},
			ParseEmail:   parseGoogleEmail,
			ParseSubject: parseGoogleSubject,
		},
	})
	mux := securityMux(a)

	for _, tc := range []struct{ reqNext, wantLoc string }{
		{"", "/"},
		{"https://evil.example", "/"},
		{"/rooms/team-1", "/rooms/team-1"},
	} {
		target := "/api/auth/oauth/stub"
		if tc.reqNext != "" {
			target += "?next=" + url.QueryEscape(tc.reqNext)
		}
		startRec := httptest.NewRecorder()
		mux.ServeHTTP(startRec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, nil))
		loc, _ := url.Parse(startRec.Header().Get("Location"))
		cbReq := httptest.NewRequestWithContext(context.Background(), http.MethodGet,
			"/api/auth/oauth/stub/callback?code=stub-code&state="+loc.Query().Get("state"), nil)
		cbReq.AddCookie(bindCookie(startRec.Result().Cookies(), oauthBindCookie))
		cbRec := httptest.NewRecorder()
		mux.ServeHTTP(cbRec, cbReq)
		if cbRec.Code != http.StatusSeeOther || cbRec.Header().Get("Location") != tc.wantLoc {
			t.Errorf("oauth next=%q -> %d %q, want 303 %q",
				tc.reqNext, cbRec.Code, cbRec.Header().Get("Location"), tc.wantLoc)
		}
	}
}
