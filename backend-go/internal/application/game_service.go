package application

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// StateRepository is the persistence port GameService depends on. The
// infrastructure/persistence.Repository satisfies it implicitly.
type StateRepository interface {
	Save(state *game.State) error
	Load(gameName string) (*game.State, error)
	Delete(gameName string) error
	ListGames() ([]string, error)
}

// GameService handles game operations
type GameService struct {
	state   *game.State
	history *game.History
	repo    StateRepository
}

// NewGameService creates a new game service
func NewGameService(gameName string, gameVariant string, repo StateRepository) *GameService {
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
	// Undo snapshots are full State clones; cap the stack so long sessions
	// cannot grow memory without bound (oldest undo steps are dropped).
	history := game.NewHistory(game.MaxUndoHistory)
	history.Push(state)

	return &GameService{
		state:   state,
		history: history,
		repo:    repo,
	}
}

// LoadGame loads an existing game
func LoadGame(gameName string, repo StateRepository) (*GameService, error) {
	state, err := repo.Load(gameName)
	if err != nil {
		return nil, err
	}

	// Undo snapshots are full State clones; cap the stack so long sessions
	// cannot grow memory without bound (oldest undo steps are dropped).
	history := game.NewHistory(game.MaxUndoHistory)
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

// Undo reverts to the previous state. The history stack always holds the
// current state at the top, so undo pops the post-command state off and
// restores the snapshot beneath it.
func (gs *GameService) Undo() *game.Result {
	if !gs.history.CanUndo() {
		return game.NewResult(false, "Nothing to undo", false)
	}

	// Discard the current (post-command) state; the snapshot beneath it
	// becomes both the restored state and the new top of the stack, so
	// repeated undos keep walking back to the initial state.
	gs.history.Pop()
	prevSnapshot, ok := gs.history.Peek()
	if !ok {
		return game.NewResult(false, "Undo failed", false)
	}

	// The log is a history of what was commanded, not a state snapshot:
	// undo carries the current log forward instead of rewinding it.
	preservedLog := gs.state.Log

	// Clone before handing the snapshot out: it stays on the stack as the
	// target of the next undo, so the working state must not alias it
	// (the next command would otherwise mutate the historical snapshot).
	restored := prevSnapshot.Clone()
	restored.Log = preservedLog

	gs.state = restored
	if saveErr := gs.Save(); saveErr != nil {
		result := game.NewResult(true, fmt.Sprintf("Undone | save FAILED: %v", saveErr), true)
		return result
	}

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
		// Undo already maintains the stack itself (the current state stays
		// on top); re-pushing here would insert a duplicate of the restored
		// state and make the next undo a no-op.
		if cmd.Type != game.CmdUndo {
			gs.history.Push(gs.state)
		}
		if saveErr := gs.Save(); saveErr != nil {
			result.Message += fmt.Sprintf(" | save FAILED: %v", saveErr)
		}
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
	case game.CmdAcquire:
		return gs.acquireCompany(cmd.Params)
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
	case game.CmdUndo:
		return gs.Undo()
	// Private companies and turn order
	case game.CmdSetOrder:
		return gs.setOrder(cmd.Params)
	case game.CmdBuyPrivate:
		return gs.buyPrivateDirect(cmd.Params)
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
		// re-issue shares at the existing par. T13: the stale pre-float escrow
		// is wiped too, so a re-float cannot re-credit money that was never
		// released (escrow can linger from legacy saves / variant switches).
		comp.Status = ""
		comp.Floated = false
		comp.Cash = 0
		comp.Escrow = 0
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
		return game.NewResult(false, fmt.Sprintf("The loan pool has only %d loan(s) left", remaining), false)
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

// payInterest settles the interest due for the current OR.
//
// Path A (spec R3.1): the corporation first takes mandatory loans while its
// cash is short (each loan +$100, price 2 left, capped by share size and the
// shared pool), recomputing the debt as the rate bracket rises. If the debt is
// still unpayable the corporation is forced into liquidation (token 0l), its
// remaining treasury is handed to the president, and the president pays the
// full interest personally (cash → forced sales → bankruptcy). The loans stay
// outstanding for the Acquisition Round liquidation pot.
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

	var effects []string
	due := comp.InterestDue

	// Mandatory loans: take one at a time and recompute the debt, because the
	// pool rate can rise into a new bracket as loans are drawn.
	for comp.Cash < due {
		line, ok := gs.drawLoanInternal(comp, "for interest")
		if !ok {
			break
		}
		effects = append(effects, line)
		due = game.LoanInterestRate(gs.state.LoansTaken, gs.state.PlayerCountForLimit()) * comp.Loans
		comp.InterestDue = due
	}

	if comp.Cash >= due {
		comp.AdjustCash(-due)
		comp.InterestDue = 0
		msg := fmt.Sprintf("%s pays $%d interest", company, due)
		if len(effects) > 0 {
			msg += " after loans: " + strings.Join(effects, "; ")
		}
		res := game.NewResult(true, msg, true)
		res.Actor = company
		res.Effects = effects
		return res
	}

	// Interest failure (T2): force RED, hand the treasury to the president and
	// charge the full amount to them personally.
	handover := comp.Cash
	comp.Cash = 0
	comp.InterestDue = 0
	effects = append(effects, gs.forceLiquidation(comp)...)

	president := gs.presidentFor(company)
	if president != "" && handover > 0 {
		gs.state.Players[president].AdjustCash(handover)
		effects = append(effects, fmt.Sprintf("%s receives $%d remaining treasury", president, handover))
	}
	effects = append(effects, gs.coverLiquidationDeficit(company, due)...)

	msg := fmt.Sprintf("%s cannot pay $%d interest even after loans — forced into liquidation", company, due)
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
		for _, private := range gs.state.Privates {
			if private.Owner == name {
				worth += private.FaceValue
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

	// The 1846 private draft is retired: the table plays it physically and the
	// tracker records ownership with `buy <name>`.
	if roundType == game.RoundType("DRAFT") {
		return game.NewResult(false, "The private draft has been retired — acquire privates with `buy <name>`", false)
	}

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
		if incomeDetails != "" {
			msg += " | Income: " + incomeDetails
		}
		res := game.NewResult(true, msg, true)
		// Build the effects exactly once: this branch used to recreate the
		// result after the income details were appended, which re-appended
		// lockEffects on top of the discarded slice (and, once that
		// reassignment went away, would have emitted them twice).
		res.Effects = append(res.Effects, lockEffects...)
		if incomeDetails != "" {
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

	case game.RoundAR:
		// Acquisition round (18USA): the second M&A round, where 0a
		// corporations are acquired and 0l corporations liquidated. The
		// round/or counters are deliberately untouched.
		if !gs.rules().MAEnabled || !gs.rules().LiquidationEnabled {
			return game.NewResult(false, "Acquisition rounds are only available in 18USA", false)
		}
		gs.state.Round = game.RoundAR

		offerings := gs.acquisitionOrder()
		var orderEffects []string
		if len(offerings) > 0 {
			lines := make([]string, 0, len(offerings))
			for _, name := range offerings {
				lines = append(lines, fmt.Sprintf("%s ($%d)", name, gs.state.Companies[name].Value))
			}
			orderEffects = append(orderEffects, "Acquisition order: "+strings.Join(lines, " → "))
		}

		res := game.NewResult(true, "Next AR round", true)
		res.Effects = append(res.Effects, lockEffects...)
		res.Effects = append(res.Effects, orderEffects...)
		if len(orderEffects) > 0 {
			res.Message += " | " + strings.Join(orderEffects, "; ")
		}
		return res

	default:
		return game.NewResult(false, fmt.Sprintf("Unknown round type: %s (use SR, OR, MA or AR)", roundType), false)
	}
}

func (gs *GameService) payIncome() string {
	var details []string
	for _, player := range gs.state.Players {
		// T7: a bankrupt player has dropped out of the game and stops
		// collecting private income each OR. Ownership of the privates is
		// retained (income stops, ownership stays for display/scoring).
		if player.Bankrupt {
			continue
		}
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
		return game.NewResult(false, fmt.Sprintf("Unknown variant: %s (valid: %s)",
			variant, strings.Join(game.VariantNames(), ", ")), false)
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
