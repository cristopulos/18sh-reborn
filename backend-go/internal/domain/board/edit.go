package board

import (
	"fmt"
	"slices"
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

// For returns the map of a variant, or nil when it has none.
func For(variant string) *Def {
	if variant == "1889 Shikkoku" {
		return shikoku
	}
	if variant == "18USA" {
		return usa
	}
	return nil
}

// Edit is one change to the board. Op is "tile" (an empty Tile restores the
// printed hex), "token" or "train" (On adds, otherwise removes), "newest" (the
// latest Train bought), "value" (a red area's Value), "bonus" (a Value of "10",
// "20" or "10/20", for one Company or all), "power" (a private company as
// Value) or "turn". A Turn sent along is marked as given.
type Edit struct {
	Op      string `json:"op"`
	Hex     string `json:"hex"`
	Tile    string `json:"tile"`
	Rot     int    `json:"rot"`
	Company string `json:"company"`
	On      bool   `json:"on"`
	Train   string `json:"train"`
	Value   string `json:"value"`
	Second  bool   `json:"second"` // the token goes on the hex's second city
	Turn    *Turn  `json:"turn"`
}

// Apply makes an edit. It checks only that the pieces exist and fit the hex:
// upgrade order is left to the page, so any mistake can be corrected directly.
func (b *Board) Apply(def *Def, e Edit) error {
	b.fill()
	hex := def.Hex(e.Hex)
	if hex == nil && (e.Op == "tile" || e.Op == "token" || e.Op == "bonus" || e.Op == "value") {
		return fmt.Errorf("no hex %q on this map", e.Hex)
	}
	switch e.Op {
	case "tile":
		if e.Tile == "" {
			delete(b.Tiles, e.Hex)
			break
		}
		tile := def.Tile(e.Tile)
		if tile == nil || e.Rot < 0 || e.Rot > 5 {
			return fmt.Errorf("no tile %q with rotation %d", e.Tile, e.Rot)
		}
		if hex.Tile.Color == "gray" || hex.Tile.Color == "red" {
			return fmt.Errorf("%s cannot hold a tile", e.Hex)
		}
		if !tile.fits(hex) {
			return fmt.Errorf("tile %s does not fit %s", e.Tile, e.Hex)
		}
		b.Tiles[e.Hex] = Placed{Tile: e.Tile, Rot: e.Rot}
	case "token":
		if err := b.setToken(def, hex, e.Company, e.On, e.Second); err != nil {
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

// secondCity is the key in Tokens for the second city of a hex.
func secondCity(coord string) string { return coord + "/2" }

// stationsOn lists the stations in the first or second city of a hex. Once the
// two are joined, everything is in the first. Homes are not included.
func (b *Board) stationsOn(coord string, tile Tile, second bool) []string {
	if second {
		return slices.Clone(b.Tokens[secondCity(coord)])
	}
	stations := slices.Clone(b.Tokens[coord])
	if len(tile.Second) == 0 {
		stations = append(stations, b.Tokens[secondCity(coord)]...)
	}
	return stations
}

func (b *Board) setToken(def *Def, hex *Hex, company string, on, second bool) error {
	if !def.known(company) {
		return fmt.Errorf("no company %q on this map", company)
	}
	coord := hex.Coord
	if !on {
		for _, key := range []string{coord, secondCity(coord)} {
			if at := slices.Index(b.Tokens[key], company); at >= 0 {
				b.Tokens[key] = slices.Delete(b.Tokens[key], at, at+1)
			}
		}
		return nil
	}
	if def.Homes[company] == coord || slices.Contains(b.Tokens[coord], company) || slices.Contains(b.Tokens[secondCity(coord)], company) {
		return nil // one station in each hex
	}
	tile := b.tileOn(def, hex)
	key, slots := coord, tile.Slots
	if second {
		if len(tile.Second) == 0 {
			return fmt.Errorf("%s has only one city", coord)
		}
		key, slots = secondCity(coord), 1
	}
	used := len(b.stationsOn(coord, tile, second))
	for _, h := range def.Homes {
		if h == coord {
			used++ // home stations are reserved from the start
		}
	}
	if used >= slots {
		return fmt.Errorf("%s has no free station slot", coord)
	}
	b.Tokens[key] = append(b.Tokens[key], company)
	return nil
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
