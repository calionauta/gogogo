// The lookup-before-add order for an EXISTING stream (red-proof).
//
// THE BUG THIS PINS. EnsureStreamOn used to call AddStream first and let
// reconcileExisting absorb "already in use". That works while gogogo owns the
// whole JetStream. It broke the moment a second program reserved storage on
// the same server (an embedded DagNats program's grant): nats-server checks the
// storage reservation on AddStream BEFORE it notices the stream exists, so the
// re-add counts MaxBytes a second time and fails with
// "insufficient storage resources". reconcileExisting only absorbs
// ErrStreamNameAlreadyInUse, so the error propagated out of boot and the CRUD
// publisher silently stayed off — every boot after the first.
//
// A fake is the only deterministic way to exercise it: reproducing the real
// reservation needs a store filled to its cap.
package nats_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	natsio "github.com/nats-io/nats.go"

	"github.com/calionauta/gogogo/internal/nats"
)

type streamFake struct {
	exists  bool
	config  natsio.StreamConfig
	addErr  error
	infoErr error
	added   int
	updated int
}

func (f *streamFake) StreamInfo(name string, _ ...natsio.JSOpt) (*natsio.StreamInfo, error) {
	if f.infoErr != nil {
		return nil, f.infoErr
	}
	if !f.exists {
		return nil, natsio.ErrStreamNotFound
	}
	cfg := f.config
	if cfg.Name == "" {
		cfg.Name = name
	}
	return &natsio.StreamInfo{Config: cfg}, nil
}

func (f *streamFake) AddStream(cfg *natsio.StreamConfig, _ ...natsio.JSOpt) (*natsio.StreamInfo, error) {
	f.added++
	if f.addErr != nil {
		return nil, f.addErr
	}
	return &natsio.StreamInfo{Config: *cfg}, nil
}

func (f *streamFake) UpdateStream(cfg *natsio.StreamConfig, _ ...natsio.JSOpt) (*natsio.StreamInfo, error) {
	f.updated++
	return &natsio.StreamInfo{Config: *cfg}, nil
}

// An existing stream is updated, never re-added: the AddStream path is what
// fails once the store is shared.
func TestEnsureStreamOnUpdatesAnExistingStream(t *testing.T) {
	t.Parallel()
	f := &streamFake{exists: true, addErr: errors.New("insufficient storage resources")}
	cfg := &natsio.StreamConfig{Name: "APP_CRUD", MaxBytes: 512 << 20}

	if err := nats.EnsureStreamOn(f, cfg); err != nil {
		t.Fatalf("existing stream must reconcile, not fail the boot: %v", err)
	}
	if f.added != 0 {
		t.Errorf("AddStream called %d time(s) on an existing stream; "+
			"the reservation is charged before the existence check", f.added)
	}
	if f.updated != 1 {
		t.Errorf("UpdateStream called %d time(s), want 1", f.updated)
	}
}

// The guard that keeps a restart from rewriting the config: the server's
// stream-update path writes the file store without the lock the consumer-create
// path holds, so a redundant update at boot is a data race inside nats-server.
// It reached CI as one, from features/todo/handlers' bridge fixture, before
// anyone could see the stream write it came from. A match must cost zero
// writes, including the fields the server normalises on the way back (an unset
// bound answers -1, replicas 1).
func TestEnsureStreamOnWritesNothingWhenTheStreamAlreadyMatches(t *testing.T) {
	t.Parallel()
	want := natsio.StreamConfig{
		Name: "APP_CRUD", Subjects: []string{"crud.>"},
		Storage: natsio.FileStorage, MaxAge: 7 * 24 * time.Hour, MaxBytes: 512 << 20,
	}
	stored := want
	stored.MaxMsgs, stored.MaxMsgSize, stored.Replicas = -1, -1, 1
	stored.Duplicates = 2 * time.Minute
	f := &streamFake{exists: true, config: stored}

	if err := nats.EnsureStreamOn(f, &want); err != nil {
		t.Fatalf("unchanged stream: %v", err)
	}
	if f.updated != 0 {
		t.Errorf("UpdateStream called %d time(s) for an unchanged stream — that write is the race", f.updated)
	}
	if f.added != 0 {
		t.Errorf("AddStream called %d time(s) for a stream that exists", f.added)
	}
}

// A StreamInfo failure is neither an add nor an update: nothing is written.
func TestEnsureStreamOnPassesAStreamInfoErrorThrough(t *testing.T) {
	t.Parallel()
	boom := errors.New("nats: connection closed")
	f := &streamFake{infoErr: boom}
	if err := nats.EnsureStreamOn(f, &natsio.StreamConfig{Name: "NEW"}); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the StreamInfo error", err)
	}
	if f.added+f.updated != 0 {
		t.Errorf("wrote after a StreamInfo failure: added=%d updated=%d", f.added, f.updated)
	}
}

// A stream that does not exist is still added, and a genuine add failure is
// still returned — the order must not swallow either.
func TestEnsureStreamOnAddsAMissingStream(t *testing.T) {
	t.Parallel()
	f := &streamFake{}
	if err := nats.EnsureStreamOn(f, &natsio.StreamConfig{Name: "NEW"}); err != nil {
		t.Fatalf("missing stream: %v", err)
	}
	if f.added != 1 || f.updated != 0 {
		t.Errorf("added=%d updated=%d, want 1/0", f.added, f.updated)
	}

	boom := errors.New("insufficient storage resources")
	f = &streamFake{addErr: boom}
	if err := nats.EnsureStreamOn(f, &natsio.StreamConfig{Name: "NEW"}); !errors.Is(err, boom) {
		t.Fatalf("add failure = %v, want it surfaced", err)
	}
}

// TestStreamConfigFieldsAreAccountedFor covers the one way the guard can lie.
//
// streamConfigMatches compares the fields a caller here sets. A field it does
// not compare is silently not applied to an existing stream, so a nats bump
// that adds a settable field — or a caller that starts setting one — would
// break an upgrade while the tests stayed green. Every field of the struct must
// therefore be either compared or named here as not-a-caller's-intent, and a
// new one fails this test with the decision to make.
func TestStreamConfigFieldsAreAccountedFor(t *testing.T) {
	t.Parallel()
	compared := map[string]bool{
		"Name": true, "Subjects": true, "Storage": true, "Retention": true,
		"Discard": true, "MaxAge": true, "MaxBytes": true, "MaxMsgs": true,
	}
	// Server-managed or unused by every caller here: the server fills its own
	// defaults (Replicas 1, Duplicates 2m, MaxMsgSize -1) or the feature is not
	// part of this template's streams yet.
	ignored := map[string]bool{
		"Description": true, "MaxMsgsPer": true, "MaxMsgSize": true,
		"MaxConsumers": true, "MaxMsgsPerSubject": true, "NoAck": true,
		"DuplicateWindow": true, "Duplicates": true, "AllowRollup": true,
		"AllowDirect": true, "DenyDelete": true, "DenyPurge": true,
		"Replicas": true, "Sealed": true,
		"Mirror": true, "Sources": true, "Compression": true, "FirstSeq": true,
		"Placement": true, "AllowMsgTTL": true, "SubjectTransform": true,
		"RePublish": true, "ConsumerLimits": true, "Metadata": true,
		"AllowAtomicPublish": true, "Template": true, "DiscardNewPerSubject": true,
		"MirrorDirect": true, "SubjectDeleteMarkerTTL": true,
	}

	for field := range reflect.TypeFor[natsio.StreamConfig]().Fields() {
		name := field.Name
		if !compared[name] && !ignored[name] {
			t.Errorf("StreamConfig field %q is neither compared in streamConfigMatches nor listed here as "+
				"server-managed: a caller that sets it would have the write skipped", name)
		}
	}
}
