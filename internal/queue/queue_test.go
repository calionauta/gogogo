package queue

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/calionauta/gogogo/config"
)

func TestQueueEnqueueAndReceive(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	q, err := New(&config.Config{DataDir: dir})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer q.Close()

	job := Job{Type: "test", Payload: json.RawMessage(`{"hello":"world"}`)}
	body := mustMarshal(t, job)
	if err = q.Enqueue(context.Background(), body); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	msg, err := q.ReceiveAndWait(context.Background(), 2*time.Second)
	if err != nil {
		t.Fatalf("ReceiveAndWait: %v", err)
	}
	var got Job
	if err := json.Unmarshal(msg.Body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Type != "test" {
		t.Fatalf("expected type test, got %q", got.Type)
	}
	if string(got.Payload) != `{"hello":"world"}` {
		t.Fatalf("unexpected payload: %s", got.Payload)
	}
}

func TestQueueWorkerDispatchesToRegistry(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	q, err := New(&config.Config{DataDir: dir})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer q.Close()

	gotCh := make(chan Job, 1)
	q.Registry().Register("ping", func(_ context.Context, _ *SSEHub, job Job) error {
		gotCh <- job
		return nil
	})

	job := Job{Type: "ping", Payload: json.RawMessage(`{}`)}
	body := mustMarshal(t, job)
	if err = q.Enqueue(context.Background(), body); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	wp := q.StartWorkers()
	defer wp.Stop()

	select {
	case got := <-gotCh:
		if got.Type != "ping" {
			t.Fatalf("handler got wrong type: %q", got.Type)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not dispatch job within timeout")
	}
}

func TestQueueWorkerRetriesOnError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	q, err := New(&config.Config{DataDir: dir})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer q.Close()

	var attempts int
	done := make(chan struct{})
	q.Registry().Register("flaky", func(_ context.Context, _ *SSEHub, _ Job) error {
		attempts++
		if attempts < 3 {
			return errors.New("transient")
		}
		close(done)
		return nil
	})

	body := mustMarshal(t, Job{Type: "flaky"})
	if err = q.Enqueue(context.Background(), body); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	// Build the pool directly so we can install a fast retry config
	// BEFORE Start (StartWorkers would snapshot the default 2s backoff,
	// which is too slow for a unit test).
	wp := NewWorkerPool(q, q.hub, q.reg, workerCount)
	wp.SetRetry(RetryConfig{Attempts: 3, Delay: 10 * time.Millisecond, MaxDelay: 50 * time.Millisecond})
	wp.Start()
	defer wp.Stop()

	select {
	case <-done:
		if attempts != 3 {
			t.Fatalf("expected 3 attempts, got %d", attempts)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("flaky handler never succeeded (attempts=%d)", attempts)
	}
}

func TestQueueUnknownTypeHitsNotFoundHandler(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	q, err := New(&config.Config{DataDir: dir})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer q.Close()

	called := make(chan struct{}, 1)
	q.Registry().SetNotFoundHandler(func(_ context.Context, _ *SSEHub, _ Job) error {
		select {
		case called <- struct{}{}:
		default:
		}
		return nil
	})

	body := mustMarshal(t, Job{Type: "nope"})
	if err = q.Enqueue(context.Background(), body); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	wp := q.StartWorkers()
	defer wp.Stop()

	select {
	case <-called:
		// good
	case <-time.After(3 * time.Second):
		t.Fatal("not-found handler was not invoked for unknown type")
	}
}

func TestQueueCloseIdempotent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	q, err := New(&config.Config{DataDir: dir})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	q.Close()
	q.Close() // must not panic
}

// mustMarshal is a test helper that fails the test on marshal error.
func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

// TestQueueSlowJobExecutesOnce pins the visibility contract behind
// queueVisibilityTimeout: a job slower than goqite's 5s library default
// must run exactly once, not redeliver mid-flight (up to MaxReceive=3
// duplicate executions — observed live as triple chat answers from one
// click, since persistence dedupes by idem but SSE sends do not).
// Red-proof: drop the Timeout override and a 6s job executes twice
// within the assert window.
func TestQueueSlowJobExecutesOnce(t *testing.T) {
	// No t.Parallel: the 14s+ runtime would overlap this package's
	// goleak-guarded tests (same lesson as the hub timer tests —
	// a parked goroutine trips their invariant).
	dir := t.TempDir()
	q, err := New(&config.Config{DataDir: dir})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer q.Close()

	var executions atomic.Int32
	done := make(chan struct{})
	q.Registry().Register("slow", func(_ context.Context, _ *SSEHub, _ Job) error {
		if executions.Add(1) == 1 {
			close(done)
		}
		time.Sleep(6 * time.Second)
		return nil
	})

	body := mustMarshal(t, Job{Type: "slow"})
	if err = q.Enqueue(context.Background(), body); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	wp := q.StartWorkers()
	defer wp.Stop()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("slow job never started")
	}
	// Past the first execution AND the old 5s visibility window: any
	// redelivery would have run the handler a second time by now.
	time.Sleep(8 * time.Second)
	if got := executions.Load(); got != 1 {
		t.Fatalf("slow job executed %d times, want exactly 1", got)
	}
}

func TestQueueEnqueueWithDelay(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	q, err := New(&config.Config{DataDir: dir})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer q.Close()

	body := mustMarshal(t, Job{Type: "delayed", Payload: json.RawMessage(`{"ok":true}`)})
	start := time.Now()
	if derr := q.EnqueueWithDelay(context.Background(), body, 300*time.Millisecond); derr != nil {
		t.Fatalf("EnqueueWithDelay: %v", derr)
	}

	// The assertion is the elapsed clock, not a short-ctx race: goqite's
	// ReceiveAndWait selects between a ticker and ctx.Done(), and on a loaded
	// runner a starved goroutine picks the ticker after the delay is already
	// over, hiding a broken delay. A message cannot arrive before its timeout
	// column passes, so "got it after >= ~delay" pins the behavior.
	waitCtx, waitCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer waitCancel()
	msg, err := q.ReceiveAndWait(waitCtx, 20*time.Millisecond)
	if err != nil || msg == nil {
		t.Fatalf("ReceiveAndWait after delay: msg=%+v err=%v", msg, err)
	}
	if elapsed := time.Since(start); elapsed < 200*time.Millisecond {
		t.Fatalf("delayed message arrived after %v, want the 300ms delay to hold", elapsed)
	}
}
