package application_test

import (
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
)

// Test1849Rule93NoRebuySameStockRound checks rules v6 9.3: a player who sold a
// certificate of a corporation may not buy stock of that corporation until the
// next stock round, from the company or from the bank pool. Other players are
// not affected.
func Test1849Rule93NoRebuySameStockRound(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 ATA from ATA")
	mustSucceed(t, tc, "ATA revenue 100 keep") // operated; price 100 -> 90
	mustSucceed(t, tc, "Alice sells 1 ATA")
	state := tc.State()
	if got := state.GetSharesHeld("ALICE", "ATA"); got != 1 {
		t.Fatalf("Alice after sale: want 1 share, got %d", got)
	}
	if got := state.GetPoolShares("ATA"); got != 1 {
		t.Fatalf("pool after sale: want 1 share, got %d", got)
	}

	// Alice sold ATA this stock round: both buying channels are refused.
	mustRefuse(t, tc, "Alice buys 1 ATA from ATA", "sold ATA this stock round")
	mustRefuse(t, tc, "Alice buys 1 ATA from POOL", "sold ATA this stock round")

	// Bob did not sell and may still buy.
	mustSucceed(t, tc, "Bob buys 1 ATA from ATA")

	// The ban lasts until the next stock round.
	mustRefuse(t, tc, "Alice buys 1 ATA from ATA", "sold ATA this stock round")
	mustSucceed(t, tc, "next SR")
	mustSucceed(t, tc, "Alice buys 1 ATA from ATA")
}

// Test1849Rule142BondRepayPaidAfterInterest checks rules v6 14.2: interest is
// paid before the bond is repaid, so repaying needs the bond value plus the
// interest still owed this turn.
func Test1849Rule142BondRepayPaidAfterInterest(t *testing.T) {
	// Treasury 500: the repayment needs 550, so it is refused; the bond stays
	// and `done` charges the 50 interest, leaving 450.
	t.Run("treasury 500 refused then done pays interest", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "option bonds on")
		mustSucceed(t, tc, "phase 8H")
		mustSucceed(t, tc, "ATA par 100 Alice")
		mustSucceed(t, tc, "ATA loan 1") // treasury 670, price 100 -> 90
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "ATA cash -170") // treasury 500
		mustRefuse(t, tc, "ATA repay 1", "550")
		state := tc.State()
		ata := state.Companies["ATA"]
		if ata.Loans != 1 || ata.Cash != 500 {
			t.Fatalf("refused repay: want loans 1 cash 500, got loans %d cash %d", ata.Loans, ata.Cash)
		}
		mustSucceed(t, tc, "ATA done")
		if ata.Loans != 1 || ata.Cash != 450 {
			t.Errorf("after done: want loans 1 cash 450, got loans %d cash %d", ata.Loans, ata.Cash)
		}
		if got := state.Players["ALICE"].Cash; got != 800 {
			t.Errorf("president should pay nothing: Alice %d", got)
		}
	})

	// Treasury 550: repaid, 50 left; the reserved interest cannot be spent
	// before `done`, which takes the 50, leaving 0 and charging the president
	// nothing.
	t.Run("treasury 550 repaid and interest reserved", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "option bonds on")
		mustSucceed(t, tc, "phase 8H")
		mustSucceed(t, tc, "ATA par 100 Alice")
		mustSucceed(t, tc, "ATA loan 1")
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "ATA cash -120") // treasury 550
		mustSucceed(t, tc, "ATA repay 1")
		state := tc.State()
		ata := state.Companies["ATA"]
		if ata.Loans != 0 || ata.Cash != 50 {
			t.Fatalf("after repay: want loans 0 cash 50, got loans %d cash %d", ata.Loans, ata.Cash)
		}
		if ata.Value != 100 || ata.MarketPos != pos1849(3, 5) {
			t.Errorf("repay price movement: want 100 at (3,5), got %d at %v", ata.Value, ata.MarketPos)
		}
		// The 50 due as interest cannot be spent between repayment and done.
		mustRefuse(t, tc, "ATA dividends 50", "bond interest")
		if ata.Cash != 50 {
			t.Fatalf("refused dividend must not spend the reserved interest: cash %d", ata.Cash)
		}
		res := mustSucceed(t, tc, "ATA done")
		if ata.Loans != 0 || ata.Cash != 0 {
			t.Errorf("after done: want loans 0 cash 0, got loans %d cash %d", ata.Loans, ata.Cash)
		}
		if got := state.Players["ALICE"].Cash; got != 800 {
			t.Errorf("president should pay nothing: Alice %d", got)
		}
		if !hasEffect1849(res, "bond interest") {
			t.Errorf("interest charge should be reported: %v / %q", res.Effects, res.Message)
		}
	})
}

// Test1849Rule142BondRepayUndoAndSaveLoad checks that undoing a repayment
// restores the bond and the treasury, and that a save/load round trip keeps
// the repayment's pending interest.
func Test1849Rule142BondRepayUndoAndSaveLoad(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "option bonds on")
	mustSucceed(t, tc, "phase 8H")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "ATA loan 1")
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "ATA cash -120") // treasury 550
	mustSucceed(t, tc, "ATA repay 1")
	tc.Execute("undo")
	state := tc.State()
	ata := state.Companies["ATA"]
	if ata.Loans != 1 || ata.Cash != 550 || ata.Value != 90 || ata.MarketPos != pos1849(3, 4) {
		t.Errorf("undo repay: want loans 1 cash 550 value 90 at (3,4), got loans %d cash %d value %d at %v",
			ata.Loans, ata.Cash, ata.Value, ata.MarketPos)
	}

	// Save/load through the repository: the repaid bond still owes this
	// turn's 50 interest when the company finishes its turn.
	repo := persistence.NewRepository(t.TempDir())
	svc := application.NewGameService("bondrepay", "1849", repo)
	execute := func(s string) *game.Result {
		t.Helper()
		res := svc.Execute(mustParse(t, s))
		if !res.Success {
			t.Fatalf("%q failed: %s", s, res.Message)
		}
		return res
	}
	execute("player Alice 1000")
	execute("player Bob 1000")
	execute("player Carol 1000")
	execute("option bonds on")
	execute("phase 8H")
	execute("ATA par 100 Alice")
	execute("ATA loan 1")
	execute("next OR")
	execute("ATA cash -120") // treasury 550
	execute("ATA repay 1")   // treasury 50, loans 0
	if err := svc.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := application.LoadGame("bondrepay", repo)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	res := loaded.Execute(mustParse(t, "ATA done"))
	if !res.Success {
		t.Fatalf("done after load failed: %s", res.Message)
	}
	got := loaded.GetState()
	if got.Companies["ATA"].Cash != 0 || got.Companies["ATA"].Loans != 0 {
		t.Errorf("after load and done: want cash 0 loans 0, got cash %d loans %d",
			got.Companies["ATA"].Cash, got.Companies["ATA"].Loans)
	}
	if got.Players["ALICE"].Cash != 800 {
		t.Errorf("president should pay nothing after load: Alice %d", got.Players["ALICE"].Cash)
	}
}

// Test1849Rule13BondShareFloorAndPrivates checks rules v6 14.2 and 13: each
// share of a corporation with an outstanding bond is worth L.100 less than the
// market value, to a minimum of L.0 per share; open privates do not count in
// the final score.
func Test1849Rule13BondShareFloorAndPrivates(t *testing.T) {
	t.Run("par 68, bond, price 59, two shares and 864 cash", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "option bonds on")
		mustSucceed(t, tc, "phase 8H")
		mustSucceed(t, tc, "ATA par 68 Alice") // cash 1000 - 136 = 864
		mustSucceed(t, tc, "ATA loan 1")       // price 68 -> 59
		state := tc.State()
		if state.Players["ALICE"].Cash != 864 || state.Companies["ATA"].Value != 59 {
			t.Fatalf("setup: Alice %d, ATA %d", state.Players["ALICE"].Cash, state.Companies["ATA"].Value)
		}
		mustSucceed(t, tc, "end_game")
		if got := state.FinalScores["ALICE"]; got != 864 {
			t.Errorf("final score with an underwater bond share: want 864, got %d", got)
		}
	})

	t.Run("price 144, bond, two shares are worth 88", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "option bonds on")
		mustSucceed(t, tc, "phase 8H")
		mustSucceed(t, tc, "ATA par 144 Alice") // cash 712
		mustSucceed(t, tc, "ATA loan 1")
		mustSucceed(t, tc, "ATA value 144") // keep the bond and price at 144
		state := tc.State()
		mustSucceed(t, tc, "end_game")
		cash := state.Players["ALICE"].Cash
		if cash != 712 {
			t.Fatalf("setup cash: want 712, got %d", cash)
		}
		if got := state.FinalScores["ALICE"]; got != cash+88 {
			t.Errorf("final score with price 144 and a bond: want %d, got %d", cash+88, got)
		}
	})

	t.Run("open privates do not count", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "buy SCE Alice")   // cash 980, SCE face 20
		mustSucceed(t, tc, "Alice cash -680") // cash 300
		state := tc.State()
		if state.Players["ALICE"].Cash != 300 || state.GetPrivate("SCE") == nil {
			t.Fatalf("setup: Alice %d, SCE %+v", state.Players["ALICE"].Cash, state.GetPrivate("SCE"))
		}
		mustSucceed(t, tc, "end_game")
		if got := state.FinalScores["ALICE"]; got != 300 {
			t.Errorf("open private must not score in 1849: want 300, got %d", got)
		}
	})
}

// Test1849Rule13RescuePenaltyMinimumZero checks rules v6 13: the L.750 rescue
// penalty lowers the final total to a minimum of L.0.
func Test1849Rule13RescuePenaltyMinimumZero(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "bankrupt ATA")
	mustSucceed(t, tc, "ALICE rescue") // cash 500, penalty 750
	mustSucceed(t, tc, "end_game")
	state := tc.State()
	if got := state.FinalScores["ALICE"]; got != 0 {
		t.Errorf("rescued player's score cannot go below 0: want 0, got %d", got)
	}

	// Above the penalty the total still counts normally: 1000 - 750 = 250.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "ATA par 100 Alice")
	mustSucceed(t, tc2, "bankrupt ATA")
	mustSucceed(t, tc2, "ALICE rescue")
	mustSucceed(t, tc2, "Alice cash +500") // cash 1000
	mustSucceed(t, tc2, "end_game")
	if got := tc2.State().FinalScores["ALICE"]; got != 250 {
		t.Errorf("rescue penalty above zero: want 250, got %d", got)
	}
}
