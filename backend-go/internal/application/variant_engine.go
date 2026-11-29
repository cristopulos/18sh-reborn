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
	"sort"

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

func saleKey(player, company string) string { return player + "|" + company }

// shortSaleKey namespaces the F17 short-sale marker inside SaleBundles. Only
// shorts write it and only the short-purchase guard reads it, so the plain
// saleKey consumers (1830 no-rebuy, 1846 one bundle) can never collide.
func shortSaleKey(player, company string) string { return "short|" + saleKey(player, company) }

// shortPurchaseBan returns the 18USA §11.2 prohibition message when the buyer
// shorted the corporation in the current stock round, or "" when the purchase
// is allowed. Covering is a purchase, so it is banned by the same message.
func (gs *GameService) shortPurchaseBan(buyer, company string) string {
	if !gs.rules().ShortsEnabled {
		return ""
	}
	if gs.state.SaleBundles[shortSaleKey(buyer, company)] != gs.roundToken() {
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
	if pos != game.NotOnMarket {
		// Seniority stamp: the operating order resolves same-price ties by
		// who occupied the printed price first.
		gs.state.StampMarketPosition(comp)
	}
	ops := gs.rules().Ops()
	if pos != game.NotOnMarket && ops.Valid() && ops.Zones(pos).Endgame {
		// `e` cell: the price has entered the endgame zone. The profile's
		// EndgameTiming decides when play actually stops.
		gs.state.EndgameTriggered = true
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

// floatThreshold is the number of player-held shares needed to float.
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
// variants included) — the bank pool only holds player-sold shares and the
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
func (gs *GameService) effectiveCertLimit() int {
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

// checkPurchaseLimits validates certificate, ownership and 1830 no-rebuy
// rules before a buy mutates state.
func (gs *GameService) checkPurchaseLimits(buyer, company string, count int) string {
	rules := gs.rules()
	if _, isPlayer := gs.state.Players[buyer]; !isPlayer {
		return ""
	}

	// 1830: a seller cannot re-buy the same corporation until the next SR.
	if rules.Market.NoRebuySameSR {
		if gs.state.SaleBundles[saleKey(buyer, company)] == gs.roundToken() {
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
	if limit := gs.effectiveCertLimit(); limit > 0 && !exempt {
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

	// 1830: no selling in the first stock round.
	if rules.Market.NoSaleFirstSR && gs.state.Round == game.RoundSR && gs.state.RoundNumber == 1 {
		return fmt.Sprintf("%s: no share sales in the first stock round", rules.Variant)
	}

	// 1830: pool cap (50% of the company). The bank pool is the bank's
	// holding bucket — it includes any stock the company passed to the bank at
	// the float plus everything players sold.
	if limitPercent := rules.Market.PoolShareLimitPercent; limitPercent > 0 {
		maxPool := (comp.ShareSize*limitPercent + 99) / 100
		if pool := gs.state.GetPoolShares(company); pool+count > maxPool {
			return fmt.Sprintf("%s: the bank pool can hold at most %d %s %s (%d already there)", rules.Variant, maxPool, company, plural(maxPool, "share", "shares"), pool)
		}
	}

	// 1846: one sale bundle per corporation per turn (approximated per SR).
	if rules.Market.MustSellInBlocks {
		if gs.state.SaleBundles[saleKey(seller, company)] == gs.roundToken() {
			return fmt.Sprintf("%s already sold %s this turn — 1846 sells one bundle per corporation", seller, company)
		}
	}

	// 1846 SELL_AFTER :p_any_operate.
	if rules.Market.OthersRequireOperated {
		if seller == comp.President {
			if rules.Market.PresidentSellAnytime && gs.state.Round == game.RoundSR && gs.state.RoundNumber <= 1 {
				return fmt.Sprintf("%s: the president cannot sell %s in the first stock round", seller, company)
			}
		} else if !comp.Operated {
			return fmt.Sprintf("%s has not operated yet — only its president may sell before then", company)
		}
	}

	return ""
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
}

// ---------------------------------------------------------------------------
// Float
// ---------------------------------------------------------------------------

// maybeAutoFloat floats a company when a purchase reaches the profile's float
// condition: 1830 60%, 1889 50%, 1846 20% player-held, or — for FloatByCert
// profiles (18USA) — when the president reaches the president-certificate size.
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
	} else if gs.playerHeld(company) < floatThreshold(comp.ShareSize, rules.Float.Percent) {
		return nil
	}

	comp.Floated = true
	var effects []string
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
		// The float ends the company's possession of its unissued stock: any
		// remaining shares pass to the bank pool (the bank is the only other
		// shareholder entity). Post-float purchases then draw from the pool at
		// market price through the default buy branch.
		moved := 0
		if rules.Market.IPOSource == game.IPOSourceEscrow {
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
	gs.state.RefreshCertLimit()
	return effects
}

// floatCertShares returns the number of shares a president must hold to float
// a FloatByCert corporation (18USA): 1 share for 2-share corps, 2 shares for
// 5- and 10-share corps.
func floatCertShares(shareSize int) int {
	return game.PresidentCertShares(shareSize)
}

// ---------------------------------------------------------------------------
// End of stock round
// ---------------------------------------------------------------------------

// endOfStockRound applies the profile's end-of-SR market adjustments. The
// effect order is price-descending for 1846 and company-name ascending for the
// other variants.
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
	sort.Strings(names)
	if rules.Market.PriceOrderAtSREnd {
		sort.SliceStable(names, func(i, j int) bool {
			return gs.state.Companies[names[i]].Value > gs.state.Companies[names[j]].Value
		})
	}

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
	return gs.endOfStockRound()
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

// applyBankPreset sets the bank from the profile when the game has not chosen
// one yet. Returns the applied amount (0 = nothing applied).
func (gs *GameService) applyBankPreset(playerCount int) int {
	rules := gs.rules()
	if gs.state.BankSize != 0 {
		return 0
	}
	// A player-count bank (1846) needs the roster; a fixed bank (1830) does not.
	bank := rules.Presets.Bank
	if playerCount >= 2 && len(rules.Presets.BankByPlayers) > 0 {
		bank = rules.Presets.BankFor(playerCount)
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
	rules := gs.rules()
	closed := 0
	for _, private := range gs.state.Privates {
		if private.Closed {
			continue
		}
		if rules.PrivateNeverCloses(private.Name) {
			continue
		}
		if rules.PrivateSurvivesCorporateOwner(private.Name) {
			// The Mail Contract survives when a corporation owns it.
			if _, ownedByCompany := gs.state.Companies[private.Owner]; ownedByCompany {
				continue
			}
		}
		private.Closed = true
		closed++
	}
	if closed == 0 {
		return game.NewResult(true, "All privates already closed", false)
	}
	return game.NewResult(true, fmt.Sprintf("Closed %d %s — no longer paying income", closed, plural(closed, "private", "privates")), true)
}
