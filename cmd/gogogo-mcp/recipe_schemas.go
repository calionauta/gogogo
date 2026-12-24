package main

// Per-tool wire schemas for the recipe lifecycle. recipeArgs stays the shared
// internal shape the handlers (and the protected readonly test) pass around;
// each tool's schema exposes only the fields that verb actually reads.

type recipeInstallArgs struct {
	Src     string `json:"src" jsonschema:"recipe directory, or recipe id for install"`
	Entry   string `json:"entry,omitempty" jsonschema:"optional catalog entry (.yml); src is then the pristine contents directory"`
	Dir     string `json:"dir" jsonschema:"target checkout directory (required)"`
	Format  string `json:"format,omitempty" jsonschema:"text or json (default json for tools)"`
	Confirm bool   `json:"confirm,omitempty" jsonschema:"must be true to apply (preview with dryRun first)"`
	DryRun  bool   `json:"dryRun,omitempty" jsonschema:"print the plan and stop; changes nothing"`
}

type recipeUpdateArgs struct {
	Src     string `json:"src" jsonschema:"recipe directory, or recipe id for update"`
	Entry   string `json:"entry,omitempty" jsonschema:"optional catalog entry (.yml); src is then the pristine contents directory"`
	Dir     string `json:"dir" jsonschema:"target checkout directory (required)"`
	Format  string `json:"format,omitempty" jsonschema:"text or json (default json for tools)"`
	Confirm bool   `json:"confirm,omitempty" jsonschema:"must be true to apply (preview with dryRun first)"`
	DryRun  bool   `json:"dryRun,omitempty" jsonschema:"print the plan and stop; changes nothing"`
}

type recipeUninstallArgs struct {
	ID      string `json:"id" jsonschema:"installed recipe id"`
	Dir     string `json:"dir" jsonschema:"target checkout directory (required)"`
	Format  string `json:"format,omitempty" jsonschema:"text or json (default json for tools)"`
	Confirm bool   `json:"confirm,omitempty" jsonschema:"must be true; without it the tool returns the removal plan"`
}

type recipeEnableArgs struct {
	ID      string `json:"id" jsonschema:"installed recipe id"`
	Dir     string `json:"dir" jsonschema:"target checkout directory (required)"`
	DB      string `json:"db,omitempty" jsonschema:"optional app database path (default TURSO_DB_PATH or <dir>/data/app.db)"`
	Format  string `json:"format,omitempty" jsonschema:"text or json (default json for tools)"`
	Confirm bool   `json:"confirm,omitempty" jsonschema:"must be true"`
}

type recipeDisableArgs struct {
	ID      string `json:"id" jsonschema:"installed recipe id"`
	Dir     string `json:"dir" jsonschema:"target checkout directory (required)"`
	DB      string `json:"db,omitempty" jsonschema:"optional app database path (default TURSO_DB_PATH or <dir>/data/app.db)"`
	Format  string `json:"format,omitempty" jsonschema:"text or json (default json for tools)"`
	Confirm bool   `json:"confirm,omitempty" jsonschema:"must be true"`
}

type recipeStatusArgs struct {
	Dir     string `json:"dir" jsonschema:"target checkout directory (required)"`
	ID      string `json:"id,omitempty" jsonschema:"installed recipe id (omit for every installed recipe)"`
	Catalog string `json:"catalog,omitempty" jsonschema:"optional catalog directory (default: <dir>/catalog)"`
	Format  string `json:"format,omitempty" jsonschema:"text or json (default json for tools)"`
}

type recipeOutdatedArgs struct {
	Dir     string `json:"dir" jsonschema:"target checkout directory (required)"`
	ID      string `json:"id,omitempty" jsonschema:"installed recipe id (omit for every installed recipe)"`
	Catalog string `json:"catalog,omitempty" jsonschema:"optional catalog directory (default: <dir>/catalog)"`
	Format  string `json:"format,omitempty" jsonschema:"text or json (default json for tools)"`
}
