// Installer engine: the optional servant units safe to trim with --without.
//
// analytics and graph are servants whose wiring is small and whose imports do
// not spread into core contracts. notify, events, recipestate and the
// license/cloudcfg cores are deliberately not offered: their removal is a manual
// refactor, documented on each capability's Reason/Note.
package installer

var servantBuiltinUnits = []builtinUnit{
	{
		id: unitAnalytics,
		extraDrops: []fileDrop{
			{
				path:    chiGoFile,
				substrs: []string{"mountAnalytics(r, a, deps.Cfg, r.events)"},
			},
			{
				path: "internal/server/event_sinks.go",
				substrs: []string{
					`"github.com/calionauta/gogogo/internal/analytics"`,
				},
			},
			{
				path: serverOperatorFile,
				substrs: []string{
					`"github.com/calionauta/gogogo/internal/analytics"`,
					"next = analyticsPageMiddleware(analytics.Enabled(analyticsProvider(cfg)))(next)",
				},
			},
			{
				path: rbacPolicyFile,
				substrs: []string{
					"# UI analytics beacon (mounted only when ANALYTICS_PROVIDER is configured).",
					"p, user, /api/analytics, POST",
				},
			},
			{
				path:    "internal/server/interaction_test.go",
				substrs: []string{`"github.com/calionauta/gogogo/config"`},
			},
		},
		extraStrips: []fileStrip{
			{
				path: "internal/server/event_sinks.go",
				rules: []stripRule{
					{
						startMarker:       "if provider := analyticsProvider(cfg); analytics.Enabled(provider) {",
						endIsClosingBrace: true,
						endBrace:          "\t}",
					},
					{
						startMarker:       "// analyticsProvider builds the configured provider once",
						endIsClosingBrace: true,
						endBrace:          "}",
					},
				},
			},
			{
				path: serverOperatorFile,
				rules: []stripRule{{
					startMarker:       "// analyticsPageMiddleware seeds ui.WithAnalytics on page navigations.",
					endIsClosingBrace: true,
					endBrace:          "}",
				}},
			},
			{
				path: "internal/server/interaction_test.go",
				rules: []stripRule{
					{
						startMarker:       "func TestMountAnalyticsOnlyWhenAProviderIsConfigured(t *testing.T) {",
						endIsClosingBrace: true,
						endBrace:          "}",
					},
					{
						startMarker:       "func TestCaptureUIEventValidatesAndAttributes(t *testing.T) {",
						endIsClosingBrace: true,
						endBrace:          "}",
					},
				},
			},
		},
	},
	{
		id: unitGraph,
		extraDrops: []fileDrop{
			{
				path:    chiGoFile,
				substrs: []string{"mountGraph(mux, a, cfg)"},
			},
			{
				path:    "internal/ui/modules.go",
				substrs: []string{`{ID: "graph", Title: "Graph", Icon: "material-symbols:share", URL: "/graph", MenuOnly: true},`},
			},
			{
				path:    "internal/ui/modules_test.go",
				substrs: []string{`"graph":           {"user", "admin"},`},
			},
			{
				path:    "internal/server/pages_contract_test.go",
				substrs: []string{`{name: "graph", route: "/graph", must: []string{"System panorama"}},`},
			},
			{
				path: rbacPolicyFile,
				substrs: []string{
					"# `gogogo new`: graph (page + probe; add a row per route as it grows)",
					"p, user, /graph, .*",
					"p, user, /api/graph/",
					"p, user, /static/graph",
				},
			},
		},
		extraStrips: []fileStrip{
			{
				path: "features/authviews/controls.templ",
				rules: []stripRule{{
					startMarker:       "<!-- trim:graph removes this entry",
					endIsClosingBrace: true,
					endBrace:          "\t\t\t\t}",
				}},
			},
			{
				path: "features/authviews/controls_test.go",
				rules: []stripRule{{
					startMarker:       "// TestUserMenuCarriesDashboardAndGraph pins",
					endIsClosingBrace: true,
					endBrace:          "}",
				}},
			},
		},
	},
}
