// internal/domain/game/market_layout.go
//
// Broadcast market layout (Phase F4 data source). The frontend renders the
// market generically from this payload: one row for registered single-row
// markets (18USA, 1846, future rows) and several rows for grid markets (1830).
package game

// MarketCellPayload is one printed cell in the broadcast layout.
type MarketCellPayload struct {
	Value int    `json:"value"`
	Zone  string `json:"zone,omitempty"` // par | safe | close | liquidation | acquisition
}

// MarketLayout is the resolved market layout broadcast with the state.
type MarketLayout struct {
	Rows [][]MarketCellPayload `json:"rows"`
}

// BuildMarketLayout resolves the broadcast layout of this profile from the
// market registries (no per-variant branching).
func (p RulesProfile) BuildMarketLayout() *MarketLayout {
	if market := LinearMarketFor(p.Market.Layout); market != nil {
		return market.BuildLayout()
	}
	if grid := GridMarketFor(p.Market.Layout); grid != nil {
		return grid.BuildLayout()
	}
	return nil
}

// BuildLayout renders a single-row market as a one-row broadcast layout.
func (m *LinearMarket) BuildLayout() *MarketLayout {
	if m == nil {
		return nil
	}
	row := make([]MarketCellPayload, len(m.Cells))
	for i, cell := range m.Cells {
		zone := ""
		if len(m.Zones) == len(m.Cells) {
			// Explicit zone table (1862): repar, ignore-one/two, close, endgame.
			z := m.Zones[i]
			switch {
			case z.Endgame:
				zone = "endgame"
			case z.Close:
				zone = "close"
			case z.Par:
				zone = "par"
			case z.Repar:
				zone = "repar"
			case z.IgnoreOne:
				zone = "ignore-one"
			case z.IgnoreTwo:
				zone = "ignore-two"
			case z.SafePar:
				zone = "safe"
			case z.Acquisition:
				zone = "acquisition"
			}
		} else {
			switch {
			case cell.Safe:
				// Safe-par cells are par-able too (auction path); keep their
				// informational marker, matching 18xx.games' rendering.
				zone = "safe"
			case cell.Par:
				zone = "par"
			case cell.Liquidation:
				zone = m.CloseZone
			case cell.Acquisition:
				zone = "acquisition"
			}
		}
		row[i] = MarketCellPayload{Value: cell.Value, Zone: zone}
	}
	return &MarketLayout{Rows: [][]MarketCellPayload{row}}
}

// BuildLayout renders a grid market as a row-per-row broadcast layout.
func (g *GridMarket) BuildLayout() *MarketLayout {
	if g == nil {
		return nil
	}
	rows := make([][]MarketCellPayload, len(g.Rows))
	for r, cells := range g.Rows {
		rows[r] = make([]MarketCellPayload, len(cells))
		for c, cell := range cells {
			if cell.Value == 0 && !cell.Zones.Close {
				continue
			}
			zone := ""
			switch {
			case cell.Zones.Endgame:
				zone = "endgame"
			case cell.Zones.Close:
				zone = "close"
			case cell.Zones.Par:
				zone = "par"
			case cell.Zones.ParGreen:
				zone = "par-green"
			case cell.Zones.ParBrown:
				zone = "par-brown"
			case cell.Zones.Blue:
				zone = "blue"
			case cell.Zones.SafePar:
				zone = "safe"
			}
			rows[r][c] = MarketCellPayload{Value: cell.Value, Zone: zone}
		}
	}
	return &MarketLayout{Rows: rows}
}
