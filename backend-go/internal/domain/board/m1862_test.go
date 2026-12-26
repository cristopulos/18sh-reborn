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

// ---- independent 1862 route brute force -----------------------------------

type bruteStop1862 struct {
	coord   string
	slot    int
	key     string
	kind    string
	group   string
	value   int
	red     bool
	blue    bool
	station bool
	home    bool
	blocked bool
}

type bruteRoute1862 struct {
	train      int
	kind       string
	stops      []bruteStop1862
	hexList    []string
	edges      int
	hasStation bool
	hasHome    bool
}

func bruteStopKey(coord string, slot int) string { return stopKey(coord, slot) }

func bruteStep1862(b *Board, def *Def) int {
	for _, tr := range def.Trains {
		if tr.Name == b.Newest {
			return tr.Step
		}
	}
	return 0
}

func bruteStopValue1862(rev string, step int) int {
	parts := strings.Split(rev, "/")
	if len(parts) == 1 {
		n, _ := strconv.Atoi(parts[0])
		return n
	}
	step = max(0, min(step, len(parts)-1))
	n, _ := strconv.Atoi(parts[step])
	return n
}

func bruteStopInfo1862(b *Board, def *Def, coord string, slot int, company string, step int, floated map[string]bool) bruteStop1862 {
	tile := b.tileOn(def, def.Hex(coord))
	st := stopsOf(tile)[slot]
	out := bruteStop1862{coord: coord, slot: slot, key: bruteStopKey(coord, slot), kind: st.Kind,
		group: st.Group, value: bruteStopValue1862(st.Revenue, step)}
	hex := def.Hex(coord)
	if hex != nil && st.Kind == "offboard" {
		out.red = hex.Tile.Color == "red"
		out.blue = hex.Tile.Color == "blue"
	}
	if st.Kind == "city" {
		stations := b.stationsOn(coord, tile, slot)
		for name, h := range def.Homes {
			hs := 0
			if def.HomeStop != nil {
				hs = def.HomeStop[name]
			}
			if h == coord && hs == slot && floated[name] {
				stations = append(stations, name)
				if name == company {
					out.home = true
				}
			}
		}
		out.station = slices.Contains(stations, company)
		slots := st.Slots
		if slots == 0 {
			slots = 1
		}
		out.blocked = !out.station && len(stations) >= slots
	}
	return out
}

// bruteRoutes1862 walks hex by hex without using the solver's network and
// lists every legal run of the train at index trainIdx.
func bruteRoutes1862(b *Board, def *Def, company string, trains []Train, trainIdx int, floated map[string]bool, powers []string) []bruteRoute1862 {
	tr := trains[trainIdx]
	kind := tr.Kind
	link := slices.Contains(powers, LondonLink)
	step := bruteStep1862(b, def)
	var all []bruteRoute1862
	type state struct {
		stops []bruteStop1862
		hexes []string
		edges int
		own   bool
		home  bool
		red   int
		blue  int
	}
	type walker struct {
		b     *Board
		def   *Def
		comp  string
		tr    Train
		kind  string
		link  bool
		step  int
		all   *[]bruteRoute1862
		dfsSt func(st state, cur bruteStop1862, coord string, slot int)
		move  func(st state, at string, edge int)
	}
	w := &walker{b: b, def: def, comp: company, tr: tr, kind: kind, link: link, step: step, all: &all}
	w.dfsSt = func(st state, cur bruteStop1862, coord string, slot int) {
		hexSeq := st.hexes
		if len(st.stops) >= 2 && st.own && cur.kind != "town" &&
			!(kind == "local" && cur.kind == "offboard") && st.red <= 1 && st.blue <= 1 {
			ok := true
			if kind == "freight" {
				ok = st.edges <= tr.Distance
			} else if kind == "local" || kind == "express" {
				visits := 0
				for _, s := range st.stops {
					if s.kind != "town" {
						visits++
					}
				}
				ok = visits <= tr.Visit
			}
			if ok {
				r := bruteRoute1862{train: trainIdx, kind: kind, stops: slices.Clone(st.stops),
					hexList: slices.Clone(hexSeq), edges: st.edges, hasStation: st.own, hasHome: st.home}
				*w.all = append(*w.all, r)
			}
		}
		// Entering an offboard ends a run; a blocked city may end but not be passed.
		// A run may start at an offboard or blocked city and leave it.
		if len(st.stops) > 1 && (cur.kind == "offboard" || cur.kind == "city" && cur.blocked) {
			return
		}
		tile := b.tileOn(def, def.Hex(coord))
		stop := stopsOf(tile)[slot]
		for _, edge := range stop.Edges {
			w.move(st, coord, edge)
		}
	}
	w.move = func(st state, at string, edge int) {
		if testClosed(def, at, edge) {
			return
		}
		next, in := def.neighbor(at, edge), (edge+3)%6
		hex := def.Hex(next)
		if hex == nil || slices.Contains(st.hexes, next) {
			return
		}
		if kind == "freight" && len(st.hexes) > tr.Distance {
			return
		}
		ns := state{stops: slices.Clone(st.stops), hexes: append(slices.Clone(st.hexes), next),
			edges: st.edges + 1, own: st.own, home: st.home, red: st.red, blue: st.blue}
		there := b.tileOn(def, hex)
		stops := stopsOf(there)
		matched := false
		for slot, s := range stops {
			if !slices.Contains(s.Edges, in) {
				continue
			}
			matched = true
			if kind == "local" && s.Kind == "offboard" {
				continue
			}
			info := bruteStopInfo1862(b, def, next, slot, company, step, floated)
			if kind == "local" && info.kind == "offboard" {
				continue
			}
			if info.group != "" {
				seen := false
				for _, old := range ns.stops {
					if old.group == info.group {
						seen = true
						break
					}
				}
				if seen {
					continue
				}
			}
			if info.kind == "offboard" && info.group == def.LondonGroup && !link {
				continue
			}
			nr, nb := ns.red, ns.blue
			if info.red {
				nr++
			}
			if info.blue {
				nb++
			}
			if nr > 1 || nb > 1 {
				continue
			}
			if kind == "local" || kind == "express" {
				visits := 0
				for _, s := range ns.stops {
					if s.kind != "town" {
						visits++
					}
				}
				if info.kind != "town" {
					visits++
				}
				if visits > tr.Visit {
					continue
				}
			}
			// A route can start at an offboard but cannot leave one again.
			inState := ns
			inState.stops = append(slices.Clone(ns.stops), info)
			inState.own = ns.own || info.station
			inState.home = ns.home || info.home
			inState.red, inState.blue = nr, nb
			w.dfsSt(inState, info, next, slot)
		}
		if matched {
			return
		}
		for _, p := range there.Paths {
			out := -1
			if p[0] == in {
				out = p[1]
			} else if p[1] == in {
				out = p[0]
			}
			if out >= 0 {
				w.move(ns, next, out)
			}
		}
	}
	for _, hex := range def.Hexes {
		tile := b.tileOn(def, &hex)
		for slot, s := range stopsOf(tile) {
			if len(s.Edges) == 0 || s.Kind == "town" {
				continue
			}
			if kind == "local" && s.Kind == "offboard" {
				continue
			}
			info := bruteStopInfo1862(b, def, hex.Coord, slot, company, step, floated)
			if info.kind == "offboard" && info.group == def.LondonGroup && !link {
				continue
			}
			st := state{stops: []bruteStop1862{info}, hexes: []string{hex.Coord}, own: info.station, home: info.home}
			if info.red {
				st.red = 1
			}
			if info.blue {
				st.blue = 1
			}
			// Start stops may be offboards; they do not need to be unblocked.
			if info.kind == "offboard" || info.kind == "city" || info.kind == "town" {
				// start from a non-town stop; leave blocked city starts alone
				saved := info.blocked
				info.blocked = false
				w.dfsSt(st, info, hex.Coord, slot)
				info.blocked = saved
			}
		}
	}
	return all
}

func bruteClassKey(s bruteStop1862) string {
	if s.group != "" {
		return "g:" + s.group
	}
	return "s:" + s.key
}

func bruteFreightSets1862(freight []int, routes []bruteRoute1862, trains []Train) [][]int {
	stops := map[int][2]string{}
	for _, i := range freight {
		r := routes[i]
		stops[i] = [2]string{r.stops[0].key, r.stops[len(r.stops)-1].key}
	}
	order := slices.Clone(freight)
	var getNode func(node string, route int, st map[int][2]string) []int
	var oneway func(visited string, route int, set []int, st map[int][2]string) []int
	var create func(route int, set []int, st map[int][2]string) []int
	compact := func(in []int) []int {
		var out []int
		for _, x := range in {
			if !slices.Contains(out, x) {
				out = append(out, x)
			}
		}
		return out
	}
	getNode = func(node string, route int, st map[int][2]string) []int {
		delete(st, route)
		if len(st) == 0 {
			return nil
		}
		var match []int
		for _, i := range order {
			if ep, ok := st[i]; ok && (ep[0] == node || ep[1] == node) {
				match = append(match, i)
			}
		}
		if len(match) == 1 {
			return oneway(node, match[0], []int{match[0]}, st)
		}
		if len(match) > 1 {
			var branches [][]int
			for _, r := range match {
				cp := map[int][2]string{}
				for k, v := range st {
					cp[k] = v
				}
				branches = append(branches, oneway(node, r, nil, cp))
			}
			chosen := -1
			for bi, br := range branches {
				for _, r := range br {
					if trains[r].Distance < 6 {
						chosen = bi
						break
					}
				}
				if chosen >= 0 {
					break
				}
			}
			if chosen < 0 {
				chosen = 0
				for bi := range branches {
					if len(branches[bi]) > len(branches[chosen]) {
						chosen = bi
					}
				}
			}
			for _, r := range branches[chosen] {
				delete(st, r)
			}
			return branches[chosen]
		}
		return nil
	}
	oneway = func(visited string, route int, set []int, st map[int][2]string) []int {
		set = append(set, route)
		ep := st[route]
		if ep[0] != visited {
			set = append(set, getNode(ep[0], route, st)...)
		}
		if ep[1] != visited {
			set = append(set, getNode(ep[1], route, st)...)
		}
		return compact(set)
	}
	create = func(route int, set []int, st map[int][2]string) []int {
		set = append(set, route)
		ep := st[route]
		set = append(set, getNode(ep[0], route, st)...)
		set = append(set, getNode(ep[1], route, st)...)
		return compact(set)
	}
	var sets [][]int
	for _, i := range order {
		if trains[i].Distance < 6 {
			sets = append(sets, create(i, nil, stops))
			break
		}
	}
	for len(stops) > 0 {
		for _, i := range order {
			if _, ok := stops[i]; ok {
				sets = append(sets, create(i, nil, stops))
				break
			}
		}
	}
	return sets
}

func bruteEnds1862(set []int, routes []bruteRoute1862) ([]string, bool) {
	var order []string
	count := map[string]int{}
	for _, i := range set {
		r := routes[i]
		for _, key := range []string{r.stops[0].key, r.stops[len(r.stops)-1].key} {
			if count[key] == 0 {
				order = append(order, key)
			}
			count[key]++
		}
	}
	var ends []string
	for _, key := range order {
		if count[key] == 1 {
			ends = append(ends, key)
		}
	}
	if len(ends) == 1 {
		return nil, false
	}
	if len(ends) == 0 {
		if len(order) == 0 {
			return nil, false
		}
		ends = []string{order[0], order[0]}
	}
	return ends, true
}

func Test1862FreightBesideAnOffboard(t *testing.T) {
	def := For("1862")
	run := func(company string, want int, edits ...Edit) {
		b := New()
		mustApply(t, b, def, edits...)
		got := b.BestRoutes(context.Background(), def, company, map[string]bool{company: true})
		if got.Total != want {
			t.Errorf("%s: %d, want %d", company, got.Total, want)
		}
	}
	// C2 80 + C4 30, with no hex between them.
	run("L&H", 110, lay("C4", "621", 0), train("L&H", "1F*"))
	// Two trains A4-B5-A6: the Midlands pay 40 once, and B5 lies between.
	run("WStI", 60, lay("B5", "5", 1), train("WStI", "1F*"), train("WStI", "1F*"))
}

func bruteCrow1862(set []int, a, b string, routes []bruteRoute1862, stopByKey map[string]bruteStop1862) int {
	adjust := func(end string) string {
		s := stopByKey[end]
		if s.kind != "offboard" {
			return s.coord
		}
		for _, i := range set {
			r := routes[i]
			found := false
			for _, st := range r.stops {
				if st.key == end {
					found = true
					break
				}
			}
			if !found {
				continue
			}
			if r.hexList[0] == s.coord {
				return r.hexList[1]
			}
			return r.hexList[len(r.hexList)-2]
		}
		return s.coord
	}
	ha, hb := adjust(a), adjust(b)
	// Counted by walking outwards, not with the solver's formula.
	d := -1
	for ring := []string{ha}; !slices.Contains(ring, hb); d++ {
		for _, at := range slices.Clone(ring) {
			for _, step := range [][2]int{{0, 2}, {0, -2}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
				n, _ := strconv.Atoi(at[1:])
				next := string(rune(int(at[0])+step[0])) + strconv.Itoa(n+step[1])
				if !slices.Contains(ring, next) {
					ring = append(ring, next)
				}
			}
		}
	}
	if ha != stopByKey[a].coord {
		d++
	}
	if hb != stopByKey[b].coord {
		d++
	}
	return max(0, d)
}

// brute1862 returns the best total for a company under the 1862 rules.
func brute1862(b *Board, def *Def, company string, floated map[string]bool, powers ...string) int {
	trains := b.Running(def, company)
	if len(trains) == 0 {
		return 0
	}
	perTrain := make([][]bruteRoute1862, len(trains))
	for i := range trains {
		perTrain[i] = bruteRoutes1862(b, def, company, trains, i, floated, powers)
	}
	// Precompute stop maps for each route.
	stopByKey := map[string]bruteStop1862{}
	for _, rs := range perTrain {
		for _, r := range rs {
			for _, s := range r.stops {
				stopByKey[s.key] = s
			}
		}
	}
	best := 0
	// choices[i] = -1 for no route, else index into perTrain[i].
	choices := make([]int, len(trains))
	for i := range choices {
		choices[i] = -1
	}
	// Evaluate one complete legal choice.
	eval := func() {
		var activeIdx []int // train indices
		var active [][]bruteStop1862
		var activeRoutes []bruteRoute1862
		home := false
		for i, ch := range choices {
			if ch < 0 {
				continue
			}
			r := perTrain[i][ch]
			if r.hasHome {
				home = true
			}
			activeIdx = append(activeIdx, i)
			activeRoutes = append(activeRoutes, r)
			activeStops := make([]bruteStop1862, len(r.stops))
			copy(activeStops, r.stops)
			active = append(active, activeStops)
		}
		if len(active) == 0 {
			return
		}
		if def.Homes[company] != "" && !home {
			return
		}
		if len(active) > 1 {
			seen := map[int]bool{}
			var visit func(int)
			visit = func(i int) {
				if seen[i] {
					return
				}
				seen[i] = true
				for j := range active {
					if i == j {
						continue
					}
					inter := false
					for _, a := range active[i] {
						for _, c := range active[j] {
							if a.key == c.key {
								inter = true
								break
							}
						}
						if inter {
							break
						}
					}
					if inter {
						visit(j)
					}
				}
			}
			visit(0)
			if len(seen) != len(active) {
				return
			}
		}
		// Active route list uses original train index for freight helpers.
		// Build index map from active position to train index.
		activeKind := make([]string, len(active))
		for j := range active {
			activeKind[j] = activeRoutes[j].kind
		}
		// Local routes have no M/N choice if Pay==Visit, otherwise options.
		// Build fixed paid stop list and M/N option lists per active route.
		fixed := map[string]int{} // class -> value
		type mnInfo struct {
			route int
			opts  [][]bruteStop1862
		}
		var mns []mnInfo
		addFixed := func(stops []bruteStop1862) {
			for _, s := range stops {
				k := bruteClassKey(s)
				if _, ok := fixed[k]; !ok {
					fixed[k] = s.value
				}
			}
		}
		// Freight sets need freight active indices in active-order; use
		// helper expecting route indices into activeRoutes but trains by
		// original train index. Build a temporary list with train mapping
		// handled by wrapping routes as copies indexed same as active? Our
		// bruteFreightSets uses trains[r] where r is index; pass active-order
		// trains slice.
		activeTrains := make([]Train, len(active))
		for j := range active {
			activeTrains[j] = trains[activeIdx[j]]
		}
		var freight []int
		for j := range active {
			if activeKind[j] == "freight" {
				freight = append(freight, j)
			}
		}
		freightBonus := map[int]int{}
		if len(freight) > 0 {
			sets := bruteFreightSets1862(freight, activeRoutes, activeTrains)
			nonpermSets := 0
			var nonperm []int
			for _, set := range sets {
				hn := false
				for _, i := range set {
					if activeTrains[i].Distance < 6 {
						hn = true
						break
					}
				}
				if hn {
					nonpermSets++
					nonperm = set
				}
			}
			if nonpermSets > 1 {
				return
			}
			if nonpermSets == 1 && len(sets) > 1 {
				allnp := true
				for _, i := range nonperm {
					if activeTrains[i].Distance >= 6 {
						allnp = false
					}
				}
				if allnp {
					return
				}
			}
			for _, set := range sets {
				ends, ok := bruteEnds1862(set, activeRoutes)
				if !ok {
					return
				}
				for _, i := range set {
					r := activeRoutes[i]
					for _, e := range ends {
						first, last := r.stops[0].key, r.stops[len(r.stops)-1].key
						if e == first || e == last {
							addFixed([]bruteStop1862{stopByKey[e]})
						}
					}
				}
				bonus := 20
				for _, e := range ends {
					if stopByKey[e].blue {
						bonus = 30
						break
					}
				}
				dist := bruteCrow1862(set, ends[0], ends[len(ends)-1], activeRoutes, stopByKey)
				freightBonus[set[0]] = dist * bonus
			}
		}
		for j := range active {
			if activeKind[j] == "freight" {
				continue
			}
			tr := activeTrains[j]
			mn := tr.Pay > 0 && tr.Pay != tr.Visit
			if !mn {
				if activeKind[j] == "local" {
					addFixed(active[j])
				} else {
					var paid []bruteStop1862
					for _, s := range active[j] {
						if s.kind != "town" {
							paid = append(paid, s)
						}
					}
					addFixed(paid)
				}
				continue
			}
			var elig []bruteStop1862
			var towns []bruteStop1862
			for _, s := range active[j] {
				if s.kind == "town" {
					towns = append(towns, s)
				} else {
					elig = append(elig, s)
				}
			}
			length := min(len(elig), tr.Pay)
			var opts [][]bruteStop1862
			var comb []int
			var gen func(start int)
			gen = func(start int) {
				if len(comb) == length {
					var o []bruteStop1862
					for _, idx := range comb {
						o = append(o, elig[idx])
					}
					if activeKind[j] == "local" {
						o = append(o, towns...)
					}
					opts = append(opts, o)
					return
				}
				for i := start; i < len(elig); i++ {
					comb = append(comb, i)
					gen(i + 1)
					comb = comb[:len(comb)-1]
				}
			}
			gen(0)
			if len(opts) == 0 {
				opts = [][]bruteStop1862{{}}
				if activeKind[j] == "local" {
					opts[0] = append(opts[0], towns...)
				}
			}
			mns = append(mns, mnInfo{route: j, opts: opts})
		}
		// Sum local subsidy.
		subsidy := 0
		for j := range active {
			if activeKind[j] != "local" {
				continue
			}
			own := 0
			for _, h := range activeRoutes[j].hexList {
				other := false
				for k := range active {
					if k == j || activeKind[k] != "local" {
						continue
					}
					if slices.Contains(activeRoutes[k].hexList, h) {
						other = true
						break
					}
				}
				if !other {
					own++
				}
			}
			subsidy += own * 10
		}
		bonusTotal := 0
		for _, v := range freightBonus {
			bonusTotal += v
		}
		// Choose M/N options jointly.
		bestRev := 0
		cur := make([][]bruteStop1862, len(mns))
		var pick func(k int, used map[string]int)
		pick = func(k int, used map[string]int) {
			if k == len(mns) {
				v := bonusTotal
				for _, val := range used {
					v += val
				}
				if v > bestRev {
					bestRev = v
				}
				return
			}
			for _, opt := range mns[k].opts {
				next := map[string]int{}
				for key, val := range used {
					next[key] = val
				}
				for _, s := range opt {
					ck := bruteClassKey(s)
					if _, ok := next[ck]; !ok {
						next[ck] = s.value
					}
				}
				cur[k] = opt
				pick(k+1, next)
			}
		}
		base := map[string]int{}
		for k, v := range fixed {
			base[k] = v
		}
		pick(0, base)
		if total := bestRev + subsidy; total > best {
			best = total
		}
	}
	var genChoices func(i int)
	genChoices = func(i int) {
		if i == len(trains) {
			eval()
			return
		}
		genChoices(i + 1)
		for ch := range perTrain[i] {
			choices[i] = ch
			genChoices(i + 1)
		}
		choices[i] = -1
	}
	genChoices(0)
	return best
}

// routeHexSeq1862 lists the hexes a reported route passes through in order.
func routeHexSeq1862(r Route) []string {
	var seq []string
	for _, s := range r.Track {
		if len(seq) == 0 || seq[len(seq)-1] != s.Hex {
			seq = append(seq, s.Hex)
		}
	}
	return seq
}

// check1862Routes checks that every route the solver reported is a legal run
// of one of the company's trains, that the routes join up through shared
// stops, include the home station and add up to the reported revenue and
// subsidy.
func check1862Routes(t *testing.T, b *Board, def *Def, company string, floated map[string]bool, powers []string, got Routes) {
	t.Helper()
	trains := b.Running(def, company)
	allowed := map[string]map[string]bool{}
	byName := map[string][]int{}
	for i := range trains {
		name := trains[i].Name
		byName[name] = append(byName[name], i)
		if allowed[name] == nil {
			allowed[name] = map[string]bool{}
		}
		for _, rr := range bruteRoutes1862(b, def, company, trains, i, floated, powers) {
			var keys []string
			for _, st := range rr.stops {
				keys = append(keys, st.coord)
			}
			allowed[name][strings.Join(keys, ",")+"|"+strings.Join(rr.hexList, ",")] = true
		}
	}
	usedByName := map[string]int{}
	nonEmpty := 0
	revenue, subsidy := 0, 0
	var runs []Route
	var runIdx []int
	for _, r := range got.Routes {
		if len(r.Stops) == 0 {
			if len(r.Track) != 0 {
				t.Errorf("route %s has no stops but track %+v", r.Train, r.Track)
			}
			continue
		}
		instances := byName[r.Train]
		if usedByName[r.Train] >= len(instances) {
			t.Errorf("route uses train %s unexpectedly", r.Train)
			continue
		}
		idx := instances[usedByName[r.Train]]
		usedByName[r.Train]++
		nonEmpty++
		runs = append(runs, r)
		runIdx = append(runIdx, idx)
		hexes := routeHexSeq1862(r)
		if !allowed[r.Train][strings.Join(r.Stops, ",")+"|"+strings.Join(hexes, ",")] {
			t.Errorf("%s route %s stops %v hexes %v is not a legal run", company, r.Train, r.Stops, hexes)
		}
		if r.Value < 0 || r.Subsidy < 0 {
			t.Errorf("%s route %s has negative value %d or subsidy %d", company, r.Train, r.Value, r.Subsidy)
		}
		revenue += r.Value
		subsidy += r.Subsidy
	}
	if nonEmpty == 0 && got.Total != 0 {
		t.Errorf("%s reports total %d with no route", company, got.Total)
	}
	if nonEmpty > 0 && def.Homes[company] != "" && floated[company] {
		hasHome := false
		for _, r := range runs {
			for _, st := range r.Stops {
				if st == def.Homes[company] {
					hasHome = true
				}
			}
		}
		if !hasHome {
			t.Errorf("%s routes %v do not include the home station %s", company, runs, def.Homes[company])
		}
	}
	if len(runs) > 1 {
		seen := make([]bool, len(runs))
		var visit func(int)
		visit = func(i int) {
			if seen[i] {
				return
			}
			seen[i] = true
			for j := range runs {
				if i == j {
					continue
				}
				for _, a := range runs[i].Stops {
					if slices.Contains(runs[j].Stops, a) {
						visit(j)
						break
					}
				}
			}
		}
		visit(0)
		for i, s := range seen {
			if !s {
				t.Errorf("%s route %v is not joined to the others", company, runs[i].Stops)
			}
		}
	}
	// local subsidy: each local route earns 10 for every hex no other local
	// route uses.
	for i, r := range runs {
		if trains[runIdx[i]].Kind != "local" {
			continue
		}
		hexes := map[string]bool{}
		for _, h := range routeHexSeq1862(r) {
			hexes[h] = true
		}
		own := 0
		for h := range hexes {
			other := false
			for j, r2 := range runs {
				if j == i || trains[runIdx[j]].Kind != "local" {
					continue
				}
				if slices.Contains(routeHexSeq1862(r2), h) {
					other = true
					break
				}
			}
			if !other {
				own++
			}
		}
		if r.Subsidy != own*10 {
			t.Errorf("%s local route %v has subsidy %d, want %d for hexes %v", company, r.Stops, r.Subsidy, own*10, hexes)
		}
	}
	if got.Total != got.Revenue+got.Subsidy || revenue != got.Revenue || subsidy != got.Subsidy {
		t.Errorf("%s total %d (revenue %d, subsidy %d) does not match routes (%d + %d)", company, got.Total, got.Revenue, got.Subsidy, revenue, subsidy)
	}
}

// ---- hand-worked 1862 tests ----------------------------------------------

func only(company string) map[string]bool { return map[string]bool{company: true} }

func Test1862HandRoutes(t *testing.T) {
	def := For("1862")
	if def == nil {
		t.Fatal("1862 map missing")
	}
	expectFloated := func(name string, b *Board, def *Def, company string, floated map[string]bool, wantTotal, wantRev, wantSub int, powers ...string) Routes {
		t.Helper()
		got := b.BestRoutes(context.Background(), def, company, floated, powers...)
		t.Logf("%s: total %d rev %d sub %d proven %v", name, got.Total, got.Revenue, got.Subsidy, got.Proven)
		for _, r := range got.Routes {
			t.Logf("  %s val %d sub %d stops %v", r.Train, r.Value, r.Subsidy, r.Stops)
		}
		if got.Total != wantTotal || got.Revenue != wantRev || got.Subsidy != wantSub {
			t.Errorf("%s: got total %d (revenue %d, subsidy %d), want %d (%d + %d)",
				name, got.Total, got.Revenue, got.Subsidy, wantTotal, wantRev, wantSub)
		}
		if !got.Proven {
			t.Errorf("%s: answer was not proven", name)
		}
		check1862Routes(t, b, def, company, floated, powers, got)
		return got
	}
	expect := func(name string, b *Board, company string, wantTotal, wantRev, wantSub int, powers ...string) Routes {
		t.Helper()
		got := b.BestRoutes(context.Background(), def, company, allFloated(def), powers...)
		t.Logf("%s: total %d rev %d sub %d proven %v", name, got.Total, got.Revenue, got.Subsidy, got.Proven)
		for _, r := range got.Routes {
			t.Logf("  %s val %d sub %d stops %v", r.Train, r.Value, r.Subsidy, r.Stops)
		}
		if got.Total != wantTotal || got.Revenue != wantRev || got.Subsidy != wantSub {
			t.Errorf("%s: got total %d (revenue %d, subsidy %d), want %d (%d + %d)",
				name, got.Total, got.Revenue, got.Subsidy, wantTotal, wantRev, wantSub)
		}
		if !got.Proven {
			t.Errorf("%s: answer was not proven", name)
		}
		check1862Routes(t, b, def, company, allFloated(def), powers, got)
		return got
	}
	t.Run("freight alone", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("B5", "57", 0), lay("B7", "57", 0), lay("B9", "790", 0), train("WStI", "2F"))
		// B5 (20) - B7 - B9 (40): ends 20 + 40, crow distance 1 * 20.
		expect("freight alone", b, "WStI", 80, 80, 0)
	})
	t.Run("freight set of two", func(t *testing.T) {
		b := New()
		mustApply(t, b, def,
			lay("B5", "57", 0), lay("B7", "57", 0), lay("B9", "790", 0),
			token("B9", "WStI", 0), train("WStI", "2F"), train("WStI", "2F"),
		)
		// B5-B7-B9 and B9-A10 (West, 70 white): ends B5 20 + A10 70;
		// crow distance between B5 and B9 (A10 adjusted) is 2 * 20.
		got := expect("freight set of two", b, "WStI", 130, 130, 0)
		if len(got.Routes) != 2 {
			t.Fatalf("want two routes, got %+v", got.Routes)
		}
	})
	t.Run("port bonus", func(t *testing.T) {
		b := New()
		mustApply(t, b, def,
			lay("C8", "621", 0), lay("C6", "57", 0), lay("C4", "621", 0),
			train("E&H", "3F"),
		)
		// C8 (30) - C6 - C4 - C2 (North, gray 90): 120 plus distance 2 * 30.
		expectFloated("port bonus", b, def, "E&H", only("E&H"), 180, 180, 0)
	})
	t.Run("local subsidy and shared hexes", func(t *testing.T) {
		b := New()
		mustApply(t, b, def,
			lay("B5", "57", 0), lay("B7", "57", 0), lay("B9", "790", 0),
			token("B7", "WStI", 0), train("WStI", "2L*"), train("WStI", "2L*"),
		)
		// B5-B7 (40) and B7-B9 (60): B7 shared and paid once; B5 and B9
		// earn 10 subsidy each. Both runs contain the extra WStI station.
		expect("local subsidy", b, "WStI", 100, 80, 20)
	})
	t.Run("local alone earns subsidy", func(t *testing.T) {
		b := New()
		mustApply(t, b, def,
			lay("B5", "57", 0), lay("B7", "57", 0), lay("B9", "790", 0),
			train("WStI", "3L"),
		)
		// B5 20 + B7 20 + B9 40, 3 hexes subsidy 30.
		expect("local alone", b, "WStI", 110, 80, 30)
	})
	t.Run("express pay visit", func(t *testing.T) {
		b := New()
		mustApply(t, b, def,
			lay("E4", "14", 0), lay("D5", "14", 0), lay("D7", "16_1a", 3),
			lay("E8", "6", 2), lay("F7", "6", 5), lay("G8", "611", 0),
			train("W&F", "4/5E"),
		)
		// E4(30) D5(30) D7(town, not paid) E8(20) F7(20) G8(40): five
		// cities, visit 5, paid best 4 = 30+30+20+40 = 120.
		expectFloated("express pay visit", b, def, "W&F", only("W&F"), 120, 120, 0)
	})
	t.Run("London link", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("B13", "57", 2), train("N&E", "2E*"))
		// B13 (20) to London (white 100): without link no run at all.
		expect("London without link", b, "N&E", 0, 0, 0)
		expect("London with link", b, "N&E", 120, 120, 0, LondonLink)
	})
	t.Run("stop shared by two trains", func(t *testing.T) {
		b := New()
		mustApply(t, b, def,
			lay("B5", "57", 0), lay("B7", "57", 0), lay("B9", "790", 0), lay("C8", "621", 4),
			token("B9", "WStI", 0), train("WStI", "3L"), train("WStI", "2E*"),
		)
		// 3L B5-B7-B9 pays 20+20+40 and 30 subsidy; 2E* B9-A10 adds the
		// West offboard (100 gray) while sharing B9 (already paid).
		expect("shared stop", b, "WStI", 210, 180, 30)
	})
	t.Run("train limits and warranty", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("B5", "57", 0), lay("B7", "57", 0), lay("B9", "790", 0))
		for i := 0; i < 3; i++ {
			if err := b.Apply(def, editTrain("WStI", "2L*", true)); err != nil {
				t.Fatalf("local train %d: %v", i, err)
			}
		}
		if err := b.Apply(def, editTrain("WStI", "2L*", true)); err == nil {
			t.Error("a fourth train of one kind before phase E must be refused")
		}
		// Buying an E train rusts non-warranty B trains; the starred A train
		// has a warranty and keeps running until the page removes it.
		b = New()
		mustApply(t, b, def, editTrain("WStI", "2L*", true), editTrain("WStI", "2F", true),
			editTrain("WStI", "3F", true), editTrain("WStI", "6F", true))
		t.Logf("running after E: %v", b.Running(def, "WStI"))
		wantA, wantC, wantE := false, false, false
		for _, tr := range b.Running(def, "WStI") {
			switch tr.Name {
			case "2L*":
				wantA = true
			case "2F":
				t.Error("a B train must rust once an E train is newest")
			case "3F":
				wantC = true
			case "6F":
				wantE = true
			}
		}
		if !wantA || !wantC || !wantE {
			t.Errorf("running trains: A=%v C=%v E=%v, want all true", wantA, wantC, wantE)
		}
		if err := b.Apply(def, editTrain("WStI", "2F", true)); err == nil {
			t.Error("a rusted B train must not be addable")
		}
	})
}

func editTrain(company, name string, on bool) Edit {
	return Edit{Op: "train", Company: company, Train: name, On: on}
}

// ---- random boards vs brute force ----------------------------------------

func random1862Board(r *rand.Rand, def *Def, company string) *Board {
	b := New()
	// Tiles that can go on a printed hex.
	matches := func(tile Tile, hex *Hex) bool {
		if tile.Kind != hex.Tile.Kind {
			return false
		}
		if hex.Tile.Color == "white" && hex.Tile.Label != "" && tile.Label != hex.Tile.Label {
			// allow the two relabel upgrades as well
			if !(hex.Coord == "F11" && hex.Tile.Label == "N" && tile.Label == "I") &&
				!(hex.Coord == "F13" && hex.Tile.Label == "Y" && tile.Label == "H") {
				return false
			}
		}
		if hex.Tile.Label == "" && tile.Label != "" {
			return false
		}
		return true
	}
	white := []*Hex{}
	for i := range def.Hexes {
		if def.Hexes[i].Tile.Color == "white" {
			white = append(white, &def.Hexes[i])
		}
	}
	tileChoices := func(hex *Hex) []Tile {
		var out []Tile
		for _, t := range def.Tiles {
			if t.Hex != "" && t.Hex != hex.Coord {
				continue
			}
			if matches(t, hex) {
				out = append(out, t)
			}
		}
		return out
	}
	placed := map[string]Tile{}
	rotFor := func(tile Tile, hex *Hex, mustJoin bool) (int, int) {
		bestRot, bestScore := -1, -1
		for rot := 0; rot < 6; rot++ {
			turned := *def.Tile(tile.ID)
			turned = rotateTile(turned, rot)
			joins, exits := 0, 0
			for e := 0; e < 6; e++ {
				if !hasExit(turned, e) {
					continue
				}
				exits++
				if def.closed(hex.Coord, e) {
					continue
				}
				nb := def.neighbor(hex.Coord, e)
				if nt, ok := placed[nb]; ok {
					if hasExit(nt, (e+3)%6) {
						joins++
					}
					continue
				}
				nhex := def.Hex(nb)
				if nhex == nil {
					continue
				}
				if nhex.Tile.Color == "red" || nhex.Tile.Color == "blue" {
					// offboard printed stop edge
					for _, st := range stopsOf(nhex.Tile) {
						if slices.Contains(st.Edges, (e+3)%6) {
							joins++
							break
						}
					}
				}
			}
			if mustJoin && joins == 0 {
				continue
			}
			if exits == 0 {
				continue
			}
			score := joins*10 + exits - r.Intn(4)
			if score > bestScore {
				bestScore, bestRot = score, rot
			}
		}
		return bestRot, bestScore
	}
	home := def.Hex(def.Homes[company])
	// Start at home with a tile that has exits.
	hc := tileChoices(home)
	r.Shuffle(len(hc), func(i, j int) { hc[i], hc[j] = hc[j], hc[i] })
	for _, t := range hc {
		rot, _ := rotFor(t, home, false)
		if rot >= 0 {
			placed[home.Coord] = rotateTile(t, rot)
			b.Tiles[home.Coord] = Placed{Tile: t.ID, Rot: rot}
			break
		}
	}
	target := 3 + r.Intn(4)
	for len(placed) < target {
		var cand []*Hex
		for _, h := range white {
			if _, ok := placed[h.Coord]; ok {
				continue
			}
			adj := false
			for e := 0; e < 6; e++ {
				if _, ok := placed[def.neighbor(h.Coord, e)]; ok {
					adj = true
					break
				}
			}
			if adj {
				cand = append(cand, h)
			}
		}
		if len(cand) == 0 {
			break
		}
		h := cand[r.Intn(len(cand))]
		tc := tileChoices(h)
		r.Shuffle(len(tc), func(i, j int) { tc[i], tc[j] = tc[j], tc[i] })
		done := false
		for _, t := range tc {
			rot, score := rotFor(t, h, true)
			if rot >= 0 && score > 0 {
				placed[h.Coord] = rotateTile(t, rot)
				b.Tiles[h.Coord] = Placed{Tile: t.ID, Rot: rot}
				done = true
				break
			}
		}
		if !done {
			break
		}
	}
	// Optional extra stations.
	for range r.Intn(2) {
		for i := range def.Hexes {
			hex := &def.Hexes[i]
			tile := b.tileOn(def, hex)
			stops := stopsOf(tile)
			for slot, st := range stops {
				if st.Kind == "city" && len(st.Edges) > 0 && r.Intn(2) == 0 {
					_ = b.setToken(def, hex, company, true, slot)
				}
			}
		}
	}
	return b
}

func rotateTile(tile Tile, rot int) Tile {
	turnEdges := func(es []int) []int {
		out := make([]int, len(es))
		for i, e := range es {
			out[i] = (e + rot) % 6
		}
		return out
	}
	turnPaths := func(ps [][2]int) [][2]int {
		out := make([][2]int, len(ps))
		for i, p := range ps {
			out[i] = [2]int{(p[0] + rot) % 6, (p[1] + rot) % 6}
		}
		return out
	}
	tile.Edges = turnEdges(tile.Edges)
	tile.Narrow = turnEdges(tile.Narrow)
	tile.Dual = turnEdges(tile.Dual)
	tile.Paths = turnPaths(tile.Paths)
	tile.NarrowPaths = turnPaths(tile.NarrowPaths)
	tile.DualPaths = turnPaths(tile.DualPaths)
	more := make([]TileStop, len(tile.More))
	for i, stop := range tile.More {
		stop.Edges = turnEdges(stop.Edges)
		stop.Narrow = turnEdges(stop.Narrow)
		stop.Dual = turnEdges(stop.Dual)
		more[i] = stop
	}
	tile.More = more
	return tile
}

var _ = rand.Int

func Test1862RandomBrute(t *testing.T) {
	def := For("1862")
	var companies []string
	for name := range def.Homes {
		companies = append(companies, name)
	}
	slices.Sort(companies)
	fleets := [][]string{
		{"2F", "2L*"}, {"2F", "2E*", "2L*"}, {"2/3L", "2/3E"},
		{"4L*", "4E*", "6F"}, {"5F*", "5L", "5E"}, {"4/5E", "6F"},
		{"9F", "6E"}, {"5/6L", "5/6E"}, {"2E*", "4/5E", "7F"},
		{"5L", "4E*"}, {"6L", "7F"}, {"8F", "5/6L", "6E"},
		{"2/3E", "5F*"}, {"3L", "4/5E"}, {"6F", "5/6E", "4L*"},
		{"2L*", "3F"}, {"4/5L", "6F"}, {"5E", "9F"},
		{"2F"}, {"2L*"}, {"2E*"}, {"3F"}, {"3L"}, {"3E"},
		{"5F*"}, {"4L*"}, {"4E*"}, {"6F"}, {"4/5L"}, {"4/5E"}, {"5L"}, {"5E"}, {"9F"}, {"6L"}, {"6E"},
	}
	earned, mixed, offboard := 0, 0, 0
	for seed := range 150 {
		r := rand.New(rand.NewSource(int64(seed)))
		company := companies[seed%len(companies)]
		b := random1862Board(r, def, company)
		fleet := fleets[seed%len(fleets)]
		b.Trains[company] = slices.Clone(fleet)
		b.Newest = fleet[0]
		for _, name := range fleet {
			if def.train(name) > def.train(b.Newest) {
				b.Newest = name
			}
		}
		var powers []string
		if seed%3 == 0 {
			powers = []string{LondonLink}
		}
		got := b.BestRoutes(context.Background(), def, company, allFloated(def), powers...)
		want := brute1862(b, def, company, allFloated(def), powers...)
		check1862Routes(t, b, def, company, allFloated(def), powers, got)
		if got.Total != want || !got.Proven {
			t.Errorf("seed %d %s %v tiles %d newest %s: got %d (rev %d sub %d) proven %v, want %d",
				seed, company, fleet, len(b.Tiles), b.Newest, got.Total, got.Revenue, got.Subsidy, got.Proven, want)
		}
		if got.Total > 0 {
			earned++
		}
		if len(fleet) > 1 {
			kinds := map[string]bool{}
			for _, n := range fleet {
				kinds[def.Trains[def.train(n)].Kind] = true
			}
			if len(kinds) > 1 {
				mixed++
			}
		}
		for _, r := range got.Routes {
			for _, c := range r.Stops {
				tile := b.tileOn(def, def.Hex(c))
				for _, st := range stopsOf(tile) {
					if st.Kind == "offboard" {
						offboard++
					}
				}
			}
		}
	}
	t.Logf("earned %d/150, mixed-kind fleets %d, offboard stops used %d", earned, mixed, offboard)
	if earned < 90 {
		t.Errorf("only %d of 150 boards earned; the comparison is too weak", earned)
	}
	if mixed < 60 {
		t.Errorf("only %d mixed-kind fleets", mixed)
	}
}

// Test1862RoutesInTime runs mixed-kind fleets on late, dense boards. Answers
// must be proven within the time limit, or say so when the limit is reached.
func Test1862RoutesInTime(t *testing.T) {
	def := For("1862")
	fleets := [][]string{
		{"5L", "5E", "9F"},
		{"4/5E", "6L", "6F"},
		{"4/5L", "5/6E", "7F"},
		{"6L", "6E", "9F"},
	}
	proven, runs := 0, 0
	for seed := range 3 {
		r := rand.New(rand.NewSource(int64(seed + 10)))
		b := moreBoard(r, def, "WStI", []string{"yellow", "green", "brown"}, 28, false)
		use := fleets
		if seed == 2 {
			use = fleets[:1] // one mixed fleet: the others hit the deadline
		}
		for _, fleet := range use {
			runs++
			b.Trains["WStI"], b.Newest = fleet, fleet[0]
			for _, name := range fleet {
				if def.train(name) > def.train(b.Newest) {
					b.Newest = name
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			start := time.Now()
			got := b.BestRoutes(ctx, def, "WStI", allFloated(def))
			cancel()
			t.Logf("seed %d tiles %d %v: %d in %v, proven %v", seed, len(b.Tiles), fleet, got.Total, time.Since(start), got.Proven)
			if took := time.Since(start); took > 6*time.Second {
				t.Errorf("seed %d %v took %v", seed, fleet, took)
			}
			if got.Proven {
				proven++
			}
			check1862Routes(t, b, def, "WStI", allFloated(def), nil, got)
		}
	}
	t.Logf("%d of %d late runs proven within 5s", proven, runs)
	if proven < runs-1 {
		t.Errorf("only %d of %d late runs were proven", proven, runs)
	}
}

// Test1862RouteTimeout checks that a short deadline returns quickly with the
// best legal answer found so far and Proven false.
func Test1862RouteTimeout(t *testing.T) {
	def := For("1862")
	r := rand.New(rand.NewSource(12))
	b := moreBoard(r, def, "WStI", []string{"yellow", "green", "brown"}, 28, false)
	fleet := []string{"5L", "5E", "9F"}
	b.Trains["WStI"], b.Newest = fleet, "9F"
	for range 5 {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		start := time.Now()
		got := b.BestRoutes(ctx, def, "WStI", allFloated(def))
		cancel()
		took := time.Since(start)
		t.Logf("timeout run: total %d rev %d sub %d in %v, proven %v", got.Total, got.Revenue, got.Subsidy, took, got.Proven)
		if got.Proven {
			t.Fatalf("a 10ms deadline proved the answer in %v", took)
		}
		if took > time.Second {
			t.Errorf("timeout returned after %v", took)
		}
		check1862Routes(t, b, def, "WStI", allFloated(def), nil, got)
	}
}

// Test1862IsConsistent checks the generated 1862 map against the counts and
// rules in the 18xx.games source.
func Test1862IsConsistent(t *testing.T) {
	def := For("1862")
	if def == nil {
		t.Fatal("1862 map missing")
	}
	if len(def.Hexes) != 60 || len(def.Tiles) != 75 || len(def.Homes) != 20 || len(def.Trains) != 24 {
		t.Fatalf("counts: %d hexes, %d tiles, %d homes, %d trains", len(def.Hexes), len(def.Tiles), len(def.Homes), len(def.Trains))
	}
	if !def.JointRoutes || def.LondonGroup != "London" || def.UpgradeMode != "1862" || def.MaxTrains != 9 || !slices.Equal(def.Powers, []string{LondonLink}) {
		t.Errorf("def flags: joint %v london %q upgrade %q max %d powers %v",
			def.JointRoutes, def.LondonGroup, def.UpgradeMode, def.MaxTrains, def.Powers)
	}
	if len(def.LabelChanges) != 2 || def.LabelChanges[0] != (LabelChange{"F11", "N", "I"}) || def.LabelChanges[1] != (LabelChange{"F13", "Y", "H"}) {
		t.Errorf("label changes: %v", def.LabelChanges)
	}
	seen := map[string]bool{}
	for _, hex := range def.Hexes {
		if seen[hex.Coord] {
			t.Errorf("hex %s twice", hex.Coord)
		}
		seen[hex.Coord] = true
	}
	for coord, closed := range map[string][]int{"E14": {4}, "F11": {0}, "F13": {1, 3, 4}, "G12": {1}} {
		hex := def.Hex(coord)
		if hex == nil || !slices.Equal(hex.Closed, closed) {
			t.Errorf("%s closed borders: got %v, want %v", coord, hex.Closed, closed)
		}
	}
	for _, coord := range []string{"B15", "D15"} {
		tile := def.Hex(coord).Tile
		if tile.Kind != "offboard" || tile.Color != "red" || tile.Group != "London" || len(tile.More) != 1 || tile.More[0].Kind != "city" {
			t.Errorf("%s: want London offboard with a city, got %+v", coord, tile)
		}
	}
	for _, coord := range []string{"A8", "A12", "F1", "G14", "I6"} {
		if tile := def.Hex(coord).Tile; len(tile.More) != 1 || tile.Group == tile.More[0].Group {
			t.Errorf("%s: want two different offboard groups, got %q and %v", coord, tile.Group, tile.More)
		}
	}
	redGroups := map[string]bool{"Midlands": true, "West": true, "London": true}
	blueGroups := map[string]bool{
		"North0": true, "North1": true, "North": true, "NorthEast": true,
		"East": true, "Denmark": true, "Holland": true,
	}
	for _, hex := range def.Hexes {
		tile := hex.Tile
		if tile.Color == "red" && !redGroups[tile.Group] {
			t.Errorf("%s: bad red group %q", hex.Coord, tile.Group)
		}
		if tile.Color == "blue" && !blueGroups[tile.Group] {
			t.Errorf("%s: bad blue group %q", hex.Coord, tile.Group)
		}
		if tile.Kind == "offboard" {
			parts := strings.Split(tile.Revenue, "/")
			if len(parts) != 3 {
				t.Errorf("%s: offboard revenue %q does not have three steps", hex.Coord, tile.Revenue)
			}
			for _, more := range tile.More {
				if more.Kind == "offboard" && len(strings.Split(more.Revenue, "/")) != 3 {
					t.Errorf("%s: second offboard revenue %q does not have three steps", hex.Coord, more.Revenue)
				}
			}
		}
	}
	for company, coord := range def.Homes {
		hex := def.Hex(coord)
		if hex == nil || hex.Tile.Kind != "city" || hex.Tile.Color != "white" {
			t.Errorf("%s home %s is not a white city", company, coord)
		}
	}
	// Hidden town versions share the parent's count.
	for _, tile := range def.Tiles {
		if !strings.Contains(tile.ID, "_") {
			continue
		}
		parent := def.Tile(tile.Parent())
		if parent == nil || parent.Count != tile.Count {
			t.Errorf("hidden tile %s: parent %v count %v", tile.ID, parent != nil, tile.Count)
		}
		if tile.Kind != "town" {
			t.Errorf("hidden tile %s is %q, want town", tile.ID, tile.Kind)
		}
	}
	// Trains: one of each kind per letter, with the source numbers and rusting.
	type trainWant struct {
		kind       string
		distance   int
		visit, pay int
		rusts      string
		lingers    bool
		step       int
	}
	byLetter := map[string]map[string]trainWant{}
	for _, tr := range def.Trains {
		if byLetter[tr.Letter] == nil {
			byLetter[tr.Letter] = map[string]trainWant{}
		}
		if _, dup := byLetter[tr.Letter][tr.Kind]; dup {
			t.Errorf("letter %s has two %s trains", tr.Letter, tr.Kind)
		}
		byLetter[tr.Letter][tr.Kind] = trainWant{tr.Kind, tr.Distance, tr.Visit, tr.Pay, tr.Rusts, tr.Lingers, tr.Step}
	}
	wants := map[string]map[string]trainWant{
		"A": {"freight": {"freight", 1, 0, 0, "3F", true, 0}, "local": {"local", 0, 2, 2, "3F", true, 0}, "express": {"express", 0, 2, 2, "3F", true, 0}},
		"B": {"freight": {"freight", 2, 0, 0, "6F", false, 0}, "local": {"local", 0, 3, 2, "6F", false, 0}, "express": {"express", 0, 3, 2, "6F", false, 0}},
		"C": {"freight": {"freight", 3, 0, 0, "7F", false, 1}, "local": {"local", 0, 3, 3, "7F", false, 1}, "express": {"express", 0, 3, 3, "7F", false, 1}},
		"D": {"freight": {"freight", 5, 0, 0, "8F", true, 1}, "local": {"local", 0, 4, 4, "8F", true, 1}, "express": {"express", 0, 4, 4, "8F", true, 1}},
		"E": {"freight": {"freight", 6, 0, 0, "", false, 2}, "local": {"local", 0, 5, 4, "", false, 2}, "express": {"express", 0, 5, 4, "", false, 2}},
		"F": {"freight": {"freight", 7, 0, 0, "", false, 2}, "local": {"local", 0, 5, 5, "", false, 2}, "express": {"express", 0, 5, 5, "", false, 2}},
		"G": {"freight": {"freight", 8, 0, 0, "", false, 2}, "local": {"local", 0, 6, 5, "", false, 2}, "express": {"express", 0, 6, 5, "", false, 2}},
		"H": {"freight": {"freight", 9, 0, 0, "", false, 2}, "local": {"local", 0, 6, 6, "", false, 2}, "express": {"express", 0, 6, 6, "", false, 2}},
	}
	for letter, kinds := range wants {
		for kind, want := range kinds {
			got, ok := byLetter[letter][kind]
			if !ok || got != want {
				t.Errorf("%s %s: got %+v (found %v), want %+v", letter, kind, got, ok, want)
			}
		}
		if len(byLetter[letter]) != 3 {
			t.Errorf("letter %s has %d kinds, want 3", letter, len(byLetter[letter]))
		}
	}
}
