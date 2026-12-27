// Package board describes the hex maps and tiles of supported games and the
// track laid on them. It is kept apart from game.State: the map is optional,
// may lag behind the table and never affects the accounts.
package board

import "strings"

// TileStop is one stop of a tile besides its first one: a second city of an OO
// tile or New York, a second town, or one of Chicago's cities.
type TileStop struct {
	Kind    string `json:"kind,omitempty"` // "city", "town", "halt" or "offboard"
	Revenue string `json:"revenue,omitempty"`
	Slots   int    `json:"slots,omitempty"`
	Edges   []int  `json:"edges,omitempty"`
	Narrow  []int  `json:"narrow,omitempty"` // narrow-gauge edges joined to the stop
	Dual    []int  `json:"dual,omitempty"`   // dual-gauge edges joined to the stop
	// Group joins offboards that are one place (1862 regions and London).
	Group string `json:"group,omitempty"`
}

// Tile is a track layout. Edges are numbered clockwise from the bottom side
// (0) to the lower right (5). The fields before More describe the first stop.
type Tile struct {
	ID    string `json:"id,omitempty"`
	Color string `json:"color"`
	Count int    `json:"count,omitempty"` // 0 means unlimited
	Kind  string `json:"kind,omitempty"`  // "city", "town", "halt", "offboard" or "" (plain track)
	// Revenue is the stop's value; offboard values change with the phase
	// ("30/60/100" for yellow, brown and diesel).
	Revenue string `json:"revenue,omitempty"`
	Slots   int    `json:"slots,omitempty"`
	Label   string `json:"label,omitempty"`
	Edges   []int  `json:"edges,omitempty"`  // edges joined to the stop
	Narrow  []int  `json:"narrow,omitempty"` // narrow-gauge edges joined to the stop
	Dual    []int  `json:"dual,omitempty"`   // dual-gauge edges joined to the stop
	// Group joins offboards that are one place (1862 regions and London).
	Group string `json:"group,omitempty"`
	// More lists further stops on the same tile.
	More []TileStop `json:"more,omitempty"`
	// Joins lists pairs of stops joined by track inside the tile (1860).
	Joins [][2]int `json:"joins,omitempty"`
	// Fixed marks a tile that may only be laid unturned (1860).
	Fixed       bool     `json:"fixed,omitempty"`
	Paths       [][2]int `json:"paths,omitempty"`       // edges joined to each other
	NarrowPaths [][2]int `json:"narrowPaths,omitempty"` // paths with narrow gauge
	DualPaths   [][2]int `json:"dualPaths,omitempty"`   // paths with dual gauge
	Port        bool     `json:"port,omitempty"`        // only for port hexes
	Hex         string   `json:"hex,omitempty"`         // only for this hex, where it replaces the ordinary tiles
	// Fits widens the spaces a special tile can go on: "city" for a plain
	// junction that replaces a city, "any" for a city on any empty space.
	Fits string `json:"fits,omitempty"`
	// Pass is what a train earns for running through plain track.
	Pass int `json:"pass,omitempty"`
	// EW is the number printed at this end for 1846's east-west bonus.
	EW int `json:"ew,omitempty"`
}

// Parent is the tile number shared by hidden tile versions (16 for 16_1a).
func (t Tile) Parent() string {
	if i := strings.IndexByte(t.ID, '_'); i >= 0 {
		return t.ID[:i]
	}
	return t.ID
}

// Stops lists the stops of a tile, the first one included.
func (t Tile) Stops() []TileStop {
	stops := []TileStop{{Kind: t.Kind, Revenue: t.Revenue, Slots: t.Slots, Edges: t.Edges, Narrow: t.Narrow, Dual: t.Dual, Group: t.Group}}
	return append(stops, t.More...)
}

// Hex is a map space with its printed track. The letter of Coord is the
// column, the number the (doubled) row.
type EdgeCost struct {
	Edge int `json:"edge"`
	Cost int `json:"cost"`
}

type Hex struct {
	Coord string `json:"coord"`
	Name  string `json:"name,omitempty"`
	Cost  int    `json:"cost,omitempty"`
	Port  bool   `json:"port,omitempty"`
	Ports int    `json:"ports,omitempty"`
	// Group joins several hexes into one place (Mexico) or one route group.
	Group string `json:"group,omitempty"`
	// Closed lists the edges where track does not connect to the neighbour.
	Closed []int      `json:"closed,omitempty"`
	Costs  []EdgeCost `json:"costs,omitempty"` // border costs shown on the edge
	// EW is the number printed at a 1846 east-west end.
	EW int `json:"ew,omitempty"`
	// Double marks a stop doubled by an 1849 E-train.
	Double bool `json:"double,omitempty"`
	Tile   Tile `json:"tile"`
}

// Def is the unchanging part of a game's map.
type Def struct {
	// Pointy maps have hexes with a corner on top: letters are rows, and edge 0
	// is the lower left side.
	Pointy bool `json:"pointy,omitempty"`
	// SwapAxes maps numbers on the x axis and letters on the y axis (1849).
	SwapAxes bool              `json:"swapAxes,omitempty"`
	Tiles    []Tile            `json:"tiles"`
	Hexes    []Hex             `json:"hexes"`
	Homes    map[string]string `json:"homes"` // company → home hex; empty when homes are chosen
	// HomeStop is the stop on the home hex where a company's home station sits.
	HomeStop map[string]int `json:"homeStop,omitempty"`
	Trains   []Train        `json:"trains"`
	// Values lists the value tokens drawn for the red areas.
	Values []string `json:"values,omitempty"`
	// Metros are the starting tiles of the possible metropolises.
	Metros map[string]Placed `json:"metros,omitempty"`
	// Powers are the private companies that change how a company's trains run.
	Powers []string `json:"powers,omitempty"`
	// BonusValues are the values that can be added as hex bonuses.
	BonusValues []string `json:"bonusValues,omitempty"`
	// EdgeCost makes trains count hex edges (1849) instead of stops.
	EdgeCost bool `json:"edgeCost,omitempty"`
	// PortMinStops is the least number of non-port stops a route that uses a
	// port may have (1849 10.5.1: ports do not count).
	PortMinStops int `json:"portMinStops,omitempty"`
	// QuakeHex is reset to its printed tile by the quake edit after QuakeTrain is newest.
	QuakeHex   string `json:"quakeHex,omitempty"`
	QuakeTrain string `json:"quakeTrain,omitempty"`
	// LimitedGroups gives the most routes that may end in each group (18USA Mexico).
	LimitedGroups map[string]int `json:"limitedGroups,omitempty"`
	// JointRoutes uses the 1862 joint solver: routes of a company may share
	// track and stops, revenue is paid once per stop or group, and local
	// routes earn a subsidy per unshared hex.
	JointRoutes bool `json:"jointRoutes,omitempty"`
	// LondonGroup is the offboard group that needs the rail link power.
	LondonGroup string `json:"londonGroup,omitempty"`
	// HaltRoutes uses the 1860 solver: large stations, small stations and halts
	// count separately, and halts earn the company a subsidy.
	HaltRoutes bool `json:"haltRoutes,omitempty"`
	// FromGame maps take trains, leases and the stage of the game from the
	// tracker (1860, see Table); the page does not edit them.
	FromGame bool `json:"fromGame,omitempty"`
	// UpgradeMode selects map-specific tile rules ("1860" or "1862").
	UpgradeMode string `json:"upgradeMode,omitempty"`
	// LabelChanges lets a city change label on upgrade at a named hex (1862).
	LabelChanges []LabelChange `json:"labelChanges,omitempty"`
	// MaxTrains caps how many trains one company can be given on the map page.
	MaxTrains int `json:"maxTrains,omitempty"`
}

// LabelChange is a label a city may change to when upgraded on one hex.
type LabelChange struct {
	Hex  string `json:"hex"`
	From string `json:"from"`
	To   string `json:"to"`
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
