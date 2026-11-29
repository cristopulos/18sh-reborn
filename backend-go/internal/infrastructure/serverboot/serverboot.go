// Package serverboot starts the shared WebSocket/HTTP endpoint used by both
// binaries: cmd/server (headless) and the TUI's embedded server. One place
// owns route registration and the listen goroutine, so the two hosts cannot
// drift.
package serverboot

import (
	"errors"
	"fmt"
	"net/http"

	"18sh-backend/internal/infrastructure/logger"
	"18sh-backend/internal/infrastructure/websocket"
)

// Serve registers the /ws endpoint (plus any caller-supplied routes) on a
// fresh mux and starts serving on the port in a background goroutine.
//
// A fresh mux per call removes the DefaultServeMux hazard where registering
// /ws twice panics — relevant for long-lived hosts that may restart their
// embedded server.
//
// The returned *http.Server is already listening (or about to; callers that
// care should treat ErrServerClosed as the only failure signal). Shut it
// down with Shutdown for a clean close; the TUI lets process exit clean up.
func Serve(hub *websocket.Hub, port int, extraRoutes func(mux *http.ServeMux)) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.ServeWs)
	if extraRoutes != nil {
		extraRoutes(mux)
	}

	srv := &http.Server{Addr: fmt.Sprintf(":%d", port), Handler: mux}
	go func() {
		logger.Printf("[HTTP] Starting WebSocket server on port %d", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Printf("[HTTP] WebSocket server error: %v", err)
		}
	}()
	return srv
}
