package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

// TestTwoShareCorporation verifies 2-share corporations: 50% certificates, two
// players can own the company, and the shares are unsellable (U1).
func TestTwoShareCorporation(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")

	tc.Assert().CompanyShareSize("PRR", 2)
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 2 {
		t.Fatalf("expected 2 company-held shares, got %d", held)
	}

	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Assert().President("PRR", "ALICE").PlayerShares("ALICE", "PRR", 1)
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	tc.Assert().
		PlayerShares("BOB", "PRR", 1).
		CertCount("ALICE", 1).
		CertCount("BOB", 1)

	// U1: 2-share certificates are unsellable and unshortable.
	if tc.ExecuteSilent("Alice sells 1 PRR @100") {
		t.Error("2-share corporation shares must be unsellable")
	}
	if tc.ExecuteSilent("Bob short 1 PRR @100") {
		t.Error("2-share corporations cannot be shorted")
	}
}

// TestConvertTwoToFiveShares verifies the 2→5 conversion re-denominates the
// president certificate to 40% (2 of 5 shares), keeps the other holders' counts,
// and issues the remaining 20% shares to the company's own stock. Price
// unchanged (g_1817#convert, `when 2`).
func TestConvertTwoToFiveShares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Bob buys 1 PRR @100 from PRR")

	// Conversions only happen in the M&A round.
	if tc.ExecuteSilent("PRR convert") {
		t.Error("convert must require the M&A round")
	}

	tc.Execute("next MA")
	tc.Assert().Round("MA").CompanyValue("PRR", 100) // no sold-out bump for a 2-share corporation

	tc.Execute("PRR convert")
	tc.Assert().
		CompanyShareSize("PRR", 5).
		CompanyValue("PRR", 100). // price unchanged by the conversion
		President("PRR", "ALICE").
		PlayerShares("ALICE", "PRR", 2). // the 50% president cert becomes the 40% (2-of-5) cert
		PlayerShares("BOB", "PRR", 1)    // the other 50% cert is one 20% share of the new size
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 2 {
		t.Errorf("expected 2 new 20%% company-held shares, got %d", held)
	}
	// Total share records still add up to the share size.
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 5 {
		t.Errorf("expected 5 total shares, got %d", total)
	}
}

// TestConvertTwoToFivePresidentCert covers the engine's normal 2→5 shape: the
// president holds the only sold certificate (1 of 2 shares, the other still in
// the company treasury). The president ends at 40% (2 of 5) and exactly 3 × 20%
// shares sit in the company treasury; the price does not move.
func TestConvertTwoToFivePresidentCert(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")

	tc.Execute("next MA")
	tc.Execute("PRR convert")

	tc.Assert().
		CompanyShareSize("PRR", 5).
		CompanyValue("PRR", 100). // conversion never moves the price
		President("PRR", "ALICE").
		PlayerShares("ALICE", "PRR", 2) // 40% president certificate
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 3 {
		t.Errorf("expected 3 × 20%% shares in the company treasury, got %d", held)
	}
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 5 {
		t.Errorf("expected 5 total shares, got %d", total)
	}
}

// TestConvertFiveToTenShares verifies the 5→10 conversion is an ISSUANCE, not a
// split: holder counts are unchanged (each 20% certificate becomes a 10%
// certificate), 5 new 10% shares go to the company treasury and the price is
// unchanged (g_1817#convert, `when 5`).
func TestConvertFiveToTenShares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 5")
	tc.Execute("Alice buys 2 PRR @100 from PRR")
	tc.Execute("Bob buys 2 PRR @100 from PRR")

	tc.Execute("next MA")
	tc.Execute("PRR convert")

	tc.Assert().
		CompanyShareSize("PRR", 10).
		CompanyValue("PRR", 100).        // the price is kept — never halved
		PlayerShares("ALICE", "PRR", 2). // 40% → 20%: the count does not double
		PlayerShares("BOB", "PRR", 2).
		CertCount("ALICE", 1) // president cert covers 2 shares of the 10-share size

	// 1 old unsold share + 5 new 10% shares in the company treasury.
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 6 {
		t.Errorf("expected 6 company-held shares (1 old + 5 issued), got %d", held)
	}
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 10 {
		t.Errorf("expected 10 total shares, got %d", total)
	}
	// Percentages halve: Alice and Bob held 40% each of the 5-share company and
	// hold 20% each of the 10-share company, with 60% in the company treasury.
	if pct := tc.State().GetSharesHeld("ALICE", "PRR") * 100 / tc.State().Companies["PRR"].ShareSize; pct != 20 {
		t.Errorf("Alice's percentage must halve to 20%%, got %d%%", pct)
	}
}

// TestMergeTwoPlusTwo verifies the 2+2→5 merger: sum price snapped down,
// 1-for-1 conversion of every share into the survivor, the 5th share placed
// in the survivor's treasury, survivor president, and the absorbed
// corporation retired.
func TestMergeTwoPlusTwo(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	tc.Execute("Alice buys 1 B&O @100 from B&O")
	tc.Execute("Bob buys 1 B&O @100 from B&O")

	aliceCash, bobCash := 4800, 4800 // 5000 − 200 of par purchases

	tc.Execute("next MA")
	// A 2-share corporation never takes the sold-out bump (engine
	// g_1817#sold_out?: `total_shares > 2`), so both prices stay at $100.
	tc.Execute("merge PRR + B&O")

	tc.Assert().
		CompanyShareSize("B&O", 5).
		CompanyValue("B&O", 200). // $100 + $100 snapped down
		CompanyStatus("PRR", "LIQUIDATED").
		CompanyStatus("B&O", "").
		PlayerCash("ALICE", aliceCash). // no cash compensation in a 1-for-1 conversion
		PlayerCash("BOB", bobCash).
		PlayerShares("ALICE", "PRR", 0).
		PlayerShares("ALICE", "B&O", 2). // 1 PRR + 1 B&O share convert 1-for-1
		PlayerShares("BOB", "B&O", 2)
	if got := tc.State().GetSharesHeld("B&O", "B&O"); got != 1 {
		t.Errorf("expected 1 treasury share for the survivor, got %d", got)
	}

	if total := tc.State().GetTotalSharesHeld("B&O"); total != 5 {
		t.Errorf("expected 5 total shares after the merger, got %d", total)
	}
	if tc.ExecuteSilent("PRR convert") {
		t.Error("a liquidated corporation cannot convert")
	}
}

// TestMergeFivePlusFive verifies the 5+5→10 merger: average price snapped down,
// 1-for-1 exchange, and the presidency going to the LARGEST holder of the
// survivor — not the priority-deal player (engine g_1817#migrate_shares).
func TestMergeFivePlusFive(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	// Registration order sets priority: CAROL acts in the M&A round, but the
	// presidency must follow the merged holdings, not the priority deal.
	tc.Execute("player Carol 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("player Alice 5000")

	// A player may hold at most 60% of a 5-share corporation, so each company
	// is filled by more than one holder.
	tc.Execute("PRR par 100 Bob")
	tc.Execute("PRR float 0 5")
	tc.Execute("B&O par 100 Alice")
	tc.Execute("B&O float 0 5")
	tc.Execute("Bob buys 3 PRR @100 from PRR")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Carol buys 1 PRR @100 from PRR")
	tc.Execute("Alice buys 3 B&O @100 from B&O")
	tc.Execute("Bob buys 2 B&O @100 from B&O")
	tc.Assert().President("B&O", "ALICE").Secure("B&O", true)

	tc.Execute("next MA")
	// PRR (3 + 1 + 1) and B&O (3 + 2) are both 100% player-held → each takes
	// the sold-out +1 right (100 → 105) before the merger averages the prices.
	tc.Execute("merge PRR B&O")

	tc.Assert().
		CompanyShareSize("B&O", 10).
		CompanyValue("B&O", 105). // avg(105, 105)
		PlayerShares("ALICE", "B&O", 4).
		PlayerShares("BOB", "B&O", 5).
		PlayerShares("CAROL", "B&O", 1).
		President("B&O", "BOB"). // Bob holds 5 (largest); Carol's priority deal is irrelevant
		CompanyStatus("PRR", "LIQUIDATED")
	if total := tc.State().GetTotalSharesHeld("B&O"); total != 10 {
		t.Errorf("expected 10 total shares after the merger, got %d", total)
	}
	if tc.State().PriorityDeal != "CAROL" {
		t.Errorf("priority deal should remain Carol's, got %q", tc.State().PriorityDeal)
	}
}

// TestMARoundOrder verifies `next MA` switches rounds without touching the
// counters and orders players by operating value.
func TestMARoundOrder(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("player Carol 5000")

	tc.Execute("PRR par 100 Alice")
	tc.Execute("B&O par 100 Bob")
	tc.Execute("C&O par 50 Carol")

	tc.Execute("next MA")
	tc.Assert().
		Round("MA").
		RoundNumber(1). // untouched
		ORNumber(1).    // untouched
		TurnOrder("ALICE", "BOB", "CAROL")

	// Back to a normal round: counters still advance from where they were.
	tc.Execute("next SR")
	tc.Assert().Round("SR").RoundNumber(2).ORNumber(1)
}

// TestFriendlyShareTransfer verifies voluntary transfers at the current price
// and the presidency transfer they can trigger.
func TestFriendlyShareTransfer(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 5")
	tc.Execute("Alice buys 3 PRR @100 from PRR")
	tc.Execute("Alice cash -300")
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	tc.Assert().President("PRR", "ALICE").Secure("PRR", true)

	if tc.ExecuteSilent("Alice transfer 2 PRR to Bob") {
		t.Error("transfers must require the M&A round")
	}

	tc.Execute("next MA")
	tc.Execute("Alice transfer 2 PRR to Bob @100")

	tc.Assert().
		PlayerShares("ALICE", "PRR", 1).
		PlayerShares("BOB", "PRR", 3).
		President("PRR", "BOB") // Bob now holds more and Alice is below 60%
	if tc.State().Players["BOB"].Cash != 5000-100-200 {
		t.Errorf("Bob should pay $200 for 2 shares, has %d", tc.State().Players["BOB"].Cash)
	}
}

// TestMACommandsLegacyRejected verifies every E3 command cleanly errors outside
// 18USA.
func TestMACommandsLegacyRejected(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR float 500 10")
	tc.Execute("B&O float 500 10")

	if tc.ExecuteSilent("next MA") {
		t.Error("next MA must be rejected outside 18USA")
	}
	if tc.ExecuteSilent("PRR convert") {
		t.Error("convert must be rejected outside 18USA")
	}
	if tc.ExecuteSilent("merge PRR + B&O") {
		t.Error("merge must be rejected outside 18USA")
	}
	if tc.ExecuteSilent("Alice transfer 1 PRR to Bob") {
		t.Error("transfer must be rejected outside 18USA")
	}
	if tc.ExecuteSilent("PRR liquidate 0") {
		t.Error("liquidate must be rejected outside 18USA")
	}
}

// TestMergeTwoPlusTwoWithCompanyStock verifies the 2+2→5 merger when each
// corporation still holds its own unsold share. Each enters as president (1)
// + company stock (1); after the 1-for-1 conversion the survivor holds the two
// converted player shares plus both companies' unsold shares in its treasury,
// and exactly one new share is issued to reach the full 5.
func TestMergeTwoPlusTwoWithCompanyStock(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	// Each 2-share corporation: president to a player, 1 share unsold.
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Bob buys 1 B&O @100 from B&O")

	tc.Execute("next MA")
	tc.Execute("merge PRR + B&O")

	tc.Assert().
		CompanyShareSize("B&O", 5).
		PlayerShares("ALICE", "B&O", 1). // PRR president converts 1-for-1
		PlayerShares("BOB", "B&O", 1).   // B&O president keeps its share
		CompanyStatus("PRR", "LIQUIDATED")

	// Both unsold shares pass to the survivor's treasury (1 + 1) plus the one
	// new share that fills the 5-share size: 3 company-held shares, no POOL
	// records (nobody sold).
	if held := tc.State().GetSharesHeld("B&O", "B&O"); held != 3 {
		t.Errorf("expected 3 company-held shares for the survivor, got %d", held)
	}
	if pool := tc.State().GetPoolShares("B&O"); pool != 0 {
		t.Errorf("expected no bank-pool shares for the survivor, got %d", pool)
	}
	if total := tc.State().GetTotalSharesHeld("B&O"); total != 5 {
		t.Errorf("expected all 5 survivor shares issued, got %d", total)
	}
}
