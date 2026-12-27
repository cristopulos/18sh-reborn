package application_test

// The properties of the random-command test (random_games_test.go). Every
// property compares the table before a command with the table after it.
//
// The expected numbers are worked out here from the rulebooks, not by calling
// the program: the test reads only the stored state (cash, share records,
// printed market cells) and never GetCertCount, GetBankRemaining,
// LastCertProblem or the final-score code to decide what is right.

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// problem is one broken property. key groups problems of the same kind: the
// command list is shortened as long as the same key still turns up.
type problem struct {
	key, text string
	who       string   // money: whose cash is wrong
	extra     int      // money: how much too much they have
	fields    []string // tables that should be equal: the fields that differ
}

// tableView is a deep copy of the parts of the state that the properties
// read. It is copied field by field so that it does not depend on State.Clone,
// which is one of the things under test.
type tableView struct {
	variant              string
	round                game.RoundType
	roundNumber, or      int
	phase                string
	options              map[string]bool
	players              map[string]entity.Player
	companies            map[string]entity.Company
	held                 map[string]map[string]int // company -> owner -> shares
	shorts               map[string]map[string]int // company -> player -> shares sold short
	records              []string                  // share records that are wrong in themselves
	privates             []game.PrivateCompany
	order, queue         []string
	active               string
	orRate, rate         int
	loansTaken           int
	bankSize             int
	credits, toBank      bool
	lner, gameOver       bool
	certCounts           map[string]int
	scores, worth        map[string]int
	gone, removed        []string        // companies that left play; 1846: not in this game
	decided              map[string]bool // companies that paid or kept revenue this operating round
	ran                  map[string]bool // the same, with a Hudson manoeuvre or a turn ended without revenue
	eTokenSold           int
	roundingMethod       game.RoundingMethod
	layout               *game.MarketLayout // printed board, never changes
	seats, certLimit     int                // players at the start and the limit shown
	bonds                map[string]string  // 1849: the operating round a company issued its bond in
	priority, nextInTurn string
	isle                 isleView          // 1860
	startOrder           []string          // 1849: the companies that take part, in order
	decidedIn            map[string]string // 1849: the round a company last typed its revenue in
}

func viewOf(st *game.State) *tableView {
	v := &tableView{
		variant: st.GameVariant, round: st.Round, roundNumber: st.RoundNumber, or: st.ORNumber,
		phase: st.Phase, options: map[string]bool{},
		players: map[string]entity.Player{}, companies: map[string]entity.Company{},
		held: map[string]map[string]int{}, shorts: map[string]map[string]int{},
		order: slices.Clone(st.TurnOrder), queue: slices.Clone(st.ORQueue), active: st.ActiveCompany,
		orRate: st.ORInterestRate, rate: st.InterestRate, loansTaken: st.LoansTaken, bankSize: st.BankSize,
		credits: st.CompanyCredits, toBank: st.SharesToBank, lner: st.LNERFormed, gameOver: st.GameOver,
		certCounts: map[string]int{}, scores: map[string]int{}, worth: maps.Clone(st.NetWorth),
		removed: slices.Clone(st.RemovedCorps), decided: map[string]bool{}, ran: map[string]bool{},
		eTokenSold: st.ETokenSold, roundingMethod: st.RoundingMethod, layout: st.MarketLayout,
		seats: st.PlayerCount, certLimit: st.CertLimit,
		priority: st.PriorityDeal, nextInTurn: st.NextSRPlayer,
		startOrder: slices.Clone(st.StartOrder), decidedIn: map[string]string{},
	}
	v.isle = isleOf(st)
	for name := range st.Companies {
		v.decidedIn[name] = st.SaleBundles["revdecision|"+name]
	}
	for _, t := range st.Takeovers {
		v.gone = append(v.gone, t.Company)
	}
	for _, e := range st.Log {
		if e.Round == string(v.round) && e.RoundNumber == v.roundNumber && e.ORNumber == v.or {
			switch game.CommandType(e.Command) {
			case game.CmdPayRevenue, game.CmdPayDividends, game.CmdHudson, game.CmdBuyTrain:
				v.ran[e.Actor] = true
			case game.CmdCompanyDone: // 18USA and 18Mex: the turn ends without a decision
				if c := st.Companies[e.Actor]; c != nil && c.Floated && v.variant != "18USA" {
					v.ran[e.Actor] = true
				}
			}
		}
		if e.Round == string(v.round) && e.RoundNumber == v.roundNumber && e.ORNumber == v.or &&
			(e.Command == string(game.CmdPayRevenue) || e.Command == string(game.CmdPayDividends)) {
			v.decided[e.Actor] = true
		}
	}
	for name, on := range st.Options {
		v.options[name] = on
	}
	for name, p := range st.Players {
		v.players[name] = *p
	}
	for name, c := range st.Companies {
		v.companies[name] = *c.Clone()
	}
	for _, s := range st.Shares {
		if s.Count < 0 {
			v.records = append(v.records, fmt.Sprintf("%s holds %d %s", s.Owner, s.Count, s.Company))
		}
		if s.Count == 0 {
			continue
		}
		if v.held[s.Company] == nil {
			v.held[s.Company] = map[string]int{}
		}
		if _, twice := v.held[s.Company][s.Owner]; twice {
			v.records = append(v.records, fmt.Sprintf("%s has two records for %s", s.Owner, s.Company))
		}
		v.held[s.Company][s.Owner] += s.Count
	}
	for _, s := range st.Shorts {
		if s.Count <= 0 {
			v.records = append(v.records, fmt.Sprintf("%s has a short of %d %s", s.Owner, s.Count, s.Company))
		}
		if v.shorts[s.Company] == nil {
			v.shorts[s.Company] = map[string]int{}
		}
		v.shorts[s.Company][s.Owner] += s.Count
	}
	for _, p := range st.Privates {
		v.privates = append(v.privates, *p)
	}
	for name, n := range st.CertCounts {
		v.certCounts[name] = n
	}
	for name, n := range st.FinalScores {
		v.scores[name] = n
	}
	return v
}

// now names the current round: "OR 2.1".
func (v *tableView) now() string {
	return fmt.Sprintf("%s %d.%d", v.round, v.roundNumber, v.or)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sumOf(m map[string]int) int {
	total := 0
	for _, n := range m {
		total += n
	}
	return total
}

// cash returns the money of every player and company.
func (v *tableView) cash() map[string]int {
	m := make(map[string]int, len(v.players)+len(v.companies))
	for name, c := range v.companies {
		m[name] = c.Cash
	}
	for name, p := range v.players {
		m[name] += p.Cash
	}
	return m
}

// private finds a private by name: the 1849 privates have no ID.
func (v *tableView) private(name string) *game.PrivateCompany {
	for i := range v.privates {
		if v.privates[i].Name == name {
			return &v.privates[i]
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// The table on its own
// ---------------------------------------------------------------------------

// checkTable checks what must be true of every table, whatever led to it.
func checkTable(v *tableView) []problem {
	var out []problem
	add := func(key, format string, args ...any) {
		out = append(out, problem{key: key, text: fmt.Sprintf(format, args...)})
	}
	for _, r := range v.records {
		add("shares: bad record", "%s", r)
	}
	is1862 := v.variant == "1862"

	// Holders are known and the shares of a company add up to its size.
	for _, company := range sortedKeys(v.held) {
		if _, ok := v.companies[company]; !ok {
			add("shares: unknown company", "there are shares of %s, which is not in the game: %v", company, v.held[company])
		}
		for _, owner := range sortedKeys(v.held[company]) {
			_, isPlayer := v.players[owner]
			_, isCompany := v.companies[owner]
			if !isPlayer && !isCompany && owner != game.PoolOwner && !(is1862 && owner == game.RedeemedOwner) {
				add("shares: unknown holder", "%s holds %d %s but is not in the game", owner, v.held[company][owner], company)
				out[len(out)-1].who = owner
			}
		}
	}
	for _, company := range sortedKeys(v.shorts) {
		if _, ok := v.companies[company]; !ok {
			add("shorts: unknown company", "there are shorts of %s, which is not in the game", company)
		}
		for owner := range v.shorts[company] {
			// A bankrupt player's shorts go to the open market (18USA §15).
			if _, ok := v.players[owner]; !ok && owner != game.PoolOwner {
				add("shorts: unknown player", "%s has a short of %s but is not in the game", owner, company)
			}
		}
	}
	for _, name := range sortedKeys(v.companies) {
		c := v.companies[name]
		if c.ShareSize <= 0 {
			add("shares: company size", "%s has %d shares", name, c.ShareSize)
			continue
		}
		// Every share is somewhere: unsold with the company, with a player or
		// another company, in the open market, or (1862) redeemed. In 18USA a
		// short sale puts one borrowed share into the open market (1817 §7.4),
		// so there is one more share for every open short.
		want := c.ShareSize + sumOf(v.shorts[name])
		if c.Status == liquidated || is1862 && c.Par == 0 {
			want = 0 // out of the game, or waiting to be started again
		}
		if got := sumOf(v.held[name]); got != want {
			add("shares: total", "%s has %d shares in play, want %d (size %d, %d short): %v",
				name, got, want, c.ShareSize, sumOf(v.shorts[name]), v.held[name])
		}
	}

	out = append(out, checkPresidents(v)...)
	out = append(out, checkMarket(v)...)
	out = append(out, checkOperatingOrder(v)...)

	for _, name := range sortedKeys(v.players) {
		if got, want := v.certCounts[name], countCertificates(v, name); got != want {
			add("certificates", "%s has %d certificates that count, the tracker says %d", name, want, got)
		}
	}
	for _, p := range v.privates {
		if p.Owner == "" {
			continue
		}
		_, isPlayer := v.players[p.Owner]
		_, isCompany := v.companies[p.Owner]
		if !isPlayer && !isCompany {
			add("privates: unknown owner", "%s belongs to %s, who is not in the game", p.Name, p.Owner)
			out[len(out)-1].who = p.Owner
		}
	}
	for _, name := range v.order {
		if _, ok := v.players[name]; !ok {
			add("order: unknown player", "%s is in the turn order but not in the game", name)
		}
	}
	if v.variant == "18USA" {
		loans := 0
		for _, c := range v.companies {
			loans += c.Loans
		}
		if loans != v.loansTaken {
			add("loans: total", "the companies have %d loans, the bank has lent %d", loans, v.loansTaken)
		}
		if want := loanRate(loans, orElse(v.seats, len(v.players))); v.rate != want { // the board side is chosen at the start
			add("loans: rate", "the interest is %d per loan with %d loans and %d players, want %d", v.rate, loans, len(v.players), want)
		}
	}
	for what, name := range map[string]string{"priority deal": v.priority, "player to act": v.nextInTurn} {
		if _, ok := v.players[name]; name != "" && !ok {
			add("order: unknown player", "the %s is with %s, who is not in the game", what, name)
		}
	}
	return out
}

// directorShares is the size of the president's certificate: 30% in 1862
// (three shares), otherwise two shares: 20% of ten, 40% of five and all of a
// two-share company (18USA §6.2).
func directorShares(v *tableView, c entity.Company) int {
	if v.variant == "1862" {
		return 3
	}
	return min(2, c.ShareSize)
}

func checkPresidents(v *tableView) []problem {
	var out []problem
	for _, name := range sortedKeys(v.companies) {
		c := v.companies[name]
		if c.President == "" {
			continue
		}
		pres, ok := v.players[c.President]
		if !ok {
			out = append(out, problem{key: "president: unknown", text: fmt.Sprintf("%s is run by %s, who is not a player", name, c.President)})
			continue
		}
		have := v.held[name][c.President]
		if v.variant == "18USA" && !c.Floated {
			continue // `par` names the president; the certificate is bought next
		}
		need := directorShares(v, c)
		if v.variant == "18USA" && have >= 1 {
			// 14.1.2: after a merger the most shares decide, even a single one.
			most := 0
			for player := range v.players {
				most = max(most, v.held[name][player])
			}
			need = min(need, most)
		}
		if have < need {
			out = append(out, problem{key: "president: too few shares", who: name, text: fmt.Sprintf("%s is run by %s, who holds %d shares; the president's certificate is %d", name, c.President, have, need)})
		}
		if pres.Bankrupt {
			out = append(out, problem{key: "president: bankrupt", text: fmt.Sprintf("%s is run by the bankrupt %s", name, c.President)})
		}
		for _, rival := range sortedKeys(v.players) {
			if n := v.held[name][rival]; n > have && !v.players[rival].Bankrupt {
				out = append(out, problem{key: "president: not the largest holder", who: name, text: fmt.Sprintf("%s is run by %s with %d shares while %s holds %d", name, c.President, have, rival, n)})
				break
			}
		}
	}
	return out
}

// smallPresident tells whether the rules allow a president without a full
// certificate: when two 18USA companies merge "the player with the most shares is
// the president" (18usa.txt 14.1.2), and closing a short in the merger may leave
// that player with one share. It stays allowed until the president or the
// holding changes.
func smallPresident(cmd *game.Command, before, after *tableView, company string) bool {
	if after.variant != "18USA" {
		return false
	}
	now, was := after.companies[company], before.companies[company]
	have := after.held[company][now.President]
	if cmd.Type == game.CmdMerge && args(cmd.Params).str("survivor") == company {
		absorbed := args(cmd.Params).str("absorbed")
		return before.shorts[absorbed][now.President]+before.shorts[company][now.President] > 0
	}
	return was.President == now.President && was.ShareSize == now.ShareSize && before.held[company][now.President] == have &&
		have < directorShares(before, was)
}

// checkMarket checks that every token lies on a printed cell and that the
// company's price is the number printed there.
func checkMarket(v *tableView) []problem {
	if v.layout == nil {
		return nil
	}
	var out []problem
	for _, name := range sortedKeys(v.companies) {
		c := v.companies[name]
		if c.MarketPos == game.NotOnMarket {
			if c.Value != 0 {
				out = append(out, problem{key: "market: price without a token", text: fmt.Sprintf("%s is worth %d but is not on the market", name, c.Value)})
			}
			continue
		}
		row, col := 0, c.MarketPos
		if len(v.layout.Rows) > 1 {
			row, col = c.MarketPos/100, c.MarketPos%100
		}
		if row >= len(v.layout.Rows) || col >= len(v.layout.Rows[row]) || col < 0 {
			out = append(out, problem{key: "market: off the board", text: fmt.Sprintf("%s's token is at row %d column %d", name, row, col)})
			continue
		}
		cell := v.layout.Rows[row][col]
		if cell.Value != c.Value {
			out = append(out, problem{key: "market: wrong price", text: fmt.Sprintf("%s is worth %d but its cell (row %d column %d) says %d", name, c.Value, row, col, cell.Value)})
		}
		if cell.Value == 0 && cell.Zone == "" {
			out = append(out, problem{key: "market: empty cell", text: fmt.Sprintf("%s's token is on the empty cell row %d column %d", name, row, col)})
		}
		if len(v.layout.Rows) > 1 && (c.MarketCell == nil || c.MarketCell.Row != row || c.MarketCell.Col != col) {
			out = append(out, problem{key: "market: cell not in step", text: fmt.Sprintf("%s is at row %d column %d, shown at %+v", name, row, col, c.MarketCell)})
		}
	}
	return out
}

func checkOperatingOrder(v *tableView) []problem {
	var out []problem
	seen := map[string]bool{}
	for _, name := range v.queue {
		if seen[name] {
			out = append(out, problem{key: "order: company twice", text: fmt.Sprintf("%s is twice in the operating order %v", name, v.queue)})
		}
		seen[name] = true
		c, ok := v.companies[name]
		if !ok || c.Status == liquidated {
			out = append(out, problem{key: "order: closed company", text: fmt.Sprintf("%s has left the game but is in the operating order %v", name, v.queue)})
		}
	}
	if v.active != "" && !seen[v.active] {
		out = append(out, problem{key: "order: active company", text: fmt.Sprintf("%s is operating but is not in the order %v", v.active, v.queue)})
	}
	return out
}

// countCertificates counts a player's certificates by hand. Every share is one
// certificate, except that the president's certificate and the last
// certificate of an 1849 company hold several shares. Privates count in 1830,
// 1846, 1849 and 1889; 18USA §7.3 leaves them out, and 1862 has none. Shares of
// companies in yellow, orange and brown cells do not count (1830 §4.4, 1889 p. 8).
func countCertificates(v *tableView, player string) int {
	total := 0
	for name, owners := range v.held {
		n := owners[player]
		c := v.companies[name]
		if n == 0 || freeOfCertLimit(v, c) {
			continue
		}
		total += n
		if cover := directorShares(v, c); c.President == player && n >= cover {
			total -= cover - 1
		}
		if v.variant == "1849" && c.LastCert == player {
			total--
		}
	}
	if v.variant != "18USA" {
		for _, p := range v.privates {
			if p.Owner == player && !p.Closed {
				total++
			}
		}
	}
	return total
}

// freeOfCertLimit tells whether a company's token is in a coloured cell. The
// colours come from the printed boards of 1830 (yellow, orange, brown) and
// 1889 (yellow, orange, brown); see coloured1830 and coloured1889.
func freeOfCertLimit(v *tableView, c entity.Company) bool {
	if c.MarketPos == game.NotOnMarket {
		return false
	}
	at := [2]int{c.MarketPos / 100, c.MarketPos % 100}
	switch v.variant {
	case "1830":
		return coloured1830[at[0]] > at[1]
	case "1889 Shikkoku":
		return coloured1889[at[0]] > at[1]
	}
	return false
}

// coloured1830 and coloured1889 give, for each row of the printed board, how
// many cells from the left are yellow, orange or brown. 1830 §4.4: yellow
// boxes and below; 1889 board: yellow and below.
var (
	coloured1830 = map[int]int{0: 1, 1: 2, 2: 3, 3: 4, 4: 4, 5: 5, 6: 5, 7: 6, 8: 9, 9: 9, 10: 9}
	coloured1889 = map[int]int{5: 1, 6: 2, 7: 3, 8: 4, 9: 4, 10: 4}
)

// certificateLimits are the tables printed in the rulebooks, by players. The
// 1846 limit also depends on the companies left, see checkCompanies1846.
var certificateLimits = map[string]map[int]int{
	"1830":          {2: 28, 3: 20, 4: 16, 5: 13, 6: 11},
	"1849":          {3: 12, 4: 11, 5: 9},
	"1860":          {2: 32, 3: 21, 4: 16},
	"1862":          {2: 25, 3: 18, 4: 13, 5: 11, 6: 10, 7: 9, 8: 8},
	"1889 Shikkoku": {2: 25, 3: 19, 4: 14, 5: 12, 6: 11},
	"18USA":         {2: 32, 3: 21, 4: 16, 5: 16, 6: 13, 7: 11},
}

// checkLimits: a purchase may not take a player over the certificate limit.
func checkLimits(cmd *game.Command, before, after *tableView) []problem {
	if after.lner { // 1862 6.5.2: the most shares one player holds as the LNER forms, then fixed
		want := before.certLimit
		if !before.lner {
			want = 0
			for name := range before.players {
				held := 0
				for _, owners := range before.held {
					held += owners[name]
				}
				want = max(want, held)
			}
		}
		if after.certLimit != want {
			return []problem{{key: "certificates: limit after the LNER", text: fmt.Sprintf("the limit is %d, want %d", after.certLimit, want)}}
		}
	}
	if cmd.Type != game.CmdBuyShares && cmd.Type != game.CmdSetPar && cmd.Type != game.CmdTransferShares {
		return nil
	}
	limit := after.certLimit
	if after.variant == "1860" && before.phase >= "8" {
		return nil // no limit any more
	}
	if table := certificateLimits[after.variant]; table != nil && !after.lner {
		players := after.seats
		if after.variant == "18USA" { // bankrupt players no longer count (15)
			players = 0
			for _, p := range after.players {
				if !p.Bankrupt {
					players++
				}
			}
		}
		limit = table[players]
		if after.variant == "1849" && after.options["fivecorps"] && players == 4 {
			limit = 9
		}
	}
	if limit == 0 {
		return nil // too few players for a real game
	}
	var out []problem
	// Only the player who gets the shares: somebody who loses a presidency gives
	// one certificate for two and may be over the limit until the next turn.
	a := args(cmd.Params)
	for _, name := range []string{a.str("buyer"), a.str("president"), a.str("to")} {
		if _, ok := after.players[name]; !ok {
			continue // companies have no limit
		}
		// 1849 9.1, 1862 6.5.2: a player at the limit buys nothing, even if the
		// exchange for a president's certificate lowers the number afterwards.
		if n := countCertificates(before, name); n >= limit && cmd.Type == game.CmdBuyShares &&
			(after.variant == "1849" || after.variant == "1860" || after.variant == "1862") {
			out = append(out, problem{key: "certificates: bought at the limit", text: fmt.Sprintf("%s held %d certificates and still bought, the limit is %d", name, n, limit)})
		}
		if n := countCertificates(after, name); n > limit && n > countCertificates(before, name) {
			out = append(out, problem{key: "certificates: over the limit", text: fmt.Sprintf("%s bought up to %d certificates, the limit is %d", name, n, limit)})
		}
	}
	return out
}

// checkTrades checks who may sell what to whom, what a corrected price does and
// when a presidency is out of reach for everybody else.
func checkTrades(cmd *game.Command, before, after *tableView) []problem {
	var out []problem
	bad := func(key, format string, a ...any) {
		out = append(out, problem{key: key, text: fmt.Sprintf(format, a...)})
	}
	a, company := args(cmd.Params), args(cmd.Params).str("company")
	fullCapital := before.variant == "1830" || before.variant == "1889 Shikkoku"
	switch cmd.Type {
	case game.CmdBuyShares, game.CmdSellShares:
		// 1830 and 1889 let only players buy and sell shares.
		who := a.str("buyer") + a.str("seller")
		if _, ok := before.players[who]; !ok && fullCapital {
			bad("trade: company", "%s traded %s shares", who, company)
		}
		// 1830 6.6.3: the railroad without a train keeps its president; 1846
		// 6.88: it does not close either; 1889 8.7.6: every company keeps its
		// president.
		if cmd.Type == game.CmdSellShares && before.round == game.RoundOR &&
			(before.variant == "1889 Shikkoku" || (before.variant == "1830" || before.variant == "1846") && company == before.active) {
			if was, now := before.companies[company].President, after.companies[company].President; was != now {
				bad("trade: president sold in an operating round", "%s went from %s to %s", company, was, now)
			}
		}
	case game.CmdBuyPrivate:
		for _, now := range after.privates {
			was := before.private(now.Name)
			if was == nil || was.Owner == "" || was.Owner == now.Owner {
				continue
			}
			if _, player := before.players[now.Owner]; !player {
				continue // `CO buy PRIVATE PRICE`: a company buys it
			}
			// 1830 3.1: not in the first stock round; 6.6.3: to pay for a train
			// of the operating railroad.
			allowed := before.round == game.RoundSR && before.roundNumber > 1 ||
				before.round == game.RoundOR && before.companies[before.active].President == was.Owner
			if before.variant != "1830" || !allowed || was.Closed {
				bad("trade: private between players", "%s went from %s to %s in %s", now.Name, was.Owner, now.Owner, before.now())
			}
			if before.nextInTurn != after.nextInTurn || before.priority != after.priority {
				bad("trade: private took a turn", "%s: the turn went from %s to %s", now.Name, before.nextInTurn, after.nextInTurn)
			}
		}
	case game.CmdSetValue:
		if !fullCapital && before.variant != "1849" {
			break // a single row
		}
		if was, now := before.companies[company], after.companies[company]; was.Value == now.Value && was.MarketPos != now.MarketPos {
			bad("value: token moved", "%s stays at %d and moved from %d to %d", company, was.Value, was.MarketPos, now.MarketPos)
		}
	}

	if after.variant == "1862" { // the flag is not used
		return out
	}
	for _, name := range sortedKeys(after.companies) {
		c, held := after.companies[name], after.held[name]
		if c.President == "" {
			continue
		}
		reach := 0
		for player := range after.players {
			if player != c.President {
				reach = max(reach, held[player])
			}
		}
		reach += held[game.PoolOwner] + held[name]
		// In 18USA short sales put more shares up for sale, so there the flag
		// may be off even now, but nobody holds more than 60%.
		out60 := after.variant == "18USA" && held[c.President]*100 >= 60*c.ShareSize
		if want := held[c.President] >= reach; c.Secure && !want && !out60 || !c.Secure && want && after.variant != "18USA" {
			bad("president: secure", "%s: secure is %v; %s holds %d and somebody else can reach %d", name, c.Secure, c.President, held[c.President], reach)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Money and shares moved by one command
// ---------------------------------------------------------------------------

// ledger is what a command should have done with the money.
type ledger struct {
	want map[string]int  // exact change for these players and companies
	free map[string]bool // the rules leave the amount open (or it needs map data)
	paid map[string]int  // 1830, 1889: money paid for a company that has not floated
}

func (l *ledger) pay(who string, amount int) { l.want[who] += amount }

// arguments of a freshly parsed command
type args map[string]any

func (a args) str(key string) string {
	s, _ := a[key].(string)
	return strings.ToUpper(s)
}
func (a args) num(key string) int { n, _ := a[key].(int); return n }

// price is the price typed, or else the normal one. A typed 0 is a price.
func (a args) price(normal int) int {
	if typed, ok := a["price"].(int); ok {
		return typed
	}
	return normal
}
func (a args) flag(key string) bool { b, _ := a[key].(bool); return b }

// checkMoney compares every change of cash with what the command allows.
func checkMoney(cmd *game.Command, before, after *tableView) []problem {
	book := expectedMoney(cmd.Type, args(cmd.Params), before, after)
	settleStationFees(book, before, after)
	settleClosures(book, before, after)
	for name, p := range after.players {
		// Cash Crisis (18USA §15): forced sales or bankruptcy.
		if p.Bankrupt && !before.players[name].Bankrupt || soldInCrisis(cmd, before, after, name) {
			book.free[name] = true
		}
	}

	was, now := before.cash(), after.cash()
	names := map[string]bool{}
	for n := range was {
		names[n] = true
	}
	for n := range now {
		names[n] = true
	}
	var out []problem
	for _, name := range sortedKeys(names) {
		if book.free[name] {
			continue
		}
		change, want := now[name]-was[name], book.want[name]
		if _, still := now[name]; !still {
			continue // left the game: the money goes with it to the bank
		}
		if change != want {
			out = append(out, problem{key: "money: " + string(cmd.Type), text: fmt.Sprintf("%s's cash changed by %d (%d to %d), want %d", name, change, was[name], now[name], want), who: name, extra: change - want})
		}
	}
	// 1830 and 1889: what is paid for the shares of a company that has not
	// floated is set aside until it floats.
	for _, name := range sortedKeys(after.companies) {
		now, was := after.companies[name], before.companies[name]
		want := was.Escrow + book.paid[name]
		if now.Floated {
			want = 0
		}
		if (after.variant == "1830" || after.variant == "1889 Shikkoku") && now.Escrow != want {
			out = append(out, problem{key: "money: set aside", text: fmt.Sprintf("%d are set aside for %s, want %d", now.Escrow, name, want), who: name, extra: now.Escrow - want})
		}
	}
	return out
}

const liquidated = "LIQUIDATED"

// soldInCrisis tells whether a player had to sell shares during a command that
// is not a sale (18USA §15, Cash Crisis).
func soldInCrisis(cmd *game.Command, before, after *tableView, player string) bool {
	if before.variant != "18USA" {
		return false
	}
	switch cmd.Type {
	case game.CmdPayRevenue, game.CmdPayDividends, game.CmdInterest, game.CmdCompanyDone,
		game.CmdLiquidate, game.CmdAcquire, game.CmdNextRound:
		for company := range before.held {
			if after.held[company][player] < before.held[company][player] {
				return true
			}
		}
	}
	return false
}

// closedNow lists the companies that this command closed: they are gone, they
// became an empty shell, or (1862) their shares went back to the start.
func closedNow(before, after *tableView) map[string]bool {
	closed := map[string]bool{}
	for name, was := range before.companies {
		now, ok := after.companies[name]
		if !ok || (now.Status == liquidated && was.Status != liquidated) {
			closed[name] = true
		}
		if ok && before.variant == "1862" && was.Par != 0 && now.Par == 0 {
			closed[name] = true
		}
	}
	return closed
}

// settleClosures: a company that closes hands its treasury to the bank. Its
// president may have to pay for it (1849 bond, 18USA loans) and 1862
// shareholders are paid out, so those amounts are only checked for direction
// in checkClosures.
func settleClosures(book *ledger, before, after *tableView) {
	for name := range closedNow(before, after) {
		book.free[name] = true
		switch before.variant {
		case "1849":
			book.free[before.companies[name].President] = true
		case "1862":
			for owner := range before.held[name] {
				book.free[owner] = true
			}
		}
	}
}

// checkClosures checks what a closing company leaves behind.
func checkClosures(cmd *game.Command, before, after *tableView) []problem {
	var out []problem
	for _, name := range sortedKeys(closedNow(before, after)) {
		now, ok := after.companies[name]
		if !ok {
			continue
		}
		if now.Cash != 0 {
			out = append(out, problem{key: "closing: treasury", text: fmt.Sprintf("%s closed but still has %d", name, now.Cash)})
		}
		if now.President != "" {
			out = append(out, problem{key: "closing: president", text: fmt.Sprintf("%s closed but is still run by %s", name, now.President)})
		}
		if now.Loans != 0 {
			out = append(out, problem{key: "closing: loans", text: fmt.Sprintf("%s closed but still has %d loans", name, now.Loans)})
		}
	}
	return out
}

// checkCompanyTurns checks what the rules of 1849 and 1862 tie to the turn of a company.
func checkCompanyTurns(cmd *game.Command, before, after *tableView) []problem {
	var out []problem
	wrong := func(key, format string, values ...any) {
		out = append(out, problem{key: key, text: fmt.Sprintf(format, values...)})
	}
	a := args(cmd.Params)
	company := a.str("company")
	was, now := before.companies[company], after.companies[company]
	switch {
	case after.variant == "1862" && cmd.Type == game.CmdMerge: // 7.5.6, 7.14: the trains go along
		absorbed, survivor := before.companies[a.str("absorbed")], before.companies[a.str("survivor")]
		if want := absorbed.Trainless && survivor.Trainless; after.companies[survivor.Name].Trainless != want {
			wrong("merger: trains", "%s (trainless %v) took over %s (trainless %v) and is trainless: %v",
				survivor.Name, survivor.Trainless, absorbed.Name, absorbed.Trainless, !want)
		}
	case after.variant != "1849":
	case cmd.Type == game.CmdSellShares:
		if was.OperatedTurns == 0 && (!was.Operated || before.decidedIn[company] == fmt.Sprintf("OR%d.%d", before.roundNumber, before.or)) { // 9.2
			wrong("sale: before the first turn ended", "%s was sold before it had completed an operating turn", company)
		}
		if before.round == game.RoundOR && before.active == company && now.Status != liquidated && now.President != was.President { // 10.7
			wrong("sale: president of the operating company", "a sale moved %s from %s to %s in its own turn", company, was.President, now.President)
		}
	case cmd.Type == game.CmdLoan || cmd.Type == game.CmdRepay: // 14.2
		if before.round != game.RoundOR || before.active != company || was.Done {
			wrong("bond: outside the own turn", "%s of %s while %s was operating (%s)", cmd.Type, company, before.active, before.now())
		}
	case cmd.Type == game.CmdNextRound: // 13
		left := 0
		for _, p := range before.players {
			if !p.Bankrupt {
				left++
			}
		}
		if before.seats > 1 && left < 2 && !after.gameOver {
			wrong("end: one player left", "%d of %d players are left and the game goes on", left, before.seats)
		}
	}
	if after.variant == "1849" {
		for _, p := range after.privates { // 11
			if !p.Closed && after.companies[p.Owner].Status == liquidated {
				wrong("closing: privates", "%s closed but %s is still open", p.Owner, p.Name)
			}
		}
		// 2.2: five companies for three players, or for four with the option.
		if n := after.seats; (n == 3 || n == 4 && after.options["fivecorps"]) && len(after.startOrder) > 5 {
			wrong("company order: too long", "%d players start %v", n, after.startOrder)
		}
	}
	return out
}

// settleStationFees: an 18USA company pays for the stations of its charter when
// it floats: $50 for five shares, $150 for ten (18usa.txt, starting a company).
// A ten-share company that cannot pay yet owes the fee until the end of the
// stock round and pays as soon as the money is there, else it is liquidated.
func settleStationFees(book *ledger, before, after *tableView) {
	if before.variant != "18USA" {
		return
	}
	for name, now := range after.companies {
		was := before.companies[name]
		fee := 0
		if now.Floated && !was.Floated {
			switch now.ShareSize {
			case 5: // only if the money is there; otherwise it is never bought
				if before.cash()[name]+book.want[name] >= 50 {
					fee = 50
				}
			case 10:
				fee = 150
			}
		}
		if now.Status == "RED" { // could not pay by the end of the stock round
			continue
		}
		book.pay(name, -(was.TokensDue + fee - now.TokensDue))
	}
}

// moved returns the change in each owner's holding of one company.
func moved(before, after *tableView, company string) map[string]int {
	m := map[string]int{}
	for o, n := range after.held[company] {
		m[o] += n
	}
	for o, n := range before.held[company] {
		m[o] -= n
	}
	for o, n := range m {
		if n == 0 {
			delete(m, o)
		}
	}
	return m
}

func expectedMoney(kind game.CommandType, a args, before, after *tableView) *ledger {
	l := &ledger{want: map[string]int{}, free: map[string]bool{}, paid: map[string]int{}}
	company := a.str("company")
	comp := before.companies[company]
	if before.variant == "1860" {
		money1860(l, kind, a, before, after)
		return l
	}
	switch kind {
	case game.CmdAddPlayer:
		l.pay(a.str("name"), a.num("cash"))
	case game.CmdAddCompany:
		l.pay(a.str("name"), a.num("cash"))
	case game.CmdAdjustCash:
		l.pay(a.str("entity"), a.num("amount"))
	case game.CmdTransferCash:
		l.pay(a.str("from"), -a.num("amount"))
		l.pay(a.str("to"), a.num("amount"))
	case game.CmdBuyShares:
		moneyOfBuy(l, a, before, after)
	case game.CmdSellShares:
		moneyOfSale(l, a, before)
	case game.CmdShortShares:
		l.pay(a.str("player"), a.num("count")*a.price(comp.Value))
	case game.CmdSetPar:
		moneyOfPar(l, a, before, after)
	case game.CmdPayRevenue:
		moneyOfRevenue(l, a, before, after)
	case game.CmdPayDividends:
		moneyOfDividends(l, a, before, after)
	case game.CmdLoan: // $100 each (18USA §10)
		l.pay(company, 100*a.num("count"))
		if before.variant == "1849" { // bond: L.500
			l.want[company] = 500 * a.num("count")
		}
	case game.CmdRepay:
		l.pay(company, -100*a.num("count"))
		if before.variant == "1849" {
			l.want[company] = -500 * a.num("count")
		}
	case game.CmdInterest:
		moneyOfInterest(l, company, before, after)
	case game.CmdNextRound:
		moneyOfNextRound(l, before, after)
	case game.CmdConvert: // new stations: $50 for five shares, $100 more for ten
		// Loans chosen with the conversion bring in $100 each before the
		// tokens are paid; a company that still cannot pay goes into
		// liquidation without paying for the tokens (18usa.txt 14.1.1, 9).
		now := after.companies[company]
		l.pay(company, 100*(now.Loans-comp.Loans))
		if now.Status == comp.Status {
			l.pay(company, map[int]int{2: -50, 5: -100}[comp.ShareSize])
		}
	case game.CmdMerge, game.CmdRefinance, game.CmdLiquidate, game.CmdAcquire,
		game.CmdBankrupt, game.CmdLNER, game.CmdRemoveCompany:
		moneyOfCorporateAction(l, kind, a, before, after)
	case game.CmdBuyPrivate:
		moneyOfPrivate(l, before, after, a)
	case game.CmdBuyPrivateCompany:
		moneyOfPrivate(l, before, after, a)
	case game.CmdIssueShares: // 1849: the company gets the market price per share
		l.pay(company, a.num("count")*comp.Value)
	case game.CmdRedeemShares:
		l.pay(company, -redeemed1849(a, before)*comp.Value)
	case game.CmdBuyToken:
		l.pay(company, -a.num("price"))
		l.pay(a.str("target"), a.num("price"))
	case game.CmdEToken: // first E-token of the game 1100 in phase 12H and 800 in 16H, later ones 800 and 550
		price := map[bool]map[string]int{
			true: {"12H": 1100, "16H": 800}, false: {"12H": 800, "16H": 550},
		}[before.eTokenSold == 0][before.phase]
		l.pay(company, -price)
	case game.CmdRescue: // L.500 now, 750 off the final score
		l.pay(a.str("player"), 500)
	case game.CmdTokens: // 1862: 40 for each station of a non-chartered company
		l.pay(company, -40*a.num("count"))
	case game.CmdHudson:
		// 7.8.6: the treasury adds what the run is short of the share price, up
		// to the next 10, and everything is paid out.
		short := (comp.Value - a.num("amount") + 9) / 10 * 10
		l.pay(company, -short)
		payShares(l, payees(before, company), (a.num("amount")+short)/comp.ShareSize)
	case game.CmdTransferShares: // a sale between players at the market price
		l.pay(a.str("from"), a.num("count")*comp.Value)
		l.pay(a.str("to"), -a.num("count")*comp.Value)
	case game.CmdCompanyDone:
		if before.variant == "18USA" {
			moneyOfInterest(l, company, before, after)
		}
		if before.variant == "1849" && before.round == game.RoundOR &&
			(comp.Loans > 0 && before.bonds[company] != before.now() || before.bonds["repaid by "+company] == before.now()) {
			// Bond interest L.50, but not in the turn the bond is issued
			// and still in the turn it is repaid (14.2); the president pays what the company cannot.
			own := min(50, max(comp.Cash, 0))
			l.pay(company, -own)
			l.pay(comp.President, -(50 - own))
		}
	}
	return l
}

// redeemed1849 is the number of shares that `CO redeem N` buys back: N, but the
// last certificate holds two shares and `redeem 1` takes it whole when it is
// the only certificate in the open market.
func redeemed1849(a args, before *tableView) int {
	company := a.str("company")
	if before.companies[company].LastCert == game.PoolOwner && before.held[company][game.PoolOwner] == 2 {
		return 2
	}
	return a.num("count")
}

func orElse(n, fallback int) int {
	if n != 0 {
		return n
	}
	return fallback
}

// moneyOfInterest: an 18USA company pays the interest it owes. It must take
// loans when it is short: each brings in $100 and owes interest at once
// (18usa.txt 12.8). When that is not enough the company goes into the red cell
// and its president pays; then the amounts depend on what the president sells.
func moneyOfInterest(l *ledger, company string, before, after *tableView) {
	was, now := before.companies[company], after.companies[company]
	if now.Status != was.Status {
		l.free[company] = true
		l.free[was.President] = true
		return
	}
	drawn := now.Loans - was.Loans
	if was.Status != "" && was.InterestDue > 0 && now.Cash == 0 && was.President != "" {
		// Marked red already: the president takes the treasury and pays (12.8).
		l.pay(company, -was.Cash)
		l.pay(was.President, was.Cash+100*drawn-was.InterestDue-drawn*before.orRate)
		return
	}
	if was.InterestDue > 0 {
		l.pay(company, 100*drawn-was.InterestDue-drawn*before.orRate)
	}
}

// loanRate is the interest per loan: $5 for the first row of the loan board and
// $5 more for each further row that loans were taken from. A row holds five
// loans; with five or more players the first holds four and the others six
// (18usa.txt 2.2 and 11.8).
func loanRate(loans, players int) int {
	first, row := 5, 5
	if players >= 5 {
		first, row = 4, 6
	}
	if loans <= first {
		return 5
	}
	return 5 + 5*((loans-first+row-1)/row)
}

// fromCharter1862 reports whether a 1862 buy draws from the company's charter
// holdings (unsold IPO/treasury or redeemed shares) rather than the bank pool.
// An explicit from <CO> does; an unprefixed buy takes the charter first while
// it holds shares, otherwise the pool.
func fromCharter1862(a args, before *tableView, company string) bool {
	source := a.str("source")
	if strings.EqualFold(source, "BANK") {
		return false
	}
	if source != "" {
		return source == company
	}
	return before.held[company][company] > 0 || before.held[company][game.RedeemedOwner] > 0
}

// useRedeemed1862 picks the chartered corporation's channel from the typed
// price and the before-table: IPO shares cost par and pay the bank, redeemed
// shares cost the market price and pay the company. A typed price picks the
// channel; without one the IPO comes first.
func useRedeemed1862(a args, before *tableView, company string) bool {
	comp := before.companies[company]
	ipo := before.held[company][company]
	redeemed := before.held[company][game.RedeemedOwner]
	if explicit := a.num("price"); explicit > 0 {
		switch {
		case explicit == comp.Par && explicit == comp.Value:
			return !(ipo > 0 || redeemed == 0)
		case explicit == comp.Par:
			return false
		case explicit == comp.Value:
			return true
		}
		return false
	}
	return ipo == 0 && redeemed > 0
}

func moneyOfBuy(l *ledger, a args, before, after *tableView) {
	company, buyer, n := a.str("company"), a.str("buyer"), a.num("count")
	comp := before.companies[company]
	price := a.price(comp.Value)
	fromCompany := moved(before, after, company)[company] < 0
	if buyer == company && a.str("source") == company {
		return // it already has them
	}
	switch before.variant {
	case "1830", "1889 Shikkoku":
		if fromCompany { // the initial offering costs par
			price = a.price(comp.Par)
			if !comp.Floated {
				l.paid[company] = n * price
			}
		}
		l.pay(buyer, -n*price)
	case "1846":
		if buyer == company { // 6.32: one box to the right, 600 beyond the last
			row := before.layout.Rows[0]
			price = 600
			if comp.MarketPos+1 < len(row) {
				price = row[comp.MarketPos+1].Value
			}
			price = a.price(price)
		}
		l.pay(buyer, -n*price)
		if fromCompany && buyer != company {
			l.pay(company, n*price)
		}
	case "1862":
		// Company-held stock has two channels: the IPO/treasury stock owned by
		// the company, and (chartered) shares redeemed from the pool and held
		// under REDEEMED. Unchartered treasury and redeemed shares both cost
		// the market price and pay the company; chartered IPO shares cost par
		// and pay the bank while redeemed shares cost the market price and pay
		// the company. A typed price picks the chartered channel; without one
		// the IPO comes first. An unprefixed buy takes the company charter
		// first, then the pool.
		if buyer == company {
			// The company itself redeems a pool share: market price, no credit.
			l.pay(buyer, -n*comp.Value)
			break
		}
		if !fromCharter1862(a, before, company) {
			l.pay(buyer, -n*comp.Value)
			break
		}
		if !comp.Chartered {
			l.pay(buyer, -n*comp.Value)
			l.pay(company, n*comp.Value)
			break
		}
		if useRedeemed1862(a, before, company) {
			l.pay(buyer, -n*comp.Value)
			l.pay(company, n*comp.Value)
		} else {
			l.pay(buyer, -n*comp.Par)
		}
	default:
		l.pay(buyer, -n*price)
		if fromCompany {
			l.pay(company, n*price)
		}
	}
	moneyOfFloat(l, company, before, after)
}

// moneyOfFloat adds the money a company receives as it starts.
func moneyOfFloat(l *ledger, company string, before, after *tableView) {
	was, now := before.companies[company], after.companies[company]
	if !now.Floated || was.Floated {
		return
	}
	switch before.variant {
	case "1830", "1889 Shikkoku":
		// Ten times par from the bank (1830 §5.1; 1889 "10 x par"). When the
		// table agreed on higher prices the company gets all that was paid.
		l.pay(company, max(now.ShareSize*now.Par, was.Escrow+l.paid[company]))
	case "1846":
		if company == "IC" { // the land grant: the IC also gets its par price
			l.pay(company, now.Par)
		}
	case "1862":
		if now.Chartered { // ten times par, less 180 for the three stations
			l.pay(company, 10*now.Par-180)
		}
	}
}

func moneyOfSale(l *ledger, a args, before *tableView) {
	company, seller, n := a.str("company"), a.str("seller"), a.num("count")
	comp := before.companies[company]
	price := comp.Value
	if before.variant == "1846" && seller == company { // 6.31: one box to the left
		price = 0
		if comp.MarketPos > 0 {
			price = before.layout.Rows[0][comp.MarketPos-1].Value
		}
	}
	amount := n * price
	if comp.Trainless && before.players[seller].Name != "" { // 1862 6.4.1: half the price, rounded down
		amount = n * (price / 2)
	}
	if p, typed := a["price"].(int); typed {
		amount = n * p
		if a.flag("total") {
			amount = p
		}
	}
	l.pay(seller, amount)
}

func moneyOfPar(l *ledger, a args, before, after *tableView) {
	company := a.str("company")
	was, now := before.companies[company], after.companies[company]
	buyer := now.President
	if buyer == "" {
		return
	}
	if was.President != "" { // price correction, nobody buys
		return
	}
	bought := moved(before, after, company)[buyer]
	cost := bought * now.Par
	// A closed company starts again with nothing: money typed onto it while it
	// was out of the game does not count.
	if was.Status == liquidated || before.variant == "1862" && was.Par == 0 {
		l.pay(company, -was.Cash)
	}
	switch before.variant {
	case "1862":
		if now.Chartered {
			cost += a.num("bid")
		} else {
			l.pay(company, bought*now.Par)
		}
	case "1849":
		// The president pays 2 x par into the treasury; the company pays the
		// bank for its home station. The RSA pays for the company its owner
		// starts first (1849 private 5).
		home := map[string]int{"AFG": 40, "ATA": 30, "CTL": 40, "IFT": 90, "RCS": 130, "SFA": 40}[company]
		l.pay(company, bought*now.Par-home)
		for _, p := range before.privates {
			// Only the first company ever: a closed one stays in the list.
			if p.Name == "RSA" && !p.Closed && p.Owner == buyer && len(before.companies) == 0 {
				cost = 0
			}
		}
	case "1846", "18USA":
		l.pay(company, bought*now.Par)
	default:
		l.paid[company] = cost
	}
	l.pay(buyer, -cost)
	moneyOfFloat(l, company, before, after)
}

// payees gives the shares that are paid for each player and company, and
// whether the company is credited for the shares in the open market.
func payees(v *tableView, company string) map[string]int {
	c := v.companies[company]
	paid := map[string]int{}
	for owner, n := range v.held[company] {
		switch owner {
		case game.PoolOwner:
			// 1830 p. 19 and 1889 p. 18: open-market shares pay the company.
			// 1846 6.73, 1849, 1862 and 18USA §9.6: they pay nobody.
			if v.variant == "1830" || v.variant == "1889 Shikkoku" {
				paid[company] += n
			}
		case game.RedeemedOwner:
			paid[company] += n
		case company:
			// Unsold shares: nothing from an initial offering that belongs to
			// the bank (1830, 1889, chartered 1862), else the company is paid.
			if v.variant != "1830" && v.variant != "1889 Shikkoku" && !(v.variant == "1862" && c.Chartered) {
				paid[company] += n
			}
		default:
			if !v.players[owner].Bankrupt {
				paid[owner] += n
			}
		}
	}
	for player, n := range v.shorts[company] { // a short pays what a share earns
		if !v.players[player].Bankrupt {
			paid[player] -= n
		}
	}
	return paid
}

// moneyOfRevenue: the bank pays the revenue. A share earns revenue divided by
// the number of shares. Rounding differs per game, so a fraction may go either
// way, but it must be the same for every holder.
func moneyOfRevenue(l *ledger, a args, before, after *tableView) {
	company, revenue := a.str("company"), a.num("amount")
	size := before.companies[company].ShareSize
	paid := payees(before, company)
	switch strings.ToLower(a.str("decision")) {
	case "keep":
		l.pay(company, revenue)
	case "half", "halfdividend", "halfdiv":
		kept := revenue / 2
		switch before.variant {
		case "1846": // 6.71: half, down to ten
			kept = revenue / 20 * 10
		case "18USA": // half; ten shares: the kept part is rounded down to ten (1817 6.6)
			kept = revenue / 2 / size * size
			if size == 2 { // the owner of both shares gets the exact half
				l.pay(company, revenue/2)
				payOwnerOfBoth(l, before, company, revenue-revenue/2)
				return
			}
		default:
			l.free[company] = true
		}
		l.pay(company, kept)
		payShares(l, paid, (revenue-kept)/size)
	default:
		payShares(l, paid, revenue/size)
	}
}

// payOwnerOfBoth pays the half of a two-share company to whoever holds it: its
// president, or the company itself as long as the president has not bought the
// certificate. Shares in the open market earn nothing, but an odd dollar stays
// with the company (no rule says; dividends.go "never drop a dollar").
func payOwnerOfBoth(l *ledger, v *tableView, company string, half int) {
	if v.held[company][game.PoolOwner] == 2 {
		l.pay(company, half%2)
		return
	}
	for owner, n := range v.held[company] {
		if n == 2 {
			l.pay(owner, half)
		}
	}
}

func payShares(l *ledger, paid map[string]int, each int) {
	for who, n := range paid {
		l.pay(who, n*each)
	}
}

// moneyOfDividends: `dividends N` is paid from the treasury instead of the bank.
func moneyOfDividends(l *ledger, a args, before, after *tableView) {
	company, amount := a.str("company"), a.num("amount")
	size := before.companies[company].ShareSize
	if a.flag("isHalf") {
		// Which half is rounded is not in any rulebook (the command is a
		// table shortcut); only the shareholders' side is checked.
		l.free[company] = true
		each := 0
		if size == 2 && before.variant == "18USA" {
			payOwnerOfBoth(l, before, company, amount-amount/2)
			return
		}
		for who, n := range payees(before, company) {
			if n > 0 && who != company {
				each = (after.cash()[who] - before.cash()[who]) / n
				break
			}
		}
		if diff := 2*each*size - amount; diff > 2*size+20 || diff < -2*size-20 {
			each = amount / 2 / size
		}
		payShares(l, payees(before, company), each)
		return
	}
	each := amount / size
	payShares(l, payees(before, company), each)
	if before.variant == "1830" || before.variant == "1889 Shikkoku" {
		l.pay(company, -amount)
		return
	}
	// Borrowed shares (18USA) are paid by the players who are short, so the
	// treasury never pays more than the dividend. The part of the shares in the open market is not paid to anybody, so it
	// stays in the treasury. The company's own shares are paid out of the
	// treasury into the treasury.
	out := 0
	for _, n := range payees(before, company) {
		out += max(0, n) * each
	}
	l.pay(company, -min(out, size*each))
}

// moneyOfNextRound: at the start of an operating round every player and
// company collects its fixed income (privates) from the bank.
func moneyOfNextRound(l *ledger, before, after *tableView) {
	// 18USA: as a stock round starts the bank closes the shorts that a bankrupt
	// player left in the open market, by buying treasury shares.
	for name, was := range before.companies {
		if n := before.shorts[name][game.PoolOwner] - after.shorts[name][game.PoolOwner]; n > 0 {
			l.pay(name, n*was.Value)
		}
	}
	started := after.round != before.round || after.roundNumber != before.roundNumber || after.or != before.or
	if after.round != game.RoundOR || !started || after.gameOver {
		return
	}
	for name, p := range before.players {
		if !p.Bankrupt {
			l.pay(name, max(0, p.Income)) // nobody pays the bank for a private
		}
	}
	for name, c := range before.companies {
		if _, still := after.companies[name]; still && c.Status != liquidated {
			l.pay(name, max(0, c.Income))
		}
	}
}

func moneyOfPrivate(l *ledger, before, after *tableView, a args) {
	for i := range after.privates {
		now := after.privates[i]
		was := game.PrivateCompany{}
		if p := before.private(now.Name); p != nil {
			was = *p
		}
		if was.Owner == now.Owner {
			continue
		}
		price := now.FaceValue
		_, buyerIsCompany := before.companies[now.Owner]
		if _, given := a["price"]; given {
			price = a.num("price") // a typed price records the auction result
			if price == 0 && before.variant == "1849" {
				price = 1 // 1849 8: the SCE given away, recorded for the smallest price
			}
		}
		l.pay(now.Owner, -price)
		if was.Owner != "" { // bought from a player
			l.pay(was.Owner, price)
		}
		// 1846: a private with a printed treasury amount (Michigan Southern,
		// Big 4) has its own money and gives it to the company that buys it.
		if buyerIsCompany && now.Treasury > 0 {
			l.free[now.Owner] = true
		}
	}
}

// moneyOfCorporateAction covers the mergers, sales and closures, where the
// amounts depend on choices at the table. Who may be paid is limited here; the
// totals are checked in checkRough.
func moneyOfCorporateAction(l *ledger, kind game.CommandType, a args, before, after *tableView) {
	touched := []string{a.str("company"), a.str("survivor"), a.str("absorbed"), a.str("acquirer"), a.str("name")}
	for _, name := range touched {
		if _, ok := before.companies[name]; !ok {
			continue
		}
		l.free[name] = true
		for owner := range before.held[name] {
			l.free[owner] = true
		}
		for owner := range before.shorts[name] {
			l.free[owner] = true
		}
	}
	if kind == game.CmdLNER {
		l.free = map[string]bool{} // no money moves when the LNER forms
	}
}

// ---------------------------------------------------------------------------
// Looser checks for amounts that the rules leave to the table
// ---------------------------------------------------------------------------

// crisisMoney is what the bank pays on top when the sale of a company leads to a
// Cash Crisis (18USA §15): the price of shares that players are forced to sell,
// and what bankrupt players could not pay for their shorts.
func crisisMoney(before, after *tableView, sold string, bid int, withTreasury bool) int {
	extra := 0
	for company, owners := range before.held {
		if company == sold {
			continue
		}
		price := max(before.companies[company].Value, after.companies[company].Value)
		for name := range before.players {
			extra += max(0, owners[name]-after.held[company][name]) * price
		}
	}
	each := bid
	if withTreasury { // a liquidation pays the shareholders from both
		each += before.companies[sold].Cash
	}
	each /= max(1, before.companies[sold].ShareSize)
	for name, n := range before.shorts[sold] {
		was := before.players[name]
		if name == game.PoolOwner || after.players[name].Bankrupt && !was.Bankrupt {
			extra += n*each + max(0, -was.Cash)
		}
	}
	return extra
}

// checkBankrupt: a bankrupt player is "removed from the game" (18USA §15), or has
// left it unless they take the rescue loan (1849 10.7 B), and gets no more shares,
// shorts or privates.
func checkBankrupt(cmd *game.Command, before, after *tableView) []problem {
	owned := func(v *tableView, name string) int {
		n := 0
		for company := range v.companies {
			n += v.held[company][name] + v.shorts[company][name]
		}
		for _, p := range v.privates {
			if p.Owner == name {
				n++
			}
		}
		return n
	}
	var out []problem
	for _, name := range sortedKeys(after.players) {
		if before.players[name].Bankrupt && after.players[name].Bankrupt && owned(after, name) > owned(before, name) {
			out = append(out, problem{key: "bankrupt: still playing", who: name, text: fmt.Sprintf("%s is bankrupt and still gets shares or privates (%s)", name, cmd.Type)})
		}
	}
	return out
}

// checkRough checks directions, conservation and the no-debt rule.
func checkRough(cmd *game.Command, before, after *tableView) []problem {
	var out []problem
	add := func(key, format string, a ...any) {
		out = append(out, problem{key: key, text: fmt.Sprintf(format, a...)})
	}
	was, now := before.cash(), after.cash()

	// Nobody can spend money they do not have. `cash` and a player added
	// with a debt are corrections typed by hand.
	manual := cmd.Type == game.CmdAdjustCash || cmd.Type == game.CmdAddPlayer
	for _, name := range sortedKeys(now) {
		debt := now[name] < 0 && now[name] < was[name]
		if debt && !manual {
			add("debt: "+string(cmd.Type), "%s went from %d to %d", name, was[name], now[name])
		}
	}

	total := func(m map[string]int) int { return sumOf(m) }
	gain := total(now) - total(was)
	a := args(cmd.Params)
	switch cmd.Type {
	case game.CmdMerge:
		if before.variant == "18USA" && gain > 0 {
			add("money: merge", "a merger brought %d out of the bank", gain)
		}
	case game.CmdLiquidate, game.CmdAcquire:
		// The buyer pays the bid; loans are repaid to the bank. Players never
		// get more than the bid and the treasury together, plus the bank's
		// compensation for open-market shares in a friendly sale.
		c := before.companies[a.str("company")]
		// A buyer who is short of money takes loans, 100 each, to pay the bid.
		limit := a.num("bid") + 100*max(0, after.loansTaken-before.loansTaken)
		limit += crisisMoney(before, after, a.str("company"), a.num("bid"), cmd.Type == game.CmdLiquidate)
		if gain > limit {
			add("money: "+string(cmd.Type), "the bank paid out %d on a bid of %d (treasury %d)", gain, limit, c.Cash)
		}
	case game.CmdBankrupt, game.CmdRemoveCompany:
		// Closing a company also clears a debt typed in with `cash`.
		if c, ok := before.companies[a.str("company")+a.str("name")]; ok && c.Cash < 0 {
			gain += c.Cash
		}
		if before.variant != "1862" && gain > 0 {
			add("money: "+string(cmd.Type), "closing a company brought %d out of the bank", gain)
		}
	}
	return out
}

// checkSharesMoved checks that the shares moved are the ones the command names.
func checkSharesMoved(cmd *game.Command, before, after *tableView) []problem {
	if before.variant == "1860" {
		return shares1860(cmd, before, after)
	}
	a := args(cmd.Params)
	company := a.str("company")
	want := map[string]map[string]int{}
	exact := true
	switch cmd.Type {
	case game.CmdBuyShares:
		buyer, n := a.str("buyer"), a.num("count")
		if before.variant == "1862" {
			if buyer == company { // the company redeems its own pool share
				exact = false
				break
			}
			m := map[string]int{buyer: n}
			if !fromCharter1862(a, before, company) {
				m[game.PoolOwner] = -n
			} else if !before.companies[company].Chartered {
				// Unchartered treasury stock goes first, then redeemed shares.
				treasury := min(n, before.held[company][company])
				if treasury > 0 {
					m[company] = -treasury
				}
				if rest := n - treasury; rest > 0 {
					m[game.RedeemedOwner] = -rest
				}
			} else if useRedeemed1862(a, before, company) {
				m[game.RedeemedOwner] = -n
			} else {
				m[company] = -n
			}
			want[company] = m
			break
		}
		covered := min(n, before.shorts[company][buyer])
		source := game.PoolOwner
		if a.str("source") == company {
			source = company
		}
		m := map[string]int{source: -n}
		m[buyer] += n - covered
		want[company] = m
	case game.CmdSellShares:
		// 18USA §15: a share that meets a short of a bankrupt player in the
		// open market goes back to the short stack with it.
		n := a.num("count")
		want[company] = map[string]int{a.str("seller"): -n, game.PoolOwner: n - min(n, before.shorts[company][game.PoolOwner])}
	case game.CmdShortShares:
		want[company] = map[string]int{game.PoolOwner: a.num("count")}
	case game.CmdTransferShares:
		m := map[string]int{}
		m[a.str("from")] -= a.num("count")
		// Shares cover the receiver's short first.
		m[a.str("to")] += a.num("count") - min(a.num("count"), before.shorts[company][a.str("to")])
		want[company] = m
	case game.CmdIssueShares:
		want[company] = map[string]int{company: -a.num("count"), game.PoolOwner: a.num("count")}
	case game.CmdRedeemShares:
		n := redeemed1849(a, before)
		want[company] = map[string]int{company: n, game.PoolOwner: -n}
	case game.CmdConvert:
		// 14.1.1: 2→5 issues three 20% shares, 5→10 five 10% shares, all to
		// the company's own treasury; player holdings keep their counts.
		want[company] = map[string]int{company: map[int]int{2: 3, 5: 5}[before.companies[company].ShareSize]}
	case game.CmdSetPar, game.CmdSetValue, game.CmdAddCompany, game.CmdSplitShares,
		game.CmdMerge, game.CmdRefinance, game.CmdLiquidate, game.CmdAcquire, game.CmdBankrupt,
		game.CmdLNER, game.CmdRemoveCompany, game.CmdRemovePlayer, game.CmdInterest:
		exact = false
	case game.CmdNextRound:
		exact = before.variant != "18USA" // companies may go into liquidation
	case game.CmdPayRevenue, game.CmdPayDividends, game.CmdCompanyDone:
		exact = len(before.shorts) == 0 && before.variant != "18USA" // a Cash Crisis sells shares
	}
	closed := closedNow(before, after)
	// A company closing releases the shares it held in other corporations to
	// the bank pool, an extra movement the command itself does not name.
	if len(closed) > 0 {
		exact = false
	}
	if !exact {
		return nil
	}
	var out []problem
	names := map[string]bool{}
	for n := range before.held {
		names[n] = true
	}
	for n := range after.held {
		names[n] = true
	}
	for _, name := range sortedKeys(names) {
		if closed[name] {
			continue
		}
		got := moved(before, after, name)
		w := want[name]
		for who, n := range w {
			if n == 0 {
				delete(w, who)
			}
		}
		if len(got) == 0 && len(w) == 0 {
			continue
		}
		if fmt.Sprint(got) != fmt.Sprint(w) {
			out = append(out, problem{key: "shares moved: " + string(cmd.Type), text: fmt.Sprintf("%s shares moved %v, want %v", name, got, w)})
		}
	}
	return out
}

// checkScores works out the final scores from the table: money, shares at the
// market price and open privates, less open shorts.
func checkScores(v *tableView) []problem {
	var out []problem
	for _, name := range sortedKeys(v.players) {
		p := v.players[name]
		want := p.Cash
		for company, owners := range v.held {
			c := v.companies[company]
			price := c.Value
			if v.variant == "1849" && c.Loans > 0 { // a bond costs L.100 per share... of ten: 500/5
				price = max(0, price-100*c.Loans)
			}
			if v.variant == "1862" && c.Trainless { // half, rounded down (6.4.1)
				price /= 2
			}
			if v.variant == "1860" {
				price = share1860(v, c)
			}
			want += owners[name] * price
		}
		for company, owners := range v.shorts {
			want -= owners[name] * v.companies[company].Value
		}
		if v.variant != "18USA" && v.variant != "1849" {
			for _, private := range v.privates {
				if private.Owner == name && !private.Closed {
					want += orElse(private.Treasury, private.FaceValue)
				}
			}
		}
		if v.variant == "1849" {
			want = max(0, want-p.Penalty)
		}
		if got := v.worth[name]; got != want {
			out = append(out, problem{key: "net worth", text: fmt.Sprintf("%s's net worth is %d, want %d", name, got, want)})
		}
		if got := v.scores[name]; v.gameOver && got != want {
			out = append(out, problem{key: "score", text: fmt.Sprintf("%s's score is %d, want %d", name, got, want)})
		}
	}
	return out
}
