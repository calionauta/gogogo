// Capability registry entry for the panorama graph unit.
//
// Split from registry.go for the file-sizes gate; All appends it below.
package capabilities

var graphUnits = []Capability{
	{
		ID:        "graph",
		Droppable: true,
		Kind:      KindServant,
		Summary:   "panorama graph (capabilities + recipes)",
		DependsOn: []string{
			depSounds,
		},
		Dirs: []string{"features/graph", "internal/graph"},
		Files: []string{
			"internal/server/mount_graph.go",
			// The adapters live in the server package and import the graph
			// dirs; dropping graph deletes them even when goakt/dagnats stay.
			"internal/server/mount_graph_dagnats.go",
			"internal/server/mount_graph_presence.go",
		},
		Reason: "--without graph drops the dirs, the mount call, both adapter " +
			"files, the /graph menu entry, the controls.templ link and the graph " +
			"RBAC rows. On gui/full shapes cmd/gui/views.go still imports the " +
			"graph packages, so the trim refuses and names that importer; web, " +
			"api, desktop and mobile shapes prune cmd/gui first.",
	},
}
