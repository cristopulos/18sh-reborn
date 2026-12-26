// internal/application/liquidation.go
//
// 18USA liquidation & acquisition, recorded directly. Handlers live here to
// keep game_service.go navigable; dispatch stays in executeCommand.
//
// The Acquisition Round (AR) was removed from the app on 2026-11-28: the table
// plays the acquisition round physically and the operator records each result
// with `acquire`, `liquidate`, `red` / `unred`. There is no AR round type in the
// round flow and no `next AR` transition.
//
// Rules model (source: tobymao/18xx g_1817 machinery inherited by g_18_usa):
//
//   - RED is derived from reaching 0l and is sticky: only a forced liquidation
//     (interest failure, bankruptcy, the `<CO> red` override) can put a token on
//     0l — ordinary price movement (sales, loan draws, pool drops) stops at 0a.
//     Moving back off 0l does NOT clear RED. Only the liquidation reset or an
//     explicit tracker `unred` clears the marker.
//   - Modelable triggers: interest that cannot be paid even after taking the
//     maximum loans (T2), president bankruptcy (T4), and the manual `red`
//     override. Trainless and missing-station triggers (T1/T3) cannot fire in
//     this tracker; the manual marker covers other table mechanics.
//   - A liquidation/acquisition settles the whole corporation when recorded:
//     cash → pot (0l) or buyer (0a), loans → pot (0l) or buyer (0a), privates
//     transferred/closed, and a player-only final dividend paid from the
//     debt-free remainder (0l) or the bid (0a).
//
// Documented simplifications (see Agents/2026-11-28-liquidation-acquisition-
// spec/spec.md R6):
//
//  1. No trains → trainless liquidation cannot fire; only T2/T4 produce RED.
//  2. No station markers → token obligations are skipped.
//  3. No map/tokens/trains → only cash, loans and private companies move.
//  4. The auction is operator-recorded, not simulated: one command records
//     the winning bid (and, for acquisition, the designated buyer). This is
//     the same free-form choice as merger.go.
//  5. Whole-corporation sale only; no piecemeal asset auction.
//  6. A company without a president (bankruptcy) has nobody to charge: loans
//     its pot cannot repay simply return to the bank (§14.2.1).
//  7. Final dividend pays players only, floor per share; POOL, treasury and
//     corporate cross-holdings receive nothing and the remainder is dropped.
//  8. Players short in the target pay the same per-share amount to the bank
//     and return their shorts.
//  9. Corporate privates transfer to a named acquirer; on the bank path they
//     close with the shell.
//  10. Normal market movement stops at 0a; only the forced path (interest
//     failure, bankruptcy, the manual red marker) puts a token on 0l. The
//     manual red/unred marker is a tracker-only override.
//  11. Interest auto-draws loans before giving up (T2).
//  12. Acquired loans above the buyer's cap are auto-repaid only while the
//     buyer has cash; any remainder stays and drops the price 2 each
//     (deviation from the engine's unconditional auto-repay).
//  13. The reset keeps the corporation record as LIQUIDATED and unparred
//     (MarketPos/Par/Value cleared) so a re-float must re-par.
//  14. LoansTaken counts drawn loans: transfers do not change it, repayment
//     does.
//  15. Bids are $10 multiples with a $10 floor in 0a/0l; remainders are
//     dropped.
//
// Out of scope: the 18USA shared loan pool is modelled as 70/76 loans
// (LoanPoolSmall/Large) while the engine prints 70 for every roster size. The
// inconsistency is documented and does not affect the waterfall order.
package application

import (
	"fmt"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// requireLiquidationVariant gates liquidation/acquisition commands on an
// 18USA-style profile. The Acquisition Round no longer exists in the tracker
// (user decision 2026-11-28): acquisition rounds are played physically at the
// table and the resulting acquisition/liquidation is recorded directly here.
func (gs *GameService) requireLiquidationVariant() *game.Result {
	if !gs.rules().LiquidationEnabled {
		return game.NewResult(false, "Liquidation and acquisition are only available in 18USA", false)
	}
	return nil
}

// markCompanyRed is the tracker's manual liquidation override: some table
// mechanics can force liquidation without the modelable interest/bankruptcy
// triggers. It sets exactly the marker the forced 0l path sets, so a later
// recorded `liquidate` processes the company unchanged.
func (gs *GameService) markCompanyRed(params map[string]interface{}) *game.Result {
	if !gs.rules().LiquidationEnabled {
		return game.NewResult(false, "RED/liquidation is only available in 18USA", false)
	}
	company := strings.ToUpper(getString(params, "company"))
	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is already liquidated", company), false)
	}
	if comp.Status == game.CompanyStatusRed {
		res := game.NewResult(true, fmt.Sprintf("%s is already marked RED", company), false)
		res.Actor = company
		return res
	}
	// The token goes to the liquidation space now, just like the forced path
	// for unpaid interest; syncCompanyStatus derives RED from the token.
	effects := gs.forceLiquidation(comp)
	comp.Status = game.CompanyStatusRed
	res := game.NewResult(true, fmt.Sprintf("%s marked RED", company), true)
	res.Actor = company
	res.Effects = append(effects, "liquidation pending — record it directly with `<CO> liquidate <bid> [<buyer>]`")
	return res
}

// clearCompanyRed removes a manually-set RED marker before the Acquisition
// Round resolves it. Liquidated shells cannot be un-red.
func (gs *GameService) clearCompanyRed(params map[string]interface{}) *game.Result {
	if !gs.rules().LiquidationEnabled {
		return game.NewResult(false, "RED/liquidation is only available in 18USA", false)
	}
	company := strings.ToUpper(getString(params, "company"))
	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is already liquidated — RED cannot be cleared", company), false)
	}
	// F9 (audit 2026-11-29): a RED marker derived from the token sitting on
	// the 0l close cell is not a manual mark — clearing it would revive the
	// corporation on the liquidation cell without ever being settled.
	if comp.MarketPos == 0 {
		return game.NewResult(false, fmt.Sprintf("%s token is on 0l — settle the liquidation instead of clearing RED", company), false)
	}
	if comp.Status != game.CompanyStatusRed {
		res := game.NewResult(true, fmt.Sprintf("%s is not marked RED", company), false)
		res.Actor = company
		return res
	}
	comp.Status = ""
	// One statement of the fact: the main says the marker is gone.
	res := game.NewResult(true, fmt.Sprintf("%s RED marker cleared", company), true)
	res.Actor = company
	return res
}

// liquidateCompany settles a 0l corporation, recorded directly.
//
// pot = treasury + winning bid; loans (×$100) are paid from the pot first, then
// the remainder is paid to the players as a final dividend. If loans exceed the
// pot the president personally covers the difference (cash → forced sales →
// bankruptcy). A named acquirer pays the bid and receives the corporate
// privates; otherwise the privates close with the shell.
func (gs *GameService) liquidateCompany(params map[string]interface{}) *game.Result {
	if gate := gs.requireLiquidationVariant(); gate != nil {
		return gate
	}

	company := strings.ToUpper(getString(params, "company"))
	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is already liquidated", company), false)
	}
	ops := gs.rules().Ops()
	onLiquidationCell := ops.Valid() && comp.MarketPos != game.NotOnMarket && ops.Zones(comp.MarketPos).Close
	manualRed := comp.Status == game.CompanyStatusRed
	if !onLiquidationCell && !manualRed {
		return game.NewResult(false, fmt.Sprintf("%s is not in liquidation (its token must be on 0l or the company must be marked RED)", company), false)
	}
	if !comp.Floated && !manualRed {
		return game.NewResult(false, fmt.Sprintf("%s is not a floated corporation", company), false)
	}

	bid := getInt(params, "bid")
	if !validAcquisitionBid(bid, true) {
		return game.NewResult(false, fmt.Sprintf("Bid must be $0 or a multiple of $10 (got $%d)", bid), false)
	}

	acquirerName := strings.ToUpper(getString(params, "acquirer"))
	var acquirer *entity.Company
	if acquirerName != "" {
		var errMsg string
		acquirer, errMsg = gs.validateAcquirer(company, acquirerName)
		if errMsg != "" {
			return game.NewResult(false, errMsg, false)
		}
		if bid < 10 {
			return game.NewResult(false, "An acquiring corporation must bid at least $10", false)
		}
		if bid > acquirer.Cash+gs.availableLoanCash(acquirer) {
			return game.NewResult(false, fmt.Sprintf("%s cannot afford a $%d bid (cash $%d + available loans $%d)",
				acquirer.Name, bid, acquirer.Cash, gs.availableLoanCash(acquirer)), false)
		}
	}

	var effects []string

	// Pot = corporation treasury + winning bid; the loan debt is settled from
	// it. The bid was paid to the bank by the acquirer (if any), so the bank
	// re-emits it to the president/shareholders.
	pot := comp.Cash + bid
	debt := comp.Loans * game.LoanValue
	if comp.Cash != 0 || bid != 0 {
		effects = append(effects, fmt.Sprintf("Liquidation pot $%d (treasury $%d + bid $%d)", pot, comp.Cash, bid))
	}
	comp.Cash = 0
	comp.InterestDue = 0
	if comp.Loans > 0 {
		gs.state.LoansTaken -= comp.Loans
		if gs.state.LoansTaken < 0 {
			gs.state.LoansTaken = 0
		}
		effects = append(effects, fmt.Sprintf("%s loans $%d settled from the pot", company, debt))
		comp.Loans = 0
		gs.state.RefreshLoanState()
	}

	if acquirer != nil {
		effects = append(effects, gs.payBidWithLoans(acquirer, bid)...)
		effects = append(effects, gs.transferPrivates(company, acquirer.Name)...)
	} else {
		// F6 (audit 2026-11-29): a bid-only liquidation has no buyer-side
		// bookkeeping — the bid was never debited from anyone, so the pot
		// money is external. The spec requires the warning to be logged so
		// the operator knows nothing was paid in.
		if bid > 0 {
			effects = append(effects, fmt.Sprintf("WARNING: $%d bid recorded without an acquirer — no buyer-side payment was debited", bid))
		}
		effects = append(effects, gs.closePrivates(company)...)
	}

	president := comp.President
	var shorters []string
	if debt > pot {
		effects = append(effects, gs.coverLiquidationDeficit(comp, debt-pot, false)...)
	} else {
		var settled []string
		settled, shorters = gs.payFinalDividend(company, pot-debt)
		effects = append(effects, settled...)
	}

	gs.state.Takeovers = append(gs.state.Takeovers, game.Takeover{Company: company, By: acquirerName})
	effects = append(effects, gs.resetCorporation(company)...)
	effects = append(effects, gs.resolveCashCrises(president, shorters)...)

	res := game.NewResult(true, fmt.Sprintf("%s liquidated", company), true)
	res.Actor = company
	res.Effects = effects

	if line, endEffects := gs.checkBankruptcyEnd(); line != "" {
		res.Effects = append(res.Effects, line)
		res.Effects = append(res.Effects, endEffects...)
	}
	return res
}

// acquireCompany records an acquisition (formerly the Acquisition Round's 0a
// transfer) directly: cash, private companies and loans move to the buyer, the
// buyer pays the bid to the bank (drawing loans if needed), unpaid acquired
// loans drop the buyer's price 2 columns each, and the bid is paid to the
// target's players as the final dividend.
//
// The `friendly` modifier (§14.2.3 friendly sale, user request 2026-11-29)
// changes two things: the minimum bid becomes the MARKET VALUE (share price ×
// share size), and the target's treasury shares are compensated by the bank
// before the treasury (cash + compensation) transfers to the buyer.
//
// The token's area decides which sale applies (§14.2): gray companies are
// acquired, white ones only change hands in a friendly sale, and red ones are
// liquidated.
func (gs *GameService) acquireCompany(params map[string]interface{}) *game.Result {
	if gate := gs.requireLiquidationVariant(); gate != nil {
		return gate
	}

	company := strings.ToUpper(getString(params, "company"))
	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is already liquidated", company), false)
	}
	if !comp.Floated {
		return game.NewResult(false, fmt.Sprintf("%s is not a floated corporation", company), false)
	}

	acquirerName := strings.ToUpper(getString(params, "acquirer"))
	acquirer, errMsg := gs.validateAcquirer(company, acquirerName)
	if errMsg != "" {
		return game.NewResult(false, errMsg, false)
	}

	bid := getInt(params, "bid")
	friendly := getBool(params, "friendly")
	repayCount, hasRepay := 0, false
	if _, ok := params["repay"]; ok {
		hasRepay = true
		repayCount = getInt(params, "repay")
	}

	zones := gs.rules().Ops().Zones(comp.MarketPos)
	switch {
	case comp.Status == game.CompanyStatusRed || zones.Close:
		return game.NewResult(false, fmt.Sprintf("%s is in liquidation (use: %s liquidate <bid> [<buyer>])", company, company), false)
	case zones.Acquisition && friendly:
		return game.NewResult(false, fmt.Sprintf("%s is in the acquisition area — friendly sales are for companies outside it (drop `friendly`)", company), false)
	case !zones.Acquisition && !friendly:
		return game.NewResult(false, fmt.Sprintf("%s is not in the acquisition area — only a friendly sale is possible (use: %s acquire %s <bid> friendly, minimum $%d)",
			company, company, acquirerName, comp.Value*comp.ShareSize), false)
	}

	// §14.2.3 friendly sale: the minimum bid is the MARKET VALUE — current
	// share price × share size. Plain acquisitions keep the $10 floor.
	if friendly {
		minimum := comp.Value * comp.ShareSize
		if bid < minimum {
			return game.NewResult(false, fmt.Sprintf("Friendly sale: the minimum bid is the market value $%d × %d shares = $%d (got $%d)",
				comp.Value, comp.ShareSize, minimum, bid), false)
		}
	}
	if !validAcquisitionBid(bid, false) {
		return game.NewResult(false, fmt.Sprintf("Bid must be at least $10 and a multiple of $10 (got $%d)", bid), false)
	}

	var effects []string
	compensation := 0

	// §14.2.3 friendly sale: the target's treasury shares move to the open
	// market and the BANK compensates the company for each — the compensation
	// lands in the treasury and flows to the buyer with it. A plain
	// acquisition moves treasury shares uncompensated (§14.2.2).
	if friendly {
		if treasury := gs.state.GetSharesHeld(company, company); treasury > 0 {
			compensation = treasury * comp.Value
			effects = append(effects, fmt.Sprintf("%s receives $%d from the bank for %d treasury share%s moved to the open market (friendly sale)",
				company, compensation, treasury, plural(treasury, "", "s")))
		}
	}

	// Buying power: cash + available loans + target cash − target loan payoff.
	// 18USA also adds one loan's worth when the target owns P15 (Western Land
	// Grant): the private transfers to the buyer and raises its loan cap.
	// The friendly-sale treasury-share compensation also counts (§14.2.3), but
	// is only credited once the bid is known to be affordable.
	maxBid := acquirer.Cash + gs.availableLoanCash(acquirer) + comp.Cash + compensation - comp.Loans*game.LoanValue +
		gs.privateLoanBonus(company)
	if bid > maxBid {
		return game.NewResult(false, fmt.Sprintf("%s cannot afford a $%d bid (buying power $%d)", acquirer.Name, bid, maxBid), false)
	}

	// Validate an explicit `repay N` before anything changes: it must not
	// exceed the acquired loans (less any automatic excess repayment) and the
	// buyer must have the cash after paying the bid.
	if hasRepay {
		if repayCount < 0 {
			return game.NewResult(false, "Repayment count cannot be negative", false)
		}
		if repayCount > comp.Loans {
			return game.NewResult(false, fmt.Sprintf("%s can repay at most %d acquired %s (got %d)",
				acquirer.Name, comp.Loans, plural(comp.Loans, "loan", "loans"), repayCount), false)
		}
		maxLoans := gs.state.MaxLoansFor(acquirer.Name)
		if id := gs.rules().LoanPrivateID; id != "" {
			if private := gs.state.GetPrivate(id); private != nil && private.Owner == company {
				maxLoans++
			}
		}
		cash := acquirer.Cash + comp.Cash + compensation
		loans := acquirer.Loans + comp.Loans
		loansTaken := gs.state.LoansTaken
		for cash < bid && loans < maxLoans && loansTaken < gs.state.LoanPoolSize() {
			cash += game.LoanValue
			loans++
			loansTaken++
		}
		cash -= bid
		auto := 0
		for loans > maxLoans && cash >= game.LoanValue {
			cash -= game.LoanValue
			loans--
			loansTaken--
			auto++
		}
		maxRepay := comp.Loans - min(auto, comp.Loans)
		if repayCount > maxRepay {
			return game.NewResult(false, fmt.Sprintf("%s can repay at most %d acquired %s after the mandatory excess repayment (got %d)",
				acquirer.Name, maxRepay, plural(maxRepay, "loan", "loans"), repayCount), false)
		}
		if cost := repayCount * game.LoanValue; cash < cost {
			return game.NewResult(false, fmt.Sprintf("%s needs $%d to repay %d acquired %s (has $%d after the bid)",
				acquirer.Name, cost, repayCount, plural(repayCount, "loan", "loans"), cash), false)
		}
	}

	// 1. Assets to the buyer.
	comp.AdjustCash(compensation)
	if comp.Cash != 0 {
		acquirer.AdjustCash(comp.Cash)
		effects = append(effects, fmt.Sprintf("%s treasury $%d → %s", company, comp.Cash, acquirer.Name))
		comp.Cash = 0
	}
	effects = append(effects, gs.transferPrivates(company, acquirer.Name)...)
	moved := comp.Loans
	if moved > 0 {
		acquirer.Loans += moved
		comp.Loans = 0
		comp.InterestDue = 0
		effects = append(effects, fmt.Sprintf("%d %s transferred to %s (loan pool unchanged)", moved, plural(moved, "loan", "loans"), acquirer.Name))
	}

	// 2. Pay the bid, drawing mandatory loans while the buyer's cash is short.
	effects = append(effects, gs.payBidWithLoans(acquirer, bid)...)

	// 3. Repay acquired loans above the cap while cash allows (no price move).
	repaid := 0
	for acquirer.Loans > gs.state.MaxLoansFor(acquirer.Name) && acquirer.Cash >= game.LoanValue {
		acquirer.Cash -= game.LoanValue
		acquirer.Loans--
		gs.state.LoansTaken--
		repaid++
	}
	if repaid > 0 {
		effects = append(effects, fmt.Sprintf("%s repays %d excess %s", acquirer.Name, repaid, plural(repaid, "loan", "loans")))
		gs.state.RefreshLoanState()
	}

	// 3b. Optional immediate repayment of acquired loans (`repay N`, §14.2.2).
	if hasRepay && repayCount > 0 {
		cost := repayCount * game.LoanValue
		acquirer.AdjustCash(-cost)
		acquirer.Loans -= repayCount
		gs.state.LoansTaken -= repayCount
		repaid += repayCount
		effects = append(effects, fmt.Sprintf("%s repays %d acquired %s (-$%d)",
			acquirer.Name, repayCount, plural(repayCount, "loan", "loans"), cost))
		gs.state.RefreshLoanState()
	}

	// 4. Every still-unpaid acquired loan drops the buyer's price 2 columns.
	unpaid := moved - repaid
	if unpaid < 0 {
		unpaid = 0
	}
	if unpaid > 0 {
		if line, moved := gs.moveMarketPrice(acquirer, -2*unpaid); moved {
			effects = append(effects, fmt.Sprintf("%d unpaid acquired %s | %s", unpaid, plural(unpaid, "loan", "loans"), line))
		} else {
			effects = append(effects, fmt.Sprintf("%d unpaid acquired %s (no price movement)", unpaid, plural(unpaid, "loan", "loans")))
		}
	}

	// 5. Shareholders and shorts settle on the bid.
	president := comp.President
	settled, shorters := gs.payFinalDividend(company, bid)
	effects = append(effects, settled...)

	// 6. Reset the target shell.
	gs.state.Takeovers = append(gs.state.Takeovers, game.Takeover{Company: company, By: acquirer.Name})
	effects = append(effects, gs.resetCorporation(company)...)
	effects = append(effects, gs.resolveCashCrises(president, shorters)...)

	res := game.NewResult(true, fmt.Sprintf("%s acquired by %s for $%d", company, acquirer.Name, bid), true)
	res.Actor = acquirer.Name
	res.Effects = effects

	if line, endEffects := gs.checkBankruptcyEnd(); line != "" {
		res.Effects = append(res.Effects, line)
		res.Effects = append(res.Effects, endEffects...)
	}
	return res
}

// validAcquisitionBid enforces the 0a/0l bid rules: multiples of $10 with a $10
// floor; liquidation additionally allows $0 for the all-passed bank sale.
func validAcquisitionBid(bid int, allowZero bool) bool {
	if bid == 0 {
		return allowZero
	}
	return bid >= 10 && bid%10 == 0
}

// validateAcquirer checks that name is a legal buyer for the target: it must
// exist, be floated, differ from the target, and not itself sit in 0a or 0l.
func (gs *GameService) validateAcquirer(target, name string) (*entity.Company, string) {
	if name == "" {
		return nil, "An acquiring corporation is required (use: acquire <acquirer> <bid>)"
	}
	if name == target {
		return nil, "A corporation cannot acquire itself"
	}
	acquirer, exists := gs.state.Companies[name]
	if !exists {
		return nil, fmt.Sprintf("Company %s not found", name)
	}
	if acquirer.Status == game.CompanyStatusLiquidated {
		return nil, fmt.Sprintf("%s is liquidated", name)
	}
	if !acquirer.Floated {
		return nil, fmt.Sprintf("%s is not a floated corporation", name)
	}
	ops := gs.rules().Ops()
	if ops.Valid() && acquirer.MarketPos != game.NotOnMarket {
		zones := ops.Zones(acquirer.MarketPos)
		if zones.Close || zones.Acquisition {
			return nil, fmt.Sprintf("%s cannot acquire while its own token is in 0a/0l", name)
		}
	}
	return acquirer, ""
}

// privateLoanBonus returns $100 when the corporation owns the profile's
// loan-granting private (P15), matching the extra loan of buying power the
// engine grants an acquirer that inherits it.
func (gs *GameService) privateLoanBonus(company string) int {
	id := gs.rules().LoanPrivateID
	if id == "" {
		return 0
	}
	if private := gs.state.GetPrivate(id); private != nil && private.Owner == company {
		return game.LoanValue
	}
	return 0
}

// availableLoanCash returns the cash a corporation can still raise from the
// shared loan pool (remaining per-company cap × $100, bounded by the pool).
func (gs *GameService) availableLoanCash(comp *entity.Company) int {
	if comp == nil {
		return 0
	}
	byCap := gs.state.MaxLoansFor(comp.Name) - comp.Loans
	byPool := gs.state.LoanPoolSize() - gs.state.LoansTaken
	if byCap > byPool {
		byCap = byPool
	}
	if byCap < 0 {
		byCap = 0
	}
	return byCap * game.LoanValue
}

// drawLoanInternal issues one loan without a command result: +$100, price 2
// left, bounded by the per-company cap and the shared pool.
func (gs *GameService) drawLoanInternal(comp *entity.Company, reason string) (string, bool) {
	if comp == nil || comp.Loans >= gs.state.MaxLoansFor(comp.Name) || gs.state.LoansTaken >= gs.state.LoanPoolSize() {
		return "", false
	}
	// Interest accrues immediately at the operating round's frozen rate: the
	// draw raises the loan count but never the rate charged for the current
	// payment, and the new bracket only applies from the next OR start
	// (g_1817 @interest_fixed; R7). The rate is read before the draw so the
	// legacy fallback also prices the pre-draw bracket.
	rate := gs.state.FrozenInterestRate()
	comp.Loans++
	gs.state.LoansTaken++
	comp.AdjustCash(game.LoanValue)
	// Only a loan drawn during an operating round owes interest for it.
	if gs.state.Round == game.RoundOR {
		comp.InterestDue += rate
	}
	gs.noteLoanTaken(comp.Name)
	// Keep the broadcast block correct for mid-command draws (interest
	// auto-loans, acquisition bids) before the Execute choke point runs.
	gs.state.RefreshLoanState()
	line := fmt.Sprintf("%s takes 1 loan (+$100, %s)", comp.Name, reason)
	if move, moved := gs.moveMarketPrice(comp, -2); moved {
		line += " | " + move
	}
	return line, true
}

// payBidWithLoans draws mandatory loans until the buyer can pay bid, then pays
// the bank. Validation guarantees the loan capacity exists.
func (gs *GameService) payBidWithLoans(comp *entity.Company, bid int) []string {
	var effects []string
	for comp.Cash < bid {
		line, ok := gs.drawLoanInternal(comp, "to pay the acquisition bid")
		if !ok {
			break
		}
		effects = append(effects, line)
	}
	comp.Cash -= bid
	if bid > 0 {
		effects = append(effects, fmt.Sprintf("%s pays $%d to the bank", comp.Name, bid))
	}
	return effects
}

// transferPrivates moves every corporate-owned private from one corporation to
// another (acquisition, or a liquidation won by a buyer).
func (gs *GameService) transferPrivates(from, to string) []string {
	var effects []string
	for _, private := range gs.state.Privates {
		if private.Owner != from {
			continue
		}
		private.Owner = to
		effects = append(effects, fmt.Sprintf("Private %s → %s", private.Name, to))
	}
	return effects
}

// closePrivates closes every private owned by a corporation (bank liquidation
// path: the engine's reset closes them). The record keeps its owner for display
// and is marked Closed so it cannot be bought again.
func (gs *GameService) closePrivates(company string) []string {
	var effects []string
	for _, private := range gs.state.Privates {
		if private.Owner != company {
			continue
		}
		if gs.closePrivate(private) {
			effects = append(effects, fmt.Sprintf("Private %s closes", private.Name))
		}
	}
	return effects
}

// payFinalDividend splits cash per share and pays PLAYERS only (floor
// division, remainder dropped). POOL, treasury and corporate cross-holdings
// receive nothing; bankrupt players have left the game and collect nothing.
// Players short in the company pay the per-share amount to the bank and are
// returned as shorters so the caller can resolve any Cash Crisis.
func (gs *GameService) payFinalDividend(company string, cash int) (effects, shorters []string) {
	comp := gs.state.Companies[company]
	if comp == nil || cash <= 0 || comp.ShareSize <= 0 {
		return nil, nil
	}
	perShare := cash / comp.ShareSize
	if perShare == 0 {
		return []string{fmt.Sprintf("final dividend $%d (%s) is too small to distribute", cash, company)}, nil
	}

	for _, share := range gs.state.Shares {
		if share.Company != company || share.Count <= 0 {
			continue
		}
		player, isPlayer := gs.state.Players[share.Owner]
		if !isPlayer || player.Bankrupt {
			continue
		}
		payment := perShare * share.Count
		player.AdjustCash(payment)
		effects = append(effects, fmt.Sprintf("%s +$%d final dividend", player.Name, payment))
	}
	for _, short := range gs.state.Shorts {
		player, isPlayer := gs.state.Players[short.Owner]
		if short.Company != company || short.Count <= 0 || !isPlayer || player.Bankrupt {
			continue
		}
		payment := perShare * short.Count
		player.AdjustCash(-payment)
		shorters = append(shorters, player.Name)
		effects = append(effects, fmt.Sprintf("%s -$%d to settle %d short", player.Name, payment, short.Count))
	}
	return effects, shorters
}

// resetCorporation retires the target shell per the engine reset: no shares,
// no shorts, no cash/loans/interest, no president, unfloated and unparred. The
// record stays for display as LIQUIDATED; re-floating requires a fresh par.
func (gs *GameService) resetCorporation(company string) []string {
	comp := gs.state.Companies[company]
	if comp == nil {
		return nil
	}
	gs.state.ClearCompanyShares(company)
	gs.state.ClearCompanyShorts(company)
	comp.Status = game.CompanyStatusLiquidated
	comp.Cash = 0
	comp.Loans = 0
	comp.InterestDue = 0
	comp.TokensDue = 0
	comp.President = ""
	comp.Secure = false
	comp.Floated = false
	comp.Operated = false
	comp.Income = 0
	comp.LastRevenue = 0
	comp.MarketPos = game.NotOnMarket
	comp.MarketCell = nil
	comp.Par = 0
	comp.Value = 0
	comp.Escrow = 0
	gs.state.RemoveFromOperatingQueue(company)
	gs.state.AdvanceActiveCompany()
	return []string{fmt.Sprintf("%s reset (unparred, unfloated)", company)}
}

// forceLiquidation writes the 0l token and lets syncCompanyStatus derive RED.
// If the corporation is already on 0l (organic slide or a manual RED mark),
// this is a no-op so the organic path is never double-processed.
func (gs *GameService) forceLiquidation(comp *entity.Company) []string {
	if comp == nil || comp.Status == game.CompanyStatusLiquidated {
		return nil
	}
	if comp.MarketPos == 0 {
		gs.syncCompanyStatus(comp)
		return nil
	}
	comp.TokensDue = 0
	gs.setMarketPos(comp, 0)
	// F8 (audit 2026-11-29): the liquidation cell prints $0 — leave the stale
	// value behind and net worth/display read the old price.
	if ops := gs.rules().Ops(); ops.Valid() {
		comp.Value = ops.Price(0)
	}
	// The caller's main message already states the liquidation; the effect adds
	// only where the token went.
	return []string{fmt.Sprintf("%s token forced to 0l", comp.Name)}
}

// syncCompanyStatus delegates to the domain derivation (RED iff token on 0l).
func (gs *GameService) syncCompanyStatus(comp *entity.Company) {
	gs.state.SyncCompanyStatus(comp)
}

// coverLiquidationDeficit makes the president pay the shortfall personally:
// cash first, then forced share sales, then bankruptcy. When unpaid interest
// caused the crisis (toCharter), a bankrupt president's money goes to the
// company's charter instead of the bank (§15).
func (gs *GameService) coverLiquidationDeficit(comp *entity.Company, deficit int, toCharter bool) []string {
	player := gs.state.Players[comp.President]
	if player == nil {
		return []string{fmt.Sprintf("$%d could not be covered (no president) — written off by the bank", deficit)}
	}
	player.AdjustCash(-deficit)
	effects := []string{fmt.Sprintf("%s covers $%d deficit", player.Name, deficit)}
	effects = append(effects, gs.forceSellHoldings(player)...)
	if player.Cash < 0 {
		if raised := deficit + player.Cash; toCharter && raised > 0 {
			comp.AdjustCash(raised)
			effects = append(effects, fmt.Sprintf("%s's remaining $%d → %s charter", player.Name, raised, comp.Name))
		}
		effects = append(effects, gs.bankruptPlayer(player)...)
	}
	return effects
}

// resolveCashCrises settles players whose mandatory payment left them short of
// cash (§15): forced sales, then bankruptcy, clockwise from the president.
func (gs *GameService) resolveCashCrises(president string, payers []string) []string {
	owes := make(map[string]bool, len(payers))
	for _, name := range payers {
		owes[name] = true
	}
	var effects []string
	for _, name := range gs.state.ClockwiseFrom(president) {
		player := gs.state.Players[name]
		if !owes[name] || player.Bankrupt || player.Cash >= 0 {
			continue
		}
		effects = append(effects, gs.forceSellHoldings(player)...)
		if player.Cash < 0 {
			effects = append(effects, gs.bankruptPlayer(player)...)
		}
	}
	return effects
}

// settleShorters resolves the Cash Crises a dividend caused among the players
// short in the declaring company and appends the outcome to the result.
func (gs *GameService) settleShorters(res *game.Result, comp *entity.Company, shorters []string) {
	if len(shorters) == 0 {
		return
	}
	res.Effects = append(res.Effects, gs.resolveCashCrises(comp.President, shorters)...)
	if line, endEffects := gs.checkBankruptcyEnd(); line != "" {
		res.Effects = append(res.Effects, line)
		res.Effects = append(res.Effects, endEffects...)
	}
}

// canForceSell reports whether one share may be sold in a Cash Crisis: the
// normal sale rules apply and the sale may not change a presidency (§15).
func (gs *GameService) canForceSell(player string, comp *entity.Company) bool {
	if comp.Value <= 0 || comp.ShareSize == 2 || gs.onLiquidationOrAcquisition(comp) || gs.formedThisRound(comp.Name) {
		return false
	}
	if comp.President != player {
		return true
	}
	left := gs.state.GetSharesHeld(player, comp.Name) - 1
	if left < game.PresidentCertShares(comp.ShareSize) {
		return false
	}
	for name := range gs.state.Players {
		if name != player && gs.state.GetSharesHeld(name, comp.Name) > left {
			return false
		}
	}
	return true
}

// forceSellHoldings sells the player's shares one at a time at the current
// market price until their negative balance is covered (or nothing is left).
func (gs *GameService) forceSellHoldings(player *entity.Player) []string {
	var effects []string

	for player.Cash < 0 {
		bestCompany, bestValue := "", 0
		for _, share := range gs.state.Shares {
			if share.Owner != player.Name || share.Count <= 0 {
				continue
			}
			other := gs.state.Companies[share.Company]
			if other != nil && other.Value > bestValue && gs.canForceSell(player.Name, other) {
				bestCompany, bestValue = share.Company, other.Value
			}
		}
		if bestCompany == "" {
			break
		}

		gs.state.AddShares(player.Name, bestCompany, -1)
		// A forced sale is a real player dump into the market: PoolOwner, so it
		// counts for the end-of-SR pool drop.
		gs.state.AddShares(game.PoolOwner, bestCompany, 1)
		player.AdjustCash(bestValue)
		effects = append(effects, fmt.Sprintf("%s forced sale: 1 %s @ $%d", player.Name, bestCompany, bestValue))
		effects = append(effects, gs.refreshCompanyHoldings(bestCompany)...)
	}
	return effects
}

// bankruptPlayer removes a player from the game (§15): shares, shorts and
// privates go to the open market, their presidencies go to liquidation, and
// the certificate limit is re-read for the players still in the game.
func (gs *GameService) bankruptPlayer(player *entity.Player) []string {
	player.Cash = 0
	player.Bankrupt = true
	effects := []string{fmt.Sprintf("%s is bankrupt", player.Name)}

	names := make([]string, 0, len(gs.state.Companies))
	for name := range gs.state.Companies {
		names = append(names, name)
	}
	// Several presidencies enter liquidation in operating order.
	gs.state.SortByOperatingOrder(names)
	for _, name := range names {
		comp := gs.state.Companies[name]
		if comp.President != player.Name {
			continue
		}
		// The president's certificate is in the open market: the seat stays
		// vacant, so no other shareholder inherits the liquidation.
		comp.President = ""
		comp.Secure = false
		if comp.Floated {
			effects = append(effects, gs.forceLiquidation(comp)...)
		}
	}

	for _, name := range names {
		if held := gs.state.GetSharesHeld(player.Name, name); held > 0 {
			gs.state.AddShares(player.Name, name, -held)
			gs.state.AddShares(game.PoolOwner, name, held)
		}
		if short := gs.state.GetShortCountFor(player.Name, name); short > 0 {
			gs.state.AddShort(player.Name, name, -short)
			gs.state.AddShort(game.PoolOwner, name, short)
		}
	}
	for _, private := range gs.state.Privates {
		if private.Owner == player.Name && !private.Closed {
			private.Owner = ""
			player.Income -= private.Revenue
			effects = append(effects, fmt.Sprintf("Private %s → open market", private.Name))
		}
	}

	newOrder := make([]string, 0, len(gs.state.TurnOrder))
	for i, name := range gs.state.TurnOrder {
		if name != player.Name {
			newOrder = append(newOrder, name)
			continue
		}
		next := gs.state.TurnOrder[(i+1)%len(gs.state.TurnOrder)]
		if gs.state.NextSRPlayer == name {
			gs.state.NextSRPlayer = next
		}
		if gs.state.PriorityDeal == name {
			gs.state.PriorityDeal = next
		}
	}
	gs.state.TurnOrder = newOrder

	if certs := gs.rules().Certs; certs.Rule == game.CertRuleTable && gs.state.PlayerCount > 0 {
		active := 0
		for _, p := range gs.state.Players {
			if !p.Bankrupt {
				active++
			}
		}
		if limit := certs.LimitFor(active); limit > gs.state.CertLimit {
			gs.state.CertLimit = limit
			effects = append(effects, fmt.Sprintf("Certificate limit rises to %d (%d players left)", limit, active))
		}
	}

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
