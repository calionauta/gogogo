// Installer engine: the DagNats built-in unit (data only)
//
// Split from builtin_units.go because it is by far the largest unit: the
// flat stack embeds onboarding-adjacent wiring in the composition root, so
// trimming the engine edits the boot block, the mount helper, the route
// lines and the import. One unit one file keeps that readable, and the
// file-sizes gate is right to insist on the split.

package installer

var dagNatsBuiltinUnit = []builtinUnit{
	{
		id: unitDagnats,
		extraDrops: []fileDrop{
			{
				path: chiGoFile,
				substrs: []string{
					"mountOnboarding(mux, onboardingH)",
					// The engine package is gone with the unit: its import
					// goes too. The import lives in onboarding.go, not chi.go,
					// and that file is now declared as owned by the dagnats
					// capability — so it leaves whole and the import needs no
					// line drop here.
				},
			},
			{
				// Only the DagNats adapter inside the graph mount leaves; the
				// graph page stays mounted and degrades to defs-only.
				path:    mountGraphFile,
				substrs: []string{"wireGraphDagnats(h, cfg)"},
			},
		},
		// NOTE: no replaces needed. The mount-after-composition pattern keeps
		// buildChiMux's signature stable, so neither the signature line, the
		// call site, nor the composition test names the onboarding handler.
		// (If a future optional surface adds a buildChiMux parameter again,
		// prefer extending the mount pattern over reintroducing replaces.)
		extraStrips: []fileStrip{
			{
				// The "Run durable workflow" entry button in the todo layout: the
				// only /api/onboarding refs in any kept template. Without the
				// engine each would be a dead button firing a dead endpoint,
				// so both go with the unit. The gated panels/tabs/hints around
				// them stay, mirroring runtime-disabled (DAGNATS_ENABLED=false
				// renders the same pages without the engine) — the trim only
				// removes what can actually fire.
				path: "features/todo/components/state_panel.templ",
				rules: []stripRule{
					{
						startMarker: "<!-- trim:dagnats removes this entry button",
						endMarker:   "</button>",
					},
				},
			},
			{
				// The helpers live in internal/server/onboarding.go, not in the
				// composition root: they were split out of chi.go, taking their
				// markers with them. These rules used to inherit the chiGoFile
				// path and matched nothing, which is exactly the drift the
				// declaration test now catches. The third rule below still targets
				// chiGoFile: the CALL block stayed in the composition root.
				path: "internal/server/onboarding.go",
				rules: []stripRule{
					{
						startMarker:       "// mountOnboarding registers the onboarding routes",
						endIsClosingBrace: true,
						endBrace:          "}",
						// Anchor on a function header no unit trims, using the WHOLE line
						// (findAnchor compares exact lines). The marker must survive both
						// the dagnats and the goakt trim, which remove the helpers around
						// it; an anchor inside a removable span disappears with it.
						addBefore: "func srvHandler(mux http.Handler) *http.Server {",
					},
					{
						// The whole bootstrap helper: nothing calls it once
						// the call block below is dropped, and dead code that
						// does not compile still breaks the build.
						startMarker:       "// bootOnboarding wires the DagNats onboarding slice",
						endIsClosingBrace: true,
						endBrace:          "}",
						// Top-level anchor that survives every trim (see the mountOnboarding
						// rule). Whole line: findAnchor compares exact lines.
						addBefore: "func srvHandler(mux http.Handler) *http.Server {",
					},
					{
						// One contiguous block: the call and the hook append.
						// The start marker is the call line itself (not the
						// comment above it) so the rule also matches minimal
						// fixtures that only carry the wiring lines. The
						// comment describing the block goes with it, or the
						// trim leaves prose about absent code.
						//
						// The call stayed in the composition root when the
						// helpers moved, so this rule names chi.go explicitly
						// rather than inheriting the group's onboarding.go.
						path:        chiGoFile,
						startMarker: "onboardingH, onbShutdown := bootOnboarding(",
						endMarker:   "shutdown = append(shutdown, onbShutdown...)",
						// Re-inserted just below the shutdown-hook declaration, which is
						addAfter: "\tshutdown := []func(){chiQ.Close}",
						alsoDeleteContains: []string{
							"// Onboarding wires before the actor boot",
						},
					},
				},
			},
		},
		mainStrips: []stripRule{
			{
				startMarker: "startDagNats(lifecycleCtx, cfg, stack.TodoHandler, stack.NotificationsHandler)",
				endMarker:   "defer shutdownDagNats()",
				addAfter:    mainCallsAnchor,
				// The lifecycle context exists ONLY to bound DagNats boot work,
				// so removing the engine leaves its declaration unused and the
				// build fails on `declared and not used: lifecycleCtx`. Drop the
				// declaration, its defer, and the comment block that documents
				// them — otherwise the trim leaves an orphaned three-line comment
				// explaining a variable that no longer exists.
				alsoDeleteContains: []string{
					"// DagNats owns the embedded NATS on :4222 and must boot before",
					"// startNATS so the realtime broadcaster can attach to it. It's always",
					"// compiled; when DAGNATS_ENABLED=false it no-ops.",
				},
			},
			{
				startMarker: "startNotify(lifecycleCtx, cfg, stack.Notify)",
				endMarker:   "defer stopNotify()",
				addAfter:    mainCallsAnchor,
				alsoDeleteContains: []string{
					"// notify is a dagnats PROGRAM on the engine above, served at /notify. Its",
					"// defer is registered AFTER the engine's so it runs FIRST: the program",
					"// drains before the engine it is attached to disappears.",
				},
			},
		},
		goModDrops: []string{"github.com/danmestas/dagnats", "github.com/danmestas/notify"},
	},
}
