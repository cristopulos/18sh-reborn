// internal/application/shares.go
//
// Share trading: buys, sells, shorts and the M&A friendly transfer. Handlers
// live here to keep game_service.go navigable; dispatch stays in
// executeCommand.
package application

import (
	"fmt"
	"sort"
	"strings"

	"18sh-backend/internal/domain/game"
)

// typedPrice reads the optional `@price` of a trade. A typed 0 is a price of 0:
// the shares change hands and no money moves.
func typedPrice(params map[string]interface{}) (price int, typed bool) {
	_, typed = params["price"]
	return getInt(params, "price"), typed
}

func (gs *GameService) buyShares(params map[string]interface{}) *game.Result {
	if gs.rules().Chartered.Enabled {
		return gs.buyShares1862(params)
	}
	buyer := strings.ToUpper(getString(params, "buyer"))
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")
	price, priced := typedPrice(params)
	source := strings.ToUpper(getString(params, "source")) // "BANK" or company name for the IPO channel

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	rules := gs.rules()

	// 1849: only players buy shares in the stock round — companies issue and
	// redeem in their own operating turn.
	if rules.LastCertificate {
		if _, isPlayer := gs.state.Players[buyer]; !isPlayer {
			return game.NewResult(false, "Only players may buy shares in 1849", false)
		}
	}

	if rules.Market.PlayersOnlyTrade {
		if _, isPlayer := gs.state.Players[buyer]; !isPlayer {
			return game.NewResult(false, fmt.Sprintf("Only players may buy shares in %s", rules.Variant), false)
		}
	}

	if count <= 0 {
		return game.NewResult(false, "Invalid buy count", false)
	}
	if price < 0 {
		return game.NewResult(false, "Price cannot be negative", false)
	}

	// Check if buying from treasury when source is specified. POOL is the
	// bank pool — the same channel as BANK (the TUI command accepts both
	// spellings).
	if source != "" && source != "BANK" && source != "POOL" && source != company {
		return game.NewResult(false, fmt.Sprintf("Can only buy %s shares from the bank or %s", company, gs.shareSourceLabel(company)), false)
	}

	// 1846 6.32: a corporation redeeming its own shares from the pool pays one
	// column right of its current price (at $550, $600) and the price does not
	// move. Explicit @price is honoured.
	if rules.Market.IssueRedeem && buyer == company && (source == "" || source == "BANK" || source == "POOL") {
		return gs.redeemShares1846(comp, count, price, priced)
	}

	// Validate available shares based on source
	if source == company {
		// The IPO source is profile-driven (1830/1889 company-held escrow,
		// 1846/18USA company treasury, tracker company treasury).
		available := gs.ipoSharesHeld(company)
		if count > available {
			return game.NewResult(false, gs.availableSharesMessage(company, available), false)
		}
	} else {
		// R2-G1: before the float a market variant has issued no free shares —
		// the IPO/treasury source above is the source of new shares. Shares
		// that already sit in the bank pool are real issued stock and stay
		// buyable at the market price; buying them neither changes the number
		// issued nor floats the company (1830 §5.1, 1889 §7.4).
		if rules.Market.Active() && !comp.Floated && !rules.Market.IPOSeparate {
			return game.NewResult(false, fmt.Sprintf("%s is not floated — shares are only available after float; %s buys use: %s buys <n> %s @<price> from %s",
				company, gs.shareSourceAdjective(company), buyer, company, company), false)
		}
		// Bank purchase. The bank IS the default channel (user ruling
		// 2026-11-29: with no "from" the shares come from the bank — buying a
		// company's IPO/treasury stock requires an explicit "from <company>").
		// An explicit "from POOL" names the pool record itself; tracker mode
		// keeps drawing the company's own unsold stock first.
		available := gs.state.GetAvailableShares(company)
		if rules.Market.Active() || source == "POOL" {
			available = gs.state.GetPoolShares(company)
		}
		if count > available {
			if rules.Market.Active() {
				if rules.Market.IPOSeparate {
					if !comp.Floated {
						if ipo := gs.ipoSharesHeld(company); ipo > 0 {
							return game.NewResult(false, fmt.Sprintf("%s is not floated — only %d %s %s in the bank pool; IPO buys use: %s buys <n> %s @<price> from %s",
								company, available, company, plural(available, "share", "shares"), buyer, company, company), false)
						}
						return game.NewResult(false, fmt.Sprintf("%s is not floated — only %d %s %s in the bank pool",
							company, available, company, plural(available, "share", "shares")), false)
					}
					if ipo := gs.ipoSharesHeld(company); ipo > 0 {
						return game.NewResult(false, fmt.Sprintf("Only %d %s %s in the bank pool — for IPO shares use: %s buys %d %s @%d from %s",
							available, company, plural(available, "share", "shares"), buyer, count, company, comp.Par, company), false)
					}
					return game.NewResult(false, fmt.Sprintf("Only %d %s %s in the bank pool", available, company, plural(available, "share", "shares")), false)
				}
				return game.NewResult(false, fmt.Sprintf("Only %d %s %s in the bank pool — for treasury stock use: %s buys %d %s @<price> from %s",
					available, company, plural(available, "share", "shares"), buyer, count, company, company), false)
			}
			return game.NewResult(false, fmt.Sprintf("Only %d %s %s available", available, company, plural(available, "share", "shares")), false)
		}
	}

	// 1849: the last certificate can only be bought when it is the only
	// certificate left in the treasury or the pool, and then only as 2 shares.
	buysLastCert := false
	if rules.LastCertificate {
		var msg string
		buysLastCert, msg = gs.lastCertBuy1849(comp, source, count)
		if msg != "" {
			return game.NewResult(false, msg, false)
		}
	}

	// Use the profile default if no price is specified: IPO shares in the
	// separate-IPO variants cost par; everything else uses the market value.
	// An explicitly supplied @price is always honored — the player's rules
	// authority — and capitalization follows the money actually paid.
	if !priced {
		if source == company && rules.Market.IPOSeparate {
			price = comp.Par
		} else {
			price = comp.Value
		}
	}

	totalCost := price * count
	buyerPlayer, buyerIsPlayer := gs.state.Players[buyer]
	buyerComp, buyerIsCompany := gs.state.Companies[buyer]
	if !buyerIsPlayer && !buyerIsCompany {
		// Validation hygiene: unresolvable buyer names no longer grant free shares.
		return game.NewResult(false, fmt.Sprintf("Buyer %s not found (must be an existing player or company)", buyer), false)
	}
	if buyerIsPlayer && buyerPlayer.Bankrupt {
		return game.NewResult(false, fmt.Sprintf("%s is out of the game", buyer), false)
	}

	// The first purchase is at least the two-share president's certificate
	// (1830 5.2, 1846 5.34, 1889 7.2.1). In 1830 and 1889 a share that comes
	// with a private company costs nothing and may be taken earlier.
	free := priced && price == 0 && rules.Market.IPOSeparate
	if rules.Float.LaunchNeedsPresidentCert && source == company && buyerIsPlayer && !free &&
		!comp.Floated && comp.President == "" {
		need := game.PresidentCertShares(comp.ShareSize)
		if count < need {
			msg := fmt.Sprintf(
				"%s has not launched yet — the first purchase must be the %d-share president certificate (buy at least %d shares from %s)",
				company, need, need, company)
			if rules.Market.IPOSeparate {
				msg += fmt.Sprintf("; a share that comes with a private company is free: `%s buys %d %s @0 from %s`", buyer, count, company, company)
			}
			return game.NewResult(false, msg, false)
		}
	}

	if gs.rules().MAEnabled {
		if msg := gs.usaPurchaseRestriction(buyer, comp, source, count); msg != "" {
			return game.NewResult(false, msg, false)
		}
	}

	// F17 (18USA §11.2): a player who shorted this corporation in the current
	// stock round may not purchase it — covering included — until the next
	// stock round. This runs BEFORE the cover split below because a cover is
	// also a purchase, and checkPurchaseLimits is skipped for a pure cover.
	if buyerIsPlayer {
		if msg := gs.shortPurchaseBan(buyer, company); msg != "" {
			return game.NewResult(false, msg, false)
		}
	}

	// H8a (engine g_1817#process_buy_shares): buying shares of a corporation
	// the player is short in COVERS the short first. The covered shares cancel
	// against the short position (the engine's `unshort` destroys the bought
	// share and the matching short record), so only the remainder becomes a
	// long holding — no stacked long + short records. The full purchase price
	// is still paid.
	covered := 0
	if buyerIsPlayer {
		if short := gs.state.GetShortCountFor(buyer, company); short > 0 {
			covered = min(short, count)
		}
	}
	longCount := count - covered

	// F2: profile-driven certificate and ownership limits (18USA / 1830 /
	// 1846). 1830 o/b market cells exempt the buyer.
	if buyerIsPlayer && longCount > 0 {
		if msg := gs.checkPurchaseLimits(buyer, company, longCount, buysLastCert); msg != "" {
			return game.NewResult(false, msg, false)
		}
	}

	buyerCash := 0
	if buyerIsPlayer {
		buyerCash = buyerPlayer.Cash
	} else {
		buyerCash = buyerComp.Cash
	}
	if totalCost > 0 && buyerCash < totalCost {
		return game.NewResult(false, fmt.Sprintf("%s doesn't have enough cash", buyer), false)
	}

	// A company buying its own unsold IPO shares from itself already holds
	// them: there is nothing to pay and no share moves.
	if buyer == company && source == company && rules.Market.IPOSource == game.IPOSourceEscrow {
		res := game.NewResult(true, fmt.Sprintf("%s already holds its unsold %s shares", company, company), false)
		res.Actor = company
		return res
	}

	// E1/F1: trading starts the game → freeze the roster, cert limit, variant.
	// Every rejection is decided above, so a refused buy locks nothing.
	lockEffects := gs.lockRoster()

	if buyerIsPlayer {
		buyerPlayer.AdjustCash(-totalCost)
	} else {
		buyerComp.AdjustCash(-totalCost)
	}

	// The purchase that reaches the float threshold is still a pre-float
	// purchase (1830 escrow), so capture the float state before it changes.
	floatedAtPurchase := comp.Floated
	// Snapshot the company's unsold stock before the buyer's record is added —
	// a company buying its own shares must not consume the record it just
	// created.
	unsoldStock := gs.state.GetSharesHeld(company, company)

	// H8b (engine g_1817#unshort): shares covered from the market consume the
	// borrowed pool shares the short minted, and the cover money goes to the
	// bank. A cover bought from the company draws its treasury and pays it like
	// any other purchase (§11.3); the borrowed share stays in the market. Shorts opened before borrowed
	// shares were minted (legacy states) have no pool counterpart: their
	// deficit joins the long draw below, keeping the pre-H8b source flow.
	coveredFromPool := 0
	if covered > 0 && source != company {
		coveredFromPool = min(covered, gs.state.GetPoolShares(company))
		if coveredFromPool > 0 {
			gs.state.AddShares(game.PoolOwner, company, -coveredFromPool)
		}
	}
	drawCount := longCount + (covered - coveredFromPool)
	drawCost := price * drawCount

	// Net the purchase against the buyer's open short (see above): the short
	// is reduced first, only the remainder is recorded as a long holding.
	if covered > 0 {
		gs.state.AddShort(buyer, company, -covered)
	}
	if longCount > 0 {
		gs.state.AddShares(buyer, company, longCount)
	}

	// Source side of the trade. The share/money mutation runs before the float
	// check so a purchase that triggers the float is already part of the
	// capitalization the float footnote reports (the 18USA/1846 treasury is
	// credited here, and the escrow credit always preceded the float check).
	var res *game.Result
	var capEffect string
	switch {
	case source == company && rules.Market.IPOSource == game.IPOSourceEscrow:
		// Grid variants (1830, 1889): the company possesses its unissued
		// shares. Before the float the price actually paid accumulates in
		// escrow; the float releases it to the treasury, topped up by the bank
		// to shareSize × par only when the escrow is short.
		gs.state.AddShares(company, company, -drawCount)
		if floatedAtPurchase {
			if !rules.Market.IPOSeparate {
				// Older escrow profiles moved the stock to the pool at float;
				// this branch remains for such synthetic profiles.
				comp.AdjustCash(drawCost)
				capEffect = fmt.Sprintf("%s treasury +$%d", company, drawCost)
			}
			// IPOSeparate: the IPO share costs par and the payment goes to the
			// bank — full capitalization already released the treasury money.
		} else {
			comp.Escrow += drawCost
		}
		res = game.NewResult(true, fmt.Sprintf("%s buys %d %s from the IPO @ $%d", buyer, count, company, price), true)

	case source == company && rules.Market.IPOSource == game.IPOSourceTreasury:
		// 1846/18USA: shares come from the company's own stock; the company
		// receives the price actually paid (incremental capitalization).
		gs.state.AddShares(company, company, -drawCount)
		comp.AdjustCash(drawCost)
		res = game.NewResult(true, fmt.Sprintf("%s buys %d %s from the %s treasury @ $%d", buyer, count, company, company, price), true)
		capEffect = fmt.Sprintf("%s capitalized $%d", company, drawCost)

	case source == company && rules.Market.IPOSource == game.IPOSourcePool:
		// Synthetic pool source: the unissued shares live in the bank pool and
		// a purchase capitalizes the company at the price paid.
		gs.state.AddShares(game.PoolOwner, company, -drawCount)
		comp.AdjustCash(drawCost)
		res = game.NewResult(true, fmt.Sprintf("%s buys %d %s from the bank pool @ $%d", buyer, count, company, price), true)
		capEffect = fmt.Sprintf("%s capitalized $%d", company, drawCost)

	case source == company:
		// Tracker mode: shares come from the company treasury and the company
		// receives the payment.
		gs.state.AddShares(company, company, -drawCount)
		comp.AdjustCash(drawCost)
		res = game.NewResult(true, fmt.Sprintf("%s buys %d %s from the %s treasury @ $%d", buyer, count, company, company, price), true)
		capEffect = fmt.Sprintf("%s capitalized $%d", company, drawCost)

	case source == "POOL" || rules.Market.Active():
		// Explicit bank-pool purchase (or an unspecified buy in a market
		// variant — the bank is the default target): the shares come from the
		// pool record itself. Company treasury stock is not drawn and the
		// company is not capitalized — pool shares were already paid for when
		// they were sold.
		gs.state.AddShares(game.PoolOwner, company, -drawCount)
		res = game.NewResult(true, fmt.Sprintf("%s buys %d %s from the bank pool @ $%d", buyer, count, company, price), true)

	default:
		// Buying from the bank: the company's unsold stock is drawn first
		// (buying it capitalizes the company at the market price), then
		// player-sold pool shares (already paid for when sold).
		fromCompany := min(unsoldStock, drawCount)
		if fromCompany > 0 {
			gs.state.AddShares(company, company, -fromCompany)
			comp.AdjustCash(price * fromCompany)
		}
		if rest := drawCount - fromCompany; rest > 0 {
			gs.state.AddShares(game.PoolOwner, company, -rest)
		}
		res = game.NewResult(true, fmt.Sprintf("%s buys %d %s @ $%d", buyer, count, company, price), true)
		if fromCompany > 0 {
			capEffect = fmt.Sprintf("%s capitalized $%d", company, price*fromCompany)
		}
	}

	// 1849: the purchase took the last certificate.
	if rules.LastCertificate && buysLastCert {
		comp.LastCert = buyer
	}

	// Presidency: the first qualifying buyer takes a vacant seat — needed
	// BEFORE the float check (FloatByCert profiles float on the president's
	// certificate), while the transfer/security re-evaluation must see the
	// FINAL share layout and therefore runs after the float below.
	presEffects := gs.assignPresident(company, buyer)

	// F2/F3: auto-float on the purchase that reaches the float condition.
	floatEffects := gs.maybeAutoFloat(company)

	presEffects = append(presEffects, gs.refreshCompanyHoldings(company)...)

	// Report the short cover: a fully-covering purchase is a cover, a partial
	// one footnotes the covered part before the long remainder.
	coverEffect := ""
	if covered > 0 {
		coverEffect = fmt.Sprintf("%s covers %d %s short @ $%d", buyer, covered, company, price)
		if longCount == 0 {
			res.Message = fmt.Sprintf("%s covers %d %s @ $%d", buyer, covered, company, price)
			coverEffect = ""
		}
	}

	// Pre-float escrow purchases report the escrow credit; the purchase that
	// triggers the float is reported by the release footnote instead.
	if source == company && rules.Market.IPOSource == game.IPOSourceEscrow && !floatedAtPurchase {
		if comp.Floated {
			capEffect = ""
		} else {
			capEffect = fmt.Sprintf("%s escrow +$%d (released at float)", company, totalCost)
		}
	}

	res.Actor = buyer
	res.Effects = append(res.Effects, lockEffects...)
	res.Effects = append(res.Effects, presEffects...)
	res.Effects = append(res.Effects, floatEffects...)
	if capEffect != "" && totalCost != 0 {
		res.Effects = append(res.Effects, capEffect)
	}
	if coverEffect != "" {
		res.Effects = append(res.Effects, coverEffect)
	}
	return res
}

// shareSourceLabel names the variant's share source for "from ..." feedback
// and source errors: the printed IPO escrow, the bank pool, or the company
// treasury.
func (gs *GameService) shareSourceLabel(company string) string {
	switch gs.rules().Market.IPOSource {
	case game.IPOSourceEscrow:
		return "the IPO"
	case game.IPOSourcePool:
		return "the bank pool"
	default:
		return "the " + company + " treasury"
	}
}

// shareSourceAdjective is the short source word used in "… buys use:" hints.
func (gs *GameService) shareSourceAdjective(company string) string {
	switch gs.rules().Market.IPOSource {
	case game.IPOSourceEscrow:
		return "IPO"
	case game.IPOSourcePool:
		return "bank-pool"
	default:
		return "treasury"
	}
}

// availableSharesMessage reports a short source balance with the channel name.
func (gs *GameService) availableSharesMessage(company string, available int) string {
	switch gs.rules().Market.IPOSource {
	case game.IPOSourceEscrow:
		return fmt.Sprintf("Only %d IPO %s %s available", available, company, plural(available, "share", "shares"))
	case game.IPOSourcePool:
		return fmt.Sprintf("Only %d %s %s available in the bank pool", available, company, plural(available, "share", "shares"))
	default:
		return fmt.Sprintf("Only %d %s %s available in the %s treasury", available, company, plural(available, "share", "shares"), company)
	}
}

func (gs *GameService) sellShares(params map[string]interface{}) *game.Result {
	if gs.rules().Chartered.Enabled {
		return gs.sellShares1862(params)
	}
	seller := strings.ToUpper(getString(params, "seller"))
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")
	price, priced := typedPrice(params)

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if seller == game.PoolOwner {
		return game.NewResult(false, "The bank pool cannot sell shares", false)
	}
	if gs.rules().Market.PlayersOnlyTrade {
		if _, isPlayer := gs.state.Players[seller]; !isPlayer {
			return game.NewResult(false, fmt.Sprintf("Only players may sell shares in %s", gs.rules().Variant), false)
		}
	}
	if getBool(params, "total") {
		return game.NewResult(false, "total is only available in 1862", false)
	}

	// T12: a zero/negative count must be rejected before any state change.
	// Zero would pollute the per-SR SaleBundles tracking; a negative count
	// would pay the seller and hand them extra shares.
	if getBool(params, "flat") {
		return game.NewResult(false, "flat sales are only available in 1862", false)
	}
	if count <= 0 {
		return game.NewResult(false, "Invalid sell count", false)
	}

	if price < 0 {
		return game.NewResult(false, "Price cannot be negative", false)
	}

	// 1846 6.31: a corporation issuing its own shares receives one column left
	// of its current price (explicit @price honoured); the price does not move
	// and neither the operated gate nor the sale-bundle gate applies.
	if gs.rules().Market.IssueRedeem && seller == company {
		return gs.issueShares1846(comp, count, price, priced)
	}

	// Use company's current value if no price specified
	if !priced {
		price = comp.Value
	}

	// U1: 2-share corporation shares are unsellable.
	if comp.ShareSize == 2 {
		return game.NewResult(false, fmt.Sprintf("%s is a 2-share corporation — its shares are unsellable (convert or merge instead)", company), false)
	}

	// F20 (18USA §11.2, engine can_sell?): shares of a corporation sitting on
	// a liquidation (0l/0c) or acquisition (0a) cell cannot be sold — the
	// market has taken the stock out of trade.
	if gs.onLiquidationOrAcquisition(comp) {
		return game.NewResult(false, fmt.Sprintf("%s is on a liquidation/acquisition cell — its shares cannot be sold", company), false)
	}

	owned := gs.state.GetSharesHeld(seller, company)
	if owned < count {
		return game.NewResult(false, fmt.Sprintf("%s only has %d %s %s", seller, owned, company, plural(owned, "share", "shares")), false)
	}
	var plan1849 salePlan1849
	if gs.rules().LastCertificate {
		var msg string
		plan1849, msg = gs.salePlan1849(seller, comp, count)
		if msg != "" {
			return game.NewResult(false, msg, false)
		}
	}
	sellsLastCert := plan1849.sellsLast

	// F2/F3: profile-driven selling restrictions (1830 SR1/pool cap,
	// 1846 sale blocks/SELL_AFTER).
	if msg := gs.checkSaleRestrictions(seller, company, count); msg != "" {
		return game.NewResult(false, msg, false)
	}

	sellerWasPresident := comp.President == seller

	totalRevenue := price * count
	if player, exists := gs.state.Players[seller]; exists {
		player.AdjustCash(totalRevenue)
	} else if comp, exists := gs.state.Companies[seller]; exists {
		comp.AdjustCash(totalRevenue)
	}

	gs.state.AddShares(seller, company, -count)

	// Sold shares land in the bank pool in every variant (F12, audit
	// 2026-11-29): they remain buyable from the bank and drive the end-of-SR
	// price drop. Tracker-mode variants used to drop the record entirely,
	// which silently destroyed the share.
	gs.state.AddShares(game.PoolOwner, company, count)
	if sellsLastCert {
		comp.LastCert = game.PoolOwner
	}
	if gs.rules().Market.Active() {
		// Remember the sale for the per-SR restrictions.
		gs.state.SaleBundles[saleKey(seller, company)] = gs.saleToken()
	}

	// Presidency can change hands when the president drops below the
	// variant's security threshold (18USA 60%, 1830/1846 strict majority).
	if plan1849.exchangeTwoTens {
		gs.skipLastCertExchange = true
	}
	holdEffects := gs.refreshCompanyHoldings(company)
	gs.skipLastCertExchange = false

	res := game.NewResult(true, fmt.Sprintf("%s sells %d %s @ $%d", seller, count, company, price), true)
	res.Actor = seller
	// F2/F3: sale-driven price movement (1830 per share, 1846 president block).
	posBefore := comp.MarketPos
	if gs.rules().Market.PreserveSaleOrder {
		gs.beginSaleTurn1849(seller) // the order before the first price move
	}
	gs.applySaleMarketMovement(comp, count, sellerWasPresident, res)
	// 1849: keep the pre-turn relative operating order of corporations that
	// land on the same price cell through one player's sales in a turn.
	if gs.rules().Market.PreserveSaleOrder {
		gs.applySaleReorder1849(seller, company, comp.MarketPos != posBefore)
	}
	res.Effects = append(res.Effects, holdEffects...)
	return res
}

func (gs *GameService) shortShares(params map[string]interface{}) *game.Result {
	player := strings.ToUpper(getString(params, "player"))
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")
	price, priced := typedPrice(params)

	if count <= 0 {
		return game.NewResult(false, "Invalid short count", false)
	}
	if price < 0 {
		return game.NewResult(false, "Price cannot be negative", false)
	}

	// T10: 18USA has short selling and tracker variants may record it;
	// 1830, 1846 and 1889 reject the command.
	if !gs.rules().ShortsEnabled {
		return game.NewResult(false, fmt.Sprintf("Short selling is not available in %s", gs.state.GameVariant), false)
	}

	if gs.state.Round == game.RoundMA {
		return game.NewResult(false, "Short sales are not allowed in the M&A round", false)
	}

	p, exists := gs.state.Players[player]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", player), false)
	}

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}

	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is out of the game — it cannot be shorted", company), false)
	}

	// F17 (18USA §11.2): a corporation in liquidation or acquisition can no
	// longer be shorted — the borrowed share has no market to sell into.
	if gs.onLiquidationOrAcquisition(comp) {
		return game.NewResult(false, fmt.Sprintf("%s is in liquidation or acquisition — it cannot be shorted", company), false)
	}

	// 18USA rules: only 5- or 10-share corporations can be shorted.
	if comp.ShareSize != 5 && comp.ShareSize != 10 {
		return game.NewResult(false, fmt.Sprintf("Only 5- or 10-share companies can be shorted (%s has %d)", company, comp.ShareSize), false)
	}

	// 18USA §11.2: "A company may not be "shorted" if: … The company was
	// formed in the same stock round." A company formed in an earlier stock
	// round is shortable even if it has not operated yet. Tracker variants keep
	// their existing operated-company gate.
	if gs.rules().Market.Active() {
		if gs.formedThisRound(company) {
			return game.NewResult(false, fmt.Sprintf("%s was formed this stock round — shorts wait for the next stock round", company), false)
		}
	} else if !comp.Operated {
		return game.NewResult(false, fmt.Sprintf("%s has not operated yet — shorts require an operated company", company), false)
	}

	// 18USA §11.2 (manual, the authority): "For 5- and 10-share companies, no
	// more than five and ten shares may be sold short, respectively" — the cap
	// is the share size itself (the engine's `shorts < total_shares` one-less
	// bound is overridden by the printed rule).
	openShorts := gs.state.GetShortCount(company)
	maxShorts := comp.ShareSize
	if openShorts+count > maxShorts {
		return game.NewResult(false, fmt.Sprintf("%s already has %d open shorts (max %d for a %d-share company)", company, openShorts, maxShorts, comp.ShareSize), false)
	}

	// 18USA rules: the shorter must hold no shares of the company.
	if held := gs.state.GetSharesHeld(player, company); held > 0 {
		return game.NewResult(false, fmt.Sprintf("%s holds %d %s %s — a player cannot short a company they own shares in", player, held, company, plural(held, "share", "shares")), false)
	}

	// Use company's current value if no price specified
	if !priced {
		price = comp.Value
	}

	// Short seller receives cash for the short (proceeds = price × count)
	revenue := price * count
	p.AdjustCash(revenue)

	// Track the short position (positive count in the Shorts list).
	gs.state.AddShort(player, company, count)

	// H8b (engine g_1817#short, game.rb L653-668): shorting mints the
	// borrowed share into the bank pool next to the negative short record —
	// the engine creates a positive Share owned by @share_pool alongside the
	// entity's negative one. The pool therefore holds exactly the share the
	// shorter sold, and a later cover buys it back from the pool instead of
	// consuming corporation stock.
	gs.state.AddShares(game.PoolOwner, company, count)

	// F17 (18USA §11.2): "A short sale is considered a sale, and thus a player
	// who has shorted a company may not purchase a share of it for the
	// remainder of the stock round." The marker is namespaced so the plain
	// saleKey lookups (1830/1889/1846 no-rebuy) can never read it.
	// Written only for market variants — like sellShares — so tracker-mode
	// short/cover bookkeeping is untouched.
	if gs.rules().Market.Active() {
		gs.state.SaleBundles[shortSaleKey(player, company)] = gs.saleToken()
	}

	// The manual rules that a short sale causes NO price movement — no market
	// update here (18USA SaleModeNone would be a no-op anyway).

	res := game.NewResult(true, fmt.Sprintf("%s shorts %d %s @ $%d", player, count, company, price), true)
	res.Actor = player
	res.Effects = append(res.Effects, fmt.Sprintf("%s: %d borrowed %s → bank pool",
		company, count, plural(count, "share", "shares")))
	return res
}

// closeBankShorts closes the bank pool's open shorts at the start of a stock
// round (engine g_1817#close_bank_shorts, called from #stock_round). For every
// corporation on the market — and not sitting on an acquisition/liquidation
// cell — the bank buys shares from the corporation's treasury at the current
// price and uses them to cancel its short position. A bank short with no
// treasury stock to buy stays open (the engine's loop requires
// `corporation.shares.any?`).
func (gs *GameService) closeBankShorts() []string {
	if !gs.rules().ShortsEnabled {
		return nil
	}
	ops := gs.rules().Ops()
	if !ops.Valid() {
		return nil
	}
	names := make([]string, 0, len(gs.state.Companies))
	for name := range gs.state.Companies {
		names = append(names, name)
	}
	sort.Strings(names)

	var effects []string
	for _, name := range names {
		comp := gs.state.Companies[name]
		if comp.MarketPos == game.NotOnMarket {
			continue
		}
		zones := ops.Zones(comp.MarketPos)
		if zones.Acquisition || zones.Close {
			continue
		}
		open := gs.state.GetShortCountFor(game.PoolOwner, name)
		if open <= 0 {
			continue
		}
		cover := min(open, gs.state.GetSharesHeld(name, name))
		if cover <= 0 {
			continue
		}
		// The bank buys the treasury shares at the market price (the
		// corporation is credited) and immediately cancels them against the
		// short position.
		gs.state.AddShares(name, name, -cover)
		gs.state.AddShort(game.PoolOwner, name, -cover)
		comp.AdjustCash(comp.Value * cover)
		effects = append(effects, fmt.Sprintf("Market closes %d %s %s (treasury +$%d)",
			cover, name, plural(cover, "short", "shorts"), comp.Value*cover))
	}
	return effects
}

// transferShares is the M&A friendly sale: a voluntary share transfer at the
// current market price.
func (gs *GameService) transferShares(params map[string]interface{}) *game.Result {
	if gate := gs.requireMARound(); gate != nil {
		return gate
	}

	from := strings.ToUpper(getString(params, "from"))
	to := strings.ToUpper(getString(params, "to"))
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")

	if count <= 0 {
		return game.NewResult(false, "Transfer count must be positive", false)
	}

	fromPlayer, ok := gs.state.Players[from]
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", from), false)
	}
	toPlayer, ok := gs.state.Players[to]
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", to), false)
	}
	comp, ok := gs.state.Companies[company]
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is liquidated", company), false)
	}

	if held := gs.state.GetSharesHeld(from, company); held < count {
		return game.NewResult(false, fmt.Sprintf("%s only has %d %s %s", from, held, company, plural(held, "share", "shares")), false)
	}

	if gs.onLiquidationOrAcquisition(comp) {
		return game.NewResult(false, fmt.Sprintf("%s is in liquidation or acquisition — its shares cannot be transferred", company), false)
	}
	if comp.ShareSize == 2 {
		return game.NewResult(false, fmt.Sprintf("%s is a 2-share corporation — its shares cannot be transferred", company), false)
	}
	// 18USA 11.5: a president may split the president's certificate only so
	// long as another player holds at least two shares, who then takes the
	// presidency. Check the projected holdings (after the transfer closes any
	// shorts, as netPositions does) before mutating anything.
	if from == comp.President {
		need := game.PresidentCertShares(comp.ShareSize)
		if held := gs.state.GetSharesHeld(from, company); held-count < need {
			successor := false
			for name, p := range gs.state.Players {
				if name == from || p.Bankrupt {
					continue
				}
				h := gs.state.GetSharesHeld(name, company)
				if name == to {
					h += count
				}
				if short := gs.state.GetShortCountFor(name, company); short > 0 {
					h -= short
				}
				if h >= need {
					successor = true
					break
				}
			}
			if !successor {
				return game.NewResult(false, fmt.Sprintf(
					"%s cannot split the president's certificate of %s without another player holding at least %d shares",
					from, company, need), false)
			}
		}
	}
	if longs := count - gs.state.GetShortCountFor(to, company); longs > 0 {
		if msg := gs.checkPurchaseLimits(to, company, longs, false); msg != "" {
			return game.NewResult(false, msg, false)
		}
	}

	price := comp.Value
	cost := price * count
	if toPlayer.Cash < cost {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d for %d %s %s (has $%d)", to, cost, count, company, plural(count, "share", "shares"), toPlayer.Cash), false)
	}

	toPlayer.AdjustCash(-cost)
	fromPlayer.AdjustCash(cost)
	gs.state.AddShares(from, company, -count)
	gs.state.AddShares(to, company, count)

	effects := gs.netPositions(company)
	effects = append(effects, gs.refreshCompanyHoldings(company)...)

	res := game.NewResult(true, fmt.Sprintf("%s transfers %d %s to %s @ $%d", from, count, company, to, price), true)
	res.Actor = from
	res.Effects = effects
	return res
}
