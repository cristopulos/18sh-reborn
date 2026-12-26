package application_test

import (
	"testing"

	"18sh-backend/internal/domain/game"
)

// TestRule_18USARedMovesTokenToLiquidation pins 18USA 12.6: "If a company ends
// its turn without a train, its share price token is immediately placed in the
// liquidation space." The token is at 0l (worth $0) at once, so acquire and
// short are refused, undo restores the previous cell, and the recorded
// liquidation settles the company.
func TestRule_18USARedMovesTokenToLiquidation(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	openUP(t, tc)
	tc.Execute("SP par 100 5 B")
	tc.Execute("B buys 3 SP from SP")
	before := tc.State().Companies["UP"].MarketPos

	tc.Execute("UP red")
	up := tc.State().Companies["UP"]
	if up.MarketPos != 0 || up.Value != 0 || up.Status != game.CompanyStatusRed {
		t.Fatalf("after red: pos %d value %d status %q, want 0/0/RED",
			up.MarketPos, up.Value, up.Status)
	}

	reject(t, tc, "C short 1 UP", "cannot be shorted")
	reject(t, tc, "UP acquire SP 100", "use: UP liquidate")

	// Undo puts the token back on its previous cell before the mark.
	tc.Execute("undo")
	up = tc.State().Companies["UP"]
	if up.MarketPos != before || up.Status == game.CompanyStatusRed || up.Value == 0 {
		t.Errorf("after undo: pos %d (want %d) value %d status %q",
			up.MarketPos, before, up.Value, up.Status)
	}

	// Mark again and settle it with the recorded liquidation.
	tc.Execute("UP red")
	tc.Execute("UP liquidate 0")
	if got := tc.State().Companies["UP"].Status; got != game.CompanyStatusLiquidated {
		t.Errorf("status after liquidate: got %q, want LIQUIDATED", got)
	}
}
