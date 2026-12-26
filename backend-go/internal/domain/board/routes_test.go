package board

import (
	"context"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

var everyone = map[string]bool{"AR": true, "IR": true, "SR": true, "KO": true, "TR": true, "KU": true, "UR": true}

// randomBoard lays tiles that keep to their colour limit, preferring ones that
// join their neighbours, and scatters stations and trains.
func randomBoard(r *rand.Rand, def *Def, colors []string, stations int) *Board {
	b := New()
	left := map[string]int{}
	for _, tile := range def.Tiles {
		left[tile.ID] = tile.Count
	}
	for range 3 {
		for _, i := range r.Perm(len(def.Hexes)) {
			hex := &def.Hexes[i]
			if hex.Tile.Color == "gray" || hex.Tile.Color == "red" {
				continue
			}
			best, score := Placed{}, 0
			for _, k := range r.Perm(len(def.Tiles)) {
				tile := def.Tiles[k]
				if left[tile.ID] == 0 || tile.Kind != hex.Tile.Kind || tile.Label != hex.Tile.Label || tile.Port && !hex.Port || !slices.Contains(colors, tile.Color) {
					continue
				}
				for rot := range 6 {
					joined := 0
					probe := &Board{Tiles: map[string]Placed{hex.Coord: {tile.ID, rot}}}
					for e := range 6 {
						next := def.Hex(def.neighbor(hex.Coord, e))
						if hasExit(probe.tileOn(def, hex), e) && next != nil {
							joined++
							if hasExit(b.tileOn(def, next), (e+3)%6) {
								joined += 3
							}
						}
					}
					if joined > score {
						best, score = Placed{tile.ID, rot}, joined
					}
				}
			}
			if score > 0 {
				if old, ok := b.Tiles[hex.Coord]; ok {
					left[old.Tile]++
				}
				left[best.Tile]--
				b.Tiles[hex.Coord] = best
			}
		}
	}
	companies := []string{"AR", "IR", "SR", "KO", "TR", "KU", "UR"}
	for range stations {
		hex := &def.Hexes[r.Intn(len(def.Hexes))]
		if hex.Tile.Kind == "city" {
			_ = b.setToken(def, hex, companies[r.Intn(7)], true, false)
		}
	}
	return b
}

func hasExit(tile Tile, edge int) bool {
	return slices.Contains(tile.Edges, edge) || slices.Contains(tile.Second, edge) || slices.ContainsFunc(tile.Paths, func(p [2]int) bool { return p[0] == edge || p[1] == edge })
}

// TestRoutesOnSmallMap checks totals worked out by hand on the line
// Imabari (30/60/100) - Matsuyama (20, IR) - Saijou (20) - Niihama (20).
func TestRoutesOnSmallMap(t *testing.T) {
	def := For("1889 Shikkoku")
	build := func(trains ...string) *Board {
		b := New()
		b.Tiles = map[string]Placed{"E2": {"5", 4}, "F3": {"57", 2}, "G4": {"57", 2}}
		for _, train := range trains {
			if err := b.Apply(def, Edit{Op: "train", Company: "IR", Train: train, On: true}); err != nil {
				t.Fatal(err)
			}
		}
		return b
	}
	expect := func(name string, b *Board, want ...int) {
		t.Helper()
		got := b.BestRoutes(context.Background(), def, "IR", everyone)
		values, total := []int{}, 0
		for _, r := range got.Routes {
			values = append(values, r.Value)
		}
		for _, v := range want {
			total += v
		}
		if !slices.Equal(values, append([]int{}, want...)) || got.Total != total || !got.Proven {
			t.Errorf("%s: got %+v, want %v", name, got, want)
		}
	}
	expect("no trains", build())
	expect("2", build("2"), 50)
	expect("2 2 share the city, not the track", build("2", "2"), 50, 40)
	expect("3", build("3"), 70)
	expect("4 has rusted the 2", build("2", "4"), 90)
	expect("5 raises Imabari", build("5"), 120)
	expect("D", build("D"), 160)
	expect("idle train", build("5", "5", "5"), 80, 60, 0)

	blocked := build("5")
	blocked.Tokens["F3"] = []string{"AR"}
	expect("full city ends the route", blocked, 100)
	blocked.Tokens["F3"] = []string{"IR"}
	expect("own station lets it pass", blocked, 120)

	b := build("4")
	if got := b.BestRoutes(context.Background(), def, "IR", everyone).Routes[0]; !slices.Equal(got.Stops, []string{"F1", "E2", "F3", "G4"}) &&
		!slices.Equal(got.Stops, []string{"G4", "F3", "E2", "F1"}) {
		t.Errorf("stops %v", got.Stops)
	}
	if got := b.BestRoutes(context.Background(), def, "IR", nil); got.Total != 0 {
		t.Errorf("a company without stations earned %d", got.Total)
	}
}

// Test1889DieselOffboardValues checks that only a Diesel itself earns the gray
// (last, Diesel) off-board value; other trains keep the previous phase's value
// while a Diesel is on the table.
func Test1889DieselOffboardValues(t *testing.T) {
	def := For("1889 Shikkoku")
	line := func() *Board {
		b := New()
		b.Tiles = map[string]Placed{"E2": {"5", 4}, "F3": {"57", 2}, "G4": {"57", 2}}
		return b
	}

	// IR's 5 runs while KO owns the only Diesel: Imabari is still worth 60.
	b := line()
	if err := b.setTrain(def, "IR", "5", true); err != nil {
		t.Fatal(err)
	}
	if err := b.setTrain(def, "KO", "D", true); err != nil {
		t.Fatal(err)
	}
	if got := b.BestRoutes(context.Background(), def, "IR", everyone); got.Total != 120 {
		t.Errorf("IR 5 with a Diesel on the table: want 120, got %d", got.Total)
	}

	// The Diesel itself counts the gray value (Imabari 100 + 20 + 20 + 20).
	d := line()
	if err := d.setTrain(def, "IR", "D", true); err != nil {
		t.Fatal(err)
	}
	if got := d.BestRoutes(context.Background(), def, "IR", everyone); got.Total != 160 {
		t.Errorf("IR Diesel: want 160, got %d", got.Total)
	}
}

func TestTrainEdits(t *testing.T) {
	def, b := For("1889 Shikkoku"), New()
	train := func(name string, on bool) error {
		return b.Apply(def, Edit{Op: "train", Company: "IR", Train: name, On: on})
	}
	for _, name := range []string{"2", "4"} {
		if err := train(name, true); err != nil {
			t.Fatal(err)
		}
	}
	if train("2", true) == nil || train("9", true) == nil {
		t.Error("rusted and unknown trains must be refused")
	}
	if got := b.Running(def, "IR"); len(got) != 1 || got[0].Name != "4" {
		t.Errorf("running %v, want the 4", got)
	}
	_ = train("4", false)
	if err := b.Apply(def, Edit{Op: "newest", Train: "3"}); err != nil {
		t.Fatal(err)
	}
	if got := b.Running(def, "IR"); len(got) != 1 || got[0].Name != "2" {
		t.Errorf("a corrected mistake must bring the 2 back, got %v", got)
	}
}

// place lists the hexes that count as the same place as hex.
func place(def *Def, hex *Hex) []string {
	all := []string{hex.Coord}
	for _, h := range def.Hexes {
		if hex.Group != "" && h.Group == hex.Group {
			all = append(all, h.Coord)
		}
	}
	return all
}

// testValueStep works out a train's off-board value index in the current phase
// independently of the production value function.
func testValueStep(def *Def, newest, train string) int {
	step := 0
	for _, t := range def.Trains {
		if t.Name == newest {
			step = t.Step
		}
	}
	if newest == "D" && train != "D" {
		step = max(0, step-1)
	}
	return step
}

// testStopValue parses a stop's revenue at the step a train uses.
func testStopValue(def *Def, b *Board, train, revenue string) int {
	parts := strings.Split(revenue, "/")
	step := max(0, testValueStep(def, b.Newest, train))
	n, _ := strconv.Atoi(parts[min(step, len(parts)-1)])
	return n
}

// addWalkValues adds a stop's revenue (or a flat extra) to every phase step.
func addWalkValues(dst *[4]int, revenue string, extra int) {
	parts := strings.Split(revenue, "/")
	for s := range dst {
		n, _ := strconv.Atoi(parts[min(s, len(parts)-1)])
		dst[s] += n + extra
	}
}

// bruteForce tries every combination of every route, walking hex by hex
// without the solver's shortcuts. All companies are taken to have their homes.
func bruteForce(b *Board, def *Def, company string, powers ...string) int {
	type walk struct {
		sides   map[string]bool
		values  [4]int // stop revenue by off-board phase step
		stops   int
		places  []string // hexes that count, not a skipped one
		skipped bool
	}
	side := func(coord string, edge int) string {
		return min(coord+" "+def.neighbor(coord, edge), def.neighbor(coord, edge)+" "+coord)
	}
	tokens := func(coord string) (sum int) {
		for _, bonus := range b.Bonuses[coord] {
			if bonus.Company == "" || bonus.Company == company {
				sum += map[string]int{"10": 10, "20": 20, "10/20": 10}[bonus.Value]
				if bonus.Value == "10/20" && slices.Contains([]string{"5", "6", "7", "8"}, b.Newest) {
					sum += 10
				}
			}
		}
		return sum
	}
	canSkip := slices.Contains(powers, UnionSwitch)

	var all []walk
	var from func(coord string, second bool, w walk, visited []string, own bool)
	var move func(at string, edge int, w walk, visited []string, own bool)
	from = func(coord string, second bool, w walk, visited []string, own bool) {
		tile := b.tileOn(def, def.Hex(coord))
		edges, slots, stations := tile.Edges, tile.Slots, slices.Clone(b.Tokens[coord])
		if second {
			edges, slots, stations = tile.Second, 1, b.Tokens[coord+"/2"]
		} else if len(tile.Second) == 0 {
			stations = append(stations, b.Tokens[coord+"/2"]...)
		}
		for name, home := range def.Homes {
			if home == coord {
				stations = append(stations, name)
			}
		}
		mine := tile.Kind == "city" && slices.Contains(stations, company)
		extra := tokens(coord)
		if tile.Label == "C.T." && !mine {
			extra -= 10
		}
		addWalkValues(&w.values, tile.Revenue, extra)
		w.stops++
		w.places = append(slices.Clone(w.places), coord)
		own = own || mine
		if w.stops > 1 && own {
			all = append(all, w)
		}
		if w.stops > 1 && (tile.Kind == "offboard" || tile.Kind == "city" && !mine && len(stations) >= slots) {
			return
		}
		for _, edge := range edges {
			move(coord, edge, w, visited, own)
		}
	}
	move = func(at string, edge int, w walk, visited []string, own bool) {
		next, in, key := def.neighbor(at, edge), (edge+3)%6, side(at, edge)
		hex := def.Hex(next)
		if hex == nil || slices.Contains(visited, next) {
			return
		}
		visited = append(slices.Clone(visited), place(def, hex)...)
		crossed := map[string]bool{key: true}
		for k := range w.sides {
			crossed[k] = true
		}
		w.sides = crossed
		there := b.tileOn(def, hex)
		for i, edges := range [][]int{there.Edges, there.Second} {
			if !slices.Contains(edges, in) {
				continue
			}
			from(next, i == 1, w, visited, own)
			if canSkip && !w.skipped && there.Kind != "offboard" {
				past := w
				past.skipped = true
				for _, out := range edges {
					if out != in {
						move(next, out, past, visited, own)
					}
				}
			}
		}
		w.places = append(slices.Clone(w.places), next)
		extra := tokens(next)
		if there.Label == "R.J." {
			extra += 10
		}
		addWalkValues(&w.values, "", extra)
		for _, p := range there.Paths {
			if p[0] == in {
				move(next, p[1], w, visited, own)
			}
			if p[1] == in {
				move(next, p[0], w, visited, own)
			}
		}
	}
	for _, hex := range def.Hexes {
		tile := b.tileOn(def, &hex)
		if len(tile.Edges) > 0 {
			from(hex.Coord, false, walk{}, place(def, &hex), false)
		}
		if len(tile.Second) > 0 {
			from(hex.Coord, true, walk{}, place(def, &hex), false)
		}
	}

	trains := b.Running(def, company)
	best := 0
	// helps left: Pullman, Union Switch, Great Northern, Double Heading
	var assign func(i int, used map[string]bool, total, south int, left [4]bool)
	assign = func(i int, used map[string]bool, total, south int, left [4]bool) {
		best = max(best, total)
		if i == len(trains) {
			return
		}
		assign(i+1, used, total, south, left)
	next:
		for _, w := range all {
			after := left
			if w.skipped {
				if !left[1] {
					continue
				}
				after[1] = false
			}
			if w.stops > trains[i].reach() {
				if !left[3] || trains[i].Rusts == "" || w.stops > trains[i].reach()+1 {
					continue
				}
				after[3] = false
			}
			ends := south
			if slices.ContainsFunc(w.places, func(c string) bool { return def.Hex(c).Group == "Mexico" }) {
				if ends++; ends > 2 {
					continue
				}
			}
			together := map[string]bool{}
			for k := range used {
				together[k] = true
			}
			for k := range w.sides {
				if used[k] {
					continue next
				}
				together[k] = true
			}
			has := func(c string) bool { return slices.Contains(w.places, c) }
			north := 0
			if has("B14") && has("B8") {
				north = 30
				if has("B2") && has("D20") {
					north = 60
				}
			}
			for _, pullman := range []bool{false, true} {
				for _, line := range []bool{false, true} {
					if pullman && !left[0] || line && (!left[2] || north == 0) {
						continue
					}
					value, rest := w.values[testValueStep(def, b.Newest, trains[i].Name)], after
					if pullman {
						value += 20 * w.stops
						rest[0] = false
					}
					if line {
						value += north
						rest[2] = false
					}
					assign(i+1, together, total+value, ends, rest)
				}
			}
		}
	}
	assign(0, nil, 0, 0, [4]bool{slices.Contains(b.Trains[company], "P"), canSkip, slices.Contains(powers, GreatNorthern), slices.Contains(powers, DoubleHeading)})
	return best
}

func TestRoutesMatchBruteForce(t *testing.T) {
	def := For("1889 Shikkoku")
	fleets := [][]string{{"2", "2", "2"}, {"2", "3", "3"}, {"4", "3"}, {"5", "5"}, {"6", "5"}, {"D"}, {"6", "D"}, {"5", "D"}}
	earned := 0
	for seed := range 63 {
		r := rand.New(rand.NewSource(int64(seed)))
		colors := [][]string{{"yellow", "green"}, {"green", "brown"}, {"yellow", "green", "brown"}}[seed%3]
		b := randomBoard(r, def, colors, r.Intn(12))
		fleet := fleets[seed%len(fleets)]
		company := []string{"AR", "IR", "SR", "KO", "TR", "KU", "UR"}[r.Intn(7)]
		for _, train := range fleet {
			_ = b.setTrain(def, company, train, true)
		}
		got := b.BestRoutes(context.Background(), def, company, everyone)
		if want := bruteForce(b, def, company); got.Total != want || !got.Proven {
			t.Errorf("seed %d %s %v: got %d, want %d", seed, company, fleet, got.Total, want)
		}
		checkRoutes(t, b, def, got)
		if got.Total > 0 {
			earned++
		}
	}
	if earned < 45 {
		t.Errorf("only %d boards had a route; the comparison is too weak", earned)
	}
}

// checkRoutes follows the drawn track and adds up the stops again.
func checkRoutes(t *testing.T, b *Board, def *Def, got Routes) {
	t.Helper()
	crossed := map[string]int{}
	for _, route := range got.Routes {
		value := 0
		for _, coord := range route.Stops {
			tile := b.tileOn(def, def.Hex(coord))
			value += testStopValue(def, b, route.Train, tile.Revenue)
		}
		helped := route.Pullman || route.Skips != "" || len(b.Bonuses)+len(b.Powers) > 0
		if value != route.Value && !helped {
			t.Errorf("%v is worth %d, not %d", route.Stops, value, route.Value)
		}
		ends := 0
		times := map[string]int{}
		for _, s := range route.Track {
			tile := b.tileOn(def, def.Hex(s.Hex))
			if s.From != Stop && s.To != Stop {
				times[s.Hex] += 2
			} else {
				times[s.Hex]++
			}
			if times[s.Hex] > 2 {
				t.Errorf("%v uses %s twice", route.Stops, s.Hex)
			}
			if s.From == Stop || s.To == Stop {
				ends++
				if !slices.Contains(slices.Concat(tile.Edges, tile.Second), max(s.From, s.To)) {
					t.Errorf("no track for %+v", s)
				}
			} else if s.Hex != route.Skips && !slices.Contains(tile.Paths, [2]int{s.From, s.To}) && !slices.Contains(tile.Paths, [2]int{s.To, s.From}) {
				t.Errorf("no track for %+v", s)
			}
			for _, e := range []int{s.From, s.To} {
				if e != Stop {
					crossed[min(s.Hex+def.neighbor(s.Hex, e), def.neighbor(s.Hex, e)+s.Hex)]++
				}
			}
		}
		if len(route.Stops) > 0 && ends != 2*(len(route.Stops)-1) {
			t.Errorf("%v has %d track ends", route.Stops, ends)
		}
	}
	for side, times := range crossed {
		if times != 2 { // once from each hex
			t.Errorf("side %s drawn %d times", side, times)
		}
	}
}

// TestRoutesOnWorstMap gives every hex the best-connected brown tile, more
// than the game has, and leaves all cities open.
func TestRoutesOnWorstMap(t *testing.T) {
	def := *For("1889 Shikkoku")
	def.Tiles = slices.Clone(def.Tiles)
	for i := range def.Tiles {
		def.Tiles[i].Count = 99
	}
	for seed := range 2 {
		b := randomBoard(rand.New(rand.NewSource(int64(seed))), &def, []string{"brown"}, 0)
		for _, fleet := range [][]string{{"6", "6"}, {"D", "D"}} {
			b.Trains["TR"], b.Newest = fleet, "D"
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			start := time.Now()
			got := b.BestRoutes(ctx, &def, "TR", map[string]bool{"TR": true})
			cancel()
			t.Logf("seed %d %v: %d in %v, proven %v", seed, fleet, got.Total, time.Since(start), got.Proven)
			if took := time.Since(start); took > 4*time.Second || got.Total == 0 {
				t.Errorf("took %v for %d", took, got.Total)
			}
			checkRoutes(t, b, &def, got)
		}
	}
}

// TestRouteUsesEachHexOnce: the only way on from Matsuyama to Niihama crosses
// F5 twice, on separate track.
func TestRouteUsesEachHexOnce(t *testing.T) {
	def := &Def{
		Hexes: []Hex{
			{Coord: "F3", Tile: Tile{Kind: "city", Revenue: "20", Slots: 1, Edges: []int{0}}},
			{Coord: "F5", Tile: Tile{Paths: [][2]int{{3, 0}, {5, 4}}}},
			{Coord: "F7", Tile: Tile{Paths: [][2]int{{3, 4}}}},
			{Coord: "G6", Tile: Tile{Paths: [][2]int{{1, 2}}}},
			{Coord: "G4", Tile: Tile{Kind: "city", Revenue: "20", Slots: 1, Edges: []int{1}}},
		},
		Homes:  map[string]string{"IR": "F3"},
		Trains: For("1889 Shikkoku").Trains,
	}
	b := New()
	b.Trains["IR"], b.Newest = []string{"D"}, "D"
	if got := b.BestRoutes(context.Background(), def, "IR", everyone); got.Total != 0 {
		t.Errorf("got %+v, want no route", got)
	}
	def.Hexes[1].Tile.Paths = [][2]int{{3, 4}} // straight across once
	if got := b.BestRoutes(context.Background(), def, "IR", everyone); got.Total != 40 {
		t.Errorf("got %+v, want 40", got)
	}
}
