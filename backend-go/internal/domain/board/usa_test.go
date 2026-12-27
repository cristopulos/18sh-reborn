package board

import (
	"context"
	"math/rand"
	"slices"
	"testing"
	"time"
)

// usaWithReds is the 18USA map with values in the red areas.
func usaWithReds() *Def {
	def := *usa
	def.Hexes = slices.Clone(usa.Hexes)
	for i := range def.Hexes {
		if def.Hexes[i].Tile.Color == "red" {
			def.Hexes[i].Tile.Revenue = "30/40/50/60"
		}
	}
	return &def
}

// grownBoard extends track from eight home stations until n hexes are laid,
// as in a game. Colours are drawn from the list given.
func grownBoard(r *rand.Rand, def *Def, n int, colors []string) *Board {
	b := New()
	companies := []string{"A", "B", "C", "D", "E", "F", "G", "H"}

	// joins counts the track met, less the exits that lead nowhere.
	joins := func(hex *Hex, placed Placed) int {
		tile := (&Board{Tiles: map[string]Placed{hex.Coord: placed}}).tileOn(def, hex)
		score := 0
		for edge := range 6 {
			next := def.Hex(def.neighbor(hex.Coord, edge))
			switch {
			case !hasExit(tile, edge):
			case next != nil && hasExit(b.tileOn(def, next), (edge+3)%6):
				score += 4
			case next == nil || next.Tile.Color != "white":
				score -= 5
			}
		}
		return score
	}
	lay := func(hex *Hex) {
		color := colors[r.Intn(len(colors))]
		if color == "gray" && hex.Tile.Kind == "city" {
			color = "brown" // ordinary cities end there
		}
		best, score := Placed{}, -99
		for _, k := range r.Perm(len(def.Tiles)) {
			tile := def.Tiles[k]
			if tile.Kind != hex.Tile.Kind || tile.Color != color || tile.Label != "" {
				continue
			}
			for _, rot := range r.Perm(6) {
				if got := joins(hex, Placed{tile.ID, rot}); got > score {
					best, score = Placed{tile.ID, rot}, got
				}
			}
		}
		b.Tiles[hex.Coord] = best
	}

	var white, cities []*Hex
	for i := range def.Hexes {
		if hex := &def.Hexes[i]; hex.Tile.Color == "white" {
			white = append(white, hex)
			if hex.Tile.Kind == "city" {
				cities = append(cities, hex)
			}
		}
	}
	for i, k := range r.Perm(len(cities))[:len(companies)] {
		b.Tokens[cities[k].Coord] = []string{companies[i]}
		lay(cities[k])
	}
	for len(b.Tiles) < n {
		hex := white[r.Intn(len(white))]
		if _, laid := b.Tiles[hex.Coord]; laid {
			continue
		}
		for edge := range 6 {
			next := def.Hex(def.neighbor(hex.Coord, edge))
			if next != nil && hasExit(b.tileOn(def, next), (edge+3)%6) {
				lay(hex)
				break
			}
		}
	}
	for _, hex := range cities {
		placed, laid := b.Tiles[hex.Coord]
		for laid && len(b.Tokens[hex.Coord]) < def.Tile(placed.Tile).Slots && r.Intn(3) == 0 {
			company := companies[r.Intn(len(companies))]
			if slices.Contains(b.Tokens[hex.Coord], company) {
				break
			}
			b.Tokens[hex.Coord] = append(b.Tokens[hex.Coord], company)
		}
	}
	return b
}

func TestUSAIsConsistent(t *testing.T) {
	if len(usa.Hexes) > 128 {
		t.Fatal("more hexes than the solver can hold")
	}
	sides := 0
	for _, hex := range usa.Hexes {
		for edge := range 6 {
			next := usa.Hex(usa.neighbor(hex.Coord, edge))
			if next != nil {
				sides++
				if back := usa.neighbor(next.Coord, (edge+3)%6); back != hex.Coord {
					t.Fatalf("%s edge %d leads to %s, but back to %s", hex.Coord, edge, next.Coord, back)
				}
			}
			if hasExit(hex.Tile, edge) && next == nil {
				t.Errorf("%s has track off the map at edge %d", hex.Coord, edge)
			}
		}
	}
	if sides/2 > 320 {
		t.Error("more hex sides than the solver can hold")
	}
	for _, tile := range usa.Tiles {
		if len(tile.Edges)+len(tile.Paths) == 0 || (tile.Kind == "city") != (tile.Slots > 0) {
			t.Errorf("tile %s is incomplete", tile.ID)
		}
	}
}

func TestUSARoutesMatchBruteForce(t *testing.T) {
	def := usaWithReds()
	def.Homes = map[string]string{"A": ""}
	fleets := [][]string{{"2", "2+", "3"}, {"4", "3"}, {"5", "5"}, {"8"}, {"6", "5"}}
	earned := 0
	for seed := range 100 {
		b := grownBoard(rand.New(rand.NewSource(int64(seed))), def, 30+seed%20, []string{"yellow", "yellow", "green", "brown"})
		for _, train := range fleets[seed%len(fleets)] {
			_ = b.setTrain(def, "A", train, true)
		}
		got := b.BestRoutes(context.Background(), def, "A", nil)
		if want := bruteForce(b, def, "A"); got.Total != want || !got.Proven {
			t.Errorf("seed %d: got %d, want %d", seed, got.Total, want)
		}
		checkRoutes(t, b, def, got)
		if got.Total > 0 {
			earned++
		}
	}
	if earned < 60 {
		t.Errorf("only %d boards had a route; the comparison is too weak", earned)
	}
}

// dress adds everything that changes a route's income to a board.
func dress(r *rand.Rand, def *Def, b *Board) []string {
	for _, hex := range def.Hexes {
		if hex.Tile.Color == "red" {
			b.Values[hex.area()] = def.Values[r.Intn(len(def.Values))]
		}
		if r.Intn(4) == 0 {
			bonus := Bonus{Value: []string{"10", "20", "10/20"}[r.Intn(3)], Company: []string{"", "", "A", "B"}[r.Intn(4)]}
			_ = b.setBonus(def, &hex, bonus, true)
		}
		if hex.Tile.Kind == "city" && hex.Tile.Color == "white" && len(b.Tokens[hex.Coord]) == 0 && r.Intn(5) == 0 {
			tile := []string{"X07", "X08", "X09", "X20", "X21", "X22"}[r.Intn(6)]
			b.Tiles[hex.Coord] = Placed{tile, r.Intn(6)}
			if tile > "X1" {
				b.Tokens[hex.Coord] = []string{[]string{"A", "B"}[r.Intn(2)]}
			}
		}
	}
	if r.Intn(2) == 0 {
		b.Tokens["D28/2"] = []string{[]string{"A", "B"}[r.Intn(2)]}
		b.Tiles["D28"] = Placed{[]string{"X12", "X16"}[r.Intn(2)], 0}
	}
	if r.Intn(2) == 0 {
		b.Trains["A"] = append(b.Trains["A"], "P")
	}
	var powers []string
	for _, power := range def.Powers {
		if r.Intn(2) == 0 {
			powers = append(powers, power)
		}
	}
	return powers
}

// TestDressedRoutesInTime runs the largest fleets with everything at once.
func TestDressedRoutesInTime(t *testing.T) {
	for seed := range 6 {
		r := rand.New(rand.NewSource(int64(seed)))
		b := grownBoard(r, usa, 60, []string{"yellow", "green", "brown", "brown", "gray"})
		dress(r, usa, b)
		b.Trains["A"], b.Newest = [][]string{{"8", "8", "P"}, {"7", "6", "P"}, {"5", "4+", "4+", "P"}}[seed%3], "7"
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		start := time.Now()
		got := b.BestRoutes(ctx, usa, "A", nil, usa.Powers...)
		cancel()
		took := time.Since(start)
		t.Logf("seed %d: %d in %v, proven %v", seed, got.Total, took, got.Proven)
		if took > 4*time.Second {
			t.Errorf("seed %d took %v", seed, took)
		}
		checkRoutes(t, b, usa, got)
	}
}

func TestDressedRoutesMatchBruteForce(t *testing.T) {
	fleets := [][]string{{"2", "2+", "3"}, {"4", "3"}, {"5", "4"}, {"6"}, {"3", "2", "2"}, {"5", "5"}, {"2", "2"}}
	helped := map[string]int{}
	for seed := range 150 {
		r := rand.New(rand.NewSource(int64(seed)))
		b := grownBoard(r, usa, 28+seed%14, []string{"yellow", "yellow", "green"})
		fleet := fleets[seed%len(fleets)]
		for _, train := range fleet {
			_ = b.setTrain(usa, "A", train, true)
		}
		powers := dress(r, usa, b)
		// Equal trains must be able to take different kinds of help.
		if len(fleet) > 1 && fleet[0] == fleet[1] && seed%2 == 0 {
			powers = []string{GreatNorthern, DoubleHeading}
		}
		got := b.BestRoutes(context.Background(), usa, "A", nil, powers...)
		if want := bruteForce(b, usa, "A", powers...); got.Total != want || !got.Proven {
			t.Errorf("seed %d %v: got %d, want %d", seed, powers, got.Total, want)
		}
		checkRoutes(t, b, usa, got)
		for _, route := range got.Routes {
			if route.Pullman {
				helped["pullman"]++
			}
			if route.Skips != "" {
				helped["skips"]++
			}
			if route.Extra {
				helped["extra"]++
			}
		}
	}
	for _, kind := range []string{"pullman", "skips", "extra"} {
		if helped[kind] < 5 {
			t.Errorf("%s decided only %d routes; the comparison is too weak", kind, helped[kind])
		}
	}
}

// TestSpecialRoutes checks totals worked out by hand.
func TestSpecialRoutes(t *testing.T) {
	total := func(b *Board, powers ...string) int {
		t.Helper()
		got := b.BestRoutes(context.Background(), usa, "A", nil, powers...)
		if want := bruteForce(b, usa, "A", powers...); want != got.Total {
			t.Errorf("brute force finds %d, not %d", want, got.Total)
		}
		return got.Total
	}
	expect := func(name string, got, want int) {
		t.Helper()
		if got != want {
			t.Errorf("%s: got %d, want %d", name, got, want)
		}
	}

	// Helena - B10 - B12 - Fargo, straight track.
	b := New()
	b.Tiles = map[string]Placed{"B8": {"57", 1}, "B10": {"9", 1}, "B12": {"9", 1}, "B14": {"57", 1}}
	b.Tokens["B8"] = []string{"A"}
	b.Trains["A"], b.Newest = []string{"2"}, "2"
	expect("plain", total(b), 40)
	expect("Great Northern", total(b, GreatNorthern), 70)
	b.Bonuses["B12"] = []Bonus{{Value: "10"}, {Value: "10/20"}}
	b.Bonuses["B14"] = []Bonus{{Value: "10", Company: "A"}, {Value: "10", Company: "B"}}
	expect("coal, oil and a company's own bonus", total(b), 70)
	b.Trains["A"] = []string{"5", "P"}
	b.Newest = "5"
	expect("Pullman, oil worth 20", total(b), 40+10+20+10+40)

	// Mexico takes two routes only: San Antonio has three ways there.
	b = New()
	b.Tiles = map[string]Placed{"I13": {"63", 0}, "H12": {"60", 0}, "H10": {"60", 0}, "J14": {"60", 0}}
	b.Tokens["I13"] = []string{"A"}
	b.Values["Mexico"] = "20/30/40/50"
	b.Trains["A"], b.Newest = []string{"2", "2", "2"}, "2"
	expect("third train to Mexico", total(b), 2*60)

	// Two equal trains may take different helps: Great Northern and Double Heading.
	b = New()
	b.Tiles = map[string]Placed{
		"B8": {"57", 1}, "B10": {"9", 1}, "B12": {"9", 1}, "B14": {"57", 1},
		"E15": {"57", 1}, "E17": {"57", 1}, "E19": {"9", 1}, "E21": {"9", 1}, "E23": {"57", 1},
	}
	b.Tokens["B8"] = []string{"A"}
	b.Tokens["E15"] = []string{"A"}
	b.Trains["A"], b.Newest = []string{"2", "2"}, "2"
	expect("two 2-trains with P17 and P30", total(b, GreatNorthern, DoubleHeading), 130)
	b.Trains["A"], b.Newest = []string{"4", "4", "P"}, "5"
	expect("two 4-trains and Pullman with P17 and P30", total(b, GreatNorthern, DoubleHeading), 190)
}

func TestExpressFreightBonusOnRedArea(t *testing.T) {
	board := func(value string) *Board {
		b := New()
		b.Tiles = map[string]Placed{"I13": {"57", 1}}
		b.Tokens["I13"] = []string{"A"}
		b.Values["Mexico"] = "20/30/40/50"
		b.Trains["A"], b.Newest = []string{"2"}, "2"
		if value != "" {
			b.Bonuses = map[string][]Bonus{"I9": {{Value: value, Company: "A"}}}
		}
		return b
	}
	total := func(b *Board) int {
		t.Helper()
		got := b.BestRoutes(context.Background(), usa, "A", nil)
		if want := bruteForce(b, usa, "A"); want != got.Total {
			t.Errorf("brute force finds %d, not %d", want, got.Total)
		}
		return got.Total
	}

	b := board("")
	if err := b.Apply(usa, Edit{Op: "bonus", Hex: "I9", Value: "10", Company: "A", On: true}); err != nil {
		t.Fatal(err)
	}
	if got := b.Bonuses["Mexico"]; len(got) != 1 {
		t.Fatalf("want the bonus stored under Mexico, got %v", b.Bonuses)
	}
	if got := total(b); got != 50 {
		t.Errorf("bonus on Mexico: got %d, want 50", got)
	}
	if err := b.Apply(usa, Edit{Op: "bonus", Hex: "I11", Value: "10", Company: "A", On: false}); err != nil {
		t.Fatal(err)
	}
	if got := total(b); got != 40 {
		t.Errorf("after removing from another hex of the area: got %d, want 40", got)
	}

	// An old save stored the bonus on one hex of the group.
	old := board("10")
	if got := total(old); got != 50 {
		t.Errorf("old save: got %d, want 50", got)
	}
	if err := old.Apply(usa, Edit{Op: "bonus", Hex: "I11", Value: "10", Company: "A", On: false}); err != nil {
		t.Fatal(err)
	}
	if len(old.Bonuses["I9"]) != 0 || len(old.Bonuses["Mexico"]) != 0 {
		t.Errorf("old bonus must be removed from any hex of the area: %v", old.Bonuses)
	}
	if got := total(old); got != 40 {
		t.Errorf("old save after removal: got %d, want 40", got)
	}

	// The maximum is for the whole area, not for one hex.
	full := board("")
	for _, coord := range []string{"I5", "I7", "I9", "I11", "J12", "K13"} {
		if err := full.Apply(usa, Edit{Op: "bonus", Hex: coord, Value: "10", Company: "A", On: true}); err != nil {
			t.Fatalf("%s: %v", coord, err)
		}
	}
	if err := full.Apply(usa, Edit{Op: "bonus", Hex: "I5", Value: "10", Company: "A", On: true}); err == nil {
		t.Error("a seventh bonus in the area must be refused")
	}
	if err := full.Apply(usa, Edit{Op: "bonus", Hex: "I11", Value: "10", Company: "A", On: false}); err != nil {
		t.Fatal(err)
	}
	if err := full.Apply(usa, Edit{Op: "bonus", Hex: "I5", Value: "10", Company: "A", On: true}); err != nil {
		t.Errorf("after removing one bonus the area has room again: %v", err)
	}
}

func TestNewYorkRestoresEachCity(t *testing.T) {
	for _, earlier := range []Placed{{}, {"X12", 0}} {
		name := earlier.Tile
		if name == "" {
			name = "printed"
		}
		t.Run(name, func(t *testing.T) {
			b := New()
			b.Tokens = map[string][]string{"D28": {"A"}, "D28/2": {"B"}}
			if earlier.Tile != "" {
				b.Tiles = map[string]Placed{"D28": earlier}
			}
			if err := b.Apply(usa, Edit{Op: "tile", Hex: "D28", Tile: "X16"}); err != nil {
				t.Fatal(err)
			}
			if err := b.Apply(usa, Edit{Op: "tile", Hex: "D28", Tile: earlier.Tile, Rot: earlier.Rot}); err != nil {
				t.Fatal(err)
			}
			if got := b.Tokens["D28"]; !slices.Equal(got, []string{"A"}) {
				t.Errorf("first city: got %v, want [A]", got)
			}
			if got := b.Tokens["D28/2"]; !slices.Equal(got, []string{"B"}) {
				t.Errorf("second city: got %v, want [B]", got)
			}
		})
	}

	// Two tokens saved on the one city must not overflow a one-slot city.
	b := New()
	b.Tokens = map[string][]string{"D28": {"A", "B"}}
	b.Tiles = map[string]Placed{"D28": {"X16", 0}}
	if err := b.Apply(usa, Edit{Op: "tile", Hex: "D28", Tile: ""}); err != nil {
		t.Fatal(err)
	}
	if got := b.Tokens["D28"]; !slices.Equal(got, []string{"A"}) {
		t.Errorf("overflow first city: got %v, want [A]", got)
	}
	if got := b.Tokens["D28/2"]; !slices.Equal(got, []string{"B"}) {
		t.Errorf("overflow second city: got %v, want [B]", got)
	}
}

func TestNewYorkStations(t *testing.T) {
	b := New()
	token := func(company string, second bool) error {
		return b.Apply(usa, Edit{Op: "token", Hex: "D28", Company: company, On: true, Second: second})
	}
	if token("A", false) != nil || token("B", true) != nil {
		t.Fatal("each city has a slot")
	}
	if token("C", false) == nil || token("C", true) == nil {
		t.Error("both cities are full")
	}
	_ = b.Apply(usa, Edit{Op: "tile", Hex: "D28", Tile: "X16"})
	if token("C", true) == nil || token("C", false) != nil {
		t.Error("the brown tile has one city with four slots")
	}
	if got := b.stationsOn("D28", *usa.Tile("X16"), 0); !slices.Equal(got, []string{"A", "C", "B"}) {
		t.Errorf("stations %v", got)
	}
}

func TestTakeovers(t *testing.T) {
	b := New()
	b.Tokens = map[string][]string{"B8": {"A"}, "B14": {"A", "B"}, "D28/2": {"A"}, "D28": {"B"}}
	b.Trains = map[string][]string{"A": {"2", "3"}, "B": {"4"}}
	b.Bonuses = map[string][]Bonus{"A15": {{"10", "A"}}}
	merged := []Takeover{{"A", "B"}}
	if !b.SyncTakeovers(usa, merged) || b.SyncTakeovers(usa, merged) {
		t.Error("a takeover happens once")
	}
	if !slices.Equal(b.Tokens["B8"], []string{"B"}) || !slices.Equal(b.Tokens["B14"], []string{"B"}) || len(b.Tokens["D28/2"]) != 0 {
		t.Errorf("stations %v", b.Tokens)
	}
	if !slices.Equal(b.Trains["B"], []string{"4", "2", "3"}) || len(b.Trains["A"]) != 0 || b.Bonuses["A15"][0].Company != "B" {
		t.Errorf("trains %v, bonuses %v", b.Trains, b.Bonuses)
	}
	if !b.SyncTakeovers(usa, nil) || !slices.Equal(b.Tokens["B8"], []string{"A"}) || len(b.Trains["A"]) != 2 {
		t.Errorf("undo must bring A back: %v %v", b.Tokens, b.Trains)
	}
	b.SyncTakeovers(usa, []Takeover{{"A", ""}})
	if len(b.Tokens["B8"]) != 0 || len(b.Trains["A"]) != 0 || len(b.Bonuses["A15"]) != 0 {
		t.Error("a liquidated company leaves the map")
	}
}

func TestTakeoverMovesTheHomeStation(t *testing.T) {
	def := m1862
	home, own := def.Homes["ESR"], def.Homes["ECR"]
	b := New()
	b.Tokens = map[string][]string{own: {"ESR"}, "C5": {"ESR"}}
	b.SyncTakeovers(def, []Takeover{{"ESR", "ECR"}})
	if !slices.Equal(b.Tokens[home], []string{"ECR"}) || !slices.Equal(b.Tokens["C5"], []string{"ECR"}) || len(b.Tokens[own]) != 0 {
		t.Errorf("stations %v", b.Tokens)
	}
	b.SyncTakeovers(def, nil)
	if len(b.Tokens[home]) != 0 || !slices.Equal(b.Tokens[own], []string{"ESR"}) {
		t.Errorf("undo: %v", b.Tokens)
	}
	b.SyncTakeovers(def, []Takeover{{"ESR", ""}})
	if len(b.Tokens[home]) != 0 || len(b.Tokens["C5"]) != 0 {
		t.Errorf("bankrupt: %v", b.Tokens)
	}
}

// TestUSARoutesInTime runs the largest fleets on late-game boards. The limit
// is three times the page's, because the race detector is that much slower.
func TestUSARoutesInTime(t *testing.T) {
	def := usaWithReds()
	def.Homes = map[string]string{"A": ""}
	for seed := range 10 {
		b := grownBoard(rand.New(rand.NewSource(int64(seed))), def, 65, []string{"yellow", "green", "brown", "brown", "gray"})
		for _, fleet := range [][]string{{"8", "8"}, {"7", "6"}, {"5", "5", "5"}} {
			b.Trains["A"], b.Newest = fleet, fleet[0]
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			start := time.Now()
			got := b.BestRoutes(ctx, def, "A", nil)
			cancel()
			if !got.Proven {
				t.Errorf("seed %d %v: not proven after %v", seed, fleet, time.Since(start))
			}
			checkRoutes(t, b, def, got)
		}
	}
}
