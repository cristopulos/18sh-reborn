package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

// TestHalfDividendUSA10Shares (1817/18USA HalfPay) verifies the engine formula
// withheld = (revenue/2/shares)*shares instead of a plain rounding split.
//
// revenue 119 on a 10-share corporation: retained = (119/2)/10*10 = 50,
// distributed = 69. The per-share payout floors to $6, so five-share holders
// get $30 each; the $9 without a whole-dollar claim (69 − 10×6) is never paid
// out. The tracker credits only the retained $50 — the revenue itself never
// enters the treasury on a half pay (same convention as Test1846Dividends).
//
// Price movement uses the distributed $69: at $62 that is ≥ 1× → 2 right
// (18USA tiers), $62 → $70. A plain split would distribute $59 and only move
// 1 right to $66, so the value assertion pins the new payout.
func TestHalfDividendUSA10Shares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 100000")
	tc.Execute("player Alice 2000")
	tc.Execute("player Bob 2000")
	tc.Execute("PRR par 62") // 10 shares issued to the company treasury
	tc.Execute("Alice buys 5 PRR @62 from PRR")
	tc.Execute("Bob buys 5 PRR @62 from PRR")

	tc.Execute("PRR revenue 119 half")

	tc.Assert().
		CompanyCash("PRR", 10*62-150+50).
		PlayerCash("ALICE", 2000-5*62+30).
		PlayerCash("BOB", 2000-5*62+30).
		CompanyLastRevenue("PRR", 119)

	// Distributed 69 ≥ price 62 → 2 right: idx 12 ($62) → idx 14 ($70).
	if got := tc.State().Companies["PRR"].Value; got != 70 {
		t.Errorf("half-dividend movement must use the distributed $69: want $70, got $%d", got)
	}
}

// TestHalfDividendUSA2SharesOddRevenue verifies the G1817 exact-half override:
// 18USA 12.5: "If the company pays half dividends, the bank pays half of the
// earnings into the company's treasury, and the remaining half is paid out to
// the shareholders as normal", and "When a 2-share company pays dividends the
// president receives the full earnings amount from the bank." 1817 6.6 gives
// the same split for $190: $95 to the treasury and $95 to the owner. For $101
// the treasury keeps floor(101/2) = $50 and the president receives the full
// remaining $51; no dollar is lost.
func TestHalfDividendUSA2SharesOddRevenue(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 100000")
	tc.Execute("player Alice 2000")
	tc.Execute("player Bob 2000")
	tc.Execute("PRR par 62 2") // 2 shares issued to the company treasury
	tc.Execute("Alice buys 2 PRR @62 from PRR")

	// 101 half: retained 101/2 = 50, distributed 51 to the president.
	tc.Execute("PRR revenue 101 half")

	tc.Assert().
		CompanyCash("PRR", 2*62+50).
		PlayerCash("ALICE", 2000-2*62+51).
		PlayerCash("BOB", 2000).
		CompanyLastRevenue("PRR", 101)

	// Distributed 51 at price 62 → ≥ price/2 → 1 right: idx 12 → idx 13 ($66).
	if got := tc.State().Companies["PRR"].Value; got != 66 {
		t.Errorf("2-share half dividend: want $66, got $%d", got)
	}
}
