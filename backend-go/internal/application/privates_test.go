package application_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/domain/game/variants"
	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/testutil"
)

// Test18USAPrivates verifies the 30 official 18USA privates P1–P30
// (faces 30/40/60/80/90/120, revenue 0 — ability privates).
func Test18USAPrivates(t *testing.T) {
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
func TestUnknownVariantHasNoPrivates(t *testing.T) {
	// 1846 has its own 12-private set since Phase F3.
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

// TestBuyPrivateManualAcrossVariants verifies the manual private acquisition
// path works in every variant that has a private roster (1830 and 1846 are
// pinned here; the auction machinery is retired).
func TestBuyPrivateManualAcrossVariants(t *testing.T) {
	tests := []struct {
		variant string
		name    string
		face    int
		revenue int
	}{
		{variant: "1830", name: "C&SL", face: 40, revenue: 10},
		{variant: "1846", name: "MS", face: 140, revenue: 0},
	}

	for _, tt := range tests {
		t.Run(tt.variant, func(t *testing.T) {
			tc := testutil.NewContext(t)
			tc.Execute("variant " + tt.variant)
			tc.Execute("player Alice 1000")
			tc.Execute("player Bob 1000")

			tc.Execute("buy " + tt.name)
			private := tc.State().GetPrivate(tt.name)
			if private == nil {
				t.Fatalf("buy %s did not materialise the private roster", tt.name)
			}
			if private.Owner != "ALICE" {
				t.Errorf("%s owner: want ALICE, got %q", tt.name, private.Owner)
			}
			if private.SoldFor != tt.face {
				t.Errorf("%s soldFor: want %d, got %d", tt.name, tt.face, private.SoldFor)
			}
			tc.Assert().
				PlayerCash("ALICE", 1000-tt.face).
				PlayerIncome("ALICE", tt.revenue)
		})
	}
}

// TestBuyPrivateNamedBuyer verifies both explicit-buyer forms: the global
// `buy <private> <player>` and the entity form `<player> buy <private>`, plus
// the unknown-buyer error naming the roster.
func TestBuyPrivateNamedBuyer(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")

	tc.Execute("buy P15 Bob")
	private := tc.State().GetPrivate("P15")
	if private == nil || private.Owner != "BOB" {
		t.Fatalf("buy P15 Bob: owner = %v, want BOB", private)
	}
	tc.Assert().PlayerCash("BOB", 1000-private.SoldFor)

	tc.Execute("Alice buy P14")
	gt := tc.State().GetPrivate("P14")
	if gt == nil || gt.Owner != "ALICE" {
		t.Fatalf("Alice buy P14: owner = %v, want ALICE", gt)
	}
	tc.Assert().PlayerCash("ALICE", 1000-gt.SoldFor)

	cmd := game.ParseCommandParts(strings.Fields("buy P16 CAROL"))
	res := tc.Service().Execute(cmd)
	if res.Success {
		t.Fatal("buy with an unknown buyer should fail")
	}
	if !strings.Contains(res.Message, `Unknown player "CAROL"`) {
		t.Errorf("unknown-buyer message = %q", res.Message)
	}
}

// TestBuyPrivateDefaultsToCheapest verifies the omitted-name form buys the
// cheapest unsold private at face value.
func TestBuyPrivateDefaultsToCheapest(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")

	tc.Execute("buy") // SVN is the cheapest 1830 private ($20)
	tc.Assert().
		PrivateOwner("SVN", "ALICE").
		PrivateSoldFor("SVN", 20).
		PlayerCash("ALICE", 980)

	// The rest of the roster exists but is still unsold.
	if got := len(tc.State().Privates); got != 6 {
		t.Errorf("1830 roster: want 6 privates, got %d", got)
	}
	if next := tc.State().CheapestUnsoldPrivate(); next == nil || next.Name != "C&SL" {
		t.Errorf("next cheapest should be C&SL, got %+v", next)
	}
}

// TestBuyPrivateErrorsWithoutRoster verifies variants without private
// companies get a clear error instead of a silent 1830 fallback.
func TestBuyPrivateErrorsWithoutRoster(t *testing.T) {
	tc := testutil.NewContext(t) // 18Mex has no private companies
	tc.Execute("player Alice 1000")

	if tc.ExecuteSilent("buy") {
		t.Error("buy must fail for a variant without privates")
	}
	if len(tc.State().Privates) != 0 {
		t.Errorf("no private roster should be created, got %d entries", len(tc.State().Privates))
	}
}

// TestLegacyAuctionSaveMigratesPrivates verifies saves written while the
// private auction existed still load: the retired top-level "auction" block's
// companies are migrated into State.Privates (ownership survives) and are not
// written back on the next save.
func TestLegacyAuctionSaveMigratesPrivates(t *testing.T) {
	dir := t.TempDir()
	legacyJSON := `{
  "gameName": "legacy-auction",
  "gameVariant": "1830",
  "players": {"ALICE": {"name": "ALICE", "cash": 100}},
  "companies": {},
  "shares": [],
  "auction": {
    "active": true,
    "companies": [
      {"name": "SVN", "faceValue": 20, "revenue": 5, "owner": "ALICE", "soldFor": 30},
      {"name": "C&SL", "faceValue": 40, "revenue": 10, "owner": "", "soldFor": 0}
    ],
    "bids": {}
  }
}`
	if err := os.WriteFile(filepath.Join(dir, "legacy-auction.json"), []byte(legacyJSON), 0644); err != nil {
		t.Fatalf("write legacy save: %v", err)
	}

	repo := persistence.NewRepository(dir)
	state, err := repo.Load("legacy-auction")
	if err != nil {
		t.Fatalf("legacy save with an auction field must still load: %v", err)
	}
	if len(state.Privates) != 2 {
		t.Fatalf("legacy privates should migrate into State.Privates, got %d", len(state.Privates))
	}
	svn := state.GetPrivate("SVN")
	if svn == nil || svn.Owner != "ALICE" || svn.SoldFor != 30 {
		t.Fatalf("SVN ownership lost in migration: %+v", svn)
	}

	// Re-save: the retired block must not be written back, and a second load
	// must preserve the migrated roster.
	if err := repo.Save(state); err != nil {
		t.Fatalf("save migrated state: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "legacy-auction.json"))
	if err != nil {
		t.Fatalf("read migrated save: %v", err)
	}
	if strings.Contains(string(data), `"auction"`) {
		t.Errorf("retired auction block must not be re-written:\n%s", data)
	}

	reloaded, err := repo.Load("legacy-auction")
	if err != nil {
		t.Fatalf("reload migrated save: %v", err)
	}
	if len(reloaded.Privates) != 2 || reloaded.GetPrivate("SVN") == nil || reloaded.GetPrivate("SVN").Owner != "ALICE" {
		t.Fatalf("privates lost on re-save: %+v", reloaded.Privates)
	}
}
