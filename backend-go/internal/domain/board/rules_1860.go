package board

import (
	"maps"
	"slices"
)

// The later stages of an 1860 game.
const (
	// EraSouthern starts with the stock round after the first 9+5 train: no
	// more track or bases, and halts no longer count.
	EraSouthern = "southern"
	// EraBritish is the nationalised railway: a train's first number is all
	// the stations it may call at.
	EraBritish = "british"
)

// stations1860 counts the large stations of a tile and its small ones with the
// halts.
func (t *Tile) stations1860() (large, small int) {
	for _, st := range t.Stops() {
		switch st.Kind {
		case "city":
			large++
		case "town", "halt":
			small++
		}
	}
	return large, small
}

// fits1860 reports whether a tile suits a hex: a lettered hex takes only tiles
// with its letter, any other one a tile with as many large stations and as many
// villages (each a small station or a halt).
func (t *Tile) fits1860(hex *Hex) bool {
	if t.Label != "" || hex.Tile.Label != "" {
		return t.Label == hex.Tile.Label
	}
	large, small := t.stations1860()
	wantLarge, wantSmall := hex.Tile.stations1860()
	return large == wantLarge && small == wantSmall
}

// Table is what an 1860 map takes from the tracker, so that nothing is entered
// twice: the trains are bought, returned and scrapped there.
type Table struct {
	Trains       map[string][]string // company → its trains
	Newest       string              // latest train sold by the bank; "" before the first
	Leases       map[string]string   // company → the train it leases
	Era          string
	TracksClosed bool
}

// SyncTable copies the trains and the stage of the game to the map. It reports
// whether anything changed.
func (b *Board) SyncTable(t Table) bool {
	b.fill()
	if maps.EqualFunc(b.Trains, t.Trains, slices.Equal[[]string]) && maps.Equal(b.Leases, t.Leases) &&
		b.Newest == t.Newest && b.Era == t.Era && b.TracksClosed == t.TracksClosed {
		return false
	}
	b.Trains, b.Leases = t.Trains, t.Leases
	b.Newest, b.Era, b.TracksClosed = t.Newest, t.Era, t.TracksClosed
	b.fill()
	return true
}

// leased1860 is the train a company without trains leases, or nil.
func (b *Board) leased1860(def *Def, company string) *Train {
	i := def.train(b.Leases[company])
	if i < 0 || len(b.Running(def, company)) > 0 {
		return nil
	}
	return &def.Trains[i]
}
