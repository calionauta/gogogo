package installer

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWithoutValidationAndPlanKeep(t *testing.T) {
	root := demoTree(t)
	if err := applyWithoutSelection(&scaffoldPlan{}, options{dir: root, without: "unknown-unit"}); err == nil {
		t.Fatal("expected unknown --without error")
	}
	p := scaffoldPlan{
		Keep: []keptUnit{
			{ID: "dagnats"},
			{ID: "credits"},
			{ID: "sounds"},
			{ID: "offline-sync"},
			{ID: "auth"},
		},
	}
	if err := applyWithoutSelection(&p, options{dir: root, without: "offline-sync, credits, dagnats"}); err != nil {
		t.Fatalf("applyWithoutSelection: %v", err)
	}
	if len(p.Without) != 3 || p.Without[0] != "credits" || p.Without[2] != "offline-sync" {
		t.Fatalf("Without = %v, want sorted [credits dagnats offline-sync]", p.Without)
	}
	kept := map[string]bool{}
	for _, u := range p.Keep {
		kept[u.ID] = true
	}
	if kept["dagnats"] || kept["credits"] || kept["offline-sync"] || !kept["auth"] || !kept["sounds"] {
		t.Errorf("unexpected kept capabilities after --without: %+v", kept)
	}
}

func TestWithoutRefusesSurvivingImporter(t *testing.T) {
	root := demoTree(t)
	writeFile(t, filepath.Join(root, "features/custom/x.go"),
		"package custom\n\nimport \"example.com/fixture/internal/search\"\n\nvar _ = search.Modes\n")
	writeFile(t, filepath.Join(root, "internal/search/x.go"), "package search\n")
	err := applyWithoutSelection(&scaffoldPlan{}, options{dir: root, without: "search"})
	if err == nil || !strings.Contains(err.Error(), "features/custom/x.go") {
		t.Fatalf("expected importer refusal naming features/custom/x.go, got %v", err)
	}

	// Keeping todo via `--recipes todo` leaves todo/handlers/register.go importing internal/search.
	writeFile(t, filepath.Join(root, "features/todo/handlers/register.go"),
		"package handlers\n\nimport \"example.com/fixture/internal/search\"\n\nvar _ = search.Modes\n")
	pTodo := scaffoldPlan{KeepRecipes: []recipePin{{ID: "todo"}}}
	err = applyWithoutSelection(&pTodo, options{dir: root, without: "search"})
	if err == nil || !strings.Contains(err.Error(), "features/todo/handlers/register.go") {
		t.Fatalf("expected search removal refusal while todo is kept, got %v", err)
	}
}

func TestPruneOfflineSyncStripsAssetsAndShell(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "internal/components/assets.templ"), "package components\n\n"+
		"<link rel=\"stylesheet\" href=\"a.css\"/>\n"+
		"<script defer src=\"offline-policy.js\"></script>\n"+
		"<script defer src=\"offline-views.js\"></script>\n"+
		"<script defer src=\"offline-outbox.js\"></script>\n"+
		"<script defer src=\"datastar.js\"></script>\n")
	writeFile(t, filepath.Join(root, "internal/ui/shell.templ"), "package ui\n\n"+
		"@components.OfflineSyncScript(d.OfflineSync)\n"+
		"@components.OfflineBanner(d.OfflineSync, d.Email)\n"+
		"@components.OutboxRetireScript(d.OfflineSync)\n"+
		"@components.ToastContainer()\n")
	for _, f := range offlineSyncStaticFiles {
		writeFile(t, filepath.Join(root, filepath.FromSlash(f)), "// js\n")
	}
	if err := pruneOfflineSync(root, nil); err != nil {
		t.Fatalf("pruneOfflineSync: %v", err)
	}
	assets, _ := os.ReadFile(filepath.Join(root, "internal/components/assets.templ"))
	for _, sub := range []string{"offline-policy.js", "offline-views.js", "offline-outbox.js"} {
		if strings.Contains(string(assets), sub) {
			t.Errorf("assets.templ still references %s", sub)
		}
	}
	shell, _ := os.ReadFile(filepath.Join(root, "internal/ui/shell.templ"))
	for _, sub := range offlineSyncShellLines {
		if strings.Contains(string(shell), sub) {
			t.Errorf("shell.templ still calls %s", sub)
		}
	}
	for _, f := range offlineSyncStaticFiles {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f))); !os.IsNotExist(err) {
			t.Errorf("%s survived offline-sync trim", f)
		}
	}
}

func TestScaffoldWebRecipesNoneWithoutBuildProof(t *testing.T) {
	requireTemplateIdentity(t)
	if testing.Short() {
		t.Skip("real scaffold build proof")
	}
	repo := templateRootDir(t)
	dst := filepath.Join(t.TempDir(), "bussola-test")
	if err := copyTree(repo, dst); err != nil {
		t.Fatalf("copyTree: %v", err)
	}

	var buf bytes.Buffer
	args := []string{
		"--name", "bussola-test",
		"--owner", "calionauta",
		"--no-tui",
		"--yes",
		"--shape", "web",
		"--recipes", "none",
		"--without", "dagnats,credits,sounds,search,perf,offline-sync",
		"--locales", "pt-BR",
		"--dir", dst,
		"--format", "json",
		"--verify", // this test keeps the generated tree's gate suite covered
	}
	if err := Run(t.Context(), args, strings.NewReader(""), &buf); err != nil {
		t.Fatalf("scaffold failed: %v\noutput:\n%s", err, buf.String())
	}

	var env struct {
		BuildOk  bool   `json:"buildOk"`
		BuildErr string `json:"buildError"`
		Plan     struct {
			Shape        string   `json:"shape"`
			ShapeOrphans []string `json:"shapeOrphans"`
			Without      []string `json:"without"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(buf.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal envelope: %v\n%s", err, buf.String())
	}
	if !env.BuildOk {
		t.Fatalf("buildOk=false: %s", env.BuildErr)
	}

	gomod, err := os.ReadFile(filepath.Join(dst, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for _, droppedMod := range []string{
		"github.com/danmestas/dagnats",
		"github.com/danmestas/notify",
		"github.com/arl/statsviz",
		"github.com/calionauta/loro-go",
		"github.com/tochemey/goakt/v4",
		"github.com/calionauta/ai-credits",
		"github.com/firebase/genkit/go",
	} {
		if strings.Contains(string(gomod), droppedMod) {
			t.Errorf("go.mod still contains %q after trim", droppedMod)
		}
	}

	for _, gone := range []string{
		"features/app", "internal/dagnats", "internal/goakt",
		"internal/collab", "internal/perf", "internal/search",
		"features/credits", "features/sounds",
		"web/resources/static/offline-outbox.js",
	} {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(gone))); !os.IsNotExist(err) {
			t.Errorf("%s survived --shape web --recipes none --without ...", gone)
		}
	}

	assets, _ := os.ReadFile(filepath.Join(dst, "internal/components/assets.templ"))
	for _, line := range offlineSyncAssetLines {
		if strings.Contains(string(assets), line) {
			t.Errorf("assets.templ still references %s", line)
		}
	}
	shell, _ := os.ReadFile(filepath.Join(dst, "internal/ui/shell.templ"))
	for _, line := range offlineSyncShellLines {
		if strings.Contains(string(shell), line) {
			t.Errorf("shell.templ still calls %s", line)
		}
	}
	agents, _ := os.ReadFile(filepath.Join(dst, "AGENTS.md"))
	if !strings.Contains(string(agents), "features/app") {
		t.Errorf("AGENTS.md removed-paths missing features/app:\n%s", agents)
	}

	if out, err := runIn(t.Context(), dst, "go", testVerb, countOnceFlag,
		"./internal/ui/...", "./internal/auth/...", "./internal/rbac/...", "./internal/components/..."); err != nil {
		t.Fatalf("trimmed unit tests failed: %v\n%s", err, out)
	}
}
