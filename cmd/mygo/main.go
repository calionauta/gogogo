// Command mygo is the MyGo peer shell over the exact same flat stack the
// web app uses. It boots the stack via internal/server, then opens a MyGo
// webview window on it — the MyGo counterpart of cmd/desktop (Wails).
//
// Two transports, by MYGO_TRANSPORT:
//
//   - "loopback" (default): the stack listens on an ephemeral loopback port
//     and the window loads http://127.0.0.1:<port>. A real origin keeps
//     cookies, SameSite=Lax, CSP nonces and the service worker behaving
//     exactly as in the browser. This is the proven desktop path.
//   - "scheme": the webview asks this process for gogogo://localhost/, served
//     by internal/server's Handler through mygo.Protocol — no port opens and
//     no cleartext hop exists. That is the only transport a phone can use:
//     Android refuses cleartext to 127.0.0.1 unless the app's manifest names
//     the host, and MyGo generates that manifest with no field for it. The
//     session cookie is carried by desktopboot.SchemeCookieJar because WebKit
//     does not persist cookies set on a custom scheme.
//
// Both boot the same cfg by the same BootChi path, so the shell is identical
// either way; only how its bytes reach the webview differs.
//
// This is a separate build target, not part of the default web build/test
// loop, and no CI job compiles it (like cmd/desktop and cmd/gui).
// make mygo is the gate; make mygo-mobile builds for a phone.
// scripts/web-packages.sh excludes it.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"runtime"
	"strconv"

	natsio "github.com/nats-io/nats.go"

	"github.com/calionauta/gogogo/config"
	"github.com/calionauta/gogogo/internal/cloudcfg"
	"github.com/calionauta/gogogo/internal/desktopboot"
	"github.com/calionauta/gogogo/internal/nats"
	"github.com/calionauta/gogogo/internal/server"

	"github.com/egoist/mygo"
)

func main() {
	// The single-instance lock is acquired here, before the backend boots:
	// a duplicate launch must not open a second listener, a second NATS and
	// a second writer on the same database file. MyGo's lock is keyed by
	// application name (+ identifier when packaged), not by database path
	// like Wails — so two profiles (different TURSO_DB_PATH) share one lock
	// in v1; the opener exits cleanly and the first instance receives the
	// args (OnSecondInstance). A second backend would only die later on
	// Turso's "File is locked" error — the lock is the clean gate.
	if !mygo.App.RequestSingleInstanceLock() {
		slog.Info("mygo: second instance, exiting")
		return
	}
	cfg := mygoConfig()
	desktopboot.ScopeInstanceIdentity(cfg)

	nat, js := startTransport(cfg)

	var nc *natsio.Conn
	if nat != nil {
		nc = nat.Conn
	}

	var (
		stopChi func()
		viewURL string
		err     error
	)
	if schemeTransport() {
		// Phones: the webview asks this process for gogogo://, so no port opens
		// and there is no cleartext hop for Android to refuse.
		stopChi, viewURL, err = startInProcess(cfg, nc, js)
	} else {
		stopChi, viewURL, err = startLoopback(cfg, nc, js)
	}
	if err != nil {
		slog.Error("boot failed", "error", err)
		os.Exit(1)
	}
	if stopChi == nil {
		slog.Error("boot failed: chi stack did not start", "addr", cfg.ChiAddr)
		os.Exit(1)
	}
	defer stopChi()
	slog.Info("mygo: window on flat stack", "transport", transportName(), "url", viewURL)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:  "Gogogo Template",
			Width:  1280,
			Height: 860,
			URL:    viewURL,
			Page:   mygo.PageOptions{TrustedOrigins: []string{viewURL}},
		})
	})
	if runErr := mygo.App.Run(); runErr != nil {
		slog.Error("mygo run", "error", runErr)
		os.Exit(1)
	}
}

// startLoopback serves the stack on an ephemeral loopback port — the proven
// desktop transport — and reports the origin the window loads.
func startLoopback(cfg *config.Config, nc *natsio.Conn, js nats.JetStreamLike,
) (stop func(), viewURL string, err error) {
	portArg := "0"
	if os.Getenv("PORT") != "" {
		portArg = strconv.Itoa(cfg.Port)
	}
	cfg.ChiAddr = net.JoinHostPort(cfg.Host, portArg)
	stop, addr, err := server.StartChi(cfg, nc, js)
	if err != nil || stop == nil {
		return stop, "", err
	}
	port, perr := desktopboot.PortOf(addr)
	if perr != nil {
		stop()
		return nil, "", fmt.Errorf("boot failed: unparsable listener address %s: %w", addr, perr)
	}
	return stop, desktopboot.WebviewURL(cfg.Host, port), nil
}

// shellScheme is the custom scheme the scheme transport serves the app on. It
// must not be http, https or file (MyGo reserves those), and it is what the
// window loads as gogogo://localhost/ — WebView2 maps it to
// http://gogogo.localhost, Android to https://gogogo.localhost, the other
// webviews to the scheme itself.
const shellScheme = "gogogo"

// startInProcess mounts the same flat stack the loopback transport serves on a
// MyGo scheme instead of a listener. The handler is the stack's own mux, so
// every route, guard, RBAC check and SSE stream is the one cmd/web serves; only
// the socket in front of it is gone. The cookie jar replaces the webview's
// cookie store, which cannot hold a custom scheme's cookies.
func startInProcess(cfg *config.Config, nc *natsio.Conn, js nats.JetStreamLike,
) (stop func(), viewURL string, err error) {
	stack, err := server.BootChi(cfg)
	if err != nil {
		return nil, "", err
	}
	stack.AttachJetStream(context.Background(), nc, js, cfg.NATS.LeafNodeURL != "")
	if aerr := stack.AttachEphemeral(nc); aerr != nil {
		slog.Warn("server: ephemeral bridge not attached", "error", aerr)
	}
	if derr := stack.AttachDocBridge(nc); derr != nil {
		slog.Warn("server: doc bridge not attached", "error", derr)
	}
	h, stopStack := stack.Handler()
	if herr := mygo.Protocol.Handle(shellScheme,
		desktopboot.NewSchemeCookieJar().Wrap(h)); herr != nil {
		stopStack()
		return nil, "", herr
	}
	return stopStack, shellScheme + "://localhost/", nil
}

// schemeTransport reports whether the window loads gogogo:// instead of a
// loopback port. A phone always does: Android refuses cleartext to 127.0.0.1
// unless the app's manifest names the host, and MyGo generates that manifest
// with no field for it, so a loopback URL would open a blank window. Desktops
// keep the proven loopback origin. MYGO_TRANSPORT overrides either way.
func schemeTransport() bool {
	switch os.Getenv("MYGO_TRANSPORT") {
	case "scheme":
		return true
	case "loopback":
		return false
	}
	return runtime.GOOS == "android" || runtime.GOOS == "ios"
}

// transportName reports which transport the window loads, for the boot log.
func transportName() string {
	if schemeTransport() {
		return "scheme"
	}
	return "loopback"
}

// mygoConfig loads config and applies the shell's overrides. The shell has
// exactly one client — its own webview — so it listens on loopback unless
// the operator names a HOST. SecureCookies is cleared because WebKit
// drops a Secure cookie over http://127.0.0.1; loopback is the only hop
// the cookie crosses, where Secure protects nothing. The shell is the
// thing that is gated (LicenseGate=true); the web deploy stays the issuer.
func mygoConfig() *config.Config {
	cfg := config.Load()
	if os.Getenv("HOST") == "" {
		cfg.Host = "127.0.0.1"
	}
	cfg.Auth.SecureCookies = false
	cfg.LicenseGate = true
	applySyncConfig(cfg)
	return cfg
}

// applySyncConfig turns the connection saved at /account into the NATS
// leaf node the shell boots with. An explicit NATS_LEAFNODE_URL always
// wins, so an operator's environment is never overridden by a UI setting.
func applySyncConfig(cfg *config.Config) {
	if os.Getenv("NATS_LEAFNODE_URL") != "" {
		return
	}
	c, err := cloudcfg.Load(cloudcfg.Path(cfg.DataDir))
	if err != nil {
		slog.Warn("mygo: cloud sync config ignored", "error", err)
		return
	}
	if c == nil {
		return
	}
	leaf, lerr := cloudcfg.LeafURL(*c)
	if lerr != nil {
		slog.Warn("mygo: cloud sync URL invalid", "error", lerr)
		return
	}
	cfg.NATS.Enabled = true
	cfg.NATS.LeafNodeURL = leaf
	slog.Info("mygo: cloud sync configured", "url", c.URL)
}

// startTransport boots the realtime transport. A configured central NATS
// URL makes this instance a Leaf Node; otherwise a standalone embedded
// NATS serves local realtime. A failed leaf start falls back to the
// embedded server; only a failed embedded start returns nil (SSE only).
func startTransport(cfg *config.Config) (*nats.Handle, nats.JetStreamLike) {
	if cfg.NATS.LeafNodeURL != "" {
		h, err := nats.StartLeafNode(cfg.NATS.StoreDir, cfg.NATS.LeafNodeURL)
		if err == nil {
			return h, h.JS
		}
		slog.Warn("leaf node start failed, falling back to embedded NATS", "error", err)
	}
	if !cfg.NATS.Enabled {
		return nil, nil
	}
	h, err := nats.StartEmbeddedOn(cfg.NATS.StoreDir, cfg.NATS.Listen, cfg.NATS.Token)
	if err != nil {
		slog.Warn("NATS start failed, in-memory broadcaster only", "error", err)
		return nil, nil
	}
	return h, h.JS
}
