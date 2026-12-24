package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

// Test18USAExplicitPriceHonored pins the user's exact scenario: an explicitly
// supplied price is honored and capitalization follows the money paid.
func Test18USAExplicitPriceHonored(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Bob 5000")

	tc.Execute("NYC par 120")
	tc.Assert().CompanyValue("NYC", 120) // 120 is a legal par now (safe cell, par-able since the safe-par fix)

	tc.Execute("Bob b 2 NYC 120 from NYC") // bare price token (no @)
	tc.Assert().
		PlayerCash("BOB", 5000-2*120).
		PlayerShares("BOB", "NYC", 2).
		President("NYC", "BOB").
		CompanyCash("NYC", 2*120-150). // less the station tokens; actual paid amount, not par×count
		CompanyValue("NYC", 120)
	if held := tc.State().GetSharesHeld("NYC", "NYC"); held != 8 {
		t.Errorf("after the buy: want 8 company-held shares, got %d", held)
	}
	if !tc.State().Companies["NYC"].Floated {
		t.Error("the 2-share president certificate must float the 10-share corporation")
	}
}

// Test18USADefaultPriceIsPar verifies that omitting @price still defaults to
// par while the corporation is pre-float.
func Test18USADefaultPriceIsPar(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Bob 5000")

	tc.Execute("NYC par 100")
	tc.Execute("Bob b 2 NYC from NYC")
	tc.Assert().
		PlayerCash("BOB", 5000-2*100).
		CompanyCash("NYC", 2*100-150).
		PlayerShares("BOB", "NYC", 2)
}

// Test1830EscrowUnderTargetToppedUp verifies explicit pre-float escrow prices
// are recorded as paid and the bank tops up to 10×par when the escrow is short.
func Test1830EscrowUnderTargetToppedUp(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 90")

	tc.Execute("Alice buys 2 PRR @120 from PRR")
	tc.Execute("Alice buys 2 PRR @120 from PRR")
	if escrow := tc.State().Companies["PRR"].Escrow; escrow != 4*120 {
		t.Errorf("escrow before the float: want $%d, got $%d", 4*120, escrow)
	}
	tc.Execute("Alice buys 2 PRR @120 from PRR") // 6/10 → float
	comp := tc.State().Companies["PRR"]
	if !comp.Floated {
		t.Fatal("1830 must float at 60%")
	}
	if comp.Cash != 10*90 || comp.Escrow != 0 {
		t.Errorf("underfunded float: want treasury $%d escrow $0, got $%d/$%d", 10*90, comp.Cash, comp.Escrow)
	}
	tc.Assert().PlayerCash("ALICE", 5000-6*120) // the bank top-up is not charged twice
}

// Test1830EscrowOverTargetReleased verifies an escrow above 10×par releases the
// escrow total (no money minted or destroyed).
func Test1830EscrowOverTargetReleased(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 90")

	tc.Execute("Alice buys 2 PRR @200 from PRR")
	tc.Execute("Alice buys 2 PRR @200 from PRR")
	tc.Execute("Alice buys 2 PRR @200 from PRR") // 6/10 → float; escrow $1200 > $900
	comp := tc.State().Companies["PRR"]
	if !comp.Floated {
		t.Fatal("1830 must float at 60%")
	}
	if comp.Cash != 6*200 || comp.Escrow != 0 {
		t.Errorf("overfunded float: want treasury $%d (escrow total), got $%d/$%d", 6*200, comp.Cash, comp.Escrow)
	}
	tc.Assert().PlayerCash("ALICE", 5000-6*200)
}

// Test1889EscrowOverTargetReleased verifies the same conservation rule at
// 1889's 50% float.
func Test1889EscrowOverTargetReleased(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 80")

	tc.Execute("Alice buys 5 PRR @200 from PRR") // 5/10 = 50% → float; escrow ¥1000 > ¥800
	comp := tc.State().Companies["PRR"]
	if !comp.Floated {
		t.Fatal("1889 must float at 50%")
	}
	if comp.Cash != 5*200 || comp.Escrow != 0 {
		t.Errorf("overfunded float: want treasury ¥%d (escrow total), got ¥%d/¥%d", 5*200, comp.Cash, comp.Escrow)
	}
	tc.Assert().PlayerCash("ALICE", 5000-5*200)
}
