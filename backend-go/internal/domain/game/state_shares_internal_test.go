package game

import "testing"

// TestAddSharesRejectsFreshNegative: subtracting from a holding that was never
// created must not manufacture a negative record (AddShares keeps its
// signature and silently ignores the append). Existing records still adjust
// normally, and shorts keep living in State.Shorts.
func TestAddSharesRejectsFreshNegative(t *testing.T) {
	s := NewState("Test", "1830")

	s.AddShares("ALICE", "PRR", -3)
	if got := s.GetSharesHeld("ALICE", "PRR"); got != 0 {
		t.Fatalf("fresh negative record leaked: GetSharesHeld = %d, want 0", got)
	}
	if len(s.Shares) != 0 {
		t.Fatalf("expected no share records, got %d", len(s.Shares))
	}

	// A real holding can still be reduced, including to zero (entry removed).
	s.AddShares("ALICE", "PRR", 4)
	s.AddShares("ALICE", "PRR", -1)
	if got := s.GetSharesHeld("ALICE", "PRR"); got != 3 {
		t.Fatalf("GetSharesHeld = %d, want 3", got)
	}
	s.AddShares("ALICE", "PRR", -3)
	if got := s.GetSharesHeld("ALICE", "PRR"); got != 0 {
		t.Fatalf("GetSharesHeld = %d, want 0 after full sale", got)
	}
	if len(s.Shares) != 0 {
		t.Fatalf("zero-count record should be removed, got %d records", len(s.Shares))
	}

	// Short positions use their own list and stay independent.
	s.AddShort("ALICE", "PRR", 2)
	if got := s.GetSharesHeld("ALICE", "PRR"); got != 0 {
		t.Fatalf("short leaked into long holdings: %d", got)
	}
}
