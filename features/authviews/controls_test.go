// Shell control contracts (red-proof).
//
// These used to live on Navbar, which is gone: the shell renders the account
// menu on every page, landing included, so the contract is asserted on the
// component the shell composes.
package authviews_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/calionauta/gogogo/features/authviews"
)

func TestUserMenuLogoutActuallyPosts(t *testing.T) {
	var buf bytes.Buffer
	if err := authviews.UserMenu("demo1@demo.app", "admin", nil, nil, false, false, false).
		Render(context.Background(), &buf); err != nil {
		t.Fatalf("render user menu: %v", err)
	}
	html := buf.String()
	_, form, found := strings.Cut(html, `action="/logout"`)
	if !found {
		t.Fatal("user menu missing the logout form")
	}
	formStart := strings.LastIndex(html[:len(html)-len(form)], "<form")
	if formStart < 0 {
		t.Fatal("logout action has no form element")
	}
	form, _, found = strings.Cut(html[formStart:], "</form>")
	if !found {
		t.Fatal("logout form never closes")
	}
	if !strings.Contains(form, `method="POST"`) {
		t.Error("logout form must keep method=POST as the no-JS fallback")
	}
	// The submit handler owns the POST and the navigation so it can ask about
	// queued changes first: a native submit would land on /login, but a queued
	// intent would then replay under the next account on a shared device. The
	// storage purge itself is the server's Clear-Site-Data response header
	// (asserted in the handlers package), so the handler only confirms and
	// posts — no script file, no second state model.
	for _, want := range []string{`@post('/logout')`, `confirm(`, `$bannerCount`, `window.location.href = '/login'`} {
		if !strings.Contains(form, want) {
			t.Errorf("logout form missing the sign-out contract %q", want)
		}
	}
}

// The admin gate that used to live here (Config tab visible only for an admin)
// moved with the navigation: the sidebar renders []Module, and
// internal/ui/modules_test.go pins both directions (the flag and the policy's
// admin-only route set must agree).

// TestUserMenuCarriesDashboardAndGraph pins the platform surface the refactor
// moved there: Graph is a user surface the viewer policy denies. Dashboard
// lives in the rail (Pinned below Inbox), not here. Like Config, the link is
// hardcoded in UserMenu — this test is their rail-side twin
// (internal/ui/modules_test.go pins the policy audiences).
func TestUserMenuCarriesDashboardAndGraph(t *testing.T) {
	render := func(role string) string {
		t.Helper()
		var buf bytes.Buffer
		if err := authviews.UserMenu("demo1@demo.app", role, nil, nil, false, false, false).
			Render(context.Background(), &buf); err != nil {
			t.Fatalf("render user menu (%s): %v", role, err)
		}
		return buf.String()
	}
	for _, role := range []string{"viewer", "user", "admin"} {
		if strings.Contains(render(role), `href="/dashboard"`) {
			t.Errorf("%s menu must NOT carry Dashboard (it lives in the rail below Inbox)", role)
		}
	}
	for _, role := range []string{"user", "admin"} {
		if !strings.Contains(render(role), `href="/graph"`) {
			t.Errorf("%s menu missing the Graph entry", role)
		}
	}
	if strings.Contains(render("viewer"), `href="/graph"`) {
		t.Error("viewer is offered /graph (the policy denies it: a click 403s)")
	}
}

// TestUserMenuCarriesConfigOnlyForAdmins pins the account menu's operator
// entry. Config is MenuOnly in the module registry (it has no rail item), so
// this menu is its one entry point — and a plain user must not be offered a
// route whose policy answers 403.
func TestUserMenuCarriesConfigOnlyForAdmins(t *testing.T) {
	render := func(role string) string {
		t.Helper()
		var buf bytes.Buffer
		if err := authviews.UserMenu("demo1@demo.app", role, nil, nil, false, false, false).
			Render(context.Background(), &buf); err != nil {
			t.Fatalf("render user menu (%s): %v", role, err)
		}
		return buf.String()
	}
	for _, role := range []string{"admin"} {
		if !strings.Contains(render(role), `href="/config"`) {
			t.Errorf("%s menu missing the Config entry", role)
		}
	}
	for _, role := range []string{"user", "viewer", ""} {
		if strings.Contains(render(role), `href="/config"`) {
			t.Errorf("role %q is offered /config (the policy denies it: a click 403s)", role)
		}
	}
}

// TestUserMenuCarriesDagNatsConsoleOnlyForOperators pins the console entry:
// the fence is admin AND an ADMIN_EMAILS match, so an admin who is not an
// operator (the published demo account) must not be offered a link that
// answers 403. The entry was dropped entirely when the fence landed; restoring
// it for everyone would ship the same dead link.
func TestUserMenuCarriesDagNatsConsoleOnlyForOperators(t *testing.T) {
	render := func(operator bool) string {
		t.Helper()
		var buf bytes.Buffer
		if err := authviews.UserMenu("demo1@demo.app", "admin", nil, nil, operator, false, false).
			Render(context.Background(), &buf); err != nil {
			t.Fatalf("render user menu (operator=%v): %v", operator, err)
		}
		return buf.String()
	}
	if !strings.Contains(render(true), `href="/dagnats/"`) {
		t.Error("operator menu is missing the DagNats console entry")
	}
	if strings.Contains(render(false), `href="/dagnats/"`) {
		t.Error("a non-operator admin is offered /dagnats (the fence answers 403)")
	}
}

// TestUserMenuCarriesRuntimeOnlyForOperatorWithPerf pins the runtime
// dashboard entry: the surface is opt-in (PERF_ENABLED) AND operator-only, so
// the link needs both flags. Either one alone must not render it — a disabled
// dashboard would 404 and a non-operator would 403.
func TestUserMenuCarriesRuntimeOnlyForOperatorWithPerf(t *testing.T) {
	render := func(operator, perf bool) string {
		t.Helper()
		var buf bytes.Buffer
		if err := authviews.UserMenu("demo1@demo.app", "admin", nil, nil, operator, perf, false).
			Render(context.Background(), &buf); err != nil {
			t.Fatalf("render user menu (operator=%v perf=%v): %v", operator, perf, err)
		}
		return buf.String()
	}
	html := render(true, true)
	if !strings.Contains(html, `href="/debug/statsviz/"`) {
		t.Error("operator menu is missing the runtime dashboard entry")
	}
	if !strings.Contains(html, `href="/debug/pprof/"`) {
		t.Error("operator menu is missing the pprof entry")
	}
	dag, stats := strings.Index(html, `href="/dagnats/"`), strings.Index(html, `href="/debug/statsviz/"`)
	if dag < 0 || stats < 0 || stats < dag {
		t.Error("runtime stats entry is not placed after the DagNats console entry")
	}
	profiles := strings.Index(html, `href="/debug/pprof/"`)
	if profiles < stats {
		t.Error("profiles entry is not placed after the runtime stats entry")
	}
	for name, body := range map[string]string{
		"operator without the flag":  render(true, false),
		"non-operator with the flag": render(false, true),
	} {
		for _, href := range []string{`href="/debug/statsviz/"`, `href="/debug/pprof/"`} {
			if strings.Contains(body, href) {
				t.Errorf("%s is offered %s (the fence answers 403 or the route 404s)", name, href)
			}
		}
	}
}

// TestUserMenuClosesOnOutsideClick is the reported bug: the account menu is a
// <details>, which only closes when its summary is clicked again — so a click
// anywhere else left it open over the page. Datastar owns the dismissal.
func TestUserMenuClosesOnOutsideClick(t *testing.T) {
	var buf bytes.Buffer
	if err := authviews.UserMenu("demo1@demo.app", "user", nil, nil, false, false, false).
		Render(context.Background(), &buf); err != nil {
		t.Fatalf("render user menu: %v", err)
	}
	html := buf.String()
	if !strings.Contains(html, "click__outside") {
		t.Error("the account menu has no outside-click dismissal; a bare <details> stays open")
	}
	if !strings.Contains(html, "removeAttribute('open')") {
		t.Error("the dismissal does not close the details element")
	}
	// Escape is the keyboard half of the same affordance.
	if !strings.Contains(html, "Escape") {
		t.Error("the menu cannot be dismissed from the keyboard")
	}
}

// TestUserMenuCarriesNotifyOnlyForOperatorWithNotify pins the notify console
// entry: the mount answers 403 outside the operator fence (session + admin +
// ADMIN_EMAILS), and NOTIFY_ENABLED=false leaves no mount at all, so the link
// needs both the operator identity and the enabled engine.
func TestUserMenuCarriesNotifyOnlyForOperatorWithNotify(t *testing.T) {
	render := func(operator, notify bool) string {
		t.Helper()
		var buf bytes.Buffer
		if err := authviews.UserMenu("demo1@demo.app", "admin", nil, nil, operator, false, notify).
			Render(context.Background(), &buf); err != nil {
			t.Fatalf("render user menu (operator=%v notify=%v): %v", operator, notify, err)
		}
		return buf.String()
	}
	if !strings.Contains(render(true, true), `href="/notify/console/"`) {
		t.Error("operator menu is missing the notify console entry")
	}
	if strings.Contains(render(true, false), `href="/notify/console/"`) {
		t.Error("a disabled notify engine still offers /notify/console/ (the mount answers 404)")
	}
	if strings.Contains(render(false, true), `href="/notify/console/"`) {
		t.Error("a non-operator admin is offered /notify/console/ (the fence answers 403)")
	}
}
