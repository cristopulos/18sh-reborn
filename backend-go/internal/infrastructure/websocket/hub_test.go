package websocket

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"

	"github.com/gorilla/websocket"
)

// startHub spins up an in-process hub behind an httptest server and returns
// the hub plus a dialer for /ws?game=<name>.
func startHub(t *testing.T) (*Hub, func(gameName string) *websocket.Conn) {
	t.Helper()

	hub := NewHub(persistence.NewRepository(t.TempDir()))
	go hub.Run()

	srv := httptest.NewServer(http.HandlerFunc(hub.ServeWs))
	t.Cleanup(func() {
		srv.Close()
	})

	dial := func(gameName string) *websocket.Conn {
		t.Helper()
		wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?game=" + gameName
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("dial %s: %v", wsURL, err)
		}
		t.Cleanup(func() { conn.Close() })
		return conn
	}
	return hub, dial
}

type wsEnvelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type wsStatePayload struct {
	GameName string `json:"gameName"`
}

// readEnvelope reads one message with a deadline, returning the decoded
// envelope.
func readEnvelope(t *testing.T, conn *websocket.Conn, timeout time.Duration) wsEnvelope {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	_, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read message: %v", err)
	}
	var env wsEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatalf("decode envelope %q: %v", data, err)
	}
	return env
}

// expectNoMessage asserts the connection stays silent for the given window
// (read deadline expires with a timeout error).
func expectNoMessage(t *testing.T, conn *websocket.Conn, window time.Duration) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(window))
	_, _, err := conn.ReadMessage()
	if err == nil {
		t.Fatalf("expected no message within %v, but received one", window)
	}
	nerr, ok := err.(net.Error)
	if !ok || !nerr.Timeout() {
		t.Fatalf("expected read timeout after %v, got: %v", window, err)
	}
}

// TestBroadcastOnlyReachesMatchingGameClients: two clients connected to
// DIFFERENT game names — a broadcast for game A must not reach client B.
func TestBroadcastOnlyReachesMatchingGameClients(t *testing.T) {
	hub, dial := startHub(t)

	connA := dial("Alpha")
	connB := dial("Beta")

	// One snapshot for game Alpha only.
	hub.BroadcastState("Alpha", game.NewState("Alpha", "1846"))

	// Client A (game Alpha) receives the broadcast state.
	envA := readEnvelope(t, connA, 2*time.Second)
	if envA.Type != "state" {
		t.Fatalf("client A: expected type %q, got %q", "state", envA.Type)
	}
	var payloadA wsStatePayload
	if err := json.Unmarshal(envA.Payload, &payloadA); err != nil {
		t.Fatalf("client A: decode payload: %v", err)
	}
	if payloadA.GameName != "Alpha" {
		t.Fatalf("client A: expected game %q, got %q", "Alpha", payloadA.GameName)
	}

	// Client B (game Beta) must NOT receive Alpha's broadcast.
	expectNoMessage(t, connB, 300*time.Millisecond)
}

// TestLateClientReceivesLatestSnapshot: a client connecting AFTER a
// broadcast receives the latest stored snapshot for its own game.
func TestLateClientReceivesLatestSnapshot(t *testing.T) {
	hub, dial := startHub(t)

	// Broadcast with zero clients connected.
	hub.BroadcastState("Gamma", game.NewState("Gamma", "1846"))

	// Now connect — the register path must serve the stored snapshot.
	connG := dial("Gamma")

	env := readEnvelope(t, connG, 2*time.Second)
	if env.Type != "state" {
		t.Fatalf("late client: expected type %q, got %q", "state", env.Type)
	}
	var payload wsStatePayload
	if err := json.Unmarshal(env.Payload, &payload); err != nil {
		t.Fatalf("late client: decode payload: %v", err)
	}
	if payload.GameName != "Gamma" {
		t.Fatalf("late client: expected game %q, got %q", "Gamma", payload.GameName)
	}
}
