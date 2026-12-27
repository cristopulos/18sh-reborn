// internal/application/variant_engine.go
//
// Phase F2/F3 engine helpers: 1830 full-capitalization float, 1846 incremental
// float, profile-driven sale/dividend/end-of-SR movement, certificate and
// ownership limits, and private-company closing.
//
// All rule constants come from
// Agents/2026-11-14-18xx-18usa-compliance-scan/1830-1846-constants.md.
package application

import (
	"fmt"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

// playerHeld returns the number of shares of a company held by players
// (POOL, the company's own unsold stock and other companies are excluded).
func (gs *GameService) playerHeld(company string) int {
	total := 0
	for _, share := range gs.state.Shares {
		if share.Company != company || share.Count <= 0 {
			continue
		}
		if _, isPlayer := gs.state.Players[share.Owner]; isPlayer {
			total += share.Count
		}
	}
	return total
}

// soldOutPlayerHeld returns the shares the engine's sold-out test counts:
// each player's NET holding (long shares minus open shorts), summed only when
// positive — `player_share_holders.values.select(&:positive?).sum`. A player
// whose net position is short contributes nothing; open shorts neither block
// nor inflate the total.
func (gs *GameService) soldOutPlayerHeld(company string) int {
	total := 0
	for name := range gs.state.Players {
		net := gs.state.GetSharesHeld(name, company) - gs.state.GetShortCountFor(name, company)
		if net > 0 {
			total += net
		}
	}
	return total
}

// roundToken is the identity of the current stock round ("SR3"); sale-tracking
// resets automatically when the token changes.
func (gs *GameService) roundToken() string {
	return fmt.Sprintf("%s%d", gs.state.Round, gs.state.RoundNumber)
}

// saleToken identifies the round a sale or short belongs to. Every M&A round of
// a set is its own round ("MA2.1", "MA2.2"); a stock round is just "SR3".
func (gs *GameService) saleToken() string {
	if gs.state.Round == game.RoundMA {
		return gs.setToken()
	}
	return gs.roundToken()
}

func saleKey(player, company string) string { return player + "|" + company }

// shortSaleKey namespaces the F17 short-sale marker inside SaleBundles. Only
// shorts write it and only the short-purchase guard reads it, so the plain
// saleKey consumers (1830/1889/1846 no-rebuy) can never collide.
func shortSaleKey(player, company string) string { return "short|" + saleKey(player, company) }

// shortPurchaseBan returns the 18USA §11.2 prohibition message when the buyer
// shorted the corporation in the current stock round, or "" when the purchase
// is allowed. Covering is a purchase, so it is banned by the same message.
func (gs *GameService) shortPurchaseBan(buyer, company string) string {
	if !gs.rules().ShortsEnabled {
		return ""
	}
	if gs.state.SaleBundles[shortSaleKey(buyer, company)] != gs.saleToken() {
		return ""
	}
	return fmt.Sprintf("%s shorted %s this stock round — no purchase of it until the next stock round", buyer, company)
}

// onLiquidationOrAcquisition reports whether a corporation's token sits on a
// liquidation or acquisition cell (F17/F20, 18USA §11.2 / engine can_sell?).
//
// MarketOps exposes the liquidation flag as CellZones.Close — the linear 0l
// cell and a grid `c` cell — and the acquisition flag as CellZones.Acquisition
// (0a). The tracker's documented liquidation markers are also honoured: RED
// status (derived from 0l, or set manually before settlement) and, on a
// single-row market, position 0 (the 0l cell; a grid's index 0 is an ordinary
// corner cell, so it is never treated as liquidation).
func (gs *GameService) onLiquidationOrAcquisition(comp *entity.Company) bool {
	if comp == nil {
		return false
	}
	if comp.Status == game.CompanyStatusRed {
		return true
	}
	if comp.MarketPos == game.NotOnMarket {
		return false
	}
	if comp.MarketPos == 0 && !gs.rules().Market.IsGrid() {
		return true
	}
	ops := gs.rules().Ops()
	if !ops.Valid() {
		return false
	}
	zones := ops.Zones(comp.MarketPos)
	return zones.Close || zones.Acquisition
}

// setMarketPos is the single place that moves a company on the market: it
// keeps the derived broadcast row/col in sync for grid markets.
func (gs *GameService) setMarketPos(comp *entity.Company, pos int) {
	comp.MarketPos = pos
	if pos != game.NotOnMarket && !(gs.is1862() && comp.Chartered && !comp.Floated) {
		// Seniority stamp: the operating order resolves same-price ties by
		// who occupied the printed price first. A chartered 1862 marker is
		// placed when the company floats (4.2), not at par.
		gs.state.StampMarketPosition(comp)
	}
	ops := gs.rules().Ops()
	if pos != game.NotOnMarket && ops.Valid() && ops.Zones(pos).Endgame {
		// `e` cell: the price has entered the endgame zone. The profile's
		// EndgameTiming decides when play actually stops.
		gs.state.EndgameTriggered = true
		if gs.is1862() {
			gs.state.SaleBundles[topReachedKey(comp.Name)] = "1"
		}
		if gs.is1849() {
			// 1849 13: reaching L.377 at any time ends the game when this
			// corporation next finishes operating, even if the price falls back.
			comp.Reached377 = true
		}
	}
	// RED is derived from the token: moving off/onto a close cell updates the
	// broadcast label here, the single market-position writer.
	gs.syncCompanyStatus(comp)
	if !gs.rules().Market.IsGrid() || pos == game.NotOnMarket {
		comp.MarketCell = nil
		return
	}
	row, col := game.GridCoords(pos)
	comp.MarketCell = &entity.MarketCoords{Row: row, Col: col}
}

// sharesOutOfOffering returns the shares that count toward the float
// threshold: for IPOSeparate variants (1830 §5.3, 1889 §7.4) every share
// that has left the initial offering — players plus the bank pool, because
// shares sold back still count — and player-held shares otherwise.
func (gs *GameService) sharesOutOfOffering(company string) int {
	held := gs.playerHeld(company)
	if gs.rules().Market.IPOSeparate {
		held += gs.state.GetPoolShares(company)
	}
	return held
}

// floatThreshold is the number of shares needed to float.
func floatThreshold(shareSize, percent int) int {
	if percent <= 0 {
		return shareSize
	}
	threshold := (shareSize*percent + 99) / 100
	if threshold < 1 {
		threshold = 1
	}
	return threshold
}

// ipoSharesHeld returns the shares still held at the variant's IPO source.
// The issuing company possesses the unissued stock in every channel (escrow
// variants included) — the bank pool only holds player-sold shares, and the
// escrow holds money, not shares.
func (gs *GameService) ipoSharesHeld(company string) int {
	switch gs.rules().Market.IPOSource {
	case game.IPOSourcePool:
		return gs.state.GetPoolShares(company)
	default:
		// Escrow, treasury and tracker mode: the company's own unsold stock.
		return gs.state.GetSharesHeld(company, company)
	}
}

// effectiveCertLimit returns the certificate limit that applies right now.
//
// Before the first trade the roster is not locked yet. That trade locks it, so
// it is checked against the limit it is about to set.
func (gs *GameService) effectiveCertLimit() int {
	certs := gs.rules().Certs
	if n := len(gs.state.Players); gs.state.PlayerCount == 0 && n >= 2 && certs.Rule != game.CertRuleNone {
		if certs.Rule == game.CertRuleCorps {
			return certs.LimitForCorps(n, gs.state.CorpsInPlay())
		}
		return certs.LimitForWith(n, gs.state.Options)
	}
	return gs.state.CertLimitNow()
}

// buyExemptFromLimits reports whether the company's market cell exempts the
// buyer from certificate/ownership limits (1830 o/b zones).
func (gs *GameService) buyExemptFromLimits(company string) bool {
	ops := gs.rules().Ops()
	comp := gs.state.Companies[company]
	if !ops.Valid() || comp == nil {
		return false
	}
	zones := ops.Zones(comp.MarketPos)
	return zones.UnlimitedHold || zones.MultipleBuy
}

// ownershipPercent returns the maximum ownership percentage for a corporation
// (0 = uncapped). Engine g_1817#size_corporation: 2-share corporations keep
// max_ownership_percent 100; growing to 5/10 shares drops it to the profile's
// 60 (the engine sets 60 for every non-2-share size).
func (gs *GameService) ownershipPercent(company string) int {
	rules := gs.rules()
	percent := rules.Presidency.MaxOwnershipPercent
	if percent <= 0 {
		return 0
	}
	comp := gs.state.Companies[company]
	if comp == nil || gs.buyExemptFromLimits(company) {
		return 0
	}
	if comp.ShareSize <= 2 {
		return 100
	}
	if gs.state.PlayerCountForLimit() == 2 && rules.Presidency.MaxOwnershipTwoPlayerPercent > 0 {
		percent = rules.Presidency.MaxOwnershipTwoPlayerPercent
	}
	return percent
}

// ownershipCap returns the maximum shares a player may hold (0 = uncapped).
func (gs *GameService) ownershipCap(company string) int {
	percent := gs.ownershipPercent(company)
	if percent <= 0 {
		return 0
	}
	comp := gs.state.Companies[company]
	if comp == nil {
		return 0
	}
	capShares := (comp.ShareSize*percent + 99) / 100
	if capShares < 1 {
		capShares = 1
	}
	return capShares
}

// certByCertProblem checks the certificate limit for a purchase in 1849 (9.1)
// and 1862 (6.5.2) one certificate at a time: a player at the limit may not
// buy, even when the exchange for the president's certificate would lower the
// number again.
func (gs *GameService) certByCertProblem(buyer, company string, count, limit int, lastCert bool) string {
	comp := gs.state.Companies[company]
	if comp == nil {
		return ""
	}
	current := gs.state.GetCertCount(buyer)
	refusal := func(after int) string {
		return fmt.Sprintf("%s would hold %d certificates (currently %d, limit %d)", buyer, after, current, limit)
	}
	if lastCert {
		if current >= limit {
			return refusal(current + 1)
		}
		return ""
	}
	cover := game.PresidentCertShares(comp.ShareSize)
	if gs.rules().Chartered.Enabled {
		cover = gs.presidencyShares1862(comp)
	}
	rival := 0
	if comp.President != "" {
		rival = gs.state.GetSharesHeld(comp.President, company)
	}
	president := comp.President == buyer
	certs, held := current, gs.state.GetSharesHeld(buyer, company)
	for i := 0; i < count; i++ {
		if certs >= limit {
			return refusal(certs + 1)
		}
		certs++
		held++
		if !president && held >= cover && held > rival {
			president = true
			// The last certificate is given away instead of two single ones.
			if comp.LastCert != buyer {
				certs -= cover - 1
			}
		}
	}
	return ""
}

// checkPurchaseLimits validates certificate, ownership and no-rebuy
// (1830/1889) rules before a buy mutates state.
//
// lastCert marks the purchase of an 1849 last certificate: two shares on one
// certificate.
func (gs *GameService) checkPurchaseLimits(buyer, company string, count int, lastCert bool) string {
	rules := gs.rules()
	if _, isPlayer := gs.state.Players[buyer]; !isPlayer {
		return ""
	}

	// 1830/1889: a seller cannot re-buy the same corporation until the next SR.
	if rules.Market.NoRebuySameSR {
		if gs.state.SaleBundles[saleKey(buyer, company)] == gs.saleToken() {
			return fmt.Sprintf("%s sold %s this stock round and cannot buy it back until the next stock round", buyer, company)
		}
	}

	// F17 (18USA §11.2): a player who shorted this corporation in the current
	// stock round may not purchase it — covering included — until the next SR.
	// buyShares also calls this before the cover split, because the purchase
	// limits below are skipped for a pure cover.
	if rules.ShortsEnabled {
		if msg := gs.shortPurchaseBan(buyer, company); msg != "" {
			return msg
		}
	}

	exempt := gs.buyExemptFromLimits(company)

	// Certificate limit.
	if limit := gs.effectiveCertLimit(); limit > 0 && !exempt && (rules.LastCertificate || rules.Chartered.Enabled) {
		if msg := gs.certByCertProblem(buyer, company, count, limit, lastCert); msg != "" {
			return msg
		}
	} else if limit > 0 && !exempt {
		current := gs.state.GetCertCount(buyer)
		after := gs.state.CertCountAfter(buyer, company, count)
		if after > limit {
			return fmt.Sprintf("%s would hold %d certificates (currently %d, limit %d)",
				buyer, after, current, limit)
		}
	}

	// Ownership cap (1830/1846/18USA).
	if capShares := gs.ownershipCap(company); capShares > 0 {
		after := gs.state.GetSharesHeld(buyer, company) + count
		if after > capShares {
			return fmt.Sprintf("%s cannot hold more than %d %s %s (max ownership %d%%, would hold %d)",
				buyer, capShares, company, plural(capShares, "share", "shares"), gs.ownershipPercent(company), after)
		}
	}

	return ""
}

// checkSaleRestrictions validates per-variant selling rules.
func (gs *GameService) checkSaleRestrictions(seller, company string, count int) string {
	rules := gs.rules()
	if !rules.Market.Active() {
		return ""
	}
	comp := gs.state.Companies[company]
	if comp == nil {
		return ""
	}

	// 1849: only players sell, only after the company operated, 20%
	// certificates cannot be split and the president needs a successor.
	if rules.LastCertificate {
		if msg := gs.saleRestrictions1849(seller, comp, count); msg != "" {
			return msg
		}
	}

	if rules.MAEnabled {
		if msg := gs.usaSaleRestriction(seller, comp, count); msg != "" {
			return msg
		}
	}

	// 1830: no selling in the first stock round.
	if rules.Market.NoSaleFirstSR && gs.state.Round == game.RoundSR && gs.state.RoundNumber == 1 {
		return fmt.Sprintf("%s: no share sales in the first stock round", rules.Variant)
	}

	// 1830/1889: a president cannot sell below the president's certificate
	// unless another solvent player holds the certificate and can take over.
	if rules.Market.PresidentSaleNeedsSuccessor {
		if msg := gs.presidentCertSaleBan(seller, comp, count, true); msg != "" {
			return msg
		}
	}

	// Pool cap (50% of the company): counts only shares in the bank pool,
	// not the company's own IPO stock.
	if limitPercent := rules.Market.PoolShareLimitPercent; limitPercent > 0 {
		maxPool := (comp.ShareSize*limitPercent + 99) / 100
		if pool := gs.state.GetPoolShares(company); pool+count > maxPool {
			return fmt.Sprintf("%s: the bank pool can hold at most %d %s %s (%d already there)", rules.Variant, maxPool, company, plural(maxPool, "share", "shares"), pool)
		}
	}

	// One sale bundle per corporation per SR where the variant enables it.
	if rules.Market.MustSellInBlocks {
		if gs.state.SaleBundles[saleKey(seller, company)] == gs.saleToken() {
			return fmt.Sprintf("%s already sold %s this stock round — %s allows one sale per corporation", seller, company, rules.Variant)
		}
	}

	// 1846 5.23: only the current president may sell before the corporation has
	// operated; PresidentSellAnytime keeps the president free to sell in the
	// first stock round too.
	if rules.Market.OthersRequireOperated {
		if seller == comp.President {
			if !rules.Market.PresidentSellAnytime && gs.state.Round == game.RoundSR && gs.state.RoundNumber <= 1 {
				return fmt.Sprintf("%s: the president cannot sell %s in the first stock round", seller, company)
			}
		} else if !comp.Operated {
			return fmt.Sprintf("%s has not operated yet — only its president may sell before then", company)
		}
	}

	return ""
}

// usaSaleRestriction applies the 18USA §11.1 sale rules.
func (gs *GameService) usaSaleRestriction(seller string, comp *entity.Company, count int) string {
	if _, isPlayer := gs.state.Players[seller]; !isPlayer {
		return "Only players can sell shares"
	}
	if gs.formedThisRound(comp.Name) {
		return fmt.Sprintf("%s was formed this stock round — its shares cannot be sold until the next one", comp.Name)
	}
	return gs.presidentCertSaleBan(seller, comp, count, false)
}

// presidentCertSaleBan rejects a president's sale that would leave them below
// the president's certificate unless another player holds the certificate and
// can take over. With skipBankrupt set, bankrupt players cannot take over.
func (gs *GameService) presidentCertSaleBan(seller string, comp *entity.Company, count int, skipBankrupt bool) string {
	cert := game.PresidentCertShares(comp.ShareSize)
	if comp.President != seller || gs.state.GetSharesHeld(seller, comp.Name)-count >= cert {
		return ""
	}
	// The president's certificate never enters the open market: somebody else
	// must be able to take it over first.
	for name, player := range gs.state.Players {
		if name == seller || skipBankrupt && player.Bankrupt {
			continue
		}
		if gs.state.GetSharesHeld(name, comp.Name) >= cert {
			return ""
		}
	}
	return fmt.Sprintf("%s cannot sell the president's certificate of %s — no other player holds %d shares", seller, comp.Name, cert)
}

// usaPurchaseRestriction applies the 18USA §11.3/§11.7 purchase rules that do
// not depend on the buyer's holdings.
func (gs *GameService) usaPurchaseRestriction(buyer string, comp *entity.Company, source string, count int) string {
	if gs.onLiquidationOrAcquisition(comp) {
		return fmt.Sprintf("%s is in liquidation or acquisition — its shares cannot be bought", comp.Name)
	}
	if _, isPlayer := gs.state.Players[buyer]; !isPlayer {
		if buyer != comp.Name {
			return "Companies may never hold shares of other companies"
		}
		if source == comp.Name {
			return fmt.Sprintf("%s can only buy its own shares from the open market", buyer)
		}
		return ""
	}
	if comp.ShareSize == 2 && gs.state.GetSharesHeld(buyer, comp.Name)+count != 2 {
		return fmt.Sprintf("%s is a 2-share corporation — both shares are sold together as the president's certificate", comp.Name)
	}
	return ""
}

// topReachedKey marks an 1862 company that reached the top of the market.
func topReachedKey(company string) string { return "top|" + company }

// correctTopReached1862 runs when `value` puts a company below the top of the
// market: the game goes on unless another company reached the top.
func (gs *GameService) correctTopReached1862(company string) {
	key := topReachedKey(company)
	if gs.state.SaleBundles[key] == "" {
		return
	}
	delete(gs.state.SaleBundles, key)
	gs.state.EndgameTriggered = false
	for name := range gs.state.Companies {
		if gs.state.SaleBundles[topReachedKey(name)] != "" {
			gs.state.EndgameTriggered = true
		}
	}
}

func formedKey(company string) string { return "formed|" + company }

// formedThisRound reports whether the company was parred in the current stock
// round.
func (gs *GameService) formedThisRound(company string) bool {
	return gs.state.Round == game.RoundSR && gs.state.SaleBundles[formedKey(company)] == gs.roundToken()
}

// setToken identifies the current round including its place in the OR set
// ("OR2.1", "MA2.1").
func (gs *GameService) setToken() string {
	return fmt.Sprintf("%s.%d", gs.roundToken(), gs.state.ORNumber)
}

func loanKey(company string) string { return "loan|" + company }

// interestPaidKey marks a corporation that has already paid its interest step
// in the current operating round. A loan taken afterwards (e.g. to buy shares
// later in the same turn) owes no interest until the next OR (§9, §12.8).
func interestPaidKey(company string) string { return "interestpaid|" + company }

// noteInterestPaid records the completed interest step for this OR.
func (gs *GameService) noteInterestPaid(company string) {
	if gs.state.Round == game.RoundOR {
		gs.state.SaleBundles[interestPaidKey(company)] = gs.setToken()
	}
}

// interestPaidThisOR reports whether the corporation already paid its interest
// step in the current operating round.
func (gs *GameService) interestPaidThisOR(company string) bool {
	return gs.state.Round == game.RoundOR &&
		gs.state.SaleBundles[interestPaidKey(company)] == gs.setToken()
}

// noteLoanTaken remembers a loan drawn during an operating round: it bars the
// company from repaying loans in that round (§12.9).
func (gs *GameService) noteLoanTaken(company string) {
	if gs.state.Round == game.RoundOR {
		gs.state.SaleBundles[loanKey(company)] = gs.setToken()
	}
}

func restructureKey(company string) string { return "restructured|" + company }

// restructureBan returns why a company may not convert or merge now, or "".
// Only white-area companies act, once per M&A round (§14.1).
func (gs *GameService) restructureBan(comp *entity.Company) string {
	if gs.onLiquidationOrAcquisition(comp) {
		return fmt.Sprintf("%s is in liquidation or acquisition — it cannot convert or merge", comp.Name)
	}
	if gs.state.SaleBundles[restructureKey(comp.Name)] == gs.setToken() {
		return fmt.Sprintf("%s already converted or merged this M&A round", comp.Name)
	}
	return ""
}

// netPositions closes shorts against long holdings: a player can never hold
// both in one company (§6.2).
func (gs *GameService) netPositions(company string) []string {
	var effects []string
	for _, name := range gs.state.ClockwiseFrom("") {
		n := min(gs.state.GetSharesHeld(name, company), gs.state.GetShortCountFor(name, company))
		if n <= 0 {
			continue
		}
		gs.state.AddShares(name, company, -n)
		gs.state.AddShort(name, company, -n)
		effects = append(effects, fmt.Sprintf("%s closes %d %s short with held shares", name, n, company))
	}
	return effects
}

// cancelMarketShorts returns matching share/short pairs in the open market to
// the short stack (§15).
func (gs *GameService) cancelMarketShorts(company string) {
	n := min(gs.state.GetPoolShares(company), gs.state.GetShortCountFor(game.PoolOwner, company))
	if n > 0 && gs.rules().MAEnabled {
		gs.state.AddShares(game.PoolOwner, company, -n)
		gs.state.AddShort(game.PoolOwner, company, -n)
	}
}

// applySaleMarketMovement moves the price after a sale (1830 per-share drop,
// 1846 president block drop) and appends an effect line.
func (gs *GameService) applySaleMarketMovement(comp *entity.Company, count int, sellerWasPresident bool, res *game.Result) {
	rules := gs.rules()
	ops := rules.Ops()
	if !ops.Valid() || comp.MarketPos == game.NotOnMarket {
		return
	}
	newPos, moved := rules.SalePosition(comp.MarketPos, count, comp.ShareSize, sellerWasPresident)
	if !moved || newPos == comp.MarketPos {
		return
	}
	old := comp.Value
	gs.setMarketPos(comp, newPos)
	comp.Value = ops.Price(newPos)
	line := fmt.Sprintf("%s price $%d → $%d (sale)", comp.Name, old, comp.Value)
	res.Effects = append(res.Effects, line)
	if effects := gs.closeIfZero(comp); len(effects) > 0 {
		res.Effects = append(res.Effects, effects...)
	}
}

// ---------------------------------------------------------------------------
// Float
// ---------------------------------------------------------------------------

// maybeAutoFloat floats a company when a purchase reaches the profile's float
// condition: 1830 60%, 1889 50% of shares out of the initial offering (players
// plus bank pool), 1846 20% player-held, or — for FloatByCert profiles (18USA)
// — when the president reaches the president-certificate size.
func (gs *GameService) maybeAutoFloat(company string) []string {
	rules := gs.rules()
	comp := gs.state.Companies[company]
	if comp == nil || comp.Floated || !rules.Float.AutoFloatOnBuy {
		return nil
	}
	if comp.MarketPos == game.NotOnMarket || comp.Par == 0 {
		return nil
	}
	if rules.Float.FloatByCert {
		// 18USA: only the president's certificate purchase floats; a
		// non-president can never trigger the float.
		president := comp.President
		if president == "" || gs.state.GetSharesHeld(president, company) < floatCertShares(comp.ShareSize) {
			return nil
		}
	} else if gs.sharesOutOfOffering(company) < floatThreshold(comp.ShareSize, rules.Float.Percent) {
		return nil
	}

	comp.Floated = true
	var effects []string
	// 1846 5.35: the Illinois Central receives its par price from the bank
	// into its treasury when launched (once — Floated only transitions once).
	if ticker := rules.Float.LaunchBonusCompany; ticker != "" && company == ticker && comp.Par > 0 {
		comp.AdjustCash(comp.Par)
		effects = append(effects, fmt.Sprintf("%s receives $%d launch bonus (par)", company, comp.Par))
	}
	switch rules.Float.Mode {
	case game.FloatFull:
		// Full capitalization: the treasury receives the escrow total, topped
		// up by the bank to shareSize × par only when the escrow is short.
		// Explicit pre-float buy prices are honored, so the escrow can exceed
		// the target; in that case the treasury receives the whole escrow
		// (no money minted or destroyed).
		//
		// Simplification: explicit buy prices are the player's rules
		// authority — pre-float IPO purchases may deviate from par; the float
		// treasury is escrow + bank top-up to ParMultiplier×par when short.
		target := comp.ShareSize * comp.Par
		escrow := comp.Escrow
		received := escrow
		topUp := 0
		if received < target {
			topUp = target - received
			received = target
		}
		comp.AdjustCash(received)
		comp.Escrow = 0
		// Older escrow profiles passed the remaining shares to the bank pool at
		// the float. With IPOSeparate (1830, 1889) the unsold shares stay in
		// the initial offering under the company and remain distinct from the
		// bank pool.
		moved := 0
		if rules.Market.IPOSource == game.IPOSourceEscrow && !rules.Market.IPOSeparate {
			if held := gs.state.GetSharesHeld(company, company); held > 0 {
				gs.state.AddShares(company, company, -held)
				gs.state.AddShares(game.PoolOwner, company, held)
				moved = held
			}
		}
		if topUp > 0 {
			effects = append(effects, fmt.Sprintf(
				"%s floats (%d%% held) — full capitalization, treasury $%d (escrow $%d + bank top-up $%d)",
				company, rules.Float.Percent, received, escrow, topUp))
		} else {
			effects = append(effects, fmt.Sprintf(
				"%s floats (%d%% held) — full capitalization, treasury $%d (escrow $%d)",
				company, rules.Float.Percent, received, escrow))
		}
		if moved > 0 {
			effects = append(effects, fmt.Sprintf("%s %d unsold %s → bank pool", company, moved, plural(moved, "share", "shares")))
		}
	case game.FloatIncremental:
		effects = append(effects, fmt.Sprintf(
			"%s floats (%d%% held) — incremental capitalization, treasury $%d",
			company, rules.Float.Percent, comp.Cash))
	}
	// 1849: a company pays its token fee to the bank when it starts (floats).
	if fee := rules.TokenFees[company]; fee > 0 {
		comp.AdjustCash(-fee)
		effects = append(effects, fmt.Sprintf("%s pays $%d token fee to the bank", company, fee))
	}
	gs.state.RefreshCertLimit()
	return append(effects, gs.startingStationTokens(comp)...)
}

// startingStationTokens charges a new 18USA company for the station tokens
// beyond its free first one (§11.6): $50 for a 5-share company, $150 for a
// 10-share one, which may owe them until the end of the stock round.
func (gs *GameService) startingStationTokens(comp *entity.Company) []string {
	if !gs.rules().MAEnabled {
		return nil
	}
	cost := 0
	switch comp.ShareSize {
	case 5:
		cost = 50
	case 10:
		cost = 150
	}
	switch {
	case cost == 0:
		return nil
	case comp.Cash >= cost:
		comp.AdjustCash(-cost)
		return []string{fmt.Sprintf("%s pays $%d for its starting station tokens", comp.Name, cost)}
	case comp.ShareSize == 10:
		comp.TokensDue = cost
		return []string{fmt.Sprintf("%s owes $%d for station tokens — it must raise the money (e.g. `%s loan 1`) before the stock round ends or it goes into liquidation",
			comp.Name, cost, comp.Name)}
	default:
		return []string{fmt.Sprintf("%s cannot afford the $%d station token", comp.Name, cost)}
	}
}

// collectStationTokens makes companies that owe for station tokens pay as soon
// as their treasury allows.
func (gs *GameService) collectStationTokens() []string {
	var effects []string
	for _, name := range gs.companiesOwingTokens() {
		comp := gs.state.Companies[name]
		if comp.Cash < comp.TokensDue {
			continue
		}
		comp.AdjustCash(-comp.TokensDue)
		effects = append(effects, fmt.Sprintf("%s pays $%d for its starting station tokens", name, comp.TokensDue))
		comp.TokensDue = 0
	}
	return effects
}

// liquidateTokenDebtors forces companies still owing for station tokens at the
// end of the stock round into liquidation.
func (gs *GameService) liquidateTokenDebtors() []string {
	var effects []string
	for _, name := range gs.companiesOwingTokens() {
		comp := gs.state.Companies[name]
		effects = append(effects, fmt.Sprintf("%s never paid $%d for its station tokens — forced into liquidation", name, comp.TokensDue))
		effects = append(effects, gs.forceLiquidation(comp)...)
	}
	return effects
}

// companiesOwingTokens lists the companies with unpaid station tokens in
// operating order.
func (gs *GameService) companiesOwingTokens() []string {
	var names []string
	for name, comp := range gs.state.Companies {
		if comp.TokensDue > 0 && comp.Status == "" {
			names = append(names, name)
		}
	}
	gs.state.SortByOperatingOrder(names)
	return names
}

// floatCertShares returns the number of shares a president must hold to float
// a FloatByCert corporation (18USA): the 2-share president certificate.
func floatCertShares(shareSize int) int {
	return game.PresidentCertShares(shareSize)
}

// ---------------------------------------------------------------------------
// End of stock round
// ---------------------------------------------------------------------------

// endOfStockRound applies the profile's end-of-SR market adjustments. The
// companies are processed in operating order.
func (gs *GameService) endOfStockRound() []string {
	rules := gs.rules()
	ops := rules.Ops()
	if !ops.Valid() {
		return nil
	}

	names := make([]string, 0, len(gs.state.Companies))
	for name := range gs.state.Companies {
		names = append(names, name)
	}
	// Operating order, so equal prices after the adjustment keep their rank.
	gs.state.SortByOperatingOrder(names)

	var effects []string
	for _, name := range names {
		comp := gs.state.Companies[name]
		// Engine g_18_usa/round/stock.rb:5 — the SR-end movement iterates
		// `select(&:floated?)`; an unfloated corporation (F10) has no market
		// standing yet and must not take the sold-out bump or pool drop.
		if comp.MarketPos == game.NotOnMarket || !comp.Floated {
			continue
		}
		startPos := comp.MarketPos

		// Sold out (100% player-held): profile bump (1830 up, 1846 right).
		// Engine g_1817#sold_out?: `total_shares > 2` — a 2-share corporation
		// never gets a sold-out bump — and only positive net player holdings
		// count (an open short is not sold out).
		if comp.ShareSize > 2 && gs.soldOutPlayerHeld(name) >= comp.ShareSize {
			if newPos, ok := rules.SoldOutPosition(comp.MarketPos); ok && newPos != comp.MarketPos {
				gs.setMarketPos(comp, newPos)
				effects = append(effects, fmt.Sprintf("%s sold out → $%d", name, ops.Price(newPos)))
			}
		}

		// Pool drop (18USA −2/share, 1846 −1/share, 1830 none). Every share in
		// the pool is bank-held, so the whole pool count moves the price — a
		// company's own unsold stock is never in the pool.
		if pool := gs.state.GetPoolShares(name); pool > 0 && rules.Market.PoolDropsAtSREnd {
			before := ops.Price(comp.MarketPos)
			if newPos, ok := rules.PoolDropPosition(comp.MarketPos, pool); ok && newPos != comp.MarketPos {
				gs.setMarketPos(comp, newPos)
				effects = append(effects, fmt.Sprintf("%s %d pool %s: $%d → $%d", name, pool, plural(pool, "share", "shares"), before, ops.Price(newPos)))
			}
		}

		if comp.MarketPos != startPos {
			comp.Value = ops.Price(comp.MarketPos)
		}
		// 1846 5.26/8: a pool drop to $0 closes the corporation immediately.
		if closed := gs.closeIfZero(comp); len(closed) > 0 {
			effects = append(effects, closed...)
		}
	}
	return effects
}

// endOfStockRoundTransition applies the end-of-SR market adjustments when the
// command being executed LEAVES the stock round (SR→OR/MA/AR). `next SR` never
// calls it: the drop lands after the players had their stock round to buy the
// pool shares. Returns nil outside that transition or when the profile has no
// end-of-SR rules.
func (gs *GameService) endOfStockRoundTransition() []string {
	if gs.state.Round != game.RoundSR {
		return nil
	}
	rules := gs.rules()
	if !rules.Market.Active() ||
		(!rules.Market.PoolDropsAtSREnd && rules.Market.EndOfSRSoldOutSpaces == 0) {
		return nil
	}
	return append(gs.endOfStockRound(), gs.liquidateTokenDebtors()...)
}

// attachSREnd appends the end-of-SR effects to a transition result. The
// effects stay footnotes only — the main message never echoes them.
func attachSREnd(res *game.Result, effects []string) *game.Result {
	if len(effects) == 0 {
		return res
	}
	res.Effects = append(res.Effects, effects...)
	return res
}

// ---------------------------------------------------------------------------
// Presets
// ---------------------------------------------------------------------------

// bankByHand marks a bank size the table chose with `banksize`.
const bankByHand = "hand"

// applyBankPreset sets the bank from the profile when the game has not chosen
// one yet. Returns the applied amount (0 = nothing applied).
func (gs *GameService) applyBankPreset(playerCount int) int {
	presets := gs.rules().Presets
	// A player-count bank (1846) needs the roster and follows it until play
	// starts; a fixed bank (1830) does not.
	bank := presets.Bank
	if len(presets.BankByPlayers) > 0 && playerCount >= 2 {
		if gs.state.BankSetBy == bankByHand {
			return 0
		}
		if bank = presets.BankFor(playerCount); bank == gs.state.BankSize {
			return 0
		}
	} else if gs.state.BankSize != 0 {
		return 0
	}
	if bank <= 0 {
		return 0
	}
	gs.state.BankSize = bank
	return bank
}

// ---------------------------------------------------------------------------
// Private closing
// ---------------------------------------------------------------------------

// closeAllPrivates marks every open private company closed — the convenience
// replacement for the retired phase bookkeeping. Profiles can exempt privates
// that never close and privates that stay open while a corporation owns them.
func (gs *GameService) closeAllPrivates() *game.Result {
	if gs.rules().Chartered.Enabled {
		return game.NewResult(false, "1862 has no private companies", false)
	}
	rules := gs.rules()
	closed := 0
	var effects []string
	for _, private := range gs.state.Privates {
		if private.Closed {
			continue
		}
		if rules.PrivateSurvivesCorporateOwner(private.Name) {
			// The Mail Contract survives when a corporation owns it.
			if _, ownedByCompany := gs.state.Companies[private.Owner]; ownedByCompany {
				continue
			}
		}
		if newRevenue, keepOpen := rules.PrivateKeepOpenRevenue(private.Name); keepOpen {
			if player, isPlayer := gs.state.Players[private.Owner]; isPlayer {
				// The ferry stays open and raises its revenue while a player
				// owns it; the owner's income rises by the difference once.
				if newRevenue > private.Revenue {
					player.Income += newRevenue - private.Revenue
					private.Revenue = newRevenue
					effects = append(effects, fmt.Sprintf("%s stays open — income now $%d; it may no longer be sold to a corporation", private.Name, newRevenue))
				}
				continue
			}
		}
		if gs.closePrivate(private) {
			closed++
		}
	}
	if closed == 0 && len(effects) == 0 {
		return game.NewResult(true, "All privates already closed", false)
	}
	res := game.NewResult(true, fmt.Sprintf("Closed %d %s — no longer paying income", closed, plural(closed, "private", "privates")), true)
	res.Effects = effects
	return res
}
