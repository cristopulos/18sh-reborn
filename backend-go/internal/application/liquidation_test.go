package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

// TestLiquidationSurplusSplit verifies a surplus is split per share (POOL gets
// nothing) and the corporation is kept as LIQUIDATED.
func TestLiquidationSurplusSplit(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	tc.Execute("Alice buys 4 PRR @100 from PRR") // $400 into the company
	tc.Execute("Bob buys 4 PRR @100 from PRR")   // $800 total
	tc.Assert().CompanyCash("PRR", 800)

	tc.Execute("PRR liquidate")

	// 800 surplus / 10 shares = $80 per share → 4 × 80 each.
	tc.Assert().
		PlayerCash("ALICE", 4600+320).
		PlayerCash("BOB", 4600+320).
		CompanyCash("PRR", 0).
		CompanyStatus("PRR", "LIQUIDATED")
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 0 {
		t.Errorf("liquidated company must have no share records, got %d", total)
	}

	// The corporation can be floated again.
	tc.Execute("PRR float 0 10")
	tc.Assert().CompanyStatus("PRR", "")
	if pool := tc.State().GetPoolShares("PRR"); pool != 10 {
		t.Errorf("re-floated company must have 10 pool shares, got %d", pool)
	}
}

// TestLiquidationDeficitFromPresident verifies the president pays a deficit
// out of pocket and the loan pool is credited back.
func TestLiquidationDeficitFromPresident(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 4 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR")

	tc.Execute("PRR cash -800") // spend the IPO proceeds
	tc.Execute("PRR loan 2")    // +$200, 2 loans
	tc.Execute("PRR cash -250") // -$50 → obligations $200 → deficit $250
	tc.Assert().CompanyLoans("PRR", 2).LoansTaken(2)

	tc.Execute("PRR liquidate")
	tc.Assert().
		PlayerCash("ALICE", 4600-250). // president covers the deficit
		PlayerCash("BOB", 4600).
		CompanyStatus("PRR", "LIQUIDATED").
		CompanyLoans("PRR", 0).
		LoansTaken(0)
}

// TestLiquidationForcedSaleCascade verifies the president's shares are sold one
// at a time to cover a deficit, including the presidency transfer it triggers.
func TestLiquidationForcedSaleCascade(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 5000")

	// PRR: Alice president with 3 loans, negative cash → $350 deficit.
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 4 PRR @100 from PRR") // -$400
	tc.Execute("Bob buys 4 PRR @100 from PRR")
	tc.Execute("PRR cash -800") // spend the IPO proceeds
	tc.Execute("PRR loan 3")
	tc.Execute("PRR cash -350") // -$50 cash, $300 obligations → $350 deficit

	// B&O: Alice 3 shares (president, secure), Bob 1.
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 5")
	tc.Execute("Alice buys 3 B&O @100 from B&O") // -$300
	tc.Execute("Bob buys 1 B&O @100 from B&O")
	tc.Execute("Alice cash -200") // down to $100
	tc.Assert().President("B&O", "ALICE").Secure("B&O", true)
	tc.Assert().PlayerCash("ALICE", 100)

	// Liquidation: deficit 350 → Alice goes to -250 and force-sells B&O shares
	// at $100 each until she is solvent again.
	tc.Execute("PRR liquidate")

	tc.Assert().
		PlayerCash("ALICE", 50). // -250 + 3 × 100
		PlayerShares("ALICE", "B&O", 0).
		President("B&O", "BOB") // Bob's single share now leads
}

// TestLiquidationBankruptcy verifies an uncovered deficit bankrupts the
// president, removes them from the turn order and leaves the game running
// while at least two solvent players remain.
func TestLiquidationBankruptcy(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 500")
	tc.Execute("player Bob 5000")
	tc.Execute("player Carol 5000")
	tc.Execute("set_order Alice Bob Carol")

	// Alice is president with 5 shares; a $1000 loan obligation she cannot
	// cover (the shares are worthless once the loans have crushed the price).
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR")
	tc.Execute("PRR loan 10")
	tc.Execute("PRR cash -1900") // obligations $1000, assets $0 → deficit $1000

	tc.Execute("PRR liquidate")

	if !tc.State().Players["ALICE"].Bankrupt {
		t.Error("ALICE should be bankrupt after an uncovered deficit")
	}
	tc.Assert().TurnOrder("BOB", "CAROL")
	if tc.State().GameOver {
		t.Error("the game must continue while two solvent players remain")
	}
}

// TestAllButOneBankruptEndsGame verifies the bankruptcy end hook.
func TestAllButOneBankruptEndsGame(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 500")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR")
	tc.Execute("PRR loan 10")
	tc.Execute("PRR cash -1900")

	tc.Execute("PRR liquidate")

	if !tc.State().GameOver {
		t.Fatal("all-but-one bankruptcy must end the game")
	}
	if winner, got := tc.State().FinalScores["BOB"], tc.State().FinalScores; got == nil || winner != 4600 {
		t.Errorf("unexpected final scores: %v", got)
	}
}

// TestManualRedFlag verifies the tracker-scope RED trigger.
func TestManualRedFlag(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	tc.Execute("PRR red")
	tc.Assert().CompanyStatus("PRR", "RED")

	// Legacy variants do not track liquidation status.
	tc2 := testutil.NewContext(t)
	tc2.Execute("player Alice 5000")
	tc2.Execute("PRR float 500 10")
	if tc2.ExecuteSilent("PRR red") {
		t.Error("RED must be rejected outside 18USA")
	}

	// A liquidated corporation cannot be flagged again.
	tc.Execute("PRR liquidate")
	if tc.ExecuteSilent("PRR red") {
		t.Error("a liquidated company cannot be marked RED")
	}
}

// TestReFloatClearsStaleEscrow (T13) verifies a re-floated corporation does
// not re-credit a stale escrow. Escrow only accumulates in grid variants, but
// a liquidated corporation can only re-float in 18USA — a stale escrow can
// come from a legacy save or a mid-game variant switch, so the re-float wipes
// it either way.
func TestReFloatClearsStaleEscrow(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 4 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR")
	tc.Execute("PRR liquidate")
	tc.Assert().CompanyStatus("PRR", "LIQUIDATED")

	// Simulate the stale escrow (legacy-save scenario).
	tc.State().Companies["PRR"].Escrow = 500

	tc.Execute("PRR float 0 10")
	tc.Assert().CompanyStatus("PRR", "")
	if escrow := tc.State().Companies["PRR"].Escrow; escrow != 0 {
		t.Errorf("re-float must clear the stale escrow, got $%d", escrow)
	}
}
