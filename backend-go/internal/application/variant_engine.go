// internal/application/variant_engine.go
//
// Phase F2/F3 engine helpers: 1830 full-capitalization float, 1846 incremental
// float, profile-driven sale/dividend/end-of-SR movement, certificate and
// ownership limits, and phase bookkeeping.
//
// All rule constants come from
// Agents/2026-11-14-18xx-18usa-compliance-scan/1830-1846-constants.md.
package application

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

// playerHeld returns the number of shares of a company held by players
// (POOL, IPO, treasury and companies are excluded).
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

// roundToken is the identity of the current stock round ("SR3"); sale-tracking
// resets automatically when the token changes.
func (gs *GameService) roundToken() string {
	return fmt.Sprintf("%s%d", gs.state.Round, gs.state.RoundNumber)
}

func saleKey(player, company string) string { return player + "|" + company }

// setMarketPos is the single place that moves a company on the market: it
// keeps the derived broadcast row/col in sync for grid markets.
func (gs *GameService) setMarketPos(comp *entity.Company, pos int) {
	comp.MarketPos = pos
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
func (gs *GameService) ipoSharesHeld(company string) int {
	switch gs.rules().Market.IPOSource {
	case game.IPOSourceEscrow:
		return gs.state.GetSharesHeld(game.IPOOwner, company)
	case game.IPOSourcePool:
		return gs.state.GetPoolShares(company)
	default:
		// 1846 incremental / tracker mode: the corporation's own treasury.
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

// ownershipCap returns the maximum shares a player may hold (0 = uncapped).
func (gs *GameService) ownershipCap(company string) int {
	rules := gs.rules()
	percent := rules.Presidency.MaxOwnershipPercent
	if percent <= 0 {
		return 0
	}
	if gs.state.PlayerCountForLimit() == 2 && rules.Presidency.MaxOwnershipTwoPlayerPercent > 0 {
		percent = rules.Presidency.MaxOwnershipTwoPlayerPercent
	}
	comp := gs.state.Companies[company]
	if comp == nil {
		return 0
	}
	if gs.buyExemptFromLimits(company) {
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

	// Ownership cap (1830/1846).
	if capShares := gs.ownershipCap(company); capShares > 0 {
		after := gs.state.GetSharesHeld(buyer, company) + count
		if after > capShares {
			return fmt.Sprintf("%s cannot hold more than %d %s share(s) (would hold %d)", buyer, capShares, company, after)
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

	// 1830: pool cap (50% of the company).
	if limitPercent := rules.Market.PoolShareLimitPercent; limitPercent > 0 {
		maxPool := (comp.ShareSize*limitPercent + 99) / 100
		if pool := gs.state.GetPoolShares(company); pool+count > maxPool {
			return fmt.Sprintf("%s: the bank pool can hold at most %d %s share(s) (%d already there)", rules.Variant, maxPool, company, pool)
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
	res.Message += " | " + line
	res.Effects = append(res.Effects, line)
}

// ---------------------------------------------------------------------------
// Float
// ---------------------------------------------------------------------------

// floatFullCapitalization floats a 1830 corporation: treasury receives
// shareSize × par in one go; any pre-float escrow is subsumed by that amount.
func (gs *GameService) floatFullCapitalization(comp *entity.Company) *game.Result {
	rules := gs.rules()
	threshold := floatThreshold(comp.ShareSize, rules.Float.Percent)
	held := gs.playerHeld(comp.Name)
	if held < threshold {
		return game.NewResult(false, fmt.Sprintf(
			"%s floats automatically at %d%% (%d of %d shares) — %d held",
			comp.Name, rules.Float.Percent, threshold, comp.ShareSize, held), false)
	}
	if comp.Floated {
		return game.NewResult(false, fmt.Sprintf("%s is already floated", comp.Name), false)
	}

	comp.Floated = true
	capital := comp.ShareSize * comp.Par
	comp.AdjustCash(capital)
	comp.Escrow = 0

	res := game.NewResult(true, fmt.Sprintf(
		"%s floats (full capitalization): treasury $%d (%d × par $%d)",
		comp.Name, capital, comp.ShareSize, comp.Par), true)
	res.Actor = comp.Name
	res.Effects = append(res.Effects, gs.refreshCompanyHoldings(comp.Name)...)
	gs.state.RefreshCertLimit()
	return res
}

// maybeAutoFloat floats a company when a purchase reaches the profile's float
// percentage (1830 60%, 1846 20%).
func (gs *GameService) maybeAutoFloat(company string) []string {
	rules := gs.rules()
	comp := gs.state.Companies[company]
	if comp == nil || comp.Floated || !rules.Float.AutoFloatOnBuy {
		return nil
	}
	if comp.MarketPos == game.NotOnMarket || comp.Par == 0 {
		return nil
	}
	threshold := floatThreshold(comp.ShareSize, rules.Float.Percent)
	if gs.playerHeld(company) < threshold {
		return nil
	}

	comp.Floated = true
	var effects []string
	switch rules.Float.Mode {
	case game.FloatFull:
		capital := comp.ShareSize * comp.Par
		comp.AdjustCash(capital)
		comp.Escrow = 0
		effects = append(effects, fmt.Sprintf(
			"%s floats (%d%% held) — full capitalization, treasury $%d (%d × par $%d)",
			company, rules.Float.Percent, capital, comp.ShareSize, comp.Par))
	case game.FloatIncremental:
		effects = append(effects, fmt.Sprintf(
			"%s floats (%d%% held) — incremental capitalization, treasury $%d",
			company, rules.Float.Percent, comp.Cash))
	}
	gs.state.RefreshCertLimit()
	return effects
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
		if comp.MarketPos == game.NotOnMarket {
			continue
		}
		startPos := comp.MarketPos

		// Sold out (100% player-held): profile bump (1830 up, 1846 right).
		if gs.playerHeld(name) >= comp.ShareSize {
			if newPos, ok := rules.SoldOutPosition(comp.MarketPos); ok && newPos != comp.MarketPos {
				gs.setMarketPos(comp, newPos)
				effects = append(effects, fmt.Sprintf("%s sold out → $%d", name, ops.Price(newPos)))
			}
		}

		// Pool drop (18USA −2/share, 1846 −1/share, 1830 none).
		if pool := gs.state.GetPoolShares(name); pool > 0 && rules.Market.PoolDropsAtSREnd {
			before := ops.Price(comp.MarketPos)
			if newPos, ok := rules.PoolDropPosition(comp.MarketPos, pool); ok && newPos != comp.MarketPos {
				gs.setMarketPos(comp, newPos)
				effects = append(effects, fmt.Sprintf("%s %d pool share(s): $%d → $%d", name, pool, before, ops.Price(newPos)))
			}
		}

		if comp.MarketPos != startPos {
			comp.Value = ops.Price(comp.MarketPos)
		}
	}
	return effects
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
// Phase bookkeeping
// ---------------------------------------------------------------------------

// parsePhase converts a phase token ("3", "III", "D") into a number.
func parsePhase(raw string) (int, bool) {
	token := strings.ToUpper(strings.TrimSpace(raw))
	switch token {
	case "I":
		return 1, true
	case "II":
		return 2, true
	case "III":
		return 3, true
	case "IV":
		return 4, true
	case "V":
		return 5, true
	case "VI":
		return 6, true
	case "D":
		return 7, true
	}
	n, err := strconv.Atoi(token)
	if err != nil {
		return 0, false
	}
	return n, true
}

// validPhase reports whether the phase exists in the variant's phase list.
func validPhase(rules game.RulesProfile, phase int) bool {
	return rules.PhaseValid(phase)
}

// ---------------------------------------------------------------------------
// Phase command
// ---------------------------------------------------------------------------

// setPhase records the current game phase (bookkeeping only — the tracker has
// no trains/tiles, so phases gate nothing but the 1846 private closing).
func (gs *GameService) setPhase(params map[string]interface{}) *game.Result {
	rules := gs.rules()
	if !rules.PhasesEnabled {
		return game.NewResult(false, fmt.Sprintf("Phases are only tracked for 1830, 1846 and 1889 (variant is %s)", rules.Variant), false)
	}
	raw := getString(params, "phase")
	phase, ok := parsePhase(raw)
	if !ok || !validPhase(rules, phase) {
		return game.NewResult(false, fmt.Sprintf("Unknown phase %q for %s", raw, rules.Variant), false)
	}

	gs.state.Phase = phase
	line := fmt.Sprintf("Phase %d", phase)
	var effects []string

	// Profiles with a private-closing phase mark them closed as a bookkeeping
	// reminder (1846 Phase III, 1889 first 5-train). No income/train effects.
	if rules.PrivateClosePhase > 0 && phase >= rules.PrivateClosePhase {
		closed := 0
		for _, private := range gs.state.Privates {
			if rules.PrivateNeverCloses(private.Name) {
				continue
			}
			if rules.PrivateSurvivesCorporateOwner(private.Name) {
				// The Mail Contract survives when a corporation owns it.
				if _, ownedByCompany := gs.state.Companies[private.Owner]; ownedByCompany {
					continue
				}
			}
			if !private.Closed {
				private.Closed = true
				closed++
			}
		}
		if closed > 0 {
			effects = append(effects, fmt.Sprintf("Phase %d: %d private company/companies close (bookkeeping only)", phase, closed))
		}
	}

	res := game.NewResult(true, line, true)
	res.Effects = effects
	if len(effects) > 0 {
		res.Message += " | " + strings.Join(effects, " | ")
	}
	return res
}
