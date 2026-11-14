// internal/application/merger.go
//
// 18USA M&A round commands (Phase E3): 2→5 and 5→10 conversions, mergers and
// friendly share transfers. Handlers live here to keep game_service.go
// navigable; dispatch stays in executeCommand.
package application

import (
	"fmt"
	"sort"
	"strings"

	"18sh-backend/internal/domain/game"
)

// requireMARound gates a command on the 18USA M&A round.
func (gs *GameService) requireMARound() *game.Result {
	if !gs.rules().MAEnabled {
		return game.NewResult(false, "M&A actions are only available in 18USA", false)
	}
	if gs.state.Round != game.RoundMA {
		return game.NewResult(false, "M&A actions happen in the M&A round (use: next MA)", false)
	}
	return nil
}

// convertCompany converts a 2-share corporation to 5 shares, or a 5-share
// corporation to 10 shares.
//
// Approximations (documented, per plan):
//   - 2→5: share counts are kept (count aggregates cannot hold fractional
//     percentages). The president's single share is read as the 40% president
//     certificate; the 3 new 20% shares go to the POOL.
//   - 5→10: every share record count doubles (each 20% certificate becomes two
//     10% certificates); the price halves and is re-snapped to the nearest
//     market cell. No new shares are created because 5 × 2 = 10 already fills
//     the company; the POOL is only topped up if records are missing.
//   - Station-marker obligations from the real rulebook are skipped: the
//     tracker has no tokens.
func (gs *GameService) convertCompany(params map[string]interface{}) *game.Result {
	if gate := gs.requireMARound(); gate != nil {
		return gate
	}

	company := strings.ToUpper(getString(params, "company"))
	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is liquidated", company), false)
	}

	var effects []string

	switch comp.ShareSize {
	case 2:
		// 2 → 5
		comp.ShareSize = 5
		gs.state.AddShares(game.PoolOwner, company, 3)
		effects = append(effects,
			fmt.Sprintf("%s converts 2→5 shares (president certificate 50%% → 40%%, 3 × 20%% shares to POOL)", company))

	case 5:
		// 5 → 10: double every certificate (POOL included), then halve the price.
		for _, share := range gs.state.Shares {
			if share.Company == company && share.Count > 0 {
				share.Count *= 2
			}
		}
		comp.ShareSize = 10

		held := 0
		for _, share := range gs.state.Shares {
			if share.Company == company && share.Count > 0 && share.Owner != game.PoolOwner {
				held += share.Count
			}
		}
		if fill := 10 - held - gs.state.GetPoolShares(company); fill > 0 {
			gs.state.AddShares(game.PoolOwner, company, fill)
			effects = append(effects, fmt.Sprintf("%s: %d new 10%% share(s) to POOL", company, fill))
		}

		oldValue := comp.Value
		if comp.MarketPos != game.NotOnMarket {
			idx := game.NearestMarketIndex(oldValue / 2)
			gs.setMarketPos(comp, idx)
			comp.Value = game.MarketCellValue(idx)
			effects = append(effects, fmt.Sprintf("%s converts 5→10 shares, price $%d → $%d", company, oldValue, comp.Value))
		} else {
			effects = append(effects, fmt.Sprintf("%s converts 5→10 shares", company))
		}

	default:
		return game.NewResult(false, fmt.Sprintf("%s has %d shares — only 2- and 5-share corporations can convert", company, comp.ShareSize), false)
	}

	effects = append(effects, gs.refreshCompanyHoldings(company)...)

	res := game.NewResult(true, fmt.Sprintf("%s converted", company), true)
	res.Actor = company
	res.Effects = effects
	res.Message += ": " + strings.Join(effects, "; ")
	return res
}

// mergeCompanies merges two same-sized corporations into the survivor:
// 2+2→5 (sum price; all shares convert 1-for-1 into the survivor; the 5th
// share goes to the survivor's treasury) or
// 5+5→10 (average price, 1-for-1 exchange).
func (gs *GameService) mergeCompanies(params map[string]interface{}) *game.Result {
	if gate := gs.requireMARound(); gate != nil {
		return gate
	}

	absorbed := strings.ToUpper(getString(params, "absorbed"))
	survivor := strings.ToUpper(getString(params, "survivor"))

	if absorbed == survivor {
		return game.NewResult(false, "A corporation cannot merge with itself", false)
	}

	a, ok := gs.state.Companies[absorbed]
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", absorbed), false)
	}
	b, ok := gs.state.Companies[survivor]
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", survivor), false)
	}
	if a.Status == game.CompanyStatusLiquidated || b.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, "Liquidated corporations cannot merge", false)
	}
	if a.ShareSize != b.ShareSize {
		return game.NewResult(false, fmt.Sprintf("%s (%d shares) and %s (%d shares) must have the same share size",
			absorbed, a.ShareSize, survivor, b.ShareSize), false)
	}
	if a.ShareSize != 2 && a.ShareSize != 5 {
		return game.NewResult(false, "Only 2- and 5-share corporations can merge", false)
	}

	var effects []string
	priceA, priceB := a.Value, b.Value

	type holder struct {
		owner string
		count int
	}
	var holders []holder
	for _, share := range gs.state.Shares {
		if share.Company == absorbed && share.Count > 0 {
			holders = append(holders, holder{share.Owner, share.Count})
		}
	}
	sort.SliceStable(holders, func(i, j int) bool { return holders[i].owner < holders[j].owner })

	newSize := 5
	if a.ShareSize == 2 {
		// 2+2→5: price = sum snapped DOWN; every share of both corporations
		// converts 1-for-1 into the survivor (50% → 20%), and the 5th share
		// is placed in the survivor's treasury. No cash compensation.
		idx, price := game.SnapDownIndex(priceA + priceB)
		gs.setMarketPos(b, idx)
		b.Value = price
		effects = append(effects, fmt.Sprintf("Price $%d + $%d → $%d", priceA, priceB, price))

		for _, h := range holders {
			gs.state.AddShares(h.owner, survivor, h.count)
			if h.owner != game.PoolOwner {
				effects = append(effects, fmt.Sprintf("%s: %d %s → %d %s", h.owner, h.count, absorbed, h.count, survivor))
			} else {
				effects = append(effects, fmt.Sprintf("%d %s pool share(s) → %s POOL", h.count, absorbed, survivor))
			}
		}
	} else {
		// 5+5→10: price = average snapped DOWN; 1-for-1 exchange.
		newSize = 10
		idx, price := game.SnapDownIndex((priceA + priceB) / 2)
		gs.setMarketPos(b, idx)
		b.Value = price
		effects = append(effects, fmt.Sprintf("Price avg($%d, $%d) → $%d", priceA, priceB, price))

		for _, h := range holders {
			gs.state.AddShares(h.owner, survivor, h.count)
			if h.owner != game.PoolOwner {
				effects = append(effects, fmt.Sprintf("%s: %d %s → %d %s", h.owner, h.count, absorbed, h.count, survivor))
			}
		}
	}

	// The absorbed corporation's treasury and loans move to the survivor.
	if a.Cash != 0 {
		b.AdjustCash(a.Cash)
		effects = append(effects, fmt.Sprintf("%s treasury $%d → %s", absorbed, a.Cash, survivor))
		a.Cash = 0
	}
	if a.Loans > 0 {
		b.Loans += a.Loans
		effects = append(effects, fmt.Sprintf("%d loan(s) transferred to %s", a.Loans, survivor))
		a.Loans = 0
	}

	b.ShareSize = newSize
	// The survivor's share count must match its new size: any missing share
	// goes to the COMPANY TREASURY (18USA 2+2 merger: exactly 1 treasury share).
	heldB := 0
	for _, share := range gs.state.Shares {
		if share.Company == survivor && share.Count > 0 {
			heldB += share.Count
		}
	}
	if fill := newSize - heldB - gs.state.GetPoolShares(survivor); fill > 0 {
		gs.state.AddShares(survivor, survivor, fill)
		effects = append(effects, fmt.Sprintf("%d share(s) to the %s treasury", fill, survivor))
	}

	// Presidency: the acting player (priority deal) takes over if they hold
	// more of the survivor than the incumbent president.
	incumbent := b.President
	acting := gs.state.PriorityDeal
	if _, ok := gs.state.Players[acting]; !ok {
		acting = ""
	}
	switch {
	case acting != "" && gs.state.GetSharesHeld(acting, survivor) > gs.state.GetSharesHeld(incumbent, survivor):
		b.President = acting
	case incumbent != "":
		b.President = incumbent
	case acting != "":
		b.President = acting
	}
	if incumbent != b.President && b.President != "" {
		effects = append(effects, fmt.Sprintf("%s president: %s → %s", survivor, incumbent, b.President))
	}

	// Retire the absorbed corporation (kept for display, E5 representation).
	gs.state.ClearCompanyShares(absorbed)
	a.Status = game.CompanyStatusLiquidated
	a.Floated = false
	a.President = ""
	a.Secure = false
	a.InterestDue = 0
	a.Loans = 0
	effects = append(effects, fmt.Sprintf("%s absorbed into %s and liquidated", absorbed, survivor))

	gs.state.UpdateSecurity(survivor)

	res := game.NewResult(true, fmt.Sprintf("%s + %s → %s (merged)", absorbed, survivor, survivor), true)
	res.Actor = survivor
	res.Effects = effects
	res.Message += ": " + strings.Join(effects, "; ")
	return res
}

// transferShares is the M&A friendly sale: a voluntary share transfer at the
// current market price.
func (gs *GameService) transferShares(params map[string]interface{}) *game.Result {
	if gate := gs.requireMARound(); gate != nil {
		return gate
	}

	from := strings.ToUpper(getString(params, "from"))
	to := strings.ToUpper(getString(params, "to"))
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")

	if count <= 0 {
		return game.NewResult(false, "Transfer count must be positive", false)
	}

	fromPlayer, ok := gs.state.Players[from]
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", from), false)
	}
	toPlayer, ok := gs.state.Players[to]
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", to), false)
	}
	comp, ok := gs.state.Companies[company]
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is liquidated", company), false)
	}

	if held := gs.state.GetSharesHeld(from, company); held < count {
		return game.NewResult(false, fmt.Sprintf("%s only has %d %s share(s)", from, held, company), false)
	}

	price := comp.Value
	cost := price * count
	if toPlayer.Cash < cost {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d for %d %s share(s) (has $%d)", to, cost, count, company, toPlayer.Cash), false)
	}

	toPlayer.AdjustCash(-cost)
	fromPlayer.AdjustCash(cost)
	gs.state.AddShares(from, company, -count)
	gs.state.AddShares(to, company, count)

	effects := gs.refreshCompanyHoldings(company)

	res := game.NewResult(true, fmt.Sprintf("%s transfers %d %s to %s @ $%d", from, count, company, to, price), true)
	res.Actor = from
	res.Effects = effects
	if len(effects) > 0 {
		res.Message += " | " + strings.Join(effects, " | ")
	}
	return res
}
