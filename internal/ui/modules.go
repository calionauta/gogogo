// The one shell's module registry.
//
// Every destination in the app is a Module value. Adding a 9th surface is one
// entry here, not a layout change (that is criterion C-3 of the revamp brief:
// tmp/gogogo-ui-revamp/interfaces/selected-interface.md). The shell renders
// whatever this slice returns, grouped and filtered by role, so the sidebar can
// never disagree with the routes the mux actually serves.
//
// Order is deliberate and user-visible: collab surfaces first (the common
// paths), then the LLM demos, then the operator surfaces.
package ui

import "github.com/calionauta/gogogo/internal/rbac"

// Module is one destination in the shell.
type Module struct {
	ID    string // route suffix + active marker, e.g. "todo"
	Title string // sidebar label and module header title
	Group string // GroupCollab | GroupAI | GroupOperate
	Icon  string // icon catalog key (material-symbols:* in internal/icon)
	URL   string // link target
	Admin bool   // only visible to admins; the route stays RBAC-enforced
	// Pinned renders above the first group heading, with no heading of its
	// own: the inbox is the rail's always-on surface, not a member of a
	// themed block. A pinned module carries no Group.
	Pinned bool
	// MenuOnly keeps the module out of the rail and makes it reachable from
	// the account menu only. Platform surfaces (Config, Graph) are
	// not daily destinations: they sit under Account, where the rest of the
	// account surface lives. Dashboard is Pinned below Inbox in the rail.
	// Each MenuOnly entry is hardcoded in authviews.UserMenu behind the
	// same role gate as its route policy.
	MenuOnly bool
}

// ModuleInbox is the one module the rail decorates with a live count. The id
// is spelled once here: modules.go, the shell and the notifications fragment
// all address the same destination.
const ModuleInbox = "notifications"

// Group labels, in render order.
const (
	GroupCollab  = "Collab"
	GroupAI      = "AI"
	GroupOperate = "Operate"
)

// Modules is the single source for the shell's navigation. It mirrors
// internal/server's route mounts; a module whose route is trimmed out of a
// build is expected to be trimmed here too (the capability registry owns that
// decision, not this list).
//
// IDs stay string literals: the installer trims destinations by matching
// `{ID: "..."` lines, and `add` restores them the same way — a const would
// hide the line from both.
var Modules = []Module{
	{
		ID: ModuleInbox, Title: "Inbox", Pinned: true,
		Icon: "material-symbols:notifications", URL: "/notifications",
	},
	{ID: "dashboard", Title: "Dashboard", Pinned: true, Icon: "material-symbols:grid-view", URL: "/dashboard"},
	//nolint:goconst // installer trims destinations by this literal
	{ID: "todo", Title: "Todo", Group: GroupCollab, Icon: "material-symbols:checklist", URL: "/todo"},
	//nolint:goconst // installer trims destinations by this literal
	{ID: "whiteboard", Title: "Whiteboard", Group: GroupCollab, Icon: "material-symbols:draw", URL: "/whiteboard"},
	//nolint:goconst // installer trims destinations by this literal
	{ID: "notes", Title: "Notes", Group: GroupCollab, Icon: "material-symbols:description", URL: "/notes"},
	{ID: "chat", Title: "Chat", Group: GroupAI, Icon: "material-symbols:forum", URL: "/chat"},
	{ID: "review", Title: "Review", Group: GroupAI, Icon: "material-symbols:fact-check", URL: "/review"},
	{ID: "room", Title: "Room", Group: GroupOperate, Icon: "material-symbols:groups", URL: "/room"},
	{ID: "graph", Title: "Graph", Icon: "material-symbols:share", URL: "/graph", MenuOnly: true},
	{
		ID: "admin-dashboard", Title: "Admin dashboard", Admin: true, MenuOnly: true,
		Icon: "material-symbols:grid-view", URL: "/admin/dashboard",
	},
	{ID: "config", Title: "Config", Admin: true, MenuOnly: true, Icon: "material-symbols:settings", URL: "/config"},
}

// viewerModules are the destinations the viewer role may see (the RBAC demo:
// collab only — the viewer policy denies AI + Room + operator paths, so
// offering them would render destinations that 403 on open). Kept as a map,
// not a Module field, so every entry stays a single `{ID: ...}` line: the
// installer trims destinations by matching those lines. New modules default
// to hidden from viewers (fail-closed affordance); visibility_policy_test.go
// pins nav/policy parity per role, so a policy grant/removal fails naming
// the pair. A stale entry for a trimmed module is inert (Visible iterates
// Modules, and `add` restores the same `{ID: ...}` line).
var viewerModules = map[string]bool{"dashboard": true, "todo": true, "whiteboard": true, "notes": true}

// Visible returns the modules the given role may see in the rail. An empty
// role (guest) sees the non-admin surfaces, matching the navbar's previous
// behaviour; the route itself is still enforced by the RBAC policy. MenuOnly
// modules never render here: their entry point is the account menu.
func Visible(role string) []Module {
	out := make([]Module, 0, len(Modules))
	for _, m := range Modules {
		if m.MenuOnly {
			continue
		}
		if m.Admin && !rbac.IsAdmin(role) {
			continue
		}
		if rbac.IsViewer(role) && !viewerModules[m.ID] {
			continue
		}
		out = append(out, m)
	}
	return out
}

// Reachable returns the ids of the destinations the given role may open:
// the set Visible offers, as a lookup.
//
// The dashboard grid uses it to decide which cards may carry a link. A card
// whose destination the role cannot open shows its numbers and no button —
// a link that 403s is a broken promise, the same rule the rail follows.
func Reachable(role string) map[string]bool {
	out := make(map[string]bool, len(Modules))
	for _, m := range Visible(role) {
		out[m.ID] = true
	}
	return out
}

// ModuleGroup is one labelled block of the sidebar. The pinned block has an
// empty label: it renders before the first heading, without one.
type ModuleGroup struct {
	Label   string
	Modules []Module
}

// Grouped returns the visible modules grouped in render order: the pinned
// block first (no heading — the inbox reads as the rail's own surface), then
// the labelled groups, dropping empty ones (so a role that only sees Collab
// renders one heading, not three).
func Grouped(role string) []ModuleGroup {
	visible := Visible(role)
	var out []ModuleGroup
	var pinned []Module
	for _, m := range visible {
		if m.Pinned {
			pinned = append(pinned, m)
		}
	}
	if len(pinned) > 0 {
		out = append(out, ModuleGroup{Modules: pinned})
	}
	for _, label := range []string{GroupCollab, GroupAI, GroupOperate} {
		var group []Module
		for _, m := range visible {
			if !m.Pinned && m.Group == label {
				group = append(group, m)
			}
		}
		if len(group) > 0 {
			out = append(out, ModuleGroup{Label: label, Modules: group})
		}
	}
	return out
}

// ByID returns the module with the given id. ok is false when a page renders
// under an id that is not a destination (the landing page, the login page:
// both are Decide surfaces outside the shell, so they never call ByID).
func ByID(id string) (Module, bool) {
	for _, m := range Modules {
		if m.ID == id {
			return m, true
		}
	}
	return Module{}, false
}

const maxDockModules = 3

func dockModules(role string) []Module {
	visible := Visible(role)
	byID := make(map[string]Module, len(visible))
	for _, m := range visible {
		byID[m.ID] = m
	}
	third := "chat"
	if rbac.IsViewer(role) {
		third = "notes"
	}
	out := make([]Module, 0, maxDockModules)
	picked := make(map[string]bool, maxDockModules)
	for _, id := range []string{"todo", "whiteboard", third} {
		if m, ok := byID[id]; ok {
			out = append(out, dockModuleTitle(m))
			picked[id] = true
		}
	}
	for _, pinnedPass := range []bool{false, true} {
		for _, m := range visible {
			if len(out) >= maxDockModules {
				return out
			}
			if picked[m.ID] || m.Pinned != pinnedPass {
				continue
			}
			out = append(out, dockModuleTitle(m))
			picked[m.ID] = true
		}
	}
	return out
}

func dockModuleTitle(m Module) Module {
	if m.ID == "whiteboard" {
		m.Title = "Board"
	}
	return m
}
