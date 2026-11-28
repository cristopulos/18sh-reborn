package game

import (
	"testing"

	"18sh-backend/internal/domain/entity"
)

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

// TestMigrateRemapsLegacyReservedOwners: saves from the reserved-bucket era kept
// issued stock under "ISSUE" and pre-float IPO shares under "IPO". Both are
// abstract owners; the migration hands the shares to the owning company, or to
// the bank pool when a floated company's leftover IPO stock meets the new
// ownership model.
func TestMigrateRemapsLegacyReservedOwners(t *testing.T) {
	s := NewState("legacy", "18USA")
	company := &entity.Company{Name: "PRR", ShareSize: 10, Floated: true}
	s.AddCompany(company)
	bank := &entity.Company{Name: "B&O", ShareSize: 10}
	s.AddCompany(bank)
	s.Shares = []*entity.Share{
		entity.NewShare("ISSUE", "PRR", 4),
		entity.NewShare("IPO", "PRR", 2), // floated → bank pool
		entity.NewShare("IPO", "B&O", 3), // not floated → company
	}

	s.Migrate()

	if got := s.GetSharesHeld("PRR", "PRR"); got != 4 {
		t.Errorf("ISSUE stock must belong to the company: got %d", got)
	}
	if got := s.GetPoolShares("PRR"); got != 2 {
		t.Errorf("a floated company's IPO stock must pass to the bank pool: got %d", got)
	}
	if got := s.GetSharesHeld("B&O", "B&O"); got != 3 {
		t.Errorf("pre-float IPO stock must belong to the company: got %d", got)
	}
	for _, share := range s.Shares {
		if share.Owner == "ISSUE" || share.Owner == "IPO" {
			t.Errorf("reserved owner %q survived the migration", share.Owner)
		}
	}
}
