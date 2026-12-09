// NATS JetStream + Leaf Node + CRUD proxy
package nats

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/nats-io/nats.go"
)

// EnsureStream creates a stream if it doesn't exist on the CURRENT handle's
// JetStream. It returns an error when no handle has been started.
func EnsureStream(name string, subjects []string, maxAge ...time.Duration) error {
	js := JetStream()
	if js == nil {
		return errors.New("nats: no JetStream — StartEmbedded/ConnectExisting was not called")
	}
	cfg := &nats.StreamConfig{
		Name:      name,
		Subjects:  subjects,
		Storage:   nats.FileStorage,
		Retention: nats.LimitsPolicy,
	}
	if len(maxAge) > 0 {
		cfg.MaxAge = maxAge[0]
	}
	return EnsureStreamOn(js, cfg)
}

// EnsureStreamOn adds a stream on an EXPLICIT JetStream context, reconciling
// one that already exists.
//
// The explicit-context twin of EnsureStream, which reads the current handle:
// the realtime broadcaster and the CRUD publisher each hold their own context
// (an embedded server's, or one shared with a DagNats engine), so they cannot
// route through a process global.
//
// The toleration is not cosmetic, and the string comparison it replaces was
// wrong twice over:
//
//  1. `err.Error() != "stream already exists"` never matched anything. The
//     server answers "stream name already in use", surfaced as the sentinel
//     ErrStreamNameAlreadyInUse — so both copies of that check were dead code
//     that only LOOKED like handling.
//  2. The error only happens when the config CHANGED. A second AddStream with
//     an identical config returns nil (the server treats it as a no-op), so
//     what this must absorb is precisely the UPGRADE case: a release that edits
//     MaxAge or MaxBytes. Treated as fatal, it silently disabled the CRUD
//     publisher (nil publisher, and the boot's nil-safe path means
//     cross-instance sync quietly stops) and failed the realtime broadcaster
//     outright.
//
// UpdateStream reconciles the existing stream onto the requested config, so a
// changed bound takes effect instead of being ignored or fatal.
//
// The stream is LOOKED UP FIRST, and only a stream that does not exist is
// added. Re-adding an existing bounded stream is not free once anything else
// reserves storage on the same JetStream (an embedded program's grant, say):
// the server checks the storage reservation on AddStream BEFORE it notices the
// stream already exists, so the re-add counts MaxBytes twice and fails with
// "insufficient storage resources". reconcileExisting only absorbs
// ErrStreamNameAlreadyInUse, so that error propagated and the CRUD publisher
// silently turned off on every boot after the first.
func EnsureStreamOn(js StreamEnsurer, cfg *nats.StreamConfig) error {
	switch info, err := js.StreamInfo(cfg.Name); {
	case err == nil:
		return updateStream(js, &info.Config, cfg)
	case !errors.Is(err, nats.ErrStreamNotFound):
		return fmt.Errorf("nats: stream info %s: %w", cfg.Name, err)
	}
	if _, err := js.AddStream(cfg); err != nil {
		return reconcileExisting(js, cfg, err)
	}
	return nil
}

// StreamEnsurer is the slice of nats.JetStreamContext the stream helpers use.
// Narrow on purpose: the lookup-then-add order above is the fix for a boot bug
// that only a fake can exercise deterministically (the real trigger is an
// exhausted storage reservation).
type StreamEnsurer interface {
	StreamInfo(string, ...nats.JSOpt) (*nats.StreamInfo, error)
	AddStream(*nats.StreamConfig, ...nats.JSOpt) (*nats.StreamInfo, error)
	UpdateStream(*nats.StreamConfig, ...nats.JSOpt) (*nats.StreamInfo, error)
}

// reconcileExisting turns an "already in use" error into an UpdateStream, and
// passes every other error through untouched.
func reconcileExisting(js StreamEnsurer, cfg *nats.StreamConfig, addErr error) error {
	if !errors.Is(addErr, nats.ErrStreamNameAlreadyInUse) {
		return addErr
	}
	return updateStream(js, nil, cfg)
}

// updateStream writes cfg only when the stored stream differs from it.
//
// The guard is not an optimisation. The server's stream-update path rewrites
// the file store's config (fileStore.UpdateConfig) without the lock the
// consumer-create path takes (fileStore.ConsumerStore), so a redundant update
// at boot races a consumer being created on the same stream. The race detector
// reports it as a data race inside nats-server, caused by our gratuitous write,
// and that is how it reached CI (features/todo/handlers, the bridge fixture).
// Writing nothing when nothing changed removes the window from every boot that
// does not change a bound, and stops each boot rewriting the config file. A
// genuine change still writes, so an upgrade that edits MaxAge or MaxBytes
// keeps taking effect.
//
// current nil means the stored config is unknown (the add path): write.
func updateStream(js StreamEnsurer, current *nats.StreamConfig, cfg *nats.StreamConfig) error {
	if current != nil && streamConfigMatches(*current, cfg) {
		return nil
	}
	if _, err := js.UpdateStream(cfg); err != nil {
		return fmt.Errorf("nats: update stream %s: %w", cfg.Name, err)
	}
	return nil
}

// streamConfigMatches reports whether the stored stream already carries what
// the caller asked for.
//
// It compares the fields a caller here sets, and treats a zero bound as "the
// caller said nothing": the server normalises an unset bound to -1 (MaxMsgs,
// MaxMsgSize) or to its own default (Replicas 1, Duplicates 2m), so comparing
// those exactly would report a change on every boot and write every time. A
// caller that starts setting a new field must add it here, or the write it
// intends is skipped.
func streamConfigMatches(current nats.StreamConfig, cfg *nats.StreamConfig) bool {
	return current.Name == cfg.Name &&
		slices.Equal(current.Subjects, cfg.Subjects) &&
		current.Storage == cfg.Storage &&
		current.Retention == cfg.Retention &&
		current.Discard == cfg.Discard &&
		sameBound(int64(current.MaxAge), int64(cfg.MaxAge)) &&
		sameBound(current.MaxBytes, cfg.MaxBytes) &&
		sameBound(current.MaxMsgs, cfg.MaxMsgs)
}

// sameBound treats an unset request as agreement: the server answers -1 where
// the caller sent 0, and 0 itself means unlimited.
func sameBound(current, want int64) bool {
	return want == 0 || current == want
}

// EnsureKeyValue creates a KV bucket if it doesn't exist on the CURRENT
// handle's JetStream. history caps per-key revisions (1 = latest only,
// right for coordination state like rosters); ttl expires keys no one
// refreshes (crashed members vanish instead of accumulating forever).
// Zero history keeps the server default; zero ttl means no expiry.
func EnsureKeyValue(bucket string, history uint8, ttl time.Duration, maxValueSize ...int32) (nats.KeyValue, error) {
	js := JetStream()
	if js == nil {
		return nil, errors.New("nats: no JetStream — StartEmbedded/ConnectExisting was not called")
	}
	cfg := &nats.KeyValueConfig{
		Bucket:  bucket,
		Storage: nats.FileStorage,
		History: history,
		TTL:     ttl,
	}
	if len(maxValueSize) > 0 {
		cfg.MaxValueSize = maxValueSize[0]
	}
	kv, err := js.CreateKeyValue(cfg)
	if err != nil {
		return nil, err
	}
	return kv, nil
}
