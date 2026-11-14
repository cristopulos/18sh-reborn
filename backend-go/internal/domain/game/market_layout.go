// internal/domain/game/market_layout.go
//
// Broadcast market layout (Phase F4 data source). The frontend renders the
// market generically from this payload: one row for linear markets (18USA,
// 1846) and several rows for grid markets (1830).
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

// BuildMarketLayout resolves the broadcast layout of this profile.
func (p RulesProfile) BuildMarketLayout() *MarketLayout {
	switch p.Market.Layout {
	case "18usa-row-70":
		rows := make([][]MarketCellPayload, 1)
		rows[0] = make([]MarketCellPayload, len(MarketCells))
		for i, cell := range MarketCells {
			zone := ""
			switch {
			case cell.Par:
				zone = "par"
			case cell.Safe:
				zone = "safe"
			case cell.Liquidation:
				zone = "liquidation"
			case cell.Acquisition:
				zone = "acquisition"
			}
			rows[0][i] = MarketCellPayload{Value: cell.Value, Zone: zone}
		}
		return &MarketLayout{Rows: rows}

	case "1846-row-31":
		rows := make([][]MarketCellPayload, 1)
		rows[0] = make([]MarketCellPayload, len(Market1846))
		for i, cell := range Market1846 {
			zone := ""
			switch {
			case cell.Par:
				zone = "par"
			case cell.Liquidation:
				zone = "close"
			}
			rows[0][i] = MarketCellPayload{Value: cell.Value, Zone: zone}
		}
		return &MarketLayout{Rows: rows}

	default:
		if grid := GridMarketFor(p.Market.Layout); grid != nil {
			rows := make([][]MarketCellPayload, len(grid.Rows))
			for r, cells := range grid.Rows {
				rows[r] = make([]MarketCellPayload, len(cells))
				for c, cell := range cells {
					if cell.Value == 0 {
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
					case cell.Zones.SafePar:
						zone = "safe"
					}
					rows[r][c] = MarketCellPayload{Value: cell.Value, Zone: zone}
				}
			}
			return &MarketLayout{Rows: rows}
		}
		return nil
	}
}
