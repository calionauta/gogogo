// Inbox page surfaces: the panel buttons, the state panel and
// the operator-only console link.
package components_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/calionauta/gogogo/features/notifications/components"
	"github.com/calionauta/gogogo/internal/ui"
)

func renderPage(ctx context.Context, t *testing.T, demo bool, data components.PageData) string {
	t.Helper()
	var buf bytes.Buffer
	if err := components.Page("ops@example.com", "admin", "dev", "abc123", demo, data).
		Render(ctx, &buf); err != nil {
		t.Fatalf("render inbox page: %v", err)
	}
	return buf.String()
}

func samplePageData() components.PageData {
	return components.PageData{
		Wired:    true,
		Channels: []components.ChannelOption{{Channel: "email", Label: "Also send by e-mail"}},
	}
}

// TestInboxOffersBothPanelSections pins the two header buttons and the seeds
// they act on. The page has a pipeline beside it (the engine, the router, the
// delivery rows), so it owes the reader both the machinery ([ State ]) and the
// technology key ([ Stack ]) — the same affordance every other module page
// carries. The panel itself is always in the DOM (the buttons only flip
// `$panelVisible`); the demo cookie decides whether it starts open.
func TestInboxOffersBothPanelSections(t *testing.T) {
	t.Parallel()
	closed := renderPage(context.Background(), t, false, samplePageData())
	for _, want := range []string{
		`data-panel-mode="state"`,
		`data-panel-mode="stack"`,
		`id="state-panel"`,
		`&#34;panelVisible&#34;:false`,
	} {
		if !strings.Contains(closed, want) {
			t.Errorf("inbox page missing %q", want)
		}
	}
	opened := renderPage(context.Background(), t, true, samplePageData())
	if !strings.Contains(opened, `&#34;panelVisible&#34;:true`) {
		t.Error("the demo cookie did not open the panel on load")
	}
}

// TestInboxStatePanelShowsThePipeline pins what the panel is FOR: who stores
// the message and what channels exist. The per-channel delivery accounting is
// the engine's console now, so a panel that promised it would lie.
func TestInboxStatePanelShowsThePipeline(t *testing.T) {
	t.Parallel()
	html := renderPage(context.Background(), t, true, samplePageData())
	for _, want := range []string{
		`id="state-panel"`,
		"Delivery pipeline",
		"wired",
		"in-app, email",
		"Turso",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("state/stack panel missing %q", want)
		}
	}
	if strings.Contains(html, "Delivery rows") {
		t.Error("the panel still claims the per-channel accounting")
	}
}

// TestInboxHeaderBadgeAndFilterTabs pins the inbox header and list surfaces:
// the unread count is a daisyUI indicator item on the Notifications title (the
// same counter language as the rail, not an "N new" word), the All/Unread tabs
// are a client-side filter bound to $notificationFilter, row actions are
// sentence case with a soft fill, and read rows offer Mark unread.
func TestInboxHeaderBadgeAndFilterTabs(t *testing.T) {
	t.Parallel()
	data := samplePageData()
	data.Unread = 2
	data.Items = []components.Item{
		{ID: "a", Subject: "Unread subject", Body: "b", When: "08 Nov", Unread: true},
		{ID: "b", Subject: "Read subject", Body: "b", When: "08 Nov", Unread: false},
	}
	html := renderPage(context.Background(), t, false, data)
	for _, want := range []string{
		`id="rail-inbox-badge"`,
		`id="rail-inbox-dot"`,
		"indicator-item badge badge-primary badge-sm tabular-nums",
		`data-text="$inboxUnread`,
		`data-signals='{"notificationFilter":"all"}'`,
		`role="tablist" aria-label="Notifications filter"`,
		`$notificationFilter = 'all'`,
		`$notificationFilter = 'unread'`,
		// Dynamic attribute values escape single quotes in rendered HTML
		// (the same &#39; normalisation as the action URLs), so pin that form.
		`data-show="$notificationFilter !== &#39;unread&#39; || true"`,
		`data-show="$notificationFilter !== &#39;unread&#39; || false"`,
		"Mark read",
		"Mark unread",
		"Mark all read",
		"All caught up.",
		"btn btn-soft btn-xs",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("inbox missing %q", want)
		}
	}
	// The old surfaces are gone: no "N new" header word and no lowercase
	// "mark read". (The shell's panel-close button legitimately keeps
	// btn-ghost; the row buttons carry btn-soft, asserted above.)
	for _, banned := range []string{
		"none new",
		">mark read<",
	} {
		if strings.Contains(html, banned) {
			t.Errorf("inbox still renders old surface %q", banned)
		}
	}

	// The rail's count is an indicator item, not a plain badge: the collapsed
	// rail hides the label it hangs off, and the count moves to the icon as a
	// dot. Both nodes ship on every page, so the inbox page pins them too.
	railCount := startTag(html, `id="rail-inbox-badge"`)
	for _, want := range []string{"indicator-item", "badge badge-primary badge-xs", "is-drawer-close:hidden"} {
		if !strings.Contains(railCount, want) {
			t.Errorf("the rail count is missing %q: %s", want, railCount)
		}
	}
	railDot := startTag(html, `id="rail-inbox-dot"`)
	for _, want := range []string{"indicator-item status status-primary", "is-drawer-open:hidden"} {
		if !strings.Contains(railDot, want) {
			t.Errorf("the collapsed rail marker is missing %q: %s", want, railDot)
		}
	}
}

// startTag returns the start tag carrying id, so an assertion can pin one
// node's attributes without matching a neighbour's classes.
func startTag(html, id string) string {
	i := strings.Index(html, id)
	if i < 0 {
		return ""
	}
	end := strings.Index(html[i:], ">")
	if end < 0 {
		return ""
	}
	return html[i : i+end]
}

// TestInboxDagNatsLinkIsOperatorOnly pins the contextual link: an operator can
// open the console to see the scheduled run, while everyone else reads the same
// sentence without a link that answers 403.
func TestInboxDagNatsLinkIsOperatorOnly(t *testing.T) {
	t.Parallel()
	plain := renderPage(context.Background(), t, false, samplePageData())
	if strings.Contains(plain, `href="/dagnats/"`) {
		t.Error("a non-operator page links to the operator console")
	}
	if !strings.Contains(plain, "DagNats&#32;<code>sleep") || strings.Contains(plain, "DagNatssleep") {
		t.Errorf("reminder hint lost the space before sleep: %s", plain)
	}
	operator := renderPage(ui.WithOperator(context.Background(), true), t, false, samplePageData())
	if !strings.Contains(operator, `href="/dagnats/"`) {
		t.Error("an operator page does not link the DagNats console")
	}
}

// TestInboxKeepsItsTitleWhenTheEngineIsOff pins the shape the browser smoke
// depends on: the patch target, its title and the count stay even when the
// engine that stores the messages is not running — an element that disappears
// is worse than one that says why it is empty.
func TestInboxKeepsItsTitleWhenTheEngineIsOff(t *testing.T) {
	t.Parallel()
	data := samplePageData()
	data.EngineDown = true
	html := renderPage(context.Background(), t, true, data)
	for _, want := range []string{`id="inbox"`, `class="ui-title"`, "indicator-item", "engine is not running"} {
		if !strings.Contains(html, want) {
			t.Errorf("engine-off inbox missing %q", want)
		}
	}
	for _, gone := range []string{`role="tablist"`, "Mark all read"} {
		if strings.Contains(html, gone) {
			t.Errorf("engine-off inbox still renders %q", gone)
		}
	}
}
