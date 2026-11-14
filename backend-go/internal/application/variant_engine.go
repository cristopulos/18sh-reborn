// internal/application/variant_engine.go
//
// Phase F2/F3 engine helpers: 1830 full-capitalization float, 1846 incremental
// float, profile-driven sale/dividend/end-of-SR movement, certificate and
// ownership limits, phase bookkeeping and the 1846 private draft.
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
	"18sh-backend/internal/domain/game/variants"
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
	if gs.rules().Market.Type != game.MarketGrid || pos == game.NotOnMarket {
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
	rules := gs.rules()
	if !rules.Market.Active() {
		// Tracker mode: shares live in the company's own treasury.
		return gs.state.GetSharesHeld(company, company)
	}
	switch {
	case rules.Market.Type == game.MarketGrid:
		return gs.state.GetSharesHeld(game.IPOOwner, company)
	case rules.Float.Mode == game.FloatIncremental && rules.Float.AutoFloatOnBuy:
		// 1846: the shares sit in the corporation's own treasury.
		return gs.state.GetSharesHeld(company, company)
	default:
		// 18USA: inside the bank pool.
		return gs.state.GetPoolShares(company)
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
func validPhase(variant string, phase int) bool {
	switch variant {
	case "1830":
		return phase >= 2 && phase <= 7 // 2–6 and D (=7)
	case "1889 Shikkoku":
		return phase >= 2 && phase <= 7 // 2–6 and D (=7)
	case "1846":
		return phase >= 1 && phase <= 4
	default:
		return false
	}
}

// ---------------------------------------------------------------------------
// 1846 private draft
// ---------------------------------------------------------------------------

// startDraftRound builds the draft deck and opens the draft.
func (gs *GameService) startDraftRound() *game.Result {
	if !gs.rules().DraftEnabled {
		return game.NewResult(false, "Draft rounds are only available in 1846", false)
	}
	if gs.state.Draft != nil && gs.state.Draft.Active {
		return game.NewResult(false, "A draft is already in progress", false)
	}
	if len(gs.state.Players) < 2 {
		return game.NewResult(false, "The private draft needs at least 2 players", false)
	}

	order := game.SeatingReversed(gs.state.TurnOrder)
	if len(order) == 0 {
		names := make([]string, 0, len(gs.state.Players))
		for name := range gs.state.Players {
			names = append(names, name)
		}
		sort.Strings(names)
		order = game.SeatingReversed(names)
	}

	var privates []*game.PrivateCompany
	if gs.state.Auction != nil && len(gs.state.Auction.Companies) > 0 {
		// Re-draft: only the still-unowned privates go back into the deck.
		for _, card := range gs.state.Auction.Companies {
			if card.Owner == "" {
				privates = append(privates, card)
			}
		}
		if len(privates) == 0 {
			return game.NewResult(false, "All private companies are already owned — no draft needed", false)
		}
	} else {
		privates = variants.GetPrivateCompanies("1846")
		// Register the privates in the auction record so ownership, certificate
		// counting and scoring see them (the auction flow itself is not used).
		gs.state.Auction = &game.AuctionState{
			Active:     false,
			Companies:  privates,
			Bids:       map[string][]game.Bid{},
			BidderCash: map[string]int{},
			Status:     game.AuctionInactive,
		}
	}

	deck := append([]*game.PrivateCompany{}, privates...)
	passCards := 0
	if len(order) > 2 {
		passCards = len(order)
	}
	for i := 0; i < passCards; i++ {
		deck = append(deck, &game.PrivateCompany{Name: game.PassCardName})
	}

	visibleCount := len(order) + 2
	if len(order) == 2 {
		// 2-player variant: every card is visible.
		visibleCount = len(deck)
	}
	if visibleCount > len(deck) {
		visibleCount = len(deck)
	}

	draft := &game.DraftState{
		Active:  true,
		Order:   order,
		Deck:    deck[visibleCount:],
		Visible: deck[:visibleCount],
	}
	gs.state.Draft = draft
	gs.state.Round = game.RoundDraft

	res := game.NewResult(true, fmt.Sprintf("Draft round started — order: %s | visible: %s",
		strings.Join(order, " → "), draftVisibleNames(draft)), true)
	res.Effects = append(res.Effects, gs.draftEndPhaseEffects()...)
	return res
}

// draftVisibleNames renders the visible batch.
func draftVisibleNames(d *game.DraftState) string {
	if d == nil || len(d.Visible) == 0 {
		return "none"
	}
	names := make([]string, 0, len(d.Visible))
	for _, card := range d.Visible {
		names = append(names, card.Name)
	}
	return strings.Join(names, ", ")
}

// draftCurrentPlayer returns whose pick it is.
func (gs *GameService) draftCurrentPlayer(d *game.DraftState) string {
	if len(d.Order) == 0 {
		return ""
	}
	return d.Order[d.TurnIndex%len(d.Order)]
}

// draftAdvanceTurn moves to the next player (fixed reverse seating order).
func (gs *GameService) draftAdvanceTurn(d *game.DraftState) {
	if len(d.Order) == 0 {
		return
	}
	d.TurnIndex = (d.TurnIndex + 1) % len(d.Order)
	if d.TurnIndex == 0 {
		d.Cycle++
	}
}

// draftBatchSize is the visible batch size: players + 2 cards (the 2-player
// variant reveals everything).
func draftBatchSize(orderSize int, deckSize int) int {
	if orderSize <= 2 {
		return deckSize
	}
	return orderSize + 2
}

// draftEndPhaseEffects activates the final-card buy-or-pass phase when only
// one non-pass card is left. The card is moved face-up if it is still hidden.
func (gs *GameService) draftEndPhaseEffects() []string {
	d := gs.state.Draft
	if d == nil || !d.Active || d.LastCard != "" {
		return nil
	}

	nonPass := 0
	var last *game.PrivateCompany
	for _, card := range d.Visible {
		if card.Name != game.PassCardName {
			nonPass++
			last = card
		}
	}
	for _, card := range d.Deck {
		if card.Name != game.PassCardName {
			nonPass++
		}
	}
	if nonPass != 1 || last == nil {
		return nil
	}

	d.LastCard = last.Name
	d.LastCardPrice = last.FaceValue
	d.Passes = 0
	return []string{fmt.Sprintf("%s is the last private: buy at $%d or pass (−$10 per pass, forced at $0)",
		last.Name, d.LastCardPrice)}
}

// draftRefill re-fills the visible batch after a pick: the remaining visible
// cards rotate to the bottom of the deck, then the batch is topped up from the
// top of the deck.
func (gs *GameService) draftRefill() {
	d := gs.state.Draft
	if d == nil || !d.Active {
		return
	}
	batch := draftBatchSize(len(d.Order), len(d.Deck)+len(d.Visible))
	if batch <= 0 {
		return
	}
	d.Deck = append(d.Deck, d.Visible...)
	d.Visible = nil
	for len(d.Visible) < batch && len(d.Deck) > 0 {
		d.Visible = append(d.Visible, d.Deck[0])
		d.Deck = d.Deck[1:]
	}
}

// draftPick executes a draft pick by the acting player.
func (gs *GameService) draftPick(params map[string]interface{}) *game.Result {
	d := gs.state.Draft
	if d == nil || !d.Active {
		return game.NewResult(false, "No draft in progress (use: next draft)", false)
	}

	player := strings.ToUpper(getString(params, "player"))
	cardName := strings.ToUpper(getString(params, "company"))
	current := gs.draftCurrentPlayer(d)
	if player == "" {
		player = current
	}
	if player != current {
		return game.NewResult(false, fmt.Sprintf("It is %s's draft turn", current), false)
	}
	if cardName == "" {
		return game.NewResult(false, "Draft requires a card (use: <player> draft <card>)", false)
	}

	// Find the card in the visible batch.
	idx := -1
	for i, card := range d.Visible {
		if card.Name == cardName {
			idx = i
			break
		}
	}
	if idx < 0 {
		return game.NewResult(false, fmt.Sprintf("%s is not in the visible draft batch", cardName), false)
	}
	card := d.Visible[idx]

	price := card.FaceValue
	if d.LastCard == card.Name {
		price = d.LastCardPrice
	}

	// Pass card: no cost, no ownership.
	if card.Name == game.PassCardName {
		d.Visible = append(d.Visible[:idx], d.Visible[idx+1:]...)
		gs.draftRefill()
		gs.draftAdvanceTurn(d)
		res := game.NewResult(true, fmt.Sprintf("%s passes", player), true)
		res.Actor = player
		res.Effects = append(res.Effects, gs.draftEndPhaseEffects()...)
		return res
	}

	playerObj := gs.state.Players[player]
	if playerObj == nil {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", player), false)
	}
	if playerObj.Cash < price {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d for %s (has $%d)", player, price, card.Name, playerObj.Cash), false)
	}

	playerObj.AdjustCash(-price)
	card.Owner = player
	card.SoldFor = price
	playerObj.Income += card.Revenue

	var effects []string
	effects = append(effects, fmt.Sprintf("%s drafts %s for $%d", player, card.Name, price))
	if card.Revenue > 0 {
		effects = append(effects, fmt.Sprintf("%s income +$%d", player, card.Revenue))
	}
	if card.Treasury > 0 {
		effects = append(effects, fmt.Sprintf("%s treasury $%d + 2-train (trains not modelled)", card.Name, card.Treasury))
	}

	d.Visible = append(d.Visible[:idx], d.Visible[idx+1:]...)
	if d.LastCard == card.Name {
		d.LastCard = ""
		d.LastCardPrice = 0
		d.Passes = 0
	}
	gs.draftRefill()
	gs.draftAdvanceTurn(d)

	if len(d.Visible) == 0 && len(d.Deck) == 0 {
		d.Active = false
		gs.state.Round = game.RoundSR
		effects = append(effects, "Draft complete — all privates are owned")
	} else {
		effects = append(effects, gs.draftEndPhaseEffects()...)
	}

	res := game.NewResult(true, strings.Join(effects, " | "), true)
	res.Actor = player
	res.Effects = effects
	return res
}

// draftPass lowers the last-card price by $10 (forced at $0).
func (gs *GameService) draftPass(player string) *game.Result {
	d := gs.state.Draft
	if d == nil || !d.Active {
		return game.NewResult(false, "No draft in progress", false)
	}
	if d.LastCard == "" {
		return game.NewResult(false, "You must pick a card — passing is only possible on the last private", false)
	}
	current := gs.draftCurrentPlayer(d)
	if player != "" {
		if upper := strings.ToUpper(player); upper != current {
			return game.NewResult(false, fmt.Sprintf("It is %s's draft turn", current), false)
		}
	}

	d.LastCardPrice -= 10
	if d.LastCardPrice <= 0 {
		d.LastCardPrice = 0
		// Forced acquisition at $0: hand the card to the acting player.
		for i, card := range d.Visible {
			if card.Name == d.LastCard {
				owner := gs.state.Players[current]
				if owner != nil {
					card.Owner = current
					card.SoldFor = 0
					owner.Income += card.Revenue
				}
				d.Visible = append(d.Visible[:i], d.Visible[i+1:]...)
				break
			}
		}
		compName := d.LastCard
		d.LastCard = ""
		d.LastCardPrice = 0
		d.Passes = 0
		gs.draftRefill()
		gs.draftAdvanceTurn(d)
		if len(d.Visible) == 0 && len(d.Deck) == 0 {
			d.Active = false
			gs.state.Round = game.RoundSR
		}
		res := game.NewResult(true, fmt.Sprintf("%s is forced to take %s at $0", current, compName), true)
		res.Actor = current
		return res
	}

	gs.draftAdvanceTurn(d)
	res := game.NewResult(true, fmt.Sprintf("%s passes — %s drops to $%d", current, d.LastCard, d.LastCardPrice), true)
	res.Actor = current
	return res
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
	if !ok || !validPhase(rules.Variant, phase) {
		return game.NewResult(false, fmt.Sprintf("Unknown phase %q for %s", raw, rules.Variant), false)
	}

	gs.state.Phase = phase
	line := fmt.Sprintf("Phase %d", phase)
	var effects []string

	// Profiles with a private-closing phase mark them closed as a bookkeeping
	// reminder (1846 Phase III, 1889 first 5-train). No income/train effects.
	if rules.PrivateClosePhase > 0 && phase >= rules.PrivateClosePhase && gs.state.Auction != nil {
		exempt := make(map[string]bool, len(rules.PrivateCloseExempt))
		for _, name := range rules.PrivateCloseExempt {
			exempt[name] = true
		}
		closed := 0
		for _, private := range gs.state.Auction.Companies {
			if exempt[private.Name] {
				continue
			}
			if rules.Variant == "1846" && private.Name == "MAIL" {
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
