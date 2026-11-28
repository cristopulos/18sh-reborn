// internal/application/liquidation.go
//
// 18USA liquidation & acquisition (Acquisition Round). Handlers live here to
// keep game_service.go navigable; dispatch stays in executeCommand.
//
// Rules model (source: tobymao/18xx g_1817 machinery inherited by g_18_usa):
//
//   - RED is derived from reaching 0l and is sticky: ordinary price movement
//     (sales, loan draws, pool drops) may slide a corporation onto 0l, which
//     sets RED; moving back off 0l does NOT clear it. Only the AR waterfall,
//     the liquidation reset, or an explicit tracker `unred` clears the marker.
//     A manual `<CO> red` override marks any corporation RED for mechanics the
//     tracker cannot infer; the next AR resolves it through the same waterfall.
//   - Modelable triggers: interest that cannot be paid even after taking the
//     maximum loans (T2), president bankruptcy (T4), and an organic 0l slide.
//     Trainless and missing-station triggers (T1/T3) cannot fire in this
//     tracker; the manual marker covers other table mechanics.
//   - A liquidation/acquisition settles the whole corporation in the
//     Acquisition Round: cash → pot (0l) or buyer (0a), loans → pot (0l) or
//     buyer (0a), privates transferred/closed, and a player-only final
//     dividend paid from the debt-free remainder (0l) or the bid (0a).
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
//  6. President identity uses presidentFor (Company.President, else largest
//     player holder) as the engine's owner_when_liquidated approximation.
//  7. Final dividend pays players only, floor per share; POOL, treasury and
//     corporate cross-holdings receive nothing and the remainder is dropped.
//  8. Shorts in the target are extinguished with no payment.
//  9. Corporate privates transfer to a named acquirer; on the bank path they
//     close with the shell.
//  10. Market movement may reach 0l organically (the leftmost 0a cell is not a
//     floor); the manual red/unred marker is a tracker-only override.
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
	"sort"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// requireARRound gates liquidation/acquisition on the 18USA Acquisition Round.
func (gs *GameService) requireARRound() *game.Result {
	if !gs.rules().LiquidationEnabled {
		return game.NewResult(false, "Liquidation and acquisition are only available in 18USA", false)
	}
	if gs.state.Round != game.RoundAR {
		return game.NewResult(false, "Liquidation and acquisition happen in the Acquisition round (use: next AR)", false)
	}
	return nil
}

// markCompanyRed is the tracker's manual liquidation override: some table
// mechanics can force liquidation without the modelable interest/bankruptcy
// triggers. It sets exactly the marker the organic 0l inference sets, so the
// existing Acquisition Round waterfall processes the company unchanged.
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
	comp.Status = game.CompanyStatusRed
	// Main = the action (marking RED); the effect carries only the consequence.
	res := game.NewResult(true, fmt.Sprintf("%s marked RED", company), true)
	res.Actor = company
	res.Effects = []string{"liquidation pending — resolve in the Acquisition Round"}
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

// liquidateCompany settles a 0l corporation in the Acquisition Round.
//
// pot = treasury + winning bid; loans (×$100) are paid from the pot first, then
// the remainder is paid to the players as a final dividend. If loans exceed the
// pot the president personally covers the difference (cash → forced sales →
// bankruptcy). A named acquirer pays the bid and receives the corporate
// privates; otherwise the privates close with the shell.
func (gs *GameService) liquidateCompany(params map[string]interface{}) *game.Result {
	if gate := gs.requireARRound(); gate != nil {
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
		effects = append(effects, gs.closePrivates(company)...)
	}

	if debt > pot {
		effects = append(effects, gs.coverLiquidationDeficit(company, debt-pot)...)
	} else {
		effects = append(effects, gs.payFinalDividend(company, pot-debt)...)
	}

	effects = append(effects, gs.resetCorporation(company)...)

	res := game.NewResult(true, fmt.Sprintf("%s liquidated", company), true)
	res.Actor = company
	res.Effects = effects

	if line, endEffects := gs.checkBankruptcyEnd(); line != "" {
		res.Effects = append(res.Effects, line)
		res.Effects = append(res.Effects, endEffects...)
	}
	return res
}

// acquireCompany transfers a 0a corporation's assets to the designated buyer:
// cash, private companies and loans move to the buyer, the buyer pays the bid
// to the bank (drawing loans if needed), unpaid acquired loans drop the buyer's
// price 2 columns each, and the bid is paid to the target's players as the
// final dividend.
func (gs *GameService) acquireCompany(params map[string]interface{}) *game.Result {
	if gate := gs.requireARRound(); gate != nil {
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
	ops := gs.rules().Ops()
	if !ops.Valid() || comp.MarketPos == game.NotOnMarket || !ops.Zones(comp.MarketPos).Acquisition {
		return game.NewResult(false, fmt.Sprintf("%s is not in an acquisition cell (0a)", company), false)
	}

	acquirerName := strings.ToUpper(getString(params, "acquirer"))
	acquirer, errMsg := gs.validateAcquirer(company, acquirerName)
	if errMsg != "" {
		return game.NewResult(false, errMsg, false)
	}

	bid := getInt(params, "bid")
	if !validAcquisitionBid(bid, false) {
		return game.NewResult(false, fmt.Sprintf("Bid must be at least $10 and a multiple of $10 (got $%d)", bid), false)
	}

	// Buying power: cash + available loans + target cash − target loan payoff.
	// 18USA also adds one loan's worth when the target owns P15 (Western Land
	// Grant): the private transfers to the buyer and raises its loan cap.
	maxBid := acquirer.Cash + gs.availableLoanCash(acquirer) + comp.Cash - comp.Loans*game.LoanValue +
		gs.privateLoanBonus(company)
	if bid > maxBid {
		return game.NewResult(false, fmt.Sprintf("%s cannot afford a $%d bid (buying power $%d)", acquirer.Name, bid, maxBid), false)
	}

	var effects []string

	// 1. Assets to the buyer.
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

	// 4. Every still-unpaid acquired loan drops the buyer's price 2 columns.
	if unpaid := moved - repaid; unpaid > 0 {
		if line, moved := gs.moveMarketPrice(acquirer, -2*unpaid); moved {
			effects = append(effects, fmt.Sprintf("%d unpaid acquired %s | %s", unpaid, plural(unpaid, "loan", "loans"), line))
		} else {
			effects = append(effects, fmt.Sprintf("%d unpaid acquired %s (no price movement)", unpaid, plural(unpaid, "loan", "loans")))
		}
	}

	// 5. Final dividend = the bid, players only.
	effects = append(effects, gs.payFinalDividend(company, bid)...)

	// 6. Reset the target shell.
	effects = append(effects, gs.resetCorporation(company)...)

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
	frozenRate := gs.state.InterestRate
	comp.Loans++
	gs.state.LoansTaken++
	comp.AdjustCash(game.LoanValue)
	// Interest accrues immediately at the rate frozen for the current OR
	// (g_1817: owed = interest_rate × loans, evaluated at the corp's turn
	// end — loans taken this OR are included at this OR's rate).
	comp.InterestDue += frozenRate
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
		if private.Owner != company || private.Closed {
			continue
		}
		private.Closed = true
		effects = append(effects, fmt.Sprintf("Private %s closes", private.Name))
	}
	return effects
}

// payFinalDividend splits cash per share and pays PLAYERS only (floor
// division, remainder dropped). POOL, treasury and corporate cross-holdings
// receive nothing; bankrupt players have left the game and collect nothing.
func (gs *GameService) payFinalDividend(company string, cash int) []string {
	comp := gs.state.Companies[company]
	if comp == nil || cash <= 0 || comp.ShareSize <= 0 {
		return nil
	}
	perShare := cash / comp.ShareSize
	if perShare == 0 {
		return []string{fmt.Sprintf("final dividend $%d (%s) is too small to distribute", cash, company)}
	}

	var effects []string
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
	return effects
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
	gs.setMarketPos(comp, 0)
	// The caller's main message already states the liquidation; the effect adds
	// only where the token went.
	return []string{fmt.Sprintf("%s token forced to 0l", comp.Name)}
}

// syncCompanyStatus delegates to the domain derivation (RED iff token on 0l).
func (gs *GameService) syncCompanyStatus(comp *entity.Company) {
	gs.state.SyncCompanyStatus(comp)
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
		// A forced sale is a real player dump into the market: PoolOwner, so it
		// counts for the end-of-SR pool drop.
		gs.state.AddShares(game.PoolOwner, bestCompany, 1)
		player.AdjustCash(bestValue)
		effects = append(effects, fmt.Sprintf("%s forced sale: 1 %s @ $%d", player.Name, bestCompany, bestValue))
		effects = append(effects, gs.refreshCompanyHoldings(bestCompany)...)
	}
	return effects
}

// bankruptPlayer writes off a player's remaining position: shares move to the
// POOL, shorts are cancelled (no cover obligation), presidencies transfer and
// liquidate (T4), and the player drops out of the turn order.
func (gs *GameService) bankruptPlayer(player *entity.Player) []string {
	player.Cash = 0
	player.Bankrupt = true
	effects := []string{fmt.Sprintf("%s is bankrupt", player.Name)}

	// T4: the bankrupt president's presidencies move to the pool and their
	// tokens are forced to 0l. The corporation currently being liquidated is
	// already on 0l (and will be reset by its caller), so it is skipped.
	names := make([]string, 0, len(gs.state.Companies))
	for name := range gs.state.Companies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		comp := gs.state.Companies[name]
		if comp.President != player.Name || !comp.Floated ||
			comp.Status == game.CompanyStatusLiquidated || comp.MarketPos == 0 {
			continue
		}
		comp.President = ""
		comp.Secure = false
		effects = append(effects, gs.forceLiquidation(comp)...)
	}

	counts := make(map[string]int)
	for _, share := range gs.state.Shares {
		if share.Owner == player.Name && share.Count > 0 {
			counts[share.Company] += share.Count
		}
	}
	for company, count := range counts {
		gs.state.AddShares(player.Name, company, -count)
		// The bankrupt player left the game: their stock is a real market dump,
		// so it lands under PoolOwner and counts for the end-of-SR drop.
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

// acquisitionOrder lists floated corporations by price descending, the engine's
// Acquisition Round offering order.
func (gs *GameService) acquisitionOrder() []string {
	names := make([]string, 0, len(gs.state.Companies))
	for name, comp := range gs.state.Companies {
		if comp.Floated && comp.Status != game.CompanyStatusLiquidated {
			names = append(names, name)
		}
	}
	sort.SliceStable(names, func(i, j int) bool {
		a, b := gs.state.Companies[names[i]], gs.state.Companies[names[j]]
		if a.Value != b.Value {
			return a.Value > b.Value
		}
		return names[i] < names[j]
	})
	return names
}
