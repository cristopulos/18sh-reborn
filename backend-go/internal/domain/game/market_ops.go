// internal/domain/game/market_ops.go
//
// Per-variant market operations. A RulesProfile resolves to a MarketOps value
// whose functions encode the variant's movement model, so the application
// layer never branches on layout names:
//
//   - "18usa-row-70" → the linear 18USA row (existing Phase D behavior)
//   - any registered grid id ("1830-grid", "1889-grid", test grids) → the 2D
//     TwoDimensionalMovement grid
//   - "1846-row-31"  → the single 1846 row, discrete par menu, close cell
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

// MarketOps is the resolved operational interface of a variant's market.
type MarketOps struct {
	Layout string

	Price func(pos int) int
	Left  func(pos int, n int) int
	Right func(pos int, n int) int
	Up    func(pos int, n int) int
	Down  func(pos int, n int) int

	// SnapPar maps a requested par price to a position. ok=false means the
	// price is not a legal par for this market.
	SnapPar func(price int) (pos int, par int, ok bool)
	Zones   func(pos int) CellZones
}

// Valid reports whether the variant has a market.
func (o MarketOps) Valid() bool { return o.Price != nil }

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

// Ops resolves the market operations of this profile.
func (p RulesProfile) Ops() MarketOps {
	switch p.Market.Layout {
	case "18usa-row-70":
		return ops18USA()
	case "1846-row-31":
		return ops1846()
	default:
		if grid := GridMarketFor(p.Market.Layout); grid != nil {
			return opsGrid(grid)
		}
		return MarketOps{}
	}
}

func ops18USA() MarketOps {
	return MarketOps{
		Layout: "18usa-row-70",
		Price:  MarketCellValue,
		Left:   func(pos int, n int) int { return MoveIndex(pos, -n) },
		Right:  func(pos int, n int) int { return MoveIndex(pos, n) },
		Up:     func(pos int, n int) int { return MoveIndex(pos, n) },  // 18USA: up ≡ right
		Down:   func(pos int, n int) int { return MoveIndex(pos, -n) }, // down ≡ left
		SnapPar: func(price int) (int, int, bool) {
			pos, par := SnapPar(price)
			return pos, par, true
		},
		Zones: func(pos int) CellZones {
			cell := MarketCellAt(pos)
			return CellZones{Par: cell.Par, Close: cell.Liquidation, SafePar: cell.Safe}
		},
	}
}

func opsGrid(grid *GridMarket) MarketOps {
	return MarketOps{
		Layout:  grid.ID,
		Price:   grid.Price,
		Left:    grid.Left,
		Right:   grid.Right,
		Up:      grid.Up,
		Down:    grid.Down,
		SnapPar: grid.SnapPar,
		Zones: func(pos int) CellZones {
			return grid.CellAt(pos).Zones
		},
	}
}

func ops1846() MarketOps {
	return MarketOps{
		Layout: "1846-row-31",
		Price:  Market1846Value,
		Left:   func(pos int, n int) int { return Move1846(pos, -n) },
		Right:  func(pos int, n int) int { return Move1846(pos, n) },
		Up:     func(pos int, n int) int { return Move1846(pos, n) },  // single row: up ≡ right
		Down:   func(pos int, n int) int { return Move1846(pos, -n) }, // down ≡ left
		SnapPar: func(price int) (int, int, bool) {
			return SnapPar1846(price)
		},
		Zones: func(pos int) CellZones {
			cell := Market1846CellAt(pos)
			return CellZones{Par: cell.Par, Close: cell.Liquidation, SafePar: cell.Safe}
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
	case SaleModePerShare:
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
	return ops.Move(pos, dir, p.Market.EndOfSRSoldOutSpaces), true
}

// PoolDropPosition applies the end-of-SR drop for shares sitting in the pool.
func (p RulesProfile) PoolDropPosition(pos, poolShares int) (int, bool) {
	ops := p.Ops()
	if !ops.Valid() || poolShares <= 0 || p.Market.PoolShareDropSpaces == 0 {
		return pos, false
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
	return ops.Move(pos, dir, spaces*poolShares), true
}
