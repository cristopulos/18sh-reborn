package testing_test

import (
	stdtesting "testing"

	"18sh-backend/internal/testing"
)

func TestRevenueCommandKeep(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 500 10")
	tc.Execute("PRR value 100")

	// PRR generates $150 revenue and keeps it all
	tc.Execute("PRR revenue 150 keep")

	// Company should have: 500 + 150 = 650
	// LastRevenue should be: 150
	tc.Assert().
		CompanyCash("PRR", 650).
		CompanyLastRevenue("PRR", 150)
}

func TestRevenueCommandDividend(t *stdtesting.T) {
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
	// PRR generates $100 revenue with dividend decision:
	// - Company earns $100: $800 -> $900
	// - Company pays $100 dividend: $900 -> $800
	// - Company receives $20 for its 2 treasury shares: $800 -> $820
	// $100 total = $10 per share (10 total shares)
	// Alice (5): $50, Bob (3): $30, Company (2 treasury): $20
	tc.Execute("PRR revenue 100 dividend")

	// Alice: 600 - 500 + 50 = 150
	// Bob: 600 - 300 + 30 = 330
	// Company: 800 + 100 - 100 + 20 = 820
	tc.Assert().
		PlayerCash("ALICE", 150).
		PlayerCash("BOB", 330).
		CompanyCash("PRR", 820).
		CompanyLastRevenue("PRR", 100)
}

func TestRevenueCommandDividendShort(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("Bob buys 3 PRR @100 from PRR")

	// Test short form 'div'
	tc.Execute("PRR revenue 100 div")

	tc.Assert().
		PlayerCash("ALICE", 150).
		PlayerCash("BOB", 330).
		CompanyLastRevenue("PRR", 100)
}

func TestRevenueCommandHalf(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	// Alice buys 5 shares from treasury @ $100 each = $500 to company
	tc.Execute("Alice buys 5 PRR @100 from PRR")

	// PRR has $500 in treasury
	// PRR generates $100 revenue with half decision:
	// - $50 kept by company
	// - $50 distributed to shareholders ($5 per share for 10 shares)
	// Alice (5 shares): $25, Company (5 treasury shares): $25
	tc.Execute("PRR revenue 100 half")

	// Alice: 600 - 500 + 25 = 125
	// Company: 500 + 50 + 25 = 575 (500 from sale + 50 kept + 25 dividends)
	tc.Assert().
		PlayerCash("ALICE", 125).
		CompanyCash("PRR", 575).
		CompanyLastRevenue("PRR", 100)
}

func TestRevenueCommandHalfdividend(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("Alice buys 5 PRR @100 from PRR")

	// Test full 'halfdividend' form
	tc.Execute("PRR revenue 100 halfdividend")

	tc.Assert().
		PlayerCash("ALICE", 125).
		CompanyLastRevenue("PRR", 100)
}

func TestRevenueCommandWithRevShortcut(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("PRR float 500 10")

	// Test 'rev' shortcut
	tc.Execute("PRR rev 200 keep")

	tc.Assert().
		CompanyCash("PRR", 700).
		CompanyLastRevenue("PRR", 200)
}

func TestRevenueUpdatesLastRevenue(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("PRR float 500 10")

	// First revenue
	tc.Execute("PRR revenue 100 keep")
	tc.Assert().CompanyLastRevenue("PRR", 100)

	// Second revenue - should update
	tc.Execute("PRR revenue 150 keep")
	tc.Assert().CompanyLastRevenue("PRR", 150)

	// Third with different decision
	tc.Execute("PRR revenue 200 dividend")
	tc.Assert().CompanyLastRevenue("PRR", 200)
}

func TestRevenueWithCompanyIncome(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("PRR float 500 10")
	tc.Execute("PRR income 50")

	// Revenue should not affect income field
	tc.Execute("PRR revenue 100 keep")

	tc.Assert().
		CompanyCash("PRR", 600).  // 500 + 100
		CompanyIncome("PRR", 50). // unchanged
		CompanyLastRevenue("PRR", 100)
}
