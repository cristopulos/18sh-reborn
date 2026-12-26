// internal/domain/game/grid_1849.go
//
// 1849 stock market grid and the pure helpers of the 1849 engine: the
// phase-limited cells (par from 6H/10H, blue zone from 16H, the 218/240/276
// right-up ledges), the last-certificate share math and the invariant that
// every started company keeps exactly ten shares with a valid last-certificate
// holder.
//
// Source: docs/1849-rules-plan.md + tobymao/18xx g_1849 (market rows, stock
// market right/up overrides). 10 ragged rows; `p` par from the start, `x` par
// from 6H, `z` par from 10H, `u` blue zone (only from 16H), `e` end of game,
// `c` close.
package game

import (
	"fmt"
	"sort"
	"strings"
)

// Market1849 is the exact 1849 grid. Row lengths: 16, 16, 16, 14, 13, 12, 11,
// 10, 7, 4.
var Market1849 = [][]GridCell{
	{ // R0 (16)
		{72, CellZones{}}, {83, CellZones{}}, {95, CellZones{}}, {107, CellZones{}},
		{120, CellZones{}}, {133, CellZones{}}, {147, CellZones{}}, {164, CellZones{}},
		{182, CellZones{}}, {202, CellZones{}}, {224, CellZones{}}, {248, CellZones{}},
		{276, CellZones{RightUpBeforeBlue: true}}, {306, CellZones{Blue: true}}, {340, CellZones{Blue: true}}, {377, CellZones{Endgame: true}},
	},
	{ // R1 (16)
		{63, CellZones{}}, {72, CellZones{}}, {82, CellZones{}}, {93, CellZones{}},
		{104, CellZones{}}, {116, CellZones{}}, {128, CellZones{}}, {142, CellZones{}},
		{158, CellZones{}}, {175, CellZones{}}, {195, CellZones{}}, {216, CellZones{ParBrown: true}},
		{240, CellZones{RightUpBeforeBlue: true}}, {266, CellZones{Blue: true}}, {295, CellZones{Blue: true}}, {328, CellZones{Blue: true}},
	},
	{ // R2 (16)
		{57, CellZones{}}, {66, CellZones{}}, {75, CellZones{}}, {84, CellZones{}},
		{95, CellZones{}}, {105, CellZones{}}, {117, CellZones{}}, {129, CellZones{}},
		{144, CellZones{ParGreen: true}}, {159, CellZones{}}, {177, CellZones{}}, {196, CellZones{}},
		{218, CellZones{RightUpBeforeBlue: true}}, {242, CellZones{Blue: true}}, {269, CellZones{Blue: true}}, {298, CellZones{Blue: true}},
	},
	{ // R3 (14)
		{54, CellZones{}}, {62, CellZones{}}, {71, CellZones{}}, {80, CellZones{}},
		{90, CellZones{}}, {100, CellZones{Par: true}}, {111, CellZones{}}, {123, CellZones{}},
		{137, CellZones{}}, {152, CellZones{}}, {169, CellZones{}}, {187, CellZones{}},
		{208, CellZones{}}, {230, CellZones{}},
	},
	{ // R4 (13)
		{52, CellZones{}}, {59, CellZones{}}, {68, CellZones{Par: true}}, {77, CellZones{}},
		{86, CellZones{}}, {95, CellZones{}}, {106, CellZones{}}, {117, CellZones{}},
		{130, CellZones{}}, {145, CellZones{}}, {160, CellZones{}}, {178, CellZones{}},
		{198, CellZones{}},
	},
	{ // R5 (12)
		{47, CellZones{}}, {54, CellZones{}}, {62, CellZones{}}, {70, CellZones{}},
		{78, CellZones{}}, {87, CellZones{}}, {96, CellZones{}}, {107, CellZones{}},
		{118, CellZones{}}, {131, CellZones{}}, {146, CellZones{}}, {162, CellZones{}},
	},
	{ // R6 (11)
		{41, CellZones{}}, {47, CellZones{}}, {54, CellZones{}}, {61, CellZones{}},
		{68, CellZones{}}, {75, CellZones{}}, {84, CellZones{}}, {93, CellZones{}},
		{103, CellZones{}}, {114, CellZones{}}, {127, CellZones{}},
	},
	{ // R7 (10)
		{34, CellZones{}}, {39, CellZones{}}, {45, CellZones{}}, {50, CellZones{}},
		{57, CellZones{}}, {63, CellZones{}}, {70, CellZones{}}, {77, CellZones{}},
		{86, CellZones{}}, {95, CellZones{}},
	},
	{ // R8 (7)
		{27, CellZones{}}, {31, CellZones{}}, {36, CellZones{}}, {40, CellZones{}},
		{45, CellZones{}}, {50, CellZones{}}, {56, CellZones{}},
	},
	{ // R9 (4)
		{0, CellZones{Close: true}}, {24, CellZones{}}, {27, CellZones{}}, {31, CellZones{}},
	},
}

// Market1849RowLengths is the expected ragged row shape.
var Market1849RowLengths = []int{16, 16, 16, 14, 13, 12, 11, 10, 7, 4}

func init() {
	RegisterGridMarket("1849-grid", Market1849)
}

// ParPrices1849 returns the full 1849 par menu (all par groups open, layout
// order: 216, 144, 100, 68).
// T9: same init-order fallback as ParPrices1889 — package-var profile
// initialization runs before init() registers the grids.
func ParPrices1849() []int {
	if m := GridMarketFor("1849-grid"); m != nil {
		return Grid1849ParPrices(m, true, true)
	}
	return Grid1849ParPrices(&GridMarket{ID: "1849-grid", Rows: Market1849}, true, true)
}

// ---------------------------------------------------------------------------
// Phase ordering
// ---------------------------------------------------------------------------

// PhaseIndex returns the position of phase in order (-1 when unknown).
func PhaseIndex(order []string, phase string) int {
	for i, name := range order {
		if strings.EqualFold(name, phase) {
			return i
		}
	}
	return -1
}

// PhaseAtLeast reports whether current is at or after target in the phase
// order. An empty target is always satisfied; an unknown target is never.
func PhaseAtLeast(order []string, current, target string) bool {
	if target == "" {
		return true
	}
	targetIndex := PhaseIndex(order, target)
	if targetIndex < 0 {
		return false
	}
	currentIndex := PhaseIndex(order, current)
	if currentIndex < 0 {
		return false
	}
	return currentIndex >= targetIndex
}

// ---------------------------------------------------------------------------
// Phase-gated grid movement (1849)
// ---------------------------------------------------------------------------

// Grid1849Move applies n steps in a direction on the 1849 grid. While the
// blue zone is closed (blueOpen false):
//   - no step may enter a `u` (Blue) cell — the step is absorbed;
//   - a right step from a RightUpBeforeBlue cell (218, 240, 276) steps up
//     instead;
//   - 230 cannot move up (its up cell is a Blue cell, so the rule above
//     already blocks it).
//
// Right at the end of a row still moves up and left at the start of a row
// still moves down, exactly as on the other grids.
func Grid1849Move(g *GridMarket, pos int, dir string, n int, blueOpen bool) int {
	if g == nil || n <= 0 {
		return pos
	}
	for i := 0; i < n; i++ {
		next := grid1849Step(g, pos, dir, blueOpen)
		if next == pos {
			return pos
		}
		pos = next
	}
	return pos
}

func grid1849Step(g *GridMarket, pos int, dir string, blueOpen bool) int {
	row, col := GridCoords(pos)
	if !g.exists(row, col) {
		return pos
	}
	if dir == MoveRight && !blueOpen && g.CellAt(pos).Zones.RightUpBeforeBlue {
		dir = MoveUp
	}
	var next int
	switch dir {
	case MoveLeft:
		if col > 0 && g.exists(row, col-1) {
			next = GridPos(row, col-1)
		} else if g.exists(row+1, col) {
			next = GridPos(row+1, col)
		} else {
			return pos
		}
	case MoveRight:
		if g.exists(row, col+1) {
			next = GridPos(row, col+1)
		} else if g.exists(row-1, col) {
			next = GridPos(row-1, col)
		} else {
			return pos
		}
	case MoveUp:
		if !g.exists(row-1, col) {
			return pos
		}
		next = GridPos(row-1, col)
	case MoveDown:
		if !g.exists(row+1, col) {
			return pos
		}
		next = GridPos(row+1, col)
	default:
		return pos
	}
	if !blueOpen && g.CellAt(next).Zones.Blue {
		return pos
	}
	return next
}

// Grid1849ParCellOpen reports whether a cell is a legal par cell in a phase
// where the green and brown par groups are open as given.
func Grid1849ParCellOpen(z CellZones, greenOpen, brownOpen bool) bool {
	switch {
	case z.Par:
		return true
	case z.ParGreen:
		return greenOpen
	case z.ParBrown:
		return brownOpen
	default:
		return false
	}
}

// Grid1849SnapPar returns the par cell matching price exactly among the par
// cells open in this phase. Grid variants have a discrete menu — no snapping.
func Grid1849SnapPar(g *GridMarket, price int, greenOpen, brownOpen bool) (int, int, bool) {
	if g == nil {
		return 0, 0, false
	}
	for row, cells := range g.Rows {
		for col, cell := range cells {
			if Grid1849ParCellOpen(cell.Zones, greenOpen, brownOpen) && cell.Value == price {
				return GridPos(row, col), cell.Value, true
			}
		}
	}
	return 0, 0, false
}

// Grid1849ParPrices lists the legal par values for a phase, in layout order.
func Grid1849ParPrices(g *GridMarket, greenOpen, brownOpen bool) []int {
	if g == nil {
		return nil
	}
	out := make([]int, 0, 4)
	for _, cells := range g.Rows {
		for _, cell := range cells {
			if cell.Value > 0 && Grid1849ParCellOpen(cell.Zones, greenOpen, brownOpen) {
				out = append(out, cell.Value)
			}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Last certificate (1849 share structure)
// ---------------------------------------------------------------------------

const (
	// LastCertShares is the size of the last certificate (20% of a 10-share
	// company): it cannot be split.
	LastCertShares = 2
	// LastCertHolderMinShares is the minimum holding of the last certificate
	// holder; a president holding it must hold the president's certificate too.
	LastCertHolderMinShares = 2
	// LastCertPresidentMinShares is the minimum holding when the last
	// certificate holder is the company's president.
	LastCertPresidentMinShares = 4
)

// LastCertNeeded returns the minimum number of shares a last certificate
// holder must have (4 when that holder is the president, else 2).
func LastCertNeeded(holder, president string) int {
	if president != "" && holder == president {
		return LastCertPresidentMinShares
	}
	return LastCertHolderMinShares
}

// LastCertTens returns the number of 10% certificates a holder with `held`
// shares has given whether they hold the president's certificate (2 shares)
// and the last certificate (2 shares).
func LastCertTens(held int, isPresident, holdsLast bool) int {
	tens := held
	if isPresident {
		tens -= LastCertHolderMinShares
	}
	if holdsLast {
		tens -= LastCertShares
	}
	return tens
}

// SaleUsesLastCert decides whether a holder can sell `count` shares without
// splitting a 20% certificate (1849): sales use 10% certificates first, then
// the last certificate whole (2 shares), then the president's certificate
// whole. ok=false means the sale would split a certificate; sellsLast reports
// whether the last certificate is part of the sale.
func SaleUsesLastCert(held, count int, isPresident, holdsLast bool) (ok bool, sellsLast bool) {
	if count <= 0 || count > held {
		return false, false
	}
	tens := LastCertTens(held, isPresident, holdsLast)
	if tens < 0 {
		tens = 0
	}
	if count <= tens {
		return true, false
	}
	remaining := count - tens
	twoShareCerts := 0
	if isPresident {
		twoShareCerts++
	}
	if holdsLast {
		twoShareCerts++
	}
	if remaining%2 != 0 || remaining/2 > twoShareCerts {
		return false, false
	}
	return true, holdsLast
}

// LastCertProblem returns "" when every started company with a tracked last
// certificate satisfies the 1849 invariant: exactly ten shares exist and the
// last certificate holder holds at least the required number of shares. It
// returns a short description of the first violation otherwise.
func (s *State) LastCertProblem() string {
	names := make([]string, 0, len(s.Companies))
	for name := range s.Companies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		comp := s.Companies[name]
		if comp == nil || comp.Par == 0 || comp.Status == CompanyStatusLiquidated {
			continue
		}
		if comp.LastCert == "" {
			// Untracked legacy company (migrated save with no valid holder).
			continue
		}
		total := 0
		for _, share := range s.Shares {
			if share.Company == name && share.Count > 0 {
				total += share.Count
			}
		}
		if total != comp.ShareSize {
			return fmt.Sprintf("%s: %d shares exist (want %d)", name, total, comp.ShareSize)
		}
		held := s.GetSharesHeld(comp.LastCert, name)
		need := LastCertNeeded(comp.LastCert, comp.President)
		if held < need {
			return fmt.Sprintf("%s: last certificate holder %s has %d shares (need %d)", name, comp.LastCert, held, need)
		}
	}
	return ""
}

// RepairLastCert re-establishes the last certificate holder of every started
// company after a legacy load or a player removal. It keeps a valid holder
// untouched and otherwise picks the best candidate (the company, the pool,
// then the biggest player holding). When no holder is valid the field is left
// empty and the company is treated as untracked.
func (s *State) RepairLastCert() {
	names := make([]string, 0, len(s.Companies))
	for name := range s.Companies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		comp := s.Companies[name]
		if comp == nil || comp.Par == 0 || comp.Status == CompanyStatusLiquidated {
			continue
		}
		valid := func(holder string) bool {
			if holder == "" {
				return false
			}
			return s.GetSharesHeld(holder, name) >= LastCertNeeded(holder, comp.President)
		}
		if valid(comp.LastCert) {
			continue
		}
		if valid(name) {
			comp.LastCert = name
			continue
		}
		if valid(PoolOwner) {
			comp.LastCert = PoolOwner
			continue
		}
		best, bestHeld := "", 0
		players := make([]string, 0, len(s.Players))
		for player := range s.Players {
			players = append(players, player)
		}
		sort.Strings(players)
		for _, player := range players {
			held := s.GetSharesHeld(player, name)
			if held >= LastCertNeeded(player, comp.President) && held > bestHeld {
				best, bestHeld = player, held
			}
		}
		comp.LastCert = best
	}
}
