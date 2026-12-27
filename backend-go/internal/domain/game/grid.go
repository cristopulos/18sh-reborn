// internal/domain/game/grid.go
//
// Two-dimensional stock market (1830) plus the shared per-cell zone data.
//
// Source: Agents/2026-11-14-18xx-18usa-compliance-scan/1830-1846-constants.md
// (extracted from tobymao/18xx g_1830 + lib/engine/stock_movement.rb,
// TwoDimensionalMovement), verified 2026-11-14.
//
// Movement (verbatim from the engine):
//   - left:  same row col−1 when that cell exists, else one row DOWN (same col)
//   - right: same row col+1 when that cell exists, else one row UP (same col)
//   - down:  one row down (same col), no-op in the bottom row
//   - up:    one row up (same col), no-op in the top row
//
// A move whose destination cell does not exist (ragged rows) is a no-op.
package game

// GridPosStride is the encoding step for grid positions: a company's
// MarketPos is row*GridPosStride + col, so row/col survive the int payload.
const GridPosStride = 100

// CellZones is the zone information of one market cell.
type CellZones struct {
	Par           bool // p
	Close         bool // c
	NoCertLimit   bool // y — shares of a company here don't count to the cert limit
	UnlimitedHold bool // o — unlimited holding, ownership cap bypassed
	MultipleBuy   bool // b — multiple-share buys, cert/ownership limits bypassed
	SafePar       bool // s
	// Acquisition marks an `0a` cell: dividend movement is computed from the
	// fixed AcquisitionPrice instead of the printed value (18USA row).
	Acquisition bool
	// Endgame marks an `e` cell: a corporation's price landing here triggers
	// the endgame (the variant's EndgameTiming decides when the game stops).
	Endgame bool
	// ParGreen marks an `x` cell (1849: par from phase 6H), ParBrown a `z`
	// cell (1849: par from phase 10H).
	ParGreen bool
	ParBrown bool
	// Blue marks a `u` cell (1849: the blue zone, only entered from phase 16H).
	Blue bool
	// RightUpBeforeBlue marks an 1849 cell (218, 240, 276) whose right move
	// steps up instead while the blue zone is still closed.
	RightUpBeforeBlue bool
	// Repar marks an 1862 `r` cell: legal for an unchartered par (together
	// with the `p` cells).
	Repar bool
	// IgnoreOne / IgnoreTwo mark 1862 `i` / `j` cells: a non-president sale
	// ignores the first one / two shares when moving the price.
	IgnoreOne bool
	IgnoreTwo bool
}

// GridCell is one cell of a two-dimensional market. Value 0 means the cell
// does not exist (ragged row padding).
type GridCell struct {
	Value int
	Zones CellZones
}

// GridPos builds a market position from row/col.
func GridPos(row, col int) int { return row*GridPosStride + col }

// GridCoords splits a market position into row/col.
func GridCoords(pos int) (int, int) {
	if pos < 0 {
		return -1, -1
	}
	return pos / GridPosStride, pos % GridPosStride
}

// Market1830 is the exact 1830 grid (11 ragged rows, left-aligned; empty
// strings in the source are zero-value cells).
var Market1830 = [][]GridCell{
	{ // R0
		{60, CellZones{NoCertLimit: true}}, {67, CellZones{}}, {71, CellZones{}}, {76, CellZones{}},
		{82, CellZones{}}, {90, CellZones{}}, {100, CellZones{Par: true}}, {112, CellZones{}},
		{126, CellZones{}}, {142, CellZones{}}, {160, CellZones{}}, {180, CellZones{}},
		{200, CellZones{}}, {225, CellZones{}}, {250, CellZones{}}, {275, CellZones{}},
		{300, CellZones{}}, {325, CellZones{}}, {350, CellZones{}},
	},
	{ // R1
		{53, CellZones{NoCertLimit: true}}, {60, CellZones{NoCertLimit: true}}, {66, CellZones{}},
		{70, CellZones{}}, {76, CellZones{}}, {82, CellZones{}}, {90, CellZones{Par: true}},
		{100, CellZones{}}, {112, CellZones{}}, {126, CellZones{}}, {142, CellZones{}},
		{160, CellZones{}}, {180, CellZones{}}, {200, CellZones{}}, {220, CellZones{}},
		{240, CellZones{}}, {260, CellZones{}}, {280, CellZones{}}, {300, CellZones{}},
	},
	{ // R2
		{46, CellZones{NoCertLimit: true}}, {55, CellZones{NoCertLimit: true}}, {60, CellZones{NoCertLimit: true}},
		{65, CellZones{}}, {70, CellZones{}}, {76, CellZones{}}, {82, CellZones{Par: true}},
		{90, CellZones{}}, {100, CellZones{}}, {111, CellZones{}}, {125, CellZones{}},
		{140, CellZones{}}, {155, CellZones{}}, {170, CellZones{}}, {185, CellZones{}}, {200, CellZones{}},
	},
	{ // R3
		{39, CellZones{UnlimitedHold: true}}, {48, CellZones{NoCertLimit: true}}, {54, CellZones{NoCertLimit: true}},
		{60, CellZones{NoCertLimit: true}}, {66, CellZones{}}, {71, CellZones{}},
		{76, CellZones{Par: true}}, {82, CellZones{}}, {90, CellZones{}}, {100, CellZones{}},
		{110, CellZones{}}, {120, CellZones{}}, {130, CellZones{}},
	},
	{ // R4
		{32, CellZones{UnlimitedHold: true}}, {41, CellZones{UnlimitedHold: true}},
		{48, CellZones{NoCertLimit: true}}, {55, CellZones{NoCertLimit: true}},
		{62, CellZones{}}, {67, CellZones{}}, {71, CellZones{Par: true}}, {76, CellZones{}},
		{82, CellZones{}}, {90, CellZones{}}, {100, CellZones{}},
	},
	{ // R5
		{25, CellZones{MultipleBuy: true}}, {34, CellZones{UnlimitedHold: true}},
		{42, CellZones{UnlimitedHold: true}}, {50, CellZones{NoCertLimit: true}},
		{58, CellZones{NoCertLimit: true}}, {65, CellZones{}}, {67, CellZones{Par: true}},
		{71, CellZones{}}, {75, CellZones{}}, {80, CellZones{}},
	},
	{ // R6
		{18, CellZones{MultipleBuy: true}}, {27, CellZones{MultipleBuy: true}},
		{36, CellZones{UnlimitedHold: true}}, {45, CellZones{UnlimitedHold: true}},
		{54, CellZones{NoCertLimit: true}}, {63, CellZones{}}, {67, CellZones{}},
		{69, CellZones{}}, {70, CellZones{}},
	},
	{ // R7
		{10, CellZones{MultipleBuy: true}}, {20, CellZones{MultipleBuy: true}},
		{30, CellZones{MultipleBuy: true}}, {40, CellZones{UnlimitedHold: true}},
		{50, CellZones{NoCertLimit: true}}, {60, CellZones{NoCertLimit: true}},
		{67, CellZones{}}, {68, CellZones{}},
	},
	{ // R8
		{}, {10, CellZones{MultipleBuy: true}}, {20, CellZones{MultipleBuy: true}},
		{30, CellZones{MultipleBuy: true}}, {40, CellZones{UnlimitedHold: true}},
		{50, CellZones{NoCertLimit: true}}, {60, CellZones{NoCertLimit: true}},
	},
	{ // R9
		{}, {}, {10, CellZones{MultipleBuy: true}}, {20, CellZones{MultipleBuy: true}},
		{30, CellZones{MultipleBuy: true}}, {40, CellZones{UnlimitedHold: true}},
		{50, CellZones{NoCertLimit: true}},
	},
	{ // R10
		{}, {}, {}, {10, CellZones{MultipleBuy: true}}, {20, CellZones{MultipleBuy: true}},
		{30, CellZones{MultipleBuy: true}}, {40, CellZones{UnlimitedHold: true}},
	},
}

// GridMarket is a named ragged two-dimensional stock market.
type GridMarket struct {
	ID   string
	Rows [][]GridCell
}

// gridMarkets is the registry of named grids; profiles reference one by layout
// id and tests can register synthetic grids.
var gridMarkets = map[string]*GridMarket{}

// RegisterGridMarket installs (or replaces) a named grid and returns it.
func RegisterGridMarket(id string, rows [][]GridCell) *GridMarket {
	market := &GridMarket{ID: id, Rows: rows}
	gridMarkets[id] = market
	return market
}

// GridMarketFor returns a registered grid or nil.
func GridMarketFor(id string) *GridMarket {
	return gridMarkets[id]
}

func init() {
	RegisterGridMarket("1830-grid", Market1830)
	RegisterGridMarket("1889-grid", Market1889)
}

func (g *GridMarket) exists(row, col int) bool {
	if g == nil || row < 0 || row >= len(g.Rows) {
		return false
	}
	if col < 0 || col >= len(g.Rows[row]) {
		return false
	}
	cell := g.Rows[row][col]
	// Value 0 marks padding, except the printed close cell (1849 `0c`), which
	// is a real destination.
	return cell.Value > 0 || cell.Zones.Close
}

// CellAt returns the cell at a grid position (zero value = no cell).
func (g *GridMarket) CellAt(pos int) GridCell {
	if g == nil {
		return GridCell{}
	}
	row, col := GridCoords(pos)
	if row < 0 || row >= len(g.Rows) {
		return GridCell{}
	}
	if col < 0 || col >= len(g.Rows[row]) {
		return GridCell{}
	}
	return g.Rows[row][col]
}

// Price returns the printed price at a grid position (0 = no cell).
func (g *GridMarket) Price(pos int) int { return g.CellAt(pos).Value }

// SnapDown resolves a printed value to the highest existing cell at or below
// it. Equal values resolve to the first cell in row-major order; a value below
// every cell clamps to the grid's cheapest cell (mirrors the linear rows'
// SnapDown semantics, which this market does not otherwise use).
func (g *GridMarket) SnapDown(value int) (int, int) {
	bestPos, bestPrice := -1, 0
	lowPos, lowPrice := -1, 0
	for row, cells := range g.Rows {
		for col, cell := range cells {
			if cell.Value <= 0 {
				continue
			}
			pos := GridPos(row, col)
			if lowPos < 0 || cell.Value < lowPrice {
				lowPos, lowPrice = pos, cell.Value
			}
			if cell.Value <= value && (bestPos < 0 || cell.Value > bestPrice) {
				bestPos, bestPrice = pos, cell.Value
			}
		}
	}
	if bestPos < 0 {
		return lowPos, lowPrice
	}
	return bestPos, bestPrice
}

// SnapDownFrom resolves a printed value to the same price as SnapDown, for a
// token that already stands on the market. Several cells can show that price:
// the token goes to the nearest one, counted in rows plus columns from where it
// stands, and to the higher one among equals. A token that already shows the
// price stays.
func (g *GridMarket) SnapDownFrom(value, from int) (int, int) {
	bestPos, price := g.SnapDown(value)
	fromRow, fromCol := GridCoords(from)
	bestSteps := -1
	for row, cells := range g.Rows {
		for col, cell := range cells {
			if cell.Value != price {
				continue
			}
			steps := max(row-fromRow, fromRow-row) + max(col-fromCol, fromCol-col)
			if bestSteps < 0 || steps < bestSteps {
				bestPos, bestSteps = GridPos(row, col), steps
			}
		}
	}
	return bestPos, price
}

// Nearest resolves a printed value to the closest existing cell; ties go to the
// cheaper cell, then to the earlier cell in row-major order.
func (g *GridMarket) Nearest(value int) int {
	bestPos, bestDiff, bestPrice := -1, 0, 0
	for row, cells := range g.Rows {
		for col, cell := range cells {
			if cell.Value <= 0 {
				continue
			}
			diff := cell.Value - value
			if diff < 0 {
				diff = -diff
			}
			if bestPos < 0 || diff < bestDiff || (diff == bestDiff && cell.Value < bestPrice) {
				bestPos, bestDiff, bestPrice = GridPos(row, col), diff, cell.Value
			}
		}
	}
	if bestPos < 0 {
		return 0
	}
	return bestPos
}

// Left / Right / Up / Down implement TwoDimensionalMovement. A move whose
// landing cell does not exist is a no-op (the engine's `move` ignores nil
// cells), so the original position is returned.
func (g *GridMarket) Left(pos int, n int) int {
	for i := 0; i < n; i++ {
		row, col := GridCoords(pos)
		var next int
		if col > 0 && g.exists(row, col-1) {
			next = GridPos(row, col-1)
		} else if g.exists(row+1, col) {
			next = GridPos(row+1, col)
		} else {
			return pos
		}
		pos = next
	}
	return pos
}

func (g *GridMarket) Right(pos int, n int) int {
	for i := 0; i < n; i++ {
		row, col := GridCoords(pos)
		var next int
		if g.exists(row, col+1) {
			next = GridPos(row, col+1)
		} else if g.exists(row-1, col) {
			next = GridPos(row-1, col)
		} else {
			return pos
		}
		pos = next
	}
	return pos
}

func (g *GridMarket) Up(pos int, n int) int {
	for i := 0; i < n; i++ {
		row, col := GridCoords(pos)
		if !g.exists(row-1, col) {
			return pos
		}
		pos = GridPos(row-1, col)
	}
	return pos
}

func (g *GridMarket) Down(pos int, n int) int {
	for i := 0; i < n; i++ {
		row, col := GridCoords(pos)
		if !g.exists(row+1, col) {
			return pos
		}
		pos = GridPos(row+1, col)
	}
	return pos
}

// SnapPar returns the par cell matching price exactly (grid variants have a
// discrete par menu — there is no snapping).
func (g *GridMarket) SnapPar(price int) (int, int, bool) {
	if g == nil {
		return 0, 0, false
	}
	// Deterministic order: top-to-bottom, left-to-right.
	for row, cells := range g.Rows {
		for col, cell := range cells {
			if cell.Zones.Par && cell.Value == price {
				return GridPos(row, col), cell.Value, true
			}
		}
	}
	return 0, 0, false
}

// ParPrices returns the legal par values in layout order.
func (g *GridMarket) ParPrices() []int {
	if g == nil {
		return nil
	}
	out := make([]int, 0, 8)
	for _, cells := range g.Rows {
		for _, cell := range cells {
			if cell.Zones.Par && cell.Value > 0 {
				out = append(out, cell.Value)
			}
		}
	}
	return out
}

// Grid1830CellAt returns the cell at a 1830 grid position.
func Grid1830CellAt(pos int) GridCell { return GridMarketFor("1830-grid").CellAt(pos) }

// Grid1830Price returns the printed price at a 1830 grid position.
func Grid1830Price(pos int) int { return Grid1830CellAt(pos).Value }

// Grid1830Left / Right / Up / Down are the 1830 TwoDimensionalMovement.
func Grid1830Left(pos int, n int) int  { return GridMarketFor("1830-grid").Left(pos, n) }
func Grid1830Right(pos int, n int) int { return GridMarketFor("1830-grid").Right(pos, n) }
func Grid1830Up(pos int, n int) int    { return GridMarketFor("1830-grid").Up(pos, n) }
func Grid1830Down(pos int, n int) int  { return GridMarketFor("1830-grid").Down(pos, n) }

// Grid1830ParCells lists the six legal par cells (all col 6), descending.
var Grid1830ParCells = []struct {
	Price int
	Pos   int
}{
	{100, GridPos(0, 6)},
	{90, GridPos(1, 6)},
	{82, GridPos(2, 6)},
	{76, GridPos(3, 6)},
	{71, GridPos(4, 6)},
	{67, GridPos(5, 6)},
}

// SnapPar1830 returns the par cell matching price exactly.
func SnapPar1830(price int) (int, int, bool) {
	return GridMarketFor("1830-grid").SnapPar(price)
}

// ParPrices1830 returns the legal par values, descending.
// T9: the profile registry is built from package-var initializers, which run
// BEFORE init() registers the grids — GridMarketFor is still nil at that
// point. Fall back to the raw table so Profile1830().Market.ParPrices is
// always populated, at init time and at command time alike.
func ParPrices1830() []int {
	if m := GridMarketFor("1830-grid"); m != nil {
		return m.ParPrices()
	}
	return (&GridMarket{ID: "1830-grid", Rows: Market1830}).ParPrices()
}
