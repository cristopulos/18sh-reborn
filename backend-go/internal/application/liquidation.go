// internal/application/liquidation.go
//
// Liquidation, bankruptcy and the RED status command (E5). Handlers live here
// to keep game_service.go navigable; dispatch stays in executeCommand.
package application

import (
	"fmt"
	"sort"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// markCompanyRed flags a corporation for liquidation (E5).
//
// Trigger gaps (documented): the tracker has no trains and no station markers,
// so the automatic 18USA triggers (trainless at end of turn, missing mandatory
// markers) cannot fire. RED therefore comes from unpaid interest or from this
// manual command after the user runs the end-of-SR checks.
func (gs *GameService) markCompanyRed(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))

	if !gs.rules().LiquidationEnabled {
		return game.NewResult(false, "Liquidation status is only available in 18USA", false)
	}

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is already liquidated", company), false)
	}

	comp.Status = game.CompanyStatusRed
	res := game.NewResult(true, fmt.Sprintf("%s marked RED (liquidation pending)", company), true)
	res.Actor = company
	res.Effects = []string{fmt.Sprintf("%s status RED", company)}
	return res
}

// liquidateCompany resolves a corporation's liquidation (E5, tracker MVP):
// sell its holdings, repay its loans, distribute any surplus per share, or make
// the president cover the deficit — force-selling their shares and finally
// declaring bankruptcy if the money cannot be found.
func (gs *GameService) liquidateCompany(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))

	if !gs.rules().LiquidationEnabled {
		return game.NewResult(false, "Liquidation is only available in 18USA", false)
	}

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is already liquidated", company), false)
	}

	var effects []string

	// 1. Sell the company's holdings in other corporations at market price.
	type holding struct {
		company string
		count   int
	}
	var holdings []holding
	for _, share := range gs.state.Shares {
		if share.Owner == company && share.Count > 0 && share.Company != company {
			holdings = append(holdings, holding{share.Company, share.Count})
		}
	}
	for _, h := range holdings {
		price := 0
		if other, ok := gs.state.Companies[h.company]; ok {
			price = other.Value
		}
		gs.state.AddShares(company, h.company, -h.count)
		gs.state.AddShares(game.PoolOwner, h.company, h.count)
		comp.AdjustCash(price * h.count)
		effects = append(effects, fmt.Sprintf("%s sells %d %s @ $%d", company, h.count, h.company, price))
	}

	// 2. Treasury shares are worthless on liquidation.
	if treasury := gs.state.GetSharesHeld(company, company); treasury > 0 {
		gs.state.AddShares(company, company, -treasury)
		effects = append(effects, fmt.Sprintf("%s returns %d treasury share(s)", company, treasury))
	}

	// 3. Outstanding loans are the liquidation obligation.
	loans := comp.Loans
	obligations := loans * game.LoanValue
	surplus := comp.Cash - obligations
	comp.Cash = 0
	comp.Loans = 0
	comp.InterestDue = 0
	gs.state.LoansTaken -= loans
	if gs.state.LoansTaken < 0 {
		gs.state.LoansTaken = 0
	}
	if loans > 0 {
		effects = append(effects, fmt.Sprintf("%s repays %d loan(s) ($%d)", company, loans, obligations))
	}

	if surplus >= 0 {
		effects = append(effects, gs.distributeLiquidationSurplus(company, comp.ShareSize, surplus)...)
	} else {
		effects = append(effects, gs.coverLiquidationDeficit(company, -surplus)...)
	}

	// 4. Clear the corporation and keep it for display.
	gs.state.ClearCompanyShares(company)
	comp.Status = game.CompanyStatusLiquidated
	comp.Floated = false
	comp.Cash = 0
	comp.President = ""
	comp.Secure = false

	msg := fmt.Sprintf("%s liquidated", company)
	if len(effects) > 0 {
		msg += ": " + strings.Join(effects, "; ")
	}
	res := game.NewResult(true, msg, true)
	res.Actor = company
	res.Effects = effects

	if line, endEffects := gs.checkBankruptcyEnd(); line != "" {
		res.Message += " | " + line
		res.Effects = append(res.Effects, endEffects...)
	}
	return res
}

// distributeLiquidationSurplus splits a positive liquidation surplus per share
// to the shareholders. POOL (unowned) and treasury shares receive nothing; an
// indivisible remainder is dropped (tracker approximation).
func (gs *GameService) distributeLiquidationSurplus(company string, shareSize, surplus int) []string {
	if surplus <= 0 || shareSize <= 0 {
		return nil
	}
	perShare := surplus / shareSize
	if perShare == 0 {
		return []string{fmt.Sprintf("surplus $%d (%s) is too small to distribute", surplus, company)}
	}

	var effects []string
	for _, share := range gs.state.Shares {
		if share.Company != company || share.Count <= 0 {
			continue
		}
		if share.Owner == company || share.Owner == game.PoolOwner {
			continue
		}
		payment := perShare * share.Count
		if player, ok := gs.state.Players[share.Owner]; ok {
			player.AdjustCash(payment)
			effects = append(effects, fmt.Sprintf("%s +$%d liquidation surplus", player.Name, payment))
			continue
		}
		if ownerComp, ok := gs.state.Companies[share.Owner]; ok {
			ownerComp.AdjustCash(payment)
			effects = append(effects, fmt.Sprintf("%s +$%d liquidation surplus", ownerComp.Name, payment))
		}
	}
	return effects
}

// coverLiquidationDeficit makes the president pay the shortfall personally:
// cash first, then forced share sales, then bankruptcy.
func (gs *GameService) coverLiquidationDeficit(company string, deficit int) []string {
	var effects []string

	president := gs.presidentFor(company)
	if president == "" {
		return []string{fmt.Sprintf("deficit $%d could not be covered (no president or shareholders)", deficit)}
	}

	player := gs.state.Players[president]
	player.AdjustCash(-deficit)
	effects = append(effects, fmt.Sprintf("%s covers $%d deficit", president, deficit))

	if player.Cash < 0 {
		effects = append(effects, gs.forceSellHoldings(player)...)
	}
	if player.Cash < 0 {
		effects = append(effects, gs.bankruptPlayer(player)...)
	}
	return effects
}

// presidentFor returns the corporation's president, falling back to the
// largest player holder when the seat is vacant.
func (gs *GameService) presidentFor(company string) string {
	if comp, ok := gs.state.Companies[company]; ok && comp.President != "" {
		return comp.President
	}
	best, bestCount := "", 0
	for _, share := range gs.state.Shares {
		if share.Company != company || share.Count <= 0 {
			continue
		}
		if _, isPlayer := gs.state.Players[share.Owner]; !isPlayer {
			continue
		}
		if share.Count > bestCount {
			best, bestCount = share.Owner, share.Count
		}
	}
	return best
}

// forceSellHoldings sells the player's shares one at a time at the current
// market price until their negative balance is covered (or nothing is left).
func (gs *GameService) forceSellHoldings(player *entity.Player) []string {
	var effects []string

	for player.Cash < 0 {
		bestCompany, bestValue := "", 0
		for _, share := range gs.state.Shares {
			if share.Owner != player.Name || share.Count <= 0 || share.Company == player.Name {
				continue
			}
			other := gs.state.Companies[share.Company]
			if other == nil || other.Value <= 0 {
				continue
			}
			if other.Value > bestValue {
				bestCompany, bestValue = share.Company, other.Value
			}
		}
		if bestCompany == "" {
			break
		}

		gs.state.AddShares(player.Name, bestCompany, -1)
		gs.state.AddShares(game.PoolOwner, bestCompany, 1)
		player.AdjustCash(bestValue)
		effects = append(effects, fmt.Sprintf("%s forced sale: 1 %s @ $%d", player.Name, bestCompany, bestValue))
		effects = append(effects, gs.refreshCompanyHoldings(bestCompany)...)
	}
	return effects
}

// bankruptPlayer writes off a player's remaining position: shares move to the
// POOL, shorts are cancelled (no cover obligation), and the player drops out
// of the turn order.
func (gs *GameService) bankruptPlayer(player *entity.Player) []string {
	player.Cash = 0
	player.Bankrupt = true
	effects := []string{fmt.Sprintf("%s is bankrupt", player.Name)}

	counts := make(map[string]int)
	for _, share := range gs.state.Shares {
		if share.Owner == player.Name && share.Count > 0 {
			counts[share.Company] += share.Count
		}
	}
	for company, count := range counts {
		gs.state.AddShares(player.Name, company, -count)
		gs.state.AddShares(game.PoolOwner, company, count)
	}

	keptShorts := make([]entity.Share, 0, len(gs.state.Shorts))
	for _, short := range gs.state.Shorts {
		if short.Owner != player.Name {
			keptShorts = append(keptShorts, short)
		}
	}
	gs.state.Shorts = keptShorts

	newOrder := make([]string, 0, len(gs.state.TurnOrder))
	for _, name := range gs.state.TurnOrder {
		if name != player.Name {
			newOrder = append(newOrder, name)
		}
	}
	gs.state.TurnOrder = newOrder

	names := make([]string, 0, len(gs.state.Companies))
	for name := range gs.state.Companies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		effects = append(effects, gs.refreshCompanyHoldings(name)...)
	}
	return effects
}

// checkBankruptcyEnd ends the game when only one solvent player is left.
func (gs *GameService) checkBankruptcyEnd() (string, []string) {
	if gs.state.GameOver {
		return "", nil
	}
	active := 0
	for _, player := range gs.state.Players {
		if !player.Bankrupt {
			active++
		}
	}
	if active <= 1 && len(gs.state.Players) > 1 {
		return gs.finishGame("all but one player bankrupt")
	}
	return "", nil
}

// computeScores returns each player's net worth: cash + share value − short
// liability + private face value. Company-held assets count for nothing (they
// belong to the corporation, not to a player).
