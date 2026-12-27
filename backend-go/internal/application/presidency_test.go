package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

// TestPresidentAssignmentMarketPath verifies the 18USA IPO flow hands the
// presidency to the par issuer / first IPO buyer.
func TestPresidentAssignmentMarketPath(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	// Explicit par issuer.
	tc.Execute("PRR par 100 Alice")
	tc.Assert().President("PRR", "ALICE")
	tc.Execute("PRR float 0 10")

	// The first buyer of the president certificate takes a vacant seat; a
	// 1-share buy of a 10-share corporation does not (M13).
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 10")
	tc.Assert().President("B&O", "")
	tc.Execute("Bob buys 1 B&O @100 from B&O")
	tc.Assert().President("B&O", "")
	tc.Execute("Bob buys 1 B&O @100 from B&O")
	tc.Assert().President("B&O", "BOB")
	tc.Assert().Secure("B&O", false)
}

// TestPresidentAssignmentLegacyPath verifies the legacy float flow: the first
// buyer of ShareSize/5 shares becomes president.
func TestPresidentAssignmentLegacyPath(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR float 0 10")

	// 1 of 10 shares is not enough (threshold is 2).
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Assert().President("PRR", "")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Assert().President("PRR", "ALICE")

	// 5-share company: 1 share is enough.
	tc.Execute("B&O float 0 5")
	tc.Execute("Bob buys 1 B&O @100 from B&O")
	tc.Assert().President("B&O", "BOB")
}

// TestPresidencyTransferByStrictMajority verifies a president loses the seat
// to a strictly larger single holder, and that the transfer is logged.
func TestPresidencyTransferByStrictMajority(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR")
	// Not secure: Bob can buy the last share and, after a short sale, another.
	tc.Assert().President("PRR", "ALICE").Secure("PRR", false)

	tc.SeasonCompany("PRR")
	// 4 vs 4 after the sale: no strict majority → no transfer.
	tc.Execute("Alice sells 1 PRR @100")
	tc.Assert().President("PRR", "ALICE")

	// 3 vs 4: Bob now strictly exceeds Alice while she is below 60%.
	tc.Execute("Alice sells 1 PRR @100")
	tc.Assert().President("PRR", "BOB")

	// The transfer is an event-log effect of the sale.
	log := tc.State().Log
	last := log[len(log)-1]
	if last.Command != "sell_shares" {
		t.Fatalf("expected the sale to be the last log entry, got %q", last.Command)
	}
	found := false
	for _, eff := range last.Effects {
		if contains(eff, "Presidency of PRR: ALICE → BOB") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected presidency transfer effect, got %v", last.Effects)
	}
}

// TestNoPresidencyTransferWhenSecure verifies a secure president keeps the
// seat even when another player buys up: nobody can out-hold them.
func TestNoPresidencyTransferWhenSecure(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	tc.Execute("Alice buys 6 PRR @100 from PRR") // 60% → secure
	tc.Execute("Bob buys 3 PRR @100 from PRR")
	tc.Assert().President("PRR", "ALICE").Secure("PRR", true)

	// Bob buys the last treasury share (the explicit company channel):
	// 4 < 6, and Alice is secure anyway.
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	tc.Assert().President("PRR", "ALICE").Secure("PRR", true)
}

// TestPresidencyVacatesWhenPresidentRemoved verifies a removed player cannot
// keep a presidency.
func TestPresidencyVacatesWhenPresidentRemoved(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 2 PRR @100 from PRR")
	tc.Assert().President("PRR", "ALICE")

	tc.Execute("remove Alice")
	tc.Assert().President("PRR", "").Secure("PRR", false)
}
