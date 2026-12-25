package websocket

import (
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/logger"
	"18sh-backend/internal/infrastructure/persistence"
	"context"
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

// broadcastMsg is a message queued for the hub's broadcast loop. gameName
// scopes delivery: only clients registered for that game receive it. An
// empty gameName means "fan out to every client" (e.g. the games list). A
// message with a client goes to that client only.
type broadcastMsg struct {
	client   *Client
	gameName string
	data     []byte
}

// cachedState is a cached serialized game state and the moment it was cached.
// cachedAt is compared against the save file's mtime on client register so a
// snapshot overtaken by a save written by another process is never served
// stale.
type cachedState struct {
	data     []byte
	cachedAt time.Time
}

// Hub maintains the set of active clients and broadcasts messages
type Hub struct {
	clients map[*Client]bool
	// pending queues broadcasts in call order; notify wakes the hub loop. The
	// sender never blocks and an older state can never overtake a newer one.
	pending    []broadcastMsg
	notify     chan struct{}
	register   chan *Client
	unregister chan *Client
	// gameStates holds the last serialized state snapshot per game name. The
	// bytes are produced synchronously by BroadcastState while the TUI
	// goroutine still owns the *game.State, so the hub goroutine never
	// marshals a state another goroutine may be mutating. Freshness against
	// the save file is re-checked on every register (snapshotFor).
	gameStates map[string]*cachedState
	repo       *persistence.Repository
	mu         sync.RWMutex
	// boardMu serializes load-change-save cycles on map files.
	boardMu sync.Mutex
	// current is the game open in the TUI, shown to pages that name none.
	current string

	// Port and WebDir (the built frontend) describe the web server. Set them
	// before it starts.
	Port   int
	WebDir string
}

// Client represents a single WebSocket connection
type Client struct {
	hub      *Hub
	conn     *websocket.Conn
	send     chan []byte
	gameName string
	// following is set when the page named no game.
	following bool
	// stopRoutes cancels the route search in progress. Only readPump uses it.
	stopRoutes context.CancelFunc
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		// TODO(deploy): allow-all is fine for this local dev tool, but any
		// non-local deployment must restrict origins (e.g. compare r.Header
		// "Origin" against a configured allow-list); otherwise any website
		// can open a cross-origin WebSocket and drive/inspect games.
		return true // Allow all origins for development
	},
}

// WebSocket timings. Browsers answer protocol-level pings natively, so the
// ping/pong keepalive needs no client-side support: the frontend's plain
// WebSocket is kept alive and dead TCP connections are dropped.
const (
	// writeWait bounds every individual write so a stalled peer cannot block
	// the writePump forever (a blocked writePump would also stall the hub's
	// snapshot queueing for that client).
	writeWait = 10 * time.Second
	// pongWait is how long the server tolerates silence from a client. Any
	// read (including the pong reply) extends it.
	pongWait = 60 * time.Second
	// pingPeriod must be shorter than pongWait so the reply always lands
	// before the deadline expires.
	pingPeriod = 50 * time.Second
)

// NewHub creates a new WebSocket hub
func NewHub(repo *persistence.Repository) *Hub {
	return &Hub{
		notify:     make(chan struct{}, 1),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		clients:    make(map[*Client]bool),
		gameStates: make(map[string]*cachedState),
		repo:       repo,
	}
}

// Run starts the hub
func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			// h.clients is shared with readers; every mutation takes the
			// write lock.
			h.mu.Lock()
			h.clients[client] = true
			clientCount := len(h.clients)
			h.mu.Unlock()
			logger.Printf("[HUB] Client registered for game: %s (total clients: %d)", client.gameName, clientCount)

			// Serve the latest serialized snapshot for this client's game,
			// if one exists. snapshotFor discards a cached snapshot that is
			// older than the save file's mtime, so a snapshot rewritten by
			// another process on the same data dir is reloaded, never served
			// stale.
			snapshot := h.snapshotFor(client.gameName)

			if snapshot == nil {
				logger.Printf("Game %s not cached (or cache stale), trying to load from disk...", client.gameName)
				// Try to load from disk. The loaded state is fresh and owned
				// by this goroutine, so marshaling here is safe; the result
				// is stored as bytes for later clients.
				if loadedState, err := h.repo.Load(client.gameName); err == nil {
					logger.Printf("Successfully loaded game %s from disk", client.gameName)
					if data, merr := json.Marshal(Message{Type: "state", Payload: loadedState}); merr == nil {
						fresh := &cachedState{data: data, cachedAt: time.Now()}
						h.mu.Lock()
						h.gameStates[client.gameName] = fresh
						h.mu.Unlock()
						snapshot = fresh
					} else {
						logger.Printf("[HUB] Error marshaling state for game %s: %v", client.gameName, merr)
					}
				} else {
					logger.Printf("Failed to load game %s from disk: %v", client.gameName, err)
				}
			} else {
				logger.Printf("Game %s found in memory", client.gameName)
			}

			// Send current state if available (already scoped to the
			// client's own game via the gameStates key). Queueing goes
			// through trySend so this send can never race with another
			// goroutine closing client.send.
			if snapshot != nil && snapshot.data != nil {
				logger.Printf("[HUB] Sending state to client for game: %s", client.gameName)
				if h.trySend(client, snapshot.data) {
					logger.Printf("[HUB] State queued for client for game: %s", client.gameName)
				} else {
					logger.Printf("[HUB] ERROR: Client unavailable while queueing state for game: %s", client.gameName)
				}
			} else {
				logger.Printf("[HUB] No state available for game: %s", client.gameName)
			}

		case client := <-h.unregister:
			h.mu.Lock()
			_, known := h.clients[client]
			if known {
				delete(h.clients, client)
			}
			h.mu.Unlock()

			if known {
				close(client.send)
				logger.Printf("[HUB] Client unregistered for game: %s", client.gameName)
			} else {
				logger.Printf("[HUB] Attempted to unregister unknown client for game: %s", client.gameName)
			}

		case <-h.notify:
			h.mu.Lock()
			messages := h.pending
			h.pending = nil
			h.mu.Unlock()
			for _, message := range messages {
				h.deliver(message)
			}
		}
	}
}

// enqueue schedules a broadcast behind every earlier one.
func (h *Hub) enqueue(message broadcastMsg) {
	h.mu.Lock()
	h.pending = append(h.pending, message)
	h.mu.Unlock()
	select {
	case h.notify <- struct{}{}:
	default: // a wake-up is already pending
	}
}

// deliver fans one message out to the clients it is scoped to.
func (h *Hub) deliver(message broadcastMsg) {
	// Hold the write lock for the whole fan-out: it covers both the
	// map read and the "slow client" removal below.
	h.mu.Lock()
	clientCount := len(h.clients)
	logger.Printf("[HUB] Broadcasting message (game: %q) to %d clients", message.gameName, clientCount)
	sentCount := 0
	for client := range h.clients {
		// Per-game filter: empty gameName fans out to everyone.
		if message.client != nil && message.client != client {
			continue
		}
		if message.gameName != "" && message.gameName != client.gameName {
			continue
		}
		select {
		case client.send <- message.data:
			sentCount++
			logger.Printf("[HUB] Message queued for client (game: %s)", client.gameName)
		default:
			logger.Printf("[HUB] Client channel full, closing (game: %s)", client.gameName)
			close(client.send)
			delete(h.clients, client)
		}
	}
	h.mu.Unlock()
	logger.Printf("[HUB] Message sent to %d/%d clients", sentCount, clientCount)
}

// trySend queues data for a single client. Every write to client.send that
// can run concurrently with the hub loop goes through here so the hub mutex
// serializes it with the unregister and slow-client close paths — a bare
// `c.send <- data` from readPump could otherwise panic with "send on closed
// channel" if the hub dropped the client in the meantime.
//
// Returns false when the client is already gone or its queue is full; in the
// full case it is dropped exactly like the broadcast path drops slow clients.
func (h *Hub) trySend(client *Client, data []byte) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.clients[client]; !ok {
		return false
	}
	select {
	case client.send <- data:
		return true
	default:
		logger.Printf("[HUB] Client channel full, closing (game: %s)", client.gameName)
		close(client.send)
		delete(h.clients, client)
		return false
	}
}

// snapshotFor returns the cached snapshot for gameName, or nil when the
// caller should load from disk. A cached snapshot whose cachedAt predates the
// save file's mtime is treated as stale: another process (or binary) sharing
// the data dir may have rewritten the save after it was cached.
func (h *Hub) snapshotFor(gameName string) *cachedState {
	h.mu.RLock()
	entry := h.gameStates[gameName]
	h.mu.RUnlock()
	if entry == nil {
		return nil
	}
	if mod, ok := h.repo.ModTime(gameName); ok && mod.After(entry.cachedAt) {
		return nil
	}
	return entry
}

// Purge drops the cached snapshot for a game. Call when the host leaves the
// game so a deleted, rewound or renamed game is never served to late joiners.
func (h *Hub) Purge(gameName string) {
	h.mu.Lock()
	delete(h.gameStates, gameName)
	h.mu.Unlock()
	if h.currentGame() == gameName {
		h.setCurrent("")
	}
}

// BroadcastState sends the current game state to all clients subscribed to
// the game. The state is marshaled synchronously (the caller — typically
// the TUI goroutine — owns it at this moment) and the resulting snapshot is
// stored for late joiners.
func (h *Hub) BroadcastState(gameName string, state *game.State) {
	logger.Printf("[BROADCAST] BroadcastState called for game: %s", gameName)

	msg := Message{Type: "state", Payload: state}
	data, err := json.Marshal(msg)
	if err != nil {
		logger.Printf("[BROADCAST] Error marshaling state: %v", err)
		return
	}

	h.mu.Lock()
	h.gameStates[gameName] = &cachedState{data: data, cachedAt: time.Now()}
	clientCount := len(h.clients)
	h.mu.Unlock()
	h.setCurrent(gameName)

	logger.Printf("[BROADCAST] Broadcasting to %d clients", clientCount)

	h.enqueue(broadcastMsg{gameName: gameName, data: data})
	h.refreshTurns(gameName, state)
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

	// Empty gameName = fan-out to all.
	h.enqueue(broadcastMsg{data: data})
}

// ServeWs handles WebSocket requests
func (h *Hub) ServeWs(w http.ResponseWriter, r *http.Request) {
	gameName := r.URL.Query().Get("game")
	following := gameName == ""
	if following {
		if gameName = h.currentGame(); gameName == "" {
			gameName = "default"
		}
	}

	logger.Printf("[SERVE] WebSocket connection request for game: %s", gameName)

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		logger.Printf("[SERVE] WebSocket upgrade error: %v", err)
		return
	}

	logger.Printf("[SERVE] WebSocket upgraded successfully for game: %s", gameName)

	client := &Client{
		hub:       h,
		conn:      conn,
		send:      make(chan []byte, 256),
		gameName:  gameName,
		following: following,
	}

	// Start the write pump before registering and the read pump after it, so
	// no request is answered before the client is known. The register path queues the snapshot on the buffered (256)
	// send channel, so no settling delay is needed — writePump may start
	// draining at any time without losing the message.
	go client.writePump()
	logger.Printf("[SERVE] Write pump started for game: %s", gameName)

	// Now register the client - this will trigger initial state send
	client.hub.register <- client
	go client.readPump()
	logger.Printf("[SERVE] Client registration sent for game: %s", gameName)
}

func (c *Client) readPump() {
	logger.Printf("[READ] Starting readPump for game: %s", c.gameName)
	defer func() {
		logger.Printf("[READ] readPump ending for game: %s, sending unregister", c.gameName)
		if c.stopRoutes != nil {
			c.stopRoutes()
		}
		c.hub.unregister <- c
		c.conn.Close()
	}()

	// Keepalive: the client must answer the protocol-level pings sent by
	// writePump (browsers do this natively). Silence for pongWait tears the
	// connection down, which frees the hub entry for a dead peer.
	c.conn.SetReadLimit(4096)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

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
		var msg struct {
			Type    string          `json:"type"`
			Payload json.RawMessage `json:"payload"`
		}
		if err := json.Unmarshal(message, &msg); err != nil {
			logger.Printf("Error parsing message: %v", err)
			continue
		}

		switch msg.Type {
		case "list_games":
			c.handleListGames()
		case "join":
			c.handleJoin()
		case "map_open":
			c.handleMap(nil, false)
		case "map_edit":
			c.handleMap(msg.Payload, true)
		case "routes":
			c.handleRoutes(msg.Payload)
		}
	}
}

func (c *Client) handleListGames() {
	games, err := c.hub.repo.ListGames()
	if err != nil {
		logger.Printf("Error listing games: %v", err)
		// Return error to client through the hub-serialized enqueue path.
		msg := Message{Type: "error", Payload: err.Error()}
		data, _ := json.Marshal(msg)
		c.hub.trySend(c, data)
		return
	}

	msg := Message{Type: "games_list", Payload: games}
	data, _ := json.Marshal(msg)
	c.hub.trySend(c, data)
}

func (c *Client) writePump() {
	logger.Printf("[WRITE] Starting writePump for game: %s", c.gameName)
	defer func() {
		logger.Printf("[WRITE] writePump ending for game: %s", c.gameName)
		c.conn.Close()
	}()

	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()

	for {
		select {
		case message, ok := <-c.send:
			// Bound the write so a stuck peer cannot wedge this goroutine.
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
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

		case <-ticker.C:
			// Protocol-level ping: the browser answers it automatically and
			// the pong handler in readPump extends the read deadline.
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				logger.Printf("[WRITE] Client writePump: ping error for game %s: %v", c.gameName, err)
				return
			}
			logger.Printf("[WRITE] Client writePump: ping sent to game %s", c.gameName)
		}
	}
}
