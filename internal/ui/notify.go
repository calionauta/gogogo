// Request-scoped "the embedded notify engine is mounted" flag for the shell.
//
// The menu entry is offered only when BOTH this and Operator(ctx) are true: the
// composition root seeds the runtime flag here, and the operator middleware
// decides the identity — the same split as the runtime dashboard, so a disabled
// engine never renders a dead link and an enabled one is never offered to a
// non-operator.
package ui

import "context"

type notifyKey struct{}

// WithNotify seeds "notify is mounted in this binary and enabled" for one
// request.
func WithNotify(ctx context.Context, ok bool) context.Context {
	return context.WithValue(ctx, notifyKey{}, ok)
}

// Notify reports whether the notify console is reachable for this request.
func Notify(ctx context.Context) bool {
	ok, _ := ctx.Value(notifyKey{}).(bool)
	return ok
}
