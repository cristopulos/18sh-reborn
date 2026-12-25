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
	Revenue string   `json:"revenue,omitempty"`
	Slots   int      `json:"slots,omitempty"`
	Label   string   `json:"label,omitempty"`
	Edges   []int    `json:"edges,omitempty"` // edges joined to the stop
	Paths   [][2]int `json:"paths,omitempty"` // edges joined to each other
	Port    bool     `json:"port,omitempty"`  // only for port hexes
}

// Hex is a map space with its printed track. The letter of Coord is the
// column, the number the (doubled) row.
type Hex struct {
	Coord string `json:"coord"`
	Name  string `json:"name,omitempty"`
	Cost  int    `json:"cost,omitempty"`
	Port  bool   `json:"port,omitempty"`
	Tile  Tile   `json:"tile"`
}

// Def is the unchanging part of a game's map.
type Def struct {
	Tiles  []Tile            `json:"tiles"`
	Hexes  []Hex             `json:"hexes"`
	Homes  map[string]string `json:"homes"` // company → home hex
	Trains []Train           `json:"trains"`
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
