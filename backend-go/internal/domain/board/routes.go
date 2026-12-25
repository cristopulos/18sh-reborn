package board

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"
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
func (b *Board) BestRoutes(ctx context.Context, def *Def, company string, floated map[string]bool) Routes {
	n := b.network(def, company, floated)
	trains := b.Running(def, company)
	slices.SortStableFunc(trains, func(x, y Train) int { return y.reach() - x.reach() })
	result := Routes{Company: company, Proven: true, Routes: []Route{}}
	if len(trains) == 0 {
		return result
	}

	s := &search{network: n, ctx: ctx, limit: trains[0].reach()}
	s.enumerate()
	truncated := s.stopped
	s.stopped = false
	sort.Slice(s.found, func(i, j int) bool { return s.found[i].value > s.found[j].value })
	picked := s.combine(trains)

	result.Proven = !truncated && !s.stopped
	for i, train := range trains {
		route := Route{Train: train.Name, Stops: []string{}, Track: []Segment{}}
		if picked[i] >= 0 {
			run := s.found[picked[i]]
			route.Value = run.value
			route.Stops, route.Track = n.trace(run)
		}
		result.Total += route.Value
		result.Routes = append(result.Routes, route)
	}
	return result
}

// sides is a set of hex sides; a map has at most 128 inner ones.
type sides [2]uint64

var full = sides{^uint64(0), ^uint64(0)}

func (s sides) with(i int) sides    { s[i/64] |= 1 << (i % 64); return s }
func (s sides) or(o sides) sides    { return sides{s[0] | o[0], s[1] | o[1]} }
func (s sides) meets(o sides) bool  { return s[0]&o[0]|s[1]&o[1] != 0 }
func (s sides) inside(o sides) bool { return s[0]&^o[0]|s[1]&^o[1] == 0 }

// hexes is a set of positions in Def.Hexes, at most 64.
type hexes uint64

// link is track joining two stops without passing another.
type link struct {
	to    int
	used  sides
	hexes hexes // all but the one it starts from
	track []Segment
}

type stop struct {
	hex     string
	bit     hexes
	value   int
	through bool // trains of the company may pass
	links   []link
}

type network struct {
	stops    []stop
	stations []int // stops with the company's stations
}

func (b *Board) tileOn(def *Def, hex *Hex) Tile {
	placed, ok := b.Tiles[hex.Coord]
	if !ok {
		return hex.Tile
	}
	tile := def.Tile(placed.Tile)
	if tile == nil {
		return hex.Tile
	}
	turned := *tile
	turned.Edges = make([]int, len(tile.Edges))
	for i, e := range tile.Edges {
		turned.Edges[i] = (e + placed.Rot) % 6
	}
	turned.Paths = make([][2]int, len(tile.Paths))
	for i, p := range tile.Paths {
		turned.Paths[i] = [2]int{(p[0] + placed.Rot) % 6, (p[1] + placed.Rot) % 6}
	}
	return turned
}

// steps are the column and row offsets across each edge.
var steps = [6][2]int{{0, 2}, {-1, 1}, {-1, -1}, {0, -2}, {1, -1}, {1, 1}}

func neighbor(coord string, edge int) string {
	row, _ := strconv.Atoi(coord[1:])
	return string(rune(int(coord[0])+steps[edge][0])) + strconv.Itoa(row+steps[edge][1])
}

// value reads a stop's revenue in the current phase.
func (b *Board) value(def *Def, tile Tile) int {
	values := strings.Split(tile.Revenue, "/")
	step := 0
	if len(values) > 1 {
		step = min(def.Trains[b.newest(def)].Step, len(values)-1)
	}
	v, _ := strconv.Atoi(values[step])
	return v
}

func (b *Board) network(def *Def, company string, floated map[string]bool) *network {
	n := &network{}
	tiles := map[string]Tile{}
	at := map[string]int{} // hex → stop
	bits := map[string]hexes{}
	for i := range def.Hexes {
		hex := &def.Hexes[i]
		tile := b.tileOn(def, hex)
		tiles[hex.Coord] = tile
		bits[hex.Coord] = 1 << i
		if tile.Kind == "" || len(tile.Edges) == 0 {
			continue
		}
		at[hex.Coord] = len(n.stops)
		s := stop{hex: hex.Coord, bit: bits[hex.Coord], value: b.value(def, tile), through: tile.Kind != "offboard"}
		if tile.Kind == "city" {
			stations := slices.Clone(b.Tokens[hex.Coord])
			for name, home := range def.Homes {
				if home == hex.Coord && floated[name] {
					stations = append(stations, name)
				}
			}
			own := slices.Contains(stations, company)
			s.through = own || len(stations) < tile.Slots
			if own {
				n.stations = append(n.stations, len(n.stops))
			}
		}
		n.stops = append(n.stops, s)
	}

	ids := map[string]int{}
	side := func(coord string, edge int) int {
		if edge > 2 {
			coord, edge = neighbor(coord, edge), edge-3
		}
		key := coord + ":" + strconv.Itoa(edge)
		if _, ok := ids[key]; !ok {
			ids[key] = len(ids)
		}
		return ids[key]
	}

	for from := range n.stops {
		var follow func(coord string, edge int, used sides, seen hexes, track []Segment)
		// follow leaves coord over edge and goes on to every stop in reach.
		follow = func(coord string, edge int, used sides, seen hexes, track []Segment) {
			next := neighbor(coord, edge)
			tile, ok := tiles[next]
			in := (edge + 3) % 6
			if !ok || !slices.Contains(tile.Edges, in) && !slices.ContainsFunc(tile.Paths, func(p [2]int) bool { return p[0] == in || p[1] == in }) {
				return
			}
			if seen&bits[next] != 0 {
				return
			}
			seen |= bits[next]
			used = used.or(sides{}.with(side(coord, edge)))
			if slices.Contains(tile.Edges, in) {
				n.stops[from].add(link{at[next], used, seen &^ n.stops[from].bit, append(slices.Clone(track), Segment{next, in, Stop})})
			}
			for _, p := range tile.Paths {
				for i, a := range p {
					if a == in {
						follow(next, p[1-i], used, seen, append(slices.Clone(track), Segment{next, in, p[1-i]}))
					}
				}
			}
		}
		coord := n.stops[from].hex
		for _, edge := range tiles[coord].Edges {
			follow(coord, edge, sides{}, n.stops[from].bit, []Segment{{coord, Stop, edge}})
		}
	}
	return n
}

// add keeps a link unless another one reaches the same stop on part of its
// track, which is always at least as good.
func (s *stop) add(l link) {
	for _, have := range s.links {
		if have.to == l.to && have.used.inside(l.used) {
			return
		}
	}
	s.links = slices.DeleteFunc(s.links, func(have link) bool {
		return have.to == l.to && l.used.inside(have.used)
	})
	s.links = append(s.links, l)
}

// run is a possible route.
type run struct {
	used  sides
	value int
	stops int
}

// maxRuns bounds memory and leaves time to combine the runs. Real boards have
// a few thousand.
const maxRuns = 1_000_000

type search struct {
	*network
	ctx     context.Context
	limit   int // most stops of any train
	found   []run
	stopped bool
	ticks   int
}

func (s *search) timeUp() bool {
	if s.ticks++; s.ticks%4096 == 0 && s.ctx.Err() != nil {
		s.stopped = true
	}
	return s.stopped
}

// enumerate lists every route once.
func (s *search) enumerate() {
	s.walk(full, func(r run, _, _ []link) {
		if len(s.found) == maxRuns {
			s.stopped = true
			return
		}
		s.found = append(s.found, r)
	})
}

// walk visits every route within the allowed hex sides as two arms from its first station. To see each
// route once, the second arm starts with an earlier link than the first, and
// stations already dealt with are left out.
func (s *search) walk(allowed sides, visit func(r run, first, second []link)) {
	var visited hexes
	for _, station := range s.stations {
		visited |= s.stops[station].bit
		var first, second []link
		var extend func(at int, r run, visited hexes, arm *[]link, below int)
		extend = func(at int, r run, visited hexes, arm *[]link, below int) {
			if s.timeUp() || r.stops == s.limit {
				return
			}
			if at != station && !s.stops[at].through {
				return
			}
			for i, l := range s.stops[at].links {
				if len(*arm) == 0 && i >= below {
					break
				}
				if visited&l.hexes != 0 || !l.used.inside(allowed) {
					continue
				}
				next := run{r.used.or(l.used), r.value + s.stops[l.to].value, r.stops + 1}
				*arm = append(*arm, l)
				visit(next, first, second)
				extend(l.to, next, visited|l.hexes, arm, 0)
				if arm == &first {
					start := slices.IndexFunc(s.stops[station].links, func(x link) bool {
						return x.to == first[0].to && x.used == first[0].used
					})
					extend(station, next, visited|l.hexes, &second, start)
				}
				*arm = (*arm)[:len(*arm)-1]
			}
		}
		extend(station, run{value: s.stops[station].value, stops: 1}, visited, &first, len(s.stops[station].links))
	}
}

// combine picks a run for each train (-1 for none) with the highest total.
// The trains come longest first, the runs most valuable first.
func (s *search) combine(trains []Train) []int {
	best, bestTotal := make([]int, len(trains)), 0
	for i := range best {
		best[i] = -1
	}
	// rest[i] is the most that trains i and later can earn.
	rest := make([]int, len(trains)+1)
	for i := len(trains) - 1; i >= 0; i-- {
		at := slices.IndexFunc(s.found, func(r run) bool { return r.stops <= trains[i].reach() })
		if at >= 0 {
			rest[i] = s.found[at].value
		}
		rest[i] += rest[i+1]
	}
	picked := slices.Clone(best)
	var pick func(i, from int, used sides, total int)
	pick = func(i, from int, used sides, total int) {
		if total > bestTotal {
			bestTotal = total
			copy(best, picked)
		}
		if i == len(trains) {
			return
		}
		for k := from; k < len(s.found); k++ {
			r := &s.found[k]
			if total+r.value+rest[i+1] <= bestTotal || s.timeUp() {
				break
			}
			if r.stops > trains[i].reach() || r.used.meets(used) {
				continue
			}
			picked[i] = k
			next := 0
			if i+1 < len(trains) && trains[i+1].reach() == trains[i].reach() {
				next = k + 1
			}
			pick(i+1, next, used.or(r.used), total+r.value)
			picked[i] = -1
		}
		if total+rest[i+1] > bestTotal { // this train stays idle
			pick(i+1, 0, used, total)
		}
	}
	pick(0, 0, sides{}, 0)
	return best
}

// trace recovers the stops and track of a run.
func (n *network) trace(r run) (stops []string, track []Segment) {
	s := &search{network: n, ctx: context.Background(), limit: r.stops}
	s.walk(r.used, func(have run, first, second []link) {
		if stops != nil || have != r {
			return
		}
		start := first[0].track[0].Hex
		stops = []string{start}
		for _, l := range second {
			stops = append(stops, n.stops[l.to].hex)
			track = append(track, l.track...)
		}
		slices.Reverse(stops)
		for _, l := range first {
			stops = append(stops, n.stops[l.to].hex)
			track = append(track, l.track...)
		}
	})
	return stops, track
}
