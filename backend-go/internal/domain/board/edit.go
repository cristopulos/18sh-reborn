package board

import (
	"fmt"
	"slices"
	"strconv"
)

// Placed is a tile laid on a hex, turned clockwise by Rot sixths.
type Placed struct {
	Tile string `json:"tile"`
	Rot  int    `json:"rot"`
}

// Turn is one company's turn in an operating round. Entered means its track
// has been recorded, or that it laid none.
type Turn struct {
	Round   int    `json:"round"`
	OR      int    `json:"or"`
	Company string `json:"company"`
	Entered bool   `json:"entered"`
}

// Board is the track laid so far. Home stations are not listed in Tokens.
type Board struct {
	Tiles  map[string]Placed   `json:"tiles"`
	Tokens map[string][]string `json:"tokens"`
	Turns  []Turn              `json:"turns"`
	Trains map[string][]string `json:"trains"` // company → trains, rusted ones included
	Newest string              `json:"newest"` // latest train bought in the game; "" before the first
	Values map[string]string   `json:"values"` // red area → its value token
	// Bonuses are the tokens on each hex.
	Bonuses map[string][]Bonus `json:"bonuses"`
	// Powers are the private companies in use, besides those the tracker has
	// an owner for.
	Powers map[string][]string `json:"powers"`
	// Moves records the takeovers already carried out on the map.
	Moves []Move `json:"moves,omitempty"`
	// HomeStops records the city a home station is on, when it is not the one
	// that follows from the printed hex: chosen by hand, or moved by an upgrade.
	HomeStops map[string]int `json:"homeStops,omitempty"`
	// Homes holds the 1846 home cities that do not follow their company's
	// float: HomeStation, HomeRemoved or HomeFree. It is worked out from the game.
	Homes map[string]string `json:"homes,omitempty"`
	// Era is the later stage of an 1860 game: EraSouthern, EraBritish or "".
	Era string `json:"era,omitempty"`
	// TracksClosed: no more track and bases are built (1860).
	TracksClosed bool `json:"tracksClosed,omitempty"`
	// Leases holds the train an insolvent 1860 company leases.
	Leases map[string]string `json:"leases,omitempty"`
	// Floated lists the companies that have floated, so a change in that set
	// reaches the page and its route search runs again.
	Floated []string `json:"floated,omitempty"`
}

// New returns an empty board.
func New() *Board {
	b := &Board{}
	b.fill()
	return b
}

func (b *Board) fill() {
	if b.Tiles == nil {
		b.Tiles = map[string]Placed{}
	}
	if b.Tokens == nil {
		b.Tokens = map[string][]string{}
	}
	if b.Trains == nil {
		b.Trains = map[string][]string{}
	}
	if b.Values == nil {
		b.Values = map[string]string{}
	}
	if b.Bonuses == nil {
		b.Bonuses = map[string][]Bonus{}
	}
	if b.Powers == nil {
		b.Powers = map[string][]string{}
	}
	if b.Turns == nil {
		b.Turns = []Turn{}
	}
}

// SyncFloated copies the floated companies the route search reads. It reports
// whether anything changed.
func (b *Board) SyncFloated(floated []string) bool {
	if slices.Equal(b.Floated, floated) {
		return false
	}
	b.Floated = floated
	return true
}

// For returns the map of a variant, or nil when it has none.
func For(variant string) *Def {
	switch variant {
	case "1889 Shikkoku":
		return shikoku
	case "18USA":
		return usa
	case "1830":
		return m1830
	case "1846":
		return m1846
	case "1849":
		return m1849
	case "1860":
		return m1860
	case "1862":
		return m1862
	}
	return nil
}

// Edit is one change to the board. Op is "tile" (an empty Tile restores the
// printed hex), "token" or "train" (On adds, otherwise removes), "newest" (the
// latest Train bought), "value" (a red area's Value), "bonus" (a Value of "10",
// "20" or "10/20", for one Company or all), "power" (a private company as
// Value) or "turn". A Turn sent along is marked as given.
type Edit struct {
	Op      string `json:"op"` // includes "quake": reset QuakeHex to its printed tile and clear its stations
	Hex     string `json:"hex"`
	Tile    string `json:"tile"`
	Rot     int    `json:"rot"`
	Company string `json:"company"`
	On      bool   `json:"on"`
	Train   string `json:"train"`
	Value   string `json:"value"`
	Second  bool   `json:"second"` // the token goes on the hex's second city
	Stop    int    `json:"stop"`   // the token goes on the hex's Stop-th city (0-based)
	Turn    *Turn  `json:"turn"`
}

// Apply makes an edit. It checks only that the pieces exist and fit the hex:
// upgrade order is left to the page, so any mistake can be corrected directly.
func (b *Board) Apply(def *Def, e Edit, floated ...map[string]bool) error {
	b.fill()
	var fl map[string]bool
	if len(floated) > 0 {
		fl = floated[0]
	}
	hex := def.Hex(e.Hex)
	if hex == nil && (e.Op == "tile" || e.Op == "token" || e.Op == "bonus" || e.Op == "value") {
		return fmt.Errorf("no hex %q on this map", e.Hex)
	}
	switch e.Op {
	case "tile":
		old, homes := b.tileOn(def, hex), b.homesOn(def, e.Hex)
		if e.Tile == "" {
			if _, okay := b.Tiles[e.Hex]; !okay {
				break
			}
			delete(b.Tiles, e.Hex)
			b.moveStations(def, e.Hex, homes, old, hex.Tile)
			break
		}
		tile := def.Tile(e.Tile)
		if tile == nil || e.Rot < 0 || e.Rot > 5 {
			return fmt.Errorf("no tile %q with rotation %d", e.Tile, e.Rot)
		}
		if hex.Tile.Color == "gray" || hex.Tile.Color == "red" || hex.Tile.Color == "blue" {
			return fmt.Errorf("%s cannot hold a tile", e.Hex)
		}
		fits := tile.fits(hex)
		if def.UpgradeMode == "1860" {
			fits = tile.fits1860(hex)
		}
		if !fits {
			return fmt.Errorf("tile %s does not fit %s", e.Tile, e.Hex)
		}
		b.Tiles[e.Hex] = Placed{Tile: e.Tile, Rot: e.Rot}
		b.moveStations(def, e.Hex, homes, old, b.tileOn(def, hex))
	case "token":
		stop := e.Stop
		if e.Second {
			stop = 1
		}
		if err := b.setToken(def, hex, e.Company, e.On, stop, fl); err != nil {
			return err
		}
	case "value":
		if hex.Tile.Color != "red" || e.Value != "" && !slices.Contains(def.Values, e.Value) {
			return fmt.Errorf("%s cannot be worth %q", e.Hex, e.Value)
		}
		b.Values[hex.area()] = e.Value
	case "bonus":
		if err := b.setBonus(def, hex, Bonus{Value: e.Value, Company: e.Company}, e.On); err != nil {
			return err
		}
	case "power":
		if !slices.Contains(def.Powers, e.Value) || !def.known(e.Company) {
			return fmt.Errorf("no private company %q for %q", e.Value, e.Company)
		}
		b.Powers[e.Company] = slices.DeleteFunc(b.Powers[e.Company], func(p string) bool { return p == e.Value })
		if e.On {
			b.Powers[e.Company] = append(b.Powers[e.Company], e.Value)
		} else if len(b.Powers[e.Company]) == 0 {
			delete(b.Powers, e.Company)
		}
	case "train":
		if err := b.setTrain(def, e.Company, e.Train, e.On); err != nil {
			return err
		}
	case "newest":
		if i := def.train(e.Train); i < 0 || def.Trains[i].Car {
			return fmt.Errorf("no train %q in this game", e.Train)
		}
		b.Newest = e.Train
	case "quake":
		h := def.Hex(def.QuakeHex)
		if h == nil || e.Hex != "" && e.Hex != h.Coord {
			return fmt.Errorf("%s cannot be reset", e.Hex)
		}
		delete(b.Tiles, h.Coord)
		for _, key := range b.tokenKeys(h.Coord, 8) {
			delete(b.Tokens, key)
		}
		for _, key := range b.tokenKeys(h.Coord, 8) {
			delete(b.Bonuses, key)
		}
	case "turn":
		if e.Turn == nil {
			return fmt.Errorf("no turn given")
		}
	default:
		return fmt.Errorf("unknown map edit %q", e.Op)
	}
	if e.Turn != nil {
		for i, t := range b.Turns {
			if t.Round == e.Turn.Round && t.OR == e.Turn.OR && t.Company == e.Turn.Company {
				b.Turns[i].Entered = e.Turn.Entered
			}
		}
	}
	return nil
}

// fits reports whether the tile can go on a space at all.
func (t *Tile) fits(hex *Hex) bool {
	switch {
	case t.Hex != "" && t.Hex != hex.Coord:
		return false
	case t.Fits == "any":
		return hex.Tile.Color == "white"
	case t.Fits == "city":
		return hex.Tile.Color == "white" && hex.Tile.Kind == "city"
	}
	return t.Kind == hex.Tile.Kind
}

// cityKey is the key in Tokens for stop n of a hex (stop 0 is the hex itself).
func cityKey(coord string, stop int) string {
	if stop == 0 {
		return coord
	}
	return coord + "/" + strconv.Itoa(stop+1)
}

// tokenKeys lists every stop key of a hex that exists in Tokens.
func (b *Board) tokenKeys(coord string, stops int) []string {
	keys := []string{coord}
	for i := 1; i < stops; i++ {
		keys = append(keys, cityKey(coord, i))
	}
	return keys
}

// homeStop is the default stop on the printed home hex where the company's
// station sits.
func (d *Def) homeStop(company string) int {
	if s, ok := d.HomeStop[company]; ok {
		return s
	}
	return 0
}

// homeStop is the stop on the home hex where the company's station sits.
func (b *Board) homeStop(def *Def, company string) int {
	if s, ok := b.HomeStops[company]; ok {
		return s
	}
	return b.defaultHomeStop(def, company)
}

// defaultHomeStop derives the home stop on the current tile from the printed
// home hex's edges. With no matching edge it keeps the printed index.
func (b *Board) defaultHomeStop(def *Def, company string) int {
	base := def.homeStop(company)
	hex := def.Hex(def.Homes[company])
	if hex == nil {
		return base
	}
	oldStops := hex.Tile.Stops()
	if base < 0 || base >= len(oldStops) {
		return base
	}
	newStops := b.tileOn(def, hex).Stops()
	if len(newStops) == 1 {
		return 0
	}
	return matchStop(oldStops[base], newStops, base)
}

func (b *Board) setHomeStop(def *Def, company string, stop int) {
	if stop == b.defaultHomeStop(def, company) {
		delete(b.HomeStops, company)
		return
	}
	if b.HomeStops == nil {
		b.HomeStops = map[string]int{}
	}
	b.HomeStops[company] = stop
}

func commonEdges(a, b []int) int {
	n := 0
	for _, e := range a {
		if slices.Contains(b, e) {
			n++
		}
	}
	return n
}

// matchStop finds the stop of to that shares the most edges with old. When no
// edge matches it keeps fallback.
func matchStop(old TileStop, to []TileStop, fallback int) int {
	if len(to) == 1 {
		return 0
	}
	best, score := -1, 0
	for i, st := range to {
		if n := commonEdges(old.Edges, st.Edges); n > score {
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

// homesOn lists the companies with their home in a hex and the stop it is on.
func (b *Board) homesOn(def *Def, coord string) map[string]int {
	homes := map[string]int{}
	for company, home := range def.Homes {
		if home == coord {
			homes[company] = b.homeStop(def, company)
		}
	}
	return homes
}

// moveStations moves the stations and homes on a replaced tile to the stops of
// the new tile with the same connections. homes is homesOn before the change.
func (b *Board) moveStations(def *Def, coord string, homes map[string]int, from, to Tile) {
	oldStops, newStops := from.Stops(), to.Stops()
	for company, stop := range homes {
		if stop < len(oldStops) {
			b.setHomeStop(def, company, matchStop(oldStops[stop], newStops, stop))
		}
	}
	if len(newStops) == 1 {
		return // one city: stationsOn already lists every saved stop there
	}
	capacity := func(i int) int {
		if slots := newStops[i].Slots; slots > 0 {
			return slots
		}
		return 1
	}
	moved := make([][]string, len(newStops))
	place := func(old TileStop, list []string, fallback int) {
		for _, company := range list {
			target := matchStop(old, newStops, fallback)
			if len(moved[target]) >= capacity(target) {
				target = -1
				best := -1
				for i := range newStops {
					if len(moved[i]) >= capacity(i) {
						continue
					}
					if n := commonEdges(old.Edges, newStops[i].Edges); n > best {
						target, best = i, n
					}
				}
				if target < 0 {
					target = matchStop(old, newStops, fallback)
				}
			}
			moved[target] = append(moved[target], company)
		}
	}
	if len(oldStops) == 1 {
		// Keep the saved stations of each city where they still fit, and
		// place only the rest by matching the old city's track.
		var rest []string
		for i := 0; i < 8; i++ {
			list := b.Tokens[cityKey(coord, i)]
			if len(list) == 0 {
				continue
			}
			if i < len(newStops) {
				fit := min(len(list), capacity(i))
				moved[i] = append(moved[i], list[:fit]...)
				rest = append(rest, list[fit:]...)
			} else {
				rest = append(rest, list...)
			}
		}
		place(oldStops[0], rest, 0)
	} else {
		for i := range oldStops {
			place(oldStops[i], slices.Clone(b.Tokens[cityKey(coord, i)]), i)
		}
		for i := len(oldStops); i < 8; i++ {
			if there := b.Tokens[cityKey(coord, i)]; len(there) > 0 {
				place(TileStop{}, slices.Clone(there), i)
			}
		}
	}
	for _, key := range b.tokenKeys(coord, 8) {
		delete(b.Tokens, key)
	}
	for i, list := range moved {
		if len(list) > 0 {
			b.Tokens[cityKey(coord, i)] = list
		}
	}
}

// stationsOn lists the stations on stop n of a hex. Once a hex has one stop,
// tokens saved under the former further stops are all in the first. Homes are
// not included here.
func (b *Board) stationsOn(coord string, tile Tile, stop int) []string {
	if stop > 0 {
		return slices.Clone(b.Tokens[cityKey(coord, stop)])
	}
	stations := slices.Clone(b.Tokens[coord])
	if len(tile.More) == 0 {
		for n := 1; n < 8; n++ {
			stations = append(stations, b.Tokens[cityKey(coord, n)]...)
		}
	}
	return stations
}

func (b *Board) setToken(def *Def, hex *Hex, company string, on bool, stop int, fl map[string]bool) error {
	if !def.known(company) {
		return fmt.Errorf("no company %q on this map", company)
	}
	coord := hex.Coord
	if !on {
		for _, key := range b.tokenKeys(coord, 8) {
			if at := slices.Index(b.Tokens[key], company); at >= 0 {
				left := slices.Delete(b.Tokens[key], at, at+1)
				if len(left) == 0 {
					delete(b.Tokens, key)
				} else {
					b.Tokens[key] = left
				}
			}
		}
		return nil
	}
	tile := b.tileOn(def, hex)
	stops := tile.Stops()
	if def.Homes[company] == coord {
		if stop == b.homeStop(def, company) {
			return nil // home station is already on this city
		}
		if stop < 0 || stop >= len(stops) {
			if len(stops) == 1 {
				return fmt.Errorf("%s has only one city", coord)
			}
			return fmt.Errorf("%s has no stop %d", coord, stop)
		}
		if len(stops) < 2 {
			return fmt.Errorf("%s has only one city", coord)
		}
		if stops[stop].Kind != "city" {
			return fmt.Errorf("%s stop %d is not a city", coord, stop)
		}
		slots := stops[stop].Slots
		if slots == 0 {
			slots = 1
		}
		used := len(b.stationsOn(coord, tile, stop))
		for name, h := range def.Homes {
			if h == coord && name != company && b.homeStop(def, name) == stop && b.homeReserved(def, fl, name) {
				used++ // floated home stations occupy a slot
			}
		}
		if used >= slots {
			return fmt.Errorf("%s has no free station slot", coord)
		}
		b.setHomeStop(def, company, stop)
		return nil
	}
	for n := 0; n < 8; n++ {
		if slices.Contains(b.Tokens[cityKey(coord, n)], company) {
			return nil // one station in each hex
		}
	}
	if stop < 0 || stop >= len(stops) {
		if len(stops) == 1 {
			return fmt.Errorf("%s has only one city", coord)
		}
		return fmt.Errorf("%s has no stop %d", coord, stop)
	}
	if stops[stop].Kind != "city" {
		return fmt.Errorf("%s stop %d is not a city", coord, stop)
	}
	slots := stops[stop].Slots
	if slots == 0 {
		slots = 1
	}
	used := len(b.stationsOn(coord, tile, stop))
	for name, h := range def.Homes {
		if h == coord && b.homeStop(def, name) == stop && b.homeReserved(def, fl, name) {
			used++ // floated home stations occupy a slot
		}
	}
	if used >= slots {
		return fmt.Errorf("%s has no free station slot", coord)
	}
	key := cityKey(coord, stop)
	b.Tokens[key] = append(b.Tokens[key], company)
	return nil
}

// homeReserved reports whether a company's home station counts against its hex.
// In 1862 a home station appears only once its company has floated; other maps
// keep their homes reserved from the start.
func (b *Board) homeReserved(def *Def, floated map[string]bool, company string) bool {
	if b.Homes[company] == HomeFree {
		return false
	}
	if !def.JointRoutes {
		return true
	}
	return floated[company]
}

// SyncTurns lists the turns of the current operating round and drops
// unentered ones that an undo took back. It reports whether anything changed.
func (b *Board) SyncTurns(round, or int, queue []string) bool {
	b.fill()
	kept := make([]Turn, 0, len(b.Turns)+len(queue))
	seen := map[string]bool{}
	for _, t := range b.Turns {
		current := t.Round == round && t.OR == or
		later := t.Round > round || t.Round == round && t.OR > or
		if !t.Entered && (later || current && !slices.Contains(queue, t.Company)) {
			continue
		}
		if current {
			seen[t.Company] = true
		}
		kept = append(kept, t)
	}
	for _, company := range queue {
		if !seen[company] {
			kept = append(kept, Turn{Round: round, OR: or, Company: company})
		}
	}
	changed := !slices.Equal(kept, b.Turns)
	b.Turns = kept
	return changed
}
