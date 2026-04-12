package websocket

import (
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/logger"
	"18sh-backend/internal/infrastructure/persistence"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Message represents a WebSocket message
type Message struct {
	Type    string      `json:"type"`
	Payload interface{} `json:"payload"`
}

// Hub maintains the set of active clients and broadcasts messages
type Hub struct {
	clients    map[*Client]bool
	broadcast  chan []byte
	register   chan *Client
	unregister chan *Client
	gameStates map[string]*game.State
	repo       *persistence.Repository
	mu         sync.RWMutex
}

// Client represents a single WebSocket connection
type Client struct {
	hub      *Hub
	conn     *websocket.Conn
	send     chan []byte
	gameName string
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for development
	},
}

// NewHub creates a new WebSocket hub
func NewHub(repo *persistence.Repository) *Hub {
	return &Hub{
		broadcast:  make(chan []byte),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		clients:    make(map[*Client]bool),
		gameStates: make(map[string]*game.State),
		repo:       repo,
	}
}

// Run starts the hub
func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.clients[client] = true
			logger.Printf("[HUB] Client registered for game: %s (total clients: %d)", client.gameName, len(h.clients))

			// Try to load game state if not in memory
			h.mu.RLock()
			state, ok := h.gameStates[client.gameName]
			h.mu.RUnlock()

			if !ok {
				logger.Printf("Game %s not in memory, trying to load from disk...", client.gameName)
				// Try to load from disk
				if loadedState, err := h.repo.Load(client.gameName); err == nil {
					logger.Printf("Successfully loaded game %s from disk", client.gameName)
					h.mu.Lock()
					h.gameStates[client.gameName] = loadedState
					h.mu.Unlock()
					state = loadedState
					ok = true
				} else {
					logger.Printf("Failed to load game %s from disk: %v", client.gameName, err)
				}
			} else {
				logger.Printf("Game %s found in memory", client.gameName)
			}

			// Send current state if available
			if ok && state != nil {
				logger.Printf("[HUB] Sending state to client for game: %s", client.gameName)
				msg := Message{Type: "state", Payload: state}
				data, err := json.Marshal(msg)
				if err != nil {
					logger.Printf("[HUB] Error marshaling state for game %s: %v", client.gameName, err)
				} else {
					logger.Printf("[HUB] State marshaled successfully, sending %d bytes to client channel", len(data))
					select {
					case client.send <- data:
						logger.Printf("[HUB] State queued for client for game: %s", client.gameName)
					case <-time.After(5 * time.Second):
						logger.Printf("[HUB] ERROR: Timeout sending state to client for game: %s", client.gameName)
					}
				}
			} else {
				if !ok {
					logger.Printf("[HUB] No state available for game: %s", client.gameName)
				} else {
					logger.Printf("[HUB] State is nil for game: %s", client.gameName)
				}
			}

		case client := <-h.unregister:
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.send)
				logger.Printf("[HUB] Client unregistered for game: %s (total clients: %d)", client.gameName, len(h.clients))
			} else {
				logger.Printf("[HUB] Attempted to unregister unknown client for game: %s", client.gameName)
			}

		case message := <-h.broadcast:
			clientCount := len(h.clients)
			logger.Printf("[HUB] Broadcasting message to %d clients", clientCount)
			sentCount := 0
			for client := range h.clients {
				select {
				case client.send <- message:
					sentCount++
					logger.Printf("[HUB] Message queued for client (game: %s)", client.gameName)
				default:
					logger.Printf("[HUB] Client channel full, closing (game: %s)", client.gameName)
					close(client.send)
					delete(h.clients, client)
				}
			}
			logger.Printf("[HUB] Message sent to %d/%d clients", sentCount, clientCount)
		}
	}
}

// BroadcastState sends the current game state to all clients
func (h *Hub) BroadcastState(gameName string, state *game.State) {
	logger.Printf("[BROADCAST] BroadcastState called for game: %s", gameName)

	h.mu.Lock()
	h.gameStates[gameName] = state
	clientCount := len(h.clients)
	h.mu.Unlock()

	logger.Printf("[BROADCAST] Broadcasting to %d clients", clientCount)

	msg := Message{Type: "state", Payload: state}
	data, err := json.Marshal(msg)
	if err != nil {
		logger.Printf("[BROADCAST] Error marshaling state: %v", err)
		return
	}

	// Use goroutine to avoid blocking - ensures message is delivered
	go func() {
		h.broadcast <- data
		logger.Printf("[BROADCAST] State broadcast sent for game: %s", gameName)
	}()
}

// BroadcastGamesList sends the games list to all connected clients
func (h *Hub) BroadcastGamesList() {
	games, err := h.repo.ListGames()
	if err != nil {
		logger.Printf("[BROADCAST] Error listing games: %v", err)
		return
	}

	msg := Message{Type: "games_list", Payload: games}
	data, err := json.Marshal(msg)
	if err != nil {
		logger.Printf("[BROADCAST] Error marshaling games list: %v", err)
		return
	}

	// Use goroutine to avoid blocking
	go func() {
		h.broadcast <- data
		logger.Printf("[BROADCAST] Games list broadcast sent")
	}()
}

// ServeWs handles WebSocket requests
func (h *Hub) ServeWs(w http.ResponseWriter, r *http.Request) {
	gameName := r.URL.Query().Get("game")
	if gameName == "" {
		gameName = "default"
	}

	logger.Printf("[SERVE] WebSocket connection request for game: %s", gameName)

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		logger.Printf("[SERVE] WebSocket upgrade error: %v", err)
		return
	}

	logger.Printf("[SERVE] WebSocket upgraded successfully for game: %s", gameName)

	client := &Client{
		hub:      h,
		conn:     conn,
		send:     make(chan []byte, 256),
		gameName: gameName,
	}

	// Start pump goroutines BEFORE registering to ensure they're ready to receive
	go client.writePump()
	go client.readPump()
	logger.Printf("[SERVE] Pump goroutines started for game: %s", gameName)

	// Give pumps a moment to start
	time.Sleep(10 * time.Millisecond)

	// Now register the client - this will trigger initial state send
	client.hub.register <- client
	logger.Printf("[SERVE] Client registration sent for game: %s", gameName)
}

func (c *Client) readPump() {
	logger.Printf("[READ] Starting readPump for game: %s", c.gameName)
	defer func() {
		logger.Printf("[READ] readPump ending for game: %s, sending unregister", c.gameName)
		c.hub.unregister <- c
		c.conn.Close()
	}()

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				logger.Printf("[READ] WebSocket error for game %s: %v", c.gameName, err)
			} else {
				logger.Printf("[READ] WebSocket closed for game %s: %v", c.gameName, err)
			}
			break
		}

		// Handle incoming messages
		var msg Message
		if err := json.Unmarshal(message, &msg); err != nil {
			logger.Printf("Error parsing message: %v", err)
			continue
		}

		switch msg.Type {
		case "list_games":
			c.handleListGames()
		}
	}
}

func (c *Client) handleListGames() {
	games, err := c.hub.repo.ListGames()
	if err != nil {
		logger.Printf("Error listing games: %v", err)
		// Return error to client
		msg := Message{Type: "error", Payload: err.Error()}
		data, _ := json.Marshal(msg)
		c.send <- data
		return
	}

	msg := Message{Type: "games_list", Payload: games}
	data, _ := json.Marshal(msg)
	c.send <- data
}

func (c *Client) writePump() {
	logger.Printf("[WRITE] Starting writePump for game: %s", c.gameName)
	defer func() {
		logger.Printf("[WRITE] writePump ending for game: %s", c.gameName)
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			if !ok {
				logger.Printf("[WRITE] Client writePump: channel closed for game %s", c.gameName)
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			logger.Printf("[WRITE] Client writePump: sending message to game %s", c.gameName)
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				logger.Printf("[WRITE] Client writePump: write error for game %s: %v", c.gameName, err)
				return
			}
			logger.Printf("[WRITE] Client writePump: message sent successfully to game %s", c.gameName)
		}
	}
}
