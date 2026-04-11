package testing_test

import (
	stdtesting "testing"

	"18sh-backend/internal/testing"
)

func TestFullDividends(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	// Alice buys 5 shares from treasury @ $100 each = $500 to company
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	// Bob buys 3 shares from treasury @ $100 each = $300 to company
	tc.Execute("Bob buys 3 PRR @100 from PRR")

	// PRR has $800 in treasury from share sales
	// PRR pays $100 total dividends = $10 per share (10 total shares)
	// Alice (5): $50, Bob (3): $30, Company (2 treasury): $20
	// Net company change: -$100 + $20 = -$80
	tc.Execute("PRR dividends 100")

	// Alice: 600 - 500 + 50 = 150
	// Bob: 600 - 300 + 30 = 330
	// Company: 800 - 100 + 20 = 720
	tc.Assert().
		PlayerCash("ALICE", 150).
		PlayerCash("BOB", 330).
		CompanyCash("PRR", 720)
}

func TestHalfDividends(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	// Alice buys 5 shares from treasury @ $100 each = $500 to company
	tc.Execute("Alice buys 5 PRR @100 from PRR")

	// PRR has $500 in treasury
	// PRR pays $100 half dividends:
	// - $50 kept by company
	// - $50 distributed to shareholders ($5 per share for 10 shares)
	// Alice (5 shares): $25, Company (5 treasury shares): $25
	tc.Execute("PRR halfdividends 100")

	// Alice: 600 - 500 + 25 = 125
	// Company: 500 - 100 + 50 + 25 = 475 (500 from sale - 100 paid + 50 kept + 25 dividends)
	tc.Assert().
		PlayerCash("ALICE", 125).
		CompanyCash("PRR", 475)
}

func TestDividendsWithShorts(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	// Alice buys 5 shares from treasury
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	// Bob shorts 2 shares (receives $200)
	tc.Execute("Bob short 2 PRR @100")

	// PRR pays $100 total = $10 per share
	// Alice has 5 shares: +$50
	// Bob has -2 shares: -$20 (pays out)
	// Company has 5 treasury shares: +$50
	tc.Execute("PRR dividends 100")

	// Alice: 600 - 500 + 50 = 150
	// Bob: 600 + 200 - 20 = 780
	tc.Assert().
		PlayerCash("ALICE", 150).
		PlayerCash("BOB", 780)
}
