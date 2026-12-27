package game

import "testing"

// The bank and the pool are entities of their own: neither may resolve to a
// private, not even as a prefix (18USA "BANK" -> Bankrupt Railroad).
func TestFindPrivateReservedNames(t *testing.T) {
	roster := []*PrivateCompany{
		{Name: "P29", FullName: "Bankrupt Railroad"},
		{Name: "P9", FullName: "Pool Hall"},
	}
	for _, typed := range []string{"BANK", "POOL", "bank", " Pool "} {
		found, _, _ := FindPrivate(roster, "18USA", typed)
		if found != nil {
			t.Fatalf("FindPrivate(%q) found %s, want none", typed, found.Name)
		}
	}
	if found, _, _ := FindPrivate(roster, "18USA", "BANKR"); found == nil || found.Name != "P29" {
		t.Fatalf("a longer prefix must still match: %v", found)
	}
}
