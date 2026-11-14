package testing_test

import (
	stdtesting "testing"

	"18sh-backend/internal/testing"
)

func TestBuyShares(t *stdtesting.T) {
	tc := testing.NewContext(t)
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

func TestSellShares(t *stdtesting.T) {
	tc := testing.NewContext(t)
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

func TestShortShares(t *stdtesting.T) {
	tc := testing.NewContext(t)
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

func TestTransferCash(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")

	tc.Execute("Alice give 100 to Bob")

	tc.Assert().
		PlayerCash("ALICE", 500).
		PlayerCash("BOB", 700)
}
