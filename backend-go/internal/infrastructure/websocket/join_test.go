package websocket

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"18sh-backend/internal/domain/game"
)

func TestJoinLink(t *testing.T) {
	hub, dial := startHub(t)
	hub.Port = 8080
	state := game.NewState("my game", "1889 Shikkoku")
	if err := hub.repo.Save(state); err != nil {
		t.Fatal(err)
	}

	// The dashboard asks who you are, also while the game is open in the TUI.
	link := func() {
		t.Helper()
		info, err := hub.Join("my game")
		if err != nil || !strings.HasSuffix(info.URL, ":8080/?game=my+game") || len(info.QR) < 21 {
			t.Errorf("got %+v, %v; want a link to the dashboard", info, err)
		}
	}
	link()
	hub.BroadcastState("my game", state)
	link()

	conn := dial("my+game")
	send(t, conn, `{"type":"join"}`)
	for {
		env := readEnvelope(t, conn, 2*time.Second)
		if env.Type == "state" {
			continue
		}
		var info JoinInfo
		if err := json.Unmarshal(env.Payload, &info); env.Type != "join" || err != nil || info.URL == "" {
			t.Fatalf("got %s %s", env.Type, env.Payload)
		}
		return
	}
}

func TestPlainLinkFollowsOpenGame(t *testing.T) {
	hub, dial := startHub(t)
	first, second := game.NewState("a", "1889 Shikkoku"), game.NewState("b", "1889 Shikkoku")
	gameOf := func(env wsEnvelope) string {
		var state wsStatePayload
		_ = json.Unmarshal(env.Payload, &state)
		return state.GameName
	}

	hub.BroadcastState("a", first)
	pinned, following := dial("a"), dial("")
	if got := gameOf(readEnvelope(t, following, 2*time.Second)); got != "a" {
		t.Fatalf("following shows %q, want a", got)
	}
	readEnvelope(t, pinned, 2*time.Second)

	hub.BroadcastState("b", second)
	_ = following.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		if _, _, err := following.ReadMessage(); err != nil {
			if strings.Contains(err.Error(), "timeout") {
				t.Fatal("a following page must be disconnected when the game changes")
			}
			break
		}
	}
	if got := gameOf(readEnvelope(t, dial(""), 2*time.Second)); got != "b" {
		t.Errorf("reconnected to %q, want b", got)
	}
	expectNoMessage(t, pinned, 200*time.Millisecond)
}
