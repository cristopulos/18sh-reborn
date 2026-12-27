// internal/application/rules_1862.go
//
// The 1862 Railway Mania engine: par/bid and chartered vs unchartered
// corporations, treasury and IPO share channels, per-share selling with
// ignore-one/ignore-two cells, Hudson manoeuvres, token choice, trainless
// half-value shares, bankruptcies and (in the same file below) refinance,
// mergers, option shares and the LNER.
//
// Everything is gated by the profile's Chartered rule so every other variant
// keeps its exact previous behavior. Spec: docs/1862-rules-plan.md; source of
// truth where the plan is vague: lib/engine/game/g_1862/game.rb.
package application

import (
	"fmt"
	"sort"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// ---------------------------------------------------------------------------
// Gates and helpers
// ---------------------------------------------------------------------------

func (gs *GameService) is1862() bool { return gs.rules().Chartered.Enabled }

// require1862 rejects a command outside 1862 with a clear message.
func (gs *GameService) require1862(feature string) *game.Result {
	if gs.is1862() {
		return nil
	}
	return game.NewResult(false, fmt.Sprintf("%s is only available in 1862", feature), false)
}

func sortedPlayerNames1862(players map[string]*entity.Player) []string {
	names := make([]string, 0, len(players))
	for name := range players {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// resolveCompany1862 resolves a typed token to an existing 1862 corporation
// name (exact match first), then to its canonical palette ticker.
func (gs *GameService) resolveCompany1862(raw string) (string, bool) {
	token := strings.ToUpper(strings.TrimSpace(raw))
	if token == "" {
		return "", false
	}
	if _, ok := gs.state.Companies[token]; ok {
		return token, true
	}
	for _, name := range sortedCompanyNames(gs.state.Companies) {
		if strings.EqualFold(name, token) {
			return name, true
		}
	}
	return game.CanonicalTicker1862(token)
}

// presidencyShares1862 is the number of shares covered by the director
// certificate (30% of a 10-share corporation = 3 shares).
func (gs *GameService) presidencyShares1862(comp *entity.Company) int {
	percent := gs.rules().Chartered.DirectorPercent
	if percent <= 0 {
		percent = 30
	}
	shares := comp.ShareSize * percent / 100
	if shares < 1 {
		shares = 1
	}
	return shares
}

// ---------------------------------------------------------------------------
// par <price> [president] [bid <n>] [unchartered]
// ---------------------------------------------------------------------------

func (gs *GameService) setPar1862(company string, params map[string]interface{}, rules game.RulesProfile) *game.Result {
	canonical, ok := game.CanonicalTicker1862(company)
	if !ok {
		return game.NewResult(false, fmt.Sprintf("%s is not an 1862 corporation — use %s",
			strings.ToUpper(company), strings.Join(game.Tickers1862(), ", ")), false)
	}
	company = canonical

	amount := getInt(params, "amount")
	unchartered := getBool(params, "unchartered")
	president := strings.ToUpper(strings.TrimSpace(getString(params, "president")))
	bid := getInt(params, "bid")
	_, hasBid := params["bid"]

	if existing := gs.state.Companies[company]; existing != nil && existing.Par > 0 && existing.Status != game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf(
			"%s is already trading — its par cannot change (use: %s value <price> to correct the price)", company, company), false)
	}

	pos, par, snapOK := game.SnapPar1862(amount, unchartered)
	if !snapOK {
		menu := game.ParPrices1862Chartered()
		kind := "chartered"
		if unchartered {
			menu = game.ParPrices1862Unchartered()
			kind = "unchartered"
		}
		return game.NewResult(false, fmt.Sprintf("%s par must be one of the %s par prices %s",
			company, kind, formatParMenu(menu)), false)
	}

	if president == "" {
		return game.NewResult(false, fmt.Sprintf("%s par: name the president — %s par %d <player>%s",
			company, company, par, map[bool]string{true: " unchartered", false: ""}[unchartered]), false)
	}
	player := gs.state.Players[president]
	if player == nil {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", president), false)
	}
	if player.Bankrupt {
		return game.NewResult(false, fmt.Sprintf("%s is out of the game", president), false)
	}

	if hasBid && unchartered {
		return game.NewResult(false, "bid is only for chartered corporations — an unchartered start pays no bid", false)
	}
	if hasBid && bid%5 != 0 {
		return game.NewResult(false, fmt.Sprintf("The bid must be a multiple of $5 (got $%d)", bid), false)
	}
	if bid < 0 {
		return game.NewResult(false, "The bid cannot be negative", false)
	}

	director := rules.Chartered.DirectorPercent
	if director <= 0 {
		director = 30
	}
	directorShares := 10 * director / 100
	directorCost := par * directorShares
	need := directorCost
	if hasBid {
		need += bid
		maxBid := player.Cash - directorCost
		if bid > maxBid {
			return game.NewResult(false, fmt.Sprintf(
				"%s can bid at most $%d at par $%d (cash $%d − 3 × par $%d)", president, maxBid, par, player.Cash, par), false)
		}
	}
	if player.Cash < need {
		if hasBid {
			return game.NewResult(false, fmt.Sprintf(
				"%s needs $%d to open %s at par $%d with the $%d bid (director certificate = %d × par)",
				president, need, company, par, bid, directorShares), false)
		}
		return game.NewResult(false, fmt.Sprintf(
			"%s needs $%d to open %s at par $%d (director certificate = %d × par)",
			president, need, company, par, directorShares), false)
	}
	if limit := gs.effectiveCertLimit(); limit > 0 {
		if after := gs.state.GetCertCount(president) + 1; after > limit {
			return game.NewResult(false, fmt.Sprintf("%s would hold %d certificates (currently %d, limit %d)",
				president, after, gs.state.GetCertCount(president), limit), false)
		}
	}

	// LNER: unstarted corporations leave the game; no new company may start.
	if gs.state.LNERFormed {
		return game.NewResult(false, "The LNER has formed — no new corporations can start", false)
	}

	// All checks passed — mutate.
	lockEffects := gs.lockRoster()
	var comp *entity.Company
	if existing := gs.state.Companies[company]; existing != nil {
		comp = existing
		gs.state.ClearCompanyShares(company)
		gs.state.ClearCompanyShorts(company)
		comp.Cash = 0
		comp.Value = 0
		comp.Income = 0
		comp.LastRevenue = 0
		comp.Operated = false
		comp.Floated = false
		comp.Par = 0
		comp.President = ""
		comp.Secure = false
		comp.Loans = 0
		comp.InterestDue = 0
		comp.TokensDue = 0
		comp.Escrow = 0
		comp.Status = ""
		comp.LastCert = ""
		comp.EToken = false
		comp.OperatedTurns = 0
		comp.Done = false
		comp.Chartered = false
		comp.Trainless = false
		comp.Receivership = false
		comp.Tokens = 0
		comp.OriginalPar = 0
		comp.ShareSize = 10
		comp.MarketCell = nil
	} else {
		comp = entity.NewCompany(company, 0, 10)
		gs.state.AddCompany(comp)
	}

	comp.ShareSize = 10
	comp.Par = par
	comp.Value = par
	comp.Chartered = !unchartered
	gs.setMarketPos(comp, pos)
	comp.President = president
	comp.Trainless = true // 6.5.4: a company starts with a train permit, not a train
	comp.Receivership = false
	comp.Tokens = 0
	comp.Done = false
	comp.Operated = false
	comp.Status = ""
	comp.Floated = false
	if unchartered {
		_, original := game.SnapDownPar1862(par)
		comp.OriginalPar = original
	} else {
		comp.OriginalPar = par
	}
	gs.state.IssueInitialShares(comp)
	// Director certificate: 3 shares from the company to the president.
	gs.state.AddShares(company, company, -directorShares)
	gs.state.AddShares(president, company, directorShares)
	player.AdjustCash(-directorCost)
	if unchartered {
		comp.AdjustCash(directorCost)
	}
	if hasBid {
		player.AdjustCash(-bid)
	}

	var colorEffects []string
	if !gs.state.AssignVariantColor(comp) {
		colorEffects = append(colorEffects, fmt.Sprintf("%s is not an official %s ticker — no canonical color", company, rules.Variant))
	}
	if gs.state.Round == game.RoundSR {
		gs.state.SaleBundles[formedKey(company)] = gs.roundToken()
	}

	kind := "chartered"
	if unchartered {
		kind = "unchartered"
	}
	res := game.NewResult(true, fmt.Sprintf("%s par set to $%d (%s)", company, par, kind), true)
	res.Actor = company
	res.Effects = append(res.Effects, lockEffects...)
	res.Effects = append(res.Effects, colorEffects...)
	if hasBid {
		res.Effects = append(res.Effects, fmt.Sprintf("%s wins the obligation with a $%d bid and buys the %d-share director certificate for $%d",
			president, bid, directorShares, directorCost))
	} else if unchartered {
		res.Effects = append(res.Effects, fmt.Sprintf("%s buys the %d-share director certificate for $%d into the company treasury",
			president, directorShares, directorCost))
	} else {
		res.Effects = append(res.Effects, fmt.Sprintf("%s buys the %d-share director certificate for $%d (paid to the bank)",
			president, directorShares, directorCost))
	}
	res.Effects = append(res.Effects, fmt.Sprintf("%s opens at market position %d", company, pos),
		fmt.Sprintf("%s has no train yet: its shares count at half price until it earns revenue or you type `%s trainless`", company, company))
	return res
}

// ---------------------------------------------------------------------------
// Buying shares
// ---------------------------------------------------------------------------

func (gs *GameService) buyShares1862(params map[string]interface{}) *game.Result {
	buyer := strings.ToUpper(strings.TrimSpace(getString(params, "buyer")))
	rawCompany := getString(params, "company")
	count := getInt(params, "count")
	price, priced := typedPrice(params)
	source := strings.ToUpper(strings.TrimSpace(getString(params, "source")))
	rules := gs.rules()

	company, ok := gs.resolveCompany1862(rawCompany)
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", strings.ToUpper(rawCompany)), false)
	}
	comp := gs.state.Companies[company]
	if comp == nil || comp.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("%s has not been parred yet", company), false)
	}
	if count <= 0 {
		return game.NewResult(false, "Invalid buy count", false)
	}
	if price < 0 {
		return game.NewResult(false, "Price cannot be negative", false)
	}

	if source == "BANK" {
		source = game.PoolOwner
	}
	// 7.13: a corporation may redeem one of its own pool shares per OR. The
	// company itself is the only non-player buyer allowed.
	if _, isPlayer := gs.state.Players[buyer]; !isPlayer {
		if buyer == company && source == game.PoolOwner {
			return gs.redeemShare1862(comp, count, price, priced)
		}
		return game.NewResult(false, "Only players may buy shares in 1862", false)
	}
	if source == "" {
		// Default channel: shares on the company's charter first (chartered
		// IPO or unchartered treasury, and redeemed shares), otherwise the pool.
		if gs.state.GetSharesHeld(company, company) > 0 || gs.state.GetSharesHeld(game.RedeemedOwner, company) > 0 {
			source = company
		} else {
			source = game.PoolOwner
		}
	}
	if source != company && source != game.PoolOwner {
		return game.NewResult(false, fmt.Sprintf("%s shares can only be bought from %s or the bank pool", company, company), false)
	}
	// 1862 can_buy_presidents_share?: the 30% director certificate can never be
	// bought from the bank pool. While the corporation is in receivership the
	// pool's three director shares are that certificate; only the ordinary
	// shares beyond those three can be bought.
	if source == game.PoolOwner {
		threshold := gs.presidencyShares1862(comp)
		poolNow := gs.state.GetPoolShares(company)
		if count >= threshold {
			// can_buy_presidents_share?: a bundle of 30% or more can never be
			// bought directly from the bank pool (it could contain the
			// director certificate).
			if comp.Receivership {
				return game.NewResult(false, fmt.Sprintf(
					"%s cannot buy the president's share (director certificate) from the bank pool — %s is in receivership and its director certificate can never be bought; buy fewer than %d shares at a time",
					buyer, company, threshold), false)
			}
			return game.NewResult(false, fmt.Sprintf(
				"%s cannot buy the president's share (director certificate) directly from the bank pool — buy fewer than %d shares at a time",
				buyer, threshold), false)
		}
		if comp.Receivership {
			// Three of the pool's shares are the director certificate; only
			// the ordinary shares beyond them are buyable.
			ordinary := poolNow - threshold
			if ordinary < 0 {
				ordinary = 0
			}
			if count > ordinary {
				if ordinary == 0 {
					return game.NewResult(false, fmt.Sprintf(
						"%s cannot buy the president's share (director certificate) from the bank pool — %s is in receivership and its %d pool shares are the director certificate, which can never be bought",
						buyer, company, poolNow), false)
				}
				return game.NewResult(false, fmt.Sprintf(
					"%s can buy at most %d ordinary %s %s from the bank pool — %s is in receivership and its director certificate (president's share) can never be bought",
					buyer, ordinary, company, plural(ordinary, "share", "shares"), company), false)
			}
		}
	}

	channel := "bank pool"
	unitPrice := comp.Value
	available := 0
	takeCompany := false
	takeRedeemed := false
	payCompany := false
	if source == game.PoolOwner {
		available = gs.state.GetPoolShares(company)
		if priced && price != unitPrice {
			return game.NewResult(false, fmt.Sprintf("%s shares cost $%d (the market price)", company, unitPrice), false)
		}
		price = unitPrice
		if price <= 0 {
			return game.NewResult(false, fmt.Sprintf("%s has no share price", company), false)
		}
	} else if !comp.Chartered {
		// Unchartered: treasury and redeemed shares are the same thing to a
		// buyer; both cost the market price and pay the company. Treasury
		// shares are taken before redeemed ones.
		treasury := gs.state.GetSharesHeld(company, company)
		redeemed := gs.state.GetSharesHeld(game.RedeemedOwner, company)
		available = treasury + redeemed
		channel = "treasury"
		payCompany = true
		takeCompany = true
		takeRedeemed = true
		if priced && price != unitPrice {
			return game.NewResult(false, fmt.Sprintf("%s shares cost $%d (the market price)", company, unitPrice), false)
		}
		price = unitPrice
		if price <= 0 {
			return game.NewResult(false, fmt.Sprintf("%s has no share price", company), false)
		}
	} else {
		// Chartered: IPO shares cost par and pay the bank; redeemed shares on
		// the company charter cost the market price and pay the company. The
		// price picks the channel; without one the IPO is taken first. A
		// command never mixes the two channels.
		ipo := gs.state.GetSharesHeld(company, company)
		redeemed := gs.state.GetSharesHeld(game.RedeemedOwner, company)
		useIPO := false
		if priced {
			matchesIPO := price == comp.Par
			matchesRedeemed := price == comp.Value
			switch {
			case matchesIPO && matchesRedeemed:
				if ipo > 0 || redeemed == 0 {
					useIPO = true
				}
			case matchesIPO:
				useIPO = true
			case matchesRedeemed:
				// Redeemed shares.
			default:
				if ipo > 0 && redeemed > 0 {
					return game.NewResult(false, fmt.Sprintf("%s shares cost $%d (the par price of chartered IPO shares) or $%d (the market price of redeemed shares on the company charter)", company, comp.Par, comp.Value), false)
				}
				if ipo > 0 {
					return game.NewResult(false, fmt.Sprintf("%s shares cost $%d (the par price of chartered shares)", company, comp.Par), false)
				}
				if redeemed > 0 {
					return game.NewResult(false, fmt.Sprintf("%s shares cost $%d (the market price of redeemed shares on the company charter)", company, comp.Value), false)
				}
				useIPO = true
			}
		} else if ipo > 0 || redeemed == 0 {
			useIPO = true
		}
		if useIPO {
			unitPrice = comp.Par
			available = ipo
			channel = "bank"
			takeCompany = true
		} else {
			unitPrice = comp.Value
			available = redeemed
			channel = "company charter"
			payCompany = true
			takeRedeemed = true
		}
		if priced && price != unitPrice {
			return game.NewResult(false, fmt.Sprintf("%s shares cost $%d", company, unitPrice), false)
		}
		price = unitPrice
		if price <= 0 {
			return game.NewResult(false, fmt.Sprintf("%s has no share price", company), false)
		}
	}
	if count > available {
		where := channel
		if source == game.PoolOwner {
			where = "bank pool"
		}
		return game.NewResult(false, fmt.Sprintf("Only %d %s %s in the %s", available, company, plural(available, "share", "shares"), where), false)
	}

	if msg := gs.checkPurchaseLimits(buyer, company, count, false); msg != "" {
		return game.NewResult(false, msg, false)
	}
	player := gs.state.Players[buyer]
	cost := price * count
	if player.Cash < cost {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d for %d %s %s (has $%d)",
			buyer, cost, count, company, plural(count, "share", "shares"), player.Cash), false)
	}

	// All checks passed — mutate.
	fromCompany := 0
	fromRedeemed := 0
	if source == company {
		if comp.Chartered {
			if takeCompany {
				fromCompany = count
			}
			if takeRedeemed {
				fromRedeemed = count
			}
		} else {
			treasury := gs.state.GetSharesHeld(company, company)
			fromCompany = count
			if fromCompany > treasury {
				fromCompany = treasury
			}
			fromRedeemed = count - fromCompany
		}
	}
	lockEffects := gs.lockRoster()
	player.AdjustCash(-cost)
	if fromCompany > 0 {
		gs.state.AddShares(company, company, -fromCompany)
	}
	if fromRedeemed > 0 {
		gs.state.AddShares(game.RedeemedOwner, company, -fromRedeemed)
	}
	if source == game.PoolOwner {
		gs.state.AddShares(game.PoolOwner, company, -count)
	}
	gs.state.AddShares(buyer, company, count)
	if payCompany {
		comp.AdjustCash(cost)
	}

	effects := append([]string(nil), lockEffects...)
	effects = append(effects, gs.updatePresidency1862(comp, buyer)...)
	if !comp.Floated && gs.floatCount1862(company) >= floatThreshold(comp.ShareSize, rules.Float.Percent) {
		effects = append(effects, gs.float1862(comp)...)
	}

	res := game.NewResult(true, fmt.Sprintf("%s buys %d %s @ $%d from the %s", buyer, count, company, price, channel), true)
	res.Actor = buyer
	res.Effects = effects
	return res
}

// floatCount1862 counts the shares that count toward flotation (6.5.4):
// shares bought from the IPO or company, including any now sitting in the
// bank pool after a sale.
func (gs *GameService) floatCount1862(company string) int {
	return gs.playerHeld(company) + gs.state.GetPoolShares(company)
}

// float1862 floats a corporation at 50% bought from the IPO or company: a
// chartered corporation receives 10×par from the bank and pays for its three
// tokens; an unchartered one chooses 2–7 tokens from its treasury.
func (gs *GameService) float1862(comp *entity.Company) []string {
	rules := gs.rules()
	comp.Floated = true
	if comp.Chartered {
		// 4.2: a chartered company's market marker is placed when it floats,
		// at the bottom of any stack on its par space.
		gs.state.StampMarketPosition(comp)
		payout := comp.ShareSize * comp.Par
		comp.AdjustCash(payout)
		effects := []string{fmt.Sprintf("%s floats at 50%% — the bank pays $%d", comp.Name, payout)}
		count := rules.Chartered.CharteredTokenCount
		cost := count * rules.Chartered.CharteredTokenCost
		if count > 0 && cost > 0 {
			comp.AdjustCash(-cost)
			comp.Tokens = count
			effects = append(effects, fmt.Sprintf("%s pays $%d for %d station tokens", comp.Name, cost, count))
		}
		return effects
	}
	return []string{fmt.Sprintf("%s floats at 50%% — choose 2–7 tokens from the treasury: %s tokens <n>", comp.Name, comp.Name)}
}

// stampOperated1862 places a company's market marker at the bottom of its
// price stack when it operates (7.1), even if its price did not move.
func (gs *GameService) stampOperated1862(comp *entity.Company) {
	if gs.is1862() && comp != nil && comp.Floated && comp.MarketPos != game.NotOnMarket {
		gs.state.StampMarketPosition(comp)
	}
}

// redeemShare1862 is 7.13: the corporation buys one of its own shares from the
// bank pool per operating round at the current market price, paid from its
// treasury; the price does not move. The redeemed share sits in the company's
// REDEEMED holding, separate from any unsold IPO stock, and pays dividends to
// the company.
func (gs *GameService) redeemShare1862(comp *entity.Company, count, price int, priced bool) *game.Result {
	company := comp.Name
	if gs.state.Round != game.RoundOR {
		return game.NewResult(false, fmt.Sprintf("%s can only redeem a share during an operating round", company), false)
	}
	if count != 1 {
		return game.NewResult(false, fmt.Sprintf("%s may redeem only one share per operating round", company), false)
	}
	if comp.Receivership {
		return game.NewResult(false, fmt.Sprintf("%s is in receivership — it cannot redeem shares", company), false)
	}
	if !comp.Floated {
		return game.NewResult(false, fmt.Sprintf("%s has not floated yet — it cannot redeem shares", company), false)
	}
	key := "redeem|" + company
	if gs.state.SaleBundles[key] == gs.setToken() {
		return game.NewResult(false, fmt.Sprintf("%s already redeemed a share this operating round", company), false)
	}
	pool := gs.state.GetPoolShares(company)
	if pool < 1 {
		return game.NewResult(false, fmt.Sprintf("The bank pool holds no %s shares to redeem", company), false)
	}
	if priced && price != comp.Value {
		return game.NewResult(false, fmt.Sprintf("%s shares redeem at the current market price $%d", company, comp.Value), false)
	}
	price = comp.Value
	if price <= 0 {
		return game.NewResult(false, fmt.Sprintf("%s has no share price", company), false)
	}
	if comp.Cash < price {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d to redeem 1 %s share (has $%d)", company, price, company, comp.Cash), false)
	}
	gs.state.SaleBundles[key] = gs.setToken()
	comp.AdjustCash(-price)
	gs.state.AddShares(game.PoolOwner, company, -1)
	gs.state.AddShares(game.RedeemedOwner, company, 1)
	res := game.NewResult(true, fmt.Sprintf("%s redeems 1 %s from the bank pool @ $%d", company, company, price), true)
	res.Actor = company
	return res
}

// seatOrderFromLeft1862 lists the players in seating order starting just to
// the left of reference (6.3: ties go to the player closest to the previous
// director's left). Without a reference it uses the turn order as given.
func (gs *GameService) seatOrderFromLeft1862(reference string) []string {
	base := make([]string, 0, len(gs.state.Players))
	seen := make(map[string]bool)
	for _, name := range gs.state.TurnOrder {
		if _, ok := gs.state.Players[name]; ok && !seen[name] {
			base = append(base, name)
			seen[name] = true
		}
	}
	for _, name := range sortedPlayerNames1862(gs.state.Players) {
		if !seen[name] {
			base = append(base, name)
		}
	}
	if reference != "" {
		for i, name := range base {
			if strings.EqualFold(name, reference) {
				base = append(base[i+1:], base[:i+1]...)
				break
			}
		}
	}
	return base
}

// bestHolder1862 returns the largest holder of at least minShares; ties go to
// the first player in seat order from reference's left.
func (gs *GameService) bestHolder1862(comp *entity.Company, minShares int, reference string) (string, int) {
	best, bestHeld := "", 0
	for _, pname := range gs.seatOrderFromLeft1862(reference) {
		held := gs.state.GetSharesHeld(pname, comp.Name)
		if held >= minShares && held > bestHeld {
			best, bestHeld = pname, held
		}
	}
	return best, bestHeld
}

// updatePresidency1862 keeps the presidency on the largest holder of at least
// 30%: a vacant or receivership seat is taken, and a strictly larger holder
// takes the seat from the sitting president.
func (gs *GameService) updatePresidency1862(comp *entity.Company, buyer string) []string {
	threshold := gs.presidencyShares1862(comp)
	name := comp.Name
	wasReceivership := comp.Receivership
	if comp.President == "" {
		best, bestHeld := gs.bestHolder1862(comp, threshold, comp.LastPresident)
		if bestHeld >= threshold {
			comp.President = best
			comp.Receivership = false
			if wasReceivership {
				return []string{fmt.Sprintf("%s takes the presidency of %s with %d shares and exchanges three shares for the director certificate",
					best, name, bestHeld)}
			}
			return []string{fmt.Sprintf("%s takes the presidency of %s with %d shares", best, name, bestHeld)}
		}
		return nil
	}
	if buyer == comp.President {
		return nil
	}
	buyerHeld := gs.state.GetSharesHeld(buyer, name)
	presHeld := gs.state.GetSharesHeld(comp.President, name)
	if buyerHeld >= threshold && buyerHeld > presHeld {
		old := comp.President
		comp.President = buyer
		comp.Receivership = false
		if wasReceivership {
			return []string{fmt.Sprintf("Presidency of %s: %s → %s (exchanges three shares for the director certificate)", name, old, buyer)}
		}
		return []string{fmt.Sprintf("Presidency of %s: %s → %s", name, old, buyer)}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Selling shares (players and unchartered treasury raises)
// ---------------------------------------------------------------------------

func (gs *GameService) sellShares1862(params map[string]interface{}) *game.Result {
	seller := strings.ToUpper(strings.TrimSpace(getString(params, "seller")))
	if gs.state.Players[seller] == nil {
		if name, ok := gs.resolveCompany1862(seller); ok {
			seller = name
		}
	}
	rawCompany := getString(params, "company")
	count := getInt(params, "count")
	price, priced := typedPrice(params)
	flat := getBool(params, "flat")
	total := getBool(params, "total")
	if total && !flat {
		return game.NewResult(false, "total is only used with a flat sale (for an option certificate)", false)
	}
	rules := gs.rules()

	company, ok := gs.resolveCompany1862(rawCompany)
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", strings.ToUpper(rawCompany)), false)
	}
	comp := gs.state.Companies[company]
	if comp == nil || comp.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("%s has not been parred yet", company), false)
	}
	if count <= 0 {
		return game.NewResult(false, "Invalid sell count", false)
	}
	if price < 0 {
		return game.NewResult(false, "Price cannot be negative", false)
	}

	// Company share sales (7.11.1 / 7.13): the company sells its own shares
	// (unchartered treasury stock, or redeemed shares for any company) to the
	// pool, the bank pays the explicit price, and the price drops one cell per
	// share — at full price, only on a non-flat sale, only after the float and
	// only before the LNER.
	if seller == comp.Name {
		treasury := gs.state.GetSharesHeld(seller, company)
		redeemed := gs.state.GetSharesHeld(game.RedeemedOwner, company)
		owned := treasury
		if comp.Chartered {
			owned = redeemed
		} else {
			owned = treasury + redeemed
		}
		if owned < count {
			if comp.Chartered && treasury > 0 {
				return game.NewResult(false, fmt.Sprintf("%s is chartered — its %d unsold IPO shares are not treasury stock; it holds %d redeemed %s",
					company, treasury, redeemed, plural(redeemed, "share", "shares")), false)
			}
			return game.NewResult(false, fmt.Sprintf("%s only holds %d %s %s on its charter", company, owned, company, plural(owned, "share", "shares")), false)
		}
		if !priced {
			price = comp.Value
		}
		if price <= 0 {
			return game.NewResult(false, "A company share sale needs a positive price", false)
		}
		comp.AdjustCash(price * count)
		fromRedeemed := redeemed
		if fromRedeemed > count {
			fromRedeemed = count
		}
		if fromRedeemed > 0 {
			gs.state.AddShares(game.RedeemedOwner, company, -fromRedeemed)
		}
		if remaining := count - fromRedeemed; remaining > 0 {
			gs.state.AddShares(seller, company, -remaining)
		}
		gs.state.AddShares(game.PoolOwner, company, count)
		res := game.NewResult(true, fmt.Sprintf("%s sells %d %s from the treasury @ $%d", company, count, company, price), true)
		res.Actor = company
		if flat {
			res.Message += " (flat — price unchanged)"
		} else if comp.Floated && !gs.state.LNERFormed && comp.MarketPos != game.NotOnMarket {
			if line, moved := gs.moveDown1862(comp, count, "company sale"); moved {
				res.Effects = append(res.Effects, line)
			}
		}
		return res
	}

	if _, isPlayer := gs.state.Players[seller]; !isPlayer {
		return game.NewResult(false, "Only players may sell shares in 1862", false)
	}
	owned := gs.state.GetSharesHeld(seller, company)
	if owned < count {
		return game.NewResult(false, fmt.Sprintf("%s only has %d %s %s", seller, owned, company, plural(owned, "share", "shares")), false)
	}
	// Decision #3: one sale bundle per corporation per stock-round turn.
	if gs.state.SaleBundles[saleKey(seller, company)] == gs.saleToken() {
		return game.NewResult(false, fmt.Sprintf("%s already sold %s this stock round turn", seller, company), false)
	}
	// 1862 can_dump? / fit_in_bank?: the bank pool can hold at most 100% and a
	// president selling a partial director certificate (<30%) to the pool needs
	// another player holding 30% or enough shares already in the pool to make
	// change (handle_partial).
	poolBefore := gs.state.GetPoolShares(company)
	if poolBefore+count > comp.ShareSize {
		return game.NewResult(false, fmt.Sprintf("The bank pool can hold at most %d %s shares (%d already there)",
			comp.ShareSize, company, poolBefore), false)
	}
	threshold := gs.presidencyShares1862(comp)
	if comp.President == seller && count < threshold && count > owned-threshold {
		maxOther := 0
		for _, other := range sortedPlayerNames1862(gs.state.Players) {
			if other == seller {
				continue
			}
			if held := gs.state.GetSharesHeld(other, company); held > maxOther {
				maxOther = held
			}
		}
		after := owned - count
		ownOrdinary := owned - threshold
		if ownOrdinary < 0 {
			ownOrdinary = 0
		}
		if maxOther < threshold && ownOrdinary+poolBefore < after {
			return game.NewResult(false, fmt.Sprintf(
				"%s cannot sell %d of %s's director certificate — a partial president's share needs another holder with 30%% or enough ordinary certificates in the bank pool and the sale block to keep %d shares (the pool has %d, %d ordinary held)",
				seller, count, company, after, poolBefore, ownOrdinary), false)
		}
	}

	marketPrice := comp.Value
	if flat {
		if !priced && !total {
			price = game.EffectivePrice1862(marketPrice, comp.Trainless)
		}
		if price <= 0 {
			return game.NewResult(false, "A flat sale needs a price", false)
		}
	} else {
		// 6.4.1: shares of a trainless company sell at half market value,
		// rounded down (player stock-round sales; company sales stay full
		// price under 7.11.1).
		salePrice := game.EffectivePrice1862(marketPrice, comp.Trainless)
		if priced && price != salePrice {
			return game.NewResult(false, fmt.Sprintf("%s shares sell at the market price $%d — write `@%d flat` for an off-market sale",
				company, salePrice, price), false)
		}
		price = salePrice
	}
	if price <= 0 && !flat {
		return game.NewResult(false, fmt.Sprintf("%s has no market price", company), false)
	}

	wasPresident := comp.President == seller
	player := gs.state.Players[seller]
	proceeds := price * count
	if flat && total {
		proceeds = price
	}
	player.AdjustCash(proceeds)
	gs.state.AddShares(seller, company, -count)
	gs.state.AddShares(game.PoolOwner, company, count)
	gs.state.SaleBundles[saleKey(seller, company)] = gs.saleToken()

	var effects []string
	if !flat {
		steps := count
		if !wasPresident && comp.MarketPos != game.NotOnMarket {
			zone := rules.Ops().Zones(comp.MarketPos)
			switch {
			case zone.IgnoreOne:
				steps--
			case zone.IgnoreTwo:
				steps -= 2
			}
			if steps < 0 {
				steps = 0
			}
		}
		if comp.Floated && !gs.state.LNERFormed && steps > 0 && comp.MarketPos != game.NotOnMarket {
			if line, moved := gs.moveDown1862(comp, steps, "sale"); moved {
				effects = append(effects, line)
			}
		}
	}
	if wasPresident {
		// 6.3: the director changes whenever a sale leaves another player with
		// more shares, even if the director keeps 3 or more.
		effects = append(effects, gs.resolvePresidency1862(comp, seller)...)
	}

	label := fmt.Sprintf("%s sells %d %s @ $%d", seller, count, company, price)
	if flat {
		if total {
			label = fmt.Sprintf("%s sells %d %s for $%d total", seller, count, company, proceeds)
		}
		label += " (flat — price unchanged)"
	}
	res := game.NewResult(true, label, true)
	res.Actor = seller
	res.Effects = effects
	return res
}

// moveDown1862 moves a company's share price down steps cells (one per 10%
// sold). Returns the effect line and whether it moved.
func (gs *GameService) moveDown1862(comp *entity.Company, steps int, reason string) (string, bool) {
	if steps <= 0 || comp == nil || comp.MarketPos == game.NotOnMarket {
		return "", false
	}
	ops := gs.rules().Ops()
	if !ops.Valid() {
		return "", false
	}
	newPos := ops.Down(comp.MarketPos, steps)
	if newPos == comp.MarketPos {
		return "", false
	}
	old := comp.Value
	gs.setMarketPos(comp, newPos)
	comp.Value = ops.Price(newPos)
	return fmt.Sprintf("%s price $%d → $%d (%s)", comp.Name, old, comp.Value, reason), true
}

// resolvePresidency1862 recomputes the presidency after the sitting president
// sells: a strictly larger holder of at least 30% takes the seat (equal
// holdings keep the sitting director); otherwise the largest holder with at
// least 30% takes it (ties closest to the former director's left); otherwise
// the corporation enters receivership.
func (gs *GameService) resolvePresidency1862(comp *entity.Company, former string) []string {
	name := comp.Name
	threshold := gs.presidencyShares1862(comp)
	best, bestHeld := gs.bestHolder1862(comp, threshold, former)
	formerHeld := 0
	if former != "" {
		formerHeld = gs.state.GetSharesHeld(former, name)
	}
	if former != "" && formerHeld >= threshold && bestHeld <= formerHeld {
		if comp.President != former {
			comp.President = former
			comp.Receivership = false
		}
		return nil
	}
	if bestHeld >= threshold {
		old := comp.President
		comp.President = best
		comp.Receivership = false
		if old == "" {
			old = "vacant"
		}
		return []string{fmt.Sprintf("Presidency of %s: %s → %s", name, old, best)}
	}
	comp.President = ""
	comp.Receivership = true
	comp.LastPresident = former
	// In receivership the director certificate sits in the pool. The sale that
	// dropped the president below 30% already moved the sold shares (including
	// the certificate slice) to the pool; any plain 10% shares the former
	// president still holds stay with her, exactly as the engine's partial
	// president-sale handling leaves them (share_pool.rb handle_partial).
	return []string{fmt.Sprintf("%s has no holder with 30%% — receivership (president vacant, director certificate in the pool)", name)}
}

// ---------------------------------------------------------------------------
// Dividends: dividend distribution (payout) and revenue decisions; Hudson
// ---------------------------------------------------------------------------

type dividendPayment1862 struct {
	owner  string
	amount int
}

// ownShareDividend1862 is the bank-paid dividend on the company's own shares:
// unchartered unsold treasury stock counts, and every redeemed share counts
// for chartered and unchartered companies (7.13). Unsold chartered IPO stock
// pays nothing.
func (gs *GameService) ownShareDividend1862(comp *entity.Company, perShare int) int {
	if perShare <= 0 {
		return 0
	}
	own := gs.state.GetSharesHeld(game.RedeemedOwner, comp.Name)
	if !comp.Chartered {
		own += gs.state.GetSharesHeld(comp.Name, comp.Name)
	}
	return own * perShare
}

// dividendPayments1862 computes the 1862 payout without touching any state:
// players and other corporate treasuries receive floor(total/10) per share;
// the bank pool and unsold chartered IPO stock get nothing; the corporation's
// own treasury shares are a wash (skipped). The cost is what leaves the
// paying company.
func (gs *GameService) dividendPayments1862(company string, totalAmount int) (payments []dividendPayment1862, cost, perShare int) {
	comp := gs.state.Companies[company]
	if comp == nil {
		return nil, 0, 0
	}
	perShare = totalAmount / comp.ShareSize
	for _, share := range gs.state.Shares {
		if share.Company != company || share.Count <= 0 {
			continue
		}
		if share.Owner == game.PoolOwner || share.Owner == company || share.Owner == game.RedeemedOwner {
			continue
		}
		payment := perShare * share.Count
		if payment == 0 {
			continue
		}
		if player := gs.state.Players[share.Owner]; player != nil && player.Bankrupt {
			continue
		}
		if player := gs.state.Players[share.Owner]; player == nil {
			if other := gs.state.Companies[share.Owner]; other == nil {
				continue
			}
		}
		payments = append(payments, dividendPayment1862{owner: share.Owner, amount: payment})
		cost += payment
	}
	return payments, cost, perShare
}

// applyDividendPayments1862 credits the computed payments and returns the
// human-readable effect lines.
func (gs *GameService) applyDividendPayments1862(payments []dividendPayment1862) []string {
	details := make([]string, 0, len(payments))
	for _, payment := range payments {
		if line, ok := gs.payoutOwner(payment.owner, payment.amount); ok {
			details = append(details, line)
		}
	}
	return details
}

func (gs *GameService) payDividends1862(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(strings.TrimSpace(getString(params, "company")))
	totalAmount := getInt(params, "amount")
	isHalf := getBool(params, "isHalf")
	if totalAmount < 0 {
		return game.NewResult(false, "Dividends cannot be negative", false)
	}
	comp, exists := gs.state.Companies[company]
	if !exists || comp.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if res := gs.secondRevenueDecision(company); res != nil {
		return res
	}
	if isHalf {
		return game.NewResult(false, "1862 has no half dividend — use dividend or keep", false)
	}
	if comp.Receivership {
		return game.NewResult(false, fmt.Sprintf("%s is in receivership — dividends are withheld: use `%s revenue <n> keep`", company, company), false)
	}
	payments, cost, perShare := gs.dividendPayments1862(company, totalAmount)
	if comp.Cash < cost {
		return game.NewResult(false, fmt.Sprintf("%s has $%d but dividends would cost $%d", company, comp.Cash, cost), false)
	}
	trainEffect := clearTrainlessForRevenue1862(comp, totalAmount)
	comp.LastRevenue = totalAmount
	comp.Operated = true
	ownPayout := gs.ownShareDividend1862(comp, perShare)
	comp.AdjustCash(-(cost + ownPayout))
	gs.markRevenueDecision(company)
	gs.stampOperated1862(comp)
	res := game.NewResult(true, fmt.Sprintf("%s pays dividends ($%d @ $%d/share)", company, totalAmount, perShare), true)
	res.Effects = gs.applyDividendPayments1862(payments)
	if ownPayout > 0 {
		if line, ok := gs.payoutOwner(company, ownPayout); ok {
			res.Effects = append(res.Effects, line)
		}
	}
	if trainEffect != "" {
		res.Effects = append(res.Effects, trainEffect)
	}
	gs.applyDividendMovement(comp, totalAmount, res)
	return res
}

// clearTrainlessForRevenue1862 records that a corporation earning revenue
// above 0 has a train, so its shares count at full price from now on. Revenue 0
// leaves the mark unchanged; a later `CO trainless` can set it again.
func clearTrainlessForRevenue1862(comp *entity.Company, amount int) string {
	if comp == nil || amount <= 0 || !comp.Trainless {
		return ""
	}
	comp.Trainless = false
	return fmt.Sprintf("%s has a train now — its shares count at full price", comp.Name)
}

func (gs *GameService) payRevenue1862(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(strings.TrimSpace(getString(params, "company")))
	amount := getInt(params, "amount")
	decision := getString(params, "decision")
	if amount < 0 {
		return game.NewResult(false, "Revenue cannot be negative", false)
	}
	comp, exists := gs.state.Companies[company]
	if !exists || comp.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if res := gs.secondRevenueDecision(company); res != nil {
		return res
	}

	switch decision {
	case "keep":
		trainEffect := clearTrainlessForRevenue1862(comp, amount)
		comp.LastRevenue = amount
		comp.Operated = true
		comp.AdjustCash(amount)
		gs.markRevenueDecision(company)
		gs.stampOperated1862(comp)
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (kept)", company, amount), true)
		if trainEffect != "" {
			res.Effects = append(res.Effects, trainEffect)
		}
		gs.applyDividendMovement(comp, 0, res)
		return res
	case "dividend", "div", "d":
		if comp.Receivership {
			return game.NewResult(false, fmt.Sprintf("%s is in receivership — dividends are withheld: use `%s revenue <n> keep`", company, company), false)
		}
		trainEffect := clearTrainlessForRevenue1862(comp, amount)
		payments, _, perShare := gs.dividendPayments1862(company, amount)
		comp.LastRevenue = amount
		comp.Operated = true
		comp.AdjustCash(amount)
		comp.AdjustCash(-amount)
		gs.markRevenueDecision(company)
		gs.stampOperated1862(comp)
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (dividend $%d/share)", company, amount, perShare), true)
		effects := gs.applyDividendPayments1862(payments)
		if trainEffect != "" {
			effects = append(effects, trainEffect)
		}
		if payout := gs.ownShareDividend1862(comp, perShare); payout > 0 {
			// Unchartered treasury shares and all 1862 redeemed shares are
			// paid by the bank to the company (base step/dividend.rb
			// payout_shares / corporation_dividends; 7.13).
			comp.AdjustCash(payout)
			effects = append(effects, formatPayment(company, payout))
		}
		res.Effects = effects
		gs.applyDividendMovement(comp, amount, res)
		return res
	case "half", "halfdividend", "halfdiv":
		return game.NewResult(false, "1862 has no half dividend — use dividend or keep", false)
	default:
		return game.NewResult(false, fmt.Sprintf("Unknown revenue decision: %s (use keep or dividend)", decision), false)
	}
}

// hudson1862 performs the G Hudson Manoeuvre: the treasury pays delta =
// (price − revenue) rounded up to the next £10, the holders receive
// revenue + delta, and the price moves as if the dividend were revenue + delta.
func (gs *GameService) hudson1862(params map[string]interface{}) *game.Result {
	if res := gs.require1862("The Hudson manoeuvre"); res != nil {
		return res
	}
	company, ok := gs.resolveCompany1862(getString(params, "company"))
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", strings.ToUpper(getString(params, "company"))), false)
	}
	comp := gs.state.Companies[company]
	if comp == nil || comp.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("%s has not started", company), false)
	}
	if res := gs.secondRevenueDecision(company); res != nil {
		return res
	}
	if comp.Receivership {
		return game.NewResult(false, fmt.Sprintf("%s is in receivership — dividends are withheld", company), false)
	}
	revenue := getInt(params, "amount")
	price := comp.Value
	if revenue < 10 {
		return game.NewResult(false, fmt.Sprintf("The Hudson manoeuvre needs revenue of $10 or more (got $%d)", revenue), false)
	}
	if revenue >= price {
		return game.NewResult(false, fmt.Sprintf("The Hudson manoeuvre needs revenue below the share price $%d (got $%d)", price, revenue), false)
	}
	delta := game.HudsonDelta1862(revenue, price)
	if comp.Cash < delta {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d from the treasury for the Hudson manoeuvre (has $%d)", company, delta, comp.Cash), false)
	}
	trainEffect := clearTrainlessForRevenue1862(comp, revenue)
	total := revenue + delta
	payments, cost, perShare := gs.dividendPayments1862(company, total)
	comp.LastRevenue = revenue
	comp.Operated = true
	comp.AdjustCash(-delta)
	treasuryPayout := gs.ownShareDividend1862(comp, perShare)
	if treasuryPayout > 0 {
		comp.AdjustCash(treasuryPayout)
	}
	gs.markRevenueDecision(company)
	gs.stampOperated1862(comp)
	res := game.NewResult(true, fmt.Sprintf("%s Hudson manoeuvre: revenue $%d + $%d from the treasury = $%d (holders paid $%d)",
		company, revenue, delta, total, cost+treasuryPayout), true)
	res.Actor = company
	effects := append([]string{fmt.Sprintf("%s pays $%d for the Hudson manoeuvre", company, delta)},
		gs.applyDividendPayments1862(payments)...)
	if treasuryPayout > 0 {
		effects = append(effects, formatPayment(company, treasuryPayout))
	}
	if trainEffect != "" {
		effects = append(effects, trainEffect)
	}
	res.Effects = effects
	gs.applyDividendMovement(comp, total, res)
	return res
}

// ---------------------------------------------------------------------------
// tokens <n>, trainless
// ---------------------------------------------------------------------------

func (gs *GameService) tokens1862(params map[string]interface{}) *game.Result {
	if res := gs.require1862("Station tokens"); res != nil {
		return res
	}
	company, ok := gs.resolveCompany1862(getString(params, "company"))
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", strings.ToUpper(getString(params, "company"))), false)
	}
	comp := gs.state.Companies[company]
	if comp == nil || comp.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("%s has not started", company), false)
	}
	if comp.Chartered {
		return game.NewResult(false, fmt.Sprintf("%s is chartered — it receives its three station tokens automatically at float", company), false)
	}
	if !comp.Floated {
		return game.NewResult(false, fmt.Sprintf("%s must float before choosing tokens", company), false)
	}
	if comp.Tokens > 0 {
		return game.NewResult(false, fmt.Sprintf("%s already chose %d station tokens", company, comp.Tokens), false)
	}
	rule := gs.rules().Chartered
	count := getInt(params, "count")
	if count < rule.MinTokens || count > rule.MaxTokens {
		return game.NewResult(false, fmt.Sprintf("%s tokens: choose %d to %d tokens", company, rule.MinTokens, rule.MaxTokens), false)
	}
	cost := count * rule.UncharteredTokenCost
	if comp.Cash < cost {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d for %d tokens (has $%d)", company, cost, count, comp.Cash), false)
	}
	comp.AdjustCash(-cost)
	comp.Tokens = count
	res := game.NewResult(true, fmt.Sprintf("%s buys %d station tokens for $%d", company, count, cost), true)
	res.Actor = company
	return res
}

func (gs *GameService) trainless1862(params map[string]interface{}) *game.Result {
	if res := gs.require1862("The trainless toggle"); res != nil {
		return res
	}
	company, ok := gs.resolveCompany1862(getString(params, "company"))
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", strings.ToUpper(getString(params, "company"))), false)
	}
	comp := gs.state.Companies[company]
	if comp == nil || comp.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("%s has not started", company), false)
	}
	comp.Trainless = !comp.Trainless
	state := "trainless — its shares count at half price"
	if !comp.Trainless {
		state = "running trains again — its shares count at full price"
	}
	res := game.NewResult(true, fmt.Sprintf("%s is %s", company, state), true)
	res.Actor = company
	return res
}

// ---------------------------------------------------------------------------
// bankruptcy and close
// ---------------------------------------------------------------------------

func (gs *GameService) bankrupt1862(params map[string]interface{}) *game.Result {
	raw := getString(params, "company")
	company, ok := gs.resolveCompany1862(raw)
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", strings.ToUpper(raw)), false)
	}
	comp := gs.state.Companies[company]
	if comp == nil || comp.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("%s is not in play", company), false)
	}
	return gs.bankruptCompany1862(comp)
}

// bankruptCompany1862 pays every player holder the effective price per share
// (half when trainless), sends the company's cash to the bank and restarts the
// corporation (available to be parred again later).
func (gs *GameService) bankruptCompany1862(comp *entity.Company) *game.Result {
	name := comp.Name
	effective := game.EffectivePrice1862(comp.Value, comp.Trainless)
	var effects []string
	if effective > 0 {
		for _, pname := range sortedPlayerNames1862(gs.state.Players) {
			held := gs.state.GetSharesHeld(pname, name)
			if held <= 0 {
				continue
			}
			payout := effective * held
			gs.state.Players[pname].AdjustCash(payout)
			effects = append(effects, formatPayment(pname, payout))
		}
	}
	if comp.Cash > 0 {
		effects = append(effects, fmt.Sprintf("%s pays $%d to the bank", name, comp.Cash))
	}
	gs.state.ClearCompanyShares(name)
	gs.state.ClearCompanyShorts(name)
	gs.restartCompany1862(comp)
	gs.state.Takeovers = append(gs.state.Takeovers, game.Takeover{Company: name})
	gs.state.AdvanceActiveCompany()

	res := game.NewResult(true, fmt.Sprintf("%s bankrupt at $%d per share — holders paid, its cash goes to the bank, the corporation restarts",
		name, effective), true)
	res.Actor = name
	res.Effects = effects
	return res
}

// close1862 unconditionally deletes a corporation; parring it again recreates
// it fresh.
func (gs *GameService) close1862(name string) *game.Result {
	if _, exists := gs.state.Companies[name]; !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", name), false)
	}
	gs.state.Takeovers = append(gs.state.Takeovers, game.Takeover{Company: name})
	gs.state.RemoveCompany(name)
	return game.NewResult(true, fmt.Sprintf("Company %s closed", name), true)
}

// ---------------------------------------------------------------------------
// End-of-SR obligation hint, after-command bankruptcy, removed players
// ---------------------------------------------------------------------------

// obligationHints1862 prints the Parliament obligation reminder for every
// unfloated chartered corporation when the stock round ends. Nothing is
// charged automatically.
func (gs *GameService) obligationHints1862() []string {
	rules := gs.rules().Chartered
	if !rules.Enabled || rules.ObligationFineMultiplier <= 0 {
		return nil
	}
	var hints []string
	for _, name := range sortedCompanyNames(gs.state.Companies) {
		comp := gs.state.Companies[name]
		if comp == nil || comp.Par == 0 || !comp.Chartered || comp.Floated || comp.President == "" ||
			comp.Status == game.CompanyStatusLiquidated {
			continue
		}
		fine := rules.ObligationFineMultiplier * comp.Par
		effective := game.EffectivePrice1862(comp.Value, comp.Trainless)
		hints = append(hints, fmt.Sprintf(
			"Obligation: %s owes $%d on unfloated chartered %s (%d × par $%d); its shares are worth $%d each",
			comp.President, fine, name, rules.ObligationFineMultiplier, comp.Par, effective))
	}
	return hints
}

// afterCommand1862 closes (bankrupts) any corporation whose price has landed
// on the 0c bankruptcy cell.
func (gs *GameService) afterCommand1862(result *game.Result) {
	if !gs.is1862() {
		return
	}
	ops := gs.rules().Ops()
	if !ops.Valid() {
		return
	}
	for _, name := range sortedCompanyNames(gs.state.Companies) {
		comp := gs.state.Companies[name]
		if comp == nil || comp.Par == 0 || comp.MarketPos == game.NotOnMarket || comp.MarketPos < 0 {
			continue
		}
		if ops.Zones(comp.MarketPos).Close {
			sub := gs.bankruptCompany1862(comp)
			// Keep the causing command's message; report the automatic
			// bankruptcy (and its payouts) as effects.
			result.Effects = append(result.Effects, sub.Message)
			result.Effects = append(result.Effects, sub.Effects...)
		}
	}
	// Bank below £0 before the LNER: hint only; the game ends at the end of
	// the current operating round set (end_game records the result). The
	// check is disabled once the LNER has formed.
	if !gs.state.LNERFormed && !gs.state.BankBroken && gs.state.BankSize > 0 && gs.state.GetBankRemaining() < 0 {
		gs.state.BankBroken = true
		result.Effects = append(result.Effects,
			fmt.Sprintf("The bank is below $0 ($%d) — the game ends after this operating round set (use end_game)",
				gs.state.GetBankRemaining()))
	}
}

// repairPresidencies1862 recomputes presidencies after a player is removed
// (their shares have already moved to the pool).
func (gs *GameService) repairPresidencies1862(removed string) []string {
	var effects []string
	for _, name := range sortedCompanyNames(gs.state.Companies) {
		comp := gs.state.Companies[name]
		if comp == nil || comp.Par == 0 || comp.Status == game.CompanyStatusLiquidated {
			continue
		}
		if comp.President == removed {
			// The removed player's shares already went to the pool.
			effects = append(effects, gs.resolvePresidency1862(comp, removed)...)
			continue
		}
		if comp.President == "" && !comp.Receivership {
			effects = append(effects, gs.resolvePresidency1862(comp, "")...)
		}
	}
	return effects
}

// ---------------------------------------------------------------------------
// Corporate actions: refinance, mergers, LNER, scores
// ---------------------------------------------------------------------------

// party1862 snapshots a corporation's share data for the pure exchange.
func (gs *GameService) party1862(comp *entity.Company) game.MergerParty1862 {
	holders := make(map[string]int)
	for _, share := range gs.state.Shares {
		if share.Company == comp.Name && share.Count > 0 {
			holders[share.Owner] += share.Count
		}
	}
	return game.MergerParty1862{
		Name:      comp.Name,
		Price:     comp.Value,
		President: comp.President,
		Chartered: comp.Chartered,
		Holders:   holders,
	}
}

// seatOrder1862 returns the player seating order, rotated to start at the
// originator corporation's president (share_holder_list).
func (gs *GameService) seatOrder1862(originatorPresident string) []string {
	base := make([]string, 0, len(gs.state.Players))
	seen := make(map[string]bool)
	for _, name := range gs.state.TurnOrder {
		if _, ok := gs.state.Players[name]; ok && !seen[name] {
			base = append(base, name)
			seen[name] = true
		}
	}
	rest := make([]string, 0)
	for _, name := range sortedPlayerNames1862(gs.state.Players) {
		if !seen[name] {
			rest = append(rest, name)
		}
	}
	base = append(base, rest...)
	if originatorPresident != "" {
		for i, name := range base {
			if name == originatorPresident {
				base = append(base[i:], base[:i]...)
				break
			}
		}
	}
	return base
}

// mergeHolders1862 builds the ordered holder list: players holding shares in
// either corporation, in seat order starting from the director who initiated
// the merge (5.2.4), then the combined company holder. For a refinance the
// initiating director and company holder are the corporation's own president
// and the corporation.
func (gs *GameService) mergeHolders1862(initiatingDirector, companyHolder string, companies ...string) []string {
	held := func(player string) bool {
		for _, share := range gs.state.Shares {
			if share.Owner != player || share.Count <= 0 {
				continue
			}
			for _, name := range companies {
				if share.Company == name {
					return true
				}
			}
		}
		return false
	}
	var holders []string
	for _, name := range gs.seatOrder1862(initiatingDirector) {
		if held(name) {
			holders = append(holders, name)
		}
	}
	if companyHolder != "" {
		holders = append(holders, companyHolder)
	}
	return holders
}

func playerSet1862(players map[string]*entity.Player) map[string]bool {
	set := make(map[string]bool, len(players))
	for name := range players {
		set[name] = true
	}
	return set
}

// getOptionChoices reads the parser's option choices (holder -> sell/redeem)
// and normalizes both sides to the state's uppercase/lowercase form.
func getOptionChoices(params map[string]interface{}) map[string]string {
	raw, ok := params["optionChoices"].(map[string]string)
	if !ok || len(raw) == 0 {
		return nil
	}
	choices := make(map[string]string, len(raw))
	for holder, choice := range raw {
		choices[strings.ToUpper(strings.TrimSpace(holder))] = strings.ToLower(strings.TrimSpace(choice))
	}
	return choices
}

// optionChoices1862 reads the option choices with company names resolved the
// way they are everywhere else (`N&E`, `NE`). Players go first.
func (gs *GameService) optionChoices1862(params map[string]interface{}) (map[string]string, string) {
	typed := getOptionChoices(params)
	if typed == nil {
		return nil, ""
	}
	choices := make(map[string]string, len(typed))
	for typedName, choice := range typed {
		holder := typedName
		if gs.state.Players[holder] == nil {
			if name, ok := gs.resolveCompany1862(holder); ok {
				holder = name
			}
		}
		if _, twice := choices[holder]; twice {
			return nil, fmt.Sprintf("%s is named twice in the option choices", holder)
		}
		choices[holder] = choice
	}
	return choices, ""
}

// optionHolderError1862 rejects an option choice naming something that is not
// a player or corporation in the game, or a known entity that takes no part in
// this exchange. The exchange itself rejects holders that have no option.
func (gs *GameService) optionHolderError1862(choices map[string]string, holders []string) string {
	if len(choices) == 0 {
		return ""
	}
	inExchange := make(map[string]bool, len(holders))
	for _, holder := range holders {
		inExchange[holder] = true
	}
	names := make([]string, 0, len(choices))
	for holder := range choices {
		names = append(names, holder)
	}
	sort.Strings(names)
	for _, holder := range names {
		if _, isPlayer := gs.state.Players[holder]; !isPlayer {
			if _, isCompany := gs.state.Companies[holder]; !isCompany {
				return fmt.Sprintf("Unknown holder %s in the option choices", holder)
			}
		}
		if !inExchange[holder] {
			return fmt.Sprintf("%s is not a holder in this exchange", holder)
		}
	}
	return ""
}

func optionLine1862(opt game.MergerOption1862) string {
	shares := opt.Shares
	if shares <= 0 {
		shares = 1
	}
	suffix := "flat"
	if shares > 1 {
		suffix = "flat total"
	}
	return fmt.Sprintf("%s keeps a %d%% option certificate of %s: sell for $%d (`%s sells %d %s @%d %s`) or redeem for $%d (`%s cash -%d`)",
		opt.Holder, opt.Percent, opt.Corp, opt.SellPrice, opt.Holder, shares, opt.Corp, opt.SellPrice, suffix,
		opt.RedeemPrice, opt.Holder, opt.RedeemPrice)
}

// adjustPresident1862 reapplies the 30% presidency rule after an exchange:
// the FIRST holder in the ordered holders list (which starts at the
// originator) with the most shares and at least 30% is the president;
// otherwise the corporation enters receivership. g_1862/game.rb
// #adjust_president uses max_by on that order, so ties go to the first entry.
func (gs *GameService) adjustPresident1862(comp *entity.Company, holders []string) []string {
	threshold := gs.presidencyShares1862(comp)
	best, bestHeld := "", 0
	for _, pname := range holders {
		if _, isPlayer := gs.state.Players[pname]; !isPlayer {
			continue // holders also lists the originator corporation
		}
		held := gs.state.GetSharesHeld(pname, comp.Name)
		if held > bestHeld {
			best, bestHeld = pname, held
		}
	}
	if bestHeld >= threshold {
		old := comp.President
		comp.President = best
		comp.Receivership = false
		if old == best {
			return []string{fmt.Sprintf("%s retains the presidency of %s", best, comp.Name)}
		}
		return []string{fmt.Sprintf("%s becomes president of %s", best, comp.Name)}
	}
	comp.President = ""
	comp.Receivership = true
	return []string{fmt.Sprintf("%s has no president and enters receivership", comp.Name)}
}

// restartCompany1862 resets a corporation so it can be parred again later.
func (gs *GameService) restartCompany1862(comp *entity.Company) {
	gs.state.RemoveFromOperatingQueue(comp.Name)
	comp.Cash = 0
	comp.Value = 0
	comp.Par = 0
	comp.OriginalPar = 0
	comp.President = ""
	comp.Secure = false
	comp.Floated = false
	comp.Operated = false
	comp.OperatedTurns = 0
	comp.Done = true
	comp.Receivership = false
	comp.Trainless = false
	comp.Chartered = false
	comp.Tokens = 0
	comp.Income = 0
	comp.LastRevenue = 0
	comp.Loans = 0
	comp.InterestDue = 0
	comp.TokensDue = 0
	comp.Escrow = 0
	comp.LastCert = ""
	comp.EToken = false
	comp.Status = ""
	comp.ShareSize = 10
	comp.MarketPos = game.NotOnMarket
	comp.MarketCell = nil
}

// refinance1862 runs the refinancing exchange: every holder returns half
// their shares (rounded down to 10%s) to the pool, odd certificates stay as
// options, and the bank pays the corporation 10 × original par.
func (gs *GameService) refinance1862(params map[string]interface{}) *game.Result {
	if res := gs.require1862("Refinancing"); res != nil {
		return res
	}
	raw := getString(params, "company")
	company, ok := gs.resolveCompany1862(raw)
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", strings.ToUpper(raw)), false)
	}
	comp := gs.state.Companies[company]
	if comp == nil || comp.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("%s is not in play", company), false)
	}

	party := gs.party1862(comp)
	holders := gs.mergeHolders1862(comp.President, company, company)
	choices, choiceErr := gs.optionChoices1862(params)
	if choiceErr != "" {
		return game.NewResult(false, choiceErr, false)
	}
	if msg := gs.optionHolderError1862(choices, holders); msg != "" {
		return game.NewResult(false, msg, false)
	}
	var availableCash map[string]int
	if len(choices) > 0 {
		availableCash = make(map[string]int, len(holders))
		for _, holder := range holders {
			if p := gs.state.Players[holder]; p != nil {
				availableCash[holder] = p.Cash
			} else if c := gs.state.Companies[holder]; c != nil {
				availableCash[holder] = c.Cash
			}
		}
	}
	input := game.MergerInput1862{
		Type:          "refinance",
		Originator:    company,
		Survivor:      party,
		Holders:       holders,
		NewPrice:      comp.Value,
		Players:       playerSet1862(gs.state.Players),
		OptionChoices: choices,
		AvailableCash: availableCash,
	}
	exchange, msg := game.ExchangeMerger1862(input)
	if msg != "" {
		return game.NewResult(false, msg, false)
	}

	// Apply the new holdings. A chartered corporation's own resulting stock is
	// treasury stock, not unsold IPO stock, so keep it under REDEEMED.
	gs.state.ClearCompanyShares(company)
	gs.state.ClearCompanyShorts(company)
	for _, owner := range sortedShareOwners(exchange.SurvivorHoldings) {
		count := exchange.SurvivorHoldings[owner]
		if count > 0 {
			target := owner
			if comp.Chartered && owner == company {
				target = game.RedeemedOwner
			}
			gs.state.AddShares(target, company, count)
		}
	}
	for _, owner := range sortedCashOwners(exchange.Cash) {
		cash := exchange.Cash[owner]
		if cash == 0 {
			continue
		}
		if p := gs.state.Players[owner]; p != nil {
			p.AdjustCash(cash)
		} else if c := gs.state.Companies[owner]; c != nil {
			c.AdjustCash(cash)
		}
	}

	effects := append([]string(nil), exchange.Logs...)
	effects = append(effects, gs.adjustPresident1862(comp, holders)...)
	for _, opt := range exchange.Options {
		effects = append(effects, optionLine1862(opt))
	}

	original := comp.OriginalPar
	if original <= 0 {
		_, original = game.SnapDownPar1862(comp.Par)
	}
	multiplier := gs.rules().Chartered.RefinanceBankMultiplier
	if multiplier <= 0 {
		multiplier = 10
	}
	payment := original * multiplier
	comp.AdjustCash(payment)
	effects = append(effects, fmt.Sprintf("%s is reorganized and receives $%d", company, payment))

	res := game.NewResult(true, fmt.Sprintf("%s refinances: reorganized and receives $%d", company, payment), true)
	res.Actor = company
	res.Effects = effects
	return res
}

// activeMergeCompany1862 returns the active operating corporation when it is
// one of the two merger constituents.
func (gs *GameService) activeMergeCompany1862(sc, nc *entity.Company) *entity.Company {
	if gs.state.Round != game.RoundOR || gs.state.ActiveCompany == "" {
		return nil
	}
	active := gs.state.Companies[strings.ToUpper(gs.state.ActiveCompany)]
	if active == sc || active == nc {
		return active
	}
	return nil
}

// resolveInitiator1862 identifies the director who initiated a merger
// (5.2.1/5.2.4). The command may name the player with `by <player>`; otherwise
// it is derived only when certain (the active company's director, or the
// companies' one common director).
func (gs *GameService) resolveInitiator1862(sc, nc *entity.Company, params map[string]interface{}) (string, string, string) {
	const syntax = "merge <non> + <surv> [norun] by <player>"
	raw := strings.ToUpper(strings.TrimSpace(getString(params, "initiator")))
	if raw != "" {
		if gs.state.Players[raw] == nil {
			return "", "", fmt.Sprintf("Player %s not found", raw)
		}
		if sc.President != raw && nc.President != raw {
			return "", "", fmt.Sprintf("merge: %s is not the director of %s or %s — use `%s` (without `by <player>` the active company's director or the companies' one common director is used)",
				raw, sc.Name, nc.Name, syntax)
		}
		if sc.President == raw && nc.President == raw {
			if active := gs.activeMergeCompany1862(sc, nc); active != nil {
				return raw, active.Name, ""
			}
			return raw, sc.Name, ""
		}
		if sc.President == raw {
			return raw, sc.Name, ""
		}
		return raw, nc.Name, ""
	}
	if active := gs.activeMergeCompany1862(sc, nc); active != nil && active.President != "" {
		return active.President, active.Name, ""
	}
	if sc.President != "" && sc.President == nc.President {
		return sc.President, sc.Name, ""
	}
	return "", "", fmt.Sprintf("merge: cannot tell who initiated the merger — use `%s` (name the director of the active company; without it the active company's director or the companies' one common director is used)", syntax)
}

// operatedThisOR1862 reports whether a corporation has already taken its
// operating turn / revenue decision in the current operating round.
func (gs *GameService) operatedThisOR1862(comp *entity.Company) bool {
	if comp == nil || gs.state.Round != game.RoundOR {
		return false
	}
	if comp.Done {
		return true
	}
	return gs.revenueDecided(comp.Name)
}

// merge1862 performs a 1862 merger (start of the survivor's OR turn) or an
// acquisition with `norun` (end of the turn; the survivor is marked done).
func (gs *GameService) merge1862(params map[string]interface{}) *game.Result {
	if res := gs.require1862("Mergers"); res != nil {
		return res
	}
	s := gs.state
	if s.LNERFormed {
		return game.NewResult(false, "The LNER has formed — no more mergers", false)
	}
	// 5.1.1, 5.1.2, 7.5, 7.14: at the start or the end of an operating turn.
	if s.Round != game.RoundOR {
		return game.NewResult(false, "Mergers and acquisitions are part of a company's operating turn — wait for the operating round", false)
	}
	rawNon := getString(params, "absorbed")
	rawSurv := getString(params, "survivor")
	non, okNon := gs.resolveCompany1862(rawNon)
	if !okNon {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", strings.ToUpper(rawNon)), false)
	}
	surv, okSurv := gs.resolveCompany1862(rawSurv)
	if !okSurv {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", strings.ToUpper(rawSurv)), false)
	}
	if non == surv {
		return game.NewResult(false, fmt.Sprintf("%s cannot merge with itself", non), false)
	}
	nc := s.Companies[non]
	sc := s.Companies[surv]
	if nc == nil || nc.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("%s has not started", non), false)
	}
	if sc == nil || sc.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("%s has not started", surv), false)
	}
	if !sc.Floated {
		return game.NewResult(false, fmt.Sprintf("%s has not floated — mergers need both corporations floated", surv), false)
	}
	if !nc.Floated {
		return game.NewResult(false, fmt.Sprintf("%s has not floated — mergers need both corporations floated", non), false)
	}
	if sc.Receivership {
		return game.NewResult(false, fmt.Sprintf("%s is in receivership — it cannot merge", surv), false)
	}
	if nc.Receivership {
		return game.NewResult(false, fmt.Sprintf("%s is in receivership — it cannot merge", non), false)
	}
	norun := getBool(params, "norun")
	initiator, _, initErr := gs.resolveInitiator1862(sc, nc, params)
	if initErr != "" {
		return game.NewResult(false, initErr, false)
	}

	effSurv := game.EffectivePrice1862(sc.Value, sc.Trainless)
	effNon := game.EffectivePrice1862(nc.Value, nc.Trainless)
	newPos, newPrice := game.MergerPrice1862(effSurv, effNon)
	_, newPar := game.SnapDownPar1862(newPrice)

	partySurv := gs.party1862(sc)
	partyNon := gs.party1862(nc)
	// The combined company holder is the resulting (surviving) corporation,
	// which is also the name used for its option choice.
	holders := gs.mergeHolders1862(initiator, surv, surv, non)
	choices, choiceErr := gs.optionChoices1862(params)
	if choiceErr != "" {
		return game.NewResult(false, choiceErr, false)
	}
	if msg := gs.optionHolderError1862(choices, holders); msg != "" {
		return game.NewResult(false, msg, false)
	}
	var availableCash map[string]int
	if len(choices) > 0 {
		availableCash = make(map[string]int, len(holders))
		for _, holder := range holders {
			if p := s.Players[holder]; p != nil {
				availableCash[holder] = p.Cash
			} else if holder == surv {
				// A redeeming treasury pays from both treasuries combined.
				availableCash[holder] = sc.Cash + nc.Cash
			} else if c := s.Companies[holder]; c != nil {
				availableCash[holder] = c.Cash
			}
		}
	}
	mergeType := "merge"
	if norun {
		mergeType = "acquisition"
	}
	input := game.MergerInput1862{
		Type:          mergeType,
		Originator:    surv,
		Survivor:      partySurv,
		Nonsurvivor:   partyNon,
		Holders:       holders,
		NewPrice:      newPrice,
		Players:       playerSet1862(s.Players),
		OptionChoices: choices,
		AvailableCash: availableCash,
	}
	exchange, msg := game.ExchangeMerger1862(input)
	if msg != "" {
		return game.NewResult(false, msg, false)
	}

	effects := []string{fmt.Sprintf("New share price: $%d (par: $%d)", newPrice, newPar)}
	effects = append(effects, exchange.Logs...)

	// Survivor price and par.
	sc.Value = newPrice
	gs.setMarketPos(sc, newPos)
	sc.Par = newPar
	sc.OriginalPar = newPar

	// Apply the new share layout: the survivor gets its new holdings; the
	// nonsurvivor's shares are all in the pool and then cleared on restart.
	resultChartered := sc.Chartered && nc.Chartered
	s.ClearCompanyShares(surv)
	s.ClearCompanyShorts(surv)
	s.ClearCompanyShares(non)
	s.ClearCompanyShorts(non)
	for _, name := range sortedShareOwners(exchange.SurvivorHoldings) {
		count := exchange.SurvivorHoldings[name]
		if count > 0 {
			target := name
			if resultChartered && name == surv {
				// Merger treasury stock of a chartered survivor is not IPO stock.
				target = game.RedeemedOwner
			}
			s.AddShares(target, surv, count)
		}
	}
	for _, owner := range sortedCashOwners(exchange.Cash) {
		cash := exchange.Cash[owner]
		if cash == 0 {
			continue
		}
		if p := s.Players[owner]; p != nil {
			p.AdjustCash(cash)
		} else if c := s.Companies[owner]; c != nil {
			c.AdjustCash(cash)
		}
		effects = append(effects, fmt.Sprintf("%s +$%d from the exchange", owner, cash))
	}

	// Assets: the nonsurvivor's cash, tokens and trains move to the survivor
	// (7.5.6, 7.14), so it is trainless only when neither brought a train.
	if trainless := sc.Trainless && nc.Trainless; trainless != sc.Trainless {
		sc.Trainless = trainless
		effects = append(effects, fmt.Sprintf("%s takes over the trains of %s and is no longer trainless", surv, non))
	}
	if nc.Cash > 0 {
		sc.AdjustCash(nc.Cash)
		effects = append(effects, fmt.Sprintf("%s moves $%d to %s", non, nc.Cash, surv))
	}
	nc.Cash = 0
	if nc.Tokens > 0 {
		sc.Tokens += nc.Tokens
		maxTokens := gs.rules().Chartered.MaxTokens
		if maxTokens > 0 && sc.Tokens > maxTokens {
			effects = append(effects, fmt.Sprintf("%s has %d station tokens — the excess over %d is removed at the table",
				surv, sc.Tokens, maxTokens))
			sc.Tokens = maxTokens
		}
	}
	// The survivor stays chartered only when both corporations were
	// chartered (g_1862 #move_assets); otherwise it is unchartered.
	sc.Chartered = resultChartered

	effects = append(effects, gs.adjustPresident1862(sc, holders)...)
	for _, opt := range exchange.Options {
		effects = append(effects, optionLine1862(opt))
	}
	if len(exchange.Options) > 0 {
		effects = append(effects, "options are settled in seat order; to have a declined share available to later holders, `undo` and name the choices in the merge command.")
	}
	// 7.14: an acquisition always ends the survivor's turn. 7.5/5.1.1: a
	// merger also ends it when either constituent already operated in this OR.
	// Neither case runs the zero withhold or moves the price again.
	activeWasNon := s.Round == game.RoundOR && strings.EqualFold(s.ActiveCompany, non)
	endTurn := norun
	if !endTurn && (gs.operatedThisOR1862(nc) || gs.operatedThisOR1862(sc)) {
		endTurn = true
		effects = append(effects, fmt.Sprintf("%s will not run again this operating round — a constituent already operated (merge)", surv))
	}
	if endTurn && !sc.Done {
		sc.Done = true
	}
	if norun {
		effects = append(effects, fmt.Sprintf("%s will not run again this operating round (acquisition)", surv))
	}

	// The nonsurvivor restarts and can be parred again later.
	s.ClearCompanyShares(non)
	gs.restartCompany1862(nc)
	s.Takeovers = append(s.Takeovers, game.Takeover{Company: non, By: surv})
	// 7.5: when the active company merges into a survivor that has not
	// operated, the survivor continues the operating turn directly after the
	// merger instead of the next company in the queue.
	if activeWasNon && !endTurn && !sc.Done {
		s.ActiveCompany = surv
	}
	// The departure (and a norun survivor marked done) may move the active
	// corporation; AdvanceActiveCompany keeps the spotlight on an eligible
	// entry in the frozen queue.
	s.AdvanceActiveCompany()
	effects = append(effects, fmt.Sprintf("%s's ten shares are cancelled and it restarts", non))

	label := "merges into"
	if norun {
		label = "is acquired by"
	}
	res := game.NewResult(true, fmt.Sprintf("%s %s %s at $%d (par $%d)", non, label, surv, newPrice, newPar), true)
	res.Actor = surv
	res.Effects = effects
	return res
}

func sortedShareOwners(holdings map[string]int) []string {
	owners := make([]string, 0, len(holdings))
	for owner := range holdings {
		owners = append(owners, owner)
	}
	sort.Strings(owners)
	return owners
}

func sortedCashOwners(cash map[string]int) []string {
	owners := make([]string, 0, len(cash))
	for owner := range cash {
		owners = append(owners, owner)
	}
	sort.Strings(owners)
	return owners
}

// lner1862 records the formation of the LNER: the certificate limit becomes
// the largest player portfolio (shares, i.e. percent ÷ 10), chartered IPO
// shares move to the pool, no new corporation can start, no more mergers are
// allowed, selling no longer moves prices, and the game ends after OR 3.
func (gs *GameService) lner1862(params map[string]interface{}) *game.Result {
	if res := gs.require1862("LNER"); res != nil {
		return res
	}
	s := gs.state
	if s.LNERFormed {
		return game.NewResult(false, "The LNER has already formed", false)
	}
	gs.lockRoster()

	maxShares := 0
	for _, pname := range sortedPlayerNames1862(s.Players) {
		total := 0
		for _, share := range s.Shares {
			if share.Owner == pname && share.Count > 0 {
				total += share.Count
			}
		}
		if total > maxShares {
			maxShares = total
		}
	}
	s.CertLimit = maxShares

	effects := []string{fmt.Sprintf("Certificate limit is now %d per player", maxShares)}
	for _, name := range sortedCompanyNames(s.Companies) {
		comp := s.Companies[name]
		if comp == nil || comp.Par == 0 || comp.Status == game.CompanyStatusLiquidated || !comp.Chartered {
			continue
		}
		held := s.GetSharesHeld(name, name)
		if held <= 0 {
			continue
		}
		s.AddShares(name, name, -held)
		s.AddShares(game.PoolOwner, name, held)
		effects = append(effects, fmt.Sprintf("Moved %d shares from %s IPO to the market pool", held, name))
	}
	s.LNERFormed = true
	if s.Round == game.RoundOR {
		// 10.3: the LNER forms at the end of the OR set in which the trigger
		// happened. The set in progress never counts as the final one: the game
		// continues through the next SR and a full three-OR set.
		s.LNERFinalRound = s.RoundNumber + 1
	} else {
		s.LNERFinalRound = s.RoundNumber
	}
	setLabel := "this set"
	if s.Round == game.RoundOR {
		setLabel = "the next set"
	}
	effects = append(effects, "The game ends after OR 3 of "+setLabel)

	res := game.NewResult(true, fmt.Sprintf("LNER formed — certificate limit is now %d per player; the game ends after OR 3 of %s", maxShares, setLabel), true)
	res.Effects = effects
	return res
}

// lnerFinalRoundFinished reports whether the game should end now because the
// LNER's final operating round set has been played. The set in which the LNER
// formed never counts as final (lner1862 records the next round number).
func (gs *GameService) lnerFinalRoundFinished() bool {
	s := gs.state
	if !gs.rules().Chartered.Enabled || !s.LNERFormed || s.Round != game.RoundOR || s.ORNumber < 3 {
		return false
	}
	return s.LNERFinalRound == 0 || s.RoundNumber >= s.LNERFinalRound
}
