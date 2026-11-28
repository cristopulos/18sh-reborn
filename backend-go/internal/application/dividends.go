// internal/application/dividends.go
//
// Dividend and revenue commands plus the payout helpers they share. Handlers
// live here to keep game_service.go navigable; dispatch stays in
// executeCommand.
package application

import (
	"fmt"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

func (gs *GameService) payDividends(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	totalAmount := getInt(params, "amount")
	isHalf := getBool(params, "isHalf")

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}

	var details []string
	var perShare int

	// Half dividends are split per the variant (1846 has its own retained
	// formula) or the stored rounding method for the other variants.
	companyShare, shareAmount := gs.splitHalfDividend(totalAmount)

	// T6: dividends are capped by the treasury. The dominant 18xx convention
	// for an unaffordable payout is a rules violation, not a silent clamp —
	// clamping would push the treasury negative and mint phantom player cash
	// (bank-loan / emergency-fund variants can layer on top later).
	if comp.Cash < totalAmount {
		return game.NewResult(false, fmt.Sprintf("%s has $%d but dividends would cost $%d", company, comp.Cash, totalAmount), false)
	}

	// Deduct total dividend amount from company
	comp.AdjustCash(-totalAmount)

	if isHalf {
		comp.AdjustCash(companyShare)
		perShare = shareAmount / comp.ShareSize
		details = append(details, fmt.Sprintf("%s keeps $%d", company, companyShare))
		details = append(details, gs.distributeDividends(company, shareAmount)...)
		res := game.NewResult(true, fmt.Sprintf("%s pays half dividends ($%d)", company, totalAmount), true)
		res.Effects = details
		// Every dividend decision moves the price; the distributed half is the
		// comparison amount (same as `revenue … half` in payRevenue).
		gs.applyDividendMovement(comp, shareAmount, res)
		return res
	}

	perShare = totalAmount / comp.ShareSize
	details = gs.distributeDividends(company, totalAmount)
	res := game.NewResult(true, fmt.Sprintf("%s pays full dividends ($%d @ $%d/share)", company, totalAmount, perShare), true)
	res.Effects = details
	// Every dividend decision moves the price (same as `revenue … dividend`).
	gs.applyDividendMovement(comp, totalAmount, res)
	return res
}

// splitHalf splits a half-dividend per the stored rounding method.
// 1817-style ("1837"/"up"): rounded UP to shareholders, DOWN to treasury.
// default: rounded DOWN to shareholders.
func splitHalf(amount int, method game.RoundingMethod) (shareholders, company int) {
	half := amount / 2
	if method == game.Rounding1837 || method == game.RoundingUp {
		return amount - half, half
	}
	return half, amount - half
}

func (gs *GameService) payRevenue(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	amount := getInt(params, "amount")
	decision := getString(params, "decision")

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}

	// Store last revenue for frontend display
	comp.LastRevenue = amount

	// 18USA: the company counts as operated once it has run an operating turn.
	comp.Operated = true

	var details []string

	switch decision {
	case "keep":
		// Company keeps all revenue, no distribution (withheld → 1 left)
		comp.AdjustCash(amount)
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (kept)", company, amount), true)
		gs.applyDividendMovement(comp, 0, res)
		return res

	case "dividend", "div", "d":
		// Full dividend - company receives revenue, then all is distributed to shareholders
		comp.AdjustCash(amount) // Company earns revenue
		perShare := amount / comp.ShareSize
		comp.AdjustCash(-amount) // Company pays out as dividend
		details = gs.distributeDividends(company, amount)
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (dividend $%d/share)", company, amount, perShare), true)
		res.Effects = details
		gs.applyDividendMovement(comp, amount, res)
		return res

	case "half", "halfdividend", "halfdiv":
		// Half dividend - split per the variant, rest distributed
		companyShare, shareAmount := gs.splitHalfDividend(amount)
		comp.AdjustCash(companyShare)
		details = append(details, fmt.Sprintf("%s keeps $%d", company, companyShare))
		details = append(details, gs.distributeDividends(company, shareAmount)...)
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (half dividend)", company, amount), true)
		res.Effects = details
		gs.applyDividendMovement(comp, shareAmount, res)
		return res

	default:
		return game.NewResult(false, fmt.Sprintf("Unknown revenue decision: %s (use keep, dividend, or half)", decision), false)
	}
}

// splitHalfDividend splits a half dividend per the variant: 1846 retains
// floor(revenue/2 / 10) × 10; all other variants use the stored rounding method.
func (gs *GameService) splitHalfDividend(amount int) (companyShare, shareAmount int) {
	if gs.rules().Market.DividendRule == game.DividendRule1846Tiers {
		return game.HalfDividend1846(amount)
	}
	return splitHalf(amount, gs.state.RoundingMethod)
}

// applyDividendMovement moves a market-active company's share price after a
// dividend decision and appends the movement to the result. The movement comes
// from the profile (18USA tiers, 1830 pay/withhold, 1846 five-tier table).
func (gs *GameService) applyDividendMovement(comp *entity.Company, payout int, res *game.Result) {
	rules := gs.rules()
	ops := rules.Ops()
	if !ops.Valid() || comp.MarketPos == game.NotOnMarket {
		return
	}
	price := comp.Value
	if rules.Market.DividendRule == game.DividendRuleUSATiers && ops.Zones(comp.MarketPos).Acquisition {
		price = game.AcquisitionPrice
	}
	newPos := rules.DividendPosition(comp.MarketPos, payout, price)
	if newPos == comp.MarketPos {
		return
	}
	oldValue := comp.Value
	gs.setMarketPos(comp, newPos)
	comp.Value = ops.Price(newPos)
	line := fmt.Sprintf("%s price $%d → $%d", comp.Name, oldValue, comp.Value)
	res.Effects = append(res.Effects, line)
}

func (gs *GameService) distributeDividends(company string, totalAmount int) []string {
	comp := gs.state.Companies[company]
	perShare := totalAmount / comp.ShareSize
	var details []string

	for _, share := range gs.state.Shares {
		if share.Company == company && share.Count > 0 {
			// Treasury shares do not receive a payout (the company keeps
			// their cut) — removes the treasury double-dip.
			if share.Owner == company {
				continue
			}
			payment := perShare * share.Count
			if line, ok := gs.payoutOwner(share.Owner, payment); ok {
				details = append(details, line)
			}
		}
	}

	// Short positions pay the per-share amount out of the shorter's pocket
	// (the direction is the reverse of holding).
	for _, sh := range gs.state.Shorts {
		if sh.Company == company && sh.Count > 0 {
			payment := -perShare * sh.Count
			if line, ok := gs.payoutOwner(sh.Owner, payment); ok {
				details = append(details, line)
			}
		}
	}
	return details
}

// payoutOwner applies a dividend payment to a player or company and returns
// a human-readable effect line.
//
// R2-G3: a bankrupt player keeps their certificates but has left the game, so
// they collect no dividends — the same filter payIncome applies to private
// income. Their shares still withhold the payout (it stays in the treasury),
// matching the real rule that a dropped player's holdings earn nothing.
func (gs *GameService) payoutOwner(owner string, payment int) (string, bool) {
	if player, exists := gs.state.Players[owner]; exists {
		if player.Bankrupt {
			return "", false
		}
		player.AdjustCash(payment)
		return formatPayment(owner, payment), true
	}
	if ownerComp, exists := gs.state.Companies[owner]; exists {
		ownerComp.AdjustCash(payment)
		return formatPayment(owner, payment), true
	}
	return "", false
}

func formatPayment(owner string, payment int) string {
	if payment >= 0 {
		return fmt.Sprintf("%s +$%d", owner, payment)
	}
	return fmt.Sprintf("%s -$%d", owner, -payment)
}
