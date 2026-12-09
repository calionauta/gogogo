# Notifications: durable delivery, inbox owned by the engine

The inbox is the template's delivery slice: a message that reaches a person at
a time the app chose. The reminder is a durable workflow on the DagNats engine
the binary already hosts, so the delay survives a restart and holds no
goroutine while it waits.

**The messages themselves are not this app's.** The embedded
[notify engine](notify.md) stores them, keeps the read flag, and owns the
external channels. This slice owns the page, the stream, the reminder, and the
rail count — and nothing else. The table that used to mirror the engine's feed
was removed (`0019_drop_notifications.sql`) because a second writer is a second
truth: the same delivery existed as a row here and a message there, and the two
could disagree about what had been read.

## What ships

| Route | Method | Purpose |
|---|---|---|
| `/notifications` | GET | The inbox page: unread count, messages, reminder form |
| `/api/notifications/stream` | GET | Datastar SSE: ack, initial inbox, then one patch per change |
| `/api/notifications/badge` | GET | One Datastar signal patch with the unread count (the shell's refresh on visibility/focus/online) |
| `/api/notifications/remind` | POST | Schedule one reminder (`text`, `delay` of `1m`/`1h`/`24h`); answers with the inbox patch plus a toast |
| `/api/notifications/{id}/read` | POST | Mark one message read; patches `#inbox` and the rail count |
| `/api/notifications/{id}/unread` | POST | Clear the read flag (the engine's `unread` action); same patch |
| `/api/notifications/read-all` | POST | Mark every unread message read, in one engine call; same patch |

Every route checks the session itself. RBAC can be off, so a policy row is
never the only guard. The reads and writes go through
`features/notifications.Inbox`, which the composition root points at the
engine; the owner is always the session's user id, never a client parameter,
and the engine scopes an inbox read to the subscriber it is asked about.

## The rail count

The sidebar's Inbox entry carries the unread count as a daisyUI `indicator-item`
on the row label (top-end corner), above the first group heading. It is **not**
on the icon while the row is labelled: the icon corner sits close enough to the
first letter of "Inbox" that a wide count ("99+") would paint over it. When the
rail collapses the label is hidden with it, so the marker moves onto the icon as
a bare `status` dot — position defaults (`indicator-top`, `indicator-end`), no
number, with an `sr-only` "N unread" for screen readers. The inbox page repeats
the number as the same `indicator-item` on its Notifications title, so the
surfaces cannot disagree. Three writers keep the rail count honest:

- `inboxCount` (`internal/server/inbox_badge.go`) reads the slice's count once
  per page navigation and seeds the shell signal. It reads the ref at request
  time, so a slice that fills the ref after composition still answers — and an
  unwired inbox reads as zero messages instead of logging an error per page.
- The inbox stream and the read/unread actions merge `$inboxUnread` together
  with the `#inbox` patch (`patchInboxData`), so reading (or unreading) a
  message on the inbox page moves the rail count in the same frame.
- The browser's leader session stream (`/api/session/stream`, opened by
  `session.js` on pages with no feature stream and shared through a
  BroadcastChannel) carries an `unread` field on its session frame. Pages that
  already hold a feature stream must not open a second SSE connection — the
  browser's six-per-host cap already fills at five same-user tabs — so the
  shell's hidden button refetches `/api/notifications/badge` on visibility,
  focus, bfcache restore and reconnect — no timer. Any tab that learns a new
  count broadcasts it over the BroadcastChannel, so a read in the inbox tab
  reaches the other tabs at once.

The badge node always exists (hidden at zero) and its text/visibility are bound
to `$inboxUnread`: the server-rendered value is the pre-init fallback. The
notifications bus is per-process; the stream's 60-second session recheck is the
fallback that catches a delivery handled by another instance.

The count is the engine's own cheap reading — `/v1/messages/count` with
`channel=in_app&unread=true` — not a walk over the feed. Walking it would cost
one call per listed message, which is why the badge and the list have separate
readings.

## The list: filter and read state

The rows carry an All/Unread tab strip (`tabs-box`, the same filter shape the
Todo list uses). The filter is client-side — `$notificationFilter` hides read
rows in place, because the inbox never paginates (newest 20); a tab click needs
no server round-trip, and the hide expression travels with the row markup, so a
stream patch re-binds the current tab on its own. Each row offers the inverse
action — "Mark read" on an unread row, "Mark unread" on a read one — in sentence
case on a soft fill (`btn btn-soft btn-xs`), the affordance level that reads as
a button without hover. With the Unread tab selected and nothing unread, the
list shows an "All caught up." empty state.

Read is not monotonic: the engine names both directions (`read` and `unread`),
which is the only reason a "Mark unread" action can exist. Marking a message
that is not this owner's — or no longer there — is a no-op, not an error: the
engine answers 404 and the adapter reads that as "nothing to move".

## Panels: State and Stack

The inbox is a page with machinery beside it, so it carries both shell panel
sections:

- **[ State ]** — the delivery pipeline: durable engine `wired`/`off` and the
  channels this account can reach (`in-app`, plus `email` when the router has a
  transport and the session has an address). The per-channel accounting is the
  engine console's job, so the panel does not repeat it.
- **[ Stack ]** — the technology key (`notificationsStack`): DagNats workflows,
  the engine's own workflow per message, the SSE hub, Turso (this app's users
  and sessions; the messages live in notify) and Datastar, each with what it
  does *here*.

## The durable path

Scheduling starts the `reminder` workflow (`internal/dagnats/reminder.go`):

1. `seed` — a normal task that forwards the run input as its output. It exists
   to give the run a stable input for the delayed step.
2. `sleep` — a durable sleep. The engine persists the timer, so a restart does
   not drop it and no goroutine waits.
3. `notify` — delivers the message through the inbox slice, which asks the
   engine for one in-app message with `transactionId = <run id>`.

The reminder body is the user's own text; the app never composes it.

## Idempotency: who dedupes

A delivery carries a transaction id (`reminder:<run id>`, or the caller's own
id). The app relies on the engine to dedupe a repeated trigger: two triggers
with the same `transactionId` answer with the *same* notification and produce
one message — proven against the real engine in
`cmd/web/notify_feed_integration_test.go`. That is why `Inbox.Post` reports no
"created" flag: the app cannot know better than the store that owns the row.

The external channels keep their own key: a `Sender` receives
`transactionId:<channel>`, so a provider that dedupes on it sends once even if
the workflow run is retried, and two channels of one delivery never collapse
into one another.

## Transport: channels and providers

The in-app channel is the engine's. External delivery is a channel a provider
carries: `internal/delivery` is the seam — one `Sender` (`Name` + `Send`) — and
the feature never imports a provider package. `DELIVERY_TRANSPORT` picks the
wiring:

| value | what sends |
|---|---|
| `off` (default) | nothing; a `Sender` that records no delivery, so a skipped channel is visible |
| `notify` | the embedded engine's own workflow per message, using the operator's integration from its console |
| `smtp` | this app's SMTP mailer, directly |

The library survey behind this model (shoutrrr, notify, gopackx, thinwrap,
apprise-go) is in [notify → the channel model](research/notify-2026-10.md#the-channel-model-and-the-libraries-that-agree).

## Degrade paths

- The engine not running (a build without DagNats, or one whose program never
  attached): the page renders that fact in the inbox region instead of a 500,
  the rail carries no count, and the reminder form is replaced by the same
  notice — a durable delay needs the engine. The stream still opens: it carries
  the bus, not the store.
- An unknown `delay` is a `400`, never a default. A reminder that fires at a
  time the user did not pick is worse than an error.
- The inbox lists the newest 20 messages; the count is a separate reading so
  the badge stays one call.
- The service worker never intercepts `/api/*` at all (it caches navigations
  only), so this stream cannot be swallowed; an intercepted `EventSource` would
  never deliver.

## What is not here

SMS, push, chat providers, digests, preference opt-outs, and a cross-instance
bus. The [notify evaluation](research/notify-2026-10.md) records why. A new
provider is one `Sender` plus one `DELIVERY_*` value, not a change to the gate —
or, better, an integration configured in the engine's console, which needs no
code here at all.

## Removing it

Manual, because the slice is wired into a few places by design:

1. Delete `features/notifications/`.
2. Delete the sidebar entry in `internal/ui/modules.go` and its icon in
   `internal/icon/icons.go`.
3. Delete `internal/dagnats/reminder.go`, the `notification-deliver` and
   `reminder-seed` workers, the onboarding welcome call, and the `startDagNats`
   argument in `cmd/web/dagnats.go`, plus the call-site argument in
   `cmd/web/main.go`.
4. Remove the `notifications` entry from `internal/capabilities/registry.go`
   and the policy rows from `internal/rbac/casbin/policy.csv`.
5. Migrations are append-only: `0019_drop_notifications.sql` stays even after
   the slice is gone.
