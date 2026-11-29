// internal/application/merger.go
//
// 18USA M&A round commands (Phase E3): 2→5 and 5→10 conversions, mergers and
// friendly share transfers. Handlers live here to keep game_service.go
// navigable; dispatch stays in executeCommand.
package application

import (
	"fmt"
	"sort"
	"strings"

	"18sh-backend/internal/domain/game"
)

// isMarketOwner reports whether an owner key is the reserved bank-pool bucket.
// Only the bank holds shares besides companies and players.
func isMarketOwner(owner string) bool {
	return owner == game.PoolOwner
}

// requireMARound gates a command on the 18USA M&A round.
func (gs *GameService) requireMARound() *game.Result {
	if !gs.rules().MAEnabled {
		return game.NewResult(false, "M&A actions are only available in 18USA", false)
	}
	if gs.state.Round != game.RoundMA {
		return game.NewResult(false, "M&A actions happen in the M&A round (use: next MA)", false)
	}
	return nil
}

// convertCompany converts a 2-share corporation to 5 shares, or a 5-share
// corporation to 10 shares, mirroring g_1817#convert (inherited by 18USA):
//
//   - 2→5: the president's certificate becomes the 40% (2-of-5) certificate and
//     3 × 20% shares are issued to the corporation's treasury
//     (`lib/engine/game/g_1817/game.rb:472-496`, `when 2`). Holders already at
//     the 2-share size are re-denominated in place: the president gains the
//     second share of the president certificate, the rest of the 5 shares go to
//     the treasury (`5 - issued`). The price does not move.
//   - 5→10: every record keeps its COUNT — each 20% certificate becomes a 10%
//     certificate, the president's certificate becomes 20% (2 of 10) and 5 new
//     10% shares are issued to the corporation's treasury
//     (`g_1817/game.rb:481-484`, `migrate_shares` at `:561-563`). This is an
//     issuance, never a stock split: the price is unchanged and no certificate
//     count doubles.
//   - Station-marker purchase (§14.1.1, user decision 2026-11-29 — now
//     enforced): a conversion MUST buy tokens — $50 (1 token) for 2→5,
//     $100 (2 tokens) for 5→10 — and a company that cannot afford the
//     purchase is placed in liquidation (share price token to the red
//     area). Loans may be taken first per the normal rules (a separate,
//     table-driven step — the tracker does not auto-loan here). The
//     8-token skip / 7-token half-price exceptions are not modeled: the
//     tracker does not track station tokens on the map, so the table
//     corrects those rare cases manually.
//
// Players buy the new treasury shares from the corporation after the
// conversion (the engine's PostConversion step); the tracker models those
// purchases with `buys … from <CO>`.
func (gs *GameService) convertCompany(params map[string]interface{}) *game.Result {
	if gate := gs.requireMARound(); gate != nil {
		return gate
	}

	company := strings.ToUpper(getString(params, "company"))
	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is liquidated", company), false)
	}

	var effects []string
	originalSize := comp.ShareSize

	switch comp.ShareSize {
	case 2:
		// 2 → 5 (g_1817#convert, `when 2`): the president's certificate
		// becomes the 40% certificate of the new size — 2 of the 5 shares —
		// and the remaining shares are issued at 20% each to the company's
		// own stock (the company possesses its unissued shares). The price is
		// untouched by a conversion.
		comp.ShareSize = 5
		if president := comp.President; president != "" {
			if held := gs.state.GetSharesHeld(president, company); held < 2 {
				gs.state.AddShares(president, company, 2-held)
			}
		}
		if fill := 5 - gs.state.GetTotalSharesHeld(company); fill > 0 {
			gs.state.AddShares(company, company, fill)
		}
		treasury := gs.state.GetSharesHeld(company, company)
		effects = append(effects,
			fmt.Sprintf("%s converts 2→5 shares (president certificate becomes the 40%% certificate, %d × 20%% %s to the %s treasury, price unchanged)",
				company, treasury, plural(treasury, "share", "shares"), company))

	case 5:
		// 5 → 10 (g_1817#convert, `when 5`): holder counts stay put — a 20%
		// certificate becomes a 10% certificate and the president certificate
		// becomes 20% (2 shares) — and 5 new 10% shares are issued to the
		// corporation's treasury. This is an issuance, never a split: the
		// price is unchanged and no count doubles.
		comp.ShareSize = 10
		gs.state.AddShares(company, company, 5)
		effects = append(effects,
			fmt.Sprintf("%s converts 5→10 shares (holdings re-denominated 20%%→10%%, 5 × 10%% shares to the %s treasury, price unchanged)",
				company, company))

	default:
		return game.NewResult(false, fmt.Sprintf("%s has %d shares — only 2- and 5-share corporations can convert", company, comp.ShareSize), false)
	}

	effects = append(effects, gs.refreshCompanyHoldings(company)...)

	// §14.1.1: the mandatory station-token purchase. The conversion stands
	// either way; a company short of cash is liquidated (price token to the
	// red liquidation area) instead of paying.
	tokenCost, tokens := 0, 0
	switch originalSize {
	case 2:
		tokenCost, tokens = 50, 1
	case 5:
		tokenCost, tokens = 100, 2
	}
	if tokenCost > 0 {
		if comp.Cash >= tokenCost {
			comp.AdjustCash(-tokenCost)
			effects = append(effects,
				fmt.Sprintf("%s pays $%d for %d additional station token%s (mandatory on conversion, §14.1.1)",
					company, tokenCost, tokens, plural(tokens, "", "s")))
		} else {
			effects = append(effects, gs.forceLiquidation(comp)...)
			effects = append(effects,
				fmt.Sprintf("%s cannot afford the mandatory $%d station-token purchase — forced into liquidation", company, tokenCost))
		}
	}

	res := game.NewResult(true, fmt.Sprintf("%s converted", company), true)
	res.Actor = company
	res.Effects = effects
	return res
}

// mergeCompanies merges two same-sized corporations into the survivor:
// 2+2→5 (sum price; all shares convert 1-for-1 into the survivor; the 5th
// share goes to the survivor's treasury) or
// 5+5→10 (average price, 1-for-1 exchange; 5 new shares to the treasury).
// With different presidents the 2+2 merger also has the survivor's president
// buy the merged president certificate (engine g_1817/conversion.rb:121-129);
// the absorbed president receives one share free. Otherwise the presidency
// goes to the largest holder of the survivor, not the acting player (engine
// g_1817#migrate_shares).
func (gs *GameService) mergeCompanies(params map[string]interface{}) *game.Result {
	if gate := gs.requireMARound(); gate != nil {
		return gate
	}

	absorbed := strings.ToUpper(getString(params, "absorbed"))
	survivor := strings.ToUpper(getString(params, "survivor"))

	if absorbed == survivor {
		return game.NewResult(false, "A corporation cannot merge with itself", false)
	}

	a, ok := gs.state.Companies[absorbed]
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", absorbed), false)
	}
	b, ok := gs.state.Companies[survivor]
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", survivor), false)
	}
	if a.Status == game.CompanyStatusLiquidated || b.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, "Liquidated corporations cannot merge", false)
	}
	if a.ShareSize != b.ShareSize {
		return game.NewResult(false, fmt.Sprintf("%s (%d shares) and %s (%d shares) must have the same share size",
			absorbed, a.ShareSize, survivor, b.ShareSize), false)
	}
	if a.ShareSize != 2 && a.ShareSize != 5 {
		return game.NewResult(false, "Only 2- and 5-share corporations can merge", false)
	}

	// Cross-owner 2+2 merger (engine g_1817/conversion.rb:121-129): when the two
	// 2-share corporations have different presidents, the SURVIVOR's president
	// forms the merged president certificate and pays the new share price into
	// the survivor's treasury. Validate the payment here, before any mutation,
	// so a president who cannot afford it leaves the whole merge untouched.
	crossOwner := a.ShareSize == 2 &&
		a.President != "" && b.President != "" && a.President != b.President
	presidentPrice := 0
	if crossOwner {
		presidentPrice = a.Value + b.Value
		if ops := gs.rules().Ops(); ops.Valid() {
			_, presidentPrice = ops.SnapDown(a.Value + b.Value)
		}
		if payer, ok := gs.state.Players[b.President]; !ok || payer.Cash < presidentPrice {
			return game.NewResult(false, fmt.Sprintf("%s cannot afford the $%d presidency payment for %s",
				b.President, presidentPrice, survivor), false)
		}
	}

	var effects []string
	priceA, priceB := a.Value, b.Value

	// F4 (audit 2026-11-29): migrate the absorbed corporation's open shorts
	// to the survivor (engine g_1817#migrate_shares converts negative target
	// shares into survivor shorts). Each short's minted pool counterpart is
	// removed from the absorbed pool and re-minted on the survivor, so both
	// ledgers stay paired; remaining absorbed pool records are genuine sold
	// shares and transfer 1-for-1 below. Legacy shorts without a minted
	// counterpart simply re-mint on the survivor (same fallback as covering).
	absorbedShorts := 0
	for _, sh := range gs.state.Shorts {
		if sh.Company == absorbed && sh.Count > 0 {
			absorbedShorts += sh.Count
		}
	}
	if absorbedShorts > 0 {
		mintedAbsorbed := min(gs.state.GetPoolShares(absorbed), absorbedShorts)
		if mintedAbsorbed > 0 {
			gs.state.AddShares(game.PoolOwner, absorbed, -mintedAbsorbed)
		}
		for _, sh := range gs.state.Shorts {
			if sh.Company != absorbed || sh.Count <= 0 {
				continue
			}
			gs.state.AddShort(sh.Owner, survivor, sh.Count)
			gs.state.AddShares(game.PoolOwner, survivor, sh.Count)
			effects = append(effects, fmt.Sprintf("%s: %d %s short → %s short (borrowed share re-minted)",
				sh.Owner, sh.Count, absorbed, survivor))
		}
	}

	type holder struct {
		owner string
		count int
	}
	var holders []holder
	for _, share := range gs.state.Shares {
		if share.Company == absorbed && share.Count > 0 {
			holders = append(holders, holder{share.Owner, share.Count})
		}
	}
	sort.SliceStable(holders, func(i, j int) bool { return holders[i].owner < holders[j].owner })

	newSize := 5
	ops := gs.rules().Ops()
	if a.ShareSize == 2 {
		// 2+2→5: price = sum snapped DOWN; every share of both corporations
		// converts 1-for-1 into the survivor (50% → 20%), and the 5th share
		// is placed in the survivor's treasury. Different presidents also pay
		// for the merged president certificate (see the crossOwner block).
		price := priceA + priceB
		if ops.Valid() {
			idx, snapped := ops.SnapDown(priceA + priceB)
			gs.setMarketPos(b, idx)
			price = snapped
			b.Value = price
		}
		effects = append(effects, fmt.Sprintf("Price $%d + $%d → $%d", priceA, priceB, price))

		for _, h := range holders {
			if h.owner == absorbed {
				if crossOwner {
					// The absorbed charter retires with its unissued stock: the
					// merged 5-share company has exactly one 20% treasury share
					// (the two presidents now hold the other four), issued by the
					// fill below if the survivor was fully sold.
					effects = append(effects, fmt.Sprintf("%d %s treasury %s cancelled in the merger",
						h.count, absorbed, plural(h.count, "share", "shares")))
					continue
				}
				// The absorbed company's own unsold stock passes to the
				// survivor's treasury (the survivor is the accounting entity).
				gs.state.AddShares(survivor, survivor, h.count)
				effects = append(effects, fmt.Sprintf("%d %s treasury %s → %s treasury", h.count, absorbed, plural(h.count, "share", "shares"), survivor))
				continue
			}
			gs.state.AddShares(h.owner, survivor, h.count)
			if !isMarketOwner(h.owner) {
				effects = append(effects, fmt.Sprintf("%s: %d %s → %d %s", h.owner, h.count, absorbed, h.count, survivor))
			} else {
				effects = append(effects, fmt.Sprintf("%d %s pool %s → %s POOL", h.count, absorbed, plural(h.count, "share", "shares"), survivor))
			}
		}

		if crossOwner {
			// g_1817/conversion.rb:121-129: the survivor's president pays the new
			// share price to the survivor's treasury and receives the converted
			// president certificate (his converted share + this bought one = the
			// 2-share, 40% cert). The absorbed president receives one share free.
			if payer, ok := gs.state.Players[b.President]; ok {
				payer.AdjustCash(-price)
			}
			b.AdjustCash(price)
			gs.state.AddShares(b.President, survivor, 1)
			gs.state.AddShares(a.President, survivor, 1)
			effects = append(effects,
				fmt.Sprintf("%s pays $%d for the %s presidency", b.President, price, survivor),
				fmt.Sprintf("%s receives 1 %s share free", a.President, survivor))
		}

		// The merged president holds EXACTLY the president certificate (2
		// shares = 40% of the 5-share company, engine convert(): the fixed
		// layout is pres cert + 3×20%). Any extra the president ends with —
		// surplus survivor stock or his own absorbed claims converted above —
		// collapses into the survivor's treasury; a president below the cert
		// (possible when the survivor's second share was not his) is topped up
		// out of the same layout. Without this the 1-for-1 exchange lets one
		// player accumulate up to 80% of the merged company.
		if b.President != "" {
			cert := game.PresidentCertShares(newSize)
			held := gs.state.GetSharesHeld(b.President, survivor)
			if held > cert {
				surplus := held - cert
				gs.state.AddShares(b.President, survivor, -surplus)
				gs.state.AddShares(survivor, survivor, surplus)
				effects = append(effects, fmt.Sprintf("%s keeps only the president certificate: %d surplus %s → treasury",
					b.President, surplus, plural(surplus, "share", "shares")))
			} else if held < cert {
				topUp := cert - held
				gs.state.AddShares(b.President, survivor, topUp)
				effects = append(effects, fmt.Sprintf("%s receives %d %s to form the president certificate",
					b.President, topUp, plural(topUp, "share", "shares")))
			}
		}
	} else {
		// 5+5→10: price = average snapped DOWN; 1-for-1 exchange.
		newSize = 10
		price := (priceA + priceB) / 2
		if ops.Valid() {
			idx, snapped := ops.SnapDown((priceA + priceB) / 2)
			gs.setMarketPos(b, idx)
			price = snapped
			b.Value = price
		}
		effects = append(effects, fmt.Sprintf("Price avg($%d, $%d) → $%d", priceA, priceB, price))

		for _, h := range holders {
			if h.owner == absorbed {
				gs.state.AddShares(survivor, survivor, h.count)
				effects = append(effects, fmt.Sprintf("%d %s treasury %s → %s treasury", h.count, absorbed, plural(h.count, "share", "shares"), survivor))
				continue
			}
			gs.state.AddShares(h.owner, survivor, h.count)
			if !isMarketOwner(h.owner) {
				effects = append(effects, fmt.Sprintf("%s: %d %s → %d %s", h.owner, h.count, absorbed, h.count, survivor))
			}
		}
	}

	// The absorbed corporation's treasury and loans move to the survivor.
	if a.Cash != 0 {
		b.AdjustCash(a.Cash)
		effects = append(effects, fmt.Sprintf("%s treasury $%d → %s", absorbed, a.Cash, survivor))
		a.Cash = 0
	}
	if a.Loans > 0 {
		b.Loans += a.Loans
		effects = append(effects, fmt.Sprintf("%d %s transferred to %s", a.Loans, plural(a.Loans, "loan", "loans"), survivor))
		a.Loans = 0
	}

	b.ShareSize = newSize
	// The survivor's share count must match its new size: any missing share
	// goes to the COMPANY TREASURY (18USA 2+2 merger: exactly 1 treasury share).
	// heldB excludes POOL records — they are accounted for separately below
	// (same pattern as convertCompany), otherwise the market shares are
	// double-subtracted and the survivor under-issues.
	heldB := 0
	for _, share := range gs.state.Shares {
		if share.Company == survivor && share.Count > 0 &&
			share.Owner != game.PoolOwner {
			heldB += share.Count
		}
	}
	if fill := newSize - (heldB + gs.state.GetPoolShares(survivor)); fill > 0 {
		gs.state.AddShares(survivor, survivor, fill)
		effects = append(effects, fmt.Sprintf("%d %s to the %s treasury", fill, plural(fill, "share", "shares"), survivor))
	}

	// Presidency: the largest holder of the surviving corporation takes the
	// seat (engine g_1817#migrate_shares / conversion.rb#process_merge), not
	// the acting player (priority deal). Ties keep the incumbent survivor
	// president, and a candidate must hold at least the president certificate
	// (2 shares of a 5/10-share corporation, engine `presidents_percent`).
	incumbent := b.President
	if crossOwner {
		// The survivor's president bought the president certificate in the
		// cross-owner 2+2 branch; the absorbed president's free share leaves
		// both at 2 shares, so the largest-holder pick must not take the seat.
		b.President = incumbent
	} else {
		bestName, bestHolding := incumbent, gs.state.GetSharesHeld(incumbent, survivor)
		names := make([]string, 0, len(gs.state.Players))
		for name := range gs.state.Players {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if name == incumbent {
				continue
			}
			if held := gs.state.GetSharesHeld(name, survivor); held > bestHolding {
				bestName, bestHolding = name, held
			}
		}
		if bestName == "" || bestHolding < game.PresidentCertShares(newSize) {
			// Nobody holds the president certificate: keep a vacant/incumbent seat.
			bestName = incumbent
		}
		b.President = bestName
		if incumbent != b.President && b.President != "" {
			effects = append(effects, fmt.Sprintf("%s president: %s → %s", survivor, incumbent, b.President))
		}
	}

	// Retire the absorbed corporation (kept for display, E5 representation).
	gs.state.ClearCompanyShares(absorbed)
	gs.state.ClearCompanyShorts(absorbed)
	a.Status = game.CompanyStatusLiquidated
	a.Floated = false
	a.President = ""
	a.Secure = false
	a.InterestDue = 0
	a.Loans = 0
	// F11 (audit 2026-11-29): the absorbed shell leaves the market — a stale
	// position kept it on the price row and let the SR-end logic touch it.
	a.MarketPos = game.NotOnMarket
	a.MarketCell = nil
	a.Par = 0
	a.Value = 0
	effects = append(effects, fmt.Sprintf("%s absorbed into %s and liquidated", absorbed, survivor))

	gs.state.UpdateSecurity(survivor)

	res := game.NewResult(true, fmt.Sprintf("%s + %s → %s (merged)", absorbed, survivor, survivor), true)
	res.Actor = survivor
	res.Effects = effects
	return res
}
