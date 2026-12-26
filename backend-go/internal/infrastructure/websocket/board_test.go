package websocket

import (
	"encoding/json"
	"testing"
	"time"

	"18sh-backend/internal/domain/board"
	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"

	"github.com/gorilla/websocket"
)

type mapMessage struct {
	Def   *board.Def   `json:"def"`
	Board *board.Board `json:"board"`
}

// readMap skips state messages and returns the next map.
func readMap(t *testing.T, conn *websocket.Conn) mapMessage {
	t.Helper()
	for {
		env := readEnvelope(t, conn, 2*time.Second)
		switch env.Type {
		case "state":
		case "map":
			var m mapMessage
			if err := json.Unmarshal(env.Payload, &m); err != nil {
				t.Fatal(err)
			}
			return m
		default:
			t.Fatalf("got %s: %s", env.Type, env.Payload)
		}
	}
}

func send(t *testing.T, conn *websocket.Conn, raw string) {
	t.Helper()
	if err := conn.WriteMessage(websocket.TextMessage, []byte(raw)); err != nil {
		t.Fatal(err)
	}
}

func TestMapIsSharedAndSaved(t *testing.T) {
	hub, dial := startHub(t)
	state := game.NewState("g", "1889 Shikkoku")
	state.Round, state.RoundNumber, state.ORNumber = game.RoundOR, 1, 1
	state.ORQueue = []string{"IR"}
	if err := hub.repo.Save(state); err != nil {
		t.Fatal(err)
	}

	a, b := dial("g"), dial("g")
	send(t, a, `{"type":"map_open"}`)
	if m := readMap(t, a); m.Def == nil || len(m.Board.Turns) != 1 {
		t.Fatalf("opening must send the definition and the turn, got %+v", m)
	}
	send(t, a, `{"type":"map_edit","payload":{"op":"tile","hex":"D3","tile":"9","rot":1,"turn":{"round":1,"or":1,"company":"IR","entered":true}}}`)
	for _, conn := range []*websocket.Conn{a, b} {
		m := readMap(t, conn)
		if m.Def != nil || m.Board.Tiles["D3"] != (board.Placed{Tile: "9", Rot: 1}) || !m.Board.Turns[0].Entered {
			t.Fatalf("got %+v", m)
		}
	}

	state.ORNumber = 2
	hub.BroadcastState("g", state)
	if m := readMap(t, b); len(m.Board.Turns) != 2 {
		t.Fatalf("a new round must list its turns, got %+v", m.Board.Turns)
	}

	send(t, a, `{"type":"map_edit","payload":{"op":"tile","hex":"Z1","tile":"9"}}`)
	for {
		env := readEnvelope(t, a, 2*time.Second)
		if env.Type == "map_error" {
			break
		}
	}

	if games, _ := hub.repo.ListGames(); len(games) != 1 {
		t.Errorf("the map must not be listed as a game: %v", games)
	}
	if err := hub.repo.Delete("g"); err != nil {
		t.Fatal(err)
	}
	if saved, err := hub.repo.LoadBoard("g"); saved != nil || err != nil {
		t.Errorf("deleting the game must delete its map (%v, %v)", saved, err)
	}
}

func TestVariantWithoutMap(t *testing.T) {
	hub, dial := startHub(t)
	if err := hub.repo.Save(game.NewState("g", "18Mex")); err != nil {
		t.Fatal(err)
	}
	conn := dial("g")
	send(t, conn, `{"type":"map_open"}`)
	if m := readMap(t, conn); m.Def != nil || m.Board != nil {
		t.Errorf("got %+v, want an empty map", m)
	}
	if b, _ := hub.repo.LoadBoard("g"); b != nil {
		t.Error("no map file expected")
	}
}

func TestRoutesAreSentToThePageThatAsked(t *testing.T) {
	hub, dial := startHub(t)
	state := game.NewState("g", "1889 Shikkoku")
	ir := entity.NewCompany("IR", 0, 10)
	ir.Floated = true
	state.Companies["IR"] = ir
	if err := hub.repo.Save(state); err != nil {
		t.Fatal(err)
	}
	conn := dial("g")
	for _, edit := range []string{
		`{"op":"tile","hex":"E2","tile":"5","rot":4}`,
		`{"op":"train","company":"IR","train":"5","on":true}`,
	} {
		send(t, conn, `{"type":"map_edit","payload":`+edit+`}`)
		readMap(t, conn)
	}
	send(t, conn, `{"type":"routes","payload":{"company":"IR"}}`)
	for {
		env := readEnvelope(t, conn, 2*time.Second)
		if env.Type != "routes" {
			continue
		}
		var got board.Routes
		if err := json.Unmarshal(env.Payload, &got); err != nil {
			t.Fatal(err)
		}
		if got.Company != "IR" || got.Total != 80 || !got.Proven { // Imabari 60 + Matsuyama 20
			t.Errorf("got %+v", got)
		}
		return
	}
}
