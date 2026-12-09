# notifications

**Owns.** The inbox surface: `/notifications`, its live stream, the read/unread
actions, scheduled reminders, the rail's unread count, and the recipe
declaration that says all of it (routes, actions, the one api metric).
**Does not own.** The stored messages and their read flags (the embedded
[notify engine](../notify.md)), the transport that sends on an external channel
(`delivery` and the engine's own integrations), when a message is due
(`dagnats`), or the surface being announced (`todo`, `notes`, …).

## Language

| term | means | not |
|---|---|---|
| message | one in-app row in the engine's feed for one subscriber | a notification |
| notification | the engine's envelope for one trigger, which carries one message per channel | one delivered message |
| read flag | the engine's own state on a message (`read` ↔ `unread`) | a column of ours |
| transaction id | the key the engine dedupes a repeated trigger on | a run id |

## Invariants

- Reads and writes go through `notifications.Inbox`; the slice owns no storage.
- The owner is always the session's user id, never a client parameter, and the
  engine scopes a read to the subscriber it is asked about — so a message id
  from someone else moves nothing.
- A repeated trigger with the same `transactionId` is one message; the engine
  answers the retry with the same notification.
- A read/unread move names the session owner; the engine answers 404 for a
  message that is not theirs, which the slice treats as "nothing to move".
- The badge is the engine's cheap unread count (`channel=in_app&unread=true`),
  never a walk over the feed.
- External channels key on `transactionId:<channel>`, so a provider that
  dedupes on it sends once and two channels never collapse into one.
- The reminder delay lives in the durable workflow, so a restart does not drop
  it.
- An engine that is not running is a rendered state (`EngineDown`), not a 500.
