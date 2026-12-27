// internal/application/rules_1846.go
//
// 1846-specific operating steps: issuing/redeeming shares (6.31/6.32, one
// column left/right, no price movement), the IC launch bonus (5.35), and $0
// closure (5.26/8). The rules are enabled through the profile flags in
// domain/game/rules_profile.go; other variants keep their existing paths.
package application

import (
	"fmt"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

func (gs *GameService) is1846() bool { return gs.state.GameVariant == "1846" }

// issueShares1846 is the 1846 issue step (6.31): the corporation sells its own
// shares into the pool at one column left of its price (explicit @price
// honoured), capped by player-held shares minus shares already in the pool.
// The price does not move and the normal sale gates do not apply.
func (gs *GameService) issueShares1846(comp *entity.Company, count, price int, priced bool) *game.Result {
	company := comp.Name
	ops := gs.rules().Ops()
	if !ops.Valid() || comp.MarketPos == game.NotOnMarket {
		return game.NewResult(false, fmt.Sprintf("%s is not on the stock market", company), false)
	}
	if !priced {
		price = ops.Price(ops.Move(comp.MarketPos, game.MoveLeft, 1))
		if price == 0 {
			return game.NewResult(false, fmt.Sprintf(
				"%s cannot issue at the default price (one column left of $%d is $0) — give an explicit @price",
				company, comp.Value), false)
		}
	}
	held := gs.playerHeld(company)
	pool := gs.state.GetPoolShares(company)
	maxIssue := held - pool
	if maxIssue < 0 {
		maxIssue = 0
	}
	if count > maxIssue {
		return game.NewResult(false, fmt.Sprintf(
			"%s can issue at most %d %s (%d held by players − %d in the pool)",
			company, maxIssue, plural(maxIssue, "share", "shares"), held, pool), false)
	}
	treasury := gs.state.GetSharesHeld(company, company)
	if count > treasury {
		return game.NewResult(false, fmt.Sprintf("%s only has %d %s in its treasury",
			company, treasury, plural(treasury, "share", "shares")), false)
	}
	total := price * count
	comp.AdjustCash(total)
	gs.state.AddShares(company, company, -count)
	gs.state.AddShares(game.PoolOwner, company, count)
	res := game.NewResult(true, fmt.Sprintf("%s issues %d %s @ $%d", company, count, company, price), true)
	res.Actor = company
	return res
}

func (gs *GameService) redeemShares1846(comp *entity.Company, count, price int, priced bool) *game.Result {
	company := comp.Name
	ops := gs.rules().Ops()
	if !ops.Valid() || comp.MarketPos == game.NotOnMarket {
		return game.NewResult(false, fmt.Sprintf("%s is not on the stock market", company), false)
	}
	if !comp.Floated {
		return game.NewResult(false, fmt.Sprintf("%s has not launched yet — it cannot redeem shares", company), false)
	}
	available := gs.state.GetPoolShares(company)
	if count > available {
		return game.NewResult(false, fmt.Sprintf("Only %d %s %s in the bank pool",
			available, company, plural(available, "share", "shares")), false)
	}
	if !priced {
		rightPos := ops.Move(comp.MarketPos, game.MoveRight, 1)
		if rightPos == comp.MarketPos && comp.Value == 550 {
			// 6.32: at $550 the column to the right costs $600.
			price = 600
		} else {
			price = ops.Price(rightPos)
		}
	}
	total := price * count
	if comp.Cash < total {
		return game.NewResult(false, fmt.Sprintf("%s doesn't have enough cash", company), false)
	}
	comp.AdjustCash(-total)
	gs.state.AddShares(game.PoolOwner, company, -count)
	gs.state.AddShares(company, company, count)
	res := game.NewResult(true, fmt.Sprintf("%s redeems %d %s @ $%d", company, count, company, price), true)
	res.Actor = company
	res.Effects = append(res.Effects, gs.refreshCompanyHoldings(company)...)
	return res
}

// closeCorporation removes a corporation from the game (5.26/8): its treasury
// goes to the bank, its shares disappear, its private companies are removed,
// the closed count rises (lowering the certificate limit) and any operating
// queue reference is repaired. A company of the table's own never lowers the
// limit, which counts printed corporations.
func (gs *GameService) closeCorporation(comp *entity.Company) []string {
	if comp == nil {
		return nil
	}
	name := comp.Name
	if _, ok := gs.state.Companies[name]; !ok {
		return nil
	}
	// Only 1846 removes the privates and lowers the limit; elsewhere `close`
	// just drops the company.
	if !gs.rules().Market.CloseAtZero {
		gs.state.RemoveCompany(name)
		return nil
	}
	var effects []string
	if comp.Cash != 0 {
		effects = append(effects, fmt.Sprintf("%s treasury $%d → bank", name, comp.Cash))
	}
	if len(gs.state.Privates) > 0 {
		kept := gs.state.Privates[:0]
		for _, private := range gs.state.Privates {
			if private.Owner == name {
				effects = append(effects, fmt.Sprintf("Private %s removed with %s", private.Name, name))
				continue
			}
			kept = append(kept, private)
		}
		gs.state.Privates = kept
	}
	gs.state.RemoveCompany(name)
	if _, printed := game.PrintedCorporation(gs.state.GameVariant, name); printed {
		gs.state.ClosedCorps++
	}
	gs.state.Takeovers = append(gs.state.Takeovers, game.Takeover{Company: name})
	gs.state.RemoveFromOperatingQueue(name)
	gs.state.RefreshCertLimit()
	effects = append(effects, fmt.Sprintf("%s closes", name))
	return effects
}

// launched1846 reports whether a printed corporation has a company record,
// whichever way its name was typed (B&O, BO).
func (gs *GameService) launched1846(printed string) bool {
	for name := range gs.state.Companies {
		if known, ok := game.PrintedCorporation(gs.state.GameVariant, name); ok && known == printed {
			return true
		}
	}
	return false
}

// setup1846Open reports whether the 1846 setup is still in progress: the
// first stock round and no corporation has a par yet. The private draft also
// runs in that window.
func (gs *GameService) setup1846Open() bool {
	s := gs.state
	if s.Round != game.RoundSR || s.RoundNumber > 1 || len(s.Takeovers) > 0 || s.ClosedCorps > 0 {
		return false
	}
	for _, comp := range s.Companies {
		if comp.Par > 0 || comp.Floated || comp.Operated || comp.President != "" {
			return false
		}
	}
	for _, share := range s.Shares {
		if share.Count > 0 {
			return false
		}
	}
	return true
}

// removeAtSetup records a corporation that takes no part in this game (2.3).
// The certificate limit already assumes it is gone.
func (gs *GameService) removeAtSetup(name string) *game.Result {
	if why := gs.state.OutOfPlay(name); why != "" {
		res := game.NewResult(true, why, false)
		res.Actor = name
		return res
	}
	if !gs.setup1846Open() {
		res := game.NewResult(false, fmt.Sprintf(
			"Removing %s can only be done before play starts (during setup, before any par or the end of the first stock round)", name), false)
		res.Actor = name
		return res
	}
	gs.state.RemovedCorps = append(gs.state.RemovedCorps, name)
	res := game.NewResult(true, fmt.Sprintf("%s is not in this game — its home city is blocked", name), true)
	res.Actor = name
	return res
}

// movesOnMap tells the map that an Independent Railroad left play: its station
// and train go to the corporation that bought it (6.92), or disappear (8).
func (gs *GameService) movesOnMap(private *game.PrivateCompany, by string) {
	if gs.is1846() && private.Treasury > 0 {
		gs.state.Takeovers = append(gs.state.Takeovers, game.Takeover{Company: private.Name, By: by})
	}
}

// closeIfZero closes a corporation whose price has just reached $0 on a
// profile where normal movement may enter the close cell (1846).
func (gs *GameService) closeIfZero(comp *entity.Company) []string {
	if comp == nil || !gs.rules().Market.CloseAtZero || comp.Value != 0 {
		return nil
	}
	if _, ok := gs.state.Companies[comp.Name]; !ok {
		return nil
	}
	return gs.closeCorporation(comp)
}
