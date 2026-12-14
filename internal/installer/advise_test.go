package installer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdviseJSONListsEveryCapability(t *testing.T) {
	out, err := Advise("", planFormatJSON, "", "")
	if err != nil {
		t.Fatalf("Advise: %v", err)
	}
	var doc struct {
		Rules   []string `json:"rules"`
		Presets []struct {
			Name string `json:"name"`
		} `json:"presets"`
		Capabilities []struct {
			ID         string   `json:"id"`
			Remove     string   `json:"remove"`
			RuntimeOff string   `json:"runtimeOff"`
			Dirs       []string `json:"dirs"`
		} `json:"capabilities"`
		FirstRun struct {
			Login string `json:"login"`
		} `json:"firstRun"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("advise is not valid JSON: %v\n%s", err, out)
	}
	if len(doc.Rules) == 0 {
		t.Error("advise JSON carries no rules")
	}
	if len(doc.Presets) == 0 {
		t.Error("empty need should list every preset")
	}
	if !strings.Contains(doc.FirstRun.Login, "demo1234456") {
		t.Errorf("firstRun.login = %q, want the seeded demo credentials", doc.FirstRun.Login)
	}
	byID := map[string]string{}
	for _, c := range doc.Capabilities {
		byID[c.ID] = c.Remove
	}
	// Spot-check the ONE vocabulary: a feature names `recipe uninstall`, a
	// servant names the hand edit, and core says it is never removed. A
	// `--plugins`/`--features` flag must never appear — those never existed.
	if got := byID["whiteboard"]; got != "recipe uninstall whiteboard" {
		t.Errorf("whiteboard remove = %q, want recipe uninstall whiteboard", got)
	}
	if got := byID["dagnats"]; !strings.Contains(got, "servant") {
		t.Errorf("dagnats remove = %q, want the servant removal path", got)
	}
	if got := byID["auth"]; !strings.Contains(got, "core") {
		t.Errorf("auth remove = %q, want the core marker", got)
	}
	found := false
	wbDirs := false
	for _, c := range doc.Capabilities {
		if c.ID == "nats" && strings.Contains(c.RuntimeOff, "NATS_ENABLED=false") {
			found = true
		}
		if c.ID == "whiteboard" {
			for _, d := range c.Dirs {
				if d == "features/whiteboard" {
					wbDirs = true
				}
			}
		}
	}
	if !found {
		t.Error("nats capability lost its NATS_ENABLED=false off switch")
	}
	if !wbDirs {
		t.Error("whiteboard advise lost its owned dirs (brownfield copy guidance)")
	}
}

func TestAdviseNeedMatchesOfflinePresetFirst(t *testing.T) {
	doc := buildAdvise("my app must work on airplanes with flaky sync")
	if len(doc.Presets) == 0 {
		t.Fatal("need matched no preset")
	}
	if doc.Presets[0].Name != "offline-first" {
		t.Errorf("first preset = %q, want offline-first", doc.Presets[0].Name)
	}
}

// TestAdviseTemplateVocabularyWinsOverStackWords pins the allowlist-only
// rule: with no ecosystem detector left, template vocabulary decides. A
// need that names a foreign stack AND a template use-case is answered with
// the use-case (keep/remove you can act on), never with a stack label.
func TestAdviseEmptyNeedIsTemplate(t *testing.T) {
	doc := buildAdvise("")
	if doc.Scope != "template" || doc.FirstRun == nil {
		t.Errorf("empty need must be full template scope, got %+v", doc.Scope)
	}
}

// TestAdviseGenericWordsNeverLeaveGoScopes pins the allowlist-only
// invariant: generic English words must never route outside Go scopes.
// "fast" once prefix-matched a web-framework signal and sent a Go
// serialization need to a foreign scope; with no ecosystem detector left,
// that routing error has no branch to fall into.
func TestAdviseNeedWithNoMatchReturnsNone(t *testing.T) {
	if got := buildAdvise("quantum toaster firmware"); len(got.Presets) != 0 {
		t.Errorf("nonsense need matched %d presets, want 0", len(got.Presets))
	}
}

func TestAdviseShortKeywordsDoNotPrefixMatch(t *testing.T) {
	// "airplane" must not match the 2-letter "ai" keyword.
	for _, p := range buildAdvise("airplane mode").Presets {
		if p.Name == "ai-features" {
			t.Error("airplane matched ai-features via prefix — short keywords need exact hits")
		}
	}
}

func TestAdviseTextStatesGoFirstRule(t *testing.T) {
	out, err := Advise("", planFormatText, "", "")
	if err != nil {
		t.Fatalf("Advise: %v", err)
	}
	for _, want := range []string{
		"Zig", "recipe uninstall whiteboard",
		"demo1@demo.app", "/dagnats/", "docs/use-cases",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("advise text missing %q", want)
		}
	}
}

func TestAdviseRejectsUnknownFormat(t *testing.T) {
	if _, err := Advise("", "yaml", "", ""); err == nil {
		t.Error("Advise(yaml) should fail fast")
	}
}

func TestRunVersionFlag(t *testing.T) {
	for _, argv := range [][]string{{"--version"}, {"-version"}} {
		out := captureStdout(t, func(w *os.File) {
			if err := Run(context.Background(), argv, devNull(t), w); err != nil {
				t.Fatalf("run %v: %v", argv, err)
			}
		})
		if !strings.HasPrefix(out, "gogogo ") {
			t.Errorf("run %v = %q, want the version line", argv, out)
		}
	}
}

func TestRunAdviseDispatch(t *testing.T) {
	out := captureStdout(t, func(w *os.File) {
		args := []string{"advise", "--need", "AI chatbot", "--format", "json"}
		if err := Run(context.Background(), args, devNull(t), w); err != nil {
			t.Fatalf("run advise: %v", err)
		}
	})
	var doc struct {
		Presets []struct {
			Name string `json:"name"`
		} `json:"presets"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("advise dispatch is not valid JSON: %v\n%s", err, out)
	}
	if len(doc.Presets) == 0 || doc.Presets[0].Name != "ai-features" {
		t.Errorf("AI need did not surface ai-features first: %v", doc.Presets)
	}
}

// TestAdviseStdlibOnlyGoScope covers the third answer shape.
//
// A Go need that constrains itself to the standard library cannot use any
// capability (each is or pulls a dependency), so the 24-row table was both
// useless and misleading: an LLM reading it would recommend a managed
// realtime backend for a task whose spec forbids it. The scope now says
// so explicitly instead.
func TestAdviseStdlibOnlyGoScope(t *testing.T) {
	cases := []string{
		"TCP RESP key-value server in Go, stdlib only, concurrent clients",
		"Go CLI, no dependencies",
		"single binary Go service",
		"pure go CSV parser",
		"Go library, zero deps",
		"dependency-free Go worker pool",
		"Go, no external packages",
		"vanilla go router",
	}
	for _, need := range cases {
		t.Run(need, func(t *testing.T) {
			doc := buildAdvise(need)
			if doc.Scope != scopeGoStdlib {
				t.Fatalf("scope = %q, want %q", doc.Scope, scopeGoStdlib)
			}
			// The whole point: no capability table and no scaffold steps, or
			// the answer is as expensive as before and still misleading.
			if len(doc.Capabilities) != 0 {
				t.Errorf("stdlib scope must omit the capability table, got %d rows", len(doc.Capabilities))
			}
			if doc.FirstRun != nil {
				t.Error("stdlib scope must omit scaffold first-run")
			}
			if len(doc.Rules) == 0 {
				t.Fatal("stdlib scope must still give the caller opinions")
			}
			// It must name where the Go standards live, or the caller is left
			// with an empty answer.
			joined := strings.Join(doc.Rules, " ")
			if !strings.Contains(joined, "gogogo-coding-standards") {
				t.Errorf("stdlib scope must point at the Go standards, got: %s", joined)
			}
		})
	}
}

// TestAdviseStdlibScopeDoesNotHijackTemplateNeeds is the reverse guard: the
// stdlib scope must not swallow needs the template actually answers
// suppressing the capability table for someone who can use it is the most
// expensive wrong answer this tool can give.
func TestAdviseStdlibScopeDoesNotHijackTemplateNeeds(t *testing.T) {
	cases := []string{
		"",
		"offline-first todo with AI",
		"realtime whiteboard",
		"background jobs and email",
		"durable workflow onboarding",
		"todo app with file uploads",
		"SaaS with credits and billing",
		"crdt store with storage",
		"golang API serving a Next.js frontend with background jobs",
	}
	for _, need := range cases {
		t.Run(need, func(t *testing.T) {
			if doc := buildAdvise(need); doc.Scope != scopeTemplate {
				t.Errorf("scope = %q, want template for %q", doc.Scope, need)
			}
		})
	}
}

// TestAdviseConstraintNeedsStayOnGoScopes pins the post-detector ordering:
// with no foreign branch left, a dependency constraint routes by the
// constraint itself. "Rust server, no dependencies" cannot be answered as
// Rust (nothing here knows Rust); it is answered as what it constrains to
// no template capabilities apply — with rules that no longer assume Go.
func TestAdviseStdlibTextNamesTheMismatch(t *testing.T) {
	out, err := Advise("Go CLI, no dependencies", planFormatText, "", "")
	if err != nil {
		t.Fatalf("Advise: %v", err)
	}
	for _, want := range []string{"does not apply", "gogogo-coding-standards"} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q:\n%s", want, out)
		}
	}
	// The capability table must be gone, not rendered empty.
	if strings.Contains(out, "capabilities (id, kind") {
		t.Errorf("text output still prints the capability header:\n%s", out)
	}
}

// TestAdviseDirProbeChangesTheAnswer covers the opt-in --dir signal.
//
// Without --dir the answer is a pure function of --need, and that stayed
// byte-identical (verified against the previous revision). With it, a path that
// is not a gogogo checkout gets a scope of its own: no unit INSTALLS there
// (add/new rewire a scaffold's own router and refuse to guess at someone
// else's), but units can be TAKEN, so the answer swaps the trim table for the
// copy surface plus the porting route. Suppressing the table entirely — the
// first cut — answered "can't" without answering "so what can I do".
func TestAdviseDirProbeChangesTheAnswer(t *testing.T) {
	notCheckout := t.TempDir()
	writeFile(t, notCheckout+"/go.mod", "module example.com/ng\n\ngo 1.22\n")
	writeFile(t, notCheckout+"/cmd/svc/main.go", "package main\n\nfunc main() {}\n")

	t.Run("foreign path swaps the table for the copy surface", func(t *testing.T) {
		doc := buildAdviseIn("realtime whiteboard", notCheckout, "")
		if doc.Scope != scopeForeignTree {
			t.Fatalf("scope = %q, want %q", doc.Scope, scopeForeignTree)
		}
		if doc.Reason != reasonNotCheckout {
			t.Errorf("reason = %q, want %q", doc.Reason, reasonNotCheckout)
		}
		if doc.Tree != treeNotCheckout {
			t.Errorf("tree = %q, want %q", doc.Tree, treeNotCheckout)
		}
		if len(doc.Capabilities) == 0 {
			t.Fatal("the copy surface is the point of this scope: the table must render")
		}
		// Every registry row that owns paths must carry them here: the copy
		// column is what a port starts from, and add refuses this tree. Rows
		// for dependency-only capabilities legitimately own nothing.
		var withPaths int
		for _, c := range doc.Capabilities {
			if len(c.Dirs)+len(c.Files) > 0 {
				withPaths++
			}
		}
		if withPaths == 0 {
			t.Error("no row rendered its owned paths: the copy surface is empty")
		}
		if doc.FirstRun != nil {
			t.Error("scaffold first-run must be omitted off-template")
		}
		if len(doc.Rules) == 0 {
			t.Error("must still explain why and what to do instead")
		}
		// Nobody named an intent, and a non-checkout path leaves porting as the
		// only route that can work — the answer must say it defaulted.
		if doc.Intent != intentPort || doc.IntentSource != "default" {
			t.Errorf("intent = (%q, %q), want (port, default)", doc.Intent, doc.IntentSource)
		}
		if len(doc.Next) == 0 || !strings.Contains(doc.Next[0].Run, "export") {
			t.Errorf("route must name the scratch export, got %+v", doc.Next)
		}
	})

	t.Run("no dir keeps the need-only answer", func(t *testing.T) {
		doc := buildAdviseIn("realtime whiteboard", "", "")
		if doc.Scope != scopeTemplate {
			t.Fatalf("scope = %q, want template", doc.Scope)
		}
		if doc.Tree != treeUnknown {
			t.Errorf("tree = %q, want empty (nobody looked)", doc.Tree)
		}
		if doc.Reason != "" {
			t.Errorf("reason = %q, want empty on the template path", doc.Reason)
		}
	})

	t.Run("the template's own tree still answers as template", func(t *testing.T) {
		// A dir probe that finds a real checkout must NOT change the answer.
		doc := buildAdviseIn("realtime whiteboard", templateRootDir(t), "")
		if doc.Scope != scopeTemplate {
			t.Fatalf("scope = %q, want template", doc.Scope)
		}
		if doc.Tree != treeCheckout {
			t.Errorf("tree = %q, want %q", doc.Tree, treeCheckout)
		}
	})
}

// TestAdviseForeignTreeIsItsOwnScope pins the revision that split the fourth
// scope out. "Your need forbids dependencies" and "your path is not a checkout"
// used to share scope=go-standards; they call for different next steps (one
// has no path forward, the other hands over the copy surface and the export
// route), so a caller branching on scope alone was wrong for the case that
// matters most — an app that already exists.
func TestAdviseForeignTreeIsItsOwnScope(t *testing.T) {
	foreign := t.TempDir()
	writeFile(t, foreign+"/go.mod", "module example.com/x\n\ngo 1.22\n")

	byNeed := buildAdviseIn("Go CLI, no dependencies", "", "")
	byPath := buildAdviseIn("realtime whiteboard", foreign, "")

	if byNeed.Scope == byPath.Scope {
		t.Fatalf("the two conditions must not share a scope, both = %q", byNeed.Scope)
	}
	if byNeed.Scope != scopeGoStdlib {
		t.Errorf("need-driven scope = %q, want %q", byNeed.Scope, scopeGoStdlib)
	}
	if byPath.Scope != scopeForeignTree {
		t.Errorf("path-driven scope = %q, want %q", byPath.Scope, scopeForeignTree)
	}
	if byNeed.Reason != reasonStdlibOnly {
		t.Errorf("need-driven reason = %q, want %q", byNeed.Reason, reasonStdlibOnly)
	}
	if byPath.Reason != reasonNotCheckout {
		t.Errorf("path-driven reason = %q, want %q", byPath.Reason, reasonNotCheckout)
	}
	// The scopes differ because the ANSWERS differ: only the foreign-tree one
	// can point at something to take.
	if len(byPath.Capabilities) == 0 {
		t.Error("foreign-tree scope must carry the copy surface")
	}
	if len(byNeed.Capabilities) != 0 {
		t.Error("go-standards scope must not carry the capability table")
	}
}

// templateRootDir walks up from the test's working directory to the checkout
// that contains cmd/web/main.go. Local to this file: it is the only place here
// that needs the real tree rather than a temp copy.
func templateRootDir(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "cmd", "web", "main.go")); statErr == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("walked to the filesystem root without finding cmd/web/main.go")
		}
		dir = parent
	}
}

// TestAdviseTransportNeedMatchesTransportPreset pins the self-queryable
// transport matrix: a need about broadcast/transport must surface the
// realtime-transport preset (runtime switches, nothing to trim).
func TestAdviseTransportNeedMatchesTransportPreset(t *testing.T) {
	doc := buildAdvise("how do I broadcast to all tabs, websocket or sse transport")
	found := false
	for _, p := range doc.Presets {
		if p.Name == "realtime-transport" {
			found = true
		}
	}
	if !found {
		t.Errorf("transport need matched no realtime-transport preset, got %v", presetNames(doc.Presets))
	}
}

func presetNames(ps []advisePreset) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.Name)
	}
	return out
}

func TestAdvisePublicRoomsPresetAndExportBoundary(t *testing.T) {
	doc := buildAdvise("anonymous guest voting workshop retrospective rooms")
	if len(doc.Presets) == 0 || doc.Presets[0].Name != "public-rooms" {
		t.Fatalf("expected public-rooms first preset, got %v", presetNames(doc.Presets))
	}
	steps := portRoute()
	if len(steps) == 0 || !strings.Contains(steps[0].Why, "migrate-app") ||
		!strings.Contains(steps[0].Why, "10 built-in units") {
		t.Errorf("portRoute missing export boundary + migrate-app pointer: %+v", steps)
	}
}
