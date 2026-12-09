package notifyapi

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// paramSubscriberID is the query key the engine scopes a feed by.
const paramSubscriberID = "subscriberId"

// Feed is one page of a subscriber's notifications, as the engine answers it.
// The envelope is the engine's, not this app's: TotalCount arrives beside the
// page so a reader never has to count what it was given.
type Feed struct {
	Items      []Notification `json:"items"`
	TotalCount int            `json:"totalCount"`
}

// Notification is one row of that feed: one person's copy of one event.
type Notification struct {
	ID            string    `json:"id"`
	SubscriberID  string    `json:"subscriberId"`
	TransactionID string    `json:"transactionId"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"createdAt"`
}

// Message is what one step of a notification actually sent, with the read
// flags the inbox renders. The engine owns these flags; the app only asks it to
// move them.
type Message struct {
	ID        string    `json:"id"`
	Channel   string    `json:"channel"`
	Subject   string    `json:"subject"`
	Content   string    `json:"content"`
	Status    string    `json:"status"`
	Seen      bool      `json:"seen"`
	Read      bool      `json:"read"`
	Archived  bool      `json:"archived"`
	CreatedAt time.Time `json:"createdAt"`
}

// MessageState is one of the flags the engine moves on a message. They are the
// engine's vocabulary, not this app's: an inbox renders them, it does not
// invent them.
type MessageState string

// The five the engine names in its own 400: moving a flag is not monotonic,
// which is what lets an inbox offer "mark unread" at all.
const (
	MessageSeen      MessageState = "seen"
	MessageRead      MessageState = "read"
	MessageUnread    MessageState = "unread"
	MessageArchive   MessageState = "archive"
	MessageUnarchive MessageState = "unarchive"
)

// Notifications lists a subscriber's feed, newest first. limit<=0 leaves the
// engine's own default in place rather than guessing a page size here.
func (c *Client) Notifications(ctx context.Context, subscriberID string, limit int) (Feed, error) {
	query := url.Values{paramSubscriberID: {subscriberID}}
	if limit > 0 {
		query.Set("limit", strconv.Itoa(limit))
	}
	var feed Feed
	err := c.do(ctx, http.MethodGet, "/v1/notifications?"+query.Encode(), nil, &feed)
	return feed, err
}

// Messages reads the messages one notification produced.
func (c *Client) Messages(ctx context.Context, notificationID string) ([]Message, error) {
	var out []Message // this endpoint answers a bare array, unlike the feed
	err := c.do(ctx, http.MethodGet, "/v1/notifications/"+url.PathEscape(notificationID)+"/messages", nil, &out)
	return out, err
}

// MessageCount is how many messages the subscriber's feed holds, which is what
// the badge shows: the engine counts, so a badge cannot drift from the page.
func (c *Client) MessageCount(ctx context.Context, subscriberID string) (int, error) {
	query := url.Values{paramSubscriberID: {subscriberID}}
	var out struct {
		Count int `json:"count"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/messages/count?"+query.Encode(), nil, &out); err != nil {
		return 0, err
	}
	return out.Count, nil
}

// UnreadCount is the rail badge's reading: the subscriber's in-app messages
// still unread. The engine defaults channel to in_app, so this is one cheap
// call — the page walk that List does would cost one call per message.
func (c *Client) UnreadCount(ctx context.Context, subscriberID string) (int, error) {
	query := url.Values{paramSubscriberID: {subscriberID}, "unread": {"true"}}
	var out struct {
		Count int `json:"count"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/messages/count?"+query.Encode(), nil, &out); err != nil {
		return 0, err
	}
	return out.Count, nil
}

// MarkAllRead marks every unread message of one subscriber in one call. The
// engine silently excludes ids that belong to someone else, so the app never
// enumerates what it is about to touch — and never needs to page the feed to
// find out.
func (c *Client) MarkAllRead(ctx context.Context, subscriberID string) error {
	body := map[string]any{paramSubscriberID: subscriberID, "all": true, "as": "read"}
	return c.do(ctx, http.MethodPost, "/v1/messages/mark", body, nil)
}

// MarkMessage moves one of the engine's flags on a message: the inbox's "read"
// and "seen" are the engine's state, so the app asks instead of storing a
// second copy of it. The subscriber travels with the call because the engine
// refuses to move a flag without knowing whose copy it is.
func (c *Client) MarkMessage(ctx context.Context, messageID, subscriberID string, state MessageState) error {
	switch state {
	case MessageSeen, MessageRead, MessageUnread, MessageArchive, MessageUnarchive:
	default:
		return fmt.Errorf("notify: unknown message state %q", state)
	}
	path := "/v1/messages/" + url.PathEscape(messageID) + "/" + string(state)
	return c.do(ctx, http.MethodPost, path, map[string]string{paramSubscriberID: subscriberID}, nil)
}
