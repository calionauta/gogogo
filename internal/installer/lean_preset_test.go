package installer

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestLeanPresetAdvertisedAndPlanned pins the lean preset card: ONE canonical
// command in --help, llms.txt, getting-started and advise, and a dry-run of
// that exact command drops every optional servant while keeping core.
func TestLeanPresetAdvertisedAndPlanned(t *testing.T) {
	cmd := leanStartCommand()
	for name, need := range map[string]func(*testing.T) string{
		"--help": func(t *testing.T) string {
			t.Helper()
			out, err := runCLI(t, "--help")
			if err != nil {
				t.Fatalf("--help: %v", err)
			}
			return out
		},
		"llms.txt": func(t *testing.T) string {
			t.Helper()
			raw, err := os.ReadFile("../../llms.txt")
			if err != nil {
				t.Fatal(err)
			}
			return string(raw)
		},
		"docs/getting-started.md": func(t *testing.T) string {
			t.Helper()
			raw, err := os.ReadFile("../../docs/getting-started.md")
			if err != nil {
				t.Fatal(err)
			}
			return string(raw)
		},
	} {
		if !strings.Contains(need(t), cmd) {
			t.Errorf("%s does not carry the lean preset command %q", name, cmd)
		}
	}

	for _, need := range []string{"lean", "minimal", "enxuto"} {
		found := false
		for _, p := range buildAdvise(need).Presets {
			if p.Name == "lean" {
				found = strings.Contains(p.Note, cmd)
				if !found {
					t.Errorf("advise preset for %q lacks the exact command: %q", need, p.Note)
				}
			}
		}
		if !found {
			t.Errorf("advise %q did not return the lean preset with the command", need)
		}
	}

	t.Chdir(t.TempDir())
	args := strings.Fields(cmd)[1:]
	out, err := runCLI(t, args...)
	if err != nil {
		t.Fatalf("advertised lean command failed: %v\n%s", err, out)
	}
	var plan struct {
		KeepUnits []struct {
			ID string `json:"id"`
		} `json:"keepUnits"`
		Without []string `json:"without"`
	}
	if uerr := json.Unmarshal([]byte(out), &plan); uerr != nil {
		t.Fatalf("lean dry-run is not JSON: %v\n%s", uerr, out)
	}
	kept := map[string]bool{}
	for _, u := range plan.KeepUnits {
		kept[u.ID] = true
	}
	for _, id := range leanStartWithout {
		if kept[id] {
			t.Errorf("lean plan kept trimmed unit %q", id)
		}
	}
	for _, id := range []string{"auth", "rbac", "queue", "server", "database", "shell", "recipe"} {
		if !kept[id] {
			t.Errorf("lean plan dropped core id %q (keepUnits=%v)", id, kept)
		}
	}
	t.Logf("lean_units_count=%d lean_plan_bytes=%d", len(plan.KeepUnits), len(out))
}
