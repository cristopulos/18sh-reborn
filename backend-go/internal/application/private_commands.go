// internal/application/private_commands.go
//
// Manual private-company acquisition. Handlers live here to keep
// game_service.go navigable; dispatch stays in executeCommand.
package application

import (
	"fmt"
	"sort"
	"strings"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/domain/game/variants"
)

// privateRoster lists the game's privates. Before the first purchase the state
// has none; the printed list then stands in and is not yet part of the state.
func (gs *GameService) privateRoster() []*game.PrivateCompany {
	if len(gs.state.Privates) > 0 {
		return gs.state.Privates
	}
	return variants.GetPrivateCompaniesForPlayers(gs.state.GameVariant, len(gs.state.Players))
}

// unknownPrivate refuses a name that fits no private, or several.
func unknownPrivate(typed string, candidates []string, roster []*game.PrivateCompany) *game.Result {
	typed = strings.ToUpper(typed)
	if len(candidates) > 1 {
		return ambiguous(typed, candidates)
	}
	var names []string
	for _, private := range roster {
		names = append(names, private.Name)
	}
	return game.NewResult(false, fmt.Sprintf("There is no private company %s — the privates are: %s", typed, strings.Join(names, ", ")), false)
}

// ambiguous refuses a name that fits several things and lists them.
func ambiguous(typed string, candidates []string) *game.Result {
	return game.NewResult(false, fmt.Sprintf("%s is ambiguous — matches: %s (use a longer prefix)",
		strings.ToUpper(typed), strings.Join(candidates, ", ")), false)
}

// buyPrivateDirect records a manual private acquisition for any variant with a
// private roster (1830, 1846, 18USA, 1889). The private draft/auction is played
// physically at the table, so the tracker only records who ended up with which
// private at its printed face value. Ownership, income and the shared roster
// are updated so certificate counting and scoring keep working; no bid/turn
// machinery is involved.
func (gs *GameService) buyPrivateDirect(params map[string]interface{}) *game.Result {
	// A non-player buyer is a company buying a player's private
	// (`<CO> buy <private> <price>`); the parser keeps one shared shape so
	// player purchases work identically in every variant. Outside 1849 the
	// company handler refuses with its "only available in 1849" message, as
	// before the 1849 engine was added.
	entity := strings.ToUpper(getString(params, "player"))
	if entity != "" && getBool(params, "fromEntity") {
		if _, isPlayer := gs.state.Players[entity]; !isPlayer {
			companyParams := map[string]interface{}{
				"buyer":   entity,
				"private": getString(params, "company"),
			}
			if price, ok := params["price"]; ok {
				companyParams["price"] = price
			}
			return gs.buyPrivateCompany(companyParams)
		}
	}
	// Optional auction starter: validate before any state changes.
	if starter := strings.ToUpper(getString(params, "starter")); starter != "" {
		if _, ok := gs.state.Players[starter]; !ok {
			return game.NewResult(false, fmt.Sprintf("Player %s not found", starter), false)
		}
	}
	// 1849: all privates close at phase 12H — no private can be bought then.
	if rules := gs.rules(); rules.Phases.Enabled && rules.PrivateClosePhase != "" && gs.phaseAtLeast(rules.PrivateClosePhase) {
		return game.NewResult(false, fmt.Sprintf("All private companies closed in phase %s", rules.PrivateClosePhase), false)
	}
	privates := gs.privateRoster()
	if len(privates) == 0 {
		return game.NewResult(false, fmt.Sprintf("Variant %q has no private companies", gs.state.GameVariant), false)
	}

	// 1849: a private that left the game with its company (11) has no owner
	// but cannot be bought again.
	gone := func(c *game.PrivateCompany) bool { return c.Closed && gs.is1849() }

	companyName := strings.ToUpper(getString(params, "company"))
	var company *game.PrivateCompany
	if companyName == "" {
		for _, c := range privates {
			if c.Owner != "" || gone(c) {
				continue
			}
			if company == nil || c.FaceValue < company.FaceValue {
				company = c
			}
		}
		if company == nil {
			return game.NewResult(false, "All private companies are already owned", false)
		}
	} else {
		var candidates []string
		company, candidates, _ = game.FindPrivate(privates, gs.state.GameVariant, companyName)
		if company == nil {
			return unknownPrivate(companyName, candidates, privates)
		}
		if gone(company) {
			return game.NewResult(false, fmt.Sprintf("%s is closed", company.Name), false)
		}
		if company.Owner != "" && gs.rules().PrivatePurchase.BetweenPlayers {
			return gs.buyPlayersPrivate(company, params)
		}
		if company.Owner != "" {
			return game.NewResult(false, fmt.Sprintf("%s is already owned by %s", company.Name, company.Owner), false)
		}
	}

	buyer := strings.ToUpper(getString(params, "player"))
	if buyer == "" {
		buyer = gs.state.NextSRPlayer
	}
	if buyer == "" {
		buyer = gs.state.PriorityDeal
	}
	if buyer == "" && len(gs.state.TurnOrder) > 0 {
		buyer = gs.state.TurnOrder[0]
	}
	if buyer == "" {
		names := make([]string, 0, len(gs.state.Players))
		for name := range gs.state.Players {
			names = append(names, name)
		}
		sort.Strings(names)
		if len(names) > 0 {
			buyer = names[0]
		}
	}
	player := gs.state.Players[buyer]
	if player == nil {
		if params["player"] != nil {
			names := make([]string, 0, len(gs.state.Players))
			for name := range gs.state.Players {
				names = append(names, name)
			}
			sort.Strings(names)
			return game.NewResult(false, fmt.Sprintf("Unknown player %q — registered players: %s", buyer, strings.Join(names, ", ")), false)
		}
		return game.NewResult(false, "No player available to buy the private (add a player first)", false)
	}
	if player.Bankrupt {
		return game.NewResult(false, fmt.Sprintf("%s is out of the game", buyer), false)
	}

	price := company.FaceValue
	// A typed price records the auction result in every variant (`ALICE buy
	// P14 5`): any price from $1 in 1849, from $0 elsewhere (1846 lowers
	// prices). Without a price the printed face value is used.
	if _, hasPrice := params["price"]; hasPrice {
		explicit := getInt(params, "price")
		if gs.is1849() {
			if explicit == 0 && company.Name == "SCE" {
				explicit = 1 // given away (8): the smallest price is recorded
			}
			if explicit < 1 {
				return game.NewResult(false, fmt.Sprintf("The price for %s must be at least $1", company.Name), false)
			}
		} else if explicit < 0 {
			return game.NewResult(false, fmt.Sprintf("The price for %s cannot be negative", company.Name), false)
		}
		price = explicit
	}
	if player.Cash < price {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d for %s (has $%d)", buyer, price, company.Name, player.Cash), false)
	}
	gs.state.Privates = privates
	player.Cash -= price
	company.Owner = buyer
	company.SoldFor = price
	player.Income += company.Revenue

	msg := fmt.Sprintf("%s buys %s for $%d", buyer, company.Name, price)
	if company.Revenue > 0 {
		msg += fmt.Sprintf(" | %s income +$%d", buyer, company.Revenue)
	}
	if company.Treasury > 0 {
		msg += fmt.Sprintf(" | %s treasury $%d + 2-train (trains not modelled)", company.Name, company.Treasury)
	}
	res := game.NewResult(true, msg, true)
	res.Actor = buyer
	return res
}

// buyPlayersPrivate moves a private from one player to another at the price they
// agreed on (1830 3.1): in a stock round other than the first, or while the
// seller raises money for a train of the operating railroad (6.6.3).
func (gs *GameService) buyPlayersPrivate(private *game.PrivateCompany, params map[string]interface{}) *game.Result {
	refuse := func(format string, args ...any) *game.Result {
		return game.NewResult(false, fmt.Sprintf(format, args...), false)
	}
	seller := gs.state.Players[private.Owner]
	name := strings.ToUpper(getString(params, "player"))
	buyer := gs.state.Players[name]
	_, hasPrice := params["price"]
	price := getInt(params, "price")
	active := gs.state.Companies[gs.state.ActiveCompany]
	switch {
	case private.Closed:
		return refuse("%s is closed", private.Name)
	case seller == nil || name == private.Owner || getString(params, "starter") != "":
		return refuse("%s is already owned by %s", private.Name, private.Owner)
	case buyer == nil:
		return refuse("%s is owned by %s — to sell it to another player: <player> buy %s%s <price>", private.Name, private.Owner, gs.privateKeyword(private), private.Name)
	case buyer.Bankrupt:
		return refuse("%s is out of the game", name)
	case gs.state.Round == game.RoundSR && gs.state.RoundNumber <= 1:
		return refuse("%s is owned by %s — privates are not sold between players in the first stock round", private.Name, private.Owner)
	case gs.state.Round != game.RoundSR && (active == nil || active.President != private.Owner):
		return refuse("%s is owned by %s — in an operating round only the president of the operating railroad may sell privates to players", private.Name, private.Owner)
	case !hasPrice:
		return refuse("%s is owned by %s — type the agreed price: %s buy %s%s <price>", private.Name, private.Owner, name, gs.privateKeyword(private), private.Name)
	case price < 0:
		return refuse("The price for %s cannot be negative", private.Name)
	case buyer.Cash < price:
		return refuse("%s needs $%d for %s (has $%d)", name, price, private.Name, buyer.Cash)
	}
	if limit, count := gs.effectiveCertLimit(), gs.state.GetCertCount(name); limit > 0 && count+1 > limit {
		return refuse("%s would hold %d certificates (currently %d, limit %d)", name, count+1, count, limit)
	}

	buyer.AdjustCash(-price)
	seller.AdjustCash(price)
	seller.Income = max(0, seller.Income-private.Revenue)
	buyer.Income += private.Revenue
	from := private.Owner
	private.Owner = name
	private.SoldFor = price

	res := game.NewResult(true, fmt.Sprintf("%s buys %s from %s for $%d", name, private.Name, from, price), true)
	res.Actor = name
	res.PrivateResale = true
	if private.Revenue > 0 {
		res.Effects = append(res.Effects, fmt.Sprintf("%s income $%d → %s", private.Name, private.Revenue, name))
	}
	return res
}

// closePrivate marks a private company closed and takes its revenue off the
// owner's Income once. It reports whether the private was open.
func (gs *GameService) closePrivate(private *game.PrivateCompany) bool {
	if private == nil || private.Closed {
		return false
	}
	private.Closed = true
	if _, bought := gs.state.Companies[private.Owner]; !bought {
		gs.movesOnMap(private, "")
	}
	if !private.IncomeRemoved {
		private.IncomeRemoved = true
		gs.removePrivateIncome(private)
	}
	return true
}

// removePrivateIncome subtracts a closed private's revenue from its owner,
// never leaving a negative Income.
func (gs *GameService) removePrivateIncome(private *game.PrivateCompany) {
	if private == nil || private.Owner == "" || private.Revenue <= 0 {
		return
	}
	if player, ok := gs.state.Players[private.Owner]; ok {
		player.Income -= private.Revenue
		if player.Income < 0 {
			player.Income = 0
		}
		return
	}
	if comp, ok := gs.state.Companies[private.Owner]; ok {
		comp.Income -= private.Revenue
		if comp.Income < 0 {
			comp.Income = 0
		}
	}
}

// closeTarget finds what `close NAME` closes: the company of that exact name
// (1830 `close B&O` is the railroad), then the private of that name (`close BO`,
// `close Mohawk`), then whatever the start of a name fits.
func (gs *GameService) closeTarget(name string) (*game.PrivateCompany, string, *game.Result) {
	if _, exists := gs.state.Companies[name]; exists {
		return nil, name, nil
	}
	private, candidates, exact := game.FindPrivate(gs.state.Privates, gs.state.GameVariant, name)
	company, companies, _ := gs.state.ResolveCompanyToken(name)
	if exact || private != nil && company == "" && len(companies) == 0 {
		return private, "", nil
	}
	if company != "" && (private == nil && len(candidates) == 0 || game.SameToken(company, name)) {
		return nil, company, nil
	}
	if private != nil && company != "" {
		privateLine := private.ID
		if privateLine == "" {
			privateLine = strings.ReplaceAll(private.Name, "&", "")
		}
		return nil, "", game.NewResult(false, fmt.Sprintf("%s is ambiguous — the private %s: close %s — the railroad %s: close %s",
			name, private.Name, privateLine, company, company), false)
	}
	if private != nil {
		candidates = append(candidates, private.Name)
	}
	if company != "" {
		candidates = append(candidates, company)
	}
	if candidates = append(candidates, companies...); len(candidates) > 0 {
		return nil, "", ambiguous(name, candidates)
	}
	return nil, "", game.NewResult(false, fmt.Sprintf("Company %s not found", name), false)
}

// closePrivateResult closes one named private company.
func (gs *GameService) closePrivateResult(name string, private *game.PrivateCompany) *game.Result {
	if !gs.closePrivate(private) {
		res := game.NewResult(true, fmt.Sprintf("%s is already closed", private.Name), false)
		res.Actor = name
		return res
	}
	res := game.NewResult(true, fmt.Sprintf("%s closed", private.Name), true)
	res.Actor = name
	return res
}

// buyPrivateCompanyForRule runs the profile's corporation-buys-private rule
// (1830, 1846, 1889). The buyer pays the seller, ownership and revenue move
// to the corporation, and the seller loses the certificate and its value.
func (gs *GameService) buyPrivateCompanyForRule(params map[string]interface{}) *game.Result {
	rules := gs.rules()
	purchase := rules.PrivatePurchase
	buyer := strings.ToUpper(getString(params, "buyer"))
	if resolved, _, ok := gs.state.ResolveCompanyToken(buyer); ok {
		buyer = resolved
	}
	privateName := getString(params, "private")
	price := getInt(params, "price")

	comp, exists := gs.state.Companies[buyer]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", buyer), false)
	}
	if comp.Status == game.CompanyStatusLiquidated || comp.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("%s has not started", buyer), false)
	}
	if !comp.Floated {
		return game.NewResult(false, fmt.Sprintf("%s has not floated", buyer), false)
	}

	roster := gs.privateRoster()
	private, candidates, _ := game.FindPrivate(roster, gs.state.GameVariant, privateName)
	if private == nil {
		return unknownPrivate(privateName, candidates, roster)
	}
	if private.Closed {
		return game.NewResult(false, fmt.Sprintf("%s is closed", private.Name), false)
	}
	if purchase.PrivateNotSellable(private.Name) {
		return game.NewResult(false, fmt.Sprintf("%s cannot be sold to a corporation", private.Name), false)
	}
	if raised, raisedRule := rules.PrivateKeepOpenRevenue(private.Name); raisedRule && private.Revenue >= raised {
		return game.NewResult(false, fmt.Sprintf("%s may no longer be sold to a corporation", private.Name), false)
	}
	owner := gs.state.Players[private.Owner]
	if owner == nil {
		if private.Owner == "" {
			return game.NewResult(false, fmt.Sprintf("%s is not owned by a player (record ownership first: buy %s%s <player>)", private.Name, gs.privateKeyword(private), private.Name), false)
		}
		return game.NewResult(false, fmt.Sprintf("%s is owned by %s, not a player — companies can only buy a player's private",
			private.Name, private.Owner), false)
	}

	minPrice := purchase.MinPrice
	if minPrice < 1 {
		minPrice = 1
	}
	if purchase.MinPercent > 0 {
		minPrice = (private.FaceValue*purchase.MinPercent + 99) / 100
	}
	maxPrice := private.FaceValue
	switch {
	case purchase.ListPriceMax:
		if private.Treasury > 0 {
			maxPrice = private.Treasury
		}
	case purchase.MaxPercent > 0:
		maxPrice = private.FaceValue * purchase.MaxPercent / 100
	}
	if price < minPrice || price > maxPrice {
		if purchase.ListPriceMax {
			return game.NewResult(false, fmt.Sprintf("The price for %s must be $%d to $%d (at most its $%d list price)",
				private.Name, minPrice, maxPrice, maxPrice), false)
		}
		return game.NewResult(false, fmt.Sprintf("The price for %s must be $%d to $%d (half to twice its $%d value)",
			private.Name, minPrice, maxPrice, private.FaceValue), false)
	}
	if comp.Cash < price {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d for %s (has $%d)", buyer, price, private.Name, comp.Cash), false)
	}

	comp.AdjustCash(-price)
	owner.AdjustCash(price)
	private.Owner = buyer
	private.SoldFor = price
	gs.movesOnMap(private, buyer)
	if private.Revenue > 0 {
		owner.Income -= private.Revenue
		if owner.Income < 0 {
			owner.Income = 0
		}
		comp.Income += private.Revenue
	}
	res := game.NewResult(true, fmt.Sprintf("%s buys %s from %s for $%d", buyer, private.Name, owner.Name, price), true)
	res.Actor = buyer
	if private.Revenue > 0 {
		res.Effects = append(res.Effects, fmt.Sprintf("%s income $%d → %s", private.Name, private.Revenue, buyer))
	}
	if private.Treasury > 0 {
		// 1846 6.92: an Independent Railroad brings its treasury and train.
		res.Effects = append(res.Effects, fmt.Sprintf("%s's treasury goes to %s: record it with `%s cash +<amount>`", private.Name, buyer, buyer),
			fmt.Sprintf("%s's station and train on the map go to %s", private.Name, buyer))
	}
	return res
}
