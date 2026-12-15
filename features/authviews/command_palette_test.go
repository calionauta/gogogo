// Command palette render contract: the dialog, the entries it is handed, and
// the guest login routing. Role visibility is derived by the shell from
// ui.Visible and pinned in internal/ui/visibility_policy_test.go.
package authviews_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/calionauta/gogogo/features/authviews"
)

func TestCommandPaletteRendersCommandsAndGuestRouting(t *testing.T) {
	render := func(guest bool, entries []authviews.PaletteEntry) string {
		t.Helper()
		var buf bytes.Buffer
		if err := authviews.CommandPalette(guest, entries).Render(context.Background(), &buf); err != nil {
			t.Fatalf("render palette: %v", err)
		}
		return buf.String()
	}
	entries := []authviews.PaletteEntry{
		{Label: "Todo", URL: "/todo", Hint: "Collab"},
		{Label: "Config", URL: "/config", Hint: "Operator"},
	}

	admin := render(false, entries)
	for _, want := range []string{
		`id="command-palette"`,
		`data-on:keydown__window`,
		`id="command-palette-list"`,
		`role="combobox"`,
		`id="command-palette-input"`,
		`<label class="input`,
		`>esc</kbd>`,
		`⌘</kbd>`,
		`>K</kbd>`,
		`data-command`,
		`href="/todo"`,
		`href="/config"`,
	} {
		if !strings.Contains(admin, want) {
			t.Errorf("admin palette missing %q", want)
		}
	}

	// Guests never reach app paths directly (RBAC denies anonymous with 403),
	// so every guest link must route through login with next preserved.
	guest := render(true, entries)
	for _, want := range []string{
		`href="/login?next=/todo"`,
		`href="/login?next=/config"`,
	} {
		if !strings.Contains(guest, want) {
			t.Errorf("guest palette missing %q (would 403 on the app path)", want)
		}
	}
	for _, banned := range []string{`href="/todo"`, `href="/config"`} {
		if strings.Contains(guest, banned) {
			t.Errorf("guest palette leaks direct app link %q (anonymous 403s)", banned)
		}
	}
}
