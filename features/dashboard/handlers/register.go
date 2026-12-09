// The dashboard slice mounts itself through the recipe seam.
//
// Todo was converted because its handler is already built by the root for its
// own reasons; the dashboard is the opposite shape (this file is the only
// place its constructor is named), so it converts directly: the root learns
// the unit only through the generated registration.
package handlers

import (
	"context"

	"github.com/calionauta/gogogo/internal/recipe"
	"github.com/calionauta/gogogo/internal/recipe/register"
)

// Register builds the dashboard handler and hands its declaration to the seam.
// The generated registration in internal/server calls it once at boot, from
// the entry `Capability.Register` names.
func Register(reg *recipe.Registry, d register.Deps) {
	h := NewHandler(d.Cfg, d.Auth, d.Queries, d.Slots)
	// Registry + raw DB: metrics come from every provider's Declaration
	// (generic COUNT execution), so a user recipe is on the dashboard
	// with zero dashboard edits. d.SQLDB may be nil (tests).
	h.SetRegistry(reg, d.SQLDB)
	// Chat/credits counts ride their refs (filled by those Registers,
	// which run before this one in the generated order). Nil-safe: a
	// trimmed recipe simply leaves its card off.
	if d.ChatRef != nil && d.ChatRef.Count != nil {
		h.SetChatRef(d.ChatRef.Count)
	}
	if d.CreditsRef != nil && d.CreditsRef.Balance != nil {
		h.SetCreditsRef(d.CreditsRef.Balance)
	}
	if d.APIRef != nil {
		// Resolved when a page renders, not here: the slice that answers may
		// register AFTER the dashboard (the generated order is alphabetical),
		// and a nil check at boot would silently drop every api reading.
		h.SetAPIFetch(func(ctx context.Context, recipeID, path string) (int, bool) {
			if d.APIRef.Read == nil {
				return 0, false
			}
			return d.APIRef.Read(ctx, recipeID, path)
		})
	}
	reg.Add(h.Recipe())
}
