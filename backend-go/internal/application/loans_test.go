package application_test

import (
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// TestLoanInterestBracketMath covers the $5-step interest table for both pool
// shapes (70 loans each: 14 × 5 for <5 players, 4 + 11 × 6 for 5+).
func TestLoanInterestBracketMath(t *testing.T) {
	cases := []struct {
		loans    int
		players  int
		wantRate int
		comment  string
	}{
		{0, 4, 5, "rate floors at min_loan even with no loans (g_1817)"},
		{1, 4, 5, "first bracket"},
		{5, 4, 5, "bracket ends at 5"},
		{6, 4, 10, "second bracket"},
		{10, 4, 10, ""},
		{11, 4, 15, ""},
		{70, 4, 70, "full 70 pool"},
		{1, 5, 5, "5p first bracket is 4 loans"},
		{4, 5, 5, ""},
		{5, 5, 10, ""},
		{10, 5, 10, ""},
		{11, 5, 15, ""},
		{70, 5, 60, "full 70 pool (5p: 4 + 11 × 6)"},
	}
	for _, c := range cases {
		if got := game.LoanInterestRate(c.loans, c.players); got != c.wantRate {
			t.Errorf("LoanInterestRate(%d loans, %dp) = %d, want %d %s",
				c.loans, c.players, got, c.wantRate, c.comment)
		}
	}
}

// TestLoanLimits verifies the per-company cap (share size), the shared pool,
// and the pool size by player count.
func TestLoanLimits(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("player Bob 10000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	// 10-share corporation: at most 10 loans (P15 +1 does not apply — privates
	// are player-owned in this tracker).
	tc.Assert().PlayerCount(2).CertLimit(32)
	if pool := tc.State().LoanPoolSize(); pool != 70 {
		t.Errorf("2-player loan pool = %d, want 70", pool)
	}
	if tc.ExecuteSilent("PRR loan 11") {
		t.Fatal("11 loans on a 10-share corporation must fail")
	}
	tc.Execute("PRR loan 10")
	tc.Assert().CompanyLoans("PRR", 10).LoansTaken(10).CompanyCash("PRR", 1000)

	// 2-share corporation: at most 2 loans.
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 2")
	if tc.ExecuteSilent("B&O loan 3") {
		t.Fatal("3 loans on a 2-share corporation must fail")
	}
	tc.Execute("B&O loan 2")
	tc.Assert().CompanyLoans("B&O", 2)

	// Drain the shared pool: 70 - 12 = 58 left.
	if tc.ExecuteSilent("PRR loan 59") {
		t.Fatal("loans beyond the shared pool must fail")
	}

	// Legacy variants have no loans at all.
	tc2 := testutil.NewContext(t)
	tc2.Execute("player Alice 5000")
	tc2.Execute("PRR float 500 10")
	if tc2.ExecuteSilent("PRR loan 1") {
		t.Fatal("loans must be rejected outside 18USA")
	}
}

// TestLoanPoolSizeByPlayerCount verifies the pool is 70 for every player count
// (engine g_18_usa/game.rb: max_loan 60 for 5+p → 12 brackets = 4 + 11 × 6 = 70).
func TestLoanPoolSizeByPlayerCount(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	for _, name := range []string{"Alice", "Bob", "Carol", "Dave", "Erin"} {
		tc.Execute("player " + name + " 5000")
	}
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Assert().PlayerCount(5)
	if pool := tc.State().LoanPoolSize(); pool != 70 {
		t.Errorf("5-player loan pool = %d, want 70", pool)
	}
	if rate := game.LoanInterestRate(70, 5); rate != 60 {
		t.Errorf("70-loan rate = %d, want 60", rate)
	}
}

// TestLoanPriceMovement verifies ±2 market movement per loan.
func TestLoanPriceMovement(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("player Bob 10000")
	tc.Execute("PRR par 100") // col 21, $100
	tc.Execute("PRR float 0 10")

	tc.Execute("PRR loan 1") // 2 left → col 19, $90
	tc.Assert().CompanyValue("PRR", 90)
	tc.Execute("PRR loan 2") // 4 more left → col 15, $74
	tc.Assert().CompanyValue("PRR", 74)
	tc.Execute("PRR repay 1") // 2 right → col 17, $82
	tc.Assert().
		CompanyValue("PRR", 82).
		CompanyLoans("PRR", 2).
		LoansTaken(2)
	tc.Execute("PRR repay 2") // 4 right → col 21, $100
	tc.Assert().CompanyValue("PRR", 100).LoansTaken(0)
}

// TestInterestAtORStart verifies the rate/interest due refresh on `next OR` and
// the `interest` payment command.
func TestInterestAtORStart(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("player Bob 10000")
	tc.Execute("player Carol 10000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	tc.Execute("PRR loan 5") // 5 loans → $5 rate
	tc.Execute("next OR")    // OR start: interest charged
	tc.Assert().
		LoansTaken(5).
		InterestRate(5).
		CompanyInterestDue("PRR", 25) // rate $5 × 5 loans

	// The interest command settles it.
	tc.Execute("PRR interest")
	tc.Assert().CompanyInterestDue("PRR", 0).CompanyStatus("PRR", "")

	// No interest due → clear error.
	if tc.ExecuteSilent("PRR interest") {
		t.Fatal("paying interest twice must fail")
	}

	// A loan taken in the OR after the interest step was paid does not accrue
	// interest for this OR (§9 forbids borrowing only between paying interest
	// and repaying loans; §12.8 charges interest at the interest step).
	// Drawing more loans after paying accrues nothing now …
	tc.Execute("PRR loan 1") // 6 total → live $10 bracket, but already paid
	tc.Assert().CompanyInterestDue("PRR", 0)
	// … and the next OR start freezes the new bracket on all 6 loans ($60).
	tc.Execute("next OR")
	tc.Assert().
		InterestRate(10).
		CompanyInterestDue("PRR", 60) // 6 loans × $10
}

// TestLoanBeforeInterestStillAccrues pins the other side of §12.8: a loan
// taken before the interest step owes this OR's frozen rate immediately.
func TestLoanBeforeInterestStillAccrues(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("player Bob 10000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	tc.Execute("PRR loan 5") // 5 loans → $5 rate
	tc.Execute("next OR")    // freezes $5, owes $25
	tc.Execute("PRR loan 1") // before the interest step: +$5 at the frozen rate
	tc.Assert().CompanyInterestDue("PRR", 30)

	// Auto-loans drawn to settle the debt still pay interest themselves: the
	// treasury is short, so one more loan raises the frozen-rate debt by $5.
	tc.Execute("PRR cash -600") // cash $600 → $0
	tc.Execute("PRR interest")  // one auto-loan: +$100, debt $30 + $5 = $35
	tc.Assert().
		CompanyLoans("PRR", 7).
		CompanyInterestDue("PRR", 0).
		CompanyCash("PRR", 65) // $100 − $35
}

// TestZeroLoanCompanyTakingLoanBeforeInterestStep pins the ambiguity guard: a
// company with no loans at OR start has nothing due (so `interest` is
// rejected) and has not paid its interest step. A loan it takes in its turn
// still owes interest for this OR.
func TestZeroLoanCompanyTakingLoanBeforeInterestStep(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("player Bob 10000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	tc.Execute("next OR") // freezes $5, PRR has 0 loans
	tc.Assert().CompanyInterestDue("PRR", 0)
	if tc.ExecuteSilent("PRR interest") {
		t.Fatal("a company with no loans has no interest to pay")
	}

	tc.Execute("PRR loan 1") // still before the interest step: owes $5
	tc.Assert().CompanyInterestDue("PRR", 5)
}

// TestUnpaidInterestCarriesOver verifies that genuinely unpaid interest (an OR
// skipped without paying) stays due on top of the next OR's charge.
func TestUnpaidInterestCarriesOver(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("player Bob 10000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	tc.Execute("PRR loan 5") // 5 loans → $5 rate
	tc.Execute("next OR")    // owes $25
	tc.Execute("next OR")    // $25 unpaid + 5 × $5 = $50
	tc.Assert().CompanyInterestDue("PRR", 50)
}

// TestInterestPaidMarkerRestoredByUndo verifies the paid-interest marker lives
// in the saved/undoable state: undoing the payment makes a later loan accrue
// again.
func TestInterestPaidMarkerRestoredByUndo(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("player Bob 10000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	tc.Execute("PRR loan 5")
	tc.Execute("next OR") // owes $25
	tc.Execute("PRR interest")
	tc.Assert().CompanyInterestDue("PRR", 0)

	tc.Execute("undo") // back to before the interest payment
	tc.Assert().
		CompanyInterestDue("PRR", 25).
		CompanyCash("PRR", 500)

	tc.Execute("PRR loan 1") // interest unpaid → accrues $5
	tc.Assert().CompanyInterestDue("PRR", 30)
}

// TestUnpaidInterestForcesLiquidation verifies Path A: an interest charge that
// cannot be paid even after taking the maximum loans forces the corporation to
// 0l (RED), hands its treasury to the president and charges the interest to the
// president personally. The loans remain for the Acquisition Round pot.
func TestUnpaidInterestForcesLiquidation(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("player Bob 10000")
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")

	tc.Execute("PRR loan 10")   // $1000 cash
	tc.Execute("PRR cash -980") // $20 left
	tc.Execute("next OR")       // 10 loans → $10 rate → owes $100
	tc.Assert().CompanyInterestDue("PRR", 100)

	tc.Execute("PRR interest") // cap reached → forced liquidation
	tc.Assert().
		CompanyStatus("PRR", "RED").
		CompanyCash("PRR", 0). // treasury handed to the president
		CompanyInterestDue("PRR", 0).
		CompanyLoans("PRR", 10). // loans remain for the AR pot
		LoansTaken(10).
		PlayerCash("ALICE", 10000+20-100) // $20 handover, then $100 personally

	if pos := tc.State().Companies["PRR"].MarketPos; pos != 0 {
		t.Errorf("interest failure must force the token to 0l, got position %d", pos)
	}

	// R12: a liquidated corporation has left play — the next OR start must not
	// recharge it, although its loans stay outstanding for the AR pot.
	tc.Execute("next OR")
	tc.Assert().
		CompanyInterestDue("PRR", 0).
		CompanyStatus("PRR", "RED").
		CompanyLoans("PRR", 10).
		LoansTaken(10)
}

// TestInterestAutoLoanPays verifies Path A step 2: the corporation borrows to
// pay before liquidation is considered, and every auto-loan is priced at the
// rate frozen at OR start — the new bracket only applies from the next OR.
func TestInterestAutoLoanPays(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("player Bob 10000")
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")

	tc.Execute("PRR loan 5")    // $500 cash; 5 loans → $5 rate
	tc.Execute("PRR cash -490") // $10 left
	tc.Execute("next OR")       // freezes $5, owes $25
	tc.Execute("PRR interest")

	// One mandatory loan: +$100, count 6, debt recomputed at the frozen $5
	// rate → $30 (NOT the live $10 bracket: that would overcharge to $60).
	tc.Assert().
		CompanyLoans("PRR", 6).
		LoansTaken(6).
		CompanyCash("PRR", 10+100-30).
		CompanyInterestDue("PRR", 0).
		CompanyStatus("PRR", "").
		CompanyValue("PRR", 53) // $100 − 2×(5 existing + 1 new) columns

	// The raised bracket is what the NEXT OR freezes.
	tc.Execute("next OR")
	tc.Assert().
		InterestRate(10).
		CompanyInterestDue("PRR", 60) // 6 loans × $10
}
