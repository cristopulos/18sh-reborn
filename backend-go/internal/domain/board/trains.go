package board

import (
	"fmt"
	"math"
	"slices"
)

// Train is a kind of train, listed in Def from the first to the last.
type Train struct {
	Name  string `json:"name"`
	Stops int    `json:"stops,omitempty"` // 0: no limit
	// Rusts names the train whose first purchase removes this one.
	Rusts string `json:"rusts,omitempty"`
	// Step selects the offboard value once this train is on the table.
	Step int `json:"step,omitempty"`
	// Diesel marks the final offboard value as its own: while it is on the
	// table, other trains keep the previous phase's offboard value (1889).
	Diesel bool `json:"-"`
	// Lingers: the train runs once more after rusting. The players remove it.
	Lingers bool `json:"lingers,omitempty"`
	// Car marks the Pullman car, which adds to the run of another train.
	Car bool `json:"car,omitempty"`
}

func (t Train) reach() int {
	if t.Stops == 0 {
		return math.MaxInt
	}
	return t.Stops
}

func (d *Def) train(name string) int {
	return slices.IndexFunc(d.Trains, func(t Train) bool { return t.Name == name })
}

// newest is the index of the latest train bought so far.
func (b *Board) newest(def *Def) int {
	return max(0, def.train(b.Newest))
}

// Running lists a company's trains that have not rusted.
func (b *Board) Running(def *Def, company string) []Train {
	var running []Train
	for _, name := range b.Trains[company] {
		i := def.train(name)
		if i < 0 {
			continue
		}
		train := def.Trains[i]
		if train.Car {
			continue
		}
		if train.Rusts == "" || train.Lingers || b.newest(def) < def.train(train.Rusts) {
			running = append(running, train)
		}
	}
	return running
}

// setTrain adds or removes one train. Rusted trains stay listed, so lowering
// Newest after a mistake brings them back.
func (b *Board) setTrain(def *Def, company, name string, on bool) error {
	if !def.known(company) {
		return fmt.Errorf("no company %q on this map", company)
	}
	i := def.train(name)
	if i < 0 {
		return fmt.Errorf("no train %q in this game", name)
	}
	if !on {
		if at := slices.Index(b.Trains[company], name); at >= 0 {
			b.Trains[company] = slices.Delete(b.Trains[company], at, at+1)
		}
		return nil
	}
	if rusts := def.Trains[i].Rusts; rusts != "" && !def.Trains[i].Lingers && b.newest(def) >= def.train(rusts) {
		return fmt.Errorf("%s-trains have rusted", name)
	}
	if def.Trains[i].Car && slices.Contains(b.Trains[company], name) {
		return fmt.Errorf("%s already has a Pullman car", company)
	}
	if len(b.Running(def, company)) >= 6 {
		return fmt.Errorf("%s has too many trains", company)
	}
	b.Trains[company] = append(b.Trains[company], name)
	if i > b.newest(def) && !def.Trains[i].Car {
		b.Newest = name
	}
	return nil
}
