// HTTP server construction and listener lifecycle.
package server

import (
	"context"
	"log/slog"
	"net"
	"net/http"
)

func serveChiOnListener(ln net.Listener, srv *http.Server, stack *ChiStack) func() {
	go func() {
		if serr := srv.Serve(ln); serr != nil && serr != http.ErrServerClosed {
			slog.Error("server: chi stack stopped", "error", serr)
		}
	}()
	slog.Info("server: chi flat stack listening", "addr", ln.Addr())
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		_ = srv.Shutdown(ctx)
		stack.closeStack()
	}
}

// Handler serves the composed stack to a caller inside this process instead of
// a listener — a shell webview that answers its own scheme from Go. No port
// opens and no cleartext hop exists, which is what lets a phone's webview load
// the app at all: Android refuses cleartext to 127.0.0.1 unless the app's
// manifest names the host, and MyGo generates that manifest with no field for
// it. stop is the same contract Serve hands out (consumer cancelled, shutdown
// hooks, DB closed).
func (s *ChiStack) Handler() (h http.Handler, stop func()) {
	return s.mux, func() { s.closeStack() }
}

// closeStack is the cleanup both entry points share: Serve's stop, after HTTP
// drains, and Handler's, where there is no HTTP server to drain.
func (s *ChiStack) closeStack() {
	s.cancelConsumer()
	for _, stop := range s.shutdown {
		stop()
	}
	_ = s.sqlDB.Close()
}
