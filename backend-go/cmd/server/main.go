package main

import (
	"18sh-backend/internal/infrastructure/logger"
	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/infrastructure/serverboot"
	"18sh-backend/internal/infrastructure/websocket"
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	var (
		port    int
		dataDir string
		webDir  string
	)

	flag.IntVar(&port, "p", 8080, "WebSocket server port")
	flag.StringVar(&dataDir, "data-dir", "./data", "Data directory for game files")
	flag.StringVar(&webDir, "web", "../frontend/build", "Built frontend to serve")
	flag.Parse()

	// Initialize the file logger. Without this the hub's logger.Printf calls
	// are silent no-ops in this binary (cmd/tui already does the same). A
	// failure is non-fatal: keep serving with a stderr warning.
	if err := logger.Init("./logs"); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Failed to initialize logger: %v\n", err)
	}

	// Ensure data directory exists
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		log.Fatalf("Failed to create data directory: %v", err)
	}

	// Initialize repository
	repo := persistence.NewRepository(dataDir)

	// Create and start WebSocket hub
	hub := websocket.NewHub(repo)
	hub.Port, hub.WebDir = port, webDir
	go hub.Run()

	srv := serverboot.Serve(hub)

	// Setup graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start HTTP server in a goroutine
	serverAddr := fmt.Sprintf(":%d", port)
	log.Printf("[SERVER] Starting WebSocket server on %s", serverAddr)
	log.Printf("[SERVER] Data directory: %s", dataDir)

	// Graceful shutdown: drain in-flight requests and WS writes, then stop.
	// 5s is generous for a local dev tool.
	<-sigChan
	log.Println("[SERVER] Shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[SERVER] Shutdown: %v", err)
	}
}
