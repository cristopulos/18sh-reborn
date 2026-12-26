package board

import (
	"context"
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

// Route is one train's run.
type Route struct {
	Train string    `json:"train"`
	Value int       `json:"value"`
	Stops []string  `json:"stops"` // hexes in running order; empty when the train cannot run
	Track []Segment `json:"track"`
	// Pullman, Skips and Extra tell what helped the train: the Pullman car, a
	// city it passed (Union Switch) and a stop beyond its limit (Double Heading).
	Pullman bool   `json:"pullman,omitempty"`
	Skips   string `json:"skips,omitempty"`
	Extra   bool   `json:"extra,omitempty"`
}

// Routes is a company's income from running all its trains. Proven is false
// when time ran out before every combination was ruled out.
type Routes struct {
	Company string  `json:"company"`
	Total   int     `json:"total"`
	Proven  bool    `json:"proven"`
	Routes  []Route `json:"routes"`
}

// BestRoutes finds the most valuable runs for a company's trains. Every route
// joins two or more different stops and includes one of the company's
// stations. A route uses each hex once; different routes may share a hex but
// no track, which means no hex side is crossed twice.
// Cities full of other companies' stations can only be the end of a route.
// Companies outside floated have no home station yet.
// Powers are the company's private companies among Def.Powers.
func (b *Board) BestRoutes(ctx context.Context, def *Def, company string, floated map[string]bool, powers ...string) Routes {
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
			sk := searchKey{help: key, step: b.valueStep(def, t.Train)}
			if searches[sk] == nil {
				helped, whole := n.withStep(sk.step).with(key)
				result.Proven = result.Proven && whole
				searches[sk] = &search{network: helped, line: key.northern}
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
}

// searchKey shares one search between trains with the same helps and the same
// off-board value step.
type searchKey struct {
	help
	step int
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
				if i > 0 && p[i] == p[i-1] {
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
			route.Value, route.Pullman, route.Extra = run.value, t.pullman, run.stops > t.reach()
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
	// A link through a skipped city is made of two others.
	parts   *[2]link
	skipped hexes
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
// stops, one bit each, and Mexico.
type marks uint8

const mexico marks = 1 << 7

func marksOf(def *Def, hex *Hex) marks {
	if len(def.Powers) == 0 {
		return 0
	}
	if hex.Group != "" {
		return mexico
	}
	if i := slices.Index(northern, hex.Coord); i >= 0 {
		return 1 << i
	}
	return 0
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
	bit     hexes
	value   int
	revenue string // printed revenue, step-varying for offboard stops
	extra   int    // bonuses and other step-independent additions
	through bool   // trains of the company may pass
	city    bool   // or small city, which Union Switch may skip
	marks   marks
	links   []link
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
					value: in.value + out.value, marks: in.marks | out.marks, parts: &[2]link{in, out}, skipped: skipped})
			}
		}
	}
	return &c, true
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
		all := make([]int, len(edges))
		for i, e := range edges {
			all[i] = (e + placed.Rot) % 6
		}
		return all
	}
	turned.Edges, turned.Second = turn(tile.Edges), turn(tile.Second)
	turned.Paths = make([][2]int, len(tile.Paths))
	for i, p := range tile.Paths {
		turned.Paths[i] = [2]int{(p[0] + placed.Rot) % 6, (p[1] + placed.Rot) % 6}
	}
	return turned
}

// steps are the changes in letter and number across each edge.
var (
	flatSteps   = [6][2]int{{0, 2}, {-1, 1}, {-1, -1}, {0, -2}, {1, -1}, {1, 1}}
	pointySteps = [6][2]int{{1, -1}, {0, -2}, {-1, -1}, {-1, 1}, {0, 2}, {1, 1}}
)

func (d *Def) neighbor(coord string, edge int) string {
	step := flatSteps[edge]
	if d.Pointy {
		step = pointySteps[edge]
	}
	number, _ := strconv.Atoi(coord[1:])
	return string(rune(int(coord[0])+step[0])) + strconv.Itoa(number+step[1])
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
		if tile.Kind == "" || len(tile.Edges) == 0 {
			continue
		}
		for _, second := range []bool{false, true} {
			if second && len(tile.Second) == 0 {
				continue
			}
			extra := b.stopExtra(def, hex, tile, company)
			s := stop{hex: hex.Coord, bit: bits[hex.Coord], revenue: tile.Revenue, extra: extra,
				value: valueAt(tile.Revenue, step) + extra, through: tile.Kind != "offboard",
				city: tile.Kind != "offboard", marks: marksOf(def, hex)}
			key := hex.Coord
			if second {
				key = secondCity(key)
			}
			at[key] = len(n.stops)
			if tile.Kind == "city" {
				stations := b.stationsOn(hex.Coord, tile, second)
				for name, home := range def.Homes {
					if home == hex.Coord && floated[name] {
						stations = append(stations, name)
					}
				}
				slots := tile.Slots
				if second {
					slots = 1
				}
				own := slices.Contains(stations, company)
				s.through = own || len(stations) < slots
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
	}
	var ends []end
	for from, s := range n.stops {
		edges := tiles[s.hex].Edges
		if at[s.hex] != from {
			edges = tiles[s.hex].Second
		}
		for _, edge := range edges {
			ends = append(ends, end{from: from, coord: s.hex, edge: edge, seen: s.bit, trail: &trail{Segment{s.hex, Stop, edge}, nil}})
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
		if !ok || e.seen.meets(bits[next]) {
			continue
		}
		e.seen = e.seen.or(bits[next])
		e.used.set(side(e.coord, e.edge))
		if e.trail.before == nil {
			e.exit = e.used
		}
		to := -1
		if slices.Contains(tile.Edges, in) {
			to = at[next]
		} else if slices.Contains(tile.Second, in) {
			to = at[secondCity(next)]
		}
		if to >= 0 {
			from := &n.stops[e.from]
			from.links = append(from.links, link{to: to, used: e.used, exit: e.exit, hexes: e.seen.without(from.bit),
				trail: &trail{Segment{next, in, Stop}, e.trail}, value: e.value, marks: e.marks})
			links++
			if n.stops[to].marks == mexico {
				n.mexico.set(side(e.coord, e.edge))
			}
		} else {
			hex := def.Hex(next)
			e.value += tile.Pass + b.bonus(def, next, company)
			e.marks |= marksOf(def, hex)
		}
		for _, p := range tile.Paths {
			for k, a := range p {
				if a == in {
					out := p[1-k]
					ends = append(ends, end{e.from, next, out, e.used, e.exit, e.seen, &trail{Segment{next, in, out}, e.trail}, e.value, e.marks})
				}
			}
		}
	}
	return n, true
}

// run is a possible route.
type run struct {
	used  sides
	value int
	stops int
	marks marks
	skip  bool // passed a city
}

// maxRuns bounds memory and leaves time to combine the runs.
const maxRuns = 1_000_000

type search struct {
	*network
	line    bool // count the Great Northern bonus
	ctx     context.Context
	until   time.Time // end of the current stage, if set
	stopped bool      // the current stage was cut short
	ticks   int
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

// prepare works out the bounds for routes of up to limit stops.
func (s *search) prepare(limit int) {
	s.ahead = [][]int{make([]int, len(s.stops))}
	for k := 1; k < limit; k++ {
		row := make([]int, len(s.stops))
		for i, from := range s.stops {
			for _, l := range from.links {
				to := s.stops[l.to]
				reach := to.value + l.value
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
		slices.SortStableFunc(s.stops[i].links, func(x, y link) int { return s.stops[y.to].value - s.stops[x.to].value })
	}
	slices.SortStableFunc(s.ranked, func(x, y int) int { return s.stops[y].value - s.stops[x].value })
}

// growth is an upper bound on what a route can still earn with left more stops
// at the ends a and b (b is -1 when only a can grow).
func (s *search) growth(a, b, left int, visited hexes) int {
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
			far += s.stops[i].value
			left--
		}
	}
	if s.line {
		return min(near, far) + 60
	}
	return min(near, far)
}

// walk visits every route of up to limit stops that keeps off the taken hex
// sides and is worth at least floor(its hex sides).
// That must not fall as sides are added. A route is two
// arms from its first station. To see each route once, the second arm starts
// with an earlier link than the first, and stations already dealt with are
// left out.
func (s *search) walk(taken sides, limit int, floor func(used *sides) int, visit func(r run, first, second []link)) {
	limit = min(limit, len(s.ahead))
	for dealt, station := range s.stations {
		var first, second []link
		// extend grows the first arm, or the second one using links below start.
		var extend func(at int, r run, visited hexes, arm *[]link, start int)
		extend = func(at int, r run, visited hexes, arm *[]link, start int) {
			if s.timeUp() || r.stops == limit || at != station && !s.stops[at].through {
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
				next := run{r.used.or(&l.used), r.value + s.stops[l.to].value + l.value, r.stops + 1, r.marks | l.marks | s.stops[l.to].marks, r.skip || l.parts != nil}
				seen := visited.or(l.hexes).or(l.skipped)
				other := -1
				if arm == &first {
					other = station
				}
				least := floor(&next.used)
				if next.value+s.growth(l.to, other, limit-next.stops, seen) < least {
					continue
				}
				*arm = append(*arm, l)
				whole := next
				if s.line {
					whole.value += next.marks.northernBonus()
				}
				if whole.value >= least {
					visit(whole, first, second)
				}
				extend(l.to, next, seen, arm, start)
				if arm == &first {
					extend(station, next, seen, &second, start)
				}
				*arm = (*arm)[:len(*arm)-1]
			}
		}
		extend(station, run{value: s.stops[station].value, stops: 1, marks: s.stops[station].marks}, s.stops[station].bit, &first, 0)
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
	for _, i := range s.stations {
		most = max(most, s.stops[i].value+s.growth(i, i, min(limit, len(s.ahead))-1, s.stops[i].bit))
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
	quiet.walk(taken, r.stops, func(*sides) int { return r.value }, func(have run, first, second []link) {
		if stops != nil || have != r {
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
