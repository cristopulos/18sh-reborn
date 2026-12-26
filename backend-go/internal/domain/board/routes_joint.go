package board

import (
	"context"
	"math/bits"
	"slices"
	"strconv"
)

// jointRoute is one train's candidate run in the 1862 joint solver.
type jointRoute struct {
	train      int
	stops      []int
	links      []link
	hexSeq     []string
	stopMask   hexes // every visited stop, for sharing and connectivity
	hexMask    hexes // every hex the run touches, for the house rule and subsidy
	first      int
	last       int
	firstAdj   string // hex next to an offboard end, when the end is an offboard
	lastAdj    string
	edges      int
	hasStation bool
	hasHome    bool
	kind       string
	eligible   []int // visited city/offboard stops
	towns      []int // visited towns
	fixedPaid  []int // paid stops when there is no M/N choice
	options    []jointOption
	maxValue   int
}

type jointOption struct {
	stops []int
	mask  hexes
	value int
}

type jointEval struct {
	valid   bool
	total   int
	revenue int
	subsidy int
	routes  []Route
}

type jointSolver struct {
	b       *Board
	def     *Def
	company string
	net     *network
	powers  []string
	ctx     context.Context
	trains  []Train
	cands   [][]*jointRoute
	home    int
	require bool
	link    bool
	// payment classes: stops in one offboard group share a class
	classOf    []int
	classValue []int
	classCount int
	maxCrow    int
	ticks      int
	timedOut   bool
	// suffix bounds for the branch and bound search
	top     []int
	homeIn  []bool
	best    jointEval
	hasBest bool
}

// BestJointRoutes finds the best joint set of runs for 1862. Routes of one
// company may share track and stops; a stop or offboard group is paid once
// across all routes. Local routes also earn a subsidy for hexes no other local
// route uses. The search stops at the context deadline with Proven false.
func (b *Board) BestJointRoutes(ctx context.Context, def *Def, company string, floated map[string]bool, powers ...string) Routes {
	trains := b.Running(def, company)
	result := Routes{Company: company, Proven: true, Routes: []Route{}}
	if len(trains) == 0 {
		return result
	}
	n, complete := b.network(ctx, def, company, floated)
	result.Proven = complete
	s := &jointSolver{b: b, def: def, company: company, net: n, powers: powers, ctx: ctx, trains: trains, home: -1}
	s.link = slices.Contains(powers, LondonLink)
	s.prepareClasses()
	s.findHome()
	s.maxCrow = s.crowMax()
	s.cands = make([][]*jointRoute, len(trains))
	for i, tr := range trains {
		if !s.checkTime() {
			break
		}
		cands, ok := s.enumerate(i, tr)
		if !ok {
			s.timedOut = true
			break
		}
		s.cands[i] = s.prune(cands, tr)
	}
	if !s.timedOut {
		s.prepareAll()
		s.top = make([]int, len(trains))
		s.homeIn = make([]bool, len(trains))
		for i := range trains {
			top := 0
			home := false
			for _, c := range s.cands[i] {
				if c.maxValue > top {
					top = c.maxValue
				}
				if c.hasHome {
					home = true
				}
			}
			s.top[i] = top
			s.homeIn[i] = home
		}
		s.search(0, make([]*jointRoute, len(trains)), 0, false)
	}
	if !s.hasBest {
		// Nothing was found (or time ran out before any leaf): return empty runs.
		s.best = s.emptyEval()
	}
	result.Proven = result.Proven && !s.timedOut
	result.Routes = s.best.routes
	result.Total = s.best.total
	result.Revenue = s.best.revenue
	result.Subsidy = s.best.subsidy
	return result
}

func (s *jointSolver) prepareClasses() {
	n := len(s.net.stops)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}
	first := map[string]int{}
	for i := range s.net.stops {
		for _, g := range s.net.stops[i].groups {
			if at, ok := first[g]; ok {
				union(at, i)
			} else {
				first[g] = i
			}
		}
	}
	ids := map[int]int{}
	s.classOf = make([]int, n)
	for i := range n {
		r := find(i)
		id, ok := ids[r]
		if !ok {
			id = len(ids)
			ids[r] = id
			s.classValue = append(s.classValue, s.net.stops[i].value)
		}
		s.classOf[i] = id
	}
	s.classCount = len(ids)
}

func (s *jointSolver) findHome() {
	for i := range s.net.stops {
		if s.net.stops[i].home {
			s.home = i
			s.require = true
			return
		}
	}
}

func (s *jointSolver) checkTime() bool {
	if s.timedOut {
		return false
	}
	s.ticks++
	if s.ticks%256 == 0 && s.ctx.Err() != nil {
		s.timedOut = true
	}
	return !s.timedOut
}

func (s *jointSolver) stopMaskOf(i int) hexes {
	var b hexes
	b[i/64] = 1 << (i % 64)
	return b
}

func (s *jointSolver) classMask(stops []int) hexes {
	var m hexes
	for _, st := range stops {
		c := s.classOf[st]
		m[c/64] |= 1 << (c % 64)
	}
	return m
}

func (s *jointSolver) maskValue(m hexes) int {
	v := 0
	for w := 0; w < 2; w++ {
		x := m[w]
		for x != 0 {
			bit := bits.TrailingZeros64(x)
			v += s.classValue[w*64+bit]
			x &= x - 1
		}
	}
	return v
}

func (s *jointSolver) stopValue(i int) int { return s.net.stops[i].value }

func (s *jointSolver) londonStop(i int) bool {
	if s.def.LondonGroup == "" {
		return false
	}
	return slices.Contains(s.net.stops[i].groups, s.def.LondonGroup)
}

func (s *jointSolver) groupConflict(groups map[string]bool, i int) bool {
	for _, g := range s.net.stops[i].groups {
		if groups[g] {
			return true
		}
	}
	return false
}

func (s *jointSolver) addGroups(groups map[string]bool, i int) []string {
	var added []string
	for _, g := range s.net.stops[i].groups {
		if !groups[g] {
			groups[g] = true
			added = append(added, g)
		}
	}
	return added
}

func (s *jointSolver) removeGroups(groups map[string]bool, added []string) {
	for _, g := range added {
		delete(groups, g)
	}
}

func (s *jointSolver) routeAt(trainIdx int, kind string, stops []int, links []link, hexSeq []string, stopMask, hexMask hexes, edges int, hasStation, hasHome bool) *jointRoute {
	last := stops[len(stops)-1]
	r := &jointRoute{train: trainIdx, stops: slices.Clone(stops), links: slices.Clone(links),
		hexSeq: slices.Clone(hexSeq), stopMask: stopMask, hexMask: hexMask,
		first: stops[0], last: last, edges: edges, hasStation: hasStation, hasHome: hasHome, kind: kind}
	if s.net.stops[r.first].off && len(hexSeq) >= 2 {
		r.firstAdj = hexSeq[1]
	}
	if s.net.stops[last].off && len(hexSeq) >= 2 {
		r.lastAdj = hexSeq[len(hexSeq)-2]
	}
	for _, id := range stops {
		if s.net.stops[id].town {
			r.towns = append(r.towns, id)
		} else {
			r.eligible = append(r.eligible, id)
		}
	}
	return r
}

// enumerate lists every legal run of one train. It reports false if time ran
// out before the list was complete.
func (s *jointSolver) enumerate(trainIdx int, tr Train) ([]*jointRoute, bool) {
	kind := tr.Kind
	var out []*jointRoute
	groups := map[string]bool{}
	visited := 0
	var dfs func(cur int, stops []int, links []link, hexSeq []string, stopMask, hexMask hexes, edges, cityCount, redCount, blueCount int, hasStation, hasHome bool)
	dfs = func(cur int, stops []int, links []link, hexSeq []string, stopMask, hexMask hexes, edges, cityCount, redCount, blueCount int, hasStation, hasHome bool) {
		visited++
		if visited%256 == 0 && !s.checkTime() {
			return
		}
		st := &s.net.stops[cur]
		endpoint := !st.town
		if kind == "local" && st.off {
			endpoint = false
		}
		if endpoint && len(stops) >= 2 && hasStation {
			out = append(out, s.routeAt(trainIdx, kind, stops, links, hexSeq, stopMask, hexMask, edges, hasStation, hasHome))
		}
		// A route may start at an offboard or a full city, but may not pass
		// through one: offboards are terminals and a full city without our
		// station blocks the way.
		if len(stops) > 1 && !st.through {
			return
		}
		if (kind == "local" || kind == "express") && cityCount >= tr.Visit {
			return
		}
		if kind == "freight" && edges >= tr.Distance {
			return
		}
		for _, l := range st.links {
			next := l.to
			nb := s.stopMaskOf(next)
			if stopMask.meets(nb) || hexMask.meets(l.hexes) {
				continue
			}
			ns := &s.net.stops[next]
			if kind == "local" && ns.off {
				continue
			}
			if s.groupConflict(groups, next) {
				continue
			}
			if ns.off && s.londonStop(next) && !s.link {
				continue
			}
			nc := cityCount
			if !ns.town {
				nc++
			}
			if (kind == "local" || kind == "express") && nc > tr.Visit {
				continue
			}
			nr, nblue := redCount, blueCount
			if ns.red {
				nr++
			}
			if ns.blue {
				nblue++
			}
			if nr > 1 || nblue > 1 {
				continue
			}
			ne := edges
			if kind == "freight" {
				ne += l.edges
				if ne > tr.Distance {
					continue
				}
			}
			added := s.addGroups(groups, next)
			seq := hexSeq
			if trk := l.track(); len(trk) > 1 {
				for _, seg := range trk[1:] {
					seq = append(seq, seg.Hex)
				}
			}
			dfs(next, append(stops, next), append(links, l), seq, stopMask.or(nb), hexMask.or(l.hexes),
				ne, nc, nr, nblue, hasStation || ns.station, hasHome || ns.home)
			s.removeGroups(groups, added)
			if s.timedOut {
				return
			}
		}
	}
	for start := range s.net.stops {
		if !s.checkTime() {
			return out, false
		}
		st := &s.net.stops[start]
		if st.town {
			continue
		}
		if kind == "local" && st.off {
			continue
		}
		if st.off && s.londonStop(start) && !s.link {
			continue
		}
		clear(groups)
		s.addGroups(groups, start)
		sm := s.stopMaskOf(start)
		hm := st.bit
		red, blue := 0, 0
		if st.red {
			red = 1
		}
		if st.blue {
			blue = 1
		}
		dfs(start, []int{start}, nil, []string{st.hex}, sm, hm, 0, 1, red, blue, st.station, st.home)
		if s.timedOut {
			return out, false
		}
	}
	return out, !s.timedOut
}

func maskSubset(a, b hexes) bool { return a.or(b) == b }
func maskEqual(a, b hexes) bool  { return a[0] == b[0] && a[1] == b[1] }
func maskCount(m hexes) int      { return bits.OnesCount64(m[0]) + bits.OnesCount64(m[1]) }

func (s *jointSolver) sameFreightEnds(a, c *jointRoute) bool {
	if a.first == c.first && a.last == c.last {
		return a.firstAdj == c.firstAdj && a.lastAdj == c.lastAdj
	}
	if a.first == c.last && a.last == c.first {
		return a.firstAdj == c.lastAdj && a.lastAdj == c.firstAdj
	}
	return false
}

// prune removes duplicate and dominated candidate runs for one train.
func (s *jointSolver) prune(cands []*jointRoute, tr Train) []*jointRoute {
	if len(cands) <= 1 {
		return cands
	}
	// First remove exact duplicates.
	seen := map[string]bool{}
	uniq := cands[:0]
	for _, c := range cands {
		key := c.stopMask.String() + "|" + c.hexMask.String() + "|" + strconv.Itoa(c.first) + ":" + strconv.Itoa(c.last)
		if seen[key] {
			continue
		}
		seen[key] = true
		uniq = append(uniq, c)
	}
	cands = uniq
	// Sort larger runs first so a superset is kept before its subsets.
	slices.SortStableFunc(cands, func(a, b *jointRoute) int {
		ca, cb := maskCount(a.stopMask), maskCount(b.stopMask)
		if ca != cb {
			return cb - ca
		}
		ha, hb := maskCount(a.hexMask), maskCount(b.hexMask)
		if ha != hb {
			return hb - ha
		}
		return a.first - b.first
	})
	if tr.Kind == "local" {
		kept := make([]*jointRoute, 0, len(cands))
		for _, c := range cands {
			if !s.checkTime() {
				kept = append(kept, c)
				continue
			}
			dominated := false
			for _, a := range kept {
				if maskEqual(a.hexMask, c.hexMask) && maskSubset(c.stopMask, a.stopMask) {
					dominated = true
					break
				}
			}
			if !dominated {
				kept = append(kept, c)
			}
		}
		return kept
	}
	if tr.Kind == "freight" {
		kept := make([]*jointRoute, 0, len(cands))
		for _, c := range cands {
			if !s.checkTime() {
				kept = append(kept, c)
				continue
			}
			dominated := false
			for _, a := range kept {
				if s.sameFreightEnds(a, c) && maskSubset(c.stopMask, a.stopMask) {
					dominated = true
					break
				}
			}
			if !dominated {
				kept = append(kept, c)
			}
		}
		return kept
	}
	// Express runs have no subsidy and no endpoint bonus: a superset of stops
	// is always at least as good.
	kept := make([]*jointRoute, 0, len(cands))
	for _, c := range cands {
		if !s.checkTime() {
			kept = append(kept, c)
			continue
		}
		dominated := false
		for _, a := range kept {
			if maskSubset(c.stopMask, a.stopMask) {
				dominated = true
				break
			}
		}
		if !dominated {
			kept = append(kept, c)
		}
	}
	return kept
}

// prepare computes each candidate's paid stops/options and upper bound.
func (s *jointSolver) prepare(tr Train, c *jointRoute) {
	if c.kind == "freight" {
		c.maxValue = s.stopValue(c.first) + s.stopValue(c.last) + s.maxCrow*30
		return
	}
	if c.kind == "local" {
		c.fixedPaid = slices.Clone(c.stops)
	} else {
		c.fixedPaid = slices.Clone(c.eligible)
	}
	mn := tr.Pay > 0 && tr.Pay != tr.Visit
	if mn {
		length := min(len(c.eligible), tr.Pay)
		if length == 0 {
			c.options = []jointOption{{}}
		} else {
			var comb []int
			var gen func(start int)
			gen = func(start int) {
				if len(comb) == length {
					opt := jointOption{stops: slices.Clone(comb)}
					opt.mask = s.classMask(opt.stops)
					opt.value = s.maskValue(opt.mask)
					c.options = append(c.options, opt)
					return
				}
				for i := start; i < len(c.eligible); i++ {
					comb = append(comb, c.eligible[i])
					gen(i + 1)
					comb = comb[:len(comb)-1]
				}
			}
			gen(0)
		}
		// Drop options whose class mask is contained in another option's mask.
		var kept []jointOption
		for i, o := range c.options {
			dom := false
			for j, p := range c.options {
				if i == j {
					continue
				}
				if maskSubset(o.mask, p.mask) && (!maskEqual(p.mask, o.mask) || j < i) {
					dom = true
					break
				}
			}
			if !dom {
				kept = append(kept, o)
			}
		}
		c.options = kept
	}
	// Upper bound: best paid values plus the largest possible local subsidy.
	vals := make([]int, 0, len(c.eligible))
	for _, id := range c.eligible {
		vals = append(vals, s.stopValue(id))
	}
	slices.Sort(vals)
	slices.Reverse(vals)
	pay := tr.Pay
	if pay == 0 || pay > len(vals) {
		pay = len(vals)
	}
	v := 0
	for i := 0; i < pay; i++ {
		v += vals[i]
	}
	if c.kind == "local" {
		for _, id := range c.towns {
			v += s.stopValue(id)
		}
		v += 10 * maskCount(c.hexMask)
	}
	c.maxValue = v
}

func (h hexes) String() string {
	return strconv.FormatUint(h[0], 16) + ":" + strconv.FormatUint(h[1], 16)
}

func (s *jointSolver) search(i int, chosen []*jointRoute, bound int, withHome bool) {
	if !s.checkTime() {
		return
	}
	if i == len(s.trains) {
		if s.require && !withHome {
			return
		}
		ev, ok, timeout := s.evaluate(chosen)
		if timeout {
			s.timedOut = true
			return
		}
		if ok && (!s.hasBest || ev.total > s.best.total) {
			s.best = ev
			s.hasBest = true
		}
		return
	}
	rem := 0
	homePossible := withHome
	for k := i; k < len(s.trains); k++ {
		rem += s.top[k]
		if s.homeIn[k] {
			homePossible = true
		}
	}
	if s.hasBest && bound+rem <= s.best.total {
		return
	}
	if s.require && !homePossible {
		return
	}
	cands := s.cands[i]
	for _, c := range cands {
		chosen[i] = c
		s.search(i+1, chosen, bound+c.maxValue, withHome || c.hasHome)
		if s.timedOut {
			return
		}
	}
	chosen[i] = nil
	s.search(i+1, chosen, bound, withHome)
}

// emptyEval is an answer with every train left unused.
func (s *jointSolver) emptyEval() jointEval {
	ev := jointEval{valid: true, routes: make([]Route, len(s.trains))}
	for i, tr := range s.trains {
		ev.routes[i] = Route{Train: tr.Name, Stops: []string{}, Track: []Segment{}}
	}
	return ev
}

// evaluate checks a complete choice of runs and works out its revenue and
// subsidy.
func (s *jointSolver) evaluate(choices []*jointRoute) (jointEval, bool, bool) {
	if !s.checkTime() {
		return jointEval{}, false, true
	}
	ev := jointEval{valid: true, routes: make([]Route, len(s.trains))}
	for i, tr := range s.trains {
		ev.routes[i] = Route{Train: tr.Name, Stops: []string{}, Track: []Segment{}}
	}
	var active []int
	for i, c := range choices {
		if c != nil {
			active = append(active, i)
		}
	}
	if len(active) == 0 {
		return ev, true, false
	}
	// Every route must contain a company station (already filtered) and at
	// least one must contain the home station.
	if s.require {
		home := false
		for _, i := range active {
			if choices[i].hasHome {
				home = true
				break
			}
		}
		if !home {
			return ev, false, false
		}
	}
	// Routes must be connected through shared stops.
	if len(active) > 1 {
		seen := map[int]bool{}
		var visit func(int)
		visit = func(i int) {
			if seen[i] {
				return
			}
			seen[i] = true
			for _, j := range active {
				if j != i && choices[i].stopMask.meets(choices[j].stopMask) {
					visit(j)
				}
			}
		}
		visit(active[0])
		if len(seen) != len(active) {
			return ev, false, false
		}
	}
	// Freight sets and their ends.
	var freightIdx []int
	for _, i := range active {
		if choices[i].kind == "freight" {
			freightIdx = append(freightIdx, i)
		}
	}
	freightPaid := map[int][]int{}
	freightBonus := map[int]int{}
	if len(freightIdx) > 0 {
		sets := s.freightSets(freightIdx, choices)
		nonpermSets := 0
		var nonpermSet []int
		for _, set := range sets {
			hasNonperm := false
			for _, i := range set {
				if s.trains[i].Distance < 6 {
					hasNonperm = true
				}
			}
			if hasNonperm {
				nonpermSets++
				nonpermSet = set
			}
		}
		if nonpermSets > 1 {
			return ev, false, false
		}
		if nonpermSets == 1 && len(sets) > 1 {
			allNonperm := true
			for _, i := range nonpermSet {
				if s.trains[i].Distance >= 6 {
					allNonperm = false
				}
			}
			if allNonperm {
				return ev, false, false
			}
		}
		for _, set := range sets {
			ends, ok := s.freightSetEnds(set, choices)
			if !ok {
				return ev, false, false
			}
			for _, i := range set {
				c := choices[i]
				var paid []int
				for _, e := range ends {
					if (e == c.first || e == c.last) && !slices.Contains(paid, e) {
						paid = append(paid, e)
					}
				}
				freightPaid[i] = paid
			}
			bonus := 20
			for _, e := range ends {
				if s.net.stops[e].blue {
					bonus = 30
					break
				}
			}
			dist := s.crowDistance(set, ends[0], ends[len(ends)-1], choices)
			freightBonus[set[0]] = dist * bonus
		}
	}
	// Fixed paid stops and M/N options.
	var fixedMask hexes
	routePaid := map[int][]int{}
	var mnIdx []int
	for _, i := range active {
		c := choices[i]
		switch c.kind {
		case "freight":
			routePaid[i] = freightPaid[i]
			fixedMask = fixedMask.or(s.classMask(freightPaid[i]))
		case "local", "express":
			tr := s.trains[i]
			if tr.Pay > 0 && tr.Pay != tr.Visit {
				mnIdx = append(mnIdx, i)
			} else {
				routePaid[i] = c.fixedPaid
				fixedMask = fixedMask.or(s.classMask(c.fixedPaid))
			}
		}
	}
	// Choose M/N options jointly to maximize the union of paid classes.
	chosenOpt := map[int]jointOption{}
	if len(mnIdx) > 0 {
		bestVal := -1
		cur := make([]jointOption, len(mnIdx))
		remTop := make([]int, len(mnIdx)+1)
		for k := len(mnIdx) - 1; k >= 0; k-- {
			best := 0
			for _, o := range choices[mnIdx[k]].options {
				if o.value > best {
					best = o.value
				}
			}
			remTop[k] = remTop[k+1] + best
		}
		var pick func(k int, mask hexes, val int) bool
		pick = func(k int, mask hexes, val int) bool {
			if !s.checkTime() {
				return false
			}
			if k == len(mnIdx) {
				if val > bestVal {
					bestVal = val
					for j := range mnIdx {
						chosenOpt[mnIdx[j]] = cur[j]
					}
				}
				return true
			}
			if val+remTop[k] <= bestVal {
				return true
			}
			for _, o := range choices[mnIdx[k]].options {
				cur[k] = o
				nm := mask.or(o.mask)
				if !pick(k+1, nm, s.maskValue(nm)) {
					return false
				}
			}
			return true
		}
		if !pick(0, fixedMask, s.maskValue(fixedMask)) {
			return ev, false, true
		}
		for _, i := range mnIdx {
			o := chosenOpt[i]
			paid := slices.Clone(o.stops)
			if choices[i].kind == "local" {
				paid = append(paid, choices[i].towns...)
			}
			routePaid[i] = paid
		}
	}
	// Assign each paid class once, in train order, and add freight bonuses.
	used := map[int]bool{}
	revenue := 0
	for _, i := range active {
		c := choices[i]
		val := 0
		for _, st := range routePaid[i] {
			cl := s.classOf[st]
			if used[cl] {
				continue
			}
			used[cl] = true
			val += s.classValue[cl]
		}
		val += freightBonus[i]
		ev.routes[i].Value = val
		ev.routes[i].Stops = make([]string, 0, len(c.stops))
		for _, st := range c.stops {
			ev.routes[i].Stops = append(ev.routes[i].Stops, s.net.stops[st].hex)
		}
		for _, l := range c.links {
			ev.routes[i].Track = append(ev.routes[i].Track, l.track()...)
		}
		revenue += val
	}
	// Local subsidy: 10 for each hex no other local route uses.
	subsidy := 0
	for _, i := range active {
		if choices[i].kind != "local" {
			continue
		}
		var other hexes
		for _, j := range active {
			if j != i && choices[j].kind == "local" {
				other = other.or(choices[j].hexMask)
			}
		}
		own := choices[i].hexMask.without(other)
		sub := maskCount(own) * 10
		ev.routes[i].Subsidy = sub
		subsidy += sub
	}
	ev.revenue = revenue
	ev.subsidy = subsidy
	ev.total = revenue + subsidy
	return ev, true, false
}

// freightSets mirrors the source's end-to-end grouping of freight routes.
func (s *jointSolver) freightSets(freightIdx []int, choices []*jointRoute) [][]int {
	stops := map[int][2]int{}
	for _, i := range freightIdx {
		c := choices[i]
		stops[i] = [2]int{c.first, c.last}
	}
	order := slices.Clone(freightIdx)
	firstRemaining := func() (int, bool) {
		for _, i := range order {
			if _, ok := stops[i]; ok {
				return i, true
			}
		}
		return 0, false
	}
	var getSetNode func(node, route int, stops map[int][2]int) []int
	var createOneway func(visited, route int, set []int, stops map[int][2]int) []int
	var createSet func(route int, set []int, stops map[int][2]int) []int
	getSetNode = func(node, route int, stops map[int][2]int) []int {
		delete(stops, route)
		if len(stops) == 0 {
			return nil
		}
		var routes []int
		for _, i := range order {
			if ep, ok := stops[i]; ok && (ep[0] == node || ep[1] == node) {
				routes = append(routes, i)
			}
		}
		if len(routes) == 1 {
			return createOneway(node, routes[0], []int{routes[0]}, stops)
		}
		if len(routes) > 1 {
			var branches [][]int
			for _, r := range routes {
				cp := map[int][2]int{}
				for k, v := range stops {
					cp[k] = v
				}
				branches = append(branches, createOneway(node, r, nil, cp))
			}
			chosen := -1
			for bi, b := range branches {
				for _, r := range b {
					if s.trains[r].Distance < 6 {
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
				delete(stops, r)
			}
			return branches[chosen]
		}
		return nil
	}
	createOneway = func(visited, route int, set []int, stops map[int][2]int) []int {
		set = append(set, route)
		ep := stops[route]
		if ep[0] != visited {
			set = append(set, getSetNode(ep[0], route, stops)...)
		}
		if ep[1] != visited {
			set = append(set, getSetNode(ep[1], route, stops)...)
		}
		return compactRoutes(set)
	}
	createSet = func(route int, set []int, stops map[int][2]int) []int {
		set = append(set, route)
		ep := stops[route]
		set = append(set, getSetNode(ep[0], route, stops)...)
		set = append(set, getSetNode(ep[1], route, stops)...)
		return compactRoutes(set)
	}
	var sets [][]int
	for _, i := range order {
		if s.trains[i].Distance < 6 {
			sets = append(sets, createSet(i, nil, stops))
			break
		}
	}
	for {
		next, ok := firstRemaining()
		if !ok {
			break
		}
		sets = append(sets, createSet(next, nil, stops))
	}
	return sets
}

func compactRoutes(in []int) []int {
	var out []int
	for _, x := range in {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func (s *jointSolver) freightSetEnds(set []int, choices []*jointRoute) ([]int, bool) {
	var order []int
	count := map[int]int{}
	for _, i := range set {
		c := choices[i]
		for _, e := range []int{c.first, c.last} {
			if count[e] == 0 {
				order = append(order, e)
			}
			count[e]++
		}
	}
	var ends []int
	for _, e := range order {
		if count[e] == 1 {
			ends = append(ends, e)
		}
	}
	if len(ends) == 1 {
		return nil, false
	}
	if len(ends) == 0 {
		if len(order) == 0 {
			return nil, false
		}
		ends = []int{order[0], order[0]}
	}
	return ends, true
}

func (s *jointSolver) adjustEnd(set []int, end int, choices []*jointRoute) string {
	st := &s.net.stops[end]
	if !st.off {
		return st.hex
	}
	for _, i := range set {
		c := choices[i]
		if !slices.Contains(c.stops, end) {
			continue
		}
		if len(c.hexSeq) < 2 {
			return st.hex
		}
		if c.hexSeq[0] == st.hex {
			return c.hexSeq[1]
		}
		return c.hexSeq[len(c.hexSeq)-2]
	}
	return st.hex
}

func doubleHeight(coord string) (int, int) {
	if coord == "" {
		return 0, 0
	}
	x := int(coord[0] - 'A')
	n, _ := strconv.Atoi(coord[1:])
	return x, n
}

// crowPair counts the hexes between two others in a straight line. It is -1
// for the same hex, so that a run into a single hex beside an offboard has none.
func crowPair(a, b string) int {
	if a == b {
		return -1
	}
	xa, ya := doubleHeight(a)
	xb, yb := doubleHeight(b)
	dx := xa - xb
	if dx < 0 {
		dx = -dx
	}
	dy := ya - yb
	if dy < 0 {
		dy = -dy
	}
	half := (dy - dx) / 2
	if half < 0 {
		half = 0
	}
	d := dx + half - 1
	if d < 0 {
		d = 0
	}
	return d
}

func (s *jointSolver) crowDistance(set []int, a, b int, choices []*jointRoute) int {
	ha := s.adjustEnd(set, a, choices)
	hb := s.adjustEnd(set, b, choices)
	d := crowPair(ha, hb)
	if ha != s.net.stops[a].hex {
		d++
	}
	if hb != s.net.stops[b].hex {
		d++
	}
	return max(0, d)
}

func (s *jointSolver) crowMax() int {
	maxD := 0
	for i := range s.def.Hexes {
		for j := i; j < len(s.def.Hexes); j++ {
			if d := crowPair(s.def.Hexes[i].Coord, s.def.Hexes[j].Coord); d > maxD {
				maxD = d
			}
		}
	}
	// Each offboard end may add one for the off-map hex itself.
	return maxD + 2
}

// prepareAll computes candidate options and bounds after pruning.
func (s *jointSolver) prepareAll() {
	for i, tr := range s.trains {
		for _, c := range s.cands[i] {
			s.prepare(tr, c)
		}
		slices.SortStableFunc(s.cands[i], func(a, b *jointRoute) int {
			if a.maxValue != b.maxValue {
				return b.maxValue - a.maxValue
			}
			return maskCount(b.stopMask) - maskCount(a.stopMask)
		})
	}
}
