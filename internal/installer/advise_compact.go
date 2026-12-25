// Installer engine: compact advise payload (preset-first defaults).
package installer

// The compact half of `advise`: what the default answer carries when it is
// NOT the full map. Split out of advise.go so the resolver stays one screen.

import (
	"sort"
	"strings"

	"github.com/calionauta/gogogo/internal/capabilities"
)

// buildSlimCaps is the capability index without the removal mechanics: id and
// the one-line summary. The kind, the removal path, the off switch and the
// owned dirs are behind the explicit --full / full:true opt-in.
func buildSlimCaps() []adviseCap {
	out := make([]adviseCap, 0, len(capabilities.All))
	for _, c := range capabilities.All {
		out = append(out, adviseCap{ID: c.ID, Summary: c.Summary})
	}
	return out
}

// closestPresetLimit caps the suggestions a zero-match need gets.
const closestPresetLimit = 3

// closestPresets returns the presets nearest a need that matched nothing: an
// alias (or the preset's own name word) sharing a 5+ character prefix with a
// need word of 5+ characters. That catches the inflections and typos the exact
// matcher refuses while never matching a short word by prefix ("sala" against
// "salary", "back" against "backend").
const presetMinWordLen = 5

func closestPresets(need string) []advisePreset {
	words := needWords(need)
	type scored struct {
		p advisePreset
		n int
	}
	var out []scored
	for _, p := range advisePresets {
		kws := append(append([]string{}, p.Match...), strings.Split(p.Name, "-")...)
		n := 0
		for _, w := range words {
			if len(w) < presetMinWordLen {
				continue
			}
			for _, kw := range kws {
				if commonPrefixLen(w, kw) >= presetMinWordLen {
					n++
					break
				}
			}
		}
		if n > 0 {
			out = append(out, scored{p, n})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].n > out[j].n })
	if len(out) > closestPresetLimit {
		out = out[:closestPresetLimit]
	}
	presets := make([]advisePreset, 0, len(out))
	for _, s := range out {
		presets = append(presets, s.p)
	}
	return presets
}

// commonPrefixLen counts how many leading bytes two lowercase ASCII tokens
// share. needWords has already folded and stripped everything else, so bytes
// are letters.
func commonPrefixLen(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}
