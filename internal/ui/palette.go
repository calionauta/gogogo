package ui

import (
	"github.com/calionauta/gogogo/features/authviews"
	"github.com/calionauta/gogogo/internal/rbac"
)

// PaletteEntries is what the command palette (Ctrl/Cmd+K) offers: every
// destination the sidebar shows for the role, plus the admin-only Config
// surface. Derived from Visible so a trimmed module drops its palette link with
// its sidebar row, and a role never sees a link its policy denies
// (visibility_policy_test.go pins both).
func PaletteEntries(role string) []authviews.PaletteEntry {
	out := make([]authviews.PaletteEntry, 0, len(Modules))
	for _, m := range Visible(role) {
		if m.Pinned {
			continue // Inbox/Dashboard are stable rail destinations, not jumps
		}
		out = append(out, authviews.PaletteEntry{Label: m.Title, URL: m.URL, Hint: m.Group})
	}
	if rbac.IsAdmin(role) {
		out = append(out, authviews.PaletteEntry{Label: "Config", URL: "/config", Hint: "Operator"})
	}
	return out
}
