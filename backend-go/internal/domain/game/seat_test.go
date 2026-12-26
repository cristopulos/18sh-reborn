package game

import (
	"testing"

	"18sh-backend/internal/domain/entity"
)

func addSeatPlayer(s *State, name string) {
	s.AddPlayer(&entity.Player{Name: name})
	s.TurnOrder = append(s.TurnOrder, name)
}

// TestSeatAfterSkipsBankrupt covers solo tables, two-player games with one
// bankrupt player, and a three-player table whose middle seat is bankrupt.
func TestSeatAfterSkipsBankrupt(t *testing.T) {
	s := NewState("seats", "1830")
	addSeatPlayer(s, "ALICE")
	if got := s.SeatAfter("ALICE"); got != "ALICE" {
		t.Errorf("solo SeatAfter(ALICE) = %q, want ALICE", got)
	}
	if got := s.SeatAfter("NOBODY"); got != "" {
		t.Errorf("unknown SeatAfter(NOBODY) = %q, want empty", got)
	}

	s = NewState("seats", "1830")
	addSeatPlayer(s, "ALICE")
	addSeatPlayer(s, "BOB")
	s.Players["ALICE"].Bankrupt = true
	if got := s.SeatAfter("BOB"); got != "BOB" {
		t.Errorf("two players, ALICE bankrupt: SeatAfter(BOB) = %q, want BOB", got)
	}
	if got := s.SeatAfter("ALICE"); got != "BOB" {
		t.Errorf("two players, ALICE bankrupt: SeatAfter(ALICE) = %q, want BOB", got)
	}

	s = NewState("seats", "1830")
	addSeatPlayer(s, "ALICE")
	addSeatPlayer(s, "BOB")
	addSeatPlayer(s, "CAT")
	s.Players["BOB"].Bankrupt = true
	if got := s.SeatAfter("ALICE"); got != "CAT" {
		t.Errorf("three players, BOB bankrupt: SeatAfter(ALICE) = %q, want CAT", got)
	}
	if got := s.SeatAfter("CAT"); got != "ALICE" {
		t.Errorf("three players, BOB bankrupt: SeatAfter(CAT) = %q, want ALICE", got)
	}
	if got := s.SeatAfter("BOB"); got != "CAT" {
		t.Errorf("three players, BOB bankrupt: SeatAfter(BOB) = %q, want CAT", got)
	}

	s.Players["ALICE"].Bankrupt = true
	s.Players["CAT"].Bankrupt = true
	if got := s.SeatAfter("ALICE"); got != "" {
		t.Errorf("all bankrupt: SeatAfter(ALICE) = %q, want empty", got)
	}
}
