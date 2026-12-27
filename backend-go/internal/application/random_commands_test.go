package application_test

// The command generator of the random-command test (random_games_test.go). It
// looks at the table and picks a command that makes sense there, so that most
// commands are accepted and the games get far; a small share is spoiled on
// purpose. It only reads the state and never decides what is right.

import (
	"fmt"
	"math/rand"
	"strings"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// randomVariant is the setup of one game box.
type randomVariant struct {
	name     string
	cash     map[int]int // starting money by number of players
	pars     []int
	corps    []string
	privates []string
}

var randomVariants = []randomVariant{
	{
		name:     "1830",
		cash:     map[int]int{2: 1200, 3: 800, 4: 600, 5: 480, 6: 400},
		pars:     []int{100, 90, 82, 76, 71, 67},
		corps:    []string{"PRR", "NYC", "CPR", "B&O", "C&O", "ERIE", "NYNH", "B&M"},
		privates: []string{"SVN", "C&SL", "D&H", "M&H", "C&A", "B&O"},
	},
	{
		name:     "1846",
		cash:     map[int]int{2: 600, 3: 400, 4: 400, 5: 400},
		pars:     []int{40, 50, 60, 70, 80, 90, 100, 112, 124, 137, 150},
		corps:    []string{"GT", "PRR", "B&O", "ERIE", "IC", "C&O", "NYC"},
		privates: []string{"MS", "BIG4", "C&WI", "MAIL", "TBC", "MPC", "SC", "LSL", "MC", "O&I", "LM", "BT"},
	},
	{
		name:     "1849",
		cash:     map[int]int{3: 500, 4: 375, 5: 300},
		pars:     []int{68, 100, 144, 216},
		corps:    []string{"AFG", "ATA", "CTL", "IFT", "RCS", "SFA"},
		privates: []string{"SCE", "SIGI", "CNM", "SMS", "RSA"},
	},
	{
		name:     "1860",
		cash:     map[int]int{2: 1000, 3: 670, 4: 500},
		pars:     []int{54, 58, 62, 68, 74, 82, 90, 100},
		corps:    []string{"C&N", "IOW", "IWNJ", "FYN", "NGSTL", "BHI&R", "S&C", "VY&SC"},
		privates: []string{"RYDE", "COWES", "YARMOUTH", "BRADING", "FISHBOURNE"},
	},
	{
		name: "1862",
		cash: map[int]int{2: 1200, 3: 800, 4: 600, 5: 480, 6: 400, 7: 345, 8: 300},
		pars: []int{54, 58, 62, 68, 74, 82, 90, 100},
		corps: []string{"LH", "NB", "WVR", "YN", "LE", "ESR", "LD", "ECR", "EUR", "ENR",
			"FDR", "NGC", "EH", "WSTI", "NS", "IB", "NE", "WF", "WNR", "SVR"},
	},
	{
		name:     "1889 Shikkoku",
		cash:     map[int]int{2: 420, 3: 420, 4: 420, 5: 390, 6: 390},
		pars:     []int{100, 90, 80, 75, 70, 65},
		corps:    []string{"AR", "IR", "SR", "KO", "TR", "KU", "UR"},
		privates: []string{"TR-PRIV", "MF", "ER", "SMR", "DR", "SIR", "UTF"},
	},
	{
		name: "18USA",
		cash: map[int]int{2: 630, 3: 420, 4: 315, 5: 300, 6: 250, 7: 225},
		pars: []int{50, 55, 60, 70, 80, 90, 100, 120, 150, 200},
		corps: []string{"ATSF", "B&O", "C&O", "DRG", "GN", "IC", "KCS", "MILW", "MKT", "MP",
			"NYC", "N&W", "NP", "PRR", "SP", "SR", "SLSF", "TP", "UP", "WP"},
		privates: []string{"P1", "P2", "P5", "P9", "P12", "P15", "P17", "P20", "P23", "P26", "P30"},
	},
}

var seatNames = []string{"AMY", "BOB", "CAT", "DAN", "EVE", "FAY", "GUS", "HAL"}

type generator struct {
	r *rand.Rand
	v *randomVariant
	// setup holds the opening commands, played in order before anything else.
	setup []string
}

func newGenerator(v *randomVariant, seed int64) *generator {
	g := &generator{r: rand.New(rand.NewSource(seed)), v: v}
	if g.r.Intn(3) == 0 { // the variant can be set until the first game action
		g.setup = append(g.setup, "variant "+v.name)
	}
	counts := sortedInts(v.cash)
	n := counts[g.r.Intn(len(counts))]
	for _, name := range seatNames[:n] {
		// Half the games start richer than the rules allow, so that floats,
		// limits and late-game commands turn up more often.
		cash := v.cash[n]
		if seed%2 == 0 {
			cash *= 2
		}
		g.setup = append(g.setup, fmt.Sprintf("player %s %d", name, cash))
	}
	if v.name == "1846" && g.r.Intn(2) == 0 { // 2.3: corporations not in this game
		for _, at := range g.r.Perm(len(v.corps))[:1+g.r.Intn(2)] {
			g.setup = append(g.setup, "close "+v.corps[at])
		}
	}
	if v.name == "1860" {
		g.setup1860()
	}
	if v.name == "1849" {
		order := g.r.Perm(len(v.corps))
		names := make([]string, len(order))
		for i, at := range order {
			names[i] = v.corps[at]
		}
		g.setup = append(g.setup, "corporder "+strings.Join(names, " "))
		all := g.r.Intn(2) == 0 // "electric" needs "bonds" and "tokens"
		for _, option := range []string{"bonds", "tokens", "electric", "lateift", "fivecorps"} {
			if all && option != "fivecorps" || g.r.Intn(4) == 0 {
				g.setup = append(g.setup, "option "+option+" on")
			}
		}
	}
	return g
}

func sortedInts(m map[int]int) []int {
	var keys []int
	for n := 1; n < 10; n++ {
		if _, ok := m[n]; ok {
			keys = append(keys, n)
		}
	}
	return keys
}

// choice is one kind of command with its weight. make returns "" when the
// table has no use for it.
type choice struct {
	weight int
	make   func() string
}

// next returns the next command and whether it was spoiled on purpose.
func (g *generator) next(st *game.State) (cmd string, spoiled bool) {
	if len(g.setup) > 0 {
		cmd, g.setup = g.setup[0], g.setup[1:]
		return cmd, false
	}
	switch n := g.r.Intn(100); {
	case st.GameOver || n < 3:
		return "undo", false
	case n < 10:
		return g.spoil(g.plausible(st), st), true
	case n < 12: // right command, wrong time
		wrong := *st
		wrong.Round = []game.RoundType{game.RoundSR, game.RoundOR, game.RoundMA}[g.r.Intn(3)]
		return g.plausible(&wrong), wrong.Round != st.Round
	}
	return g.plausible(st), false
}

func (g *generator) plausible(st *game.State) string {
	t := &tableReader{generator: g, st: st}
	choices := t.choices()
	total := 0
	for _, c := range choices {
		total += c.weight
	}
	for tries := 0; tries < 40; tries++ {
		n := g.r.Intn(total)
		for _, c := range choices {
			if n -= c.weight; n < 0 {
				if cmd := c.make(); cmd != "" {
					return cmd
				}
				break
			}
		}
	}
	return "next OR"
}

// spoil replaces one word of a command with something wrong.
func (g *generator) spoil(cmd string, st *game.State) string {
	words := strings.Fields(cmd)
	wrongNumbers := []string{"0", "-1", "-50", "7", "33", "999999", "2000000000", "9223372036854775807",
		"99999999999999999999", "abc", "1.5"}
	at := g.r.Intn(len(words))
	for tries := 0; tries < 6 && !strings.ContainsAny(words[at], "0123456789"); tries++ {
		at = g.r.Intn(len(words))
	}
	word := words[at]
	switch {
	case strings.HasPrefix(word, "@"):
		words[at] = "@" + wrongNumbers[g.r.Intn(len(wrongNumbers))]
	case strings.ContainsAny(word, "0123456789") && !strings.HasPrefix(word, "P"):
		words[at] = wrongNumbers[g.r.Intn(len(wrongNumbers))]
	case g.r.Intn(4) == 0:
		words = append(words[:at], words[at+1:]...) // a word is missing
	case g.r.Intn(3) == 0:
		words[at] = "ZED"
	default: // a name of the wrong kind
		names := append(append([]string{"POOL", "BANK", "AMY", "BOB"}, g.v.corps...), g.v.privates...)
		words[at] = names[g.r.Intn(len(names))]
	}
	return strings.Join(words, " ")
}

// tableReader answers the questions the generator asks about the table.
type tableReader struct {
	*generator
	st *game.State
}

func (t *tableReader) pick(from []string) string {
	if len(from) == 0 {
		return ""
	}
	return from[t.r.Intn(len(from))]
}

// players lists the players still in the game.
func (t *tableReader) players() []string {
	var names []string
	for _, name := range sortedKeys(t.st.Players) {
		if !t.st.Players[name].Bankrupt {
			names = append(names, name)
		}
	}
	return names
}

// player is the player whose turn it is, or now and then somebody else.
func (t *tableReader) player() string {
	if p := t.st.NextSRPlayer; p != "" && t.r.Intn(4) > 0 {
		return p
	}
	return t.pick(t.players())
}

func (t *tableReader) companies(want func(*entity.Company) bool) []string {
	var names []string
	for _, name := range sortedKeys(t.st.Companies) {
		if c := t.st.Companies[name]; c.Status != liquidated && want(c) {
			names = append(names, name)
		}
	}
	return names
}

func floated(c *entity.Company) bool { return c.Floated }

// operating is the company whose turn it is, or now and then another one.
func (t *tableReader) operating() string {
	if name := t.st.ActiveCompany; name != "" && t.r.Intn(8) > 0 {
		return name
	}
	return t.pick(t.companies(floated))
}

// unstarted is a company that nobody has started.
func (t *tableReader) unstarted() string {
	var names []string
	for _, name := range t.v.corps {
		if c := t.st.Companies[name]; c == nil || (c.President == "" && !c.Floated) {
			names = append(names, name)
		}
	}
	if t.v.name == "1849" { // companies start in the drawn order
		for _, name := range t.st.StartOrder {
			if c := t.st.Companies[name]; c == nil || c.Par == 0 {
				return name
			}
		}
	}
	return t.pick(names)
}

func (t *tableReader) held(owner, company string) int {
	n := 0
	for _, s := range t.st.Shares {
		if s.Owner == owner && s.Company == company {
			n += s.Count
		}
	}
	return n
}

// holding is a company whose shares the owner has.
func (t *tableReader) holding(owner string) string {
	var names []string
	for _, s := range t.st.Shares {
		if s.Owner == owner && s.Count > 0 && s.Company != owner {
			names = append(names, s.Company)
		}
	}
	return t.pick(names)
}

func (t *tableReader) few(most int) int { // small numbers more often
	n := 1
	for n < most && t.r.Intn(3) == 0 {
		n++
	}
	return n
}

func (t *tableReader) cashOf(name string) int {
	if p := t.st.Players[name]; p != nil {
		return p.Cash
	}
	if c := t.st.Companies[name]; c != nil {
		return c.Cash
	}
	return 0
}

// privateName is what a player types for a private; not every game gives IDs.
func privateName(p *game.PrivateCompany) string {
	if p.ID != "" {
		return p.ID
	}
	return p.Name
}

// sharedPrivate reports whether a private's name is also a railroad's, so the
// random lines use the `private` keyword the way the rules now ask.
func (t *tableReader) sharedPrivate(id string) bool {
	name := id
	if private, _, _ := game.FindPrivate(t.st.Privates, t.v.name, id); private != nil {
		name = private.Name
	}
	if _, printed := game.PrintedCorporation(t.v.name, name); printed {
		return true
	}
	if company, _, ok := t.st.ResolveCompanyToken(name); ok && company != "" {
		return true
	}
	for company := range t.st.Companies {
		if game.SameToken(company, name) {
			return true
		}
	}
	return false
}

// freePrivate is a private that is still for sale.
func (t *tableReader) freePrivate() string {
	taken := map[string]bool{}
	for _, p := range t.st.Privates {
		if p.Owner != "" || p.Closed {
			taken[privateName(p)] = true
		}
	}
	inGame := map[string]bool{}
	for _, p := range t.st.Privates {
		inGame[privateName(p)] = true
	}
	var free []string
	for _, id := range t.v.privates {
		if len(inGame) > 0 && !inGame[id] && t.r.Intn(12) > 0 {
			continue // left out with this number of players
		}
		if !taken[id] {
			free = append(free, id)
		}
	}
	return t.pick(free)
}

// anyone is a player or company with an account.
func (t *tableReader) anyone() string {
	if t.r.Intn(3) == 0 {
		if name := t.pick(t.companies(floated)); name != "" {
			return name
		}
	}
	return t.pick(t.players())
}

func (t *tableReader) choices() []choice {
	if t.v.name == "1860" {
		return t.choices1860()
	}
	var list []choice
	add := func(weight int, f func() string) { list = append(list, choice{weight, f}) }
	name := t.v.name

	switch t.st.Round {
	case game.RoundSR:
		started := len(t.companies(floated))
		add(30, func() string { return t.start() })
		add(60, func() string { return t.buy(true) })
		add(25, func() string { return t.buy(false) })
		add(18, func() string { return t.sell() })
		add(8, func() string { return t.player() + " pass" })
		add(10, func() string { return t.buyPrivate() })
		add(3, func() string { return t.playersPrivate() })
		add(1, func() string { return t.companyTrade() })
		if name == "1830" || name == "1889 Shikkoku" {
			add(4, func() string { return t.freeShare() })
		}
		if started > 0 {
			add(9, func() string { return "next OR" })
		}
		if name == "18USA" {
			add(12, func() string {
				player := t.player()
				c := t.pick(t.companies(func(c *entity.Company) bool {
					return c.Floated && c.ShareSize > 2 && c.MarketPos > 3 && t.held(player, c.Name) == 0
				}))
				if c == "" {
					return ""
				}
				return fmt.Sprintf("%s short %d %s", player, t.few(2), c)
			})
			add(8, func() string { // cover a short
				if len(t.st.Shorts) == 0 {
					return ""
				}
				s := t.st.Shorts[t.r.Intn(len(t.st.Shorts))]
				return fmt.Sprintf("%s buys %d %s", s.Owner, s.Count, s.Company)
			})
		}
		if name == "1849" {
			add(3, func() string {
				who := t.poorest()
				if t.holding(who) != "" && t.r.Intn(6) > 0 {
					return ""
				}
				return who + " rescue"
			})
			add(6, func() string {
				c := t.pick(t.companies(func(c *entity.Company) bool { return c.Par != 0 }))
				if c == "" {
					return ""
				}
				from := t.pick([]string{c, c, "POOL"})
				if last := t.st.Companies[c].LastCert; (last != from || t.held(from, c) != 2) && t.r.Intn(5) > 0 {
					return ""
				}
				return fmt.Sprintf("%s buys 2 %s from %s", t.player(), c, from)
			})
		}
	case game.RoundOR:
		waiting := t.st.ActiveCompany
		if waiting == "" {
			add(150, func() string { return t.nextRound() })
		} else {
			add(3, func() string { return t.nextRound() })
			undecided := t.st.Companies[waiting] != nil && !t.st.Companies[waiting].Operated
			if undecided {
				add(60, func() string { return t.revenue() })
			}
			add(35, func() string { return waiting + " done" })
		}
		add(4, func() string { return t.revenue() })
		add(3, func() string { return t.dividends() })
		add(6, func() string { return t.companyPrivate() })
		add(1, func() string { return t.playersPrivate() })
		if name == "1830" || name == "1889 Shikkoku" {
			add(1, func() string { return t.companyTrade() })
			add(3, func() string { return t.sell() }) // money for a train
		}
		t.addOperating(add)
	case game.RoundMA:
		add(12, func() string { return t.nextRound() })
		add(16, func() string {
			c := t.pick(t.companies(func(c *entity.Company) bool { return c.Floated && c.ShareSize < 10 && c.MarketPos > 3 }))
			if c == "" {
				return ""
			}
			if t.r.Intn(2) == 0 {
				return c + " convert"
			}
			comp := t.st.Companies[c]
			newSize := 5
			if comp.ShareSize == 5 {
				newSize = 10
			}
			most := min(newSize-comp.Loans, t.st.LoanPoolSize()-t.st.LoansTaken)
			if most < 0 {
				most = 0
			}
			return fmt.Sprintf("%s convert loans %d", c, t.r.Intn(most+1))
		})
		add(60, func() string { return t.merge18USA() })
		add(10, func() string {
			p := t.pick(t.players())
			c := t.holding(p)
			if c == "" {
				return ""
			}
			return fmt.Sprintf("%s transfer %d %s to %s", p, t.few(2), c, t.pick(t.players()))
		})
		add(14, func() string { return t.buy(true) })
		add(8, func() string { return t.buy(false) })
	}

	// Corrections and settings that work in any round.
	add(2, func() string {
		return fmt.Sprintf("%s give %d to %s", t.anyone(), 1+t.r.Intn(60), t.anyone())
	})
	add(4, func() string { // keep the game going when the money runs out
		return fmt.Sprintf("%s cash +%d", t.anyone(), 100+50*t.r.Intn(12))
	})
	add(1, func() string {
		who := t.anyone()
		if t.cashOf(who) < 20 {
			return ""
		}
		return fmt.Sprintf("%s cash -%d", who, 1+t.r.Intn(t.cashOf(who)))
	})
	add(2, func() string {
		if c := t.pick(t.companies(floated)); c != "" {
			return fmt.Sprintf("%s value %d", c, t.v.pars[t.r.Intn(len(t.v.pars))]+t.r.Intn(3)*20)
		}
		return ""
	})
	add(1, func() string { return fmt.Sprintf("%s income %d", t.anyone(), 5*t.r.Intn(8)) })
	add(1, func() string { return "rounding " + t.pick([]string{"default", "up", "1837"}) })
	if t.r.Intn(4) == 0 { // rare: they change the whole game
		add(1, func() string { return "companycredits" })
		add(1, func() string { return "sharestobank " + t.pick([]string{"on", "off", "off"}) })
		add(1, func() string { return fmt.Sprintf("banksize %d", 1000*(4+t.r.Intn(20))) })
		add(1, func() string {
			names := t.players()
			t.r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
			return "order " + strings.Join(names, " ")
		})
		add(1, func() string {
			if (name == "1862" || name == "18USA") && t.r.Intn(4) > 0 {
				return "" // these games have no splits
			}
			if c := t.pick(t.companies(floated)); c != "" {
				return fmt.Sprintf("%s split %d", c, []int{10, 20, 20, 20}[t.r.Intn(4)])
			}
			return ""
		})
		if len(t.st.Players) > 2 {
			add(1, func() string { return "remove " + t.pick(sortedKeys(t.st.Players)) })
		}
		add(1, func() string {
			// Resizes a company that has a par but has sold nothing yet.
			fresh := t.companies(func(c *entity.Company) bool { return c.Par != 0 && !c.Floated && t.held(c.Name, c.Name) == c.ShareSize })
			if len(fresh) == 0 {
				return t.unstartedOr("XYZ") + " float 100 10"
			}
			return fmt.Sprintf("%s float 0 %d", t.pick(fresh), []int{2, 5, 10}[t.r.Intn(3)])
		})
		add(1, func() string { return "close " + t.pick(t.companies(floated)) })
		if t.st.RoundNumber > 3 {
			add(2, func() string { return "end_game" })
		}
		if name != "1862" && name != "18USA" {
			add(2, func() string { return "closeprivates" })
		}
		if t.st.VariantLocked { // always refused
			add(1, func() string { return "variant " + t.pick([]string{"1830", "1846", "18Mex"}) })
		}
		add(1, func() string { return fmt.Sprintf("player %s %d", seatNames[t.r.Intn(8)], 300) })
	}
	if name == "1862" {
		t.add1862(add)
	}
	if name == "1849" {
		add(3, func() string { return "phase " + t.nextPhase() })
		early := t.st.Phase == "4H" && t.st.RoundNumber <= 1
		add(1, func() string {
			if !early && t.r.Intn(4) > 0 {
				return ""
			}
			return "corporder random"
		})
		add(1, func() string {
			if !early && t.r.Intn(4) > 0 {
				return ""
			}
			return "option " + t.pick([]string{"bonds", "tokens", "electric", "fivecorps"}) + " " + t.pick([]string{"on", "off"})
		})
		add(1, func() string {
			c := t.pick(t.companies(func(c *entity.Company) bool { return c.Par != 0 }))
			if c == "" {
				return ""
			}
			// The holder must have two shares, four when also the president.
			holders := []string{"POOL", c}
			for _, p := range append(t.players(), holders...) {
				if t.held(p, c) >= 4 || t.held(p, c) >= 2 && t.st.Companies[c].President != p {
					holders = append(holders, p, p, p)
				}
			}
			return fmt.Sprintf("lastcert %s %s", c, t.pick(holders))
		})
		add(1, func() string {
			if c := t.pick(t.companies(floated)); c != "" {
				return "bankrupt " + c
			}
			return ""
		})
	}
	return list
}

func (t *tableReader) unstartedOr(other string) string {
	if c := t.unstarted(); c != "" {
		return c
	}
	return other
}

// poorest is the player with the least money, if possible one without shares
// (only such a player may be rescued).
func (t *tableReader) poorest() string {
	who, best := "", 0
	for _, name := range t.players() {
		cash := t.cashOf(name)
		if t.holding(name) != "" {
			cash += 1 << 20
		}
		if who == "" || cash < best {
			who, best = name, cash
		}
	}
	return who
}

// addOperating adds the commands of an operating turn.
func (t *tableReader) addOperating(add func(int, func() string)) {
	company := func(verb string) func() string {
		return func() string {
			if c := t.operating(); c != "" {
				return c + " " + verb
			}
			return ""
		}
	}
	number := func(verb string, most int) func() string {
		return func() string {
			if c := t.operating(); c != "" {
				return fmt.Sprintf("%s %s %d", c, verb, t.few(most))
			}
			return ""
		}
	}
	switch t.v.name {
	case "1846":
		add(12, func() string { // issue
			if c := t.operating(); c != "" && t.held(c, c) > 0 {
				return fmt.Sprintf("%s sells %d %s", c, t.few(3), c)
			}
			return ""
		})
		add(12, func() string { // redeem
			if c := t.operating(); c != "" && t.held(game.PoolOwner, c) > 0 {
				return fmt.Sprintf("%s buys %d %s from POOL", c, t.few(2), c)
			}
			return ""
		})
	case "18USA":
		add(18, number("loan", 3))
		add(8, func() string {
			c := t.pick(t.companies(func(c *entity.Company) bool { return c.Loans > 0 && c.InterestDue == 0 && c.Cash >= 100 }))
			if c == "" {
				return ""
			}
			return fmt.Sprintf("%s repay %d", c, t.few(min(2, t.st.Companies[c].Loans)))
		})
		add(10, func() string {
			owing := t.companies(func(c *entity.Company) bool { return c.InterestDue > 0 })
			if len(owing) == 0 && t.r.Intn(20) > 0 {
				return ""
			}
			return t.pick(append(owing, t.companies(floated)...)) + " interest"
		})
		add(2, company("red"))
		add(2, func() string {
			if c := t.pick(t.companies(func(c *entity.Company) bool { return c.Status != "" })); c != "" {
				return c + " unred"
			}
			return ""
		})
		add(3, func() string { // send a company to the bottom of the market
			if c := t.pick(t.companies(floated)); c != "" {
				return fmt.Sprintf("%s value %d", c, t.r.Intn(2)*40)
			}
			return ""
		})
		add(9, func() string { // sell a company
			low := t.companies(func(c *entity.Company) bool { return c.Floated && c.Value < 42 })
			c := t.pick(low)
			if c == "" || t.r.Intn(5) == 0 {
				c = t.pick(t.companies(floated))
			}
			if c == "" {
				return ""
			}
			comp := t.st.Companies[c]
			buyer := t.pick(t.companies(func(b *entity.Company) bool { return b.Floated && b.Name != c && b.MarketPos > 3 }))
			if buyer == "" {
				return ""
			}
			if comp.MarketPos == 0 || comp.Status != "" {
				if t.r.Intn(3) == 0 {
					return fmt.Sprintf("%s liquidate 0", c)
				}
				return fmt.Sprintf("%s liquidate %d %s", c, 10*t.r.Intn(12), buyer)
			}
			repay := t.acquireRepay(comp)
			if comp.MarketPos > 3 {
				return fmt.Sprintf("%s acquire %s %d friendly%s", c, buyer, (comp.Value*comp.ShareSize+9)/10*10, repay)
			}
			return fmt.Sprintf("%s acquire %s %d%s", c, buyer, 10*(1+t.r.Intn(12)), repay)
		})
	case "1849":
		can := func(verb string, want func(c *entity.Company) bool) func() string {
			return func() string {
				c := t.operating()
				if comp := t.st.Companies[c]; c == "" || comp.Done || !want(comp) {
					return ""
				}
				return c + " " + verb
			}
		}
		started := func(c *entity.Company) bool { return c.OperatedTurns > 0 }
		add(10, number("issue", 3))
		add(12, func() string {
			return can(fmt.Sprintf("redeem %d", t.few(2)), func(c *entity.Company) bool {
				return started(c) && t.held(game.PoolOwner, c.Name) > 0 && c.Cash >= c.Value
			})()
		})
		bonds := t.st.Options["bonds"]
		add(10, can("loan 1", func(c *entity.Company) bool { return bonds && c.Loans == 0 && t.st.Phase >= "8H" || t.r.Intn(20) == 0 }))
		add(12, can("repay 1", func(c *entity.Company) bool { return c.Loans > 0 && c.Cash >= 550 }))
		add(8, can("etoken", func(c *entity.Company) bool {
			late := t.st.Phase == "12H" || t.st.Phase == "16H"
			return t.st.Options["electric"] && late && !c.EToken && c.Cash >= 550
		}))
		add(4, func() string { // savings for an E-token or a bond
			if c := t.operating(); c != "" && t.cashOf(c) < 1000 {
				return c + " cash +1000"
			}
			return ""
		})
		add(5, func() string {
			a, b := t.operating(), t.pick(t.companies(floated))
			if a == "" || a == b {
				return ""
			}
			return fmt.Sprintf("%s buys token %s %d", a, b, 10*(1+t.r.Intn(15)))
		})
	case "1862":
		add(10, func() string {
			c := t.operating() // the run must be worth less than the share price
			if c == "" || t.st.Companies[c].Receivership || t.st.Companies[c].Value <= 20 {
				return ""
			}
			return fmt.Sprintf("%s hudson %d", c, 10+t.r.Intn(t.st.Companies[c].Value-10))
		})
		add(5, func() string { // set shares aside
			if c := t.operating(); c != "" && t.held(game.PoolOwner, c) > 0 {
				return fmt.Sprintf("%s buys 1 %s from POOL", c, c)
			}
			return ""
		})
	}
}

func (t *tableReader) add1862(add func(int, func() string)) {
	any := func() string { return t.pick(t.companies(floated)) }
	add(12, func() string { // stations of a new non-chartered company
		waiting := t.companies(func(c *entity.Company) bool { return c.Floated && !c.Chartered && c.Tokens == 0 })
		if len(waiting) == 0 {
			return ""
		}
		return fmt.Sprintf("%s tokens %d", t.pick(waiting), 2+t.r.Intn(6))
	})
	add(2, func() string {
		if c := any(); c != "" {
			return c + " trainless"
		}
		return ""
	})
	if t.st.Round == game.RoundOR {
		add(12, func() string { // the first train
			c := t.pick(t.companies(func(c *entity.Company) bool { return c.Floated && c.Trainless && c.Done }))
			if c == "" {
				return ""
			}
			return c + " trainless"
		})
	}
	add(3, func() string {
		if c := any(); c != "" {
			return c + " refinance" + t.exchangeChoices()
		}
		return ""
	})
	add(8, func() string {
		able := t.companies(func(c *entity.Company) bool { return c.Floated && !c.Receivership })
		a, b := t.pick(able), t.pick(able)
		if a == "" || a == b || t.st.Round != game.RoundOR && t.r.Intn(6) > 0 {
			return ""
		}
		cmd := fmt.Sprintf("merge %s + %s", a, b)
		if t.r.Intn(4) == 0 {
			cmd += " norun"
		}
		if t.r.Intn(3) > 0 {
			cmd += " by " + t.pick([]string{t.st.Companies[a].President, t.st.Companies[b].President})
		}
		return cmd + t.exchangeChoices()
	})
	add(1, func() string {
		if c := any(); c != "" {
			return "bankrupt " + c
		}
		return ""
	})
	if t.r.Intn(6) == 0 && t.st.RoundNumber > 2 {
		add(1, func() string { return "lner" })
	}
}

// exchangeChoices names holders who sell or redeem the odd share of a merger.
func (t *tableReader) exchangeChoices() string {
	switch t.r.Intn(6) {
	case 0:
		return " sell " + t.pick(t.players())
	case 1:
		return " redeem " + t.pick(t.players())
	}
	return ""
}

func (t *tableReader) nextPhase() string {
	phases := []string{"4H", "6H", "8H", "10H", "12H", "16H"}
	for i, p := range phases {
		if p == t.st.Phase && i+1 < len(phases) {
			return phases[i+1]
		}
	}
	return t.pick(phases)
}

func (t *tableReader) nextRound() string {
	if t.v.name == "18USA" {
		return "next " + t.pick([]string{"MA", "MA", "OR", "SR"})
	}
	return "next " + t.pick([]string{"OR", "SR", "SR"})
}

func (t *tableReader) presidentShares() int {
	if t.v.name == "1862" {
		return 3
	}
	return 2
}

func (t *tableReader) start() string {
	company := t.unstarted()
	if company == "" {
		return ""
	}
	player := t.player()
	cash := t.cashOf(player)
	var pars []int
	for _, par := range t.v.pars {
		if t.presidentShares()*par <= cash || t.r.Intn(12) == 0 {
			pars = append(pars, par)
		}
	}
	if len(pars) == 0 {
		return ""
	}
	par := pars[t.r.Intn(len(pars))]
	switch t.v.name {
	case "18USA":
		size := []int{2, 5, 5, 10}[t.r.Intn(4)]
		return fmt.Sprintf("%s par %d %d %s", company, par, size, player)
	case "1862":
		if t.r.Intn(2) == 0 {
			return fmt.Sprintf("%s par %d %s unchartered", company, par, player)
		}
		bid := 5 * t.r.Intn(8)
		if spare := cash - 3*par; bid > spare && t.r.Intn(6) > 0 {
			bid = max(0, spare) / 5 * 5
		}
		return fmt.Sprintf("%s par %d %s bid %d", company, par, player, bid)
	case "1846", "1830", "1889 Shikkoku":
		if t.r.Intn(3) == 0 { // the president's certificate is bought next
			return fmt.Sprintf("%s par %d", company, par)
		}
	}
	return fmt.Sprintf("%s par %d %s", company, par, player)
}

// buy buys from the company's own stock or from the open market.
func (t *tableReader) buy(fromCompany bool) string {
	source := game.PoolOwner
	var on []string
	for _, name := range t.companies(func(c *entity.Company) bool { return c.Par != 0 || c.Value != 0 }) {
		from := source
		if fromCompany {
			from = name
		}
		if t.held(from, name) > 0 {
			on = append(on, name)
		}
	}
	company := t.pick(on)
	if company == "" {
		return ""
	}
	buyer := t.player()
	most := 1
	if t.r.Intn(3) == 0 {
		most = 4
	}
	count, comp := t.few(most), t.st.Companies[company]
	twoShares := t.v.name == "18USA" && (comp.ShareSize == 2 || !comp.Floated)
	if twoShares && t.r.Intn(8) > 0 { // the president's certificate comes first
		if buyer, count = comp.President, 2; buyer == "" || !fromCompany {
			return ""
		}
	}
	if comp.MarketPos <= 3 && t.v.name == "18USA" && t.r.Intn(8) > 0 {
		return "" // for sale as a whole
	}
	for count > 1 && count*comp.Value > t.cashOf(buyer) && !twoShares {
		count--
	}
	if count*comp.Value > t.cashOf(buyer) && t.r.Intn(8) > 0 {
		return ""
	}
	cmd := fmt.Sprintf("%s buys %d %s", buyer, count, company)
	if t.v.name != "18USA" && fromCompany && comp.President == "" && t.r.Intn(8) > 0 {
		cmd = fmt.Sprintf("%s buys 2 %s", buyer, company)
	}
	if t.r.Intn(12) == 0 {
		cmd += fmt.Sprintf(" @%d", max(0, t.st.Companies[company].Value+t.r.Intn(21)-10))
		if t.r.Intn(4) == 0 {
			cmd = fmt.Sprintf("%s buys %d %s @0", buyer, count, company)
		}
	}
	if fromCompany {
		return cmd + " from " + company
	}
	if t.r.Intn(3) == 0 {
		cmd += " from " + t.pick([]string{"POOL", "BANK"})
	}
	return cmd
}

func (t *tableReader) sell() string {
	seller := t.player()
	company := t.holding(seller)
	if company == "" {
		return ""
	}
	comp := t.st.Companies[company]
	early := t.st.RoundNumber <= 1 && (t.v.name == "1830" || t.v.name == "1889 Shikkoku")
	early = early || t.v.name == "1849" && comp != nil && comp.OperatedTurns == 0
	if early && t.r.Intn(8) > 0 { // no sales yet
		return ""
	}
	most := t.held(seller, company)
	cmd := fmt.Sprintf("%s sells %d %s", seller, 1+t.r.Intn(max(1, most)), company)
	switch t.r.Intn(20) {
	case 0:
		if t.v.name == "1862" || t.r.Intn(4) == 0 {
			cmd += " flat"
		}
	case 1:
		cmd += fmt.Sprintf(" @%d", t.r.Intn(4)*(t.st.Companies[company].Value+10)/3)
	case 2:
		cmd += fmt.Sprintf(" @%d total", 10+t.r.Intn(300))
		if t.v.name == "1862" {
			cmd += " flat"
		}
	}
	return cmd
}

func (t *tableReader) buyPrivate() string {
	if len(t.v.privates) == 0 {
		return ""
	}
	id := t.freePrivate()
	if id == "" {
		return ""
	}
	who := t.player()
	if id == "SCE" && t.r.Intn(4) == 0 { // nobody wants it
		return who + " buy SCE 0"
	}
	kw := ""
	if t.sharedPrivate(id) {
		kw = "private "
	}
	switch t.r.Intn(7) {
	case 0:
		return "buy"
	case 1:
		return "buy " + kw + id + " " + who
	case 2:
		return who + " buy"
	case 3:
		cmd := fmt.Sprintf("%s buy %s%s %d", who, kw, id, 20+5*t.r.Intn(30))
		if t.r.Intn(2) == 0 {
			cmd += " by " + t.player()
		}
		return cmd
	case 4:
		return who + " buy " + kw + id + " by " + t.player()
	case 5:
		return fmt.Sprintf("buy %s%s %s by %s", kw, id, who, t.player())
	}
	return who + " buy " + kw + id
}

// playersPrivate: a player buys a private from another player, which only the
// 1830 rules allow.
func (t *tableReader) playersPrivate() string {
	if t.v.name != "1830" && t.r.Intn(6) > 0 {
		return ""
	}
	var owned []string
	for _, p := range t.st.Privates {
		if _, ok := t.st.Players[p.Owner]; ok && !p.Closed {
			owned = append(owned, privateName(p))
		}
	}
	id := t.pick(owned)
	if id == "" {
		return ""
	}
	kw := ""
	if t.sharedPrivate(id) {
		kw = "private "
	}
	return fmt.Sprintf("%s buy %s%s %d", t.player(), kw, id, 10*t.r.Intn(25))
}

// freeShare is a share that a private company brings: no money moves. It may
// come before the president's certificate.
func (t *tableReader) freeShare() string {
	c := t.pick(t.companies(func(c *entity.Company) bool { return c.Par != 0 && t.held(c.Name, c.Name) > 0 }))
	if c == "" {
		return ""
	}
	return fmt.Sprintf("%s buys %d %s @0 from %s", t.player(), t.few(2), c, c)
}

// companyTrade: a company trades shares, which 1830 and 1889 do not have.
func (t *tableReader) companyTrade() string {
	company := t.pick(t.companies(floated))
	if t.v.name != "1830" && t.v.name != "1889 Shikkoku" || company == "" {
		return ""
	}
	if t.r.Intn(2) == 0 {
		return company + " sells 1 " + company
	}
	of := t.pick(t.companies(floated))
	return fmt.Sprintf("%s buys 1 %s from %s", company, of, of)
}

// acquireRepay sometimes adds `repay N` to an acquisition.
func (t *tableReader) acquireRepay(comp *entity.Company) string {
	if comp.Loans <= 0 || t.r.Intn(3) != 0 {
		return ""
	}
	return fmt.Sprintf(" repay %d", t.r.Intn(comp.Loans+1))
}

// companyPrivate: a company buys a private from a player.
func (t *tableReader) companyPrivate() string {
	company := t.operating()
	if t.v.name == "1849" && (t.st.Phase == "4H" || t.st.Phase == "") && t.r.Intn(6) > 0 {
		return "" // allowed from phase 6H
	}
	var owned []*game.PrivateCompany
	for _, p := range t.st.Privates {
		if _, isPlayer := t.st.Players[p.Owner]; isPlayer && !p.Closed {
			owned = append(owned, p)
		}
	}
	if company == "" || len(owned) == 0 {
		return ""
	}
	p := owned[t.r.Intn(len(owned))]
	price := p.FaceValue/2 + t.r.Intn(p.FaceValue*3/2+1)
	if t.v.name == "1849" {
		price = p.FaceValue + t.r.Intn(p.FaceValue+1)
	}
	if price > t.cashOf(company) && t.r.Intn(6) > 0 {
		return ""
	}
	kw := ""
	if t.sharedPrivate(privateName(p)) {
		kw = "private "
	}
	return fmt.Sprintf("%s buy %s%s %d", company, kw, privateName(p), max(1, price))
}

func (t *tableReader) revenue() string {
	company := t.operating()
	if company == "" {
		return ""
	}
	amount := 10 * t.r.Intn(40)
	if t.r.Intn(10) == 0 {
		amount = t.r.Intn(300)
	}
	decision := t.pick([]string{"dividend", "dividend", "keep", "half"})
	if t.v.name == "1862" || t.v.name == "1849" || t.v.name == "1889 Shikkoku" || t.v.name == "1830" {
		decision = t.pick([]string{"dividend", "dividend", "keep"})
	}
	if t.r.Intn(4) == 0 { // a bad run
		amount, decision = 0, "keep"
	}
	return fmt.Sprintf("%s revenue %d %s", company, amount, decision)
}

func (t *tableReader) dividends() string {
	company := t.operating()
	if company == "" || t.cashOf(company) < 10 {
		return ""
	}
	verb := "dividends"
	halves := t.v.name == "1846" || t.v.name == "18USA"
	if t.r.Intn(3) == 0 && halves || t.r.Intn(20) == 0 {
		verb = "halfdividends"
	}
	return fmt.Sprintf("%s %s %d", company, verb, 10*(1+t.r.Intn(t.cashOf(company)/10)))
}

// merge18USA pairs two companies of the same size.
func (t *tableReader) merge18USA() string {
	size := []int{2, 5, 5}[t.r.Intn(3)]
	pair := t.companies(func(c *entity.Company) bool {
		return c.Floated && c.ShareSize == size && c.Status == "" && c.MarketPos > 3
	})
	if len(pair) < 2 {
		return ""
	}
	i := t.r.Intn(len(pair))
	j := (i + 1 + t.r.Intn(len(pair)-1)) % len(pair)
	cmd := fmt.Sprintf("merge %s + %s", pair[i], pair[j])
	if t.r.Intn(3) == 0 {
		pres := []string{t.st.Companies[pair[i]].President, t.st.Companies[pair[j]].President}
		if p := t.pick(pres); p != "" {
			cmd += " by " + p
		}
	}
	return cmd
}
