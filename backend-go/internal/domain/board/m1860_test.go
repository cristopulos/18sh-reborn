package board

import (
	"context"
	"fmt"
	"math/rand"
	"slices"
	"strconv"
	"testing"
	"time"
)

// ---- hand-made boards ----------------------------------------------------

func lease1860(company, name string) Edit {
	return Edit{Op: "lease", Company: company, Train: name, On: true}
}

func run1860(t *testing.T, b *Board, company string) Routes {
	t.Helper()
	def := For("1860")
	got := b.BestRoutes(context.Background(), def, company, allFloated(def))
	if !got.Proven {
		t.Fatalf("%s: not proven: %+v", company, got)
	}
	check1860Routes(t, b, def, company, allFloated(def), got)
	return got
}

func want1860(t *testing.T, what string, got Routes, revenue, subsidy int) {
	t.Helper()
	if got.Revenue != revenue || got.Subsidy != subsidy || got.Total != revenue+subsidy {
		t.Errorf("%s: got revenue %d, subsidy %d, total %d, want %d and %d: %+v",
			what, got.Revenue, got.Subsidy, got.Total, revenue, subsidy, got.Routes)
	}
}

// line1860 is a small map with one row of stations, F1 at the top, each joined
// to the next. The first station is the home of X.
func line1860(stops ...TileStop) *Def {
	def := &Def{
		Homes: map[string]string{"X": "F1"}, HaltRoutes: true, UpgradeMode: "1860",
		Eras: For("1860").Eras, Trains: For("1860").Trains,
	}
	for i, st := range stops {
		var edges []int
		if i > 0 {
			edges = append(edges, 3)
		}
		if i < len(stops)-1 {
			edges = append(edges, 0)
		}
		def.Hexes = append(def.Hexes, Hex{Coord: "F" + strconv.Itoa(1+2*i),
			Tile: Tile{Color: "yellow", Kind: st.Kind, Revenue: st.Revenue, Slots: st.Slots, Edges: edges}})
	}
	return def
}

func large(value string) TileStop { return TileStop{Kind: "city", Revenue: value, Slots: 1} }
func small(value string) TileStop { return TileStop{Kind: "town", Revenue: value} }

var halt = TileStop{Kind: "halt"}

func runLine(t *testing.T, def *Def, era string, trains ...string) Routes {
	t.Helper()
	b := New()
	b.Trains["X"], b.Newest, b.Era = trains, "3+2", era
	got := b.BestRoutes(context.Background(), def, "X", only("X"))
	if !got.Proven {
		t.Fatalf("not proven: %+v", got)
	}
	return got
}

// Test1860RulebookRoutes holds the worked examples of the rulebook.
func Test1860RulebookRoutes(t *testing.T) {
	// "if a company runs a 3+2 train from a 20-station to a 30-station via a
	// 20-station, a small 10-station and a halt, the revenue is £80 plus 10
	// company credits subsidy."
	def := line1860(large("20"), large("20"), small("10"), halt, large("30"))
	want1860(t, "3+2 of the rulebook", runLine(t, def, "", "3+2"), 80, 10)

	// "A 2+1 train may call at 2 large stations and a small station, or 2 large
	// stations and a halt, or 1 large station and two small stations, or 1 large
	// station, one small station, and a halt. Note the train can't run to 1 large
	// station & 2 halts as it can't terminate in a halt."
	for _, test := range []struct {
		name             string
		stops            []TileStop
		revenue, subsidy int
	}{
		{"2 large and a small", []TileStop{large("20"), small("10"), large("30")}, 60, 0},
		{"2 large and a halt", []TileStop{large("20"), halt, large("30")}, 50, 10},
		{"1 large and 2 small", []TileStop{large("20"), small("10"), small("10")}, 40, 0},
		{"1 large, 1 small and a halt", []TileStop{large("20"), halt, small("10")}, 30, 10},
		{"1 large and 2 halts", []TileStop{large("20"), halt, halt}, 0, 0},
		{"no third large station", []TileStop{large("20"), large("30"), large("60")}, 50, 0},
	} {
		want1860(t, test.name, runLine(t, line1860(test.stops...), "", "2+1"), test.revenue, test.subsidy)
	}

	// "the maximum leasing revenue for a 5+3 train is 40 + (5 x 20) = 140, and
	// for a 9+5 train it is 40 + (9 x 20) = 220."
	var ten []TileStop
	for range 10 {
		ten = append(ten, large("20"))
	}
	for name, want := range map[string]int{"5+3": 140, "9+5": 220} {
		b := New()
		b.Leases = map[string]string{"X": name}
		got := b.BestRoutes(context.Background(), line1860(ten...), "X", only("X"))
		want1860(t, "leased "+name, got, want, 0)
		if !got.Leased {
			t.Errorf("leased %s: not marked as leased", name)
		}
	}

	// "the IOW ... will be unable to upgrade Brading station unless it has a 3+2
	// train or better, as a 2+1 train will not reach Brading from Ryde Esplanade."
	b := New()
	mustApply(t, b, For("1860"), lay("J4", "6", 0), lay("J6", "746", 0), train("IOW", "2+1"))
	want1860(t, "a 2+1 does not reach Brading", run1860(t, b, "IOW"), 50, 0) // 30 + 20
	b.Trains["IOW"] = []string{"3+2"}
	want1860(t, "a 3+2 does", run1860(t, b, "IOW"), 60, 0) // 30 + 20 + 10
}

func Test1860TrainsCountStops(t *testing.T) {
	// What a train passes: small stations and halts beyond its numbers.
	def := line1860(large("20"), small("10"), halt, small("20"), halt, large("30"))
	// 2+1: both cities use the first number, one place is left for the 20.
	got := runLine(t, def, "", "2+1")
	want1860(t, "2+1 calls at the best small station", got, 70, 0)
	if r := got.Routes[0]; !slices.Equal(r.Stops, []string{"F1", "F7", "F11"}) || !slices.Equal(r.Passed, []string{"F3", "F5", "F9"}) {
		if r := got.Routes[0]; !slices.Equal(r.Stops, []string{"F11", "F7", "F1"}) {
			t.Errorf("2+1: stops %v, passed %v", r.Stops, r.Passed)
		}
	}
	// 3+2: one unused large place and two small ones.
	want1860(t, "3+2 calls at both and one halt", runLine(t, def, "", "3+2"), 80, 10)
	want1860(t, "4+2 calls everywhere", runLine(t, def, "", "4+2"), 80, 20)

	// Halts stop counting with the Southern Railway; the places stay for small
	// stations. British Rail counts only the first number.
	want1860(t, "3+2 under the Southern", runLine(t, def, EraSouthern, "3+2"), 80, 0)
	want1860(t, "3+2 under British Rail", runLine(t, def, EraBritish, "3+2"), 70, 0)
	want1860(t, "2+1 under British Rail", runLine(t, def, EraBritish, "2+1"), 50, 0)

	// A halt is worth as much in total as a small 10-station; revenue wins.
	want1860(t, "revenue before subsidy", runLine(t, line1860(large("20"), halt, small("10"), large("30")), "", "2+1"), 60, 0)

	// A lease pays 40 and 20 for each stop, halts included, whatever their value.
	lease := New()
	lease.Leases = map[string]string{"X": "3+2"}
	want1860(t, "leased 3+2", lease.BestRoutes(context.Background(), def, "X", only("X")), 100, 0)
	two := line1860(large("20"), halt, small("10"))
	want1860(t, "leased 3+2 over a halt", lease.BestRoutes(context.Background(), two, "X", only("X")), 100, 0)
	lease.Era = EraSouthern
	want1860(t, "leased 3+2 over a halt under the Southern", lease.BestRoutes(context.Background(), two, "X", only("X")), 80, 0)
}

// Test1860Cowes: the Cowes tile holds a halt, a small and a large station, and
// a train may call at several stations of one hex.
func Test1860Cowes(t *testing.T) {
	def := For("1860")
	b := New()
	mustApply(t, b, def, lay("F2", "787", 0), train("C&N", "2+1"))
	want1860(t, "inside Cowes", run1860(t, b, "C&N"), 30, 0) // 20 + 10

	// Cowes - town - halt - Cement Mills (halt) - Carisbrooke (10).
	b.Newest = "3+2"
	mustApply(t, b, def, lay("F4", "743", 0), lay("F6", "749", 0))
	got := run1860(t, b, "C&N")
	want1860(t, "2+1 down to Carisbrooke", got, 40, 0) // 20 + 10 + 10 is its three stops
	mustApply(t, b, def, train("C&N", "3+2"))
	b.Trains["C&N"] = []string{"3+2"}
	want1860(t, "3+2 down to Carisbrooke", run1860(t, b, "C&N"), 40, 20)
	// Two trains cannot share the track, not even inside a hex.
	b.Trains["C&N"] = []string{"3+2", "3+2"}
	want1860(t, "two 3+2 on one line", run1860(t, b, "C&N"), 40, 20)

	// Cowes to Newport over Cement Mills: 20 + 10 + 30, and two halts.
	b = New()
	mustApply(t, b, def, lay("F2", "787", 0), lay("F4", "742", 3), train("C&N", "2+1"))
	want1860(t, "2+1 to Newport", run1860(t, b, "C&N"), 60, 0)
	b.Trains["C&N"] = []string{"3+2"}
	want1860(t, "3+2 to Newport", run1860(t, b, "C&N"), 60, 20)
	b.Trains["C&N"], b.Newest, b.Era = []string{"9+5"}, "9+5", EraSouthern
	want1860(t, "halts no longer count", run1860(t, b, "C&N"), 60, 0)
}

func Test1860RydePier(t *testing.T) {
	def := For("1860")
	b := New()
	mustApply(t, b, def, lay("J4", "5", 2), train("IOW", "3+2"))
	want1860(t, "yellow Esplanade", run1860(t, b, "IOW"), 50, 0) // 30 + 20
	mustApply(t, b, def, lay("I3", "758", 0))
	want1860(t, "green Esplanade and the pier", run1860(t, b, "IOW"), 90, 0) // 20 + 50 + 20
	b.Newest = "5+3"
	want1860(t, "the pier is worth 40 once russet tiles are out", run1860(t, b, "IOW"), 110, 0)
	b.Trains["IOW"], b.Newest = []string{"2+1"}, "3+2"
	want1860(t, "the pier is a large station", run1860(t, b, "IOW"), 70, 0)
}

func Test1860FullCities(t *testing.T) {
	// Home - A - B - C, with A and B full of other companies' stations.
	def := line1860(large("20"), large("20"), large("30"), large("50"))
	def.Homes["Y"], def.Homes["Z"] = "Q1", "Q3"
	run := func(floated map[string]bool, trains ...string) Routes {
		b := New()
		b.Trains["X"], b.Newest = trains, "4+2"
		b.Tokens["F3"], b.Tokens["F5"] = []string{"Y"}, []string{"Z"}
		return b.BestRoutes(context.Background(), def, "X", floated)
	}
	all := map[string]bool{"X": true, "Y": true, "Z": true}
	want1860(t, "one full city passed, the next ends the run", run(all, "4+2"), 70, 0)
	// A bankrupt company's stations are turned over and do not stop trains.
	want1860(t, "past a bankrupt company's station", run(map[string]bool{"X": true, "Z": true}, "4+2"), 120, 0)

	// Only one of the company's trains may pass a full city: two arms, each
	// with a full city of 20 and an open one beyond it of 50.
	arms := &Def{Homes: map[string]string{"X": "F5", "Y": "Q1", "Z": "Q3"}, HaltRoutes: true, Trains: def.Trains,
		Hexes: []Hex{
			{Coord: "F1", Tile: Tile{Kind: "city", Revenue: "50", Slots: 1, Edges: []int{0}}},
			{Coord: "F3", Tile: Tile{Kind: "city", Revenue: "20", Slots: 1, Edges: []int{0, 3}}},
			{Coord: "F5", Tile: Tile{Kind: "city", Revenue: "30", Slots: 1, Edges: []int{0, 3}}},
			{Coord: "F7", Tile: Tile{Kind: "city", Revenue: "20", Slots: 1, Edges: []int{0, 3}}},
			{Coord: "F9", Tile: Tile{Kind: "city", Revenue: "50", Slots: 1, Edges: []int{3}}},
		}}
	b := New()
	b.Trains["X"], b.Newest = []string{"3+2", "3+2"}, "3+2"
	b.Tokens["F3"], b.Tokens["F7"] = []string{"Y"}, []string{"Z"}
	// 50+20+30 and 30+20: the home counts for both trains.
	want1860(t, "one train passes a full city", b.BestRoutes(context.Background(), arms, "X", all), 150, 0)
	b.Tokens = map[string][]string{}
	want1860(t, "without other stations", b.BestRoutes(context.Background(), arms, "X", all), 200, 0)
}

func Test1860RoutesHangTogether(t *testing.T) {
	def := For("1860")
	// IWNJ at Merstone with a second station in Sandown: the route from Sandown
	// has to meet the one through Merstone.
	b := New()
	mustApply(t, b, def, train("IWNJ", "3+2"), train("IWNJ", "3+2"),
		lay("J8", "6", 2), token("J8", "IWNJ", 0), lay("K7", "9", 1), lay("L6", "115", 1))
	if got := run1860(t, b, "IWNJ"); got.Total != 0 {
		t.Errorf("no route includes the home: got %+v", got)
	}
	// Horringford (#742) and Newchurch & Alverstone (#745) join them: one train
	// from Merstone over three halts to Sandown, 10 + 20 and 30 subsidy, the other
	// from Sandown to Bembridge, 20 + 20. They meet in Sandown.
	mustApply(t, b, def, lay("H8", "742", 2), lay("I7", "745", 5))
	want1860(t, "two trains meet in Sandown", run1860(t, b, "IWNJ"), 70, 30)
	b.Trains["IWNJ"] = []string{"3+2"}
	want1860(t, "one train through Sandown", run1860(t, b, "IWNJ"), 50, 20)

	// Routes also meet at a small station that neither train calls at: under
	// British Rail a 2-train calls at its two large stations only.
	cross := &Def{Homes: map[string]string{"X": "F3"}, HaltRoutes: true, Trains: def.Trains,
		Hexes: []Hex{
			{Coord: "F3", Tile: Tile{Kind: "city", Revenue: "20", Slots: 1, Edges: []int{0}}},
			{Coord: "F5", Tile: Tile{Kind: "town", Revenue: "10", Edges: []int{0, 1, 3, 4}}},
			{Coord: "F7", Tile: Tile{Kind: "city", Revenue: "20", Slots: 1, Edges: []int{3}}},
			{Coord: "E6", Tile: Tile{Kind: "city", Revenue: "30", Slots: 1, Edges: []int{4}}},
			{Coord: "G4", Tile: Tile{Kind: "city", Revenue: "30", Slots: 1, Edges: []int{1}}},
		}}
	b = New()
	b.Trains["X"], b.Era = []string{"2+1", "2+1"}, EraBritish
	b.Tokens["E6"] = []string{"X"}
	want1860(t, "routes meet at a station they pass", b.BestRoutes(context.Background(), cross, "X", only("X")), 100, 0)
}

func Test1860StationsAndTrains(t *testing.T) {
	def := For("1860")
	b := New()
	refused := func(e Edit) {
		t.Helper()
		if err := b.Apply(def, e); err == nil {
			t.Errorf("%+v must be refused", e)
		}
	}
	// Others may not take the only place in a home city (Yarmouth), nor have two
	// stations in one hex.
	refused(token("B4", "IOW", 0))
	mustApply(t, b, def, lay("I11", "760", 0), token("I11", "IOW", 0))
	mustApply(t, b, def, token("I11", "IOW", 1))
	if len(b.Tokens["I11/2"]) != 0 {
		t.Errorf("two stations of one company in Ventnor: %v", b.Tokens)
	}
	refused(token("J2", "IOW", 0)) // Ryde Pier has no station space

	// Four trains, three from the first 4+2 and two from the first 6+3; trains
	// above a new limit are handed in later, so they stay until removed.
	for range 4 {
		mustApply(t, b, def, train("IOW", "2+1"))
	}
	refused(train("IOW", "2+1"))
	mustApply(t, b, def, train("C&N", "3+2"), train("C&N", "3+2"), train("C&N", "3+2"), train("C&N", "4+2"))
	if got := b.Running(def, "IOW"); len(got) != 0 {
		t.Errorf("the 4+2 rusts the 2+1: %v", got)
	}
	if got := b.Running(def, "C&N"); len(got) != 4 {
		t.Errorf("the trains above the limit stay for now: %v", got)
	}
	refused(train("C&N", "4+2"))
	mustApply(t, b, def, train("IOW", "4+2"), train("IOW", "5+3"), train("IOW", "6+3"))
	refused(train("IOW", "6+3"))
	mustApply(t, b, def, train("FYN", "6+3"), train("FYN", "7+4"))
	refused(train("FYN", "8+4"))
	mustApply(t, b, def, train("NGSTL", "8+4"), train("NGSTL", "9+5"))
	for company, want := range map[string][]string{"IOW": {"6+3"}, "C&N": nil, "FYN": {"6+3", "7+4"}, "NGSTL": {"8+4", "9+5"}} {
		var names []string
		for _, tr := range b.Running(def, company) {
			names = append(names, tr.Name)
		}
		if !slices.Equal(names, want) {
			t.Errorf("%s runs %v, want %v", company, names, want)
		}
	}
}

func Test1860Leases(t *testing.T) {
	def := For("1860")
	b := New()
	mustApply(t, b, def, lay("J4", "5", 2), lease1860("IOW", "3+2"))
	if b.Newest != "" || len(b.Trains["IOW"]) != 0 {
		t.Errorf("a lease is no purchase: newest %q, trains %v", b.Newest, b.Trains)
	}
	want1860(t, "leased 3+2 to Ryde", run1860(t, b, "IOW"), 80, 0) // 40 + 2 x 20
	mustApply(t, b, def, train("IOW", "2+1"))
	if got := run1860(t, b, "IOW"); got.Leased || got.Total != 50 {
		t.Errorf("buying a train ends the lease: %+v", got)
	}
	if err := b.Apply(def, lease1860("IOW", "3+2")); err == nil {
		t.Error("a company with a train cannot lease one")
	}
	mustApply(t, b, def, lease1860("C&N", "2+1"), train("FYN", "4+2"))
	if got := b.leased1860(def, "C&N"); got != nil {
		t.Errorf("a rusted train cannot be leased: %v", got)
	}
	if err := b.Apply(def, lease1860("C&N", "2+1")); err == nil {
		t.Error("a rusted train must be refused")
	}
	mustApply(t, b, def, lease1860("C&N", "5+3"), Edit{Op: "lease", Company: "C&N"})
	if len(b.Leases) != 0 {
		t.Errorf("leases %v, want none", b.Leases)
	}
	if err := b.Apply(For("1830"), lease1860("PRR", "2")); err == nil {
		t.Error("only 1860 leases trains")
	}
	mustApply(t, b, def, Edit{Op: "era", Value: EraSouthern})
	if err := b.Apply(def, Edit{Op: "era", Value: "diesel"}); err == nil || b.Era != EraSouthern {
		t.Errorf("an unknown era must be refused, era is %q", b.Era)
	}
}

// ---- the map -------------------------------------------------------------

func Test1860IsConsistent(t *testing.T) {
	def := For("1860")
	if len(def.Hexes) != 45 || len(def.Tiles) != 68 || len(def.Homes) != 8 || len(def.Trains) != 8 {
		t.Fatalf("%d hexes, %d tiles, %d homes, %d trains", len(def.Hexes), len(def.Tiles), len(def.Homes), len(def.Trains))
	}
	pieces := map[string]int{}
	for _, tile := range def.Tiles {
		pieces[tile.Color] += tile.Count
		stops := tile.Stops()
		check := func(name string, tile Tile) {
			seen := map[int]bool{}
			edge := func(e int) {
				if e < 0 || e > 5 || seen[e] {
					t.Errorf("%s: edge %d is bad or used twice", name, e)
				}
				seen[e] = true
			}
			for _, st := range tile.Stops() {
				for _, e := range st.Edges {
					edge(e)
				}
				if (st.Kind == "city") != (st.Slots > 0) {
					t.Errorf("%s: only large stations have places", name)
				}
				switch {
				case st.Kind == "halt" && st.Revenue != "", st.Kind == "town" && st.Revenue != "10" && st.Revenue != "20":
					t.Errorf("%s: %s worth %q", name, st.Kind, st.Revenue)
				}
			}
			for _, p := range tile.Paths {
				edge(p[0])
				edge(p[1])
			}
			for _, j := range tile.Joins {
				if j[0] == j[1] || min(j[0], j[1]) < 0 || max(j[0], j[1]) >= len(stops) {
					t.Errorf("%s: bad join %v", name, j)
				}
			}
			if len(seen) == 0 {
				t.Errorf("%s has no track", name)
			}
		}
		check("tile "+tile.ID, tile)
		if !slices.ContainsFunc(def.Hexes, func(h Hex) bool { return h.Tile.Color != "blue" && tile.fits1860(&h) }) {
			t.Errorf("tile %s fits no hex", tile.ID)
		}
	}
	if want := map[string]int{"yellow": 47, "green": 56, "brown": 36}; pieces["yellow"] != want["yellow"] ||
		pieces["green"] != want["green"] || pieces["brown"] != want["brown"] {
		t.Errorf("pieces %v, want %v", pieces, want)
	}
	for company, coord := range def.Homes {
		if hex := def.Hex(coord); hex == nil || hex.Tile.Kind != "city" {
			t.Errorf("home %s of %s is not a large station", coord, company)
		}
	}
	// "Difficult terrain costs £60 to build."
	var rough []string
	for _, hex := range def.Hexes {
		if hex.Cost == 60 {
			rough = append(rough, hex.Coord)
		} else if hex.Cost != 0 {
			t.Errorf("%s costs %d", hex.Coord, hex.Cost)
		}
	}
	if want := []string{"C7", "D4", "E7", "F8", "G13", "H2", "H6", "H10", "H12", "K5"}; !slices.Equal(rough, want) {
		t.Errorf("difficult terrain %v, want %v", rough, want)
	}
	// Two sides of each barrier; only printed track may cross none of them.
	for _, side := range []struct {
		coord string
		edge  int
	}{{"F2", 4}, {"F2", 5}, {"F4", 4}, {"G1", 1}, {"G3", 1}, {"G3", 2}, {"I5", 0}, {"I7", 3}, {"I9", 0}, {"I11", 3}, {"A5", 4}, {"B4", 1}} {
		if !def.closed(side.coord, side.edge) {
			t.Errorf("%s is open at edge %d", side.coord, side.edge)
		}
	}
	names := []string{}
	for _, tr := range def.Trains {
		names = append(names, fmt.Sprintf("%s %d+%d %s %d %d %d", tr.Name, tr.Stops, tr.Small, tr.Rusts, tr.Limit, tr.Step, len(tr.Colors)))
	}
	if want := []string{
		"2+1 2+1 4+2 4 0 1", "3+2 3+2 6+3 4 1 2", "4+2 4+2 7+4 3 1 2", "5+3 5+3 8+4 3 2 3",
		"6+3 6+3  2 2 3", "7+4 7+4  2 2 3", "8+4 8+4  2 2 3", "9+5 9+5  2 2 3",
	}; !slices.Equal(names, want) {
		t.Errorf("trains %q, want %q", names, want)
	}
}

func Test1860TilesFitTheirHexes(t *testing.T) {
	def := For("1860")
	fits := func(coord string) (ids []string) {
		for _, tile := range def.Tiles {
			if tile.fits1860(def.Hex(coord)) {
				ids = append(ids, tile.ID)
			}
		}
		return ids
	}
	for coord, want := range map[string][]string{
		"D8":  {"7", "8", "9", "16", "17", "18", "19", "20", "21", "22", "625", "626", "778", "779", "780", "781"},
		"C5":  {"741", "742", "743", "747", "748", "749", "750", "751", "752", "753", "764", "765", "766", "767", "768", "769"},
		"H4":  {"744", "745", "754", "755", "782", "783", "784", "785"},
		"J4":  {"5", "6", "12", "57", "115", "205", "206", "756", "759", "771", "772", "776", "777"},
		"E9":  {"746", "757", "762", "770"},
		"F2":  {"787", "788", "789"},
		"I3":  {"758", "786"},
		"G5":  {"763", "773"},
		"G7":  {"761", "775"},
		"I11": {"760", "774"},
	} {
		if got := fits(coord); !slices.Equal(got, want) {
			t.Errorf("%s takes %v, want %v", coord, got, want)
		}
	}
	b := New()
	if err := b.Apply(def, lay("H4", "741", 0)); err == nil {
		t.Error("a tile with one halt must not fit two villages")
	}
	if err := b.Apply(def, lay("J2", "758", 0)); err == nil {
		t.Error("the pier takes no tile")
	}
	// Stations stay with their city when Newport and Merstone are upgraded.
	mustApply(t, b, def, token("G5", "C&N", 0), lay("G5", "763", 0), token("G5", "IOW", 1), lay("G5", "773", 0),
		lay("G7", "761", 0), lay("G7", "775", 0))
	if b.homeStop(def, "IWNJ") != 0 || !slices.Equal(b.Tokens["G5"], []string{"C&N"}) || !slices.Equal(b.Tokens["G5/2"], []string{"IOW"}) {
		t.Errorf("home stop %d, tokens %v", b.homeStop(def, "IWNJ"), b.Tokens)
	}
}

// ---- random boards and brute force ----------------------------------------

// random1860Board lays n tiles outwards from the company's home, each joined to
// track already there, and sets out stations of all companies.
func random1860Board(r *rand.Rand, def *Def, company string, colors []string, n, stations int) *Board {
	b := New()
	left := map[string]int{}
	for _, tile := range def.Tiles {
		left[tile.ID] = tile.Count
	}
	joins := func(hex *Hex, tile Tile) int {
		joined := 0
		for edge := range 6 {
			if !hasExit(tile, edge) {
				continue
			}
			next := def.Hex(def.neighbor(hex.Coord, edge))
			if next == nil || testClosed(def, hex.Coord, edge) {
				return -1
			}
			if hasExit(b.tileOn(def, next), (edge+3)%6) {
				joined++
			}
		}
		return joined
	}
	place := func(hex *Hex, least int) bool {
		if _, there := b.Tiles[hex.Coord]; there || hex.Tile.Color == "blue" {
			return false
		}
		type option struct {
			id  string
			rot int
		}
		var options []option
		for _, tile := range def.Tiles {
			if left[tile.ID] == 0 || !slices.Contains(colors, tile.Color) || !tile.fits1860(hex) {
				continue
			}
			for rot := range 6 {
				if tile.Fixed && rot > 0 {
					break
				}
				if joins(hex, rotateTile(tile, rot)) >= least {
					options = append(options, option{tile.ID, rot})
				}
			}
		}
		if len(options) == 0 {
			return false
		}
		o := options[r.Intn(len(options))]
		b.Tiles[hex.Coord] = Placed{o.id, o.rot}
		left[o.id]--
		return true
	}
	place(def.Hex(def.Homes[company]), 0)
	for tries := 0; len(b.Tiles) < n && tries < 40*n; tries++ {
		place(&def.Hexes[r.Intn(len(def.Hexes))], 1)
	}
	names := []string{}
	for name := range def.Homes {
		names = append(names, name)
	}
	slices.Sort(names)
	own := 0
	for tries := 0; stations > 0 && tries < 200; tries++ {
		name := names[r.Intn(len(names))]
		if own < 2 && tries%4 == 0 {
			name = company
		}
		hex := &def.Hexes[r.Intn(len(def.Hexes))]
		if hex.Tile.Kind != "city" || !slices.ContainsFunc([]int{0, 1, 2, 3, 4, 5}, func(e int) bool { return hasExit(b.tileOn(def, hex), e) }) {
			continue
		}
		if b.setToken(def, hex, name, true, r.Intn(len(b.tileOn(def, hex).Stops())), allFloated(def)) == nil {
			stations--
			if name == company {
				own++
			}
		}
	}
	return b
}

type brute1860Route struct {
	stops []string // station keys in order
	sides map[string]bool
	pass  int
	home  bool
}

// brute1860Stop looks a station up without the solver's network.
type brute1860Stop struct {
	kind  string
	value int
	own   bool
	home  bool
	full  bool
}

func brute1860Stops(b *Board, def *Def, company string, floated map[string]bool) map[string]brute1860Stop {
	step := 0
	for _, tr := range def.Trains {
		if tr.Name == b.Newest {
			step = tr.Step
		}
	}
	out := map[string]brute1860Stop{}
	for _, hex := range def.Hexes {
		tile := b.tileOn(def, &hex)
		for slot, st := range stopsOf(tile) {
			if st.Kind == "" {
				continue
			}
			s := brute1860Stop{kind: st.Kind, value: bruteStopValue1862(st.Revenue, step)}
			if st.Kind == "city" {
				others := 0
				names := slices.Clone(b.Tokens[stopKey(hex.Coord, slot)])
				for name, home := range def.Homes {
					if home == hex.Coord && slot == 0 && floated[name] {
						names = append(names, name)
						s.home = s.home || name == company
					}
				}
				for _, name := range names {
					if name == company {
						s.own = true
					} else if floated[name] {
						others++
					}
				}
				s.full = !s.own && others >= max(st.Slots, 1)
			}
			out[stopKey(hex.Coord, slot)] = s
		}
	}
	return out
}

// brute1860Routes walks from every station along all track, without any bound
// but the number of large stations.
func brute1860Routes(b *Board, def *Def, stops map[string]brute1860Stop, most int) []brute1860Route {
	var out []brute1860Route
	type at struct {
		coord string
		slot  int
	}
	var path []string
	hexes := map[string]bool{}
	sides := map[string]bool{}
	var from func(p at)
	visit := func(p at) {
		key := stopKey(p.coord, p.slot)
		path = append(path, key)
		larges, own, home, pass := 0, false, false, 0
		for i, k := range path {
			s := stops[k]
			if s.kind == "city" || s.kind == "offboard" {
				larges++
			}
			own, home = own || s.own, home || s.home
			if s.full && i > 0 && i < len(path)-1 {
				pass++
			}
		}
		if larges <= most && pass <= 1 {
			if len(path) > 1 && own && stops[path[0]].kind != "halt" && stops[key].kind != "halt" && path[0] < key {
				used := map[string]bool{}
				for side := range sides {
					used[side] = true
				}
				out = append(out, brute1860Route{slices.Clone(path), used, pass, home})
			}
			from(p)
		}
		path = path[:len(path)-1]
	}
	var follow func(coord string, edge int)
	follow = func(coord string, edge int) {
		next := def.neighbor(coord, edge)
		hex := def.Hex(next)
		if hex == nil || hexes[next] || testClosed(def, coord, edge) {
			return
		}
		side := coord + "|" + next
		if next < coord {
			side = next + "|" + coord
		}
		in := (edge + 3) % 6
		tile := b.tileOn(def, hex)
		hexes[next], sides[side] = true, true
		for slot, st := range stopsOf(tile) {
			if st.Kind != "" && slices.Contains(st.Edges, in) {
				visit(at{next, slot})
			}
		}
		for _, p := range tile.Paths {
			if p[0] == in {
				follow(next, p[1])
			} else if p[1] == in {
				follow(next, p[0])
			}
		}
		delete(hexes, next)
		delete(sides, side)
	}
	from = func(p at) {
		tile := b.tileOn(def, def.Hex(p.coord))
		for _, j := range tile.Joins {
			for k := range j {
				if j[k] != p.slot || slices.Contains(path, stopKey(p.coord, j[1-k])) {
					continue
				}
				side := p.coord + "#" + strconv.Itoa(j[0]) + strconv.Itoa(j[1])
				sides[side] = true
				visit(at{p.coord, j[1-k]})
				delete(sides, side)
			}
		}
		for _, edge := range stopsOf(tile)[p.slot].Edges {
			follow(p.coord, edge)
		}
	}
	for _, hex := range def.Hexes {
		for slot := range stopsOf(b.tileOn(def, &hex)) {
			if _, ok := stops[stopKey(hex.Coord, slot)]; ok {
				hexes[hex.Coord] = true
				visit(at{hex.Coord, slot})
				delete(hexes, hex.Coord)
			}
		}
	}
	return out
}

// brute1860Value tries every choice of small stations and halts to call at.
func brute1860Value(route []string, stops map[string]brute1860Stop, large, small int, era string, leased bool) (revenue, subsidy int, ok bool) {
	places := large + small
	if leased || era == EraBritish {
		places = large
	}
	var optional []string
	base, must := 0, 0
	for i, k := range route {
		s := stops[k]
		end := i == 0 || i == len(route)-1
		if s.kind == "city" || s.kind == "offboard" || end {
			places--
			must++
			base += s.value
			if s.kind == "city" || s.kind == "offboard" {
				large--
			}
		} else if s.kind == "town" || era == "" {
			optional = append(optional, k)
		}
	}
	if places < 0 || large < 0 {
		return 0, 0, false
	}
	bestTotal := -1
	for mask := range 1 << len(optional) {
		calls, rev, sub := 0, base, 0
		for i, k := range optional {
			if mask&(1<<i) != 0 {
				calls++
				rev += stops[k].value
				if stops[k].kind == "halt" {
					sub += 10
				}
			}
		}
		if calls > places {
			continue
		}
		if leased {
			rev, sub = 40+20*(must+calls), 0
		}
		if rev+sub > bestTotal || rev+sub == bestTotal && rev > revenue {
			bestTotal, revenue, subsidy = rev+sub, rev, sub
		}
	}
	return revenue, subsidy, true
}

// brute1860 tries every combination of routes. It gives up (ok false) when
// there are too many.
func brute1860(b *Board, def *Def, company string, floated map[string]bool, fleet []Train, leased bool) (total, revenue int, ok bool) {
	stops := brute1860Stops(b, def, company, floated)
	type run struct {
		brute1860Route
		revenue, subsidy int
		mask             [4]uint64
	}
	ids := map[string]int{}
	lists := make([][]run, len(fleet))
	product := 1
	for i, tr := range fleet {
		for _, route := range brute1860Routes(b, def, stops, tr.Stops) {
			rev, sub, valid := brute1860Value(route.stops, stops, tr.Stops, tr.Small, b.Era, leased)
			if !valid {
				continue
			}
			r := run{brute1860Route: route, revenue: rev, subsidy: sub}
			for side := range route.sides {
				if _, known := ids[side]; !known {
					ids[side] = len(ids)
				}
				r.mask[ids[side]/64] |= 1 << (ids[side] % 64)
			}
			lists[i] = append(lists[i], r)
		}
		product *= len(lists[i]) + 1
		if product > 3_000_000 {
			return 0, 0, false
		}
	}
	hasHome := false
	for _, s := range stops {
		hasHome = hasHome || s.home
	}
	var chosen []*run
	var pick func(i int)
	pick = func(i int) {
		if i < len(fleet) {
			pick(i + 1)
			for k := range lists[i] {
				r := &lists[i][k]
				if slices.ContainsFunc(chosen, func(o *run) bool {
					return o.mask[0]&r.mask[0]|o.mask[1]&r.mask[1]|o.mask[2]&r.mask[2]|o.mask[3]&r.mask[3] != 0
				}) {
					continue
				}
				chosen = append(chosen, r)
				pick(i + 1)
				chosen = chosen[:len(chosen)-1]
			}
			return
		}
		sum, rev, pass, home := 0, 0, 0, !hasHome
		for _, r := range chosen {
			sum += r.revenue + r.subsidy
			rev += r.revenue
			pass += r.pass
			home = home || r.home
		}
		if sum < total || sum == total && rev <= revenue || pass > 1 || !home || len(chosen) == 0 {
			return
		}
		linked := map[int]bool{0: true}
		for range chosen {
			for x := range chosen {
				for y := range linked {
					if slices.ContainsFunc(chosen[x].stops, func(k string) bool { return slices.Contains(chosen[y].stops, k) }) {
						linked[x] = true
						break
					}
				}
			}
		}
		if len(linked) == len(chosen) {
			total, revenue = sum, rev
		}
	}
	pick(0)
	return total, revenue, true
}

// check1860Routes checks an answer route by route against the rules.
func check1860Routes(t *testing.T, b *Board, def *Def, company string, floated map[string]bool, got Routes) {
	t.Helper()
	stops := brute1860Stops(b, def, company, floated)
	used := map[string]bool{}
	revenue, subsidy, passes := 0, 0, 0
	home, needHome := false, false
	for _, s := range stops {
		needHome = needHome || s.home
	}
	var visits [][]string
	for _, route := range got.Routes {
		revenue += route.Value
		subsidy += route.Subsidy
		if len(route.Stops) == 0 {
			if route.Value+route.Subsidy+len(route.Track) != 0 {
				t.Errorf("%s earns without a route: %+v", route.Train, route)
			}
			continue
		}
		// Follow the track: every piece must exist and be used once.
		links := map[string]int{}
		entered := map[string]int{}
		visited := map[string]bool{}
		for _, seg := range route.Track {
			tile := b.tileOn(def, def.Hex(seg.Hex))
			for _, end := range []int{seg.From, seg.To} {
				if end >= 0 {
					entered[seg.Hex]++
					other := def.neighbor(seg.Hex, end)
					side := seg.Hex + "|" + other
					if other < seg.Hex {
						side = other + "|" + seg.Hex
					}
					links[side]++
				}
			}
			switch {
			case seg.From <= -10 && seg.To <= -10:
				x, y := -10-seg.From, -10-seg.To
				if !slices.ContainsFunc(tile.Joins, func(j [2]int) bool { return j == [2]int{x, y} || j == [2]int{y, x} }) {
					t.Errorf("no track between stops %d and %d of %s", x, y, seg.Hex)
				}
				visited[stopKey(seg.Hex, x)], visited[stopKey(seg.Hex, y)] = true, true
				links[seg.Hex+"#"+strconv.Itoa(min(x, y))+strconv.Itoa(max(x, y))] = 2
			case seg.From >= 0 && seg.To >= 0:
				if !slices.ContainsFunc(tile.Paths, func(p [2]int) bool {
					return p == [2]int{seg.From, seg.To} || p == [2]int{seg.To, seg.From}
				}) {
					t.Errorf("no track %d-%d on %s", seg.From, seg.To, seg.Hex)
				}
			default:
				slot := slices.IndexFunc(stopsOf(tile), func(st TileStop) bool { return slices.Contains(st.Edges, max(seg.From, seg.To)) })
				if slot < 0 {
					t.Errorf("no track into %s at %d", seg.Hex, max(seg.From, seg.To))
				}
				visited[stopKey(seg.Hex, slot)] = true
			}
		}
		for side, n := range links {
			if n != 2 || used[side] {
				t.Errorf("%s: track %s used %d times, by another train %v", route.Train, side, n, used[side])
			}
			used[side] = true
		}
		for hex, n := range entered {
			if n > 2 {
				t.Errorf("%s crosses %d sides of %s", route.Train, n, hex)
			}
		}
		if len(visited) != len(route.Stops)+len(route.Passed) {
			t.Errorf("%s: %d stations on the track, %v and %v listed", route.Train, len(visited), route.Stops, route.Passed)
		}
		own := false
		full := 0
		keys := []string{}
		for key := range visited {
			keys = append(keys, key)
			own, home = own || stops[key].own, home || stops[key].home
			if stops[key].full {
				full++
			}
		}
		if !own {
			t.Errorf("%s has no station of %s: %v", route.Train, company, route.Stops)
		}
		if full > 2 {
			passes += full - 2
		}
		visits = append(visits, keys)
	}
	if len(visits) > 0 && needHome && !home {
		t.Errorf("no route includes the home of %s: %+v", company, got.Routes)
	}
	if passes > 1 {
		t.Errorf("%d full cities passed", passes)
	}
	if revenue != got.Revenue || subsidy != got.Subsidy || got.Total != revenue+subsidy {
		t.Errorf("routes add up to %d and %d, answer %+v", revenue, subsidy, got)
	}
}

func Test1860RoutesMatchBruteForce(t *testing.T) {
	def := For("1860")
	fleets := [][]string{
		{"2+1"}, {"3+2"}, {"2+1", "2+1"}, {"2+1", "3+2"}, {"3+2", "3+2"}, {"2+1", "2+1", "2+1"}, {"2+1", "2+1", "3+2"},
		{"4+2"}, {"4+2", "3+2"}, {"5+3"}, {"5+3", "4+2"}, {"6+3", "5+3"}, {"7+4"}, {"9+5", "8+4"}, {"3+2", "3+2", "3+2"},
	}
	var companies []string
	for name := range def.Homes {
		companies = append(companies, name)
	}
	slices.Sort(companies)
	compared, earned, together, subsidies, passes, leases := 0, 0, 0, 0, 0, 0
	for seed := range 200 {
		r := rand.New(rand.NewSource(int64(seed)))
		company := companies[seed%len(companies)]
		colors := [][]string{{"yellow"}, {"yellow", "green"}, {"green", "brown"}, {"yellow", "green", "brown"}}[r.Intn(4)]
		b := random1860Board(r, def, company, colors, 6+r.Intn(12), r.Intn(8))
		fleet := fleets[r.Intn(len(fleets))]
		var trains []Train
		for _, name := range fleet {
			trains = append(trains, def.Trains[def.train(name)])
			if def.train(name) >= b.newest(def) {
				b.Newest = name
			}
		}
		b.Era = []string{"", "", "", "", EraSouthern, EraBritish}[r.Intn(6)]
		leased := seed%10 == 0
		if leased {
			trains = trains[:1]
			b.Leases = map[string]string{company: fleet[0]}
			b.Newest = fleet[0]
			leases++
		} else {
			b.Trains[company] = fleet
		}
		floated := allFloated(def)
		if seed%5 == 0 { // somebody is bankrupt
			if name := companies[r.Intn(len(companies))]; name != company {
				floated[name] = false
			}
		}
		want, revenue, ok := brute1860(b, def, company, floated, trains, leased)
		if !ok {
			continue
		}
		compared++
		got := b.BestRoutes(context.Background(), def, company, floated)
		if got.Total != want || got.Revenue != revenue || !got.Proven || got.Leased != leased {
			t.Errorf("seed %d %s %v era %q leased %v: got %d (revenue %d), want %d (%d), proven %v",
				seed, company, fleet, b.Era, leased, got.Total, got.Revenue, want, revenue, got.Proven)
		}
		check1860Routes(t, b, def, company, floated, got)
		running := 0
		stops := brute1860Stops(b, def, company, floated)
		for _, route := range got.Routes {
			if len(route.Stops) > 0 {
				running++
			}
			for i, s := range route.Stops {
				if i > 0 && i < len(route.Stops)-1 && stops[s].full {
					passes++
				}
			}
		}
		if got.Total > 0 {
			earned++
		}
		if running > 1 {
			together++
		}
		if got.Subsidy > 0 {
			subsidies++
		}
	}
	t.Logf("%d boards compared: %d earned, %d with several routes, %d with a subsidy, %d full cities passed, %d leases",
		compared, earned, together, subsidies, passes, leases)
	if compared < 150 || earned < 90 || together < 15 || subsidies < 15 || passes < 5 {
		t.Error("the comparison is too weak")
	}
}

// Test1860RoutesInTime runs the largest fleets of each phase on boards full of
// track.
func Test1860RoutesInTime(t *testing.T) {
	def := For("1860")
	for seed := range 6 {
		for _, late := range []struct {
			fleet  []string
			colors []string
		}{
			{[]string{"3+2", "3+2", "3+2", "3+2"}, []string{"green"}},
			{[]string{"5+3", "5+3", "4+2"}, []string{"green", "brown"}},
			{[]string{"6+3", "6+3"}, []string{"brown", "green"}},
			{[]string{"9+5", "9+5"}, []string{"brown", "green"}},
			{[]string{"9+5", "8+4"}, []string{"brown"}},
		} {
			r := rand.New(rand.NewSource(int64(seed)))
			company := []string{"IOW", "C&N", "IWNJ"}[seed%3]
			b := random1860Board(r, def, company, late.colors, 43, 12)
			b.Trains[company], b.Newest = late.fleet, late.fleet[0]
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			start := time.Now()
			got := b.BestRoutes(ctx, def, company, allFloated(def))
			cancel()
			took := time.Since(start)
			t.Logf("seed %d %s, %d tiles, %v: %d (revenue %d) in %v, proven %v",
				seed, company, len(b.Tiles), late.fleet, got.Total, got.Revenue, took, got.Proven)
			if took > 6*time.Second || !got.Proven {
				t.Errorf("seed %d %v: %v, proven %v", seed, late.fleet, took, got.Proven)
			}
			check1860Routes(t, b, def, company, allFloated(def), got)
		}
	}
}

// Test1860RoutesOnWorstMap gives every hex the green or russet tile with the
// most exits that lead somewhere, more than the game has.
func Test1860RoutesOnWorstMap(t *testing.T) {
	def := For("1860")
	for seed := range 2 {
		r := rand.New(rand.NewSource(int64(seed)))
		b := New()
		for _, i := range r.Perm(len(def.Hexes)) {
			hex := &def.Hexes[i]
			best := -1
			for _, k := range r.Perm(len(def.Tiles)) {
				tile := def.Tiles[k]
				if hex.Tile.Color == "blue" || tile.Color == "yellow" || !tile.fits1860(hex) {
					continue
				}
				for rot := range 6 {
					if tile.Fixed && rot > 0 {
						break
					}
					turned, score := rotateTile(tile, rot), 0
					for edge := range 6 {
						if !hasExit(turned, edge) {
							continue
						}
						next := def.Hex(def.neighbor(hex.Coord, edge))
						if next == nil || testClosed(def, hex.Coord, edge) {
							score -= 2
							continue
						}
						score += 2
						if hasExit(b.tileOn(def, next), (edge+3)%6) {
							score++
						}
					}
					if score > best {
						best, b.Tiles[hex.Coord] = score, Placed{tile.ID, rot}
					}
				}
			}
		}
		company := []string{"IOW", "C&N", "IWNJ"}[seed%3]
		for _, coord := range []string{"G5", "J8", "B6"} {
			mustApply(t, b, def, token(coord, company, 0))
		}
		for _, fleet := range [][]string{{"3+2", "3+2", "3+2", "3+2"}, {"9+5", "9+5"}} {
			b.Trains[company], b.Newest = fleet, fleet[0]
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			start := time.Now()
			got := b.BestRoutes(ctx, def, company, only(company))
			cancel()
			took := time.Since(start)
			t.Logf("seed %d %s %v: %d (revenue %d) in %v, proven %v", seed, company, fleet, got.Total, got.Revenue, took, got.Proven)
			if took > 6*time.Second || got.Total == 0 {
				t.Errorf("seed %d %v: %d in %v", seed, fleet, got.Total, took)
			}
			check1860Routes(t, b, def, company, only(company), got)
		}
	}
}

// Test1860RouteTimeout: when time runs out the answer is legal and says so.
func Test1860RouteTimeout(t *testing.T) {
	def := For("1860")
	b := random1860Board(rand.New(rand.NewSource(1)), def, "C&N", []string{"brown", "green"}, 43, 12)
	b.Trains["C&N"], b.Newest = []string{"9+5", "9+5"}, "9+5"
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	start := time.Now()
	got := b.BestRoutes(ctx, def, "C&N", allFloated(def))
	if took := time.Since(start); took > time.Second || got.Proven || len(got.Routes) != 2 {
		t.Errorf("took %v: %+v", took, got)
	}
	check1860Routes(t, b, def, "C&N", allFloated(def), got)
}
