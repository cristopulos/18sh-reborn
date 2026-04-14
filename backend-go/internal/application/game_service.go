package application

import (
	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/domain/game/variants"
	"18sh-backend/internal/infrastructure/persistence"
	"fmt"
	"strings"
)

// GameService handles game operations
type GameService struct {
	state   *game.State
	history *game.History
	repo    *persistence.Repository
}

// NewGameService creates a new game service
func NewGameService(gameName string, gameVariant string, repo *persistence.Repository) *GameService {
	state := game.NewState(gameName, gameVariant)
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

	gs.state = prevState
	gs.Save()

	return game.NewResult(true, "Undone", true)
}

// Execute processes a command
func (gs *GameService) Execute(cmd *game.Command) *game.Result {
	result := gs.executeCommand(cmd)
	if result.Success && result.StateChanged {
		gs.history.Push(gs.state)
		gs.Save()
	}
	return result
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
	return game.NewResult(true, fmt.Sprintf("Player %s removed", name), true)
}

func (gs *GameService) addCompany(params map[string]interface{}) *game.Result {
	name := strings.ToUpper(getString(params, "name"))
	cash := getInt(params, "cash")
	shareSize := getInt(params, "shareSize")

	if shareSize <= 0 {
		shareSize = 10
	}

	if _, exists := gs.state.Companies[name]; exists {
		return game.NewResult(false, fmt.Sprintf("Company %s already exists", name), false)
	}

	company := entity.NewCompany(name, cash, shareSize)
	gs.state.AddCompany(company)

	// Set treasury shares based on SharesToBank setting
	if !gs.state.SharesToBank {
		gs.state.AddShares(name, name, shareSize)
		return game.NewResult(true, fmt.Sprintf("Company %s floated with $%d (%d shares to treasury)", name, cash, shareSize), true)
	}

	return game.NewResult(true, fmt.Sprintf("Company %s floated with $%d (%d shares to bank)", name, cash, shareSize), true)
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
	source := strings.ToUpper(getString(params, "source")) // "BANK" or company name for treasury

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}

	// Check if buying from treasury when source is specified
	if source != "" && source != "BANK" && source != company {
		return game.NewResult(false, fmt.Sprintf("Can only buy %s shares from bank or %s treasury", company, company), false)
	}

	// Validate available shares based on source
	if source == company {
		// Buying from treasury - check company's own shares
		treasuryShares := gs.state.GetSharesHeld(company, company)
		if count > treasuryShares {
			return game.NewResult(false, fmt.Sprintf("Only %d %s treasury shares available", treasuryShares, company), false)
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
	if totalCost > 0 {
		if player, exists := gs.state.Players[buyer]; exists {
			if player.Cash < totalCost {
				return game.NewResult(false, fmt.Sprintf("%s doesn't have enough cash", buyer), false)
			}
			player.AdjustCash(-totalCost)
		} else if comp, exists := gs.state.Companies[buyer]; exists {
			if comp.Cash < totalCost {
				return game.NewResult(false, fmt.Sprintf("%s doesn't have enough cash", buyer), false)
			}
			comp.AdjustCash(-totalCost)
		}
	}

	gs.state.AddShares(buyer, company, count)

	if source == company {
		// Remove shares from company treasury and credit company with the payment
		gs.state.AddShares(company, company, -count)
		comp.AdjustCash(totalCost)
		return game.NewResult(true, fmt.Sprintf("%s buys %d %s from treasury @ $%d", buyer, count, company, price), true)
	}
	return game.NewResult(true, fmt.Sprintf("%s buys %d %s @ $%d", buyer, count, company, price), true)
}

func (gs *GameService) sellShares(params map[string]interface{}) *game.Result {
	seller := strings.ToUpper(getString(params, "seller"))
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")
	price := getInt(params, "price")

	// Use company's current value if no price specified
	if price == 0 {
		if comp, exists := gs.state.Companies[company]; exists {
			price = comp.Value
		}
	}

	owned := gs.state.GetSharesHeld(seller, company)
	if owned < count {
		return game.NewResult(false, fmt.Sprintf("%s only has %d %s shares", seller, owned, company), false)
	}

	totalRevenue := price * count
	if player, exists := gs.state.Players[seller]; exists {
		player.AdjustCash(totalRevenue)
	} else if comp, exists := gs.state.Companies[seller]; exists {
		comp.AdjustCash(totalRevenue)
	}

	gs.state.AddShares(seller, company, -count)
	return game.NewResult(true, fmt.Sprintf("%s sells %d %s @ $%d", seller, count, company, price), true)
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

	// Deduct total dividend amount from company
	comp.AdjustCash(-totalAmount)

	if isHalf {
		companyShare := totalAmount / 2
		shareAmount := totalAmount - companyShare
		comp.AdjustCash(companyShare)
		perShare = shareAmount / comp.ShareSize
		details = append(details, fmt.Sprintf("%s keeps $%d", company, companyShare))
		details = append(details, gs.distributeDividends(company, shareAmount)...)
		return game.NewResult(true, fmt.Sprintf("%s pays half dividends ($%d): %s", company, totalAmount, joinDetails(details)), true)
	}

	perShare = totalAmount / comp.ShareSize
	details = gs.distributeDividends(company, totalAmount)
	return game.NewResult(true, fmt.Sprintf("%s pays full dividends ($%d @ $%d/share): %s", company, totalAmount, perShare, joinDetails(details)), true)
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

	var details []string

	switch decision {
	case "keep":
		// Company keeps all revenue, no distribution
		comp.AdjustCash(amount)
		return game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (kept)", company, amount), true)

	case "dividend", "div", "d":
		// Full dividend - company receives revenue, then all is distributed to shareholders
		comp.AdjustCash(amount) // Company earns revenue
		perShare := amount / comp.ShareSize
		comp.AdjustCash(-amount) // Company pays out as dividend
		details = gs.distributeDividends(company, amount)
		return game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (dividend $%d/share): %s", company, amount, perShare, joinDetails(details)), true)

	case "half", "halfdividend", "halfdiv":
		// Half dividend - company keeps half, rest distributed
		companyShare := amount / 2
		shareAmount := amount - companyShare
		comp.AdjustCash(companyShare)
		details = append(details, fmt.Sprintf("%s keeps $%d", company, companyShare))
		details = append(details, gs.distributeDividends(company, shareAmount)...)
		return game.NewResult(true, fmt.Sprintf("%s generates $%d revenue (half dividend): %s", company, amount, joinDetails(details)), true)

	default:
		return game.NewResult(false, fmt.Sprintf("Unknown revenue decision: %s (use keep, dividend, or half)", decision), false)
	}
}

func (gs *GameService) distributeDividends(company string, totalAmount int) []string {
	comp := gs.state.Companies[company]
	perShare := totalAmount / comp.ShareSize
	var details []string

	for _, share := range gs.state.Shares {
		if share.Company == company {
			payment := perShare * share.Count
			if player, exists := gs.state.Players[share.Owner]; exists {
				player.AdjustCash(payment)
				if payment >= 0 {
					details = append(details, fmt.Sprintf("%s +$%d", share.Owner, payment))
				} else {
					details = append(details, fmt.Sprintf("%s -$%d", share.Owner, -payment))
				}
			} else if ownerComp, exists := gs.state.Companies[share.Owner]; exists {
				ownerComp.AdjustCash(payment)
				if payment >= 0 {
					details = append(details, fmt.Sprintf("%s +$%d", share.Owner, payment))
				} else {
					details = append(details, fmt.Sprintf("%s -$%d", share.Owner, -payment))
				}
			}
		}
	}
	return details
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

	comp.SetValue(value)
	return game.NewResult(true, fmt.Sprintf("%s value set to $%d", company, value), true)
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
	roundType := game.RoundType(getString(params, "roundType"))

	if roundType == game.RoundOR && gs.state.Round == game.RoundOR {
		gs.state.RoundNumber++
		incomeDetails := gs.payIncome()
		msg := fmt.Sprintf("Next OR %d", gs.state.RoundNumber)
		if incomeDetails != "" {
			msg += " | Income: " + incomeDetails
		}
		return game.NewResult(true, msg, true)
	}

	gs.state.Round = roundType
	if roundType == game.RoundSR {
		gs.state.RoundNumber++
	} else {
		incomeDetails := gs.payIncome()
		msg := fmt.Sprintf("Next %s %d", roundType, gs.state.RoundNumber)
		if incomeDetails != "" {
			msg += " | Income: " + incomeDetails
		}
		return game.NewResult(true, msg, true)
	}

	return game.NewResult(true, fmt.Sprintf("Next %s %d", roundType, gs.state.RoundNumber), true)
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

	// Use company's current value if no price specified
	if price == 0 {
		price = comp.Value
	}

	// Short seller receives cash for the short
	revenue := price * count
	p.AdjustCash(revenue)

	// Add negative shares (short position)
	gs.state.AddShares(player, company, -count)

	return game.NewResult(true, fmt.Sprintf("%s shorts %d %s @ $%d", player, count, company, price), true)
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

	// Validate variant exists
	if !game.HasVariantColors(variant) {
		return game.NewResult(false, fmt.Sprintf("Unknown variant: %s (valid: 1846, 18USA, 18Mex, 1849, 1862, 1830, 1889 Shikkoku)", variant), false)
	}

	gs.state.GameVariant = variant
	return game.NewResult(true, fmt.Sprintf("Variant set to: %s", variant), true)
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

	// Load private companies based on variant
	privates := variants.GetPrivateCompanies(gs.state.GameVariant)

	// Start auction
	gs.state.Auction = game.NewAuctionState(privates)

	// Set current offer to cheapest private (first in sorted list)
	if len(privates) > 0 {
		gs.state.Auction.CurrentOffer = privates[0].Name
	}

	// Build company list for message
	var companyList []string
	for _, c := range privates {
		companyList = append(companyList, fmt.Sprintf("%s $%d", c.Name, c.FaceValue))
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

	return game.NewResult(true, msg.String(), true)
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
	return game.NewResult(true, fmt.Sprintf("%s bids $%d for %s. Committed: $%d. %s's turn",
		player, amount, companyName, committed, nextPlayer), true)
}

func (gs *GameService) passAuction(params map[string]interface{}) *game.Result {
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
				player.Income += c.Revenue
				gs.state.Auction.BidderCash[winner] -= amount
				delete(gs.state.Auction.Bids, c.Name)

				// Priority Deal goes to player on RIGHT (clockwise)
				n := len(gs.state.TurnOrder)
				gs.state.PriorityDeal = gs.state.TurnOrder[(gs.state.Auction.TurnIndex+1)%n]

				return game.NewResult(true, fmt.Sprintf("%s passes. %s wins %s for $%d. Priority Deal → %s",
					currentPlayer, winner, c.Name, amount, gs.state.PriorityDeal), true)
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
				return game.NewResult(true, fmt.Sprintf("%s passes. AWAITING RESOLUTION for %s: %s. Turn: %s",
					currentPlayer, c.Name, strings.Join(bidderList, ", "), nextPlayer), true)
			}
		}
	}

	// Check if all players passed on current offer with no bids
	if gs.state.Auction.PassCount >= len(gs.state.TurnOrder) && gs.state.Auction.CurrentOffer != "" {
		company := gs.state.Auction.GetCompany(gs.state.Auction.CurrentOffer)
		if company != nil && company.Owner == "" {
			// No bids - skip this company
			company.SoldFor = -1
			gs.state.Auction.CurrentOffer = ""
			gs.state.Auction.PassCount = 0
			return game.NewResult(true, fmt.Sprintf("%s passes. %s skipped (no bids).",
				currentPlayer, company.Name), true)
		}
	}

	nextPlayer := gs.state.TurnOrder[gs.state.Auction.TurnIndex]
	return game.NewResult(true, fmt.Sprintf("%s passes. %s's turn.", currentPlayer, nextPlayer), true)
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

	// Validate winner was a bidder
	bids := gs.state.Auction.Bids[companyName]
	var winnerBid *game.Bid
	for _, bid := range bids {
		if bid.Player == winner {
			winnerBid = &bid
			break
		}
	}
	if winnerBid == nil {
		return game.NewResult(false, fmt.Sprintf("%s did not bid on %s", winner, companyName), false)
	}

	// Validate amount >= winner's highest bid
	if amount < winnerBid.Amount {
		return game.NewResult(false, fmt.Sprintf("Amount must be at least $%d", winnerBid.Amount), false)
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
	gs.state.Auction.BidderCash[winner] -= winnerBid.Amount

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

	return game.NewResult(true, msg.String(), true)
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
