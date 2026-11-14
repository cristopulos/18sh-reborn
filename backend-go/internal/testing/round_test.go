package testing_test

import (
	"os"
	"path/filepath"
	stdtesting "testing"

	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/testing"
)

// TestRoundTransitions pins the intended next SR|OR semantics (Phase A1):
// new games start at SR 1, ORs are numbered within the stock round, and
// SR transitions reset the OR counter.
func TestRoundTransitions(t *stdtesting.T) {
	tc := testing.NewContext(t)

	// New game starts at SR 1 with OR counter ready for the first OR.
	tc.Assert().
		Round("SR").
		RoundNumber(1).
		ORNumber(1)

	// SR1 → OR1: RoundNumber unchanged, OR stays at the round's first OR.
	tc.Execute("next OR")
	tc.Assert().
		Round("OR").
		RoundNumber(1).
		ORNumber(1)

	// OR1 → OR2.
	tc.Execute("next OR")
	tc.Assert().
		Round("OR").
		RoundNumber(1).
		ORNumber(2)

	// OR2 → SR2: stock round advances, OR counter resets.
	tc.Execute("next SR")
	tc.Assert().
		Round("SR").
		RoundNumber(2).
		ORNumber(1)

	// SR2 → OR1 again.
	tc.Execute("next OR")
	tc.Assert().
		Round("OR").
		RoundNumber(2).
		ORNumber(1)

	// Unknown round types are rejected.
	if tc.ExecuteSilent("next XX") {
		t.Error("next XX should fail")
	}
	tc.Assert().
		Round("OR").
		RoundNumber(2).
		ORNumber(1)
}

// TestIncomePaidOncePerORTransition verifies income is paid exactly once per
// OR transition (both players and companies) and not at all on SR transitions.
func TestIncomePaidOncePerORTransition(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice income 50")
	tc.Execute("PRR income 25")

	// SR→OR transition: income paid once.
	tc.Execute("next OR")
	tc.Assert().
		PlayerCash("ALICE", 650).
		CompanyCash("PRR", 25)

	// OR→OR transition: income paid once again (not twice).
	tc.Execute("next OR")
	tc.Assert().
		PlayerCash("ALICE", 700).
		CompanyCash("PRR", 50)

	// SR transition: no income payout.
	tc.Execute("next SR")
	tc.Assert().
		PlayerCash("ALICE", 700).
		CompanyCash("PRR", 50)
}

// TestOldSaveMigration ensures a legacy save (no orNumber field) defaults
// ORNumber to 1 on the load path.
func TestOldSaveMigration(t *stdtesting.T) {
	dir := t.TempDir()
	repo := persistence.NewRepository(dir)

	legacyJSON := `{
		"gameName": "legacy",
		"gameVariant": "1846",
		"round": "OR",
		"roundNumber": 3
	}`
	if err := os.WriteFile(filepath.Join(dir, "legacy.json"), []byte(legacyJSON), 0644); err != nil {
		t.Fatalf("failed to write legacy save: %v", err)
	}

	state, err := repo.Load("legacy")
	if err != nil {
		t.Fatalf("failed to load legacy save: %v", err)
	}

	if state.ORNumber != 1 {
		t.Errorf("expected migrated ORNumber 1, got %d", state.ORNumber)
	}
	if state.RoundNumber != 3 {
		t.Errorf("expected RoundNumber preserved (3), got %d", state.RoundNumber)
	}
}
