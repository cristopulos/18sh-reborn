package application_test

// Regression tests for the 1830 rules audit (float progress, special market
// zones, pre-float pool purchases, operating-order grid ties) and the shared
// 1889 behaviours.

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// Test1830FloatCountsPoolShares: 60% of the shares have left the initial
// offering when 4 are player-held and 2 sit in the bank pool → 6 of 10, so the
// company floats and capitalizes at 10 × par ($900).
func Test1830FloatCountsPoolShares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute("PRR par 90")

	tc.Execute("Alice buys 3 PRR @90 from PRR")
	tc.Execute("Bob buys 2 PRR @90 from PRR")
	comp := tc.State().Companies["PRR"]
	if comp.Floated {
		t.Fatal("PRR must not float at 5 of 10 shares (50%)")
	}
	if comp.Escrow != 450 || comp.Cash != 0 {
		t.Fatalf("before the float: want escrow 450 cash 0, got %d/%d", comp.Escrow, comp.Cash)
	}

	tc.Execute("next SR")
	tc.Execute("Bob sells 2 PRR @90")
	if got := tc.State().GetPoolShares("PRR"); got != 2 {
		t.Fatalf("pool after Bob's sale: want 2, got %d", got)
	}
	if comp.Floated {
		t.Fatal("selling into the pool must not change the 5 issued shares")
	}
	if comp.Value != 76 {
		t.Errorf("sale price movement: want $76, got $%d", comp.Value)
	}

	res := tc.Service().Execute(mustParse(t, "Alice buys 1 PRR @90 from PRR"))
	if !res.Success {
		t.Fatalf("IPO purchase failed: %s", res.Message)
	}
	if !comp.Floated {
		t.Fatal("PRR must float at 6 of 10 shares (4 player-held + 2 pool)")
	}
	if comp.Cash != 900 || comp.Escrow != 0 {
		t.Errorf("full capitalization: want treasury 900 escrow 0, got %d/%d", comp.Cash, comp.Escrow)
	}
	if got := tc.State().GetSharesHeld("PRR", "PRR"); got != 4 {
		t.Errorf("IPO shares left: want 4, got %d", got)
	}
	if got := tc.State().GetPoolShares("PRR"); got != 2 {
		t.Errorf("pool shares: want 2, got %d", got)
	}
	if got := tc.State().GetSharesHeld("ALICE", "PRR"); got != 4 {
		t.Errorf("Alice shares: want 4, got %d", got)
	}
	if got := tc.State().GetSharesHeld("BOB", "PRR"); got != 0 {
		t.Errorf("Bob shares: want 0, got %d", got)
	}
}

// Test1889FloatCountsPoolShares: 50% of the shares have left the initial
// offering when 3 are player-held and 2 sit in the bank pool → 5 of 10, so the
// company floats and capitalizes at 10 × par (¥800).
func Test1889FloatCountsPoolShares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute("PRR par 80")

	tc.Execute("Alice buys 2 PRR @80 from PRR")
	tc.Execute("Bob buys 2 PRR @80 from PRR")
	comp := tc.State().Companies["PRR"]
	if comp.Floated {
		t.Fatal("PRR must not float at 4 of 10 shares (40%)")
	}
	if comp.Escrow != 320 || comp.Cash != 0 {
		t.Fatalf("before the float: want escrow 320 cash 0, got %d/%d", comp.Escrow, comp.Cash)
	}

	tc.Execute("next SR")
	tc.Execute("Bob sells 2 PRR @80")
	if got := tc.State().GetPoolShares("PRR"); got != 2 {
		t.Fatalf("pool after Bob's sale: want 2, got %d", got)
	}
	if comp.Floated {
		t.Fatal("selling into the pool must not change the 4 issued shares")
	}
	if comp.Value != 70 {
		t.Errorf("sale price movement: want ¥70, got ¥%d", comp.Value)
	}

	res := tc.Service().Execute(mustParse(t, "Alice buys 1 PRR @80 from PRR"))
	if !res.Success {
		t.Fatalf("IPO purchase failed: %s", res.Message)
	}
	if !comp.Floated {
		t.Fatal("PRR must float at 5 of 10 shares (3 player-held + 2 pool)")
	}
	if comp.Cash != 800 || comp.Escrow != 0 {
		t.Errorf("full capitalization: want treasury 800 escrow 0, got %d/%d", comp.Cash, comp.Escrow)
	}
	if got := tc.State().GetSharesHeld("PRR", "PRR"); got != 5 {
		t.Errorf("IPO shares left: want 5, got %d", got)
	}
	if got := tc.State().GetPoolShares("PRR"); got != 2 {
		t.Errorf("pool shares: want 2, got %d", got)
	}
	if got := tc.State().GetSharesHeld("ALICE", "PRR"); got != 3 {
		t.Errorf("Alice shares: want 3, got %d", got)
	}
	if got := tc.State().GetSharesHeld("BOB", "PRR"); got != 0 {
		t.Errorf("Bob shares: want 0, got %d", got)
	}
}

// TestFloatCommandDescribesOffering verifies the manual `float` compatibility
// message describes the initial-offering threshold, not "player-held".
func TestFloatCommandDescribesOffering(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")
	tc.Execute("PRR par 90")

	res := tc.Service().Execute(mustParse(t, "PRR float 0"))
	if !res.Success {
		t.Fatalf("PRR float 0 failed: %s", res.Message)
	}
	if strings.Contains(res.Message, "player-held") {
		t.Errorf("float description must not say player-held: %q", res.Message)
	}
	if !strings.Contains(res.Message, "initial offering") {
		t.Errorf("float description must name the initial offering: %q", res.Message)
	}
}

// Test1830CertLimitExemptZones verifies shares of companies in yellow (y),
// orange (o) and brown (b) boxes do not count toward a player's certificate
// limit, in GetCertCount, CertCountAfter and the buy-limit check for a
// different company.
func Test1830CertLimitExemptZones(t *testing.T) {
	newCompany := func(s *game.State, name string, pos, value int) *entity.Company {
		c := entity.NewCompany(name, 0, 10)
		c.MarketPos = pos
		c.Value = value
		c.Par = 90
		s.AddCompany(c)
		return c
	}

	state := game.NewState("zones", "1830")
	state.AddPlayer(entity.NewPlayer("ALICE", 10000))

	// Normal cells: PRR R0C6 ($100), NYC R1C3 ($70), B&M R2C4 ($70),
	// CPR R1C4 ($76) → 1 + 6 + 6 + 2 = 15 certificates.
	prr := newCompany(state, "PRR", game.GridPos(0, 6), 100)
	prr.President = "ALICE"
	newCompany(state, "NYC", game.GridPos(1, 3), 70)
	newCompany(state, "B&M", game.GridPos(2, 4), 70)
	newCompany(state, "CPR", game.GridPos(1, 4), 76)
	// Exempt cells: orange R4C0 ($32), brown R5C0 ($25), yellow R0C0 ($60).
	co := newCompany(state, "C&O", game.GridPos(4, 0), 32)
	co.President = "ALICE"
	bo := newCompany(state, "B&O", game.GridPos(5, 0), 25)
	bo.President = "ALICE"
	erie := newCompany(state, "ERIE", game.GridPos(0, 0), 60)
	erie.President = "ALICE"

	state.AddShares("ALICE", "PRR", 2)  // president cert: 1
	state.AddShares("ALICE", "NYC", 6)  // 6
	state.AddShares("ALICE", "B&M", 6)  // 6
	state.AddShares("ALICE", "CPR", 2)  // 2
	state.AddShares("ALICE", "C&O", 9)  // president cert: 8, orange → 0
	state.AddShares("ALICE", "B&O", 9)  // president cert: 8, brown → 0
	state.AddShares("ALICE", "ERIE", 9) // president cert: 8, yellow → 0

	if got := state.GetCertCount("ALICE"); got != 15 {
		t.Errorf("cert count: want 15 (39 raw less 24 exempt), got %d", got)
	}
	if got := state.CertCountAfter("ALICE", "NYC", 1); got != 16 {
		t.Errorf("CertCountAfter normal company: want 16, got %d", got)
	}
	if got := state.CertCountAfter("ALICE", "B&O", 1); got != 15 {
		t.Errorf("CertCountAfter brown company adds nothing: want 15, got %d", got)
	}

	// Application check: 4 players → limit 16. Alice holds 15 counting
	// certificates plus 24 exempt ones; buying 1 more normal share fits.
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 100000")
	tc.Execute("player Bob 100000")
	tc.Execute("player Carol 100000")
	tc.Execute("player Dave 100000")
	tc.Execute("PRR par 100 Alice") // locks roster: 4 players → limit 16; Alice 1 cert
	if got := tc.State().CertLimit; got != 16 {
		t.Fatalf("4-player 1830 cert limit: want 16, got %d", got)
	}
	st := tc.State()
	// Alice already has PRR 2 shares (1 cert). Add 14 more counting certs
	// across NYC (6) and B&M (6) and CPR (2) → 15 total.
	newCompany(st, "NYC", game.GridPos(1, 3), 70)
	newCompany(st, "B&M", game.GridPos(2, 4), 70)
	newCompany(st, "CPR", game.GridPos(1, 4), 76)
	st.AddShares("ALICE", "NYC", 6)
	st.AddShares("ALICE", "B&M", 6)
	st.AddShares("ALICE", "CPR", 2)
	// Plus exempt holdings: orange C&O 8 certs, brown B&O 8, yellow ERIE 8.
	co2 := newCompany(st, "C&O", game.GridPos(4, 0), 32)
	co2.President = "ALICE"
	bo2 := newCompany(st, "B&O", game.GridPos(5, 0), 25)
	bo2.President = "ALICE"
	erie2 := newCompany(st, "ERIE", game.GridPos(0, 0), 60)
	erie2.President = "ALICE"
	st.AddShares("ALICE", "C&O", 9)
	st.AddShares("ALICE", "B&O", 9)
	st.AddShares("ALICE", "ERIE", 9)
	if got := st.GetCertCount("ALICE"); got != 15 {
		t.Fatalf("application setup cert count: want 15, got %d", got)
	}

	// Buying 1 PRR (normal cell) takes Alice to 16: allowed.
	res := tc.Service().Execute(mustParse(t, "Alice buys 1 PRR @100 from PRR"))
	if !res.Success {
		t.Fatalf("buy at the corrected limit boundary failed: %s", res.Message)
	}
	if got := tc.State().GetSharesHeld("ALICE", "PRR"); got != 3 {
		t.Errorf("Alice PRR shares: want 3, got %d", got)
	}
	if got := tc.State().GetCertCount("ALICE"); got != 16 {
		t.Errorf("Alice cert count after buy: want 16, got %d", got)
	}

	// Buying 1 share of another normal company (NYNH) would be 17 → rejected.
	nynh := newCompany(tc.State(), "NYNH", game.GridPos(3, 4), 66)
	nynh.Par = 67
	nynh.President = "BOB"
	tc.State().AddShares("NYNH", "NYNH", 10)
	res = tc.Service().Execute(mustParse(t, "Alice buys 1 NYNH @67 from NYNH"))
	if res.Success {
		t.Fatal("buy beyond the corrected cert limit must be rejected")
	}
	if !strings.Contains(res.Message, "17") || !strings.Contains(res.Message, "limit 16") {
		t.Errorf("rejection must report 17 and limit 16, got %q", res.Message)
	}
	if got := tc.State().GetSharesHeld("ALICE", "NYNH"); got != 0 {
		t.Errorf("rejected NYNH buy must leave Alice with 0 NYNH, got %d", got)
	}
}

// Test1830HoldingCapOrangeBrownOnly verifies the 60% per-company holding cap
// is waived in orange and brown boxes, but not in yellow.
func Test1830HoldingCapOrangeBrownOnly(t *testing.T) {
	cases := []struct {
		name    string
		pos     int
		wantBuy bool
	}{
		{"orange unlimited-hold", game.GridPos(4, 0), true},
		{"brown multiple-buy", game.GridPos(5, 0), true},
		{"yellow no-cert-limit", game.GridPos(0, 0), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tc := testutil.NewContext(t)
			tc.Execute("variant 1830")
			tc.Execute("player Alice 5000")
			tc.Execute("player Bob 5000")
			tc.Execute("player Carol 5000")
			tc.Execute("player Dave 5000")
			tc.Execute("PRR par 90")
			comp := tc.State().Companies["PRR"]
			comp.MarketPos = c.pos
			tc.Execute("Alice buys 6 PRR @90 from PRR") // exactly 60%
			res := tc.Service().Execute(mustParse(t, "Alice buys 1 PRR @90 from PRR"))
			if c.wantBuy {
				if !res.Success {
					t.Fatalf("7th share must be allowed in this box: %s", res.Message)
				}
				if got := tc.State().GetSharesHeld("ALICE", "PRR"); got != 7 {
					t.Errorf("Alice shares: want 7, got %d", got)
				}
				return
			}
			if res.Success {
				t.Fatal("yellow box must keep the 60% holding cap")
			}
			if !strings.Contains(res.Message, "cannot hold more than 6") {
				t.Errorf("rejection must name the 6-share cap, got %q", res.Message)
			}
			if got := tc.State().GetSharesHeld("ALICE", "PRR"); got != 6 {
				t.Errorf("rejected buy must leave Alice at 6 shares, got %d", got)
			}
		})
	}
}

// Test1830PoolPurchaseBeforeFloat: shares already in the bank pool can be
// bought while the company is unfloated, at the market price, with the money
// going to the bank. The purchase does not change the 5 issued shares, so it
// cannot float the company; the later float still receives 10 × par ($900).
func Test1830PoolPurchaseBeforeFloat(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute("PRR par 90")
	tc.Execute("Alice buys 3 PRR @90 from PRR")
	tc.Execute("Bob buys 2 PRR @90 from PRR")
	tc.Execute("next SR")
	tc.Execute("Bob sells 2 PRR @90") // pool 2, value $90 → $76

	comp := tc.State().Companies["PRR"]
	if comp.Value != 76 {
		t.Fatalf("setup price: want $76, got $%d", comp.Value)
	}
	carolBefore := tc.State().Players["CAROL"].Cash
	totalBefore := totalCash(tc)
	bankBefore := tc.State().GetBankRemaining()

	res := tc.Service().Execute(mustParse(t, "Carol buys 2 PRR"))
	if !res.Success {
		t.Fatalf("pre-float bank pool purchase failed: %s", res.Message)
	}
	if got := tc.State().Players["CAROL"].Cash; got != carolBefore-2*76 { // 3000 - 152 = 2848
		t.Errorf("Carol cash: want %d, got %d", carolBefore-2*76, got)
	}
	if got := tc.State().GetPoolShares("PRR"); got != 0 {
		t.Errorf("pool after purchase: want 0, got %d", got)
	}
	if got := tc.State().GetSharesHeld("PRR", "PRR"); got != 5 {
		t.Errorf("IPO shares must stay 5: got %d", got)
	}
	if got := tc.State().GetSharesHeld("CAROL", "PRR"); got != 2 {
		t.Errorf("Carol shares: want 2, got %d", got)
	}
	if comp.Floated {
		t.Fatal("a pool purchase must not count as newly issued shares and float PRR")
	}
	if comp.Escrow != 450 || comp.Cash != 0 {
		t.Errorf("pool purchase must not touch escrow/treasury: want 450/0, got %d/%d", comp.Escrow, comp.Cash)
	}
	if got := totalCash(tc); got != totalBefore-152 {
		t.Errorf("money must leave the players for the bank: total cash want %d, got %d", totalBefore-152, got)
	}
	if got := tc.State().GetBankRemaining(); got != bankBefore+152 {
		t.Errorf("bank remaining: want %d, got %d", bankBefore+152, got)
	}
	if got := allSharesOf(tc.State(), "PRR"); got != 10 {
		t.Errorf("pool purchase must not create shares: want 10 total, got %d", got)
	}

	// The later IPO purchase reaches 6 issued shares and floats at 10 × par.
	res = tc.Service().Execute(mustParse(t, "Alice buys 1 PRR @90 from PRR"))
	if !res.Success {
		t.Fatalf("float purchase failed: %s", res.Message)
	}
	if !comp.Floated {
		t.Fatal("PRR must float at 6 of 10 issued shares")
	}
	if comp.Cash != 900 || comp.Escrow != 0 {
		t.Errorf("float treasury: want 900 escrow 0, got %d/%d", comp.Cash, comp.Escrow)
	}
	if got := tc.State().GetSharesHeld("PRR", "PRR"); got != 4 {
		t.Errorf("IPO after float: want 4, got %d", got)
	}
	if got := tc.State().GetSharesHeld("ALICE", "PRR"); got != 4 {
		t.Errorf("Alice after float: want 4, got %d", got)
	}
}

// Test1889PoolPurchaseBeforeFloat mirrors the 1830 rule for 1889: 4 issued
// shares, a pool purchase at the market price (¥70), no float, and the later
// 5th share floats at 10 × par (¥800).
func Test1889PoolPurchaseBeforeFloat(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute("PRR par 80")
	tc.Execute("Alice buys 2 PRR @80 from PRR")
	tc.Execute("Bob buys 2 PRR @80 from PRR")
	tc.Execute("next SR")
	tc.Execute("Bob sells 2 PRR @80") // pool 2, value ¥80 → ¥70

	comp := tc.State().Companies["PRR"]
	if comp.Value != 70 {
		t.Fatalf("setup price: want ¥70, got ¥%d", comp.Value)
	}
	carolBefore := tc.State().Players["CAROL"].Cash
	totalBefore := totalCash(tc)
	bankBefore := tc.State().GetBankRemaining()

	res := tc.Service().Execute(mustParse(t, "Carol buys 2 PRR"))
	if !res.Success {
		t.Fatalf("pre-float bank pool purchase failed: %s", res.Message)
	}
	if got := tc.State().Players["CAROL"].Cash; got != carolBefore-2*70 { // 3000 - 140 = 2860
		t.Errorf("Carol cash: want %d, got %d", carolBefore-2*70, got)
	}
	if got := tc.State().GetPoolShares("PRR"); got != 0 {
		t.Errorf("pool after purchase: want 0, got %d", got)
	}
	if got := tc.State().GetSharesHeld("PRR", "PRR"); got != 6 {
		t.Errorf("IPO shares must stay 6: got %d", got)
	}
	if got := tc.State().GetSharesHeld("CAROL", "PRR"); got != 2 {
		t.Errorf("Carol shares: want 2, got %d", got)
	}
	if comp.Floated {
		t.Fatal("a pool purchase must not float PRR at 4 issued shares")
	}
	if comp.Escrow != 320 || comp.Cash != 0 {
		t.Errorf("pool purchase must not touch escrow/treasury: want 320/0, got %d/%d", comp.Escrow, comp.Cash)
	}
	if got := totalCash(tc); got != totalBefore-140 {
		t.Errorf("total cash: want %d, got %d", totalBefore-140, got)
	}
	if got := tc.State().GetBankRemaining(); got != bankBefore+140 {
		t.Errorf("bank remaining: want %d, got %d", bankBefore+140, got)
	}
	if got := allSharesOf(tc.State(), "PRR"); got != 10 {
		t.Errorf("pool purchase must not create shares: want 10 total, got %d", got)
	}

	res = tc.Service().Execute(mustParse(t, "Alice buys 1 PRR @80 from PRR"))
	if !res.Success {
		t.Fatalf("float purchase failed: %s", res.Message)
	}
	if !comp.Floated {
		t.Fatal("PRR must float at 5 of 10 issued shares")
	}
	if comp.Cash != 800 || comp.Escrow != 0 {
		t.Errorf("float treasury: want 800 escrow 0, got %d/%d", comp.Cash, comp.Escrow)
	}
	if got := tc.State().GetSharesHeld("PRR", "PRR"); got != 5 {
		t.Errorf("IPO after float: want 5, got %d", got)
	}
}

// TestPreFloatPoolPurchaseWithoutPoolRejected verifies an unfloated company
// with no pool shares still rejects a bank buy with a helpful message and
// creates no shares.
func TestPreFloatPoolPurchaseWithoutPoolRejected(t *testing.T) {
	cases := []struct {
		name    string
		variant string
		par     int
		alice   int
		bob     int
		ipo     int
		escrow  int
	}{
		{"1830", "1830", 90, 3, 2, 5, 450},
		{"1889", "1889 Shikkoku", 80, 2, 2, 6, 320},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tc := testutil.NewContext(t)
			tc.Execute("variant " + c.variant)
			tc.Execute("player Alice 3000")
			tc.Execute("player Bob 3000")
			tc.Execute("player Carol 3000")
			tc.Execute(fmt.Sprintf("PRR par %d", c.par))
			tc.Execute(fmt.Sprintf("Alice buys %d PRR @%d from PRR", c.alice, c.par))
			tc.Execute(fmt.Sprintf("Bob buys %d PRR @%d from PRR", c.bob, c.par))
			before := allSharesOf(tc.State(), "PRR")

			res := tc.Service().Execute(mustParse(t, "Carol buys 1 PRR"))
			if res.Success {
				t.Fatal("pre-float bank buy with an empty pool must be rejected")
			}
			if !strings.Contains(res.Message, "bank pool") {
				t.Errorf("rejection must mention the bank pool, got %q", res.Message)
			}
			if !strings.Contains(res.Message, "from PRR") {
				t.Errorf("rejection must suggest the IPO command, got %q", res.Message)
			}
			if got := tc.State().GetPoolShares("PRR"); got != 0 {
				t.Errorf("rejected buy must leave the pool empty, got %d", got)
			}
			if got := tc.State().GetSharesHeld("PRR", "PRR"); got != c.ipo {
				t.Errorf("rejected buy must leave IPO at %d, got %d", c.ipo, got)
			}
			if got := tc.State().GetSharesHeld("CAROL", "PRR"); got != 0 {
				t.Errorf("rejected buy must leave Carol with 0 shares, got %d", got)
			}
			if got := allSharesOf(tc.State(), "PRR"); got != before || got != 10 {
				t.Errorf("rejected buy must not create shares: want %d (10), got %d", before, got)
			}
			comp := tc.State().Companies["PRR"]
			if comp.Floated {
				t.Fatal("rejected buy must not float PRR")
			}
			if comp.Escrow != c.escrow || comp.Cash != 0 {
				t.Errorf("rejected buy must not change escrow/treasury: want %d/0, got %d/%d", c.escrow, comp.Escrow, comp.Cash)
			}
		})
	}
}

// Test1830OperatingOrderGridTiebreak verifies the 1830 grid tie-breaks:
// equal value → higher column (further right) first; same column → lower row
// (further up) first; same cell → first-arrived (seniority). Row markets keep
// their higher-index-first order.
func Test1830OperatingOrderGridTiebreak(t *testing.T) {
	newComp := func(s *game.State, name string, value, pos int) *entity.Company {
		c := entity.NewCompany(name, 0, 10)
		c.Floated = true
		c.Value = value
		c.MarketPos = pos
		s.AddCompany(c)
		return c
	}

	t.Run("same column upper row first", func(t *testing.T) {
		s := game.NewState("order", "1830")
		newComp(s, "PRR", 67, game.GridPos(5, 6)) // R5C6 $67
		newComp(s, "NYC", 67, game.GridPos(6, 6)) // R6C6 $67
		s.SetupOperatingRound()
		if want := []string{"PRR", "NYC"}; !reflect.DeepEqual(s.ORQueue, want) {
			t.Errorf("ORQueue = %v, want %v (PRR is above NYC in column 6)", s.ORQueue, want)
		}
	})

	t.Run("different columns right first", func(t *testing.T) {
		s := game.NewState("order", "1830")
		newComp(s, "PRR", 50, game.GridPos(0, 8)) // column 8
		newComp(s, "NYC", 50, game.GridPos(4, 2)) // column 2
		s.SetupOperatingRound()
		if want := []string{"PRR", "NYC"}; !reflect.DeepEqual(s.ORQueue, want) {
			t.Errorf("ORQueue = %v, want %v (column 8 is right of column 2)", s.ORQueue, want)
		}
	})

	t.Run("same cell first arrived", func(t *testing.T) {
		s := game.NewState("order", "1830")
		prr := newComp(s, "PRR", 67, game.GridPos(5, 6))
		nyc := newComp(s, "NYC", 67, game.GridPos(5, 6))
		s.StampMarketPosition(prr)
		s.StampMarketPosition(nyc)
		s.SetupOperatingRound()
		if want := []string{"PRR", "NYC"}; !reflect.DeepEqual(s.ORQueue, want) {
			t.Errorf("ORQueue = %v, want %v (PRR arrived first)", s.ORQueue, want)
		}
	})

	t.Run("row market unchanged", func(t *testing.T) {
		s := game.NewState("order", "1846")
		newComp(s, "PRR", 100, 3)
		newComp(s, "NYC", 100, 5)
		s.SetupOperatingRound()
		if want := []string{"NYC", "PRR"}; !reflect.DeepEqual(s.ORQueue, want) {
			t.Errorf("ORQueue = %v, want %v (row market: higher index first)", s.ORQueue, want)
		}
	})
}

// allSharesOf totals every share record of a company (all owners).
func allSharesOf(s *game.State, company string) int {
	total := 0
	for _, share := range s.Shares {
		if share.Company == company {
			total += share.Count
		}
	}
	return total
}
