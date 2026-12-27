package board

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Bonus is a token that adds to every train running through its hex: coal,
// oil, ore, a bridge or a city subsidy. With a Company, only its trains earn it.
type Bonus struct {
	Value   string `json:"value"` // "10", "20", or "10/20" for 20 from phase 5
	Company string `json:"company,omitempty"`
}

const maxBonuses = 6 // on one area

// areaKeys lists the key of an area and the hex keys where old saves may have
// put its bonuses before they were kept per area.
func areaKeys(def *Def, area string) []string {
	keys := []string{area}
	for i := range def.Hexes {
		h := &def.Hexes[i]
		if h.area() == area && h.Coord != area {
			keys = append(keys, h.Coord)
		}
	}
	return keys
}

func (b *Board) setBonus(def *Def, hex *Hex, bonus Bonus, on bool) error {
	if !slices.Contains(def.BonusValues, bonus.Value) {
		return fmt.Errorf("no bonus %q in this game", bonus.Value)
	}
	if on && bonus.Company != "" && !def.known(bonus.Company) {
		return fmt.Errorf("no company %q on this map", bonus.Company)
	}
	area := hex.area()
	keys := areaKeys(def, area)
	if !on {
		for _, key := range keys {
			there := b.Bonuses[key]
			if at := slices.Index(there, bonus); at >= 0 {
				there = slices.Delete(there, at, at+1)
				if len(there) == 0 {
					delete(b.Bonuses, key)
				} else {
					b.Bonuses[key] = there
				}
				break
			}
		}
		return nil
	}
	count := 0
	for _, key := range keys {
		count += len(b.Bonuses[key])
	}
	if count >= maxBonuses {
		return fmt.Errorf("%s has too many bonuses", area)
	}
	b.Bonuses[area] = append(b.Bonuses[area], bonus)
	return nil
}

// bonus is what the tokens on a hex's area add to each of a company's trains.
func (b *Board) bonus(def *Def, coord, company string) int {
	if len(b.Bonuses) == 0 {
		return 0
	}
	newest := def.Trains[b.newest(def)]
	if newest.EndsBonuses {
		return 0
	}
	keys := []string{coord}
	if h := def.Hex(coord); h != nil && h.Group != "" {
		keys = areaKeys(def, h.area())
	}
	sum := 0
	for _, key := range keys {
		for _, bonus := range b.Bonuses[key] {
			if bonus.Company != "" && bonus.Company != company {
				continue
			}
			switch bonus.Value {
			case "10/20":
				if newest.Step >= 2 {
					sum += 20
				} else {
					sum += 10
				}
			default:
				v, _ := strconv.Atoi(bonus.Value)
				sum += v
			}
		}
	}
	return sum
}

// Takeover is a company that left the game. By is the company that took over
// its stations and trains, or empty.
type Takeover struct{ Company, By string }

// Move is a takeover carried out on the map, with what it changed.
type Move struct {
	Company string              `json:"company"`
	By      string              `json:"by,omitempty"`
	Tokens  map[string][]string `json:"tokens"`
	Trains  map[string][]string `json:"trains"`
	Bonuses map[string][]Bonus  `json:"bonuses"`
	Powers  map[string][]string `json:"powers"`
}

func cloned[T any](m map[string][]T) map[string][]T {
	c := maps.Clone(m)
	for key, list := range c {
		c[key] = slices.Clone(list)
	}
	return c
}

// SyncTakeovers carries out the takeovers the map has not seen yet, and takes
// back those an undo removed. It reports whether anything changed.
func (b *Board) SyncTakeovers(def *Def, all []Takeover) bool {
	b.fill()
	same := 0
	for same < len(all) && same < len(b.Moves) && all[same] == (Takeover{b.Moves[same].Company, b.Moves[same].By}) {
		same++
	}
	changed := same < len(all) || same < len(b.Moves)
	if same < len(b.Moves) {
		before := b.Moves[same]
		b.Tokens, b.Trains, b.Bonuses, b.Powers = before.Tokens, before.Trains, before.Bonuses, before.Powers
		b.Moves = b.Moves[:same]
	}
	for _, t := range all[same:] {
		b.Moves = append(b.Moves, Move{t.Company, t.By, cloned(b.Tokens), cloned(b.Trains), cloned(b.Bonuses), cloned(b.Powers)})
		b.take(def, t)
	}
	return changed
}

func (b *Board) take(def *Def, t Takeover) {
	// A fixed home station has no token of its own; its new owner needs one.
	if home := def.Homes[t.Company]; home != "" && t.By != "" {
		key := cityKey(home, b.homeStop(def, t.Company))
		if def.Homes[t.By] != home && !slices.Contains(b.Tokens[key], t.Company) {
			b.Tokens[key] = append(b.Tokens[key], t.Company)
		}
	}
	for key, there := range b.Tokens {
		at := slices.Index(there, t.Company)
		if at < 0 {
			continue
		}
		// A company has one station in a hex, counting all its cities.
		coord, _, _ := strings.Cut(key, "/")
		sameHex := def.Homes[t.By] == coord || slices.Contains(b.Tokens[coord], t.By)
		for n := 1; !sameHex && n < 8; n++ {
			sameHex = slices.Contains(b.Tokens[cityKey(coord, n)], t.By)
		}
		if t.By == "" || sameHex {
			b.Tokens[key] = slices.Delete(there, at, at+1)
		} else {
			there[at] = t.By
		}
	}
	for coord, there := range b.Bonuses {
		kept := there[:0]
		for _, bonus := range there {
			if bonus.Company == t.Company {
				if t.By == "" {
					continue
				}
				bonus.Company = t.By
			}
			kept = append(kept, bonus)
		}
		b.Bonuses[coord] = kept
	}
	if t.By != "" {
		b.Trains[t.By] = append(b.Trains[t.By], b.Trains[t.Company]...)
		b.Powers[t.By] = append(b.Powers[t.By], b.Powers[t.Company]...)
	}
	delete(b.Trains, t.Company)
	delete(b.Powers, t.Company)
}
