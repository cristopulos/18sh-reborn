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
	if b.Turns == nil {
		b.Turns = []Turn{}
	}
}

// For returns the map of a variant, or nil when it has none.
func For(variant string) *Def {
	if variant == "1889 Shikkoku" {
		return shikoku
	}
	return nil
}

// Edit is one change to the board. Op is "tile" (an empty Tile restores the
// printed hex), "token" or "train" (On adds, otherwise removes), "newest" (the
// latest Train bought) or "turn". A Turn sent along is marked as given.
type Edit struct {
	Op      string `json:"op"`
	Hex     string `json:"hex"`
	Tile    string `json:"tile"`
	Rot     int    `json:"rot"`
	Company string `json:"company"`
	On      bool   `json:"on"`
	Train   string `json:"train"`
	Turn    *Turn  `json:"turn"`
}

// Apply makes an edit. It checks only that the pieces exist and fit the hex:
// upgrade order is left to the page, so any mistake can be corrected directly.
func (b *Board) Apply(def *Def, e Edit) error {
	b.fill()
	hex := def.Hex(e.Hex)
	if hex == nil && (e.Op == "tile" || e.Op == "token") {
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
		if tile.Kind != hex.Tile.Kind {
			return fmt.Errorf("tile %s does not fit %s", e.Tile, e.Hex)
		}
		b.Tiles[e.Hex] = Placed{Tile: e.Tile, Rot: e.Rot}
	case "token":
		if err := b.setToken(def, hex, e.Company, e.On); err != nil {
			return err
		}
	case "train":
		if err := b.setTrain(def, e.Company, e.Train, e.On); err != nil {
			return err
		}
	case "newest":
		if def.train(e.Train) < 0 {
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

func (b *Board) setToken(def *Def, hex *Hex, company string, on bool) error {
	home, known := def.Homes[company]
	if !known {
		return fmt.Errorf("no company %q on this map", company)
	}
	at := slices.Index(b.Tokens[hex.Coord], company)
	if !on {
		if at >= 0 {
			b.Tokens[hex.Coord] = slices.Delete(b.Tokens[hex.Coord], at, at+1)
		}
		return nil
	}
	if at >= 0 || home == hex.Coord {
		return nil
	}
	slots := hex.Tile.Slots
	if placed, ok := b.Tiles[hex.Coord]; ok {
		if tile := def.Tile(placed.Tile); tile != nil {
			slots = tile.Slots
		}
	}
	used := len(b.Tokens[hex.Coord])
	for _, h := range def.Homes {
		if h == hex.Coord {
			used++ // home stations are reserved from the start
		}
	}
	if used >= slots {
		return fmt.Errorf("%s has no free station slot", hex.Coord)
	}
	b.Tokens[hex.Coord] = append(b.Tokens[hex.Coord], company)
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
