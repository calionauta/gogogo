package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/calionauta/gogogo/config"
	"github.com/calionauta/gogogo/internal/dagnats"
	"github.com/calionauta/gogogo/internal/delivery"
	"github.com/calionauta/gogogo/internal/delivery/notify"
	"github.com/calionauta/gogogo/internal/server"
)

// TestNotifyDeliversThroughTheEmbeddedEngine is the integration proof that the
// opt-in engine is actually wired end to end: gogogo starts its DagNats engine,
// notify attaches to it as a program, provisions gogogo's own tenant, and a
// real HTTP trigger produces a real in-app delivery — the workflow running on
// the engine gogogo already owns, not in a second dagnats and not in a second
// process.
//
// It is the test the boot smoke cannot be: the smoke proves the wiring boots
// and the fences answer; this proves a delivery happens.
func TestNotifyDeliversThroughTheEmbeddedEngine(t *testing.T) {
	if testing.Short() {
		t.Skip("boots the engine and a program; -short skips it")
	}
	cfg, call, _ := notifyHarness(t)

	// 1. A workflow whose only step is in_app: no provider, no network, the
	// message lands in notify's own inbox.
	workflow := `{"name":"Gogogo smoke","triggerIdentifier":"gogogo-smoke",
		"steps":[{"stepId":"s1","type":"in_app",
		"controlValues":{"subject":"Hi {{subscriber.firstName}}","body":"Order {{payload.order}} shipped"}}]}`
	if code, resp := call(http.MethodPost, "/v1/workflows", workflow); code != http.StatusCreated {
		t.Fatalf("POST /v1/workflows = %d %s", code, resp)
	}

	// 2. A subscriber to deliver to.
	if code, resp := call(http.MethodPost, "/v1/subscribers",
		`{"subscriberId":"ada","firstName":"Ada"}`); code != http.StatusCreated {
		t.Fatalf("POST /v1/subscribers = %d %s", code, resp)
	}

	// 3. The trigger. 201 means the engine accepted the run; the workflow is
	// executed by notify's worker on that same engine.
	if code, resp := call(http.MethodPost, "/v1/events/trigger",
		`{"name":"gogogo-smoke","to":{"subscriberId":"ada"},"payload":{"order":"A-100"},"transactionId":"tx-1"}`,
	); code != http.StatusCreated {
		t.Fatalf("POST /v1/events/trigger = %d %s", code, resp)
	}

	// 4. The delivery, polled: the trigger creates the notification record and
	// the step writes the message, asynchronously. An in_app send lands on
	// GET /v1/notifications/{id}/messages — the notification's own status keeps
	// saying "started" and is not the delivery proof.
	var feed struct {
		Items []struct {
			ID    string `json:"id"`
			RunID string `json:"runId"`
		} `json:"items"`
	}
	deadline := time.Now().Add(60 * time.Second)
	var messages, lastRun string
	for time.Now().Before(deadline) {
		code, body := call(http.MethodGet, "/v1/notifications?subscriberId=ada", "")
		if code != http.StatusOK {
			t.Fatalf("GET /v1/notifications = %d %s", code, body)
		}
		if uerr := json.Unmarshal([]byte(body), &feed); uerr != nil {
			t.Fatalf("decode feed: %v (%s)", uerr, truncate(body, 300))
		}
		if len(feed.Items) == 1 {
			code, messages = call(http.MethodGet, "/v1/notifications/"+feed.Items[0].ID+"/messages", "")
			if code != http.StatusOK {
				t.Fatalf("GET /v1/notifications/{id}/messages = %d %s", code, messages)
			}
			if strings.Contains(messages, "Hi Ada") && strings.Contains(messages, "A-100") {
				lastRun = feed.Items[0].RunID
				break
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	if !strings.Contains(messages, "Hi Ada") {
		t.Fatalf("no in-app delivery within 60s; messages: %s", truncate(messages, 400))
	}

	// 5. And it ran on the engine this binary started, not somewhere else.
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		"http://"+cfg.DagNats.HTTPAddr+"/runs/"+lastRun, nil)
	if err != nil {
		t.Fatalf("engine run request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET engine run: %v", err)
	}
	defer resp.Body.Close()
	run, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(run), `"status":"completed"`) {
		t.Fatalf("engine run %s is not completed: %s", lastRun, truncate(string(run), 600))
	}
}

// TestNotifyTransportSendsThroughTheAdapter is the integration proof for the
// transport itself, not for notify's API: the same client a real send uses —
// the tenant key read from the file the boot wrote, the derived mount URL —
// upserts a subscriber, creates the app's workflow and triggers it, and a
// message row carrying the app's transaction id appears in notify's own inbox.
// No key is pasted anywhere: enabling the embedded engine is the whole
// configuration. Whether the provider then delivers is the operator's SMTP
// integration (configured in the engine console); without one the row records
// errorClass not_configured instead of the app guessing why.
func TestNotifyTransportSendsThroughTheAdapter(t *testing.T) {
	if testing.Short() {
		t.Skip("boots the engine and a program; -short skips it")
	}
	cfg, call, mount := notifyHarness(t)
	sender := notify.NewEmbedded(mount, filepath.Join(filepath.Dir(cfg.Notify.DBPath), "api.key"))

	receipt, err := sender.Send(context.Background(), delivery.Message{
		RecipientID:   "ada",
		To:            "ada@example.com",
		Subject:       "Prazo hoje",
		Body:          "O item vence hoje.",
		TransactionID: "reminder:1",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if receipt.Status != delivery.StatusSent {
		t.Fatalf("receipt = %+v, want sent", receipt)
	}

	// A restarted process builds a fresh client, so the workflow and the
	// subscriber it ensured are already there: the second client must treat
	// that as success instead of failing every send after the first boot.
	restarted := notify.NewEmbedded(mount, filepath.Join(filepath.Dir(cfg.Notify.DBPath), "api.key"))
	if _, err := restarted.Send(context.Background(), delivery.Message{
		RecipientID:   "ada",
		To:            "ada@example.com",
		Subject:       "Segundo aviso",
		Body:          "O segundo envio.",
		TransactionID: "reminder:2",
	}); err != nil {
		t.Fatalf("Send after a restart: %v", err)
	}

	// The run is asynchronous: poll the subscriber's feed for the message.
	deadline := time.Now().Add(60 * time.Second)
	var last string
	for time.Now().Before(deadline) {
		code, body := call(http.MethodGet, "/v1/notifications?subscriberId=ada", "")
		if code != http.StatusOK {
			t.Fatalf("GET /v1/notifications = %d %s", code, body)
		}
		var feed struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		if uerr := json.Unmarshal([]byte(body), &feed); uerr == nil {
			for _, item := range feed.Items {
				_, last = call(http.MethodGet, "/v1/notifications/"+item.ID+"/messages", "")
				if strings.Contains(last, `"transactionId":"reminder:1"`) && strings.Contains(last, `"channel":"email"`) {
					return
				}
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("no delivery through the adapter within 60s; last messages: %s", truncate(last, 500))
}

// notifyHarness boots the engine this binary starts, attaches notify to it,
// and returns a call helper that speaks notify's API through its own mount with
// the tenant key notify provisioned for the app. Everything is torn down with
// the test.
func notifyHarness(t *testing.T) (*config.Config, func(method, path, body string) (int, string), *server.NotifyMount) {
	t.Helper()

	// This host has less free disk than dagnats' 20 GiB default guard, and the
	// guard is the demo's problem too (not the test's): keep 1 GiB and let the
	// store budget bound growth instead.
	t.Setenv("DAGNATS_DISK_FREE_MIN_BYTES", "1073741824")

	// A plain temp dir, not t.TempDir(): the engine's JetStream writers can still
	// be flushing when Stop returns, and a failed unlink must not fail a test
	// that passed. Registered first, so it runs last (cleanups are LIFO).
	dir, err := os.MkdirTemp("", "gogogo-notify-")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	cfg := &config.Config{DataDir: dir}
	cfg.DagNats.Enabled = true
	cfg.DagNats.StoreDir = filepath.Join(dir, "dagnats")
	// Ports are picked per test, not fixed: three engine tests in one package
	// run back to back, and a fixed port that the previous server has not
	// released yet makes the next boot wait out its attach deadline.
	cfg.DagNats.HTTPAddr = "127.0.0.1:" + freePort(t)
	cfg.DagNats.NATSPort = portInt(t, freePort(t))
	cfg.Notify.Enabled = true
	cfg.Notify.DBPath = filepath.Join(dir, "notify", "notify.db")
	cfg.Notify.MasterKeyPath = filepath.Join(dir, "notify", "master.key")
	cfg.Notify.SeedPath = filepath.Join(dir, "notify", "notify.seed")
	cfg.Notify.ConsoleURL = "/console/"

	// The production budget, not a test-sized one: notify reserves its share
	// at registration and a small store is refused (budget_exceeded).
	srv := dagnats.NewServer(cfg.DagNats.StoreDir, cfg.DagNats.HTTPAddr, cfg.DagNats.NATSPort, dagnatsMaxStore())
	go func() { _ = srv.Run() }()
	t.Cleanup(srv.Stop)
	dagNatsServer = srv
	t.Cleanup(func() { dagNatsServer = nil })

	mount := &server.NotifyMount{}
	ctx, cancel := context.WithCancel(context.Background())
	startNotify(ctx, cfg, mount)
	t.Cleanup(func() {
		stopNotify()
		cancel()
	})

	if notifyRunning == nil {
		t.Fatal("notify did not attach: startNotify returned without a running program")
	}
	if !notifyRunning.Status().Connected() {
		t.Fatalf("notify status = %+v, want a connected program", notifyRunning.Status())
	}

	key, err := os.ReadFile(filepath.Join(filepath.Dir(cfg.Notify.DBPath), "api.key"))
	if err != nil {
		t.Fatalf("read the provisioned tenant key: %v", err)
	}

	return cfg, func(method, path, body string) (int, string) {
		t.Helper()
		var r io.Reader
		if body != "" {
			r = strings.NewReader(body)
		}
		req := httptest.NewRequestWithContext(ctx, method, "/notify"+path, r)
		req.Header.Set("Authorization", "ApiKey "+strings.TrimSpace(string(key)))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		mount.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}, mount
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// portInt is the numeric form of the port string.
func portInt(t *testing.T, port string) int {
	t.Helper()
	n, err := strconv.Atoi(port)
	if err != nil {
		t.Fatalf("port %q: %v", port, err)
	}
	return n
}

// freePort returns a port the kernel just handed out, for a server that binds
// it a moment later. Racy in theory, reliable in a test that owns the box.
func freePort(t *testing.T) string {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("free port: %v", err)
	}
	defer func() { _ = ln.Close() }()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port
}
