// Dashboard contract tests for the api-sourced readings.
package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/calionauta/gogogo/internal/recipe"
)

// An api reading names a fact this app does not store, so the dashboard asks
// the slice that owns the surface instead of querying. A failed read and a
// missing fetcher (a trimmed build) both leave the reading off the grid: the
// number is either produced by its owner or it is not a number.
func TestDashboardRendersAPIDeclaredReading(t *testing.T) {
	requireTodoDemo(t)
	f := newFixture(t)
	cookie := f.signup(t, "api-metric@example.com")
	owner := f.ownerOf(t, cookie)

	reg := &recipe.Registry{}
	reg.Add(&stubProvider{id: "todo", metrics: []recipe.Metric{{
		Label: "Feed", Source: recipe.CountSourceAPI, URL: "/v1/probe?owner={owner}",
	}}})
	f.h.SetRegistry(reg, f.sqlDB)

	get := func() string {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/dashboard", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		f.r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /dashboard = %d, want 200", rec.Code)
		}
		return rec.Body.String()
	}

	// The owner could not answer: the label must be gone, not rendered as 0.
	f.h.SetAPIFetch(func(context.Context, string, string) (int, bool) { return 0, false })
	if body := get(); strings.Contains(body, "Feed") {
		t.Fatalf("a failed api reading rendered anyway: %s", head(body))
	}

	// The owner answers: the number renders, and the dashboard asked for the
	// right slice with the owner already substituted into the path.
	var askedRecipe, askedPath string
	f.h.SetAPIFetch(func(_ context.Context, recipeID, path string) (int, bool) {
		askedRecipe, askedPath = recipeID, path
		return 9, true
	})
	if body := get(); !strings.Contains(body, "Feed") || !strings.Contains(body, "9") {
		t.Fatalf("api reading missing from the dashboard: %s", head(body))
	}
	if askedRecipe != "todo" {
		t.Fatalf("fetcher asked for recipe %q, want todo", askedRecipe)
	}
	if want := "/v1/probe?owner=" + owner; askedPath != want {
		t.Fatalf("fetcher asked for %q, want %q", askedPath, want)
	}
}

// head is what a failing assertion prints: the first lines carry the grid.
func head(body string) string { return body[:min(300, len(body))] }
