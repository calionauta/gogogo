// Installer engine: unit ids, capability map, builtin extension index
package installer

// Unit ids, the capability map and the per-unit builtin extension index. Split out of
// manifest.go so the data and the machinery that applies it can be read
// separately.

import (
	"slices"

	"github.com/calionauta/gogogo/internal/capabilities"
)

// Unit ids offered by the installer. Most map 1:1 to a capability;
// whiteboard covers whiteboard+collab+notes (the only honest shape:
// notes is the second collab consumer, so collab cannot trim alone).
// Preset name consts. The presets themselves are retired with the trim
// operation; the names survive only as advise match keywords.
const (
	presetMinimal  = "minimal"
	unitDagnats    = "dagnats"
	unitGoAkt      = "goakt"
	unitWhiteboard = "whiteboard"
	unitConfigView = "config-view"
	unitCredits    = "credits"
	unitSounds     = "sounds"
	unitGenUI      = "genui"
	unitReview     = "review"
	unitSearch     = "search"
	unitPerf       = "perf"
	unitAnalytics  = "analytics"
	unitGraph      = "graph"
	unitCrudwire   = "crudwire"
)

// unitCaps maps installer units to registry capability ids.
var unitCaps = map[string][]string{
	unitDagnats:    {"dagnats"},
	unitGoAkt:      {"goakt", recipeRoom},
	unitWhiteboard: {"whiteboard", "collab", recipeNotes},
	unitConfigView: {"config-view"},
	unitCredits:    {"credits"},
	unitSounds:     {"sounds"},
	unitGenUI:      {"genui", recipeChat},
	// Bundle rationale mirrors whiteboard+collab: genkit is the review
	// loop's only consumer, so one unit is the honest shape. genkit owns
	// no dirs (external dep); trimming the unit plus `go mod tidy`
	// drops it from the build.
	unitReview:    {"review", "genkit"},
	unitPerf:      {"perf"},
	unitAnalytics: {"analytics"},
	unitGraph:     {"graph"},
	// crudwire is the todo slice's CRUD wire servant: auto-dropped with
	// todo, and refused by --without while any surviving file imports it.
	unitCrudwire: {"crudwire"},
}

// scaffoldFileMode matches a git checkout: scaffolded repo files are 0644
// tracked sources, not secrets (G306 would prefer 0600).
const scaffoldFileMode = 0o644

// keepNone is the AGENTS.md marker value for "nothing was removed": a
// deliberately empty removal list, spelled as a word so it survives editing.
const keepNone = "none"

// builtinUnit is one installer unit: registry capabilities plus the
// mechanical wiring edits that delete them. All metadata (kind, warns,
// owned paths) comes from internal/capabilities via meta(); this struct
// holds only the mechanics.
type builtinUnit struct {
	id string
	// mainStrips are applied to cmd/web/main.go in order.
	mainStrips []stripRule
	// desktopStrips are applied to cmd/desktop/main.go in order (desktop is
	// a separate target, but `go mod tidy` at the root still parses it).
	desktopStrips []stripRule
	// desktopDropLines are substrings; any import line containing one is
	// removed from cmd/desktop/main.go after desktopStrips run.
	desktopDropLines []string
	// blockStrips remove an entire brace block, head included: for a branch
	// whose body must go with its condition, where a line match would leave a
	// dangling brace.
	blockStrips []stripRule
	// testDrops remove lines from test files that construct what this unit
	// removes: they import the package by name, so `go mod tidy` parses them.
	testDrops []fileDrop
	// goModDrops are module paths removed from go.mod (then `go mod tidy`).
	goModDrops []string
	// extraStrips apply stripRules to additional files (navbar links,
	// desktop demo). Missing files are skipped.
	extraStrips []fileStrip
	// extraDrops remove matching lines from additional files (.templ
	// call sites). Missing files are skipped.
	extraDrops []fileDrop
	// replaces rewrites one substring inside the first matching line of
	// additional files (navbar brand retarget). Missing files skipped.
	replaces []fileReplace
}

// unitMeta aggregates registry metadata across the unit's capabilities.
// Primary capability (caps[0]) provides kind/note/runtimeOff; dirs, files
// and warns union across all caps so the whiteboard bundle reports both.
type unitMeta struct {
	kind       capabilities.Kind
	dirs       []string
	files      []string
	warns      []string
	note       string
	runtimeOff string
}

func (u builtinUnit) meta() unitMeta {
	byID := capabilities.ByID()
	m := unitMeta{
		dirs:  []string{},
		files: []string{},
		warns: []string{},
	}
	var warns []string
	var dirs, files []string
	for i, id := range u.caps() {
		c, ok := byID[id]
		if !ok {
			continue
		}
		if i == 0 {
			m.kind = c.Kind
			m.note = c.Note
			m.runtimeOff = c.RuntimeOff
		}
		dirs = append(dirs, c.Dirs...)
		files = append(files, c.Files...)
		warns = append(warns, c.Warns...)
	}
	m.dirs = dirs
	m.files = files
	if warns == nil {
		warns = []string{}
	}
	m.warns = warns
	return m
}

func (u builtinUnit) caps() []string {
	if caps, ok := unitCaps[u.id]; ok {
		return caps
	}
	return []string{u.id}
}

// stripRule removes whole lines from startMarker through endMarker inclusive.
// When endIsClosingBrace is set, endMarker is ignored: the strip runs from
// the startMarker line through the next line that equals endBrace exactly
// (used for `if ... {` blocks whose closing brace has stable indentation).
// addBefore/addAfter optionally pin where the port copy should
// re-emit this span. Empty means the path default in export_wiring.go.
type stripRule struct {
	// path overrides the fileStrip's path for this one rule. It exists because
	// not every line a slice wires lives in the same file: the presence
	// federation call sits in cmd/web/main.go while the rest of the trim is in
	// internal/server/chi.go, and a rule that could not name its file left the
	// call behind as "undefined method" after the method was removed.
	path               string
	startMarker        string
	endMarker          string
	endIsClosingBrace  bool
	endBrace           string
	addBefore          string
	addAfter           string
	alsoDeleteContains []string
	// legacy marks a rule that matches only a tree scaffolded by an older
	// release (the update-loop scaffolds the previous release's source tree).
	// The drift test skips it: the current tree is expected NOT to carry the
	// old shape. Drop the rule once no supported release has that shape.
	legacy bool
}

// fileStrip applies stripRules to one repo-relative file, skipping the
// file when a sibling unit already deleted it.
type fileStrip struct {
	path  string
	rules []stripRule
}

// fileDrop removes whole lines containing any substr from one
// repo-relative file, skipping the file when it does not exist.
type fileDrop struct {
	path    string
	substrs []string
	legacy  bool
}

// fileReplace replaces old with new inside the first line containing
// matchSubstr in one repo-relative file.
type fileReplace struct {
	path        string
	matchSubstr string
	old         string
	newStr      string
	legacy      bool
}

// soundsDropLines are the .templ lines removed from every page layout
// when the sounds plugin is trimmed: component calls plus the Go import.
// data-cuelume-* attributes are intentionally left behind (inert without
// the JS runtime).
var soundsDropLines = []string{
	`@sounds.SoundAssets()`,
	soundsImportSuffix,
}

// soundsPageLines is for layouts that carry the assets (in their head templ)
// plus the mute control. The control sits inside a one-line templ wrapper on
// purpose — dropping that line leaves an empty wrapper that still satisfies the
// shell's slot, whereas passing the call inline would put it on the same line as
// the Shell invocation and dropping that line would break the call.
//
// The conformance check verifies the call is really in the file, so a page
// that drops it without touching the manifest fails CI instead of shipping a
// trim that misses its line.
func soundsPageLines() []string {
	return []string{`sounds.SoundAssets()`, soundsPanelControl, soundsImportSuffix}
}

const soundsPanelControl = `sounds.SoundSwitch()` // the shell's mute control

// modulesFile is the shell's navigation registry: one line per module, which
// is what built-in units drop when they remove a destination. The brand lives
// in shellTempl and points at `/`, which is a core redirect in every build.
const (
	modulesFile = "internal/ui/modules.go"
	shellTempl  = "internal/ui/shell.templ"
)

// chiGoFile is the shared route-wiring file: BootChi composes one handler per
// capability and buildChiMux mounts one route subtree per capability,
// so trims here are line drops (both files live in this one source file).
const (
	chiGoFile      = "internal/server/chi.go"
	mountGraphFile = "internal/server/mount_graph.go"
)

// bootHelpersFile holds the BootChi helpers (seed, RBAC, LLM, review)
// that chi.go would otherwise outgrow: the file-size gate caps every
// .go file at 500 lines, so wiring helpers live here.
const bootHelpersFile = "internal/server/boot_helpers.go"

// desktopMainFile is the desktop target's entrypoint: a separate target in the
// same module, so `go mod tidy` parses it even when nothing shipped uses it.
const desktopMainFile = "cmd/desktop/main.go"

// desktopWebMainFile is the web target's entrypoint: where the presence
// federation is attached and the stack is served.
//
//nolint:gosec // G101: this is a repo-relative source path, not a credential.
const desktopWebMainFile = "cmd/web/main.go"

// Repeated trim targets, hoisted so a typo in a path is a compile error
// rather than a trim that silently matches nothing.
const (
	// chiTestFile is the composition test every unit edits instead of
	// deleting: it builds one handler per feature, so trimming any of
	// them means editing its imports and call sites.
	chiTestFile = "internal/server/chi_test.go"

	// todoRegisterFile is where the todo slice appends its panel to the
	// shared register.Deps seam. It is a trim target for any unit whose
	// panel type the todo slice would otherwise name.
	todoRegisterFile = "features/todo/handlers/register.go"
)

// Import suffixes dropped from handler dispatch when their unit trims.
const (
	soundsImportSuffix = `features/sounds"`
)

// builtinUnits is every offered unit in canonical menu order. The order is
// load-bearing: TestUnitMenusFollowRegistryKinds pins it, and the file
// split (dagNats / feature / base) is by size, not by domain — so the order
// is reconstructed here explicitly rather than by concatenating the slices.
var builtinUnits = buildBuiltinUnits()

func buildBuiltinUnits() []builtinUnit {
	byID := make(map[string]builtinUnit)
	for _, u := range dagNatsBuiltinUnit {
		byID[u.id] = u
	}
	for _, u := range featureBuiltinUnits {
		byID[u.id] = u
	}
	for _, u := range genuiBuiltinUnits {
		byID[u.id] = u
	}
	for _, u := range searchBuiltinUnit {
		byID[u.id] = u
	}
	for _, u := range baseBuiltinUnits {
		byID[u.id] = u
	}
	for _, u := range perfBuiltinUnit {
		byID[u.id] = u
	}
	for _, u := range servantBuiltinUnits {
		byID[u.id] = u
	}
	order := []string{
		unitDagnats, unitGoAkt, unitWhiteboard,
		unitConfigView, unitCredits, unitSounds,
		unitGenUI, unitReview, unitSearch, unitPerf,
		unitAnalytics, unitGraph, unitCrudwire,
	}
	out := make([]builtinUnit, 0, len(order))
	for _, id := range order {
		u, ok := byID[id]
		if !ok {
			panic("installer: manifest unit missing: " + id)
		}
		out = append(out, u)
	}
	return out
}

var baseBuiltinUnits = []builtinUnit{
	{
		id: unitGoAkt,
		// Bundle rationale, same as whiteboard+collab: the room demo
		// without the engine does not compile, and the engine without
		// the demo is unproven surface — one unit is the honest shape.
		// Room is self-mounting now (Register in room/handlers); trimming
		// deletes the dir + the engine files (capability Files) and
		// regenerates units.gen. What stays at the root is the presence
		// upgrade branch reading the default host (nil when gone).
		extraDrops: []fileDrop{
			{
				path: chiGoFile,
				substrs: []string{
					`appgoakt "github.com/calionauta/gogogo/internal/goakt"`,
					"roomHost := appgoakt.Default()",
				},
			},
			{
				path:    mountGraphFile,
				substrs: []string{"attachGraphPresence(h)"},
			},
			{
				// A tree scaffolded by an older release still carries the graph's
				// GoAkt presence adapter inline in mount_graph.go.
				path:    mountGraphFile,
				substrs: []string{`appgoakt "github.com/calionauta/gogogo/internal/goakt"`},
				legacy:  true,
			},
		},
		// Older trees pass the room host into mountGraph; the trimmed root has
		// no host to pass (current trees already call it without the argument).
		replaces: []fileReplace{
			{
				path:        chiGoFile,
				matchSubstr: "mountGraph(mux, a, cfg, roomHost)",
				old:         "mountGraph(mux, a, cfg, roomHost)",
				newStr:      "mountGraph(mux, a, cfg)",
				legacy:      true,
			},
			{
				path:        mountGraphFile,
				matchSubstr: "func mountGraph(m *Router, a *auth.Auth, cfg *config.Config, roomHost *appgoakt.Host) {",
				old:         "func mountGraph(m *Router, a *auth.Auth, cfg *config.Config, roomHost *appgoakt.Host) {",
				newStr:      "func mountGraph(m *Router, a *auth.Auth, cfg *config.Config) {",
				legacy:      true,
			},
		},

		mainStrips: []stripRule{
			{
				startMarker: "startGoAkt(context.Background(), cfg)",
				endMarker:   "defer shutdownGoAkt()",
				addAfter:    mainCallsAnchor,
				alsoDeleteContains: []string{
					"// GoAkt owns the room actor system (standalone, no network).",
					"// always compiled; when GOAKT_ENABLED=false it no-ops.",
					"// NOTE: intentionally NOT lifecycleCtx-bound (unlike DagNats): the",
					"// standalone boot performs no retries and returns promptly, so there",
					"// is no loop for shutdown to bound — and a self-contained span keeps",
					"// `add goakt` position-independent (any anchor works).",
				},
			},
		},
		goModDrops: []string{"github.com/tochemey/goakt/v4"},
		extraStrips: []fileStrip{
			{
				// Older trees: the graph's GoAkt presence adapter (if-block, type
				// and Roster method) leaves with the engine, and mountGraph loses
				// its roomHost parameter.
				path: mountGraphFile,
				rules: []stripRule{
					{
						startMarker:       "if roomHost != nil {",
						endIsClosingBrace: true,
						endBrace:          "}",
						legacy:            true,
					},
					{
						startMarker:       "// presenceReader adapts the GoAkt room host",
						endIsClosingBrace: true,
						endBrace:          "}",
						legacy:            true,
					},
				},
			},
			{
				// The room-absence test is the room slice's own assertion: it
				// checks the mux has no /room route when the engine is off.
				// With the unit gone the route is gone for a better reason, so
				// the test would assert nothing while still referencing the
				// room package's expectations.
				path: chiTestFile,
				rules: []stripRule{
					{
						startMarker:       "// TestBuildChiMuxRoomDisabledPinsRouteAbsence is the port of the router",
						endIsClosingBrace: true,
						endBrace:          "}",
					},
				},
			},
			{
				path:  modulesFile,
				rules: []stripRule{{startMarker: `{ID: "room"`, endMarker: "},"}},
			},
			{
				// The presence-actor upgrade branch is the only appgoakt
				// use left at the root once the engine is gone; it degrades
				// to nil (PeerSet fallback). Drop it so a trimmed tree has
				// no goakt import at all.
				path: chiGoFile,
				rules: []stripRule{
					{
						startMarker:        "// trim:presence-actor",
						endIsClosingBrace:  true,
						endBrace:           "\t}",
						alsoDeleteContains: []string{"upgradePresenceToActor(federated, appgoakt.NewDocPresence(roomHost))"},
					},
				},
			},
			// The fakeRooms fixture used to be stripped here, because it lived
			// in the shared composition test and dropping the room slice would
			// have orphaned its method bodies. It has since moved to
			// features/room/handlers/chi_test.go, which leaves with the room
			// slice's owned directory — so the rule matched nothing and is gone
			// rather than stale.
		},
	},
	{
		id: unitCrudwire,
		// crudwire is wired into the root composition and the shared
		// register seam. Drop those lines with the package, or a tree
		// trimmed with `--recipes none` keeps importing what it deleted.
		extraDrops: []fileDrop{
			{
				path: chiGoFile,
				substrs: []string{
					`"github.com/calionauta/gogogo/internal/natswire"`,
					"// todoRef is the full Register bridge (publisher + consumer) the",
					"// AttachJetStream step needs; nil when the todo recipe mounted",
					"// nothing (never on a stock tree).",
					"todoRef *register.TodoRef",
					"todoRef:        todoRef,",
					"stack.AttachJetStream(context.Background(), nc, js, cfg.NATS.LeafNodeURL != \"\")",
				},
			},
			{
				path:    desktopWebMainFile,
				substrs: []string{"stack.AttachJetStream("},
			},
			{
				path:    "cmd/mygo/main.go",
				substrs: []string{"stack.AttachJetStream("},
			},
			{
				path: "internal/recipe/register/register.go",
				substrs: []string{
					`"github.com/calionauta/gogogo/internal/natswire"`,
					"SetPublisher",
				},
			},
		},
		extraStrips: []fileStrip{
			{
				path: chiGoFile,
				rules: []stripRule{
					{
						startMarker:       "// AttachJetStream installs the cross-instance wiring on js: the CRUD",
						endIsClosingBrace: true,
						endBrace:          "}",
					},
				},
			},
		},
		replaces: []fileReplace{
			{
				path:        desktopWebMainFile,
				matchSubstr: "nc, js := startNATS(cfg)",
				old:         "nc, js :=",
				newStr:      "nc, _ :=",
			},
		},
	},
	{
		id: unitSounds,
		extraDrops: []fileDrop{
			{path: "features/todo/components/layout.templ", substrs: soundsPageLines()},
			{path: "features/config/components/page.templ", substrs: soundsPageLines()},
			{path: "features/whiteboard/components/board.templ", substrs: soundsPageLines()},
			{path: "features/notes/components/notes.templ", substrs: soundsPageLines()},
			{path: "features/chat/components/chat.templ", substrs: soundsPageLines()},
			{path: "features/review/components/review.templ", substrs: soundsPageLines()},
			{path: "features/notifications/components/page.templ", substrs: soundsPageLines()},
			{path: "features/account/components/page.templ", substrs: soundsPageLines()},
			{path: "features/dashboard/components/page.templ", substrs: soundsPageLines()},
			{path: "features/graph/components/page.templ", substrs: soundsPageLines()},
			{path: "features/room/components/page.templ", substrs: soundsPageLines()},
			{path: "features/kiosk/components/page.templ", substrs: soundsPageLines()},
			{path: "features/authviews/login.templ", substrs: soundsDropLines},
			{path: "features/authviews/signup.templ", substrs: soundsDropLines},
		},
	},
}

// servantOwners names the servant packages a recipe is the only consumer of, so
// uninstalling that recipe takes them with it.
//
// This is the recipe-level counterpart to unitCaps (which pairs a builtin UNIT
// with its capabilities). It exists because two of the collaborative slices are
// recipes with no builtin unit of their own, yet between them they own the whole
// CRDT transport: leaving internal/collab behind keeps loro-go — a CGO binding —
// pinned in go.mod, so a product with no collaborative feature still needs a C
// toolchain to build.
//
// Only packages here may be removed this way. A feature slice never appears: its
// files come from its receipt, and deleting a directory by ownership would
// outrun the receipt's own bookkeeping.
var servantOwners = map[string][]string{
	recipeNotes:      {"internal/collab"},
	recipeWhiteboard: {"internal/collab"},
	recipeTodo:       {"internal/natswire"},
}

// keptByAnotherSlice reports whether a capability is a SLICE that survives this
// scaffold, in which case removing its package would break the tree.
//
// Slices are the capabilities with a recipe receipt; a servant like collab has
// none, so it is never kept on its own behalf — only as a dependency of a slice
// that stays.
func keptByAnotherSlice(capID string, drop []string) bool {
	if !slices.Contains(demoSlices, capID) {
		return false
	}
	return !slices.Contains(drop, capID)
}

// allDropped reports whether every capability an AlsoWhenDropped declaration
// names is in the drop list.
func allDropped(ids, drop []string) bool {
	for _, id := range ids {
		if !slices.Contains(drop, id) {
			return false
		}
	}
	return true
}
