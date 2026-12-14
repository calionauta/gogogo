package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestScaffoldPlanPassesWithoutAndPositiveRecipes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/demo\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, _, err := handleScaffoldPlan(context.Background(), nil, scaffoldArgs{
		Name:    "my-app",
		Owner:   "acme",
		Dir:     dir,
		Shape:   "web",
		Recipes: "kiosk",
		Without: "dagnats,offline-sync",
	})
	if err != nil {
		t.Fatalf("handleScaffoldPlan: %v", err)
	}
	var plan struct {
		Recipes     string   `json:"recipes"`
		Without     []string `json:"without"`
		DropRecipes []string `json:"dropRecipes"`
		KeepRecipes []struct {
			ID string `json:"id"`
		} `json:"keepRecipes"`
	}
	if err := json.Unmarshal([]byte(toolText(t, res)), &plan); err != nil {
		t.Fatalf("unmarshal plan: %v", err)
	}
	if plan.Recipes != "kiosk" {
		t.Errorf("recipes = %q, want kiosk", plan.Recipes)
	}
	if !slices.Equal(plan.Without, []string{"dagnats", "offline-sync"}) {
		t.Errorf("without = %v, want [dagnats offline-sync]", plan.Without)
	}
	if len(plan.KeepRecipes) != 1 || plan.KeepRecipes[0].ID != "kiosk" {
		t.Errorf("keepRecipes = %+v, want only kiosk", plan.KeepRecipes)
	}
	if !slices.Contains(plan.DropRecipes, "todo") {
		t.Errorf("dropRecipes = %v, want todo dropped", plan.DropRecipes)
	}
}

func TestAdviseStackSupportsMigrateAppAndPublicRooms(t *testing.T) {
	res, _, err := handleAdvise(context.Background(), nil, adviseArgs{
		Need:   "anonymous guest voting workshop",
		Intent: "migrate-app",
	})
	if err != nil {
		t.Fatalf("handleAdvise: %v", err)
	}
	text := toolText(t, res)
	if !strings.Contains(text, `"intent": "migrate-app"`) {
		t.Errorf("expected migrate-app intent in JSON:\n%s", text)
	}
	if !strings.Contains(text, `"name": "public-rooms"`) {
		t.Errorf("expected public-rooms preset in JSON:\n%s", text)
	}
}
