package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

func TestPlayerCreation(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("player Alice 600")

	tc.Assert().
		PlayerCash("ALICE", 600).
		PlayerIncome("ALICE", 0)
}

func TestPlayerCashAdjustment(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("player Alice 600")

	tc.Execute("Alice cash 100")
	tc.Assert().PlayerCash("ALICE", 700)

	tc.Execute("Alice cash -50")
	tc.Assert().PlayerCash("ALICE", 650)
}

func TestPlayerRemoval(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")

	tc.Assert().PlayerExists("ALICE").PlayerExists("BOB")

	tc.Execute("remove Alice")

	tc.Assert().PlayerNotExists("ALICE").PlayerExists("BOB")
}

// TestBankruptPlayerStopsEarningIncome (T7) verifies a bankrupt player stops
// collecting private income each OR. Ownership is retained — only the income
// payments stop.
func TestBankruptPlayerStopsEarningIncome(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 500")
	tc.Execute("player Bob 5000")
	tc.Execute("player Carol 5000")
	tc.Execute("set_order Alice Bob Carol")
	tc.Execute("Alice income 50")
	tc.Execute("Bob income 10")

	// Income is paid on the SR→OR transition.
	tc.Execute("next OR")
	tc.Assert().
		PlayerCash("ALICE", 550).
		PlayerCash("BOB", 5010)

	// Alice goes bankrupt via the interest-failure path and the resulting
	// Acquisition Round liquidation deficit.
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR")
	tc.Execute("PRR loan 10")
	tc.Execute("PRR cash -1900") // debt $1000, no cash
	tc.Execute("next OR")
	tc.Execute("PRR interest") // $100 interest personally → $450 left
	tc.Execute("next AR")
	tc.Execute("PRR liquidate 0") // $1000 debt → uncovered → bankruptcy
	if !tc.State().Players["ALICE"].Bankrupt {
		t.Fatal("ALICE should be bankrupt after an uncovered deficit")
	}
	tc.Assert().PlayerCash("ALICE", 0)

	// The next transition pays the solvent players only — Alice's private
	// income stops even though she still owns the private.
	tc.Execute("next OR")
	tc.Assert().
		PlayerCash("ALICE", 0).
		PlayerCash("BOB", 4630) // 5000 + 3 income payments − 400 (shares)
}
