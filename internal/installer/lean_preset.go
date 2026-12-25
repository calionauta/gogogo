// Installer engine: the one canonical lean scaffold preset.
package installer

import "strings"

// leanStartWithout is the canonical lean preset's trim list: optional
// servants safe to drop on a web/API shape (TOG-14 evaluated license/cloudcfg,
// notify, events, recipestate and kept them; goakt/whiteboard ride the
// --recipes none drop). help, advise, llms.txt and getting-started print the
// same line from here.
var leanStartWithout = []string{
	unitDagnats, unitCredits, unitSounds, unitSearch,
	unitPerf, unitOfflineSync, unitAnalytics, unitGraph,
}

// leanStartFlags is the flag half of the lean preset, shared with the
// migrate-app route so neither copy drifts.
func leanStartFlags() string {
	return "--shape web --recipes none --without " + strings.Join(leanStartWithout, ",")
}

// leanStartCommand is the ONE advertised lean scaffold command: a dry-run
// preview; switch --dry-run to --yes to apply.
func leanStartCommand() string {
	return "gogogo --name my-app --owner myorg " + leanStartFlags() +
		" --no-tui --dry-run --format json --dir ./my-app"
}
