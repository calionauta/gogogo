package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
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
	var doc struct {
		Intent  string `json:"intent"`
		Presets []struct {
			Name string `json:"name"`
		} `json:"presets"`
	}
	if err := json.Unmarshal([]byte(toolText(t, res)), &doc); err != nil {
		t.Fatalf("advise_stack is not JSON: %v", err)
	}
	if doc.Intent != "migrate-app" {
		t.Errorf("intent = %q, want migrate-app", doc.Intent)
	}
	names := make([]string, 0, len(doc.Presets))
	for _, p := range doc.Presets {
		names = append(names, p.Name)
	}
	if !slices.Contains(names, "public-rooms") {
		t.Errorf("presets = %v, want public-rooms", names)
	}
}
