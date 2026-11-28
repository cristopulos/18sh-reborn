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
	if pool := tc.State().GetPoolShares("PRR"); pool != 2 {
		t.Fatalf("expected 2 IPO shares, got %d", pool)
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

// TestConvertTwoToFiveShares verifies the 2→5 conversion: three new 20% shares
// to the POOL, price unchanged, president kept.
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
	tc.Assert().Round("MA")

	tc.Execute("PRR convert")
	tc.Assert().
		CompanyShareSize("PRR", 5).
		CompanyValue("PRR", 100). // price unchanged
		President("PRR", "ALICE").
		PlayerShares("ALICE", "PRR", 1).
		PlayerShares("BOB", "PRR", 1)
	if pool := tc.State().GetPoolShares("PRR"); pool != 3 {
		t.Errorf("expected 3 new 20%% shares in the POOL, got %d", pool)
	}
	// Total share records still add up to the share size.
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 5 {
		t.Errorf("expected 5 total shares, got %d", total)
	}
}

// TestConvertFiveToTenShares verifies the 5→10 conversion: counts double, the
// price halves and re-snaps, and the POOL is untouched in a fully-held company.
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
		CompanyValue("PRR", 50). // halved and re-snapped to the $50 cell
		PlayerShares("ALICE", "PRR", 4).
		PlayerShares("BOB", "PRR", 4).
		CertCount("ALICE", 3) // 4 shares, president cert covers 2 → 3 certs
	if pool := tc.State().GetPoolShares("PRR"); pool != 2 {
		t.Errorf("expected the single old pool share to become 2, got %d", pool)
	}
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 10 {
		t.Errorf("expected 10 total shares, got %d", total)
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
// 1-for-1 exchange, and the acting player taking the survivor presidency.
func TestMergeFivePlusFive(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("set_order Bob Alice") // priority deal → BOB (the acting player)

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 5")
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 5")
	tc.Execute("Bob buys 5 PRR @100 from PRR")
	tc.Execute("Alice buys 3 B&O @100 from B&O")
	tc.Execute("Bob buys 2 B&O @100 from B&O")
	tc.Assert().President("B&O", "ALICE").Secure("B&O", true)

	tc.Execute("next MA")
	tc.Execute("merge PRR B&O")

	tc.Assert().
		CompanyShareSize("B&O", 10).
		CompanyValue("B&O", 100). // avg(100, 100)
		PlayerShares("ALICE", "B&O", 3).
		PlayerShares("BOB", "B&O", 7).
		President("B&O", "BOB"). // acting player holds more
		CompanyStatus("PRR", "LIQUIDATED")
	if total := tc.State().GetTotalSharesHeld("B&O"); total != 10 {
		t.Errorf("expected 10 total shares after the merger, got %d", total)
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

// TestMergeTwoPlusTwoWithPoolShares verifies the 2+2→5 merger when both
// corporations already have POOL-held shares. Each corporation enters as
// president (1) + POOL (1); after the 1-for-1 conversion the survivor holds
// 4 of its 5 shares (2 with players, 2 in the POOL) and exactly 1 treasury
// share must be issued to reach the full 5. The pre-fix formula summed the
// POOL records into the survivor's holdings AND subtracted the POOL again,
// double-counting and under-issuing (only 4 shares in play).
func TestMergeTwoPlusTwoWithPoolShares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	// Each 2-share corporation: president to a player, 1 share left in POOL.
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

	// Distribution derived from the code: both IPO-held shares convert into
	// the survivor's POOL (1 from PRR + 1 from B&O) → POOL 2; the remaining
	// 5 − (2 player + 2 POOL) = 1 share goes to the survivor's treasury.
	if pool := tc.State().GetPoolShares("B&O"); pool != 2 {
		t.Errorf("expected 2 POOL shares for the survivor, got %d", pool)
	}
	if treasury := tc.State().GetSharesHeld("B&O", "B&O"); treasury != 1 {
		t.Errorf("expected 1 treasury share for the survivor, got %d", treasury)
	}
	if total := tc.State().GetTotalSharesHeld("B&O"); total != 5 {
		t.Errorf("expected all 5 survivor shares issued, got %d", total)
	}
}
