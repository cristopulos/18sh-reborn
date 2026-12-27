package board

import (
	"context"
	"math/bits"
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
		if left[tile.ID] == 0 {
			left[tile.ID] = 99 // unlimited
		}
	}
	for range 3 {
		for _, i := range r.Perm(len(def.Hexes)) {
			hex := &def.Hexes[i]
			if hex.Tile.Color == "gray" || hex.Tile.Color == "red" || hex.Tile.Color == "blue" {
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
	if _, ok := def.Homes["AR"]; !ok {
		companies = companies[:0]
		for name, home := range def.Homes {
			if home != "" {
				companies = append(companies, name)
			}
		}
		slices.Sort(companies)
	}
	for range stations {
		hex := &def.Hexes[r.Intn(len(def.Hexes))]
		if hex.Tile.Kind == "city" && len(companies) > 0 {
			_ = b.setToken(def, hex, companies[r.Intn(len(companies))], true, 0, nil)
		}
	}
	return b
}

// stopsOf lists a tile's stops without using the solver's helpers.
func stopsOf(tile Tile) []TileStop {
	return append([]TileStop{{Kind: tile.Kind, Revenue: tile.Revenue, Slots: tile.Slots, Edges: tile.Edges, Narrow: tile.Narrow, Dual: tile.Dual, Group: tile.Group}}, tile.More...)
}

func stopKey(coord string, slot int) string {
	if slot == 0 {
		return coord
	}
	return coord + "/" + strconv.Itoa(slot+1)
}

func hasExit(tile Tile, edge int) bool {
	for _, st := range stopsOf(tile) {
		if slices.Contains(st.Edges, edge) {
			return true
		}
	}
	return slices.ContainsFunc(tile.Paths, func(p [2]int) bool { return p[0] == edge || p[1] == edge })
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

// testStopInfo is a visited stop as the brute force sees it, without the
// solver's helpers.
type testStopInfo struct {
	coord        string
	slot         int
	kind         string
	revenue      string
	extra        int
	station      bool
	east, west   bool
	ew           int
	double, port bool
}

type testLinkInfo struct {
	edges int
	gauge uint8
}

func testEdgeGauge(tile Tile, slot, edge int) uint8 {
	st := stopsOf(tile)[slot]
	if slices.Contains(st.Narrow, edge) {
		return gaugeNarrow
	}
	if slices.Contains(st.Dual, edge) {
		return gaugeDual
	}
	return gaugeBroad
}

func testPathGauge(tile Tile, a, b int) uint8 {
	pair := func(p [2]int) bool { return p[0] == a && p[1] == b || p[0] == b && p[1] == a }
	for _, p := range tile.NarrowPaths {
		if pair(p) {
			return gaugeNarrow
		}
	}
	for _, p := range tile.DualPaths {
		if pair(p) {
			return gaugeDual
		}
	}
	return gaugeBroad
}

// testGaugeKind turns accumulated gauge bits into one gauge, or 0 when broad
// and narrow tracks meet away from a stop.
func testGaugeKind(g uint8) uint8 {
	broad, narrow := g&gaugeBroad != 0, g&gaugeNarrow != 0
	if broad && narrow {
		return 0
	}
	if narrow {
		return gaugeNarrow
	}
	if broad {
		return gaugeBroad
	}
	return gaugeDual
}

// specialRoutes reports whether a map has rules the older maps lack: 1846's
// east-west bonus and a/b trains, or 1849's distance and gauges.
func specialRoutes(def *Def) bool {
	if def.EdgeCost {
		return true
	}
	return slices.ContainsFunc(def.Hexes, func(h Hex) bool { return h.EW > 0 })
}

// testRouteBase values a route under 1846/1849 rules on its own, checking
// gauge, distance, ports, paid stops and east-west.
func testRouteBase(b *Board, def *Def, train Train, w struct {
	sides         map[string]bool
	values, track [4]int
	stops         int
	places        []string
	skipped       bool
	infos         []testStopInfo
	links         []testLinkInfo
	linkGauge     uint8
	linkEdges     int
}) (int, bool) {
	step := testValueStep(def, b.Newest, train.Name)
	if def.EdgeCost {
		dist := 0
		for _, l := range w.links {
			kind := testGaugeKind(l.gauge)
			if kind == 0 {
				return 0, false
			}
			if train.NoNarrow && kind == gaugeNarrow {
				return 0, false
			}
			e := l.edges
			if train.Double == "broad" && kind == gaugeBroad || train.Double == "narrow" && kind == gaugeNarrow {
				e *= 2
			}
			dist += e
		}
		if train.Distance > 0 && dist > train.Distance {
			return 0, false
		}
		hasPort := false
		for _, inf := range w.infos {
			if inf.port {
				hasPort = true
			}
		}
		if hasPort && len(w.infos) < 3 {
			return 0, false
		}
	}
	stopValue := func(inf testStopInfo) int {
		base := testStopValue(def, b, train.Name, inf.revenue)
		if train.DoubleStops && inf.double {
			return base*2 + inf.extra
		}
		return base + inf.extra
	}
	if train.Pay > 0 {
		n := len(w.infos)
		if train.Visit > 0 && n > train.Visit {
			return 0, false
		}
		best := -1
		for mask := 1; mask < 1<<n; mask++ {
			if bits.OnesCount(uint(mask)) > train.Pay {
				continue
			}
			own, east, west := false, false, false
			val, ew := 0, 0
			for bit := 0; bit < n; bit++ {
				if mask&(1<<bit) == 0 {
					continue
				}
				inf := w.infos[bit]
				val += stopValue(inf)
				if inf.station {
					own = true
				}
				if inf.east && !east {
					east = true
					ew += inf.ew
				}
				if inf.west && !west {
					west = true
					ew += inf.ew
				}
			}
			if !own {
				continue
			}
			if east && west {
				val += ew
			}
			best = max(best, val)
		}
		if best < 0 {
			return 0, false
		}
		return best + w.track[step], true
	}
	val := w.track[step]
	east, west := false, false
	ew := 0
	for _, inf := range w.infos {
		val += stopValue(inf)
		if inf.east && !east {
			east = true
			ew += inf.ew
		}
		if inf.west && !west {
			west = true
			ew += inf.ew
		}
	}
	if east && west {
		val += ew
	}
	return val, true
}

// bruteForce tries every combination of every route, walking hex by hex
// without the solver's shortcuts. All companies are taken to have their homes.
func testClosed(def *Def, coord string, edge int) bool {
	if h := def.Hex(coord); h != nil && slices.Contains(h.Closed, edge) {
		return true
	}
	if h := def.Hex(def.neighbor(coord, edge)); h != nil && slices.Contains(h.Closed, (edge+3)%6) {
		return true
	}
	return false
}

func bruteForce(b *Board, def *Def, company string, powers ...string) int {
	type walk struct {
		sides     map[string]bool
		values    [4]int // stop revenue by off-board phase step
		track     [4]int // bonuses earned on plain track between stops
		stops     int
		places    []string // hexes that count, not a skipped one
		skipped   bool
		infos     []testStopInfo
		links     []testLinkInfo
		linkGauge uint8
		linkEdges int
	}
	side := func(coord string, edge int) string {
		return min(coord+" "+def.neighbor(coord, edge), def.neighbor(coord, edge)+" "+coord)
	}
	tokens := func(coord string) (sum int) {
		newest := Train{}
		for _, t := range def.Trains {
			if t.Name == b.Newest {
				newest = t
			}
		}
		if newest.EndsBonuses {
			return 0
		}
		area := coord
		if h := def.Hex(coord); h != nil {
			area = h.area()
		}
		for key, bonuses := range b.Bonuses {
			if key != area {
				if h := def.Hex(key); h == nil || h.area() != area {
					continue
				}
			}
			for _, bonus := range bonuses {
				if bonus.Company == "" || bonus.Company == company {
					if bonus.Value == "10/20" {
						sum += 10
						if slices.Contains([]string{"5", "6", "7", "8"}, b.Newest) {
							sum += 10
						}
					} else {
						v, _ := strconv.Atoi(bonus.Value)
						sum += v
					}
				}
			}
		}
		return sum
	}
	canSkip := slices.Contains(powers, UnionSwitch)

	var all []walk
	var from func(coord string, slot int, w walk, visited []string, own bool)
	var move func(at string, edge int, w walk, visited []string, own bool)
	from = func(coord string, slot int, w walk, visited []string, own bool) {
		tile := b.tileOn(def, def.Hex(coord))
		st := stopsOf(tile)[slot]
		if len(w.infos) > 0 {
			w.links = append(slices.Clone(w.links), testLinkInfo{w.linkEdges, w.linkGauge})
		}
		w.linkGauge, w.linkEdges = 0, 0
		edges, slots, stations := st.Edges, st.Slots, slices.Clone(b.Tokens[stopKey(coord, slot)])
		if slot == 0 && len(tile.More) == 0 {
			for n := 1; n < 8; n++ {
				stations = append(stations, b.Tokens[stopKey(coord, n)]...)
			}
		}
		if st.Kind == "city" && slots == 0 {
			slots = 1
		}
		for name, home := range def.Homes {
			if home == coord && b.homeStop(def, name) == slot {
				stations = append(stations, name)
			}
		}
		mine := st.Kind == "city" && slices.Contains(stations, company)
		extra := tokens(coord)
		if tile.Label == "C.T." && !mine {
			extra -= 10
		}
		hex := def.Hex(coord)
		info := testStopInfo{coord: coord, slot: slot, kind: st.Kind, revenue: st.Revenue, extra: extra, station: mine}
		if hex != nil {
			info.east, info.west, info.ew = hex.Group == "E", tile.Label == "W", hex.EW
			info.double, info.port = hex.Double, hex.Port
		}
		w.infos = append(slices.Clone(w.infos), info)
		addWalkValues(&w.values, st.Revenue, extra)
		w.stops++
		w.places = append(slices.Clone(w.places), coord)
		own = own || mine
		if w.stops > 1 && own {
			all = append(all, w)
		}
		if w.stops > 1 && (st.Kind == "offboard" || st.Kind == "city" && !mine && len(stations) >= slots) {
			return
		}
		for _, edge := range edges {
			next := w
			next.linkGauge = testEdgeGauge(tile, slot, edge)
			next.linkEdges = 0
			move(coord, edge, next, visited, own)
		}
	}
	move = func(at string, edge int, w walk, visited []string, own bool) {
		if testClosed(def, at, edge) {
			return
		}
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
		w.linkEdges++
		there := b.tileOn(def, hex)
		matched := false
		for i, st := range stopsOf(there) {
			if !slices.Contains(st.Edges, in) {
				continue
			}
			matched = true
			inside := w
			inside.linkGauge |= testEdgeGauge(there, i, in)
			from(next, i, inside, visited, own)
			if canSkip && !w.skipped && st.Kind != "offboard" {
				past := w
				past.skipped = true
				for _, out := range st.Edges {
					if out != in {
						move(next, out, past, visited, own)
					}
				}
			}
		}
		if !matched {
			w.places = append(slices.Clone(w.places), next)
			extra := tokens(next)
			if there.Label == "R.J." {
				extra += 10
			}
			addWalkValues(&w.values, "", extra)
			addWalkValues(&w.track, "", extra)
			for _, p := range there.Paths {
				if p[0] == in {
					goOn := w
					goOn.linkGauge |= testPathGauge(there, p[0], p[1])
					move(next, p[1], goOn, visited, own)
				}
				if p[1] == in {
					goOn := w
					goOn.linkGauge |= testPathGauge(there, p[0], p[1])
					move(next, p[0], goOn, visited, own)
				}
			}
		}
	}
	for _, hex := range def.Hexes {
		tile := b.tileOn(def, &hex)
		for slot, st := range stopsOf(tile) {
			if len(st.Edges) > 0 {
				from(hex.Coord, slot, walk{}, place(def, &hex), false)
			}
		}
	}

	trains := b.Running(def, company)
	best := 0
	// helps left: Pullman, Union Switch, Great Northern, Double Heading, Mail
	special := specialRoutes(def)
	var assign func(i int, used map[string]bool, total, south int, left [5]bool)
	assign = func(i int, used map[string]bool, total, south int, left [5]bool) {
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
			if !def.EdgeCost && w.stops > trains[i].reach() {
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
			base := 0
			if special {
				v, ok := testRouteBase(b, def, trains[i], w)
				if !ok {
					continue
				}
				base = v
			} else {
				base = w.values[testValueStep(def, b.Newest, trains[i].Name)]
			}
			for _, pullman := range []bool{false, true} {
				for _, line := range []bool{false, true} {
					if pullman && !left[0] || line && (!left[2] || north == 0) {
						continue
					}
					for _, mail := range []bool{false, true} {
						if mail && !left[4] {
							continue
						}
						value, rest := base, after
						if pullman {
							value += 20 * w.stops
							rest[0] = false
						}
						if line {
							value += north
							rest[2] = false
						}
						if mail {
							value += 10 * w.stops
							rest[4] = false
						}
						assign(i+1, together, total+value, ends, rest)
					}
				}
			}
		}
	}
	assign(0, nil, 0, 0, [5]bool{slices.Contains(b.Trains[company], "P"), canSkip, slices.Contains(powers, GreatNorthern), slices.Contains(powers, DoubleHeading), slices.Contains(powers, MailContract)})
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
		helped := route.Pullman || route.Skips != "" || len(b.Bonuses)+len(b.Powers) > 0 || specialRoutes(def)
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
				if !hasExit(tile, max(s.From, s.To)) {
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
