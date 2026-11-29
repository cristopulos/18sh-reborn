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

	// Half dividends are split per the variant (1846 and 18USA have their own
	// retained formulas) or the stored rounding method for the other variants.
	companyShare, shareAmount := gs.splitHalfDividend(totalAmount, comp.ShareSize)

	// T6: dividends are capped by the treasury. The dominant 18xx convention
	// for an unaffordable payout is a rules violation, not a silent clamp —
	// clamping would push the treasury negative and mint phantom player cash
	// (bank-loan / emergency-fund variants can layer on top later).
	if comp.Cash < totalAmount {
		return game.NewResult(false, fmt.Sprintf("%s has $%d but dividends would cost $%d", company, comp.Cash, totalAmount), false)
	}

	if isHalf {
		half := gs.distributeDividends(company, shareAmount, true)
		// F2: the company funds only what leaves it — the kept half and any
		// unissued/treasury cut stay in the treasury; short collections land
		// in the company cash (they are the offsetting side of the payout).
		comp.AdjustCash(-half.playerCost)
		if half.collected != 0 {
			comp.AdjustCash(half.collected)
		}
		perShare = shareAmount / comp.ShareSize
		details = append(details, fmt.Sprintf("%s keeps $%d", company, companyShare))
		details = append(details, half.details...)
		res := game.NewResult(true, fmt.Sprintf("%s pays half dividends ($%d)", company, totalAmount), true)
		res.Effects = details
		// Every dividend decision moves the price; the distributed half is the
		// comparison amount (same as `revenue … half` in payRevenue).
		gs.applyDividendMovement(comp, shareAmount, res)
		return res
	}

	perShare = totalAmount / comp.ShareSize
	full := gs.distributeDividends(company, totalAmount, true)
	comp.AdjustCash(-full.playerCost)
	if full.collected != 0 {
		comp.AdjustCash(full.collected)
	}
	details = full.details
	res := game.NewResult(true, fmt.Sprintf("%s pays full dividends ($%d @ $%d/share)", company, totalAmount, perShare), true)
	res.Effects = details
	// Every dividend decision moves the price (same as `revenue … dividend`).
	gs.applyDividendMovement(comp, totalAmount, res)
	return res
}

// splitHalf splits a half-dividend per the stored rounding method for the
// variants without an explicit dividend rule (1846 and 18USA bypass this).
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

	// F7 (audit 2026-11-29): validate the decision before touching any
	// company field — a rejected `revenue` used to leave LastRevenue/Operated
	// set (which also opened the shorting gate on an unoperated company).

	var details []string

	switch decision {
	case "keep":
		// Company keeps all revenue, no distribution (withheld → 1 left)
		comp.LastRevenue = amount
		comp.Operated = true
		comp.AdjustCash(amount)
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (kept)", company, amount), true)
		gs.applyDividendMovement(comp, 0, res)
		return res

	case "dividend", "div", "d":
		// Full dividend: the revenue enters the company cash and the holders
		// are paid out of it (bank-funded — the company nets zero plus its
		// own treasury cut and any short collections, engine step/dividend.rb
		// with :incremental capitalization).
		comp.LastRevenue = amount
		comp.Operated = true
		comp.AdjustCash(amount)  // Company earns revenue
		comp.AdjustCash(-amount) // …and passes it on to the holders
		perShare := amount / comp.ShareSize
		split := gs.distributeDividends(company, amount, true)
		if split.collected != 0 {
			comp.AdjustCash(split.collected)
		}
		details = split.details
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (dividend $%d/share)", company, amount, perShare), true)
		res.Effects = details
		gs.applyDividendMovement(comp, amount, res)
		return res

	case "half", "halfdividend", "halfdiv":
		// Half dividend - split per the variant, rest distributed. The
		// retained formula (1846/18USA: floor(revenue/2/size)×size, exact half
		// for 2-share corporations) IS the total company retention, so the
		// treasury cut is not paid separately.
		companyShare, shareAmount := gs.splitHalfDividend(amount, comp.ShareSize)
		comp.LastRevenue = amount
		comp.Operated = true
		comp.AdjustCash(companyShare)
		split := gs.distributeDividends(company, shareAmount, false)
		if split.collected != 0 {
			comp.AdjustCash(split.collected)
		}
		details = append(details, fmt.Sprintf("%s keeps $%d", company, companyShare))
		details = append(details, split.details...)
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (half dividend)", company, amount), true)
		res.Effects = details
		gs.applyDividendMovement(comp, shareAmount, res)
		return res

	default:
		return game.NewResult(false, fmt.Sprintf("Unknown revenue decision: %s (use keep, dividend, or half)", decision), false)
	}
}

// splitHalfDividend splits a half dividend per the variant:
//   - 1846 retains floor(revenue/2 / 10) × 10;
//   - 18USA retains floor(revenue/2 / shareSize) × shareSize (the engine's
//     HalfPay rule), with the exact-half override for 2-share corporations;
//   - every other variant uses the stored rounding method.
func (gs *GameService) splitHalfDividend(amount, shareSize int) (companyShare, shareAmount int) {
	switch gs.rules().Market.DividendRule {
	case game.DividendRule1846Tiers:
		return game.HalfDividend1846(amount)
	case game.DividendRuleUSATiers:
		return game.HalfDividendUSA(amount, shareSize)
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

// dividendSplit reports what a distribution actually moved, so each caller
// debits only money that really left the declaring company.
type dividendSplit struct {
	details     []string // human-readable payout lines
	playerCost  int      // paid out to players/companies other than the declarer
	treasuryCut int      // paid back to the declarer itself (its own shares)
	collected   int      // short-position payments received from shorters
}

func (gs *GameService) distributeDividends(company string, totalAmount int, payTreasury bool) dividendSplit {
	comp := gs.state.Companies[company]
	perShare := totalAmount / comp.ShareSize
	split := dividendSplit{}

	for _, share := range gs.state.Shares {
		if share.Company != company || share.Count <= 0 {
			continue
		}
		// F2 (audit 2026-11-29): treasury shares are paid to the company
		// itself (incremental capitalization: the corporation is a payee,
		// engine step/dividend.rb#dividends_for_entity) — not a double-dip,
		// because the caller debits only what actually leaves the company.
		// The 1846 half-pay retained formula replaces this cut (`payTreasury`
		// false): retention there is floor(revenue/2/size)×size, not the
		// treasury share count.
		if share.Owner == company && !payTreasury {
			continue
		}
		payment := perShare * share.Count
		if line, ok := gs.payoutOwner(share.Owner, payment); ok {
			split.details = append(split.details, line)
			if share.Owner == company {
				split.treasuryCut += payment
			} else {
				split.playerCost += payment
			}
		}
	}

	// Short positions pay the per-share amount out of the shorter's pocket
	// (the direction is the reverse of holding); the declaring company
	// receives the collections instead of the money vanishing.
	for _, sh := range gs.state.Shorts {
		if sh.Company == company && sh.Count > 0 {
			payment := -perShare * sh.Count
			if line, ok := gs.payoutOwner(sh.Owner, payment); ok {
				split.details = append(split.details, line)
				split.collected += -payment
			}
		}
	}
	return split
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
