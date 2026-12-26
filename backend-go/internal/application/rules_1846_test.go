package application_test

import (
	"encoding/json"
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

func new1846(t *testing.T, players ...string) *testutil.Context {
	t.Helper()
	tc := testutil.NewContext(t)
	tc.Execute("variant 1846")
	for _, name := range players {
		tc.Execute("player " + name + " 3000")
	}
	return tc
}

// Item 1: the treasury receives the retained amount plus the per-share
// dividend on its own treasury shares (rule 6.71).
func Test1846HalfDividendCreditsTreasuryShares(t *testing.T) {
	t.Run("6 treasury shares", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
		tc.Execute("PRR par 60")
		tc.Execute("Alice buys 2 PRR @60 from PRR")
		tc.Execute("Bob buys 2 PRR @60 from PRR") // 4 player-held, 6 treasury
		before := tc.State().Companies["PRR"].Cash
		aliceBefore := tc.State().Players["ALICE"].Cash
		bobBefore := tc.State().Players["BOB"].Cash

		tc.Execute("PRR revenue 250 half")

		// Retained 120 + distributed 130 @ $13/share. Treasury 120 + 6*13 = 198.
		if delta := tc.State().Companies["PRR"].Cash - before; delta != 198 {
			t.Errorf("half-dividend treasury delta: got +%d, want +198", delta)
		}
		if got := tc.State().Players["ALICE"].Cash - aliceBefore; got != 2*13 {
			t.Errorf("ALICE half dividend: got +%d, want +26", got)
		}
		if got := tc.State().Players["BOB"].Cash - bobBefore; got != 2*13 {
			t.Errorf("BOB half dividend: got +%d, want +26", got)
		}
		// Price movement still uses the distributed $130: 130 >= 2×$60 → 2 right.
		if got := tc.State().Companies["PRR"].Value; got != 80 {
			t.Errorf("half-dividend price: got $%d, want $80", got)
		}
	})

	t.Run("3 treasury shares", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
		tc.Execute("PRR par 60")
		tc.Execute("Alice buys 2 PRR @60 from PRR")
		tc.Execute("Bob buys 2 PRR @60 from PRR")
		tc.Execute("Carol buys 2 PRR @60 from PRR")
		tc.Execute("Dave buys 1 PRR @60 from PRR") // 7 player-held, 3 treasury
		before := tc.State().Companies["PRR"].Cash

		tc.Execute("PRR revenue 250 half")

		// 120 retained + 3*13 = 159.
		if delta := tc.State().Companies["PRR"].Cash - before; delta != 159 {
			t.Errorf("half-dividend treasury delta: got +%d, want +159", delta)
		}
	})
}

// Item 2: issue prices one column left, redeem one column right, explicit
// @price honoured, price does not move.
func Test1846IssueRedeemDefaultAndExplicitPrices(t *testing.T) {
	tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")
	tc.Execute("Bob buys 2 PRR @60 from PRR")
	tc.Execute("PRR revenue 60 dividend") // 60→70, operated
	comp := tc.State().Companies["PRR"]
	if comp.Value != 70 {
		t.Fatalf("setup price: got $%d, want $70", comp.Value)
	}

	// Issue 2 at default: one column left of $70 is $60 → +120.
	before := comp.Cash
	if !tc.ExecuteSilent("PRR sells 2 PRR") {
		t.Fatal("issue 2 shares must succeed")
	}
	if delta := tc.State().Companies["PRR"].Cash - before; delta != 120 {
		t.Errorf("default issue proceeds: got +%d, want +120", delta)
	}
	if got := tc.State().Companies["PRR"].Value; got != 70 {
		t.Errorf("issue must not move the price: got $%d, want $70", got)
	}

	// Explicit price honoured.
	before = tc.State().Companies["PRR"].Cash
	tc.Execute("PRR sells 1 PRR @55")
	if delta := tc.State().Companies["PRR"].Cash - before; delta != 55 {
		t.Errorf("explicit issue proceeds: got +%d, want +55", delta)
	}
	if got := tc.State().Companies["PRR"].Value; got != 70 {
		t.Errorf("explicit issue must not move the price: got $%d, want $70", got)
	}

	// Redeem 1 at default: one column right of $70 is $80 → -80.
	before = tc.State().Companies["PRR"].Cash
	if !tc.ExecuteSilent("PRR buys 1 PRR from BANK") {
		t.Fatal("redeem 1 share must succeed")
	}
	if delta := tc.State().Companies["PRR"].Cash - before; delta != -80 {
		t.Errorf("default redeem cost: got %+d, want -80", delta)
	}
	if got := tc.State().Companies["PRR"].Value; got != 70 {
		t.Errorf("redeem must not move the price: got $%d, want $70", got)
	}

	// Explicit redeem price honoured.
	before = tc.State().Companies["PRR"].Cash
	tc.Execute("PRR buys 1 PRR from BANK @65")
	if delta := tc.State().Companies["PRR"].Cash - before; delta != -65 {
		t.Errorf("explicit redeem cost: got %+d, want -65", delta)
	}
	if got := tc.State().Companies["PRR"].Value; got != 70 {
		t.Errorf("explicit redeem must not move the price: got $%d, want $70", got)
	}

	// At $550 a default redemption pays $600.
	tc.Execute("PRR cash +1000")
	tc.Execute("PRR value 550")
	if got := tc.State().Companies["PRR"].Value; got != 550 {
		t.Fatalf("setup price: got $%d, want $550", got)
	}
	before = tc.State().Companies["PRR"].Cash
	tc.Execute("PRR buys 1 PRR from BANK")
	if delta := tc.State().Companies["PRR"].Cash - before; delta != -600 {
		t.Errorf("redeem at $550: got %+d, want -600", delta)
	}
	if got := tc.State().Companies["PRR"].Value; got != 550 {
		t.Errorf("redeem at $550 must not move the price: got $%d, want $550", got)
	}
}

// Item 2b: issue limit = player-held shares − pool shares.
func Test1846IssueLimit(t *testing.T) {
	tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR") // president, floats
	tc.Execute("Bob buys 2 PRR @60 from PRR")
	tc.Execute("Carol buys 2 PRR @60 from PRR") // 6 player-held, 0 pool
	tc.Execute("PRR revenue 60 dividend")       // operated
	tc.Execute("Carol sells 2 PRR @70")         // 4 player-held, 2 pool → max issue 2

	if tc.ExecuteSilent("PRR sells 3 PRR") {
		t.Error("issuing 3 shares must be rejected: player-held 4 − pool 2 = 2")
	}
	res := tc.Service().Execute(mustParse(t, "PRR sells 3 PRR"))
	if res.Success || !strings.Contains(res.Message, "2") {
		t.Errorf("issue-limit message should state the maximum 2, got %q", res.Message)
	}
	if got := tc.State().GetPoolShares("PRR"); got != 2 {
		t.Errorf("rejected issue must not change the pool: got %d, want 2", got)
	}
	if !tc.ExecuteSilent("PRR sells 2 PRR") {
		t.Fatal("issuing 2 shares at the limit must succeed")
	}
	if got := tc.State().GetPoolShares("PRR"); got != 4 {
		t.Errorf("pool after issuing 2: got %d, want 4", got)
	}
}

// Item 2c: issue is allowed before the corporation has operated, more than once
// in the round, and in every operating round.
func Test1846IssueAllowedBeforeOperatingAndEveryOR(t *testing.T) {
	tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")
	tc.Execute("Bob buys 2 PRR @60 from PRR") // 4 player-held, 6 treasury, cash 240
	tc.Execute("next OR")                     // OR 1.1, PRR has not operated
	if tc.State().Companies["PRR"].Operated {
		t.Fatal("setup: PRR must not have operated")
	}
	before := tc.State().Companies["PRR"].Cash
	if !tc.ExecuteSilent("PRR sells 1 PRR") {
		t.Fatal("issue must be allowed before the corporation has operated")
	}
	if delta := tc.State().Companies["PRR"].Cash - before; delta != 50 {
		t.Errorf("issue at $60 (one left = $50): got +%d, want +50", delta)
	}
	// A second issue in the same OR must not be blocked by the old bundle gate.
	if !tc.ExecuteSilent("PRR sells 1 PRR") {
		t.Fatal("a second issue in the same round must be allowed")
	}
	tc.Execute("next OR") // OR 1.2
	before = tc.State().Companies["PRR"].Cash
	if !tc.ExecuteSilent("PRR sells 1 PRR") {
		t.Fatal("issue must be allowed in a later operating round")
	}
	if delta := tc.State().Companies["PRR"].Cash - before; delta != 50 {
		t.Errorf("issue in OR 1.2: got +%d, want +50", delta)
	}
	if got := tc.State().Companies["PRR"].Value; got != 60 {
		t.Errorf("issue must not move the price: got $%d, want $60", got)
	}

	// If the default issue price would be $0 (price $10), reject.
	tc2 := new1846(t, "Alice", "Bob")
	tc2.Execute("PRR par 60")
	tc2.Execute("Alice buys 2 PRR @60 from PRR")
	tc2.Execute("PRR value 10")
	if tc2.ExecuteSilent("PRR sells 1 PRR") {
		t.Error("default issue at $10 would pay $0 and must be rejected")
	}
	if got := tc2.State().GetPoolShares("PRR"); got != 0 {
		t.Errorf("rejected $0 issue must not move shares: pool %d, want 0", got)
	}
	// An explicit price is still honoured.
	if !tc2.ExecuteSilent("PRR sells 1 PRR @10") {
		t.Error("explicit @price must be honoured even at $10")
	}
}

// Item 3: certificate limit by corporations in play, including unlaunched,
// minus closed corporations.
func Test1846CertLimitCountsUnlaunchedAndClosedCorps(t *testing.T) {
	tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
	for _, co := range []string{"PRR", "NYC", "B&O", "C&O", "ERIE", "GT"} {
		tc.Execute(co + " par 60")
	}
	if got := tc.State().CertLimitNow(); got != 12 {
		t.Errorf("4 players, 6 in play (none floated): limit %d, want 12", got)
	}
	if got := tc.State().CertLimit; got != 12 {
		t.Errorf("stored cert limit: got %d, want 12", got)
	}
	for _, co := range []string{"PRR", "NYC", "B&O"} {
		tc.Execute("Alice buys 2 " + co + " @60 from " + co)
	}
	if got := tc.State().CertLimitNow(); got != 12 {
		t.Errorf("floating a corporation must not change the limit: got %d, want 12", got)
	}

	tc.Execute("close GT") // one closed → 5 in play → 10
	if got := tc.State().CertLimitNow(); got != 10 {
		t.Errorf("after one closure: limit %d, want 10", got)
	}
	if got := tc.State().CertLimit; got != 10 {
		t.Errorf("stored cert limit after close: got %d, want 10", got)
	}
	if got := tc.State().Takeovers; len(got) != 1 || got[0].Company != "GT" || got[0].By != "" {
		t.Errorf("the map must learn that GT closed, got %v", got)
	}
	if clone := tc.State().Clone(); clone.ClosedCorps != 1 {
		t.Errorf("clone ClosedCorps = %d, want 1", clone.ClosedCorps)
	}
	raw, err := json.Marshal(tc.State())
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	var loaded game.State
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	loaded.Migrate()
	if loaded.ClosedCorps != 1 {
		t.Errorf("save/load ClosedCorps = %d, want 1", loaded.ClosedCorps)
	}
	if got := loaded.CertLimitNow(); got != 10 {
		t.Errorf("loaded cert limit: got %d, want 10", got)
	}

	// A legacy save without closedCorps loads with 0.
	legacy := `{"gameName":"old","gameVariant":"1846","players":{"ALICE":{"name":"ALICE"},"BOB":{"name":"BOB"},"CAROL":{"name":"CAROL"},"DAVE":{"name":"DAVE"}},"companies":{},"shares":[],"playerCount":4,"certLimit":8}`
	var old game.State
	if err := json.Unmarshal([]byte(legacy), &old); err != nil {
		t.Fatalf("unmarshal legacy: %v", err)
	}
	old.Migrate()
	if old.ClosedCorps != 0 {
		t.Errorf("legacy ClosedCorps = %d, want 0", old.ClosedCorps)
	}

	tc.Execute("close ERIE") // closed 2 → 4 in play → 8
	if got := tc.State().CertLimitNow(); got != 8 {
		t.Errorf("after two closures: limit %d, want 8", got)
	}
	if undo := tc.Service().Undo(); !undo.Success {
		t.Fatalf("undo close failed: %s", undo.Message)
	}
	restored := tc.Service().GetState()
	if got := restored.CertLimitNow(); got != 10 {
		t.Errorf("undo restores one closure: limit %d, want 10", got)
	}
	if _, ok := restored.Companies["ERIE"]; !ok {
		t.Error("undo must restore the closed corporation")
	}
}

// Starting corporation counts by player count (5, 5, 6, 7).
func Test1846CertLimitStartingCorpsByPlayerCount(t *testing.T) {
	cases := []struct {
		players []string
		want    int
	}{
		{[]string{"Alice", "Bob"}, 19},
		{[]string{"Alice", "Bob", "Carol"}, 14},
		{[]string{"Alice", "Bob", "Carol", "Dave"}, 12},
		{[]string{"Alice", "Bob", "Carol", "Dave", "Eve"}, 11},
	}
	for _, c := range cases {
		tc := new1846(t, c.players...)
		tc.Execute("PRR par 60")
		if got := tc.State().CertLimitNow(); got != c.want {
			t.Errorf("%d players: limit %d, want %d", len(c.players), got, c.want)
		}
	}
}

// Item 4: end-of-SR pool drop is ONE column total for 1846, not per share.
func Test1846PoolDropIsOneColumnTotal(t *testing.T) {
	tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")
	tc.Execute("Bob buys 2 PRR @60 from PRR")
	tc.Execute("Carol buys 2 PRR @60 from PRR")
	tc.Execute("Dave buys 2 PRR @60 from PRR")
	tc.Execute("PRR revenue 60 dividend") // operated, 60→70
	tc.Execute("next SR")
	tc.Execute("Bob sells 1 PRR @70") // non-president, price stays 70
	tc.Execute("Carol sells 1 PRR @70")
	tc.Execute("PRR value 70")
	if pool := tc.State().GetPoolShares("PRR"); pool != 2 {
		t.Fatalf("setup pool shares: got %d, want 2", pool)
	}

	tc.Execute("next OR") // SR→OR: one column left total 70→60
	if got := tc.State().Companies["PRR"].Value; got != 60 {
		t.Errorf("pool drop with 2 pool shares: got $%d, want $60 (one column)", got)
	}
}

// Item 5: launch requires the two-share president certificate.
func Test1846LaunchRequiresPresidentCertificate(t *testing.T) {
	tc := new1846(t, "Alice", "Bob")
	tc.Execute("PRR par 60")

	if tc.ExecuteSilent("Alice buys 1 PRR @60 from PRR") {
		t.Error("pre-launch 1-share purchase must be rejected")
	}
	res := tc.Service().Execute(mustParse(t, "Alice buys 1 PRR @60 from PRR"))
	if res.Success {
		t.Fatal("pre-launch 1-share purchase must fail")
	}
	if !strings.Contains(strings.ToLower(res.Message), "president") {
		t.Errorf("message should explain the president certificate requirement, got %q", res.Message)
	}
	if tc.ExecuteSilent("Bob buys 1 PRR @60 from PRR") {
		t.Error("another pre-launch 1-share purchase must be rejected")
	}
	if comp := tc.State().Companies["PRR"]; comp.Floated || comp.President != "" {
		t.Fatalf("rejected purchases must not launch: floated=%v president=%q", comp.Floated, comp.President)
	}

	if !tc.ExecuteSilent("Alice buys 2 PRR @60 from PRR") {
		t.Fatal("buying the two-share president certificate must launch")
	}
	if comp := tc.State().Companies["PRR"]; !comp.Floated || comp.President != "ALICE" {
		t.Fatalf("after launch: floated=%v president=%q", comp.Floated, comp.President)
	}
	if !tc.ExecuteSilent("Bob buys 1 PRR @60 from PRR") {
		t.Error("after launch a 1-share purchase must be allowed")
	}
}

// Item 6: the president may sell in SR1; non-presidents still need operation.
func Test1846PresidentMaySellInFirstStockRound(t *testing.T) {
	tc := new1846(t, "Alice", "Bob", "Carol")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")
	tc.Execute("Alice buys 1 PRR @60 from PRR") // 3 shares, keeps pres cert
	tc.Execute("Bob buys 2 PRR @60 from PRR")

	if tc.ExecuteSilent("Bob sells 1 PRR @60") {
		t.Error("non-president must not sell before the corporation has operated")
	}
	if !tc.ExecuteSilent("Alice sells 1 PRR @60") {
		t.Fatal("president must be allowed to sell in the first stock round")
	}
	if got := tc.State().GetSharesHeld("ALICE", "PRR"); got != 2 {
		t.Errorf("ALICE shares after sale: got %d, want 2", got)
	}
	if got := tc.State().Companies["PRR"].Value; got != 50 {
		t.Errorf("president sale in SR1: price got $%d, want $50", got)
	}
	if tc.State().Companies["PRR"].Operated {
		t.Fatal("setup: PRR must not have operated yet")
	}
	// After operating, a non-president may sell.
	tc.Execute("PRR revenue 60 dividend")
	if !tc.ExecuteSilent("Bob sells 1 PRR @60") {
		t.Error("non-president may sell after the corporation has operated")
	}
}

// Item 7: 50% pool cap, no same-SR rebuy, president certificate successor and
// 5.24 presidency change.
func Test1846SaleLimits(t *testing.T) {
	t.Run("50% pool cap", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
		tc.Execute("PRR par 60")
		tc.Execute("Alice buys 2 PRR @60 from PRR")
		tc.Execute("Bob buys 2 PRR @60 from PRR")
		tc.Execute("Carol buys 2 PRR @60 from PRR")
		tc.Execute("Dave buys 2 PRR @60 from PRR")
		tc.Execute("PRR revenue 60 dividend") // operated
		tc.Execute("Bob sells 2 PRR @70")
		tc.Execute("Carol sells 2 PRR @70") // pool 4
		if tc.ExecuteSilent("Dave sells 2 PRR @70") {
			t.Error("pool would hold 6 > 50% (5); sale must be rejected")
		}
		if got := tc.State().GetPoolShares("PRR"); got != 4 {
			t.Errorf("rejected sale must leave pool at 4, got %d", got)
		}
		if !tc.ExecuteSilent("Dave sells 1 PRR @70") {
			t.Error("pool at exactly 5 (50%) must be allowed")
		}
		if got := tc.State().GetPoolShares("PRR"); got != 5 {
			t.Errorf("pool after 50%% sale: got %d, want 5", got)
		}
	})

	t.Run("no rebuy in same stock round", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob", "Carol")
		tc.Execute("PRR par 60")
		tc.Execute("Alice buys 2 PRR @60 from PRR")
		tc.Execute("Bob buys 2 PRR @60 from PRR")
		tc.Execute("PRR revenue 60 dividend") // operated, price 70
		tc.Execute("Bob sells 1 PRR @70")
		if tc.ExecuteSilent("Bob buys 1 PRR @70 from BANK") {
			t.Error("a player who sold a company this stock round may not buy it back")
		}
		if got := tc.State().GetPoolShares("PRR"); got != 1 {
			t.Errorf("rejected rebuy must leave pool at 1, got %d", got)
		}
		tc.Execute("next SR")
		if !tc.ExecuteSilent("Bob buys 1 PRR @70 from BANK") {
			t.Error("the next stock round must allow buying the company again")
		}
	})

	t.Run("president certificate needs a successor", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob")
		tc.Execute("PRR par 60")
		tc.Execute("Alice buys 2 PRR @60 from PRR") // only president holds shares
		if tc.ExecuteSilent("Alice sells 1 PRR @60") {
			t.Error("president may not drop below the 2-share certificate without another holder")
		}
		if tc.ExecuteSilent("Alice sells 2 PRR @60") {
			t.Error("president certificate may not enter the pool with no successor")
		}
		if got := tc.State().GetPoolShares("PRR"); got != 0 {
			t.Errorf("rejected sale must leave pool at 0, got %d", got)
		}
	})

	t.Run("NYC example", func(t *testing.T) {
		// 3 players: the president holds 20%, two others 20% each, 40% in the
		// pool; the president sells one share, keeping the 2-share certificate.
		tc := new1846(t, "Alice", "Bob", "Carol")
		tc.Execute("PRR par 60")
		tc.Execute("Alice buys 4 PRR @60 from PRR") // Alice 4 (president on first 2)
		tc.Execute("Bob buys 3 PRR @60 from PRR")
		tc.Execute("Carol buys 3 PRR @60 from PRR")
		tc.Execute("PRR revenue 60 dividend") // operated, 60→70
		tc.Execute("Bob sells 1 PRR @70")
		tc.Execute("Carol sells 1 PRR @70")
		tc.Execute("Alice sells 2 PRR @70") // 4→2; pool 4; president stays Alice (ties)
		if pool := tc.State().GetPoolShares("PRR"); pool != 4 {
			t.Fatalf("setup pool: got %d, want 4", pool)
		}
		if got := tc.State().Companies["PRR"].President; got != "ALICE" {
			t.Fatalf("setup president: got %q, want ALICE", got)
		}
		if got := tc.State().Companies["PRR"].Value; got != 60 {
			t.Fatalf("setup price: got $%d, want $60", got)
		}

		if !tc.ExecuteSilent("Alice sells 1 PRR @60") {
			t.Fatal("NYC example: president sale must be allowed")
		}
		if got := tc.State().GetPoolShares("PRR"); got != 5 {
			t.Errorf("pool after president sale: got %d, want 5", got)
		}
		if got := tc.State().Companies["PRR"].President; got != "BOB" {
			t.Errorf("first player clockwise from Alice should become president: got %q, want BOB", got)
		}
		if got := tc.State().GetSharesHeld("ALICE", "PRR"); got != 1 {
			t.Errorf("ALICE shares: got %d, want 1", got)
		}
		if got := tc.State().Companies["PRR"].Value; got != 50 {
			t.Errorf("price down one: got $%d, want $50", got)
		}
	})

	t.Run("sale drops president below another holder", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
		tc.Execute("PRR par 60")
		tc.Execute("Alice buys 4 PRR @60 from PRR") // 4 shares (floats on first 2)
		tc.Execute("Bob buys 3 PRR @60 from PRR")
		tc.Execute("Carol buys 2 PRR @60 from PRR")
		tc.Execute("Dave buys 1 PRR @60 from PRR")
		tc.Execute("PRR revenue 60 dividend") // operated, price 70
		if !tc.ExecuteSilent("Alice sells 2 PRR @70") {
			t.Fatal("sale leaving Alice at 2 below Bob's 3 must be allowed")
		}
		if got := tc.State().Companies["PRR"].President; got != "BOB" {
			t.Errorf("presidency should transfer to BOB: got %q", got)
		}
		if got := tc.State().GetSharesHeld("ALICE", "PRR"); got != 2 {
			t.Errorf("ALICE shares: got %d, want 2", got)
		}
		if got := tc.State().Companies["PRR"].Value; got != 60 {
			t.Errorf("president sale moves one left: got $%d, want $60", got)
		}
	})
}

// Item 8: the same corporation may be sold again later in the same stock round,
// and each president sale command moves the price one column left.
func Test1846RepeatSalesSameStockRound(t *testing.T) {
	if game.ProfileFor("1846").Market.MustSellInBlocks {
		t.Error("1846 MustSellInBlocks must be off")
	}
	tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")
	tc.Execute("Alice buys 1 PRR @60 from PRR")
	tc.Execute("Bob buys 2 PRR @60 from PRR")
	tc.Execute("PRR revenue 60 dividend") // operated, 60→70
	tc.Execute("next SR")

	if !tc.ExecuteSilent("Alice sells 1 PRR @70") {
		t.Fatal("first sale in the stock round must succeed")
	}
	if got := tc.State().Companies["PRR"].Value; got != 60 {
		t.Errorf("first president sale: got $%d, want $60", got)
	}
	if !tc.ExecuteSilent("Alice sells 1 PRR @60") {
		t.Fatal("selling the same corporation again in the same stock round must be allowed")
	}
	if got := tc.State().Companies["PRR"].Value; got != 50 {
		t.Errorf("second president sale: got $%d, want $50 (one column per sale command)", got)
	}
}

// Item 9: closed privates stop counting toward the certificate limit.
func Test1846ClosedPrivateStopsCountingForCerts(t *testing.T) {
	t.Run("1846", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob")
		tc.Execute("buy C&WI Alice") // 1 cert
		tc.Execute("PRR par 60")
		tc.Execute("Alice buys 2 PRR @60 from PRR") // president cert = 1 cert
		if got := tc.State().GetCertCount("ALICE"); got != 2 {
			t.Fatalf("cert count before: got %d, want 2", got)
		}
		tc.Execute("closeprivates")
		if !tc.State().GetPrivate("C&WI").Closed {
			t.Fatal("C&WI should be closed")
		}
		if got := tc.State().GetCertCount("ALICE"); got != 1 {
			t.Errorf("closed private must not count: got %d, want 1", got)
		}
	})

	t.Run("1830", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1830")
		tc.Execute("player Alice 1000")
		tc.Execute("player Bob 1000")
		tc.Execute("buy SVN Alice")
		if got := tc.State().GetCertCount("ALICE"); got != 1 {
			t.Fatalf("cert count before: got %d, want 1", got)
		}
		tc.Execute("closeprivates")
		if got := tc.State().GetCertCount("ALICE"); got != 0 {
			t.Errorf("closed private must not count: got %d, want 0", got)
		}
	})
}

// Item 10: 1846 prices may fall to $0, closing the corporation immediately.
func Test1846ZeroPriceClosesCorporation(t *testing.T) {
	t.Run("withhold closes mid-round and undo restores", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
		tc.Execute("PRR par 60")
		tc.Execute("NYC par 60")
		tc.Execute("Alice buys 2 PRR @60 from PRR") // PRR cash 120, floated
		tc.Execute("Bob buys 2 NYC @60 from NYC")   // NYC floated
		tc.Execute("PRR value 10")                  // idx 1 ($10)
		tc.Execute("buy C&WI Alice")
		tc.State().GetPrivate("C&WI").Owner = "PRR" // corporate-owned private

		tc.Execute("next OR") // OR 1.1, reverse order → PRR ($10) before NYC ($60)
		if got := tc.State().ActiveCompany; got != "PRR" {
			t.Fatalf("setup active company: got %q, want PRR", got)
		}
		bankBefore := tc.State().GetBankRemaining()

		res := tc.Service().Execute(mustParse(t, "PRR revenue 0 keep"))
		if !res.Success {
			t.Fatalf("revenue keep failed: %s", res.Message)
		}
		if _, ok := tc.State().Companies["PRR"]; ok {
			t.Fatal("PRR reaching $0 must be closed immediately")
		}
		if tc.State().GetPrivate("C&WI") != nil {
			t.Error("the corporation's private companies must be removed with it")
		}
		for _, sh := range tc.State().Shares {
			if sh.Company == "PRR" {
				t.Errorf("closed corporation's share record survived: %+v", sh)
			}
		}
		if got := tc.State().GetBankRemaining() - bankBefore; got != 120 {
			t.Errorf("treasury to bank: bank remaining moved %+d, want +120", got)
		}
		if got := tc.State().CertLimitNow(); got != 10 {
			t.Errorf("certificate limit after closure: got %d, want 10", got)
		}
		for _, name := range tc.State().ORQueue {
			if name == "PRR" {
				t.Errorf("closed PRR must leave the operating queue: %v", tc.State().ORQueue)
			}
		}
		if got := tc.State().ActiveCompany; got != "NYC" {
			t.Errorf("active company after closure: got %q, want NYC", got)
		}

		if undo := tc.Service().Undo(); !undo.Success {
			t.Fatalf("undo failed: %s", undo.Message)
		}
		restored := tc.Service().GetState()
		comp := restored.Companies["PRR"]
		if comp == nil || comp.Value != 10 || comp.MarketPos != 1 {
			t.Errorf("undo must restore PRR @ $10 (pos 1), got %+v", comp)
		}
		if p := restored.GetPrivate("C&WI"); p == nil || p.Owner != "PRR" {
			t.Errorf("undo must restore the corporate private, got %+v", p)
		}
		if restored.ClosedCorps != 0 {
			t.Errorf("undo must restore closed count 0, got %d", restored.ClosedCorps)
		}
		if restored.CertLimitNow() != 12 {
			t.Errorf("undo cert limit: got %d, want 12", restored.CertLimitNow())
		}
		if restored.ActiveCompany != "PRR" {
			t.Errorf("undo active company: got %q, want PRR", restored.ActiveCompany)
		}
		found := false
		for _, name := range restored.ORQueue {
			if name == "PRR" {
				found = true
			}
		}
		if !found {
			t.Errorf("undo must restore PRR to the operating queue: %v", restored.ORQueue)
		}
	})

	t.Run("president sale to $0 closes", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob")
		tc.Execute("PRR par 60")
		tc.Execute("Alice buys 2 PRR @60 from PRR")
		tc.Execute("Bob buys 2 PRR @60 from PRR")
		tc.Execute("PRR value 10")
		aliceBefore := tc.State().Players["ALICE"].Cash
		if !tc.ExecuteSilent("Alice sells 1 PRR @10") {
			t.Fatal("sale from $10 to $0 should complete and then close the corporation")
		}
		if _, ok := tc.State().Companies["PRR"]; ok {
			t.Error("PRR must close when the president's sale drops it to $0")
		}
		if got := tc.State().Players["ALICE"].Cash - aliceBefore; got != 10 {
			t.Errorf("seller is paid the sale price: got +%d, want +10", got)
		}
		if got := tc.State().CertLimitNow(); got != 16 { // 2p: 5→4 in play
			t.Errorf("2-player limit after closure: got %d, want 16", got)
		}
	})

	t.Run("end-of-SR pool drop to $0 closes", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
		tc.Execute("PRR par 60")
		tc.Execute("Alice buys 2 PRR @60 from PRR")
		tc.Execute("Bob buys 2 PRR @60 from PRR")
		tc.Execute("PRR revenue 60 dividend") // operated
		tc.Execute("next SR")
		tc.Execute("Bob sells 1 PRR @70") // pool 1
		tc.Execute("PRR value 10")
		tc.Execute("next OR") // pool drop $10 → $0
		if _, ok := tc.State().Companies["PRR"]; ok {
			t.Error("PRR must close when the end-of-SR pool drop reaches $0")
		}
		if got := tc.State().CertLimitNow(); got != 10 {
			t.Errorf("certificate limit after pool-drop closure: got %d, want 10", got)
		}
		for _, name := range tc.State().ORQueue {
			if name == "PRR" {
				t.Errorf("closed PRR must not be in the queue: %v", tc.State().ORQueue)
			}
		}
	})
}

// The manual close command shares the closure rules (privates, cert limit).
func Test1846CloseCommandRemovesPrivatesAndLowersCertLimit(t *testing.T) {
	tc := new1846(t, "Alice", "Bob", "Carol", "Dave")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")
	tc.Execute("buy C&WI Alice")
	tc.State().GetPrivate("C&WI").Owner = "PRR"
	tc.Execute("close PRR")
	if _, ok := tc.State().Companies["PRR"]; ok {
		t.Fatal("close must remove PRR")
	}
	if tc.State().GetPrivate("C&WI") != nil {
		t.Error("close must remove the corporation's private companies")
	}
	if got := tc.State().CertLimitNow(); got != 10 {
		t.Errorf("cert limit after close: got %d, want 10", got)
	}
}

// Item 11: IC receives its par price from the bank once, when launched.
func Test1846ICLaunchBonusOnce(t *testing.T) {
	tc := new1846(t, "Alice", "Bob")
	tc.Execute("IC par 80")
	tc.Execute("Alice buys 2 IC @80 from IC")
	if !tc.State().Companies["IC"].Floated {
		t.Fatal("IC should launch on the president certificate")
	}
	if got := tc.State().Companies["IC"].Cash; got != 240 {
		t.Errorf("IC launch treasury: got $%d, want $240 (2×$80 + $80 bonus)", got)
	}
	tc.Execute("Bob buys 1 IC @80 from IC")
	if got := tc.State().Companies["IC"].Cash; got != 320 {
		t.Errorf("later purchase must not add another bonus: got $%d, want $320", got)
	}
	// A different corporation gets no bonus.
	tc.Execute("PRR par 80")
	tc.Execute("Alice buys 2 PRR @80 from PRR")
	if got := tc.State().Companies["PRR"].Cash; got != 160 {
		t.Errorf("PRR launch treasury: got $%d, want $160 (no bonus)", got)
	}
}

// Item 12: OR 1.1 operates in reverse price order, ties in usual order; later
// rounds are normal.
func Test1846FirstOperatingRoundReverseOrder(t *testing.T) {
	tc := new1846(t, "Alice", "Bob", "Carol")
	tc.Execute("GT par 60")
	tc.Execute("NYC par 80")
	tc.Execute("IC par 80")
	tc.Execute("Alice buys 2 GT @60 from GT")
	tc.Execute("Bob buys 2 NYC @80 from NYC")
	tc.Execute("Carol buys 2 IC @80 from IC")

	tc.Execute("next OR") // OR 1.1: reverse price order, ties keep usual order
	want := []string{"GT", "NYC", "IC"}
	if got := tc.State().ORQueue; len(got) != len(want) {
		t.Fatalf("OR 1.1 queue = %v, want %v", got, want)
	} else {
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("OR 1.1 queue = %v, want %v", got, want)
			}
		}
	}
	if got := tc.State().ActiveCompany; got != "GT" {
		t.Errorf("OR 1.1 active company = %q, want GT", got)
	}

	tc.Execute("next OR") // OR 1.2: normal price order (descending), tie seniority
	want2 := []string{"NYC", "IC", "GT"}
	if got := tc.State().ORQueue; len(got) != len(want2) {
		t.Fatalf("OR 1.2 queue = %v, want %v", got, want2)
	} else {
		for i := range want2 {
			if got[i] != want2[i] {
				t.Fatalf("OR 1.2 queue = %v, want %v", got, want2)
			}
		}
	}
}

// Item 13: MS and Big 4 score at list price ($60/$40), not face value.
func Test1846MinorPrivatesScoreAtListPrice(t *testing.T) {
	t.Run("Michigan Southern", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob")
		tc.Execute("buy MS Alice") // pays 140, list price 60
		tc.Execute("end_game")
		if got := tc.State().FinalScores["ALICE"]; got != 3000-140+60 {
			t.Errorf("MS final score: got %d, want %d", got, 3000-140+60)
		}
	})
	t.Run("Big 4", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob")
		tc.Execute("buy BIG4 Alice") // pays 100, list price 40
		tc.Execute("end_game")
		if got := tc.State().FinalScores["ALICE"]; got != 3000-100+40 {
			t.Errorf("Big 4 final score: got %d, want %d", got, 3000-100+40)
		}
	})
	t.Run("both", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob")
		tc.Execute("buy MS Alice")
		tc.Execute("buy BIG4 Alice")
		tc.Execute("end_game")
		if got := tc.State().FinalScores["ALICE"]; got != 3000-140-100+60+40 {
			t.Errorf("MS+Big4 final score: got %d, want %d", got, 3000-140-100+60+40)
		}
	})
}
