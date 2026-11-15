package main

import (
	"18sh-backend/internal/infrastructure/logger"
	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/infrastructure/websocket"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	var (
		port    int
		dataDir string
	)

	flag.IntVar(&port, "p", 8080, "WebSocket server port")
	flag.StringVar(&dataDir, "data-dir", "./data", "Data directory for game files")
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
	go hub.Run()

	// Setup HTTP routes
	http.HandleFunc("/ws", hub.ServeWs)
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "18SH WebSocket Server running on port %d\n", port)
	})

	// Setup graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start HTTP server in a goroutine
	serverAddr := fmt.Sprintf(":%d", port)
	go func() {
		log.Printf("[SERVER] Starting WebSocket server on %s", serverAddr)
		log.Printf("[SERVER] Data directory: %s", dataDir)
		if err := http.ListenAndServe(serverAddr, nil); err != nil {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// Wait for shutdown signal
	<-sigChan
	log.Println("[SERVER] Shutting down...")
}
