package websocket

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/board"
	"18sh-backend/internal/domain/game"

	"github.com/gorilla/websocket"
)

// isle is a game of 1860 with its map: commands go to the rules as from the
// terminal, edits and route questions to the map as from a phone.
type isle struct {
	t    *testing.T
	hub  *Hub
	dial func(string) *websocket.Conn
	svc  *application.GameService
}

func newIsle(t *testing.T) *isle {
	hub, dial := startHub(t)
	g := &isle{t, hub, dial, application.NewGameService("g", "1860", hub.repo)}
	g.do("option notrainlimit on", "player ALICE 9000", "player BOB 9000", "player CAROL 9000", "banksize 900000",
		"buy RYDE CAROL", "buy COWES CAROL", "buy YARMOUTH CAROL", "buy BRADING CAROL", "C&N par 100 ALICE", "IOW par 90 BOB",
		"ALICE buys 1 C&N", "ALICE buys 1 C&N", "ALICE buys 1 C&N", "BOB buys 1 IOW", "BOB buys 1 IOW", "BOB buys 1 IOW", "next OR")
	return g
}

func (g *isle) try(line string) *game.Result {
	g.t.Helper()
	cmd, err := game.ParseCommand(line)
	if err != nil || cmd == nil {
		g.t.Fatalf("%q does not parse", line)
	}
	res := g.svc.Execute(cmd)
	if res.Success {
		if err := g.svc.Save(); err != nil {
			g.t.Fatal(err)
		}
		g.hub.BroadcastState("g", g.svc.GetState())
	}
	return res
}

func (g *isle) do(lines ...string) {
	g.t.Helper()
	for _, line := range lines {
		if res := g.try(line); !res.Success {
			g.t.Fatalf("%q refused: %s", line, res.Message)
		}
	}
}

func (g *isle) no(line, why string) {
	g.t.Helper()
	if res := g.try(line); res.Success || !strings.Contains(res.Message, why) {
		g.t.Errorf("%q: %v %q, want a refusal with %q", line, res.Success, res.Message, why)
	}
}

// ask sends one message from a page of its own and returns the answer of a kind.
func (g *isle) ask(kind, payload, answer string, into any) {
	g.t.Helper()
	conn := g.dial("g")
	defer conn.Close()
	send(g.t, conn, fmt.Sprintf(`{"type":%q,"payload":%s}`, kind, payload))
	for {
		env := readEnvelope(g.t, conn, 8*time.Second)
		if env.Type == answer {
			if err := json.Unmarshal(env.Payload, into); err != nil {
				g.t.Fatal(err)
			}
			return
		}
		if env.Type == "map_error" {
			g.t.Fatalf("%s %s: %s", kind, payload, env.Payload)
		}
	}
}

func (g *isle) board() *board.Board {
	g.t.Helper()
	var m mapMessage
	g.ask("map_open", "null", "map", &m)
	return m.Board
}

func (g *isle) edit(payload string) {
	g.t.Helper()
	g.ask("map_edit", payload, "map", new(mapMessage))
}

func (g *isle) lay(hex, tile string, rot int) {
	g.t.Helper()
	g.edit(fmt.Sprintf(`{"op":"tile","hex":%q,"tile":%q,"rot":%d}`, hex, tile, rot))
}

// runs asks the map for a company's best routes and checks revenue and subsidy.
func (g *isle) runs(company string, revenue, subsidy int, leased bool) {
	g.t.Helper()
	var got board.Routes
	g.ask("routes", fmt.Sprintf(`{"company":%q}`, company), "routes", &got)
	if got.Company != company || got.Revenue != revenue || got.Subsidy != subsidy || got.Leased != leased || !got.Proven {
		g.t.Errorf("%s runs for %d and %d (leased %v, proven %v), want %d and %d (%v): %+v",
			company, got.Revenue, got.Subsidy, got.Leased, got.Proven, revenue, subsidy, leased, got.Routes)
	}
}

// table checks what the map took from the rules.
func (g *isle) table(what string, want board.Table) {
	g.t.Helper()
	b := g.board()
	got := board.Table{Trains: b.Trains, Newest: b.Newest, Leases: b.Leases, Era: b.Era, TracksClosed: b.TracksClosed}
	if len(got.Leases) == 0 {
		got.Leases = nil
	}
	if !reflect.DeepEqual(got, want) {
		g.t.Errorf("%s: the map has %+v, want %+v", what, got, want)
	}
}

func (g *isle) cash(name string, want int) {
	g.t.Helper()
	if got := g.svc.GetState().Companies[name].Cash; got != want {
		g.t.Errorf("%s has %d, want %d", name, got, want)
	}
}

// The game and its map together, from the first trains to British Rail: trains
// and leases are entered once, and what the map finds is what the rules accept.
func Test1860GameWithItsMap(t *testing.T) {
	g := newIsle(t)
	if c := g.svc.GetState().Currency; c != "£" {
		t.Errorf("the map writes money in %q, want £", c)
	}
	// Cowes 20 with a small station of 10 and a halt, a halt at Cement Mills,
	// Newport 30. Ryde Esplanade 30 and Ryde 20.
	g.lay("F2", "787", 0)
	g.lay("F4", "742", 3)
	g.lay("J4", "5", 1)
	g.edit(`{"op":"token","hex":"J8","company":"IOW","on":true}`)

	g.do("C&N train 2+1", "IOW cash -860", "IOW done")
	first := board.Table{Trains: map[string][]string{"C&N": {"2+1"}}, Newest: "2+1", Leases: map[string]string{"IOW": "2+1"}}
	g.table("a train and an insolvent company", first)
	g.runs("C&N", 60, 0, false)
	g.runs("IOW", 80, 0, true) // 40 and 2 x 20

	// The first 3+2: the bank has no 2+1 left, so the lease changes too.
	g.do("C&N cash +9000", "C&N train 2+1", "C&N train 2+1", "C&N train 2+1", "C&N train 2+1")
	fives := []string{"2+1", "2+1", "2+1", "2+1", "2+1"}
	g.table("2+1 sold out", board.Table{Trains: map[string][]string{"C&N": fives}, Newest: "2+1", Leases: map[string]string{"IOW": "3+2"}})
	g.do("C&N train 3+2")
	g.table("the first 3+2", board.Table{Trains: map[string][]string{"C&N": append(slices.Clone(fives), "3+2")}, Newest: "3+2", Leases: map[string]string{"IOW": "3+2"}})
	g.do("undo")
	g.table("after undo", board.Table{Trains: map[string][]string{"C&N": fives}, Newest: "2+1", Leases: map[string]string{"IOW": "3+2"}})
	g.do("C&N train 3+2", "C&N done", "next SR", "next OR")

	// Trains and leases are not edited on the map.
	conn := g.dial("g")
	for _, edit := range []string{
		`{"op":"train","company":"IOW","train":"3+2","on":true}`, `{"op":"newest","train":"9+5"}`,
		`{"op":"lease","company":"C&N","train":"9+5","on":true}`, `{"op":"era","value":"british"}`,
	} {
		send(t, conn, `{"type":"map_edit","payload":`+edit+`}`)
		readMapError(t, conn)
	}

	// Operating round 2: green Esplanade 50 and the pier 20.
	g.lay("I3", "758", 0)
	g.runs("C&N", 60, 20, false) // two halts
	g.runs("IOW", 100, 0, true)  // three stations
	g.cash("C&N", 8450)          // 10000 - 5 x 250 - 300
	g.do("C&N revenue 60 dividend subsidy 20")
	g.cash("C&N", 8470)
	g.no("IOW revenue 120 keep", "£80 to £100")
	g.do("IOW revenue 100 keep", "IOW done")
	g.cash("IOW", 140)

	// The rest of the trains. The Southern Railway forms, but until the next
	// stock round track is laid and halts count.
	g.do("C&N train 3+2", "C&N train 3+2", "C&N train 3+2", "C&N train 4+2", "C&N train 4+2", "C&N train 4+2",
		"C&N train 5+3", "C&N train 5+3", "C&N train 6+3", "C&N train 6+3", "C&N train 7+4", "C&N train 8+4", "C&N cash +2000", "C&N train 9+5")
	late := []string{"6+3", "6+3", "7+4", "8+4", "9+5"}
	formed := board.Table{Trains: map[string][]string{"C&N": late}, Newest: "9+5", Leases: map[string]string{"IOW": "9+5"}}
	g.table("the first 9+5", formed)
	g.runs("C&N", 60, 20, false)
	g.do("C&N done", "next SR")
	closed := formed
	closed.Era, closed.TracksClosed = board.EraSouthern, true
	g.table("Southern Railway", closed)
	g.do("undo")
	g.table("undo before the stock round", formed)
	g.do("next SR", "next OR")
	if turns := g.board().Turns; slices.ContainsFunc(turns, func(turn board.Turn) bool { return turn.Round == 3 }) {
		t.Errorf("no company lays track any more, turns %+v", turns)
	}
	g.runs("C&N", 60, 0, false)
	g.no("C&N revenue 60 dividend subsidy 20", "Halts no longer count")
	g.do("C&N revenue 60 dividend", "C&N done")

	// The IOW buys a train: every company has one, British Rail forms.
	g.do("IOW cash +700", "IOW train 9+5", "IOW done")
	trains := map[string][]string{"C&N": late, "IOW": {"9+5"}}
	g.table("the lease ends", board.Table{Trains: trains, Newest: "9+5", Era: board.EraSouthern, TracksClosed: true})
	g.do("next OR")
	british := board.Table{Trains: trains, Newest: "9+5", Era: board.EraBritish, TracksClosed: true}
	g.table("British Rail", british)
	g.do("undo")
	g.table("undo of British Rail", board.Table{Trains: trains, Newest: "9+5", Era: board.EraSouthern, TracksClosed: true})
	g.do("next OR")
	g.runs("IOW", 110, 0, false) // pier 40, 50, 20

	// Saved and loaded, the game goes on with the same map.
	saved := g.board()
	svc, err := application.LoadGame("g", g.hub.repo)
	if err != nil {
		t.Fatal(err)
	}
	g.svc = svc
	g.hub.BroadcastState("g", svc.GetState())
	if got := g.board(); !reflect.DeepEqual(got, saved) {
		t.Errorf("after loading the map is\n%+v, want\n%+v", got, saved)
	}
	g.do("IOW revenue 110 dividend", "C&N revenue 60 dividend", "next OR")
	if !g.svc.GetState().GameOver {
		t.Error("two companies have run for the last time")
	}
}

// What lays no track gets no turn on the map, and a bankrupt company keeps its
// trains but neither runs nor leases.
func Test1860MapFollowsTheCompanies(t *testing.T) {
	def := board.For("1860")
	turns := func(b *board.Board) (names []string) {
		for _, turn := range b.Turns {
			names = append(names, turn.Company)
		}
		return names
	}
	g := newIsle(t)
	st := g.svc.GetState()
	st.Companies["IOW"].Receivership = true
	b := board.New()
	syncBoard(def, b, st)
	if got := turns(b); !slices.Equal(got, []string{"C&N"}) {
		t.Errorf("a company in receivership lays no track, turns %v", got)
	}
	if b.Leases["IOW"] != "" {
		t.Errorf("the IOW can pay for a train and leases none: %v", b.Leases)
	}
	st.Companies["IOW"].Cash = 240
	syncBoard(def, b, st)
	if b.Leases["IOW"] != "2+1" || b.Leases["C&N"] != "" {
		t.Errorf("only the company in receivership leases at once: %v", b.Leases)
	}
	st.Options["simplelease"] = true
	if syncBoard(def, b, st); len(b.Leases) != 0 {
		t.Errorf("a simple lease does not depend on the map: %v", b.Leases)
	}

	// "it is quite possible for Nationalisation to occur before the next stock
	// round arrives. If this happens then the above restrictions on track laying
	// and company base placement do not apply."
	st.SouthernRound, st.Nationalised = st.RoundNumber, true
	syncBoard(def, b, st)
	if b.Era != board.EraBritish || b.TracksClosed || !slices.Equal(turns(b), []string{"C&N"}) {
		t.Errorf("early British Rail: era %q, closed %v, turns %v", b.Era, b.TracksClosed, turns(b))
	}

	g = newIsle(t)
	g.do("C&N train 2+1", "next SR", "C&N value 14", "next OR", "C&N revenue 0 keep")
	if comp := g.svc.GetState().Companies["C&N"]; comp.Status != game.CompanyStatusBankrupt || comp.Floated {
		t.Fatalf("the C&N should be bankrupt: %+v", comp)
	}
	g.table("a bankrupt company", board.Table{Trains: map[string][]string{"C&N": {"2+1"}}, Newest: "2+1"})
}
