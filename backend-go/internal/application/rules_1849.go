// internal/application/rules_1849.go
//
// The 1849 engine commands and rules. Everything here is gated by the
// RulesProfile (phases, last certificate, bonds, E-tokens, company order) so
// the shared handlers only carry small hooks; every other variant keeps its
// exact previous behavior.
//
// Spec: docs/1849-rules-plan.md.
package application

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/domain/game/variants"
)

// 1849 phase names (the profile's Phases.Order).
const (
	phase4H  = "4H"
	phase6H  = "6H"
	phase8H  = "8H"
	phase10H = "10H"
	phase12H = "12H"
	phase16H = "16H"
)

// Per-turn / per-round markers stored in State.SaleBundles (setToken style).
func issueKey(company string) string      { return "issue|" + company }
func tokenBuyKey(company string) string   { return "token|" + company }
func bondTurnKey(company string) string   { return "bondturn|" + company }
func bondIssuedKey(company string) string { return "bondissued|" + company }
func bondRepaidKey(company string) string { return "bondrepaid|" + company }
func closedKey(company string) string     { return "closed|" + company }

// revenueDecisionKey marks a corporation that already took its revenue /
// dividend decision in the current turn, so `done` knows to run the
// zero-revenue withhold only when no decision was recorded.
func revenueDecisionKey(company string) string { return game.RevenueDecisionKey(company) }

// markRevenueDecision records that the company took its revenue/dividend
// decision in the current operating turn.
func (gs *GameService) markRevenueDecision(company string) {
	gs.state.SaleBundles[revenueDecisionKey(company)] = gs.setToken()
}

// revenueDecided reports whether the company took its revenue decision this
// turn. For a save too old to tell it says yes, so that `done` leaves the price
// alone.
func (gs *GameService) revenueDecided(company string) bool {
	mark := gs.state.SaleBundles[revenueDecisionKey(company)]
	return mark == gs.setToken() || mark == gs.setToken()+game.RevenueDecisionUnknown
}

// secondRevenueDecision refuses a second revenue decision in one operating
// turn: a company runs its trains once (1830 6.5, 1846 6.7, 1849 10.5,
// 1862 7.8, 1889 8.6, 18USA 12.5).
func (gs *GameService) secondRevenueDecision(company string) *game.Result {
	if gs.state.Round != game.RoundOR || gs.state.SaleBundles[revenueDecisionKey(company)] != gs.setToken() {
		return nil
	}
	return game.NewResult(false, fmt.Sprintf(
		"%s already took its revenue decision this turn — use `undo` to correct it", company), false)
}

// Per-turn sale reordering (1849 reorder_corps). The token includes the
// round type and number; the actor marks whose stock-round turn the snapshot
// and moved set belong to, so old per-round keys in saves are simply ignored.
func saleActorKey(token string) string         { return "saleactor|" + token }
func saleOrderSnapshotKey(token string) string { return "saleorder|" + token }
func saleOrderRankKey(token, company string) string {
	return "saleorder|" + token + "|" + company
}
func saleMovedKey(token, company string) string {
	return "salemoved|" + token + "|" + company
}

// ---------------------------------------------------------------------------
// Gates and small helpers
// ---------------------------------------------------------------------------

// is1849 reports whether the current variant runs the 1849 engine. The phase
// tracker is the profile marker unique to it.
func (gs *GameService) is1849() bool { return gs.rules().Phases.Enabled }

// require1849 rejects a command outside 1849 with a clear message.
func (gs *GameService) require1849(feature string) *game.Result {
	if gs.is1849() {
		return nil
	}
	return game.NewResult(false, fmt.Sprintf("%s is only available in 1849", feature), false)
}

// currentPhase returns the live phase (or the profile's first phase).
func (gs *GameService) currentPhase() string {
	rules := gs.rules()
	if rules.Phase != "" {
		return rules.Phase
	}
	return rules.Phases.Start
}

// phaseAtLeast reports whether the current phase is at or after target.
func (gs *GameService) phaseAtLeast(target string) bool {
	rules := gs.rules()
	return game.PhaseAtLeast(rules.Phases.Order, gs.currentPhase(), target)
}

// anyCompanyStarted reports whether any 1849 company has ever been parred (the
// "first par" boundary for options, the company order and the RSA). A company
// that closed keeps its record, so it still counts.
func (gs *GameService) anyCompanyStarted() bool {
	rules := gs.rules()
	for _, name := range rules.CompanyOrder {
		if comp := gs.state.Companies[name]; comp != nil &&
			(comp.Par > 0 || comp.Status == game.CompanyStatusLiquidated) {
			return true
		}
	}
	return false
}

// companyStarted reports whether a company is in play (parred and not closed).
func (gs *GameService) companyStarted(name string) bool {
	comp := gs.state.Companies[name]
	return comp != nil && comp.Par > 0 && comp.Status != game.CompanyStatusLiquidated
}

// nextCompanyInOrder returns the first company of the starting order that has
// not started yet (closed companies count as not started).
func (gs *GameService) nextCompanyInOrder() string {
	for _, name := range gs.state.StartOrder {
		if !gs.companyStarted(name) {
			return name
		}
	}
	return ""
}

// companyLimit1849 returns how many companies take part for a roster/options.
func companyLimit1849(rules game.RulesProfile, players int, options map[string]bool) int {
	for _, rule := range rules.CorpCountRules {
		if rule.Players != players {
			continue
		}
		if rule.Option != "" && !options[rule.Option] {
			continue
		}
		return rule.Count
	}
	return len(rules.CompanyOrder)
}

// companyLimitNow1849 is companyLimit1849 for the current roster and options.
func (gs *GameService) companyLimitNow1849() int {
	return companyLimit1849(gs.rules(), gs.state.PlayerCountForLimit(), gs.state.Options)
}

// refitStartOrder1849 fits a company order that is already set to a roster or
// option that changed the number of companies (2.2): the last place cards
// leave the game, or come back when more companies take part again. oldLimit
// is the number before the change. Nothing moves after the first par.
func (gs *GameService) refitStartOrder1849(oldLimit int) []string {
	rules := gs.rules()
	order := gs.state.StartOrder
	if !rules.LastCertificate || len(order) == 0 || gs.anyCompanyStarted() {
		return nil
	}
	limit := gs.companyLimitNow1849()
	if len(order) > limit {
		gs.state.StartOrder = append([]string(nil), order[:limit]...)
		return []string{fmt.Sprintf("%s out of play — %d companies take part", strings.Join(order[limit:], ", "), limit)}
	}
	if limit <= oldLimit || len(order) != oldLimit {
		return nil // an order the table typed short stays as it is
	}
	fitted := append([]string(nil), order...)
	for _, name := range rules.CompanyOrder {
		if len(fitted) < limit && !containsName(fitted, name) {
			fitted = append(fitted, name)
		}
	}
	gs.state.StartOrder = fitted
	return []string{fmt.Sprintf("%s back in play — %d companies take part", strings.Join(fitted[len(order):], ", "), limit)}
}

func containsName(list []string, name string) bool {
	for _, item := range list {
		if item == name {
			return true
		}
	}
	return false
}

func sortedCompanyNames(companies map[string]*entity.Company) []string {
	names := make([]string, 0, len(companies))
	for name := range companies {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (gs *GameService) playerHoldsAnyShares(player string) bool {
	for _, share := range gs.state.Shares {
		if share.Owner == player && share.Count > 0 {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// phase <4H|6H|8H|10H|12H|16H>
// ---------------------------------------------------------------------------

func (gs *GameService) setPhase1849(params map[string]interface{}) *game.Result {
	if res := gs.require1849("Phase tracking"); res != nil {
		return res
	}
	rules := gs.rules()
	target := strings.ToUpper(strings.TrimSpace(getString(params, "phase")))
	targetIndex := game.PhaseIndex(rules.Phases.Order, target)
	if targetIndex < 0 {
		return game.NewResult(false, fmt.Sprintf("Unknown phase %q — use %s",
			getString(params, "phase"), strings.Join(rules.Phases.Order, ", ")), false)
	}
	current := gs.currentPhase()
	currentIndex := game.PhaseIndex(rules.Phases.Order, current)
	if targetIndex <= currentIndex {
		return game.NewResult(false, fmt.Sprintf("Phase can only move forward (now %s)", current), false)
	}

	gs.state.Phase = rules.Phases.Order[targetIndex]
	var effects []string
	for i := currentIndex + 1; i <= targetIndex; i++ {
		switch rules.Phases.Order[i] {
		case phase6H:
			effects = append(effects, "6H: par 144 is now available; companies may buy privates from players")
		case phase8H:
			effects = append(effects, "8H: bonds are available (option bonds)")
		case phase10H:
			effects = append(effects, "10H: par 216 is now available")
		case phase12H:
			effects = append(effects, "12H: private companies close; companies can no longer buy privates")
			effects = append(effects, "Messina earthquake: B14 goes back to yellow, its stations leave the game")
		case phase16H:
			effects = append(effects, "16H: the blue zone is open")
		}
	}
	if rules.PrivateClosePhase != "" && gs.phaseAtLeast(rules.PrivateClosePhase) {
		effects = append(effects, gs.closeAllPrivates1849()...)
	}
	if perSet := rules.Phases.ORsPerSet[gs.state.Phase]; perSet > 0 {
		effects = append(effects, fmt.Sprintf("%d %s per set after the next stock round", perSet, plural(perSet, "operating round", "operating rounds")))
	}

	res := game.NewResult(true, fmt.Sprintf("Phase %s", gs.state.Phase), true)
	res.Effects = effects
	return res
}

// closeAllPrivates1849 marks every 1849 private closed at phase 12H. The
// roster is materialised first so unbought privates are closed too.
func (gs *GameService) closeAllPrivates1849() []string {
	if len(gs.state.Privates) == 0 {
		gs.state.Privates = variants.GetPrivateCompaniesForPlayers(gs.state.GameVariant, len(gs.state.Players))
	}
	closed := 0
	for _, private := range gs.state.Privates {
		if gs.closePrivate(private) {
			closed++
		}
	}
	if closed == 0 {
		return nil
	}
	return []string{fmt.Sprintf("%d %s closed", closed, plural(closed, "private company", "private companies"))}
}

// ---------------------------------------------------------------------------
// option <name> on|off
// ---------------------------------------------------------------------------

func (gs *GameService) setOption(params map[string]interface{}) *game.Result {
	rules := gs.rules()
	if len(rules.GameOptions) == 0 {
		return game.NewResult(false, "Options are only available in 1849", false)
	}
	name := strings.ToLower(getString(params, "name"))
	on := getBool(params, "on")
	rule, ok := rules.GameOptions[name]
	if !ok {
		names := make([]string, 0, len(rules.GameOptions))
		for key := range rules.GameOptions {
			names = append(names, key)
		}
		sort.Strings(names)
		return game.NewResult(false, fmt.Sprintf("Unknown option %q — options: %s", name, strings.Join(names, ", ")), false)
	}
	if gs.anyCompanyStarted() {
		return game.NewResult(false, "Options can only be changed before the first par", false)
	}
	if on {
		for _, required := range rule.Requires {
			if !gs.state.Options[required] {
				return game.NewResult(false, fmt.Sprintf("The %s option needs %s on", name, strings.Join(rule.Requires, " and ")), false)
			}
		}
	} else {
		others := make([]string, 0, len(rules.GameOptions))
		for other := range rules.GameOptions {
			others = append(others, other)
		}
		sort.Strings(others)
		for _, other := range others {
			if !gs.state.Options[other] {
				continue
			}
			for _, required := range rules.GameOptions[other].Requires {
				if required == name {
					return game.NewResult(false, fmt.Sprintf("The %s option needs %s — turn %s off first",
						other, strings.Join(rules.GameOptions[other].Requires, " and "), other), false)
				}
			}
		}
	}

	if gs.state.Options == nil {
		gs.state.Options = make(map[string]bool)
	}
	oldLimit := gs.companyLimitNow1849()
	gs.state.Options[name] = on
	if gs.state.PlayerCount > 0 && rules.Certs.Rule == game.CertRuleTable {
		gs.state.CertLimit = rules.Certs.LimitForWith(gs.state.PlayerCount, gs.state.Options)
	}
	status := "off"
	if on {
		status = "on"
	}
	res := game.NewResult(true, fmt.Sprintf("Option %s %s", name, status), true)
	res.Effects = gs.refitStartOrder1849(oldLimit)
	return res
}

// ---------------------------------------------------------------------------
// corporder AFG RCS ... | corporder random
// ---------------------------------------------------------------------------

func (gs *GameService) corporder(params map[string]interface{}) *game.Result {
	if res := gs.require1849("The company order"); res != nil {
		return res
	}
	rules := gs.rules()
	if gs.anyCompanyStarted() {
		return game.NewResult(false, "The company order can only be set before the first par", false)
	}

	var order []string
	if getBool(params, "random") {
		order = append([]string(nil), rules.CompanyOrder...)
		rand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		if gs.state.Options["lateift"] {
			index := -1
			for i, name := range order {
				if name == "IFT" {
					index = i
					break
				}
			}
			// A random draw never puts IFT among the first three.
			if index >= 0 && index < 3 && len(order) > 3 {
				order[index], order[3] = order[3], order[index]
			}
		}
	} else {
		raw, _ := params["companies"].([]string)
		if len(raw) == 0 {
			return game.NewResult(false, "corporder needs company names or `random`", false)
		}
		seen := make(map[string]bool, len(raw))
		for _, token := range raw {
			name := strings.ToUpper(token)
			if resolved, _, ok := gs.state.ResolveCompanyToken(token); ok {
				name = resolved
			}
			if !containsName(rules.CompanyOrder, name) {
				return game.NewResult(false, fmt.Sprintf("%s is not an 1849 company — use %s",
					strings.ToUpper(token), strings.Join(rules.CompanyOrder, ", ")), false)
			}
			if seen[name] {
				return game.NewResult(false, fmt.Sprintf("%s appears twice in the company order", name), false)
			}
			seen[name] = true
			order = append(order, name)
		}
	}

	var effects []string
	if limit := gs.companyLimitNow1849(); limit > 0 && len(order) > limit {
		dropped := order[limit:]
		order = order[:limit]
		effects = append(effects, fmt.Sprintf("%s out of play — %d companies take part", strings.Join(dropped, ", "), limit))
	}
	gs.state.StartOrder = order
	res := game.NewResult(true, fmt.Sprintf("Company order: %s", strings.Join(order, " → ")), true)
	res.Effects = effects
	return res
}

// ---------------------------------------------------------------------------
// Last-certificate purchase and sale rules
// ---------------------------------------------------------------------------

// lastCertBuy1849 validates a stock-round purchase against the last
// certificate rule. It returns whether the purchase takes the last certificate.
// In the treasury and in the pool the last certificate can only be bought when
// it is the only one left there, and then only as two shares.
func (gs *GameService) lastCertBuy1849(comp *entity.Company, source string, count int) (bool, string) {
	holder := game.PoolOwner
	if source == comp.Name {
		holder = comp.Name
	}
	if comp.LastCert != holder {
		return false, ""
	}
	held := gs.state.GetSharesHeld(holder, comp.Name)
	tens := held - game.LastCertShares
	if count <= tens {
		return false, ""
	}
	if held == game.LastCertShares && count == game.LastCertShares {
		return true, ""
	}
	return false, fmt.Sprintf("%s's last certificate can only be bought when it is the only certificate left there — and then only as 2 shares", comp.Name)
}

// salePlan1849 is the outcome of validating an 1849 share sale: whether the
// sale takes the seller's last certificate, and how the presidency exchange
// (if any) is made.
type salePlan1849 struct {
	sellsLast       bool
	exchangeTwoTens bool // incoming president gives two 10% certificates
}

// firstTurnEnded1849 reports whether the company has completed an operating
// turn (9.2). Revenue alone does not complete it. A round the table left
// without `done` did end the turn.
func (gs *GameService) firstTurnEnded1849(comp *entity.Company) bool {
	if comp.OperatedTurns > 0 {
		return true
	}
	inTurn := gs.state.Round == game.RoundOR &&
		gs.revenueDecided(comp.Name)
	return comp.Operated && !inTurn
}

// saleRestrictions1849 validates a 1849 share sale before any state change.
func (gs *GameService) saleRestrictions1849(seller string, comp *entity.Company, count int) string {
	_, msg := gs.salePlan1849(seller, comp, count)
	return msg
}

// salePlan1849 works out the 1849 sale with the presidency exchange first
// (9.5): the outgoing president announces the sale, exchanges the president's
// certificate with the new president, and then places the ordinary
// certificates in the bank pool. The sale may therefore use the two shares
// received for the president's certificate. The incoming president gives the
// last certificate when they hold it (the outgoing president's default
// choice), or two 10% certificates when they have them; if the default makes
// the sale impossible, two 10% certificates are used when that works.
func (gs *GameService) salePlan1849(seller string, comp *entity.Company, count int) (salePlan1849, string) {
	var plan salePlan1849
	if _, isPlayer := gs.state.Players[seller]; !isPlayer {
		return plan, "Only players may sell shares in 1849"
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return plan, fmt.Sprintf("%s is closed — its shares are void", comp.Name)
	}
	if !comp.Operated {
		return plan, fmt.Sprintf("%s has not operated yet — its shares cannot be sold", comp.Name)
	}
	if !gs.firstTurnEnded1849(comp) {
		return plan, fmt.Sprintf("%s has not completed its first operating turn — its shares cannot be sold", comp.Name)
	}
	held := gs.state.GetSharesHeld(seller, comp.Name)
	if held < count {
		return plan, fmt.Sprintf("%s only has %d %s %s", seller, held, comp.Name, plural(held, "share", "shares"))
	}
	isPresident := comp.President == seller
	holdsLast := comp.LastCert == seller
	after := held - count

	// A sale that leaves the president with fewer than two shares must hand
	// the presidency to another player holding at least 20%.
	newPresident := ""
	if isPresident {
		newPresident = gs.nextPresidentAfterSale1849(seller, comp, after)
		if after < game.PresidentCertShares(comp.ShareSize) && newPresident == "" {
			return plan, fmt.Sprintf("%s cannot sell the president's certificate of %s — no other player holds enough shares to take over", seller, comp.Name)
		}
		// 10.7: the operating company keeps its president during its turn.
		if newPresident != "" && gs.operatingNow1849(comp) {
			return plan, fmt.Sprintf("%s is operating — a sale may not change its presidency (it would go to %s)", comp.Name, newPresident)
		}
	}
	if !isPresident || newPresident == "" {
		// No exchange: the seller keeps the president's certificate (if any)
		// and can only sell 10% certificates and the last certificate whole.
		tens := held
		if isPresident {
			tens -= game.PresidentCertShares(comp.ShareSize)
		}
		if holdsLast {
			tens -= game.LastCertShares
		}
		if tens < 0 {
			tens = 0
		}
		if count <= tens {
			return plan, ""
		}
		if holdsLast && count == tens+game.LastCertShares {
			plan.sellsLast = true
			return plan, ""
		}
		return plan, fmt.Sprintf("%s cannot sell %d %s — a 20%% certificate cannot be split (sell 10%% certificates first)", seller, count, comp.Name)
	}

	// Presidency changes: the incoming president gives two shares for the
	// president's certificate before the sale.
	incoming := newPresident
	incomingHeld := gs.state.GetSharesHeld(incoming, comp.Name)
	incomingHoldsLast := comp.LastCert == incoming
	incomingTens := incomingHeld
	if incomingHoldsLast {
		incomingTens -= game.LastCertShares
	}
	sellerTens := held - game.PresidentCertShares(comp.ShareSize)
	if holdsLast {
		sellerTens -= game.LastCertShares
	}
	if sellerTens < 0 {
		sellerTens = 0
	}
	tryExchange := func(giveLast bool) bool {
		tens := sellerTens
		hasLast := holdsLast
		if giveLast {
			tens = sellerTens
			hasLast = true
		} else {
			tens = sellerTens + game.LastCertShares
			hasLast = holdsLast
		}
		if count <= tens {
			plan.exchangeTwoTens = !giveLast
			plan.sellsLast = false
			return true
		}
		if hasLast && count == tens+game.LastCertShares {
			plan.exchangeTwoTens = !giveLast
			plan.sellsLast = true
			return true
		}
		return false
	}
	canGiveLast := incomingHoldsLast
	canGiveTwoTens := incomingTens >= game.LastCertShares
	if canGiveLast && tryExchange(true) {
		return plan, ""
	}
	if canGiveTwoTens && tryExchange(false) {
		return plan, ""
	}
	return plan, fmt.Sprintf("%s cannot sell %d %s — a 20%% certificate cannot be split (sell 10%% certificates first)", seller, count, comp.Name)
}

// nextPresidentAfterSale1849 returns the successor of a president who drops
// below the president's certificate, or "" when no player qualifies.
func (gs *GameService) nextPresidentAfterSale1849(seller string, comp *entity.Company, after int) string {
	bestName, bestHeld := "", after
	for _, name := range gs.state.ClockwiseFrom(seller) {
		if name == seller {
			continue
		}
		held := gs.state.GetSharesHeld(name, comp.Name)
		if held > bestHeld && held >= game.PresidentCertShares(comp.ShareSize) {
			bestName, bestHeld = name, held
		}
	}
	return bestName
}

// syncPresidency1849 applies the 1849 presidency swap after a presidency
// change: the incoming president gives two shares for the president's
// certificate (the last certificate if they have it, otherwise two tens), to
// the old president — or to the pool when the president's certificate was
// sold. Share counts do not change; only the last certificate can move.
func (gs *GameService) syncPresidency1849(comp *entity.Company, oldPresident, newPresident string) []string {
	if comp == nil || !gs.rules().LastCertificate || oldPresident == "" {
		return nil
	}
	if comp.LastCert != newPresident {
		return nil
	}
	oldHeld := gs.state.GetSharesHeld(oldPresident, comp.Name)
	if oldHeld >= game.PresidentCertShares(comp.ShareSize) {
		comp.LastCert = oldPresident
		return []string{fmt.Sprintf("%s's last certificate goes to %s for the president's certificate", comp.Name, oldPresident)}
	}
	comp.LastCert = game.PoolOwner
	// The old president may hold only one share (half of the president's
	// certificate sold): the pool cannot hold the last certificate either.
	// RepairLastCert keeps the pool when it is valid and otherwise picks the
	// company or the largest qualifying player so the invariant always holds.
	gs.state.RepairLastCert()
	if comp.LastCert != game.PoolOwner {
		return []string{fmt.Sprintf("%s's last certificate goes to %s for the president's certificate", comp.Name, comp.LastCert)}
	}
	return []string{fmt.Sprintf("%s's last certificate goes to the bank pool for the president's certificate", comp.Name)}
}

// ---------------------------------------------------------------------------
// setPar1849 — par with the president's certificate, RSA and token fee
// ---------------------------------------------------------------------------

func (gs *GameService) setPar1849(company string, params map[string]interface{}, rules game.RulesProfile, idx, par int) *game.Result {
	s := gs.state
	if !containsName(rules.CompanyOrder, company) {
		return game.NewResult(false, fmt.Sprintf("%s is not an 1849 company — use %s",
			company, strings.Join(rules.CompanyOrder, ", ")), false)
	}
	if len(s.StartOrder) > 0 {
		if !containsName(s.StartOrder, company) {
			return game.NewResult(false, fmt.Sprintf("%s is not in the company starting order (%s)",
				company, strings.Join(s.StartOrder, " → ")), false)
		}
		eligible := gs.nextCompanyInOrder()
		if eligible == "" {
			return game.NewResult(false, "Every company in the company order has already started", false)
		}
		if eligible != company {
			return game.NewResult(false, fmt.Sprintf("Only %s may start now — company order: %s",
				eligible, strings.Join(s.StartOrder, " → ")), false)
		}
	}

	president := strings.ToUpper(getString(params, "president"))
	comp, exists := s.Companies[company]
	if exists && comp.Status != game.CompanyStatusLiquidated {
		if comp.Par == par && comp.MarketPos == idx && comp.Value == par && comp.President == president {
			res := game.NewResult(true, fmt.Sprintf("%s par already set to $%d", company, par), false)
			res.Actor = company
			return res
		}
		return game.NewResult(false, fmt.Sprintf(
			"%s is already trading — its par cannot change (use: %s value <price> to correct the price)", company, company), false)
	}
	if exists && s.SaleBundles[closedKey(company)] == strconv.Itoa(s.RoundNumber) {
		return game.NewResult(false, fmt.Sprintf("%s closed — it can start again from the next stock round", company), false)
	}

	if president == "" {
		return game.NewResult(false, fmt.Sprintf("%s par: name the president — %s par %d <player>", company, company, par), false)
	}
	player := s.Players[president]
	if player == nil {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", president), false)
	}
	if player.Bankrupt {
		return game.NewResult(false, fmt.Sprintf("%s is out of the game", president), false)
	}

	// RSA: while no company has ever started and a player owns the open RSA,
	// only that player may start the first company. They pay nothing; the bank
	// pays the company twice the par. When that company closes later the RSA
	// does not bring a second certificate (8.1).
	bankPays := false
	if !gs.anyCompanyStarted() {
		if rsa := s.GetPrivate("RSA"); rsa != nil && !rsa.Closed {
			if owner := s.Players[rsa.Owner]; owner != nil {
				if owner.Name != president {
					return game.NewResult(false, fmt.Sprintf("%s owns RSA — only %s may start the first company", owner.Name, owner.Name), false)
				}
				bankPays = true
			}
		}
	}

	cert := game.PresidentCertShares(10)
	if !bankPays && player.Cash < par*cert {
		return game.NewResult(false, fmt.Sprintf(
			"%s needs $%d to open %s at par $%d (president certificate = %d × par)",
			president, par*cert, company, par, cert), false)
	}
	if limit := gs.effectiveCertLimit(); limit > 0 {
		if after := s.GetCertCount(president) + 1; after > limit {
			return game.NewResult(false, fmt.Sprintf("%s would hold %d certificates (currently %d, limit %d)",
				president, after, s.GetCertCount(president), limit), false)
		}
	}

	// All checks passed — mutate.
	s.LockVariant()
	if exists {
		// A closed company starts over as a fresh corporation.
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
		comp.Reached377 = false
		comp.ShareSize = 10
		s.ClearCompanyShares(company)
		s.ClearCompanyShorts(company)
	} else {
		comp = entity.NewCompany(company, 0, 10)
		s.AddCompany(comp)
	}
	s.IssueInitialShares(comp)
	comp.ShareSize = 10
	comp.LastCert = company // new companies: the company itself holds the last certificate
	gs.setMarketPos(comp, idx)
	comp.Par = par
	comp.Value = par

	var colorEffects []string
	if !s.AssignVariantColor(comp) {
		colorEffects = append(colorEffects, fmt.Sprintf("%s is not an official %s ticker — no canonical color", company, rules.Variant))
	}
	lockEffects := gs.lockRoster()
	if s.Round == game.RoundSR {
		s.SaleBundles[formedKey(company)] = gs.roundToken()
	}

	// The president buys the 20% certificate; the company receives twice the
	// par (from the president, or from the bank when RSA paid).
	s.AddShares(company, company, -cert)
	s.AddShares(president, company, cert)
	comp.President = president
	comp.AdjustCash(par * cert)
	if !bankPays {
		player.AdjustCash(-par * cert)
	}
	comp.Floated = true // the president certificate is 20%: the company floats

	res := game.NewResult(true, fmt.Sprintf("%s par set to $%d", company, par), true)
	res.Actor = company
	res.Effects = append(res.Effects, lockEffects...)
	res.Effects = append(res.Effects, colorEffects...)
	res.Effects = append(res.Effects, fmt.Sprintf("%s opens at market position %d", company, idx))
	res.Effects = append(res.Effects, fmt.Sprintf("%s becomes president of %s", president, company))
	if bankPays {
		res.Effects = append(res.Effects, fmt.Sprintf("The bank pays %s $%d for the president certificate (RSA)", company, par*cert))
	}
	res.Effects = append(res.Effects, fmt.Sprintf("%s floats (20%% held) — incremental capitalization, treasury $%d", company, comp.Cash))
	if fee := rules.TokenFees[company]; fee > 0 {
		comp.AdjustCash(-fee)
		res.Effects = append(res.Effects, fmt.Sprintf("%s pays $%d token fee to the bank", company, fee))
	}
	return res
}

// ---------------------------------------------------------------------------
// issue / redeem
// ---------------------------------------------------------------------------

func (gs *GameService) issueShares(params map[string]interface{}) *game.Result {
	if res := gs.require1849("Share issues"); res != nil {
		return res
	}
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")
	if !gs.companyStarted(company) {
		return game.NewResult(false, fmt.Sprintf("%s has not started", company), false)
	}
	if count <= 0 {
		return game.NewResult(false, "Issue count must be positive", false)
	}
	comp := gs.state.Companies[company]
	if comp.Done {
		return game.NewResult(false, fmt.Sprintf("%s's turn is over — shares can only be issued during its operating turn", company), false)
	}
	if comp.OperatedTurns < 1 {
		return game.NewResult(false, fmt.Sprintf("%s can only issue shares from its second operating turn", company), false)
	}
	if gs.state.SaleBundles[issueKey(company)] == gs.setToken() {
		return game.NewResult(false, fmt.Sprintf("%s already issued or redeemed shares this turn", company), false)
	}
	pool := gs.state.GetPoolShares(company)
	if pool+count > 5 {
		return game.NewResult(false, fmt.Sprintf("The bank pool can hold at most five %s shares (%d already there)", company, pool), false)
	}
	treasury := gs.state.GetSharesHeld(company, company)
	if count > treasury {
		return game.NewResult(false, fmt.Sprintf("%s has only %d %s in its treasury", company, treasury, plural(treasury, "share", "shares")), false)
	}
	holdsLast := comp.LastCert == company
	tens := game.LastCertTens(treasury, false, holdsLast)
	sellsLast := false
	if count > tens {
		if holdsLast && count == treasury && treasury == tens+game.LastCertShares {
			sellsLast = true
		} else {
			return game.NewResult(false, fmt.Sprintf(
				"%s's last certificate can only be issued when it is the only certificate left in the treasury (then as 2 shares)", company), false)
		}
	}

	price := comp.Value
	proceeds := price * count
	comp.AdjustCash(proceeds)
	gs.state.AddShares(company, company, -count)
	gs.state.AddShares(game.PoolOwner, company, count)
	if sellsLast {
		comp.LastCert = game.PoolOwner
	}
	gs.state.SaleBundles[issueKey(company)] = gs.setToken()

	res := game.NewResult(true, fmt.Sprintf("%s issues %d %s to the bank pool at $%d (+$%d)",
		company, count, plural(count, "share", "shares"), price, proceeds), true)
	res.Actor = company
	if line, moved := gs.moveDown1849(comp, count, "issue"); moved {
		res.Effects = append(res.Effects, line)
	}
	return res
}

func (gs *GameService) redeemShares(params map[string]interface{}) *game.Result {
	if res := gs.require1849("Share redemption"); res != nil {
		return res
	}
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")
	if !gs.companyStarted(company) {
		return game.NewResult(false, fmt.Sprintf("%s has not started", company), false)
	}
	if count <= 0 {
		return game.NewResult(false, "Redeem count must be positive", false)
	}
	comp := gs.state.Companies[company]
	if comp.Done {
		return game.NewResult(false, fmt.Sprintf("%s's turn is over — shares can only be redeemed during its operating turn", company), false)
	}
	if comp.OperatedTurns < 1 {
		return game.NewResult(false, fmt.Sprintf("%s can only redeem shares from its second operating turn", company), false)
	}
	if gs.state.SaleBundles[issueKey(company)] == gs.setToken() {
		return game.NewResult(false, fmt.Sprintf("%s already issued or redeemed shares this turn", company), false)
	}
	pool := gs.state.GetPoolShares(company)
	if pool == 0 {
		return game.NewResult(false, fmt.Sprintf("The bank pool holds no %s shares to redeem", company), false)
	}

	// 1849 redeemable_shares: one certificate per turn — a single 10% share,
	// or the last certificate (20%, 2 shares) only when it is alone in the
	// pool. `redeem 1` buys a 10% (or the lone last certificate); `redeem 2`
	// is accepted only for the lone last certificate.
	price := comp.Value
	last := comp.LastCert == game.PoolOwner
	shares, certs := 0, 0
	tookLast := false
	if last && pool == game.LastCertShares {
		if count != 1 && count != game.LastCertShares {
			return game.NewResult(false, fmt.Sprintf(
				"The bank pool holds only %s's last certificate — redeem 1 or redeem 2 buys that one certificate (one certificate per turn)",
				company), false)
		}
		shares = game.LastCertShares
		certs = 1
		tookLast = true
	} else {
		if count != 1 {
			return game.NewResult(false, fmt.Sprintf(
				"%s redeems one certificate per turn — use `%s redeem 1` for a 10%% certificate", company, company), false)
		}
		tens := pool
		if last {
			tens -= game.LastCertShares
		}
		if tens <= 0 {
			return game.NewResult(false, fmt.Sprintf(
				"The bank pool holds no 10%% %s certificate to redeem (the last certificate is redeemed only when it is alone in the pool)", company), false)
		}
		shares = 1
		certs = 1
	}
	cost := shares * price
	if comp.Cash < cost {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d to redeem %d %s from the bank pool (has $%d)",
			company, cost, certs, plural(certs, "certificate", "certificates"), comp.Cash), false)
	}
	if reserve := gs.bondInterestReserve1849(comp); comp.Cash-cost < reserve {
		return game.NewResult(false, fmt.Sprintf("%s must keep $%d for its bond interest this turn", company, reserve), false)
	}

	comp.AdjustCash(-cost)
	gs.state.AddShares(game.PoolOwner, company, -shares)
	gs.state.AddShares(company, company, shares)
	if tookLast {
		comp.LastCert = company
	}
	gs.state.SaleBundles[issueKey(company)] = gs.setToken()

	res := game.NewResult(true, fmt.Sprintf("%s redeems %d %s from the bank pool (-$%d)",
		company, certs, plural(certs, "certificate", "certificates"), cost), true)
	res.Actor = company
	return res
}

// moveDown1849 applies the per-share sale price movement (1 down per share).
func (gs *GameService) moveDown1849(comp *entity.Company, count int, reason string) (string, bool) {
	rules := gs.rules()
	ops := rules.Ops()
	if !ops.Valid() || comp.MarketPos == game.NotOnMarket {
		return "", false
	}
	newPos, moved := rules.SalePosition(comp.MarketPos, count, comp.ShareSize, false)
	if !moved || newPos == comp.MarketPos {
		return "", false
	}
	old := comp.Value
	gs.setMarketPos(comp, newPos)
	comp.Value = ops.Price(newPos)
	return fmt.Sprintf("%s price $%d → $%d (%s)", comp.Name, old, comp.Value, reason), true
}

// ---------------------------------------------------------------------------
// Company buys a private: <CO> buy <private> <price>
// ---------------------------------------------------------------------------

func (gs *GameService) buyPrivateCompany(params map[string]interface{}) *game.Result {
	rules := gs.rules()
	if rules.PrivatePurchase.Enabled {
		return gs.buyPrivateCompanyForRule(params)
	}
	if !gs.is1849() {
		return game.NewResult(false, "A company buying a private is only available in 1849, 1830, 1846 and 1889", false)
	}
	buyer := strings.ToUpper(getString(params, "buyer"))
	privateName := strings.ToUpper(getString(params, "private"))
	price := getInt(params, "price")
	private, candidates, _ := game.FindPrivate(gs.privateRoster(), gs.state.GameVariant, privateName)
	if private != nil {
		privateName = private.Name
	}

	if !containsName(rules.CompanyOrder, buyer) {
		return game.NewResult(false, fmt.Sprintf("%s is not an 1849 company — use %s",
			buyer, strings.Join(rules.CompanyOrder, ", ")), false)
	}
	if !gs.companyStarted(buyer) {
		return game.NewResult(false, fmt.Sprintf("%s has not started", buyer), false)
	}
	// RSA cannot be sold to a company at any phase — check it before the
	// phase gate so the refusal names the real reason.
	if privateName == "RSA" {
		return game.NewResult(false, "RSA cannot be sold to a company", false)
	}
	if rules.PrivateBuyPhase != "" && !gs.phaseAtLeast(rules.PrivateBuyPhase) {
		return game.NewResult(false, fmt.Sprintf("Companies can only buy privates from phase %s", rules.PrivateBuyPhase), false)
	}
	if rules.PrivateClosePhase != "" && gs.phaseAtLeast(rules.PrivateClosePhase) {
		return game.NewResult(false, fmt.Sprintf("Companies can no longer buy privates from phase %s", rules.PrivateClosePhase), false)
	}
	if private == nil {
		return unknownPrivate(privateName, candidates, gs.privateRoster())
	}
	if private.Closed {
		return game.NewResult(false, fmt.Sprintf("%s is closed", private.Name), false)
	}
	owner := gs.state.Players[private.Owner]
	if owner == nil {
		if private.Owner == "" {
			return game.NewResult(false, fmt.Sprintf("%s is not owned by a player", private.Name), false)
		}
		return game.NewResult(false, fmt.Sprintf("%s is owned by %s, not a player — companies can only buy a player's private", private.Name, private.Owner), false)
	}
	value := private.FaceValue
	if price < 1 || price > 2*value {
		return game.NewResult(false, fmt.Sprintf("The price for %s must be $1 to $%d (1 to twice its $%d value)", private.Name, 2*value, value), false)
	}
	comp := gs.state.Companies[buyer]
	if comp.Cash < price {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d for %s (has $%d)", buyer, price, private.Name, comp.Cash), false)
	}
	if reserve := gs.bondInterestReserve1849(comp); comp.Cash-price < reserve {
		return game.NewResult(false, fmt.Sprintf("%s must keep $%d for its bond interest this turn", buyer, reserve), false)
	}

	comp.AdjustCash(-price)
	owner.AdjustCash(price)
	private.Owner = buyer
	private.SoldFor = price
	if private.Revenue > 0 {
		owner.Income -= private.Revenue
		comp.Income += private.Revenue
	}
	res := game.NewResult(true, fmt.Sprintf("%s buys %s from %s for $%d", buyer, private.Name, owner.Name, price), true)
	res.Actor = buyer
	if private.Revenue > 0 {
		res.Effects = append(res.Effects, fmt.Sprintf("%s income $%d → %s", private.Name, private.Revenue, buyer))
	}
	return res
}

// ---------------------------------------------------------------------------
// <CO> buys token <CO> <price>
// ---------------------------------------------------------------------------

func (gs *GameService) buyToken(params map[string]interface{}) *game.Result {
	if res := gs.require1849("Buying a station token"); res != nil {
		return res
	}
	buyer := strings.ToUpper(getString(params, "company"))
	target := strings.ToUpper(getString(params, "target"))
	price := getInt(params, "price")

	if !gs.state.Options["tokens"] {
		return game.NewResult(false, "The tokens option is off — station tokens cannot be bought", false)
	}
	if !gs.phaseAtLeast(phase6H) {
		return game.NewResult(false, "Station tokens can be bought from phase 6H", false)
	}
	if !gs.companyStarted(buyer) {
		return game.NewResult(false, fmt.Sprintf("%s has not started", buyer), false)
	}
	if buyer == target {
		return game.NewResult(false, fmt.Sprintf("%s cannot buy its own station token", buyer), false)
	}
	seller, exists := gs.state.Companies[target]
	if !exists || !gs.companyStarted(target) {
		return game.NewResult(false, fmt.Sprintf("%s has not started", target), false)
	}
	if seller.President == "" {
		return game.NewResult(false, fmt.Sprintf("%s has no president — its station token cannot be bought", target), false)
	}
	if price <= 0 {
		return game.NewResult(false, "The token price must be positive", false)
	}
	if gs.state.SaleBundles[tokenBuyKey(buyer)] == gs.setToken() {
		return game.NewResult(false, fmt.Sprintf("%s already bought a station token this turn", buyer), false)
	}
	comp := gs.state.Companies[buyer]
	if comp.Cash < price {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d for the station token (has $%d)", buyer, price, comp.Cash), false)
	}
	if reserve := gs.bondInterestReserve1849(comp); comp.Cash-price < reserve {
		return game.NewResult(false, fmt.Sprintf("%s must keep $%d for its bond interest this turn", buyer, reserve), false)
	}

	comp.AdjustCash(-price)
	seller.AdjustCash(price)
	gs.state.SaleBundles[tokenBuyKey(buyer)] = gs.setToken()
	res := game.NewResult(true, fmt.Sprintf("%s buys a station token from %s for $%d", buyer, target, price), true)
	res.Actor = buyer
	return res
}

// ---------------------------------------------------------------------------
// <CO> etoken
// ---------------------------------------------------------------------------

// eTokensTotal1849 is the total number of E-tokens sold in all (rules v6
// 14.3: the first E token plus five subsequent ones).
const eTokensTotal1849 = 6

// eTokenSoldCount1849 returns how many E-tokens have been sold in all. E-token
// sales are permanent and a closed company's token does not return to the
// supply, so closing the first buyer does not make another first token. Old
// saves without the counter still count the tokens corporations hold now.
func (gs *GameService) eTokenSoldCount1849() int {
	sold := gs.state.ETokenSold
	held := 0
	for _, other := range gs.state.Companies {
		if other != nil && other.EToken {
			held++
		}
	}
	if held > sold {
		sold = held
	}
	return sold
}

func (gs *GameService) buyEToken(params map[string]interface{}) *game.Result {
	if res := gs.require1849("E-tokens"); res != nil {
		return res
	}
	rules := gs.rules()
	company := strings.ToUpper(getString(params, "company"))
	for _, option := range []string{"electric", "bonds", "tokens"} {
		if !gs.state.Options[option] {
			return game.NewResult(false, "E-tokens need the electric, bonds and tokens options on", false)
		}
	}
	phase := gs.currentPhase()
	if !gs.phaseAtLeast(phase12H) {
		return game.NewResult(false, "E-tokens are available from phase 12H", false)
	}
	if !gs.companyStarted(company) {
		return game.NewResult(false, fmt.Sprintf("%s has not started", company), false)
	}
	comp := gs.state.Companies[company]
	if comp.EToken {
		return game.NewResult(false, fmt.Sprintf("%s already has an E-token", company), false)
	}
	sold := gs.eTokenSoldCount1849()
	if sold >= eTokensTotal1849 {
		return game.NewResult(false, "All six E-tokens have been sold", false)
	}
	price, ok := eTokenPrice1849(rules, phase, sold == 0)
	if !ok {
		return game.NewResult(false, "E-tokens are not available in this phase", false)
	}
	if comp.Cash < price {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d for an E-token (has $%d)", company, price, comp.Cash), false)
	}
	if reserve := gs.bondInterestReserve1849(comp); comp.Cash-price < reserve {
		return game.NewResult(false, fmt.Sprintf("%s must keep $%d for its bond interest this turn", company, reserve), false)
	}

	comp.AdjustCash(-price)
	comp.EToken = true
	gs.state.ETokenSold = sold + 1
	res := game.NewResult(true, fmt.Sprintf("%s buys an E-token for $%d", company, price), true)
	res.Actor = company
	return res
}

// eTokenPrice1849 returns the E-token price at a phase: the first one sold and
// every later one.
func eTokenPrice1849(rules game.RulesProfile, phase string, first bool) (int, bool) {
	chosen := -1
	for i, entry := range rules.EToken.Prices {
		if game.PhaseAtLeast(rules.Phases.Order, phase, entry.Phase) {
			chosen = i
		}
	}
	if chosen < 0 {
		return 0, false
	}
	if first {
		return rules.EToken.Prices[chosen].First, true
	}
	return rules.EToken.Prices[chosen].Later, true
}

// ---------------------------------------------------------------------------
// Bonds through `loan` / `repay`
// ---------------------------------------------------------------------------

// operatingNow1849 reports whether the company is in its own unfinished
// operating turn.
func (gs *GameService) operatingNow1849(comp *entity.Company) bool {
	return gs.state.Round == game.RoundOR && gs.state.ActiveCompany == comp.Name && !comp.Done
}

func (gs *GameService) takeBond1849(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")
	rules := gs.rules()
	if !gs.state.Options["bonds"] {
		return game.NewResult(false, "The bonds option is off — bonds cannot be issued", false)
	}
	if !gs.phaseAtLeast(phase8H) {
		return game.NewResult(false, "Bonds can be issued from phase 8H", false)
	}
	if !gs.companyStarted(company) {
		return game.NewResult(false, fmt.Sprintf("%s has not started", company), false)
	}
	comp := gs.state.Companies[company]
	if count != 1 {
		return game.NewResult(false, fmt.Sprintf("%s can issue one bond only — use: %s loan 1", company, company), false)
	}
	if !gs.operatingNow1849(comp) {
		return game.NewResult(false, fmt.Sprintf("%s can issue a bond only in its own operating turn", company), false)
	}
	if comp.Loans >= rules.Bonds.MaxPerCompany {
		return game.NewResult(false, fmt.Sprintf("%s already has a bond outstanding", company), false)
	}
	if gs.state.SaleBundles[bondTurnKey(company)] == gs.setToken() {
		return game.NewResult(false, fmt.Sprintf("%s already issued or repaid its bond this turn", company), false)
	}

	value := rules.Bonds.Value
	comp.Loans++
	comp.AdjustCash(value)
	gs.state.SaleBundles[bondTurnKey(company)] = gs.setToken()
	gs.state.SaleBundles[bondIssuedKey(company)] = gs.setToken()

	res := game.NewResult(true, fmt.Sprintf("%s issues a $%d bond (+$%d)", company, value, value), true)
	res.Actor = company
	if line, moved := gs.moveMarketPrice(comp, -rules.Bonds.MoveSpaces); moved {
		res.Effects = append(res.Effects, line)
	}
	return res
}

func (gs *GameService) repayBond1849(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")
	rules := gs.rules()
	if !gs.state.Options["bonds"] {
		return game.NewResult(false, "The bonds option is off — bonds cannot be repaid", false)
	}
	if !gs.phaseAtLeast(phase8H) {
		return game.NewResult(false, "Bonds can be repaid from phase 8H", false)
	}
	if !gs.companyStarted(company) {
		return game.NewResult(false, fmt.Sprintf("%s has not started", company), false)
	}
	comp := gs.state.Companies[company]
	if count != 1 {
		return game.NewResult(false, fmt.Sprintf("%s can repay one bond only — use: %s repay 1", company, company), false)
	}
	if comp.Loans <= 0 {
		return game.NewResult(false, fmt.Sprintf("%s has no bond to repay", company), false)
	}
	if !gs.operatingNow1849(comp) {
		return game.NewResult(false, fmt.Sprintf("%s can repay its bond only in its own operating turn", company), false)
	}
	if gs.state.SaleBundles[bondTurnKey(company)] == gs.setToken() {
		return game.NewResult(false, fmt.Sprintf("%s already issued or repaid its bond this turn", company), false)
	}
	// Rules v6 14.2: interest is always paid before the bond is repaid, so on
	// the turn it repays the bond the company also needs this turn's interest.
	value := rules.Bonds.Value
	due := 0
	if gs.state.SaleBundles[bondIssuedKey(company)] != gs.setToken() {
		due = rules.Bonds.Interest * comp.Loans
	}
	if need := value + due; comp.Cash < need {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d to repay its $%d bond and pay $%d bond interest (has $%d)",
			company, need, value, due, comp.Cash), false)
	}

	comp.AdjustCash(-value)
	comp.Loans--
	gs.state.SaleBundles[bondTurnKey(company)] = gs.setToken()
	gs.state.SaleBundles[bondRepaidKey(company)] = gs.setToken()

	res := game.NewResult(true, fmt.Sprintf("%s repays its $%d bond (-$%d)", company, value, value), true)
	res.Actor = company
	if line, moved := gs.moveMarketPrice(comp, rules.Bonds.MoveSpaces); moved {
		res.Effects = append(res.Effects, line)
	}
	return res
}

// bondInterestReserve1849 returns the interest a company must keep in its
// treasury between repaying its bond and ending its turn. Rules v6 14.2 pays
// interest before the bond is repaid, so repayment already requires the
// interest; reserving it here stops another spending command from leaving the
// president to cover it at `done`.
func (gs *GameService) bondInterestReserve1849(comp *entity.Company) int {
	if comp == nil {
		return 0
	}
	rules := gs.rules()
	if !rules.Bonds.Enabled || !gs.state.Options["bonds"] {
		return 0
	}
	if gs.state.SaleBundles[bondRepaidKey(comp.Name)] != gs.setToken() {
		return 0
	}
	return rules.Bonds.Interest
}

// bondInterest1849 computes the interest due when a company's turn ends. It is
// not charged in the turn the bond is issued. A company that is short hands
// the rest to its president; when even the president cannot cover it, the
// turn cannot end (refuse before any state change).
func (gs *GameService) bondInterest1849(comp *entity.Company) (companyPay, presidentPay int, refuse string) {
	rules := gs.rules()
	if !rules.Bonds.Enabled || !gs.state.Options["bonds"] {
		return 0, 0, ""
	}
	if gs.state.SaleBundles[bondIssuedKey(comp.Name)] == gs.setToken() {
		return 0, 0, "" // issued this turn: interest starts next turn
	}
	loans := comp.Loans
	if gs.state.SaleBundles[bondRepaidKey(comp.Name)] == gs.setToken() {
		// The interest step comes before the bond step (g_1849/game.rb
		// 511-512): a bond repaid this turn still owed this turn's interest.
		loans++
	}
	if loans <= 0 {
		return 0, 0, ""
	}
	due := rules.Bonds.Interest * loans
	if due <= 0 {
		return 0, 0, ""
	}
	if comp.Cash >= due {
		return due, 0, ""
	}
	companyPay = comp.Cash
	rest := due - companyPay
	president := gs.state.Players[comp.President]
	if president == nil {
		return 0, 0, fmt.Sprintf("%s cannot pay its $%d bond interest and has no president to cover the rest", comp.Name, due)
	}
	if president.Cash < rest {
		return 0, 0, fmt.Sprintf("%s cannot cover the rest of %s's $%d bond interest (has $%d, needs $%d)",
			president.Name, comp.Name, due, president.Cash, rest)
	}
	return companyPay, rest, ""
}

// ---------------------------------------------------------------------------
// close: `close RSA` closes a private, `close ATA` closes a company
// ---------------------------------------------------------------------------

func (gs *GameService) close1849(name string) *game.Result {
	if private := gs.state.GetPrivate(name); private != nil {
		return gs.closePrivateResult(name, private)
	}
	if comp, exists := gs.state.Companies[name]; exists {
		if comp.Status == game.CompanyStatusLiquidated {
			return game.NewResult(false, fmt.Sprintf("%s is already closed", name), false)
		}
		effects := gs.closeCompany1849(comp)
		res := game.NewResult(true, fmt.Sprintf("%s closed", name), true)
		res.Actor = name
		res.Effects = effects
		return res
	}
	return game.NewResult(false, fmt.Sprintf("Company %s not found", name), false)
}

// closeCompany1849 closes a corporation (price 0, bankruptcy or `close <CO>`):
// every certificate becomes void, the treasury returns to the bank, the company
// leaves the starting order's front and goes to its end, and it may not start
// again in the same stock round.
func (gs *GameService) closeCompany1849(comp *entity.Company) []string {
	name := comp.Name
	s := gs.state
	// Capture the president before the fields are cleared: an outstanding bond
	// falls back to them after the treasury (rules v6 14.2).
	presidentName := comp.President
	president := s.Players[presidentName]
	treasury := comp.Cash
	bond := 0
	if rules := gs.rules(); rules.Bonds.Enabled && comp.Loans > 0 {
		bond = rules.Bonds.Value * comp.Loans
	}
	effects := []string{fmt.Sprintf("%s closed — its certificates are void", name)}
	if bond > 0 {
		treasuryPaid := treasury
		if treasuryPaid > bond {
			treasuryPaid = bond
		}
		remaining := bond - treasuryPaid
		presidentPaid := 0
		if remaining > 0 && president != nil {
			presidentPaid = president.Cash
			if presidentPaid > remaining {
				presidentPaid = remaining
			}
			if presidentPaid > 0 {
				president.AdjustCash(-presidentPaid)
			}
			remaining -= presidentPaid
		}
		line := fmt.Sprintf("%s repays its $%d bond: $%d from the treasury", name, bond, treasuryPaid)
		if presidentPaid > 0 {
			line += fmt.Sprintf(", $%d from %s", presidentPaid, president.Name)
		}
		effects = append(effects, line)
		if leftover := treasury - treasuryPaid; leftover > 0 {
			effects = append(effects, fmt.Sprintf("%s treasury $%d → bank", name, leftover))
		}
		if remaining > 0 {
			if president != nil {
				effects = append(effects, fmt.Sprintf(
					"%s must raise the remaining $%d by selling shares; record the payment with `%s cash -%d`",
					president.Name, remaining, president.Name, remaining))
			} else {
				effects = append(effects, fmt.Sprintf(
					"$%d of the $%d bond remains unpaid and there is no president to cover it; record the payment with `<PLAYER> cash -%d`",
					remaining, bond, remaining))
			}
		}
	}
	// 11: its private companies leave the game with it.
	for _, private := range s.Privates {
		if private.Owner == name && gs.closePrivate(private) {
			private.Owner = ""
			effects = append(effects, fmt.Sprintf("%s leaves the game with %s", private.Name, name))
		}
	}
	s.ClearCompanyShares(name)
	s.ClearCompanyShorts(name)
	comp.Cash = 0
	comp.President = ""
	comp.Secure = false
	comp.LastCert = ""
	comp.EToken = false
	comp.Loans = 0
	comp.InterestDue = 0
	comp.TokensDue = 0
	comp.Income = 0
	comp.Escrow = 0
	comp.Floated = false
	comp.Operated = false
	comp.OperatedTurns = 0
	comp.Done = true
	comp.Reached377 = false
	comp.Par = 0
	comp.Value = 0
	comp.MarketPos = game.NotOnMarket
	comp.MarketCell = nil
	comp.Status = game.CompanyStatusLiquidated
	s.Takeovers = append(s.Takeovers, game.Takeover{Company: name})
	s.RemoveFromOperatingQueue(name)
	s.AdvanceActiveCompany()
	// 11: a closed company is available again beginning with the next stock
	// round, whether it closed in a stock round or an operating round.
	s.SaleBundles[closedKey(name)] = strconv.Itoa(s.RoundNumber)
	// A closed company goes to the end of the starting order.
	if len(s.StartOrder) > 0 {
		order := make([]string, 0, len(s.StartOrder))
		for _, item := range s.StartOrder {
			if item != name {
				order = append(order, item)
			}
		}
		if containsName(s.StartOrder, name) {
			order = append(order, name)
		}
		s.StartOrder = order
	}
	return effects
}

// ---------------------------------------------------------------------------
// bankrupt / rescue
// ---------------------------------------------------------------------------

func (gs *GameService) bankrupt1849(params map[string]interface{}) *game.Result {
	if res := gs.require1849("Bankruptcy"); res != nil {
		return res
	}
	company := strings.ToUpper(getString(params, "company"))
	if !gs.companyStarted(company) {
		return game.NewResult(false, fmt.Sprintf("%s is not in play", company), false)
	}
	comp := gs.state.Companies[company]
	president := gs.state.Players[comp.President]
	if president == nil {
		return game.NewResult(false, fmt.Sprintf("%s has no president to bankrupt", company), false)
	}

	cash := president.Cash
	president.AdjustCash(-cash)
	comp.AdjustCash(cash)
	effects := gs.closeCompany1849(comp)
	if cash > 0 {
		effects = append([]string{fmt.Sprintf("%s pays $%d to %s", president.Name, cash, company)}, effects...)
	}
	msg := fmt.Sprintf("%s bankrupt: %s's cash goes to the company and %s closes", company, president.Name, company)
	if !gs.playerHoldsAnyShares(president.Name) {
		president.Bankrupt = true
		effects = append(effects, fmt.Sprintf("%s is out of the game — use `%s rescue` for $500 from the bank ($750 off the final score)", president.Name, president.Name))
	}
	res := game.NewResult(true, msg, true)
	res.Actor = company
	res.Effects = effects
	return res
}

// onePlayerLeft1849 reports that bankruptcies or departures left one player in
// the game, which ends it (13). A bankrupt player has until the next round
// change to take the rescue loan.
func (gs *GameService) onePlayerLeft1849() bool {
	if !gs.rules().LastCertificate || gs.state.PlayerCount < 2 {
		return false
	}
	left := 0
	for _, player := range gs.state.Players {
		if !player.Bankrupt {
			left++
		}
	}
	return left <= 1
}

func (gs *GameService) rescue1849(params map[string]interface{}) *game.Result {
	if res := gs.require1849("Rescue"); res != nil {
		return res
	}
	player := strings.ToUpper(getString(params, "player"))
	p := gs.state.Players[player]
	if p == nil {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", player), false)
	}
	if gs.playerHoldsAnyShares(player) {
		return game.NewResult(false, fmt.Sprintf("%s still holds shares — rescue is for a president left without shares", player), false)
	}
	p.Bankrupt = false
	p.AdjustCash(500)
	p.Penalty += 750
	res := game.NewResult(true, fmt.Sprintf("%s rescues: +$500 from the bank, $750 off the final score", player), true)
	res.Actor = player
	return res
}

// ---------------------------------------------------------------------------
// lastcert <CO> <holder>
// ---------------------------------------------------------------------------

func (gs *GameService) lastCert1849(params map[string]interface{}) *game.Result {
	if res := gs.require1849("The last certificate command"); res != nil {
		return res
	}
	company := strings.ToUpper(getString(params, "company"))
	holder := strings.ToUpper(getString(params, "holder"))
	if !gs.companyStarted(company) {
		return game.NewResult(false, fmt.Sprintf("%s is not in play", company), false)
	}
	comp := gs.state.Companies[company]
	if comp.LastCert == holder {
		return game.NewResult(false, fmt.Sprintf("%s already holds the last certificate of %s", holder, company), false)
	}
	if holder != comp.Name && holder != game.PoolOwner && gs.state.Players[holder] == nil {
		return game.NewResult(false, fmt.Sprintf("Holder %s not found — use a player, POOL or %s", holder, company), false)
	}
	need := game.LastCertNeeded(holder, comp.President)
	held := gs.state.GetSharesHeld(holder, company)
	if held < need {
		return game.NewResult(false, fmt.Sprintf("%s holds %d %s %s — the last certificate needs at least %d",
			holder, held, company, plural(held, "share", "shares"), need), false)
	}
	old := comp.LastCert
	comp.LastCert = holder
	res := game.NewResult(true, fmt.Sprintf("%s last certificate: %s → %s", company, old, holder), true)
	res.Actor = company
	return res
}

// ---------------------------------------------------------------------------
// Sale reordering (1849 reorder_corps): when one player sells several
// corporations in one turn and they land on the same price cell, they keep
// their relative operating order from before that turn and follow the
// unmoved corporations of that cell. The snapshot and moved set belong to the
// seller's current turn only.
// ---------------------------------------------------------------------------

// snapshotSaleOrder1849 records the operating order at the start of the
// seller's turn (lazily, before the first sale movement of the turn).
func (gs *GameService) snapshotSaleOrder1849(token string) {
	if gs.state.SaleBundles[saleOrderSnapshotKey(token)] == "set" {
		return
	}
	names := make([]string, 0, len(gs.state.Companies))
	for name, comp := range gs.state.Companies {
		if comp != nil && comp.Par > 0 {
			names = append(names, name)
		}
	}
	gs.state.SortByOperatingOrder(names)
	for rank, name := range names {
		gs.state.SaleBundles[saleOrderRankKey(token, name)] = strconv.Itoa(rank)
	}
	gs.state.SaleBundles[saleOrderSnapshotKey(token)] = "set"
}

// clearSaleTurn1849 drops the sale-turn snapshot and moved set for the current
// round, starting the next seller's turn afresh.
func (gs *GameService) clearSaleTurn1849(token string) {
	s := gs.state
	delete(s.SaleBundles, saleActorKey(token))
	delete(s.SaleBundles, saleOrderSnapshotKey(token))
	for name := range s.Companies {
		delete(s.SaleBundles, saleOrderRankKey(token, name))
		delete(s.SaleBundles, saleMovedKey(token, name))
	}
}

// beginSaleTurn1849 starts a new sale turn when the seller differs from the
// player whose sale turn is being tracked, and snapshots the current operating
// order before its first price move.
func (gs *GameService) beginSaleTurn1849(seller string) string {
	token := gs.roundToken()
	if gs.state.SaleBundles[saleActorKey(token)] != seller {
		gs.clearSaleTurn1849(token)
		gs.state.SaleBundles[saleActorKey(token)] = seller
		gs.snapshotSaleOrder1849(token)
	}
	return token
}

// noteSaleTurnActor1849 ends the tracked sale turn when another player acts
// in the stock round, or anyone passes. A player's own buy between two sales
// keeps the turn open.
func (gs *GameService) noteSaleTurnActor1849(cmd *game.Command, result *game.Result) {
	if !gs.rules().Market.PreserveSaleOrder || gs.state.Round != game.RoundSR {
		return
	}
	token := gs.roundToken()
	if cmd.Type == game.CmdPass {
		gs.clearSaleTurn1849(token)
		return
	}
	current := gs.state.SaleBundles[saleActorKey(token)]
	if current == "" {
		return
	}
	if taker := gs.srTurnTaker(cmd, result); taker != "" && taker != current {
		gs.clearSaleTurn1849(token)
	}
}

// reorderCorps1849 reorders every price cell whose corporations moved through
// sales this turn: unmoved corporations keep their current order, then the
// moved ones follow in their pre-turn operating order.
func (gs *GameService) reorderCorps1849(token string) {
	s := gs.state
	// 1849 reorder_corps: nothing happens unless more than one corporation
	// moved through sales in the turn.
	movedTotal := 0
	for name := range s.Companies {
		if s.SaleBundles[saleMovedKey(token, name)] == "1" {
			movedTotal++
		}
	}
	if movedTotal <= 1 {
		return
	}
	groups := make(map[int][]string)
	for name, comp := range s.Companies {
		if comp == nil || comp.Par == 0 || !comp.Floated || comp.MarketPos == game.NotOnMarket {
			continue
		}
		groups[comp.MarketPos] = append(groups[comp.MarketPos], name)
	}
	for _, names := range groups {
		if len(names) < 2 {
			continue
		}
		s.SortByOperatingOrder(names)
		var unmoved, moved []string
		for _, name := range names {
			if s.SaleBundles[saleMovedKey(token, name)] == "1" {
				moved = append(moved, name)
			} else {
				unmoved = append(unmoved, name)
			}
		}
		if len(moved) == 0 {
			continue
		}
		rank := func(name string) int {
			value := s.SaleBundles[saleOrderRankKey(token, name)]
			if value == "" {
				return 1 << 30
			}
			n, err := strconv.Atoi(value)
			if err != nil {
				return 1 << 30
			}
			return n
		}
		sort.SliceStable(moved, func(i, j int) bool { return rank(moved[i]) < rank(moved[j]) })
		desired := append(unmoved, moved...)
		same := true
		for i := range desired {
			if desired[i] != names[i] {
				same = false
				break
			}
		}
		if same {
			continue
		}
		for _, name := range desired {
			s.MarketClock++
			s.Companies[name].MarketSince = s.MarketClock
		}
	}
}

// applySaleReorder1849 records a sale-driven price move and re-applies the
// 1849 same-cell operating order within the seller's current turn.
func (gs *GameService) applySaleReorder1849(seller, company string, moved bool) {
	if !gs.rules().Market.PreserveSaleOrder {
		return
	}
	if !moved {
		return
	}
	token := gs.beginSaleTurn1849(seller)
	gs.state.SaleBundles[saleMovedKey(token, company)] = "1"
	gs.reorderCorps1849(token)
}

// ---------------------------------------------------------------------------
// After-command hook: companies at 0 close, the bank running out is flagged
// ---------------------------------------------------------------------------

// bankBrokenByHandKey holds the round in which a typed amount (`cash`,
// `banksize`), not a payment of the game, emptied the 1849 bank.
const bankBrokenByHandKey = "bankbroken|manual"

// checkBankBroken1849 keeps the bank-broken flag. Payments break the bank for
// good, even if a train purchase (typed as `cash -N`) refills it. A break by
// a typed amount goes when a later `cash` in the same round puts the bank back
// above 0, and a larger `banksize` corrects the size the break was judged by.
func (gs *GameService) checkBankBroken1849(cmd *game.Command, before *game.State) string {
	s := gs.state
	empty := s.BankSize > 0 && s.GetBankRemaining() <= 0
	if !s.BankBroken {
		if !empty {
			return ""
		}
		s.BankBroken = true
		if cmd.Type == game.CmdAdjustCash || cmd.Type == game.CmdSetBankSize {
			s.SaleBundles[bankBrokenByHandKey] = gs.setToken()
		}
		return "The bank is empty — the game ends when the next stock round would start"
	}
	if empty {
		return ""
	}
	corrected := cmd.Type == game.CmdAdjustCash && s.SaleBundles[bankBrokenByHandKey] == gs.setToken()
	if cmd.Type == game.CmdSetBankSize && before != nil && (s.BankSize <= 0 || s.BankSize > before.BankSize) {
		corrected = true
	}
	if !corrected {
		return ""
	}
	s.BankBroken = false
	delete(s.SaleBundles, bankBrokenByHandKey)
	return "The bank has money again — the game goes on"
}

func (gs *GameService) afterCommand1849(cmd *game.Command, before *game.State, result *game.Result) {
	if !gs.rules().LastCertificate {
		return
	}
	rules := gs.rules()
	ops := rules.Ops()
	if ops.Valid() {
		for _, name := range sortedCompanyNames(gs.state.Companies) {
			comp := gs.state.Companies[name]
			if comp == nil || comp.Par == 0 || comp.Status == game.CompanyStatusLiquidated ||
				comp.MarketPos == game.NotOnMarket {
				continue
			}
			if ops.Zones(comp.MarketPos).Close {
				result.Effects = append(result.Effects, gs.closeCompany1849(comp)...)
			}
		}
	}
	if line := gs.checkBankBroken1849(cmd, before); line != "" {
		result.Effects = append(result.Effects, line)
	}
}
