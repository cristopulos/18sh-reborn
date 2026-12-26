package application_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// escrowCases are the full-capitalization escrow variants covered by the
// separate-IPO and president-certificate-sale rules.
type escrowCase struct {
	variant string
	par     int
	high    int // an on-market price above par
	money   string
}

var escrowCases = []escrowCase{
	{"1830", 90, 100, "$"},
	{"1889 Shikkoku", 80, 100, "¥"},
}

func escrowFloatThreshold(v escrowCase) int {
	percent := game.ProfileFor(v.variant).Float.Percent
	return (10*percent + 99) / 100
}

// setupEscrowFloat floats PRR at the variant's threshold and returns the
// number of shares left in the initial offering. Holdings are Alice
// (threshold-2) / Bob 2.
func setupEscrowFloat(t *testing.T, tc *testutil.Context, v escrowCase) int {
	t.Helper()
	tc.Execute("variant " + v.variant)
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute(fmt.Sprintf("PRR par %d", v.par))
	tc.Execute(fmt.Sprintf("Alice buys 2 PRR @%d from PRR", v.par))
	tc.Execute(fmt.Sprintf("Bob buys 2 PRR @%d from PRR", v.par))
	threshold := escrowFloatThreshold(v)
	if extra := threshold - 4; extra > 0 {
		tc.Execute(fmt.Sprintf("Alice buys %d PRR @%d from PRR", extra, v.par))
	}
	if !tc.State().Companies["PRR"].Floated {
		t.Fatalf("%s: PRR must float at %d%%", v.variant, game.ProfileFor(v.variant).Float.Percent)
	}
	return 10 - threshold
}

// setupEscrowPoolOne floats PRR, advances to SR2 and has Bob sell one share so
// the pool holds 1 while the IPO still holds its remaining shares.
func setupEscrowPoolOne(t *testing.T, tc *testutil.Context, v escrowCase) int {
	t.Helper()
	ipo := setupEscrowFloat(t, tc, v)
	tc.Execute("next SR")
	tc.Execute(fmt.Sprintf("Bob sells 1 PRR @%d", v.par))
	return ipo
}

// setupEscrowRulebookHoldings builds the 1830 rulebook example: the president
// holds 50%, 30% is still in the initial offering and 20% is in the bank pool.
// The 1889 equivalent has the same proportions.
func setupEscrowRulebookHoldings(t *testing.T, tc *testutil.Context, v escrowCase) {
	t.Helper()
	tc.Execute("variant " + v.variant)
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute(fmt.Sprintf("PRR par %d Alice", v.par))
	tc.Execute(fmt.Sprintf("Bob buys 2 PRR @%d from PRR", v.par))
	threshold := escrowFloatThreshold(v)
	if extra := threshold - 4; extra > 0 {
		tc.Execute(fmt.Sprintf("Alice buys %d PRR @%d from PRR", extra, v.par))
	}
	if !tc.State().Companies["PRR"].Floated {
		t.Fatalf("%s: PRR must float at %d%%", v.variant, game.ProfileFor(v.variant).Float.Percent)
	}
	tc.Execute("next SR")
	tc.Execute(fmt.Sprintf("Bob sells 2 PRR @%d", v.par))
	alice := tc.State().GetSharesHeld("ALICE", "PRR")
	if buy := 5 - alice; buy > 0 {
		tc.Execute(fmt.Sprintf("Alice buys %d PRR @%d from PRR", buy, v.par))
	}
	if got := tc.State().GetSharesHeld("ALICE", "PRR"); got != 5 {
		t.Fatalf("rulebook setup: Alice must hold 5 shares, got %d", got)
	}
	if got := tc.State().GetSharesHeld("PRR", "PRR"); got != 3 {
		t.Fatalf("rulebook setup: IPO must hold 3 shares, got %d", got)
	}
	if got := tc.State().GetPoolShares("PRR"); got != 2 {
		t.Fatalf("rulebook setup: pool must hold 2 shares, got %d", got)
	}
}

type escrowPlayerSnapshot struct {
	cash   int
	shares int
}

type escrowSnapshot struct {
	players   map[string]escrowPlayerSnapshot
	pool      int
	ipo       int
	treasury  int
	escrow    int
	value     int
	marketPos int
	president string
	lastRev   int
	operated  bool
}

func snapshotEscrow(t *testing.T, tc *testutil.Context, company string) escrowSnapshot {
	t.Helper()
	state := tc.State()
	comp := state.Companies[company]
	if comp == nil {
		t.Fatalf("snapshot: company %s not found", company)
	}
	players := make(map[string]escrowPlayerSnapshot, len(state.Players))
	for name := range state.Players {
		players[name] = escrowPlayerSnapshot{
			cash:   state.Players[name].Cash,
			shares: state.GetSharesHeld(name, company),
		}
	}
	return escrowSnapshot{
		players:   players,
		pool:      state.GetPoolShares(company),
		ipo:       state.GetSharesHeld(company, company),
		treasury:  comp.Cash,
		escrow:    comp.Escrow,
		value:     comp.Value,
		marketPos: comp.MarketPos,
		president: comp.President,
		lastRev:   comp.LastRevenue,
		operated:  comp.Operated,
	}
}

func assertEscrowSnapshot(t *testing.T, tc *testutil.Context, company string, want escrowSnapshot) {
	t.Helper()
	got := snapshotEscrow(t, tc, company)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("state changed:\n want %+v\n  got %+v", want, got)
	}
}

// TestEscrowIPOStaysSeparateAfterFloat verifies the initial offering remains
// under the company after the float and the bank pool stays empty.
func TestEscrowIPOStaysSeparateAfterFloat(t *testing.T) {
	for _, v := range escrowCases {
		t.Run(v.variant, func(t *testing.T) {
			tc := testutil.NewContext(t)
			ipo := setupEscrowFloat(t, tc, v)
			comp := tc.State().Companies["PRR"]
			if got := tc.State().GetSharesHeld("PRR", "PRR"); got != ipo {
				t.Errorf("IPO shares after float: want %d, got %d", ipo, got)
			}
			if got := tc.State().GetPoolShares("PRR"); got != 0 {
				t.Errorf("bank pool after float: want 0, got %d", got)
			}
			if comp.Cash != 10*v.par || comp.Escrow != 0 {
				t.Errorf("full capitalization: want treasury %d escrow 0, got %d/%d", 10*v.par, comp.Cash, comp.Escrow)
			}
		})
	}
}

// TestEscrowPostFloatIPOBuyPaysParToBank verifies IPO shares bought after the
// float default to par even when the market price differs, honour an explicit
// price, and pay the bank rather than the treasury.
func TestEscrowPostFloatIPOBuyPaysParToBank(t *testing.T) {
	for _, v := range escrowCases {
		t.Run(v.variant, func(t *testing.T) {
			tc := testutil.NewContext(t)
			ipo := setupEscrowFloat(t, tc, v)
			tc.Execute(fmt.Sprintf("PRR value %d", v.high))
			comp := tc.State().Companies["PRR"]
			if comp.Value != v.high || comp.Par != v.par {
				t.Fatalf("setup: want market %d / par %d, got %d / %d", v.high, v.par, comp.Value, comp.Par)
			}

			treasury := comp.Cash
			carolBefore := tc.State().Players["CAROL"].Cash
			totalBefore := totalCash(tc)
			bankBefore := tc.State().GetBankRemaining()

			res := tc.Service().Execute(mustParse(t, "Carol buys 1 PRR from PRR"))
			if !res.Success {
				t.Fatalf("post-float IPO buy failed: %s", res.Message)
			}
			if !strings.Contains(res.Message, "from the IPO") {
				t.Errorf("IPO buy message should name the IPO, got %q", res.Message)
			}
			if got := tc.State().Players["CAROL"].Cash; got != carolBefore-v.par {
				t.Errorf("default IPO price must be par %d: Carol cash want %d, got %d", v.par, carolBefore-v.par, got)
			}
			if got := comp.Cash; got != treasury {
				t.Errorf("post-float IPO buy must not credit the treasury: want %d, got %d", treasury, got)
			}
			if got := tc.State().GetSharesHeld("PRR", "PRR"); got != ipo-1 {
				t.Errorf("IPO after first buy: want %d, got %d", ipo-1, got)
			}
			if got := tc.State().GetPoolShares("PRR"); got != 0 {
				t.Errorf("post-float IPO buy must not touch the pool, got %d", got)
			}
			if got := totalCash(tc); got != totalBefore-v.par {
				t.Errorf("bank must receive the par payment: total cash want %d, got %d", totalBefore-v.par, got)
			}
			if got := tc.State().GetBankRemaining(); got != bankBefore+v.par {
				t.Errorf("bank remaining want %d, got %d", bankBefore+v.par, got)
			}

			// An explicit @price is honoured and still goes to the bank.
			carolBefore = tc.State().Players["CAROL"].Cash
			totalBefore = totalCash(tc)
			bankBefore = tc.State().GetBankRemaining()
			res = tc.Service().Execute(mustParse(t, fmt.Sprintf("Carol buys 1 PRR @%d from PRR", v.high)))
			if !res.Success {
				t.Fatalf("explicit-price post-float IPO buy failed: %s", res.Message)
			}
			if got := tc.State().Players["CAROL"].Cash; got != carolBefore-v.high {
				t.Errorf("explicit IPO price honoured: Carol cash want %d, got %d", carolBefore-v.high, got)
			}
			if got := comp.Cash; got != treasury {
				t.Errorf("explicit-price IPO buy must not credit the treasury: want %d, got %d", treasury, got)
			}
			if got := tc.State().GetSharesHeld("PRR", "PRR"); got != ipo-2 {
				t.Errorf("IPO after second buy: want %d, got %d", ipo-2, got)
			}
			if got := totalCash(tc); got != totalBefore-v.high {
				t.Errorf("bank must receive the explicit payment: total cash want %d, got %d", totalBefore-v.high, got)
			}
			if got := tc.State().GetBankRemaining(); got != bankBefore+v.high {
				t.Errorf("bank remaining want %d, got %d", bankBefore+v.high, got)
			}
		})
	}
}

// TestEscrowDefaultBuyRejectsWithIPOHint verifies a pool-only purchase with
// too few pool shares points at the exact IPO command and par price.
func TestEscrowDefaultBuyRejectsWithIPOHint(t *testing.T) {
	for _, v := range escrowCases {
		t.Run(v.variant, func(t *testing.T) {
			tc := testutil.NewContext(t)
			ipo := setupEscrowFloat(t, tc, v)
			before := snapshotEscrow(t, tc, "PRR")

			res := tc.Service().Execute(mustParse(t, "Carol buys 1 PRR"))
			if res.Success {
				t.Fatal("default buy with an empty pool must be rejected")
			}
			hint := fmt.Sprintf("CAROL buys 1 PRR @%d from PRR", v.par)
			if !strings.Contains(res.Message, hint) {
				t.Errorf("rejection must suggest the exact IPO command %q, got %q", hint, res.Message)
			}
			assertEscrowSnapshot(t, tc, "PRR", before)
			if got := tc.State().GetSharesHeld("PRR", "PRR"); got != ipo {
				t.Errorf("rejected buy must leave the IPO unchanged: want %d, got %d", ipo, got)
			}
		})
	}
}

// TestEscrowDefaultBuyTakesOnlyPoolAtMarketPrice verifies a pool purchase
// spends market price, leaves the IPO untouched, and does not credit treasury.
func TestEscrowDefaultBuyTakesOnlyPoolAtMarketPrice(t *testing.T) {
	for _, v := range escrowCases {
		t.Run(v.variant, func(t *testing.T) {
			tc := testutil.NewContext(t)
			ipo := setupEscrowPoolOne(t, tc, v)
			tc.Execute(fmt.Sprintf("PRR value %d", v.high))
			comp := tc.State().Companies["PRR"]
			treasury := comp.Cash
			carolBefore := tc.State().Players["CAROL"].Cash

			res := tc.Service().Execute(mustParse(t, "Carol buys 1 PRR"))
			if !res.Success {
				t.Fatalf("pool buy failed: %s", res.Message)
			}
			if got := tc.State().Players["CAROL"].Cash; got != carolBefore-v.high {
				t.Errorf("pool buy must cost market price %d: Carol cash want %d, got %d", v.high, carolBefore-v.high, got)
			}
			if got := tc.State().GetPoolShares("PRR"); got != 0 {
				t.Errorf("pool after purchase: want 0, got %d", got)
			}
			if got := tc.State().GetSharesHeld("PRR", "PRR"); got != ipo {
				t.Errorf("pool buy must leave the IPO untouched: want %d, got %d", ipo, got)
			}
			if got := comp.Cash; got != treasury {
				t.Errorf("pool buy must not credit treasury: want %d, got %d", treasury, got)
			}
		})
	}
}

// TestEscrowSellRightAfterFloatAndPoolCap verifies the 50% pool cap counts
// only real pool shares: selling right after the float works, and the sixth
// pool share is rejected.
func TestEscrowSellRightAfterFloatAndPoolCap(t *testing.T) {
	for _, v := range escrowCases {
		t.Run(v.variant, func(t *testing.T) {
			tc := testutil.NewContext(t)
			ipo := setupEscrowFloat(t, tc, v)
			tc.Execute("next SR")

			// Right after the float the pool is empty, so Bob's sale is legal.
			res := tc.Service().Execute(mustParse(t, fmt.Sprintf("Bob sells 2 PRR @%d", v.par)))
			if !res.Success {
				t.Fatalf("sell right after float must be allowed: %s", res.Message)
			}
			if got := tc.State().GetPoolShares("PRR"); got != 2 {
				t.Fatalf("pool after Bob's sale: want 2, got %d", got)
			}
			if got := tc.State().GetSharesHeld("PRR", "PRR"); got != ipo {
				t.Errorf("Bob's sale must not change the IPO: want %d, got %d", ipo, got)
			}

			// Carol buys all remaining IPO shares, then adds 3 to the pool.
			tc.Execute(fmt.Sprintf("Carol buys %d PRR @%d from PRR", ipo, v.par))
			if got := tc.State().GetSharesHeld("PRR", "PRR"); got != 0 {
				t.Fatalf("IPO after Carol's buy: want 0, got %d", got)
			}
			tc.Execute(fmt.Sprintf("Carol sells 3 PRR @%d", v.par))
			if got := tc.State().GetPoolShares("PRR"); got != 5 {
				t.Fatalf("pool at 50%% cap: want 5, got %d", got)
			}

			carolShares := tc.State().GetSharesHeld("CAROL", "PRR")
			res = tc.Service().Execute(mustParse(t, fmt.Sprintf("Carol sells 1 PRR @%d", v.par)))
			if res.Success {
				t.Fatal("a real sixth pool share must be blocked by the 50% cap")
			}
			if !strings.Contains(res.Message, "bank pool") || !strings.Contains(res.Message, "at most 5") {
				t.Errorf("pool-cap rejection should explain the cap, got %q", res.Message)
			}
			if got := tc.State().GetPoolShares("PRR"); got != 5 {
				t.Errorf("rejected sixth share must leave the pool at 5, got %d", got)
			}
			if got := tc.State().GetSharesHeld("CAROL", "PRR"); got != carolShares {
				t.Errorf("rejected sale must leave Carol's shares unchanged: want %d, got %d", carolShares, got)
			}
		})
	}
}

// TestEscrowDividendsWithIPOAndPool verifies pool shares pay the treasury, IPO
// shares pay nothing (their portion stays in the bank), and withholding stays
// unchanged. All expectations are literal cash amounts for the fixed setup.
func TestEscrowDividendsWithIPOAndPool(t *testing.T) {
	type divWant struct {
		ipo                                                     int
		alice0, bob0, carol0, treasury0, total0                 int
		revDivAlice, revDivBob, revDivTreasury, revDivTotal     int
		divAlice, divBob, divTreasury, divTotal                 int
		revHalfAlice, revHalfBob, revHalfTreasury, revHalfTotal int
		keepAlice, keepBob, keepTreasury, keepTotal             int
		halfDivAlice, halfDivBob, halfDivTreasury, halfDivTotal int
	}
	wants := map[string]divWant{
		"1830": {
			ipo:    4,
			alice0: 2640, bob0: 2910, carol0: 3000, treasury0: 900, total0: 9450,
			revDivAlice: 2680, revDivBob: 2920, revDivTreasury: 910, revDivTotal: 9510,
			divAlice: 2680, divBob: 2920, divTreasury: 810, divTotal: 9410,
			revHalfAlice: 2660, revHalfBob: 2915, revHalfTreasury: 955, revHalfTotal: 9530,
			keepAlice: 2640, keepBob: 2910, keepTreasury: 1000, keepTotal: 9550,
			halfDivAlice: 2660, halfDivBob: 2915, halfDivTreasury: 855, halfDivTotal: 9430,
		},
		"1889 Shikkoku": {
			ipo:    5,
			alice0: 2760, bob0: 2920, carol0: 3000, treasury0: 800, total0: 9480,
			revDivAlice: 2790, revDivBob: 2930, revDivTreasury: 810, revDivTotal: 9530,
			divAlice: 2790, divBob: 2930, divTreasury: 710, divTotal: 9430,
			revHalfAlice: 2775, revHalfBob: 2925, revHalfTreasury: 855, revHalfTotal: 9555,
			keepAlice: 2760, keepBob: 2920, keepTreasury: 900, keepTotal: 9580,
			halfDivAlice: 2775, halfDivBob: 2925, halfDivTreasury: 755, halfDivTotal: 9455,
		},
	}

	for _, v := range escrowCases {
		want := wants[v.variant]
		t.Run(v.variant, func(t *testing.T) {
			const amount = 100
			check := func(t *testing.T, tc *testutil.Context, label string, alice, bob, treasury, total int) {
				t.Helper()
				if got := tc.State().Players["ALICE"].Cash; got != alice {
					t.Errorf("%s: Alice cash want %d, got %d", label, alice, got)
				}
				if got := tc.State().Players["BOB"].Cash; got != bob {
					t.Errorf("%s: Bob cash want %d, got %d", label, bob, got)
				}
				if got := tc.State().Players["CAROL"].Cash; got != want.carol0 {
					t.Errorf("%s: Carol cash want %d, got %d", label, want.carol0, got)
				}
				if got := tc.State().Companies["PRR"].Cash; got != treasury {
					t.Errorf("%s: treasury want %d, got %d", label, treasury, got)
				}
				if got := totalCash(tc); got != total {
					t.Errorf("%s: total cash want %d, got %d", label, total, got)
				}
				if got := tc.State().GetSharesHeld("PRR", "PRR"); got != want.ipo {
					t.Errorf("%s: IPO shares want %d, got %d", label, want.ipo, got)
				}
				if got := tc.State().GetPoolShares("PRR"); got != 1 {
					t.Errorf("%s: pool shares want 1, got %d", label, got)
				}
			}
			checkSetup := func(t *testing.T, tc *testutil.Context) {
				t.Helper()
				check(t, tc, "setup", want.alice0, want.bob0, want.treasury0, want.total0)
			}

			t.Run("revenue dividend", func(t *testing.T) {
				tc := testutil.NewContext(t)
				setupEscrowPoolOne(t, tc, v)
				checkSetup(t, tc)
				res := tc.Service().Execute(mustParse(t, fmt.Sprintf("PRR revenue %d dividend", amount)))
				if !res.Success {
					t.Fatalf("revenue dividend failed: %s", res.Message)
				}
				if !hasEffect(res, "PRR +"+v.money+"10") {
					t.Errorf("pool dividends must be an effect line, got %v", res.Effects)
				}
				check(t, tc, "revenue dividend", want.revDivAlice, want.revDivBob, want.revDivTreasury, want.revDivTotal)
			})

			t.Run("legacy dividends", func(t *testing.T) {
				tc := testutil.NewContext(t)
				setupEscrowPoolOne(t, tc, v)
				checkSetup(t, tc)
				res := tc.Service().Execute(mustParse(t, fmt.Sprintf("PRR dividends %d", amount)))
				if !res.Success {
					t.Fatalf("dividends failed: %s", res.Message)
				}
				if !hasEffect(res, "PRR +"+v.money+"10") {
					t.Errorf("pool dividends must be an effect line, got %v", res.Effects)
				}
				check(t, tc, "dividends", want.divAlice, want.divBob, want.divTreasury, want.divTotal)
			})

			t.Run("revenue half", func(t *testing.T) {
				tc := testutil.NewContext(t)
				setupEscrowPoolOne(t, tc, v)
				checkSetup(t, tc)
				res := tc.Service().Execute(mustParse(t, fmt.Sprintf("PRR revenue %d half", amount)))
				if !res.Success {
					t.Fatalf("revenue half failed: %s", res.Message)
				}
				if !hasEffect(res, "PRR keeps "+v.money+"50") || !hasEffect(res, "PRR +"+v.money+"5") {
					t.Errorf("half-dividend effects must report kept half and pool cut, got %v", res.Effects)
				}
				check(t, tc, "revenue half", want.revHalfAlice, want.revHalfBob, want.revHalfTreasury, want.revHalfTotal)
			})

			t.Run("legacy halfdividends", func(t *testing.T) {
				tc := testutil.NewContext(t)
				setupEscrowPoolOne(t, tc, v)
				checkSetup(t, tc)
				res := tc.Service().Execute(mustParse(t, fmt.Sprintf("PRR halfdividends %d", amount)))
				if !res.Success {
					t.Fatalf("halfdividends failed: %s", res.Message)
				}
				if !hasEffect(res, "PRR keeps "+v.money+"50") || !hasEffect(res, "PRR +"+v.money+"5") {
					t.Errorf("halfdividends effects must report kept half and pool cut, got %v", res.Effects)
				}
				check(t, tc, "halfdividends", want.halfDivAlice, want.halfDivBob, want.halfDivTreasury, want.halfDivTotal)
			})

			t.Run("withholding", func(t *testing.T) {
				tc := testutil.NewContext(t)
				setupEscrowPoolOne(t, tc, v)
				checkSetup(t, tc)
				tc.Execute(fmt.Sprintf("PRR revenue %d keep", amount))
				check(t, tc, "withholding", want.keepAlice, want.keepBob, want.keepTreasury, want.keepTotal)
			})
		})
	}
}

// TestEscrowRulebookDividendExample verifies the 1830 rulebook example and the
// equivalent 1889 split: president 50%, IPO 30%, bank pool 20%, revenue $50
// paid as a dividend. The IPO's $15 stays in the bank; player and treasury
// cash rises by $35.
func TestEscrowRulebookDividendExample(t *testing.T) {
	type want struct {
		aliceBefore, bobBefore, carolBefore, treasuryBefore, totalBefore int
		aliceAfter, bobAfter, carolAfter, treasuryAfter, totalAfter      int
	}
	wants := map[string]want{
		"1830": {
			aliceBefore: 2550, bobBefore: 3000, carolBefore: 3000, treasuryBefore: 900, totalBefore: 9450,
			aliceAfter: 2575, bobAfter: 3000, carolAfter: 3000, treasuryAfter: 910, totalAfter: 9485,
		},
		"1889 Shikkoku": {
			aliceBefore: 2600, bobBefore: 3000, carolBefore: 3000, treasuryBefore: 800, totalBefore: 9400,
			aliceAfter: 2625, bobAfter: 3000, carolAfter: 3000, treasuryAfter: 810, totalAfter: 9435,
		},
	}
	for _, v := range escrowCases {
		want := wants[v.variant]
		t.Run(v.variant, func(t *testing.T) {
			tc := testutil.NewContext(t)
			setupEscrowRulebookHoldings(t, tc, v)

			if got := tc.State().Players["ALICE"].Cash; got != want.aliceBefore {
				t.Errorf("setup: Alice cash want %d, got %d", want.aliceBefore, got)
			}
			if got := tc.State().Players["BOB"].Cash; got != want.bobBefore {
				t.Errorf("setup: Bob cash want %d, got %d", want.bobBefore, got)
			}
			if got := tc.State().Players["CAROL"].Cash; got != want.carolBefore {
				t.Errorf("setup: Carol cash want %d, got %d", want.carolBefore, got)
			}
			if got := tc.State().Companies["PRR"].Cash; got != want.treasuryBefore {
				t.Errorf("setup: treasury want %d, got %d", want.treasuryBefore, got)
			}
			if got := totalCash(tc); got != want.totalBefore {
				t.Errorf("setup: total cash want %d, got %d", want.totalBefore, got)
			}

			res := tc.Service().Execute(mustParse(t, "PRR revenue 50 dividend"))
			if !res.Success {
				t.Fatalf("revenue dividend failed: %s", res.Message)
			}
			if !hasEffect(res, "PRR +"+v.money+"10") {
				t.Errorf("pool dividends must be an effect line, got %v", res.Effects)
			}
			if got := tc.State().Players["ALICE"].Cash; got != want.aliceAfter {
				t.Errorf("Alice cash want %d, got %d", want.aliceAfter, got)
			}
			if got := tc.State().Players["BOB"].Cash; got != want.bobAfter {
				t.Errorf("Bob cash want %d, got %d", want.bobAfter, got)
			}
			if got := tc.State().Players["CAROL"].Cash; got != want.carolAfter {
				t.Errorf("Carol cash want %d, got %d", want.carolAfter, got)
			}
			if got := tc.State().Companies["PRR"].Cash; got != want.treasuryAfter {
				t.Errorf("treasury want %d, got %d", want.treasuryAfter, got)
			}
			if got := totalCash(tc); got != want.totalAfter {
				t.Errorf("total cash want %d, got %d", want.totalAfter, got)
			}
			if got := tc.State().GetSharesHeld("ALICE", "PRR"); got != 5 {
				t.Errorf("Alice shares want 5, got %d", got)
			}
			if got := tc.State().GetSharesHeld("PRR", "PRR"); got != 3 {
				t.Errorf("IPO shares want 3, got %d", got)
			}
			if got := tc.State().GetPoolShares("PRR"); got != 2 {
				t.Errorf("pool shares want 2, got %d", got)
			}
		})
	}
}

// TestEscrowSoldOutRequiresNoIPOOrPool verifies the end-of-SR sold-out bump
// waits until both the IPO and the pool are empty.
func TestEscrowSoldOutRequiresNoIPOOrPool(t *testing.T) {
	for _, v := range escrowCases {
		t.Run(v.variant+"/IPO remains", func(t *testing.T) {
			tc := testutil.NewContext(t)
			setupEscrowFloat(t, tc, v)
			comp := tc.State().Companies["PRR"]
			value, pos := comp.Value, comp.MarketPos
			res := tc.Service().Execute(mustParse(t, "next OR"))
			if !res.Success {
				t.Fatalf("next OR failed: %s", res.Message)
			}
			if comp.Value != value || comp.MarketPos != pos {
				t.Errorf("IPO shares remaining must block the sold-out bump: want %d@%d, got %d@%d",
					value, pos, comp.Value, comp.MarketPos)
			}
			if hasEffect(res, "sold out") {
				t.Errorf("IPO shares remaining must not report sold out, got %v", res.Effects)
			}
		})

		t.Run(v.variant+"/sold out", func(t *testing.T) {
			tc := testutil.NewContext(t)
			ipo := setupEscrowFloat(t, tc, v)
			alice := tc.State().GetSharesHeld("ALICE", "PRR")
			aliceCap := 6
			aliceBuy := min(aliceCap-alice, ipo)
			if aliceBuy > 0 {
				tc.Execute(fmt.Sprintf("Alice buys %d PRR @%d from PRR", aliceBuy, v.par))
			}
			if rest := ipo - aliceBuy; rest > 0 {
				tc.Execute(fmt.Sprintf("Carol buys %d PRR @%d from PRR", rest, v.par))
			}
			if got := tc.State().GetSharesHeld("PRR", "PRR"); got != 0 {
				t.Fatalf("IPO before sold-out check: want 0, got %d", got)
			}
			if got := tc.State().GetPoolShares("PRR"); got != 0 {
				t.Fatalf("pool before sold-out check: want 0, got %d", got)
			}
			comp := tc.State().Companies["PRR"]
			profile := game.ProfileFor(v.variant)
			wantPos, ok := profile.SoldOutPosition(comp.MarketPos)
			if !ok {
				t.Fatal("profile has no sold-out position")
			}
			wantValue := profile.Ops().Price(wantPos)

			res := tc.Service().Execute(mustParse(t, "next OR"))
			if !res.Success {
				t.Fatalf("next OR failed: %s", res.Message)
			}
			if comp.MarketPos != wantPos || comp.Value != wantValue {
				t.Errorf("sold-out bump: want %d@%d, got %d@%d", wantValue, wantPos, comp.Value, comp.MarketPos)
			}
			if !hasEffect(res, "sold out") {
				t.Errorf("sold-out bump must be reported, got %v", res.Effects)
			}
		})
	}
}

// TestEscrowPresidentCertificateSale verifies a president cannot sell below
// the president's certificate unless another solvent player can take over.
func TestEscrowPresidentCertificateSale(t *testing.T) {
	for _, v := range escrowCases {
		threshold := escrowFloatThreshold(v)

		t.Run(v.variant+"/no successor", func(t *testing.T) {
			tc := testutil.NewContext(t)
			tc.Execute("variant " + v.variant)
			tc.Execute("player Alice 3000")
			tc.Execute("player Bob 3000")
			tc.Execute("player Carol 3000")
			tc.Execute(fmt.Sprintf("PRR par %d Alice", v.par))
			tc.Execute(fmt.Sprintf("Bob buys 1 PRR @%d from PRR", v.par))
			if extra := threshold - 3; extra > 0 {
				tc.Execute(fmt.Sprintf("Alice buys %d PRR @%d from PRR", extra, v.par))
			}
			if !tc.State().Companies["PRR"].Floated {
				t.Fatal("setup must float PRR")
			}
			tc.Execute("next SR")
			alice := tc.State().GetSharesHeld("ALICE", "PRR")
			sale := alice - 1
			if sale < 1 {
				t.Fatalf("setup: Alice must hold more than the certificate, got %d", alice)
			}
			before := snapshotEscrow(t, tc, "PRR")
			res := tc.Service().Execute(mustParse(t, fmt.Sprintf("Alice sells %d PRR @%d", sale, v.par)))
			if res.Success {
				t.Fatal("president sale below the certificate without a successor must be rejected")
			}
			if !strings.Contains(res.Message, "president's certificate") {
				t.Errorf("rejection should name the president's certificate, got %q", res.Message)
			}
			assertEscrowSnapshot(t, tc, "PRR", before)
		})

		t.Run(v.variant+"/successor takes over", func(t *testing.T) {
			tc := testutil.NewContext(t)
			tc.Execute("variant " + v.variant)
			tc.Execute("player Alice 3000")
			tc.Execute("player Bob 3000")
			tc.Execute("player Carol 3000")
			tc.Execute(fmt.Sprintf("PRR par %d Alice", v.par))
			tc.Execute(fmt.Sprintf("Bob buys 2 PRR @%d from PRR", v.par))
			if extra := threshold - 4; extra > 0 {
				tc.Execute(fmt.Sprintf("Alice buys %d PRR @%d from PRR", extra, v.par))
			}
			if !tc.State().Companies["PRR"].Floated {
				t.Fatal("setup must float PRR")
			}
			tc.Execute("next SR")
			alice := tc.State().GetSharesHeld("ALICE", "PRR")
			sale := alice - 1
			aliceCash := tc.State().Players["ALICE"].Cash

			res := tc.Service().Execute(mustParse(t, fmt.Sprintf("Alice sells %d PRR @%d", sale, v.par)))
			if !res.Success {
				t.Fatalf("president sale with a qualified successor must succeed: %s", res.Message)
			}
			if got := tc.State().GetSharesHeld("ALICE", "PRR"); got != 1 {
				t.Errorf("Alice after sale: want 1, got %d", got)
			}
			if got := tc.State().GetPoolShares("PRR"); got != sale {
				t.Errorf("pool after sale: want %d, got %d", sale, got)
			}
			if got := tc.State().Companies["PRR"].President; got != "BOB" {
				t.Errorf("presidency must transfer to Bob, got %q", got)
			}
			if got := tc.State().Players["ALICE"].Cash; got != aliceCash+sale*v.par {
				t.Errorf("Alice cash after sale: want %d, got %d", aliceCash+sale*v.par, got)
			}
		})

		t.Run(v.variant+"/bankrupt successor", func(t *testing.T) {
			tc := testutil.NewContext(t)
			tc.Execute("variant " + v.variant)
			tc.Execute("player Alice 3000")
			tc.Execute("player Bob 3000")
			tc.Execute("player Carol 3000")
			tc.Execute(fmt.Sprintf("PRR par %d Alice", v.par))
			tc.Execute(fmt.Sprintf("Bob buys 2 PRR @%d from PRR", v.par))
			if extra := threshold - 4; extra > 0 {
				tc.Execute(fmt.Sprintf("Alice buys %d PRR @%d from PRR", extra, v.par))
			}
			tc.Execute("next SR")
			tc.State().Players["BOB"].Bankrupt = true
			alice := tc.State().GetSharesHeld("ALICE", "PRR")
			sale := alice - 1
			before := snapshotEscrow(t, tc, "PRR")
			res := tc.Service().Execute(mustParse(t, fmt.Sprintf("Alice sells %d PRR @%d", sale, v.par)))
			if res.Success {
				t.Fatal("a bankrupt player must not take over the presidency")
			}
			if !strings.Contains(res.Message, "president's certificate") {
				t.Errorf("rejection should name the president's certificate, got %q", res.Message)
			}
			assertEscrowSnapshot(t, tc, "PRR", before)
		})

		t.Run(v.variant+"/pool cannot take over", func(t *testing.T) {
			tc := testutil.NewContext(t)
			tc.Execute("variant " + v.variant)
			tc.Execute("player Alice 3000")
			tc.Execute("player Bob 3000")
			tc.Execute("player Carol 3000")
			tc.Execute(fmt.Sprintf("PRR par %d Alice", v.par))
			tc.Execute(fmt.Sprintf("Bob buys 1 PRR @%d from PRR", v.par))
			tc.Execute(fmt.Sprintf("Carol buys 2 PRR @%d from PRR", v.par))
			if extra := threshold - 5; extra > 0 {
				tc.Execute(fmt.Sprintf("Alice buys %d PRR @%d from PRR", extra, v.par))
			}
			if !tc.State().Companies["PRR"].Floated {
				t.Fatal("setup must float PRR")
			}
			tc.Execute("next SR")
			tc.Execute(fmt.Sprintf("Carol sells 2 PRR @%d", v.par))
			if got := tc.State().GetPoolShares("PRR"); got != 2 {
				t.Fatalf("setup pool: want 2, got %d", got)
			}
			alice := tc.State().GetSharesHeld("ALICE", "PRR")
			sale := alice - 1
			before := snapshotEscrow(t, tc, "PRR")
			res := tc.Service().Execute(mustParse(t, fmt.Sprintf("Alice sells %d PRR @%d", sale, v.par)))
			if res.Success {
				t.Fatal("shares in the bank pool must not qualify as a successor")
			}
			if !strings.Contains(res.Message, "president's certificate") {
				t.Errorf("rejection should name the president's certificate, got %q", res.Message)
			}
			assertEscrowSnapshot(t, tc, "PRR", before)
		})
	}
}

// TestEscrowUndoIPOAndPoolDividend verifies undo restores an IPO purchase and
// a revenue dividend paid with pool shares.
func TestEscrowUndoIPOAndPoolDividend(t *testing.T) {
	for _, v := range escrowCases {
		t.Run(v.variant+"/IPO buy undo", func(t *testing.T) {
			tc := testutil.NewContext(t)
			setupEscrowFloat(t, tc, v)
			tc.Execute(fmt.Sprintf("PRR value %d", v.high))
			before := snapshotEscrow(t, tc, "PRR")
			totalBefore := totalCash(tc)

			tc.Execute("Carol buys 1 PRR from PRR")
			if reflect.DeepEqual(snapshotEscrow(t, tc, "PRR"), before) {
				t.Fatal("setup: IPO purchase must change state")
			}
			tc.Execute("undo")
			assertEscrowSnapshot(t, tc, "PRR", before)
			if got := totalCash(tc); got != totalBefore {
				t.Errorf("undo must restore total cash: want %d, got %d", totalBefore, got)
			}
		})

		t.Run(v.variant+"/pool dividend undo", func(t *testing.T) {
			tc := testutil.NewContext(t)
			setupEscrowPoolOne(t, tc, v)
			before := snapshotEscrow(t, tc, "PRR")
			totalBefore := totalCash(tc)

			tc.Execute("PRR revenue 100 dividend")
			if reflect.DeepEqual(snapshotEscrow(t, tc, "PRR"), before) {
				t.Fatal("setup: dividend must change state")
			}
			tc.Execute("undo")
			assertEscrowSnapshot(t, tc, "PRR", before)
			if got := totalCash(tc); got != totalBefore {
				t.Errorf("undo must restore total cash: want %d, got %d", totalBefore, got)
			}
		})
	}
}
