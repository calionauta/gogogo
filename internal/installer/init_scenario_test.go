package installer

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The lean core of a real evolve prompt — a live session app: facilitator and
// participants in a shared room, anonymous local-first use, optional login and
// persistence — selects a minimal web base. This is the init scenario: the
// default fast proof must bring the product-specific base up quickly, and the
// tree must end lean (demo slices trimmed, the units the brief needs present,
// the dropped ones offered back by profile.next).
func TestScaffoldLeanInitScenario(t *testing.T) {
	requireTemplateIdentity(t)
	if testing.Short() {
		t.Skip("real scaffold fast proof")
	}
	repo := templateRootDir(t)
	dst := filepath.Join(t.TempDir(), "sessao-viva")
	if err := copyTree(repo, dst); err != nil {
		t.Fatalf("copyTree: %v", err)
	}
	var buf bytes.Buffer
	args := []string{
		"--name", "sessao-viva",
		"--owner", "calionauta",
		"--no-tui", "--yes",
		"--shape", "web",
		"--recipes", "none",
		"--without", "credits,dagnats,genui,goakt,search,sounds,perf",
		"--locales", "pt-BR",
		"--dir", dst,
		"--format", "json",
	}
	start := time.Now()
	err := Run(t.Context(), args, strings.NewReader(""), &buf)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("lean init failed: %v\noutput:\n%s", err, buf.String())
	}
	var env struct {
		BuildOk bool `json:"buildOk"`
	}
	if jerr := json.Unmarshal(buf.Bytes(), &env); jerr != nil {
		t.Fatalf("envelope not JSON: %v", jerr)
	}
	if !env.BuildOk {
		t.Fatalf("buildOk false:\n%s", buf.String())
	}
	t.Logf("init_seconds=%.1f", elapsed.Seconds())
	if elapsed > 60*time.Second {
		t.Errorf("lean init took %.1fs, over the 60s regression ceiling", elapsed.Seconds())
	}
	p, perr := Profile(dst)
	if perr != nil {
		t.Fatalf("Profile: %v", perr)
	}
	if p.Tree != profileScaffold {
		t.Errorf("tree = %q, want scaffold", p.Tree)
	}
	states := map[string]string{}
	for _, u := range p.Units {
		states[u.ID] = u.State
	}
	// The brief needs realtime fan-out (nats), persistence (database/auth) and
	// local-first anonymous state (offline-sync): all present. dagnats is the
	// durable-workflow worker, not the live room transport, so it is trimmed.
	for _, id := range []string{"nats", "database", "auth", "offline-sync", "datastar"} {
		if states[id] != unitPresent {
			t.Errorf("unit %s state = %q, want present (the brief needs it)", id, states[id])
		}
	}
	// Demo slices and the explicitly trimmed units are gone, measured as trimmed.
	for _, id := range []string{"todo", "chat", "credits", "dagnats", "genui", "goakt", "sounds", "search", "perf"} {
		if states[id] != unitTrimmed {
			t.Errorf("unit %s state = %q, want trimmed", id, states[id])
		}
	}
	if !slices.Contains(p.Next, "todo") {
		t.Errorf("next = %v, want the trimmed dependency-free todo offered back", p.Next)
	}
}
