// Delivery transport: notify adapter contract.
package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/calionauta/gogogo/internal/delivery"
)

// fakeEngine records the calls a send makes, so the wire is asserted instead of
// assumed: notify answers 409 for an object that already exists, and the adapter
// treats that as success.
type fakeEngine struct {
	mu        sync.Mutex
	workflows int
	subs      int
	triggers  int
	auth      string
	trigger   map[string]any
	workflow  map[string]any
	status    int
}

func (f *fakeEngine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auth = r.Header.Get("Authorization")
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch strings.TrimPrefix(r.URL.Path, "/notify") {
	case "/v1/workflows":
		f.workflows++
		f.workflow = body
	case "/v1/subscribers":
		f.subs++
	case "/v1/events/trigger":
		f.triggers++
		f.trigger = body
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// TestSendDoesTheThreeCallsInOrder pins the wire the engine actually accepts:
// a workflow and a subscriber that exist, then one trigger carrying the
// rendered message. A wrong field name here fails at the first real send.
func TestSendDoesTheThreeCallsInOrder(t *testing.T) {
	f := &fakeEngine{}
	server := httptest.NewServer(f)
	defer server.Close()
	client := New(server.URL, "key-123")

	msg := delivery.Message{
		RecipientID:   "user-1",
		To:            "ada@example.com",
		Subject:       "Prazo hoje",
		Body:          "O item vence hoje.",
		TransactionID: "reminder:1",
	}
	for range 2 {
		receipt, err := client.Send(context.Background(), msg)
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		if receipt.Status != delivery.StatusSent || receipt.Provider != "notify" {
			t.Fatalf("receipt = %+v, want sent/notify", receipt)
		}
	}

	if f.workflows != 1 {
		t.Errorf("workflow create called %d times, want once per process", f.workflows)
	}
	if f.subs != 2 || f.triggers != 2 {
		t.Errorf("subscriber/trigger calls = %d/%d, want one each per send", f.subs, f.triggers)
	}
	if f.auth != "ApiKey key-123" {
		t.Errorf("authorization = %q, want ApiKey key-123", f.auth)
	}
	if got := f.workflow["triggerIdentifier"]; got != TriggerName {
		t.Errorf("workflow triggerIdentifier = %v, want %q", got, TriggerName)
	}
	to, _ := f.trigger["to"].(map[string]any)
	if to["subscriberId"] != "user-1" || to["email"] != "ada@example.com" {
		t.Errorf("to = %v, want subscriber user-1 + email", f.trigger["to"])
	}
	payload, _ := f.trigger["payload"].(map[string]any)
	if payload["subject"] != msg.Subject || payload["body"] != msg.Body {
		t.Errorf("payload = %v, want the rendered subject/body", payload)
	}
	if f.trigger["transactionId"] != msg.TransactionID {
		t.Errorf("transactionId = %v, want %q", f.trigger["transactionId"], msg.TransactionID)
	}
}

// TestSendReportsAnErrorStatus pins the failure half: a refused trigger is an
// error receipt, never a silent success.
func TestSendReportsAnErrorStatus(t *testing.T) {
	server := httptest.NewServer(&fakeEngine{status: http.StatusUnprocessableEntity})
	defer server.Close()

	receipt, err := New(server.URL, "key").Send(context.Background(), delivery.Message{
		RecipientID: "u", To: "a@b.c", TransactionID: "t",
	})
	if err == nil {
		t.Fatal("Send accepted a 422; want an error")
	}
	if receipt.Status != delivery.StatusError || receipt.Err == nil {
		t.Fatalf("receipt = %+v, want status error with Err set", receipt)
	}
}

// TestSendWaitsForTheKeyFile pins the embedded wiring: the engine provisions its
// tenant key during its own boot, after the feature is mounted, so the client
// must read it on first send rather than at construction.
func TestSendWaitsForTheKeyFile(t *testing.T) {
	f := &fakeEngine{}
	server := httptest.NewServer(f)
	defer server.Close()
	keyPath := t.TempDir() + "/api.key"

	client := NewEmbedded(server.Config.Handler, keyPath)
	if _, err := client.Send(context.Background(), delivery.Message{RecipientID: "u"}); err == nil {
		t.Fatal("Send without a key file succeeded; want an error")
	}
	if err := os.WriteFile(keyPath, []byte("provisioned-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Send(context.Background(), delivery.Message{RecipientID: "u"}); err != nil {
		t.Fatalf("Send after the key appeared: %v", err)
	}
	if f.auth != "ApiKey provisioned-key" {
		t.Errorf("authorization = %q, want the trimmed key file", f.auth)
	}
}
