package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

// TestDividendsCappedByTreasury (T6) verifies a dividend larger than the
// company treasury is rejected: no negative treasury, no phantom player cash.
func TestDividendsCappedByTreasury(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("Alice buys 5 PRR @100 from PRR") // PRR treasury: $500
	tc.Execute("PRR cash -450")                  // PRR down to $50

	// A $1000 payout from a $50 treasury must be refused outright (no silent
	// clamping — that would mint cash out of nothing).
	if tc.ExecuteSilent("PRR dividends 1000") {
		t.Error("dividends larger than the treasury must be rejected")
	}
	tc.Assert().
		CompanyCash("PRR", 50).
		PlayerCash("ALICE", 100)

	// An affordable dividend still pays out: $50 → $5/share. Alice (5) +$25;
	// the 5 treasury shares' cut ($25) is paid back to the company itself
	// (incremental capitalization), so the company nets $0.
	tc.Execute("PRR dividends 50")
	tc.Assert().
		CompanyCash("PRR", 50).
		PlayerCash("ALICE", 125)
}

func TestFullDividends(t *testing.T) {
	tc := testutil.NewContext(t)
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
	// Alice (5): $50, Bob (3): $30. The 2 treasury shares' cut ($20) is paid
	// back to the company itself (incremental capitalization, engine
	// step/dividend.rb): the company funds exactly what leaves it.
	tc.Execute("PRR dividends 100")

	// Alice: 600 - 500 + 50 = 150
	// Bob: 600 - 300 + 30 = 330
	// Company: 800 - 80 + 20 = 740
	tc.Assert().
		PlayerCash("ALICE", 150).
		PlayerCash("BOB", 330).
		CompanyCash("PRR", 740)
}

func TestHalfDividends(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	// Alice buys 5 shares from treasury @ $100 each = $500 to company
	tc.Execute("Alice buys 5 PRR @100 from PRR")

	// PRR has $500 in treasury
	// PRR pays $100 half dividends:
	// - $50 kept by company
	// - $50 distributed ($5 per share for 10 shares): Alice (5) $25, and the
	//   5 treasury shares' cut ($25) is paid back to the company itself.
	tc.Execute("PRR halfdividends 100")

	// Alice: 600 - 500 + 25 = 125
	// Company: 500 - 25 + 25 = 500 (kept half + treasury cut = $50 retention)
	tc.Assert().
		PlayerCash("ALICE", 125).
		CompanyCash("PRR", 500)
}

func TestDividendsWithShorts(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	// Alice buys 5 shares from treasury
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("PRR revenue 10 keep") // mark as operated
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

// TestBankruptPlayerReceivesNoDividends (R2-G3) verifies a bankrupt player is
// skipped by the dividend payout, mirroring payIncome's filter: they keep their
// certificates but collect nothing.
func TestBankruptPlayerReceivesNoDividends(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("Bob buys 3 PRR @100 from PRR")

	// Bob is out of the game (bankruptcy keeps his share records).
	tc.State().Players["BOB"].Bankrupt = true
	bobCash := tc.State().Players["BOB"].Cash

	// $100 dividends → $10/share. Alice (5) +$50; Bob (3) withheld — his cut
	// stays in the treasury (never debited away).
	tc.Execute("PRR dividends 100")

	tc.Assert().
		PlayerCash("ALICE", 150).
		PlayerCash("BOB", bobCash).
		PlayerShares("BOB", "PRR", 3).
		CompanyCash("PRR", 770) // 800 - 50 (Alice) + 20 (treasury cut)
}
