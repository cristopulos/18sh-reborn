// internal/domain/game/grid_1889.go
//
// 1889 Shikkoku stock market (Phase G promotion to a full engine profile).
//
// Source: Agents/2026-11-14-18xx-18usa-compliance-scan/1889-constants.md
// (g_1889 + lib/engine/stock_movement.rb, TwoDimensionalMovement), verified
// 2026-11-14. 11 ragged rows; all par cells sit in column 3; only `y` and `o`
// zones exist (no b cells, no close cells, no endgame cells).
//
// Ragged-edge dead cells (a down move is a no-op): (1,12–14), (2,10–11),
// (3,8–9), (4,7), (5,6), (6,5), (7,4) and all of row 10.
package game

// Market1889 is the exact 1889 Shikkoku grid.
var Market1889 = [][]GridCell{
	{ // R0 (15)
		{75, CellZones{}}, {80, CellZones{}}, {90, CellZones{}}, {100, CellZones{Par: true}},
		{110, CellZones{}}, {125, CellZones{}}, {140, CellZones{}}, {155, CellZones{}},
		{175, CellZones{}}, {200, CellZones{}}, {225, CellZones{}}, {255, CellZones{}},
		{285, CellZones{}}, {315, CellZones{}}, {350, CellZones{}},
	},
	{ // R1 (15)
		{70, CellZones{}}, {75, CellZones{}}, {80, CellZones{}}, {90, CellZones{Par: true}},
		{100, CellZones{}}, {110, CellZones{}}, {125, CellZones{}}, {140, CellZones{}},
		{155, CellZones{}}, {175, CellZones{}}, {200, CellZones{}}, {225, CellZones{}},
		{255, CellZones{}}, {285, CellZones{}}, {315, CellZones{}},
	},
	{ // R2 (12)
		{65, CellZones{}}, {70, CellZones{}}, {75, CellZones{}}, {80, CellZones{Par: true}},
		{90, CellZones{}}, {100, CellZones{}}, {110, CellZones{}}, {125, CellZones{}},
		{140, CellZones{}}, {155, CellZones{}}, {175, CellZones{}}, {200, CellZones{}},
	},
	{ // R3 (10)
		{60, CellZones{}}, {65, CellZones{}}, {70, CellZones{}}, {75, CellZones{Par: true}},
		{80, CellZones{}}, {90, CellZones{}}, {100, CellZones{}}, {110, CellZones{}},
		{125, CellZones{}}, {140, CellZones{}},
	},
	{ // R4 (8)
		{55, CellZones{}}, {60, CellZones{}}, {65, CellZones{}}, {70, CellZones{Par: true}},
		{75, CellZones{}}, {80, CellZones{}}, {90, CellZones{}}, {100, CellZones{}},
	},
	{ // R5 (7)
		{50, CellZones{NoCertLimit: true}}, {55, CellZones{}}, {60, CellZones{}},
		{65, CellZones{Par: true}}, {70, CellZones{}}, {75, CellZones{}}, {80, CellZones{}},
	},
	{ // R6 (6)
		{45, CellZones{NoCertLimit: true}}, {50, CellZones{NoCertLimit: true}}, {55, CellZones{}},
		{60, CellZones{}}, {65, CellZones{}}, {70, CellZones{}},
	},
	{ // R7 (5)
		{40, CellZones{NoCertLimit: true}}, {45, CellZones{NoCertLimit: true}},
		{50, CellZones{NoCertLimit: true}}, {55, CellZones{}}, {60, CellZones{}},
	},
	{ // R8 (4)
		{30, CellZones{NoCertLimit: true, UnlimitedHold: true}}, {40, CellZones{NoCertLimit: true}},
		{45, CellZones{NoCertLimit: true}}, {50, CellZones{NoCertLimit: true}},
	},
	{ // R9 (4)
		{20, CellZones{NoCertLimit: true, UnlimitedHold: true}}, {30, CellZones{NoCertLimit: true, UnlimitedHold: true}},
		{40, CellZones{NoCertLimit: true}}, {45, CellZones{NoCertLimit: true}},
	},
	{ // R10 (4)
		{10, CellZones{NoCertLimit: true, UnlimitedHold: true}}, {20, CellZones{NoCertLimit: true, UnlimitedHold: true}},
		{30, CellZones{NoCertLimit: true, UnlimitedHold: true}}, {40, CellZones{NoCertLimit: true}},
	},
}

// Market1889RowLengths is the expected ragged row shape.
var Market1889RowLengths = []int{15, 15, 12, 10, 8, 7, 6, 5, 4, 4, 4}

// SnapPar1889 returns the par cell matching price exactly.
func SnapPar1889(price int) (int, int, bool) {
	return GridMarketFor("1889-grid").SnapPar(price)
}

// ParPrices1889 returns the legal par values (descending: 100…65).
// T9: same init-order fallback as ParPrices1830 — package-var profile
// initialization runs before init() registers the grids.
func ParPrices1889() []int {
	if m := GridMarketFor("1889-grid"); m != nil {
		return m.ParPrices()
	}
	return (&GridMarket{ID: "1889-grid", Rows: Market1889}).ParPrices()
}

// Grid1889CellAt returns the cell at a 1889 grid position.
func Grid1889CellAt(pos int) GridCell {
	return GridMarketFor("1889-grid").CellAt(pos)
}
