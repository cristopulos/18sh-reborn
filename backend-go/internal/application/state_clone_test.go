package application_test

// T26: State.Clone must be a faithful deep copy.
//
// History snapshots and undo restore rely on Clone; a field silently dropped
// from Clone loses state on undo. This test builds a State with EVERY exported
// field non-zero and compares the JSON form of the original and its clone.
// JSON (rather than struct equality) is the right oracle here: it is exactly
// what the persistence layer and the WebSocket broadcast see, and it ignores
// unexported/derived bookkeeping.
//
// The reflection subtest walks State's exported fields: any field the fixture
// leaves at its zero value fails the test, so a new State field forces the
// fixture (and therefore Clone coverage) to be revisited instead of silently
// escaping the check.

import (
	"encoding/json"
	"reflect"
	"testing"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
)

// newCloneFixture returns a State with every exported field set to a non-zero,
// distinguishable value.
func newCloneFixture(t *testing.T) *game.State {
	t.Helper()

	s := game.NewState("clone-fixture", "1830")

	s.BankSize = 12000
	s.Currency = game.CurrencyYen
	s.Round = game.RoundOR
	s.RoundNumber = 4
	s.ORNumber = 2
	s.RoundingMethod = game.RoundingUp
	s.CompanyCredits = true
	s.SharesToBank = true
	s.TurnOrder = []string{"ALICE", "BOB", "CAROL"}
	s.PriorityDeal = "BOB"
	s.PlayerCount = 3
	s.CertLimit = 17
	s.CertCounts = map[string]int{"ALICE": 6, "BOB": 5}
	s.LoansTaken = 4
	s.InterestRate = 15
	s.GameOver = true
	s.FinalScores = map[string]int{"ALICE": 8123, "BOB": 4567}
	s.VariantLocked = true
	s.Phase = 3
	s.EndgameTriggered = true
	s.SaleBundles = map[string]string{"ALICE": "SR3", "BOB": "SR1"}

	s.Players = map[string]*entity.Player{
		"ALICE": {Name: "ALICE", Cash: 1234, Income: 90, Color: "#C45C5C", Bankrupt: true},
		"BOB":   {Name: "BOB", Cash: 567, Income: 40, Color: "#4A6FA5", Bankrupt: false},
	}

	s.Companies = map[string]*entity.Company{
		"PRR": {
			Name:        "PRR",
			Cash:        800,
			Value:       100,
			ShareSize:   10,
			Income:      60,
			LastRevenue: 250,
			Operated:    true,
			Floated:     true,
			MarketPos:   42,
			Par:         90,
			President:   "ALICE",
			Secure:      true,
			Loans:       2,
			InterestDue: 30,
			Status:      "RED",
			Color:       "#C45C5C",
			TextColor:   "#FFFFFF",
			Escrow:      135,
			MarketCell:  &entity.MarketCoords{Row: 4, Col: 2},
		},
	}

	s.Shares = []*entity.Share{
		{Owner: "ALICE", Company: "PRR", Count: 6},
		{Owner: "BOB", Company: "PRR", Count: 4},
	}
	s.Shorts = []entity.Share{
		{Owner: "BOB", Company: "B&O", Count: 2},
	}

	s.Auction = &game.AuctionState{
		Active:       true,
		CurrentOffer: "SVN",
		Companies: []*game.PrivateCompany{
			{
				ID:        "SVN",
				Name:      "SVN",
				FullName:  "Savannah & Western",
				FaceValue: 40,
				Revenue:   15,
				Owner:     "CAROL",
				SoldFor:   55,
				Treasury:  70,
				Closed:    true,
			},
		},
		Bids:             map[string][]game.Bid{"SVN": {{Player: "ALICE", Amount: 50}, {Player: "BOB", Amount: 55}}},
		BidderCash:       map[string]int{"ALICE": 50, "BOB": 55},
		TurnIndex:        2,
		Status:           game.AuctionPaused,
		StatusMessage:    "waiting for resolution",
		LastBuyer:        "BOB",
		PassCount:        1,
		AnyCompanyBought: true,
	}

	s.Draft = &game.DraftState{
		Active:    true,
		Order:     []string{"CAROL", "BOB", "ALICE"},
		TurnIndex: 1,
		Deck: []*game.PrivateCompany{
			{ID: "MS", Name: "MS", FullName: "Mississippi", FaceValue: 60, Revenue: 20, Treasury: 80},
		},
		Visible: []*game.PrivateCompany{
			{ID: "BIG4", Name: "BIG4", FullName: "Big 4", FaceValue: 40, Revenue: 15, Treasury: 60},
		},
		Passes:        2,
		LastCardPrice: 30,
		LastCard:      "BIG4",
		Cycle:         3,
	}

	s.Log = []game.LogEntry{
		{
			Seq:         7,
			Time:        "2026-11-15T10:00:00Z",
			Round:       "OR",
			RoundNumber: 4,
			ORNumber:    2,
			Actor:       "ALICE",
			Command:     "PRR revenue 250 keep",
			Summary:     "PRR keeps 250",
			Effects:     []string{"PRR.cash +250", "PRR.value +10"},
		},
	}

	s.RulesProfile = &game.RulesProfileSummary{
		Variant:       "1830",
		MarketType:    "grid",
		MarketLayout:  "1830-grid",
		FloatMode:     "percent",
		CertRule:      "cert-limit",
		PresidentRule: "president-60",
		Features:      []string{"market", "par", "loans"},
		BankSize:      12000,
		StartingCash:  map[int]int{2: 1200, 3: 800},
		DefaultSize:   10,
		ShareSizes:    []int{10, 20},
		Currency:      "¥",
	}

	s.MarketLayout = &game.MarketLayout{
		Rows: [][]game.MarketCellPayload{
			{{Value: 100, Zone: "par"}, {Value: 90, Zone: "safe"}},
			{{Value: 0, Zone: "close"}},
		},
	}

	return s
}

// jsonOf marshals v (failing the test on error) so comparisons see exactly
// what a client/persistence layer would see.
func jsonOf(t *testing.T, label string, v interface{}) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %s: %v", label, err)
	}
	return b
}

func TestStateCloneIsFaithful(t *testing.T) {
	original := newCloneFixture(t)
	clone := original.Clone()

	if clone == original {
		t.Fatal("Clone returned the same pointer, want a deep copy")
	}

	originalJSON := jsonOf(t, "original", original)
	cloneJSON := jsonOf(t, "clone", clone)
	if string(originalJSON) != string(cloneJSON) {
		t.Errorf("clone JSON differs from original\noriginal: %s\nclone:    %s", originalJSON, cloneJSON)
	}

	var originalDecoded, cloneDecoded interface{}
	if err := json.Unmarshal(originalJSON, &originalDecoded); err != nil {
		t.Fatalf("unmarshal original: %v", err)
	}
	if err := json.Unmarshal(cloneJSON, &cloneDecoded); err != nil {
		t.Fatalf("unmarshal clone: %v", err)
	}
	if !reflect.DeepEqual(originalDecoded, cloneDecoded) {
		t.Error("decoded JSON forms are not DeepEqual")
	}

	// Independent nested storage: mutating the clone must not touch the original.
	clone.Players["ALICE"].Cash = -1
	clone.Log[0].Effects[0] = "corrupted"
	clone.Auction.Bids["SVN"][0].Amount = -1
	clone.Auction.BidderCash["ALICE"] = -1
	clone.SaleBundles["ALICE"] = "mutated"
	clone.CertCounts["ALICE"] = -1
	clone.Draft.Order[0] = "mutated"
	clone.Shorts[0].Count = -1
	clone.FinalScores["ALICE"] = -1
	clone.RulesProfile.Features[0] = "mutated"
	clone.RulesProfile.StartingCash[2] = -1
	clone.MarketLayout.Rows[0][0].Value = -1

	if original.Players["ALICE"].Cash != 1234 ||
		original.Log[0].Effects[0] != "PRR.cash +250" ||
		original.Auction.Bids["SVN"][0].Amount != 50 ||
		original.Auction.BidderCash["ALICE"] != 50 ||
		original.SaleBundles["ALICE"] != "SR3" ||
		original.CertCounts["ALICE"] != 6 ||
		original.Draft.Order[0] != "CAROL" ||
		original.Shorts[0].Count != 2 ||
		original.FinalScores["ALICE"] != 8123 ||
		original.RulesProfile.Features[0] != "market" ||
		original.RulesProfile.StartingCash[2] != 1200 ||
		original.MarketLayout.Rows[0][0].Value != 100 {
		t.Error("Clone shares mutable storage with the original (shallow copy)")
	}
}

// TestStateCloneCoversEveryField walks State's exported fields and checks each
// non-zero fixture value survives the clone. A State field added later is zero
// in the fixture, which fails this test: extend newCloneFixture and make sure
// Clone copies it.
func TestStateCloneCoversEveryField(t *testing.T) {
	original := newCloneFixture(t)
	clone := original.Clone()

	stateType := reflect.TypeOf(*original)
	originalValue := reflect.ValueOf(*original)
	cloneValue := reflect.ValueOf(*clone)

	for i := 0; i < stateType.NumField(); i++ {
		field := stateType.Field(i)
		if !field.IsExported() {
			continue
		}
		origField := originalValue.Field(i)
		cloneField := cloneValue.Field(i)

		t.Run(field.Name, func(t *testing.T) {
			if origField.IsZero() {
				t.Fatalf("fixture leaves State.%s at its zero value: update newCloneFixture so Clone coverage stays total", field.Name)
			}
			origJSON := jsonOf(t, field.Name+" (original)", origField.Interface())
			cloneJSON := jsonOf(t, field.Name+" (clone)", cloneField.Interface())
			if string(origJSON) != string(cloneJSON) {
				t.Errorf("State.%s dropped or altered by Clone\noriginal: %s\nclone:    %s", field.Name, origJSON, cloneJSON)
			}
		})
	}
}
