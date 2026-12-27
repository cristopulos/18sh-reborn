package websocket

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"18sh-backend/internal/domain/board"
	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"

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

// A company that floats or goes bankrupt changes the route search: the map
// must report a change so an open Best-routes panel asks again.
func TestSyncBoardFollowsFloatedCompanies(t *testing.T) {
	def := board.For("1860")
	state := game.NewState("g", "1860")
	cn := entity.NewCompany("C&N", 0, 10)
	state.Companies["C&N"] = cn
	b := board.New()
	if syncBoard(def, b, state) {
		t.Fatal("a board with the same floated set must not change")
	}
	cn.Floated = true
	if !syncBoard(def, b, state) || !slices.Equal(b.Floated, []string{"C&N"}) {
		t.Fatalf("floating a company must change the map: %v", b.Floated)
	}
	if syncBoard(def, b, state) {
		t.Fatal("the second sync with the same set must not change")
	}
	cn.Floated = false // bankrupt
	if !syncBoard(def, b, state) || len(b.Floated) != 0 {
		t.Fatalf("a bankruptcy must change the map: %v", b.Floated)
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

// readMapError skips state and map messages.
func readMapError(t *testing.T, conn *websocket.Conn) string {
	t.Helper()
	for {
		if env := readEnvelope(t, conn, 2*time.Second); env.Type == "map_error" {
			return string(env.Payload)
		}
	}
}

func TestDamagedMapIsSetAsideAndRestarted(t *testing.T) {
	hub, dial := startHub(t)
	dir := t.TempDir()
	hub.repo = persistence.NewRepository(dir)
	if err := hub.repo.Save(game.NewState("g", "1889 Shikkoku")); err != nil {
		t.Fatal(err)
	}
	// Two damaged files in a row must both survive.
	for n := 1; n <= 2; n++ {
		if err := hub.repo.SaveBoard("g", board.New()); err != nil {
			t.Fatal(err)
		}
		files, _ := filepath.Glob(filepath.Join(dir, "*.map.json"))
		if len(files) != 1 {
			t.Fatalf("map files: %v", files)
		}
		if err := os.WriteFile(files[0], []byte("{broken"), 0o644); err != nil {
			t.Fatal(err)
		}
		conn := dial("g")
		send(t, conn, `{"type":"map_open"}`)
		m := readMap(t, conn)
		if m.Def == nil {
			m = readMap(t, conn) // the broadcast to everyone comes first
		}
		if m.Def == nil || m.Board == nil {
			t.Fatalf("a new map must be sent, got %+v", m)
		}
		if msg := readMapError(t, conn); !strings.Contains(msg, "kept as") {
			t.Fatalf("the page must be told, got %s", msg)
		}
		if b, err := hub.repo.LoadBoard("g"); b == nil || err != nil {
			t.Fatalf("the new map must be readable, got %v, %v", b, err)
		}
		kept, err := os.ReadFile(fmt.Sprintf("%s.damaged-%d", files[0], n))
		if err != nil || string(kept) != "{broken" {
			t.Fatalf("the damaged file must be kept, got %q, %v", kept, err)
		}
	}
}

func TestMapRefusesCompaniesNotInTheGame(t *testing.T) {
	hub, dial := startHub(t)
	state := game.NewState("g", "18USA")
	state.Companies["PRR"] = entity.NewCompany("PRR", 100, 10)
	if err := hub.repo.Save(state); err != nil {
		t.Fatal(err)
	}
	conn := dial("g")
	send(t, conn, `{"type":"map_open"}`)
	def := readMap(t, conn).Def
	add := func(company string) {
		send(t, conn, fmt.Sprintf(`{"type":"map_edit","payload":{"op":"bonus","hex":%q,"value":%q,"company":%q,"on":true}}`,
			def.Hexes[0].Coord, def.BonusValues[0], company))
	}
	add("NOPE")
	if msg := readMapError(t, conn); !strings.Contains(msg, "NOPE") {
		t.Fatalf("got %s", msg)
	}
	add("PRR")
	if m := readMap(t, conn); len(m.Board.Bonuses[def.Hexes[0].Coord]) != 1 {
		t.Fatalf("a company in the game must be accepted, got %+v", m.Board.Bonuses)
	}
	add("")
	if m := readMap(t, conn); len(m.Board.Bonuses[def.Hexes[0].Coord]) != 2 {
		t.Fatalf("a bonus for everyone must be accepted, got %+v", m.Board.Bonuses)
	}
}

// Test1846HomesFollowTheGame: the map knows which 1846 home cities hold an
// Independent's station, which are blocked and which are open.
func Test1846HomesFollowTheGame(t *testing.T) {
	hub, dial := startHub(t)
	state := game.NewState("g", "1846")
	gt := entity.NewCompany("GT", 0, 10)
	gt.Floated = true
	state.Companies["GT"] = gt
	state.RemovedCorps = []string{"PRR"}
	state.Takeovers = []game.Takeover{{Company: "C&O"}}
	state.Privates = []*game.PrivateCompany{{Name: "MS", Owner: "AMY"}, {Name: "BIG4", Owner: "AMY"}}
	if err := hub.repo.Save(state); err != nil {
		t.Fatal(err)
	}
	conn := dial("g")
	send(t, conn, `{"type":"map_edit","payload":{"op":"train","company":"MS","train":"2","on":true}}`)
	got := readMap(t, conn).Board
	want := map[string]string{"MS": "station", "BIG4": "station", "PRR": "removed", "C&O": "free"}
	if !maps.Equal(got.Homes, want) {
		t.Errorf("homes: got %v, want %v", got.Homes, want)
	}

	// GT buys the Michigan Southern: its station and train move over.
	state.Privates[0].Owner = "GT"
	state.Takeovers = append(state.Takeovers, game.Takeover{Company: "MS", By: "GT"})
	if err := hub.repo.Save(state); err != nil {
		t.Fatal(err)
	}
	hub.refreshBoard("g", state)
	got = readMap(t, conn).Board
	if got.Homes["MS"] != "free" || !slices.Equal(got.Tokens["C15"], []string{"GT"}) || !slices.Equal(got.Trains["GT"], []string{"2"}) {
		t.Errorf("after the purchase: homes %v, Detroit %v, GT trains %v", got.Homes, got.Tokens["C15"], got.Trains["GT"])
	}
}

// A game saved before the map knew about purchases: GT already owns the
// Michigan Southern when its map is opened, so the station is GT's (6.92).
func Test1846IndependentBoughtInOldSave(t *testing.T) {
	hub, dial := startHub(t)
	state := game.NewState("g", "1846")
	gt := entity.NewCompany("GT", 0, 10)
	gt.Floated = true
	state.Companies["GT"] = gt
	state.Privates = []*game.PrivateCompany{{Name: "MS", Owner: "GT", Treasury: 60}, {Name: "BIG4", Owner: "AMY", Treasury: 40}}
	if err := hub.repo.Save(state); err != nil {
		t.Fatal(err)
	}
	// The table noted the train of the Michigan Southern on the old map.
	old := board.New()
	old.Trains["MS"] = []string{"2"}
	if err := hub.repo.SaveBoard("g", old); err != nil {
		t.Fatal(err)
	}
	conn := dial("g")
	send(t, conn, `{"type":"map_open"}`)
	got := readMap(t, conn).Board
	if got.Homes["MS"] != "free" || got.Homes["BIG4"] != "station" || !slices.Equal(got.Tokens["C15"], []string{"GT"}) || !slices.Equal(got.Trains["GT"], []string{"2"}) {
		t.Errorf("homes %v, Detroit %v, GT trains %v", got.Homes, got.Tokens["C15"], got.Trains["GT"])
	}
}
