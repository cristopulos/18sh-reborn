// internal/domain/game/market_ops.go
//
// Per-variant market operations. A RulesProfile resolves to a MarketOps value
// whose functions encode the variant's movement model, so the application
// layer never branches on layout names:
//
//   - a registered LinearMarket ("18usa-row-70", "1846-row-31", future rows) →
//     single-row movement on the printed cells
//   - any registered grid id ("1830-grid", "1889-grid", test grids) → the 2D
//     TwoDimensionalMovement grid
//
// The same value also carries the printed-price lookups (par snapping,
// snap-down and nearest cell) and the per-cell zone flags, so callers never
// reach for the 18USA row constants directly.
//
// A zero MarketOps (no layout) means "no market module" (tracker mode).
package game

// Price movement directions.
const (
	MoveLeft  = "left"
	MoveRight = "right"
	MoveUp    = "up"
	MoveDown  = "down"
)

// LinearMarket is a named single-row stock market. Variants reference one by
// layout id; adding a single-row variant is a registry entry here, not a new
// branch in the movement code.
type LinearMarket struct {
	ID string
	// Cells is the printed row (index = market position).
	Cells []MarketCell
	// SnapDownPar selects the par policy: true snaps the requested price DOWN
	// to the nearest par-able cell (18USA); false requires an exact menu price
	// (1846).
	SnapDownPar bool
	// CloseZone is the broadcast zone name of a liquidation cell ("liquidation"
	// for 18USA, "close" for 1846).
	CloseZone string
	// Zones optionally overrides the per-cell flags (1862: repar, ignore-one,
	// ignore-two, close, endgame). Nil keeps the MarketCell-derived zones.
	Zones []CellZones
	// Zigzag switches the market to the 1862 ledge movement: right +2 cells,
	// left -2, up +1, down -1, clamped to the row.
	Zigzag bool
}

// ZonesAt returns the cell flags at a position. When the market carries an
// explicit Zones table it wins; otherwise the flags derive from the printed
// MarketCell (18USA / 1846).
func (m *LinearMarket) ZonesAt(pos int) CellZones {
	if m == nil || len(m.Cells) == 0 {
		return CellZones{}
	}
	if pos < 0 {
		pos = 0
	}
	if pos >= len(m.Cells) {
		pos = len(m.Cells) - 1
	}
	if len(m.Zones) == len(m.Cells) {
		return m.Zones[pos]
	}
	cell := m.Cells[pos]
	return CellZones{Par: cell.Par, Close: cell.Liquidation, SafePar: cell.Safe, Acquisition: cell.Acquisition}
}

// MoveZigzag applies the 1862 ledge movement: right advances two cells, left
// retreats two, up advances one, down retreats one, each clamped to the row.
func (m *LinearMarket) MoveZigzag(pos int, dir string, n int) int {
	if m == nil || len(m.Cells) == 0 || n <= 0 {
		return pos
	}
	last := len(m.Cells) - 1
	if pos < 0 {
		pos = 0
	}
	if pos > last {
		pos = last
	}
	switch dir {
	case MoveRight:
		pos += 2 * n
		if pos > last {
			pos = last
		}
	case MoveLeft:
		pos -= 2 * n
		if pos < 0 {
			pos = 0
		}
	case MoveUp:
		pos += n
		if pos > last {
			pos = last
		}
	case MoveDown:
		pos -= n
		if pos < 0 {
			pos = 0
		}
	}
	return pos
}

// linearMarkets is the registry of named single-row markets.
var linearMarkets = map[string]*LinearMarket{}

// RegisterLinearMarket installs (or replaces) a named single-row market.
func RegisterLinearMarket(market *LinearMarket) *LinearMarket {
	if market != nil {
		linearMarkets[market.ID] = market
	}
	return market
}

// LinearMarketFor returns a registered single-row market or nil.
func LinearMarketFor(id string) *LinearMarket { return linearMarkets[id] }

func init() {
	RegisterLinearMarket(&LinearMarket{
		ID:          "18usa-row-70",
		Cells:       MarketCells,
		SnapDownPar: true,
		CloseZone:   "liquidation",
	})
	RegisterLinearMarket(&LinearMarket{
		ID:          "1846-row-31",
		Cells:       Market1846,
		SnapDownPar: false,
		CloseZone:   "close",
	})
}

// CellAt returns the cell at a position (clamped to the row bounds).
func (m *LinearMarket) CellAt(pos int) MarketCell {
	if m == nil || len(m.Cells) == 0 {
		return MarketCell{}
	}
	if pos < 0 {
		pos = 0
	}
	if pos >= len(m.Cells) {
		pos = len(m.Cells) - 1
	}
	return m.Cells[pos]
}

// Price returns the printed value at a position.
func (m *LinearMarket) Price(pos int) int { return m.CellAt(pos).Value }

// SnapDown resolves a printed value to the highest cell at or below it
// (the row is ascending, so scanning backwards is equivalent to
// SnapDownIndex).
func (m *LinearMarket) SnapDown(value int) (int, int) {
	if m == nil || len(m.Cells) == 0 {
		return 0, 0
	}
	for idx := len(m.Cells) - 1; idx >= 0; idx-- {
		if m.Cells[idx].Value <= value {
			return idx, m.Cells[idx].Value
		}
	}
	// Below the cheapest cell → clamp to it (SnapDownIndex semantics).
	return 0, m.Cells[0].Value
}

// Nearest resolves a printed value to the closest cell; ties go to the cheaper
// (earlier) cell.
func (m *LinearMarket) Nearest(value int) int {
	if m == nil || len(m.Cells) == 0 {
		return 0
	}
	bestIndex, bestDiff := 0, -1
	for idx, cell := range m.Cells {
		diff := cell.Value - value
		if diff < 0 {
			diff = -diff
		}
		if bestDiff == -1 || diff < bestDiff {
			bestIndex, bestDiff = idx, diff
		}
	}
	return bestIndex
}

// Move applies normal (non-forced) price movement: it walks the row by spaces
// (right positive, left negative), one cell at a time, and stops before any
// cell that refuses normal movement. That mirrors 18xx `StockMarket#move`:
//
//	return if !force && !share_price.normal_movement?
//
// with the check applied per step, so on the 18USA row (0l non-enterable at
// index 0, 0a enterable at 1–3) a 1-left move from 0a@1 stays at 0a@1 and a
// 5-left move from 0a@3 also stops at 0a@1. Rightward movement still clamps to
// the last printed cell.
//
// Liquidation is not price movement: it is a distinct forced event
// (`move([0,0], force: true)`), served by MoveForced.
func (m *LinearMarket) Move(pos, spaces int) int {
	return m.move(pos, spaces, false)
}

// MoveForced applies movement ignoring the normal-movement restriction, i.e.
// upstream `stock_market.move(corporation, coordinates, force: true)`. It can
// enter 0l and clamp to the row bounds. Only real forced events (liquidation,
// interest crisis) may use it.
func (m *LinearMarket) MoveForced(pos, spaces int) int {
	return m.move(pos, spaces, true)
}

func (m *LinearMarket) move(pos, spaces int, force bool) int {
	if m == nil || len(m.Cells) == 0 {
		return pos
	}
	if pos < 0 {
		pos = 0
	}
	step := 1
	if spaces < 0 {
		step, spaces = -1, -spaces
	}
	for i := 0; i < spaces; i++ {
		next := pos + step
		if next < 0 || next >= len(m.Cells) {
			break
		}
		if !force && !m.Cells[next].NormalMovement() {
			// Non-enterable cell: the step is absorbed and the price stays.
			break
		}
		pos = next
	}
	return pos
}

// moveAllowingClose applies normal movement but allows stepping onto a close
// cell (1846: $0 closes the corporation). Other movement rules are unchanged.
func (m *LinearMarket) moveAllowingClose(pos, spaces int) int {
	if m == nil || len(m.Cells) == 0 {
		return pos
	}
	if pos < 0 {
		pos = 0
	}
	step := 1
	if spaces < 0 {
		step, spaces = -1, -spaces
	}
	for i := 0; i < spaces; i++ {
		next := pos + step
		if next < 0 || next >= len(m.Cells) {
			break
		}
		if !m.Cells[next].NormalMovement() && !m.Cells[next].Liquidation {
			break
		}
		pos = next
	}
	return pos
}

// SnapPar resolves a requested par price to a position.
func (m *LinearMarket) SnapPar(price int) (int, int, bool) {
	if m == nil || len(m.Cells) == 0 {
		return 0, 0, false
	}
	if m.SnapDownPar {
		// Walk from the highest par cell down to the first one <= requested.
		for idx := len(m.Cells) - 1; idx >= 0; idx-- {
			cell := m.Cells[idx]
			if cell.Par && cell.Value <= price {
				return idx, cell.Value, true
			}
		}
		// Below the lowest par cell → clamp to the lowest.
		for idx, cell := range m.Cells {
			if cell.Par {
				return idx, cell.Value, true
			}
		}
		return 0, 0, false
	}
	for idx, cell := range m.Cells {
		if cell.Par && cell.Value == price {
			return idx, cell.Value, true
		}
	}
	return 0, 0, false
}

// opsLinear adapts a single-row market to MarketOps. enterClose lets normal
// movement step onto a close cell (1846's $0 cell); 18USA keeps its
// liquidation cell non-enterable by normal movement.
func opsLinear(market *LinearMarket, enterClose bool) MarketOps {
	if market.Zigzag {
		// 1862 ledge market: zigzag movement, explicit zone table.
		return MarketOps{
			Layout: market.ID,
			Price:  market.Price,
			Left:   func(pos int, n int) int { return market.MoveZigzag(pos, MoveLeft, n) },
			Right:  func(pos int, n int) int { return market.MoveZigzag(pos, MoveRight, n) },
			Up:     func(pos int, n int) int { return market.MoveZigzag(pos, MoveUp, n) },
			Down:   func(pos int, n int) int { return market.MoveZigzag(pos, MoveDown, n) },
			ForcedMove: func(pos int, dir string, n int) int {
				return market.MoveZigzag(pos, dir, n)
			},
			SnapPar:  market.SnapPar,
			SnapDown: market.SnapDown,
			Nearest:  market.Nearest,
			Zones:    market.ZonesAt,
		}
	}
	move := func(pos, spaces int) int {
		if !enterClose {
			return market.Move(pos, spaces)
		}
		return market.moveAllowingClose(pos, spaces)
	}
	return MarketOps{
		Layout: market.ID,
		Price:  market.Price,
		Left:   func(pos int, n int) int { return move(pos, -n) },
		Right:  func(pos int, n int) int { return move(pos, n) },
		Up:     func(pos int, n int) int { return move(pos, n) },  // single row: up ≡ right
		Down:   func(pos int, n int) int { return move(pos, -n) }, // down ≡ left
		ForcedMove: func(pos int, dir string, n int) int {
			switch dir {
			case MoveLeft, MoveDown:
				return market.MoveForced(pos, -n)
			case MoveRight, MoveUp:
				return market.MoveForced(pos, n)
			default:
				return pos
			}
		},
		SnapPar:  market.SnapPar,
		SnapDown: market.SnapDown,
		Nearest:  market.Nearest,
		Zones:    market.ZonesAt,
	}
}

// MarketOps is the resolved operational interface of a variant's market.
type MarketOps struct {
	Layout string

	Price func(pos int) int
	Left  func(pos int, n int) int
	Right func(pos int, n int) int
	Up    func(pos int, n int) int
	Down  func(pos int, n int) int

	// ForcedMove applies n steps in a direction ignoring the normal-movement
	// restriction (nil = same as Move). Only real forced events — liquidation
	// (`move([0,0], force: true)`), an interest crisis, a bankruptcy waterfall —
	// may use it; ordinary loans, dividends and pool drops must not.
	ForcedMove func(pos int, dir string, n int) int

	// SnapPar maps a requested par price to a position. ok=false means the
	// price is not a legal par for this market.
	SnapPar func(price int) (pos int, par int, ok bool)
	// SnapDown maps a printed price to the highest cell at or below it
	// (merger/conversion price snapping). A price below every cell clamps to
	// the cheapest cell.
	SnapDown func(price int) (pos int, priceAtCell int)
	// SnapDownFrom is SnapDown for a token standing at from: of several cells
	// with that price it takes the nearest. Nil for single-row markets.
	SnapDownFrom func(price, from int) (pos int, priceAtCell int)
	// Nearest maps a printed price to the closest cell; ties go to the cheaper
	// cell. Used by price-halving conversions.
	Nearest func(price int) int
	Zones   func(pos int) CellZones
}

// NormalMovement reports whether normal price movement may enter pos.
func (o MarketOps) NormalMovement(pos int) bool {
	if !o.Valid() || o.Zones == nil {
		return true
	}
	return !o.Zones(pos).Close
}

// Valid reports whether the variant has a market.
func (o MarketOps) Valid() bool { return o.Price != nil }

// IsGrid reports whether the layout resolves to a registered grid market
// (grid markets carry a derived row/col on each company).
func (m MarketRules) IsGrid() bool { return GridMarketFor(m.Layout) != nil }

// Move applies n steps in a direction.
func (o MarketOps) Move(pos int, dir string, n int) int {
	if n == 0 || !o.Valid() {
		return pos
	}
	switch dir {
	case MoveLeft:
		return o.Left(pos, n)
	case MoveRight:
		return o.Right(pos, n)
	case MoveUp:
		return o.Up(pos, n)
	case MoveDown:
		return o.Down(pos, n)
	default:
		return pos
	}
}

// MoveForced applies n steps in a direction ignoring the normal-movement
// restriction (forced liquidation / interest-crisis movement). It may enter a
// liquidation cell; ordinary movement uses Move.
func (o MarketOps) MoveForced(pos int, dir string, n int) int {
	if n == 0 || !o.Valid() {
		return pos
	}
	if o.ForcedMove == nil {
		return o.Move(pos, dir, n)
	}
	return o.ForcedMove(pos, dir, n)
}

// Ops resolves the market operations of this profile.
func (p RulesProfile) Ops() MarketOps {
	if market := LinearMarketFor(p.Market.Layout); market != nil {
		return opsLinear(market, p.Market.CloseAtZero)
	}
	if grid := GridMarketFor(p.Market.Layout); grid != nil {
		ops := opsGrid(grid)
		if p.Market.PhaseGated {
			p.applyPhaseGate(grid, &ops)
		}
		return ops
	}
	return MarketOps{}
}

// phaseOrStart returns the live phase, falling back to the profile's first
// phase when no phase is set.
func (p RulesProfile) phaseOrStart() string {
	if p.Phase != "" {
		return p.Phase
	}
	return p.Phases.Start
}

// applyPhaseGate wraps a grid market's movement and par lookup with the
// phase-limited rules (1849): blue cells are closed until the blue phase,
// `RightUpBeforeBlue` cells step up instead of right, and the green/brown par
// cells only open from their phases.
func (p RulesProfile) applyPhaseGate(grid *GridMarket, ops *MarketOps) {
	order := p.Phases.Order
	phase := p.phaseOrStart()
	blueOpen := PhaseAtLeast(order, phase, p.Market.BluePhase)
	greenOpen := PhaseAtLeast(order, phase, p.Market.ParGreenPhase)
	brownOpen := PhaseAtLeast(order, phase, p.Market.ParBrownPhase)
	ops.Left = func(pos int, n int) int {
		return Grid1849Move(grid, pos, MoveLeft, n, blueOpen)
	}
	ops.Right = func(pos int, n int) int {
		return Grid1849Move(grid, pos, MoveRight, n, blueOpen)
	}
	ops.Up = func(pos int, n int) int {
		return Grid1849Move(grid, pos, MoveUp, n, blueOpen)
	}
	ops.Down = func(pos int, n int) int {
		return Grid1849Move(grid, pos, MoveDown, n, blueOpen)
	}
	ops.SnapPar = func(price int) (int, int, bool) {
		return Grid1849SnapPar(grid, price, greenOpen, brownOpen)
	}
}

// ParMenu returns the legal par values for the current phase (phase-gated
// variants) or the profile's static par menu.
func (p RulesProfile) ParMenu() []int {
	if !p.Market.PhaseGated {
		return p.Market.ParPrices
	}
	grid := GridMarketFor(p.Market.Layout)
	if grid == nil {
		return p.Market.ParPrices
	}
	phase := p.phaseOrStart()
	greenOpen := PhaseAtLeast(p.Phases.Order, phase, p.Market.ParGreenPhase)
	brownOpen := PhaseAtLeast(p.Phases.Order, phase, p.Market.ParBrownPhase)
	return Grid1849ParPrices(grid, greenOpen, brownOpen)
}

func opsGrid(grid *GridMarket) MarketOps {
	return MarketOps{
		Layout:       grid.ID,
		Price:        grid.Price,
		Left:         grid.Left,
		Right:        grid.Right,
		Up:           grid.Up,
		Down:         grid.Down,
		SnapPar:      grid.SnapPar,
		SnapDown:     grid.SnapDown,
		SnapDownFrom: grid.SnapDownFrom,
		Nearest:      grid.Nearest,
		Zones: func(pos int) CellZones {
			return grid.CellAt(pos).Zones
		},
	}
}

// DividendPosition returns the market position after a dividend decision, per
// the profile's dividend rule and the market's movement model.
func (p RulesProfile) DividendPosition(pos, payout, price int) int {
	ops := p.Ops()
	if !ops.Valid() {
		return pos
	}
	switch p.Market.DividendRule {
	case DividendRuleUSATiers:
		spaces := DividendMovement(payout, price)
		if spaces > 0 {
			return ops.Right(pos, spaces)
		}
		if spaces < 0 {
			return ops.Left(pos, -spaces)
		}
		return pos
	case DividendRuleSimpleUp:
		// 1830: revenue > 0 → 1 right; withhold/zero → 1 left.
		if payout > 0 {
			return ops.Right(pos, 1)
		}
		if p.Market.WithholdSpaces > 0 {
			return ops.Left(pos, p.Market.WithholdSpaces)
		}
		return ops.Left(pos, 1)
	case DividendRule1846Tiers:
		spaces := DividendSpaces1846(payout, price)
		if spaces > 0 {
			return ops.Right(pos, spaces)
		}
		if spaces < 0 {
			return ops.Left(pos, -spaces)
		}
		return pos
	case DividendRule1849:
		// 1849: total at least the share price → 1 right; a lower dividend
		// above zero → no move; nothing paid → 1 left.
		if payout <= 0 {
			spaces := p.Market.WithholdSpaces
			if spaces <= 0 {
				spaces = 1
			}
			return ops.Left(pos, spaces)
		}
		if payout >= price {
			return ops.Right(pos, 1)
		}
		return pos
	case DividendRule1862:
		// 1862: revenue compared with the share price (1–4 right), nothing
		// paid → 1 left (-2 cells on the zigzag row).
		spaces := DividendSpaces1862(payout, price)
		switch {
		case spaces > 0:
			return ops.Right(pos, spaces)
		case spaces < 0:
			left := -spaces
			if p.Market.WithholdSpaces > 0 {
				left = p.Market.WithholdSpaces
			}
			return ops.Left(pos, left)
		default:
			return pos
		}
	default:
		return pos
	}
}

// SalePosition returns the position after a share sale and whether the price
// moved. shareSize is needed by the per-10-percent mode.
//
//   - per_share (1830, 1889): 1 row down per share sold.
//   - down_per_10: floor(percent/10) rows down (5% share → no move).
//   - president_block (1846): only the president's sale moves, 1 left.
//   - none (18USA): sales never move the price.
func (p RulesProfile) SalePosition(pos, count, shareSize int, isPresident bool) (int, bool) {
	ops := p.Ops()
	if !ops.Valid() || count <= 0 {
		return pos, false
	}
	m := p.Market
	switch m.SaleMode {
	case SaleModePerShare, SaleModePerShareDown:
		return ops.Down(pos, count*max(1, m.SaleDropPerShare)), true
	case SaleModePer10Percent:
		if shareSize <= 0 {
			shareSize = 10
		}
		blocks := (count * 100 / shareSize) / 10
		if blocks <= 0 {
			return pos, false
		}
		return ops.Down(pos, blocks*max(1, m.SaleDropPerShare)), true
	case SaleModePresidentBlock:
		if !isPresident {
			return pos, false
		}
		return ops.Left(pos, max(1, m.SaleDropPerBlock)), true
	case SaleModeNone:
		return pos, false
	}

	// Legacy derivation for profiles without an explicit mode.
	if m.SaleMovesOnlyForPresident && !isPresident {
		return pos, false
	}
	if m.SaleDropPerBlock > 0 && isPresident {
		return ops.Left(pos, m.SaleDropPerBlock), true
	}
	if m.SaleDropPerShare > 0 {
		return ops.Down(pos, count*m.SaleDropPerShare), true
	}
	return pos, false
}

// SoldOutPosition applies the end-of-SR sold-out bump.
func (p RulesProfile) SoldOutPosition(pos int) (int, bool) {
	ops := p.Ops()
	if !ops.Valid() || p.Market.EndOfSRSoldOutSpaces == 0 {
		return pos, false
	}
	dir := p.Market.SoldOutDirection
	if dir == "" {
		dir = MoveRight
	}
	newPos := ops.Move(pos, dir, p.Market.EndOfSRSoldOutSpaces)
	return newPos, newPos != pos
}

// PoolDropPosition applies the end-of-SR drop for shares sitting in the pool.
// Normal movement stops at 0a (the liquidation cell is never entered): a pool
// drop that would cross 0l is absorbed and reports no movement.
func (p RulesProfile) PoolDropPosition(pos, poolShares int) (int, bool) {
	ops := p.Ops()
	if !ops.Valid() || poolShares <= 0 || p.Market.PoolShareDropSpaces == 0 {
		return pos, false
	}
	if p.Market.PoolDropOnce {
		poolShares = 1
	}
	dir := p.Market.PoolDropDirection
	spaces := p.Market.PoolShareDropSpaces
	if spaces < 0 {
		spaces = -spaces
		if dir == "" {
			dir = MoveLeft
		}
	} else if dir == "" {
		dir = MoveRight
	}
	newPos := ops.Move(pos, dir, spaces*poolShares)
	return newPos, newPos != pos
}
