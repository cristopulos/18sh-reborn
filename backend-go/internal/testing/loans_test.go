package testing_test

import (
	stdtesting "testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testing"
)

// TestLoanInterestBracketMath covers the $5-step interest table for both pool
// sizes (70 for <5 players, 76 with a 4-then-6 bracket for 5+).
func TestLoanInterestBracketMath(t *stdtesting.T) {
	cases := []struct {
		loans    int
		players  int
		wantRate int
		comment  string
	}{
		{0, 4, 0, "no loans"},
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
		{76, 5, 65, "full 76 pool"},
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
func TestLoanLimits(t *stdtesting.T) {
	tc := testing.NewContext(t)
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
	tc2 := testing.NewContext(t)
	tc2.Execute("player Alice 5000")
	tc2.Execute("PRR float 500 10")
	if tc2.ExecuteSilent("PRR loan 1") {
		t.Fatal("loans must be rejected outside 18USA")
	}
}

// TestLoanPoolSizeByPlayerCount verifies 70 vs 76.
func TestLoanPoolSizeByPlayerCount(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 18USA")
	for _, name := range []string{"Alice", "Bob", "Carol", "Dave", "Erin"} {
		tc.Execute("player " + name + " 5000")
	}
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Assert().PlayerCount(5)
	if pool := tc.State().LoanPoolSize(); pool != 76 {
		t.Errorf("5-player loan pool = %d, want 76", pool)
	}
	if rate := game.LoanInterestRate(76, 5); rate != 65 {
		t.Errorf("76-loan rate = %d, want 65", rate)
	}
}

// TestLoanPriceMovement verifies ±2 market movement per loan.
func TestLoanPriceMovement(t *stdtesting.T) {
	tc := testing.NewContext(t)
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
func TestInterestAtORStart(t *stdtesting.T) {
	tc := testing.NewContext(t)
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

	// Drawing more loans raises the bracket at the NEXT OR start.
	tc.Execute("PRR loan 1") // 6 total → $10 bracket
	tc.Execute("next OR")
	tc.Assert().
		InterestRate(10).
		CompanyInterestDue("PRR", 60) // 6 loans × $10
}

// TestUnpaidInterestMarksRed verifies an unpayable interest charge flags the
// corporation RED.
func TestUnpaidInterestMarksRed(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("player Bob 10000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	tc.Execute("PRR loan 10")   // $1000 cash
	tc.Execute("PRR cash -980") // $20 left
	tc.Execute("next OR")       // 10 loans → $10 rate → owes $100
	tc.Assert().CompanyInterestDue("PRR", 100)

	tc.Execute("PRR interest") // cannot pay → RED, nothing paid
	tc.Assert().
		CompanyStatus("PRR", "RED").
		CompanyCash("PRR", 20).
		CompanyInterestDue("PRR", 100)
}
