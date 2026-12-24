// Capability registry entries for the domain-event, analytics and runtime
// recipe-state seams.
//
// Split from registry.go for the file-sizes gate; All appends it below. All
// three are servants: the binary works without them, and the capability they
// serve (hooks, an analytics provider, the admin runtime switch) stops.
package capabilities

var eventsUnits = []Capability{
	{
		ID:      "events",
		Kind:    KindServant,
		Summary: "in-process domain event bus + outbound sinks (webhook, analytics)",
		Dirs:    []string{"internal/events"},
		Files:   []string{"internal/server/event_sinks.go"},
		Reason: "Not offered by --without: the bus type is a core contract in " +
			"internal/recipe/register.Deps, internal/server/route.go and interaction.go, " +
			"and features/config handlers emit through it. Manual removal deletes the " +
			"bus, internal/server/event_sinks.go, those wiring lines and EVENTS_* in " +
			"config/events.go. Outbound sinks are opt-in at runtime (empty " +
			"EVENTS_WEBHOOK_URL / ANALYTICS_PROVIDER=none), so events stay in-process " +
			"and security_events remains the durable audit trail.",
		Note: "Best-effort delivery in this cut: a durable outbox is the next step, " +
			"and this package is the seam that turns that into a sink, not a rewrite " +
			"(docs/hooks-analytics.md).",
	},
	{
		ID:        "analytics",
		Droppable: true,
		Kind:      KindServant,
		Summary:   "analytics provider sink for the event bus (off by default)",
		Dirs:      []string{"internal/analytics"},
		Files: []string{
			"internal/server/analytics.go",
			"internal/server/analytics_boot_test.go",
		},
		DependsOn:  []string{"events"},
		RuntimeOff: "ANALYTICS_PROVIDER=none",
		Reason: "--without analytics drops internal/analytics, the beacon route " +
			"(internal/server/analytics.go), its sink and page middleware wiring, " +
			"and the /api/analytics policy row. It needs the events servant: without " +
			"a bus there is no event to capture, which is why the dependency points " +
			"that way. The ANALYTICS_* config keys stay inert.",
		Note: "Off by default and key-gated: a provider with no key falls back to " +
			"none, so a typo never sends events somewhere unexpected.",
	},
	{
		ID:        "recipestate",
		Kind:      KindServant,
		Summary:   "runtime recipe enable/disable: the one reader of recipe_state",
		Dirs:      []string{"internal/recipestate"},
		DependsOn: []string{"recipe"},
		Reason: "Not offered by --without: features/config/handlers reads the state " +
			"for the Units table and toggle, and the boot switch plus the recipe " +
			"enable/disable MCP commands depend on it. Manual removal deletes the " +
			"reader, internal/server/recipe_state.go, the toggle and SetRecipeState; " +
			"the recipe_state migration stays as append-only residue. Without it every " +
			"installed recipe mounts, the pre-switch behavior.",
		Note: "The boot switch and the admin Units table read the same predicate, so a " +
			"disabled recipe cannot be shown as enabled. Evaluated once at boot on " +
			"purpose: a disabled unit must not start its workers or tickers.",
	},
}
