// Operating-round bookkeeping: the tracker has no implicit turn sequencing, so
// the table tells the backend when a corporation is done and the backend
// derives which corporation is up next from the rules (highest price first).
package application

import (
	"fmt"
	"sort"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// markCompanyDone records that a corporation finished its actions for the
// current operating round and advances the spotlight to the next operable
// entry in the operating queue. It is idempotent and purely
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

	// 1849: bond interest is due when the company's turn ends (not in the
	// turn the bond is issued). When neither the company nor its president can
	// cover it, refuse before any state change.
	bondCompanyPay, bondPresidentPay := 0, 0
	if gs.rules().Phases.Enabled && gs.state.Round == game.RoundOR {
		var refuse string
		bondCompanyPay, bondPresidentPay, refuse = gs.bondInterest1849(comp)
		if refuse != "" {
			return game.NewResult(false, refuse, false)
		}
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
	if gs.rules().Phases.Enabled {
		if gs.state.Round == game.RoundOR {
			comp.OperatedTurns++
		}
		if total := bondCompanyPay + bondPresidentPay; total > 0 {
			comp.AdjustCash(-bondCompanyPay)
			if bondPresidentPay > 0 {
				if president := gs.state.Players[comp.President]; president != nil {
					president.AdjustCash(-bondPresidentPay)
				}
				effects = append(effects, fmt.Sprintf("%s pays $%d of the bond interest", comp.President, bondPresidentPay))
			}
			effects = append(effects, fmt.Sprintf("%s pays $%d bond interest", company, total))
		}
	}
	// Variants with DoneWithholds: finishing the turn without a revenue
	// decision counts as operated and moves the price exactly like a withheld
	// zero (one left; 1862: -2 cells). A revenue/dividend command already took the
	// decision this turn and must not be moved twice.
	effects = append(effects, gs.applyDoneWithhold(company, comp)...)
	if gs.is1862() && gs.state.Round == game.RoundOR {
		gs.stampOperated1862(comp)
	}
	// Any done event re-evaluates the candidate: the spotlight walks forward
	// through the queue, skipping RED/liquidated corporations.
	gs.state.AdvanceActiveCompany()
	// 1862 7.11: a company has a train at the end of its operating turn.
	if gs.is1862() && gs.state.Round == game.RoundOR && comp.Trainless {
		effects = append(effects, fmt.Sprintf("%s is marked as having no train — it clears when the company earns revenue above 0, or type `%s trainless` if it has one now", company, company))
	}
	// 1849 13: a company that reached 377 at any time ends the game when it
	// finishes operating, even if its price has fallen back since.
	if gs.rules().Phases.Enabled && gs.state.Round == game.RoundOR && comp.Reached377 {
		line, endEffects := gs.finishGame("377 reached")
		res := game.NewResult(true, line, true)
		res.Actor = company
		res.Effects = append(effects, endEffects...)
		return res
	}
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
// applyDoneWithhold finishes a corporation's operating turn for profiles whose
// engine skips the dividend step with a zero withhold: the corporation counts
// as operated and its price moves like a withheld zero. It is a no-op when the
// corporation already took a revenue decision this turn (or its turn already
// ended through this path).
func (gs *GameService) applyDoneWithhold(company string, comp *entity.Company) []string {
	if comp == nil || !gs.rules().Market.DoneWithholds || comp.Par <= 0 || !comp.Floated {
		return nil
	}
	if gs.state.Round != game.RoundOR {
		return nil // `done` outside an operating round ends no turn
	}
	if gs.revenueDecided(company) {
		return nil
	}
	comp.Operated = true
	comp.LastRevenue = 0
	gs.markRevenueDecision(company)
	gs.stampOperated1862(comp)
	ops := gs.rules().Ops()
	if ops.Valid() && comp.MarketPos != game.NotOnMarket {
		oldValue := comp.Value
		newPos := gs.rules().DividendPosition(comp.MarketPos, 0, oldValue)
		if newPos != comp.MarketPos {
			gs.setMarketPos(comp, newPos)
			comp.Value = ops.Price(newPos)
			line := fmt.Sprintf("%s does not run — withholds $0, price $%d → $%d", company, oldValue, comp.Value)
			return append([]string{line}, gs.closeIfZero(comp)...)
		}
	}
	return []string{fmt.Sprintf("%s does not run — withholds $0", company)}
}

// notDoneLine names the corporations whose turn the table skipped: a round that
// ends without their `done` moves no price. A corporation that took a revenue
// decision is not named, since its price has moved.
func (gs *GameService) notDoneLine() []string {
	if gs.state.Round != game.RoundOR || !gs.rules().Market.DoneWithholds {
		return nil
	}
	var names []string
	for _, name := range gs.state.ORQueue {
		comp := gs.state.Companies[name]
		if comp != nil && !comp.Done && comp.Par > 0 && comp.Floated && !gs.revenueDecided(name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	return []string{"Not done, price unchanged: " + strings.Join(names, ", ")}
}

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
	gs.state.PriorityDeal = order[0]
	gs.state.SRPasses = 0
	return game.NewResult(true, fmt.Sprintf("Turn order: %s", strings.Join(order, " → ")), true)
}

// openedKey marks a company whose auction already counted as a turn, so buying
// its president's certificate does not count again.
func openedKey(company string) string { return "opened|" + company }

// srTurnTaker returns the player whose stock-round turn a command uses, or ""
// for corrections, settings and everything else that is not a turn. A company
// acts through its president (§11.7); a new company counts for the player who
// started the auction (§11.6).
func (gs *GameService) srTurnTaker(cmd *game.Command, result *game.Result) string {
	company := strings.ToUpper(getString(cmd.Params, "company"))
	switch cmd.Type {
	case game.CmdSetPar:
		starter := strings.ToUpper(getString(cmd.Params, "starter"))
		if starter == "" {
			starter = strings.ToUpper(getString(cmd.Params, "president"))
		}
		if starter != "" && gs.playerHeld(company) == 0 {
			gs.state.SaleBundles[openedKey(company)] = gs.roundToken()
		}
		return starter
	case game.CmdBuyPrivate:
		if gs.rules().PrivateDraft {
			return "" // drafted before play: the first seat still starts
		}
		if result.PrivateResale {
			return "" // done during somebody's turn, not a turn of its own
		}
		if starter := strings.ToUpper(getString(cmd.Params, "starter")); starter != "" {
			return starter
		}
	case game.CmdBuyShares:
		if price, typed := typedPrice(cmd.Params); typed && price == 0 {
			return "" // a private company brings the share, nobody bought it
		}
	case game.CmdSellShares, game.CmdShortShares, game.CmdLoan:
	default:
		return ""
	}

	actor := commandActor(cmd, result)
	if comp, isCompany := gs.state.Companies[actor]; isCompany {
		return comp.President
	}
	if comp := gs.state.Companies[company]; cmd.Type == game.CmdBuyShares && comp != nil && comp.President == actor &&
		gs.state.SaleBundles[openedKey(company)] == gs.roundToken() {
		if comp.Floated {
			delete(gs.state.SaleBundles, openedKey(company))
		}
		return ""
	}
	return actor
}

// advanceSRPlayerAfterCommand moves the turn and the priority deal to the left
// of the player who just acted in a stock round (§11.8).
func (gs *GameService) advanceSRPlayerAfterCommand(cmd *game.Command, result *game.Result) {
	if gs.state.Round != game.RoundSR || gs.is1860() {
		return // the 1860 handlers pass the turn themselves
	}
	gs.noteSaleTurnActor1849(cmd, result)
	// 1862 4.1: the priority deal does not move during Parliament rounds; a
	// chartered `par ... bid` is a Parliament action, not an SR turn.
	if gs.is1862() && cmd.Type == game.CmdSetPar {
		company := strings.ToUpper(getString(cmd.Params, "company"))
		if comp := gs.state.Companies[company]; comp != nil && comp.Chartered {
			return
		}
	}
	next := gs.state.SeatAfter(gs.srTurnTaker(cmd, result))
	if cmd.Type == game.CmdBuyPrivate && gs.rules().PrivateDraft && gs.state.NextSRPlayer == "" {
		gs.state.NextSRPlayer = gs.state.PriorityDeal
	}
	if next == "" {
		return
	}
	gs.state.NextSRPlayer = next
	gs.state.PriorityDeal = next
	gs.state.SRPasses = 0
}

// sellFirstReminder is the line a pass or purchase gets when the player is over
// a limit and had to sell first (CertRules.SellOverLimitFirst). The table is the
// authority, so the command is carried out all the same.
func (gs *GameService) sellFirstReminder(cmd *game.Command) string {
	key := map[game.CommandType]string{game.CmdPass: "player", game.CmdBuyShares: "buyer"}[cmd.Type]
	if key == "" || gs.state.Round != game.RoundSR {
		return ""
	}
	name := strings.ToUpper(getString(cmd.Params, key))
	reasons := gs.state.MustSellFirst(name, gs.effectiveCertLimit())
	if len(reasons) == 0 {
		return ""
	}
	return fmt.Sprintf("%s must sell first: %s", name, strings.Join(reasons, "; "))
}

// passTurn records a stock-round pass: the turn moves on, the priority deal
// stays.
func (gs *GameService) passTurn(params map[string]interface{}) *game.Result {
	name := strings.ToUpper(getString(params, "player"))
	if _, exists := gs.state.Players[name]; !exists {
		return game.NewResult(false, fmt.Sprintf("Player %s not found", name), false)
	}
	if gs.state.Round != game.RoundSR {
		return game.NewResult(false, "Passing is only for stock rounds", false)
	}
	next := gs.state.SeatAfter(name)
	if next == "" {
		return game.NewResult(false, fmt.Sprintf("%s is not in the turn order", name), false)
	}

	if gs.state.SRPasses == 0 && gs.state.NextSRPlayer != "" {
		// Saves from before the priority deal was tracked hold a stale one.
		gs.state.PriorityDeal = gs.state.NextSRPlayer
	}
	if gs.state.NextSRPlayer != "" && gs.state.NextSRPlayer != name {
		// Out of turn: the run of passes starts over here.
		gs.state.SRPasses = 0
	}
	gs.state.SRPasses++
	gs.state.NextSRPlayer = next

	res := game.NewResult(true, fmt.Sprintf("%s passes", name), true)
	res.Actor = name
	if gs.state.SRPasses >= len(gs.state.TurnOrder) {
		res.Effects = append(res.Effects, "all players passed — the stock round is over (use: next OR)")
	}
	return res
}

// settlePriorityDeal readies the turn pointer for the next stock round, which
// the priority deal holder starts.
func (gs *GameService) settlePriorityDeal() {
	s := gs.state
	if s.SRPasses > 0 || s.NextSRPlayer == "" {
		s.NextSRPlayer = s.PriorityDeal
	}
	if s.NextSRPlayer == "" && len(s.TurnOrder) > 0 {
		s.NextSRPlayer = s.TurnOrder[0]
	}
	s.PriorityDeal = s.NextSRPlayer
	s.SRPasses = 0
}
