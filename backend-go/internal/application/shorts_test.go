package application_test

import (
	"os"
	"path/filepath"
	"testing"

	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/testutil"
)

// TestShortValidationBranches covers the 18USA short-selling bounds (Phase C1).
func TestShortValidationBranches(t *testing.T) {
	t.Run("share size must be 5 or 10", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("player Alice 600")
		tc.Execute("TWO float 0 2")
		tc.Execute("TWO revenue 10 keep") // operated, but wrong share size
		if tc.ExecuteSilent("Alice short 1 TWO @100") {
			t.Error("2-share companies must not be shortable")
		}
	})

	t.Run("company must be operated", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("player Alice 600")
		tc.Execute("PRR float 0 10")
		if tc.ExecuteSilent("Alice short 1 PRR @100") {
			t.Error("unoperated companies must not be shortable")
		}
		// After operating once, shorting works.
		tc.Execute("PRR revenue 10 keep")
		tc.Assert().CompanyOperated("PRR", true)
		tc.Execute("Alice short 1 PRR @100")
		tc.Assert().PlayerShorts("ALICE", "PRR", 1)
	})

	t.Run("open shorts capped at the share size", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 18USA")
		tc.Execute("player Alice 2000")
		tc.Execute("player Bob 2000")
		tc.Execute("player Charlie 2000")
		tc.Execute("PRR par 100")
		tc.Execute("PRR float 0 10")
		tc.Execute("PRR revenue 10 keep")
		tc.Execute("next SR") // past the company's formation stock round

		// 10-share company: at most 10 open shorts (18USA §11.2 manual cap).
		tc.Execute("Alice short 4 PRR @100")
		tc.Execute("Bob short 4 PRR @100")
		tc.Execute("Charlie short 2 PRR @100")
		tc.Assert().TotalShorts("PRR", 10)

		// The 11th short must fail.
		if tc.ExecuteSilent("Charlie short 1 PRR @100") {
			t.Error("a 10-share company can hold at most 10 shorts")
		}
		tc.Assert().TotalShorts("PRR", 10)
	})

	t.Run("5-share company caps at five shorts", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 18USA")
		tc.Execute("player Alice 2000")
		tc.Execute("player Bob 2000")
		tc.Execute("player Charlie 2000")
		tc.Execute("PRR par 100")
		tc.Execute("PRR float 0 5")
		tc.Execute("PRR revenue 10 keep")
		tc.Execute("next SR") // past the company's formation stock round

		tc.Execute("Alice short 2 PRR @100")
		tc.Execute("Bob short 2 PRR @100")
		tc.Execute("Charlie short 1 PRR @100")
		tc.Assert().TotalShorts("PRR", 5)

		if tc.ExecuteSilent("Charlie short 1 PRR @100") {
			t.Error("a 5-share company can hold at most 5 shorts")
		}
		tc.Assert().TotalShorts("PRR", 5)
	})

	t.Run("shorter must hold zero shares", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("player Alice 600")
		tc.Execute("PRR float 0 10")
		tc.Execute("PRR revenue 10 keep")
		tc.Execute("Alice buys 2 PRR @100 from PRR")

		if tc.ExecuteSilent("Alice short 1 PRR @100") {
			t.Error("holding shares must prevent shorting")
		}
		tc.Assert().PlayerShorts("ALICE", "PRR", 0)
	})

	t.Run("proceeds from current value", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("player Alice 600")
		tc.Execute("PRR float 0 10")
		tc.Execute("PRR value 120")
		tc.Execute("PRR revenue 10 keep")

		// No price given → company's current value ($120) used.
		tc.Execute("Alice short 2 PRR")
		tc.Assert().PlayerCash("ALICE", 840)
	})
}

// TestShortMintDoesNotInflateTrackerAvailability verifies that the borrowed
// pool share a short mints (engine g_1817#short) does not inflate tracker-mode
// availability: GetAvailableShares is ShareSize minus real player holdings,
// so the mint stays inside the synthetic budget and availability is conserved.
func TestShortMintDoesNotInflateTrackerAvailability(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("sharestobank on")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("PRR revenue 10 keep")

	// PRR: 10 shares in the synthetic budget, all available.
	tc.Assert().AvailableShares("PRR", 10)

	tc.Execute("Alice short 3 PRR @100")

	// Each short mints one borrowed pool record, but availability is
	// ShareSize-based: still exactly 10.
	tc.Assert().
		AvailableShares("PRR", 10).
		TotalShares("PRR", 3).
		TotalShorts("PRR", 3)

	// Covering consumes the borrowed records; the budget returns to ShareSize.
	// (Tracker mode has no materialized treasury — the no-source bank form is
	// the legal channel.)
	buyResult(t, "Alice buys 3 PRR @100", tc)
	tc.Assert().
		TotalShares("PRR", 0).
		AvailableShares("PRR", 10).
		TotalShorts("PRR", 0)
}

// TestShortSweepAfterUndo verifies undo restores shorts along with everything else.
func TestShortSweepAfterUndo(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR revenue 10 keep")
	tc.Execute("Alice short 5 PRR @100")
	tc.Assert().TotalShorts("PRR", 5)
	tc.Execute("undo")
	tc.Assert().
		TotalShorts("PRR", 0).
		PlayerCash("ALICE", 600)
}

// TestLegacyNegativeCountsMigrated verifies old saves with negative share
// counts are split into the Shorts list on load (Phase C1 migration).
func TestLegacyNegativeCountsMigrated(t *testing.T) {
	dir := t.TempDir()
	repo := persistence.NewRepository(dir)

	legacyJSON := `{
		"gameName": "legacy-shorts",
		"gameVariant": "1846",
		"round": "SR",
		"roundNumber": 1,
		"players": {"ALICE": {"name": "ALICE", "cash": 800, "income": 0, "color": "#E07070"}},
		"companies": {"PRR": {"name": "PRR", "cash": 500, "value": 100, "shareSize": 10, "income": 0, "lastRevenue": 0}},
		"shares": [
			{"owner": "PRR", "company": "PRR", "count": 10},
			{"owner": "BOB", "company": "PRR", "count": -3}
		]
	}`
	if err := os.WriteFile(filepath.Join(dir, "legacy-shorts.json"), []byte(legacyJSON), 0644); err != nil {
		t.Fatalf("failed to write legacy save: %v", err)
	}

	state, err := repo.Load("legacy-shorts")
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}

	// Negative count must be gone from Shares...
	for _, share := range state.Shares {
		if share.Owner == "BOB" {
			t.Errorf("legacy negative share entry should have been migrated, got %+v", share)
		}
	}
	// ...and present in Shorts.
	if state.GetShortCountFor("BOB", "PRR") != 3 {
		t.Errorf("expected BOB to have 3 shorts after migration, got %d", state.GetShortCountFor("BOB", "PRR"))
	}
	if state.GetShortCount("PRR") != 3 {
		t.Errorf("expected PRR total shorts 3, got %d", state.GetShortCount("PRR"))
	}
	// Availability must no longer be inflated by the negative entry: the
	// company holds its 10 issued shares (all buyable from it) — 13 with the bug.
	if avail := state.GetAvailableShares("PRR"); avail != 10 {
		t.Errorf("expected 10 available shares after migration, got %d", avail)
	}
}

// TestShortsGatedByVariant (T10) verifies short selling is an 18USA module:
// engine variants without shorts reject the command; 18USA accepts it.
func TestShortsGatedByVariant(t *testing.T) {
	t.Run("1830 rejects shorts", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1830")
		tc.Execute("player Alice 600")
		tc.Execute("PRR par 67")
		if tc.ExecuteSilent("Alice short 1 PRR @67") {
			t.Error("1830 must reject short selling")
		}
		tc.Assert().PlayerShorts("ALICE", "PRR", 0)
		if cash := tc.State().Players["ALICE"].Cash; cash != 600 {
			t.Errorf("a rejected short must not pay proceeds, got $%d", cash)
		}
	})

	t.Run("18USA accepts shorts", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 18USA")
		tc.Execute("player Alice 5000")
		tc.Execute("PRR par 100")
		tc.Execute("PRR float 0 10")
		tc.Execute("PRR revenue 10 keep")
		tc.Execute("next SR") // past the company's formation stock round
		tc.Execute("Alice short 1 PRR @100")
		tc.Assert().
			PlayerShorts("ALICE", "PRR", 1).
			PlayerCash("ALICE", 5100)
	})
}
