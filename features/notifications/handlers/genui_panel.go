// The inbox feature's native panel: one file that makes reminders
// answerable from Chat. Same contract as the todo reference
// (features/todo/handlers/genui_panel.go): Render returns the feature's own
// Inbox component, Fill owns the rows, the model picks only the slice.
package handlers

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/a-h/templ"

	"github.com/calionauta/gogogo/features/notifications"
	notificationscomp "github.com/calionauta/gogogo/features/notifications/components"

	"github.com/calionauta/gogogo/internal/prompts"
)

const (
	scopeAll    = "all"
	scopeUnread = "unread"
)

const propScope = "scope"

// InboxPanel is the app's own inbox_list panel.
type InboxPanel struct {
	Inbox notifications.Inbox
}

// NewInboxPanel builds the provider. A nil inbox is a wiring bug, not a
// degradation: the handler that owns the page panics on nil too.
func NewInboxPanel(inbox notifications.Inbox) *InboxPanel {
	if inbox == nil {
		panic("notifications: NewInboxPanel with nil inbox")
	}
	return &InboxPanel{Inbox: inbox}
}

// Component implements comp.PanelProvider.
func (p *InboxPanel) Component() string { return "inbox_list" }

// Prompt implements comp.PanelProvider: when the model should pick it.
func (p *InboxPanel) Prompt() string {
	return prompts.Text("panels/inbox-list")
}

// HomePage implements comp.PanelHomer: the page that owns this data in full.
func (p *InboxPanel) HomePage() string { return "/notifications" }

// Aliases implements comp.PanelAliaiser.
func (p *InboxPanel) Aliases() []string { return []string{"inbox", "reminders", "reminder_list"} }

// Writable implements comp.PanelProvider: the model picks the scope only.
func (p *InboxPanel) Writable() []string { return []string{propScope} }

// Fill implements comp.PanelProvider. The list is strictly owner-scoped: the
// engine is asked for one subscriber's feed, so nobody else's is visible.
func (p *InboxPanel) Fill(ctx context.Context, owner string, props map[string]any) (map[string]any, error) {
	scope, _ := props[propScope].(string)
	if scope != scopeUnread && scope != scopeAll {
		return nil, fmt.Errorf("inbox panel: scope %q is not one of [unread all]", scope)
	}
	items, err := p.Inbox.List(ctx, owner, listLimit)
	if err != nil {
		return nil, fmt.Errorf("notifications: list for genui panel: %w", err)
	}
	unread, err := p.Inbox.Unread(ctx, owner)
	if err != nil {
		return nil, fmt.Errorf("notifications: count for genui panel: %w", err)
	}
	rows := make([]notificationscomp.Item, 0, len(items))
	for _, it := range items {
		if scope == scopeUnread && !it.Unread {
			continue
		}
		rows = append(rows, notificationscomp.Item{
			ID:      it.ID,
			Subject: it.Subject,
			Body:    it.Body,
			When:    it.When,
			Unread:  it.Unread,
		})
	}
	data := notificationscomp.PageData{Items: rows, Unread: unread, Wired: true}
	return map[string]any{propScope: scope, "data": data}, nil
}

// Render implements comp.PanelProvider: the feature's own Inbox component.
func (p *InboxPanel) Render(props map[string]any) (templ.Component, error) {
	scope, _ := props[propScope].(string)
	if scope != scopeUnread && scope != scopeAll {
		return nil, fmt.Errorf("inbox panel: scope %q is not one of [unread all]", scope)
	}
	data, ok := props["data"].(notificationscomp.PageData)
	if !ok {
		blob, merr := json.Marshal(props["data"])
		if merr != nil {
			return nil, fmt.Errorf("inbox panel: data codec: %w", merr)
		}
		if uerr := json.Unmarshal(blob, &data); uerr != nil {
			return nil, fmt.Errorf("inbox panel: data codec: %w", uerr)
		}
	}
	return notificationscomp.Inbox(data), nil
}
