// Notifications: the inbox the engine owns.
//
// The inbox used to be a table in this app (owner-scoped rows, written by
// Deliver, read by the page). notify now owns it: the same program that carries
// the external channels also stores the in-app message, its read flag and its
// count. Keeping a second copy here would be two writers of one truth, which
// this repo forbids everywhere else — so the feature reads and writes through
// this interface and the composition root hands it an engine.
//
// The interface is the consumer's (this package's), so a trimmed build — or a
// test — supplies a fake and the feature never imports a transport.
package notifications

import "context"

// Post is one message to put in an owner's inbox.
type Post struct {
	// Owner is the users.id the message belongs to, taken from the session or
	// the run input, never from a client-supplied id.
	Owner string
	// Email is the address the engine keeps on the subscriber. It is how an
	// external channel finds the person later; empty is legal for an in-app
	// only account.
	Email string
	// TransactionID dedupes a retried run: one message per owner and
	// transaction.
	TransactionID string
	Subject       string
	Body          string
}

// Item is one row of the inbox, already shaped for the page.
type Item struct {
	ID      string
	Subject string
	Body    string
	When    string
	Unread  bool
}

// Inbox is the engine's inbox, as this feature needs it: post, read, count,
// and move the read flags. It is deliberately small — anything else the engine
// can do is the console's business, not the app's.
type Inbox interface {
	Post(ctx context.Context, p Post) error
	List(ctx context.Context, owner string, limit int) ([]Item, error)
	Unread(ctx context.Context, owner string) (int, error)
	// MarkRead moves one message's read flag, in the direction the caller asks.
	MarkRead(ctx context.Context, owner, itemID string, read bool) error
	// MarkAllRead moves every unread message of one owner.
	MarkAllRead(ctx context.Context, owner string) error
}
