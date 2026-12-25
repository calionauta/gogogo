// Installer engine: builtin unit mechanics and trim rule types.
package installer

import "github.com/calionauta/gogogo/internal/capabilities"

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
