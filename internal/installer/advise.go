// Installer engine: opinionated stack guidance, reads nothing, changes nothing
package installer

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/calionauta/gogogo/internal/capabilities"
)

// advisePreset is one use-case → stack opinion. Keep/Remove name installer
// unit ids (or core/runtime markers an LLM should not try to remove);
// Note carries the one line that saves a wrong decision. Idea is the
// portable mechanism for non-Go codebases (same preset, pattern only).
type advisePreset struct {
	Name   string   `json:"name"`
	Match  []string `json:"-"`
	Keep   []string `json:"keep"`
	Remove []string `json:"remove,omitempty"`
	Note   string   `json:"note"`
	Idea   string   `json:"idea"`
	Copy   []string `json:"copy,omitempty"`
}

// adviseCap is one registry capability with its removal path resolved.
// Dirs/Files are the owned paths: what to copy when the target is a foreign
// (non-scaffolded) codebase that `add` refuses.
type adviseCap struct {
	ID        string `json:"id"`
	Kind      string `json:"kind,omitempty"`
	Droppable bool   `json:"droppable,omitempty"`
	// State is the measured tree state of this capability when a dir was
	// scanned: present|partial|trimmed|absent|unmeasured — the same five words
	// tree_profile uses. Empty when no dir was given (nothing was measured).
	State      string   `json:"state,omitempty"`
	Summary    string   `json:"summary"`
	Remove     string   `json:"remove,omitempty"`
	RuntimeOff string   `json:"runtimeOff,omitempty"`
	Note       string   `json:"note,omitempty"`
	Dirs       []string `json:"dirs,omitempty"`
	Files      []string `json:"files,omitempty"`
}

// adviseDoc is the full guidance document (text and JSON share it).
type adviseDoc struct {
	Scope string `json:"scope"`
	// Tree records what the optional --dir probe found, so a reader can tell
	// "I was told this is a gogogo checkout" from "nobody looked". Empty
	// means no path was given — the answer is about the need alone.
	Tree string `json:"tree,omitempty"`
	// Reason names WHY a non-template scope was chosen, so the caller does not
	// have to infer it from the rules. Two conditions share the go-standards
	// scope (the need forbids dependencies; the path is not a checkout) and
	// they call for different next steps.
	Reason string `json:"reason,omitempty"`
	// Intent is the route this answer carries (update, port, add-unit,
	// new-feature, scaffold) and IntentSource says where it came from: "given"
	// when the caller named it, "detected" when the wording implied it,
	// "default" when a non-checkout path left porting as the only step that
	// can work. Empty intent means no route — never a guess.
	Intent       string `json:"intent,omitempty"`
	IntentSource string `json:"intentSource,omitempty"`
	// Profile is the tree-profile summary measured from dir: tree kind,
	// module, per-state counts and the addable-now list. Omitted when no path
	// was given or it could not be scanned; the per-unit rows stay in
	// tree_profile.
	Profile *ProfileSummary `json:"profile,omitempty"`
	Next    []adviseStep    `json:"next,omitempty"`
	// Rules are omitted from the compact preset-first answer; empty need and
	// the explicit --full/full:true opt-in carry them.
	Rules   []string       `json:"rules,omitempty"`
	Presets []advisePreset `json:"presets,omitempty"`
	// Closest is the zero-match recovery: the nearest presets by alias stem.
	Closest      []advisePreset `json:"closest,omitempty"`
	Capabilities []adviseCap    `json:"capabilities,omitempty"`
	FirstRun     *nextSteps     `json:"firstRun,omitempty"`
}

// adviseStep is one line of the route: what to run, and why. Run is empty for
// advice that has no command (a foreign tree has no base to compare, say) —
// the sentence then IS the step.
type adviseStep struct {
	Run string `json:"run,omitempty"`
	Why string `json:"why"`
}

// accentFold maps the Latin-1 accented letters Portuguese (and the other
// loanword languages) write their keywords with onto ASCII, so a need written
// as "notificação" tokenizes like the alias "notificacao".
var accentFold = map[rune]rune{
	'á': 'a', 'à': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a',
	'é': 'e', 'è': 'e', 'ê': 'e', 'ë': 'e',
	'í': 'i', 'ì': 'i', 'î': 'i', 'ï': 'i',
	'ó': 'o', 'ò': 'o', 'ô': 'o', 'õ': 'o', 'ö': 'o',
	'ú': 'u', 'ù': 'u', 'û': 'u', 'ü': 'u',
	'ç': 'c', 'ñ': 'n',
}

// needWords tokenizes a need the same way preset matching does: lowercased,
// accented letters folded to ASCII, split on anything that is not a-z.
func needWords(need string) []string {
	folded := strings.Map(func(r rune) rune {
		if f, ok := accentFold[r]; ok {
			return f
		}
		return r
	}, strings.ToLower(need))
	return strings.FieldsFunc(folded, func(r rune) bool {
		return r < 'a' || r > 'z'
	})
}

// wordHit is the shared keyword rule (preset matching and constraint
// signals): exact hits always count; a need-word covers a keyword stem from
// length 4+ ("airplanes"→"airplane"), but a need-word only abbreviates a
// LONGER keyword from length 5+ ("collab"→"collaborat"). The asymmetry is
// the point: 4-letter English words ("back", "dash") must never match longer
// keywords by prefix ("backend", "dashboard") — that direction is the entire
// false-positive family, while genuine abbreviations are 5+ letters. Short
// words ("ai") never prefix-match in either direction (airplane/ai precedent).
func wordHit(words []string, kw string) bool {
	for _, w := range words {
		if w == kw || (len(kw) >= 4 && strings.HasPrefix(w, kw)) ||
			(len(w) >= 5 && strings.HasPrefix(kw, w)) {
			return true
		}
	}
	return false
}

// wantsZig reports whether the need names the repo's one documented native
// exception. Checked before everything need-shaped: a Zig kernel gets the
// gate, never removal mechanics and never a guessed foreign label.
func wantsZig(need string) bool {
	words := needWords(need)
	for _, z := range zigSignals {
		if wordHit(words, z) {
			return true
		}
	}
	return false
}

// capUnit inverts unitCaps: capability id → owning installer unit.
func capUnit() map[string]string {
	out := map[string]string{}
	for unit, caps := range unitCaps {
		for _, c := range caps {
			out[c] = unit
		}
	}
	return out
}

// presetCopyDirs resolves a preset's Keep entries to owned repo paths:
// unit ids expand to their capabilities' dirs+files (sorted, deduped),
// core/runtime markers contribute nothing (no code to copy).
func presetCopyDirs(p advisePreset) []string {
	byUnit := map[string]builtinUnit{}
	for _, u := range builtinUnits {
		byUnit[u.id] = u
	}
	byID := capabilities.ByID()
	seen := map[string]bool{}
	var out []string
	add := func(paths ...string) {
		for _, d := range paths {
			if !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	for _, keep := range p.Keep {
		u, ok := byUnit[keep]
		if !ok {
			continue
		}
		for _, id := range u.caps() {
			if c, ok := byID[id]; ok {
				add(c.Dirs...)
				add(c.Files...)
			}
		}
	}
	sort.Strings(out)
	return out
}

// buildAdvise is buildAdviseIn with no path and no route: the pure, need-only
// answer. Kept as the entry point every existing caller and test uses, so the
// default output is unchanged byte-for-byte by the --dir/--intent features.
func buildAdvise(need string) adviseDoc {
	return buildAdviseIn(need, "")
}

// buildAdviseIn resolves the registry into guidance, filtering presets by
// need (empty need returns every preset, most useful first is meaningless
// without a query — manifest order wins). There is deliberately no stack
// detector: the only path probe is a stat for the template's own files
// (looksLikeTemplate), so a need that matches nothing gets the full map
// (same as empty) instead of a guessed stack label. Generic English words
// ("fast", "path", "native") can never route outside Go scopes — there is
// no branch left that names another ecosystem.
//
// dir is optional and opt-in. Empty keeps the answer a pure function of need
// — the tool still reads nothing unless asked. When dir IS given, the probe is
// one stat call: the capability table is only meaningful inside a gogogo
// checkout, and a tree that is NOT one gets a scope of its own — with the copy
// surface it can use (dirs/files), because `add` refuses there and copying is
// the only path forward.
//
// intent is the caller's route (--intent / the MCP arg). Empty means "say
// nothing": detection from the need is the fallback, and IntentSource records
// which of the two produced the route, so a stated intent is distinguishable
// from an inferred one.
func buildAdviseIn(need, dir string) adviseDoc {
	return buildAdviseFull(need, dir, "", false)
}

// buildAdviseFull is the resolver behind Advise. full is the explicit
// opt-in (--full / full:true): the whole rule set and the full capability
// rows (removal path, off switch, owned dirs). Without it the template scope
// is preset-first: a matching need answers with those presets' keep/remove
// units only, a zero match with the closest presets plus the slim capability
// index (id + summary). An empty need is the map's index and stays full.
func buildAdviseFull(need, dir, intent string, full bool) adviseDoc {
	matched := matchPresets(need)
	// Annotate copies, never the shared registry: matchPresets returns
	// the global slice for empty needs.
	annotated := make([]advisePreset, len(matched))
	for i := range matched {
		annotated[i] = matched[i]
		annotated[i].Copy = presetCopyDirs(matched[i])
	}
	matched = annotated
	// One probe, reused by every branch (and by the route, which must not name
	// a command this tree would refuse).
	tree := probeTree(dir)
	route, source := resolveIntent(need, intent, tree)
	// One scan, shared by every branch: the summary goes in the document and
	// the unit → state map stamps the capability rows, so one call carries the
	// decision tree_profile used to answer separately.
	profile, unitStates := ProfileSummaryOfDir(dir)
	base := adviseDoc{
		Tree: tree, Intent: route, IntentSource: source,
		Next: routeFor(route, tree, dir), Profile: profile,
	}
	// The one documented exception first: a Zig kernel gets the gate even
	// when the need also carries a dependency constraint ("Zig, zero deps"
	// is about the kernel, and the gate is the opinion that applies).
	if wantsZig(need) {
		base.Scope = scopeExceptionToGo
		base.Rules = exceptionToGoRules
		return base
	}
	// The path outranks the need's wording: a tree that is not a gogogo
	// checkout cannot install a unit, but it CAN take one — so the answer is
	// the copy surface plus the route, never the removal mechanics.
	if tree == treeNotCheckout {
		base.Scope = scopeForeignTree
		base.Reason = reasonNotCheckout
		base.Presets = matched
		base.Rules = notCheckoutRules
		base.Capabilities = applyUnitStates(buildCaps(), unitStates)
		return base
	}
	// A need that constrains itself to the standard library cannot use
	// any capability (each one is or pulls a dependency), so answering with
	// a 36-entry table buries the useful part. Answer with the Go
	// standards pointer instead.
	if wantsStdlibOnly(need) {
		base.Scope = scopeGoStdlib
		base.Reason = reasonStdlibOnly
		base.Rules = stdlibRules
		return base
	}
	base.Scope = scopeTemplate
	doc := templateAdvice(need, matched, base, full)
	doc.Capabilities = applyUnitStates(doc.Capabilities, unitStates)
	return doc
}

// applyUnitStates stamps each capability row with its measured profile state,
// so the advise table speaks tree_profile's five-word vocabulary. No dir
// measured means no state, never a guessed one.
func applyUnitStates(caps []adviseCap, states map[string]string) []adviseCap {
	for i := range caps {
		caps[i].State = states[caps[i].ID]
	}
	return caps
}

// templateAdvice fills the template-scope body: the full map for an empty
// need or the --full opt-in, the preset-only payload when presets matched, and
// the zero-match recovery (closest presets + slim capability index) when
// nothing did.
func templateAdvice(need string, matched []advisePreset, doc adviseDoc, full bool) adviseDoc {
	hasNeed := strings.TrimSpace(need) != ""
	switch {
	case !hasNeed || full:
		doc.Rules = adviseRules
		doc.Capabilities = buildCaps()
		doc.Presets = matched
		// A non-empty need that matched nothing is out of this tool's
		// vocabulary (a foreign stack, a typo, a toaster), so the scaffold
		// first-run is withheld: with zero matched presets there is no
		// evidence a gogogo scaffold is what the caller wants.
		if !hasNeed || len(matched) > 0 {
			n := buildNextSteps("<dir>", nil)
			doc.FirstRun = &n
		}
	case len(matched) > 0:
		// Preset-first: the matched presets' keep/remove units, and nothing
		// else — the 54-row table and the global rules are opt-in (--full).
		doc.Presets = matched
		n := buildNextSteps("<dir>", nil)
		doc.FirstRun = &n
	default:
		doc.Closest = closestPresets(need)
		doc.Capabilities = buildSlimCaps()
	}
	return doc
}

// buildCaps renders the capability registry as the advise table: one row per
// capability, with the installer switch and (the part that matters on a
// foreign tree) the owned paths — `Dirs`/`Files` are literally what to copy
// when `add` refuses.
func buildCaps() []adviseCap {
	out := make([]adviseCap, 0, len(capabilities.All))
	for _, c := range capabilities.All {
		out = append(out, adviseCap{
			ID: c.ID, Kind: string(c.Kind), Droppable: c.Droppable, Summary: c.Summary,
			RuntimeOff: c.RuntimeOff, Note: c.Note,
			Dirs: c.Dirs, Files: c.Files,
			Remove: adviseRemove(c),
		})
	}
	return out
}

// adviseRemove names how a capability is removed, in the one vocabulary the
// rest of the repo uses: a feature carries a receipt and goes through
// `recipe uninstall`; a servant is a hand edit that also drops its wiring; a
// core unit is never removed. Runtime-off is a mode, not a removal, so it is
// reported separately rather than folded in here.
func adviseRemove(c capabilities.Capability) string {
	if c.Kind == capabilities.KindCore {
		return "core — never removed"
	}
	if c.Kind == capabilities.KindFeature {
		return "recipe uninstall " + c.ID
	}
	if unit, ok := withoutUnitFor(c); ok {
		return "servant — optional: --without " + unit
	}
	return "servant — delete the package + its wiring call"
}

// withoutUnitFor resolves the --without unit id that trims a droppable
// capability, so advise names the exact flag value (bundle capabilities share
// one unit: notes/collab/whiteboard -> whiteboard, room -> goakt).
func withoutUnitFor(c capabilities.Capability) (string, bool) {
	if !c.Droppable {
		return "", false
	}
	if c.ID == unitOfflineSync {
		return unitOfflineSync, true
	}
	u, ok := builtinUnitForCap(c.ID)
	if !ok {
		return "", false
	}
	return u.id, true
}

// matchPresets scores presets by keyword hits in need. Empty need returns
// all presets in manifest order; a need with no hits returns none (the
// caller prints the preset names as the recovery hint).
func matchPresets(need string) []advisePreset {
	if strings.TrimSpace(need) == "" {
		return advisePresets
	}
	words := needWords(need)
	type scored struct {
		p advisePreset
		n int
	}
	var out []scored
	for _, p := range advisePresets {
		n := 0
		for _, kw := range p.Match {
			if wordHit(words, kw) {
				n++
			}
		}
		if n > 0 {
			out = append(out, scored{p, n})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].n > out[j].n })
	presets := make([]advisePreset, 0, len(out))
	for _, s := range out {
		presets = append(presets, s.p)
	}
	return presets
}

// probeTree reports what the optional --dir check found, or "" when no path
// was given. It is the ONLY thing in this file that touches the filesystem,
// and only when the caller opts in with a path — so `advise --need X` remains
// a pure function of its input.
func probeTree(dir string) string {
	if dir == "" {
		return treeUnknown
	}
	if looksLikeTemplate(dir) {
		return treeCheckout
	}
	return treeNotCheckout
}

// Advise renders guidance for need in text|json. With dir empty it reads the
// registry and touches nothing else; dir is an opt-in probe that lets the
// answer say "this path is not a gogogo checkout" instead of listing
// capabilities the caller cannot install there — and, in that case, hand over
// the copy surface plus the porting route.
//
// intent is the caller's route. Empty asks the answer to infer it from the
// need (and says so); naming it overrides the guess.
func Advise(need, format, dir, intent string) (string, error) {
	return AdviseFull(need, format, dir, intent, false)
}

// AdviseFull is Advise with the explicit --full / full:true opt-in: the whole
// capability table (removal path, off switch, owned paths) and the global
// rules, instead of the compact preset-first answer.
func AdviseFull(need, format, dir, intent string, full bool) (string, error) {
	if format != planFormatText && format != planFormatJSON {
		return "", fmt.Errorf("unknown --format %q (want text|json)", format)
	}
	if !validIntent(intent) {
		return "", fmt.Errorf("unknown --intent %q (want none|%s)",
			intent, strings.Join(intentNames, "|"))
	}
	doc := buildAdviseFull(need, dir, intent, full)
	if format == planFormatJSON {
		raw, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return "", err
		}
		return string(raw) + "\n", nil
	}
	if doc.Scope == scopeExceptionToGo {
		return renderExceptionToGo(doc), nil
	}
	if doc.Scope == scopeGoStdlib {
		return renderStdlib(doc), nil
	}
	if doc.Scope == scopeForeignTree {
		return renderForeignTree(doc, need), nil
	}
	return renderTemplate(doc, need), nil
}

func runAdvise(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet(verbAdvise, flag.ContinueOnError)
	need := fs.String("need", "",
		"your use-case in a few words (empty lists every preset)")
	format := fs.String("format", planFormatText, "output format: text|json")
	dir := fs.String("dir", "",
		"optional: check this path too, so the answer can say it is not a "+
			"gogogo checkout (omitted = the answer depends on --need alone)")
	intent := fs.String("intent", "",
		"optional route to answer for: "+strings.Join(intentNames, "|")+
			" (omitted = infer from --need, and say so)")
	full := fs.Bool("full", false,
		"opt in to the full map: global rules plus every capability's "+
			"removal path, off switch and owned dirs (default: preset-first)")
	fs.SetOutput(stdout)
	if err := fs.Parse(args); err != nil {
		return err
	}
	out, err := AdviseFull(*need, *format, *dir, *intent, *full)
	if err != nil {
		return err
	}
	fmt.Fprint(stdout, out)
	return nil
}
