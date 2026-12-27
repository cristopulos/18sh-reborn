// internal/application/rules_1860_operating.go
//
// The operating rounds of 1860: revenue, trains, insolvency, the Southern
// Railway, nationalisation and the round changes. Rules and sections are in
// docs/1860-rules-plan.md.
package application

import (
	"fmt"
	"slices"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// operating1860 returns a company that may act in its operating turn, or why not.
func (gs *GameService) operating1860(params map[string]interface{}) (*entity.Company, string) {
	company := strings.ToUpper(getString(params, "company"))
	comp := gs.state.Companies[company]
	switch {
	case comp == nil:
		return nil, fmt.Sprintf("Company %s not found", company)
	case gs.state.Round != game.RoundOR:
		return nil, fmt.Sprintf("%s only operates in an operating round", company)
	case comp.Status == game.CompanyStatusNationalised:
		return nil, fmt.Sprintf("%s has ceased to operate", company)
	case comp.Status == game.CompanyStatusBankrupt:
		return nil, fmt.Sprintf("%s is bankrupt and has not floated again", company)
	case !comp.Floated:
		return nil, fmt.Sprintf("%s has not floated", company)
	case !slices.Contains(gs.state.ORQueue, company):
		return nil, fmt.Sprintf("%s does not operate in this round", company)
	case comp.Done:
		return nil, fmt.Sprintf("%s already finished its turn", company)
	}
	return comp, ""
}

// overTrainLimit1860 is how many trains a company has above the limit.
func (gs *GameService) overTrainLimit1860(comp *entity.Company) int {
	limit := gs.state.TrainLimit1860()
	if limit == 0 {
		return 0
	}
	return max(0, len(comp.Trains)-limit)
}

// mustReturn1860 is how many trains a company has to return now: at the start
// of its operating turn, before it runs or finishes. A company that has
// already acted this turn keeps its excess trains until its next turn.
func (gs *GameService) mustReturn1860(comp *entity.Company) int {
	if gs.state.SaleBundles[revenueDecisionKey(comp.Name)] == gs.setToken() {
		return 0
	}
	return gs.overTrainLimit1860(comp)
}

func (gs *GameService) excessProblem1860(comp *entity.Company) string {
	excess := gs.mustReturn1860(comp)
	if excess == 0 {
		return ""
	}
	return fmt.Sprintf("%s has %d trains, the limit is %d — it returns %d first: %s discard <train>",
		comp.Name, len(comp.Trains), gs.state.TrainLimit1860(), excess, comp.Name)
}

// ---------------------------------------------------------------------------
// Revenue
// ---------------------------------------------------------------------------

// leaseMost1860 is the most a leased train can earn: 40 plus 20 for every
// station up to its large station allowance.
func (gs *GameService) leaseMost1860() int {
	rules := gs.rules().Island
	return rules.LeaseBase + rules.LeasePerStation*gs.state.SmallestBankTrain1860().Large
}

// leaseProblem1860 checks the revenue of a leased train.
func (gs *GameService) leaseProblem1860(amount, subsidy int) string {
	s := gs.state
	rules := gs.rules().Island
	train := s.SmallestBankTrain1860()
	most := gs.leaseMost1860()
	switch {
	case s.Options[game.Option1860OriginalLease]:
		return "" // half of the normal revenue, rounded up, plus the subsidy
	case subsidy > 0:
		return "A leased train earns no subsidy for halts"
	case amount == 0:
		return ""
	case s.Options[game.Option1860SimpleLease] && amount != most:
		return fmt.Sprintf("A leased %s earns $%d (simplelease)", train.Name, most)
	case amount < rules.LeaseBase+2*rules.LeasePerStation || amount > most || (amount-rules.LeaseBase)%rules.LeasePerStation != 0:
		return fmt.Sprintf("A leased %s earns $%d plus $%d for each station it visits: $%d to $%d",
			train.Name, rules.LeaseBase, rules.LeasePerStation, rules.LeaseBase+2*rules.LeasePerStation, most)
	}
	return ""
}

// revenue1860 records what a company earned and whether it pays it out.
func (gs *GameService) revenue1860(cmd *game.Command) *game.Result {
	comp, problem := gs.operating1860(cmd.Params)
	if comp == nil {
		return no1860("%s", problem)
	}
	s := gs.state
	amount := getInt(cmd.Params, "amount")
	subsidy := getInt(cmd.Params, "subsidy")
	decision := getString(cmd.Params, "decision")
	pay := false
	switch {
	case cmd.Type == game.CmdPayDividends:
		if getBool(cmd.Params, "isHalf") {
			return no1860("1860 has no half dividend — use dividend or keep")
		}
		pay = true
	case decision == "dividend" || decision == "div" || decision == "d":
		pay = true
	case decision == "keep":
	default:
		return no1860("Unknown revenue decision: %s (use keep or dividend)", decision)
	}

	if res := gs.secondRevenueDecision(comp.Name); res != nil {
		return res
	}
	if problem := gs.excessProblem1860(comp); problem != "" {
		return no1860("%s", problem)
	}
	leases := s.Leasing1860(comp)
	switch {
	case amount < 0 || subsidy < 0:
		return no1860("Revenue cannot be negative")
	case amount%10 != 0 || subsidy%10 != 0:
		return no1860("Revenue and subsidy are multiples of $10")
	case subsidy > 0 && s.TracksClosed1860():
		return no1860("Halts no longer count: the Southern Railway has formed")
	case subsidy > 0 && s.Nationalised:
		return no1860("Halts no longer count: the railways are nationalised")
	case len(comp.Trains) == 0 && !leases && amount+subsidy > 0:
		return no1860("%s has no train — finish the turn with `%s done`", comp.Name, comp.Name)
	case pay && amount > 0 && comp.Receivership:
		return no1860("%s is in receivership and keeps its revenue", comp.Name)
	case pay && amount > 0 && leases:
		return no1860("%s is insolvent and keeps its revenue", comp.Name)
	case !pay && amount > 0 && s.Nationalised && !comp.Receivership && !leases:
		return no1860("The railways are nationalised — revenue is paid out")
	}
	if leases {
		// "If an insolvent company has insufficient funds to buy a train from the
		// bank, the company must lease a train" (Insolvency).
		if train := s.SmallestBankTrain1860(); amount > 0 && comp.Cash >= train.Cost {
			return no1860("%s can pay for a %s ($%d) — it buys one instead of leasing: %s train %s",
				comp.Name, train.Name, train.Cost, comp.Name, train.Name)
		}
		if problem := gs.leaseProblem1860(amount, subsidy); problem != "" {
			return no1860("%s", problem)
		}
	}

	if !pay || amount == 0 {
		comp.AdjustCash(amount + subsidy)
		effects := gs.decideRevenue1860(comp, 0)
		comp.LastRevenue = amount
		line := fmt.Sprintf("%s keeps $%d", comp.Name, amount)
		if leases {
			line = fmt.Sprintf("%s leases a %s and keeps $%d", comp.Name, s.SmallestBankTrain1860().Name, amount)
		}
		return done1860(comp.Name, effects, "%s", line+subsidyText1860(subsidy))
	}

	// Only players are paid; shares in the offering and the pool earn nothing.
	perShare := amount / comp.ShareSize
	var effects []string
	for _, name := range s.ClockwiseFrom(comp.President) {
		if held := s.GetSharesHeld(name, comp.Name); held > 0 {
			s.Players[name].AdjustCash(perShare * held)
			effects = append(effects, formatPayment(name, perShare*held))
		}
	}
	comp.AdjustCash(subsidy)
	effects = append(effects, gs.decideRevenue1860(comp, amount)...)
	comp.LastRevenue = amount
	return done1860(comp.Name, effects, "%s", fmt.Sprintf("%s pays $%d ($%d per share)", comp.Name, amount, perShare)+subsidyText1860(subsidy))
}

func subsidyText1860(subsidy int) string {
	if subsidy == 0 {
		return ""
	}
	return fmt.Sprintf(" and keeps a subsidy of $%d", subsidy)
}

// decideRevenue1860 records the revenue decision of the turn and moves the
// price: one space left without a dividend, a space right for every full share
// price in it, at most four. A price that stays goes under the others.
func (gs *GameService) decideRevenue1860(comp *entity.Company, dividend int) []string {
	comp.Operated = true
	comp.LastRevenue = dividend
	comp.Dividend = dividend
	gs.markRevenueDecision(comp.Name)
	spaces := game.DividendSpaces1862(dividend, comp.Value)
	if spaces < 0 {
		return gs.movePrice1860(comp, game.MoveLeft, -spaces)
	}
	return gs.movePrice1860(comp, game.MoveRight, spaces)
}

// withholdBankrupts1860 reports whether a company without a dividend goes
// bankrupt: its price is on one of the two cells next to 0.
func (gs *GameService) withholdBankrupts1860(comp *entity.Company) bool {
	ops := gs.rules().Ops()
	return ops.Price(ops.Move(comp.MarketPos, game.MoveLeft, 1)) == 0
}

// ---------------------------------------------------------------------------
// Trains
// ---------------------------------------------------------------------------

// buyTrain1860 buys a train from the bank or from another company as the last
// action of a turn (Buying trains).
func (gs *GameService) buyTrain1860(params map[string]interface{}) *game.Result {
	comp, problem := gs.operating1860(params)
	if comp == nil {
		return no1860("%s", problem)
	}
	s := gs.state
	train, ok := game.TrainInfo1860(getString(params, "train"))
	if !ok {
		return no1860("Unknown train %s — trains: 2+1 3+2 4+2 5+3 6+3 7+4 8+4 9+5", getString(params, "train"))
	}
	if comp.Receivership && len(comp.Trains) > 0 {
		return no1860("%s is in receivership and has a train — it buys no more", comp.Name)
	}
	if problem := gs.excessProblem1860(comp); problem != "" {
		return no1860("%s", problem)
	}
	if limit := s.TrainLimit1860(); limit > 0 && len(comp.Trains) >= limit {
		return no1860("%s has %d trains, the limit is %d", comp.Name, len(comp.Trains), limit)
	}

	seller, cost, returned := (*entity.Company)(nil), train.Cost, false
	if from := getString(params, "from"); from != "" {
		seller, problem = gs.trainSeller1860(comp, train, from)
		if problem != "" {
			return no1860("%s", problem)
		}
		cost = getInt(params, "price")
		if cost < 10 || cost%10 != 0 {
			return no1860("The price between companies is a multiple of $10, at least $10")
		}
	} else {
		returned = slices.Contains(s.BankTrains, train.Name)
		if next := s.NextNewTrain1860(); !returned && next.Name != train.Name {
			return no1860("The bank has no %s for sale — next: %s for $%d", train.Name, next.Name, next.Cost)
		}
		if comp.Receivership && train.Name != s.SmallestBankTrain1860().Name {
			return no1860("A company in receivership buys the smallest train: %s", s.SmallestBankTrain1860().Name)
		}
	}
	if comp.Cash < cost {
		return no1860("%s has $%d, the %s costs $%d (players cannot help)", comp.Name, comp.Cash, train.Name, cost)
	}

	// Buying trains is the last action, so the runs are over.
	var effects []string
	if !gs.revenueDecided(comp.Name) {
		if gs.withholdBankrupts1860(comp) {
			return no1860("%s has not run: with no dividend its price falls to $0 — record its revenue first", comp.Name)
		}
		effects = append(effects, comp.Name+" does not run")
		effects = append(effects, gs.decideRevenue1860(comp, 0)...)
	}

	comp.AdjustCash(-cost)
	comp.Trains = append(comp.Trains, train.Name)
	slices.Sort(comp.Trains)
	comp.Trainless = false
	if comp.Insolvent {
		comp.Insolvent = false
		effects = append(effects, comp.Name+" is solvent again")
	}
	switch {
	case seller != nil:
		seller.AdjustCash(cost)
		s.RemoveTrain1860(seller.Name, train.Name)
		return done1860(comp.Name, effects, "%s buys a %s from %s for $%d", comp.Name, train.Name, seller.Name, cost)
	case returned:
		s.TakeBankTrain1860(train.Name)
	default:
		if s.TrainsSold == nil {
			s.TrainsSold = map[string]int{}
		}
		s.TrainsSold[train.Name]++
		if s.TrainsSold[train.Name] == 1 {
			effects = append(effects, gs.openPhase1860(train)...)
		}
	}
	return done1860(comp.Name, effects, "%s buys a %s for $%d", comp.Name, train.Name, cost)
}

// trainSeller1860 checks a sale between two companies.
func (gs *GameService) trainSeller1860(buyer *entity.Company, train game.Train1860, from string) (*entity.Company, string) {
	seller := gs.state.Companies[strings.ToUpper(from)]
	switch {
	case seller == nil:
		return nil, fmt.Sprintf("Company %s not found", strings.ToUpper(from))
	case seller == buyer:
		return nil, "A company cannot buy its own train"
	case gs.state.Nationalised:
		return nil, "After nationalisation trains are only bought from the bank"
	case buyer.Receivership || seller.Receivership:
		return nil, "A company in receivership has no director to agree a price"
	case seller.Status == game.CompanyStatusBankrupt:
		return nil, seller.Name + " is bankrupt — its trains wait for a new director"
	case !slices.Contains(seller.Trains, train.Name):
		return nil, fmt.Sprintf("%s has no %s", seller.Name, train.Name)
	case len(seller.Trains) == 1 && len(buyer.Trains) > 0:
		return nil, fmt.Sprintf("%s has a train, so it cannot buy the only train of %s", buyer.Name, seller.Name)
	}
	return seller, ""
}

// openPhase1860 carries out what the first train of a type changes.
func (gs *GameService) openPhase1860(train game.Train1860) []string {
	s := gs.state
	if s.Phase == train.Phase {
		return nil // the first 2+1 train opens nothing
	}
	limit := s.TrainLimit1860()
	s.Phase = train.Phase
	effects := []string{"phase " + train.Phase}
	switch train.Phase {
	case "3":
		effects[0] += ": green tiles"
	case "5":
		effects[0] += ": russet tiles"
	}
	if train.Rusts != "" {
		for _, info := range game.Companies1860 {
			comp := s.Companies[info.Ticker]
			if comp == nil {
				continue
			}
			count := 0
			for slices.Contains(comp.Trains, train.Rusts) {
				s.RemoveTrain1860(comp.Name, train.Rusts)
				count++
			}
			if count > 0 {
				effects = append(effects, fmt.Sprintf("%s loses %d %s", comp.Name, count, train.Rusts))
			}
		}
		s.BankTrains = slices.DeleteFunc(slices.Clone(s.BankTrains), func(name string) bool { return name == train.Rusts })
	}
	if now := s.TrainLimit1860(); now != limit {
		effects = append(effects, fmt.Sprintf("train limit %d", now))
	}
	switch train.Phase {
	case "6":
		effects = append(effects, "FISHBOURNE is for sale")
	case "8":
		s.CertLimit = 0
		effects = append(effects, "no certificate limit any more, and sales no longer lower prices")
	case "9":
		s.SouthernRound = s.RoundNumber
		effects = append(effects, "the Southern Railway forms — track and bases may be built until the next stock round")
	}
	return effects
}

// discardTrain1860 returns a train over the limit to the bank, without
// compensation, at the start of the company's turn.
func (gs *GameService) discardTrain1860(params map[string]interface{}) *game.Result {
	comp, problem := gs.operating1860(params)
	if comp == nil {
		return no1860("%s", problem)
	}
	train, ok := game.TrainInfo1860(getString(params, "train"))
	switch {
	case !ok || !slices.Contains(comp.Trains, train.Name):
		return no1860("%s has no train %s", comp.Name, getString(params, "train"))
	case gs.overTrainLimit1860(comp) == 0:
		return no1860("%s is not over the train limit, and the bank buys no trains", comp.Name)
	case gs.mustReturn1860(comp) == 0:
		return no1860("%s keeps its excess trains until the start of its next operating turn", comp.Name)
	}
	gs.state.RemoveTrain1860(comp.Name, train.Name)
	gs.state.BankTrains = append(gs.state.BankTrains, train.Name)
	slices.Sort(gs.state.BankTrains)
	return done1860(comp.Name, []string{fmt.Sprintf("the bank sells it for $%d", train.Cost)},
		"%s returns a %s to the bank", comp.Name, train.Name)
}

// ---------------------------------------------------------------------------
// End of a turn
// ---------------------------------------------------------------------------

// companyDone1860 ends a turn. Without a revenue decision nothing was paid, and
// a company without a train becomes insolvent unless it has no route.
func (gs *GameService) companyDone1860(params map[string]interface{}) *game.Result {
	comp, problem := gs.operating1860(params)
	if comp == nil {
		return no1860("%s", problem)
	}
	if problem := gs.excessProblem1860(comp); problem != "" {
		return no1860("%s", problem)
	}
	s := gs.state
	if len(comp.Trains) == 0 {
		cheapest := s.SmallestBankTrain1860()
		if comp.Cash >= cheapest.Cost {
			return no1860("%s has no train and $%d — it must buy one: %s train %s ($%d)",
				comp.Name, comp.Cash, comp.Name, cheapest.Name, cheapest.Cost)
		}
	}

	var effects []string
	if !gs.revenueDecided(comp.Name) {
		effects = append(effects, comp.Name+" does not run")
		effects = append(effects, gs.decideRevenue1860(comp, 0)...)
	}
	comp.Done = true
	if comp.Floated && len(comp.Trains) == 0 && !comp.Insolvent && !getBool(params, "noroute") {
		comp.Insolvent = true
		effects = append(effects, fmt.Sprintf("%s has no train — it is insolvent and leases one from now on (without a route: undo and type `%s done noroute`)", comp.Name, comp.Name))
	}
	s.AdvanceActiveCompany()
	return done1860(comp.Name, effects, "%s done for OR %d.%d", comp.Name, s.RoundNumber, s.ORNumber)
}

// ---------------------------------------------------------------------------
// Rounds
// ---------------------------------------------------------------------------

// nextRound1860 ends a round and starts the next.
func (gs *GameService) nextRound1860(params map[string]interface{}) *game.Result {
	s := gs.state
	to := game.RoundType(strings.ToUpper(getString(params, "round")))
	leavingOR := s.Round == game.RoundOR
	switch {
	case to != game.RoundSR && to != game.RoundOR:
		return no1860("Unknown round type: %s (use SR or OR)", to)
	case !s.AuctionOver:
		return no1860("%s", gs.auctionProblem1860())
	case to == game.RoundSR && !leavingOR:
		return no1860("Operating rounds follow the stock round: next OR")
	case to == game.RoundSR && s.Nationalised:
		return no1860("There are no more stock rounds: the railways are nationalised")
	}

	var effects []string
	if leavingOR {
		effects = append(effects, gs.notDoneLine()...)
		reason := ""
		switch {
		case s.EndgameTriggered:
			reason = "a price reached $340"
		case s.BankBroken:
			reason = "the bank is empty"
		}
		if reason == "" && s.Nationalised {
			lines, over := gs.closeRailways1860()
			effects = append(effects, lines...)
			if over {
				reason = "the last railways have closed"
			}
		}
		if reason != "" {
			line, scores := gs.finishGame(reason)
			return done1860("", append(effects, scores...), "%s", line)
		}
	} else {
		gs.settlePriorityDeal()
		s.DealCard = s.PriorityDeal
	}
	effects = append(effects, gs.nationalise1860()...)
	if s.Nationalised {
		to = game.RoundOR
	}

	if to == game.RoundSR {
		return gs.stockRound1860(effects)
	}
	if leavingOR {
		s.ORNumber++
		if s.ORsInSet > 0 && s.ORNumber > s.ORsInSet {
			effects = append(effects, fmt.Sprintf("the set has %d operating rounds, %d played — this OR is beyond the set",
				s.ORsInSet, s.ORNumber-1))
		}
	} else {
		s.ORNumber = 1
		s.ORsInSet = s.Phase1860().ORs
	}
	gs.endTurn1860()
	s.Round = game.RoundOR
	if income := gs.payIncome(); income != "" {
		paid := strings.Split(income, ", ")
		slices.Sort(paid)
		effects = append(effects, paid...)
	}
	for _, comp := range s.Companies {
		comp.Dividend = 0
	}
	s.SetupOperatingRound()
	if !s.Nationalised {
		if s.ORsInSet > 0 && s.ORNumber > s.ORsInSet {
			effects = append(effects, fmt.Sprintf("operating round %d (beyond the set of %d)", s.ORNumber, s.ORsInSet))
		} else {
			effects = append(effects, fmt.Sprintf("operating round %d of %d", s.ORNumber, max(s.ORsInSet, s.ORNumber)))
		}
	}
	return done1860("", effects, "Next OR %d.%d", s.RoundNumber, s.ORNumber)
}

func (gs *GameService) auctionProblem1860() string {
	return "The opening auction is not over — still to sell: " + strings.Join(gs.openLots1860(), ", ")
}

// stockRound1860 begins a stock round. The priority deal holder starts it, and
// the holder's seat counts for the tie of a bankruptcy.
func (gs *GameService) stockRound1860(effects []string) *game.Result {
	s := gs.state
	if s.ORNumber < s.ORsInSet {
		effects = append(effects, fmt.Sprintf("the set has %d operating rounds, %d played", s.ORsInSet, s.ORNumber))
	}
	s.Round = game.RoundSR
	s.RoundNumber++
	s.ORNumber = 1
	gs.settlePriorityDeal()
	s.DealCard = s.PriorityDeal
	gs.endTurn1860()
	if s.SouthernRound > 0 && s.RoundNumber == s.SouthernRound+1 {
		effects = append(effects, "no more track or bases, and halts no longer count")
	}
	effects = append(effects, gs.openLayers1860(true)...)
	return done1860("", effects, "Next SR %d", s.RoundNumber)
}

// nationalise1860 forms British Rail at the end of a round once the Southern
// Railway exists and every operating company with a director has a train.
func (gs *GameService) nationalise1860() []string {
	s := gs.state
	if s.SouthernRound == 0 || s.Nationalised {
		return nil
	}
	directed := 0
	for _, comp := range s.Companies {
		if !comp.Floated || comp.President == "" {
			continue
		}
		if len(comp.Trains) == 0 {
			return nil
		}
		directed++
	}
	if directed == 0 {
		return nil
	}
	s.Nationalised = true
	s.BankBroken = false
	effects := []string{"the railways are nationalised — no more stock rounds, all revenue is paid out and the bank cannot run out"}
	for _, info := range game.Companies1860 {
		if comp := s.Companies[info.Ticker]; comp != nil && comp.Status == game.CompanyStatusBankrupt {
			effects = append(effects, comp.Name+" is bankrupt and out of the game")
		}
	}
	return effects
}

// closeRailways1860 ends an operating round after nationalisation: the two
// companies with the lowest dividends cease to operate, with every other one
// that paid as little. The last one or two companies have just run for the last
// time, and the game is over.
func (gs *GameService) closeRailways1860() (effects []string, over bool) {
	var running []*entity.Company
	for _, info := range game.Companies1860 {
		if comp := gs.state.Companies[info.Ticker]; comp != nil && comp.Floated && comp.Status != game.CompanyStatusNationalised {
			running = append(running, comp)
		}
	}
	if len(running) <= 2 {
		return nil, true
	}
	slices.SortStableFunc(running, func(a, b *entity.Company) int { return a.Dividend - b.Dividend })
	highest := running[1].Dividend
	left := 0
	for _, comp := range running {
		if comp.Dividend > highest {
			left++
			continue
		}
		comp.Status = game.CompanyStatusNationalised
		effects = append(effects, fmt.Sprintf("%s ceases to operate (dividend $%d), its price stays $%d", comp.Name, comp.Dividend, comp.Value))
	}
	return effects, left == 0
}
