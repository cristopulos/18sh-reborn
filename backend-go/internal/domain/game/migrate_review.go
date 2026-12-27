package game

import (
	"fmt"
	"strings"
)

// RevenueDecisionKey marks in SaleBundles a corporation that already took its
// revenue or dividend decision in the round the value names (SetToken).
func RevenueDecisionKey(company string) string { return revenueDecisionPrefix + company }

// TopReachedKey marks in SaleBundles an 1862 company that reached the top of
// the market.
func TopReachedKey(company string) string { return topReachedPrefix + company }

// TopReachedValueMark is the mark of a top position that a manual `value`
// command created itself; a later `value` may correct it. Any other mark is a
// genuine reach that the game ends on.
const TopReachedValueMark = "value"

// TopReachedMarked reports whether any 1862 company has reached the top.
func (s *State) TopReachedMarked() bool { return s.hasMark(topReachedPrefix) }

// RevenueDecisionUnknown follows the round in the mark of a corporation in a
// save that does not tell whether it took its revenue decision.
const RevenueDecisionUnknown = "?"

const (
	revenueDecisionPrefix = "revdecision|"
	topReachedPrefix      = "top|"
)

// BankByHand is the BankSetBy value of a bank the table chose itself.
const BankByHand = "hand"

// SetToken identifies the current round including its place in the OR set
// ("OR2.1", "MA2.1").
func (s *State) SetToken() string {
	return fmt.Sprintf("%s%d.%d", s.Round, s.RoundNumber, s.ORNumber)
}

func (s *State) hasMark(prefix string) bool {
	for key := range s.SaleBundles {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

// migrateReviewedRules brings saves from before the rules review of 1830,
// 1846, 1849, 1862 and 1889 up to date. A save that already carries the
// review's marks is left as it is.
func (s *State) migrateReviewedRules() {
	s.migrateRevenueDecisions()
	s.migrateBankSetBy()
	s.migrateDraftTurn()
	s.migrateTopReached()
	s.migrateClosedCompanyPrivates()
	s.migrateIndependents()
}

// migrateRevenueDecisions finds in the log which corporations already took
// their revenue decision this round: `done` must not move the price a second
// time, and a second decision is refused.
func (s *State) migrateRevenueDecisions() {
	if s.Round != RoundOR || s.hasMark(revenueDecisionPrefix) {
		return
	}
	logged := false // the log covers this round: `next OR` is its first entry
	for _, entry := range s.playedLog() {
		if entry.Round != string(s.Round) || entry.RoundNumber != s.RoundNumber || entry.ORNumber != s.ORNumber {
			continue
		}
		logged = true
		command := CommandType(entry.Command)
		if (command == CmdPayRevenue || command == CmdPayDividends || command == CmdHudson) && s.Companies[entry.Actor] != nil {
			s.SaleBundles[RevenueDecisionKey(entry.Actor)] = s.SetToken()
		}
	}
	if logged || !s.Rules().Market.DoneWithholds {
		return
	}
	for name, comp := range s.Companies { // unknown: leave the prices alone
		if comp.Floated && !comp.Done {
			s.SaleBundles[RevenueDecisionKey(name)] = s.SetToken() + RevenueDecisionUnknown
		}
	}
}

// playedLog is the log without undone commands. Earlier versions kept those,
// with an entry for each undo after them.
func (s *State) playedLog() []LogEntry {
	var played []LogEntry
	for _, entry := range s.Log {
		if CommandType(entry.Command) != CmdUndo {
			played = append(played, entry)
		} else if len(played) > 0 {
			played = played[:len(played)-1]
		}
	}
	return played
}

// migrateBankSetBy: a bank that is not the 1846 preset for the players was
// chosen by the table.
func (s *State) migrateBankSetBy() {
	presets := s.Rules().Presets
	if len(presets.BankByPlayers) == 0 || s.BankSetBy != "" || s.BankSize == 0 {
		return
	}
	if s.BankSize != presets.BankFor(max(2, s.PlayerCountForLimit())) {
		s.BankSetBy = BankByHand
	}
}

// migrateDraftTurn gives the first turn back to the first seat when private
// purchases moved it during the 1846 draft. Only a game in which nothing else
// can have moved it qualifies.
func (s *State) migrateDraftTurn() {
	if !s.Rules().PrivateDraft || s.Round != RoundSR || s.RoundNumber > 1 || len(s.TurnOrder) == 0 {
		return
	}
	drafted := false
	for _, entry := range s.Log {
		switch CommandType(entry.Command) {
		case CmdBuyPrivate:
			drafted = true
		case CmdPass, CmdSetPar, CmdBuyShares, CmdSellShares, CmdNextRound:
			return
		}
	}
	for _, comp := range s.Companies {
		if comp.Par > 0 || comp.Floated {
			return
		}
	}
	if drafted {
		s.NextSRPlayer, s.PriorityDeal = s.TurnOrder[0], s.TurnOrder[0]
	}
}

// migrateTopReached rebuilds the 1862 top-of-market marks of an old save:
// every company standing on the top cell without a mark counts as having
// reached it, and a genuine reach already in the log keeps its mark even if the
// price later fell back. The log tells a manual `value` typo (correctable)
// from a real reach; without that evidence a company on the top cell is a real
// reach. When the save says the game ended but no company can be placed, the
// end of the game stands.
func (s *State) migrateTopReached() {
	rules := s.Rules()
	ops := rules.Ops()
	if !rules.Chartered.Enabled || !ops.Valid() {
		return
	}
	topPos, top := ops.SnapDown(1 << 30)
	if !ops.Zones(topPos).Endgame {
		return
	}
	reached := fmt.Sprintf("→ %s%d", s.Currency, top)
	genuine := map[string]bool{}
	valueLast := map[string]bool{}
	for _, entry := range s.playedLog() {
		if CommandType(entry.Command) == CmdSetValue {
			if entry.Actor != "" {
				valueLast[entry.Actor] = true
			}
			continue
		}
		for _, line := range entry.Effects {
			name, _, _ := strings.Cut(line, " ")
			if s.Companies[name] == nil {
				continue
			}
			if strings.Contains(line, "price ") || strings.Contains(line, "→") {
				valueLast[name] = false
			}
			if strings.Contains(line, reached) {
				genuine[name] = true
			}
		}
	}
	anyAtTop := false
	for name, comp := range s.Companies {
		if comp == nil || comp.MarketPos == NotOnMarket {
			continue
		}
		atTop := ops.Zones(comp.MarketPos).Endgame
		anyAtTop = anyAtTop || atTop
		key := TopReachedKey(name)
		mark := s.SaleBundles[key]
		if mark != "" {
			// Normalise a legacy mark: the log may show it came from `value`.
			if mark != TopReachedValueMark && !genuine[name] && valueLast[name] {
				s.SaleBundles[key] = TopReachedValueMark
			}
			continue
		}
		switch {
		case genuine[name]:
			s.SaleBundles[key] = "1"
		case atTop && valueLast[name]:
			s.SaleBundles[key] = TopReachedValueMark
		case atTop:
			s.SaleBundles[key] = "1"
		}
	}
	if s.EndgameTriggered && !s.TopReachedMarked() && !anyAtTop {
		// The old save says the game ended but its history does not say
		// which company reached the top: keep the end of the game.
		s.SaleBundles[topReachedPrefix] = "1"
	}
	if s.TopReachedMarked() {
		s.EndgameTriggered = true
	}
}

// migrateClosedCompanyPrivates closes an 1849 private still owned by a company
// that has left play: closing a company releases its privates (11).
func (s *State) migrateClosedCompanyPrivates() {
	if s.GameVariant != "1849" {
		return
	}
	for _, private := range s.Privates {
		if private == nil || private.Closed || private.Owner == "" {
			continue
		}
		comp := s.Companies[private.Owner]
		if comp == nil || comp.Status != CompanyStatusLiquidated {
			continue
		}
		private.Closed = true
		private.IncomeRemoved = true
		private.Owner = ""
	}
}

// migrateIndependents records for the map which corporation bought an 1846
// Independent Railroad: it takes over the station and train.
func (s *State) migrateIndependents() {
	if s.GameVariant != "1846" {
		return
	}
	for _, private := range s.Privates {
		known := false
		for _, t := range s.Takeovers {
			known = known || t.Company == private.Name
		}
		if private.Treasury > 0 && !known && s.Companies[private.Owner] != nil {
			s.Takeovers = append(s.Takeovers, Takeover{Company: private.Name, By: private.Owner})
		}
	}
}
