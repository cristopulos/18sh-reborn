package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

// TestBuyerMustResolve verifies unresolvable buyer names no longer grant free shares.
func TestBuyerMustResolve(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("sharestobank on")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")

	// Ghost buyer must be rejected.
	if tc.ExecuteSilent("GHOST buys 1 PRR @100") {
		t.Error("unresolvable buyer must be rejected")
	}
	// No free shares were granted.
	tc.Assert().
		PlayerShares("GHOST", "PRR", 0).
		AvailableShares("PRR", 10)

	// Player and company buyers still work.
	tc.Execute("Alice buys 1 PRR @100")
	tc.Assert().PlayerShares("ALICE", "PRR", 1)

	tc.Execute("PRR cash +200")
	tc.Execute("PRR buys 1 PRR @100")
	tc.Assert().
		PlayerShares("PRR", "PRR", 1).
		TotalShares("PRR", 2)
}

// TestRemovePlayerMovesSharesToPool verifies shares (and shorts) of a removed
// player land in the reserved POOL owner instead of vanishing.
func TestRemovePlayerMovesSharesToPool(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("sharestobank on")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")
	tc.Execute("player Charlie 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("PRR revenue 10 keep")

	tc.Execute("Alice buys 3 PRR @100")
	tc.Execute("Bob buys 1 PRR @100")
	tc.Execute("Charlie short 2 PRR @100")

	tc.Execute("remove Bob")
	tc.Execute("remove Charlie")

	tc.Assert().
		PlayerNotExists("BOB").
		PlayerNotExists("CHARLIE").
		PlayerShares("BOB", "PRR", 0).
		PlayerShorts("BOB", "PRR", 0)

	// POOL now holds Bob's 1 share plus the 2 borrowed shares Charlie's short
	// minted (engine g_1817#short); Alice keeps her 3.
	tc.Assert().
		PlayerShares("ALICE", "PRR", 3)
	if pool := tc.State().GetPoolShares("PRR"); pool != 3 {
		t.Errorf("expected POOL to hold 3 PRR shares (1 sold + 2 borrowed), got %d", pool)
	}
	if shorts := tc.State().GetShortCountFor("POOL", "PRR"); shorts != 2 {
		t.Errorf("expected POOL to hold 2 PRR shorts, got %d", shorts)
	}

	// POOL holdings stay buyable from the bank; availability is ShareSize
	// minus real player holdings (Alice's 3) — the pool's records (1 sold +
	// 2 borrowed) live inside that synthetic budget.
	tc.Assert().AvailableShares("PRR", 7)

	// POOL receives no dividends (no player/company behind it). The treasury
	// is topped up first: dividends are capped by company cash (T6), so an
	// unfunded payout would now be rejected instead of driving the treasury
	// negative.
	tc.Execute("PRR cash 90") // $10 kept revenue + $90 = $100 available
	tc.Execute("PRR dividends 100")
	if pool := tc.State().GetPoolShares("PRR"); pool != 3 {
		t.Errorf("POOL shares should not be distributed, got %d", pool)
	}
}

// TestPoolNameReserved verifies players cannot claim the POOL name.
func TestPoolNameReserved(t *testing.T) {
	tc := testutil.NewContext(t)
	if tc.ExecuteSilent("player POOL 600") {
		t.Error("POOL must be a reserved player name")
	}
}

// TestUndoRestoresRemovePlayer verifies undo after a remove returns the player
// and clears the POOL records.
func TestUndoRestoresRemovePlayer(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("sharestobank on")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("Alice buys 3 PRR @100")
	tc.Execute("remove Alice")
	if pool := tc.State().GetPoolShares("PRR"); pool != 3 {
		t.Fatalf("expected POOL to hold 3 shares, got %d", pool)
	}

	tc.Execute("undo")
	tc.Assert().
		PlayerExists("ALICE").
		PlayerShares("ALICE", "PRR", 3)
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Errorf("expected POOL emptied after undo, got %d", pool)
	}
}
