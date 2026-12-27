// internal/application/rules_1860.go
//
// 1860, Railways on the Isle of Wight. The rules, their sections and what stays
// with the table are in docs/1860-rules-plan.md; the printed tables are in
// internal/domain/game/grid_1860.go.
//
// Every 1860 command goes through execute1860, so nothing here touches another
// variant. Section names in the comments are the headings of the rulebook
// (third edition).
package application

import (
	"fmt"
	"slices"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/domain/game/variants"
)

func (gs *GameService) is1860() bool { return gs.rules().Island.Enabled }

func no1860(format string, args ...any) *game.Result {
	return game.NewResult(false, fmt.Sprintf(format, args...), false)
}

func done1860(actor string, effects []string, format string, args ...any) *game.Result {
	res := game.NewResult(true, fmt.Sprintf(format, args...), true)
	res.Actor = actor
	res.Effects = effects
	return res
}

// execute1860 runs a command of an 1860 game.
func (gs *GameService) execute1860(cmd *game.Command) *game.Result {
	switch cmd.Type {
	case game.CmdInvalid:
		return no1860("Invalid command: %s", getString(cmd.Params, "error"))
	case game.CmdAddPlayer:
		return gs.addPlayer(cmd.Params)
	case game.CmdRemovePlayer:
		if gs.state.PlayerCount > 0 {
			return no1860("Players cannot leave once the auction has begun")
		}
		return gs.removePlayer(cmd.Params)
	case game.CmdSetOption:
		if gs.state.PlayerCount > 0 {
			return no1860("Options can only be changed before the auction begins")
		}
		return gs.setOption(cmd.Params)
	case game.CmdSetPar:
		return gs.setPar1860(cmd.Params)
	case game.CmdBuyPrivate:
		return gs.buyPrivate1860(cmd.Params)
	case game.CmdExchange:
		return gs.exchange1860(cmd.Params)
	case game.CmdBuyShares:
		return gs.buyShare1860(cmd.Params)
	case game.CmdSellShares:
		return gs.sell1860(cmd.Params)
	case game.CmdPass:
		return gs.pass1860(cmd.Params)
	case game.CmdPayRevenue, game.CmdPayDividends:
		return gs.revenue1860(cmd)
	case game.CmdBuyTrain:
		return gs.buyTrain1860(cmd.Params)
	case game.CmdDiscardTrain:
		return gs.discardTrain1860(cmd.Params)
	case game.CmdCompanyDone:
		return gs.companyDone1860(cmd.Params)
	case game.CmdNextRound:
		return gs.nextRound1860(cmd.Params)
	case game.CmdSetValue:
		return gs.setValue1860(cmd.Params)
	case game.CmdAdjustCash:
		return gs.adjustCash(cmd.Params)
	case game.CmdSetIncome:
		return gs.setIncome(cmd.Params)
	case game.CmdSetBankSize:
		return gs.setBankSize(cmd.Params)
	case game.CmdSetTurnOrder:
		return gs.setTurnOrder(cmd.Params)
	case game.CmdSetVariant:
		return gs.setVariant(cmd.Params)
	case game.CmdEndGame:
		return gs.endGame(cmd.Params)
	case game.CmdUndo:
		return gs.Undo()
	case game.CmdTransferCash:
		return no1860("Money cannot be given away in 1860 (Miscellaneous)")
	case game.CmdBankrupt:
		return no1860("A company goes bankrupt by itself when its price reaches $0 (correct a price with: <CO> value <price>)")
	case game.CmdRemoveCompany, game.CmdClosePrivates:
		return no1860("Nothing is closed by hand in 1860 — a private closes when it is exchanged or when Fishbourne is bought")
	default:
		return no1860("%s is not used in 1860", strings.ReplaceAll(string(cmd.Type), "_", " "))
	}
}

// afterCommand1860 refreshes the two flags that end the game: a price at the
// top of the market and an empty bank. After nationalisation the bank is
// infinite.
func (gs *GameService) afterCommand1860(cmd *game.Command, topBefore bool, result *game.Result) {
	s := gs.state
	top := false
	for _, comp := range s.Companies {
		top = top || comp.MarketPos == game.Market1860Size-1
	}
	if top && !topBefore && !s.GameOver {
		result.Effects = append(result.Effects, "a price reached $340 — the game ends after "+gs.endingRound1860())
	}
	s.EndgameTriggered = top

	empty := s.BankSize > 0 && s.GetBankRemaining() <= 0 && !s.Nationalised && !s.GameOver
	switch cmd.Type {
	case game.CmdAddPlayer, game.CmdRemovePlayer, game.CmdAdjustCash, game.CmdSetBankSize:
		if !s.Nationalised {
			s.BankBroken = empty && s.BankBroken // a correction can fill the bank again
		}
	}
	if empty && !s.BankBroken {
		s.BankBroken = true
		result.Effects = append(result.Effects, "the bank is empty — the game ends after "+gs.endingRound1860())
	}
}

func (gs *GameService) endingRound1860() string {
	if gs.state.Round == game.RoundOR {
		return "this operating round"
	}
	return "the next operating round"
}

// ---------------------------------------------------------------------------
// Turns of the stock round
// ---------------------------------------------------------------------------

const (
	turnKey1860  = "turn1860"
	turnSold1860 = "turnsold|"
)

// beginTurn1860 notes whose stock-round turn it is. The marks of the companies
// sold in this turn belong to one player and go when somebody else acts.
func (gs *GameService) beginTurn1860(player string) {
	mark := player + "@" + gs.roundToken()
	if gs.state.SaleBundles[turnKey1860] != mark {
		gs.endTurn1860()
		gs.state.SaleBundles[turnKey1860] = mark
	}
}

func (gs *GameService) endTurn1860() {
	for key := range gs.state.SaleBundles {
		if key == turnKey1860 || strings.HasPrefix(key, turnSold1860) {
			delete(gs.state.SaleBundles, key)
		}
	}
}

// soldThisTurn1860 reports whether the player sold shares of the company in the
// turn they are taking now; an empty company asks about any sale.
func (gs *GameService) soldThisTurn1860(player, company string) bool {
	if gs.state.SaleBundles[turnKey1860] != player+"@"+gs.roundToken() {
		return false
	}
	for key := range gs.state.SaleBundles {
		if strings.HasPrefix(key, turnSold1860) && (company == "" || key == turnSold1860+company) {
			return true
		}
	}
	return false
}

// tradedNow1860 gives the priority deal to the left of the player who just
// bought or sold (Stock rounds).
func (gs *GameService) tradedNow1860(player string) {
	next := gs.state.SeatAfter(player)
	if next == "" {
		return
	}
	gs.state.NextSRPlayer = next
	gs.state.PriorityDeal = next
	gs.state.SRPasses = 0
}

// stockRoundProblem1860 is why no share can be dealt now, "" if it can.
func (gs *GameService) stockRoundProblem1860() string {
	switch {
	case gs.state.Round != game.RoundSR:
		return "Shares and private companies are only dealt in a stock round"
	case !gs.state.AuctionOver:
		return gs.auctionProblem1860()
	}
	return ""
}

func (gs *GameService) player1860(name string) (*entity.Player, string) {
	name = strings.ToUpper(strings.TrimSpace(name))
	if player := gs.state.Players[name]; player != nil {
		return player, ""
	}
	if _, company := gs.state.Companies[name]; company {
		return nil, fmt.Sprintf("%s is a company — only players deal in shares and private companies", name)
	}
	return nil, fmt.Sprintf("Player %s not found", name)
}

func (gs *GameService) pass1860(params map[string]interface{}) *game.Result {
	player, problem := gs.player1860(getString(params, "player"))
	if player == nil {
		return no1860("%s", problem)
	}
	if problem := gs.stockRoundProblem1860(); problem != "" {
		return no1860("%s", problem)
	}
	if gs.soldThisTurn1860(player.Name, "") {
		// Selling was the turn; ending it is no pass.
		gs.endTurn1860()
		return done1860(player.Name, nil, "%s ends the turn", player.Name)
	}
	gs.endTurn1860()
	return gs.passTurn(params)
}

// ---------------------------------------------------------------------------
// Private companies and the initial auction
// ---------------------------------------------------------------------------

// roster1860 returns the privates of the game, or a fresh set that the first
// lot stores.
func (gs *GameService) roster1860() []*game.PrivateCompany {
	if len(gs.state.Privates) > 0 {
		return gs.state.Privates
	}
	return variants.Privates1860()
}

func (gs *GameService) private1860(token string) (*game.PrivateCompany, []*game.PrivateCompany, string) {
	roster := gs.roster1860()
	private, candidates, ok := (&game.State{Privates: roster}).ResolvePrivateToken(token)
	switch {
	case ok:
		return private, roster, ""
	case len(candidates) > 1:
		return nil, nil, fmt.Sprintf("%s is ambiguous — matches: %s", strings.ToUpper(token), strings.Join(candidates, ", "))
	}
	return nil, nil, fmt.Sprintf("Private company %s not found", strings.ToUpper(token))
}

// openLots1860 lists the certificates of the opening auction that are not sold.
func (gs *GameService) openLots1860() []string {
	if gs.state.AuctionOver {
		return nil
	}
	var lots []string
	for _, private := range gs.roster1860() {
		if private.ExchangeFor != "" && private.Owner == "" {
			lots = append(lots, private.Name)
		}
	}
	for _, info := range game.Companies1860 {
		if comp := gs.state.Companies[info.Ticker]; info.Layer == 1 && (comp == nil || comp.Par == 0) {
			lots = append(lots, info.Ticker)
		}
	}
	return lots
}

// cheapestLot1860 is the least any open lot costs: the face value of a private
// or twice the lowest par of a company.
func (gs *GameService) cheapestLot1860() int {
	cheapest := 0
	for _, lot := range gs.openLots1860() {
		cost := 0
		if info, ok := game.CompanyInfo1860(lot); ok {
			cost = 2 * info.MinPar
		} else if private, _, _ := gs.private1860(lot); private != nil {
			cost = private.FaceValue
		}
		if cheapest == 0 || cost < cheapest {
			cheapest = cost
		}
	}
	return cheapest
}

// lotPrice1860 checks what a player pays for a lot worth value: the value when
// everybody passed, value plus a bid of at least 5, or — when nobody bid and
// the player cannot pay for any lot — all the money the player has.
func (gs *GameService) lotPrice1860(player *entity.Player, lot string, value, price int) string {
	minBid := gs.rules().Island.MinBid
	switch {
	case price < value:
		if value == gs.cheapestLot1860() && price == player.Cash {
			return ""
		}
		return fmt.Sprintf("%s costs $%d (only a player who cannot pay for the cheapest lot pays less: all their money)", lot, value)
	case price > value && price < value+minBid:
		return fmt.Sprintf("The lowest bid is $%d — %s costs $%d, or $%d or more with a bid", minBid, lot, value, value+minBid)
	case player.Cash < price:
		return fmt.Sprintf("%s needs $%d for %s (has $%d)", player.Name, price, lot, player.Cash)
	}
	return ""
}

// auctionStart1860 is why the auction cannot take a lot now.
func (gs *GameService) auctionStart1860() string {
	if n := len(gs.state.Players); n < 2 || n > 4 {
		return fmt.Sprintf("1860 is for 2 to 4 players (there are %d)", n)
	}
	return ""
}

// lotSold1860 passes the bidding to the left of the winner. The last lot ends
// the auction: the player with the most money gets the priority deal; on a tie
// it goes to the one with the lowest total face value of private companies
// among the players who have any.
func (gs *GameService) lotSold1860(winner string) []string {
	s := gs.state
	effects := gs.lockRoster()
	s.NextSRPlayer = s.SeatAfter(winner)
	s.PriorityDeal = s.NextSRPlayer
	if lots := gs.openLots1860(); len(lots) > 0 {
		return append(effects, "still to auction: "+strings.Join(lots, ", "))
	}

	s.AuctionOver = true
	seats := slices.Clone(s.TurnOrder)
	slices.SortStableFunc(seats, func(a, b string) int { return s.Players[b].Cash - s.Players[a].Cash })
	holder, reason := seats[0], "most money"
	if s.Players[seats[0]].Cash == s.Players[seats[1]].Cash {
		reason = "tie on money: lowest total of private companies"
		best := -1
		for _, name := range s.TurnOrder {
			total := 0
			for _, private := range s.Privates {
				if private.Owner == name {
					total += private.FaceValue
				}
			}
			if total > 0 && (best < 0 || total < best) {
				holder, best = name, total
			}
		}
	}
	gs.giveDeal1860(holder)
	return append(effects, fmt.Sprintf("the auction is over — %s has the priority deal (%s)", holder, reason))
}

func (gs *GameService) giveDeal1860(player string) {
	gs.state.PriorityDeal, gs.state.NextSRPlayer, gs.state.DealCard = player, player, player
	gs.state.SRPasses = 0
}

// buyPrivate1860 records a lot of the auction, or a private bought from the bank
// instead of a share: one that was sold back, or Fishbourne from phase 6.
func (gs *GameService) buyPrivate1860(params map[string]interface{}) *game.Result {
	token := getString(params, "company")
	if token == "" {
		return no1860("Name the private company: buy <private> <player> [<price>]")
	}
	private, roster, problem := gs.private1860(token)
	if private == nil {
		return no1860("%s", problem)
	}
	name := getString(params, "player")
	if name == "" {
		name = gs.state.NextSRPlayer
	}
	player, problem := gs.player1860(name)
	if player == nil {
		return no1860("%s", problem)
	}
	price, typed := typedPrice(params)
	if !typed {
		price = private.FaceValue
	}
	s := gs.state
	switch {
	case s.Round != game.RoundSR:
		return no1860("Private companies are only bought in a stock round")
	case private.Closed:
		return no1860("%s is closed", private.Name)
	case private.Owner != "":
		return no1860("%s belongs to %s, and players do not trade private companies", private.Name, private.Owner)
	}

	var effects []string
	if !s.AuctionOver {
		if problem := gs.auctionStart1860(); problem != "" {
			return no1860("%s", problem)
		}
		if private.ExchangeFor == "" {
			return no1860("%s is for sale from the first 6+3 train on", private.Name)
		}
		if problem := gs.lotPrice1860(player, private.Name, private.FaceValue, price); problem != "" {
			return no1860("%s", problem)
		}
		s.Privates = roster
		gs.takePrivate1860(player, private, price)
		effects = gs.lotSold1860(player.Name)
	} else {
		if private.ExchangeFor == "" && !s.PhaseAtLeast1860("6") {
			return no1860("%s is for sale from the first 6+3 train on", private.Name)
		}
		if price != private.FaceValue {
			return no1860("The bank sells %s for $%d", private.Name, private.FaceValue)
		}
		if problem := gs.purchaseProblem1860(player, price); problem != "" {
			return no1860("%s", problem)
		}
		gs.takePrivate1860(player, private, price)
		if private.ExchangeFor == "" {
			for _, other := range s.Privates {
				if other != private && gs.closePrivate(other) {
					effects = append(effects, other.Name+" closes")
				}
			}
		}
		gs.tradedNow1860(player.Name)
		gs.endTurn1860()
	}
	return done1860(player.Name, effects, "%s buys %s for $%d", player.Name, private.Name, price)
}

func (gs *GameService) takePrivate1860(player *entity.Player, private *game.PrivateCompany, price int) {
	player.AdjustCash(-price)
	player.Income += private.Revenue
	private.Owner = player.Name
	private.SoldFor = price
}

// purchaseProblem1860 checks the money and the certificate limit for one more
// certificate. A player at the limit may not buy, even to take a directorship.
func (gs *GameService) purchaseProblem1860(player *entity.Player, price int) string {
	if limit, count := gs.state.CertLimit, gs.state.GetCertCount(player.Name); limit > 0 && count >= limit {
		return fmt.Sprintf("%s holds %d certificates, the limit is %d", player.Name, count, limit)
	}
	if player.Cash < price {
		return fmt.Sprintf("%s needs $%d (has $%d)", player.Name, price, player.Cash)
	}
	return ""
}

// sellPrivate1860 sells a private back to the bank for its value less 30.
func (gs *GameService) sellPrivate1860(player *entity.Player, private *game.PrivateCompany, params map[string]interface{}) *game.Result {
	price := private.FaceValue - gs.rules().Island.PrivateSaleFee
	typed, hasPrice := typedPrice(params)
	switch {
	case private.Closed:
		return no1860("%s is closed", private.Name)
	case private.Owner != player.Name:
		return no1860("%s does not own %s", player.Name, private.Name)
	case gs.state.RoundNumber <= 1:
		return no1860("Private companies cannot be sold in the first stock round")
	case hasPrice && typed != price || getInt(params, "count") > 1:
		return no1860("The bank pays $%d for %s", price, private.Name)
	}
	gs.removePrivateIncome(private)
	private.Owner = ""
	private.SoldFor = 0
	player.AdjustCash(price)
	gs.beginTurn1860(player.Name)
	return done1860(player.Name, []string{fmt.Sprintf("%s can be bought from the bank for $%d", private.Name, private.FaceValue)},
		"%s sells %s to the bank for $%d", player.Name, private.Name, price)
}

// exchange1860 swaps a private for the reserved share of its company
// (Exchanging private companies). It is no action: the player may still buy,
// or has passed.
func (gs *GameService) exchange1860(params map[string]interface{}) *game.Result {
	player, problem := gs.player1860(getString(params, "player"))
	if player == nil {
		return no1860("%s", problem)
	}
	private, _, problem := gs.private1860(getString(params, "private"))
	if private == nil {
		return no1860("%s", problem)
	}
	if problem := gs.stockRoundProblem1860(); problem != "" {
		return no1860("%s", problem)
	}
	comp := gs.state.Companies[private.ExchangeFor]
	switch {
	case private.ExchangeFor == "":
		return no1860("%s cannot be exchanged for a share", private.Name)
	case private.Closed:
		return no1860("%s is closed", private.Name)
	case private.Owner != player.Name:
		return no1860("%s does not own %s", player.Name, private.Name)
	case comp == nil || comp.Par == 0:
		return no1860("%s has no par price yet — its director's certificate must be sold first", private.ExchangeFor)
	case comp.Status == game.CompanyStatusBankrupt:
		return no1860("%s is bankrupt and has not floated again", comp.Name)
	}
	gs.beginTurn1860(player.Name)
	gs.closePrivate(private)
	effects := []string{private.Name + " closes"}
	effects = append(effects, gs.takeShare1860(comp, comp.Name, player.Name)...)
	return done1860(player.Name, effects, "%s exchanges %s for 1 %s", player.Name, private.Name, comp.Name)
}

// ---------------------------------------------------------------------------
// Starting a company
// ---------------------------------------------------------------------------

// setPar1860 sells the director's certificate: a lot of the auction (twice par
// plus the bid) or a purchase in a stock round.
func (gs *GameService) setPar1860(params map[string]interface{}) *game.Result {
	info, known := game.CompanyInfo1860(getString(params, "company"))
	if !known {
		return no1860("%s is not an 1860 company", strings.ToUpper(getString(params, "company")))
	}
	s := gs.state
	company := info.Ticker
	par := getInt(params, "amount")
	comp := s.Companies[company]
	again := comp != nil && comp.Status == game.CompanyStatusBankrupt
	bid, hasBid := params["bid"].(int)

	if s.Round != game.RoundSR {
		return no1860("A company starts in a stock round")
	}
	if comp != nil && comp.Par > 0 {
		return no1860("%s has started — its par price is $%d", company, comp.Par)
	}
	if size, ok := params["size"].(int); ok && size != 10 {
		return no1860("1860 companies have 10 shares")
	}
	if getString(params, "president") == "" {
		return no1860("Name the player who buys the director's certificate: %s par <price> <player>", company)
	}
	player, problem := gs.player1860(getString(params, "president"))
	if player == nil {
		return no1860("%s", problem)
	}
	if menu := game.ParPrices1860(info, again); !slices.Contains(menu, par) {
		return no1860("%s par must be one of %s", company, formatParMenu(menu))
	}
	cost := 2 * par
	if !s.AuctionOver {
		if problem := gs.auctionStart1860(); problem != "" {
			return no1860("%s", problem)
		}
		if info.Layer != 1 {
			return no1860("%s", gs.stockRoundProblem1860())
		}
		if bid < 0 {
			return no1860("A bid cannot be negative")
		}
		if cost += bid; bid == 0 && player.Cash < cost && par == info.MinPar {
			cost = player.Cash
		}
		if problem := gs.lotPrice1860(player, company, 2*par, cost); problem != "" {
			return no1860("%s", problem)
		}
	} else {
		if hasBid {
			return no1860("Bids are only for the opening auction")
		}
		if problem := gs.startProblem1860(info, again); problem != "" {
			return no1860("%s", problem)
		}
		if s.SaleBundles[saleKey(player.Name, company)] == gs.roundToken() {
			return no1860("%s sold %s this stock round and cannot buy it back until the next one", player.Name, company)
		}
		if problem := gs.purchaseProblem1860(player, cost); problem != "" {
			return no1860("%s", problem)
		}
	}

	if comp == nil {
		comp = entity.NewCompany(company, 0, 10)
		comp.Trainless = true
		s.AssignVariantColor(comp)
		s.AddCompany(comp)
		s.AddShares(company, company, comp.ShareSize)
	}
	comp.Par, comp.Value = par, par
	comp.MarketPos, _ = game.MarketPosition1860(par)
	comp.President = player.Name
	player.AdjustCash(-cost)
	s.AddShares(company, company, -2)
	s.AddShares(player.Name, company, 2)
	s.UpdateSecurity(company)

	effects := []string{fmt.Sprintf("%s pays $%d and becomes director of %s", player.Name, cost, company)}
	if !s.AuctionOver {
		s.Privates = gs.roster1860()
		effects = append(effects, gs.lotSold1860(player.Name)...)
	} else {
		gs.tradedNow1860(player.Name)
		gs.endTurn1860()
	}
	return done1860(player.Name, effects, "%s par set to $%d", company, par)
}

// startProblem1860 is why the director's certificate is not for sale: its layer
// is closed, or with the anyorder option too many companies have not operated.
func (gs *GameService) startProblem1860(info game.Company1860, again bool) string {
	s := gs.state
	if again {
		return ""
	}
	if !s.Options[game.Option1860AnyOrder] {
		if info.Layer > s.OpenLayer {
			return fmt.Sprintf("%s is a layer %d company; layer %d is open", info.Ticker, info.Layer, s.OpenLayer)
		}
		return ""
	}
	waiting, forSale := 0, false
	for name, comp := range s.Companies {
		if comp.Par == 0 {
			continue
		}
		if !comp.Operated {
			waiting++
		}
		forSale = forSale || s.GetSharesHeld(name, name) > s.ReservedShares1860(name)
	}
	if waiting > 1 && forSale {
		return fmt.Sprintf("%d started companies have not operated yet and shares are left in the offering", waiting)
	}
	return ""
}

// openLayers1860 opens the next layer of companies when a company of the layer
// above has sold out, or — from the next stock round — has operated.
func (gs *GameService) openLayers1860(newStockRound bool) []string {
	s := gs.state
	if s.Options[game.Option1860AnyOrder] {
		return nil
	}
	var effects []string
	for _, info := range game.Companies1860 {
		comp := s.Companies[info.Ticker]
		if comp == nil || info.Layer < s.OpenLayer || info.Layer == game.Layers1860 {
			continue
		}
		soldOut := comp.Par > 0 && s.GetSharesHeld(info.Ticker, info.Ticker) == 0
		if !soldOut && !(newStockRound && comp.Operated) {
			continue
		}
		s.OpenLayer = info.Layer + 1
		var names []string
		for _, next := range game.Companies1860 {
			if next.Layer == s.OpenLayer {
				names = append(names, next.Ticker)
			}
		}
		effects = append(effects, fmt.Sprintf("layer %d opens: %s may start", s.OpenLayer, strings.Join(names, " and ")))
	}
	return effects
}

// ---------------------------------------------------------------------------
// Shares
// ---------------------------------------------------------------------------

// takeShare1860 gives a player one share out of the offering (from = company) or
// the pool and settles the directorship, the float and the layers.
func (gs *GameService) takeShare1860(comp *entity.Company, from, player string) []string {
	s := gs.state
	s.AddShares(from, comp.Name, -1)
	s.AddShares(player, comp.Name, 1)
	var effects []string
	if comp.Receivership && s.GetSharesHeld(player, comp.Name) >= 2 {
		// The first player with a second share swaps both for the director's
		// certificate in the pool.
		comp.Receivership = false
		comp.President = player
		effects = append(effects, fmt.Sprintf("%s takes the director's certificate of %s from the pool", player, comp.Name))
	} else if next, ok := s.MayTransferPresidency(comp.Name); ok {
		effects = append(effects, fmt.Sprintf("%s becomes director of %s (was %s)", next, comp.Name, comp.President))
		comp.President = next
	}
	s.UpdateSecurity(comp.Name)
	if !comp.Floated && gs.playerHeld(comp.Name) >= floatThreshold(comp.ShareSize, gs.rules().Float.Percent) {
		effects = append(effects, gs.float1860(comp)...)
	}
	return append(effects, gs.openLayers1860(false)...)
}

// float1860 starts a company, or a bankrupt one again: ten times par in credits
// on top of what it kept, and its token on the market under the others.
func (gs *GameService) float1860(comp *entity.Company) []string {
	capital := gs.rules().Float.ParMultiplier * comp.Par
	line := fmt.Sprintf("%s floats and receives $%d", comp.Name, capital)
	if comp.Status == game.CompanyStatusBankrupt {
		line = fmt.Sprintf("%s floats again and receives $%d on top of the $%d it kept", comp.Name, capital, comp.Cash)
	}
	comp.Status = ""
	comp.Floated = true
	comp.AdjustCash(capital)
	gs.state.StampMarketPosition(comp)
	info, _ := game.CompanyInfo1860(comp.Name)
	effects := []string{line}
	if !comp.Operated && !gs.state.TracksClosed1860() {
		effects = append(effects, fmt.Sprintf("on the map: %s's home base and, on an empty hex, its first track in %s", comp.Name, info.Home))
	}
	return effects
}

// buyShare1860 buys one share from the offering at par or from the pool at the
// market price.
func (gs *GameService) buyShare1860(params map[string]interface{}) *game.Result {
	player, problem := gs.player1860(getString(params, "buyer"))
	if player == nil {
		return no1860("%s", problem)
	}
	company := strings.ToUpper(getString(params, "company"))
	info, known := game.CompanyInfo1860(company)
	if problem := gs.stockRoundProblem1860(); problem != "" {
		return no1860("%s", problem)
	}
	if !known {
		return no1860("%s is not an 1860 company", company)
	}
	s := gs.state
	company = info.Ticker
	comp := s.Companies[company]
	if comp == nil || comp.Par == 0 {
		return no1860("The director's certificate of %s must be bought first: %s par <price> <player>", company, company)
	}
	if getInt(params, "count") != 1 {
		return no1860("A player buys one certificate in a turn")
	}
	if s.SaleBundles[saleKey(player.Name, company)] == gs.roundToken() {
		return no1860("%s sold %s this stock round and cannot buy it back until the next one", player.Name, company)
	}

	offered := s.GetSharesHeld(company, company) - s.ReservedShares1860(company)
	pool := s.GetPoolShares(company)
	if comp.Receivership {
		pool -= 2 // the director's certificate is not for sale
	}
	price, typed := typedPrice(params)
	var from string
	switch source := strings.ToUpper(getString(params, "source")); source {
	case "IPO", company:
		from = company
	case game.PoolOwner, "BANK", "MARKET":
		from = game.PoolOwner
	case "":
		switch {
		case offered <= 0 && pool > 0:
			from = game.PoolOwner
		case pool <= 0:
			from = company
		case typed && comp.Par != comp.Value && price == comp.Par:
			from = company
		case typed && comp.Par != comp.Value && price == comp.Value:
			from = game.PoolOwner
		default:
			return no1860("%s has shares in the offering ($%d) and in the pool ($%d) — add `from IPO` or `from POOL`", company, comp.Par, comp.Value)
		}
	default:
		return no1860("Shares are bought from IPO or POOL, not from %s", source)
	}

	cost := comp.Value
	if from == company {
		cost = comp.Par
		if offered <= 0 {
			if s.ReservedShares1860(company) > 0 && s.GetSharesHeld(company, company) > 0 {
				return no1860("The last unsold share of %s is reserved for the owner of its private company", company)
			}
			return no1860("%s has no share left in the offering", company)
		}
	} else if pool <= 0 {
		if comp.Receivership {
			return no1860("Only the director's certificate of %s is in the pool, and it is not for sale", company)
		}
		return no1860("There is no %s share in the pool", company)
	}
	if typed && price != cost {
		return no1860("That %s share costs $%d", company, cost)
	}
	if problem := gs.purchaseProblem1860(player, cost); problem != "" {
		return no1860("%s", problem)
	}

	player.AdjustCash(-cost)
	effects := gs.takeShare1860(comp, from, player.Name)
	gs.tradedNow1860(player.Name)
	gs.endTurn1860()
	where := "the offering"
	if from == game.PoolOwner {
		where = "the pool"
	}
	return done1860(player.Name, effects, "%s buys 1 %s from %s @ $%d", player.Name, company, where, cost)
}

// sell1860 sells a private or shares to the bank. All shares of one company go
// at the same price, and only then does the price fall.
func (gs *GameService) sell1860(params map[string]interface{}) *game.Result {
	player, problem := gs.player1860(getString(params, "seller"))
	if player == nil {
		return no1860("%s", problem)
	}
	if problem := gs.stockRoundProblem1860(); problem != "" {
		return no1860("%s", problem)
	}
	if getBool(params, "flat") || getBool(params, "total") {
		return no1860("Shares are sold to the bank at the market price")
	}
	token := strings.ToUpper(getString(params, "company"))
	info, known := game.CompanyInfo1860(token)
	if !known {
		if private, _, _ := gs.private1860(token); private != nil {
			return gs.sellPrivate1860(player, private, params)
		}
		return no1860("%s is not an 1860 company", token)
	}
	s := gs.state
	company := info.Ticker
	count := getInt(params, "count")
	held := s.GetSharesHeld(player.Name, company)
	price := s.SalePrice1860(company)
	typed, hasPrice := typedPrice(params)
	switch {
	case count < 1 || held < count:
		return no1860("%s has %d %s %s", player.Name, held, company, plural(held, "share", "shares"))
	case hasPrice && typed != price:
		if price != s.Companies[company].Value {
			return no1860("%s has no train — its shares sell for half, $%d each", company, price)
		}
		return no1860("%s shares sell for $%d", company, price)
	case gs.soldThisTurn1860(player.Name, company):
		return no1860("%s already sold %s this turn — all shares of a company are sold at once (undo and type the total)", player.Name, company)
	}

	comp := s.Companies[company]
	left := held - count
	director, split := comp.President, false
	if comp.President == player.Name {
		rival := gs.topHolder1860(player.Name, company)
		rivalHeld := s.GetSharesHeld(rival, company)
		switch {
		case rivalHeld >= 2 && rivalHeld > left:
			director = rival
		case left < 2:
			// Nobody can hold the certificate: it goes to the pool. Selling one
			// of its two shares needs a single share there to swap for.
			director = ""
			split = held == 2 && left == 1
		}
	}
	if split && s.GetPoolShares(company) == 0 {
		return no1860("%s has only the director's certificate of %s — half of it can be sold only for a single share in the pool", player.Name, company)
	}

	gs.beginTurn1860(player.Name)
	player.AdjustCash(price * count)
	s.AddShares(player.Name, company, -count)
	s.AddShares(game.PoolOwner, company, count)
	s.SaleBundles[saleKey(player.Name, company)] = gs.roundToken()
	s.SaleBundles[turnSold1860+company] = gs.roundToken()
	var effects []string
	if comp.President != director {
		if director == "" {
			comp.Receivership = true
			effects = append(effects, fmt.Sprintf("%s has no director — it is in receivership", company))
		} else {
			effects = append(effects, fmt.Sprintf("%s becomes director of %s (was %s)", director, company, player.Name))
		}
		comp.President = director
	}
	s.UpdateSecurity(company)
	gs.tradedNow1860(player.Name)

	moves := count
	if s.Rules().Ops().Zones(comp.MarketPos).IgnoreOne {
		moves--
	}
	if comp.Floated && comp.Operated && !s.PhaseAtLeast1860("8") && moves > 0 {
		effects = append(effects, gs.movePrice1860(comp, game.MoveDown, moves)...)
	}
	return done1860(player.Name, effects, "%s sells %d %s @ $%d = $%d", player.Name, count, company, price, price*count)
}

// topHolder1860 is the player other than the director with the most shares, the
// closest clockwise from the director on a tie.
func (gs *GameService) topHolder1860(director, company string) string {
	best, most := "", 0
	for _, name := range gs.state.ClockwiseFrom(director) {
		if held := gs.state.GetSharesHeld(name, company); name != director && held > most {
			best, most = name, held
		}
	}
	return best
}

// movePrice1860 moves a price and carries out a bankruptcy at $0. A token that
// stays on its cell still goes under the others there.
func (gs *GameService) movePrice1860(comp *entity.Company, direction string, steps int) []string {
	old := comp.Value
	ops := gs.rules().Ops()
	gs.setMarketPos(comp, ops.Move(comp.MarketPos, direction, steps))
	comp.Value = ops.Price(comp.MarketPos)
	if comp.Value == old {
		return nil
	}
	effects := []string{fmt.Sprintf("%s price $%d → $%d", comp.Name, old, comp.Value)}
	if comp.Value == 0 {
		effects = append(effects, gs.bankrupt1860(comp)...)
	}
	return effects
}

func (gs *GameService) setValue1860(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	comp := gs.state.Companies[company]
	if comp != nil && !comp.Floated {
		return no1860("%s has not floated — it has no price on the market", company)
	}
	res := gs.setValue(params)
	if res.Success && comp.Value == 0 {
		res.Effects = append(res.Effects, gs.bankrupt1860(comp)...)
	}
	return res
}

// bankrupt1860 returns every share to the offering without compensation. The
// company keeps its money, trains and insolvency for a new director. The
// priority deal goes to the player with the fewest shares; in the middle of a
// stock round a new stock round begins at once (Bankrupt companies).
func (gs *GameService) bankrupt1860(comp *entity.Company) []string {
	s := gs.state
	s.ClearCompanyShares(comp.Name)
	s.AddShares(comp.Name, comp.Name, comp.ShareSize)
	s.RemoveFromOperatingQueue(comp.Name)
	comp.Par, comp.Value, comp.MarketPos = 0, 0, game.NotOnMarket
	comp.President, comp.Receivership, comp.Secure = "", false, false
	comp.Floated = false
	comp.Status = game.CompanyStatusBankrupt
	comp.Dividend = 0
	effects := []string{fmt.Sprintf("%s is bankrupt — its shares return to the offering; it keeps $%d and its trains", comp.Name, comp.Cash)}
	if s.Nationalised {
		return append(effects, comp.Name+" is out of the game")
	}

	holder := s.DealCard
	if s.Players[holder] == nil {
		holder = s.PriorityDeal
	}
	seats := s.ClockwiseFrom(holder) // ends with the holder
	if len(seats) > 0 {
		seats = append(seats[len(seats)-1:], seats[:len(seats)-1]...)
	}
	best, fewest := "", 0
	for _, name := range seats {
		shares := 0
		for _, share := range s.Shares {
			if share.Owner == name {
				shares += share.Count
			}
		}
		if best == "" || shares < fewest {
			best, fewest = name, shares
		}
	}
	gs.giveDeal1860(best)
	effects = append(effects, fmt.Sprintf("%s has the fewest shares (%d) and gets the priority deal", best, fewest))
	if s.Round == game.RoundSR {
		gs.endTurn1860()
		s.RoundNumber++
		effects = append(effects, fmt.Sprintf("the stock round ends — SR %d begins", s.RoundNumber))
		effects = append(effects, gs.openLayers1860(true)...)
	}
	return effects
}
