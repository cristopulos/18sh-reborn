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
		AvailableShares("PRR", 10) // the company's 10 issued shares, unchanged by the short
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

// TestPreFloatExplicitPricesCapitalize verifies explicit pre-float IPO prices
// are honored and the receiving channel gets exactly what the buyer paid.
func TestPreFloatExplicitPricesCapitalize(t *testing.T) {
	t.Run("1830 escrow", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1830")
		tc.Execute("player Alice 600")
		tc.Execute("player Bob 600")
		tc.Execute("PRR par 67")

		tc.Execute("Alice buys 2 PRR @100 from PRR")
		tc.Assert().PlayerCash("ALICE", 600-2*100)
		if escrow := tc.State().Companies["PRR"].Escrow; escrow != 2*100 {
			t.Errorf("escrow must record the paid price: want $%d, got $%d", 2*100, escrow)
		}

		// No @price: the default stays the par value.
		tc.Execute("Alice buys 1 PRR from PRR")
		tc.Assert().PlayerCash("ALICE", 600-2*100-67)
		if escrow := tc.State().Companies["PRR"].Escrow; escrow != 2*100+67 {
			t.Errorf("default price must be par: want escrow $%d, got $%d", 2*100+67, escrow)
		}
	})

	t.Run("1846 treasury", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1846")
		tc.Execute("player Alice 600")
		tc.Execute("player Bob 5000")
		tc.Execute("PRR par 60")

		// 1846 launch requires the two-share president certificate; the explicit
		// price is honored and the treasury receives what was paid.
		tc.Execute("Alice buys 2 PRR @120 from PRR")
		tc.Assert().PlayerCash("ALICE", 600-2*120)
		if cash := tc.State().Companies["PRR"].Cash; cash != 2*120 {
			t.Errorf("treasury must receive the paid price: want $240, got $%d", cash)
		}
		if !tc.State().Companies["PRR"].Floated {
			t.Fatal("the president certificate buy must float 1846")
		}

		// A later share with no @price defaults to par and capitalizes the
		// treasury by the paid price.
		tc.Execute("Bob buys 1 PRR from PRR")
		if cash := tc.State().Companies["PRR"].Cash; cash != 2*120+60 {
			t.Errorf("default price must be par: want treasury $%d, got $%d", 2*120+60, cash)
		}
	})
}

// TestPreFloatBankBuyRejected (R2-G1) verifies a pre-float bank buy is
// rejected with the IPO-channel hint. 1830 is the natural pre-float state now
// that 18USA par spawns its bank-pool shares immediately.
func TestPreFloatBankBuyRejected(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 90")

	recordsBefore := len(tc.State().Shares)

	if tc.ExecuteSilent("Alice buys 1 PRR @90") {
		t.Fatal("a bank buy before the float must be rejected")
	}
	res := tc.Service().Execute(mustParse(t, "Alice buys 1 PRR @90"))
	if res.Success {
		t.Fatal("expected a pre-float bank-buy failure")
	}
	if !contains(res.Message, "not floated") {
		t.Errorf("error should explain the float gate, got %q", res.Message)
	}
	if !contains(res.Message, "from PRR") {
		t.Errorf("error should hint the IPO channel, got %q", res.Message)
	}

	tc.Assert().
		PlayerShares("ALICE", "PRR", 0).
		PlayerCash("ALICE", 5000).
		TotalShares("PRR", 10). // par issued the IPO escrow
		President("PRR", "")
	if got := len(tc.State().Shares); got != recordsBefore {
		t.Errorf("a rejected buy must not create share records: %d → %d", recordsBefore, got)
	}

	// The IPO channel (`from PRR`) is legal before the float.
	tc.Execute("Alice buys 2 PRR @90 from PRR")
	tc.Assert().
		PlayerShares("ALICE", "PRR", 2).
		PlayerCash("ALICE", 4820)
}
