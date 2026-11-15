package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

func TestBuyShares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")

	// Buy from treasury
	tc.Execute("Alice buys 1 PRR @100 from PRR")

	tc.Assert().
		PlayerCash("ALICE", 500).
		PlayerShares("ALICE", "PRR", 1).
		TotalShares("PRR", 10). // All 10 shares still exist (9 in treasury + 1 with Alice)
		CompanyTreasury("PRR", 9)
}

func TestSellShares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("Alice buys 2 PRR @100 from PRR")

	tc.Execute("Alice sells 1 PRR @120")

	tc.Assert().
		PlayerCash("ALICE", 520).
		PlayerShares("ALICE", "PRR", 1)
}

func TestShortShares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("PRR revenue 10 keep") // mark as operated

	tc.Execute("Alice short 1 PRR @100")

	tc.Assert().
		PlayerCash("ALICE", 700).
		PlayerShares("ALICE", "PRR", 0). // shares are never negative now
		PlayerShorts("ALICE", "PRR", 1).
		TotalShorts("PRR", 1).
		AvailableShares("PRR", 0) // shorting must not inflate availability
}

func TestTransferCash(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")

	tc.Execute("Alice give 100 to Bob")

	tc.Assert().
		PlayerCash("ALICE", 500).
		PlayerCash("BOB", 700)
}

// TestPreFloatBuysRequirePar (T11) verifies pre-float IPO purchases are made
// at par in market variants (the 1830 grid rule; 1846/18USA IPO purchases are
// also at par by convention). Post-float treasury sales stay at market price.
func TestPreFloatBuysRequirePar(t *testing.T) {
	t.Run("1830 grid", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1830")
		tc.Execute("player Alice 600")
		tc.Execute("PRR par 67")

		// Non-par before float must be rejected — the company is only
		// credited par × count, so a higher price would mint phantom escrow
		// buying power.
		if tc.ExecuteSilent("Alice buys 2 PRR @100 from PRR") {
			t.Error("pre-float grid buys must be at par")
		}
		tc.Assert().PlayerCash("ALICE", 600)
		if escrow := tc.State().Companies["PRR"].Escrow; escrow != 0 {
			t.Errorf("a rejected buy must not create escrow, got $%d", escrow)
		}

		// At par the buy is escrowed at par × count.
		tc.Execute("Alice buys 2 PRR @67 from PRR")
		tc.Assert().PlayerCash("ALICE", 466)
		if escrow := tc.State().Companies["PRR"].Escrow; escrow != 134 {
			t.Errorf("expected escrow $134, got $%d", escrow)
		}
	})

	t.Run("1846 row", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1846")
		tc.Execute("player Alice 600")
		tc.Execute("player Bob 5000")
		tc.Execute("PRR par 60")

		if tc.ExecuteSilent("Alice buys 1 PRR @120 from PRR") {
			t.Error("pre-float row-market IPO buys must be at par")
		}
		tc.Assert().PlayerCash("ALICE", 600)

		// Post-float treasury sales keep the market price (no par gate).
		tc.Execute("Alice buys 2 PRR @60 from PRR") // president cert → float
		tc.Assert().PlayerCash("ALICE", 480)
		tc.Execute("Bob buys 1 PRR @80 from PRR")
		tc.Assert().PlayerCash("BOB", 4920)
	})
}

// Test18USABankBuyBeforeFloatRejected (R2-G1) verifies a pre-float bank buy
// cannot mint shares: 18USA issues its shares into the bank pool only at the
// explicit float, so before that the bank holds nothing and GetAvailableShares
// would otherwise report the full ShareSize.
func Test18USABankBuyBeforeFloatRejected(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")

	// setPar issues no shares — there is no bank record to buy from.
	tc.Assert().TotalShares("PRR", 0)
	recordsBefore := len(tc.State().Shares)

	if tc.ExecuteSilent("Alice buys 1 PRR @100") {
		t.Fatal("a bank buy before the float must be rejected")
	}
	res := tc.Service().Execute(mustParse(t, "Alice buys 1 PRR @100"))
	if res.Success {
		t.Fatal("expected a pre-float bank-buy failure")
	}
	if !contains(res.Message, "not floated") {
		t.Errorf("error should explain the float gate, got %q", res.Message)
	}

	tc.Assert().
		PlayerShares("ALICE", "PRR", 0).
		PlayerCash("ALICE", 5000).
		TotalShares("PRR", 0).
		President("PRR", "")
	if got := len(tc.State().Shares); got != recordsBefore {
		t.Errorf("a rejected buy must not create share records: %d → %d", recordsBefore, got)
	}

	// After the float the pool holds the shares and a bank buy works.
	tc.Execute("PRR float 0 10")
	tc.Assert().TotalShares("PRR", 10)
	tc.Execute("Alice buys 2 PRR @100")
	tc.Assert().
		PlayerShares("ALICE", "PRR", 2).
		PlayerCash("ALICE", 4800).
		President("PRR", "ALICE")
}
