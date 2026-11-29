package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

// TestMergeTwoPlusTwoPresidentCollapse pins the 2026-11-29 table report: when
// one player is president of BOTH merging 2-share corporations (and holds all
// four shares across the pair), the merged 5-share company must give him the
// president certificate (2 shares = 40%) — not accumulate his converted
// claims into an 80% stake. The surplus collapses into the survivor's
// treasury so the company still totals exactly 5 shares.
func TestMergeTwoPlusTwoPresidentCollapse(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("Alice buys 2 PRR @100 from PRR")
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 2")
	tc.Execute("Alice buys 2 B&O @100 from B&O")

	tc.Execute("next MA")
	res := tc.Service().Execute(mustParse(t, "merge PRR + B&O"))
	if !res.Success {
		t.Fatalf("merge failed: %s", res.Message)
	}

	tc.Assert().
		CompanyShareSize("B&O", 5).
		President("B&O", "ALICE").
		PlayerShares("ALICE", "B&O", 2). // the 40% cert — not 4
		PlayerShares("BOB", "B&O", 0)
	if held := tc.State().GetSharesHeld("B&O", "B&O"); held != 3 {
		t.Errorf("president's surplus must collapse to the treasury: want 3, got %d", held)
	}
	if total := tc.State().GetTotalSharesHeld("B&O"); total != 5 {
		t.Errorf("merged company must total 5 shares, got %d", total)
	}
}

// TestBuyFromPoolSource: the bank pool is buyable via the "from POOL" source
// spelling (2026-11-29 table report — "from POOL" was rejected while "from
// BANK" worked; both name the same channel).
func TestBuyFromPoolSource(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 4 PRR @100 from PRR")
	tc.Execute("Bob buys 3 PRR @100 from PRR")

	if !tc.ExecuteSilent("Alice sells 1 PRR @100") {
		t.Fatalf("sell to the pool failed")
	}

	// The identical purchase through the POOL spelling must succeed.
	res := tc.Service().Execute(mustParse(t, "Bob buys 1 PRR @100 from POOL"))
	if !res.Success {
		t.Fatalf("buy from POOL rejected: %s", res.Message)
	}
	tc.Assert().PlayerShares("BOB", "PRR", 4)
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Errorf("pool share must be consumed, got %d left", pool)
	}
}
