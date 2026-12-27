package main

import (
	"18sh-backend/internal/infrastructure/logger"
	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/infrastructure/websocket"
	"18sh-backend/internal/ui/tui"
	"flag"
	"fmt"
	"os"
)

func main() {
	var (
		gameName    string
		gameVariant string
		wsPort      int
		webDir      string
	)

	flag.StringVar(&gameName, "game", "", "Game name (opens game selector if not provided)")
	flag.StringVar(&gameVariant, "variant", "1846", "Game variant (1846, 18USA, 18Mex, 1849, 1860, 1862, 1830, '1889 Shikkoku')")
	flag.IntVar(&wsPort, "ws", 8080, "WebSocket server port")
	flag.StringVar(&webDir, "web", "../frontend/build", "Built frontend to serve")
	flag.Parse()

	// Initialize file logger
	if err := logger.Init("./logs"); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Failed to initialize logger: %v\n", err)
	}

	// Setup paths
	dataDir := "./data"
	repo := persistence.NewRepository(dataDir)

	// Create WebSocket hub and start it
	hub := websocket.NewHub(repo)
	hub.Port, hub.WebDir = wsPort, webDir
	go hub.Run() // Start hub in background goroutine

	// Create TUI app
	app := tui.NewApp(repo, hub, wsPort)

	var err error
	if gameName != "" {
		// Load or create specific game
		if err = app.LoadOrCreateGame(gameName, gameVariant); err != nil {
			fmt.Fprintf(os.Stderr, "Error loading game: %v\n", err)
			os.Exit(1)
		}
		err = app.Run()
	} else {
		// Show game selector
		err = app.RunWithGameSelector()
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
		os.Exit(1)
	}
}
