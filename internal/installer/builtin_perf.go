// Installer engine: the opt-in diagnostics built-in unit.
//
// perf is the unit the opt-in class used to carry: offered by the old scaffold,
// dropped
// unless the user names it. The trim removes the package, the mount, the menu
// and the dependency; pprof rides the same unit and is stdlib, so nothing
// replaces it on the drop side.
package installer

const (
	serverOperatorFile = "internal/server/operator.go"
	serverConfigFile   = "config/config.go"
	rbacPolicyFile     = "internal/rbac/casbin/policy.csv"
	rbacIntentFile     = "internal/rbac/policy_intent.go"
	shellTemplFile     = "internal/ui/shell.templ"
	controlsTemplFile  = "features/authviews/controls.templ"
	controlsTestFile   = "features/authviews/controls_test.go"
	assetTestFile      = "features/todo/components/asset_fingerprint_test.go"
	registryPerfFile   = "internal/capabilities/registry_perf.go"
	menuCallSeven      = ", false, false, false)"
	menuCallSix        = ", false, false)"
)

var perfBuiltinUnit = []builtinUnit{
	{
		id:         unitPerf,
		goModDrops: []string{"github.com/arl/statsviz"},
		extraDrops: []fileDrop{
			{
				path: chiGoFile,
				substrs: []string{
					"perfH := bootPerf(mux, a, cfg, &shutdown)",
					"closePerf(perfH)",
				},
			},
			{
				path:    serverConfigFile,
				substrs: []string{`envBool("PERF_ENABLED", dev),`},
			},
			{
				// The chain is one statement per layer: the perf line goes with
				// the helper the strip below deletes, so the tree still compiles.
				path:    serverOperatorFile,
				substrs: []string{"next = perfPageMiddleware(cfg)(next)"},
			},
			{
				path:    rbacPolicyFile,
				substrs: []string{"/debug/statsviz", "/debug/pprof"},
			},
			{
				path:    rbacIntentFile,
				substrs: []string{"/debug/statsviz", "/debug/pprof"},
			},
			{
				// The server's escape-hatch test pins the set of MountInfra
				// owners exactly: the unit's row goes with its call site.
				path:    "internal/server/mount_infra_test.go",
				substrs: []string{`"perf":`},
			},
		},
		extraStrips: []fileStrip{
			{
				path: serverOperatorFile,
				rules: []stripRule{{
					startMarker:       "// perfPageMiddleware seeds",
					endIsClosingBrace: true,
					endBrace:          "}",
				}},
			},
			{
				path: "config/types.go",
				rules: []stripRule{{
					startMarker: "// PerfEnabled mounts",
					endMarker:   "PerfEnabled bool",
				}},
			},
			{
				path: controlsTemplFile,
				rules: []stripRule{
					{
						startMarker: "// on role alone would be a link that always answers 403. `perf` is the",
						endMarker:   "// is offered only next to `operator`, never on its own.",
					},
					{
						startMarker:       "if operator && perf {",
						endIsClosingBrace: true,
						endBrace:          "\t\t\t\t}",
					},
				},
			},
			{
				path: controlsTestFile,
				rules: []stripRule{{
					startMarker:       "// TestUserMenuCarriesRuntimeOnlyForOperatorWithPerf",
					endIsClosingBrace: true,
					endBrace:          "}",
				}},
			},
			{
				path: "config/config_test.go",
				rules: []stripRule{{
					startMarker:       "// TestPerfDefaultsByEnvironment",
					endIsClosingBrace: true,
					endBrace:          "}",
				}},
			},
			{
				path: "internal/capabilities/capabilities_test.go",
				rules: []stripRule{{
					// The test was renamed when the semantics inverted: it now pins
					// that perf always ships behind its runtime switch, so trimming
					// the unit removes the test that argues for the unit's absence.
					startMarker:       "// TestPerfIsAlwaysShipped keeps the opt-in semantics inverted",
					endIsClosingBrace: true,
					endBrace:          "}",
				}},
			},
			{
				path: registryPerfFile,
				rules: []stripRule{{
					startMarker:       "// perf is the opt-in diagnostics unit",
					endIsClosingBrace: true,
					endBrace:          "\t},",
				}},
			},
		},
		replaces: []fileReplace{
			{
				path:        shellTemplFile,
				matchSubstr: ", Perf(ctx), Notify(ctx))",
				old:         ", Perf(ctx)",
				newStr:      "",
			},
			{
				path:        controlsTemplFile,
				matchSubstr: "operator, perf, notify bool",
				old:         "operator, perf, notify bool",
				newStr:      "operator, notify bool",
			},
			{
				path:        controlsTestFile,
				matchSubstr: menuCallSeven,
				old:         menuCallSeven,
				newStr:      menuCallSix,
			},
			{
				path:        controlsTestFile,
				matchSubstr: ", operator, false, false)",
				old:         ", operator, false, false)",
				newStr:      ", operator, false)",
			},
			{
				path:        controlsTestFile,
				matchSubstr: ", operator, false, notify)",
				old:         ", operator, false, notify)",
				newStr:      ", operator, notify)",
			},
			{
				path:        assetTestFile,
				matchSubstr: menuCallSeven,
				old:         menuCallSeven,
				newStr:      menuCallSix,
			},
		},
	},
}
