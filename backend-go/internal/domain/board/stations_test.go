package board

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// Test1830NYNHHomeCityRevenue: green 54 on G19 must keep NYNH's home on the
// New York city (the one connected to edge 3) at both rotations. A town on
// F20 is reachable only from that city: 60 + 10 = 70.
func Test1830NYNHHomeCityRevenue(t *testing.T) {
	def := For("1830")
	for _, rot := range []int{0, 3} {
		b := New()
		mustApply(t, b, def, lay("G19", "54", rot), lay("F20", "3", 0), train("NYNH", "2"))
		if got := total(t, b, def, "NYNH", map[string]bool{"NYNH": true}); got != 70 {
			t.Errorf("rot %d: NYNH 2-train earned %d, want 70 (60 + 10)", rot, got)
		}
	}
}

// Test1830NewarkStationSwap: a station on printed Newark (stop 1, edge 0) moves
// to green 54's edge-0 city when the two cities swap, and stays when they do not.
func Test1830NewarkStationSwap(t *testing.T) {
	def := For("1830")
	for _, test := range []struct {
		rot  int
		want int
	}{{0, 0}, {3, 1}} {
		b := New()
		mustApply(t, b, def, token("G19", "B&O", 1), lay("G19", "54", test.rot))
		tile := b.tileOn(def, def.Hex("G19"))
		if got := b.stationsOn("G19", tile, test.want); !slices.Equal(got, []string{"B&O"}) {
			t.Errorf("rot %d: stop %d has %v, want [B&O]", test.rot, test.want, got)
		}
		if got := b.stationsOn("G19", tile, 1-test.want); len(got) != 0 {
			t.Errorf("rot %d: stop %d must be empty, got %v", test.rot, 1-test.want, got)
		}
	}
}

// Test1830GreenToBrownAndBack: green 54 -> brown 62 leaves the home on the
// same New York city and the Newark station on the same city; removing the
// tile restores the printed cities.
func Test1830GreenToBrownAndBack(t *testing.T) {
	def := For("1830")
	b := New()
	mustApply(t, b, def,
		token("G19", "B&O", 1),
		lay("G19", "54", 0),
		lay("G19", "62", 0),
	)
	if got := b.homeStop(def, "NYNH"); got != 1 {
		t.Errorf("brown 62: NYNH home stop = %d, want 1", got)
	}
	tile := b.tileOn(def, def.Hex("G19"))
	if got := b.stationsOn("G19", tile, 0); !slices.Equal(got, []string{"B&O"}) {
		t.Errorf("brown 62: Newark station on stop 0 = %v, want [B&O]", got)
	}
	mustApply(t, b, def, lay("G19", "", 0))
	tile = b.tileOn(def, def.Hex("G19"))
	if got := b.homeStop(def, "NYNH"); got != 0 {
		t.Errorf("printed G19: NYNH home stop = %d, want 0", got)
	}
	if got := b.stationsOn("G19", tile, 1); !slices.Equal(got, []string{"B&O"}) {
		t.Errorf("printed G19: Newark station on stop 1 = %v, want [B&O]", got)
	}
}

// Test1830OOStationsSwap: OO stations keep their index from the printed yellow
// hex to green 59, swap cities from green 59 rot 0 to brown 64 rot 2, and keep
// their index when the printed hex is restored.
func Test1830OOStationsSwap(t *testing.T) {
	def := For("1830")
	b := New()
	mustApply(t, b, def, token("D10", "C&O", 0), token("D10", "B&O", 1))
	mustApply(t, b, def, lay("D10", "59", 0))
	tile := b.tileOn(def, def.Hex("D10"))
	if got := b.stationsOn("D10", tile, 0); !slices.Equal(got, []string{"C&O"}) {
		t.Errorf("green 59: stop 0 = %v, want [C&O]", got)
	}
	if got := b.stationsOn("D10", tile, 1); !slices.Equal(got, []string{"B&O"}) {
		t.Errorf("green 59: stop 1 = %v, want [B&O]", got)
	}
	mustApply(t, b, def, lay("D10", "64", 2))
	tile = b.tileOn(def, def.Hex("D10"))
	if got := b.stationsOn("D10", tile, 0); !slices.Equal(got, []string{"B&O"}) {
		t.Errorf("brown 64 rot 2: stop 0 = %v, want [B&O]", got)
	}
	if got := b.stationsOn("D10", tile, 1); !slices.Equal(got, []string{"C&O"}) {
		t.Errorf("brown 64 rot 2: stop 1 = %v, want [C&O]", got)
	}
	mustApply(t, b, def, lay("D10", "", 0))
	tile = b.tileOn(def, def.Hex("D10"))
	if got := b.stationsOn("D10", tile, 0); !slices.Equal(got, []string{"B&O"}) {
		t.Errorf("printed OO: stop 0 = %v, want [B&O]", got)
	}
	if got := b.stationsOn("D10", tile, 1); !slices.Equal(got, []string{"C&O"}) {
		t.Errorf("printed OO: stop 1 = %v, want [C&O]", got)
	}
}

// TestStationOrderAndSwap: several stations on each of two stops move together
// in order when the stops swap, and nothing is lost or duplicated.
func TestStationOrderAndSwap(t *testing.T) {
	def := &Def{
		Hexes: []Hex{{
			Coord: "A1",
			Tile: Tile{Color: "yellow", Kind: "city", Slots: 2, Edges: []int{0},
				More: []TileStop{{Kind: "city", Slots: 2, Edges: []int{2}}}},
		}},
		Tiles: []Tile{
			{ID: "G", Color: "green", Kind: "city", Slots: 2, Edges: []int{0},
				More: []TileStop{{Kind: "city", Slots: 2, Edges: []int{2}}}},
			{ID: "B", Color: "brown", Kind: "city", Slots: 2, Edges: []int{2},
				More: []TileStop{{Kind: "city", Slots: 2, Edges: []int{0}}}},
		},
		Homes: map[string]string{},
	}
	b := New()
	mustApply(t, b, def,
		token("A1", "A", 0), token("A1", "B", 0),
		token("A1", "C", 1), token("A1", "D", 1),
		lay("A1", "G", 0),
		lay("A1", "B", 0),
	)
	tile := b.tileOn(def, def.Hex("A1"))
	if got := b.stationsOn("A1", tile, 0); !slices.Equal(got, []string{"C", "D"}) {
		t.Errorf("swapped stop 0 = %v, want [C D]", got)
	}
	if got := b.stationsOn("A1", tile, 1); !slices.Equal(got, []string{"A", "B"}) {
		t.Errorf("swapped stop 1 = %v, want [A B]", got)
	}
	if got := b.stationsOn("A1", tile, 0); slices.Contains(got, "A") || slices.Contains(got, "B") {
		t.Errorf("station duplicated: %v", b.Tokens)
	}
}

// Test1830ErieHomeChoice: ERIE may choose either city of E11, the choice
// changes where its home station is and what it can run, and a full city is
// refused. A single-city home cannot be moved.
func Test1830ErieHomeChoice(t *testing.T) {
	def := For("1830")
	b := New()
	if got := b.homeStop(def, "ERIE"); got != 0 {
		t.Fatalf("default ERIE home stop = %d, want 0", got)
	}
	mustApply(t, b, def, token("E11", "ERIE", 1))
	if got := b.homeStop(def, "ERIE"); got != 1 {
		t.Errorf("ERIE chose stop 1, home stop = %d, want 1", got)
	}
	// Green 59 rot 4: stop 1 is edge 0, to F10's town (40 + 10 = 50).
	mustApply(t, b, def, lay("E11", "59", 4), lay("F10", "4", 0), train("ERIE", "2"))
	if got := total(t, b, def, "ERIE", map[string]bool{"ERIE": true}); got != 50 {
		t.Errorf("ERIE from chosen city earned %d, want 50 (40 + 10)", got)
	}
	mustApply(t, b, def, token("E11", "ERIE", 0))
	if got := b.homeStop(def, "ERIE"); got != 0 {
		t.Errorf("ERIE chose stop 0 again, home stop = %d, want 0", got)
	}

	full := New()
	mustApply(t, full, def, token("E11", "B&O", 1))
	if err := full.Apply(def, token("E11", "ERIE", 1)); err == nil {
		t.Error("a full city must refuse the home station")
	}
	if got := full.homeStop(def, "ERIE"); got != 0 {
		t.Errorf("refused home move changed home stop to %d, want 0", got)
	}

	single := New()
	if err := single.Apply(def, token("H12", "PRR", 1)); err == nil {
		t.Error("a single-city home must not accept stop 1")
	}
	if got := single.homeStop(def, "PRR"); got != 0 {
		t.Errorf("single-city home moved to %d, want 0", got)
	}
}

// Test1830HomeSaveLoad: an old board without homeStops derives NYNH's home
// from G19's printed edge, and a hand-chosen ERIE home survives a round trip.
func Test1830HomeSaveLoad(t *testing.T) {
	def := For("1830")
	old := `{"tiles":{"G19":{"tile":"54","rot":0},"F20":{"tile":"3","rot":0}},` +
		`"tokens":{},"turns":[],"trains":{"NYNH":["2"]},"newest":"","values":{},"bonuses":{},"powers":{}}`
	b := New()
	if err := json.Unmarshal([]byte(old), b); err != nil {
		t.Fatal(err)
	}
	if got := b.homeStop(def, "NYNH"); got != 1 {
		t.Errorf("old board: NYNH home stop = %d, want 1 (derived from printed edge 3)", got)
	}
	saved, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), "homeStops") {
		t.Errorf("derived default home must not be persisted: %s", saved)
	}
	loaded := New()
	if err := json.Unmarshal(saved, loaded); err != nil {
		t.Fatal(err)
	}
	if got := total(t, loaded, def, "NYNH", map[string]bool{"NYNH": true}); got != 70 {
		t.Errorf("old board reloaded: NYNH earned %d, want 70", got)
	}

	chosen := New()
	mustApply(t, chosen, def, token("E11", "ERIE", 1))
	saved, err = json.Marshal(chosen)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(saved), `"homeStops":{"ERIE":1}`) {
		t.Errorf("chosen home must be persisted, got %s", saved)
	}
	loaded = New()
	if err := json.Unmarshal(saved, loaded); err != nil {
		t.Fatal(err)
	}
	if got := loaded.homeStop(def, "ERIE"); got != 1 {
		t.Errorf("reloaded ERIE home stop = %d, want 1", got)
	}
}

// Test1846ChicagoUpgradesKeepStations: Chicago's four cities keep their
// stations through green, brown and gray Chicago tiles.
func Test1846ChicagoUpgradesKeepStations(t *testing.T) {
	def := For("1846")
	b := New()
	mustApply(t, b, def,
		token("D6", "PRR", 0), token("D6", "NYC", 1),
		token("D6", "B&O", 2), token("D6", "C&O", 3),
	)
	want := []string{"PRR", "NYC", "B&O", "C&O"}
	for _, id := range []string{"298", "299", "300"} {
		mustApply(t, b, def, lay("D6", id, 0))
		tile := b.tileOn(def, def.Hex("D6"))
		for i, company := range want {
			if got := b.stationsOn("D6", tile, i); !slices.Equal(got, []string{company}) {
				t.Errorf("Chicago %s stop %d = %v, want [%s]", id, i, got, company)
			}
		}
	}
}

// Test18USANewYorkUpgradeKeepsStations: green New York keeps its two cities'
// stations, and the one-city brown tile still merges them as before.
func Test18USANewYorkUpgradeKeepsStations(t *testing.T) {
	def := For("18USA")
	b := New()
	mustApply(t, b, def, token("D28", "A", 0), token("D28", "B", 1), lay("D28", "X12", 0))
	tile := b.tileOn(def, def.Hex("D28"))
	if got := b.stationsOn("D28", tile, 0); !slices.Equal(got, []string{"A"}) {
		t.Errorf("green X12 stop 0 = %v, want [A]", got)
	}
	if got := b.stationsOn("D28", tile, 1); !slices.Equal(got, []string{"B"}) {
		t.Errorf("green X12 stop 1 = %v, want [B]", got)
	}
	mustApply(t, b, def, lay("D28", "X16", 0))
	tile = b.tileOn(def, def.Hex("D28"))
	if got := b.stationsOn("D28", tile, 0); !slices.Equal(got, []string{"A", "B"}) {
		t.Errorf("brown X16 stop 0 = %v, want [A B]", got)
	}
}

// Test1830ErieHomeFollowsUpgrades: the ERIE home follows its city through
// upgrades, whether chosen by hand or left on the first city.
func Test1830ErieHomeFollowsUpgrades(t *testing.T) {
	def := For("1830")
	e := New()
	mustApply(t, e, def, lay("E11", "59", 0), token("E11", "ERIE", 1), lay("E11", "65", 0))
	if got := e.homeStop(def, "ERIE"); got != 1 {
		t.Errorf("ERIE home after green 59 -> brown 65 = %d, want 1", got)
	}
	if got := e.HomeStops["ERIE"]; got != 1 {
		t.Errorf("chosen home override = %d, want 1", got)
	}
	mustApply(t, e, def, lay("E11", "64", 2))
	// E11's printed cities have no edges, so the default is stop 0; the
	// override moves from stop 1 to stop 0 and no longer needs saving.
	if got := e.homeStop(def, "ERIE"); got != 0 {
		t.Errorf("ERIE home after swap = %d, want 0", got)
	}
	if _, ok := e.HomeStops["ERIE"]; ok {
		t.Errorf("home on the default stop must not be persisted: %v", e.HomeStops)
	}

	// Left on the first city (59 rot 0: edge 0), the home is on the second
	// city of 64 rot 2, as the B&O station in D10 is.
	f := New()
	mustApply(t, f, def, lay("E11", "59", 0), lay("E11", "64", 2))
	if got := f.homeStop(def, "ERIE"); got != 1 {
		t.Errorf("default ERIE home after swap = %d, want 1", got)
	}
}
