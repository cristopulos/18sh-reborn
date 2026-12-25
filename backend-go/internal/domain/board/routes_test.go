package board

import (
	"context"
	"math/rand"
	"slices"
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
						next := def.Hex(neighbor(hex.Coord, e))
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
			_ = b.setToken(def, hex, companies[r.Intn(7)], true)
		}
	}
	return b
}

func hasExit(tile Tile, edge int) bool {
	return slices.Contains(tile.Edges, edge) || slices.ContainsFunc(tile.Paths, func(p [2]int) bool { return p[0] == edge || p[1] == edge })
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

// bruteForce tries every combination of every route, walking hex by hex
// without the solver's shortcuts.
func bruteForce(b *Board, def *Def, company string) int {
	type walk struct {
		sides map[string]bool
		value int
		stops int
	}
	side := func(coord string, edge int) string {
		return min(coord+" "+neighbor(coord, edge), neighbor(coord, edge)+" "+coord)
	}
	var all []walk
	var from func(coord string, w walk, visited []string, own bool)
	from = func(coord string, w walk, visited []string, own bool) {
		tile := b.tileOn(def, def.Hex(coord))
		stations := slices.Clone(b.Tokens[coord])
		for name, home := range def.Homes {
			if home == coord {
				stations = append(stations, name)
			}
		}
		mine := tile.Kind == "city" && slices.Contains(stations, company)
		w.value += b.value(def, tile)
		w.stops++
		own = own || mine
		if w.stops > 1 && own {
			all = append(all, w)
		}
		if w.stops > 1 && (tile.Kind == "offboard" || tile.Kind == "city" && !mine && len(stations) >= tile.Slots) {
			return
		}
		var move func(at string, edge int, sides map[string]bool, visited []string)
		move = func(at string, edge int, sides map[string]bool, visited []string) {
			next, in, key := neighbor(at, edge), (edge+3)%6, side(at, edge)
			hex := def.Hex(next)
			if hex == nil || slices.Contains(visited, next) {
				return
			}
			visited = append(slices.Clone(visited), next)
			crossed := map[string]bool{key: true}
			for k := range sides {
				crossed[k] = true
			}
			there := b.tileOn(def, hex)
			if slices.Contains(there.Edges, in) {
				from(next, walk{crossed, w.value, w.stops}, visited, own)
			}
			for _, p := range there.Paths {
				if p[0] == in {
					move(next, p[1], crossed, visited)
				}
				if p[1] == in {
					move(next, p[0], crossed, visited)
				}
			}
		}
		for _, edge := range tile.Edges {
			move(coord, edge, w.sides, visited)
		}
	}
	for _, hex := range def.Hexes {
		if len(b.tileOn(def, &hex).Edges) > 0 {
			from(hex.Coord, walk{}, []string{hex.Coord}, false)
		}
	}

	trains := b.Running(def, company)
	best := 0
	var assign func(i int, used map[string]bool, total int)
	assign = func(i int, used map[string]bool, total int) {
		best = max(best, total)
		if i == len(trains) {
			return
		}
		assign(i+1, used, total)
	next:
		for _, w := range all {
			if w.stops > trains[i].reach() {
				continue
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
			assign(i+1, together, total+w.value)
		}
	}
	assign(0, nil, 0)
	return best
}

func TestRoutesMatchBruteForce(t *testing.T) {
	def := For("1889 Shikkoku")
	fleets := [][]string{{"2", "2", "2"}, {"2", "3", "3"}, {"4", "3"}, {"5", "5"}, {"6", "5"}, {"D"}, {"6", "D"}}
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
			value += b.value(def, b.tileOn(def, def.Hex(coord)))
		}
		if value != route.Value {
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
				if !slices.Contains(tile.Edges, max(s.From, s.To)) {
					t.Errorf("no track for %+v", s)
				}
			} else if !slices.Contains(tile.Paths, [2]int{s.From, s.To}) && !slices.Contains(tile.Paths, [2]int{s.To, s.From}) {
				t.Errorf("no track for %+v", s)
			}
			for _, e := range []int{s.From, s.To} {
				if e != Stop {
					crossed[min(s.Hex+neighbor(s.Hex, e), neighbor(s.Hex, e)+s.Hex)]++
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
