package installer

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/calionauta/gogogo/internal/capabilities"
)

// optionalServantTree holds the real wiring markers for analytics and graph so
// the trim can be asserted on the shapes of the files it edits.
func optionalServantTree(t *testing.T) string {
	t.Helper()
	root := demoTree(t)
	writeAnalyticsServantFixture(t, root)
	writeGraphServantFixture(t, root)
	return root
}

func writeAnalyticsServantFixture(t *testing.T, root string) {
	t.Helper()
	writeFile(t, filepath.Join(root, "internal/analytics/analytics.go"), "package analytics\n")
	writeFile(t, filepath.Join(root, "internal/server/analytics.go"), `package server

func mountAnalytics(r *Router, a any, cfg any, bus any) {
	_ = r
}
`)
	writeFile(t, filepath.Join(root, "internal/server/analytics_boot_test.go"), "package server\n")
	writeFile(t, filepath.Join(root, "internal/server/chi.go"), `package server

func boot() {
	mountConsoleProxy(mux, a, cfg)
	mountNotify(mux, a, cfg, notifyMount)
	mountGraph(mux, a, cfg)
	perfH := bootPerf(mux, a, cfg, &shutdown)
	mountAnalytics(r, a, deps.Cfg, r.events)
	mountHome(r, a)
}
`)
	writeFile(t, filepath.Join(root, "internal/server/event_sinks.go"), `package server

import (
	"log/slog"

	"github.com/calionauta/gogogo/internal/analytics"
)

func bootEventSinks(cfg *config.Config, bus *events.Bus) {
	if cfg.Events.WebhookURL != "" {
		bus.AddSink(webhookSink{})
	}
	if provider := analyticsProvider(cfg); analytics.Enabled(provider) {
		bus.AddSink(analytics.Sink{Provider: provider})
		slog.Info("server: analytics provider wired", "provider", cfg.Events.AnalyticsProvider)
	}
}

// analyticsProvider builds the configured provider once, so the sink and the
// UI beacon cannot disagree about whether analytics is on.
func analyticsProvider(cfg *config.Config) analytics.Provider {
	if !analytics.EnabledFromConfig(cfg) {
		return analytics.ProviderNone
	}
	return analytics.Provider(cfg.Events.AnalyticsProvider)
}
`)
	writeFile(t, filepath.Join(root, "internal/server/operator.go"), `package server

import (
	"net/http"

	"github.com/calionauta/gogogo/internal/analytics"
)

func chain(next http.Handler) http.Handler {
	next = analyticsPageMiddleware(analytics.Enabled(analyticsProvider(cfg)))(next)
	return next
}

// analyticsPageMiddleware seeds ui.WithAnalytics on page navigations.
func analyticsPageMiddleware(enabled bool) func(http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		if !enabled {
			return h
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r) })
	}
}
`)
	writeFile(t, filepath.Join(root, "internal/server/interaction_test.go"), `package server

import (
	"testing"

	"github.com/calionauta/gogogo/config"
)

func TestMountAnalyticsOnlyWhenAProviderIsConfigured(t *testing.T) {
	_ = config.Load()
}

func TestCaptureUIEventValidatesAndAttributes(t *testing.T) {
	_ = config.Load()
}

func TestAPIShape(t *testing.T) {}
`)
}

func writeGraphServantFixture(t *testing.T, root string) {
	t.Helper()
	writeFile(t, filepath.Join(root, "internal/graph/graph.go"), "package graph\n")
	writeFile(t, filepath.Join(root, "features/graph/x.go"), "package graph\n")
	writeFile(t, filepath.Join(root, "internal/server/mount_graph.go"), `package server

func mountGraph(r *Router, a any, cfg any) {
	wireGraphDagnats(r)
	attachGraphPresence(r)
}
`)
	writeFile(t, filepath.Join(root, "internal/server/mount_graph_presence.go"), "package server\n")
	writeFile(t, filepath.Join(root, "internal/server/mount_graph_dagnats.go"), "package server\n")
	writeFile(t, filepath.Join(root, "internal/ui/modules.go"), `package ui

var Modules = []Module{
	{ID: "dashboard", Title: "Dashboard", URL: "/"},
	{ID: "graph", Title: "Graph", Icon: "material-symbols:share", URL: "/graph", MenuOnly: true},
}
`)
	writeFile(t, filepath.Join(root, "internal/ui/modules_test.go"), `package ui

var menuOnlyAudience = map[string][]string{
	"dashboard": {"user", "admin"},
	"graph":           {"user", "admin"},
}
`)
	writeFile(t, filepath.Join(root, "internal/server/pages_contract_test.go"), `package server

var pageContracts = []pageContract{
	{name: "dashboard", route: "/", must: []string{"Dashboard"}},
	{name: "graph", route: "/graph", must: []string{"System panorama"}},
}
`)
	writeFile(t, filepath.Join(root, "internal/rbac/casbin/policy.csv"), `# core
p, user, /todo, .
# `+"`gogogo new`"+`: graph (page + probe; add a row per route as it grows)
p, user, /graph, .*
p, user, /api/graph/ping, .*
p, user, /api/graph/panorama, .*
p, user, /static/graph, .*
p, user, /static/graph/*, .*
p, user, /api/graph/dagnats, .*
p, user, /api/graph/presence, .*
# UI analytics beacon (mounted only when ANALYTICS_PROVIDER is configured).
p, user, /api/analytics, POST
`)
	writeFile(t, filepath.Join(root, "features/authviews/controls.templ"), `package authviews

templ controls(userRole string) {
	<ul>
		<li><a href="/">Dashboard</a></li>
		<!-- trim:graph removes this entry (graph is a Servant: its entry point is the account menu, not the rail;
		     the policy grants user+, so a viewer would only 403) -->
		if userRole != "viewer" {
			<li>
				<a href="/graph" class="flex items-center gap-2">
					@icon.Icon("material-symbols:share", "app-menu-icon")
					Graph
				</a>
			</li>
		}
		<!-- trim:config-view removes these entries (admin surfaces; the routes go with the units) -->
		if userRole == "admin" {
			<li>Admin</li>
		}
	</ul>
}
`)
	writeFile(t, filepath.Join(root, "features/authviews/controls_test.go"), `package authviews

import "testing"

// TestUserMenuCarriesDashboardAndGraph pins the rail entries a signed-in user sees.
func TestUserMenuCarriesDashboardAndGraph(t *testing.T) {
	if !strings.Contains(render(), "/graph") {
		t.Fatal("missing graph")
	}
}

func TestKeepDashboard(t *testing.T) {}
`)
}

func TestOptionalServantsDroppable(t *testing.T) {
	byID := capabilities.ByID()
	for _, id := range []string{"analytics", "graph"} {
		u := findUnit(t, id)
		for _, capID := range u.caps() {
			c, ok := byID[capID]
			if !ok || !c.Droppable {
				t.Errorf("%s: capability %s must be marked Droppable in the registry", id, capID)
			}
		}
	}
	for _, id := range []string{"license", "cloudcfg", "notify", "events", "recipestate"} {
		c, ok := byID[id]
		if !ok {
			t.Fatalf("capability %q missing from registry", id)
		}
		if c.Droppable {
			t.Errorf("%s must not be marked Droppable (core or manual removal)", id)
		}
	}

	// Unknown id names the available ids, including the newly droppable ones.
	root := demoTree(t)
	err := applyWithoutSelection(&scaffoldPlan{Shape: "full"}, options{dir: root, without: "not-a-unit"})
	if err == nil || !strings.Contains(err.Error(), "available:") ||
		!strings.Contains(err.Error(), "analytics") || !strings.Contains(err.Error(), "graph") {
		t.Fatalf("unknown --without error must list available ids, got %v", err)
	}

	// Analytics: a surviving importer refuses and names itself.
	root2 := demoTree(t)
	writeFile(t, filepath.Join(root2, "internal/analytics/x.go"), "package analytics\n")
	writeFile(t, filepath.Join(root2, "features/custom/a.go"),
		"package custom\n\nimport \"example.com/fixture/internal/analytics\"\n\nvar _ = analytics.ProviderNone\n")
	err = applyWithoutSelection(&scaffoldPlan{Shape: "full"}, options{dir: root2, without: "analytics"})
	if err == nil || !strings.Contains(err.Error(), "features/custom/a.go") {
		t.Fatalf("analytics trim must refuse naming features/custom/a.go, got %v", err)
	}

	// Graph: the repository's own wiring is droppable on shapes that prune
	// cmd/gui (web/api/desktop/mobile) and refused on full/gui with the
	// importer named.
	for _, shape := range []string{"web", "api", "desktop", "mobile"} {
		p := scaffoldPlan{Shape: shape}
		if serr := applyWithoutSelection(&p, options{dir: repoRoot(t), without: "analytics,graph"}); serr != nil {
			t.Errorf("shape %s: --without analytics,graph failed: %v", shape, serr)
		}
		if len(p.Without) != 2 || p.Without[0] != "analytics" || p.Without[1] != "graph" {
			t.Errorf("shape %s: Without = %v, want [analytics graph]", shape, p.Without)
		}
	}
	pFull := scaffoldPlan{Shape: "full"}
	err = applyWithoutSelection(&pFull, options{dir: repoRoot(t), without: "graph"})
	if err == nil || !strings.Contains(err.Error(), "cmd/gui/views.go") {
		t.Fatalf("full shape graph trim must refuse naming cmd/gui/views.go, got %v", err)
	}

	assertOptionalServantsTrimmed(t)
}

func assertOptionalServantsTrimmed(t *testing.T) {
	t.Helper()
	// Wiring removal: dirs, owned files, markers, policy rows and tests follow.
	root4 := optionalServantTree(t)
	p := scaffoldPlan{Shape: "full", Keep: []keptUnit{
		{ID: "analytics", Kind: "servant", Droppable: true},
		{ID: "graph", Kind: "servant", Droppable: true},
		{ID: "auth", Kind: "core"},
	}}
	if err := applyWithoutSelection(&p, options{dir: root4, without: "analytics,graph"}); err != nil {
		t.Fatalf("applyWithoutSelection: %v", err)
	}
	if err := pruneWithoutUnits(options{dir: root4}, p.Without, nil); err != nil {
		t.Fatalf("pruneWithoutUnits: %v", err)
	}
	for _, gone := range []string{
		"internal/analytics", "features/graph", "internal/graph",
		"internal/server/analytics.go", "internal/server/analytics_boot_test.go",
		"internal/server/mount_graph.go", "internal/server/mount_graph_presence.go",
		"internal/server/mount_graph_dagnats.go",
	} {
		if _, statErr := os.Stat(filepath.Join(root4, filepath.FromSlash(gone))); statErr == nil {
			t.Errorf("%s still exists after trim", gone)
		}
	}
	checks := map[string][]string{
		"internal/server/chi.go":         {"mountAnalytics", "mountGraph"},
		"internal/server/event_sinks.go": {"analyticsProvider", "internal/analytics", "analytics.Enabled"},
		"internal/server/operator.go":    {"analyticsPageMiddleware", "internal/analytics"},
		"internal/server/interaction_test.go": {
			"TestMountAnalyticsOnlyWhenAProviderIsConfigured",
			"TestCaptureUIEventValidatesAndAttributes", "github.com/calionauta/gogogo/config",
		},
		"internal/ui/modules.go":                 {"graph"},
		"internal/ui/modules_test.go":            {`"graph":`},
		"internal/server/pages_contract_test.go": {`name: "graph"`},
		"features/authviews/controls.templ":      {`/graph`, "trim:graph"},
		"features/authviews/controls_test.go":    {"TestUserMenuCarriesDashboardAndGraph"},
		"internal/rbac/casbin/policy.csv":        {"/api/analytics", "/graph", "/static/graph"},
	}
	for path, absent := range checks {
		raw, rerr := os.ReadFile(filepath.Join(root4, filepath.FromSlash(path)))
		if rerr != nil {
			t.Fatalf("read %s: %v", path, rerr)
		}
		for _, bad := range absent {
			if strings.Contains(string(raw), bad) {
				t.Errorf("%s still contains %q after trim:\n%s", path, bad, raw)
			}
		}
	}
	// What must stay kept the trim honest.
	eventSinks, _ := os.ReadFile(filepath.Join(root4, "internal/server/event_sinks.go"))
	if !strings.Contains(string(eventSinks), "WebhookURL") || !strings.Contains(string(eventSinks), "bootEventSinks") {
		t.Errorf("event_sinks lost kept wiring:\n%s", eventSinks)
	}
	controls, _ := os.ReadFile(filepath.Join(root4, "features/authviews/controls.templ"))
	if !strings.Contains(string(controls), "trim:config-view") || !strings.Contains(string(controls), `href="/"`) {
		t.Errorf("controls.templ lost kept entries:\n%s", controls)
	}
	interaction, _ := os.ReadFile(filepath.Join(root4, "internal/server/interaction_test.go"))
	if !strings.Contains(string(interaction), "TestAPIShape") {
		t.Errorf("interaction_test.go lost the kept tests:\n%s", interaction)
	}
	policy, _ := os.ReadFile(filepath.Join(root4, "internal/rbac/casbin/policy.csv"))
	if !strings.Contains(string(policy), "p, user, /todo, .") {
		t.Errorf("policy.csv lost unrelated rows:\n%s", policy)
	}
}

func TestWithoutAdviseAndPlanDroppability(t *testing.T) {
	doc := buildAdviseFull("", "", "", true)
	found := map[string]adviseCap{}
	for _, c := range doc.Capabilities {
		found[c.ID] = c
	}
	for _, id := range []string{"analytics", "graph"} {
		c, ok := found[id]
		if !ok {
			t.Fatalf("advise is missing %s", id)
		}
		if !c.Droppable || !strings.Contains(c.Remove, "--without "+id) {
			t.Errorf("advise %s: Droppable=%v Remove=%q, want droppable with --without %s", id, c.Droppable, c.Remove, id)
		}
	}
	if c := found["license"]; c.Droppable || !strings.Contains(c.Remove, "core — never removed") {
		t.Errorf("advise license: Droppable=%v Remove=%q, want core never removed", c.Droppable, c.Remove)
	}
	if c := found["notify"]; c.Droppable || strings.Contains(c.Remove, "--without") {
		t.Errorf("advise notify: must stay manual, got Droppable=%v Remove=%q", c.Droppable, c.Remove)
	}

	root := demoTree(t)
	p := buildPlan("my-app", "acme", root, "web", true)
	var kept map[string]keptUnit
	for _, u := range p.Keep {
		if u.ID == "analytics" || u.ID == "graph" {
			if !u.Droppable {
				t.Errorf("plan keptUnit %s must carry droppable:true", u.ID)
			}
			if kept == nil {
				kept = map[string]keptUnit{}
			}
			kept[u.ID] = u
		}
		if u.ID == "license" || u.ID == "cloudcfg" {
			if u.Droppable {
				t.Errorf("plan keptUnit %s must not be droppable", u.ID)
			}
		}
	}
	if len(kept) != 2 {
		t.Fatalf("plan dropped %s before --without: %+v", "analytics/graph", p.Keep)
	}
	var buf bytes.Buffer
	printPlanText(&buf, p)
	if !strings.Contains(buf.String(), "optional units (--without):") ||
		!strings.Contains(buf.String(), "analytics") || !strings.Contains(buf.String(), "graph") ||
		!strings.Contains(buf.String(), "core is never removed") {
		t.Errorf("plan text must name core vs optional/droppable units:\n%s", buf.String())
	}
	if err := applyWithoutSelection(&p, options{dir: root, without: "analytics,graph"}); err != nil {
		t.Fatalf("applyWithoutSelection: %v", err)
	}
	for _, u := range p.Keep {
		if u.ID == "analytics" || u.ID == "graph" {
			t.Errorf("plan still keeps %s after --without", u.ID)
		}
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"droppable":true`) {
		t.Errorf("plan JSON must carry droppable:true for remaining optional units: %s", raw)
	}
	buf.Reset()
	printPlanText(&buf, p)
	if !strings.Contains(buf.String(), "without:") || !strings.Contains(buf.String(), "analytics, graph") {
		t.Errorf("plan text after trim must list the dropped ids:\n%s", buf.String())
	}
}
