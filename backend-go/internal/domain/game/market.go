// internal/domain/game/market.go
package game

// 18USA linear stock market (Phase D).
//
// Source: tobymao/18xx g_18_usa + engine/share_price (extracted 2026-11-14,
// see Agents/2026-11-14-18xx-18usa-compliance-scan/18usa-constants.md).
// Single row of 70 cells; index = column; movement clamps to 0..69.

const (
	// MarketMinIndex / MarketMaxIndex are the market row bounds.
	MarketMinIndex = 0
	MarketMaxIndex = 69

	// MinParPrice / MaxParPrice bound the par range ($50–$200).
	MinParPrice = 50
	MaxParPrice = 200

	// AcquisitionPrice is the price treated for dividend movement while a
	// company sits in an acquisition cell (0a).
	AcquisitionPrice = 40

	// NotOnMarket marks a company without a market position (legacy
	// companies, non-market variants, pre-par companies).
	NotOnMarket = -1
)

// MarketCell describes one cell of the market row.
type MarketCell struct {
	Value       int
	Par         bool // par-able ($50–$200); safe cells are par-able too (18xx.games auction path)
	Safe        bool // safe_par marker: minimum price for a 2/5/10-share corp with max loans to avoid acquisition (informational)
	Liquidation bool // 0l
	Acquisition bool // 0a
}

// NormalMovement reports whether ordinary (non-forced) price movement may enter
// this cell. It mirrors 18xx `SharePrice#normal_movement?` (`@type !=
// :liquidation`): only the liquidation cell (18USA `0l`, index 0) refuses
// entry — the three acquisition cells (`0a`, indices 1–3) accept normal
// movement and are therefore the effective floor for loans, withheld
// dividends and pool drops. 0l is entered only by a forced liquidation jump
// (`StockMarket#move(..., force: true)`).
func (c MarketCell) NormalMovement() bool { return !c.Liquidation }

// MarketCells is the exact 18USA market row (columns 0–69).
var MarketCells = []MarketCell{
	// col 0-19: 0l, 0a×3, then 42…90
	{0, false, false, true, false},
	{0, false, false, false, true},
	{0, false, false, false, true},
	{0, false, false, false, true},
	{42, false, false, false, false},
	{44, false, false, false, false},
	{46, false, false, false, false},
	{48, false, false, false, false},
	{50, true, false, false, false},
	{53, true, true, false, false},
	{56, true, false, false, false},
	{59, true, false, false, false},
	{62, true, false, false, false},
	{66, true, false, false, false},
	{70, true, false, false, false},
	{74, true, true, false, false},
	{78, true, false, false, false},
	{82, true, false, false, false},
	{86, true, false, false, false},
	{90, true, false, false, false},
	// col 20-39: 95…240
	{95, true, false, false, false},
	{100, true, false, false, false},
	{105, true, false, false, false},
	{110, true, false, false, false},
	{115, true, false, false, false},
	{120, true, true, false, false},
	{127, true, false, false, false},
	{135, true, false, false, false},
	{142, true, false, false, false},
	{150, true, false, false, false},
	{157, true, false, false, false},
	{165, true, false, false, false},
	{172, true, false, false, false},
	{180, true, false, false, false},
	{190, true, false, false, false},
	{200, true, false, false, false},
	{210, false, false, false, false},
	{220, false, false, false, false},
	{230, false, false, false, false},
	{240, false, false, false, false},
	// col 40-59: 250…560
	{250, false, false, false, false},
	{260, false, false, false, false},
	{270, false, false, false, false},
	{285, false, false, false, false},
	{300, false, false, false, false},
	{315, false, false, false, false},
	{330, false, false, false, false},
	{345, false, false, false, false},
	{360, false, false, false, false},
	{375, false, false, false, false},
	{390, false, false, false, false},
	{405, false, false, false, false},
	{420, false, false, false, false},
	{440, false, false, false, false},
	{460, false, false, false, false},
	{480, false, false, false, false},
	{500, false, false, false, false},
	{520, false, false, false, false},
	{540, false, false, false, false},
	{560, false, false, false, false},
	// col 60-69: 580…800
	{580, false, false, false, false},
	{600, false, false, false, false},
	{625, false, false, false, false},
	{650, false, false, false, false},
	{675, false, false, false, false},
	{700, false, false, false, false},
	{725, false, false, false, false},
	{750, false, false, false, false},
	{775, false, false, false, false},
	{800, false, false, false, false},
}

// MarketCellAt returns the cell at a market index (clamped).
func MarketCellAt(idx int) MarketCell {
	if idx < MarketMinIndex {
		idx = MarketMinIndex
	}
	if idx > MarketMaxIndex {
		idx = MarketMaxIndex
	}
	return MarketCells[idx]
}

// MarketCellValue returns the printed value of the cell at idx.
func MarketCellValue(idx int) int {
	return MarketCellAt(idx).Value
}

// MoveIndex moves a market position by spaces (right positive, left negative)
// and clamps to the raw row bounds. It is the arithmetic helper only: normal
// price movement must go through LinearMarket.Move, which refuses to enter a
// cell where NormalMovement is false (0l).
func MoveIndex(idx, spaces int) int {
	idx += spaces
	if idx < MarketMinIndex {
		idx = MarketMinIndex
	}
	if idx > MarketMaxIndex {
		idx = MarketMaxIndex
	}
	return idx
}

// SnapPar converts a requested par price into a market position:
// par = min(input, 200), snapped DOWN to the nearest par-able cell.
// Every cell in the $50–$200 band is par-able, including the safe_par
// markers (53/74/120 — an 18USA auction at $110/$150/$240 floats at
// $53/$74/$120, matching the rules text and 18xx.games).
// Returns (index, snappedValue). Callers must validate input >= MinParPrice.
func SnapPar(requested int) (int, int) {
	if requested > MaxParPrice {
		requested = MaxParPrice
	}
	// Walk from the highest par cell down to the first par cell <= requested.
	for idx := MarketMaxIndex; idx >= MarketMinIndex; idx-- {
		cell := MarketCells[idx]
		if cell.Par && cell.Value <= requested {
			return idx, cell.Value
		}
	}
	// Below the lowest par cell → clamp to the lowest ($50, col 8).
	for idx := MarketMinIndex; idx <= MarketMaxIndex; idx++ {
		if MarketCells[idx].Par {
			return idx, MarketCells[idx].Value
		}
	}
	return MarketMinIndex, MarketCells[MarketMinIndex].Value
}

// DividendMovement returns the signed price movement for a dividend payout at// the given price (0 means "no movement").
//   - payout <= 0 (withheld) → 1 left
//   - >= 0.5× → 1 right; >= 1× → 2; >= 1.5× → 3; >= 2× → 4
//   - 0 < payout < 50% → no movement
//   - thresholds use floor(price*0.5) and floor(price*1.5)
func DividendMovement(payout, price int) int {
	if payout <= 0 {
		return -1
	}
	switch {
	case payout >= price*2:
		return 4
	case payout >= price+price/2: // floor(price * 1.5)
		return 3
	case payout >= price:
		return 2
	case payout >= price/2: // floor(price * 0.5)
		return 1
	default:
		return 0
	}
}

// SnapDownIndex returns the market position of the highest cell whose printed
// value is <= value (clamped to column 0). Used by merger price math: "sum,
// then snap DOWN to the nearest cell".
func SnapDownIndex(value int) (int, int) {
	for idx := MarketMaxIndex; idx >= MarketMinIndex; idx-- {
		if MarketCells[idx].Value <= value {
			return idx, MarketCells[idx].Value
		}
	}
	return MarketMinIndex, MarketCells[MarketMinIndex].Value
}

// NearestMarketIndex returns the market position whose printed value is closest
// to value; ties resolve to the lower (cheaper) cell. Used by conversion price
// halving.
func NearestMarketIndex(value int) int {
	bestIndex := MarketMinIndex
	bestDiff := -1
	for idx := MarketMinIndex; idx <= MarketMaxIndex; idx++ {
		diff := MarketCells[idx].Value - value
		if diff < 0 {
			diff = -diff
		}
		if bestDiff == -1 || diff < bestDiff {
			bestIndex, bestDiff = idx, diff
		}
	}
	return bestIndex
}
