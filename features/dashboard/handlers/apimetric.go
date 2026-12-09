// API-sourced readings: the one metric kind whose fact this app does not store.
package handlers

import (
	"context"

	"github.com/calionauta/gogogo/internal/observability"
	"github.com/calionauta/gogogo/internal/recipe"
)

// SetAPIFetch wires the readings a recipe declares with `source: api`. The
// func belongs to the slice that owns the surface: the dashboard names a path
// and the owner, and learns nothing about the store behind it.
func (h *Handler) SetAPIFetch(f func(ctx context.Context, recipeID, path string) (int, bool)) {
	h.apiFetch = f
}

// apiCount reads one declared number from the slice that owns the surface. A
// missing fetcher (a trimmed build) and a failed read are both "no number":
// the reading leaves the grid rather than showing a zero.
func (h *Handler) apiCount(
	ctx context.Context, recipeID string, m recipe.Count, owner, name string,
) (int, bool) {
	if h.apiFetch == nil {
		observability.Warn(ctx, "dashboard: api metric with no fetcher",
			append(observability.WithComponent("dashboard", "core"),
				"recipe", recipeID, "metric", name)...)
		return 0, false
	}
	path := m.APIPath(owner)
	n, ok := h.apiFetch(ctx, recipeID, path)
	if !ok {
		observability.Warn(ctx, "dashboard: api metric failed",
			append(observability.WithComponent("dashboard", "core"),
				"recipe", recipeID, "metric", name, "path", path)...)
		return 0, false
	}
	return n, true
}
