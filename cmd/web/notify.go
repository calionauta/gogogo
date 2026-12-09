// notify runs as a dagnats PROGRAM inside this process: it registers with the
// engine the binary already owns, which grants it storage and its own
// credentials, and its handler is served from our listener at /notify. No
// second binary, no second engine, no extra port.
//
// Boot order matters and is deliberate: startDagNats first (the engine owns NATS
// on :4222), then notify attaches, then the process tears down notify BEFORE the
// engine — see the defer order in main.go and IgnoreSignals in appdagnats.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/danmestas/dagnats/program"
	"github.com/danmestas/notify/notify"

	"github.com/calionauta/gogogo/config"
	"github.com/calionauta/gogogo/internal/server"
)

// notifyRunning is the live program handle, nil when notify is off or failed to
// attach. Kept next to its owner: the engine's handle lives in dagnats.go.
var (
	notifyRunning *program.Running
	notifyCancel  context.CancelFunc
)

const (
	// notifyAttachTimeout bounds how long we wait for the engine's NATS URL.
	// The engine binds it in a goroutine, so "not yet" is normal for a moment;
	// never "forever", or a broken engine hangs the boot.
	notifyAttachTimeout = 60 * time.Second
	// notifyStopTimeout bounds the drain. notify still stopped cleanly in the
	// upstream prototype with 10s; keeping the same order of magnitude.
	notifyStopTimeout = 10 * time.Second
	// notifyPollInterval is how often the attach waits for the engine's URL.
	notifyPollInterval = 50 * time.Millisecond
	// notifyMasterKeyLen is notify's sealed-box key size (32 bytes, AES-256).
	notifyMasterKeyLen = 32
	// 0700/0600: both files are secrets — the key that seals provider
	// credentials, and the API key a server-side client sends.
	notifyDirMode = os.FileMode(0o700)
	notifyKeyMode = os.FileMode(0o600)
)

// startNotify builds the notify program, mounts its handler and attaches it to
// the engine. Failure is logged, not fatal: the app serves, /notify answers
// 503, and the rest of the features are unaffected — the same posture as the
// engine console.
func startNotify(ctx context.Context, cfg *config.Config, mount *server.NotifyMount) {
	if !cfg.Notify.Enabled || mount == nil {
		return
	}
	if !cfg.DagNats.Enabled {
		// notify is a dagnats program: with the engine off there is nothing to
		// attach to. A warning, not a boot failure — DAGNATS_ENABLED=false is a
		// documented opt-out and must keep working.
		slog.Warn("notify: disabled because DAGNATS_ENABLED=false")
		return
	}
	key, mkErr := notifyMasterKey(cfg, true)
	if mkErr != nil {
		slog.Error("notify: master key unavailable, engine stays off", "error", mkErr)
		return
	}
	if err := os.MkdirAll(filepath.Dir(cfg.Notify.DBPath), notifyDirMode); err != nil {
		slog.Error("notify: cannot create store dir", "error", err)
		return
	}
	prog := &notify.Program{
		BasePath: server.NotifyBasePath,
		Config: notify.Config{
			DBPath:            cfg.Notify.DBPath,
			MasterKey:         key,
			Dev:               cfg.Dev,
			DagnatsConsoleURL: cfg.Notify.ConsoleURL,
			PublicBaseURL:     "http://" + listenAddr(cfg) + server.NotifyBasePath,
			HTTPAddr:          listenAddr(cfg) + server.NotifyBasePath,
		},
	}
	// Mounted before Start: the handler answers 503 until the program runs, so a
	// request that lands mid-boot sees "not running", not a 404.
	mount.Set(prog.Handler())

	natsURL, err := waitEngineNATS(ctx)
	if err != nil {
		slog.Error("notify: engine never answered, engine stays off", "error", err)
		return
	}
	notifyCtx, cancel := context.WithCancel(ctx)
	running, err := program.Run(notifyCtx, prog, program.Options{
		URL:      natsURL,
		SeedPath: cfg.Notify.SeedPath,
	})
	if err != nil {
		cancel()
		slog.Error("notify: attach failed", "error", err, "url", natsURL)
		return
	}
	notifyRunning = running
	notifyCancel = cancel
	slog.Info("notify: attached to dagnats", "url", natsURL, "base", server.NotifyBasePath)

	provisionNotifyTenant(ctx, cfg, prog)
}

// stopNotify drains notify before the engine goes away, and is safe to call
// when notify never started.
func stopNotify() {
	running := notifyRunning
	notifyRunning = nil
	if running == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), notifyStopTimeout)
	defer cancel()
	if err := running.Stop(ctx); err != nil {
		slog.Warn("notify: stop returned an error", "error", err)
	}
	// Stop drains the program; the cancel also releases the attach context so
	// nothing outlives the call (and vet stops flagging the success path).
	if notifyCancel != nil {
		notifyCancel()
		notifyCancel = nil
	}
}

// waitEngineNATS polls the engine for its client URL. NATSURL() is empty until
// Run has bound the port, so "empty" means "keep waiting", never "no engine".
func waitEngineNATS(ctx context.Context) (string, error) {
	deadline := time.Now().Add(notifyAttachTimeout)
	for {
		if srv := dagNatsServer; srv != nil {
			if url := srv.NATSURL(); url != "" {
				return url, nil
			}
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("engine NATS URL not available after %s", notifyAttachTimeout)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(notifyPollInterval):
		}
	}
}

// notifyMasterKey resolves the key notify seals stored credentials with:
// NOTIFY_MASTER_KEY_HEX when set, otherwise a generated 32-byte key kept mode
// 0600 next to the database.
//
// Generated-by-default is the honest trade for an engine that is on unless you
// turn it off: a required secret would fail the boot of every deployment that
// upgrades into this version. An operator who wants the key outside the data
// volume pins it, and then the file is ignored.
func notifyMasterKey(cfg *config.Config, generate bool) ([]byte, error) {
	if h := strings.TrimSpace(cfg.Notify.MasterKeyHex); h != "" {
		key, err := hex.DecodeString(h)
		if err != nil || len(key) != 32 {
			return nil, errors.New("NOTIFY_MASTER_KEY_HEX must be 64 hex chars (32 bytes)")
		}
		return key, nil
	}
	key, err := os.ReadFile(cfg.Notify.MasterKeyPath)
	switch {
	case err == nil && len(key) == 32:
		return key, nil
	case err == nil:
		return nil, fmt.Errorf("notify: %s holds %d bytes, want 32", cfg.Notify.MasterKeyPath, len(key))
	case !errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("notify: read master key: %w", err)
	case !generate:
		return nil, fmt.Errorf("notify: %s does not exist", cfg.Notify.MasterKeyPath)
	}
	key = make([]byte, notifyMasterKeyLen)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("notify: generate master key: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.Notify.MasterKeyPath), notifyDirMode); err != nil {
		return nil, fmt.Errorf("notify: create key dir: %w", err)
	}
	if err := os.WriteFile(cfg.Notify.MasterKeyPath, key, notifyKeyMode); err != nil {
		return nil, fmt.Errorf("notify: write master key: %w", err)
	}
	slog.Info("notify: generated master key", "path", cfg.Notify.MasterKeyPath)
	return key, nil
}

// provisionNotifyTenant makes this app its own first tenant, so a fresh clone
// needs no CLI step: the bootstrap that the standalone binary does on the
// command line is a library call here (EnsureTenant, idempotent).
//
// The API key is shown once. Persisted next to the database so the delivery
// client can be pointed at the embedded engine without a restart dance; the
// key is never logged.
func provisionNotifyTenant(ctx context.Context, cfg *config.Config, prog *notify.Program) {
	keyPath := filepath.Join(filepath.Dir(cfg.Notify.DBPath), "api.key")
	if _, err := os.Stat(keyPath); err == nil {
		return
	}
	// AppName is the project name (rename-project.py rewrites this literal
	// too); the fallback only matters for a Config built without config.Load,
	// where an empty organization is refused and the tenant would silently
	// never exist.
	org := cfg.AppName
	if org == "" {
		org = "gogogo"
	}
	t, err := prog.EnsureTenant(ctx, notify.TenantSpec{
		Organization: org,
		Environment:  "default",
	})
	if err != nil {
		slog.Warn("notify: tenant provisioning failed; create one in the console", "error", err)
		return
	}
	if !t.KeyIssued || t.APIKey == "" {
		return
	}
	if err := os.WriteFile(keyPath, []byte(t.APIKey), notifyKeyMode); err != nil {
		slog.Warn("notify: could not persist the API key", "error", err, "path", keyPath)
		return
	}
	slog.Info("notify: tenant ready", "org", cfg.AppName, "env", "default", "api_key_file", keyPath)
}
