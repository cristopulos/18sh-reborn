package board

import (
	"context"
	"math"
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Segment is a piece of a route on one hex, between two edges or between an
// edge and the stop (Stop).
type Segment struct {
	Hex  string `json:"hex"`
	From int    `json:"from"`
	To   int    `json:"to"`
}

// Stop stands for the hex's stop at either end of a Segment.
const Stop = -1

// joinEnd stands for stop slot of a tile at the end of a Segment that joins two
// stops inside one hex (1860).
func joinEnd(slot int) int { return -10 - slot }

// Route is one train's run.
type Route struct {
	Train string    `json:"train"`
	Value int       `json:"value"`
	Stops []string  `json:"stops"` // hexes in running order; empty when the train cannot run
	Track []Segment `json:"track"`
	// Passed lists the small stations and halts an 1860 train does not call at.
	Passed []string `json:"passed,omitempty"`
	// Pullman, Skips and Extra tell what helped the train: the Pullman car, a
	// city it passed (Union Switch) and a stop beyond its limit (Double Heading).
	Subsidy int    `json:"subsidy,omitempty"` // 1862 local or 1860 halt subsidy, paid to the treasury
	Pullman bool   `json:"pullman,omitempty"`
	Skips   string `json:"skips,omitempty"`
	Extra   bool   `json:"extra,omitempty"`
	Mail    bool   `json:"mail,omitempty"`
}

// Routes is a company's income from running all its trains. Proven is false
// when time ran out before every combination was ruled out.
type Routes struct {
	Company string `json:"company"`
	Total   int    `json:"total"`
	// Revenue and Subsidy split the total in 1860 and 1862: revenue is paid as
	// dividend, subsidy goes to the treasury. Left zero by the other games.
	Revenue int `json:"revenue,omitempty"`
	Subsidy int `json:"subsidy,omitempty"`
	// Leased marks an insolvent 1860 company's run with a leased train; its
	// revenue has to stay in the treasury.
	Leased bool    `json:"leased,omitempty"`
	Proven bool    `json:"proven"`
	Routes []Route `json:"routes"`
}

// BestRoutes finds the most valuable runs for a company's trains. Every route
// joins two or more different stops and includes one of the company's
// stations. A route uses each hex once; different routes may share a hex but
// no track, which means no hex side is crossed twice.
// Cities full of other companies' stations can only be the end of a route.
// Companies outside floated have no home station yet.
// Powers are the company's private companies among Def.Powers.
func (b *Board) BestRoutes(ctx context.Context, def *Def, company string, floated map[string]bool, powers ...string) Routes {
	if def.JointRoutes {
		return b.BestJointRoutes(ctx, def, company, floated, powers...)
	}
	if def.HaltRoutes {
		return b.bestHaltRoutes(ctx, def, company, floated)
	}
	trains := b.Running(def, company)
	slices.SortStableFunc(trains, func(x, y Train) int { return y.reach() - x.reach() })
	result := Routes{Company: company, Proven: true, Routes: []Route{}}
	if len(trains) == 0 {
		return result
	}
	n, complete := b.network(ctx, def, company, floated)
	result.Proven = complete

	plans := b.plans(def, company, trains, powers)
	searches := map[searchKey]*search{}
	for i, plan := range plans {
		if i > 0 && ctx.Err() != nil {
			result.Proven = false
			break
		}
		runCtx, cancel := ctx, context.CancelFunc(func() {})
		if end, ok := ctx.Deadline(); ok {
			runCtx, cancel = context.WithTimeout(ctx, time.Until(end)/time.Duration(len(plans)-i))
		}
		for k := range plan {
			t := &plan[k]
			key := t.help
			key.extra = false // the stop limit is not part of the network
			sk := searchKey{help: key, step: b.valueStep(def, t.Train), pay: t.Pay,
				double: t.Double, noNarrow: t.NoNarrow, doubleStops: t.DoubleStops}
			if searches[sk] == nil {
				helped, whole := n.withStep(sk.step).with(key)
				result.Proven = result.Proven && whole
				searches[sk] = &search{network: helped, line: key.northern, edgeCost: def.EdgeCost,
					pay: t.Pay, double: t.Double, noNarrow: t.NoNarrow, doubleStops: t.DoubleStops, contract: key.mail,
					portMin: def.PortMinStops}
				searches[sk].prepare(min(trains[0].reach(), len(n.stops)) + 1)
			}
			t.search = searches[sk]
			t.search.ctx = runCtx
		}
		picked, proven := best(plan, result.Total)
		cancel()
		result.Proven = result.Proven && proven
		if picked != nil {
			result.Routes, result.Total = plan.routes(picked), 0
			for _, route := range result.Routes {
				result.Total += route.Value
			}
		}
	}
	if len(result.Routes) == 0 { // nothing can run
		for _, train := range trains {
			result.Routes = append(result.Routes, Route{Train: train.Name, Stops: []string{}, Track: []Segment{}})
		}
	}
	return result
}

// help is what a train gets besides its own ability.
type help struct {
	pullman  bool // 20 more for each stop
	skip     bool // may pass one city as if it were plain track
	northern bool // earns the Great Northern bonus
	extra    bool // one more stop
	mail     bool // Mail Contract: 10 more for each visited stop
}

// searchKey shares one search between trains with the same helps and the same
// off-board value step.
type searchKey struct {
	help
	step        int
	pay         int
	double      string
	noNarrow    bool
	doubleStops bool
}

// runner is a train with its help and the search for its routes.
type runner struct {
	Train
	help
	*search
}

func (t runner) limit() int {
	if t.extra {
		return t.reach() + 1
	}
	return t.reach()
}

func (t runner) like(o runner) bool { return t.limit() == o.limit() && t.search == o.search }

type plan []runner

// plans lists the ways to share out the helps. Each goes to one train.
func (b *Board) plans(def *Def, company string, trains []Train, powers []string) []plan {
	first := plan{}
	for _, train := range trains {
		first = append(first, runner{Train: train})
	}
	plans := []plan{first}
	share := func(give func(*runner) bool) {
		var next []plan
		for _, p := range plans {
			given := false
			for i := range p {
				if i > 0 && p[i].Train.Name == p[i-1].Train.Name && p[i].help == p[i-1].help {
					continue // the same as giving it to the train before
				}
				with := slices.Clone(p)
				if give(&with[i]) {
					next = append(next, with)
					given = true
				}
			}
			if !given {
				next = append(next, p)
			}
		}
		plans = next
	}
	if slices.ContainsFunc(b.Trains[company], func(name string) bool { i := def.train(name); return i >= 0 && def.Trains[i].Car }) {
		share(func(t *runner) bool { t.pullman = true; return true })
	}
	if slices.Contains(powers, UnionSwitch) {
		share(func(t *runner) bool { t.skip = true; return true })
	}
	if slices.Contains(powers, GreatNorthern) {
		share(func(t *runner) bool { t.northern = true; return true })
	}
	if slices.Contains(powers, DoubleHeading) {
		share(func(t *runner) bool { t.extra = t.Rusts != ""; return t.extra })
	}
	if slices.Contains(powers, MailContract) {
		share(func(t *runner) bool { t.mail = true; return true })
	}
	for _, p := range plans {
		slices.SortStableFunc(p, func(x, y runner) int { return y.limit() - x.limit() })
	}
	return plans
}

func (p plan) routes(picked []run) []Route {
	for i := range picked { // among equal trains, the best run comes first
		for j := i; j > 0 && p[j].like(p[j-1]) && picked[j].value > picked[j-1].value; j-- {
			picked[j], picked[j-1] = picked[j-1], picked[j]
		}
	}
	routes := []Route{}
	for i, t := range p {
		route := Route{Train: t.Name, Stops: []string{}, Track: []Segment{}}
		if run := picked[i]; run.stops > 0 {
			route.Value, route.Pullman, route.Extra, route.Mail = run.value, t.pullman, !t.mail && run.stops > t.reach(), t.mail
			route.Stops, route.Track, route.Skips = t.trace(run)
		}
		routes = append(routes, route)
	}
	return routes
}

// sides is a set of hex sides; a map has at most 320 inner ones.
type sides [5]uint64

func (s *sides) set(i int) { s[i/64] |= 1 << (i % 64) }

func (s sides) or(o *sides) sides {
	for i := range s {
		s[i] |= o[i]
	}
	return s
}

func (s *sides) meets(o *sides) bool {
	return s[0]&o[0]|s[1]&o[1]|s[2]&o[2]|s[3]&o[3]|s[4]&o[4] != 0
}

// hexes is a set of positions in Def.Hexes, at most 128.
type hexes [2]uint64

func (h hexes) or(o hexes) hexes      { return hexes{h[0] | o[0], h[1] | o[1]} }
func (h hexes) without(o hexes) hexes { return hexes{h[0] &^ o[0], h[1] &^ o[1]} }
func (h hexes) meets(o hexes) bool    { return h[0]&o[0]|h[1]&o[1] != 0 }

// link is track joining two stops without passing another.
type link struct {
	to    int
	used  sides
	exit  sides // the first of used
	hexes hexes // all but the one it starts from
	trail *trail
	value int   // earned on the way, not counting the stop
	marks marks // places passed on the way
	edges int   // hex borders crossed
	gauge uint8 // broad, narrow or dual
	// A link through a skipped city is made of two others.
	parts   *[2]link
	skipped hexes
}

const (
	gaugeBroad  uint8 = 1
	gaugeNarrow uint8 = 2
	gaugeDual   uint8 = 4
)

func combineGauge(a, b uint8) uint8 { return a | b }

// classifyGauge turns the gauges of a link's paths into one gauge, or 0 if the
// link mixes broad and narrow track (which no train may use).
func classifyGauge(g uint8) uint8 {
	hasBroad := g&gaugeBroad != 0
	hasNarrow := g&gaugeNarrow != 0
	if hasBroad && hasNarrow {
		return 0
	}
	if hasNarrow {
		return gaugeNarrow
	}
	if hasBroad {
		return gaugeBroad
	}
	return gaugeDual
}

func (l *link) track() []Segment {
	if l.parts == nil {
		return l.trail.track()
	}
	in, out := l.parts[0].track(), l.parts[1].track()
	last := len(in) - 1
	in[last].To = out[0].To // straight through the city
	return append(in, out[1:]...)
}

// marks notes places that matter for more than their value: the Great Northern
// stops, one bit each, Mexico, east and west ends and a port.
type marks uint8

const (
	mexico  marks = 1 << 7
	eastEnd marks = 1 << 4
	westEnd marks = 1 << 5
	portEnd marks = 1 << 6
)

// ewBonus is the 1846 east-west bonus for a set of stops.
func ewBonus(m marks, east, west int) int {
	if m&eastEnd != 0 && m&westEnd != 0 {
		return east + west
	}
	return 0
}

func marksOf(def *Def, hex *Hex) marks {
	var m marks
	if hex.Group == "E" {
		m |= eastEnd
	}
	if hex.Tile.Label == "W" {
		m |= westEnd
	}
	if hex.Port {
		m |= portEnd
	}
	if _, ok := def.LimitedGroups[hex.Group]; ok {
		m |= mexico
	}
	if slices.Contains(def.Powers, GreatNorthern) {
		if i := slices.Index(northern, hex.Coord); i >= 0 {
			m |= 1 << i
		}
	}
	return m
}

// northernBonus is the Great Northern's income from a run.
func (m marks) northernBonus() int {
	switch {
	case m&15 == 15:
		return 60
	case m&3 == 3:
		return 30
	}
	return 0
}

// trail is the track of a link, last segment first.
type trail struct {
	Segment
	before *trail
}

func (t *trail) track() []Segment {
	var track []Segment
	for ; t != nil; t = t.before {
		track = append(track, t.Segment)
	}
	slices.Reverse(track)
	return track
}

type stop struct {
	hex     string
	slot    int // which stop of the tile
	bit     hexes
	value   int
	revenue string // printed revenue, step-varying for offboard stops
	extra   int    // bonuses and other step-independent additions
	through bool   // trains of the company may pass
	city    bool   // or small city, which Union Switch may skip
	station bool   // holds one of the company's stations
	east    bool   // 1846 east end
	west    bool   // 1846 west end
	ew      int    // number printed at a 1846 east or west end
	double  bool   // 1849 E-train doubles this stop
	// 1862 stops: offboards have a group and a colour; towns are not endpoints.
	groups []string
	town   bool
	off    bool // offboard
	red    bool
	blue   bool
	home   bool
	marks  marks
	links  []link
}

type network struct {
	stops    []stop
	stations []int // stops with the company's stations
	mexico   sides // the ways into Mexico
	step     int   // offboard step the stop values were built for
}

// withStep returns a copy of the network with stop values for an offboard step.
func (n *network) withStep(step int) *network {
	if step == n.step {
		return n
	}
	c := *n
	c.step = step
	c.stops = slices.Clone(n.stops)
	for i := range c.stops {
		c.stops[i].value = valueAt(c.stops[i].revenue, step) + c.stops[i].extra
	}
	return &c
}

// with adapts the network to a train's help. It reports false when it had to
// leave out some links.
func (n *network) with(h help) (*network, bool) {
	c := *n
	c.stops = slices.Clone(n.stops)
	links := 0
	for i := range c.stops {
		s := &c.stops[i]
		s.links = slices.Clone(s.links)
		if h.pullman {
			s.extra += 20
			s.value += 20
		}
		if !h.skip {
			continue
		}
		for _, in := range n.stops[i].links {
			if !n.stops[in.to].city {
				continue
			}
			skipped := n.stops[in.to].bit
			way := in.hexes.without(skipped)
			for _, out := range n.stops[in.to].links {
				if out.to == i || out.hexes.meets(way) || out.hexes.meets(s.bit) || out.used.meets(&in.used) {
					continue
				}
				if links++; links > maxLinks {
					return &c, false
				}
				s.links = append(s.links, link{to: out.to, used: in.used.or(&out.used), exit: in.exit, hexes: way.or(out.hexes),
					value: in.value + out.value, marks: in.marks | out.marks, edges: in.edges + out.edges, gauge: in.gauge,
					parts: &[2]link{in, out}, skipped: skipped})
			}
		}
	}
	return &c, true
}

func edgeGauge(tile Tile, slot, edge int) uint8 {
	st := tile.Stops()[slot]
	if slices.Contains(st.Narrow, edge) {
		return gaugeNarrow
	}
	if slices.Contains(st.Dual, edge) {
		return gaugeDual
	}
	return gaugeBroad
}

func samePath(a, b [2]int) bool {
	return a[0] == b[0] && a[1] == b[1] || a[0] == b[1] && a[1] == b[0]
}

func pathGauge(tile Tile, p [2]int) uint8 {
	for _, q := range tile.NarrowPaths {
		if samePath(p, q) {
			return gaugeNarrow
		}
	}
	for _, q := range tile.DualPaths {
		if samePath(p, q) {
			return gaugeDual
		}
	}
	return gaugeBroad
}

// tileOn is the tile showing on a hex, turned as it lies.
func (b *Board) tileOn(def *Def, hex *Hex) Tile {
	if hex.Tile.Color == "red" && b.Values[hex.area()] != "" {
		tile := hex.Tile
		tile.Revenue = b.Values[hex.area()]
		return tile
	}
	placed, ok := b.Tiles[hex.Coord]
	if !ok {
		return hex.Tile
	}
	tile := def.Tile(placed.Tile)
	if tile == nil {
		return hex.Tile
	}
	turned := *tile
	turn := func(edges []int) []int {
		if edges == nil {
			return nil
		}
		all := make([]int, len(edges))
		for i, e := range edges {
			all[i] = (e + placed.Rot) % 6
		}
		return all
	}
	turnPaths := func(paths [][2]int) [][2]int {
		if paths == nil {
			return nil
		}
		all := make([][2]int, len(paths))
		for i, p := range paths {
			all[i] = [2]int{(p[0] + placed.Rot) % 6, (p[1] + placed.Rot) % 6}
		}
		return all
	}
	turned.Edges = turn(tile.Edges)
	turned.Narrow = turn(tile.Narrow)
	turned.Dual = turn(tile.Dual)
	turned.More = make([]TileStop, len(tile.More))
	for i, stop := range tile.More {
		stop.Edges = turn(stop.Edges)
		stop.Narrow = turn(stop.Narrow)
		stop.Dual = turn(stop.Dual)
		turned.More[i] = stop
	}
	turned.Paths = turnPaths(tile.Paths)
	turned.NarrowPaths = turnPaths(tile.NarrowPaths)
	turned.DualPaths = turnPaths(tile.DualPaths)
	return turned
}

// steps are the changes in letter and number across each edge.
var (
	flatSteps   = [6][2]int{{0, 2}, {-1, 1}, {-1, -1}, {0, -2}, {1, -1}, {1, 1}}
	pointySteps = [6][2]int{{1, -1}, {0, -2}, {-1, -1}, {-1, 1}, {0, 2}, {1, 1}}
	// swappedFlatSteps are the flat steps with numbers on the x axis and
	// letters on the y axis (1849): letter step, number step.
	swappedFlatSteps = [6][2]int{{2, 0}, {1, -1}, {-1, -1}, {-2, 0}, {-1, 1}, {1, 1}}
)

func letterIndex(b byte) int {
	if b >= 'a' && b <= 'z' {
		return -int(b-'a') - 1
	}
	return int(b - 'A')
}

func letterName(i int) byte {
	if i >= 0 {
		return byte('A' + i)
	}
	return byte('a' + (-i - 1))
}

// closed reports whether track cannot cross this edge of the hex.
func (d *Def) closed(coord string, edge int) bool {
	if h := d.Hex(coord); h != nil && slices.Contains(h.Closed, edge) {
		return true
	}
	if h := d.Hex(d.neighbor(coord, edge)); h != nil && slices.Contains(h.Closed, (edge+3)%6) {
		return true
	}
	return false
}

func (d *Def) neighbor(coord string, edge int) string {
	step := flatSteps[edge]
	if d.Pointy {
		step = pointySteps[edge]
	} else if d.SwapAxes {
		step = swappedFlatSteps[edge]
	}
	number, _ := strconv.Atoi(coord[1:])
	return string(letterName(letterIndex(coord[0])+step[0])) + strconv.Itoa(number+step[1])
}

// valueAt reads a stop's revenue at an offboard step.
func valueAt(revenue string, step int) int {
	values := strings.Split(revenue, "/")
	if len(values) > 1 {
		step = min(max(step, 0), len(values)-1)
	} else {
		step = 0
	}
	v, _ := strconv.Atoi(values[step])
	return v
}

// valueStep is the offboard value step a train earns in the current phase.
// When a Diesel is on the table only the Diesel itself counts the last (gray)
// value; the other trains keep the previous phase's value.
func (b *Board) valueStep(def *Def, train Train) int {
	newest := def.Trains[b.newest(def)]
	if newest.Diesel && !train.Diesel {
		return max(0, newest.Step-1)
	}
	return newest.Step
}

// stopExtra is the part of a stop's value that does not depend on the
// offboard phase step.
func (b *Board) stopExtra(def *Def, hex *Hex, tile Tile, company string) int {
	extra := b.bonus(def, hex.Coord, company)
	if tile.Fits == "any" && !slices.Contains(b.Tokens[hex.Coord], company) {
		extra -= 10 // Company Town pays its owner more
	}
	return extra
}

// maxLinks and maxTrails bound the track followed between stops. Only maps
// covered almost entirely in brown and gray junctions come near them.
const (
	maxLinks  = 20_000
	maxTrails = 1_000_000
)

// network finds the stops and the track between them. It reports false
// when it had to leave out the longest detours.
func (b *Board) network(ctx context.Context, def *Def, company string, floated map[string]bool) (*network, bool) {
	step := def.Trains[b.newest(def)].Step
	n := &network{step: step}
	tiles := map[string]Tile{}
	at := map[string]int{} // hex → stop
	bits := map[string]hexes{}
	for i := range def.Hexes {
		hex := &def.Hexes[i]
		tile := b.tileOn(def, hex)
		tiles[hex.Coord] = tile
		place := i
		if hex.Group != "" { // one place: a route cannot use two of its hexes
			place = slices.IndexFunc(def.Hexes, func(h Hex) bool { return h.Group == hex.Group })
		}
		var bit hexes
		bit[place/64] = 1 << (place % 64)
		bits[hex.Coord] = bit
		stops := tile.Stops()
		for slot, st := range stops {
			if st.Kind == "" || len(st.Edges) == 0 {
				continue
			}
			extra := b.stopExtra(def, hex, tile, company)
			var groups []string
			if st.Group != "" {
				groups = append(groups, st.Group)
			}
			s := stop{hex: hex.Coord, slot: slot, bit: bits[hex.Coord], revenue: st.Revenue, extra: extra,
				value: valueAt(st.Revenue, step) + extra, through: st.Kind != "offboard",
				city: st.Kind != "offboard", marks: marksOf(def, hex),
				east: hex.Group == "E", west: tile.Label == "W", ew: hex.EW, double: hex.Double,
				groups: groups, town: st.Kind == "town", off: st.Kind == "offboard",
				red:  st.Kind == "offboard" && hex.Tile.Color == "red",
				blue: st.Kind == "offboard" && hex.Tile.Color == "blue"}
			at[cityKey(hex.Coord, slot)] = len(n.stops)
			if st.Kind == "city" {
				stations := b.stationsOn(hex.Coord, tile, slot)
				for name, h := range def.Homes {
					if h == hex.Coord && b.homeStop(def, name) == slot && b.homeStation(floated, name) {
						stations = append(stations, name)
						if name == company {
							s.home = true
						}
					}
				}
				slots := st.Slots
				if slots == 0 {
					slots = 1
				}
				own := slices.Contains(stations, company)
				s.through = own || len(stations) < slots
				s.station = own
				if own {
					n.stations = append(n.stations, len(n.stops))
				}
			}
			n.stops = append(n.stops, s)
		}
	}

	ids := map[string]int{}
	side := func(coord string, edge int) int {
		if edge > 2 {
			coord, edge = def.neighbor(coord, edge), edge-3
		}
		key := coord + ":" + strconv.Itoa(edge)
		if _, ok := ids[key]; !ok {
			ids[key] = len(ids)
		}
		return ids[key]
	}

	// Follow all track one hex at a time, so short links are found first.
	type end struct {
		from  int
		coord string
		edge  int
		used  sides
		exit  sides
		seen  hexes
		trail *trail
		value int
		marks marks
		edges int
		gauge uint8
	}
	var ends []end
	for from, s := range n.stops {
		tile := tiles[s.hex]
		edges := tile.Stops()[s.slot].Edges
		for _, edge := range edges {
			ends = append(ends, end{from: from, coord: s.hex, edge: edge, seen: s.bit,
				trail: &trail{Segment{s.hex, Stop, edge}, nil}, gauge: edgeGauge(tile, s.slot, edge)})
		}
	}
	links := 0
	for i := 0; i < len(ends); i++ {
		if links >= maxLinks || len(ends) >= maxTrails || i%4096 == 0 && ctx.Err() != nil {
			return n, false
		}
		e := ends[i]
		ends[i].trail = nil
		next, in := def.neighbor(e.coord, e.edge), (e.edge+3)%6
		tile, ok := tiles[next]
		if !ok || e.seen.meets(bits[next]) || def.closed(e.coord, e.edge) {
			continue
		}
		e.seen = e.seen.or(bits[next])
		e.used.set(side(e.coord, e.edge))
		if e.trail.before == nil {
			e.exit = e.used
		}
		matched := false
		for slot, st := range tile.Stops() {
			if !slices.Contains(st.Edges, in) {
				continue
			}
			matched = true
			to, ok := at[cityKey(next, slot)]
			if !ok {
				continue
			}
			g := classifyGauge(combineGauge(e.gauge, edgeGauge(tile, slot, in)))
			if g == 0 {
				continue
			}
			from := &n.stops[e.from]
			from.links = append(from.links, link{to: to, used: e.used, exit: e.exit, hexes: e.seen.without(from.bit),
				trail: &trail{Segment{next, in, Stop}, e.trail}, value: e.value, marks: e.marks,
				edges: e.edges + 1, gauge: g})
			links++
			if n.stops[to].marks&mexico != 0 {
				n.mexico.set(side(e.coord, e.edge))
			}
		}
		if !matched {
			hex := def.Hex(next)
			e.value += tile.Pass + b.bonus(def, next, company)
			e.marks |= marksOf(def, hex)
			for _, p := range tile.Paths {
				for k, a := range p {
					if a == in {
						out := p[1-k]
						g := classifyGauge(combineGauge(e.gauge, pathGauge(tile, p)))
						if g == 0 {
							continue
						}
						ends = append(ends, end{e.from, next, out, e.used, e.exit, e.seen,
							&trail{Segment{next, in, out}, e.trail}, e.value, e.marks, e.edges + 1, g})
					}
				}
			}
		}
	}
	return n, true
}

// paidRun holds the stops visited by an a/b train so its best paid subset can
// be valued.
type paidRun struct {
	n   int
	ids [8]int
}

// run is a possible route.
type run struct {
	used    sides
	value   int
	stops   int
	nonPort int // stops that count for PortMinStops (ports excluded, 1849 10.5.1)
	marks   marks
	skip    bool // passed a city
	dist    int  // hex edges travelled (1849)
	track   int  // value earned on the way for a/b trains
	eastEW  int
	westEW  int
	paid    *paidRun
}

func (r run) same(o run) bool {
	return r.used == o.used && r.value == o.value && r.stops == o.stops &&
		r.nonPort == o.nonPort && r.marks == o.marks && r.skip == o.skip &&
		r.dist == o.dist && r.track == o.track
}

// maxRuns bounds memory and leaves time to combine the runs.
const maxRuns = 1_000_000

type search struct {
	*network
	line        bool // count the Great Northern bonus
	edgeCost    bool
	pay         int
	double      string
	noNarrow    bool
	doubleStops bool
	contract    bool
	portMin     int
	ewMost      int
	ctx         context.Context
	until       time.Time // end of the current stage, if set
	stopped     bool      // the current stage was cut short
	ticks       int
	// ahead[k][i] is no less than what k more stops after stop i can earn.
	ahead [][]int
	// ranked lists the stops from the most valuable down.
	ranked []int
	// most is the most a single link earns on the way.
	most int
	// exits are the hex sides next to the company's stations. They are what
	// its trains compete for most.
	exits sides
	caps  map[capKey]int
}

type capKey struct {
	taken sides
	limit int
}

func (s *search) timeUp() bool {
	if s.ticks++; s.ticks%4096 == 0 && (s.ctx.Err() != nil || !s.until.IsZero() && time.Now().After(s.until)) {
		s.stopped = true
	}
	return s.stopped
}

// stage starts a new stage that may use a share of the remaining time.
func (s *search) stage(share int) {
	s.stopped = false
	if end, ok := s.ctx.Deadline(); ok {
		s.until = time.Now().Add(time.Until(end) / time.Duration(share))
	}
}

func (s *search) stopValue(i int) int {
	st := &s.stops[i]
	if s.doubleStops && st.double {
		// Only the printed revenue doubles, not bonuses or extra fees.
		return (st.value-st.extra)*2 + st.extra
	}
	return st.value
}

func (s *search) stopBase(i int) int {
	v := s.stopValue(i)
	if s.contract {
		v += 10
	}
	return v
}

// linkCost is what a link costs a train in hex edges (1849). It reports false
// when the train may not use the link's gauge.
func (s *search) linkCost(l link) (int, bool) {
	if s.noNarrow && l.gauge == gaugeNarrow {
		return 0, false
	}
	if !s.edgeCost {
		return 1, true
	}
	c := l.edges
	if l.gauge == gaugeDual {
		return c, true
	}
	if s.double == "narrow" && l.gauge == gaugeNarrow || s.double == "broad" && l.gauge == gaugeBroad {
		return c * 2, true
	}
	return c, true
}

// paidValue values a/b trains: the best subset of up to Pay visited stops,
// one of them holding the company's station.
func (s *search) paidValue(pr *paidRun) int {
	if pr == nil || pr.n == 0 {
		return 0
	}
	best := 0
	n := pr.n
	for mask := 1; mask < 1<<n; mask++ {
		cnt := bits.OnesCount(uint(mask))
		if cnt > s.pay {
			continue
		}
		own, east, west := false, false, false
		val, ew := 0, 0
		for bit := 0; bit < n; bit++ {
			if mask&(1<<bit) == 0 {
				continue
			}
			id := pr.ids[bit]
			st := &s.stops[id]
			if st.station {
				own = true
			}
			val += s.stopValue(id)
			if st.east {
				east = true
				ew += st.ew
			}
			if st.west {
				west = true
				ew += st.ew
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
	if s.contract {
		best += 10 * pr.n
	}
	return best
}

// valid enforces the 1849 route minimum (rules v6 10.5.1): a route that uses
// a port needs at least PortMinStops stops that are not ports (two cities, or
// one city and one town; ports do not count). Routes without a port always
// have a station city plus another stop, so they satisfy the rule already.
func (s *search) valid(r run) bool {
	return s.portMin == 0 || r.marks&portEnd == 0 || r.nonPort >= s.portMin
}

// prepare works out the bounds for routes of up to limit stops.
func (s *search) prepare(limit int) {
	s.ahead = [][]int{make([]int, len(s.stops))}
	for k := 1; k < limit; k++ {
		row := make([]int, len(s.stops))
		for i, from := range s.stops {
			for _, l := range from.links {
				to := s.stops[l.to]
				reach := s.stopBase(l.to) + l.value
				if to.through {
					reach += s.ahead[k-1][l.to]
				}
				row[i] = max(row[i], reach)
			}
		}
		s.ahead = append(s.ahead, row)
	}
	for _, from := range s.stops {
		for _, l := range from.links {
			s.most = max(s.most, l.value)
		}
	}
	// Two ends may add at most the two largest east-west numbers.
	ew := []int{}
	for i := range s.stops {
		if s.stops[i].ew > 0 {
			ew = append(ew, s.stops[i].ew)
		}
	}
	slices.Sort(ew)
	for i := len(ew) - 1; i >= 0 && i >= len(ew)-2; i-- {
		s.ewMost += ew[i]
	}
	for _, station := range s.stations {
		for _, l := range s.stops[station].links {
			s.exits = s.exits.or(&l.exit)
		}
	}
	s.caps = map[capKey]int{}
	s.ranked = s.ranked[:0]
	for i := range s.stops {
		s.ranked = append(s.ranked, i)
		// Good stops first: the search then finds good routes early.
		slices.SortStableFunc(s.stops[i].links, func(x, y link) int { return s.stopBase(y.to) - s.stopBase(x.to) })
	}
	slices.SortStableFunc(s.ranked, func(x, y int) int { return s.stopBase(y) - s.stopBase(x) })
}

// growth is an upper bound on what a route can still earn with left more stops
// at the ends a and b (b is -1 when only a can grow).
func (s *search) growth(a, b, left int, visited hexes) int {
	left = max(0, min(left, len(s.ahead)-1))
	near := 0
	for k := 0; k <= left; k++ {
		grown := 0
		if s.stops[a].through {
			grown = s.ahead[k][a]
		}
		if b >= 0 {
			grown += s.ahead[left-k][b]
		}
		near = max(near, grown)
	}
	far := left * s.most
	for _, i := range s.ranked {
		if left == 0 {
			break
		}
		if !visited.meets(s.stops[i].bit) {
			far += s.stopBase(i)
			left--
		}
	}
	bound := min(near, far) + s.ewMost
	if s.line {
		return bound + 60
	}
	return bound
}

// walk visits every route of up to limit stops that keeps off the taken hex
// sides and is worth at least floor(its hex sides).
// That must not fall as sides are added. A route is two
// arms from its first station. To see each route once, the second arm starts
// with an earlier link than the first, and stations already dealt with are
// left out.
func (s *search) walk(taken sides, limit int, floor func(used *sides) int, visit func(r run, first, second []link)) {
	maxStops := limit
	if s.edgeCost {
		maxStops = math.MaxInt
	} else {
		maxStops = min(limit, len(s.ahead))
	}
	for dealt, station := range s.stations {
		var first, second []link
		// extend grows the first arm, or the second one using links below start.
		var extend func(at int, r run, visited hexes, arm *[]link, start int)
		extend = func(at int, r run, visited hexes, arm *[]link, start int) {
			if s.timeUp() || r.stops == maxStops || at != station && !s.stops[at].through {
				return
			}
			for i, l := range s.stops[at].links {
				if len(*arm) == 0 {
					if arm == &second && i >= start {
						break
					}
					start = max(start, i)
				}
				if slices.Contains(s.stations[:dealt], l.to) || visited.meets(l.hexes) || l.used.meets(&taken) {
					continue
				}
				if l.parts != nil && (r.skip || visited.meets(l.skipped)) {
					continue
				}
				cost, ok := s.linkCost(l)
				if !ok {
					continue
				}
				dist := 0
				if s.edgeCost {
					dist = r.dist + cost
					if limit > 0 && dist > limit {
						continue
					}
				}
				st := &s.stops[l.to]
				marks := r.marks | l.marks | st.marks
				nonPort := r.nonPort
				if st.marks&portEnd == 0 {
					nonPort++
				}
				next := run{used: r.used.or(&l.used), stops: r.stops + 1, nonPort: nonPort, marks: marks,
					skip: r.skip || l.parts != nil, dist: dist, eastEW: r.eastEW, westEW: r.westEW}
				if st.east {
					next.eastEW = st.ew
				}
				if st.west {
					next.westEW = st.ew
				}
				if s.pay > 0 {
					var pr paidRun
					if r.paid != nil {
						pr = *r.paid
					}
					if pr.n >= len(pr.ids) {
						continue
					}
					pr.ids[pr.n] = l.to
					pr.n++
					next.paid = &pr
					next.track = r.track + l.value
					next.value = s.paidValue(&pr) + next.track
				} else {
					add := s.stopBase(l.to) + l.value
					add += ewBonus(marks, next.eastEW, next.westEW) - ewBonus(r.marks, r.eastEW, r.westEW)
					next.value = r.value + add
				}
				seen := visited.or(l.hexes).or(l.skipped)
				other := -1
				if arm == &first {
					other = station
				}
				least := floor(&next.used)
				left := 0
				if s.edgeCost {
					if limit == 0 {
						left = len(s.stops)
					} else {
						left = limit - next.dist
					}
				} else {
					left = maxStops - next.stops
				}
				left = min(left, len(s.ahead)-1)
				if left < 0 || next.value+s.growth(l.to, other, left, seen) < least {
					continue
				}
				*arm = append(*arm, l)
				whole := next
				if s.line {
					whole.value += next.marks.northernBonus()
				}
				if whole.value >= least && s.valid(whole) {
					visit(whole, first, second)
				}
				extend(l.to, next, seen, arm, start)
				if arm == &first {
					extend(station, next, seen, &second, start)
				}
				*arm = (*arm)[:len(*arm)-1]
			}
		}
		startNonPort := 0
		if s.stops[station].marks&portEnd == 0 {
			startNonPort = 1
		}
		start := run{value: s.stopBase(station), stops: 1, nonPort: startNonPort, marks: s.stops[station].marks}
		if s.pay > 0 {
			pr := &paidRun{n: 1}
			pr.ids[0] = station
			start.paid = pr
			start.value = s.paidValue(pr)
		}
		extend(station, start, s.stops[station].bit, &first, 0)
	}
}

// top finds the most valuable single run clear of the taken hex sides, and the
// most that such a run could earn: more than the run's value if time ran out.
func (s *search) top(taken sides, limit int) (best run, most int) {
	floor := 1
	s.walk(taken, limit, func(*sides) int { return floor }, func(r run, _, _ []link) {
		best = r
		floor = r.value + 1
	})
	if !s.stopped {
		return best, best.value
	}
	left := len(s.ahead) - 1
	if s.edgeCost && limit > 0 {
		left = min(left, limit)
	} else if !s.edgeCost {
		left = max(0, min(limit, len(s.ahead))-1)
	}
	for _, i := range s.stations {
		most = max(most, s.stopBase(i)+s.growth(i, i, left, s.stops[i].bit))
	}
	return best, most
}

// cap is the most a run can earn when the station exits in used are taken.
func (s *search) cap(used *sides, limit int) int {
	key := capKey{limit: limit}
	for i := range used {
		key.taken[i] = used[i] & s.exits[i]
	}
	most, known := s.caps[key]
	if !known {
		inner := *s
		inner.stage(20)
		_, most = inner.top(key.taken, limit)
		s.caps[key] = most
	}
	return most
}

// mexicoRoutes is how many of a company's routes may end in Mexico.
const mexicoRoutes = 2

// inTurn runs the trains one after the other, keeping the first off the
// barred hex sides. Each may use a share of the remaining time.
func (p plan) inTurn(barred sides, share int) (picked []run, total int) {
	var taken sides
	south := 0
	for i, t := range p {
		avoid := taken
		if i == 0 {
			avoid = barred
		}
		t.stage(share)
		r, _ := t.top(avoid, t.limit())
		picked = append(picked, r)
		taken = taken.or(&r.used)
		total += r.value
		if r.marks&mexico != 0 {
			if south++; south == mexicoRoutes {
				taken = taken.or(&t.mexico)
			}
		}
	}
	return picked, total
}

// best picks a run for each train, or an empty one, with the highest total
// above the one given; nil if there is none. The trains come longest first. It
// reports whether that is proven.
func best(p plan, total int) ([]run, bool) {
	most := 0 // the trains can earn together, each on its own
	for _, t := range p {
		most += t.cap(&sides{}, t.limit())
	}
	if most <= total {
		return nil, true
	}
	var picked []run
	if first, sum := p.inTurn(sides{}, 6); sum > total {
		picked, total = first, sum
	}
	if total == most {
		return picked, true
	}
	// Look for a better total to beat: leave each station exit in turn to the
	// later trains.
	exits := p[0].exits
	for i := range len(exits) * 64 {
		var exit sides
		exit.set(i)
		if exit.meets(&exits) && len(p) > 1 {
			if other, sum := p.inTurn(exit, 20); sum > total {
				picked, total = other, sum
			}
		}
	}

	// In a better total each train earns at least what the others cannot.
	proven := true
	runs := make([][]run, len(p))
	rest := make([]int, len(p)+1) // the most that trains i and later can earn
	for i := len(p) - 1; i >= 0; i-- {
		rest[i] = rest[i+1] + p[i].cap(&sides{}, p[i].limit())
	}
	for i, t := range p {
		if i > 0 && t.like(p[i-1]) {
			runs[i] = runs[i-1]
			continue
		}
		t.stage(2)
		floor := func(used *sides) int {
			least := total + 1
			for j, other := range p {
				if j != i {
					least -= other.cap(used, other.limit())
				}
			}
			return max(1, least)
		}
		t.walk(sides{}, t.limit(), floor, func(r run, _, _ []link) {
			if len(runs[i]) == maxRuns {
				t.stopped = true
				return
			}
			runs[i] = append(runs[i], r)
		})
		proven = proven && !t.stopped
		slices.SortFunc(runs[i], func(x, y run) int { return y.value - x.value })
	}
	p[0].stage(1)
	if better := p.combine(runs, rest, total); better != nil {
		picked = better
	}
	return picked, proven && !p[0].stopped
}

// combine finds the listed runs, best first, that beat the total by the most.
func (p plan) combine(runs [][]run, rest []int, total int) (picked []run) {
	current := make([]run, len(p))
	var pick func(i, from int, used sides, sum, south int)
	pick = func(i, from int, used sides, sum, south int) {
		if sum > total {
			total = sum
			picked = slices.Clone(current)
		}
		if i == len(p) {
			return
		}
		for k := from; k < len(runs[i]); k++ {
			r := &runs[i][k]
			if sum+r.value+rest[i+1] <= total || p[0].timeUp() {
				break
			}
			ends := south
			if r.marks&mexico != 0 {
				ends++
			}
			if r.used.meets(&used) || ends > mexicoRoutes {
				continue
			}
			current[i] = *r
			next := 0
			if i+1 < len(p) && p[i+1].like(p[i]) {
				next = k + 1
			}
			pick(i+1, next, used.or(&r.used), sum+r.value, ends)
			current[i] = run{}
		}
		if sum+rest[i+1] > total { // this train stays idle
			pick(i+1, 0, used, sum, south)
		}
	}
	pick(0, 0, sides{}, 0, 0)
	return picked
}

// trace recovers the stops and track of a run.
func (s *search) trace(r run) (stops []string, track []Segment, skips string) {
	var taken sides
	for i := range taken {
		taken[i] = ^r.used[i]
	}
	quiet := *s
	quiet.ctx, quiet.until, quiet.stopped = context.Background(), time.Time{}, false
	limit := r.stops
	if s.edgeCost && r.dist > 0 {
		limit = r.dist
	}
	quiet.walk(taken, limit, func(*sides) int { return r.value }, func(have run, first, second []link) {
		if stops != nil || !have.same(r) {
			return
		}
		for _, l := range second {
			stops = append(stops, s.stops[l.to].hex)
			track = append(track, l.track()...)
		}
		slices.Reverse(stops)
		stops = append(stops, first[0].track()[0].Hex)
		for _, l := range first {
			stops = append(stops, s.stops[l.to].hex)
			track = append(track, l.track()...)
		}
		for _, l := range slices.Concat(first, second) {
			if l.parts != nil {
				skips = s.stops[l.parts[0].to].hex
			}
		}
	})
	return stops, track, skips
}
