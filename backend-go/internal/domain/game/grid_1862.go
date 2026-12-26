// internal/domain/game/grid_1862.go
//
// The 1862 Railway Mania in Eastern Counties market: one row of 67 cells with
// the zigzag ledge movement (right +2 cells, left -2, up +1, down -1).
//
// Cells:
//
//	0    7i   14i  20i  26i  31i  36i  40   44   47   50   52
//	54p  56r  58p  60r  62p  65r  68p  71r  74p  78r  82p  86r
//	90p  95r  100p 105r 110r 116r 122r 128r 134r 142r 150r 158r
//	166r 174r 182r 191r 200r 210i 220i 232i 245i 260i 275i 292i
//	310i 330i 350i 375i 400j 430j 460j 495j 530j 570j 610j 655j
//	700j 750j 800j 850j 900j 950j 1000e
//
// Legend: p chartered par, r unchartered par (r or p), i ignore the first
// share a non-president sells, j ignore the first two, c bankruptcy (0), e
// end of game (1000).
//
// Source: docs/1862-rules-plan.md + tobymao/18xx g_1862/game.rb MARKET.
package game

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	Zone1862Par       = "par"
	Zone1862Repar     = "repar"
	Zone1862IgnoreOne = "ignore-one"
	Zone1862IgnoreTwo = "ignore-two"
	Zone1862Close     = "close"
	Zone1862Endgame   = "endgame"
)

// Market1862Cells is the printed 1862 row, verbatim.
const Market1862Cells = "" +
	"0c 7i 14i 20i 26i 31i 36i 40 44 47 50 52 54p 56r 58p 60r 62p 65r 68p 71r 74p 78r " +
	"82p 86r 90p 95r 100p 105r 110r 116r 122r 128r 134r 142r 150r 158r 166r 174r 182r " +
	"191r 200r 210i 220i 232i 245i 260i 275i 292i 310i 330i 350i 375i 400j 430j 460j " +
	"495j 530j 570j 610j 655j 700j 750j 800j 850j 900j 950j 1000e"

// Market1862Size is the number of printed cells.
const Market1862Size = 67

// parse1862Cells builds the cell and zone tables from the printed row.
func parse1862Cells() ([]MarketCell, []CellZones) {
	fields := strings.Fields(Market1862Cells)
	cells := make([]MarketCell, 0, len(fields))
	zones := make([]CellZones, 0, len(fields))
	for _, field := range fields {
		value, err := strconv.Atoi(strings.TrimRight(field, "prjice"))
		if err != nil {
			panic(fmt.Sprintf("1862 market: bad cell %q", field))
		}
		suffix := field[len(strconv.Itoa(value)):]
		cell := MarketCell{Value: value}
		var zone CellZones
		switch {
		case strings.Contains(suffix, "p"):
			cell.Par = true
			zone.Par = true
		case strings.Contains(suffix, "r"):
			zone.Repar = true
		case strings.Contains(suffix, "i"):
			zone.IgnoreOne = true
		case strings.Contains(suffix, "j"):
			zone.IgnoreTwo = true
		case strings.Contains(suffix, "c"):
			zone.Close = true
		case strings.Contains(suffix, "e"):
			zone.Endgame = true
		}
		cells = append(cells, cell)
		zones = append(zones, zone)
	}
	return cells, zones
}

func init() {
	cells, zones := parse1862Cells()
	RegisterLinearMarket(&LinearMarket{
		ID:        "1862",
		Cells:     cells,
		Zones:     zones,
		Zigzag:    true,
		CloseZone: Zone1862Close,
	})
}

// Market1862 returns the registered 1862 row.
func Market1862() *LinearMarket { return LinearMarketFor("1862") }

// tickers1862 is the 20 official 1862 corporations (palette tickers).
var tickers1862 = []string{
	"LH", "NB", "WVR", "YN", "LE", "ESR", "LD", "ECR", "EUR", "ENR",
	"FDR", "NGC", "EH", "WSTI", "NS", "IB", "NE", "WF", "WNR", "SVR",
}

// aliases1862 maps the printed &-tickers to their palette ticker.
var aliases1862 = map[string]string{
	"E&H": "EH", "I&B": "IB", "L&D": "LD", "L&E": "LE", "L&H": "LH",
	"N&B": "NB", "N&E": "NE", "N&S": "NS", "Y&N": "YN", "W&F": "WF",
	"WSTI": "WSTI",
}

// Tickers1862 returns the official 1862 tickers in rules-book order.
func Tickers1862() []string { return append([]string(nil), tickers1862...) }

// CanonicalTicker1862 resolves a typed 1862 corporation token (canonical
// ticker, printed &-alias, or punctuation-insensitive spelling) to its
// palette ticker.
func CanonicalTicker1862(token string) (string, bool) {
	raw := strings.ToUpper(strings.TrimSpace(token))
	if raw == "" {
		return "", false
	}
	for _, ticker := range tickers1862 {
		if raw == ticker {
			return ticker, true
		}
	}
	if canonical, ok := aliases1862[raw]; ok {
		return canonical, true
	}
	needle := normalizeCompanyToken(raw)
	if needle == "" {
		return "", false
	}
	for _, ticker := range tickers1862 {
		if normalizeCompanyToken(ticker) == needle {
			return ticker, true
		}
	}
	return "", false
}

// ParPrices1862Chartered lists the chartered par cells (the p cells: 54 … 100).
func ParPrices1862Chartered() []int {
	m := Market1862()
	if m == nil {
		return nil
	}
	var prices []int
	for idx := range m.Cells {
		if m.ZonesAt(idx).Par {
			prices = append(prices, m.Cells[idx].Value)
		}
	}
	return prices
}

// ParPrices1862Unchartered lists the unchartered par cells: every r or p cell
// (54p … 200r).
func ParPrices1862Unchartered() []int {
	m := Market1862()
	if m == nil {
		return nil
	}
	var prices []int
	for idx := range m.Cells {
		zone := m.ZonesAt(idx)
		if zone.Par || zone.Repar {
			prices = append(prices, m.Cells[idx].Value)
		}
	}
	return prices
}

// SnapPar1862 resolves a requested par price. Chartering only accepts a p
// cell; an unchartered start accepts an r or p cell (54p … 200r). The price
// must match a printed cell exactly.
func SnapPar1862(price int, unchartered bool) (pos, par int, ok bool) {
	m := Market1862()
	if m == nil {
		return 0, 0, false
	}
	for idx := range m.Cells {
		cell := m.Cells[idx]
		if cell.Value != price {
			continue
		}
		zone := m.ZonesAt(idx)
		if unchartered {
			if zone.Par || zone.Repar {
				return idx, cell.Value, true
			}
		} else if zone.Par {
			return idx, cell.Value, true
		}
	}
	return 0, 0, false
}

// SnapDownPar1862 returns the highest chartered par cell at or below price
// (the minimum par when price is below every par cell). Used for an
// unchartered original par and for the par of a merged corporation.
func SnapDownPar1862(price int) (pos, par int) {
	m := Market1862()
	if m == nil {
		return 0, 0
	}
	minPos, minPar := -1, 0
	for idx := len(m.Cells) - 1; idx >= 0; idx-- {
		if !m.ZonesAt(idx).Par {
			continue
		}
		value := m.Cells[idx].Value
		if minPos == -1 || value < minPar {
			minPos, minPar = idx, value
		}
		if value <= price {
			return idx, value
		}
	}
	return minPos, minPar
}

// SnapDownPrice1862 returns the highest printed cell at or below value
// (find_valid_share_price): the merger price snapping and price lookups.
func SnapDownPrice1862(value int) (pos, price int) {
	m := Market1862()
	if m == nil {
		return 0, 0
	}
	return m.SnapDown(value)
}

// MergerPrice1862 computes the 1862 merger share price from the two
// corporations' effective prices: min + max/2, snapped DOWN to the nearest
// printed cell (compute_merger_share_price). The comparison is exact integer
// arithmetic: 2 × cell ≤ 2 × min + max.
func MergerPrice1862(effA, effB int) (pos, price int) {
	m := Market1862()
	if m == nil {
		return 0, 0
	}
	lo, hi := effA, effB
	if lo > hi {
		lo, hi = hi, lo
	}
	target2 := 2*lo + hi
	for idx := len(m.Cells) - 1; idx >= 0; idx-- {
		if 2*m.Cells[idx].Value <= target2 {
			return idx, m.Cells[idx].Value
		}
	}
	return 0, m.Cells[0].Value
}

// EffectivePrice1862 returns the effective share price of a corporation: half
// the market price (integer floor) when the corporation is trainless.
func EffectivePrice1862(price int, trainless bool) int {
	if trainless {
		return price / 2
	}
	return price
}

// DividendSpaces1862 returns the number of right moves for a dividend: the
// revenue is compared with the current share price (source share_price_change):
//
//	revenue <= 0            → withhold, 1 left
//	0 < revenue < price     → no move
//	≥ 1× … < 2× price       → 1 right
//	≥ 2× … < 3×             → 2 right
//	≥ 3× … < 4×             → 3 right
//	≥ 4×                     → 4 right
//
// The sign convention matches DividendSpaces (positive = right, negative =
// left).
func DividendSpaces1862(payout, price int) int {
	if payout <= 0 {
		return -1
	}
	if price <= 0 {
		return 1
	}
	switch {
	case payout >= 4*price:
		return 4
	case payout >= 3*price:
		return 3
	case payout >= 2*price:
		return 2
	case payout >= price:
		return 1
	default:
		return 0
	}
}

// Hudsondelta1862 returns the Hudson subsidy needed for revenue at the given
// share price: (price − revenue) rounded UP to the next multiple of 10.
// Returns 0 when revenue is not below the price. Source: hudson_delta.
func HudsonDelta1862(revenue, price int) int {
	if revenue >= price {
		return 0
	}
	delta := price - revenue
	if rem := delta % 10; rem != 0 {
		delta += 10 - rem
	}
	return delta
}
