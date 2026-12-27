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
	if gs.rules().Chartered.Enabled {
		return gs.payDividends1862(params)
	}
	company := strings.ToUpper(getString(params, "company"))
	totalAmount := getInt(params, "amount")
	isHalf := getBool(params, "isHalf")
	if totalAmount < 0 {
		return game.NewResult(false, "Dividends cannot be negative", false)
	}

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if res := gs.secondRevenueDecision(company); res != nil {
		return res
	}

	if isHalf && gs.rules().Market.NoHalfDividend {
		return game.NewResult(false, fmt.Sprintf("%s has no half dividend — use dividend or keep", gs.rules().Variant), false)
	}

	var details []string
	var perShare int

	// Half dividends are split per the variant (1846 and 18USA have their own
	// retained formulas) or the stored rounding method for the other variants.
	companyShare, shareAmount := gs.splitHalfDividend(totalAmount, comp.ShareSize)
	separate := gs.rules().Market.IPOSeparate

	// T6: dividends are capped by the treasury. The dominant 18xx convention
	// for an unaffordable payout is a rules violation, not a silent clamp —
	// clamping would push the treasury negative and mint phantom player cash
	// (bank-loan / emergency-fund variants can layer on top later).
	if comp.Cash < totalAmount {
		return game.NewResult(false, fmt.Sprintf("%s has $%d but dividends would cost $%d", company, comp.Cash, totalAmount), false)
	}
	if reserve := gs.bondInterestReserve1849(comp); comp.Cash-totalAmount < reserve {
		return game.NewResult(false, fmt.Sprintf("%s must keep $%d for its bond interest this turn", company, reserve), false)
	}

	if isHalf {
		gs.markRevenueDecision(company)
		comp.Operated = true
		comp.LastRevenue = totalAmount
		half := gs.distributeHalfDividends(company, shareAmount, true)
		// Treasury-funded dividend: the company pays the distributed part.
		// Non-separate profiles debit every share that was paid, including
		// the company's own (already credited back by distributeDividends);
		// separate-IPO profiles debit the whole distributed part (the IPO
		// portion goes to the bank; the pool cut was credited).
		if separate {
			comp.AdjustCash(-shareAmount)
		} else {
			paid := half.playerCost + half.treasuryCut
			paid = min(paid, issuedCut(shareAmount, comp.ShareSize))
			comp.AdjustCash(-paid)
		}
		perShare = shareAmount / comp.ShareSize
		details = append(details, fmt.Sprintf("%s keeps $%d", company, companyShare))
		details = append(details, half.details...)
		res := game.NewResult(true, fmt.Sprintf("%s pays half dividends ($%d)", company, totalAmount), true)
		res.Effects = details
		// Every dividend decision moves the price; the distributed half is the
		// comparison amount (same as `revenue … half` in payRevenue).
		gs.applyDividendMovement(comp, shareAmount, res)
		gs.settleShorters(res, comp, half.shorters)
		return res
	}

	perShare = totalAmount / comp.ShareSize
	full := gs.distributeDividends(company, totalAmount, true)
	if separate {
		comp.AdjustCash(-totalAmount)
	} else {
		paid := full.playerCost + full.treasuryCut
		paid = min(paid, issuedCut(totalAmount, comp.ShareSize))
		comp.AdjustCash(-paid)
	}
	details = full.details
	res := game.NewResult(true, fmt.Sprintf("%s pays full dividends ($%d @ $%d/share)", company, totalAmount, perShare), true)
	res.Effects = details
	// Paying dividends is the company's revenue decision, as in `revenue`.
	comp.Operated = true
	comp.LastRevenue = totalAmount
	gs.markRevenueDecision(company)
	// Every dividend decision moves the price (same as `revenue … dividend`).
	gs.applyDividendMovement(comp, totalAmount, res)
	gs.settleShorters(res, comp, full.shorters)
	return res
}

// issuedCut is the most a company pays on its own shares for a dividend: the
// per-share amount times the share size. Borrowed shares beyond that are paid
// by the players who sold them short. A 2-share company cannot be shorted and
// may pay an odd dollar, so its whole amount counts.
func issuedCut(amount, shareSize int) int {
	if shareSize <= 2 {
		return amount
	}
	return amount / shareSize * shareSize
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
	if gs.rules().Chartered.Enabled {
		return gs.payRevenue1862(params)
	}
	company := strings.ToUpper(getString(params, "company"))
	amount := getInt(params, "amount")
	decision := getString(params, "decision")
	if amount < 0 {
		return game.NewResult(false, "Revenue cannot be negative", false)
	}

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if res := gs.secondRevenueDecision(company); res != nil {
		return res
	}

	if (decision == "half" || decision == "halfdividend" || decision == "halfdiv") && gs.rules().Market.NoHalfDividend {
		return game.NewResult(false, fmt.Sprintf("%s has no half dividend — use dividend or keep", gs.rules().Variant), false)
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
		gs.markRevenueDecision(company)
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (kept)", company, amount), true)
		gs.applyDividendMovement(comp, 0, res)
		return res

	case "dividend", "div", "d":
		// Full dividend: the revenue enters the company cash and the holders
		// are paid out of it (bank-funded — the company nets zero plus its
		// own treasury cut, engine step/dividend.rb with :incremental
		// capitalization). For separate-IPO variants distributeDividends
		// credits only the pool cut; the IPO portion stays in the bank.
		comp.LastRevenue = amount
		comp.Operated = true
		comp.AdjustCash(amount)  // Company earns revenue
		comp.AdjustCash(-amount) // …and passes it on to the holders
		gs.markRevenueDecision(company)
		perShare := amount / comp.ShareSize
		split := gs.distributeDividends(company, amount, true)
		details = split.details
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (dividend $%d/share)", company, amount, perShare), true)
		res.Effects = details
		gs.applyDividendMovement(comp, amount, res)
		gs.settleShorters(res, comp, split.shorters)
		return res

	case "half", "halfdividend", "halfdiv":
		// Half dividend - split per the variant, rest distributed. 18USA and
		// 1846 pay treasury shares like any other holder (6.71): for 1846 the
		// treasury receives the retained amount PLUS the per-share dividend on
		// its own shares (e.g. revenue $250, 6 treasury shares: 120 + 6×13 = 198).
		rule := gs.rules().Market.DividendRule
		payTreasury := rule == game.DividendRuleUSATiers || rule == game.DividendRule1846Tiers
		companyShare, shareAmount := gs.splitHalfDividend(amount, comp.ShareSize)
		comp.LastRevenue = amount
		comp.Operated = true
		comp.AdjustCash(companyShare)
		gs.markRevenueDecision(company)
		split := gs.distributeHalfDividends(company, shareAmount, payTreasury)
		details = append(details, fmt.Sprintf("%s keeps $%d", company, companyShare))
		details = append(details, split.details...)
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (half dividend)", company, amount), true)
		res.Effects = details
		gs.applyDividendMovement(comp, shareAmount, res)
		gs.settleShorters(res, comp, split.shorters)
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
	if effects := gs.closeIfZero(comp); len(effects) > 0 {
		res.Effects = append(res.Effects, effects...)
	}
}

// dividendSplit reports what a distribution actually moved, so each caller
// debits only money that really left the declaring company.
type dividendSplit struct {
	details     []string // human-readable payout lines
	playerCost  int      // paid out to players/companies other than the declarer
	treasuryCut int      // paid back to the declarer itself (its own shares)
	shorters    []string // players who paid the bank on a short position
}

// distributeHalfDividends routes a half dividend. In 18USA a 2-share company's
// president receives the exact distributed half (12.5; 1817 6.6), not a
// rounded per-share amount.
func (gs *GameService) distributeHalfDividends(company string, totalAmount int, payTreasury bool) dividendSplit {
	comp := gs.state.Companies[company]
	exactTwo := gs.rules().Market.DividendRule == game.DividendRuleUSATiers && comp.ShareSize == 2
	return gs.distributeDividendsExact(company, totalAmount, payTreasury, exactTwo)
}

func (gs *GameService) distributeDividends(company string, totalAmount int, payTreasury bool) dividendSplit {
	return gs.distributeDividendsExact(company, totalAmount, payTreasury, false)
}

func (gs *GameService) distributeDividendsExact(company string, totalAmount int, payTreasury, exactTwo bool) dividendSplit {
	comp := gs.state.Companies[company]
	perShare := totalAmount / comp.ShareSize
	separate := gs.rules().Market.IPOSeparate
	split := dividendSplit{}
	remainder := 0
	if exactTwo {
		remainder = totalAmount - perShare*comp.ShareSize
	}
	// The extra dollars of an exact 2-share half belong to the president.
	remainderOwner := comp.President
	if remainder > 0 && remainderOwner == "" {
		for _, share := range gs.state.Shares {
			if share.Company == company && share.Count > 0 && share.Owner != game.PoolOwner {
				remainderOwner = share.Owner
				break
			}
		}
	}

	for _, share := range gs.state.Shares {
		if share.Company != company || share.Count <= 0 {
			continue
		}
		if separate {
			// 1830/1889: IPO shares pay nothing; bank-pool shares pay the
			// corporation's treasury.
			switch share.Owner {
			case company:
				continue
			case game.PoolOwner:
				payment := perShare * share.Count
				comp.AdjustCash(payment)
				split.details = append(split.details, formatPayment(company, payment))
				split.treasuryCut += payment
				continue
			}
		} else {
			// F2 (audit 2026-11-29): treasury shares are paid to the company
			// itself (incremental capitalization: the corporation is a payee,
			// engine step/dividend.rb#dividends_for_entity) — not a double-dip:
			// the caller debits every share paid, including these, and caps the
			// debit at the declared dividend so borrowed shares are not paid
			// twice. 18USA and 1846 pay treasury shares on a half dividend too
			// (1846 6.71: retained + per-share cut for treasury shares).
			if share.Owner == company && !payTreasury {
				continue
			}
		}
		payment := perShare * share.Count
		if remainder > 0 && share.Owner == remainderOwner {
			if line, ok := gs.payoutOwner(share.Owner, payment+remainder); ok {
				split.details = append(split.details, line)
				if share.Owner == company {
					split.treasuryCut += payment + remainder
				} else {
					split.playerCost += payment + remainder
				}
				remainder = 0
				continue
			}
		}
		if line, ok := gs.payoutOwner(share.Owner, payment); ok {
			split.details = append(split.details, line)
			if share.Owner == company {
				split.treasuryCut += payment
			} else {
				split.playerCost += payment
			}
		}
	}
	// If no share record could receive the exact 2-share remainder (no share
	// held by the president, or the holder could not be paid), keep it in the
	// treasury; never drop a dollar.
	if remainder > 0 {
		comp.AdjustCash(remainder)
		split.details = append(split.details, formatPayment(company, remainder))
		split.treasuryCut += remainder
	}

	// Short positions pay the per-share amount to the BANK (§12.5).
	for _, sh := range gs.state.Shorts {
		if sh.Company == company && sh.Count > 0 {
			if line, ok := gs.payoutOwner(sh.Owner, -perShare*sh.Count); ok {
				split.details = append(split.details, line)
				split.shorters = append(split.shorters, sh.Owner)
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
