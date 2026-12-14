// SSE hub doc-scoping red-proof.
//
// Collaborative features share ONE hub across docs. A shapes/note-text
// event for docA must reach only streams watching docA: global fan-out
// lets any board/note overwrite every other board/note's view, which is
// how drawings were "erased" and notes duplicated across docs.
package queue

import (
	"fmt"
	"sync"
	"testing"
)

// TestSSEHubDocIsolation pins per-doc fan-out: a docA event reaches the
// docA stream and the originator is excluded, while the docB stream
// stays silent.
func TestSSEHubDocIsolation(t *testing.T) {
	h := NewSSEHub()
	chA := make(chan []byte, 8)
	chB := make(chan []byte, 8)
	h.Register("cliA", "", chA)
	h.SetDoc("cliA", "docA")
	h.Register("cliB", "", chB)
	h.SetDoc("cliB", "docB")

	h.BroadcastExceptToDoc([]byte(`{"type":"shapes","doc":"docA"}`), "docA", "cliWriter")

	select {
	case got := <-chA:
		if string(got) != `{"type":"shapes","doc":"docA"}` {
			t.Fatalf("docA stream got %q", got)
		}
	default:
		t.Fatal("docA stream received nothing")
	}
	select {
	case got := <-chB:
		t.Fatalf("cross-doc leak: docB stream received %q", got)
	default:
	}
}

// TestSSEHubDocBroadcastToDoc pins the include-originator variant used
// for authoritative counts: every watcher of the doc gets it, watchers
// of other docs do not.
func TestSSEHubDocBroadcastToDoc(t *testing.T) {
	h := NewSSEHub()
	chA := make(chan []byte, 8)
	chB := make(chan []byte, 8)
	h.Register("cliA", "", chA)
	h.SetDoc("cliA", "docA")
	h.Register("cliB", "", chB)
	h.SetDoc("cliB", "docB")

	h.BroadcastToDoc([]byte(`{"type":"count"}`), "docA")

	select {
	case <-chA:
	default:
		t.Fatal("docA stream received nothing")
	}
	select {
	case got := <-chB:
		t.Fatalf("cross-doc leak: docB stream received %q", got)
	default:
	}
}

func TestSSEHubByDocIndexMoveCleanupAndNotifyDoc(t *testing.T) {
	h := NewSSEHub()
	ch1 := make(chan []byte, 8)
	ch2 := make(chan []byte, 8)
	chMove := make(chan []byte, 8)

	h.Register("cli1", "", ch1)
	h.SetDoc("cli1", "docA")
	h.Register("cli2", "", ch2)
	h.SetDoc("cli2", "docB")
	h.Register("cliMove", "", chMove)
	h.SetDoc("cliMove", "docA")
	h.SetDoc("cliMove", "docB")

	h.NotifyDoc("docA")
	if got := string(<-ch1); got != "refresh" {
		t.Fatalf("cli1 got %q, want refresh", got)
	}
	select {
	case got := <-chMove:
		t.Fatalf("moved client still received old docA notify: %q", got)
	case got := <-ch2:
		t.Fatalf("docB client received docA notify: %q", got)
	default:
	}

	h.NotifyDoc("docB")
	if got := string(<-ch2); got != "refresh" {
		t.Fatalf("cli2 got %q, want refresh", got)
	}
	if got := string(<-chMove); got != "refresh" {
		t.Fatalf("cliMove got %q on docB, want refresh", got)
	}

	// UnregisterIfCurrent removes from byDoc index only if channel matches current.
	h.UnregisterIfCurrent("cliMove", make(chan []byte, 1))
	h.mu.RLock()
	_, stillDocB := h.byDoc["docB"]["cliMove"]
	h.mu.RUnlock()
	if !stillDocB {
		t.Fatal("stale UnregisterIfCurrent deleted active byDoc entry")
	}

	h.UnregisterIfCurrent("cliMove", chMove)
	h.Unregister("cli1")
	h.Unregister("cli2")
	h.mu.RLock()
	docCount := len(h.byDoc)
	h.mu.RUnlock()
	if docCount != 0 {
		t.Fatalf("byDoc leaked %d doc buckets after unregister", docCount)
	}
}

func TestSSEHubByDocConcurrentRace(t *testing.T) {
	h := NewSSEHub()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			cid := fmt.Sprintf("c%d", id)
			ch := make(chan []byte, 16)
			h.Register(cid, "", ch)
			h.SetDoc(cid, "doc1")
			h.SetDoc(cid, "doc2")
			h.NotifyDoc("doc1")
			h.NotifyDoc("doc2")
			h.Unregister(cid)
		}(i)
	}
	wg.Wait()

	// Every goroutine unregisters, so the hub must be empty on both indexes
	// and must still deliver to a fresh client afterwards.
	h.mu.RLock()
	clients, docs := len(h.clients), len(h.byDoc)
	h.mu.RUnlock()
	if clients != 0 || docs != 0 {
		t.Fatalf("after concurrent register/unregister: clients=%d byDoc=%d, want 0/0", clients, docs)
	}
	ch := make(chan []byte, 1)
	h.Register("after", "", ch)
	h.SetDoc("after", "doc3")
	h.NotifyDoc("doc3")
	if got := string(<-ch); got != "refresh" {
		t.Fatalf("fresh client got %q, want refresh", got)
	}
	h.Unregister("after")
}
