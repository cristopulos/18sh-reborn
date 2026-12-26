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

	"18sh-backend/internal/domain/entity"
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
//     the 2-share size are re-denominated in place and the rest of the 5 shares
//     go to the treasury (`5 - issued`). The price does not move.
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
	if msg := gs.restructureBan(comp); msg != "" {
		return game.NewResult(false, msg, false)
	}

	loansTyped := false
	requestedLoans := 0
	if raw, ok := params["loans"]; ok && raw != nil {
		loansTyped = true
		requestedLoans = getInt(params, "loans")
		if requestedLoans < 0 {
			return game.NewResult(false, "Loan count cannot be negative", false)
		}
	}

	originalSize := comp.ShareSize
	newSize := 0
	switch originalSize {
	case 2:
		newSize = 5
	case 5:
		newSize = 10
	default:
		return game.NewResult(false, fmt.Sprintf("%s has %d shares — only 2- and 5-share corporations can convert", company, comp.ShareSize), false)
	}

	tokenCost, tokens := 0, 0
	switch originalSize {
	case 2:
		tokenCost, tokens = 50, 1
	case 5:
		tokenCost, tokens = 100, 2
	}

	// Loan capacity after the size change (§14.1.1/§9).
	maxLoans := newSize
	if id := gs.rules().LoanPrivateID; id != "" {
		if private := gs.state.GetPrivate(id); private != nil && private.Owner == company {
			maxLoans++
		}
	}
	available := maxLoans - comp.Loans
	if poolLeft := gs.state.LoanPoolSize() - gs.state.LoansTaken; available > poolLeft {
		available = poolLeft
	}
	if available < 0 {
		available = 0
	}

	if loansTyped {
		if requestedLoans > available {
			return game.NewResult(false, fmt.Sprintf("%s can take at most %d %s under its new %d-share size (%d already held, pool has %d left)",
				company, available, plural(available, "loan", "loans"), newSize, comp.Loans,
				gs.state.LoanPoolSize()-gs.state.LoansTaken), false)
		}
	} else if comp.Cash < tokenCost {
		needed := (tokenCost - comp.Cash + game.LoanValue - 1) / game.LoanValue
		if needed <= available {
			return game.NewResult(false, fmt.Sprintf(
				"%s needs %d %s to afford the $%d station-token purchase — use `%s convert loans %d`, or `%s convert loans 0` to go into liquidation",
				company, needed, plural(needed, "loan", "loans"), tokenCost, company, needed, company), false)
		}
	}

	var effects []string
	switch originalSize {
	case 2:
		// 2 → 5 (g_1817#convert, `when 2`): the president's certificate
		// becomes the 40% certificate of the new size — 2 of the 5 shares —
		// and the remaining shares are issued at 20% each to the company's
		// own stock (the company possesses its unissued shares). The price is
		// untouched by a conversion. No holder gains or loses shares.
		comp.ShareSize = 5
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
	}

	// §14.1.1: take any desired loans under the new size before paying tokens.
	if loansTyped && requestedLoans > 0 {
		loanRes := gs.takeLoan(map[string]interface{}{"company": company, "count": requestedLoans})
		if !loanRes.Success {
			return loanRes
		}
		effects = append(effects, loanRes.Message)
		effects = append(effects, loanRes.Effects...)
	}

	gs.state.SaleBundles[restructureKey(company)] = gs.setToken()
	effects = append(effects, gs.refreshCompanyHoldings(company)...)

	// §14.1.1: the mandatory station-token purchase. The conversion stands
	// either way; a company short of cash is liquidated (price token to the
	// red liquidation area) instead of paying.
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
// 2+2→5 (sum price; each 2-share certificate becomes one 20% share) or
// 5+5→10 (average price, 1-for-1 exchange).
// With different presidents the survivor's president buys one more share to
// complete the 5-share president certificate. In a 5+5 merger the presidency
// goes to the largest holder, ties staying with the survivor's president.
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
	for _, comp := range []*entity.Company{a, b} {
		if msg := gs.restructureBan(comp); msg != "" {
			return game.NewResult(false, msg, false)
		}
		// Each 2-share president hands in the full president's certificate.
		if comp.ShareSize == 2 && gs.state.GetSharesHeld(comp.President, comp.Name) != 2 {
			return game.NewResult(false, fmt.Sprintf("%s cannot merge: its president must hold both shares", comp.Name), false)
		}
	}

	// §14.1.2: `by PLAYER` names the president of the initiating company.
	// Without it the survivor's president initiates, as before.
	initiator := strings.ToUpper(getString(params, "initiator"))
	if initiator != "" {
		if initiator != a.President && initiator != b.President {
			return game.NewResult(false, fmt.Sprintf(
				"%s is not the president of %s or %s — the initiating player must be one of their presidents",
				initiator, absorbed, survivor), false)
		}
	} else {
		initiator = b.President
	}
	otherPresident := a.President
	if initiator == a.President {
		otherPresident = b.President
	}

	// Cross-owner 2+2 merger (engine g_1817/conversion.rb:121-129): when the two
	// 2-share corporations have different presidents, the initiating company's
	// president forms the merged president certificate and pays the new share
	// price into the survivor's treasury. Validate the payment here, before any
	// mutation, so a president who cannot afford it leaves the whole merge
	// untouched.
	crossOwner := a.ShareSize == 2 && a.President != b.President
	presidentPrice := 0
	if crossOwner {
		presidentPrice = a.Value + b.Value
		if ops := gs.rules().Ops(); ops.Valid() {
			_, presidentPrice = ops.SnapDown(a.Value + b.Value)
		}
		if payer, ok := gs.state.Players[initiator]; !ok || payer.Cash < presidentPrice {
			return game.NewResult(false, fmt.Sprintf("%s cannot afford the $%d presidency payment for %s",
				initiator, presidentPrice, survivor), false)
		}
	}

	var effects []string
	priceA, priceB := a.Value, b.Value

	// F4 (audit 2026-11-29): migrate the absorbed corporation's open shorts
	// to the survivor (engine g_1817#migrate_shares converts negative target
	// shares into survivor shorts). Only a borrowed share still present as a
	// minted pool counterpart in the absorbed pool is removed and re-minted on
	// the survivor, keeping both ledgers paired; borrowed shares already bought
	// by players transfer 1-for-1 below. Legacy shorts without a minted
	// counterpart simply become survivor shorts (no pool share is created).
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
			// Only a borrowed share still in the absorbed pool is re-minted:
			// a borrowed share already bought by a player transfers 1-for-1
			// below and must not be created a second time (14.1.2).
			gs.state.AddShares(game.PoolOwner, survivor, mintedAbsorbed)
		}
		for _, sh := range gs.state.Shorts {
			if sh.Company != absorbed || sh.Count <= 0 {
				continue
			}
			gs.state.AddShort(sh.Owner, survivor, sh.Count)
			effects = append(effects, fmt.Sprintf("%s: %d %s short → %s short (borrowed share re-minted %d in pool)",
				sh.Owner, sh.Count, absorbed, survivor, mintedAbsorbed))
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
		// 2+2→5 (§14.1.2): price = sum snapped DOWN. Each president hands in
		// a 2-share certificate for one 20% share. The survivor's president
		// ends with the 40% certificate — made of both exchanged shares when
		// they presided over both, otherwise by buying the second share.
		price := priceA + priceB
		if ops.Valid() {
			idx, snapped := ops.SnapDown(priceA + priceB)
			gs.setMarketPos(b, idx)
			price = snapped
			b.Value = price
		}
		effects = append(effects, fmt.Sprintf("Price $%d + $%d → $%d", priceA, priceB, price))

		gs.state.ClearCompanyShares(survivor)
		gs.state.AddShares(initiator, survivor, 2)
		if crossOwner {
			gs.state.Players[initiator].AdjustCash(-price)
			b.AdjustCash(price)
			gs.state.AddShares(otherPresident, survivor, 1)
			effects = append(effects,
				fmt.Sprintf("%s pays $%d for the %s presidency", initiator, price, survivor),
				fmt.Sprintf("%s receives 1 %s share for the %s certificate", otherPresident, survivor, absorbed))
		}
	} else {
		// 5+5→10: price = average snapped DOWN; 1-for-1 exchange.
		newSize = 10
		price := (priceA + priceB) / 2
		if ops.Valid() {
			idx, snapped := ops.SnapDown(price)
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

	gs.state.Takeovers = append(gs.state.Takeovers, game.Takeover{Company: absorbed, By: survivor})
	b.ShareSize = newSize
	effects = append(effects, gs.netPositions(survivor)...)
	// The survivor's share count must match its new size: any missing share
	// goes to the COMPANY TREASURY.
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
	// president. 14.1.2 asks for the most shares only, so one share is enough
	// when closed shorts leave nobody with two.
	incumbent := b.President
	if crossOwner {
		// The initiating president bought the president certificate in the
		// cross-owner 2+2 branch and takes the seat.
		b.President = initiator
	} else {
		// 14.1.2: "The player with the most shares is the president of the
		// new company." A tie goes to the former president of the initiating
		// company.
		bestName, bestHolding := incumbent, gs.state.GetSharesHeld(incumbent, survivor)
		if initiator != "" && initiator != incumbent {
			if held := gs.state.GetSharesHeld(initiator, survivor); held >= bestHolding {
				bestName, bestHolding = initiator, held
			}
		}
		for _, name := range gs.state.ClockwiseFrom(incumbent) {
			if name == incumbent || name == initiator {
				continue
			}
			if held := gs.state.GetSharesHeld(name, survivor); held > bestHolding {
				bestName, bestHolding = name, held
			}
		}
		if bestHolding <= 0 {
			bestName = "" // no player holds a share
		}
		b.President = bestName
		if bestName == "" && incumbent != "" {
			effects = append(effects, fmt.Sprintf("%s has no president", survivor))
		} else if incumbent != bestName {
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
	a.Income = 0
	a.LastRevenue = 0
	// F11 (audit 2026-11-29): the absorbed shell leaves the market — a stale
	// position kept it on the price row and let the SR-end logic touch it.
	a.MarketPos = game.NotOnMarket
	a.MarketCell = nil
	a.Par = 0
	a.Value = 0
	gs.state.RemoveFromOperatingQueue(absorbed)
	gs.state.AdvanceActiveCompany()
	effects = append(effects, fmt.Sprintf("%s absorbed into %s and liquidated", absorbed, survivor))

	gs.state.SaleBundles[restructureKey(survivor)] = gs.setToken()
	gs.cancelMarketShorts(survivor)
	gs.state.UpdateSecurity(survivor)

	res := game.NewResult(true, fmt.Sprintf("%s + %s → %s (merged)", absorbed, survivor, survivor), true)
	res.Actor = survivor
	res.Effects = effects
	return res
}
