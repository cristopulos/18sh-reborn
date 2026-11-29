package application_test

// The ownership model: only companies, players and the bank can possess
// shares. Unissued stock is possessed by the issuing company; the bank pool
// holds what players sold. These tests pin the model across 18USA (incremental
// treasury capitalization) and 1830 (full-capitalization escrow).

import (
	"strings"
	"testing"

	"18sh-backend/internal/testutil"
)

// Test18USAConversionSharesOwnedByCompany verifies that the 18USA 2→5
// conversion's new 20% shares are possessed by the company itself and can be
// bought from the company treasury. With both 50% certificates sold, the
// president certificate becomes 40% (2 shares) and the remaining 2 shares are
// issued to the treasury.
func Test18USAConversionSharesOwnedByCompany(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("player Carol 5000")

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Bob buys 1 PRR @100 from PRR")

	tc.Execute("next MA")
	tc.Execute("PRR convert")

	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 2 {
		t.Fatalf("conversion must leave the 2 new 20%% shares with the company, got %d", held)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Errorf("conversion must not put shares in the bank pool, got %d", pool)
	}
	if avail := tc.State().GetAvailableShares("PRR"); avail != 2 {
		t.Errorf("company-held shares must be buyable, available = %d", avail)
	}

	// Buying one of them is a treasury purchase that capitalizes the company.
	res := buyResult(t, "Carol buys 1 PRR @100 from PRR", tc)
	if want := "CAROL buys 1 PRR from the PRR treasury @ $100"; res.Message != want {
		t.Errorf("company-stock buy:\n want %q\n  got %q", want, res.Message)
	}
	if !hasEffect(res, "PRR capitalized $100") {
		t.Errorf("company-stock buy must footnote the capitalization, got %v", res.Effects)
	}
	tc.Assert().
		PlayerShares("CAROL", "PRR", 1).
		CompanyCash("PRR", 2*100+100-50) // the two 2-share par purchases + this one, − $50 mandatory station token (§14.1.1)
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 1 {
		t.Errorf("company-held shares after the buy: want 1, got %d", held)
	}
}

// Test1830PreFloatBuyOwnsShareAndGrowsEscrow verifies the escrow channel:
// before the float the buyer owns the share, the company's held stock shrinks
// and the escrow (money, not shares) grows by the price paid.
func Test1830PreFloatBuyOwnsShareAndGrowsEscrow(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")

	tc.Execute("PRR par 90")
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 10 {
		t.Fatalf("par must issue all 10 shares to the company, got %d", held)
	}

	tc.Execute("Bob buys 2 PRR @90 from PRR")
	comp := tc.State().Companies["PRR"]
	if comp.Floated {
		t.Fatal("40%…20% held must not float a 1830 corporation")
	}
	tc.Assert().PlayerShares("BOB", "PRR", 2)
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 8 {
		t.Errorf("company-held shares after the buy: want 8, got %d", held)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Errorf("pre-float purchases must not touch the bank pool, got %d", pool)
	}
	if comp.Escrow != 2*90 {
		t.Errorf("escrow must grow by the price paid: want $%d, got $%d", 2*90, comp.Escrow)
	}
	if comp.Cash != 0 {
		t.Errorf("pre-float purchases do not capitalize directly, treasury $%d", comp.Cash)
	}
}

// Test1830FloatMovesUnsoldStockToPool verifies the float transition: the
// company's remaining IPO shares pass to the bank pool and post-float
// purchases draw from the pool at market price.
func Test1830FloatMovesUnsoldStockToPool(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")

	tc.Execute("PRR par 90")
	tc.Execute("Alice buys 2 PRR @90 from PRR")
	tc.Execute("Bob buys 2 PRR @90 from PRR")   // 40% held, no float
	tc.Execute("Alice buys 2 PRR @90 from PRR") // 60% → float

	comp := tc.State().Companies["PRR"]
	if !comp.Floated {
		t.Fatal("1830 must float at 60%")
	}
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 0 {
		t.Errorf("the company must hold no shares after the float, got %d", held)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 4 {
		t.Fatalf("remaining IPO shares must move to the bank pool: want 4, got %d", pool)
	}
	if comp.Cash != 10*90 {
		t.Errorf("full capitalization: want treasury $%d, got $%d", 10*90, comp.Cash)
	}

	// Post-float IPO purchases come from the pool at market price; no further
	// capitalization (the treasury already received 10 × par).
	tc.Execute("Carol buys 2 PRR @90")
	tc.Assert().PlayerShares("CAROL", "PRR", 2)
	if pool := tc.State().GetPoolShares("PRR"); pool != 2 {
		t.Errorf("bank pool after the purchase: want 2, got %d", pool)
	}
	if comp.Cash != 10*90 {
		t.Errorf("pool purchases must not re-capitalize the company: treasury $%d", comp.Cash)
	}

	// The float footnote reports the release and the bank transfer.
	// (The purchase above is a plain market buy: no capitalization footnote.)
	res := tc.Service().Execute(mustParse(t, "Bob buys 2 PRR @90"))
	if !res.Success {
		t.Fatalf("last pool purchase failed: %s", res.Message)
	}
	if hasEffect(res, "capitalized") {
		t.Errorf("pool purchases must not report capitalization, got %v", res.Effects)
	}
	if strings.Contains(res.Message, "treasury") {
		t.Errorf("bank purchases use the neutral wording, got %q", res.Message)
	}
}

// Test1830PresidencySecurityFromHoldings verifies the security semantics: a
// 20% president is not secure while most of the stock is still buyable, and a
// 60% president is secure because no single buyer can out-hold them.
func Test1830PresidencySecurityFromHoldings(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")

	tc.Execute("PRR par 90")
	res := buyResult(t, "Alice buys 2 PRR @90 from PRR", tc) // 20% president
	tc.Assert().President("PRR", "ALICE").Secure("PRR", false)
	if hasEffect(res, "presidency secure") {
		t.Errorf("a 20%% president must not be marked secure, got %v", res.Effects)
	}
	if strings.Contains(strings.Join(res.Effects, "\n"), "60%") {
		t.Errorf("the 60%% wording must be gone, got %v", res.Effects)
	}

	// Float at 60%, Alice 4 / bank 4 — still not strictly ahead of the pool.
	tc.Execute("Bob buys 2 PRR @90 from PRR")
	tc.Execute("Alice buys 2 PRR @90 from PRR")
	tc.Assert().Secure("PRR", false)

	// Alice takes two more from the bank: 6 of 10 with only 2 buyable.
	res = buyResult(t, "Alice buys 2 PRR @90", tc)
	tc.Assert().President("PRR", "ALICE").Secure("PRR", true)
	if !hasEffect(res, "presidency secure") {
		t.Errorf("the secure transition must be footnoted, got %v", res.Effects)
	}
}
