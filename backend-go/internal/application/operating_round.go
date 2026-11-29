// Operating-round bookkeeping: the tracker has no implicit turn sequencing, so
// the table tells the backend when a corporation is done and the backend
// derives which corporation is up next from the rules (highest price first).
package application

import (
	"fmt"
	"sort"
	"strings"

	"18sh-backend/internal/domain/game"
)

// srAdvanceExempt lists command types that never advance NextSRPlayer even
// when they name a player: round transitions, roster/setting changes, the
// explicit order command and undo (which restores the tracked seat from its
// snapshot).
var srAdvanceExempt = map[game.CommandType]bool{
	game.CmdAddPlayer:       true,
	game.CmdRemovePlayer:    true,
	game.CmdSetVariant:      true,
	game.CmdSetBankSize:     true,
	game.CmdSetRounding:     true,
	game.CmdToggleCredits:   true,
	game.CmdSetSharesToBank: true,
	game.CmdSetTurnOrder:    true,
	game.CmdNextRound:       true,
	game.CmdUndo:            true,
	game.CmdEndGame:         true,
	game.CmdClosePrivates:   true,
	game.CmdRetiredSetOrder: true,
}

// markCompanyDone records that a corporation finished its actions for the
// current operating round and advances the spotlight to the next operable
// entry in the frozen operating queue. It is idempotent and purely
// bookkeeping: the same message comes back without a state change the second
// time.
func (gs *GameService) markCompanyDone(params map[string]interface{}) *game.Result {
	company := strings.ToUpper(getString(params, "company"))
	comp, exists := gs.state.Companies[company]
	if !exists {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", company), false)
	}
	if comp.Status == game.CompanyStatusLiquidated {
		return game.NewResult(false, fmt.Sprintf("%s is liquidated — it cannot operate", company), false)
	}
	if comp.Done {
		res := game.NewResult(true, fmt.Sprintf("%s already done for this OR", company), false)
		res.Actor = company
		return res
	}

	// Table pattern revenue → interest → done: settle any outstanding
	// interest here so `done` stays a one-keystroke finish (user request
	// 2026-11-29). The settlement takes mandatory loans when the treasury is
	// short and forces liquidation if even that cannot cover the debt — a
	// force-liquidated corporation stops operating and gets no done flag.
	var effects []string
	if comp.InterestDue > 0 {
		var ok bool
		var due int
		effects, ok, due = gs.settleInterestDue(comp)
		if ok {
			effects = append(effects, fmt.Sprintf("%s pays $%d interest", company, due))
		} else {
			// The main message carries the liquidation; the effects carry
			// the whole settlement cascade (auto-loans, president handover,
			// bankruptcy-end lines).
			gs.state.AdvanceActiveCompany()
			res := game.NewResult(true, fmt.Sprintf("%s cannot pay $%d interest even after loans — forced into liquidation", company, due), true)
			res.Actor = company
			res.Effects = effects
			return res
		}
	}

	comp.Done = true
	// Any done event re-evaluates the candidate: the spotlight walks forward
	// through the frozen queue, skipping RED/liquidated corporations.
	gs.state.AdvanceActiveCompany()
	// The main message is the whole action ("DRG done for OR 2.1"); the done
	// flag is not repeated as an effect. Interest-settlement effects (auto
	// loans, the payment) ride along.
	res := game.NewResult(true, fmt.Sprintf("%s done for OR %d.%d", company, gs.state.RoundNumber, gs.state.ORNumber), true)
	res.Actor = company
	res.Effects = effects
	return res
}

// setTurnOrder replaces the stock-round player rotation. Every registered
// player must appear exactly once; the new order becomes NextSRPlayer's
// starting point immediately (an order change mid-SR resets the pointer).
// The operating order is untouched: ActiveCompany stays driven by the queue.
func (gs *GameService) setTurnOrder(params map[string]interface{}) *game.Result {
	raw, _ := params["players"].([]string)
	roster := make([]string, 0, len(gs.state.Players))
	for name := range gs.state.Players {
		roster = append(roster, name)
	}
	sort.Strings(roster)

	order := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, token := range raw {
		name := strings.ToUpper(token)
		if _, ok := gs.state.Players[name]; !ok {
			return game.NewResult(false, fmt.Sprintf(
				"Unknown player in turn order: %s — roster: %s", name, strings.Join(roster, ", ")), false)
		}
		if seen[name] {
			return game.NewResult(false, fmt.Sprintf(
				"Duplicate player in turn order: %s — roster: %s", name, strings.Join(roster, ", ")), false)
		}
		seen[name] = true
		order = append(order, name)
	}
	if len(order) != len(roster) {
		return game.NewResult(false, fmt.Sprintf(
			"Turn order must list every player exactly once — roster: %s", strings.Join(roster, ", ")), false)
	}

	gs.state.TurnOrder = order
	gs.state.NextSRPlayer = order[0]
	return game.NewResult(true, fmt.Sprintf("Turn order: %s", strings.Join(order, " → ")), true)
}

// advanceSRPlayerAfterCommand moves NextSRPlayer to the seat after the acting
// player. Only a stock-round command whose actor is a registered player moves
// the pointer; company-actor/global commands and undo leave it alone.
func (gs *GameService) advanceSRPlayerAfterCommand(cmd *game.Command, result *game.Result) {
	if gs.state.Round != game.RoundSR || srAdvanceExempt[cmd.Type] {
		return
	}
	actor := commandActor(cmd, result)
	if actor == "" {
		return
	}
	if _, isPlayer := gs.state.Players[actor]; !isPlayer {
		return
	}
	seat := -1
	for i, name := range gs.state.TurnOrder {
		if strings.EqualFold(name, actor) {
			seat = i
			break
		}
	}
	if seat == -1 || len(gs.state.TurnOrder) == 0 {
		return
	}
	gs.state.NextSRPlayer = gs.state.TurnOrder[(seat+1)%len(gs.state.TurnOrder)]
}
