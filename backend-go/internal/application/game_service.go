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
	// skipLastCertExchange is set for the duration of one 1849 sale whose
	// presidency exchange uses two 10% certificates instead of the last
	// certificate, so syncPresidency1849 leaves the last certificate with the
	// new president.
	skipLastCertExchange bool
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
	history.Push(state, "")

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
	history.Push(state, "")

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
	_, reverted, ok := gs.history.Pop()
	prevSnapshot, ok := gs.history.Peek()
	if !ok {
		return game.NewResult(false, "Undo failed", false)
	}

	// The popped snapshot's label names the command this undo reverts: the
	// stack records the command at push time.
	undone := reverted
	if undone == "" {
		undone = "previous command"
	}

	// Clone before handing the snapshot out: it stays on the stack as the
	// target of the next undo, so the working state must not alias it
	// (the next command would otherwise mutate the historical snapshot).
	// The log goes back with it: the history shows what happened in the game,
	// so an undone command leaves no trace.
	gs.state = prevSnapshot.Clone()
	// Direct Undo() calls (TUI) bypass the Execute choke point; re-derive the
	// loan block from the restored snapshot.
	gs.state.RefreshLoanState()
	if saveErr := gs.Save(); saveErr != nil {
		// The in-memory revert succeeded but nothing persisted — surface the
		// failure instead of silently reporting a safe undo.
		result := game.NewResult(false, fmt.Sprintf("Undone: %s | save FAILED: %v", undone, saveErr), true)
		return result
	}

	return game.NewResult(true, "Undone: "+undone, true)
}

// useCurrency puts the game's own currency symbol in a result. The handlers
// write every amount with a dollar sign.
func (gs *GameService) useCurrency(result *game.Result) {
	symbol := string(gs.state.Currency)
	if symbol == "" || symbol == "$" {
		return
	}
	result.Message = strings.ReplaceAll(result.Message, "$", symbol)
	for i, effect := range result.Effects {
		result.Effects[i] = strings.ReplaceAll(effect, "$", symbol)
	}
}

// Execute processes a command
func (gs *GameService) Execute(cmd *game.Command) *game.Result {
	// E6: once the game is over only undo (and read-only scoring output) works.
	if gs.state.GameOver && cmd.Type != game.CmdUndo {
		return game.NewResult(false, "The game is over — only undo is available", false)
	}

	// 1849: snapshot before the command so a command that would break the
	// last-certificate invariant can be refused with no state change.
	var before1849 *game.State
	if gs.rules().LastCertificate && cmd.Type != game.CmdUndo {
		before1849 = gs.state.Clone()
	}
	topBefore := gs.state.EndgameTriggered
	mustSell := gs.sellFirstReminder(cmd)
	result := gs.executeCommand(cmd)
	if mustSell != "" && result.Success && result.StateChanged {
		result.Effects = append(result.Effects, mustSell)
	}
	if before1849 != nil && result.Success && result.StateChanged {
		if problem := gs.state.LastCertProblem(); problem != "" {
			gs.state = before1849
			result = game.NewResult(false, "Refused — it would break the last certificate rules ("+problem+")", false)
		}
	}
	if result.Success && result.StateChanged && gs.rules().Phases.Enabled && cmd.Type != game.CmdUndo {
		gs.afterCommand1849(cmd, before1849, result)
	}
	if result.Success && result.StateChanged && gs.rules().Chartered.Enabled && cmd.Type != game.CmdUndo {
		gs.afterCommand1862(result)
	}
	if result.Success && result.StateChanged && gs.is1860() && cmd.Type != game.CmdUndo {
		gs.afterCommand1860(cmd, topBefore, result)
	}
	if result.Success && result.StateChanged && cmd.Type != game.CmdUndo {
		gs.state.ResortOperatingQueue()
	}
	gs.useCurrency(result)
	if result.Success && result.StateChanged {
		result.Effects = append(result.Effects, gs.collectStationTokens()...)
		// Stock-round bookkeeping: an action moves the turn and the priority
		// deal. Runs before the snapshot is pushed so undo reverts it.
		gs.advanceSRPlayerAfterCommand(cmd, result)
		gs.state.RefreshCertCounts()
		// Single choke point for the derived loan block: every command that
		// moves LoansTaken or the player count passes through here, so the
		// broadcast snapshot can never go stale.
		gs.state.RefreshLoanState()
		if cmd.Type != game.CmdUndo {
			gs.appendLog(cmd, result)
		}
		// Undo already maintains the stack itself (the current state stays
		// on top); re-pushing here would insert a duplicate of the restored
		// state and make the next undo a no-op.
		if cmd.Type != game.CmdUndo {
			gs.history.Push(gs.state, undoLabel(cmd, result))
		}
		if saveErr := gs.Save(); saveErr != nil {
			// The command applied in memory (and is undoable), but the state
			// did not persist — report the command as failed so the user
			// never walks away believing the save is safe.
			result.Success = false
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

// undoneAction names a reverted log entry from its structured fields. Undo
// must not re-echo the stored summary: a save can hold pre-convention prose,
// and copying it into a fresh undo row would republish old wording instead of
// following the current message/effect convention. The command label plus the
// recorded actor identifies the action without quoting it.
func undoneAction(entry game.LogEntry) string {
	label := strings.ReplaceAll(entry.Command, "_", " ")
	if entry.Actor != "" {
		return entry.Actor + " " + label
	}
	return label
}

// undoLabel names a command for the undo stack: the same "actor action"
// form the undo report uses, captured at push time so each later undo can
// name the command it actually reverts.
func undoLabel(cmd *game.Command, result *game.Result) string {
	return undoneAction(game.LogEntry{
		Command: string(cmd.Type),
		Actor:   commandActor(cmd, result),
	})
}

// commandActor derives the acting player/company from the command params.
func commandActor(cmd *game.Command, result *game.Result) string {
	if result.Actor != "" {
		return result.Actor
	}
	// Game-level commands have no acting player or company. Their params may
	// carry a game identifier (option's `name`, phase, company order) that
	// must not leak into the log's Actor column.
	switch cmd.Type {
	case game.CmdSetOption, game.CmdSetPhase, game.CmdCorpOrder:
		return ""
	}
	for _, key := range []string{"buyer", "seller", "player", "entity", "from", "name", "company"} {
		if v, ok := cmd.Params[key].(string); ok && v != "" {
			return strings.ToUpper(v)
		}
	}
	return ""
}

// companyTokenParams lists the typed parameters that name an existing
// corporation for each command. Player-name parameters are deliberately absent:
// company resolution must never shadow a player token.
var companyTokenParams = map[game.CommandType][]string{
	game.CmdAddCompany:     {"name"},
	game.CmdSetPar:         {"company"},
	game.CmdSetValue:       {"company"},
	game.CmdSplitShares:    {"company"},
	game.CmdConvert:        {"company"},
	game.CmdTransferShares: {"company"},
	game.CmdLoan:           {"company"},
	game.CmdRepay:          {"company"},
	game.CmdInterest:       {"company"},
	game.CmdMarkRed:        {"company"},
	game.CmdClearRed:       {"company"},
	game.CmdCompanyDone:    {"company"},
	game.CmdLiquidate:      {"company", "acquirer"},
	game.CmdAcquire:        {"company", "acquirer"},
	game.CmdBuyShares:      {"company", "source"},
	game.CmdSellShares:     {"company"},
	game.CmdShortShares:    {"company"},
	game.CmdPayDividends:   {"company"},
	game.CmdPayRevenue:     {"company"},
	game.CmdMerge:          {"absorbed", "survivor"},
	// 1849 commands
	game.CmdIssueShares:       {"company"},
	game.CmdRedeemShares:      {"company"},
	game.CmdBuyPrivateCompany: {"buyer"},
	game.CmdBuyToken:          {"company", "target"},
	game.CmdEToken:            {"company"},
	game.CmdBankrupt:          {"company"},
	game.CmdLastCert:          {"company"},
	// 1862 commands
	game.CmdTokens:    {"company"},
	game.CmdTrainless: {"company"},
	game.CmdHudson:    {"company"},
	game.CmdRefinance: {"company"},
	// 1860 commands
	game.CmdBuyTrain:     {"company", "from"},
	game.CmdDiscardTrain: {"company"},
}

// mixedEntityTokenParams lists parameters that may name a player OR a
// corporation (`B&O cash +100`, `bo gives 50 to nw`, M&A `WPR buys 2 WPR`).
// Resolution is player-first: an exact player match wins before company
// resolution, so a company token can never shadow a player (the
// companyTokenParams rule) — and a player token is never fuzzy-matched.
var mixedEntityTokenParams = map[game.CommandType][]string{
	game.CmdAdjustCash:   {"entity"},
	game.CmdSetIncome:    {"entity"},
	game.CmdTransferCash: {"from", "to"},
	game.CmdBuyShares:    {"buyer"},
}

// resolveCompanyParams rewrites typed company tokens (bo, b&o, ny) to their
// canonical names before dispatch, so handlers and feedback always use B&O /
// NYC. Unknown tokens are left untouched (creation/not-found semantics stay
// with the handler); ambiguous prefixes return the candidate list.
func (gs *GameService) resolveCompanyParams(cmd *game.Command) *game.Result {
	for _, key := range companyTokenParams[cmd.Type] {
		raw, ok := cmd.Params[key].(string)
		if !ok || raw == "" {
			continue
		}
		name, candidates, resolved := gs.state.ResolveCompanyToken(raw)
		if resolved {
			cmd.Params[key] = name
			continue
		}
		if len(candidates) > 1 {
			return game.NewResult(false, fmt.Sprintf("%s is ambiguous — matches: %s (use a longer prefix)",
				strings.ToUpper(raw), strings.Join(candidates, ", ")), false)
		}
		if alias, ok := gs.state.CompanyAlias(raw); ok {
			cmd.Params[key] = alias // a new company starts under this name
		}
	}

	// Mixed-entity parameters: resolve company tokens the same way, but an
	// exact player match wins and skips resolution entirely (player tokens
	// must never be shadowed by, or fuzzy-matched into, companies).
	for _, key := range mixedEntityTokenParams[cmd.Type] {
		raw, ok := cmd.Params[key].(string)
		if !ok || raw == "" {
			continue
		}
		token := strings.ToUpper(strings.TrimSpace(raw))
		if _, isPlayer := gs.state.Players[token]; isPlayer {
			continue
		}
		name, candidates, resolved := gs.state.ResolveCompanyToken(raw)
		if resolved {
			cmd.Params[key] = name
			continue
		}
		if len(candidates) > 1 {
			return game.NewResult(false, fmt.Sprintf("%s is ambiguous — matches: %s (use a longer prefix)",
				strings.ToUpper(raw), strings.Join(candidates, ", ")), false)
		}
	}
	return nil
}

func (gs *GameService) executeCommand(cmd *game.Command) *game.Result {
	if res := gs.resolveCompanyParams(cmd); res != nil {
		return res
	}
	if gs.is1860() {
		return gs.execute1860(cmd)
	}
	if _, ok := cmd.Params["subsidy"]; ok {
		return game.NewResult(false, "The subsidy keyword is only available in 1860", false)
	}
	if getBool(cmd.Params, "noroute") {
		return game.NewResult(false, "The noroute keyword is only available in 1860", false)
	}
	switch cmd.Type {
	case game.CmdInvalid:
		return game.NewResult(false, "Invalid command: "+getString(cmd.Params, "error"), false)
	case game.CmdAddPlayer:
		return gs.addPlayer(cmd.Params)
	case game.CmdRemovePlayer:
		return gs.removePlayer(cmd.Params)
	case game.CmdPass:
		return gs.passTurn(cmd.Params)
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
	case game.CmdClearRed:
		return gs.clearCompanyRed(cmd.Params)
	case game.CmdCompanyDone:
		return gs.markCompanyDone(cmd.Params)
	case game.CmdLiquidate:
		return gs.liquidateCompany(cmd.Params)
	case game.CmdAcquire:
		return gs.acquireCompany(cmd.Params)
	case game.CmdEndGame:
		return gs.endGame(cmd.Params)
	case game.CmdConvert:
		return gs.convertCompany(cmd.Params)
	case game.CmdMerge:
		if gs.rules().Chartered.Enabled {
			return gs.merge1862(cmd.Params)
		}
		if getBool(cmd.Params, "norun") {
			return game.NewResult(false, "The norun keyword is only available in 1862", false)
		}
		if len(getOptionChoices(cmd.Params)) > 0 {
			return game.NewResult(false, "Option choices are only available in 1862", false)
		}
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
	case game.CmdUndo:
		return gs.Undo()
	// Private companies and turn order
	case game.CmdRetiredSetOrder:
		return game.NewResult(false, "`set-order` is retired — the private draft was removed; turn order follows player registration order (`player <name>` adds players in seat order)", false)
	case game.CmdBuyPrivate:
		return gs.buyPrivateDirect(cmd.Params)
	case game.CmdClosePrivates:
		return gs.closeAllPrivates()
	case game.CmdSetTurnOrder:
		return gs.setTurnOrder(cmd.Params)
	// 1849 engine commands
	case game.CmdSetPhase:
		return gs.setPhase1849(cmd.Params)
	case game.CmdCorpOrder:
		return gs.corporder(cmd.Params)
	case game.CmdSetOption:
		return gs.setOption(cmd.Params)
	case game.CmdIssueShares:
		return gs.issueShares(cmd.Params)
	case game.CmdRedeemShares:
		return gs.redeemShares(cmd.Params)
	case game.CmdBuyPrivateCompany:
		return gs.buyPrivateCompany(cmd.Params)
	case game.CmdBuyToken:
		return gs.buyToken(cmd.Params)
	case game.CmdEToken:
		return gs.buyEToken(cmd.Params)
	case game.CmdBankrupt:
		if gs.rules().Chartered.Enabled {
			return gs.bankrupt1862(cmd.Params)
		}
		return gs.bankrupt1849(cmd.Params)
	case game.CmdRescue:
		return gs.rescue1849(cmd.Params)
	case game.CmdLastCert:
		return gs.lastCert1849(cmd.Params)
	// 1862 engine commands
	case game.CmdTokens:
		return gs.tokens1862(cmd.Params)
	case game.CmdTrainless:
		return gs.trainless1862(cmd.Params)
	case game.CmdHudson:
		return gs.hudson1862(cmd.Params)
	case game.CmdRefinance:
		return gs.refinance1862(cmd.Params)
	case game.CmdLNER:
		return gs.lner1862(cmd.Params)
	// 1860 engine commands
	case game.CmdExchange, game.CmdBuyTrain, game.CmdDiscardTrain:
		return game.NewResult(false, "This command is only available in 1860", false)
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

	if name == game.PoolOwner || name == game.RedeemedOwner {
		return game.NewResult(false, name+" is a reserved owner name", false)
	}

	// E1: once the game has started the roster is frozen (cert limits depend
	// on the player count).
	if gs.state.PlayerCount > 0 {
		return game.NewResult(false, fmt.Sprintf("Players are locked at %d (the game has started)", gs.state.PlayerCount), false)
	}

	oldLimit := gs.companyLimitNow1849()
	player := entity.NewPlayer(name, cash)
	player.Color = gs.assignPlayerColor()
	gs.state.AddPlayer(player)

	// Turn order follows registration order now that `set_order` is retired.
	gs.state.TurnOrder = append(gs.state.TurnOrder, name)
	if gs.state.PriorityDeal == "" {
		gs.state.PriorityDeal = name
	}

	res := game.NewResult(true, fmt.Sprintf("Player %s created with $%d", name, cash), true)
	res.Effects = append(gs.followRosterBank(), gs.refitStartOrder1849(oldLimit)...)
	return res
}

// followRosterBank keeps a preset bank that depends on the player count (1846)
// in step with a roster that still changes before play.
func (gs *GameService) followRosterBank() []string {
	if gs.state.PlayerCount > 0 || gs.state.BankSize == 0 || len(gs.rules().Presets.BankByPlayers) == 0 {
		return nil
	}
	bank := gs.applyBankPreset(len(gs.state.Players))
	if bank == 0 {
		return nil
	}
	return []string{fmt.Sprintf("Bank $%d for %d players", bank, len(gs.state.Players))}
}

func (gs *GameService) removePlayer(params map[string]interface{}) *game.Result {
	name := strings.ToUpper(getString(params, "name"))

	if _, exists := gs.state.Players[name]; !exists {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", name), false)
	}

	seats := gs.state.TurnOrder
	oldLimit := gs.companyLimitNow1849()
	gs.state.RemovePlayer(name)

	// 1862: the 30% presidency threshold replaces the generic holder refresh.
	if gs.rules().Chartered.Enabled {
		res := game.NewResult(true, fmt.Sprintf("Player %s removed", name), true)
		res.Effects = gs.repairPresidencies1862(name)
		return res
	}

	// POOL move: shares leaving a player can change presidencies.
	// A tie goes clockwise from the leaving president (1846 5.24, 1830 4.4), so
	// their seat still counts while the presidencies move.
	remaining := gs.state.TurnOrder
	gs.state.TurnOrder = seats
	var effects []string
	for companyName := range gs.state.Companies {
		effects = append(effects, gs.refreshCompanyHoldings(companyName)...)
	}
	gs.state.TurnOrder = remaining
	effects = append(effects, gs.followRosterBank()...)
	if gs.rules().LastCertificate {
		// 1849: a removed last-certificate holder hands the designation on.
		gs.state.RepairLastCert()
		effects = append(effects, gs.refitStartOrder1849(oldLimit)...)
	}

	res := game.NewResult(true, fmt.Sprintf("Player %s removed", name), true)
	res.Effects = append(res.Effects, effects...)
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

	if msg := gs.companyNameTaken(name); msg != "" {
		return game.NewResult(false, msg, false)
	}

	if gs.rules().Market.Active() {
		return game.NewResult(false, fmt.Sprintf("%s must set a par first (use: %s par <amount>)", name, name), false)
	}

	company := entity.NewCompany(name, cash, shareSize)
	var colorEffects []string
	if !gs.state.AssignVariantColor(company) {
		colorEffects = append(colorEffects,
			fmt.Sprintf("%s is not an official %s ticker — no canonical color (check the spelling)", name, gs.rules().Variant))
	}
	gs.state.AddCompany(company)

	// F1: floating a company is a game action — the variant freezes here.
	lockEffects := gs.lockRoster()

	// Set treasury shares based on SharesToBank setting
	if !gs.state.SharesToBank {
		gs.state.AddShares(name, name, shareSize)
		res := game.NewResult(true, fmt.Sprintf("Company %s floated with $%d (%d %s to treasury)", name, cash, shareSize, plural(shareSize, "share", "shares")), true)
		res.Effects = append(res.Effects, lockEffects...)
		res.Effects = append(res.Effects, colorEffects...)
		return res
	}

	res := game.NewResult(true, fmt.Sprintf("Company %s floated with $%d (%d %s to bank)", name, cash, shareSize, plural(shareSize, "share", "shares")), true)
	res.Effects = append(res.Effects, lockEffects...)
	res.Effects = append(res.Effects, colorEffects...)
	return res
}

// companyNameTaken rejects company names that would be confused with another
// share owner: players and the bank.
func (gs *GameService) companyNameTaken(name string) string {
	if _, exists := gs.state.Players[name]; exists {
		return fmt.Sprintf("%s is already a player", name)
	}
	if name == game.PoolOwner || name == game.RedeemedOwner || name == "BANK" {
		return name + " is a reserved owner name"
	}
	return ""
}

// floatCompanyMarket handles the compatibility `float 0 [size]` command in
// par-based market variants. Par issues the IPO shares and buys drive
// AutoFloatOnBuy, so this command never forces a float: it may resize unsold
// shares and otherwise explains that floating is automatic.
func (gs *GameService) floatCompanyMarket(name string, cash, shareSize int) *game.Result {
	comp := gs.state.Companies[name]

	// 1862: a corporation starts and floats with par (and the token choice at
	// 50%), never through the tracker's float command.
	if gs.rules().Chartered.Enabled {
		return game.NewResult(false, fmt.Sprintf("%s starts and floats with par — use: %s par <price> <president> [unchartered]", name, name), false)
	}

	// 1849: a company starts and floats with its par (president certificate),
	// never through the tracker's float command.
	if gs.rules().LastCertificate {
		return game.NewResult(false, fmt.Sprintf("%s starts and floats with par — use: %s par <price> <president>", name, name), false)
	}

	// F18: every rejection must be decided BEFORE any shell mutation. A
	// rejected command is not snapshotted, so resetting the shell first would
	// leave a corrupt liquidated corporation that `undo` cannot restore.
	if cash != 0 {
		return game.NewResult(false, fmt.Sprintf("%s float: market variants are capitalized from share sales — use: %s float 0 <size>", name, name), false)
	}
	if comp.MarketPos == game.NotOnMarket || comp.Par == 0 {
		return game.NewResult(false, fmt.Sprintf("%s must set a par first (use: %s par <amount>)", name, name), false)
	}
	resize := shareSize > 0 && shareSize != comp.ShareSize
	if resize && gs.sharesSold(name) {
		return game.NewResult(false, fmt.Sprintf(
			"%s shares have already been sold — the share size cannot change (use M&A conversion to grow)", name), false)
	}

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

	rules := gs.rules()
	if resize {
		effects := gs.resizeUnsoldIPO(comp, shareSize)
		effects = append(effects, gs.lockRoster()...)
		if comp.Floated {
			res := game.NewResult(true, fmt.Sprintf("%s already floated at par $%d — share size %d (unsold shares re-issued)",
				name, comp.Par, comp.ShareSize), true)
			res.Actor = name
			res.Effects = effects
			return res
		}
		res := game.NewResult(true, fmt.Sprintf(
			"%s share size %d (unsold shares re-issued); floating is automatic — %s",
			name, comp.ShareSize, gs.floatRuleDescription(rules, comp)), true)
		res.Actor = name
		res.Effects = effects
		return res
	}

	if comp.Floated {
		return game.NewResult(true, fmt.Sprintf("%s already floated at par $%d (%d %s)", name, comp.Par, comp.ShareSize, plural(comp.ShareSize, "share", "shares")), true)
	}
	return game.NewResult(true, fmt.Sprintf(
		"%s float: floating is automatic — %s", name, gs.floatRuleDescription(rules, comp)), true)
}

// floatRuleDescription states when a corporation floats, for the `float`
// compatibility command's message.
func (gs *GameService) floatRuleDescription(rules game.RulesProfile, comp *entity.Company) string {
	if rules.Float.FloatByCert {
		return fmt.Sprintf("%s floats when the president holds %d %s",
			comp.Name, floatCertShares(comp.ShareSize), plural(floatCertShares(comp.ShareSize), "share", "shares"))
	}
	if rules.Market.IPOSeparate {
		return fmt.Sprintf("%s floats when %d%% of shares have been bought from the initial offering", comp.Name, rules.Float.Percent)
	}
	return fmt.Sprintf("%s floats when %d%% of shares are player-held", comp.Name, rules.Float.Percent)
}

// sharesSold reports whether any share of company has left the IPO channel
// (bank pool or company treasury) for a player or corporation.
func (gs *GameService) sharesSold(company string) bool {
	for _, short := range gs.state.Shorts {
		if short.Company == company && short.Count > 0 {
			return true
		}
	}
	for _, share := range gs.state.Shares {
		if share.Company != company || share.Count <= 0 {
			continue
		}
		switch share.Owner {
		case game.PoolOwner, company, game.RedeemedOwner:
			continue
		}
		return true
	}
	return false
}

// resizeUnsoldIPO reissues a currently unsold corporation at a new share size:
// the company's unsold stock is cleared and the new size is issued through the
// profile's channel. Built-in channels all possess the shares in the company
// itself (escrow or treasury), so one clear-then-issue step covers them.
func (gs *GameService) resizeUnsoldIPO(comp *entity.Company, newSize int) []string {
	if held := gs.state.GetSharesHeld(comp.Name, comp.Name); held > 0 {
		gs.state.AddShares(comp.Name, comp.Name, -held)
	}

	old := comp.ShareSize
	comp.ShareSize = newSize
	gs.state.IssueInitialShares(comp)
	return []string{fmt.Sprintf("%s share size %d → %d", comp.Name, old, newSize)}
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
	if comp.Status == game.CompanyStatusLiquidated ||
		(gs.rules().Market.Active() && comp.MarketPos == game.NotOnMarket) {
		return game.NewResult(false, fmt.Sprintf("%s is not on the stock market", company), false)
	}
	if value < 0 {
		return game.NewResult(false, "Value cannot be negative", false)
	}

	// Manual override (user ruling 2026-11-29): the table is the authority
	// when the tracker's logic and the game disagree, so the price is always
	// manually adjustable. On a market variant with the company on the market
	// the requested price snaps DOWN to the nearest printed cell and the
	// token moves there — later movements and SR-end logic read the corrected
	// position, not the stale one.
	if gs.rules().Market.Active() && comp.MarketPos != game.NotOnMarket {
		ops := gs.rules().Ops()
		if !ops.Valid() {
			comp.SetValue(value)
			return game.NewResult(true, fmt.Sprintf("%s value set to $%d", company, value), true)
		}
		pos, snapped := ops.SnapDown(value)
		if ops.SnapDownFrom != nil {
			pos, snapped = ops.SnapDownFrom(value, comp.MarketPos)
		}
		old := comp.Value
		if pos != comp.MarketPos {
			gs.setMarketPos(comp, pos) // a token that stays keeps its place in the order
		}
		comp.SetValue(snapped)
		if gs.is1849() {
			// Manual `value` is a correction: it sets the reached flag to
			// whether the corrected price is 377, so a mistyped 377 corrected
			// down does not doom the game and setting 377 by hand counts.
			comp.Reached377 = ops.Zones(pos).Endgame
		}
		if gs.is1862() && !ops.Zones(pos).Endgame {
			gs.correctTopReached1862(company)
		}
		res := game.NewResult(true, fmt.Sprintf("%s value manually set $%d → $%d (market position %d)",
			company, old, snapped, pos), true)
		if effects := gs.closeIfZero(comp); len(effects) > 0 {
			res.Effects = append(res.Effects, effects...)
		}
		return res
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

	// 1862 runs its own par flow: chartered (p cells) vs unchartered (r∪p),
	// bid, 30% director certificate and unchartered treasury.
	if rules.Chartered.Enabled {
		return gs.setPar1862(company, params, rules)
	}

	minPar := rules.Market.MinPar
	if minPar <= 0 {
		minPar = game.MinParPrice
	}
	if amount < minPar {
		return game.NewResult(false, fmt.Sprintf("Par must be at least $%d", minPar), false)
	}

	// Optional corporation size at par: 18USA phases print 2/5/10-share
	// corporations, while grid variants only use 10-share corporations. The
	// profile's ShareSizes is the authority; phase-gated availability is not
	// enforced (simplification).
	size := getInt(params, "size")
	if size != 0 {
		allowed := rules.Presets.ShareSizes
		if len(allowed) == 0 {
			allowed = []int{10}
		}
		valid := false
		for _, candidate := range allowed {
			if candidate == size {
				valid = true
				break
			}
		}
		if !valid {
			return game.NewResult(false, fmt.Sprintf("%s par: share size must be %s (got %d)",
				company, formatSizeMenu(allowed), size), false)
		}
	}

	// Optional par-issuer: the player opening the IPO becomes president.
	president := strings.ToUpper(getString(params, "president"))
	if president != "" {
		if _, ok := gs.state.Players[president]; !ok {
			return game.NewResult(false, fmt.Sprintf("Player %s not found", president), false)
		}
	}
	// Optional auction starter: play continues to their left.
	if starter := strings.ToUpper(getString(params, "starter")); starter != "" {
		if _, ok := gs.state.Players[starter]; !ok {
			return game.NewResult(false, fmt.Sprintf("Player %s not found", starter), false)
		}
	}

	if _, started := gs.state.Companies[company]; !started {
		if why := gs.state.OutOfPlay(company); why != "" {
			return game.NewResult(false, why, false)
		}
	}

	idx, par, ok := ops.SnapPar(amount)
	if !ok {
		return game.NewResult(false, fmt.Sprintf("%s par must be one of %s", rules.Variant,
			formatParMenu(rules.ParMenu())), false)
	}

	// 1849 runs its own par flow: president certificate, token fee, RSA, start
	// order and the phase-limited par menu.
	if rules.LastCertificate {
		return gs.setPar1849(company, params, rules, idx, par)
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

	plannedSize := rules.Presets.DefaultShareSize
	if plannedSize <= 0 {
		plannedSize = 10
	}
	if size > 0 {
		plannedSize = size
	}

	// Full-capitalization par buys the president certificate immediately. Check
	// the cash before creating anything so a failed par leaves no partial
	// corporation behind. (Plain re-par of an existing company keeps its old
	// no-purchase behavior; only new/re-opened shells buy the certificate.)
	//
	// F18: every rejection is decided BEFORE the liquidated shell is reset.
	// Rejected commands are not snapshotted, so resetting first (and then
	// failing the president-certificate cash check) left a partially wiped
	// shell that `undo` could not restore.

	comp, exists := gs.state.Companies[company]
	if !exists {
		if msg := gs.companyNameTaken(company); msg != "" {
			return game.NewResult(false, msg, false)
		}
	}
	reopened := exists && comp.Status == game.CompanyStatusLiquidated
	newCorporation := !exists || reopened
	// 1830 and 1889: whoever takes the president's certificate sets the par
	// price, even when a share that came with a private company is out already.
	opensGrid := rules.Market.IPOSeparate && exists && !comp.Floated && comp.President == "" &&
		comp.Escrow == 0 && gs.state.GetPoolShares(company) == 0
	buysCertificate := president != "" && rules.Float.Mode == game.FloatFull && (newCorporation || opensGrid)
	// A repeated par that would change nothing is a no-op: the command must not
	// re-log an entry (double-submitted par commands used to append a second
	// history row) nor broadcast a state change. Only an actual par/size/seat
	// change proceeds.
	if !newCorporation && comp.Par == par && comp.MarketPos == idx && comp.Value == par &&
		(size == 0 || size == comp.ShareSize) &&
		(president == "" || comp.President == president) {
		res := game.NewResult(true, fmt.Sprintf("%s par already set to $%d", company, par), false)
		res.Actor = company
		return res
	}
	if buysCertificate {
		certShares := presidentialCertShares(rules, plannedSize)
		if issuer := gs.state.Players[president]; issuer != nil && issuer.Cash < certShares*par {
			return game.NewResult(false, fmt.Sprintf(
				"%s needs $%d to open %s at par $%d (%d-share president certificate)",
				president, certShares*par, company, par, certShares), false)
		}
		if msg := gs.newCorporationPurchaseBlock(president, company, idx, plannedSize, certShares); msg != "" {
			return game.NewResult(false, msg, false)
		}
	}
	if !newCorporation && size > 0 && size != comp.ShareSize {
		return game.NewResult(false, fmt.Sprintf(
			"%s is already a %d-share corporation — re-par cannot change the size (use: %s float 0 %d before shares are sold, or M&A conversion)",
			company, comp.ShareSize, company, size), false)
	}
	// In 1830 and 1889 shares in the pool were sold too: a removed president
	// leaves the certificate there.
	if !newCorporation && !opensGrid && (comp.Floated || gs.sharesSold(company) || rules.Market.IPOSeparate) {
		return game.NewResult(false, fmt.Sprintf(
			"%s is already trading — its par cannot change (use: %s value <price> to correct the price)", company, company), false)
	}

	before := gs.state.Clone()
	// F1: setting a par is a game action — freeze the variant (the roster lock
	// stays tied to trading so the roster can still be completed).
	gs.state.LockVariant()

	var lockEffects []string
	if reopened {
		// A liquidated corporation can start over at a fresh par. Re-open the
		// shell as a new corporation: wipe the terminal state and any legacy
		// records so the par (which now issues the IPO shares) starts clean.
		comp.Status = ""
		comp.Floated = false
		comp.Cash = 0
		comp.Escrow = 0
		comp.Loans = 0
		comp.InterestDue = 0
		comp.President = ""
		comp.Secure = false
		comp.Operated = false
		comp.Income = 0
		comp.LastRevenue = 0
		gs.state.ClearCompanyShares(company)
		gs.state.ClearCompanyShorts(company)
	}
	if newCorporation {
		// Paring a not-yet-floated company creates its record and issues its
		// initial shares to the variant's IPO channel.
		//
		// Simplifications (merger.go style):
		//   - Phase-gated corporation sizes are not enforced: 18USA phases 2/3
		//     allow 2-share, phase 4 5-share, phase 6+ 10-share; the tracker
		//     accepts any profile-listed size (18USA 2/5/10). Size growth
		//     beyond that happens via M&A conversion.
		//   - Full-capitalization variants (1830/1889) keep the real escrow
		//     flow: par issues the IPO shares, an optional president buys the
		//     president certificate at par, and the 60%/50% buy threshold
		//     releases shareSize × par into the treasury.
		//   - Incremental variants capitalize through the IPO channel: 1846
		//     floats on the president certificate (20%), 18USA when the
		//     president holds the 2-share president certificate.
		//   - The real stock round records one combined par+buy step; the
		//     tracker records par first, then the (automatic) president buy.
		shareSize := plannedSize
		comp = entity.NewCompany(company, 0, shareSize)
		gs.state.AddCompany(comp)
		gs.state.IssueInitialShares(comp)
		lockEffects = gs.lockRoster()
		if gs.state.Round == game.RoundSR {
			gs.state.SaleBundles[formedKey(company)] = gs.roundToken()
		}
	}
	gs.setMarketPos(comp, idx)
	comp.Par = par
	comp.Value = par
	var colorEffects []string
	if !gs.state.AssignVariantColor(comp) {
		// A ticker outside the palette gets no canonical color (the display
		// renders a grey fallback) — in practice this is a ticker typo that
		// just created a ghost corporation. Say so immediately instead of
		// letting the table discover the uncolored chip later.
		colorEffects = append(colorEffects,
			fmt.Sprintf("%s is not an official %s ticker — no canonical color (ghost company? check the spelling)", company, rules.Variant))
	}

	var presidentBuy *game.Result
	presidentAssigned := false
	if president != "" {
		if buysCertificate {
			// 1830/1889: the paring player buys the president certificate as
			// part of par. This reuses buyShares so the escrow payment,
			// presidency and auto-float machinery stay identical to a manual
			// IPO buy.
			certShares := presidentialCertShares(rules, comp.ShareSize)
			presidentBuy = gs.buyShares(map[string]interface{}{
				"buyer":   president,
				"company": company,
				"count":   certShares,
				"price":   par,
				"source":  company,
			})
			if !presidentBuy.Success {
				// No par survives a failed president-certificate purchase.
				gs.state = before
				return game.NewResult(false, fmt.Sprintf("%s par aborted: %s", company, presidentBuy.Message), false)
			}
			presidentAssigned = true
		} else if rules.Float.FloatByCert {
			// 18USA keeps the par-designated president (float happens on the
			// president-certificate purchase). 1846 leaves the seat vacant so
			// the first buy (the president certificate) takes it and drives the
			// 20% auto-float.
			comp.President = president
			presidentAssigned = true
		}
	}

	msg := fmt.Sprintf("%s par set to $%d", company, par)
	res := game.NewResult(true, msg, true)
	res.Actor = company
	res.Effects = append(res.Effects, lockEffects...)
	res.Effects = append(res.Effects, colorEffects...)
	res.Effects = append(res.Effects, fmt.Sprintf("%s opens at market position %d", company, idx))
	if newCorporation && rules.Float.FloatByCert {
		res.Effects = append(res.Effects, fmt.Sprintf("%s issued %d %s to its treasury", company, comp.ShareSize, plural(comp.ShareSize, "share", "shares")))
	}
	if presidentBuy != nil {
		res.Effects = append(res.Effects, presidentBuy.Message)
		res.Effects = append(res.Effects, presidentBuy.Effects...)
	} else if presidentAssigned {
		res.Effects = append(res.Effects, fmt.Sprintf("%s becomes president of %s", president, company))
	}
	return res
}

// newCorporationPurchaseBlock runs the buyShares purchase checks a par would
// hit for its president certificate BEFORE the corporation exists, so a
// refused par changes nothing. It mirrors checkPurchaseLimits/CertCountAfter
// for a newly created corporation of shareSize at market position idx.
func (gs *GameService) newCorporationPurchaseBlock(player, company string, idx, shareSize, shares int) string {
	if _, isPlayer := gs.state.Players[player]; !isPlayer {
		return ""
	}
	rules := gs.rules()
	if rules.Market.NoRebuySameSR {
		if gs.state.SaleBundles[saleKey(player, company)] == gs.saleToken() {
			return fmt.Sprintf("%s sold %s this stock round and cannot buy it back until the next stock round", player, company)
		}
	}
	if rules.ShortsEnabled {
		if msg := gs.shortPurchaseBan(player, company); msg != "" {
			return msg
		}
	}
	exempt, noCert := false, false
	if ops := rules.Ops(); ops.Valid() {
		zones := ops.Zones(idx)
		exempt = zones.UnlimitedHold || zones.MultipleBuy
		noCert = exempt || zones.NoCertLimit
	}
	limit := gs.effectiveCertLimit()
	if limit <= 0 {
		return ""
	}
	if !noCert {
		added := shares
		cover := rules.Certs.PresidentCertShares
		if cover <= 0 {
			cover = 2
		}
		if cover > shareSize {
			cover = shareSize
		}
		if shares >= cover {
			added -= cover - 1
		}
		current := gs.state.GetCertCount(player)
		if current+added > limit {
			return fmt.Sprintf("%s would hold %d certificates (currently %d, limit %d)",
				player, current+added, current, limit)
		}
	}
	if !exempt {
		percent := rules.Presidency.MaxOwnershipPercent
		if gs.state.PlayerCountForLimit() == 2 && rules.Presidency.MaxOwnershipTwoPlayerPercent > 0 {
			percent = rules.Presidency.MaxOwnershipTwoPlayerPercent
		}
		if percent > 0 {
			capShares := (shareSize*percent + 99) / 100
			if shares > capShares {
				return fmt.Sprintf("%s cannot hold more than %d %s %s (max ownership %d%%, would hold %d)",
					player, capShares, company, plural(capShares, "share", "shares"), percent, shares)
			}
		}
	}
	return ""
}

// presidentialCertShares returns the number of shares in the president
// certificate for a corporation of shareSize (20% rounded up, at least one).
func presidentialCertShares(rules game.RulesProfile, shareSize int) int {
	percent := rules.Presidency.CertPercent
	if percent <= 0 {
		percent = 20
	}
	shares := (shareSize*percent + 99) / 100
	if shares < 1 {
		shares = 1
	}
	if shares > shareSize {
		shares = shareSize
	}
	return shares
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

// formatSizeMenu renders legal share sizes as "2, 5 or 10".
func formatSizeMenu(sizes []int) string {
	switch len(sizes) {
	case 0:
		return "10"
	case 1:
		return fmt.Sprintf("%d", sizes[0])
	case 2:
		return fmt.Sprintf("%d or %d", sizes[0], sizes[1])
	default:
		parts := make([]string, 0, len(sizes))
		for _, size := range sizes {
			parts = append(parts, fmt.Sprintf("%d", size))
		}
		return strings.Join(parts[:len(parts)-1], ", ") + " or " + parts[len(parts)-1]
	}
}

// takeLoan issues loans to a corporation (18USA): $100 each, capped by the
// share count and the shared pool; each loan moves the price 2 left.
func (gs *GameService) takeLoan(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")

	// 1849: the `loan` verb issues the fixed-value bond.
	if gs.rules().Bonds.Enabled {
		return gs.takeBond1849(params)
	}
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
	if comp.Status == game.CompanyStatusLiquidated || comp.Status == game.CompanyStatusRed {
		return game.NewResult(false, fmt.Sprintf("%s is in liquidation — it cannot take loans", company), false)
	}

	maxLoans := gs.state.MaxLoansFor(company)
	if comp.Loans+count > maxLoans {
		return game.NewResult(false, fmt.Sprintf("%s can hold at most %d loans (has %d, share size %d)",
			company, maxLoans, comp.Loans, comp.ShareSize), false)
	}

	remaining := gs.state.LoanPoolSize() - gs.state.LoansTaken
	if count > remaining {
		return game.NewResult(false, fmt.Sprintf("The loan pool has only %d %s left", remaining, plural(remaining, "loan", "loans")), false)
	}

	// A loan drawn during the operating round accrues the frozen OR rate right
	// away: 18xx charges the OR-start rate on the loans outstanding at the
	// end of the corporation's turn, so waiting for the next OR would make the
	// loan free for this round (g_1817/game.rb#interest_owed). Only loans taken
	// BEFORE the interest step accrue — once the corporation has paid interest
	// this OR (§12.8), later loans are charged from the next OR.
	accrued := 0
	if gs.state.Round == game.RoundOR && !gs.interestPaidThisOR(company) {
		accrued = gs.state.FrozenInterestRate() * count
	}

	comp.Loans += count
	gs.state.LoansTaken += count
	comp.AdjustCash(game.LoanValue * count)
	comp.InterestDue += accrued
	gs.noteLoanTaken(company)
	gs.state.RefreshLoanState()

	res := game.NewResult(true, fmt.Sprintf("%s takes %d %s (+$%d)",
		company, count, plural(count, "loan", "loans"), game.LoanValue*count), true)
	res.Actor = company
	if line, moved := gs.moveMarketPrice(comp, -2*count); moved {
		res.Effects = append(res.Effects, line)
	}
	res.Effects = append(res.Effects, fmt.Sprintf("loan pool: %d left",
		gs.state.LoanPoolSize()-gs.state.LoansTaken))
	return res
}

// repayLoan repays loans: cash out, pool returned, price 2 right per loan.
func (gs *GameService) repayLoan(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	count := getInt(params, "count")

	// 1849: the `repay` verb redeems the fixed-value bond.
	if gs.rules().Bonds.Enabled {
		return gs.repayBond1849(params)
	}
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
		return game.NewResult(false, fmt.Sprintf("%s has only %d %s to repay", company, comp.Loans, plural(comp.Loans, "loan", "loans")), false)
	}
	cost := game.LoanValue * count
	if comp.Cash < cost {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d to repay %d %s (has $%d)", company, cost, count, plural(count, "loan", "loans"), comp.Cash), false)
	}

	// §12.8/§12.9: interest is paid on every loan before any is repaid, and a
	// company that borrowed this operating round cannot repay at all.
	if gs.state.Round == game.RoundOR {
		if gs.state.SaleBundles[loanKey(company)] == gs.setToken() {
			return game.NewResult(false, fmt.Sprintf("%s took a loan this operating round — it cannot repay loans until the next one", company), false)
		}
		if comp.InterestDue > 0 {
			return game.NewResult(false, fmt.Sprintf("%s must pay its $%d interest before repaying loans", company, comp.InterestDue), false)
		}
	}

	comp.AdjustCash(-cost)
	comp.Loans -= count
	gs.state.LoansTaken -= count
	gs.state.RefreshLoanState()

	res := game.NewResult(true, fmt.Sprintf("%s repays %d %s (-$%d)",
		company, count, plural(count, "loan", "loans"), cost), true)
	res.Actor = company
	if line, moved := gs.moveMarketPrice(comp, 2*count); moved {
		res.Effects = append(res.Effects, line)
	}
	res.Effects = append(res.Effects, fmt.Sprintf("loan pool: %d left",
		gs.state.LoanPoolSize()-gs.state.LoansTaken))
	return res
}

// settleInterestDue carries out a corporation's outstanding interest payment:
// mandatory auto-loans while the treasury is short, then the payment. ok=false
// means even the loan capacity could not cover the debt — the corporation was
// forced into liquidation and the president charged personally. The effects
// list carries the whole cascade (auto-loan lines, the liquidation handover,
// bankruptcy-end lines last).
func (gs *GameService) settleInterestDue(comp *entity.Company) (effects []string, ok bool, due int) {
	due = comp.InterestDue
	// The OR-start rate is frozen for the whole operating round: an interest
	// auto-loan adds a loan and raises the count, but the payment is still
	// priced at the rate fixed when the OR began (g_1817 @interest_fixed).
	rate := gs.state.FrozenInterestRate()

	// Mandatory loans: take one at a time until the treasury covers the debt.
	// Each draw accrues the frozen rate on the new loan, and the debt is
	// recomputed at that same frozen rate.
	for comp.Cash < due {
		line, drew := gs.drawLoanInternal(comp, "for interest")
		if !drew {
			break
		}
		effects = append(effects, line)
		// The new loan owes interest too; unpaid earlier interest stays due.
		due += rate
		comp.InterestDue = due
	}

	if comp.Cash >= due {
		comp.AdjustCash(-due)
		comp.InterestDue = 0
		gs.noteInterestPaid(comp.Name)
		return effects, true, due
	}

	// Interest failure (T2): force RED, hand the treasury to the president and
	// charge the full amount to them personally.
	comp.InterestDue = 0
	gs.noteInterestPaid(comp.Name)
	effects = append(effects, gs.forceLiquidation(comp)...)

	if president := gs.state.Players[comp.President]; president != nil && comp.Cash > 0 {
		president.AdjustCash(comp.Cash)
		effects = append(effects, fmt.Sprintf("%s receives $%d remaining treasury", president.Name, comp.Cash))
		comp.Cash = 0
	}
	effects = append(effects, gs.coverLiquidationDeficit(comp, due, true)...)

	if line, endEffects := gs.checkBankruptcyEnd(); line != "" {
		effects = append(effects, line)
		effects = append(effects, endEffects...)
	}
	return effects, false, due
}

// payInterest settles the interest due for the current OR.
//
// Path A (spec R3.1): the corporation first takes mandatory loans while its
// cash is short (each loan +$100, price 2 left, capped by share size and the
// shared pool). Every recomputation uses the rate frozen at OR start, so the
// draw raises the count while the per-loan rate stays put. If the debt is still
// unpayable the corporation is forced into liquidation (token 0l), its
// remaining treasury is handed to the president, and the president pays the
// full interest personally (cash → forced sales → bankruptcy). The loans stay
// outstanding for the recorded liquidation pot.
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

	effects, ok, due := gs.settleInterestDue(comp)
	if ok {
		res := game.NewResult(true, fmt.Sprintf("%s pays $%d interest", company, due), true)
		res.Actor = company
		res.Effects = effects
		return res
	}

	res := game.NewResult(true, fmt.Sprintf("%s cannot pay $%d interest even after loans — forced into liquidation", company, due), true)
	res.Actor = company
	res.Effects = effects
	return res
}

// refreshInterest recomputes the $5-step rate from the pool draw-down, freezes
// it for the operating round that is starting, and sets each indebted
// company's interest due for that OR.
//
// OR start is the one moment the charged rate is captured (g_1817: interest_rate
// = @interest_fixed || future_interest_rate; operating_round sets @interest_fixed
// once). Loans drawn later in the OR therefore raise the loan count but never the
// rate for this round's charge.
func (gs *GameService) refreshInterest() []string {
	gs.state.RefreshLoanState()
	rate := gs.state.FreezeORInterestRate()

	names := make([]string, 0, len(gs.state.Companies))
	for name := range gs.state.Companies {
		names = append(names, name)
	}
	sort.Strings(names)

	var effects []string
	for _, name := range names {
		comp := gs.state.Companies[name]
		// A liquidated corporation has left play and is never charged again;
		// its loans stay outstanding for the acquisition-round pot.
		if comp.Status == game.CompanyStatusRed || comp.Status == game.CompanyStatusLiquidated {
			comp.InterestDue = 0
			continue
		}
		// Interest left unpaid in an earlier OR stays due.
		overdue := comp.InterestDue
		comp.InterestDue += rate * comp.Loans
		if comp.InterestDue > 0 {
			line := fmt.Sprintf("%s owes $%d interest (%d %s @ $%d)",
				name, comp.InterestDue, comp.Loans, plural(comp.Loans, "loan", "loans"), rate)
			if overdue > 0 {
				line += fmt.Sprintf(" including $%d unpaid", overdue)
			}
			effects = append(effects, line)
		}
	}
	return effects
}

// moveMarketPrice moves a company's market position and returns a log line.
func (gs *GameService) moveMarketPrice(comp *entity.Company, spaces int) (string, bool) {
	ops := gs.rules().Ops()
	if !ops.Valid() || comp.MarketPos == game.NotOnMarket || spaces == 0 {
		return "", false
	}
	newPos := ops.Left(comp.MarketPos, -spaces)
	if spaces > 0 {
		newPos = ops.Right(comp.MarketPos, spaces)
	}
	if newPos == comp.MarketPos {
		return "", false
	}
	old := comp.Value
	gs.setMarketPos(comp, newPos)
	comp.Value = ops.Price(comp.MarketPos)
	if comp.Value == old {
		return "", false
	}
	return fmt.Sprintf("%s price $%d → $%d", comp.Name, old, comp.Value), true
}

// computeScores returns each player's net worth: cash + share value − short
// liability + the face value of open privates (18USA privates are worth nothing,
// §16). Company-held assets count for nothing.
func (gs *GameService) computeScores() map[string]int {
	scores := make(map[string]int, len(gs.state.Players))

	bondRules := gs.rules().Bonds
	for name, player := range gs.state.Players {
		worth := player.Cash - player.Penalty
		for _, share := range gs.state.Shares {
			if share.Owner != name || share.Count <= 0 {
				continue
			}
			if comp, ok := gs.state.Companies[share.Company]; ok {
				value := comp.Value
				// 1862: trainless corporations' shares count at half price.
				if gs.rules().Chartered.Enabled && comp.Trainless {
					value = game.EffectivePrice1862(comp.Value, true)
				}
				if gs.is1860() {
					value = gs.state.SalePrice1860(comp.Name)
				}
				// 1849 rules v6 14.2: each share of a corporation with an
				// outstanding bond is worth L.100 less than the market value,
				// to a minimum of L.0 per share.
				if bondRules.Enabled && comp.Loans > 0 && bondRules.LiabilityPerShare > 0 {
					value -= comp.Loans * bondRules.LiabilityPerShare
					if value < 0 {
						value = 0
					}
				}
				worth += share.Count * value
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
			// 1849 rules v6 section 13 scores only money and corporation
			// stock: open privates do not count.
			if private.Owner == name && !private.Closed && !gs.rules().MAEnabled && !gs.rules().LastCertificate {
				// The 1846 minors (Michigan Southern, Big 4) score at their list
				// price, recorded as Treasury (60 and 40), not the draft face
				// value (140 and 100).
				if private.Treasury > 0 {
					worth += private.Treasury
				} else {
					worth += private.FaceValue
				}
			}
		}
		// 1849 rules v6 section 13: the L.750 rescue penalty lowers the total
		// to a minimum of L.0.
		if gs.rules().LastCertificate && worth < 0 {
			worth = 0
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

// maActingOrder reports the M&A acting order: the floated corporations in
// operating order. It never touches TurnOrder — the seats around the table stay
// put for the next stock round.
func (gs *GameService) maActingOrder() []string {
	var names []string
	for name, comp := range gs.state.Companies {
		if comp.Floated && !gs.onLiquidationOrAcquisition(comp) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	gs.state.SortByOperatingOrder(names)
	return []string{fmt.Sprintf("M&A acting order: %s", strings.Join(names, " → "))}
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

	// The Acquisition Round was removed (user decision 2026-11-28): the table
	// plays it physically and the operator records each result directly. Point
	// at the real command syntax instead of failing bare (and before any
	// transition side effect).
	if roundType == game.RoundAR {
		return game.NewResult(false,
			"Acquisition rounds are handled at the table — record the result directly: "+
				"`<CO> acquire <buyer> <bid>`, `merge <absorbed> + <survivor>`, "+
				"`<CO> red` / `<CO> liquidate <bid> [<buyer>]`", false)
	}

	// 1862: the LNER final operating round set has finished (three ORs).
	if gs.lnerFinalRoundFinished() {
		line, effects := gs.finishGame("the LNER final operating round set is over")
		res := game.NewResult(true, line, true)
		res.Effects = effects
		return res
	}

	// Phase G: an `e` market cell ends the game at the end of the current OR
	// set for `current_or`-style variants.
	if gs.state.EndgameTriggered && gs.rules().EndgameTiming == "current_or" {
		line, effects := gs.finishGame("endgame market cell")
		res := game.NewResult(true, line, true)
		res.Effects = effects
		return res
	}

	// Reject before locking: a refused transition must change nothing.
	switch roundType {
	case game.RoundOR, game.RoundSR:
	case game.RoundMA:
		if !gs.rules().MAEnabled {
			return game.NewResult(false, "M&A rounds are only available in 18USA", false)
		}
	default:
		return game.NewResult(false, fmt.Sprintf("Unknown round type: %s (use SR, OR or MA)", roundType), false)
	}

	// 1849: an empty bank ends the game when the next stock round would start.
	if roundType == game.RoundSR && gs.state.BankBroken && gs.rules().Phases.Enabled {
		line, effects := gs.finishGame("the bank is empty")
		res := game.NewResult(true, line, true)
		res.Effects = effects
		return res
	}

	if gs.onePlayerLeft1849() {
		line, effects := gs.finishGame("only one player is left")
		res := game.NewResult(true, line, true)
		res.Effects = effects
		return res
	}

	leavingSR := gs.state.Round == game.RoundSR
	notDone := gs.notDoneLine()

	lockEffects := gs.lockRoster()
	gs.settlePriorityDeal()

	switch roundType {
	case game.RoundOR:
		// End of stock round: whenever a transition LEAVES the SR the market
		// adjustments run. Players get the whole SR to buy pool shares before
		// the price moves, so this must not run at `next SR`.
		// It runs before SetupOperatingRound below so the operating queue is
		// frozen from the post-adjustment prices.
		srEndEffects := gs.endOfStockRoundTransition()

		// OR transition: pay player + company income exactly once per transition.
		// OR→OR and OR→MA→OR advance the OR counter; SR→OR starts the round's first OR (already 1).
		incomeDetails := gs.payIncome()

		if gs.state.Round == game.RoundOR || (gs.state.Round == game.RoundMA && gs.state.MAAfterOR) {
			gs.state.ORNumber++
		}
		gs.state.Round = game.RoundOR

		// A fresh OR refreshes the companies: every done flag clears and the
		// operating queue is frozen from the current prices. The M&A round
		// deliberately keeps the flags — it follows the same OR set.
		gs.state.SetupOperatingRound()

		// E4: interest is charged at the start of each OR.
		var interestEffects []string
		if gs.rules().LoansEnabled {
			interestEffects = gs.refreshInterest()
		}

		msg := fmt.Sprintf("Next OR %d.%d", gs.state.RoundNumber, gs.state.ORNumber)
		res := game.NewResult(true, msg, true)
		// Build the effects exactly once: this branch used to recreate the
		// result after the income details were appended, which re-appended
		// lockEffects on top of the discarded slice (and, once that
		// reassignment went away, would have emitted them twice).
		res.Effects = append(res.Effects, lockEffects...)
		res.Effects = append(res.Effects, notDone...)
		if incomeDetails != "" {
			res.Effects = append(res.Effects, strings.Split(incomeDetails, ", ")...)
		}
		if len(interestEffects) > 0 {
			res.Effects = append(res.Effects, interestEffects...)
		}
		if leavingSR && gs.rules().Chartered.Enabled {
			res.Effects = append(res.Effects, gs.obligationHints1862()...)
		}
		return attachSREnd(res, srEndEffects)

	case game.RoundSR:
		// SR transition: advance the stock round counter, reset OR counter.
		// No income is paid on a stock round transition.
		gs.state.Round = game.RoundSR
		gs.state.RoundNumber++
		gs.state.ORNumber = 1
		// H8b: every stock round starts with the bank closing its shorts
		// (engine g_1817#stock_round → #close_bank_shorts).
		shortsEffects := gs.closeBankShorts()
		// The operating round's frozen interest rate ends with the OR: the next
		// OR start freezes a fresh one from the then-current bracket
		// (g_1817: @interest_fixed = nil in stock_round).
		gs.state.ClearORInterestRate()

		msg := fmt.Sprintf("Next SR %d", gs.state.RoundNumber)
		res := game.NewResult(true, msg, true)
		res.Effects = append(res.Effects, lockEffects...)
		res.Effects = append(res.Effects, notDone...)
		res.Effects = append(res.Effects, shortsEffects...)
		return res

	case game.RoundMA:
		// M&A round (18USA): conversions, mergers and friendly sales. The
		// round/or counters are deliberately untouched.
		// Leaving the SR applies the same end-of-SR market adjustments.
		srEndEffects := gs.endOfStockRoundTransition()
		if gs.state.Round != game.RoundMA {
			gs.state.MAAfterOR = gs.state.Round == game.RoundOR
		}
		gs.state.Round = game.RoundMA
		// A new M&A round: every company may convert or merge once again.
		for key := range gs.state.SaleBundles {
			if strings.HasPrefix(key, restructureKey("")) {
				delete(gs.state.SaleBundles, key)
			}
		}
		orderEffects := gs.maActingOrder()

		msg := "Next MA round"
		res := game.NewResult(true, msg, true)
		res.Effects = append(res.Effects, lockEffects...)
		res.Effects = append(res.Effects, orderEffects...)
		return attachSREnd(res, srEndEffects)
	}
	return game.NewResult(false, fmt.Sprintf("Unknown round type: %s", roundType), false)
}

func (gs *GameService) payIncome() string {
	// A closed private company pays no income. Its revenue is folded into the
	// owner's Income at acquisition, so subtract the closed portion when the
	// owner is paid (player- and company-owned privates alike). The Open
	// privates keep paying through the same Income field.
	// Only legacy saves (closed before IncomeRemoved existed) still need the
	// subtraction; new closes take the revenue off once at closing time.
	closedRevenue := make(map[string]int)
	for _, private := range gs.state.Privates {
		if private.Closed && !private.IncomeRemoved && private.Owner != "" {
			closedRevenue[private.Owner] += private.Revenue
		}
	}

	var details []string
	for _, player := range gs.state.Players {
		// T7: a bankrupt player has dropped out of the game and stops
		// collecting private income each OR. Ownership of the privates is
		// retained (income stops, ownership stays for display/scoring).
		if player.Bankrupt {
			continue
		}
		income := player.Income - closedRevenue[player.Name]
		if income < 0 {
			income = 0
		}
		if income > 0 {
			player.AdjustCash(income)
			details = append(details, fmt.Sprintf("%s +$%d", player.Name, income))
		}
	}
	for _, company := range gs.state.Companies {
		income := company.Income - closedRevenue[company.Name]
		if income < 0 {
			income = 0
		}
		if income > 0 {
			company.AdjustCash(income)
			details = append(details, fmt.Sprintf("%s +$%d", company.Name, income))
		}
	}
	return strings.Join(details, ", ")
}

func (gs *GameService) setBankSize(params map[string]interface{}) *game.Result {
	size := getInt(params, "size")
	currency := game.Currency(getString(params, "currency"))
	if currency == "" {
		currency = gs.state.Currency
	}
	if currency == "" {
		currency = game.CurrencyDollar
	}

	gs.state.BankSize = size
	gs.state.BankSetBy = game.BankByHand
	gs.state.Currency = currency
	return game.NewResult(true, fmt.Sprintf("Bank size set to %s%d", currency, size), true)
}

func (gs *GameService) splitShares(params map[string]interface{}) *game.Result {
	if gs.rules().Chartered.Enabled {
		return game.NewResult(false, "split is not available in 1862", false)
	}
	company := strings.ToUpper(getString(params, "company"))
	newSize := getInt(params, "newSize")

	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}

	if gs.rules().MAEnabled {
		return game.NewResult(false, fmt.Sprintf(
			"18USA companies grow by conversion, which buys station tokens (M&A round: %s convert), or before shares are sold with: %s float 0 <size>",
			company, company), false)
	}

	if newSize <= comp.ShareSize {
		return game.NewResult(false, fmt.Sprintf("New share size must be greater than current (%d)", comp.ShareSize), false)
	}

	oldSize := comp.ShareSize
	newShares := newSize - oldSize

	comp.ShareSize = newSize

	// New shares go to the company treasury or to the bank pool per setting.
	if !gs.state.SharesToBank {
		gs.state.AddShares(company, company, newShares)
		gs.state.UpdateSecurity(company)
		return game.NewResult(true, fmt.Sprintf("%s increases from %d to %d shares (%d to treasury)", company, oldSize, newSize, newShares), true)
	}
	gs.state.AddShares(game.PoolOwner, company, newShares)
	gs.state.UpdateSecurity(company)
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
	name := strings.ToUpper(strings.TrimSpace(getString(params, "name")))

	// 1862: `close X` unconditionally deletes the corporation; parring it
	// again recreates it fresh.
	if gs.rules().Chartered.Enabled {
		if resolved, candidates, ok := gs.state.ResolveCompanyToken(name); ok {
			name = resolved
		} else if len(candidates) > 1 {
			return game.NewResult(false, fmt.Sprintf("%s is ambiguous — matches: %s (use a longer prefix)",
				name, strings.Join(candidates, ", ")), false)
		}
		return gs.close1862(name)
	}

	// 1849: `close X` closes a private (RSA) or a company; it never deletes
	// the record, so a closed company can start again later.
	if gs.rules().Phases.Enabled {
		if gs.state.GetPrivate(name) == nil {
			if resolved, candidates, ok := gs.state.ResolveCompanyToken(name); ok {
				name = resolved
			} else if len(candidates) > 1 {
				return game.NewResult(false, fmt.Sprintf("%s is ambiguous — matches: %s (use a longer prefix)",
					name, strings.Join(candidates, ", ")), false)
			}
		}
		return gs.close1849(name)
	}

	// An exact corporation name wins (1830 `close B&O` closes the railroad);
	// otherwise a private token closes that private (`close BO`, `close MH`).
	comp, companyExists := gs.state.Companies[name]
	if !companyExists && gs.is1846() {
		// A printed corporation that never started was taken out at setup.
		if printed, ok := game.PrintedCorporation(gs.state.GameVariant, name); ok && !gs.launched1846(printed) {
			return gs.removeAtSetup(printed)
		}
	}
	if !companyExists {
		if private, candidates, ok := gs.state.ResolvePrivateToken(name); ok {
			return gs.closePrivateResult(name, private)
		} else if len(candidates) > 1 {
			return game.NewResult(false, fmt.Sprintf("%s is ambiguous — matches: %s (use a longer prefix)",
				name, strings.Join(candidates, ", ")), false)
		}
	}
	if !companyExists {
		resolved, candidates, ok := gs.state.ResolveCompanyToken(name)
		if !ok {
			if len(candidates) > 1 {
				return game.NewResult(false, fmt.Sprintf("%s is ambiguous — matches: %s (use a longer prefix)",
					name, strings.Join(candidates, ", ")), false)
			}
			return game.NewResult(false, fmt.Sprintf("Company %s not found", name), false)
		}
		name = resolved
		comp = gs.state.Companies[name]
	}

	effects := gs.closeCorporation(comp)
	res := game.NewResult(true, fmt.Sprintf("Company %s closed", name), true)
	res.Actor = name
	res.Effects = effects
	return res
}

func (gs *GameService) transferCash(params map[string]interface{}) *game.Result {
	from := strings.ToUpper(getString(params, "from"))
	to := strings.ToUpper(getString(params, "to"))
	amount := getInt(params, "amount")

	if amount <= 0 {
		return game.NewResult(false, "Transfer amount must be positive", false)
	}

	// F1 (audit 2026-11-29): resolve and validate BOTH endpoints before any
	// cash moves — the sender used to be debited before the recipient lookup,
	// so a rejected transfer silently destroyed the money (and the debit
	// survived, since only successful commands are snapshotted).
	fromPlayer, fromPlayerOK := gs.state.Players[from]
	fromCompany, fromCompanyOK := gs.state.Companies[from]
	if !fromPlayerOK && !fromCompanyOK {
		return game.NewResult(false, fmt.Sprintf("Sender %s not found", from), false)
	}
	var fromCash int
	if fromPlayerOK {
		fromCash = fromPlayer.Cash
	} else {
		fromCash = fromCompany.Cash
	}
	if fromCash < amount {
		return game.NewResult(false, fmt.Sprintf("%s doesn't have enough cash", from), false)
	}

	toPlayer, toPlayerOK := gs.state.Players[to]
	toCompany, toCompanyOK := gs.state.Companies[to]
	if !toPlayerOK && !toCompanyOK {
		return game.NewResult(false, fmt.Sprintf("Recipient %s not found", to), false)
	}

	if fromPlayerOK {
		fromPlayer.AdjustCash(-amount)
	} else {
		fromCompany.AdjustCash(-amount)
	}
	if toPlayerOK {
		toPlayer.AdjustCash(amount)
	} else {
		toCompany.AdjustCash(amount)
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

	if variant != gs.state.GameVariant {
		gs.state.RemovedCorps = nil
	}
	was1860 := gs.is1860()
	gs.state.GameVariant = variant
	if was1860 != gs.is1860() {
		// 1860 counts phases, layers and company credits its own way.
		gs.state.Phase, gs.state.OpenLayer = "", 0
		gs.state.CompanyCredits = gs.rules().Presets.CompanyCredits
	}
	gs.state.RefreshRulesProfile()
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
		msg += fmt.Sprintf(" (%d %s updated)", recolored, plural(recolored, "company color", "company colors"))
	}
	return game.NewResult(true, msg, true)
}

// assignPresident gives a vacant presidency to the first buyer of the
// president certificate. Market variants require the certificate size
// (`PresidentCertShares`: 2 shares — a plain 1-share buy must not claim the seat). Legacy flow: the
// first buyer of at least ShareSize/5 shares (2 of 10, 1 of 5) takes it.
func (gs *GameService) assignPresident(company, buyer string) []string {
	comp := gs.state.Companies[company]
	if comp == nil || comp.President != "" {
		return nil
	}
	if _, isPlayer := gs.state.Players[buyer]; !isPlayer {
		return nil
	}
	held := gs.state.GetSharesHeld(buyer, company)
	threshold := comp.ShareSize / 5
	if threshold < 1 {
		threshold = 1
	}
	if gs.rules().Market.Active() {
		// The engine hands a vacant presidency over with the president
		// certificate, not with any first purchase.
		threshold = game.PresidentCertShares(comp.ShareSize)
	}
	if held < threshold {
		return nil
	}
	comp.President = buyer
	return []string{fmt.Sprintf("%s becomes president of %s", buyer, company)}
}

// refreshCompanyHoldings re-evaluates presidency transfer and the security
// flag after any share movement. Returns effect lines for the event log.
func (gs *GameService) refreshCompanyHoldings(company string) []string {
	comp := gs.state.Companies[company]
	if comp == nil {
		return nil
	}
	gs.cancelMarketShorts(company)
	var effects []string
	if newPresident, ok := gs.state.MayTransferPresidency(company); ok {
		old := comp.President
		comp.President = newPresident
		if gs.rules().LastCertificate && !gs.skipLastCertExchange {
			// 1849: the incoming president swaps two shares for the
			// president's certificate (the last certificate if they hold it).
			// The president field is already updated so RepairLastCert checks
			// the new president's 4-share requirement.
			effects = append(effects, gs.syncPresidency1849(comp, old, newPresident)...)
		}
		effects = append(effects, fmt.Sprintf("Presidency of %s: %s → %s", company, old, newPresident))
	}
	wasSecure := comp.Secure
	gs.state.UpdateSecurity(company)
	if !wasSecure && comp.Secure {
		effects = append(effects, fmt.Sprintf("%s presidency secure (no player can out-buy the president)", company))
	} else if wasSecure && !comp.Secure && comp.President != "" {
		effects = append(effects, fmt.Sprintf("%s presidency no longer secure", company))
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
