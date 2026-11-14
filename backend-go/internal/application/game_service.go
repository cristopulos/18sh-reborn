package application

import (
	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/domain/game/variants"
	"18sh-backend/internal/infrastructure/persistence"
	"fmt"
	"sort"
	"strings"
	"time"
)

// GameService handles game operations
type GameService struct {
	state   *game.State
	history *game.History
	repo    *persistence.Repository
}

// NewGameService creates a new game service
func NewGameService(gameName string, gameVariant string, repo *persistence.Repository) *GameService {
	if canonical, ok := game.CanonicalVariantName(gameVariant); ok {
		gameVariant = canonical
	}
	state := game.NewState(gameName, gameVariant)
	// F2/F3 presets: a fixed-bank variant (1830/1889) applies its bank size at
	// creation. Player-count banks (1846) are applied when the roster locks.
	if bank := state.Rules().Presets.Bank; bank > 0 {
		state.BankSize = bank
	}
	// Phase G: the profile's currency symbol drives the broadcast currency.
	if currency := state.Rules().Currency; currency != "" {
		state.Currency = game.Currency(currency)
	}
	history := game.NewHistory(0)
	history.Push(state)

	return &GameService{
		state:   state,
		history: history,
		repo:    repo,
	}
}

// LoadGame loads an existing game
func LoadGame(gameName string, repo *persistence.Repository) (*GameService, error) {
	state, err := repo.Load(gameName)
	if err != nil {
		return nil, err
	}

	history := game.NewHistory(0)
	history.Push(state)

	return &GameService{
		state:   state,
		history: history,
		repo:    repo,
	}, nil
}

// GetState returns the current game state
func (gs *GameService) GetState() *game.State {
	return gs.state
}

// rules returns the resolved rules profile of the current variant. All
// variant-specific gates go through here instead of variant-name checks.
func (gs *GameService) rules() game.RulesProfile {
	return gs.state.Rules()
}

// Save persists the current state
func (gs *GameService) Save() error {
	return gs.repo.Save(gs.state)
}

// Undo reverts to the previous state
func (gs *GameService) Undo() *game.Result {
	if !gs.history.CanUndo() {
		return game.NewResult(false, "Nothing to undo", false)
	}

	gs.history.Pop()
	prevState, ok := gs.history.Pop()
	if !ok {
		return game.NewResult(false, "Undo failed", false)
	}

	// The log is a history of what was commanded, not a state snapshot:
	// undo carries the current log forward instead of rewinding it.
	preservedLog := gs.state.Log

	gs.state = prevState
	gs.state.Log = preservedLog
	gs.Save()

	return game.NewResult(true, "Undone", true)
}

// Execute processes a command
func (gs *GameService) Execute(cmd *game.Command) *game.Result {
	// E6: once the game is over only undo (and read-only scoring output) works.
	if gs.state.GameOver && cmd.Type != game.CmdUndo {
		return game.NewResult(false, "The game is over — only undo is available", false)
	}

	result := gs.executeCommand(cmd)
	if result.Success && result.StateChanged {
		gs.state.RefreshCertCounts()
		gs.appendLog(cmd, result)
		gs.history.Push(gs.state)
		gs.Save()
	}
	return result
}

// appendLog records a successful command in the state's event log at the
// single choke point after a successful state change.
func (gs *GameService) appendLog(cmd *game.Command, result *game.Result) {
	gs.state.AppendLog(game.LogEntry{
		Time:        time.Now().Format(time.RFC3339),
		Round:       string(gs.state.Round),
		RoundNumber: gs.state.RoundNumber,
		ORNumber:    gs.state.ORNumber,
		Actor:       commandActor(cmd, result),
		Command:     string(cmd.Type),
		Summary:     result.Message,
		Effects:     result.Effects,
	})
}

// commandActor derives the acting player/company from the command params.
func commandActor(cmd *game.Command, result *game.Result) string {
	if result.Actor != "" {
		return result.Actor
	}
	for _, key := range []string{"buyer", "seller", "player", "entity", "from", "name", "company"} {
		if v, ok := cmd.Params[key].(string); ok && v != "" {
			return strings.ToUpper(v)
		}
	}
	return ""
}

func (gs *GameService) executeCommand(cmd *game.Command) *game.Result {
	switch cmd.Type {
	case game.CmdAddPlayer:
		return gs.addPlayer(cmd.Params)
	case game.CmdRemovePlayer:
		return gs.removePlayer(cmd.Params)
	case game.CmdAddCompany:
		return gs.addCompany(cmd.Params)
	case game.CmdAdjustCash:
		return gs.adjustCash(cmd.Params)
	case game.CmdBuyShares:
		return gs.buyShares(cmd.Params)
	case game.CmdSellShares:
		return gs.sellShares(cmd.Params)
	case game.CmdPayDividends:
		return gs.payDividends(cmd.Params)
	case game.CmdPayRevenue:
		return gs.payRevenue(cmd.Params)
	case game.CmdSetValue:
		return gs.setValue(cmd.Params)
	case game.CmdSetPar:
		return gs.setPar(cmd.Params)
	case game.CmdLoan:
		return gs.takeLoan(cmd.Params)
	case game.CmdRepay:
		return gs.repayLoan(cmd.Params)
	case game.CmdInterest:
		return gs.payInterest(cmd.Params)
	case game.CmdMarkRed:
		return gs.markCompanyRed(cmd.Params)
	case game.CmdLiquidate:
		return gs.liquidateCompany(cmd.Params)
	case game.CmdEndGame:
		return gs.endGame(cmd.Params)
	case game.CmdConvert:
		return gs.convertCompany(cmd.Params)
	case game.CmdMerge:
		return gs.mergeCompanies(cmd.Params)
	case game.CmdTransferShares:
		return gs.transferShares(cmd.Params)
	case game.CmdSetIncome:
		return gs.setIncome(cmd.Params)
	case game.CmdNextRound:
		return gs.nextRound(cmd.Params)
	case game.CmdSetBankSize:
		return gs.setBankSize(cmd.Params)
	case game.CmdSplitShares:
		return gs.splitShares(cmd.Params)
	case game.CmdSetSharesToBank:
		return gs.setSharesToBank(cmd.Params)
	case game.CmdShortShares:
		return gs.shortShares(cmd.Params)
	case game.CmdRemoveCompany:
		return gs.removeCompany(cmd.Params)
	case game.CmdTransferCash:
		return gs.transferCash(cmd.Params)
	case game.CmdSetRounding:
		return gs.setRounding(cmd.Params)
	case game.CmdToggleCredits:
		return gs.toggleCredits(cmd.Params)
	case game.CmdSetVariant:
		return gs.setVariant(cmd.Params)
	case game.CmdSetPhase:
		return gs.setPhase(cmd.Params)
	case game.CmdDraft:
		return gs.draftPick(cmd.Params)
	case game.CmdUndo:
		return gs.Undo()
	// Auction commands
	case game.CmdSetOrder:
		return gs.setOrder(cmd.Params)
	case game.CmdStartAuction:
		return gs.startAuction(cmd.Params)
	case game.CmdBuyPrivate:
		return gs.buyPrivate(cmd.Params)
	case game.CmdBidPrivate:
		return gs.bidPrivate(cmd.Params)
	case game.CmdPassAuction:
		return gs.passAuction(cmd.Params)
	case game.CmdResolveAuction:
		return gs.resolveAuction(cmd.Params)
	case game.CmdEndAuction:
		return gs.endAuction(cmd.Params)
	case game.CmdForceEndAuction:
		return gs.forceEndAuction(cmd.Params)
	default:
		return game.NewResult(false, "Unknown command", false)
	}
}

// assignPlayerColor assigns the first available color from the palette
// If all colors are used, cycles through the palette based on player count
func (gs *GameService) assignPlayerColor() string {
	// Build set of used colors
	usedColors := make(map[string]bool)
	for _, player := range gs.state.Players {
		if player.Color != "" {
			usedColors[player.Color] = true
		}
	}

	// Find first unused color
	for _, color := range entity.PlayerColorPalette {
		if !usedColors[color] {
			return color
		}
	}

	// All colors used - cycle through palette based on total player count
	playerCount := len(gs.state.Players)
	return entity.PlayerColorPalette[playerCount%len(entity.PlayerColorPalette)]
}

func (gs *GameService) addPlayer(params map[string]interface{}) *game.Result {
	name := strings.ToUpper(getString(params, "name"))
	cash := getInt(params, "cash")

	if name == "" {
		return game.NewResult(false, "Player name required", false)
	}

	if _, exists := gs.state.Players[name]; exists {
		return game.NewResult(false, fmt.Sprintf("Player %s already exists", name), false)
	}

	if _, exists := gs.state.Companies[name]; exists {
		return game.NewResult(false, fmt.Sprintf("%s is already a company", name), false)
	}

	if name == game.PoolOwner {
		return game.NewResult(false, "POOL is a reserved owner name", false)
	}

	// E1: once the game has started the roster is frozen (cert limits depend
	// on the player count).
	if gs.state.PlayerCount > 0 {
		return game.NewResult(false, fmt.Sprintf("Players are locked at %d (the game has started)", gs.state.PlayerCount), false)
	}

	player := entity.NewPlayer(name, cash)
	player.Color = gs.assignPlayerColor()
	gs.state.AddPlayer(player)

	return game.NewResult(true, fmt.Sprintf("Player %s created with $%d", name, cash), true)
}

func (gs *GameService) removePlayer(params map[string]interface{}) *game.Result {
	name := strings.ToUpper(getString(params, "name"))

	if _, exists := gs.state.Players[name]; !exists {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", name), false)
	}

	gs.state.RemovePlayer(name)

	// POOL move: shares leaving a player can change presidencies.
	var effects []string
	for companyName := range gs.state.Companies {
		effects = append(effects, gs.refreshCompanyHoldings(companyName)...)
	}

	res := game.NewResult(true, fmt.Sprintf("Player %s removed", name), true)
	if len(effects) > 0 {
		res.Message += " | " + strings.Join(effects, " | ")
		res.Effects = append(res.Effects, effects...)
	}
	return res
}

func (gs *GameService) addCompany(params map[string]interface{}) *game.Result {
	name := strings.ToUpper(getString(params, "name"))
	cash := getInt(params, "cash")
	shareSize := getInt(params, "shareSize")

	if shareSize <= 0 {
		shareSize = 10
	}

	if _, exists := gs.state.Companies[name]; exists {
		// Market variants: the company record was created by `par`.
		if gs.rules().Market.Active() {
			return gs.floatCompanyMarket(name, cash, shareSize)
		}
		return game.NewResult(false, fmt.Sprintf("Company %s already exists", name), false)
	}

	if gs.rules().Market.Active() {
		return game.NewResult(false, fmt.Sprintf("%s must set a par first (use: %s par <amount>)", name, name), false)
	}

	company := entity.NewCompany(name, cash, shareSize)
	gs.state.AssignVariantColor(company) // F1: canonical ticker colors
	gs.state.AddCompany(company)

	// F1: floating a company is a game action — the variant freezes here.
	lockEffects := gs.lockRoster()

	// Set treasury shares based on SharesToBank setting
	if !gs.state.SharesToBank {
		gs.state.AddShares(name, name, shareSize)
		res := game.NewResult(true, fmt.Sprintf("Company %s floated with $%d (%d shares to treasury)", name, cash, shareSize), true)
		res.Effects = append(res.Effects, lockEffects...)
		return res
	}

	res := game.NewResult(true, fmt.Sprintf("Company %s floated with $%d (%d shares to bank)", name, cash, shareSize), true)
	res.Effects = append(res.Effects, lockEffects...)
	return res
}

// floatCompanyMarket finalizes a market-variant float. The behavior is
// profile-driven:
//   - 1830 (full capitalization): the company must already have 60% sold; the
//     treasury receives shareSize × par in one go.
//   - 1846 (incremental, auto-float): the company floats when the president
//     certificate (20%) has been bought; the treasury only holds what was paid.
//   - 18USA (incremental, explicit): all shares go to the bank pool and buying
//     them `from <CO>` capitalizes the company at par.
func (gs *GameService) floatCompanyMarket(name string, cash, shareSize int) *game.Result {
	comp := gs.state.Companies[name]
	if comp.Status == game.CompanyStatusLiquidated {
		// A liquidated corporation can start over (E5): reset its state and
		// re-issue shares at the existing par.
		comp.Status = ""
		comp.Floated = false
		comp.Cash = 0
		comp.Loans = 0
		comp.InterestDue = 0
		comp.President = ""
		comp.Secure = false
	}
	if comp.Floated {
		return game.NewResult(false, fmt.Sprintf("%s is already floated", name), false)
	}
	if comp.MarketPos == game.NotOnMarket || comp.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("%s must set a par first (use: %s par <amount>)", name, name), false)
	}
	if cash != 0 {
		return game.NewResult(false, fmt.Sprintf("%s float: market variants are capitalized from share sales — no float cash", name), false)
	}
	if shareSize > 0 && shareSize != comp.ShareSize {
		comp.ShareSize = shareSize
	}
	gs.state.AssignVariantColor(comp) // F1: canonical ticker colors

	rules := gs.rules()
	switch rules.Float.Mode {
	case game.FloatFull:
		res := gs.floatFullCapitalization(comp)
		if res.Success {
			res.Effects = append(res.Effects, gs.lockRoster()...)
		}
		return res
	case game.FloatIncremental:
		if rules.Float.AutoFloatOnBuy {
			// 1846: already-floated state is handled above; reaching this
			// point means the president certificate has not been bought yet.
			threshold := floatThreshold(comp.ShareSize, rules.Float.Percent)
			return game.NewResult(false, fmt.Sprintf(
				"%s floats automatically when its president certificate is bought (%d of %d shares, %d%% held)",
				name, threshold, comp.ShareSize, rules.Float.Percent), false)
		}
	}

	// 18USA: all shares start in the bank pool (the IPO); buying them
	// `from <CO>` capitalizes the company at par.
	comp.Floated = true
	gs.state.AddShares(game.PoolOwner, name, comp.ShareSize)

	res := game.NewResult(true, fmt.Sprintf("%s floated at par $%d (%d shares in the pool, capitalized incrementally)", name, comp.Par, comp.ShareSize), true)
	res.Actor = name
	res.Effects = append(res.Effects, gs.lockRoster()...)
	return res
}

func (gs *GameService) adjustCash(params map[string]interface{}) *game.Result {
	entity := strings.ToUpper(getString(params, "entity"))
	amount := getInt(params, "amount")

	if player, exists := gs.state.Players[entity]; exists {
		player.AdjustCash(amount)
		return game.NewResult(true, fmt.Sprintf("%s cash $%d → $%d", entity, player.Cash-amount, player.Cash), true)
	}

	if company, exists := gs.state.Companies[entity]; exists {
		company.AdjustCash(amount)
		return game.NewResult(true, fmt.Sprintf("%s cash $%d → $%d", entity, company.Cash-amount, company.Cash), true)
	}

	return game.NewResult(false, fmt.Sprintf("Entity %s not found", entity), false)
}

func (gs *GameService) buyShares(params map[string]interface{}) *game.Result {
	buyer := strings.ToUpper(getString(params, "buyer"))
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")
	price := getInt(params, "price")
	source := strings.ToUpper(getString(params, "source")) // "BANK" or company name for treasury/IPO

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}

	// E1/F1: trading starts the game → freeze the roster, cert limit, variant.
	lockEffects := gs.lockRoster()

	// Check if buying from treasury when source is specified
	if source != "" && source != "BANK" && source != company {
		return game.NewResult(false, fmt.Sprintf("Can only buy %s shares from bank or %s treasury", company, company), false)
	}

	// Validate available shares based on source
	if source == company {
		// F2/F3: the IPO source is variant-specific (1830 escrow, 1846 company
		// treasury, 18USA bank pool, tracker company treasury).
		available := gs.ipoSharesHeld(company)
		if count > available {
			return game.NewResult(false, fmt.Sprintf("Only %d %s IPO/treasury share(s) available", available, company), false)
		}
	} else {
		// Buying from bank - check available shares
		available := gs.state.GetAvailableShares(company)
		if count > available {
			return game.NewResult(false, fmt.Sprintf("Only %d %s shares available", available, company), false)
		}
	}

	// Use company's current value if no price specified
	if price == 0 {
		price = comp.Value
	}

	totalCost := price * count
	buyerPlayer, buyerIsPlayer := gs.state.Players[buyer]
	buyerComp, buyerIsCompany := gs.state.Companies[buyer]
	if !buyerIsPlayer && !buyerIsCompany {
		// Validation hygiene: unresolvable buyer names no longer grant free shares.
		return game.NewResult(false, fmt.Sprintf("Buyer %s not found (must be an existing player or company)", buyer), false)
	}

	// F2: profile-driven certificate and ownership limits (18USA / 1830 /
	// 1846). 1830 o/b market cells exempt the buyer.
	if buyerIsPlayer {
		if msg := gs.checkPurchaseLimits(buyer, company, count); msg != "" {
			return game.NewResult(false, msg, false)
		}
	}

	if totalCost > 0 {
		if buyerIsPlayer {
			if buyerPlayer.Cash < totalCost {
				return game.NewResult(false, fmt.Sprintf("%s doesn't have enough cash", buyer), false)
			}
			buyerPlayer.AdjustCash(-totalCost)
		} else {
			if buyerComp.Cash < totalCost {
				return game.NewResult(false, fmt.Sprintf("%s doesn't have enough cash", buyer), false)
			}
			buyerComp.AdjustCash(-totalCost)
		}
	}

	// The purchase that reaches the float threshold is still a pre-float
	// purchase (1830 escrow), so capture the float state before it changes.
	floatedAtPurchase := comp.Floated

	gs.state.AddShares(buyer, company, count)

	// Presidency: the first qualifying buyer takes a vacant seat.
	presEffects := gs.assignPresident(company, buyer)
	presEffects = append(presEffects, gs.refreshCompanyHoldings(company)...)

	// F2/F3: auto-float on the purchase that reaches the float percentage.
	floatEffects := gs.maybeAutoFloat(company)

	rules := gs.rules()
	var res *game.Result
	switch {
	case source == company && rules.Market.Type == game.MarketGrid:
		// Grid variants (1830, 1889): shares come from the IPO escrow at par. Before the float the
		// payments accumulate in escrow; after the float they go straight to
		// the company treasury at the market price.
		gs.state.AddShares(game.IPOOwner, company, -count)
		switch {
		case floatedAtPurchase:
			comp.AdjustCash(totalCost)
			res = game.NewResult(true, fmt.Sprintf("%s buys %d %s from the IPO @ $%d (%s treasury +$%d)", buyer, count, company, price, company, totalCost), true)
		case !comp.Floated:
			credit := totalCost
			if comp.Par > 0 {
				credit = comp.Par * count
			}
			comp.Escrow += credit
			res = game.NewResult(true, fmt.Sprintf("%s buys %d %s from the IPO @ $%d (%s escrow +$%d, released at float)", buyer, count, company, price, company, credit), true)
		default:
			// This purchase triggered the float: the payment is subsumed by
			// the 10×par treasury credited at the float.
			res = game.NewResult(true, fmt.Sprintf("%s buys %d %s from the IPO @ $%d and floats %s (full capitalization)", buyer, count, company, price, company), true)
		}

	case source == company && rules.Market.Layout == "1846-row-31":
		// 1846: shares come from the company at par; the money goes to the
		// company (incremental capitalization).
		gs.state.AddShares(company, company, -count)
		credit := totalCost
		if comp.Par > 0 {
			credit = comp.Par * count
		}
		comp.AdjustCash(credit)
		res = game.NewResult(true, fmt.Sprintf("%s buys %d %s from %s @ $%d (%s capitalized $%d)", buyer, count, company, company, price, company, credit), true)

	case source == company && rules.Market.Active():
		// 18USA: IPO shares sit in the bank pool; buying them capitalizes
		// the company at par (incremental capitalization).
		gs.state.AddShares(game.PoolOwner, company, -count)
		credit := totalCost
		if comp.Par > 0 {
			credit = comp.Par * count
		}
		comp.AdjustCash(credit)
		res = game.NewResult(true, fmt.Sprintf("%s buys %d %s from IPO @ $%d (%s capitalized $%d)", buyer, count, company, price, company, credit), true)

	case source == company:
		// Remove shares from company treasury and credit company with the payment
		gs.state.AddShares(company, company, -count)
		comp.AdjustCash(totalCost)
		res = game.NewResult(true, fmt.Sprintf("%s buys %d %s from treasury @ $%d", buyer, count, company, price), true)

	default:
		// Buying from the bank: pooled shares (if any) are the source records.
		if fromPool := min(gs.state.GetPoolShares(company), count); fromPool > 0 {
			gs.state.AddShares(game.PoolOwner, company, -fromPool)
		}
		res = game.NewResult(true, fmt.Sprintf("%s buys %d %s @ $%d", buyer, count, company, price), true)
	}

	res.Actor = buyer
	res.Effects = append(res.Effects, lockEffects...)
	res.Effects = append(res.Effects, presEffects...)
	res.Effects = append(res.Effects, floatEffects...)
	if len(floatEffects) > 0 {
		res.Message += " | " + strings.Join(floatEffects, " | ")
	}
	return res
}

func (gs *GameService) sellShares(params map[string]interface{}) *game.Result {
	seller := strings.ToUpper(getString(params, "seller"))
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")
	price := getInt(params, "price")

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}

	// Use company's current value if no price specified
	if price == 0 {
		price = comp.Value
	}

	// U1: 2-share corporation shares are unsellable.
	if comp.ShareSize == 2 {
		return game.NewResult(false, fmt.Sprintf("%s is a 2-share corporation — its shares are unsellable (convert or merge instead)", company), false)
	}

	owned := gs.state.GetSharesHeld(seller, company)
	if owned < count {
		return game.NewResult(false, fmt.Sprintf("%s only has %d %s shares", seller, owned, company), false)
	}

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

	// Market variants: sold shares land in the bank pool (they remain
	// buyable from the bank and drive the end-of-SR price drop).
	if gs.rules().Market.Active() {
		gs.state.AddShares(game.PoolOwner, company, count)
		// Remember the sale for the per-SR restrictions.
		gs.state.SaleBundles[saleKey(seller, company)] = gs.roundToken()
	}

	// Presidency can change hands when the president drops below the
	// variant's security threshold (18USA 60%, 1830/1846 strict majority).
	holdEffects := gs.refreshCompanyHoldings(company)

	res := game.NewResult(true, fmt.Sprintf("%s sells %d %s @ $%d", seller, count, company, price), true)
	res.Actor = seller
	// F2/F3: sale-driven price movement (1830 per share, 1846 president block).
	gs.applySaleMarketMovement(comp, count, sellerWasPresident, res)
	if len(holdEffects) > 0 {
		res.Message += " | " + strings.Join(holdEffects, " | ")
		res.Effects = append(res.Effects, holdEffects...)
	}
	return res
}

func (gs *GameService) payDividends(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	totalAmount := getInt(params, "amount")
	isHalf := getBool(params, "isHalf")

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}

	var details []string
	var perShare int

	// Half dividends are split per the variant (1846 has its own retained
	// formula) or the stored rounding method for the other variants.
	companyShare, shareAmount := gs.splitHalfDividend(totalAmount)

	// Deduct total dividend amount from company
	comp.AdjustCash(-totalAmount)

	if isHalf {
		comp.AdjustCash(companyShare)
		perShare = shareAmount / comp.ShareSize
		details = append(details, fmt.Sprintf("%s keeps $%d", company, companyShare))
		details = append(details, gs.distributeDividends(company, shareAmount)...)
		res := game.NewResult(true, fmt.Sprintf("%s pays half dividends ($%d): %s", company, totalAmount, joinDetails(details)), true)
		res.Effects = details
		return res
	}

	perShare = totalAmount / comp.ShareSize
	details = gs.distributeDividends(company, totalAmount)
	res := game.NewResult(true, fmt.Sprintf("%s pays full dividends ($%d @ $%d/share): %s", company, totalAmount, perShare, joinDetails(details)), true)
	res.Effects = details
	return res
}

// splitHalf splits a half-dividend per the stored rounding method.
// 1817-style ("1837"/"up"): rounded UP to shareholders, DOWN to treasury.
// default: rounded DOWN to shareholders.
func splitHalf(amount int, method game.RoundingMethod) (shareholders, company int) {
	half := amount / 2
	if method == game.Rounding1837 || method == game.RoundingUp {
		return amount - half, half
	}
	return half, amount - half
}

func (gs *GameService) payRevenue(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	amount := getInt(params, "amount")
	decision := getString(params, "decision")

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}

	// Store last revenue for frontend display
	comp.LastRevenue = amount

	// 18USA: the company counts as operated once it has run an operating turn.
	comp.Operated = true

	var details []string

	switch decision {
	case "keep":
		// Company keeps all revenue, no distribution (withheld → 1 left)
		comp.AdjustCash(amount)
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (kept)", company, amount), true)
		gs.applyDividendMovement(comp, 0, res)
		return res

	case "dividend", "div", "d":
		// Full dividend - company receives revenue, then all is distributed to shareholders
		comp.AdjustCash(amount) // Company earns revenue
		perShare := amount / comp.ShareSize
		comp.AdjustCash(-amount) // Company pays out as dividend
		details = gs.distributeDividends(company, amount)
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (dividend $%d/share): %s", company, amount, perShare, joinDetails(details)), true)
		res.Effects = details
		gs.applyDividendMovement(comp, amount, res)
		return res

	case "half", "halfdividend", "halfdiv":
		// Half dividend - split per the variant, rest distributed
		companyShare, shareAmount := gs.splitHalfDividend(amount)
		comp.AdjustCash(companyShare)
		details = append(details, fmt.Sprintf("%s keeps $%d", company, companyShare))
		details = append(details, gs.distributeDividends(company, shareAmount)...)
		res := game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (half dividend): %s", company, amount, joinDetails(details)), true)
		res.Effects = details
		gs.applyDividendMovement(comp, shareAmount, res)
		return res

	default:
		return game.NewResult(false, fmt.Sprintf("Unknown revenue decision: %s (use keep, dividend, or half)", decision), false)
	}
}

// splitHalfDividend splits a half dividend per the variant: 1846 retains
// floor(revenue/2 / 10) × 10; all other variants use the stored rounding method.
func (gs *GameService) splitHalfDividend(amount int) (companyShare, shareAmount int) {
	if gs.rules().Market.DividendRule == game.DividendRule1846Tiers {
		return game.HalfDividend1846(amount)
	}
	return splitHalf(amount, gs.state.RoundingMethod)
}

// applyDividendMovement moves a market-active company's share price after a
// dividend decision and appends the movement to the result. The movement comes
// from the profile (18USA tiers, 1830 pay/withhold, 1846 five-tier table).
func (gs *GameService) applyDividendMovement(comp *entity.Company, payout int, res *game.Result) {
	rules := gs.rules()
	ops := rules.Ops()
	if !ops.Valid() || comp.MarketPos == game.NotOnMarket {
		return
	}
	price := comp.Value
	if rules.Market.DividendRule == game.DividendRuleUSATiers && game.MarketCellAt(comp.MarketPos).Acquisition {
		price = game.AcquisitionPrice
	}
	newPos := rules.DividendPosition(comp.MarketPos, payout, price)
	if newPos == comp.MarketPos {
		return
	}
	oldValue := comp.Value
	gs.setMarketPos(comp, newPos)
	comp.Value = ops.Price(newPos)
	line := fmt.Sprintf("%s price $%d → $%d", comp.Name, oldValue, comp.Value)
	res.Message += " | " + line
	res.Effects = append(res.Effects, line)
}

func (gs *GameService) distributeDividends(company string, totalAmount int) []string {
	comp := gs.state.Companies[company]
	perShare := totalAmount / comp.ShareSize
	var details []string

	for _, share := range gs.state.Shares {
		if share.Company == company && share.Count > 0 {
			// Treasury shares do not receive a payout (the company keeps
			// their cut) — removes the treasury double-dip.
			if share.Owner == company {
				continue
			}
			payment := perShare * share.Count
			if line, ok := gs.payoutOwner(share.Owner, payment); ok {
				details = append(details, line)
			}
		}
	}

	// Short positions pay the per-share amount out of the shorter's pocket
	// (the direction is the reverse of holding).
	for _, sh := range gs.state.Shorts {
		if sh.Company == company && sh.Count > 0 {
			payment := -perShare * sh.Count
			if line, ok := gs.payoutOwner(sh.Owner, payment); ok {
				details = append(details, line)
			}
		}
	}
	return details
}

// payoutOwner applies a dividend payment to a player or company and returns
// a human-readable effect line.
func (gs *GameService) payoutOwner(owner string, payment int) (string, bool) {
	if player, exists := gs.state.Players[owner]; exists {
		player.AdjustCash(payment)
		return formatPayment(owner, payment), true
	}
	if ownerComp, exists := gs.state.Companies[owner]; exists {
		ownerComp.AdjustCash(payment)
		return formatPayment(owner, payment), true
	}
	return "", false
}

func formatPayment(owner string, payment int) string {
	if payment >= 0 {
		return fmt.Sprintf("%s +$%d", owner, payment)
	}
	return fmt.Sprintf("%s -$%d", owner, -payment)
}

func joinDetails(details []string) string {
	if len(details) == 0 {
		return "no shareholders"
	}
	return strings.Join(details, ", ")
}

func (gs *GameService) setValue(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	value := getInt(params, "value")

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}

	// When the market is active the price is derived from the market position.
	if gs.rules().Market.Active() && comp.MarketPos != game.NotOnMarket {
		return game.NewResult(false, fmt.Sprintf("%s is on the stock market — its value is derived from the market position (use dividends, par, or pool sales to move it)", company), false)
	}

	comp.SetValue(value)
	return game.NewResult(true, fmt.Sprintf("%s value set to $%d", company, value), true)
}

// setPar sets a company's IPO par price on a market variant.
//
// 18USA snaps the requested price DOWN to the nearest par-able cell (max $200);
// 1830 and 1846 have a discrete par menu and reject other prices.
func (gs *GameService) setPar(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	amount := getInt(params, "amount")

	rules := gs.rules()
	ops := rules.Ops()
	if !ops.Valid() {
		return game.NewResult(false, "par is only available in market variants (18USA, 1830, 1846)", false)
	}

	minPar := rules.Market.MinPar
	if minPar <= 0 {
		minPar = game.MinParPrice
	}
	if amount < minPar {
		return game.NewResult(false, fmt.Sprintf("Par must be at least $%d", minPar), false)
	}

	// Optional par-issuer: the player opening the IPO becomes president.
	president := strings.ToUpper(getString(params, "president"))
	if president != "" {
		if _, ok := gs.state.Players[president]; !ok {
			return game.NewResult(false, fmt.Sprintf("Player %s not found", president), false)
		}
	}

	idx, par, ok := ops.SnapPar(amount)
	if !ok {
		return game.NewResult(false, fmt.Sprintf("%s par must be one of %s", rules.Variant,
			formatParMenu(rules.Market.ParPrices)), false)
	}

	// 1889: opening a corporation means buying the 20% president certificate
	// for 2 × par, so the par menu is filtered by the issuer's cash.
	if mult := rules.Market.PresidentCertParMultiplier; mult > 0 && president != "" {
		if issuer := gs.state.Players[president]; issuer != nil && issuer.Cash < mult*par {
			return game.NewResult(false, fmt.Sprintf(
				"%s needs $%d to open %s at par $%d (president certificate = %d × par)",
				president, mult*par, company, par, mult), false)
		}
	}

	// F1: setting a par is a game action — freeze the variant (the roster lock
	// stays tied to trading so the roster can still be completed).
	gs.state.LockVariant()

	comp, exists := gs.state.Companies[company]
	if !exists {
		// Paring a not-yet-floated company creates its record (floated later)
		// and issues its initial shares to the variant's IPO source.
		shareSize := rules.Presets.DefaultShareSize
		if shareSize <= 0 {
			shareSize = 10
		}
		comp = entity.NewCompany(company, 0, shareSize)
		gs.state.AddCompany(comp)
		gs.state.IssueInitialShares(comp)
	}
	gs.setMarketPos(comp, idx)
	comp.Par = par
	comp.Value = par
	gs.state.AssignVariantColor(comp) // F1: canonical ticker colors

	if president != "" {
		comp.President = president
	}

	res := game.NewResult(true, fmt.Sprintf("%s par set to $%d (market position %d)", company, par, idx), true)
	res.Actor = company
	if president != "" {
		res.Effects = append(res.Effects, fmt.Sprintf("%s becomes president of %s", president, company))
	}
	return res
}

// formatParMenu renders the legal par values of a discrete par menu.
func formatParMenu(prices []int) string {
	if len(prices) == 0 {
		return "the market par cells"
	}
	parts := make([]string, 0, len(prices))
	for _, price := range prices {
		parts = append(parts, fmt.Sprintf("$%d", price))
	}
	return strings.Join(parts, ", ")
}

// takeLoan issues loans to a corporation (18USA): $100 each, capped by the
// share count and the shared pool; each loan moves the price 2 left.
func (gs *GameService) takeLoan(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")

	if !gs.rules().LoansEnabled {
		return game.NewResult(false, "Loans are only available in 18USA", false)
	}

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if count <= 0 {
		return game.NewResult(false, "Loan count must be positive", false)
	}

	maxLoans := gs.state.MaxLoansFor(company)
	if comp.Loans+count > maxLoans {
		return game.NewResult(false, fmt.Sprintf("%s can hold at most %d loans (has %d, share size %d)",
			company, maxLoans, comp.Loans, comp.ShareSize), false)
	}

	remaining := gs.state.LoanPoolSize() - gs.state.LoansTaken
	if count > remaining {
		return game.NewResult(false, fmt.Sprintf("The loan pool has only %d %d loan(s) left",
			remaining, remaining), false)
	}

	comp.Loans += count
	gs.state.LoansTaken += count
	comp.AdjustCash(game.LoanValue * count)

	res := game.NewResult(true, fmt.Sprintf("%s takes %d loan(s) (+$%d), %d loan(s) out of the pool (%d left)",
		company, count, game.LoanValue*count, gs.state.LoansTaken, gs.state.LoanPoolSize()-gs.state.LoansTaken), true)
	res.Actor = company
	if line, moved := gs.moveMarketPrice(comp, -2*count); moved {
		res.Message += " | " + line
		res.Effects = append(res.Effects, line)
	}
	return res
}

// repayLoan repays loans: cash out, pool returned, price 2 right per loan.
func (gs *GameService) repayLoan(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")

	if !gs.rules().LoansEnabled {
		return game.NewResult(false, "Loans are only available in 18USA", false)
	}

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if count <= 0 {
		return game.NewResult(false, "Repayment count must be positive", false)
	}
	if count > comp.Loans {
		return game.NewResult(false, fmt.Sprintf("%s has only %d loan(s) to repay", company, comp.Loans), false)
	}
	cost := game.LoanValue * count
	if comp.Cash < cost {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d to repay %d loan(s) (has $%d)", company, cost, count, comp.Cash), false)
	}

	comp.AdjustCash(-cost)
	comp.Loans -= count
	gs.state.LoansTaken -= count

	res := game.NewResult(true, fmt.Sprintf("%s repays %d loan(s) (-$%d), %d loan(s) remain in the pool",
		company, count, cost, gs.state.LoansTaken), true)
	res.Actor = company
	if line, moved := gs.moveMarketPrice(comp, 2*count); moved {
		res.Message += " | " + line
		res.Effects = append(res.Effects, line)
	}
	return res
}

// payInterest settles the interest due for the current OR. If the company
// cannot cover it the corporation is flagged RED (E5) and nothing is paid.
func (gs *GameService) payInterest(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))

	if !gs.rules().LoansEnabled {
		return game.NewResult(false, "Interest is only charged in 18USA", false)
	}

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.InterestDue <= 0 {
		return game.NewResult(false, fmt.Sprintf("%s has no interest due", company), false)
	}

	due := comp.InterestDue
	if comp.Cash < due {
		comp.Status = game.CompanyStatusRed
		res := game.NewResult(true, fmt.Sprintf("%s cannot pay $%d interest (has $%d) — marked RED", company, due, comp.Cash), true)
		res.Actor = company
		res.Effects = []string{fmt.Sprintf("%s status RED (unpaid interest $%d)", company, due)}
		return res
	}

	comp.AdjustCash(-due)
	comp.InterestDue = 0
	res := game.NewResult(true, fmt.Sprintf("%s pays $%d interest", company, due), true)
	res.Actor = company
	return res
}

// refreshInterest recomputes the $5-step rate from the pool draw-down and sets
// each indebted company's interest due for the OR that is starting.
func (gs *GameService) refreshInterest() []string {
	gs.state.InterestRate = game.LoanInterestRate(gs.state.LoansTaken, gs.state.PlayerCountForLimit())

	names := make([]string, 0, len(gs.state.Companies))
	for name := range gs.state.Companies {
		names = append(names, name)
	}
	sort.Strings(names)

	var effects []string
	for _, name := range names {
		comp := gs.state.Companies[name]
		if comp.Loans > 0 {
			comp.InterestDue = gs.state.InterestRate * comp.Loans
			effects = append(effects, fmt.Sprintf("%s owes $%d interest (%d loan(s) @ $%d)",
				name, comp.InterestDue, comp.Loans, gs.state.InterestRate))
			continue
		}
		comp.InterestDue = 0
	}
	return effects
}

// moveMarketPrice moves a company's market position and returns a log line.
func (gs *GameService) moveMarketPrice(comp *entity.Company, spaces int) (string, bool) {
	ops := gs.rules().Ops()
	if !ops.Valid() || comp.MarketPos == game.NotOnMarket || spaces == 0 {
		return "", false
	}
	old := comp.Value
	if spaces > 0 {
		gs.setMarketPos(comp, ops.Right(comp.MarketPos, spaces))
	} else {
		gs.setMarketPos(comp, ops.Left(comp.MarketPos, -spaces))
	}
	comp.Value = ops.Price(comp.MarketPos)
	if comp.Value == old {
		return "", false
	}
	return fmt.Sprintf("%s price $%d → $%d", comp.Name, old, comp.Value), true
}

// markCompanyRed flags a corporation for liquidation (E5).
//
// Trigger gaps (documented): the tracker has no trains and no station markers,
// so the automatic 18USA triggers (trainless at end of turn, missing mandatory
// markers) cannot fire. RED therefore comes from unpaid interest or from this
// manual command after the user runs the end-of-SR checks.
func (gs *GameService) markCompanyRed(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))

	if !gs.rules().LiquidationEnabled {
		return game.NewResult(false, "Liquidation status is only available in 18USA", false)
	}

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is already liquidated", company), false)
	}

	comp.Status = game.CompanyStatusRed
	res := game.NewResult(true, fmt.Sprintf("%s marked RED (liquidation pending)", company), true)
	res.Actor = company
	res.Effects = []string{fmt.Sprintf("%s status RED", company)}
	return res
}

// liquidateCompany resolves a corporation's liquidation (E5, tracker MVP):
// sell its holdings, repay its loans, distribute any surplus per share, or make
// the president cover the deficit — force-selling their shares and finally
// declaring bankruptcy if the money cannot be found.
func (gs *GameService) liquidateCompany(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))

	if !gs.rules().LiquidationEnabled {
		return game.NewResult(false, "Liquidation is only available in 18USA", false)
	}

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is already liquidated", company), false)
	}

	var effects []string

	// 1. Sell the company's holdings in other corporations at market price.
	type holding struct {
		company string
		count   int
	}
	var holdings []holding
	for _, share := range gs.state.Shares {
		if share.Owner == company && share.Count > 0 && share.Company != company {
			holdings = append(holdings, holding{share.Company, share.Count})
		}
	}
	for _, h := range holdings {
		price := 0
		if other, ok := gs.state.Companies[h.company]; ok {
			price = other.Value
		}
		gs.state.AddShares(company, h.company, -h.count)
		gs.state.AddShares(game.PoolOwner, h.company, h.count)
		comp.AdjustCash(price * h.count)
		effects = append(effects, fmt.Sprintf("%s sells %d %s @ $%d", company, h.count, h.company, price))
	}

	// 2. Treasury shares are worthless on liquidation.
	if treasury := gs.state.GetSharesHeld(company, company); treasury > 0 {
		gs.state.AddShares(company, company, -treasury)
		effects = append(effects, fmt.Sprintf("%s returns %d treasury share(s)", company, treasury))
	}

	// 3. Outstanding loans are the liquidation obligation.
	loans := comp.Loans
	obligations := loans * game.LoanValue
	surplus := comp.Cash - obligations
	comp.Cash = 0
	comp.Loans = 0
	comp.InterestDue = 0
	gs.state.LoansTaken -= loans
	if gs.state.LoansTaken < 0 {
		gs.state.LoansTaken = 0
	}
	if loans > 0 {
		effects = append(effects, fmt.Sprintf("%s repays %d loan(s) ($%d)", company, loans, obligations))
	}

	if surplus >= 0 {
		effects = append(effects, gs.distributeLiquidationSurplus(company, comp.ShareSize, surplus)...)
	} else {
		effects = append(effects, gs.coverLiquidationDeficit(company, -surplus)...)
	}

	// 4. Clear the corporation and keep it for display.
	gs.state.ClearCompanyShares(company)
	comp.Status = game.CompanyStatusLiquidated
	comp.Floated = false
	comp.Cash = 0
	comp.President = ""
	comp.Secure = false

	msg := fmt.Sprintf("%s liquidated", company)
	if len(effects) > 0 {
		msg += ": " + strings.Join(effects, "; ")
	}
	res := game.NewResult(true, msg, true)
	res.Actor = company
	res.Effects = effects

	if line, endEffects := gs.checkBankruptcyEnd(); line != "" {
		res.Message += " | " + line
		res.Effects = append(res.Effects, endEffects...)
	}
	return res
}

// distributeLiquidationSurplus splits a positive liquidation surplus per share
// to the shareholders. POOL (unowned) and treasury shares receive nothing; an
// indivisible remainder is dropped (tracker approximation).
func (gs *GameService) distributeLiquidationSurplus(company string, shareSize, surplus int) []string {
	if surplus <= 0 || shareSize <= 0 {
		return nil
	}
	perShare := surplus / shareSize
	if perShare == 0 {
		return []string{fmt.Sprintf("surplus $%d (%s) is too small to distribute", surplus, company)}
	}

	var effects []string
	for _, share := range gs.state.Shares {
		if share.Company != company || share.Count <= 0 {
			continue
		}
		if share.Owner == company || share.Owner == game.PoolOwner {
			continue
		}
		payment := perShare * share.Count
		if player, ok := gs.state.Players[share.Owner]; ok {
			player.AdjustCash(payment)
			effects = append(effects, fmt.Sprintf("%s +$%d liquidation surplus", player.Name, payment))
			continue
		}
		if ownerComp, ok := gs.state.Companies[share.Owner]; ok {
			ownerComp.AdjustCash(payment)
			effects = append(effects, fmt.Sprintf("%s +$%d liquidation surplus", ownerComp.Name, payment))
		}
	}
	return effects
}

// coverLiquidationDeficit makes the president pay the shortfall personally:
// cash first, then forced share sales, then bankruptcy.
func (gs *GameService) coverLiquidationDeficit(company string, deficit int) []string {
	var effects []string

	president := gs.presidentFor(company)
	if president == "" {
		return []string{fmt.Sprintf("deficit $%d could not be covered (no president or shareholders)", deficit)}
	}

	player := gs.state.Players[president]
	player.AdjustCash(-deficit)
	effects = append(effects, fmt.Sprintf("%s covers $%d deficit", president, deficit))

	if player.Cash < 0 {
		effects = append(effects, gs.forceSellHoldings(player)...)
	}
	if player.Cash < 0 {
		effects = append(effects, gs.bankruptPlayer(player)...)
	}
	return effects
}

// presidentFor returns the corporation's president, falling back to the
// largest player holder when the seat is vacant.
func (gs *GameService) presidentFor(company string) string {
	if comp, ok := gs.state.Companies[company]; ok && comp.President != "" {
		return comp.President
	}
	best, bestCount := "", 0
	for _, share := range gs.state.Shares {
		if share.Company != company || share.Count <= 0 {
			continue
		}
		if _, isPlayer := gs.state.Players[share.Owner]; !isPlayer {
			continue
		}
		if share.Count > bestCount {
			best, bestCount = share.Owner, share.Count
		}
	}
	return best
}

// forceSellHoldings sells the player's shares one at a time at the current
// market price until their negative balance is covered (or nothing is left).
func (gs *GameService) forceSellHoldings(player *entity.Player) []string {
	var effects []string

	for player.Cash < 0 {
		bestCompany, bestValue := "", 0
		for _, share := range gs.state.Shares {
			if share.Owner != player.Name || share.Count <= 0 || share.Company == player.Name {
				continue
			}
			other := gs.state.Companies[share.Company]
			if other == nil || other.Value <= 0 {
				continue
			}
			if other.Value > bestValue {
				bestCompany, bestValue = share.Company, other.Value
			}
		}
		if bestCompany == "" {
			break
		}

		gs.state.AddShares(player.Name, bestCompany, -1)
		gs.state.AddShares(game.PoolOwner, bestCompany, 1)
		player.AdjustCash(bestValue)
		effects = append(effects, fmt.Sprintf("%s forced sale: 1 %s @ $%d", player.Name, bestCompany, bestValue))
		effects = append(effects, gs.refreshCompanyHoldings(bestCompany)...)
	}
	return effects
}

// bankruptPlayer writes off a player's remaining position: shares move to the
// POOL, shorts are cancelled (no cover obligation), and the player drops out
// of the turn order.
func (gs *GameService) bankruptPlayer(player *entity.Player) []string {
	player.Cash = 0
	player.Bankrupt = true
	effects := []string{fmt.Sprintf("%s is bankrupt", player.Name)}

	counts := make(map[string]int)
	for _, share := range gs.state.Shares {
		if share.Owner == player.Name && share.Count > 0 {
			counts[share.Company] += share.Count
		}
	}
	for company, count := range counts {
		gs.state.AddShares(player.Name, company, -count)
		gs.state.AddShares(game.PoolOwner, company, count)
	}

	keptShorts := make([]entity.Share, 0, len(gs.state.Shorts))
	for _, short := range gs.state.Shorts {
		if short.Owner != player.Name {
			keptShorts = append(keptShorts, short)
		}
	}
	gs.state.Shorts = keptShorts

	newOrder := make([]string, 0, len(gs.state.TurnOrder))
	for _, name := range gs.state.TurnOrder {
		if name != player.Name {
			newOrder = append(newOrder, name)
		}
	}
	gs.state.TurnOrder = newOrder

	names := make([]string, 0, len(gs.state.Companies))
	for name := range gs.state.Companies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		effects = append(effects, gs.refreshCompanyHoldings(name)...)
	}
	return effects
}

// checkBankruptcyEnd ends the game when only one solvent player is left.
func (gs *GameService) checkBankruptcyEnd() (string, []string) {
	if gs.state.GameOver {
		return "", nil
	}
	active := 0
	for _, player := range gs.state.Players {
		if !player.Bankrupt {
			active++
		}
	}
	if active <= 1 && len(gs.state.Players) > 1 {
		return gs.finishGame("all but one player bankrupt")
	}
	return "", nil
}

// computeScores returns each player's net worth: cash + share value − short
// liability + private face value. Company-held assets count for nothing (they
// belong to the corporation, not to a player).
func (gs *GameService) computeScores() map[string]int {
	scores := make(map[string]int, len(gs.state.Players))

	for name, player := range gs.state.Players {
		worth := player.Cash
		for _, share := range gs.state.Shares {
			if share.Owner != name || share.Count <= 0 {
				continue
			}
			if comp, ok := gs.state.Companies[share.Company]; ok {
				worth += share.Count * comp.Value
			}
		}
		for _, short := range gs.state.Shorts {
			if short.Owner != name || short.Count <= 0 {
				continue
			}
			if comp, ok := gs.state.Companies[short.Company]; ok {
				worth -= short.Count * comp.Value
			}
		}
		if gs.state.Auction != nil {
			for _, private := range gs.state.Auction.Companies {
				if private.Owner == name {
					worth += private.FaceValue
				}
			}
		}
		scores[name] = worth
	}
	return scores
}

// endGame ends the game on command and freezes the command set (E6). The
// automatic 8-train trigger is out of scope: the tracker has no trains.
func (gs *GameService) endGame(params map[string]interface{}) *game.Result {
	if gs.state.GameOver {
		return game.NewResult(false, "The game is already over", false)
	}

	line, effects := gs.finishGame("end_game")
	res := game.NewResult(true, line, true)
	res.Effects = effects
	return res
}

// finishGame freezes the game, computes final scores and reports the winner.
func (gs *GameService) finishGame(reason string) (string, []string) {
	gs.state.GameOver = true
	gs.state.FinalScores = gs.computeScores()

	names := make([]string, 0, len(gs.state.FinalScores))
	for name := range gs.state.FinalScores {
		names = append(names, name)
	}
	sort.Strings(names)

	winner, best := "", 0
	var effects []string
	for _, name := range names {
		score := gs.state.FinalScores[name]
		effects = append(effects, fmt.Sprintf("%s: $%d", name, score))
		if winner == "" || score > best {
			winner, best = name, score
		}
	}

	line := fmt.Sprintf("Game over (%s)", reason)
	if winner != "" {
		line += fmt.Sprintf(" — winner %s with $%d", winner, best)
	}
	return line, effects
}

// reorderForOperatingOrder sets the M&A acting order to the operating order:
// descending by the value of the corporation each player presides over; ties
// keep the previous order.
//
// Simplification (documented): the tracker has no float-order metadata, so the
// previous turn order breaks ties instead of a true float order.
func (gs *GameService) reorderForOperatingOrder() []string {
	base := make([]string, 0, len(gs.state.Players))
	seen := make(map[string]bool, len(gs.state.Players))
	for _, name := range gs.state.TurnOrder {
		if _, ok := gs.state.Players[name]; ok && !seen[name] {
			base = append(base, name)
			seen[name] = true
		}
	}
	missing := make([]string, 0)
	for name := range gs.state.Players {
		if !seen[name] {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	base = append(base, missing...)

	operatingValue := func(player string) int {
		best := 0
		for _, comp := range gs.state.Companies {
			if comp.President == player && comp.Value > best {
				best = comp.Value
			}
		}
		return best
	}

	sort.SliceStable(base, func(i, j int) bool {
		return operatingValue(base[i]) > operatingValue(base[j])
	})

	gs.state.TurnOrder = base
	if len(base) > 0 && gs.state.PriorityDeal == "" {
		gs.state.PriorityDeal = base[0]
	}
	if len(base) == 0 {
		return nil
	}
	return []string{fmt.Sprintf("M&A acting order: %s", strings.Join(base, " → "))}
}

func (gs *GameService) setIncome(params map[string]interface{}) *game.Result {
	entity := strings.ToUpper(getString(params, "entity"))
	income := getInt(params, "income")

	if player, exists := gs.state.Players[entity]; exists {
		player.SetIncome(income)
		return game.NewResult(true, fmt.Sprintf("%s income set to $%d", entity, income), true)
	}

	if company, exists := gs.state.Companies[entity]; exists {
		company.SetIncome(income)
		return game.NewResult(true, fmt.Sprintf("%s income set to $%d", entity, income), true)
	}

	return game.NewResult(false, fmt.Sprintf("Entity %s not found", entity), false)
}

func (gs *GameService) nextRound(params map[string]interface{}) *game.Result {
	roundType := game.RoundType(strings.ToUpper(getString(params, "round")))

	// Phase G: an `e` market cell ends the game at the end of the current OR
	// set for `current_or`-style variants.
	if gs.state.EndgameTriggered && gs.rules().EndgameTiming == "current_or" {
		line, effects := gs.finishGame("endgame market cell")
		res := game.NewResult(true, line, true)
		res.Effects = effects
		return res
	}

	lockEffects := gs.lockRoster()

	switch roundType {
	case game.RoundOR:
		// OR transition: pay player + company income exactly once per transition.
		// OR→OR advances the OR counter; SR→OR starts the round's first OR (already 1).
		incomeDetails := gs.payIncome()

		if gs.state.Round == game.RoundOR {
			gs.state.ORNumber++
		}
		gs.state.Round = game.RoundOR

		// E4: interest is charged at the start of each OR.
		var interestEffects []string
		if gs.rules().LoansEnabled {
			interestEffects = gs.refreshInterest()
		}

		msg := fmt.Sprintf("Next OR %d", gs.state.ORNumber)
		res := game.NewResult(true, msg, true)
		res.Effects = append(res.Effects, lockEffects...)
		if incomeDetails != "" {
			msg += " | Income: " + incomeDetails
			res = game.NewResult(true, msg, true)
			res.Effects = append(res.Effects, lockEffects...)
			res.Effects = append(res.Effects, strings.Split(incomeDetails, ", ")...)
		}
		if len(interestEffects) > 0 {
			res.Message += " | " + strings.Join(interestEffects, "; ")
			res.Effects = append(res.Effects, interestEffects...)
		}
		return res

	case game.RoundSR:
		// SR transition: advance the stock round counter, reset OR counter.
		// No income is paid on a stock round transition.
		gs.state.Round = game.RoundSR
		gs.state.RoundNumber++
		gs.state.ORNumber = 1

		msg := fmt.Sprintf("Next SR %d", gs.state.RoundNumber)
		res := game.NewResult(true, msg, true)
		res.Effects = append(res.Effects, lockEffects...)

		// F2/F3: profile-driven end-of-SR market adjustments.
		if rules := gs.rules(); rules.Market.Active() &&
			(rules.Market.PoolDropsAtSREnd || rules.Market.EndOfSRSoldOutSpaces != 0) {
			effects := gs.endOfStockRound()
			if len(effects) > 0 {
				res.Effects = effects
				res.Message += " | " + strings.Join(effects, "; ")
			}
		}
		return res

	case game.RoundMA:
		// M&A round (18USA): conversions, mergers and friendly sales. The
		// round/or counters are deliberately untouched.
		if !gs.rules().MAEnabled {
			return game.NewResult(false, "M&A rounds are only available in 18USA", false)
		}
		gs.state.Round = game.RoundMA
		orderEffects := gs.reorderForOperatingOrder()

		msg := "Next MA round"
		res := game.NewResult(true, msg, true)
		res.Effects = append(res.Effects, lockEffects...)
		res.Effects = append(res.Effects, orderEffects...)
		if len(orderEffects) > 0 {
			res.Message += " | " + strings.Join(orderEffects, "; ")
		}
		return res

	case game.RoundDraft:
		// Private-company draft (1846). The stock/OR counters are untouched.
		res := gs.startDraftRound()
		if res.Success {
			lockEffects := gs.lockRoster()
			res.Effects = append(res.Effects, lockEffects...)
		}
		return res

	default:
		return game.NewResult(false, fmt.Sprintf("Unknown round type: %s (use SR, OR, MA or draft)", roundType), false)
	}
}

func (gs *GameService) payIncome() string {
	var details []string
	for _, player := range gs.state.Players {
		if player.Income > 0 {
			player.AdjustCash(player.Income)
			details = append(details, fmt.Sprintf("%s +$%d", player.Name, player.Income))
		}
	}
	for _, company := range gs.state.Companies {
		if company.Income > 0 {
			company.AdjustCash(company.Income)
			details = append(details, fmt.Sprintf("%s +$%d", company.Name, company.Income))
		}
	}
	return strings.Join(details, ", ")
}

func (gs *GameService) setBankSize(params map[string]interface{}) *game.Result {
	size := getInt(params, "size")
	currency := game.Currency(getString(params, "currency"))
	if currency == "" {
		currency = game.CurrencyDollar
	}

	gs.state.BankSize = size
	gs.state.Currency = currency
	return game.NewResult(true, fmt.Sprintf("Bank size set to %s%d", currency, size), true)
}

func (gs *GameService) splitShares(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	newSize := getInt(params, "newSize")

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}

	if newSize <= comp.ShareSize {
		return game.NewResult(false, fmt.Sprintf("New share size must be greater than current (%d)", comp.ShareSize), false)
	}

	oldSize := comp.ShareSize
	newShares := newSize - oldSize

	comp.ShareSize = newSize

	// If SharesToBank is false, add new shares to company (treasury)
	if !gs.state.SharesToBank {
		gs.state.AddShares(company, company, newShares)
		return game.NewResult(true, fmt.Sprintf("%s increases from %d to %d shares (%d to treasury)", company, oldSize, newSize, newShares), true)
	}

	return game.NewResult(true, fmt.Sprintf("%s increases from %d to %d shares (%d to bank)", company, oldSize, newSize, newShares), true)
}

func (gs *GameService) setSharesToBank(params map[string]interface{}) *game.Result {
	on := getBool(params, "on")
	gs.state.SharesToBank = on
	status := "off"
	if on {
		status = "on"
	}
	return game.NewResult(true, fmt.Sprintf("Shares to bank: %s", status), true)
}

func (gs *GameService) shortShares(params map[string]interface{}) *game.Result {
	player := strings.ToUpper(getString(params, "player"))
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")
	price := getInt(params, "price")

	if count <= 0 {
		return game.NewResult(false, "Invalid short count", false)
	}

	p, exists := gs.state.Players[player]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", player), false)
	}

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}

	// 18USA rules: only 5- or 10-share corporations can be shorted.
	if comp.ShareSize != 5 && comp.ShareSize != 10 {
		return game.NewResult(false, fmt.Sprintf("Only 5- or 10-share companies can be shorted (%s has %d)", company, comp.ShareSize), false)
	}

	// 18USA rules: the company must have operated at least once.
	if !comp.Operated {
		return game.NewResult(false, fmt.Sprintf("%s has not operated yet — shorts require an operated company", company), false)
	}

	// 18USA rules: at most 5 open shorts per company.
	openShorts := gs.state.GetShortCount(company)
	if openShorts+count > 5 {
		return game.NewResult(false, fmt.Sprintf("%s already has %d open shorts (max 5)", company, openShorts), false)
	}

	// 18USA rules: the shorter must hold no shares of the company.
	if held := gs.state.GetSharesHeld(player, company); held > 0 {
		return game.NewResult(false, fmt.Sprintf("%s holds %d %s shares — a player cannot short a company they own shares in", player, held, company), false)
	}

	// Use company's current value if no price specified
	if price == 0 {
		price = comp.Value
	}

	// Short seller receives cash for the short (proceeds = price × count)
	revenue := price * count
	p.AdjustCash(revenue)

	// Track the short position (positive count in the Shorts list)
	gs.state.AddShort(player, company, count)

	res := game.NewResult(true, fmt.Sprintf("%s shorts %d %s @ $%d", player, count, company, price), true)
	res.Actor = player
	return res
}

func (gs *GameService) removeCompany(params map[string]interface{}) *game.Result {
	name := strings.ToUpper(getString(params, "name"))

	if _, exists := gs.state.Companies[name]; !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", name), false)
	}

	gs.state.RemoveCompany(name)
	return game.NewResult(true, fmt.Sprintf("Company %s closed", name), true)
}

func (gs *GameService) transferCash(params map[string]interface{}) *game.Result {
	from := strings.ToUpper(getString(params, "from"))
	to := strings.ToUpper(getString(params, "to"))
	amount := getInt(params, "amount")

	if amount <= 0 {
		return game.NewResult(false, "Transfer amount must be positive", false)
	}

	// Check sender exists and has funds
	var fromCash int
	if player, exists := gs.state.Players[from]; exists {
		fromCash = player.Cash
		if fromCash < amount {
			return game.NewResult(false, fmt.Sprintf("%s doesn't have enough cash", from), false)
		}
		player.AdjustCash(-amount)
	} else if company, exists := gs.state.Companies[from]; exists {
		fromCash = company.Cash
		if fromCash < amount {
			return game.NewResult(false, fmt.Sprintf("%s doesn't have enough cash", from), false)
		}
		company.AdjustCash(-amount)
	} else {
		return game.NewResult(false, fmt.Sprintf("Sender %s not found", from), false)
	}

	// Transfer to recipient
	if player, exists := gs.state.Players[to]; exists {
		player.AdjustCash(amount)
	} else if company, exists := gs.state.Companies[to]; exists {
		company.AdjustCash(amount)
	} else {
		return game.NewResult(false, fmt.Sprintf("Recipient %s not found", to), false)
	}

	return game.NewResult(true, fmt.Sprintf("%s gives $%d to %s", from, amount, to), true)
}

func (gs *GameService) setRounding(params map[string]interface{}) *game.Result {
	method := game.RoundingMethod(getString(params, "method"))

	// Validate method
	switch method {
	case game.RoundingDefault, game.RoundingUp, game.Rounding1837:
		gs.state.RoundingMethod = method
		return game.NewResult(true, fmt.Sprintf("Rounding method: %s", method), true)
	default:
		return game.NewResult(false, fmt.Sprintf("Unknown rounding method: %s", method), false)
	}
}

func (gs *GameService) toggleCredits(params map[string]interface{}) *game.Result {
	gs.state.CompanyCredits = !gs.state.CompanyCredits
	status := "off"
	if gs.state.CompanyCredits {
		status = "on"
	}
	return game.NewResult(true, fmt.Sprintf("Company credits: %s", status), true)
}

func (gs *GameService) setVariant(params map[string]interface{}) *game.Result {
	variant := getString(params, "variant")

	// F1: the ruleset freezes at the first game action. Before that the
	// variant can still be chosen freely (new games / imports).
	if gs.state.VariantLocked {
		return game.NewResult(false, "variant is locked after the first game action", false)
	}

	// Validate the variant and use its exact spelling (case-insensitive,
	// multi-word names such as "1889 Shikkoku" included).
	canonical, ok := game.CanonicalVariantName(variant)
	if !ok {
		return game.NewResult(false, fmt.Sprintf("Unknown variant: %s (valid: 1830, 1846, 18USA, 1889 Shikkoku, 18Mex, 1849, 1862)", variant), false)
	}
	variant = canonical

	gs.state.GameVariant = variant
	gs.state.RefreshRulesProfile()
	// F2/F3: before the first action the phase still follows the variant's
	// starting phase (the tracker has no phase-advancing triggers without
	// trains, so this is bookkeeping only).
	gs.state.Phase = gs.rules().Presets.InitialPhase
	if currency := gs.rules().Currency; currency != "" {
		gs.state.Currency = game.Currency(currency)
	}

	// Canonical colors follow the variant: re-stamp every company whose
	// ticker is in the newly selected palette (legacy games included).
	recolored := 0
	for _, comp := range gs.state.Companies {
		if gs.state.AssignVariantColor(comp) {
			recolored++
		}
	}

	msg := fmt.Sprintf("Variant set to: %s", variant)
	// F2/F3 preset: apply the variant's fixed bank size when none was chosen.
	if bank := gs.applyBankPreset(len(gs.state.Players)); bank > 0 {
		msg += fmt.Sprintf(" (bank $%d preset)", bank)
	}
	if recolored > 0 {
		msg += fmt.Sprintf(" (%d company color(s) updated)", recolored)
	}
	return game.NewResult(true, msg, true)
}

// assignPresident gives a vacant presidency to the first qualifying buyer.
// Market variants: the first IPO buyer takes the seat. Legacy flow: the first
// buyer of at least ShareSize/5 shares (2 of 10, 1 of 5) takes it.
func (gs *GameService) assignPresident(company, buyer string) []string {
	comp := gs.state.Companies[company]
	if comp == nil || comp.President != "" {
		return nil
	}
	if _, isPlayer := gs.state.Players[buyer]; !isPlayer {
		return nil
	}
	held := gs.state.GetSharesHeld(buyer, company)
	if !gs.rules().Market.Active() {
		threshold := comp.ShareSize / 5
		if threshold < 1 {
			threshold = 1
		}
		if held < threshold {
			return nil
		}
	}
	comp.President = buyer
	return []string{fmt.Sprintf("%s becomes president of %s", buyer, company)}
}

// refreshCompanyHoldings re-evaluates presidency transfer and the 60% security
// flag after any share movement. Returns effect lines for the event log.
func (gs *GameService) refreshCompanyHoldings(company string) []string {
	comp := gs.state.Companies[company]
	if comp == nil {
		return nil
	}
	var effects []string
	if newPresident, ok := gs.state.MayTransferPresidency(company); ok {
		old := comp.President
		comp.President = newPresident
		effects = append(effects, fmt.Sprintf("Presidency of %s: %s → %s", company, old, newPresident))
	}
	wasSecure := comp.Secure
	gs.state.UpdateSecurity(company)
	if !wasSecure && comp.Secure {
		effects = append(effects, fmt.Sprintf("%s presidency secure (60%%+)", company))
	} else if wasSecure && !comp.Secure && comp.President != "" {
		effects = append(effects, fmt.Sprintf("%s presidency no longer secure (below 60%%)", company))
	}
	// A removed player cannot keep a presidency.
	if comp.President != "" {
		if _, ok := gs.state.Players[comp.President]; !ok {
			comp.President = ""
			comp.Secure = false
			effects = append(effects, fmt.Sprintf("%s presidency vacant", company))
		}
	}
	return effects
}

// lockRoster freezes the variant and player count at game start (E1/F1) and
// returns log effect lines for the roster lock (the variant lock is silent —
// it is observable through the state's rules profile).
func (gs *GameService) lockRoster() []string {
	gs.state.LockVariant()
	if !gs.state.LockPlayerCount() {
		return nil
	}
	gs.state.RefreshCertLimit()
	line := fmt.Sprintf("Players locked at %d — cert limit %d", gs.state.PlayerCount, gs.state.CertLimit)
	// F3 preset: the 1846 bank depends on the player count.
	if bank := gs.applyBankPreset(gs.state.PlayerCount); bank > 0 {
		line += fmt.Sprintf(", bank $%d", bank)
	}
	return []string{line}
}

// Helper functions
func getString(params map[string]interface{}, key string) string {
	if val, ok := params[key].(string); ok {
		return val
	}
	return ""
}

func getInt(params map[string]interface{}, key string) int {
	if val, ok := params[key].(int); ok {
		return val
	}
	return 0
}

func getBool(params map[string]interface{}, key string) bool {
	if val, ok := params[key].(bool); ok {
		return val
	}
	return false
}

// Auction handlers

func (gs *GameService) setOrder(params map[string]interface{}) *game.Result {
	orderRaw := params["order"]
	if orderRaw == nil {
		return game.NewResult(false, "Order required", false)
	}

	var order []string
	switch v := orderRaw.(type) {
	case []string:
		order = v
	case []interface{}:
		for _, item := range v {
			if s, ok := item.(string); ok {
				order = append(order, s)
			}
		}
	default:
		return game.NewResult(false, "Invalid order format", false)
	}

	// Validate all players exist and normalize to uppercase
	var normalizedOrder []string
	for _, name := range order {
		upperName := strings.ToUpper(name)
		if _, exists := gs.state.Players[upperName]; !exists {
			return game.NewResult(false, fmt.Sprintf("Player %s not found", name), false)
		}
		normalizedOrder = append(normalizedOrder, upperName)
	}

	gs.state.TurnOrder = normalizedOrder
	if len(normalizedOrder) > 0 {
		gs.state.PriorityDeal = normalizedOrder[0]
	}

	return game.NewResult(true, fmt.Sprintf("Turn order set: %s", strings.Join(order, " → ")), true)
}

func (gs *GameService) startAuction(params map[string]interface{}) *game.Result {
	// Check turn order is set
	if len(gs.state.TurnOrder) == 0 {
		return game.NewResult(false, "Turn order not set. Use: set_order <p1> <p2> ...", false)
	}

	// Check no auction in progress
	if gs.state.Auction != nil && gs.state.Auction.Active {
		return game.NewResult(false, "Auction already in progress", false)
	}

	// F3: 1846 uses the private draft, not the 1830 zipper auction.
	if gs.rules().DraftEnabled {
		return game.NewResult(false, "1846 uses the private-company draft (use: next draft)", false)
	}

	// Load private companies based on variant (1889 composition depends on
	// the roster size: 2p drops SIR/UTF, 3p drops UTF).
	privates := variants.GetPrivateCompaniesForPlayers(gs.state.GameVariant, len(gs.state.Players))

	// Variants without privates cannot run the private auction (no silent
	// 1830 fallback).
	if len(privates) == 0 {
		return game.NewResult(false, fmt.Sprintf("Variant %q has no private companies — the private auction is not available for this variant", gs.state.GameVariant), false)
	}

	// Start auction
	gs.state.Auction = game.NewAuctionState(privates)

	// Set current offer to cheapest private (first in sorted list)
	gs.state.Auction.CurrentOffer = privates[0].Name

	// Build company list for message
	var companyList []string
	for _, c := range privates {
		if c.FullName != "" {
			companyList = append(companyList, fmt.Sprintf("%s %s $%d", c.Name, c.FullName, c.FaceValue))
		} else {
			companyList = append(companyList, fmt.Sprintf("%s $%d", c.Name, c.FaceValue))
		}
	}

	return game.NewResult(true, fmt.Sprintf("Auction started. Privates: %s", strings.Join(companyList, ", ")), true)
}

func (gs *GameService) buyPrivate(params map[string]interface{}) *game.Result {
	// BUYPRIVATE – Handles purchasing a private with cascade logic.
	// The function validates that the player is at the correct turn, ensures that the company is the cheapest unsold with no bids, and then processes payment and ownership.
	// After a successful purchase a cascade proceeds up the chain of higher‑value companies, auto‑resolving single bids and pausing on multiple bids (internal auction).
	if gs.state.Auction == nil {
		return game.NewResult(false, "No auction in progress", false)
	}

	if gs.state.Auction.Status != game.AuctionActive {
		return game.NewResult(false, "Auction is paused", false)
	}

	// Get company from params, or default to cheapest unsold with no bids
	companyName := strings.ToUpper(getString(params, "company"))
	if companyName == "" {
		cheapest := gs.state.Auction.GetCheapestUnsoldNoBid()
		if cheapest == nil {
			return game.NewResult(false, "No company available to buy", false)
		}
		companyName = cheapest.Name
	}

	currentPlayer := gs.state.TurnOrder[gs.state.Auction.TurnIndex]
	company := gs.state.Auction.GetCompany(companyName)
	if company == nil {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", companyName), false)
	}
	faceValue := company.FaceValue

	// Validate: can only buy cheapest unsold company with no bids
	cheapest := gs.state.Auction.GetCheapestUnsoldNoBid()
	if cheapest == nil {
		return game.NewResult(false, "No company available to buy", false)
	}
	if companyName != cheapest.Name {
		return game.NewResult(false,
			fmt.Sprintf("Can only buy cheapest company with no bids. Current: %s ($%d)",
				cheapest.Name, cheapest.FaceValue), false)
	}

	// Check player has sufficient available cash
	player := gs.state.Players[currentPlayer]
	available := gs.state.Auction.GetAvailableCash(player.Cash, currentPlayer)
	if available < faceValue {
		return game.NewResult(false, fmt.Sprintf("Insufficient available cash (have $%d, need $%d)", available, faceValue), false)
	}

	// Process purchase
	player.Cash -= faceValue
	company.Owner = currentPlayer
	company.SoldFor = faceValue
	gs.state.Auction.LastBuyer = currentPlayer
	gs.state.Auction.AnyCompanyBought = true
	player.Income += company.Revenue

	// Check for pending bids on this company and return committed cash
	if bids, exists := gs.state.Auction.Bids[company.Name]; exists {
		for _, bid := range bids {
			gs.state.Auction.BidderCash[bid.Player] -= bid.Amount
		}
		delete(gs.state.Auction.Bids, company.Name)
	}

	// Cascade: move UP the face value chain from the bought company
	// Stop at first company with: no bids (stop), single bid (auto-resolve, continue),
	// or multiple bids (pause, STOP cascade - user resolves externally)
	unsold := gs.state.Auction.GetAllUnsoldCompaniesSorted()

	// Find position of the company just bought
	boughtIdx := -1
	for i, c := range unsold {
		if c.Name == companyName {
			boughtIdx = i
			break
		}
	}

	// Cascade UP from bought position (higher face values)
	var cascadeEvents []string
	for i := boughtIdx + 1; i < len(unsold); i++ {
		c := unsold[i]
		bids := gs.state.Auction.Bids[c.Name]

		if len(bids) == 0 {
			// First company with no bids — STOP cascade, auction continues
			cascadeEvents = append(cascadeEvents, fmt.Sprintf("%s has no bids → cascade stops", c.Name))
			break
		}

		if len(bids) == 1 {
			// Auto-resolve to single bidder, continue cascade
			winner := bids[0].Player
			amount := bids[0].Amount
			gs.state.Players[winner].Cash -= amount
			c.Owner = winner
			c.SoldFor = amount
			gs.state.Auction.LastBuyer = winner
			gs.state.Auction.AnyCompanyBought = true
			gs.state.Players[winner].Income += c.Revenue
			gs.state.Auction.BidderCash[winner] -= amount
			delete(gs.state.Auction.Bids, c.Name)
			cascadeEvents = append(cascadeEvents, fmt.Sprintf("%s auto-resolved (%s $%d)", c.Name, winner, amount))
			// Continue to next company
		} else {
			// len(bids) > 1 — PAUSE cascade, STOP checking higher companies
			// User resolves this auction externally, then cascade resumes
			gs.state.Auction.Status = game.AuctionPaused
			gs.state.Auction.StatusMessage = fmt.Sprintf("AWAITING RESOLUTION for %s", c.Name)
			gs.state.Auction.CurrentOffer = c.Name
			cascadeEvents = append(cascadeEvents, fmt.Sprintf("%s has %d bids → PAUSED", c.Name, len(bids)))
			break // STOP cascade here
		}
	}

	// Priority Deal goes to player on RIGHT (clockwise)
	// TurnIndex+1 gives the player to the right in circular seating
	n := len(gs.state.TurnOrder)
	gs.state.PriorityDeal = gs.state.TurnOrder[(gs.state.Auction.TurnIndex+1)%n]

	// Advance turn to next player (Priority Deal holder gets next turn)
	gs.state.Auction.TurnIndex = (gs.state.Auction.TurnIndex + 1) % n

	// Advance to next cheapest unsold company with no bids
	// BUT only if auction is still active (not paused by cascade)
	if gs.state.Auction.Status == game.AuctionActive {
		nextCheapest := gs.state.Auction.GetCheapestUnsoldNoBid()
		if nextCheapest != nil {
			gs.state.Auction.CurrentOffer = nextCheapest.Name
		} else {
			gs.state.Auction.CurrentOffer = ""
		}
	}

	// Build result message with cascade details
	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("%s buys %s for $%d", currentPlayer, company.Name, faceValue))
	if len(cascadeEvents) > 0 {
		msg.WriteString(". Cascade: ")
		msg.WriteString(strings.Join(cascadeEvents, ", "))
	}
	msg.WriteString(fmt.Sprintf(". Priority Deal → %s", gs.state.PriorityDeal))

	res := game.NewResult(true, msg.String(), true)
	res.Actor = currentPlayer
	return res
}

func (gs *GameService) bidPrivate(params map[string]interface{}) *game.Result {
	// BIDPRIVATE – Records a bid on a specified private company.
	// Validation includes: correct turn player, valid company, not yet sold, and bid amount >= FaceValue+5 (increments of 5). The function updates the auction bids map, resets pass count, and advances to the next player.
	if gs.state.Auction == nil {
		return game.NewResult(false, "No auction in progress", false)
	}

	if gs.state.Auction.Status != game.AuctionActive {
		return game.NewResult(false, "Auction is paused", false)
	}

	// Get company from params
	companyName := strings.ToUpper(getString(params, "company"))
	if companyName == "" {
		return game.NewResult(false, "No company specified (use: bid <amount> <company>)", false)
	}

	// Player is always the current turn's player
	player := gs.state.TurnOrder[gs.state.Auction.TurnIndex]
	amount := getInt(params, "amount")

	company := gs.state.Auction.GetCompany(companyName)
	if company == nil {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", companyName), false)
	}

	if company.Owner != "" {
		return game.NewResult(false, fmt.Sprintf("Company %s already sold", companyName), false)
	}

	// Cannot bid on cheapest private - must buy at face value or wait for auction
	cheapest := gs.state.Auction.GetCheapestUnsold()
	if cheapest != nil && companyName == cheapest.Name {
		return game.NewResult(false,
			"Cannot bid on cheapest private. Use 'buy' to purchase at face value.", false)
	}

	// Validate bid amount
	p := gs.state.Players[player]
	canBid, errMsg := gs.state.Auction.CanPlaceBid(companyName, player, amount, p.Cash)
	if !canBid {
		return game.NewResult(false, errMsg, false)
	}

	// Record bid
	gs.state.Auction.RecordBid(companyName, player, amount)

	// Reset pass count since someone took action
	gs.state.Auction.PassCount = 0

	// Advance turn to next player
	gs.state.Auction.TurnIndex = (gs.state.Auction.TurnIndex + 1) % len(gs.state.TurnOrder)

	committed := gs.state.Auction.BidderCash[player]
	nextPlayer := gs.state.TurnOrder[gs.state.Auction.TurnIndex]
	res := game.NewResult(true, fmt.Sprintf("%s bids $%d for %s. Committed: $%d. %s's turn",
		player, amount, companyName, committed, nextPlayer), true)
	res.Actor = player
	return res
}

func (gs *GameService) passAuction(params map[string]interface{}) *game.Result {
	// F3: during an 1846 draft `pass` lowers the last private's price.
	if gs.state.Draft != nil && gs.state.Draft.Active {
		return gs.draftPass(getString(params, "player"))
	}
	if gs.state.Auction == nil {
		return game.NewResult(false, "No auction in progress", false)
	}

	if gs.state.Auction.Status != game.AuctionActive {
		return game.NewResult(false, "Auction is paused", false)
	}

	currentPlayer := gs.state.TurnOrder[gs.state.Auction.TurnIndex]

	// Increment pass count and advance turn
	gs.state.Auction.PassCount++
	gs.state.Auction.TurnIndex = (gs.state.Auction.TurnIndex + 1) % len(gs.state.TurnOrder)

	// Check if all non-bidders have passed for any company with bids
	// This handles multiple simultaneous bidding situations
	for _, c := range gs.state.Auction.Companies {
		if c.Owner != "" {
			continue // Already sold
		}

		bids := gs.state.Auction.Bids[c.Name]
		if len(bids) == 0 {
			continue // No bids on this company
		}

		// Count unique bidders
		bidderSet := make(map[string]bool)
		for _, bid := range bids {
			bidderSet[bid.Player] = true
		}
		bidderCount := len(bidderSet)

		// Check if all non-bidders have passed
		if gs.state.Auction.PassCount >= (len(gs.state.TurnOrder) - bidderCount) {
			// Reset pass count for next resolution
			gs.state.Auction.PassCount = 0

			if len(bids) == 1 {
				// Single bid - auto-resolve
				winner := bids[0].Player
				amount := bids[0].Amount
				player := gs.state.Players[winner]

				player.Cash -= amount
				c.Owner = winner
				c.SoldFor = amount
				gs.state.Auction.LastBuyer = winner
				gs.state.Auction.AnyCompanyBought = true
				player.Income += c.Revenue
				gs.state.Auction.BidderCash[winner] -= amount
				delete(gs.state.Auction.Bids, c.Name)

				// Priority Deal goes to player on RIGHT (clockwise)
				n := len(gs.state.TurnOrder)
				gs.state.PriorityDeal = gs.state.TurnOrder[(gs.state.Auction.TurnIndex+1)%n]

				res := game.NewResult(true, fmt.Sprintf("%s passes. %s wins %s for $%d. Priority Deal → %s",
					currentPlayer, winner, c.Name, amount, gs.state.PriorityDeal), true)
				res.Actor = currentPlayer
				return res
			} else {
				// Multiple bids - pause auction
				gs.state.Auction.Status = game.AuctionPaused
				gs.state.Auction.StatusMessage = fmt.Sprintf("AWAITING RESOLUTION for %s", c.Name)
				gs.state.Auction.CurrentOffer = c.Name

				// Build bidders list
				var bidderList []string
				for _, bid := range bids {
					bidderList = append(bidderList, fmt.Sprintf("%s $%d", bid.Player, bid.Amount))
				}

				nextPlayer := gs.state.TurnOrder[gs.state.Auction.TurnIndex]
				res := game.NewResult(true, fmt.Sprintf("%s passes. AWAITING RESOLUTION for %s: %s. Turn: %s",
					currentPlayer, c.Name, strings.Join(bidderList, ", "), nextPlayer), true)
				res.Actor = currentPlayer
				return res
			}
		}
	}

	// All players passed consecutively - end of round
	if gs.state.Auction.PassCount >= len(gs.state.TurnOrder) {
		action, roundMsg := gs.state.Auction.EndRound()

		if action == "income" {
			// All private owners receive cash equal to their Income
			for _, c := range gs.state.Auction.Companies {
				if c.Owner == "" {
					continue
				}
				owner := gs.state.Players[c.Owner]
				owner.Cash += owner.Income
			}
		}

		gs.state.Auction.PassCount = 0
		nextPlayer := gs.state.TurnOrder[gs.state.Auction.TurnIndex]
		res := game.NewResult(true, fmt.Sprintf("%s passes. %s %s's turn.",
			currentPlayer, roundMsg, nextPlayer), true)
		res.Actor = currentPlayer
		return res
	}

	nextPlayer := gs.state.TurnOrder[gs.state.Auction.TurnIndex]
	res := game.NewResult(true, fmt.Sprintf("%s passes. %s's turn.", currentPlayer, nextPlayer), true)
	res.Actor = currentPlayer
	return res
}

func (gs *GameService) resolveAuction(params map[string]interface{}) *game.Result {
	// RESOLVEAUCTION – Finalizes a paused auction.
	// The resolver must provide the winner and the amount. The function checks that the company has been skipped by a pause, validates the winner and amount against existing bids, transfers cash, updates ownership and income, and then resumes the auction with cascade logic for any higher‑value companies.
	if gs.state.Auction == nil {
		return game.NewResult(false, "No auction in progress", false)
	}

	if gs.state.Auction.Status != game.AuctionPaused {
		return game.NewResult(false, "No auction to resolve", false)
	}

	// Company is always the current offer (the paused company)
	companyName := gs.state.Auction.CurrentOffer
	if companyName == "" {
		return game.NewResult(false, "No company to resolve", false)
	}

	winner := strings.ToUpper(getString(params, "player"))
	amount := getInt(params, "amount")

	company := gs.state.Auction.GetCompany(companyName)
	if company == nil {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", companyName), false)
	}

	// Validate winner is the HIGHEST bidder (pinned semantics: the resolve
	// command may only award the company to the leading bid).
	bids := gs.state.Auction.Bids[companyName]
	if len(bids) == 0 {
		return game.NewResult(false, fmt.Sprintf("No bids on %s to resolve", companyName), false)
	}
	highestBid := bids[0]
	for _, bid := range bids[1:] {
		if bid.Amount > highestBid.Amount {
			highestBid = bid
		}
	}
	if winner != highestBid.Player {
		return game.NewResult(false, fmt.Sprintf("%s is not the highest bidder on %s (highest: %s $%d)",
			winner, companyName, highestBid.Player, highestBid.Amount), false)
	}

	// Validate amount >= the highest bid
	if amount < highestBid.Amount {
		return game.NewResult(false, fmt.Sprintf("Amount must be at least $%d", highestBid.Amount), false)
	}

	// Resolve auction
	player := gs.state.Players[winner]

	// Deduct the full winning amount from player's cash
	// (Committed cash was tracked but not deducted when bid was placed)
	if player.Cash < amount {
		return game.NewResult(false, fmt.Sprintf("%s doesn't have enough cash", winner), false)
	}
	player.Cash -= amount

	// Remove committed amount from tracking
	gs.state.Auction.BidderCash[winner] -= highestBid.Amount

	// Return cash to losers
	for _, bid := range bids {
		if bid.Player != winner {
			gs.state.Auction.BidderCash[bid.Player] -= bid.Amount
		}
	}

	// Mark company as sold and grant income
	// Note: winning a resolved auction does NOT set LastBuyer (only buy does)
	company.Owner = winner
	company.SoldFor = amount
	gs.state.Auction.AnyCompanyBought = true
	player.Income += company.Revenue
	delete(gs.state.Auction.Bids, companyName)

	// Resume auction
	gs.state.Auction.Status = game.AuctionActive
	gs.state.Auction.StatusMessage = ""
	gs.state.Auction.CurrentOffer = ""

	// Resume cascade: check higher companies (higher face value) from the resolved one
	// Get unsold companies sorted by face value ascending
	unsold := gs.state.Auction.GetAllUnsoldCompaniesSorted()

	// Find the resolved company's position in the unsold list
	// Note: resolved company is already sold, so it won't be in unsold
	// We need to find where it would be to start from the next position
	resolvedCompany := gs.state.Auction.GetCompany(companyName)
	if resolvedCompany == nil {
		return game.NewResult(true, fmt.Sprintf("%s wins %s for $%d",
			winner, companyName, amount), true)
	}
	resolvedFaceValue := resolvedCompany.FaceValue

	// Cascade UP from resolved face value (check companies with higher face values)
	var cascadeEvents []string
	for _, c := range unsold {
		// Skip companies at or below resolved face value
		if c.FaceValue <= resolvedFaceValue {
			continue
		}

		bids := gs.state.Auction.Bids[c.Name]

		if len(bids) == 0 {
			// No bids — STOP cascade
			cascadeEvents = append(cascadeEvents, fmt.Sprintf("%s has no bids → cascade stops", c.Name))
			break
		}

		if len(bids) == 1 {
			// Auto-resolve to single bidder, continue cascade
			// Note: cascade auto-resolve does NOT set LastBuyer (only buy does)
			bidWinner := bids[0].Player
			bidAmount := bids[0].Amount
			gs.state.Players[bidWinner].Cash -= bidAmount
			c.Owner = bidWinner
			c.SoldFor = bidAmount
			gs.state.Auction.AnyCompanyBought = true
			gs.state.Players[bidWinner].Income += c.Revenue
			gs.state.Auction.BidderCash[bidWinner] -= bidAmount
			delete(gs.state.Auction.Bids, c.Name)
			cascadeEvents = append(cascadeEvents, fmt.Sprintf("%s auto-resolved (%s $%d)", c.Name, bidWinner, bidAmount))
			// Continue to next company
		} else {
			// len(bids) > 1 — PAUSE cascade again
			gs.state.Auction.Status = game.AuctionPaused
			gs.state.Auction.StatusMessage = fmt.Sprintf("AWAITING RESOLUTION for %s", c.Name)
			gs.state.Auction.CurrentOffer = c.Name
			cascadeEvents = append(cascadeEvents, fmt.Sprintf("%s has %d bids → PAUSED", c.Name, len(bids)))
			break
		}
	}

	// Build result message with cascade details
	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("%s wins %s for $%d", winner, companyName, amount))
	if len(cascadeEvents) > 0 {
		msg.WriteString(". Cascade: ")
		msg.WriteString(strings.Join(cascadeEvents, ", "))
	}

	res := game.NewResult(true, msg.String(), true)
	res.Actor = winner
	return res
}

func (gs *GameService) endAuction(params map[string]interface{}) *game.Result {
	if gs.state.Auction == nil {
		return game.NewResult(false, "No auction in progress", false)
	}

	// Check all companies processed
	unsold := gs.state.Auction.GetAllUnsoldCompanies()
	if len(unsold) > 0 {
		var names []string
		for _, c := range unsold {
			names = append(names, c.Name)
		}
		return game.NewResult(false, fmt.Sprintf("Companies still available: %s", strings.Join(names, ", ")), false)
	}

	// Finalize auction
	gs.state.Auction.Status = game.AuctionComplete
	gs.state.Auction.Active = false

	// Set Priority Deal to player right of last buyer (clockwise)
	if gs.state.Auction.LastBuyer != "" {
		for i, player := range gs.state.TurnOrder {
			if player == gs.state.Auction.LastBuyer {
				n := len(gs.state.TurnOrder)
				gs.state.PriorityDeal = gs.state.TurnOrder[(i+1)%n]
				break
			}
		}
	}

	return game.NewResult(true, fmt.Sprintf("Auction complete. Priority Deal: %s", gs.state.PriorityDeal), true)
}

func (gs *GameService) forceEndAuction(params map[string]interface{}) *game.Result {
	// FORCE_END_AUCTION – Aborts the current auction immediately, regardless of state.
	// This function clears the active flag, sets status to complete and updates Priority Deal.
	// It is used in emergencies or when the auction cannot reasonably proceed.
	if gs.state.Auction == nil {
		return game.NewResult(false, "No auction in progress", false)
	}

	// Force end regardless of state
	gs.state.Auction.Status = game.AuctionComplete
	gs.state.Auction.Active = false

	// Set Priority Deal to player right of last buyer (clockwise)
	if gs.state.Auction.LastBuyer != "" {
		for i, player := range gs.state.TurnOrder {
			if player == gs.state.Auction.LastBuyer {
				n := len(gs.state.TurnOrder)
				gs.state.PriorityDeal = gs.state.TurnOrder[(i+1)%n]
				break
			}
		}
	}

	return game.NewResult(true, fmt.Sprintf("Auction FORCE ENDED. Priority Deal: %s", gs.state.PriorityDeal), true)
}
