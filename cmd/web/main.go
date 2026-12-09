// Package main wires the binary's startup sequence: the flat chi stack
// (internal/server), the goqite-backed chat queue it owns, optional
// NATS JetStream realtime, and the DagNats durable workflow engine (always
// compiled; opt out at runtime via DAGNATS_ENABLED).
//
// Boot order is a graph, not a line: BootChi builds everything engine-free
// (and returns the todo handler the onboarding worker writes through),
// DagNats then owns the embedded NATS :4222, startNATS attaches to it, and
// AttachJetStream + Serve finish the stack. run() blocks until SIGINT or
// SIGTERM, so every deferred cleanup runs in reverse order on the way out.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/calionauta/gogogo/config"
	"github.com/calionauta/gogogo/internal/server"
)

// Build metadata — overwritten at build time via LDFLAGS
// (-ldflags="-X main.Version=... -X main.CommitHash=... -X main.BuildTime=...").
// Surfaced on the navbar version badge so a tester can verify which binary
// is running by visual inspection. Defaults to "dev" / "unknown" / "" so a
// `go run` build never claims to be a tagged release.
var (
	Version    = "dev"
	CommitHash = "unknown"
	BuildTime  = ""
)

// ShortCommit returns the first 7 chars of CommitHash for compact display.
func ShortCommit() string {
	const shortHashLen = 7
	if len(CommitHash) >= shortHashLen {
		return CommitHash[:7]
	}
	return CommitHash
}

// listenAddr resolves the flat-stack listen address: the ChiAddr
// override when set, Host:Port otherwise. Pure so the contract is
// unit-testable; both callers (here and, via StartChi, cmd/desktop)
// must agree on what "the address" means.
func listenAddr(cfg *config.Config) string {
	if cfg.ChiAddr != "" {
		return cfg.ChiAddr
	}
	return fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
}

func main() {
	// `health` is a scratch-compatible healthcheck subcommand: it does an
	// internal GET to /health and exits 0 on 200, 1 otherwise. The image
	// is scratch (no shell, no wget/curl), so the compose HEALTHCHECK uses
	// `CMD ["/app", "health"]` (exec form) rather than a shell command.
	if len(os.Args) > 1 && os.Args[1] == "health" {
		if err := runHealthcheck(); err != nil {
			slog.Error("healthcheck failed", "error", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		slog.Error("startup failed", "error", err)
		os.Exit(1)
	}
}

func runHealthcheck() error {
	cfg := config.Get()
	cfg.BuildLabel = Version
	cfg.BuildCommit = ShortCommit()
	url := fmt.Sprintf("http://127.0.0.1:%d/health", cfg.Port)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil) // #nosec G107
	if err != nil {
		return fmt.Errorf("build healthcheck request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	return nil
}

func run() error {
	cfg := config.Get()
	cfg.BuildLabel = Version
	cfg.BuildCommit = ShortCommit()
	// Fail the boot on a transport that cannot work (missing notify endpoint,
	// unknown DELIVERY_TRANSPORT value) instead of the first delivery failing.
	if err := cfg.Validate(); err != nil {
		return err
	}

	// Boot the engine-free stack first: it owns the todo handler the
	// DagNats onboarding worker writes through, and DagNats must be up
	// before JetStream can exist (it owns the embedded NATS).
	stack, err := server.BootChi(cfg)
	if err != nil {
		return err
	}

	// lifecycleCtx bounds background boot work (workflow registration, DagNats
	// watchdogs) to the process lifetime: a shutdown cancels it, so a retry loop
	// stops promptly instead of burning its own timeouts.
	lifecycleCtx, stopLifecycle := context.WithCancel(context.Background())
	defer stopLifecycle()

	// DagNats owns the embedded NATS on :4222 and must boot before
	// startNATS so the realtime broadcaster can attach to it. It's always
	// compiled; when DAGNATS_ENABLED=false it no-ops.
	startDagNats(lifecycleCtx, cfg, stack.TodoHandler, stack.NotificationsHandler)
	defer shutdownDagNats()

	// notify is a dagnats PROGRAM on the engine above, served at /notify. Its
	// defer is registered AFTER the engine's so it runs FIRST: the program
	// drains before the engine it is attached to disappears.
	startNotify(lifecycleCtx, cfg, stack.Notify)
	defer stopNotify()

	// GoAkt owns the room actor system (standalone, no network). BootChi has
	// already run the room recipe, which starts its own host and publishes it as
	// the process default; startGoAkt ADOPTS that one rather than starting a
	// second (two systems with the same name leak the first). A tree whose room
	// recipe is trimmed has no default yet, and this is what starts it.
	startGoAkt(context.Background(), cfg)
	defer shutdownGoAkt()

	nc, js := startNATS(cfg)

	stack.AttachJetStream(lifecycleCtx, nc, js, cfg.NATS.LeafNodeURL != "")
	if aerr := stack.AttachEphemeral(nc); aerr != nil {
		slog.Warn("web: ephemeral bridge not attached", "error", aerr)
	}
	// Doc-scoped fan-out (presence, cursors, drafts, room roster) crosses
	// instances on its own wire; without it presence was per-instance and a
	// peer on another pod never showed up in the pill.
	if derr := stack.AttachDocBridge(nc); derr != nil {
		slog.Warn("web: doc bridge not attached", "error", derr)
	}
	// The FRAMES crossing instances (above) are not enough for the "X online"
	// pill: each instance only counts its own connections, so two tabs on
	// different pods both read "1 online". Federation publishes and merges the
	// per-instance rosters so the count is the union. It also holds the lease
	// goroutine, bound to lifecycleCtx.
	if ferr := stack.AttachPresenceFederation(lifecycleCtx, nc); ferr != nil {
		slog.Warn("web: presence federation not attached", "error", ferr)
	}

	// ChiAddr, when set, overrides Host:Port (same override cmd/desktop
	// uses for its webview proxy target). Empty keeps the default, so a
	// stock env never changes behaviour.
	addr := listenAddr(cfg)
	stop, bound, err := stack.Serve(addr)
	if err != nil {
		return err
	}
	defer stop()
	slog.Info("listening", "addr", bound)

	// The process is the server now (there is no framework run loop
	// underneath): block on signals so the deferred cleanups above —
	// stop() draining HTTP, engine stops, lifecycle cancel — run in
	// reverse order instead of being skipped at process exit.
	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	<-ctx.Done()
	slog.Info("shutting down")
	return nil
}
