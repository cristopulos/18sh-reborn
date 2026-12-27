package board_test

// Randomized tests for the map/board layer.
//
// A seedable generator builds a random board for each variant by offering
// random tile and station edits to Board.Apply and keeping only the edits the
// engine accepts. After every accepted edit the test checks that:
//   - the inverse edit restores the exact prior board (a JSON snapshot), and
//     the original edit redoes it;
//   - encoding the board and decoding it again (the same JSON path the save
//     file uses), and saving/loading it through persistence.Repository, round
//     trips to the same board;
//   - a refused edit changes nothing.
//
// On every generated state the production BestRoutes is compared with a slow
// exhaustive oracle written for this test from the variant rules. The oracle
// shares no bounds, pruning, caching or dominance logic with production.
//
// The normal run uses a fixed number of states per variant and fixed seeds.
// For a longer run set any of:
//
//	MAP_RANDOM_STATES=200   states per variant
//	MAP_RANDOM_SEED=5000    seed of the first state (the next ones count up)
//	MAP_RANDOM_VARIANTS=1846,18USA
//
//	MAP_RANDOM_STATES=200 MAP_RANDOM_SEED=1 go test ./internal/domain/board \
//	    -run TestRandomMapRoutesAndEdits -v -timeout 0

import (
	"context"
	"encoding/json"
	"fmt"
	"math/bits"
	"math/rand"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	. "18sh-backend/internal/domain/board"
	"18sh-backend/internal/infrastructure/persistence"
)

const (
	defaultMapRandomStates = 50
	defaultMapRandomSeed   = 1

	testGaugeBroad  uint8 = 1
	testGaugeNarrow uint8 = 2
	testGaugeDual   uint8 = 4
)

var randomMapVariants = []string{"1830", "1846", "1849", "1860", "1862", "1889 Shikkoku", "18USA"}

func envInt(name string, fallback int) int {
	text := os.Getenv(name)
	if text == "" {
		return fallback
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		panic(fmt.Sprintf("%s=%q is not a number", name, text))
	}
	return n
}

func containsMapWord(list, word string) bool {
	for _, part := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' }) {
		if part == word {
			return true
		}
	}
	return false
}

// testValueStep works out a train's off-board value index in the current
// phase without the production value function.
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

func testStopValue(def *Def, b *Board, train, revenue string) int {
	parts := strings.Split(revenue, "/")
	step := max(0, testValueStep(def, b.Newest, train))
	n, _ := strconv.Atoi(parts[min(step, len(parts)-1)])
	return n
}

func addWalkValues(dst *[4]int, revenue string, extra int) {
	parts := strings.Split(revenue, "/")
	for s := range dst {
		n, _ := strconv.Atoi(parts[min(s, len(parts)-1)])
		dst[s] += n + extra
	}
}

func testReach(t Train) int {
	if t.Visit > 0 {
		return t.Visit
	}
	if t.Stops > 0 {
		return t.Stops
	}
	if t.Distance > 0 {
		return t.Distance
	}
	return 1<<31 - 1
}

// ---- independent grid and board lookups -----------------------------------

var (
	testFlatSteps        = [6][2]int{{0, 2}, {-1, 1}, {-1, -1}, {0, -2}, {1, -1}, {1, 1}}
	testPointySteps      = [6][2]int{{1, -1}, {0, -2}, {-1, -1}, {-1, 1}, {0, 2}, {1, 1}}
	testSwappedFlatSteps = [6][2]int{{2, 0}, {1, -1}, {-1, -1}, {-2, 0}, {-1, 1}, {1, 1}}
)

func testLetterIndex(b byte) int {
	if b >= 'a' && b <= 'z' {
		return -int(b-'a') - 1
	}
	return int(b - 'A')
}

func testLetterName(i int) byte {
	if i >= 0 {
		return byte('A' + i)
	}
	return byte('a' + (-i - 1))
}

func testNeighbor(def *Def, coord string, edge int) string {
	step := testFlatSteps[edge]
	if def.Pointy {
		step = testPointySteps[edge]
	} else if def.SwapAxes {
		step = testSwappedFlatSteps[edge]
	}
	number, _ := strconv.Atoi(coord[1:])
	return string(testLetterName(testLetterIndex(coord[0])+step[0])) + strconv.Itoa(number+step[1])
}

func testArea(hex *Hex) string {
	if hex == nil {
		return ""
	}
	if hex.Group != "" {
		return hex.Group
	}
	return hex.Coord
}

func testTileOn(b *Board, def *Def, hex *Hex) Tile {
	if hex == nil {
		return Tile{}
	}
	if hex.Tile.Color == "red" && b.Values[testArea(hex)] != "" {
		tile := hex.Tile
		tile.Revenue = b.Values[testArea(hex)]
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

func testMatchStop(old TileStop, to []TileStop, fallback int) int {
	if len(to) == 1 {
		return 0
	}
	best, score := -1, 0
	for i, st := range to {
		n := 0
		for _, e := range old.Edges {
			if slicesContainsInt(st.Edges, e) {
				n++
			}
		}
		if n > score {
			best, score = i, n
		}
	}
	if best < 0 {
		if fallback >= 0 && fallback < len(to) {
			return fallback
		}
		return 0
	}
	return best
}

func slicesContainsInt(list []int, x int) bool {
	for _, v := range list {
		if v == x {
			return true
		}
	}
	return false
}

func testHomeStop(b *Board, def *Def, company string) int {
	if s, ok := b.HomeStops[company]; ok {
		return s
	}
	base := 0
	if s, ok := def.HomeStop[company]; ok {
		base = s
	}
	hex := def.Hex(def.Homes[company])
	if hex == nil {
		return base
	}
	oldStops := hex.Tile.Stops()
	if base < 0 || base >= len(oldStops) {
		return base
	}
	newStops := testTileOn(b, def, hex).Stops()
	if len(newStops) == 1 {
		return 0
	}
	return testMatchStop(oldStops[base], newStops, base)
}

func testStationsOn(b *Board, coord string, tile Tile, stop int) []string {
	if stop > 0 {
		return append([]string(nil), b.Tokens[stopKey(coord, stop)]...)
	}
	stations := append([]string(nil), b.Tokens[coord]...)
	if len(tile.More) == 0 {
		for n := 1; n < 8; n++ {
			stations = append(stations, b.Tokens[stopKey(coord, n)]...)
		}
	}
	return stations
}

func testHomeStation(b *Board, floated map[string]bool, company string) bool {
	switch b.Homes[company] {
	case HomeStation, HomeRemoved:
		return true
	case HomeFree:
		return false
	}
	return floated[company]
}

func boardSnapshot(t *testing.T, b *Board) string {
	t.Helper()
	data, err := json.Marshal(b)
	if err != nil {
		t.Fatalf("marshal board: %v", err)
	}
	return string(data)
}

// editUndoRedoes reports whether applying e then inv on a copy of b restores
// the exact snapshot. Tile upgrades can move stations ambiguously (one new
// city can carry the connections of two old cities), so the generator only
// offers upgrades whose inverse restores the stations exactly.
func editUndoRedoes(b *Board, def *Def, floated map[string]bool, e, inv Edit) bool {
	data, err := json.Marshal(b)
	if err != nil {
		return false
	}
	clone := New()
	if err := json.Unmarshal(data, clone); err != nil {
		return false
	}
	if clone.Apply(def, e, floated) != nil {
		return false
	}
	if clone.Apply(def, inv, floated) != nil {
		return false
	}
	after, err := json.Marshal(clone)
	return err == nil && string(after) == string(data)
}

func floatsOf(def *Def) map[string]bool {
	f := map[string]bool{}
	for name := range def.Homes {
		f[name] = true
	}
	return f
}

// ---- generator through Board.Apply ----------------------------------------

type mapStats struct {
	states      int
	edits       int
	tiles       int
	upgrades    int
	tokens      int
	bonuses     int
	values      int
	powers      int
	plainTiles  int
	multiTiles  int
	haltTiles   int
	specialHex  int
	earned      int
	withTrains  int
	withPowers  int
	withBonuses int
}

type editChecker struct {
	t        *testing.T
	repo     *persistence.Repository
	def      *Def
	b        *Board
	variant  string
	seed     int64
	stateIdx int
	floated  map[string]bool
	edits    []Edit
	stats    *mapStats
}

func (c *editChecker) fail(format string, args ...any) {
	c.t.Helper()
	prefix := fmt.Sprintf("%s seed %d state %d: ", c.variant, c.seed, c.stateIdx)
	c.t.Fatalf(prefix+format, args...)
}

// tryEdit offers e to Apply and, when accepted and changing the board, checks
// that the exact inverse restores the prior snapshot, that the original edit
// redoes it, that a JSON encode/decode round trips, and that the persistence
// save/load round trips.
func (c *editChecker) tryEdit(e Edit, inv Edit) bool {
	before := boardSnapshot(c.t, c.b)
	if err := c.b.Apply(c.def, e, c.floated); err != nil {
		if after := boardSnapshot(c.t, c.b); after != before {
			c.fail("refused edit %+v changed the board", e)
		}
		return false
	}
	after := boardSnapshot(c.t, c.b)
	if after == before {
		return false // accepted no-op
	}
	// Encode/decode exactly as the map file load path does.
	loaded := New()
	if err := json.Unmarshal([]byte(after), loaded); err != nil {
		c.fail("json round trip of %+v: %v", e, err)
	}
	if got := boardSnapshot(c.t, loaded); got != after {
		c.fail("json round trip of %+v differs\nboard: %s\nloaded: %s", e, after, got)
	}
	if err := c.repo.SaveBoard("random", c.b); err != nil {
		c.fail("SaveBoard after %+v: %v", e, err)
	}
	saved, err := c.repo.LoadBoard("random")
	if err != nil {
		c.fail("LoadBoard after %+v: %v", e, err)
	}
	if got := boardSnapshot(c.t, saved); got != after {
		c.fail("save/load round trip of %+v differs\nboard: %s\nloaded: %s", e, after, got)
	}
	if err := c.b.Apply(c.def, inv, c.floated); err != nil {
		c.fail("undo %+v of %+v refused: %v", inv, e, err)
	}
	if got := boardSnapshot(c.t, c.b); got != before {
		c.fail("undo %+v of %+v did not restore the board\nbefore: %s\nafter:  %s\nundone: %s", inv, e, before, after, got)
	}
	if err := c.b.Apply(c.def, e, c.floated); err != nil {
		c.fail("redo of %+v refused after undo: %v", e, err)
	}
	if got := boardSnapshot(c.t, c.b); got != after {
		c.fail("redo of %+v differs after undo", e)
	}
	c.edits = append(c.edits, e)
	c.countEdit(e)
	return true
}

func (c *editChecker) countEdit(e Edit) {
	c.stats.edits++
	switch e.Op {
	case "tile":
		tile := c.def.Tile(e.Tile)
		if tile == nil || e.Tile == "" {
			return
		}
		c.stats.tiles++
		stops := tile.Stops()
		if len(stops) == 1 && stops[0].Kind == "" {
			c.stats.plainTiles++
		}
		if len(stops) > 1 || len(tile.Joins) > 0 {
			c.stats.multiTiles++
		}
		for _, st := range stops {
			if st.Kind == "halt" {
				c.stats.haltTiles++
				break
			}
		}
	case "token":
		if e.On {
			c.stats.tokens++
		}
	case "bonus":
		if e.On {
			c.stats.bonuses++
		}
	case "value":
		c.stats.values++
	case "power":
		if e.On {
			c.stats.powers++
		}
	}
}

func nextTileColor(color string) string {
	switch color {
	case "white", "":
		return "yellow"
	case "yellow":
		return "green"
	case "green":
		return "brown"
	case "brown":
		return "gray"
	}
	return ""
}

func tileFits1860Test(tile Tile, hex *Hex) bool {
	if tile.Label != "" || hex.Tile.Label != "" {
		return tile.Label == hex.Tile.Label
	}
	counts := func(t Tile) (large, small int) {
		for _, st := range t.Stops() {
			switch st.Kind {
			case "city":
				large++
			case "town", "halt":
				small++
			}
		}
		return
	}
	l, sm := counts(tile)
	hl, hs := counts(hex.Tile)
	return l == hl && sm == hs
}

func (c *editChecker) labelFits1862(tile Tile, hex *Hex, cur Tile) bool {
	if tile.Label == cur.Label {
		return true
	}
	for _, change := range c.def.LabelChanges {
		if change.Hex == hex.Coord && change.From == cur.Label && change.To == tile.Label {
			return true
		}
	}
	return false
}

func (c *editChecker) tileAllowed(tile Tile, hex *Hex, cur Tile) bool {
	if tile.ID == "" {
		return false
	}
	if tile.Hex != "" && tile.Hex != hex.Coord {
		return false
	}
	if tile.Port && !hex.Port {
		return false
	}
	if tile.Fits != "" {
		return false // only offered by the feature edits, like Show all tiles
	}
	if c.def.UpgradeMode == "1860" {
		return tileFits1860Test(tile, hex)
	}
	if c.def.UpgradeMode == "1862" {
		return c.labelFits1862(tile, hex, cur)
	}
	return tile.Label == cur.Label
}

func (c *editChecker) chooseRotation(r *rand.Rand, hex *Hex, tile Tile) int {
	if tile.Fixed {
		return 0
	}
	bestScore := -1 << 20
	var pops []int
	for rot := 0; rot < 6; rot++ {
		turned := rotateTile(tile, rot)
		score := 0
		for e := 0; e < 6; e++ {
			if !hasExit(turned, e) {
				continue
			}
			next := testNeighbor(c.def, hex.Coord, e)
			nh := c.def.Hex(next)
			if nh == nil {
				score -= 4
				continue
			}
			if testClosed(c.def, hex.Coord, e) {
				score -= 6
			}
			if hasExit(testTileOn(c.b, c.def, nh), (e+3)%6) {
				score += 5
			}
		}
		if score > bestScore {
			bestScore = score
			pops = pops[:0]
			pops = append(pops, rot)
		} else if score == bestScore {
			pops = append(pops, rot)
		}
	}
	return pops[r.Intn(len(pops))]
}

func (c *editChecker) tryTileEdit(r *rand.Rand, coord, tileID string) bool {
	hex := c.def.Hex(coord)
	if hex == nil {
		return false
	}
	tile := c.def.Tile(tileID)
	if tile == nil {
		return false
	}
	rot := c.chooseRotation(r, hex, *tile)
	e := Edit{Op: "tile", Hex: coord, Tile: tileID, Rot: rot}
	prior, had := c.b.Tiles[coord]
	inv := Edit{Op: "tile", Hex: coord}
	if had {
		inv.Tile, inv.Rot = prior.Tile, prior.Rot
	}
	if !editUndoRedoes(c.b, c.def, c.floated, e, inv) {
		return false
	}
	return c.tryEdit(e, inv)
}

func (c *editChecker) chooseTileHex(r *rand.Rand) *Hex {
	var all, placed, frontier []*Hex
	for i := range c.def.Hexes {
		hex := &c.def.Hexes[i]
		if hex.Tile.Color == "gray" || hex.Tile.Color == "red" || hex.Tile.Color == "blue" {
			continue
		}
		cur := testTileOn(c.b, c.def, hex)
		if nextTileColor(cur.Color) == "" {
			continue
		}
		all = append(all, hex)
		_, has := c.b.Tiles[hex.Coord]
		if has {
			placed = append(placed, hex)
		}
		join := false
		for e := 0; e < 6; e++ {
			if testClosed(c.def, hex.Coord, e) {
				continue
			}
			next := testNeighbor(c.def, hex.Coord, e)
			nh := c.def.Hex(next)
			if nh == nil {
				continue
			}
			if hasExit(testTileOn(c.b, c.def, nh), (e+3)%6) {
				join = true
				break
			}
		}
		for _, home := range c.def.Homes {
			if home != "" && home == hex.Coord {
				join = true
			}
		}
		for n := 0; n < 8 && !join; n++ {
			if len(c.b.Tokens[stopKey(hex.Coord, n)]) > 0 {
				join = true
			}
		}
		if join {
			frontier = append(frontier, hex)
		}
	}
	pool := all
	if r.Intn(100) < 80 && len(frontier) > 0 {
		pool = frontier
	}
	if len(placed) > 0 && r.Intn(100) < 40 {
		pool = placed
	}
	if len(pool) == 0 {
		pool = all
	}
	if len(pool) == 0 {
		return nil
	}
	return pool[r.Intn(len(pool))]
}

func (c *editChecker) randomTileEdit(r *rand.Rand) bool {
	for tries := 0; tries < 30; tries++ {
		hex := c.chooseTileHex(r)
		if hex == nil {
			return false
		}
		cur := testTileOn(c.b, c.def, hex)
		color := nextTileColor(cur.Color)
		var options []Tile
		for _, tile := range c.def.Tiles {
			if tile.Color != color || !c.tileAllowed(tile, hex, cur) {
				continue
			}
			options = append(options, tile)
		}
		if len(options) == 0 {
			continue
		}
		tile := options[r.Intn(len(options))]
		rot := c.chooseRotation(r, hex, tile)
		e := Edit{Op: "tile", Hex: hex.Coord, Tile: tile.ID, Rot: rot}
		prior, had := c.b.Tiles[hex.Coord]
		inv := Edit{Op: "tile", Hex: hex.Coord}
		if had {
			inv.Tile, inv.Rot = prior.Tile, prior.Rot
		}
		if !editUndoRedoes(c.b, c.def, c.floated, e, inv) {
			continue
		}
		if c.tryEdit(e, inv) {
			if had {
				c.stats.upgrades++
			}
			return true
		}
	}
	return false
}

func tokenInverse(b *Board, def *Def, e Edit) Edit {
	if e.On {
		if def.Homes[e.Company] == e.Hex {
			return Edit{Op: "token", Hex: e.Hex, Company: e.Company, On: true, Stop: testHomeStop(b, def, e.Company)}
		}
		return Edit{Op: "token", Hex: e.Hex, Company: e.Company, On: false}
	}
	for n := 0; n < 8; n++ {
		if containsString(b.Tokens[stopKey(e.Hex, n)], e.Company) {
			return Edit{Op: "token", Hex: e.Hex, Company: e.Company, On: true, Stop: n}
		}
	}
	return Edit{Op: "token", Hex: e.Hex, Company: e.Company, On: false}
}

func containsString(list []string, x string) bool {
	for _, s := range list {
		if s == x {
			return true
		}
	}
	return false
}

func (c *editChecker) tryTokenEdit(r *rand.Rand, coord, company string, on bool, stop int) bool {
	hex := c.def.Hex(coord)
	if hex == nil || company == "" {
		return false
	}
	tile := testTileOn(c.b, c.def, hex)
	stops := tile.Stops()
	if stop < 0 || stop >= len(stops) || stops[stop].Kind != "city" {
		return false
	}
	e := Edit{Op: "token", Hex: coord, Company: company, On: on, Stop: stop}
	inv := tokenInverse(c.b, c.def, e)
	return c.tryEdit(e, inv)
}

func (c *editChecker) randomTokenEdit(r *rand.Rand, companies []string) bool {
	type spot struct {
		coord string
		slots []int
	}
	var spots []spot
	for i := range c.def.Hexes {
		hex := &c.def.Hexes[i]
		tile := testTileOn(c.b, c.def, hex)
		var slots []int
		for i, st := range tile.Stops() {
			if st.Kind == "city" {
				slots = append(slots, i)
			}
		}
		if len(slots) > 0 {
			spots = append(spots, spot{hex.Coord, slots})
		}
	}
	if len(spots) == 0 {
		return false
	}
	for tries := 0; tries < 60; tries++ {
		sp := spots[r.Intn(len(spots))]
		hex := c.def.Hex(sp.coord)
		tile := testTileOn(c.b, c.def, hex)
		slot := sp.slots[r.Intn(len(sp.slots))]
		company := companies[r.Intn(len(companies))]
		if r.Intn(5) == 0 {
			// remove a station that is actually there, but keep the last one of a company
			var there []string
			for n := 0; n < 8; n++ {
				there = append(there, c.b.Tokens[stopKey(sp.coord, n)]...)
			}
			if len(there) == 0 {
				continue
			}
			company = there[r.Intn(len(there))]
			count := 0
			for _, list := range c.b.Tokens {
				for _, name := range list {
					if name == company {
						count++
					}
				}
			}
			if count <= 1 {
				continue
			}
			return c.tryTokenEdit(r, sp.coord, company, false, slot)
		}
		if containsString(testStationsOn(c.b, sp.coord, tile, slot), company) && c.def.Homes[company] != sp.coord {
			continue // already has a station there
		}
		if c.def.Homes[company] == sp.coord && slot == testHomeStop(c.b, c.def, company) {
			continue // home station is already on this city
		}
		if c.tryTokenEdit(r, sp.coord, company, true, slot) {
			return true
		}
	}
	return false
}

func (c *editChecker) randomBonusEdit(r *rand.Rand, companies []string) bool {
	if len(c.def.BonusValues) == 0 {
		return false
	}
	for tries := 0; tries < 30; tries++ {
		hex := &c.def.Hexes[r.Intn(len(c.def.Hexes))]
		value := c.def.BonusValues[r.Intn(len(c.def.BonusValues))]
		company := ""
		if r.Intn(2) == 0 && len(companies) > 0 {
			company = companies[r.Intn(len(companies))]
		}
		bonus := Bonus{Value: value, Company: company}
		area := testArea(hex)
		if containsBonus(c.b.Bonuses[area], bonus) {
			continue
		}
		e := Edit{Op: "bonus", Hex: hex.Coord, Value: value, Company: company, On: true}
		inv := e
		inv.On = false
		if c.tryEdit(e, inv) {
			return true
		}
	}
	return false
}

func containsBonus(list []Bonus, b Bonus) bool {
	for _, x := range list {
		if x == b {
			return true
		}
	}
	return false
}

func (c *editChecker) randomValueEdit(r *rand.Rand) bool {
	if len(c.def.Values) == 0 {
		return false
	}
	var reds []*Hex
	for i := range c.def.Hexes {
		hex := &c.def.Hexes[i]
		if hex.Tile.Color == "red" && c.b.Values[testArea(hex)] != "" {
			reds = append(reds, hex)
		}
	}
	if len(reds) == 0 {
		return false
	}
	for tries := 0; tries < 30; tries++ {
		hex := reds[r.Intn(len(reds))]
		area := testArea(hex)
		cur := c.b.Values[area]
		value := c.def.Values[r.Intn(len(c.def.Values))]
		if value == cur {
			continue
		}
		e := Edit{Op: "value", Hex: hex.Coord, Value: value}
		inv := Edit{Op: "value", Hex: hex.Coord, Value: cur}
		if c.tryEdit(e, inv) {
			return true
		}
	}
	return false
}

func (c *editChecker) randomPowerEdit(r *rand.Rand, company string) bool {
	if len(c.def.Powers) == 0 {
		return false
	}
	for tries := 0; tries < 30; tries++ {
		power := c.def.Powers[r.Intn(len(c.def.Powers))]
		if containsString(c.b.Powers[company], power) {
			continue
		}
		e := Edit{Op: "power", Hex: "", Company: company, Value: power, On: true}
		inv := e
		inv.On = false
		if c.tryEdit(e, inv) {
			return true
		}
	}
	return false
}

func (c *editChecker) joinCount(hex *Hex, turned Tile) int {
	joins := 0
	for e := 0; e < 6; e++ {
		if !hasExit(turned, e) || testClosed(c.def, hex.Coord, e) {
			continue
		}
		next := testNeighbor(c.def, hex.Coord, e)
		nh := c.def.Hex(next)
		if nh != nil && hasExit(testTileOn(c.b, c.def, nh), (e+3)%6) {
			joins++
		}
	}
	return joins
}

// growFromStation lays tiles outward from the company's station along track
// that already connects to it, always choosing a tile whose rotation joins the
// neighbouring track. This keeps most random states worth comparing.
func (c *editChecker) growFromStation(r *rand.Rand, company string, steps int) {
	station := func(coord string) bool {
		if c.def.Homes[company] == coord {
			return true
		}
		for n := 0; n < 8; n++ {
			if containsString(c.b.Tokens[stopKey(coord, n)], company) {
				return true
			}
		}
		return false
	}
	activeSet := func() map[string]bool {
		active := map[string]bool{}
		var queue []string
		add := func(coord string) {
			if !active[coord] {
				active[coord] = true
				queue = append(queue, coord)
			}
		}
		for i := range c.def.Hexes {
			if station(c.def.Hexes[i].Coord) {
				add(c.def.Hexes[i].Coord)
			}
		}
		for len(queue) > 0 {
			coord := queue[0]
			queue = queue[1:]
			hex := c.def.Hex(coord)
			if hex == nil {
				continue
			}
			tile := testTileOn(c.b, c.def, hex)
			for e := 0; e < 6; e++ {
				if !hasExit(tile, e) || testClosed(c.def, coord, e) {
					continue
				}
				next := testNeighbor(c.def, coord, e)
				nh := c.def.Hex(next)
				if nh == nil || !hasExit(testTileOn(c.b, c.def, nh), (e+3)%6) {
					continue
				}
				add(next)
			}
		}
		return active
	}
	for range steps {
		active := activeSet()
		var frontier []*Hex
		for i := range c.def.Hexes {
			hex := &c.def.Hexes[i]
			if active[hex.Coord] {
				continue
			}
			if hex.Tile.Color == "gray" || hex.Tile.Color == "red" || hex.Tile.Color == "blue" {
				continue
			}
			cur := testTileOn(c.b, c.def, hex)
			if nextTileColor(cur.Color) == "" {
				continue
			}
			join := false
			for e := 0; e < 6 && !join; e++ {
				if testClosed(c.def, hex.Coord, e) {
					continue
				}
				next := testNeighbor(c.def, hex.Coord, e)
				if !active[next] {
					continue
				}
				nh := c.def.Hex(next)
				if nh == nil {
					continue
				}
				if hasExit(testTileOn(c.b, c.def, nh), (e+3)%6) {
					join = true
				}
			}
			if join {
				frontier = append(frontier, hex)
			}
		}
		if len(frontier) == 0 {
			return
		}
		done := false
		for tries := 0; tries < 30 && !done; tries++ {
			hex := frontier[r.Intn(len(frontier))]
			cur := testTileOn(c.b, c.def, hex)
			color := nextTileColor(cur.Color)
			var options []Tile
			for _, tile := range c.def.Tiles {
				if tile.Color != color || !c.tileAllowed(tile, hex, cur) {
					continue
				}
				best := 0
				for rot := 0; rot < 6; rot++ {
					if tile.Fixed && rot > 0 {
						break
					}
					if n := c.joinCount(hex, rotateTile(tile, rot)); n > best {
						best = n
					}
				}
				if best > 0 {
					options = append(options, tile)
				}
			}
			if len(options) == 0 {
				continue
			}
			tile := options[r.Intn(len(options))]
			rot := c.chooseRotation(r, hex, tile)
			prior, had := c.b.Tiles[hex.Coord]
			inv := Edit{Op: "tile", Hex: hex.Coord}
			if had {
				inv.Tile, inv.Rot = prior.Tile, prior.Rot
			}
			e := Edit{Op: "tile", Hex: hex.Coord, Tile: tile.ID, Rot: rot}
			if !editUndoRedoes(c.b, c.def, c.floated, e, inv) {
				continue
			}
			if c.tryEdit(e, inv) {
				if had {
					c.stats.upgrades++
				}
				done = true
			}
		}
		if !done {
			return
		}
	}
}

// ---- variant features ------------------------------------------------------

func firstHex(def *Def, pred func(*Hex) bool) *Hex {
	for i := range def.Hexes {
		if pred(&def.Hexes[i]) {
			return &def.Hexes[i]
		}
	}
	return nil
}

func (c *editChecker) applyFeatures(r *rand.Rand, company string) {
	c.stats.specialHex++
	switch c.variant {
	case "1830":
		c.tryTileEdit(r, "F20", "55")
		c.tryTileEdit(r, "F20", "56")
		c.tryTileEdit(r, "G7", "55")
		c.tryTileEdit(r, "G17", "55")
		c.tryTileEdit(r, "D10", "59")
		c.tryTileEdit(r, "G19", "54")
		c.tryTokenEdit(r, "D10", company, true, 1)
		c.tryTokenEdit(r, "F20", company, true, 0) // refused: towns hold no stations
	case "1846":
		c.tryTileEdit(r, "D6", "298")
		c.tryTileEdit(r, "D6", "291")
		c.tryTokenEdit(r, "D6", company, true, 1)
		c.tryTileEdit(r, "D22", "8") // refused: red off-board
	case "1849":
		for _, coord := range []string{"B14", "C5", "H12", "M13"} {
			hex := c.def.Hex(coord)
			if hex == nil {
				continue
			}
			var cities []Tile
			for _, tile := range c.def.Tiles {
				if tile.Kind == "city" && tile.Color == nextTileColor(testTileOn(c.b, c.def, hex).Color) {
					cities = append(cities, tile)
				}
			}
			if len(cities) > 0 {
				pick := cities[r.Intn(len(cities))]
				c.tryTileEdit(r, coord, pick.ID)
			}
		}
	case "1860":
		c.tryTileEdit(r, "F2", "787") // Cowes: large, small and halt joined
		c.tryTileEdit(r, "H4", "744") // two halts
		c.tryTileEdit(r, "I7", "745") // two halts
		c.tryTileEdit(r, "C5", "741") // a halt on a village
		c.tryTileEdit(r, "G7", "761") // Merstone: city and halt
		c.tryTileEdit(r, "E9", "746") // lettered B city
		c.tryTileEdit(r, "D8", "8")   // plain
	case "1862":
		townTiles := []string{"16_2", "17_2", "18_2", "19_2", "20_2", "21_2", "22_2", "779_3", "780_3", "798_3"}
		for _, id := range townTiles {
			if r.Intn(3) != 0 {
				continue
			}
			hex := firstHex(c.def, func(h *Hex) bool {
				if _, laid := c.b.Tiles[h.Coord]; laid || h.Tile.Color != "white" || h.Tile.Kind != "town" {
					return false
				}
				return c.def.Tile(id) != nil
			})
			if hex != nil {
				c.tryTileEdit(r, hex.Coord, id)
			}
		}
		c.tryTileEdit(r, "C4", "621")
		c.tryTileEdit(r, "B5", "5") // row of plain cities
	case "1889 Shikkoku":
		for _, coord := range []string{"E2", "F3", "G4", "H7", "I2"} {
			hex := c.def.Hex(coord)
			if hex == nil {
				continue
			}
			cur := testTileOn(c.b, c.def, hex)
			color := nextTileColor(cur.Color)
			var options []Tile
			for _, tile := range c.def.Tiles {
				if tile.Color == color && c.tileAllowed(tile, hex, cur) {
					options = append(options, tile)
				}
			}
			if len(options) > 0 {
				pick := options[r.Intn(len(options))]
				c.tryTileEdit(r, coord, pick.ID)
			}
		}
		c.tryTileEdit(r, "B11", "437") // port town
		c.tryTileEdit(r, "D3", "8")    // plain
	case "18USA":
		c.tryTileEdit(r, "D28", "X12") // New York's two cities
		c.tryTileEdit(r, "D28", "X16")
		plain := firstHex(c.def, func(h *Hex) bool {
			return h.Tile.Color == "white" && h.Tile.Kind == ""
		})
		if plain != nil {
			c.tryTileEdit(r, plain.Coord, "X20") // Company Town
		}
		city := firstHex(c.def, func(h *Hex) bool {
			return h.Tile.Color == "white" && h.Tile.Kind == "city" && h.Coord != "D28"
		})
		if city != nil {
			c.tryTileEdit(r, city.Coord, "X07") // Rural Junction
			c.tryTileEdit(r, city.Coord, "57")
		}
	}
	// One plain hex for variants not listed above (and extra coverage).
	if c.variant == "1846" || c.variant == "1830" || c.variant == "1849" || c.variant == "1862" {
		plain := firstHex(c.def, func(h *Hex) bool {
			if _, laid := c.b.Tiles[h.Coord]; laid || h.Tile.Color != "white" || h.Tile.Kind != "" {
				return false
			}
			return true
		})
		if plain != nil {
			cur := testTileOn(c.b, c.def, plain)
			color := nextTileColor(cur.Color)
			for _, tile := range c.def.Tiles {
				if tile.Color == color && tile.Stops()[0].Kind == "" && c.tileAllowed(tile, plain, cur) {
					c.tryTileEdit(r, plain.Coord, tile.ID)
					break
				}
			}
		}
	}
}

// ---- train and setup choices ----------------------------------------------

var curatedFleets = map[string][][]string{
	"1830":          {{"2"}, {"2", "2"}, {"3"}, {"4"}, {"5"}, {"6"}, {"D"}, {"2", "4", "6"}},
	"1846":          {{"2"}, {"4"}, {"3/5"}, {"4/6"}, {"5"}, {"6"}, {"7/8"}, {"2", "3/5", "4/6"}},
	"1849":          {{"4H"}, {"6H"}, {"8H"}, {"10H"}, {"12H"}, {"E"}, {"16H"}, {"R6H"}, {"12H", "R6H"}, {"4H", "8H"}},
	"1860":          {{"2+1"}, {"3+2"}, {"4+2"}, {"5+3"}, {"2+1", "2+1"}, {"2+1", "3+2"}, {"4+2", "3+2"}},
	"1862":          {{"2F", "2L*", "2E*"}, {"4L*", "4E*", "6F"}, {"5F*", "5L", "5E"}, {"9F"}, {"5/6E", "7F"}, {"2E*", "4/5E", "7F"}},
	"1889 Shikkoku": {{"2"}, {"4"}, {"5"}, {"6"}, {"D"}, {"5", "D"}, {"2", "4", "6"}},
	"18USA":         {{"2"}, {"3"}, {"4"}, {"5"}, {"6"}, {"8"}, {"2", "2+", "3"}, {"5", "5"}, {"6", "5"}},
}

func chooseFleet(r *rand.Rand, def *Def, variant string) []string {
	if r.Intn(100) < 65 {
		lists := curatedFleets[variant]
		if len(lists) > 0 {
			return append([]string(nil), lists[r.Intn(len(lists))]...)
		}
	}
	var names []string
	for _, tr := range def.Trains {
		if !tr.Car {
			names = append(names, tr.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	n := 1 + r.Intn(min(3, len(names)))
	var idx []int
	for len(idx) < n {
		i := r.Intn(len(names))
		if !slicesContainsInt(idx, i) {
			idx = append(idx, i)
		}
	}
	sort.Ints(idx)
	var fleet []string
	for _, i := range idx {
		fleet = append(fleet, names[i])
	}
	return fleet
}

func trainIndex(def *Def, name string) int {
	for i, tr := range def.Trains {
		if tr.Name == name {
			return i
		}
	}
	return -1
}

func variantCompanies(def *Def) []string {
	var names []string
	for name := range def.Homes {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return []string{"A", "B", "C"}
	}
	return names
}

func (c *editChecker) setupTrains(r *rand.Rand, company string) []string {
	fleet := chooseFleet(r, c.def, c.variant)
	var sorted []string
	for _, name := range fleet {
		if trainIndex(c.def, name) >= 0 {
			sorted = append(sorted, name)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		return trainIndex(c.def, sorted[i]) < trainIndex(c.def, sorted[j])
	})
	var added []string
	for _, name := range sorted {
		if err := c.b.Apply(c.def, Edit{Op: "train", Company: company, Train: name, On: true}, c.floated); err == nil {
			added = append(added, name)
		}
	}
	if len(added) == 0 {
		// Any single non-car train is always accepted from an empty board.
		for i, tr := range c.def.Trains {
			if tr.Car {
				continue
			}
			if err := c.b.Apply(c.def, Edit{Op: "train", Company: company, Train: tr.Name, On: true}, c.floated); err == nil {
				added = append(added, tr.Name)
				_ = i
				break
			}
		}
	}
	// A Pullman car for 18USA and any other map that has one.
	for i, tr := range c.def.Trains {
		if tr.Car && tr.Name == "P" && r.Intn(100) < 35 {
			if err := c.b.Apply(c.def, Edit{Op: "train", Company: company, Train: tr.Name, On: true}, c.floated); err == nil {
				_ = i
			}
		}
	}
	return added
}

func (c *editChecker) initRedValues(r *rand.Rand) {
	if len(c.def.Values) == 0 {
		return
	}
	seen := map[string]bool{}
	for i := range c.def.Hexes {
		hex := &c.def.Hexes[i]
		if hex.Tile.Color != "red" {
			continue
		}
		area := testArea(hex)
		if seen[area] {
			continue
		}
		seen[area] = true
		c.b.Values[area] = c.def.Values[r.Intn(len(c.def.Values))]
	}
}

func (c *editChecker) ensureStation(r *rand.Rand, company string) {
	home := c.def.Homes[company]
	if home != "" {
		hex := c.def.Hex(home)
		if hex != nil && hex.Tile.Color != "gray" && hex.Tile.Color != "red" && hex.Tile.Color != "blue" {
			cur := testTileOn(c.b, c.def, hex)
			hasTrack := false
			for _, st := range cur.Stops() {
				if len(st.Edges) > 0 {
					hasTrack = true
				}
			}
			if !hasTrack {
				color := nextTileColor(cur.Color)
				var options []Tile
				for _, tile := range c.def.Tiles {
					if tile.Color == color && c.tileAllowed(tile, hex, cur) {
						options = append(options, tile)
					}
				}
				if len(options) > 0 {
					pick := options[r.Intn(len(options))]
					c.tryTileEdit(r, home, pick.ID)
				}
			}
		}
		return
	}
	// 18USA and 1849's AFG choose their home station with a token.
	var spots []*Hex
	for i := range c.def.Hexes {
		hex := &c.def.Hexes[i]
		tile := testTileOn(c.b, c.def, hex)
		for slot, st := range tile.Stops() {
			if st.Kind == "city" && len(st.Edges) > 0 {
				spots = append(spots, hex)
				_ = slot
				break
			}
		}
	}
	if len(spots) == 0 {
		return
	}
	for tries := 0; tries < 30; tries++ {
		hex := spots[r.Intn(len(spots))]
		stop := 0
		if len(testTileOn(c.b, c.def, hex).Stops()) > 1 && r.Intn(2) == 0 {
			stop = r.Intn(len(testTileOn(c.b, c.def, hex).Stops()))
			if testTileOn(c.b, c.def, hex).Stops()[stop].Kind != "city" {
				stop = 0
			}
		}
		if c.tryTokenEdit(r, hex.Coord, company, true, stop) {
			return
		}
	}
}

// ---- one generated state ---------------------------------------------------

type generatedState struct {
	b       *Board
	def     *Def
	company string
	floated map[string]bool
	powers  []string
	edits   []Edit
}

func generateRandomMap(t *testing.T, repo *persistence.Repository, variant string, seed int64, stateIdx int, total *mapStats) *generatedState {
	t.Helper()
	def := For(variant)
	if def == nil {
		t.Fatalf("%s has no map", variant)
	}
	r := rand.New(rand.NewSource(seed*1009 + int64(stateIdx)))
	b := New()
	floated := floatsOf(def)
	companies := variantCompanies(def)
	company := companies[stateIdx%len(companies)]
	c := &editChecker{t: t, repo: repo, def: def, b: b, variant: variant, seed: seed, stateIdx: stateIdx, floated: floated, stats: total}

	c.initRedValues(r)
	if variant == "1860" {
		b.Era = []string{"", "", "", EraSouthern, EraBritish}[r.Intn(5)]
	}
	c.setupTrains(r, company)

	// Feature placements first so double villages, halts and special hexes
	// appear alongside the ordinary random ones.
	c.applyFeatures(r, company)
	c.ensureStation(r, company)
	c.growFromStation(r, company, 4+r.Intn(4))

	tileSteps := 3 + r.Intn(12)
	tokenSteps := 1 + r.Intn(4)
	switch variant {
	case "1860":
		tileSteps = 3 + r.Intn(8)
		tokenSteps = 1 + r.Intn(3)
	case "1862":
		tileSteps = 2 + r.Intn(5)
		tokenSteps = 1 + r.Intn(3)
	}
	for range tileSteps {
		c.randomTileEdit(r)
	}
	for range tokenSteps {
		c.randomTokenEdit(r, companies)
	}
	if len(def.BonusValues) > 0 {
		for range r.Intn(3) {
			c.randomBonusEdit(r, companies)
		}
	}
	if len(def.Values) > 0 {
		for range r.Intn(3) {
			c.randomValueEdit(r)
		}
	}
	if len(def.Powers) > 0 && r.Intn(2) == 0 {
		for range 1 + r.Intn(len(def.Powers)) {
			c.randomPowerEdit(r, company)
		}
	}

	// Final save/load of the whole state through the repository.
	if err := repo.SaveBoard("random", b); err != nil {
		t.Fatalf("%s seed %d state %d: final SaveBoard: %v", variant, seed, stateIdx, err)
	}
	saved, err := repo.LoadBoard("random")
	if err != nil {
		t.Fatalf("%s seed %d state %d: final LoadBoard: %v", variant, seed, stateIdx, err)
	}
	if got, want := boardSnapshot(t, saved), boardSnapshot(t, b); got != want {
		t.Fatalf("%s seed %d state %d: final save/load differs\nboard: %s\nloaded: %s", variant, seed, stateIdx, want, got)
	}

	st := &generatedState{b: b, def: def, company: company, floated: floated, powers: append([]string(nil), b.Powers[company]...), edits: c.edits}
	return st
}

// TestRandomMapRoutesAndEdits builds random map states through the engine's
// own validation and compares the production best-route revenue with the slow
// oracle, while checking undo and save/load invariants on every accepted edit.
func TestRandomMapRoutesAndEdits(t *testing.T) {
	states := envInt("MAP_RANDOM_STATES", defaultMapRandomStates)
	first := envInt("MAP_RANDOM_SEED", defaultMapRandomSeed)
	only := os.Getenv("MAP_RANDOM_VARIANTS")
	if For("18Mex") != nil {
		t.Error("18Mex unexpectedly has a map")
	}

	for _, variant := range randomMapVariants {
		if only != "" && !containsMapWord(only, variant) {
			continue
		}
		t.Run(variant, func(t *testing.T) {
			def := For(variant)
			if def == nil {
				t.Fatalf("%s has no map", variant)
			}
			repo := persistence.NewRepository(t.TempDir())
			stats := mapStats{}
			for i := 0; i < states; i++ {
				seed := int64(first + i)
				st := generateRandomMap(t, repo, variant, seed, i, &stats)
				stats.states++
				if len(st.b.Trains[st.company]) > 0 {
					stats.withTrains++
				}
				if len(st.powers) > 0 {
					stats.withPowers++
				}
				if len(st.b.Bonuses) > 0 {
					stats.withBonuses++
				}

				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				got := st.b.BestRoutes(ctx, def, st.company, st.floated, st.powers...)
				cancel()
				if !got.Proven {
					t.Fatalf("%s seed %d state %d: production did not prove its answer: %+v", variant, seed, i, got)
				}
				var want int
				switch {
				case def.HaltRoutes:
					wantTotal, wantRevenue, ok := brute1860(st.b, def, st.company, st.floated, st.b.Running(def, st.company), false)
					if !ok {
						t.Fatalf("%s seed %d state %d: 1860 oracle gave up on an oversized route list", variant, seed, i)
					}
					want = wantTotal
					if got.Total != want || got.Revenue != wantRevenue || got.Subsidy != want-wantRevenue {
						t.Fatalf("%s seed %d state %d company %s trains %v era %q powers %v: got total %d (revenue %d subsidy %d), oracle %d (revenue %d)\nedits: %+v\nboard: %s",
							variant, seed, i, st.company, st.b.Trains[st.company], st.b.Era, st.powers,
							got.Total, got.Revenue, got.Subsidy, want, wantRevenue, st.edits, boardSnapshot(t, st.b))
					}
				case def.JointRoutes:
					want = brute1862(st.b, def, st.company, st.floated, st.powers...)
					if got.Total != want {
						t.Fatalf("%s seed %d state %d company %s trains %v newest %s powers %v: got total %d (revenue %d subsidy %d), oracle %d\nedits: %+v\nboard: %s",
							variant, seed, i, st.company, st.b.Trains[st.company], st.b.Newest, st.powers,
							got.Total, got.Revenue, got.Subsidy, want, st.edits, boardSnapshot(t, st.b))
					}
					if got.Total != got.Revenue+got.Subsidy {
						t.Fatalf("%s seed %d state %d: total %d != revenue %d + subsidy %d", variant, seed, i, got.Total, got.Revenue, got.Subsidy)
					}
				default:
					want = bruteForce(st.b, def, st.company, st.powers...)
					if got.Total != want {
						t.Fatalf("%s seed %d state %d company %s trains %v newest %q powers %v: got total %d, oracle %d\nedits: %+v\nboard: %s",
							variant, seed, i, st.company, st.b.Trains[st.company], st.b.Newest, st.powers,
							got.Total, want, st.edits, boardSnapshot(t, st.b))
					}
				}
				if got.Total > 0 {
					stats.earned++
				}
			}

			t.Logf("%s: %d states, %d edits (%d tiles, %d upgrades, %d tokens, %d bonuses, %d values, %d powers), %d plain, %d multi-stop, %d halt tiles, %d earned, %d with powers, %d with bonuses",
				variant, stats.states, stats.edits, stats.tiles, stats.upgrades, stats.tokens, stats.bonuses,
				stats.values, stats.powers, stats.plainTiles, stats.multiTiles, stats.haltTiles,
				stats.earned, stats.withPowers, stats.withBonuses)
			if stats.edits == 0 || stats.tiles == 0 || stats.tokens == 0 {
				t.Errorf("%s: the generator placed too little; the comparison is too weak", variant)
			}
			if stats.upgrades == 0 {
				t.Errorf("%s: the generator made no upgrade; the comparison is too weak", variant)
			}
			if stats.earned*2 < states {
				t.Errorf("%s: only %d of %d states had a route; the comparison is too weak", variant, stats.earned, states)
			}
			multiTiles, plainHex := 0, 0
			for _, tile := range def.Tiles {
				stops := tile.Stops()
				if len(stops) > 1 || len(tile.Joins) > 0 {
					multiTiles++
				}
			}
			for _, hex := range def.Hexes {
				if hex.Tile.Color == "white" && hex.Tile.Kind == "" {
					plainHex++
				}
			}
			if multiTiles > 0 && stats.multiTiles == 0 {
				t.Errorf("%s: no double-village or joined multi-stop tile was placed", variant)
			}
			if variant == "1860" && stats.haltTiles == 0 {
				t.Errorf("%s: no halt tile was placed", variant)
			}
			if plainHex > 0 && stats.plainTiles == 0 {
				t.Errorf("%s: no plain track tile was placed", variant)
			}
			if len(def.BonusValues) > 0 && stats.withBonuses == 0 {
				t.Errorf("%s: no state had a bonus", variant)
			}
			if len(def.Powers) > 0 && stats.withPowers == 0 {
				t.Errorf("%s: no state had a power", variant)
			}
			if len(def.Values) > 0 && stats.values == 0 {
				t.Errorf("%s: no state had a red-area value edit", variant)
			}
		})
	}
}

// TestMapEditUndoLeavesNoEmptyKeys is the minimized regression for the empty
// token and power keys that a removal used to leave behind. Comparing full
// JSON snapshots caught them: undo must restore exactly the prior map.
func TestMapEditUndoLeavesNoEmptyKeys(t *testing.T) {
	def := For("1889 Shikkoku")
	b := New()
	before := boardSnapshot(t, b)
	floated := floatsOf(def)
	if err := b.Apply(def, Edit{Op: "token", Hex: "B7", Company: "IR", On: true}, floated); err != nil {
		t.Fatal(err)
	}
	if err := b.Apply(def, Edit{Op: "token", Hex: "B7", Company: "IR", On: false}, floated); err != nil {
		t.Fatal(err)
	}
	if got := boardSnapshot(t, b); got != before {
		t.Errorf("token add/remove left state behind:\nbefore: %s\nafter:  %s", before, got)
	}

	usa := For("18USA")
	u := New()
	ubefore := boardSnapshot(t, u)
	if err := u.Apply(usa, Edit{Op: "power", Company: "A", Value: GreatNorthern, On: true}); err != nil {
		t.Fatal(err)
	}
	if err := u.Apply(usa, Edit{Op: "power", Company: "A", Value: GreatNorthern, On: false}); err != nil {
		t.Fatal(err)
	}
	if got := boardSnapshot(t, u); got != ubefore {
		t.Errorf("power add/remove left state behind:\nbefore: %s\nafter:  %s", ubefore, got)
	}
}

// stopsOf lists a tile's stops without using the solver's helpers.
func testStops(tile Tile) []TileStop {
	return append([]TileStop{{Kind: tile.Kind, Revenue: tile.Revenue, Slots: tile.Slots, Edges: tile.Edges, Narrow: tile.Narrow, Dual: tile.Dual, Group: tile.Group}}, tile.More...)
}

func stopKey(coord string, slot int) string {
	if slot == 0 {
		return coord
	}
	return coord + "/" + strconv.Itoa(slot+1)
}

func hasExit(tile Tile, edge int) bool {
	for _, st := range testStops(tile) {
		if slices.Contains(st.Edges, edge) {
			return true
		}
	}
	return slices.ContainsFunc(tile.Paths, func(p [2]int) bool { return p[0] == edge || p[1] == edge })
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
	st := testStops(tile)[slot]
	if slices.Contains(st.Narrow, edge) {
		return testGaugeNarrow
	}
	if slices.Contains(st.Dual, edge) {
		return testGaugeDual
	}
	return testGaugeBroad
}

func testPathGauge(tile Tile, a, b int) uint8 {
	pair := func(p [2]int) bool { return p[0] == a && p[1] == b || p[0] == b && p[1] == a }
	for _, p := range tile.NarrowPaths {
		if pair(p) {
			return testGaugeNarrow
		}
	}
	for _, p := range tile.DualPaths {
		if pair(p) {
			return testGaugeDual
		}
	}
	return testGaugeBroad
}

// testGaugeKind turns accumulated gauge bits into one gauge, or 0 when broad
// and narrow tracks meet away from a stop.
func testGaugeKind(g uint8) uint8 {
	broad, narrow := g&testGaugeBroad != 0, g&testGaugeNarrow != 0
	if broad && narrow {
		return 0
	}
	if narrow {
		return testGaugeNarrow
	}
	if broad {
		return testGaugeBroad
	}
	return testGaugeDual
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
			if train.NoNarrow && kind == testGaugeNarrow {
				return 0, false
			}
			e := l.edges
			if train.Double == "broad" && kind == testGaugeBroad || train.Double == "narrow" && kind == testGaugeNarrow {
				e *= 2
			}
			dist += e
		}
		if train.Distance > 0 && dist > train.Distance {
			return 0, false
		}
		hasPort, nonPort := false, 0
		for _, inf := range w.infos {
			if inf.port {
				hasPort = true
			} else {
				nonPort++
			}
		}
		if hasPort && nonPort < def.PortMinStops {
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
	if h := def.Hex(testNeighbor(def, coord, edge)); h != nil && slices.Contains(h.Closed, (edge+3)%6) {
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
		return min(coord+" "+testNeighbor(def, coord, edge), testNeighbor(def, coord, edge)+" "+coord)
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
			area = testArea(h)
		}
		for key, bonuses := range b.Bonuses {
			if key != area {
				if h := def.Hex(key); h == nil || testArea(h) != area {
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
		tile := testTileOn(b, def, def.Hex(coord))
		st := testStops(tile)[slot]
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
			if home == coord && testHomeStop(b, def, name) == slot {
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
		next, in, key := testNeighbor(def, at, edge), (edge+3)%6, side(at, edge)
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
		there := testTileOn(b, def, hex)
		matched := false
		for i, st := range testStops(there) {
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
		tile := testTileOn(b, def, &hex)
		for slot, st := range testStops(tile) {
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
			if !def.EdgeCost && w.stops > testReach(trains[i]) {
				if !left[3] || trains[i].Rusts == "" || w.stops > testReach(trains[i])+1 {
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

// checkRoutes follows the drawn track and adds up the stops again.
func checkRoutes(t *testing.T, b *Board, def *Def, got Routes) {
	t.Helper()
	crossed := map[string]int{}
	for _, route := range got.Routes {
		value := 0
		for _, coord := range route.Stops {
			tile := testTileOn(b, def, def.Hex(coord))
			value += testStopValue(def, b, route.Train, tile.Revenue)
		}
		helped := route.Pullman || route.Skips != "" || len(b.Bonuses)+len(b.Powers) > 0 || specialRoutes(def)
		if value != route.Value && !helped {
			t.Errorf("%v is worth %d, not %d", route.Stops, value, route.Value)
		}
		ends := 0
		times := map[string]int{}
		for _, s := range route.Track {
			tile := testTileOn(b, def, def.Hex(s.Hex))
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
					crossed[min(s.Hex+testNeighbor(def, s.Hex, e), testNeighbor(def, s.Hex, e)+s.Hex)]++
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

type brute1860Route struct {
	stops []string // station keys in order
	sides map[string]bool
	pass  int
	home  bool
}

// brute1860Stop looks a station up without the solver's network.
type brute1860Stop struct {
	kind  string
	value int
	own   bool
	home  bool
	full  bool
}

func brute1860Stops(b *Board, def *Def, company string, floated map[string]bool) map[string]brute1860Stop {
	step := 0
	for _, tr := range def.Trains {
		if tr.Name == b.Newest {
			step = tr.Step
		}
	}
	out := map[string]brute1860Stop{}
	for _, hex := range def.Hexes {
		tile := testTileOn(b, def, &hex)
		for slot, st := range testStops(tile) {
			if st.Kind == "" {
				continue
			}
			s := brute1860Stop{kind: st.Kind, value: bruteStopValue1862(st.Revenue, step)}
			if st.Kind == "city" {
				others := 0
				names := slices.Clone(b.Tokens[stopKey(hex.Coord, slot)])
				for name, home := range def.Homes {
					if home == hex.Coord && slot == testHomeStop(b, def, name) && floated[name] {
						names = append(names, name)
						s.home = s.home || name == company
					}
				}
				for _, name := range names {
					if name == company {
						s.own = true
					} else if floated[name] {
						others++
					}
				}
				s.full = !s.own && others >= max(st.Slots, 1)
			}
			out[stopKey(hex.Coord, slot)] = s
		}
	}
	return out
}

// brute1860Routes walks from every station along all track, without any bound
// but the number of large stations.
func brute1860Routes(b *Board, def *Def, stops map[string]brute1860Stop, most int) []brute1860Route {
	var out []brute1860Route
	type at struct {
		coord string
		slot  int
	}
	var path []string
	hexes := map[string]bool{}
	sides := map[string]bool{}
	var from func(p at)
	visit := func(p at) {
		key := stopKey(p.coord, p.slot)
		path = append(path, key)
		larges, own, home, pass := 0, false, false, 0
		for i, k := range path {
			s := stops[k]
			if s.kind == "city" || s.kind == "offboard" {
				larges++
			}
			own, home = own || s.own, home || s.home
			if s.full && i > 0 && i < len(path)-1 {
				pass++
			}
		}
		if larges <= most && pass <= 1 {
			if len(path) > 1 && own && stops[path[0]].kind != "halt" && stops[key].kind != "halt" && path[0] < key {
				used := map[string]bool{}
				for side := range sides {
					used[side] = true
				}
				out = append(out, brute1860Route{slices.Clone(path), used, pass, home})
			}
			from(p)
		}
		path = path[:len(path)-1]
	}
	var follow func(coord string, edge int)
	follow = func(coord string, edge int) {
		next := testNeighbor(def, coord, edge)
		hex := def.Hex(next)
		if hex == nil || hexes[next] || testClosed(def, coord, edge) {
			return
		}
		side := coord + "|" + next
		if next < coord {
			side = next + "|" + coord
		}
		in := (edge + 3) % 6
		tile := testTileOn(b, def, hex)
		hexes[next], sides[side] = true, true
		for slot, st := range testStops(tile) {
			if st.Kind != "" && slices.Contains(st.Edges, in) {
				visit(at{next, slot})
			}
		}
		for _, p := range tile.Paths {
			if p[0] == in {
				follow(next, p[1])
			} else if p[1] == in {
				follow(next, p[0])
			}
		}
		delete(hexes, next)
		delete(sides, side)
	}
	from = func(p at) {
		tile := testTileOn(b, def, def.Hex(p.coord))
		for _, j := range tile.Joins {
			for k := range j {
				if j[k] != p.slot || slices.Contains(path, stopKey(p.coord, j[1-k])) {
					continue
				}
				side := p.coord + "#" + strconv.Itoa(j[0]) + strconv.Itoa(j[1])
				sides[side] = true
				visit(at{p.coord, j[1-k]})
				delete(sides, side)
			}
		}
		for _, edge := range testStops(tile)[p.slot].Edges {
			follow(p.coord, edge)
		}
	}
	for _, hex := range def.Hexes {
		for slot := range testStops(testTileOn(b, def, &hex)) {
			if _, ok := stops[stopKey(hex.Coord, slot)]; ok {
				hexes[hex.Coord] = true
				visit(at{hex.Coord, slot})
				delete(hexes, hex.Coord)
			}
		}
	}
	return out
}

// brute1860Value tries every choice of small stations and halts to call at.
func brute1860Value(route []string, stops map[string]brute1860Stop, large, small int, era string, leased bool) (revenue, subsidy int, ok bool) {
	places := large + small
	if leased || era == EraBritish {
		places = large
	}
	var optional []string
	base, must := 0, 0
	for i, k := range route {
		s := stops[k]
		end := i == 0 || i == len(route)-1
		if s.kind == "city" || s.kind == "offboard" || end {
			places--
			must++
			base += s.value
			if s.kind == "city" || s.kind == "offboard" {
				large--
			}
		} else if s.kind == "town" || era == "" {
			optional = append(optional, k)
		}
	}
	if places < 0 || large < 0 {
		return 0, 0, false
	}
	bestTotal := -1
	for mask := range 1 << len(optional) {
		calls, rev, sub := 0, base, 0
		for i, k := range optional {
			if mask&(1<<i) != 0 {
				calls++
				rev += stops[k].value
				if stops[k].kind == "halt" {
					sub += 10
				}
			}
		}
		if calls > places {
			continue
		}
		if leased {
			rev, sub = 40+20*(must+calls), 0
		}
		if rev+sub > bestTotal || rev+sub == bestTotal && rev > revenue {
			bestTotal, revenue, subsidy = rev+sub, rev, sub
		}
	}
	return revenue, subsidy, true
}

// brute1860 tries every combination of routes. It gives up (ok false) when
// there are too many.
func brute1860(b *Board, def *Def, company string, floated map[string]bool, fleet []Train, leased bool) (total, revenue int, ok bool) {
	stops := brute1860Stops(b, def, company, floated)
	type run struct {
		brute1860Route
		revenue, subsidy int
		mask             [4]uint64
	}
	ids := map[string]int{}
	lists := make([][]run, len(fleet))
	product := 1
	for i, tr := range fleet {
		for _, route := range brute1860Routes(b, def, stops, tr.Stops) {
			rev, sub, valid := brute1860Value(route.stops, stops, tr.Stops, tr.Small, b.Era, leased)
			if !valid {
				continue
			}
			r := run{brute1860Route: route, revenue: rev, subsidy: sub}
			for side := range route.sides {
				if _, known := ids[side]; !known {
					ids[side] = len(ids)
				}
				r.mask[ids[side]/64] |= 1 << (ids[side] % 64)
			}
			lists[i] = append(lists[i], r)
		}
		product *= len(lists[i]) + 1
		if product > 3_000_000 {
			return 0, 0, false
		}
	}
	hasHome := false
	for _, s := range stops {
		hasHome = hasHome || s.home
	}
	var chosen []*run
	var pick func(i int)
	pick = func(i int) {
		if i < len(fleet) {
			pick(i + 1)
			for k := range lists[i] {
				r := &lists[i][k]
				if slices.ContainsFunc(chosen, func(o *run) bool {
					return o.mask[0]&r.mask[0]|o.mask[1]&r.mask[1]|o.mask[2]&r.mask[2]|o.mask[3]&r.mask[3] != 0
				}) {
					continue
				}
				chosen = append(chosen, r)
				pick(i + 1)
				chosen = chosen[:len(chosen)-1]
			}
			return
		}
		sum, rev, pass, home := 0, 0, 0, !hasHome
		for _, r := range chosen {
			sum += r.revenue + r.subsidy
			rev += r.revenue
			pass += r.pass
			home = home || r.home
		}
		if sum < total || sum == total && rev <= revenue || pass > 1 || !home || len(chosen) == 0 {
			return
		}
		linked := map[int]bool{0: true}
		for range chosen {
			for x := range chosen {
				for y := range linked {
					if slices.ContainsFunc(chosen[x].stops, func(k string) bool { return slices.Contains(chosen[y].stops, k) }) {
						linked[x] = true
						break
					}
				}
			}
		}
		if len(linked) == len(chosen) {
			total, revenue = sum, rev
		}
	}
	pick(0)
	return total, revenue, true
}

// check1860Routes checks an answer route by route against the rules.
func check1860Routes(t *testing.T, b *Board, def *Def, company string, floated map[string]bool, got Routes) {
	t.Helper()
	stops := brute1860Stops(b, def, company, floated)
	used := map[string]bool{}
	revenue, subsidy, passes := 0, 0, 0
	home, needHome := false, false
	for _, s := range stops {
		needHome = needHome || s.home
	}
	var visits [][]string
	for _, route := range got.Routes {
		revenue += route.Value
		subsidy += route.Subsidy
		if len(route.Stops) == 0 {
			if route.Value+route.Subsidy+len(route.Track) != 0 {
				t.Errorf("%s earns without a route: %+v", route.Train, route)
			}
			continue
		}
		// Follow the track: every piece must exist and be used once.
		links := map[string]int{}
		entered := map[string]int{}
		visited := map[string]bool{}
		for _, seg := range route.Track {
			tile := testTileOn(b, def, def.Hex(seg.Hex))
			for _, end := range []int{seg.From, seg.To} {
				if end >= 0 {
					entered[seg.Hex]++
					other := testNeighbor(def, seg.Hex, end)
					side := seg.Hex + "|" + other
					if other < seg.Hex {
						side = other + "|" + seg.Hex
					}
					links[side]++
				}
			}
			switch {
			case seg.From <= -10 && seg.To <= -10:
				x, y := -10-seg.From, -10-seg.To
				if !slices.ContainsFunc(tile.Joins, func(j [2]int) bool { return j == [2]int{x, y} || j == [2]int{y, x} }) {
					t.Errorf("no track between stops %d and %d of %s", x, y, seg.Hex)
				}
				visited[stopKey(seg.Hex, x)], visited[stopKey(seg.Hex, y)] = true, true
				links[seg.Hex+"#"+strconv.Itoa(min(x, y))+strconv.Itoa(max(x, y))] = 2
			case seg.From >= 0 && seg.To >= 0:
				if !slices.ContainsFunc(tile.Paths, func(p [2]int) bool {
					return p == [2]int{seg.From, seg.To} || p == [2]int{seg.To, seg.From}
				}) {
					t.Errorf("no track %d-%d on %s", seg.From, seg.To, seg.Hex)
				}
			default:
				slot := slices.IndexFunc(testStops(tile), func(st TileStop) bool { return slices.Contains(st.Edges, max(seg.From, seg.To)) })
				if slot < 0 {
					t.Errorf("no track into %s at %d", seg.Hex, max(seg.From, seg.To))
				}
				visited[stopKey(seg.Hex, slot)] = true
			}
		}
		for side, n := range links {
			if n != 2 || used[side] {
				t.Errorf("%s: track %s used %d times, by another train %v", route.Train, side, n, used[side])
			}
			used[side] = true
		}
		for hex, n := range entered {
			if n > 2 {
				t.Errorf("%s crosses %d sides of %s", route.Train, n, hex)
			}
		}
		if len(visited) != len(route.Stops)+len(route.Passed) {
			t.Errorf("%s: %d stations on the track, %v and %v listed", route.Train, len(visited), route.Stops, route.Passed)
		}
		own := false
		full := 0
		keys := []string{}
		for key := range visited {
			keys = append(keys, key)
			own, home = own || stops[key].own, home || stops[key].home
			if stops[key].full {
				full++
			}
		}
		if !own {
			t.Errorf("%s has no station of %s: %v", route.Train, company, route.Stops)
		}
		if full > 2 {
			passes += full - 2
		}
		visits = append(visits, keys)
	}
	if len(visits) > 0 && needHome && !home {
		t.Errorf("no route includes the home of %s: %+v", company, got.Routes)
	}
	if passes > 1 {
		t.Errorf("%d full cities passed", passes)
	}
	if revenue != got.Revenue || subsidy != got.Subsidy || got.Total != revenue+subsidy {
		t.Errorf("routes add up to %d and %d, answer %+v", revenue, subsidy, got)
	}
}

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
	tile := testTileOn(b, def, def.Hex(coord))
	st := testStops(tile)[slot]
	out := bruteStop1862{coord: coord, slot: slot, key: bruteStopKey(coord, slot), kind: st.Kind,
		group: st.Group, value: bruteStopValue1862(st.Revenue, step)}
	hex := def.Hex(coord)
	if hex != nil && st.Kind == "offboard" {
		out.red = hex.Tile.Color == "red"
		out.blue = hex.Tile.Color == "blue"
	}
	if st.Kind == "city" {
		stations := testStationsOn(b, coord, tile, slot)
		for name, h := range def.Homes {
			if h == coord && testHomeStop(b, def, name) == slot && floated[name] {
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
		tile := testTileOn(b, def, def.Hex(coord))
		stop := testStops(tile)[slot]
		for _, edge := range stop.Edges {
			w.move(st, coord, edge)
		}
	}
	w.move = func(st state, at string, edge int) {
		if testClosed(def, at, edge) {
			return
		}
		next, in := testNeighbor(def, at, edge), (edge+3)%6
		hex := def.Hex(next)
		if hex == nil || slices.Contains(st.hexes, next) {
			return
		}
		if kind == "freight" && len(st.hexes) > tr.Distance {
			return
		}
		ns := state{stops: slices.Clone(st.stops), hexes: append(slices.Clone(st.hexes), next),
			edges: st.edges + 1, own: st.own, home: st.home, red: st.red, blue: st.blue}
		there := testTileOn(b, def, hex)
		stops := testStops(there)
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
		tile := testTileOn(b, def, &hex)
		for slot, s := range testStops(tile) {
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
						if a.kind != "city" {
							continue
						}
						for _, c := range active[j] {
							if c.kind == "city" && a.key == c.key {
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
		// Sum local subsidy: one payment per different hex visited.
		localHexes := map[string]bool{}
		for j := range active {
			if activeKind[j] != "local" {
				continue
			}
			for _, h := range activeRoutes[j].hexList {
				localHexes[h] = true
			}
		}
		subsidy := len(localHexes) * 10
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
