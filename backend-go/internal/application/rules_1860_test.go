package application_test

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// Rules of 1860. Section names are the headings of the rulebook, third edition;
// the plan is docs/1860-rules-plan.md. Every expected number is a literal from
// the rulebook or worked out next to it.

type island struct {
	*testutil.Context
	t *testing.T
}

// newIsland starts a three-player game; Alice, Bob and Carol have the same money.
func newIsland(t *testing.T, cash string) *island {
	t.Helper()
	g := &island{testutil.NewContext(t), t}
	g.do("variant 1860", "player ALICE "+cash, "player BOB "+cash, "player CAROL "+cash)
	return g
}

// auctioned plays the opening auction without a bid: Alice gets Ryde (130) and
// the C&N at 74 (148), Bob Cowes (90) and the IOW at 100 (200), Carol Yarmouth
// (50) and Brading (30).
func auctioned(t *testing.T, cash string) *island {
	t.Helper()
	g := newIsland(t, cash)
	g.do("buy RYDE ALICE", "buy COWES BOB", "buy YARMOUTH CAROL", "buy BRADING CAROL", "C&N par 74 ALICE", "IOW par 100 BOB")
	return g
}

func (g *island) do(commands ...string) {
	g.t.Helper()
	for _, cmd := range commands {
		if res := g.try(cmd); !res.Success {
			g.t.Fatalf("%q refused: %s", cmd, res.Message)
		}
	}
}

func (g *island) try(cmd string) *game.Result {
	g.t.Helper()
	parsed, err := game.ParseCommand(cmd)
	if err != nil || parsed == nil {
		g.t.Fatalf("%q does not parse", cmd)
	}
	return g.Service().Execute(parsed)
}

// no expects a refusal that says why and changes nothing.
func (g *island) no(cmd, why string) {
	g.t.Helper()
	before := snapshot(g.t, g.Service())
	res := g.try(cmd)
	if res.Success {
		g.t.Fatalf("%q accepted (%s), want a refusal with %q", cmd, res.Message, why)
	}
	if !strings.Contains(res.Message, why) {
		g.t.Errorf("%q refused with %q, want %q", cmd, res.Message, why)
	}
	if snapshot(g.t, g.Service()) != before {
		g.t.Errorf("%q was refused but changed the game", cmd)
	}
}

func (g *island) st() *game.State { return g.Service().GetState() }

func (g *island) cash(name string, want int) {
	g.t.Helper()
	got := 0
	if p := g.st().Players[name]; p != nil {
		got = p.Cash
	} else {
		got = g.st().Companies[name].Cash
	}
	if got != want {
		g.t.Errorf("%s has %d, want %d", name, got, want)
	}
}

func (g *island) price(company string, want int) {
	g.t.Helper()
	if got := g.st().Companies[company].Value; got != want {
		g.t.Errorf("%s is at %d, want %d", company, got, want)
	}
}

func (g *island) trains(company string, want ...string) {
	g.t.Helper()
	comp := g.st().Companies[company]
	if !slices.Equal(comp.Trains, want) {
		g.t.Errorf("%s has %v, want %v", company, comp.Trains, want)
	}
	if comp.Trainless != (len(want) == 0) {
		g.t.Errorf("%s: trainless is %v with %v", company, comp.Trainless, want)
	}
}

func equal1860(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func Test1860Setup(t *testing.T) {
	st := game.NewState("g", "1860")
	equal1860(t, "currency", string(st.Currency) != "" || st.Rules().Currency == "£", true)
	equal1860(t, "starting cash", st.Rules().Presets.StartingCash, map[int]int{2: 1000, 3: 670, 4: 500})
	equal1860(t, "company credits outside the bank", st.CompanyCredits, true)
	equal1860(t, "phase", st.Phase, "2")
	for players, limit := range map[int]int{2: 32, 3: 21, 4: 16} {
		equal1860(t, "certificate limit", st.Rules().Certs.LimitFor(players), limit)
	}
	market := game.Market1860()
	equal1860(t, "cells", len(market.Cells), 55)
	equal1860(t, "cell count constant", game.Market1860Size, 55)
	equal1860(t, "last cell", market.Cells[54].Value, 340)
	equal1860(t, "par prices", game.AllParPrices1860(), []int{54, 58, 62, 68, 74, 82, 90, 100})
	pars := map[string][]int{
		"C&N": {74, 82, 90, 100}, "IOW": {74, 82, 90, 100},
		"IWNJ": {62, 68, 74, 82}, "FYN": {62, 68, 74, 82},
		"NGSTL": {58, 62, 68}, "BHI&R": {58, 62, 68},
		"S&C": {54, 58, 62}, "VYSC": {54, 58, 62},
	}
	for name, want := range pars {
		info, ok := game.CompanyInfo1860(name)
		equal1860(t, name+" exists", ok, true)
		equal1860(t, name+" par", game.ParPrices1860(info, false), want)
	}
	shanklin, _ := game.CompanyInfo1860("S&C")
	equal1860(t, "par after a bankruptcy", game.ParPrices1860(shanklin, true), []int{40, 44, 47, 50, 52, 54, 56, 58, 60, 62})
}

// Private Companies and the Initial Auction.
func Test1860Auction(t *testing.T) {
	g := newIsland(t, "670")
	g.no("ALICE pass", "auction is not over")
	g.no("next OR", "auction is not over")
	g.no("IWNJ par 62 ALICE", "auction is not over")
	g.no("buy FISHBOURNE ALICE", "6+3")
	g.no("buy RYDE ALICE 133", "lowest bid is £5")
	g.no("buy RYDE ALICE 100", "costs £130")
	g.do("buy RYDE ALICE 155") // 130 and a bid of 25
	g.cash("ALICE", 515)
	equal1860(t, "next bidder", g.st().NextSRPlayer, "BOB")
	g.no("player DAN 500", "locked")
	g.no("buy RYDE BOB", "belongs to ALICE")
	g.no("C&N par 86 BOB", "par must be one of £74, £82, £90, £100")
	g.do("C&N par 74 BOB bid 15") // 148 and 15
	g.cash("BOB", 507)
	g.do("buy COWES CAROL", "buy YARMOUTH ALICE", "IOW par 100 CAROL")
	g.cash("CAROL", 380) // 670 - 90 - 200
	res := g.try("buy BRADING CAROL 45")
	equal1860(t, "last lot", res.Success, true)
	// Alice 465, Bob 507, Carol 335.
	equal1860(t, "priority deal", g.st().PriorityDeal, "BOB")
	equal1860(t, "auction over", g.st().AuctionOver, true)
}

// "Of those who have at least one private company, the player with the lowest
// total face value in private companies is given the priority deal card."
func Test1860AuctionTie(t *testing.T) {
	g := newIsland(t, "670")
	// Alice: 130 for Ryde and a bid of 98. Bob: 148 for the C&N and 80 for
	// Yarmouth. Carol: 90 + 30 and 108 more for the IOW cannot be: she pays 148
	// for the IOW and 80 for Brading. All three have 670 - 228 = 442, and
	// Cowes goes for 90 to each in turn: only Alice, Bob and Carol's privates
	// count for the tie.
	g.do("buy RYDE ALICE 228", "C&N par 74 BOB", "buy YARMOUTH BOB 80", "IOW par 74 CAROL", "buy BRADING CAROL 80", "buy COWES ALICE")
	// Alice 352, Bob 442, Carol 442. Bob holds 50, Carol 30.
	g.cash("BOB", 442)
	g.cash("CAROL", 442)
	equal1860(t, "priority deal", g.st().PriorityDeal, "CAROL")
}

// "If the player has insufficient funds to pay for a certificate, then he pays
// what he can out of hand for the cheapest available certificate."
func Test1860AuctionWithoutMoney(t *testing.T) {
	g := newIsland(t, "500")
	g.do("buy RYDE ALICE 480")
	g.no("buy COWES ALICE 20", "costs £90") // Brading is cheaper
	g.do("buy BRADING ALICE 20", "buy YARMOUTH BOB", "buy COWES BOB", "C&N par 74 CAROL bid 250")
	g.cash("CAROL", 102)
	g.do("IOW par 74 CAROL") // only a director's certificate is left: all of 102
	g.cash("CAROL", 0)
	g.price("IOW", 74)
}

// Exchanging Private Companies, and the reserved certificate.
func Test1860Exchange(t *testing.T) {
	g := auctioned(t, "3000")
	// Money: Alice 3000-130-148 = 2722, Bob 3000-90-200 = 2710, Carol 2920.
	equal1860(t, "priority deal", g.st().PriorityDeal, "CAROL")
	g.no("CAROL exchange YARMOUTH", "no par price")
	g.no("BOB exchange RYDE", "does not own")
	g.do("ALICE exchange RYDE")
	equal1860(t, "an exchange is no action", g.st().NextSRPlayer, "CAROL")
	equal1860(t, "Alice's IOW", g.st().GetSharesHeld("ALICE", "IOW"), 1)
	equal1860(t, "Alice's income", g.st().Players["ALICE"].Income, 0)
	g.no("ALICE sells RYDE", "closed")
	// The C&N has 8 unsold shares, one of them kept for the owner of Cowes.
	for i := 0; i < 7; i++ {
		g.do("CAROL buys 1 C&N")
	}
	g.no("CAROL buys 1 C&N", "reserved")
	equal1860(t, "director with 7 of 10", g.st().Companies["C&N"].President, "CAROL")
	equal1860(t, "layer 2 waits for the reserved share", g.st().OpenLayer, 1)
	g.do("BOB exchange COWES")
	equal1860(t, "sold out: layer 2 opens at once", g.st().OpenLayer, 2)
	g.do("IWNJ par 82 ALICE")
	g.no("BHI&R par 62 ALICE", "layer 3")
}

// Selling Private Companies.
func Test1860SellPrivate(t *testing.T) {
	g := auctioned(t, "1000") // Alice 722, Bob 710, Carol 920
	g.no("ALICE sells RYDE", "first stock round")
	g.do("next OR")
	g.cash("ALICE", 752) // 30 from Ryde
	g.cash("BOB", 730)
	g.cash("CAROL", 935)
	g.do("next SR", "ALICE sells RYDE")
	g.cash("ALICE", 852) // 130 - 30
	g.no("BOB buys 1 RYDE", "")
	g.no("buy RYDE BOB 100", "sells RYDE for £130")
	g.do("buy RYDE BOB")
	g.cash("BOB", 600)
	equal1860(t, "Bob's income", g.st().Players["BOB"].Income, 50)
}

// Buying and Selling Shares, Flotation and Capitalisation.
func Test1860BuyAndFloat(t *testing.T) {
	g := auctioned(t, "3000")
	g.no("ALICE buys 2 C&N", "one certificate")
	g.no("ALICE buys 1 IWNJ", "director's certificate")
	g.no("IWNJ par 82 ALICE", "layer 2")
	g.do("ALICE buys 1 C&N", "BOB buys 1 C&N")
	equal1860(t, "4 of 10", g.st().Companies["C&N"].Floated, false)
	// Selling before the float: half price without a train, no price change,
	// and pool shares do not count for the float.
	g.do("BOB sells 1 C&N")
	g.cash("BOB", 2710-74+37)
	g.price("C&N", 74)
	g.no("BOB buys 1 C&N", "until the next one")
	g.do("CAROL buys 1 C&N from IPO")
	equal1860(t, "4 with players, 1 in the pool", g.st().Companies["C&N"].Floated, false)
	g.do("CAROL buys 1 C&N from POOL")
	equal1860(t, "floats", g.st().Companies["C&N"].Floated, true)
	g.cash("C&N", 740)
	equal1860(t, "priority deal", g.st().PriorityDeal, "ALICE")
	g.no("C&N revenue 100 keep", "operating round")
}

// openCN starts the C&N at 100 with six shares of Alice and two of Bob, and
// plays to OR 1.1 with 1000 credits in the treasury.
func openCN(t *testing.T) *island {
	t.Helper()
	g := newIsland(t, "5000")
	g.do("banksize 90000", "buy RYDE CAROL", "buy COWES CAROL", "buy YARMOUTH CAROL", "buy BRADING CAROL", "C&N par 100 ALICE", "IOW par 74 CAROL")
	g.do("ALICE buys 1 C&N", "BOB buys 1 C&N", "ALICE buys 1 C&N", "BOB buys 1 C&N", "ALICE buys 1 C&N", "ALICE buys 1 C&N", "next OR")
	g.cash("C&N", 1000)
	g.cash("ALICE", 4400) // 5000 - 200 - 400
	g.cash("BOB", 4800)
	return g
}

// Buying Trains and Dividends and the Share Price.
func Test1860OperatingTurn(t *testing.T) {
	g := openCN(t)
	g.no("C&N revenue 100 dividend", "no train")
	g.no("C&N train 3+2", "next: 2+1 for £250")
	g.no("C&N done", "must buy one")
	g.do("C&N train 2+1") // no run first: one space left, 100 -> 90
	g.price("C&N", 90)
	g.cash("C&N", 750)
	g.trains("C&N", "2+1")
	g.no("C&N revenue 100 keep", "already")
	g.do("C&N train 2+1", "C&N done")
	g.cash("C&N", 500)
	g.no("C&N train 2+1", "finished")
	g.do("next SR", "next OR")
	g.no("C&N revenue 85 dividend", "multiples")
	g.no("C&N revenue 100 half", "Unknown revenue decision")
	// 180 is twice 90: two spaces, 90 -> 100 -> 110. The four unsold shares
	// earn nothing.
	g.do("C&N revenue 180 dividend subsidy 20")
	g.price("C&N", 110)
	g.cash("C&N", 520)
	g.cash("ALICE", 4508)
	g.cash("BOB", 4836)
}

// An extra next OR beyond the phase's set warns, naming the set size, instead
// of passing as if the table had planned it.
func Test1860ExtraOperatingRoundWarns(t *testing.T) {
	g := openCN(t)
	res := g.try("next OR") // phase 2 has one operating round per set
	text := strings.Join(res.Effects, " | ")
	if !strings.Contains(text, "the set has 1 operating rounds") {
		t.Errorf("an extra OR should warn of the set size: %q", text)
	}
	if strings.Contains(text, "2 of 2") {
		t.Errorf("an extra OR must not look planned: %q", text)
	}
	res = g.try("next OR")
	if !res.Success {
		t.Fatalf("an extra OR is accepted: %s", res.Message)
	}
}

func Test1860DividendMoves(t *testing.T) {
	for _, tc := range []struct {
		command string
		price   int // from 100: neighbours one space away are 90 and 110
	}{
		{"C&N revenue 100 keep", 90},
		{"C&N revenue 0 dividend", 90},
		{"C&N revenue 90 dividend", 100},
		{"C&N revenue 100 dividend", 110},
		{"C&N revenue 200 dividend", 122},
		{"C&N revenue 300 dividend", 134},
		{"C&N revenue 400 dividend", 150},
		{"C&N revenue 900 dividend", 150},
	} {
		g := openCN(t)
		g.do("C&N train 2+1", "C&N value 100", "next SR", "next OR", tc.command)
		if got := g.st().Companies["C&N"].Value; got != tc.price {
			t.Errorf("%s: 100 -> %d, want %d", tc.command, got, tc.price)
		}
	}
}

// Share Price Movement: "if Bill sells three shares that are worth £182, the
// share price drops two places (instead of three), to £166".
func Test1860SalesMovePrices(t *testing.T) {
	for _, tc := range []struct{ from, count, to int }{
		{182, 3, 166}, {182, 1, 182}, {150, 1, 142}, {40, 1, 36}, {36, 1, 36}, {36, 2, 31}, {100, 3, 86},
	} {
		g := openCN(t)
		g.do("C&N train 2+1", "C&N value 200", "next SR")
		g.do("C&N value "+strconv.Itoa(tc.from), "ALICE sells "+strconv.Itoa(tc.count)+" C&N")
		g.price("C&N", tc.to)
		g.cash("ALICE", 4400+tc.from*tc.count)
		if tc.count == 1 {
			g.no("ALICE sells 1 C&N", "already sold")
		}
	}
	// A company that has not operated keeps its price; one without a train
	// sells at half, rounded down for each share: 95 -> 47.
	g := openCN(t)
	g.do("next SR", "ALICE sells 2 C&N")
	g.price("C&N", 100)
	g.cash("ALICE", 4500)
	g.do("next OR", "C&N revenue 0 keep", "C&N value 95", "next SR", "ALICE sells 2 C&N")
	g.cash("ALICE", 4594)
}

// Trains between companies.
func Test1860TrainTrade(t *testing.T) {
	g := newIsland(t, "9000")
	g.do("banksize 90000", "buy RYDE CAROL", "buy COWES CAROL", "buy YARMOUTH CAROL", "buy BRADING CAROL", "C&N par 100 ALICE", "IOW par 90 BOB",
		"ALICE buys 1 C&N", "ALICE buys 1 C&N", "ALICE buys 1 C&N", "BOB buys 1 IOW", "BOB buys 1 IOW", "BOB buys 1 IOW", "next OR")
	equal1860(t, "order", g.st().ORQueue, []string{"C&N", "IOW"})
	g.do("C&N train 2+1", "C&N train 2+1", "C&N done")
	g.no("IOW train 2+1 15 from C&N", "multiple of £10")
	g.no("IOW train 3+2 100 from C&N", "has no 3+2")
	g.do("IOW train 2+1 10 from C&N")
	g.cash("C&N", 510)
	g.cash("IOW", 890)
	g.no("IOW train 2+1 10 from C&N", "only train")
	g.trains("C&N", "2+1")
}

// Phases: the first train of a type rusts, lowers the limit and so on.
func Test1860Phases(t *testing.T) {
	g := newIsland(t, "9000")
	g.do("banksize 90000", "buy RYDE CAROL", "buy COWES CAROL", "buy YARMOUTH CAROL", "buy BRADING CAROL", "C&N par 100 ALICE", "IOW par 90 BOB",
		"ALICE buys 1 C&N", "ALICE buys 1 C&N", "ALICE buys 1 C&N", "BOB buys 1 IOW", "BOB buys 1 IOW", "BOB buys 1 IOW", "next OR",
		"C&N cash +9000", "IOW cash +9000")
	equal1860(t, "one round in phase 2", g.st().ORsInSet, 1)
	g.do("C&N train 2+1", "C&N train 2+1", "C&N train 2+1", "C&N train 2+1")
	g.no("C&N train 2+1", "limit is 4")
	g.do("IOW train 2+1", "IOW train 3+2")
	equal1860(t, "phase", g.st().Phase, "3")
	equal1860(t, "the set keeps one round", g.st().ORsInSet, 1)
	g.do("IOW train 3+2", "IOW train 3+2")
	g.no("IOW train 3+2", "limit is 4")
	g.do("next SR", "next OR")
	equal1860(t, "two rounds now", g.st().ORsInSet, 2)
	g.no("C&N train 2+1 10 from IOW", "limit is 4")
}

// rich starts the C&N (Alice, par 100, 6 shares) and the IOW (Bob, par 90, 5
// shares) in OR 1.1 with 9000 extra credits each and a bank that lasts. Carol
// owns the four private companies.
func rich(t *testing.T, options ...string) *island {
	t.Helper()
	g := newIsland(t, "9000")
	for _, name := range options {
		g.do("option " + name + " on")
	}
	g.do("banksize 900000", "buy RYDE CAROL", "buy COWES CAROL", "buy YARMOUTH CAROL", "buy BRADING CAROL", "C&N par 100 ALICE", "IOW par 90 BOB",
		"ALICE buys 1 C&N", "ALICE buys 1 C&N", "ALICE buys 1 C&N", "ALICE buys 1 C&N", "BOB buys 1 IOW", "BOB buys 1 IOW", "BOB buys 1 IOW", "next OR",
		"C&N cash +9000", "IOW cash +9000")
	return g
}

// layerTwo lets Carol start the FYN and the IWNJ in a stock round and gives both
// 9000 extra credits in the next operating round.
func (g *island) layerTwo() {
	g.t.Helper()
	g.do("next SR", "FYN par 82 CAROL", "CAROL buys 1 FYN", "CAROL buys 1 FYN", "CAROL exchange YARMOUTH",
		"IWNJ par 82 CAROL", "CAROL buys 1 IWNJ", "CAROL buys 1 IWNJ", "CAROL buys 1 IWNJ", "next OR",
		"FYN cash +9000", "IWNJ cash +9000")
}

// Buying Trains: "Excess trains must be returned to the bank at the start of
// the owning company's next operating turn." A company finishes its turn with
// the excess and returns one when its next turn starts.
func Test1860ExcessTrainsWaitForTheNextTurn(t *testing.T) {
	g := rich(t, "anyorder")
	g.do("IOW train 2+1", "IOW train 2+1", "IOW train 2+1", "IOW train 2+1")
	g.do("next SR", "FYN par 82 CAROL", "CAROL buys 1 FYN", "CAROL buys 1 FYN", "CAROL buys 1 FYN",
		"next OR", "FYN cash +9000")
	g.do("FYN train 2+1")
	g.do("C&N train 3+2", "C&N train 3+2", "C&N train 3+2")
	equal1860(t, "phase", g.st().Phase, "3")
	g.trains("C&N", "3+2", "3+2", "3+2")
	g.do("FYN train 3+2")
	g.do("next SR", "next OR")
	g.do("C&N revenue 100 dividend")
	g.do("C&N train 4+2") // phase 4: limit 3, the 2+1 trains rust
	equal1860(t, "phase", g.st().Phase, "4")
	g.trains("C&N", "3+2", "3+2", "3+2", "4+2")
	g.no("C&N discard 3+2", "next operating turn")
	g.do("C&N done")
	g.trains("C&N", "3+2", "3+2", "3+2", "4+2")
	g.no("C&N discard 3+2", "finished")
	equal1860(t, "no train returned yet", len(g.st().BankTrains), 0)
	g.do("next OR")
	g.no("C&N revenue 100 keep", "returns 1 first")
	g.do("C&N discard 3+2")
	g.trains("C&N", "3+2", "3+2", "4+2")
	equal1860(t, "the returned train is in the bank", g.st().BankTrains, []string{"3+2"})
}

// Every phase: rust, the train limit, returned trains, Fishbourne, the
// certificate limit and the Southern Railway.
func Test1860AllPhases(t *testing.T) {
	g := rich(t)
	g.do("C&N train 2+1", "C&N train 2+1", "C&N train 2+1", "IOW train 2+1", "IOW train 2+1", "C&N train 3+2")
	equal1860(t, "phase", g.st().Phase, "3")
	equal1860(t, "this set keeps one round", g.st().ORsInSet, 1)
	g.do("IOW train 3+2", "IOW train 3+2")
	g.no("C&N train 3+2", "limit is 4")
	g.no("C&N discard 2+1", "not over the train limit")
	g.layerTwo()
	equal1860(t, "two rounds from the next set on", g.st().ORsInSet, 2)
	g.cash("FYN", 9820)
	g.do("FYN train 3+2", "FYN train 4+2")
	equal1860(t, "phase", g.st().Phase, "4")
	g.trains("C&N", "3+2") // the 2+1 trains rust
	g.trains("IOW", "3+2", "3+2")
	g.do("FYN train 4+2")
	g.no("FYN train 4+2", "limit is 3")
	g.do("IWNJ train 4+2", "IWNJ train 5+3", "IWNJ train 5+3")
	equal1860(t, "phase", g.st().Phase, "5")
	g.no("buy FISHBOURNE CAROL", "stock round")
	g.do("C&N train 6+3") // the 3+2 trains rust, limit 2
	g.trains("C&N", "6+3")
	g.trains("IOW")
	g.trains("FYN", "4+2", "4+2")
	g.do("IWNJ done") // it keeps the excess until the start of its next turn
	g.do("next OR")   // FYN ran nothing and did not type done
	g.no("IWNJ revenue 100 keep", "returns 1 first")
	g.no("IWNJ discard 6+3", "no train 6+3")
	g.do("IWNJ discard 4+2")
	equal1860(t, "back in the bank", g.st().BankTrains, []string{"4+2"})
	g.no("IOW train 7+4", "next: 6+3")
	before := g.st().Companies["IOW"].Cash
	g.do("IOW train 4+2") // at its face value
	g.cash("IOW", before-350)
	equal1860(t, "sold again", len(g.st().BankTrains), 0)
	g.do("C&N train 6+3", "IOW train 7+4") // the 4+2 trains rust
	g.trains("IOW", "7+4")
	g.trains("FYN")
	equal1860(t, "limit in phase 7", g.st().CertLimit, 21)
	g.do("IOW train 8+4")
	g.trains("IWNJ")
	equal1860(t, "no certificate limit", g.st().CertLimit, 0)
	g.do("FYN train 9+5", "IWNJ train 9+5")
	equal1860(t, "phase", g.st().Phase, "9")
	equal1860(t, "Southern Railway", g.st().SouthernRound, 2)
	equal1860(t, "bases may still be built", g.st().TracksClosed1860(), false)
	g.do("C&N done", "IOW done", "FYN done", "IWNJ done")
	// Everybody has a train at the end of this round: British Rail at once.
	res := g.try("next SR")
	equal1860(t, "nationalised", g.st().Nationalised, true)
	equal1860(t, "no stock round follows: "+res.Message, g.st().Round, game.RoundOR)
}

// "When the Fishbourne Company is bought, all the other Private companies
// immediately close", and then the reserved shares are for sale.
func Test1860Fishbourne(t *testing.T) {
	g := rich(t, "notrainlimit")
	g.do("next SR")
	g.no("buy FISHBOURNE ALICE", "first 6+3")
	g.do("next OR")
	for _, train := range []string{"2+1", "2+1", "2+1", "2+1", "2+1", "3+2", "3+2", "3+2", "3+2", "4+2", "4+2", "4+2", "5+3", "5+3", "6+3"} {
		g.do("C&N train " + train)
	}
	g.do("next SR", "BOB buys 1 IOW", "BOB buys 1 IOW", "BOB buys 1 IOW", "BOB buys 1 IOW")
	g.no("BOB buys 1 IOW", "reserved")
	cash := g.st().Players["ALICE"].Cash
	g.do("buy FISHBOURNE ALICE")
	g.cash("ALICE", cash-200)
	equal1860(t, "the purchase is Alice's turn", g.st().NextSRPlayer, "BOB")
	equal1860(t, "Alice's income", g.st().Players["ALICE"].Income, 25)
	equal1860(t, "Carol's income", g.st().Players["CAROL"].Income, 0)
	g.no("CAROL exchange RYDE", "closed")
	g.do("BOB buys 1 IOW")
	equal1860(t, "all ten shares", g.st().GetSharesHeld("BOB", "IOW"), 10)
}

// Insolvency.
func Test1860Insolvency(t *testing.T) {
	g := openCN(t)
	g.do("C&N cash -960", "C&N done") // 40 left, no run: 100 -> 90
	g.price("C&N", 90)
	equal1860(t, "insolvent", g.st().Companies["C&N"].Insolvent, true)
	g.do("next SR", "next OR")
	// A 2+1 leased: 40 + 20 x 2 at the most; only the first number counts.
	g.no("C&N revenue 100 keep", "£80 to £80")
	g.no("C&N revenue 80 dividend", "keeps its revenue")
	g.no("C&N revenue 80 keep subsidy 10", "no subsidy")
	g.do("C&N revenue 80 keep", "C&N done")
	g.cash("C&N", 120)
	g.price("C&N", 82)
	g.do("next SR", "next OR", "C&N cash +50", "C&N revenue 80 keep") // exactly 250
	g.no("C&N done", "must buy one")
	g.do("next OR")
	g.no("C&N revenue 80 keep", "buys one instead of leasing") // 250 at the start of its turn
	g.do("C&N train 2+1", "C&N done")
	equal1860(t, "solvent", g.st().Companies["C&N"].Insolvent, false)
	g.cash("C&N", 0)

	// "Companies which do not have a valid route available can not be declared
	// insolvent."
	g = openCN(t)
	g.do("C&N cash -960", "C&N done noroute")
	equal1860(t, "no route", g.st().Companies["C&N"].Insolvent, false)
}

// "In this way the maximum leasing revenue for a 5 train is 140, and for a 9
// train it is 220."
func Test1860LeaseMaximum(t *testing.T) {
	for _, tc := range []struct {
		sold int // types sold out
		most int
	}{{3, 140}, {7, 220}} {
		g := openCN(t)
		g.do("C&N cash -960", "C&N done", "next SR", "next OR")
		g.st().TrainsSold = map[string]int{}
		for _, train := range game.Trains1860[:tc.sold] {
			g.st().TrainsSold[train.Name] = train.Count
		}
		g.no("C&N revenue "+strconv.Itoa(tc.most+20)+" keep", "to £"+strconv.Itoa(tc.most))
		g.do("C&N revenue " + strconv.Itoa(tc.most) + " keep")
		g.cash("C&N", 40+tc.most)
	}
}

// Companies in Receivership.
func Test1860Receivership(t *testing.T) {
	g := auctioned(t, "3000")
	g.do("CAROL buys 1 C&N", "ALICE buys 1 C&N", "BOB buys 1 C&N") // Alice 3: floats
	g.no("ALICE sells 4 C&N", "has 3")
	g.do("next OR", "C&N cash -700", "next SR")
	g.do("ALICE sells 2 C&N") // not operated: the price stays
	g.price("C&N", 74)
	equal1860(t, "director", g.st().Companies["C&N"].President, "")
	equal1860(t, "receivership", g.st().Companies["C&N"].Receivership, true)
	g.no("BOB buys 1 C&N from POOL", "not for sale")
	g.do("next OR")
	// No train at the start of its turn: it leases at once.
	g.no("C&N revenue 80 dividend", "receivership")
	g.do("C&N revenue 80 keep", "C&N done")
	g.cash("C&N", 120)
	g.price("C&N", 68)
	g.do("next SR", "BOB buys 1 C&N")
	equal1860(t, "the second share takes the certificate", g.st().Companies["C&N"].President, "BOB")
	equal1860(t, "receivership over", g.st().Companies["C&N"].Receivership, false)
	equal1860(t, "pool", g.st().GetPoolShares("C&N"), 2)
}

// "A player with the director's certificate may sell one of the shares it
// represents to the bank by exchanging it for a single share in the bank pool."
func Test1860HalfDirectorCertificate(t *testing.T) {
	g := auctioned(t, "3000")
	g.no("ALICE sells 1 C&N", "only for a single share in the pool")
	g.do("CAROL buys 1 C&N", "CAROL sells 1 C&N", "ALICE sells 1 C&N")
	equal1860(t, "Alice keeps one share", g.st().GetSharesHeld("ALICE", "C&N"), 1)
	equal1860(t, "receivership", g.st().Companies["C&N"].Receivership, true)

	// With another holder of two shares the certificate changes hands.
	g = auctioned(t, "3000")
	g.do("CAROL buys 1 C&N", "CAROL buys 1 C&N", "ALICE sells 1 C&N")
	equal1860(t, "director", g.st().Companies["C&N"].President, "CAROL")
}

// A tie after a sale goes to the closest player clockwise from the old director.
func Test1860DirectorTie(t *testing.T) {
	g := auctioned(t, "3000")
	g.do("CAROL buys 1 IOW", "CAROL buys 1 IOW", "ALICE buys 1 IOW", "ALICE buys 1 IOW", "BOB buys 1 IOW")
	equal1860(t, "a tie changes nothing", g.st().Companies["IOW"].President, "BOB")
	g.do("BOB sells 3 IOW") // 2 for Alice and for Carol; Carol sits left of Bob
	equal1860(t, "director", g.st().Companies["IOW"].President, "CAROL")
}

// Bankrupt Companies, in an operating round.
func Test1860BankruptInOperatingRound(t *testing.T) {
	g := openCN(t)
	g.do("C&N train 2+1", "C&N value 14", "next SR", "next OR")
	g.do("C&N revenue 90 keep") // "if the share price is 7 or 14 ... and no dividend is paid"
	cn := g.st().Companies["C&N"]
	equal1860(t, "status", cn.Status, game.CompanyStatusBankrupt)
	g.cash("C&N", 840) // 1000 - 250 + 90
	g.trains("C&N", "2+1")
	equal1860(t, "shares in the offering", g.st().GetSharesHeld("C&N", "C&N"), 10)
	// Alice and Bob have no share left, Carol the IOW certificate. The deal was
	// Bob's (Alice bought last): counting starts with its holder.
	equal1860(t, "priority deal", g.st().PriorityDeal, "BOB")
	equal1860(t, "the set goes on", g.st().Round, game.RoundOR)
	g.no("C&N train 2+1", "bankrupt")
	g.do("next SR")
	equal1860(t, "priority deal", g.st().NextSRPlayer, "BOB")
	g.no("CAROL exchange COWES", "no par price")
	g.no("C&N par 36 BOB", "must be one of £40")
	g.no("C&N par 105 BOB", "must be one of £40")
	g.do("C&N par 40 BOB")
	g.no("CAROL exchange COWES", "bankrupt")
	g.do("BOB buys 1 C&N", "BOB buys 1 C&N", "BOB buys 1 C&N")
	equal1860(t, "floats again", g.st().Companies["C&N"].Floated, true)
	g.cash("C&N", 1240) // 840 and 10 x 40
	// "treat the company as though it has already operated": a sale moves it.
	g.do("BOB sells 1 C&N")
	g.price("C&N", 36)
}

// Bankrupt Companies: "the closest player to the current position of the
// priority deal, counting clockwise, and starting from the player holding it."
// The card moves at the end of each stock round.
func Test1860BankruptInOperatingRoundCountsFromCurrentDeal(t *testing.T) {
	g := auctioned(t, "3000")
	g.do("ALICE buys 1 C&N", "ALICE buys 1 C&N", "ALICE buys 1 C&N", "BOB buys 1 C&N", "next OR", "next SR")
	equal1860(t, "Carol starts SR 2", g.st().NextSRPlayer, "CAROL")
	equal1860(t, "Carol holds the card in SR 2", g.st().DealCard, "CAROL")
	g.do("CAROL buys 1 IOW from IPO", "ALICE pass", "BOB pass", "CAROL sells 1 IOW",
		"ALICE pass", "BOB pass", "CAROL pass", "next OR",
		"C&N value 14", "C&N revenue 0 keep")
	equal1860(t, "status", g.st().Companies["C&N"].Status, game.CompanyStatusBankrupt)
	equal1860(t, "Alice's shares", g.st().GetSharesHeld("ALICE", "C&N")+g.st().GetSharesHeld("ALICE", "IOW"), 0)
	equal1860(t, "Carol's shares", g.st().GetSharesHeld("CAROL", "C&N")+g.st().GetSharesHeld("CAROL", "IOW"), 0)
	equal1860(t, "the card is left of Carol", g.st().DealCard, "ALICE")
	equal1860(t, "priority deal", g.st().PriorityDeal, "ALICE")
}

// Bankruptcy in a stock round ends it: a new one starts at once.
func Test1860BankruptInStockRound(t *testing.T) {
	g := openCN(t)
	g.do("C&N train 2+1", "next SR", "C&N value 20", "BOB buys 1 C&N", "ALICE sells 3 C&N") // the first does not count
	g.price("C&N", 7)
	g.do("undo", "ALICE sells 4 C&N")
	equal1860(t, "status", g.st().Companies["C&N"].Status, game.CompanyStatusBankrupt)
	equal1860(t, "a new stock round", g.st().RoundNumber, 3)
	equal1860(t, "round", g.st().Round, game.RoundSR)
	// Shares: Alice 0, Bob 0, Carol 2. Carol, left of Bob, had the deal; the
	// bankruptcy counts from the holder at the start of the round, Bob.
	equal1860(t, "priority deal", g.st().PriorityDeal, "BOB")
	g.do("C&N par 54 ALICE") // she may buy what she sold just before
}

// late has the C&N buy every train up to the first 9+5 in OR 1.1.
func late(t *testing.T) *island {
	t.Helper()
	g := rich(t, "notrainlimit")
	for _, train := range game.Trains1860 {
		for i := 0; i < max(1, train.Count); i++ {
			g.do("C&N train " + train.Name)
		}
	}
	g.cash("C&N", 2600) // 10000 - 6600 - 800
	g.trains("C&N", "6+3", "6+3", "7+4", "8+4", "9+5")
	return g
}

// Formation of the Southern Railway.
func Test1860Southern(t *testing.T) {
	g := late(t)
	g.do("IOW cash -9900", "IOW done")
	g.do("next SR") // the IOW has a director and no train
	equal1860(t, "nationalised", g.st().Nationalised, false)
	price := g.st().Companies["C&N"].Value
	g.do("ALICE sells 2 C&N") // after the first 8+4 sales move nothing
	g.price("C&N", price)
	g.do("next OR")
	g.no("C&N revenue 100 keep subsidy 10", "Halts no longer count")
	g.do("IOW cash +800", "IOW train 9+5", "next OR")
	equal1860(t, "nationalised at the end of the round", g.st().Nationalised, true)
	g.no("next SR", "no more stock rounds")
	g.no("C&N revenue 100 keep", "paid out")
	g.no("IOW train 7+4 100 from C&N", "only bought from the bank")
}

// Nationalisation: "the two companies still in the game, which paid the lowest
// dividends, cease to operate", with every company that paid as little.
func Test1860Closures(t *testing.T) {
	for _, tc := range []struct {
		pays [4]int // C&N, IOW, FYN, IWNJ
		left []string
	}{
		{[4]int{400, 300, 200, 100}, []string{"C&N", "IOW"}},
		{[4]int{400, 200, 200, 100}, []string{"C&N"}},
		{[4]int{400, 100, 100, 100}, []string{"C&N"}},
		{[4]int{100, 400, 300, 100}, []string{"IOW", "FYN"}},
	} {
		g := late(t)
		g.do("IOW cash -9900")
		g.layerTwo()
		g.do("IOW cash +800", "IOW train 9+5", "FYN train 9+5", "IWNJ train 9+5", "next OR")
		equal1860(t, "nationalised", g.st().Nationalised, true)
		prices := map[string]int{}
		for i, name := range []string{"C&N", "IOW", "FYN", "IWNJ"} {
			g.do(name+" revenue "+strconv.Itoa(tc.pays[i])+" dividend", name+" done")
			prices[name] = g.st().Companies[name].Value
		}
		g.do("next OR")
		left := slices.Clone(g.st().ORQueue)
		slices.Sort(left)
		slices.Sort(tc.left)
		equal1860(t, "still running", left, tc.left)
		for name, price := range prices {
			g.price(name, price) // "Their share prices remain unchanged"
		}
		for _, name := range tc.left {
			g.do(name + " revenue 100 dividend")
		}
		g.do("next OR")
		equal1860(t, "over after the last run", g.st().GameOver, true)
	}
}

// The End of the Game: 340.
func Test1860TopOfTheMarket(t *testing.T) {
	g := openCN(t)
	g.do("C&N train 2+1", "next SR", "next OR", "C&N value 320")
	res := g.try("C&N revenue 330 dividend") // one space: 320 -> 340
	g.price("C&N", 340)
	equal1860(t, "announced", strings.Contains(strings.Join(res.Effects, "|"), "£340"), true)
	equal1860(t, "this round is finished", g.st().GameOver, false)
	g.do("next OR")
	equal1860(t, "over", g.st().GameOver, true)
	// Alice: 4400 + 6 x 33 + 6 x 340. Bob: 4800 + 2 x 33 + 2 x 340. Carol: 5000
	// - 300 - 148 + 2 x 65 income (30+20+10+5), the IOW at half of 74, and her
	// private companies at 300.
	equal1860(t, "scores", g.st().FinalScores, map[string]int{
		"ALICE": 4400 + 198 + 2040, "BOB": 4800 + 66 + 680, "CAROL": 4552 + 130 + 74 + 300,
	})
}

// "If the bank runs out of money during a SR, the game ends at the end of the
// next operating round."
func Test1860BankEmptyInStockRound(t *testing.T) {
	g := auctioned(t, "3000")
	g.do("banksize 8000")
	equal1860(t, "broken", g.st().BankBroken, true)
	g.do("next OR")
	equal1860(t, "one more round", g.st().GameOver, false)
	g.do("next SR")
	equal1860(t, "over", g.st().GameOver, true)

	// Company credits are not the bank's money.
	g = openCN(t)
	left := g.st().GetBankRemaining()
	g.do("C&N cash +5000")
	equal1860(t, "bank", g.st().GetBankRemaining(), left)
}

// Certificate Limit: at the limit nothing may be bought.
func Test1860CertificateLimit(t *testing.T) {
	g := newIsland(t, "9000")
	g.do("banksize 90000", "buy RYDE ALICE", "buy COWES BOB", "buy YARMOUTH ALICE", "buy BRADING ALICE", "C&N par 74 ALICE", "IOW par 74 ALICE")
	for i := 0; i < 7; i++ {
		g.do("ALICE buys 1 C&N", "ALICE buys 1 IOW")
	}
	g.do("BOB exchange COWES", "ALICE exchange RYDE")
	// 2 private companies, 8 certificates of the C&N, 9 of the IOW: 19.
	equal1860(t, "certificates", g.st().GetCertCount("ALICE"), 19)
	g.do("IWNJ par 62 ALICE", "ALICE buys 1 IWNJ")
	g.no("ALICE buys 1 IWNJ", "the limit is 21")
	g.no("FYN par 62 ALICE", "the limit is 21")
}

// The variant rules at the end of the rulebook.
func Test1860Options(t *testing.T) {
	g := newIsland(t, "3000")
	g.do("option fullvalue on", "buy RYDE ALICE")
	g.no("option fullvalue off", "before the auction")

	// Unoperated companies sell at the full price: 74 and not 37.
	g = newIsland(t, "3000")
	g.do("option fullvalue on", "buy RYDE ALICE", "buy COWES BOB", "buy YARMOUTH CAROL", "buy BRADING CAROL", "C&N par 74 ALICE", "IOW par 100 BOB",
		"CAROL buys 1 C&N", "CAROL sells 1 C&N")
	g.cash("CAROL", 2920)

	// Any company, but only one company may wait for its first operating turn.
	g = newIsland(t, "3000")
	g.do("option anyorder on", "buy RYDE ALICE", "buy COWES BOB", "buy YARMOUTH CAROL", "buy BRADING CAROL", "C&N par 74 ALICE", "IOW par 100 BOB")
	g.no("S&C par 54 CAROL", "have not operated")
	g.do("CAROL buys 1 C&N", "ALICE buys 1 C&N", "CAROL buys 1 C&N", "next OR", "C&N train 2+1", "next SR", "S&C par 54 CAROL")

	// A second 7+4.
	g = rich(t, "notrainlimit", "two7")
	for _, train := range game.Trains1860[:5] {
		for i := 0; i < train.Count; i++ {
			g.do("C&N train " + train.Name)
		}
	}
	g.do("C&N train 7+4", "C&N train 7+4", "C&N train 8+4")

	// "if a company runs for £250 revenue and 40cc subsidy, it receives £130 +
	// 40 = 170 as revenue".
	for option, run := range map[string][2]string{
		"originallease": {"C&N revenue 130 keep subsidy 40", "210"},
		"simplelease":   {"C&N revenue 80 keep", "120"},
	} {
		g = rich(t, option)
		g.do("C&N cash -9960", "C&N done", "next SR", "next OR")
		if option == "simplelease" {
			g.no("C&N revenue 60 keep", "earns £80")
		}
		g.do(run[0])
		equal1860(t, option, strconv.Itoa(g.st().Companies["C&N"].Cash), run[1])
	}
}

// What the other games do not know, and what 1860 does not know.
func Test1860CommandsStayApart(t *testing.T) {
	g := &island{testutil.NewContext(t), t}
	g.do("variant 1830", "player ALICE 1000", "player BOB 1000")
	g.no("ALICE exchange CA", "only available in 1860")
	g.no("PRR train 2", "only available in 1860")
	g.no("PRR discard 2", "only available in 1860")
	g.no("PRR done noroute", "only available in 1860")
	g.no("PRR revenue 100 keep subsidy 20", "only available in 1860")

	i := auctioned(t, "3000")
	for _, cmd := range []string{"ALICE give 50 to BOB", "closeprivates", "C&N split 5", "C&N loan 1"} {
		if res := i.try(cmd); res.Success {
			t.Errorf("%q accepted in 1860", cmd)
		}
	}
	// Switching the game before it starts brings the right settings.
	g = &island{testutil.NewContext(t), t}
	g.do("variant 1849", "variant 1860")
	equal1860(t, "phase", g.st().Phase, "2")
	equal1860(t, "company credits", g.st().CompanyCredits, true)
	g.do("variant 1830")
	equal1860(t, "phase", g.st().Phase, "")
	equal1860(t, "company credits", g.st().CompanyCredits, false)
}
