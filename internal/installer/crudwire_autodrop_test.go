package installer

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// crudwireTree is the demo fixture plus the crudwire package and the root
// wiring its unit declares: the template's shapes, with the real marker lines.
func crudwireTree(t *testing.T) string {
	t.Helper()
	root := demoTree(t)
	writeFile(t, filepath.Join(root, "internal/natswire/wire.go"), "package natswire\n")
	writeFile(t, filepath.Join(root, "internal/server/chi.go"), `package server

import (
	"github.com/calionauta/gogogo/internal/natswire"
)

type ChiStack struct {
	// todoRef is the full Register bridge (publisher + consumer) the
	// AttachJetStream step needs; nil when the todo recipe mounted
	// nothing (never on a stock tree).
	todoRef *register.TodoRef
}

func Boot() {
	stack := ChiStack{
		todoRef:        todoRef,
	}
	stack.AttachJetStream(context.Background(), nc, js, cfg.NATS.LeafNodeURL != "")
}

// AttachJetStream installs the cross-instance wiring on js: the CRUD
// publisher on the todo handler and the consumer goroutine.
func (s *ChiStack) AttachJetStream(ctx context.Context, nc *natsio.Conn, js nats.JetStreamLike, leafEdge bool) {
	pub := natswire.NewCrudPublisher(js, instance.ID())
	_ = pub
}
`)
	writeFile(t, filepath.Join(root, "internal/recipe/register/register.go"), `package register

import (
	"github.com/calionauta/gogogo/internal/natswire"
)

type TodoRef struct {
	SetPublisher            func(pub *natswire.CrudPublisher)
	RunCrudConsumer         func(ctx context.Context, js natsio.JetStreamContext, appName, instanceID string) error
}
`)
	writeFile(t, filepath.Join(root, "cmd/web/main.go"), `package main

func run() {
	nc, js := startNATS(cfg)
	stack.AttachJetStream(lifecycleCtx, nc, js, cfg.NATS.LeafNodeURL != "")
	_ = nc
}
`)
	writeFile(t, filepath.Join(root, "cmd/mygo/main.go"), `package main

func startInProcess() {
	stack.AttachJetStream(context.Background(), nc, js, cfg.NATS.LeafNodeURL != "")
}
`)
	return root
}

// TestCrudwireAutoDroppedWithTodo pins the todo→crudwire pairing: dropping the
// todo demo slice takes its servant, root wiring and provenance with it, while
// keeping todo (or recipes all) keeps crudwire. A surviving importer refuses
// the auto-drop with the same error as --without.
func TestCrudwireAutoDroppedWithTodo(t *testing.T) {
	// Default --recipes none drops todo, so crudwire follows.
	root := crudwireTree(t)
	opt := options{dir: root}
	p := planForCrudwire(t, root, opt, true)
	assertCrudwirePlanDropped(t, p)
	applyCrudwireDrops(t, opt, p)
	assertCrudwirePruned(t, root)

	// Explicit --recipes todo keeps the slice and its servant.
	keepRoot := crudwireTree(t)
	keepOpt := options{dir: keepRoot, recipes: recipeTodo}
	kp := planForCrudwire(t, keepRoot, keepOpt, true)
	if containsString(kp.DropRecipes, recipeTodo) {
		t.Fatalf("recipes=todo dropped todo: %v", kp.DropRecipes)
	}
	if !containsString(keptIDs(kp), unitCrudwire) || len(kp.AutoDrop) != 0 {
		t.Errorf("recipes=todo must keep crudwire; keep=%v auto=%v", keptIDs(kp), kp.AutoDrop)
	}

	// --recipes all keeps crudwire too.
	allRoot := crudwireTree(t)
	allOpt := options{dir: allRoot, recipes: recipesAll}
	ap := planForCrudwire(t, allRoot, allOpt, false)
	if !containsString(keptIDs(ap), unitCrudwire) || len(ap.AutoDrop) != 0 {
		t.Errorf("recipes=all must keep crudwire; keep=%v auto=%v", keptIDs(ap), ap.AutoDrop)
	}

	// An explicit keep list that omits todo (chat only) still auto-drops crudwire.
	chatRoot := crudwireTree(t)
	chatOpt := options{dir: chatRoot, recipes: recipeChat}
	cp := planForCrudwire(t, chatRoot, chatOpt, false)
	if !containsString(cp.AutoDrop, unitCrudwire) {
		t.Errorf("recipes=chat AutoDrop = %v, want crudwire (todo dropped)", cp.AutoDrop)
	}

	// Surviving code importing crudwire refuses the auto-drop, naming the file.
	impRoot := crudwireTree(t)
	writeFile(t, filepath.Join(impRoot, "features/custom/x.go"),
		"package custom\n\nimport \"example.com/fixture/internal/natswire\"\n\nvar _ = natswire.CrudSubjectAll\n")
	impOpt := options{dir: impRoot}
	ip := buildPlan("my-app", "acme", impRoot, "web", true)
	if err := applyRecipeSelection(&ip, impOpt); err != nil {
		t.Fatalf("applyRecipeSelection(importer): %v", err)
	}
	err := applyWithoutSelection(&ip, impOpt)
	if err == nil || !strings.Contains(err.Error(), "features/custom/x.go") ||
		!strings.Contains(err.Error(), unitCrudwire) {
		t.Fatalf("expected crudwire refusal naming features/custom/x.go, got %v", err)
	}
}

func planForCrudwire(t *testing.T, root string, opt options, withSelection bool) scaffoldPlan {
	t.Helper()
	p := buildPlan("my-app", "acme", root, "web", true)
	if err := applyRecipeSelection(&p, opt); err != nil {
		t.Fatalf("applyRecipeSelection: %v", err)
	}
	if withSelection {
		if err := applyWithoutSelection(&p, opt); err != nil {
			t.Fatalf("applyWithoutSelection: %v", err)
		}
	}
	return p
}

func assertCrudwirePlanDropped(t *testing.T, p scaffoldPlan) {
	t.Helper()
	if !containsString(p.DropRecipes, recipeTodo) {
		t.Fatalf("DropRecipes = %v, want todo dropped", p.DropRecipes)
	}
	if !containsString(p.AutoDrop, unitCrudwire) {
		t.Errorf("AutoDrop = %v, want crudwire", p.AutoDrop)
	}
	if !containsString(p.Dropped, unitCrudwire) {
		t.Errorf("Dropped = %v, want crudwire", p.Dropped)
	}
	for _, u := range p.Keep {
		if u.ID == unitCrudwire {
			t.Error("plan still lists crudwire as kept after todo dropped")
		}
	}
	if ids := collectRemovedIDs(p); !containsString(ids, unitCrudwire) {
		t.Errorf("provenance ids = %v, want crudwire", ids)
	}
	if paths := collectRemovedPaths(collectRemovedIDs(p), p); !containsString(paths, "internal/natswire") {
		t.Errorf("provenance paths = %v, want internal/natswire", paths)
	}
}

func applyCrudwireDrops(t *testing.T, opt options, p scaffoldPlan) {
	t.Helper()
	// Apply the drops to the fixture: the package and its wiring are gone.
	if err := pruneReferenceRecipes(opt, p.DropRecipes, nil); err != nil {
		t.Fatalf("pruneReferenceRecipes: %v", err)
	}
	if err := pruneWithoutUnits(opt, p.droppedUnitIDs(), nil); err != nil {
		t.Fatalf("pruneWithoutUnits: %v", err)
	}
}

func assertCrudwirePruned(t *testing.T, root string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, "internal/natswire")); !os.IsNotExist(err) {
		t.Error("internal/natswire survived the todo drop")
	}
	for _, rel := range []string{
		"internal/server/chi.go", "internal/recipe/register/register.go",
		"cmd/web/main.go", "cmd/mygo/main.go",
	} {
		body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		for _, dead := range []string{"natswire", "AttachJetStream("} {
			if strings.Contains(string(body), dead) {
				t.Errorf("%s still carries %q after crudwire was dropped:\n%s", rel, dead, body)
			}
		}
	}
	web, _ := os.ReadFile(filepath.Join(root, "cmd/web/main.go"))
	if !strings.Contains(string(web), "nc, _ := startNATS(cfg)") {
		t.Errorf("cmd/web/main.go did not release the unused js value:\n%s", web)
	}
}

func containsString(list []string, want string) bool {
	return slices.Contains(list, want)
}

func keptIDs(p scaffoldPlan) []string {
	out := make([]string, 0, len(p.Keep))
	for _, u := range p.Keep {
		out = append(out, u.ID)
	}
	return out
}
