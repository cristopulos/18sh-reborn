package application_test

// 1860 in the random games: its own commands, and properties worked out from
// the rulebook (docs/1860-rules-plan.md). The printed tables are repeated here
// on purpose, so that a mistake in the program's tables shows.

import (
	"fmt"
	"slices"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// train1860 is one line of the printed phase chart.
type train1860 struct {
	name               string
	cost, count, phase int
	rusts              string
	limit, ors, large  int
}

var chart1860 = []train1860{
	{"2+1", 250, 5, 2, "", 4, 1, 2},
	{"3+2", 300, 4, 3, "", 4, 2, 3},
	{"4+2", 350, 3, 4, "2+1", 3, 2, 4},
	{"5+3", 400, 2, 5, "", 3, 3, 5},
	{"6+3", 500, 2, 6, "3+2", 2, 3, 6},
	{"7+4", 600, 1, 7, "4+2", 2, 3, 7},
	{"8+4", 700, 1, 8, "5+3", 2, 3, 8},
	{"9+5", 800, 1 << 30, 9, "", 2, 3, 9},
}

func chartLine(name string) train1860 {
	for _, line := range chart1860 {
		if line.name == name {
			return line
		}
	}
	return train1860{}
}

// layerOf1860 and topPar1860 are the company table.
var (
	layerOf1860 = map[string]int{"C&N": 1, "IOW": 1, "IWNJ": 2, "FYN": 2, "NGSTL": 3, "BHI&R": 3, "S&C": 4, "VY&SC": 4}
	parsOf1860  = map[int][]int{1: {74, 82, 90, 100}, 2: {62, 68, 74, 82}, 3: {58, 62, 68}, 4: {54, 58, 62}}
)

// isleView is what the properties read of an 1860 state.
type isleView struct {
	auctionOver, nationalised bool
	layer, southern, orsInSet int
	dealCard                  string
	sold                      map[string]int
	bank                      []string
	broken, top               bool
}

func isleOf(st *game.State) isleView {
	v := isleView{auctionOver: st.AuctionOver, nationalised: st.Nationalised, layer: st.OpenLayer, southern: st.SouthernRound,
		orsInSet: st.ORsInSet, dealCard: st.DealCard, sold: map[string]int{}, bank: slices.Clone(st.BankTrains),
		broken: st.BankBroken, top: st.EndgameTriggered}
	for name, n := range st.TrainsSold {
		v.sold[name] = n
	}
	return v
}

// ---------------------------------------------------------------------------
// Commands
// ---------------------------------------------------------------------------

func (g *generator) setup1860() {
	for _, option := range []string{"fullvalue", "anyorder", "two7", "notrainlimit", "originallease", "simplelease"} {
		if g.r.Intn(8) == 0 {
			g.setup = append(g.setup, "option "+option+" on")
		}
	}
}

func (t *tableReader) choices1860() []choice {
	var list []choice
	add := func(weight int, f func() string) { list = append(list, choice{weight, f}) }
	switch {
	case !t.st.AuctionOver && t.st.Round == game.RoundSR:
		add(60, func() string { return t.lot1860() })
		add(1, func() string { return t.player() + " pass" })
		add(1, func() string { return "next OR" })
	case t.st.Round == game.RoundSR:
		add(25, func() string { return t.par1860() })
		add(80, func() string { return t.buy1860(true) })
		add(12, func() string { return t.buy1860(false) })
		add(12, func() string { return t.sell1860() })
		add(6, func() string { return t.player() + " pass" })
		add(10, func() string { return t.private1860() })
		if len(t.companies(floated)) > 0 {
			add(12, func() string { return "next OR" })
		}
	default:
		active := t.st.ActiveCompany
		if active == "" {
			add(150, func() string { return "next " + t.pick([]string{"OR", "SR", "SR"}) })
		} else {
			comp := t.st.Companies[active]
			add(2, func() string { return "next " + t.pick([]string{"OR", "SR"}) })
			add(60, func() string { return t.revenue1860(active) })
			add(40, func() string { return t.train1860(comp) })
			add(25, func() string { return active + " done" })
			add(2, func() string { return active + " done noroute" })
			add(25, func() string { // a long game in few commands
				if comp.Cash >= 800 {
					return ""
				}
				return fmt.Sprintf("%s cash +%d", active, 300+100*t.r.Intn(10))
			})
			add(60, func() string {
				if limit := t.st.TrainLimit1860(); (limit == 0 || len(comp.Trains) <= limit) && t.r.Intn(30) > 0 {
					return ""
				}
				if len(comp.Trains) == 0 {
					return active + " discard 2+1"
				}
				return active + " discard " + t.pick(comp.Trains)
			})
		}
		add(2, func() string { return t.revenue1860(t.operating()) })
		add(2, func() string {
			if c := t.st.Companies[t.operating()]; c != nil {
				return t.train1860(c)
			}
			return ""
		})
	}

	add(1, func() string { return fmt.Sprintf("%s give %d to %s", t.anyone(), 1+t.r.Intn(60), t.anyone()) })
	add(3, func() string { return fmt.Sprintf("%s cash +%d", t.anyone(), 100+50*t.r.Intn(12)) })
	add(3, func() string {
		if c := t.pick(t.companies(floated)); c != "" {
			cells := []int{7, 14, 20, 26, 31, 36, 40, 44, 74, 100, 150, 158, 200, 300, 330}
			return fmt.Sprintf("%s value %d", c, cells[t.r.Intn(len(cells))]+t.r.Intn(3))
		}
		return ""
	})
	add(1, func() string { return fmt.Sprintf("%s income %d", t.anyone(), 5*t.r.Intn(8)) })
	if t.r.Intn(4) == 0 {
		for _, make := range []func() string{
			func() string { return "companycredits" },
			func() string { return "closeprivates" },
			func() string { return fmt.Sprintf("banksize %d", 1000*(6+t.r.Intn(30))) },
			func() string { return "option " + t.pick([]string{"anyorder", "two7"}) + " on" },
			func() string { return "remove " + t.pick(sortedKeys(t.st.Players)) },
			func() string { return "close " + t.pick(t.companies(floated)) },
			func() string { return t.pick(t.companies(floated)) + " split 20" },
			func() string { return "variant 1830" },
			func() string {
				names := t.players()
				t.r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
				return "order " + strings.Join(names, " ")
			},
		} {
			add(1, make)
		}
		if t.st.RoundNumber > 4 {
			add(1, func() string { return "end_game" })
		}
	}
	return list
}

// lot1860 sells a lot of the opening auction.
func (t *tableReader) lot1860() string {
	who := t.player()
	var lots []string
	for _, name := range []string{"RYDE", "COWES", "YARMOUTH", "BRADING", "C&N", "IOW"} {
		if c := t.st.Companies[name]; c != nil {
			continue
		}
		owned := slices.ContainsFunc(t.st.Privates, func(p *game.PrivateCompany) bool { return p.Name == name && p.Owner != "" })
		if !owned || t.r.Intn(20) == 0 {
			lots = append(lots, name)
		}
	}
	lot := t.pick(lots)
	bid := 5 * t.r.Intn(6)
	if layerOf1860[lot] > 0 {
		cmd := fmt.Sprintf("%s par %d %s", lot, parsOf1860[1][t.r.Intn(4)], who)
		if t.cashOf(who) < 150 {
			cmd = lot + " par 74 " + who
			bid = 0
		}
		if bid > 0 {
			cmd += fmt.Sprintf(" bid %d", bid)
		}
		return cmd
	}
	value := map[string]int{"RYDE": 130, "COWES": 90, "YARMOUTH": 50, "BRADING": 30}[lot]
	if bid == 0 {
		return "buy " + lot + " " + who
	}
	return fmt.Sprintf("buy %s %s %d", lot, who, value+bid)
}

func (t *tableReader) par1860() string {
	var names []string
	for _, name := range t.v.corps {
		c := t.st.Companies[name]
		if (c == nil || c.Par == 0) && (layerOf1860[name] <= t.st.OpenLayer || t.r.Intn(15) == 0) {
			names = append(names, name)
		}
	}
	name := t.pick(names)
	if name == "" {
		return ""
	}
	pars := parsOf1860[layerOf1860[name]]
	if c := t.st.Companies[name]; c != nil {
		pars = []int{40, 44, 47, 50, 52, 54, 56, 58, 60, 62}
	}
	par := pars[t.r.Intn(len(pars))]
	who := t.player()
	if 2*par > t.cashOf(who) && t.r.Intn(8) > 0 {
		return ""
	}
	return fmt.Sprintf("%s par %d %s", name, par, who)
}

func (t *tableReader) buy1860(offering bool) string {
	var names []string
	for _, name := range t.companies(func(c *entity.Company) bool { return c.Par > 0 }) {
		if offering && t.held(name, name) > 0 || !offering && t.held(game.PoolOwner, name) > 0 {
			names = append(names, name)
		}
	}
	name, who := t.pick(names), t.player()
	if name == "" || t.cashOf(who) < t.st.Companies[name].Value && t.r.Intn(8) > 0 {
		return ""
	}
	cmd := fmt.Sprintf("%s buys 1 %s", who, name)
	switch t.r.Intn(4) {
	case 0:
		return cmd
	case 1:
		if offering {
			return cmd + " from " + name
		}
	}
	if offering {
		return cmd + " from IPO"
	}
	return cmd + " from POOL"
}

func (t *tableReader) sell1860() string {
	who := t.player()
	name := t.holding(who)
	if name == "" {
		return ""
	}
	return fmt.Sprintf("%s sells %d %s", who, 1+t.r.Intn(t.held(who, name)), name)
}

func (t *tableReader) private1860() string {
	var cmds []string
	for _, p := range t.st.Privates {
		switch {
		case p.Closed:
		case p.Owner == "":
			cmds = append(cmds, "buy "+p.Name+" "+t.player())
		default:
			cmds = append(cmds, p.Owner+" exchange "+p.Name, p.Owner+" sells "+p.Name)
		}
	}
	return t.pick(cmds)
}

func (t *tableReader) revenue1860(name string) string {
	c := t.st.Companies[name]
	if c == nil {
		return ""
	}
	amount, subsidy := 10*t.r.Intn(1+4*max(10, c.Value)/10), 0
	decision := t.pick([]string{"dividend", "dividend", "dividend", "keep"})
	if len(c.Trains) == 0 {
		decision, amount = "keep", 0
		if c.Insolvent || c.Receivership {
			next := t.st.SmallestBankTrain1860().Large
			amount = 40 + 20*(2+t.r.Intn(next-1))
			if t.st.Options["simplelease"] {
				amount = 40 + 20*next
			}
		}
	} else if t.r.Intn(3) == 0 && t.st.SouthernRound == 0 {
		subsidy = 10 * (1 + t.r.Intn(3))
	}
	if c.Receivership {
		decision = "keep"
	}
	if t.r.Intn(6) == 0 {
		amount = 0
	}
	if decision == "dividend" && subsidy == 0 && t.r.Intn(5) == 0 {
		return fmt.Sprintf("%s dividends %d", name, amount)
	}
	cmd := fmt.Sprintf("%s revenue %d %s", name, amount, decision)
	if subsidy > 0 {
		cmd += fmt.Sprintf(" subsidy %d", subsidy)
	}
	return cmd
}

func (t *tableReader) train1860(c *entity.Company) string {
	if t.r.Intn(6) == 0 {
		other := t.st.Companies[t.pick(t.companies(func(o *entity.Company) bool { return len(o.Trains) > 0 && o != c }))]
		if other == nil || c.Cash < 10 {
			return ""
		}
		return fmt.Sprintf("%s train %s %d from %s", c.Name, t.pick(other.Trains), 10*(1+t.r.Intn(c.Cash/10)), other.Name)
	}
	train := t.st.NextNewTrain1860()
	if len(t.st.BankTrains) > 0 && t.r.Intn(2) == 0 {
		return c.Name + " train " + t.pick(t.st.BankTrains)
	}
	if c.Cash < train.Cost && t.r.Intn(8) > 0 {
		return ""
	}
	return c.Name + " train " + train.Name
}

// slips1860 returns other ways to type the commands that only 1860 has.
func slips1860(st *game.State, words []string, cmd *game.Command) []string {
	params := args(cmd.Params)
	who := words[0]
	switch cmd.Type {
	case game.CmdBuyTrain:
		train := params.str("train")
		if from := params.str("from"); from != "" {
			price := params.num("price")
			return []string{
				fmt.Sprintf("%s buys a %s train from %s for £%d", who, train, from, price),
				fmt.Sprintf("%s train %s from %s at %d", who, train, from, price),
				fmt.Sprintf("%s sells the %s to %s for %d", from, train, who, price),
			}
		}
		return []string{
			fmt.Sprintf("%s buys a %s", who, train),
			fmt.Sprintf("%s train %s from the bank for £%d", who, train, chartLine(train).cost),
			fmt.Sprintf("%s train %s", who, strings.Replace(train, "+", " + ", 1)),
		}
	case game.CmdDiscardTrain:
		return []string{fmt.Sprintf("%s returns the %s to the bank", who, params.str("train"))}
	case game.CmdExchange:
		private := st.GetPrivate(params.str("private"))
		if private == nil {
			return nil
		}
		return []string{
			fmt.Sprintf("%s exchanges %s for 1 %s share", who, private.FullName, private.ExchangeFor),
			"exchange " + private.Name,
		}
	case game.CmdCompanyDone:
		if cmd.Params["noroute"] == true {
			return []string{who + " done no route", who + " has no route"}
		}
	case game.CmdPayRevenue:
		amount, decision := params.num("amount"), strings.ToLower(params.str("decision"))
		if subsidy, ok := cmd.Params["subsidy"]; ok {
			return []string{
				fmt.Sprintf("%s revenue %d subsidy %d %s", who, amount, subsidy, decision),
				fmt.Sprintf("%s runs for £%d %s with a subsidy of £%d", who, amount, decision, subsidy),
				fmt.Sprintf("%s revenue %d %s and %d subsidy", who, amount, decision, subsidy),
			}
		}
	case game.CmdSellShares:
		if private := st.GetPrivate(params.str("company")); private != nil {
			return []string{who + " sells " + private.FullName + " to the bank", fmt.Sprintf("%s sells 1 %s", who, private.Name)}
		}
	case game.CmdSetPar:
		if bid, ok := cmd.Params["bid"]; ok {
			return []string{fmt.Sprintf("%s par %s %d bid %d", params.str("president"), who, params.num("amount"), bid)}
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// What a command moves
// ---------------------------------------------------------------------------

func private1860(v *tableView, token string) *game.PrivateCompany {
	for i, p := range v.privates {
		if strings.EqualFold(p.Name, token) || strings.EqualFold(p.ID, token) {
			return &v.privates[i]
		}
	}
	return nil
}

// share1860 is what the bank pays for one share: half, rounded down, without a train.
func share1860(v *tableView, c entity.Company) int {
	if len(c.Trains) > 0 || v.options["fullvalue"] && !c.Operated {
		return c.Value
	}
	return c.Value / 2
}

func money1860(l *ledger, kind game.CommandType, a args, before, after *tableView) {
	company := a.str("company")
	was := before.companies[company]
	switch kind {
	case game.CmdAddPlayer:
		l.pay(a.str("name"), a.num("cash"))
	case game.CmdAdjustCash:
		l.pay(a.str("entity"), a.num("amount"))
	case game.CmdSetPar:
		who := after.companies[company].President
		cost := 2*a.num("amount") + a.num("bid")
		if !before.isle.auctionOver && a.num("bid") == 0 && a.num("amount") == 74 {
			cost = min(cost, before.players[who].Cash)
		}
		l.pay(who, -cost)
	case game.CmdBuyPrivate:
		now := private1860(after, company)
		l.pay(now.Owner, -a.price(now.FaceValue))
	case game.CmdBuyShares:
		price := was.Par
		if moved(before, after, company)[game.PoolOwner] < 0 {
			price = was.Value
		}
		l.pay(a.str("buyer"), -price)
	case game.CmdSellShares:
		if p := private1860(before, company); p != nil {
			l.pay(a.str("seller"), p.FaceValue-30)
			break
		}
		l.pay(a.str("seller"), a.num("count")*share1860(before, was))
	case game.CmdPayRevenue, game.CmdPayDividends:
		if a.str("decision") == "KEEP" {
			l.pay(company, a.num("amount"))
		} else {
			for name := range before.players {
				l.pay(name, before.held[company][name]*a.num("amount")/10)
			}
		}
		l.pay(company, a.num("subsidy"))
	case game.CmdBuyTrain:
		cost := chartLine(newTrain1860(before, after, company)).cost
		if seller := a.str("from"); seller != "" {
			cost = a.num("price")
			l.pay(seller, cost)
		}
		l.pay(company, -cost)
	case game.CmdNextRound:
		moneyOfNextRound(l, before, after)
	}
	for name, now := range after.companies { // ten times par at the float
		if now.Floated && !before.companies[name].Floated {
			l.pay(name, 10*now.Par)
		}
	}
}

// newTrain1860 is the train a company has now and did not have before.
func newTrain1860(before, after *tableView, company string) string {
	old := slices.Clone(before.companies[company].Trains)
	for _, train := range after.companies[company].Trains {
		if at := slices.Index(old, train); at >= 0 {
			old = slices.Delete(old, at, at+1)
		} else {
			return train
		}
	}
	return ""
}

func shares1860(cmd *game.Command, before, after *tableView) []problem {
	a := args(cmd.Params)
	company := a.str("company")
	want := map[string]map[string]int{}
	switch cmd.Type {
	case game.CmdSetPar:
		if _, again := before.companies[company]; again {
			want[company] = map[string]int{company: -2, a.str("president"): 2}
		} else {
			want[company] = map[string]int{company: 8, a.str("president"): 2}
		}
	case game.CmdBuyShares:
		from := a.str("source")
		switch from {
		case "IPO":
			from = company
		case "BANK", "MARKET":
			from = game.PoolOwner
		case "":
			if from = company; moved(before, after, company)[game.PoolOwner] < 0 {
				from = game.PoolOwner
			}
		}
		want[company] = map[string]int{from: -1, a.str("buyer"): 1}
	case game.CmdExchange:
		p := private1860(before, a.str("private"))
		want[p.ExchangeFor] = map[string]int{p.ExchangeFor: -1, p.Owner: 1}
	case game.CmdSellShares:
		if private1860(before, company) == nil {
			want[company] = map[string]int{a.str("seller"): -a.num("count"), game.PoolOwner: a.num("count")}
		}
	}
	var out []problem
	for _, name := range sortedKeys(after.companies) {
		if c := after.companies[name]; c.Status == game.CompanyStatusBankrupt && c.Par == 0 {
			if after.held[name][name] != 10 {
				out = append(out, problem{key: "1860: shares of a bankrupt company", text: fmt.Sprintf("%s: %v", name, after.held[name])})
			}
			continue
		}
		if got := moved(before, after, name); fmt.Sprint(got) != fmt.Sprint(orEmpty(want[name])) {
			out = append(out, problem{key: "shares moved: " + string(cmd.Type), text: fmt.Sprintf("%s shares moved %v, want %v", name, got, want[name])})
		}
	}
	return out
}

func orEmpty(m map[string]int) map[string]int {
	if m == nil {
		return map[string]int{}
	}
	return m
}

// ---------------------------------------------------------------------------
// Properties
// ---------------------------------------------------------------------------

// check1860 checks trains, phases, prices, turns and the end of the game.
func check1860(cmd *game.Command, before, after *tableView) []problem {
	if after.variant != "1860" || cmd.Type == game.CmdUndo {
		return nil
	}
	var out []problem
	bad := func(key, format string, a ...any) {
		out = append(out, problem{key: "1860: " + key, text: fmt.Sprintf(format, a...)})
	}
	a := args(cmd.Params)
	company := a.str("company")

	// Trains: every train sold is with a company, in the bank or scrapped.
	phase, rusted := 2, map[string]bool{}
	for i, line := range chart1860 {
		count := line.count
		if line.name == "7+4" && after.options["two7"] {
			count = 2
		}
		if n := after.isle.sold[line.name]; n > 0 {
			phase = line.phase
			rusted[line.rusts] = true
			if i > 0 {
				before := chart1860[i-1]
				if after.isle.sold[before.name] < before.count {
					bad("trains: order", "a %s is sold and there are %s left", line.name, before.name)
				}
			}
		}
		if after.isle.sold[line.name] > count {
			bad("trains: too many", "%d %s sold", after.isle.sold[line.name], line.name)
		}
	}
	if after.phase != fmt.Sprint(phase) {
		bad("phase", "phase %s, want %d (sold %v)", after.phase, phase, after.isle.sold)
	}
	limit := chartOfPhase(before.phase).limit // a train over a new limit goes back later
	owned := map[string]int{}
	for _, train := range after.isle.bank {
		owned[train]++
	}
	for _, name := range sortedKeys(after.companies) {
		c := after.companies[name]
		for _, train := range c.Trains {
			owned[train]++
		}
		if c.Trainless != (len(c.Trains) == 0) {
			bad("trains: flag", "%s: trainless %v with %v", name, c.Trainless, c.Trains)
		}
		if c.Insolvent && len(c.Trains) > 0 {
			bad("insolvent with a train", "%s has %v", name, c.Trains)
		}
		grown := len(c.Trains) > len(before.companies[name].Trains)
		if grown && len(c.Trains) > limit && !after.options["notrainlimit"] {
			bad("trains: limit", "%s bought its train number %d, the limit is %d", name, len(c.Trains), limit)
		}
		// The director's certificate is with the director or in the pool.
		started := c.Par > 0
		if c.Receivership != (started && c.President == "") || c.Receivership && after.held[name][game.PoolOwner] < 2 {
			bad("receivership", "%s: receivership %v, director %q, pool %d", name, c.Receivership, c.President, after.held[name][game.PoolOwner])
		}
		if n := 0; started {
			for player := range after.players {
				n += after.held[name][player]
			}
			if n >= 5 && !c.Floated {
				bad("float", "players hold %d %s and it has not floated", n, name)
			}
		}
	}
	for _, line := range chart1860 {
		want := after.isle.sold[line.name]
		if rusted[line.name] {
			want = 0
		}
		if owned[line.name] != want {
			bad("trains: lost", "%d %s are in the game, want %d", owned[line.name], line.name, want)
		}
	}
	if phase >= 8 && after.certLimit != 0 {
		bad("certificate limit", "the limit is %d in phase %d", after.certLimit, phase)
	}
	for _, p := range after.privates { // the reserved share
		if c, ok := after.companies[p.ExchangeFor]; ok && !p.Closed && c.Par > 0 && after.held[p.ExchangeFor][p.ExchangeFor] < 1 {
			bad("reserved share", "%s is open and all of %s is sold", p.Name, p.ExchangeFor)
		}
	}

	out = append(out, prices1860(cmd, before, after)...)

	bankrupt := ""
	for name, now := range after.companies {
		if now.Status == game.CompanyStatusBankrupt && before.companies[name].Status != now.Status {
			bankrupt = name
			if now.Par != 0 || now.Floated || now.President != "" || now.Cash != before.companies[name].Cash+a.num("subsidy")+keptBy(cmd, name) {
				bad("bankruptcy", "%s: par %d, director %q, money %d (was %d)", name, now.Par, now.President, now.Cash, before.companies[name].Cash)
			}
			if slices.Contains(after.queue, name) {
				bad("bankruptcy: still operating", "%s in %v", name, after.queue)
			}
		}
	}

	switch cmd.Type {
	case game.CmdSetPar:
		layer := layerOf1860[company]
		if before.companies[company].Status == game.CompanyStatusBankrupt {
			if top := slices.Max(parsOf1860[layer]); a.num("amount") < 40 || a.num("amount") > top {
				bad("par after a bankruptcy", "%s at %d", company, a.num("amount"))
			}
			break
		}
		if !slices.Contains(parsOf1860[layer], a.num("amount")) {
			bad("par", "%s at %d", company, a.num("amount"))
		}
		// A company of the layer above has operated or is sold out.
		if layer > 1 && !after.options["anyorder"] {
			open := false
			for name, c := range before.companies {
				sold := c.Par > 0 && before.held[name][name] == 0
				open = open || layerOf1860[name] >= layer-1 && (c.Operated || sold || layerOf1860[name] >= layer)
			}
			if !open && before.isle.layer < layer {
				bad("layer", "%s started too early", company)
			}
		}
	case game.CmdPayRevenue:
		// Leasing is only for a company that cannot pay for the cheapest train.
		if was := before.companies[company]; len(was.Trains) == 0 && a.num("amount") > 0 {
			cheapest := 1 << 30
			for _, line := range chart1860 {
				count := line.count
				if line.name == "7+4" && before.options["two7"] {
					count = 2
				}
				if slices.Contains(before.isle.bank, line.name) || before.isle.sold[line.name] < count {
					cheapest = min(cheapest, line.cost)
				}
			}
			if was.Cash >= cheapest {
				bad("leased with money", "%s had %d, a train costs %d", company, was.Cash, cheapest)
			}
		}
	case game.CmdBuyTrain:
		if before.round != game.RoundOR || before.companies[company].Done || before.isle.nationalised && a.str("from") != "" {
			bad("train: wrong moment", "%s bought a train in %s", company, before.now())
		}
	case game.CmdNextRound:
		out = append(out, rounds1860(before, after)...)
	}

	// The priority deal is left of the last player who bought or sold.
	if before.round == game.RoundSR && before.isle.auctionOver {
		want := before.priority
		actor := map[game.CommandType]string{game.CmdBuyShares: a.str("buyer"), game.CmdSetPar: a.str("president")}[cmd.Type]
		if cmd.Type == game.CmdSellShares && private1860(before, company) == nil {
			actor = a.str("seller")
		}
		if cmd.Type == game.CmdBuyPrivate {
			actor = private1860(after, company).Owner
		}
		if actor != "" {
			want = leftSeat(before.order, actor)
		}
		if cmd.Type == game.CmdSetTurnOrder {
			want = after.order[0]
		}
		if bankrupt != "" {
			want = fewestShares1860(before, after)
			if after.roundNumber != before.roundNumber+1 || after.round != game.RoundSR {
				bad("bankruptcy: round", "from %s to %s", before.now(), after.now())
			}
		}
		if !after.gameOver && cmd.Type != game.CmdPass && after.priority != want {
			bad("priority deal", "%s after %s, want %s", after.priority, cmd.Type, want)
		}
	} else if bankrupt != "" && !before.isle.nationalised && after.priority != fewestShares1860(before, after) {
		bad("bankruptcy: priority deal", "%s, want %s", after.priority, fewestShares1860(before, after))
	}
	return out
}

func keptBy(cmd *game.Command, name string) int {
	a := args(cmd.Params)
	if cmd.Type == game.CmdPayRevenue && a.str("company") == name {
		return a.num("amount")
	}
	return 0
}

func leftSeat(order []string, player string) string {
	return order[(slices.Index(order, player)+1)%len(order)]
}

// fewestShares1860: the player with the fewest shares, on a tie the first one
// clockwise from (and including) the holder of the priority deal card.
func fewestShares1860(before, after *tableView) string {
	holder := before.isle.dealCard
	at := max(0, slices.Index(before.order, holder))
	best, least := "", 0
	for i := range before.order {
		name, n := before.order[(at+i)%len(before.order)], 0
		for _, owners := range after.held {
			n += owners[name]
		}
		if best == "" || n < least {
			best, least = name, n
		}
	}
	return best
}

// prices1860 works out where every token should be. The row alternates between
// the two tiers of the chart, so one share is one cell and one space two.
func prices1860(cmd *game.Command, before, after *tableView) []problem {
	row := before.layout.Rows[0]
	a := args(cmd.Params)
	var out []problem
	for _, name := range sortedKeys(before.companies) {
		was, now := before.companies[name], after.companies[name]
		if was.Par == 0 {
			continue
		}
		pos := was.MarketPos
		if name == a.str("company") {
			spaces := 0
			switch cmd.Type {
			case game.CmdSetValue:
				continue
			case game.CmdSellShares:
				moves := a.num("count")
				if was.Value < 40 || was.Value > 150 { // red letters: not the first share
					moves--
				}
				if was.Operated && was.Floated && before.phase < "8" {
					pos -= moves
				}
			case game.CmdPayRevenue, game.CmdPayDividends:
				spaces = -1
				if amount := a.num("amount"); a.str("decision") != "KEEP" && amount > 0 {
					spaces = min(4, amount/was.Value)
				}
			case game.CmdCompanyDone, game.CmdBuyTrain:
				if !before.ran[name] {
					spaces = -1
				}
			}
			pos += 2 * spaces
		}
		pos = min(max(pos, 0), len(row)-1)
		if now.Value != row[pos].Value {
			out = append(out, problem{key: "1860: price after " + string(cmd.Type), text: fmt.Sprintf("%s went from %d to %d, want %d", name, was.Value, now.Value, row[pos].Value)})
		}
		if (row[pos].Value == 0) != (now.Status == game.CompanyStatusBankrupt && now.Par == 0) {
			out = append(out, problem{key: "1860: bankrupt or not", text: fmt.Sprintf("%s at %d has the status %q", name, now.Value, now.Status)})
		}
	}
	return out
}

// rounds1860 checks a change of rounds: the end of the game, nationalisation,
// closures and the operating order.
func rounds1860(before, after *tableView) []problem {
	var out []problem
	bad := func(key, format string, a ...any) {
		out = append(out, problem{key: "1860: " + key, text: fmt.Sprintf(format, a...)})
	}
	leavingOR := before.round == game.RoundOR
	over := leavingOR && (before.isle.top || before.isle.broken)

	// The two lowest dividends close, with all that paid as little.
	var running []string
	var paid []int
	for _, name := range sortedKeys(before.companies) {
		if c := before.companies[name]; c.Floated && c.Status == "" {
			running = append(running, name)
			paid = append(paid, c.Dividend)
		}
	}
	closing := map[string]bool{}
	if leavingOR && before.isle.nationalised && !over {
		if len(running) <= 2 {
			over = true
		} else {
			slices.Sort(paid)
			for _, name := range running {
				closing[name] = before.companies[name].Dividend <= paid[1]
			}
			over = paid[len(paid)-1] <= paid[1]
		}
	}
	if after.gameOver != over {
		bad("end of the game", "over: %v, want %v (top %v, bank empty %v, nationalised %v, running %v)", after.gameOver, over, before.isle.top, before.isle.broken, before.isle.nationalised, running)
		return out
	}
	for _, name := range running {
		if closed := after.companies[name].Status == game.CompanyStatusNationalised; closed != closing[name] {
			bad("closure", "%s closed: %v, want %v (dividend %d of %v)", name, closed, closing[name], before.companies[name].Dividend, paid)
		}
	}
	if over {
		return out
	}

	directed, trains := 0, true
	for _, c := range before.companies {
		if c.Floated && c.President != "" {
			directed++
			trains = trains && len(c.Trains) > 0
		}
	}
	want := before.isle.nationalised || before.isle.southern > 0 && directed > 0 && trains
	if after.isle.nationalised != want {
		bad("nationalisation", "nationalised %v, want %v", after.isle.nationalised, want)
	}
	if want && after.round == game.RoundSR {
		bad("stock round after nationalisation", "%s", after.now())
	}
	if !leavingOR && after.isle.orsInSet != chartOfPhase(before.phase).ors {
		bad("operating rounds", "%d in phase %s", after.isle.orsInSet, before.phase)
	}
	if after.round == game.RoundOR {
		for i := 1; i < len(after.queue); i++ {
			x, y := after.companies[after.queue[i-1]], after.companies[after.queue[i]]
			if x.Value < y.Value || x.Value == y.Value && x.MarketSince > y.MarketSince {
				bad("operating order", "%s (%d since %d) before %s (%d since %d)", x.Name, x.Value, x.MarketSince, y.Name, y.Value, y.MarketSince)
			}
		}
		for name, c := range after.companies {
			if want := c.Floated && c.Status == ""; want != slices.Contains(after.queue, name) {
				bad("operating order: companies", "%s (floated %v, %q) in %v", name, c.Floated, c.Status, after.queue)
			}
		}
	}
	return out
}

func chartOfPhase(phase string) train1860 {
	for _, line := range chart1860 {
		if fmt.Sprint(line.phase) == phase {
			return line
		}
	}
	return train1860{}
}
