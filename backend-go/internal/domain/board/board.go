// Package board describes the hex maps and tiles of supported games and the
// track laid on them. It is kept apart from game.State: the map is optional,
// may lag behind the table and never affects the accounts.
package board

// Tile is a track layout. Edges are numbered clockwise from the bottom side
// (0) to the lower right (5). Every tile holds at most one stop.
type Tile struct {
	ID    string `json:"id,omitempty"`
	Color string `json:"color"`
	Count int    `json:"count,omitempty"`
	Kind  string `json:"kind,omitempty"` // "city", "town", "offboard" or "" (plain track)
	// Revenue is the stop's value; offboard values change with the phase
	// ("30/60/100" for yellow, brown and diesel).
	Revenue string `json:"revenue,omitempty"`
	Slots   int    `json:"slots,omitempty"`
	Label   string `json:"label,omitempty"`
	Edges   []int  `json:"edges,omitempty"` // edges joined to the stop
	// Second lists the edges joined to a second, separate one-slot city of the
	// same value (New York).
	Second []int    `json:"second,omitempty"`
	Paths  [][2]int `json:"paths,omitempty"` // edges joined to each other
	Port   bool     `json:"port,omitempty"`  // only for port hexes
	Hex    string   `json:"hex,omitempty"`   // only for this hex, where it replaces the ordinary tiles
	// Fits widens the spaces a special tile can go on: "city" for a plain
	// junction that replaces a city, "any" for a city on any empty space.
	Fits string `json:"fits,omitempty"`
	// Pass is what a train earns for running through plain track.
	Pass int `json:"pass,omitempty"`
}

// Hex is a map space with its printed track. The letter of Coord is the
// column, the number the (doubled) row.
type Hex struct {
	Coord string `json:"coord"`
	Name  string `json:"name,omitempty"`
	Cost  int    `json:"cost,omitempty"`
	Port  bool   `json:"port,omitempty"`
	// Group joins several hexes into one place (Mexico).
	Group string `json:"group,omitempty"`
	Tile  Tile   `json:"tile"`
}

// Def is the unchanging part of a game's map.
type Def struct {
	// Pointy maps have hexes with a corner on top: letters are rows, and edge 0
	// is the lower left side.
	Pointy bool              `json:"pointy,omitempty"`
	Tiles  []Tile            `json:"tiles"`
	Hexes  []Hex             `json:"hexes"`
	Homes  map[string]string `json:"homes"` // company → home hex; empty when homes are chosen
	Trains []Train           `json:"trains"`
	// Values lists the value tokens drawn for the red areas.
	Values []string `json:"values,omitempty"`
	// Metros are the starting tiles of the possible metropolises.
	Metros map[string]Placed `json:"metros,omitempty"`
	// Powers are the private companies that change how a company's trains run.
	Powers []string `json:"powers,omitempty"`
}

// known reports whether a company can be on this map.
func (d *Def) known(company string) bool {
	if len(d.Homes) == 0 {
		return company != ""
	}
	_, ok := d.Homes[company]
	return ok
}

// area names the red area a hex belongs to.
func (h *Hex) area() string {
	if h.Group != "" {
		return h.Group
	}
	return h.Coord
}

// Hex returns the space at coord, or nil.
func (d *Def) Hex(coord string) *Hex {
	for i := range d.Hexes {
		if d.Hexes[i].Coord == coord {
			return &d.Hexes[i]
		}
	}
	return nil
}

// Tile returns the tile with the given number, or nil.
func (d *Def) Tile(id string) *Tile {
	for i := range d.Tiles {
		if d.Tiles[i].ID == id {
			return &d.Tiles[i]
		}
	}
	return nil
}
