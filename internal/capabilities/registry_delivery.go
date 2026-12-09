// Capability registry entries for the delivery slice.
//
// Split from registry.go for the file-size gate, the same reason the table
// lives in its own file: the slice can grow without pushing the shared table
// over the limit.
package capabilities

// deliveryUnits are appended to All: notifications (the product) and delivery
// (the transport seam it depends on through an injected Sender).
var deliveryUnits = []Capability{
	{
		ID:       "notifications",
		Kind:     KindFeature,
		Summary:  "inbox + durable reminders (DagNats sleep → notify message)",
		Dirs:     []string{"features/notifications"},
		Register: "features/notifications/handlers",
		Actions:  []string{verbRead, verbReadAll, verbRemind, verbUnread},
		ActionParams: map[string][]string{
			verbRemind: {paramText, "delay", "channels"},
		},
		ActionPathParams: map[string][]string{
			verbRead:   {"id"},
			verbUnread: {"id"},
		},
		DependsOn: []string{
			depSounds,
		},
		Reason: "Removal is manual: delete this unit, the sidebar entry in " +
			"internal/ui/modules.go (Pinned), the rail count middleware and the " +
			"session-stream feed in internal/server/inbox_badge.go plus their " +
			"r.Use / SetSessionStreamExtras lines in internal/server/chi.go and " +
			"internal/server/delivery.go, the operator middleware's engine " +
			"argument in chi.go (the console link reads this handler's Wired), " +
			"the badge refresh button in " +
			"internal/ui/inbox.templ and its route in the handler, the " +
			"reminder definition in " +
			"internal/dagnats/reminder.go, the reminder-seed and notification-deliver " +
			"workers plus the onboarding welcome call and the startDagNats argument in " +
			"cmd/web/dagnats.go. Migrations 0015 and 0019 stay (append-only): " +
			"0019 already dropped the table once the engine took the inbox over, so " +
			"there is nothing left to drop. The transport seam is the separate " +
			"`delivery` servant.",
		Files: []string{"internal/server/inbox_badge.go"},
	},
	{
		ID:   "delivery",
		Kind: KindServant,
		Summary: "delivery transport seam: channels (email today) carried by a " +
			"provider (smtp, or the embedded notify engine — an external one via NOTIFY_URL)",
		RuntimeOff: "DELIVERY_TRANSPORT=off",
		Dirs:       []string{"internal/delivery"},
		Files:      []string{"internal/server/delivery.go"},
		Note: "Without it the inbox still works: the form drops the external " +
			"channel checkbox, and a delivery that asked for one is recorded " +
			"skipped/provider. The template ships in_app and email only; other " +
			"channel values are data a provider may know, not a gogogo surface. " +
			"in_app is never a sender, which keeps one owner for the inbox.",
	},
}
