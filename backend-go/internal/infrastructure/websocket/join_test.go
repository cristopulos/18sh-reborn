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

	link := func(name, variant, suffix string) {
		t.Helper()
		info, err := hub.Join(name, variant)
		if err != nil || !strings.HasSuffix(info.URL, suffix) || len(info.QR) < 21 {
			t.Errorf("got %+v, %v; want a link ending in %s", info, err, suffix)
		}
	}
	link("my game", "1889 Shikkoku", ":8080/map?game=my+game")
	link("my game", "1846", ":8080/map?game=my+game")
	link("my game", "18Mex", ":8080/?game=my+game")
	hub.BroadcastState("my game", state)
	link("my game", "1889 Shikkoku", ":8080/map")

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
