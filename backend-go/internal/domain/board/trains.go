package board

import (
	"fmt"
	"math"
	"slices"
)

// Train is a kind of train, listed in Def from the first to the last.
type Train struct {
	Name string `json:"name"`
	// Kind is "freight", "local" or "express" in 1862; empty in other games.
	Kind string `json:"kind,omitempty"`
	// Letter is the 1862 train letter A-H (its phase and rust group).
	Letter string `json:"letter,omitempty"`
	Stops  int    `json:"stops,omitempty"` // 0: no limit
	// Small is the second number of an 1860 train: small stations and halts it
	// may call at besides the Stops large stations.
	Small int `json:"small,omitempty"`
	// Limit is the most trains a company may have when this train is newest;
	// 0 uses Def.MaxTrains.
	Limit int `json:"limit,omitempty"`
	// Visit and Pay describe an a/b train: it visits up to Visit stops and is
	// paid for the best Pay of them (one of them must hold its station).
	Visit int `json:"visit,omitempty"`
	Pay   int `json:"pay,omitempty"`
	// Distance is the most hex edges the train may travel when Def.EdgeCost is
	// set; 0 means no limit.
	Distance int `json:"distance,omitempty"`
	// Double names the gauge ("narrow" or "broad") whose links count double.
	Double string `json:"double,omitempty"`
	// NoNarrow forbids narrow-gauge track (1849 E-train).
	NoNarrow bool `json:"noNarrow,omitempty"`
	// DoubleStops doubles the revenue of stops marked Hex.Double.
	DoubleStops bool `json:"doubleStops,omitempty"`
	// Rusts names the train whose first purchase removes this one.
	Rusts string `json:"rusts,omitempty"`
	// Obsolete names the train whose purchase makes this one obsolete: it runs
	// once more ("last run") and the players remove it.
	Obsolete string `json:"obsolete,omitempty"`
	// Step selects the offboard value once this train is on the table.
	Step int `json:"step,omitempty"`
	// Diesel marks the final offboard value as its own: while it is on the
	// table, other trains keep the previous phase's offboard value (1889).
	Diesel bool `json:"-"`
	// Lingers: the train runs once more after rusting. The players remove it.
	Lingers bool `json:"lingers,omitempty"`
	// Car marks the Pullman car, which adds to the run of another train.
	Car bool `json:"car,omitempty"`
	// EndsBonuses ends company hex bonuses when this train is newest.
	EndsBonuses bool `json:"endsBonuses,omitempty"`
	// Colors are the tile colours that may be laid when this train is newest.
	Colors []string `json:"colors,omitempty"`
}

func (t Train) reach() int {
	if t.Visit > 0 {
		return t.Visit
	}
	if t.Stops > 0 {
		return t.Stops
	}
	if t.Distance > 0 {
		return t.Distance
	}
	return math.MaxInt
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
	limit := 6
	if def.MaxTrains > 0 {
		limit = def.MaxTrains
	}
	if most := def.Trains[b.newest(def)].Limit; most > 0 {
		limit = most
	}
	running := b.Running(def, company)
	if len(running) >= limit {
		return fmt.Errorf("%s has too many trains", company)
	}
	if def.JointRoutes {
		letter := "A"
		if b.Newest != "" {
			if newest := def.train(b.Newest); newest >= 0 {
				letter = def.Trains[newest].Letter
			}
		}
		if letter == "" {
			letter = "A"
		}
		if letter >= "G" {
			if len(running) >= 3 {
				return fmt.Errorf("%s has too many trains", company)
			}
		} else {
			perKind := 3
			if letter >= "E" {
				perKind = 2
			}
			kind := def.Trains[i].Kind
			inKind := 0
			for _, t := range running {
				if t.Kind == kind {
					inKind++
				}
			}
			if inKind >= perKind || len(running) >= perKind*3 {
				return fmt.Errorf("%s has too many trains", company)
			}
		}
	}
	b.Trains[company] = append(b.Trains[company], name)
	delete(b.Leases, company)
	if i > b.newest(def) && !def.Trains[i].Car {
		b.Newest = name
	}
	return nil
}
