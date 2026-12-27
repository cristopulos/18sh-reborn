package board

import (
	"context"
	"math/bits"
	"slices"
	"strconv"
	"time"
)

// The 1860 solver. A route is a chain of stations: large ones ("city" and
// Ryde Pier), small ones ("town") and halts, some of them joined inside one hex.
//
//   - A train calls at every large station it passes, up to its first number. Its
//     second number, plus what is left of the first, is for small stations and
//     halts; it may pass any of those without calling. A route ends in a large or
//     small station it calls at, never in a halt.
//   - Every route has one of the company's stations, one has its home, and the
//     routes hang together at stations. No track is used twice.
//   - One route may run through one city full of other companies' stations.
//   - Halts earn a subsidy for the treasury instead of revenue.

const (
	haltSubsidy   = 10
	leaseBase     = 40
	leasePerStop  = 20
	score1860     = 1 << 14 // total first, then revenue: totals stay far below this
	maxCands1860  = 400_000
	smallValues   = 2 // small stations are worth 10 or 20
	noScore1860   = -1
	maxNodes1860  = 64
	maxGreedyRuns = 40
)

// node1860 is one station of the network.
type node1860 struct {
	hex     string
	slot    int
	bit     uint64 // its hex
	value   int
	large   bool
	halt    bool
	own     bool // holds one of the company's stations
	home    bool
	blocked bool // full of other companies' stations
	arcs    []arc1860
}

// arc1860 is track from a station to the next one.
type arc1860 struct {
	to    int
	used  sides
	hexes uint64 // entered on the way, the last one included
	track []Segment
}

// rules1860 is how a train counts its stops now.
type rules1860 struct {
	large, small int // the two numbers of the train
	halts        bool
	leased       bool
}

// need1860 is what one route has to do for the company's routes together.
type need1860 struct {
	rules1860
	home bool // must include the home station
	pass bool // may run through one full city
}

// tally1860 counts what a route has passed.
type tally1860 struct {
	large, sum int // large stations and their value
	towns      [smallValues + 1]int
	halts      int
}

// cand1860 is a possible route.
type cand1860 struct {
	score int
	used  sides
	nodes uint64
	home  bool
	pass  bool
	path  []int32 // stations and arcs in turn: node, arc, node, arc, node
}

type solver1860 struct {
	ctx     context.Context
	nodes   []node1860
	own     []int
	home    uint64
	exits   sides // track next to the company's stations
	larges  []int // from the most valuable down
	caps    map[capKey1860]int
	until   time.Time
	stopped bool
	ticks   int
}

type capKey1860 struct {
	need1860
	taken sides
}

func (s *solver1860) timeUp() bool {
	if s.ticks++; s.ticks%2048 == 0 && (s.ctx.Err() != nil || !s.until.IsZero() && time.Now().After(s.until)) {
		s.stopped = true
	}
	return s.stopped
}

// stage starts a stage that may use a share of the remaining time.
func (s *solver1860) stage(share int) {
	s.stopped = s.ctx.Err() != nil
	s.until = time.Time{}
	if end, ok := s.ctx.Deadline(); ok {
		s.until = time.Now().Add(time.Until(end) / time.Duration(share))
	}
}

// network1860 finds the stations and the track between them.
func (b *Board) network1860(def *Def, company string, floated map[string]bool) []node1860 {
	step := def.Trains[b.newest(def)].Step
	tiles := map[string]Tile{}
	bit := map[string]uint64{}
	at := map[string]int{}
	var nodes []node1860
	for i := range def.Hexes {
		hex := &def.Hexes[i]
		tile := b.tileOn(def, hex)
		tiles[hex.Coord], bit[hex.Coord] = tile, 1<<i
		for slot, st := range tile.Stops() {
			if st.Kind == "" {
				continue
			}
			n := node1860{hex: hex.Coord, slot: slot, bit: 1 << i, value: valueAt(st.Revenue, step),
				large: st.Kind == "city" || st.Kind == "offboard", halt: st.Kind == "halt"}
			if st.Kind == "city" {
				stations := b.stationsOn(hex.Coord, tile, slot)
				for name, home := range def.Homes {
					if home == hex.Coord && b.homeStop(def, name) == slot && b.homeStation(floated, name) {
						stations = append(stations, name)
						n.home = n.home || name == company
					}
				}
				n.own = slices.Contains(stations, company)
				// The stations of a bankrupt company, which is not floated, are
				// turned over: trains may run past them.
				others := 0
				for _, name := range stations {
					if name != company && floated[name] {
						others++
					}
				}
				n.blocked = !n.own && others >= max(1, st.Slots)
			}
			at[cityKey(hex.Coord, slot)] = len(nodes)
			nodes = append(nodes, n)
		}
	}

	ids := map[string]int{}
	id := func(key string) int {
		if _, ok := ids[key]; !ok {
			ids[key] = len(ids)
		}
		return ids[key]
	}
	side := func(coord string, edge int) int {
		if edge > 2 {
			coord, edge = def.neighbor(coord, edge), edge-3
		}
		return id(coord + ":" + strconv.Itoa(edge))
	}
	for i := range nodes {
		from := &nodes[i]
		tile := tiles[from.hex]
		for _, pair := range tile.Joins {
			for k, slot := range pair {
				if slot != from.slot {
					continue
				}
				other := pair[1-k]
				a := arc1860{to: at[cityKey(from.hex, other)],
					track: []Segment{{from.hex, joinEnd(slot), joinEnd(other)}}}
				a.used.set(id(from.hex + "+" + strconv.Itoa(min(slot, other)) + strconv.Itoa(max(slot, other))))
				from.arcs = append(from.arcs, a)
			}
		}
		for _, edge := range tile.Stops()[from.slot].Edges {
			coord, out := from.hex, edge
			a := arc1860{to: -1, track: []Segment{{coord, Stop, out}}}
			for a.to < 0 {
				next, in := def.neighbor(coord, out), (out+3)%6
				there, ok := tiles[next]
				if !ok || def.closed(coord, out) || (a.hexes|from.bit)&bit[next] != 0 {
					break // off the map, a barrier, or a hex entered twice
				}
				a.used.set(side(coord, out))
				a.hexes |= bit[next]
				on := -1
				for slot, st := range there.Stops() {
					if st.Kind != "" && slices.Contains(st.Edges, in) {
						a.to = at[cityKey(next, slot)]
						a.track = append(a.track, Segment{next, in, Stop})
					}
				}
				for _, p := range there.Paths {
					for k := range p {
						if p[k] == in {
							on = p[1-k]
						}
					}
				}
				if a.to >= 0 || on < 0 {
					break
				}
				a.track = append(a.track, Segment{next, in, on})
				coord, out = next, on
			}
			if a.to >= 0 {
				from.arcs = append(from.arcs, a)
			}
		}
	}
	return nodes
}

// add counts one more station on the route.
func (t *tally1860) add(n *node1860) {
	switch {
	case n.large:
		t.large++
		t.sum += n.value
	case n.halt:
		t.halts++
	default:
		t.towns[min(smallValues, n.value/10)]++
	}
}

// room is how many small stations and halts fit beside so many large ones.
func (r rules1860) room(large int) int { return r.small + r.large - large }

// best is the score of calling at the large stations and the best small ones.
// ends are the small stations at the ends of the route, which must be called at.
func (r rules1860) best(t *tally1860, ends ...int) int {
	room := r.room(t.large)
	if room < len(ends) || t.large > r.large {
		return noScore1860
	}
	if r.leased {
		calls := t.halts
		if !r.halts {
			calls = 0
		}
		for _, n := range t.towns {
			calls += n
		}
		return (leaseBase + leasePerStop*(t.large+min(room, calls))) * (score1860 + 1)
	}
	towns := t.towns
	revenue, subsidy := t.sum, 0
	for _, value := range ends {
		revenue += value
		towns[min(smallValues, value/10)]--
		room--
	}
	for i := smallValues; i > 0; i-- {
		n := min(room, towns[i])
		revenue += 10 * i * n
		room -= n
	}
	if r.halts {
		subsidy = haltSubsidy * min(room, t.halts)
	}
	return (revenue+subsidy)*score1860 + revenue
}

// growth is the most a route can score with any of the stations in reach added.
func (s *solver1860) growth(r rules1860, t *tally1860, reach uint64) int {
	most := *t
	for rest := reach; rest != 0; rest &= rest - 1 {
		if n := &s.nodes[bits.TrailingZeros64(rest)]; !n.large {
			most.add(n)
		}
	}
	bound := r.best(&most)
	for _, i := range s.larges {
		if most.large >= r.large {
			break
		}
		if reach&(1<<i) != 0 {
			most.add(&s.nodes[i])
			bound = max(bound, r.best(&most))
		}
	}
	return bound
}

// reach finds the stations that track can still lead to from the tips, each
// using only its arcs below limit.
func (s *solver1860) reach(tips [2]int, limits [2]int, nodes, hexes uint64, taken *sides, pass bool) uint64 {
	seen := uint64(0)
	var stack [maxNodes1860 + 2]int
	top := 0
	grow := func(at, limit int) {
		for i := range s.nodes[at].arcs[:limit] {
			a := &s.nodes[at].arcs[i]
			if (nodes|seen)&(1<<a.to) != 0 || a.hexes&hexes != 0 || a.used.meets(taken) {
				continue
			}
			seen |= 1 << a.to
			stack[top] = a.to
			top++
		}
	}
	for k, tip := range tips {
		if tip >= 0 && (pass || !s.nodes[tip].blocked) {
			grow(tip, limits[k])
		}
	}
	for top > 0 {
		top--
		if at := stack[top]; pass || !s.nodes[at].blocked {
			grow(at, len(s.nodes[at].arcs))
		}
	}
	return seen
}

// walk visits each route a train may run that keeps off the taken track and can
// score at least floor(its track); the floor must not fall as track is added. A
// route is two arms from its first own station. The second arm starts with an
// earlier arc than the first, and stations already dealt with are left out, so
// each route is seen once.
func (s *solver1860) walk(need need1860, taken *sides, floor func(*sides) int, visit func(c *cand1860, first, second []int32)) {
	type state struct {
		tally tally1860
		used  sides
		nodes uint64
		hexes uint64
		pass  bool
	}
	var arms [2][]int32
	dealt := uint64(0)
	for _, station := range s.own {
		var extend func(arm, tip int, st *state, limit, end int)
		// extend grows an arm at its tip with arcs below limit. end is the
		// finished end of the route, or the station itself.
		extend = func(arm, tip int, st *state, limit, end int) {
			if s.timeUp() || s.nodes[tip].blocked && (!need.pass || st.pass) {
				return
			}
			start := len(arms[arm]) == 0
			for i := range s.nodes[tip].arcs[:limit] {
				a := &s.nodes[tip].arcs[i]
				to := &s.nodes[a.to]
				if (st.nodes|dealt)&(1<<a.to) != 0 || a.hexes&st.hexes != 0 || a.used.meets(taken) {
					continue
				}
				next := state{tally: st.tally, used: st.used.or(&a.used), nodes: st.nodes | 1<<a.to,
					hexes: st.hexes | a.hexes, pass: st.pass || s.nodes[tip].blocked}
				next.tally.add(to)
				if next.tally.large > need.large {
					continue
				}
				least := floor(&next.used)
				tips, limits := [2]int{a.to, -1}, [2]int{len(to.arcs), 0}
				second := i
				if !start {
					second = int(arms[arm][0])
				}
				if arm == 0 {
					tips[1], limits[1] = station, second
				}
				canPass := need.pass && !next.pass
				reach := s.reach(tips, limits, next.nodes|dealt, next.hexes, taken, canPass)
				if need.home && (next.nodes|reach)&s.home == 0 || s.growth(need.rules1860, &next.tally, reach) < least {
					continue
				}
				arms[arm] = append(arms[arm], int32(i))
				if !to.halt {
					var small [2]int
					n := 0
					for _, e := range [2]int{end, a.to} {
						if !s.nodes[e].large {
							small[n] = s.nodes[e].value
							n++
						}
					}
					home := next.nodes&s.home != 0
					if score := need.best(&next.tally, small[:n]...); score >= max(1, least) && (home || !need.home) {
						visit(&cand1860{score: score, used: next.used, nodes: next.nodes, home: home, pass: next.pass}, arms[0], arms[1])
					}
				}
				extend(arm, a.to, &next, len(to.arcs), end)
				if arm == 0 && !to.halt {
					extend(1, station, &next, second, a.to)
				}
				arms[arm] = arms[arm][:len(arms[arm])-1]
			}
		}
		n := &s.nodes[station]
		first := state{nodes: 1 << station, hexes: n.bit}
		first.tally.add(n)
		if first.tally.large <= need.large {
			extend(0, station, &first, len(n.arcs), station)
		}
		dealt |= 1 << station
	}
}

// keep stores a visited route with its path from end to end.
func (s *solver1860) keep(c *cand1860, first, second []int32) cand1860 {
	kept := *c
	station := -1
	for _, i := range s.own { // the first own station on the route starts both arms
		if c.nodes&(1<<i) != 0 {
			station = i
			break
		}
	}
	at := station
	var back []int32
	for _, arc := range second {
		back = append(back, arc, int32(at))
		at = s.nodes[at].arcs[arc].to
	}
	kept.path = append(kept.path, int32(at))
	slices.Reverse(back)
	for k := 0; k < len(back); k += 2 {
		// The arc is numbered at the station it was followed from.
		kept.path = append(kept.path, -1-back[k+1], back[k])
	}
	at = station
	for _, arc := range first {
		at = s.nodes[at].arcs[arc].to
		kept.path = append(kept.path, arc, int32(at))
	}
	return kept
}

// top finds the best single route clear of the taken track that ok accepts, and
// the most such a route could score: more than its score when time ran out.
func (s *solver1860) top(need need1860, taken *sides, least int, ok func(*cand1860) bool) (best cand1860, most int) {
	floor := max(1, least)
	s.walk(need, taken, func(*sides) int { return floor }, func(c *cand1860, first, second []int32) {
		if c.score >= floor && (ok == nil || ok(c)) {
			best = s.keep(c, first, second)
			floor = c.score + 1
		}
	})
	if !s.stopped {
		return best, best.score
	}
	all := ^uint64(0) >> (64 - len(s.nodes))
	return best, s.growth(need.rules1860, &tally1860{}, all)
}

// cap is the most a route can score when the station exits in used are taken.
func (s *solver1860) cap(need need1860, used *sides) int {
	key := capKey1860{need1860: need}
	for i := range used {
		key.taken[i] = used[i] & s.exits[i]
	}
	most, known := s.caps[key]
	if !known {
		stopped, until := s.stopped, s.until
		s.stage(20)
		_, most = s.top(need, &key.taken, 1, nil)
		s.stopped, s.until = stopped, until
		s.caps[key] = most
	}
	return most
}

// legal reports whether the routes, some of them empty, may run together.
func (s *solver1860) legal(routes []cand1860) bool {
	var used sides
	home, passes, running := s.home == 0, 0, 0
	joined := uint64(0)
	for i := range routes {
		r := &routes[i]
		if r.score == 0 {
			continue
		}
		if r.used.meets(&used) {
			return false
		}
		used = used.or(&r.used)
		home = home || r.home
		if r.pass {
			passes++
		}
		running++
		if joined == 0 {
			joined = r.nodes
		}
	}
	if running == 0 {
		return true
	}
	if !home || passes > 1 {
		return false
	}
	for range running { // the routes hang together at stations
		for i := range routes {
			if routes[i].score > 0 && routes[i].nodes&joined != 0 {
				joined |= routes[i].nodes
			}
		}
	}
	for i := range routes {
		if routes[i].score > 0 && routes[i].nodes&joined == 0 {
			return false
		}
	}
	return true
}

func scoreOf(routes []cand1860) int {
	sum := 0
	for i := range routes {
		sum += routes[i].score
	}
	return sum
}

// greedy runs the trains one after the other, the one that needs the home first
// and off the barred track, then improves one route at a time.
func (s *solver1860) greedy(needs []need1860, barred *sides) []cand1860 {
	order := make([]int, 0, len(needs))
	for i, need := range needs {
		if need.home {
			order = append([]int{i}, order...)
		} else {
			order = append(order, i)
		}
	}
	routes := make([]cand1860, len(needs))
	improve := func(i int, avoid *sides) bool {
		var taken sides
		for j := range routes {
			if j != i {
				taken = taken.or(&routes[j].used)
			}
		}
		taken = taken.or(avoid)
		old := routes[i]
		s.stage(12)
		best, _ := s.top(needs[i], &taken, old.score+1, func(c *cand1860) bool {
			routes[i] = *c
			return s.legal(routes)
		})
		routes[i] = old
		if best.score > old.score {
			routes[i] = best
			return true
		}
		return false
	}
	for k, i := range order {
		avoid := &sides{}
		if k == 0 {
			avoid = barred
		}
		improve(i, avoid)
	}
	for changed := true; changed; {
		changed = false
		for i := range needs {
			changed = improve(i, &sides{}) || changed
		}
	}
	return routes
}

// solve looks for routes that beat the score given, train by train as needs
// says. It returns nil when there are none, and whether that is certain.
func (s *solver1860) solve(needs []need1860, total int) ([]cand1860, bool) {
	none := &sides{}
	rest := make([]int, len(needs)+1) // the most that trains i and later can score
	for i := len(needs) - 1; i >= 0; i-- {
		rest[i] = rest[i+1] + s.cap(needs[i], none)
	}
	if rest[0] <= total {
		return nil, true
	}
	var picked []cand1860
	try := func(barred *sides) {
		if routes := s.greedy(needs, barred); scoreOf(routes) > total && s.legal(routes) {
			picked, total = routes, scoreOf(routes)
		}
	}
	try(none)
	if len(needs) > 1 {
		tries := 0
		for i := range len(s.exits) * 64 {
			var exit sides
			exit.set(i)
			if !exit.meets(&s.exits) || rest[0] <= total {
				continue
			}
			if tries++; tries > maxGreedyRuns || s.ctx.Err() != nil {
				break
			}
			try(&exit)
		}
	}
	if rest[0] <= total {
		return picked, true
	}

	// In a better answer each train scores at least what the others cannot.
	proven := true
	runs := make([][]cand1860, len(needs))
	for i, need := range needs {
		if j := slices.Index(needs[:i], need); j >= 0 {
			runs[i] = runs[j]
			continue
		}
		s.stage(2)
		full := false
		s.walk(need, none, func(used *sides) int {
			least := total + 1
			for j, other := range needs {
				if j != i {
					least -= s.cap(other, used)
				}
			}
			return max(1, least)
		}, func(c *cand1860, first, second []int32) {
			if len(runs[i]) == maxCands1860 {
				full, s.stopped = true, true
				return
			}
			runs[i] = append(runs[i], s.keep(c, first, second))
		})
		proven = proven && !s.stopped && !full
		slices.SortStableFunc(runs[i], func(x, y cand1860) int { return y.score - x.score })
	}
	s.stage(1)
	current := make([]cand1860, len(needs))
	place := make([]int, len(needs)) // the run picked for each train
	var pick func(i int, used sides, sum int)
	pick = func(i int, used sides, sum int) {
		if sum > total && s.legal(current) {
			picked, total = slices.Clone(current), sum
		}
		if i == len(needs) {
			return
		}
		from := 0
		if i > 0 && needs[i] == needs[i-1] { // equal trains: the better run first
			from = place[i-1] + 1
		}
		for k := from; k < len(runs[i]); k++ {
			r := &runs[i][k]
			if sum+r.score+rest[i+1] <= total || s.timeUp() {
				break
			}
			if r.used.meets(&used) {
				continue
			}
			current[i], place[i] = *r, k
			pick(i+1, used.or(&r.used), sum+r.score)
			current[i] = cand1860{}
		}
		if !needs[i].home && sum+rest[i+1] > total { // this train stays idle
			place[i] = len(runs[i])
			pick(i+1, used, sum)
		}
	}
	pick(0, sides{}, 0)
	return picked, proven && !s.stopped
}

// assignments lists who may be the one to run through the home and through a
// full city. Together they cover every legal set of routes.
func (s *solver1860) assignments(rules []rules1860) [][]need1860 {
	blocked := slices.ContainsFunc(s.nodes, func(n node1860) bool { return n.blocked })
	var all [][]need1860
	for h := range rules {
		for p := range rules {
			var needs []need1860
			for i, r := range rules {
				needs = append(needs, need1860{r, s.home != 0 && i == h, blocked && i == p})
			}
			// Equal trains side by side, and no two assignments alike.
			slices.SortStableFunc(needs, func(x, y need1860) int { return y.order() - x.order() })
			if !slices.ContainsFunc(all, func(o []need1860) bool { return slices.Equal(o, needs) }) {
				all = append(all, needs)
			}
		}
	}
	return all
}

func (n need1860) order() int {
	o := 4 * (100*n.large + n.small)
	if n.home {
		o += 1 << 20
	}
	if n.pass {
		o++
	}
	return o
}

// bestHaltRoutes finds the 1860 runs that earn a company the most, revenue and
// subsidy together; among equal totals it takes the higher revenue.
func (b *Board) bestHaltRoutes(ctx context.Context, def *Def, company string, floated map[string]bool) Routes {
	result := Routes{Company: company, Proven: true, Routes: []Route{}}
	trains := b.Running(def, company)
	if lease := b.leased1860(def, company); lease != nil {
		trains, result.Leased = []Train{*lease}, true
	}
	if len(trains) == 0 {
		return result
	}
	slices.SortStableFunc(trains, func(x, y Train) int { return y.Stops - x.Stops })
	rules := make([]rules1860, len(trains))
	for i, t := range trains {
		rules[i] = rules1860{large: t.Stops, small: t.Small, halts: b.Era == "", leased: result.Leased}
		if result.Leased || b.Era == EraBritish {
			rules[i].small = 0
		}
	}

	s := &solver1860{ctx: ctx, nodes: b.network1860(def, company, floated), caps: map[capKey1860]int{}}
	for i := range s.nodes {
		n := &s.nodes[i]
		if n.home {
			s.home |= 1 << i
		}
		if n.large {
			s.larges = append(s.larges, i)
		}
		if n.own {
			s.own = append(s.own, i)
			for k := range n.arcs {
				s.exits = s.exits.or(&n.arcs[k].used)
			}
		}
	}
	slices.SortStableFunc(s.larges, func(x, y int) int { return s.nodes[y].value - s.nodes[x].value })
	for i := range s.nodes { // good stations first: good routes are then found early
		slices.SortStableFunc(s.nodes[i].arcs, func(x, y arc1860) int { return s.nodes[y.to].value - s.nodes[x.to].value })
	}

	var picked []cand1860
	var needs []need1860
	all := s.assignments(rules)
	most := make(map[int]int, len(all))
	for i, a := range all {
		for _, need := range a {
			most[i] += s.cap(need, &sides{})
		}
	}
	order := make([]int, len(all))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(x, y int) int { return most[y] - most[x] })
	for k, i := range order {
		if ctx.Err() != nil && scoreOf(picked) < most[i] {
			result.Proven = false
			break
		}
		outer := s.ctx
		cancel := context.CancelFunc(func() {})
		if end, ok := ctx.Deadline(); ok {
			s.ctx, cancel = context.WithTimeout(ctx, time.Until(end)/time.Duration(min(3, len(order)-k)))
		}
		better, proven := s.solve(all[i], scoreOf(picked))
		cancel()
		s.ctx = outer
		result.Proven = result.Proven && proven
		if better != nil {
			picked, needs = better, all[i]
		}
	}

	// Hand the routes back to the trains they were found for.
	taken := make([]bool, len(picked))
	for i, t := range trains {
		route := Route{Train: t.Name, Stops: []string{}, Track: []Segment{}}
		at := -1
		for k := range picked {
			if !taken[k] && needs[k].rules1860 == rules[i] && (at < 0 || picked[k].score > picked[at].score) {
				at = k
			}
		}
		if at >= 0 {
			taken[at] = true
			if picked[at].score > 0 {
				s.describe(&route, rules[i], &picked[at])
			}
		}
		result.Routes = append(result.Routes, route)
		result.Revenue += route.Value
		result.Subsidy += route.Subsidy
	}
	result.Total = result.Revenue + result.Subsidy
	return result
}

// describe fills in where a route calls, what it passes and what it earns.
func (s *solver1860) describe(route *Route, r rules1860, c *cand1860) {
	var path []int
	for k, v := range c.path {
		if k%2 == 0 {
			path = append(path, int(v))
			continue
		}
		from, arc := int(c.path[k-1]), int(v)
		if v < 0 { // followed the other way
			from, arc = int(c.path[k+1]), int(-1-v)
		}
		route.Track = append(route.Track, s.nodes[from].arcs[arc].track...)
	}
	calls := map[int]bool{path[0]: true, path[len(path)-1]: true}
	room := r.small + r.large
	for _, i := range path {
		if s.nodes[i].large {
			calls[i] = true
		}
	}
	room -= len(calls)
	call := func(want func(n *node1860) bool) {
		for _, i := range path {
			if n := &s.nodes[i]; room > 0 && !calls[i] && want(n) {
				calls[i] = true
				room--
			}
		}
	}
	for value := smallValues; value > 0; value-- {
		call(func(n *node1860) bool { return !n.halt && n.value == 10*value })
	}
	if r.halts {
		call(func(n *node1860) bool { return n.halt })
	}
	for _, i := range path {
		n := &s.nodes[i]
		switch {
		case !calls[i]:
			route.Passed = append(route.Passed, n.hex)
			continue
		case r.leased:
			route.Value += leasePerStop
		case n.halt:
			route.Subsidy += haltSubsidy
		default:
			route.Value += n.value
		}
		route.Stops = append(route.Stops, n.hex)
	}
	if r.leased {
		route.Value += leaseBase
	}
}
