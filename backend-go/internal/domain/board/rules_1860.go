package board

import (
	"fmt"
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

// setLease records the train an insolvent company leases, or ends the lease.
func (b *Board) setLease(def *Def, company, name string, on bool) error {
	if !def.HaltRoutes || !def.known(company) {
		return fmt.Errorf("%q cannot lease a train", company)
	}
	if !on {
		delete(b.Leases, company)
		return nil
	}
	i := def.train(name)
	if i < 0 {
		return fmt.Errorf("no train %q in this game", name)
	}
	if rusts := def.Trains[i].Rusts; rusts != "" && b.newest(def) >= def.train(rusts) {
		return fmt.Errorf("%s-trains have rusted", name)
	}
	if len(b.Running(def, company)) > 0 {
		return fmt.Errorf("%s has a train and cannot lease one", company)
	}
	if b.Leases == nil {
		b.Leases = map[string]string{}
	}
	b.Leases[company] = name
	return nil
}

// leased1860 is the train a company without trains leases, or nil. A lease of a
// train that has rusted since is void.
func (b *Board) leased1860(def *Def, company string) *Train {
	i := def.train(b.Leases[company])
	if i < 0 || len(b.Running(def, company)) > 0 {
		return nil
	}
	if rusts := def.Trains[i].Rusts; rusts != "" && b.newest(def) >= def.train(rusts) {
		return nil
	}
	return &def.Trains[i]
}
