package ui

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

func TestFocusShellIsChromelessAndHasNoLoginRedirect(t *testing.T) {
	body := templ.Raw(`<div id="focus-body">Room content</div>`)
	var buf bytes.Buffer
	if err := FocusShell("Public Room", `{"room":"demo"}`, nil, body).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render FocusShell: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`<title>Public Room</title>`,
		`data-signals="{&#34;room&#34;:&#34;demo&#34;}"`,
		`id="toast-container"`,
		`id="focus-body"`,
		`bg-base-200`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("FocusShell missing %q:\n%s", want, html)
		}
	}
	for _, forbid := range []string{
		`id="app-rail"`,
		`app-dock`,
		`window.location.assign('/login`,
		`/api/session/stream`,
	} {
		if strings.Contains(html, forbid) {
			t.Errorf("FocusShell unexpectedly rendered %q:\n%s", forbid, html)
		}
	}
}
