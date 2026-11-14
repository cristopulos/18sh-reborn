// internal/domain/game/row_1846.go
//
// 1846 single-row stock market.
//
// Source: 1830-1846-constants.md (tobymao/18xx g_1846 + OneDimensionalMovement).
// 31 cells, index 0 = close ($0), par-able cells at idx 4–14 ($40–$150).
package game

// Market1846 is the exact 1846 market row.
var Market1846 = []MarketCell{
	{0, false, false, true, false},    // idx 0: 0c (close cell)
	{10, false, false, false, false},  // 1
	{20, false, false, false, false},  // 2
	{30, false, false, false, false},  // 3
	{40, true, false, false, false},   // 4 par
	{50, true, false, false, false},   // 5
	{60, true, false, false, false},   // 6
	{70, true, false, false, false},   // 7
	{80, true, false, false, false},   // 8
	{90, true, false, false, false},   // 9
	{100, true, false, false, false},  // 10
	{112, true, false, false, false},  // 11
	{124, true, false, false, false},  // 12
	{137, true, false, false, false},  // 13
	{150, true, false, false, false},  // 14
	{165, false, false, false, false}, // 15
	{180, false, false, false, false}, // 16
	{195, false, false, false, false}, // 17
	{212, false, false, false, false}, // 18
	{230, false, false, false, false}, // 19
	{250, false, false, false, false}, // 20
	{270, false, false, false, false}, // 21
	{295, false, false, false, false}, // 22
	{320, false, false, false, false}, // 23
	{345, false, false, false, false}, // 24
	{375, false, false, false, false}, // 25
	{405, false, false, false, false}, // 26
	{440, false, false, false, false}, // 27
	{475, false, false, false, false}, // 28
	{510, false, false, false, false}, // 29
	{550, false, false, false, false}, // 30
}

const (
	// Market1846MinIndex / MaxIndex bound the row.
	Market1846MinIndex = 0
	Market1846MaxIndex = 30
	// Market1846HighestTierPrice is the price at which the 3× dividend tier
	// unlocks (≥ $165).
	Market1846HighestTierPrice = 165
)

// Market1846CellAt returns the cell at idx (clamped).
func Market1846CellAt(idx int) MarketCell {
	if idx < Market1846MinIndex {
		idx = Market1846MinIndex
	}
	if idx > Market1846MaxIndex {
		idx = Market1846MaxIndex
	}
	return Market1846[idx]
}

// Market1846Value returns the printed value at idx.
func Market1846Value(idx int) int { return Market1846CellAt(idx).Value }

// Move1846 moves along the row (right positive, left negative, clamped).
func Move1846(idx, spaces int) int {
	idx += spaces
	if idx < Market1846MinIndex {
		idx = Market1846MinIndex
	}
	if idx > Market1846MaxIndex {
		idx = Market1846MaxIndex
	}
	return idx
}

// Market1846ParIndexes are the par-able cells (idx 4–14).
func Market1846ParIndexes() []int {
	out := make([]int, 0, 11)
	for idx, cell := range Market1846 {
		if cell.Par {
			out = append(out, idx)
		}
	}
	return out
}

// SnapPar1846 returns the par cell matching price exactly (1846 has a discrete
// par menu — no snapping).
func SnapPar1846(price int) (int, int, bool) {
	for idx, cell := range Market1846 {
		if cell.Par && cell.Value == price {
			return idx, cell.Value, true
		}
	}
	return 0, 0, false
}

// ParPrices1846 returns the legal par values, ascending.
func ParPrices1846() []int {
	out := make([]int, 0, 11)
	for _, cell := range Market1846 {
		if cell.Par {
			out = append(out, cell.Value)
		}
	}
	return out
}

// DividendSpaces1846 implements the 1846 dividend→price tiers:
//   - payout < price/2           → 1 LEFT (withhold is 1 left)
//   - price/2 ≤ payout < price   → no movement
//   - payout ≥ price             → 1 RIGHT
//   - payout ≥ 2× price          → 2 RIGHT
//   - payout ≥ 3× price AND price ≥ $165 → 3 RIGHT
//
// The payout is the TOTAL distributed amount (full dividends: revenue; half
// dividends: revenue − retained).
func DividendSpaces1846(payout, price int) int {
	if price <= 0 {
		return 0
	}
	switch {
	case payout >= price*3 && price >= Market1846HighestTierPrice:
		return 3
	case payout >= price*2:
		return 2
	case payout >= price:
		return 1
	case payout >= price/2:
		return 0
	default:
		return -1
	}
}

// HalfDividend1846 splits a half dividend the 1846 way: the company retains
// floor(revenue/2 / 10) × 10 (down to $10 increments) and the rest is paid out;
// the per-share amount is (revenue − retained) / 10.
func HalfDividend1846(revenue int) (retained, distributed int) {
	if revenue <= 0 {
		return 0, 0
	}
	retained = ((revenue / 2) / 10) * 10
	if retained < 0 {
		retained = 0
	}
	return retained, revenue - retained
}
