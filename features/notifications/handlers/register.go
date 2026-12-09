// The inbox slice mounts itself through the recipe seam.
package handlers

import (
	"context"
	"encoding/json"

	"github.com/calionauta/gogogo/features/notifications"
	"github.com/calionauta/gogogo/internal/auth"
	"github.com/calionauta/gogogo/internal/delivery"
	"github.com/calionauta/gogogo/internal/delivery/notify"
	"github.com/calionauta/gogogo/internal/notifyapi"
	"github.com/calionauta/gogogo/internal/recipe"
	"github.com/calionauta/gogogo/internal/recipe/register"
)

// Register builds the inbox handler and hands its declaration to the seam.
// The bus and the handle the root needs (session stream feed, DagNats
// worker) are published through d.InboxRef so the root never imports this
// package (the self-mounting gate).
func Register(reg *recipe.Registry, d register.Deps) {
	bus := notifications.NewBus()
	h := NewHandler(d.Auth, d.Cfg, bus, buildRouter(d))
	reg.Add(h.Recipe())
	// The inbox belongs to the engine. Without one (trimmed build, or a
	// deployment that never started notify) the page renders nothing and
	// Deliver refuses, rather than the app growing a second store.
	if d.Notify != nil {
		h.SetInbox(newNotifyInbox(notifyapi.NewInProcess(d.Notify, notifyapi.MountPath, d.Cfg.Notify.APIKeyPath)))
	}
	if d.Panels != nil && h.inbox != nil {
		*d.Panels = append(*d.Panels, NewInboxPanel(h.inbox))
	}
	if d.InboxRef != nil {
		d.InboxRef.Bus = bus
		d.InboxRef.Deliver = func(ctx context.Context, dd any) error {
			del, ok := dd.(notifications.Delivery)
			if !ok {
				return nil
			}
			return h.Deliver(ctx, del)
		}
		d.InboxRef.SetRunStarter = func(r any) {
			rs, ok := r.(notifications.RunStarter)
			if !ok {
				return
			}
			h.SetRunStarter(rs)
		}
		d.InboxRef.Wired = func() bool { return h.Wired() }
		if h.inbox != nil {
			d.InboxRef.Unread = h.inbox.Unread
		}
	}
	// A declared `source: api` reading names a path on the engine's machine
	// API; this slice owns that surface, so it is the one that decodes it.
	if d.APIRef != nil && d.Notify != nil {
		d.APIRef.Read = feedReading(d)
	}
}

// feedReading answers an api metric for this slice. The dashboard declares the
// path and the owner; the count lives in the feed's own envelope, so the decode
// belongs here rather than in the declaration.
func feedReading(d register.Deps) func(ctx context.Context, recipeID, path string) (int, bool) {
	client := notifyapi.NewInProcess(d.Notify, notifyapi.MountPath, d.Cfg.Notify.APIKeyPath)
	return func(ctx context.Context, recipeID, path string) (int, bool) {
		if recipeID != RecipeID {
			return 0, false // another slice's surface, not this one's
		}
		raw, err := client.Get(ctx, path)
		if err != nil {
			return 0, false
		}
		var feed struct {
			TotalCount int `json:"totalCount"`
		}
		if uerr := json.Unmarshal(raw, &feed); uerr != nil {
			return 0, false
		}
		return feed.TotalCount, true
	}
}

// buildRouter resolves the email transport from config. Kept here (not in
// the root) so the unit owns its delivery wiring; "off" returns an empty
// router, which records skipped/provider rather than dropping silently.
func buildRouter(d register.Deps) *delivery.Router {
	switch d.Cfg.Delivery.Transport {
	case "smtp":
		mailer := auth.NewSMTPMailer(d.Cfg.Auth.SMTP.Addr, d.Cfg.Auth.SMTP.From,
			d.Cfg.Auth.SMTP.Username, d.Cfg.Auth.SMTP.Password)
		return delivery.NewRouter(map[delivery.Channel]delivery.Sender{
			delivery.ChannelEmail: delivery.NewFunc("smtp", func(_ context.Context, m delivery.Message) error {
				return mailer(m.To, m.Subject, m.Body)
			}),
		})
	case "notify":
		return delivery.NewRouter(map[delivery.Channel]delivery.Sender{
			delivery.ChannelEmail: notifySender(d),
		})
	default:
		return delivery.NewRouter(nil)
	}
}

// notifySender picks the wiring the deployment has: the engine mounted in this
// process when the root handed one over, an external engine otherwise. Only the
// first needs the key file, and nothing downstream branches on which it got.
func notifySender(d register.Deps) delivery.Sender {
	if d.Notify != nil && d.Cfg.Delivery.Notify.KeyFile != "" {
		return notify.NewEmbedded(d.Notify, d.Cfg.Delivery.Notify.KeyFile)
	}
	return notify.New(d.Cfg.Delivery.Notify.URL, d.Cfg.Delivery.Notify.APIKey)
}
