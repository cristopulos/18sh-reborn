package testing_test

import (
	stdtesting "testing"

	"18sh-backend/internal/domain/game/variants"
	"18sh-backend/internal/testing"
)

// Test18USAPrivates verifies the 30 official 18USA privates P1–P30
// (faces 30/40/60/80/90/120, revenue 0 — ability privates).
func Test18USAPrivates(t *stdtesting.T) {
	privates := variants.GetPrivateCompanies("18USA")
	if len(privates) != 30 {
		t.Fatalf("expected 30 privates, got %d", len(privates))
	}

	expectedFaces := map[string]int{
		"P1": 30, "P2": 40, "P3": 30, "P4": 40, "P5": 30, "P6": 30,
		"P7": 40, "P8": 40, "P9": 40, "P10": 40, "P11": 40,
		"P12": 60, "P13": 60, "P14": 60, "P15": 60, "P16": 60, "P17": 60, "P18": 60,
		"P19": 80, "P20": 80, "P21": 80, "P22": 80, "P23": 80,
		"P24": 90, "P25": 90, "P26": 90, "P27": 90, "P28": 90,
		"P29": 120, "P30": 120,
	}

	for _, p := range privates {
		want, ok := expectedFaces[p.Name]
		if !ok {
			t.Errorf("unexpected private ID %q", p.Name)
			continue
		}
		if p.FaceValue != want {
			t.Errorf("%s face value: want $%d, got $%d", p.Name, want, p.FaceValue)
		}
		if p.Revenue != 0 {
			t.Errorf("%s revenue: 18USA privates are ability privates (0), got %d", p.Name, p.Revenue)
		}
		if p.FullName == "" {
			t.Errorf("%s missing official full name", p.Name)
		}
	}

	// Spot-check verbatim names from the rulebook extraction.
	spot := map[string]string{
		"P1":  "Lehigh Coal Mine Co.",
		"P10": "Carnegie Steel Company",
		"P17": "Great Northern Railway",
		"P24": "Anaconda Copper",
		"P29": "Bankrupt Railroad",
		"P30": "Double Heading",
	}
	for id, name := range spot {
		found := false
		for _, p := range privates {
			if p.Name == id {
				found = true
				if p.FullName != name {
					t.Errorf("%s name: want %q, got %q", id, name, p.FullName)
				}
				break
			}
		}
		if !found {
			t.Errorf("private %s not found", id)
		}
	}
}

// TestUnknownVariantHasNoPrivates verifies the silent 1830 fallback is gone.
func TestUnknownVariantHasNoPrivates(t *stdtesting.T) {
	// 1846 has its own 12-primate draft set since Phase F3.
	if privates := variants.GetPrivateCompanies("1846"); len(privates) != 12 {
		t.Errorf("1846 should have 12 privates, got %d", len(privates))
	}
	if privates := variants.GetPrivateCompanies("made-up"); len(privates) != 0 {
		t.Errorf("unknown variant should have no privates, got %d", len(privates))
	}
	// 1830 keeps its privates.
	if privates := variants.GetPrivateCompanies("1830"); len(privates) != 6 {
		t.Errorf("1830 should keep its 6 privates, got %d", len(privates))
	}
}

// TestAuctionErrorsWithoutPrivates verifies start_auction returns a clear
// error for variants without private companies.
func TestAuctionErrorsWithoutPrivates(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("player Alice 1000")
	tc.Execute("set_order ALICE")

	if tc.ExecuteSilent("start_auction") {
		t.Error("start_auction must fail for a variant without privates")
	}
	if tc.State().Auction != nil {
		t.Error("no auction state should be created")
	}
}
