package application_test

import (
	"encoding/json"
	"strings"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/testutil"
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
		mustSucceed(t, tc, "next OR")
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
		mustSucceed(t, tc, "next OR")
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
	mustSucceed(t, tc, "next OR")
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
	execute("next OR")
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
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "ATA loan 1") // price 68 -> 59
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
		mustSucceed(t, tc, "next OR")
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

// Test1849Rule142BondRepaidOnClose checks rules v6 14.2: when a company with
// an outstanding bond closes, the bond is repaid from the treasury first, then
// from the president's cash; any remainder must be raised by selling shares.
func Test1849Rule142BondRepaidOnClose(t *testing.T) {
	t.Run("treasury then president", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "option bonds on")
		mustSucceed(t, tc, "phase 8H")
		mustSucceed(t, tc, "ATA par 100 Alice") // Alice 800, treasury 170
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "ATA loan 1")    // treasury 670, bond 500
		mustSucceed(t, tc, "ATA cash -600") // treasury 70
		state := tc.State()
		if state.Companies["ATA"].Cash != 70 || state.Players["ALICE"].Cash != 800 {
			t.Fatalf("setup: ATA %d Alice %d", state.Companies["ATA"].Cash, state.Players["ALICE"].Cash)
		}
		res := mustSucceed(t, tc, "close ATA")
		if got := state.Players["ALICE"].Cash; got != 370 {
			t.Errorf("treasury 70 + president 430 repays the 500 bond: want Alice 370, got %d", got)
		}
		ata := state.Companies["ATA"]
		if ata.Status != game.CompanyStatusLiquidated || ata.Cash != 0 || ata.Loans != 0 {
			t.Errorf("closed company: status %q cash %d loans %d", ata.Status, ata.Cash, ata.Loans)
		}
		if !hasEffect1849(res, "L.500 bond") || !hasEffect1849(res, "L.430") {
			t.Errorf("close effects should show the bond repayment: %v", res.Effects)
		}
		assertNoNegativeCash(t, state)
	})

	t.Run("president cannot cover the rest", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "option bonds on")
		mustSucceed(t, tc, "phase 8H")
		mustSucceed(t, tc, "ATA par 100 Alice")
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "ATA loan 1")
		mustSucceed(t, tc, "ATA cash -600")   // treasury 70
		mustSucceed(t, tc, "Alice cash -700") // Alice 100
		res := mustSucceed(t, tc, "close ATA")
		state := tc.State()
		if got := state.Players["ALICE"].Cash; got != 0 {
			t.Errorf("president pays what they have, never below 0: want 0, got %d", got)
		}
		ata := state.Companies["ATA"]
		if ata.Status != game.CompanyStatusLiquidated || ata.Cash != 0 || ata.Loans != 0 {
			t.Errorf("company must still close: status %q cash %d loans %d", ata.Status, ata.Cash, ata.Loans)
		}
		if !hasEffect1849(res, "remaining L.330") || !hasEffect1849(res, "ALICE cash -330") {
			t.Errorf("shortfall must report 330 and how to record it: %v", res.Effects)
		}
		assertNoNegativeCash(t, state)
	})

	t.Run("no president pays from treasury only", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "option bonds on")
		mustSucceed(t, tc, "phase 8H")
		mustSucceed(t, tc, "ATA par 100 Alice")
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "ATA loan 1")
		mustSucceed(t, tc, "ATA cash -600") // treasury 70
		state := tc.State()
		state.Companies["ATA"].President = ""
		res := mustSucceed(t, tc, "close ATA")
		if got := state.Players["ALICE"].Cash; got != 800 {
			t.Errorf("with no president only the treasury pays: want Alice 800, got %d", got)
		}
		if !hasEffect1849(res, "L.430") || !hasEffect1849(res, "cash -430") {
			t.Errorf("no-president shortfall must report 430: %v", res.Effects)
		}
		if state.Companies["ATA"].Status != game.CompanyStatusLiquidated {
			t.Error("company must still close with no president")
		}
	})

	t.Run("automatic close at price 0 repays the bond", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "option bonds on")
		mustSucceed(t, tc, "phase 8H")
		mustSucceed(t, tc, "ATA par 100 Alice")
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "ATA loan 1")
		mustSucceed(t, tc, "ATA cash -600")               // treasury 70
		mustSucceed(t, tc, "ATA value 24")                // close column
		res := mustSucceed(t, tc, "ATA revenue 100 keep") // +100 treasury, price 0
		state := tc.State()
		// Treasury 170 + president 330 repays the 500 bond.
		if got := state.Players["ALICE"].Cash; got != 470 {
			t.Errorf("close at 0: want Alice 470, got %d", got)
		}
		if state.Companies["ATA"].Status != game.CompanyStatusLiquidated {
			t.Error("company at 0 must close")
		}
		if !hasEffect1849(res, "L.500 bond") || !hasEffect1849(res, "L.330") {
			t.Errorf("close at 0 effects should show the bond repayment: %v", res.Effects)
		}
	})

	t.Run("no bond unchanged", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "ATA par 100 Alice")
		res := mustSucceed(t, tc, "close ATA")
		state := tc.State()
		if got := state.Players["ALICE"].Cash; got != 800 {
			t.Errorf("no bond: Alice must stay at 800, got %d", got)
		}
		if hasEffect1849(res, "bond") {
			t.Errorf("no bond: close must not mention a bond: %v", res.Effects)
		}
	})

	t.Run("bankrupt does not charge the president twice", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "option bonds on")
		mustSucceed(t, tc, "phase 8H")
		mustSucceed(t, tc, "ATA par 100 Alice") // Alice 800, treasury 170
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "ATA loan 1")    // treasury 670
		mustSucceed(t, tc, "ATA cash -600") // treasury 70
		res := mustSucceed(t, tc, "bankrupt ATA")
		state := tc.State()
		if got := state.Players["ALICE"].Cash; got != 0 {
			t.Errorf("bankrupt: Alice's 800 already went to the company; want 0, got %d", got)
		}
		ata := state.Companies["ATA"]
		if ata.Cash != 0 || ata.Loans != 0 || ata.Status != game.CompanyStatusLiquidated {
			t.Errorf("bankrupt close: cash %d loans %d status %q", ata.Cash, ata.Loans, ata.Status)
		}
		if !hasEffect1849(res, "L.800") || !hasEffect1849(res, "L.500 bond") {
			t.Errorf("bankrupt effects: %v", res.Effects)
		}
		if hasEffect1849(res, "must raise") {
			t.Errorf("treasury 70 + president 800 covers the 500 bond: %v", res.Effects)
		}
		if !state.Players["ALICE"].Bankrupt {
			t.Error("shareless president must be out until rescue")
		}
		mustSucceed(t, tc, "ALICE rescue")
		if got := state.Players["ALICE"].Cash; got != 500 {
			t.Errorf("rescue after bonded bankruptcy: want cash 500, got %d", got)
		}
		if got := state.Players["ALICE"].Penalty; got != 750 {
			t.Errorf("rescue penalty: want 750, got %d", got)
		}
		assertNoNegativeCash(t, state)
	})
}

// Test1849Rule142BondCloseUndoAndSaveLoad checks undo and save/load of the
// bond repayment when a company closes.
func Test1849Rule142BondCloseUndoAndSaveLoad(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "option bonds on")
	mustSucceed(t, tc, "phase 8H")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "ATA loan 1")
	mustSucceed(t, tc, "ATA cash -600") // treasury 70
	mustSucceed(t, tc, "close ATA")
	if got := tc.State().Players["ALICE"].Cash; got != 370 {
		t.Fatalf("after close: want Alice 370, got %d", got)
	}
	mustSucceed(t, tc, "undo")
	state := tc.State()
	ata := state.Companies["ATA"]
	if state.Players["ALICE"].Cash != 800 || ata.Cash != 70 || ata.Loans != 1 || ata.Status == game.CompanyStatusLiquidated {
		t.Errorf("undo close: want Alice 800, ATA cash 70 loans 1 open; got Alice %d ATA cash %d loans %d status %q",
			state.Players["ALICE"].Cash, ata.Cash, ata.Loans, ata.Status)
	}

	repo := persistence.NewRepository(t.TempDir())
	svc := application.NewGameService("closebond", "1849", repo)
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
	execute("next OR")
	execute("ATA loan 1")
	execute("ATA cash -600")
	execute("close ATA")
	if err := svc.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := application.LoadGame("closebond", repo)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	got := loaded.GetState()
	if got.Players["ALICE"].Cash != 370 {
		t.Errorf("after load: want Alice 370, got %d", got.Players["ALICE"].Cash)
	}
	loadedATA := got.Companies["ATA"]
	if loadedATA.Cash != 0 || loadedATA.Loans != 0 || loadedATA.Status != game.CompanyStatusLiquidated {
		t.Errorf("after load: ATA cash %d loans %d status %q", loadedATA.Cash, loadedATA.Loans, loadedATA.Status)
	}
}

// Test1849Rule143ETokenFirstSalePersists checks rules v6 14.3: the first
// E-token sold permanently changes the price; closing its owner does not reset
// the first price.
func Test1849Rule143ETokenFirstSalePersists(t *testing.T) {
	setup := func(t *testing.T) *testutil.Context {
		t.Helper()
		tc := new1849(t, "Alice", "Bob")
		mustSucceed(t, tc, "option bonds on")
		mustSucceed(t, tc, "option tokens on")
		mustSucceed(t, tc, "option electric on")
		mustSucceed(t, tc, "phase 12H")
		mustSucceed(t, tc, "ATA par 100 Alice")
		mustSucceed(t, tc, "ATA cash +2000") // 170 + 2000
		return tc
	}

	t.Run("after closing the first buyer", func(t *testing.T) {
		tc := setup(t)
		mustSucceed(t, tc, "ATA etoken")
		if got := tc.State().Companies["ATA"].Cash; got != 1070 {
			t.Fatalf("first E-token: want ATA cash 1070, got %d", got)
		}
		mustSucceed(t, tc, "close ATA")
		mustSucceed(t, tc, "SFA par 100 Bob")
		mustSucceed(t, tc, "SFA cash +2000") // 160 + 2000
		res := mustSucceed(t, tc, "SFA etoken")
		sfa := tc.State().Companies["SFA"]
		if !sfa.EToken || sfa.Cash != 1360 {
			t.Errorf("after first buyer closes: want SFA cash 1360 (later price 800), got %d", sfa.Cash)
		}
		if !hasEffect1849(res, "L.800") {
			t.Errorf("later E-token effect should show L.800: %v / %q", res.Effects, res.Message)
		}
	})

	t.Run("old save without the counter counts a held token", func(t *testing.T) {
		tc := setup(t)
		mustSucceed(t, tc, "ATA etoken")
		tc.State().ETokenSold = 0 // simulate a save written before the counter existed
		mustSucceed(t, tc, "SFA par 100 Bob")
		mustSucceed(t, tc, "SFA cash +2000")
		mustSucceed(t, tc, "SFA etoken")
		if got := tc.State().Companies["SFA"].Cash; got != 1360 {
			t.Errorf("old save with a held E-token: want SFA cash 1360, got %d", got)
		}
	})

	t.Run("six sold in all and closing does not return a token", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol", "Dave")
		mustSucceed(t, tc, "option bonds on")
		mustSucceed(t, tc, "option tokens on")
		mustSucceed(t, tc, "option electric on")
		mustSucceed(t, tc, "phase 12H")
		mustSucceed(t, tc, "banksize 50000")
		companies := []struct{ name, president string }{
			{"AFG", "Alice"}, {"ATA", "Bob"}, {"CTL", "Carol"},
			{"IFT", "Dave"}, {"RCS", "Alice"}, {"SFA", "Bob"},
		}
		for _, c := range companies {
			mustSucceed(t, tc, c.name+" par 100 "+c.president)
			mustSucceed(t, tc, c.name+" cash +2000")
		}
		mustSucceed(t, tc, "ATA etoken") // first: 1100
		if got := tc.State().Companies["ATA"].Cash; got != 1070 {
			t.Fatalf("first E-token: want 1070, got %d", got)
		}
		mustSucceed(t, tc, "close ATA") // token leaves play, but one was sold
		wantCash := map[string]int{
			"AFG": 1360, "CTL": 1360, "IFT": 1310, "RCS": 1270, "SFA": 1360,
		}
		for _, c := range companies {
			if c.name == "ATA" {
				continue
			}
			mustSucceed(t, tc, c.name+" etoken")
			if got := tc.State().Companies[c.name].Cash; got != wantCash[c.name] {
				t.Errorf("%s later E-token: want cash %d, got %d", c.name, wantCash[c.name], got)
			}
		}
		// All six have been sold; restarting ATA next SR does not create a seventh.
		mustSucceed(t, tc, "next SR")
		mustSucceed(t, tc, "ATA par 100 Dave")
		mustSucceed(t, tc, "ATA cash +2000")
		mustRefuse(t, tc, "ATA etoken", "six E-tokens")
	})
}

// Test1849Rule143ETokenUndoAndSaveLoad checks undo, JSON persistence and
// save/load for the first E-token sale flag.
func Test1849Rule143ETokenUndoAndSaveLoad(t *testing.T) {
	tc := new1849(t, "Alice", "Bob")
	mustSucceed(t, tc, "option bonds on")
	mustSucceed(t, tc, "option tokens on")
	mustSucceed(t, tc, "option electric on")
	mustSucceed(t, tc, "phase 12H")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "ATA cash +2000")
	before, err := json.Marshal(tc.State())
	if err != nil {
		t.Fatalf("marshal before sale: %v", err)
	}
	var beforePayload map[string]interface{}
	if err := json.Unmarshal(before, &beforePayload); err != nil {
		t.Fatalf("unmarshal before sale: %v", err)
	}
	if _, ok := beforePayload["eTokenSold"]; ok {
		t.Error("eTokenSold must be omitted from JSON while zero")
	}
	mustSucceed(t, tc, "ATA etoken")
	if got := tc.State().Companies["ATA"].Cash; got != 1070 {
		t.Fatalf("first E-token: want 1070, got %d", got)
	}
	after, err := json.Marshal(tc.State())
	if err != nil {
		t.Fatalf("marshal after sale: %v", err)
	}
	var afterPayload map[string]interface{}
	if err := json.Unmarshal(after, &afterPayload); err != nil {
		t.Fatalf("unmarshal after sale: %v", err)
	}
	if got, ok := afterPayload["eTokenSold"].(float64); !ok || got != 1 {
		t.Errorf("eTokenSold in JSON after first sale: want 1, got %v", afterPayload["eTokenSold"])
	}
	mustSucceed(t, tc, "undo")
	state := tc.State()
	if state.Companies["ATA"].EToken || state.Companies["ATA"].Cash != 2170 {
		t.Errorf("undo E-token: want eToken false cash 2170, got %v %d",
			state.Companies["ATA"].EToken, state.Companies["ATA"].Cash)
	}
	mustSucceed(t, tc, "ATA etoken")
	mustSucceed(t, tc, "close ATA")

	repo := persistence.NewRepository(t.TempDir())
	svc := application.NewGameService("etoken", "1849", repo)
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
	execute("option bonds on")
	execute("option tokens on")
	execute("option electric on")
	execute("phase 12H")
	execute("ATA par 100 Alice")
	execute("ATA cash +2000")
	execute("ATA etoken")
	execute("close ATA")
	if err := svc.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := application.LoadGame("etoken", repo)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	loadedExecute := func(s string) *game.Result {
		t.Helper()
		res := loaded.Execute(mustParse(t, s))
		if !res.Success {
			t.Fatalf("%q failed after load: %s", s, res.Message)
		}
		return res
	}
	loadedExecute("SFA par 100 Bob")
	loadedExecute("SFA cash +2000")
	loadedExecute("SFA etoken")
	got := loaded.GetState()
	if got.Companies["SFA"].Cash != 1360 {
		t.Errorf("after load: SFA must pay the later 800 price (cash 1360), got %d", got.Companies["SFA"].Cash)
	}
}

// Test1849Rule92SaleReorderPerTurn checks rules v6 9.2: keeping the stack
// order applies to several corporations sold by one player in one turn.
func Test1849Rule92SaleReorderPerTurn(t *testing.T) {
	t.Run("separate single-corporation turns use the natural bottom order", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "AFG par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 AFG from AFG")
		mustSucceed(t, tc, "ATA par 100 Bob")
		mustSucceed(t, tc, "Carol buys 2 ATA from ATA")
		mustSucceed(t, tc, "CTL par 100 Carol")
		mustSucceed(t, tc, "Alice buys 2 CTL from CTL")
		mustSucceed(t, tc, "AFG revenue 50 dividend")
		mustSucceed(t, tc, "ATA revenue 50 dividend")
		mustSucceed(t, tc, "CTL revenue 50 dividend")
		state := tc.State()
		for _, name := range []string{"AFG", "ATA", "CTL"} {
			if state.Companies[name].Value != 100 {
				t.Fatalf("setup: %s value %d, want 100", name, state.Companies[name].Value)
			}
		}
		// Three separate turns, one sale each, all landing on the cell below 100.
		mustSucceed(t, tc, "Carol sells 1 ATA")
		mustSucceed(t, tc, "Alice sells 1 CTL")
		mustSucceed(t, tc, "Bob sells 1 AFG")
		for _, name := range []string{"AFG", "ATA", "CTL"} {
			if state.Companies[name].Value != 95 {
				t.Errorf("setup: %s sale must land on 95, got %d", name, state.Companies[name].Value)
			}
		}
		mustSucceed(t, tc, "next OR")
		got := tc.State().ORQueue
		want := []string{"ATA", "CTL", "AFG"}
		if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
			t.Errorf("separate turns: operating order %v, want %v", got, want)
		}
	})

	t.Run("one player selling three corporations in one turn keeps pre-turn order", func(t *testing.T) {
		for _, order := range []string{"AFG ATA CTL", "ATA CTL AFG", "CTL ATA AFG"} {
			tc := new1849(t, "Alice", "Bob", "Carol")
			mustSucceed(t, tc, "AFG par 100 Alice")
			mustSucceed(t, tc, "Bob buys 2 AFG from AFG")
			mustSucceed(t, tc, "ATA par 100 Alice")
			mustSucceed(t, tc, "Bob buys 2 ATA from ATA")
			mustSucceed(t, tc, "CTL par 100 Alice")
			mustSucceed(t, tc, "Bob buys 2 CTL from CTL")
			mustSucceed(t, tc, "AFG revenue 50 dividend")
			mustSucceed(t, tc, "ATA revenue 50 dividend")
			mustSucceed(t, tc, "CTL revenue 50 dividend")
			// All by Alice in one turn, in whatever order they are entered.
			for _, name := range strings.Fields(order) {
				mustSucceed(t, tc, "Alice sells 1 "+name)
			}
			mustSucceed(t, tc, "next OR")
			got := tc.State().ORQueue
			want := []string{"AFG", "ATA", "CTL"}
			if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
				t.Errorf("sold as %s: operating order %v, want %v", order, got, want)
			}
		}
	})

	t.Run("another player buying ends the seller's turn", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "AFG par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 AFG from AFG")
		mustSucceed(t, tc, "ATA par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 ATA from ATA")
		mustSucceed(t, tc, "CTL par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 CTL from CTL")
		mustSucceed(t, tc, "AFG revenue 50 dividend")
		mustSucceed(t, tc, "ATA revenue 50 dividend")
		mustSucceed(t, tc, "CTL revenue 50 dividend")
		mustSucceed(t, tc, "Alice sells 1 CTL")        // lands on 95
		mustSucceed(t, tc, "Bob buys 1 CTL from POOL") // Bob acts: new turn
		mustSucceed(t, tc, "Alice sells 1 ATA")        // lands under CTL
		mustSucceed(t, tc, "next OR")
		got := tc.State().ORQueue
		want := []string{"AFG", "CTL", "ATA"}
		if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
			t.Errorf("action reset: operating order %v, want %v", got, want)
		}
	})

	t.Run("a pass ends the seller's turn", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "AFG par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 AFG from AFG")
		mustSucceed(t, tc, "ATA par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 ATA from ATA")
		mustSucceed(t, tc, "CTL par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 CTL from CTL")
		mustSucceed(t, tc, "AFG revenue 50 dividend")
		mustSucceed(t, tc, "ATA revenue 50 dividend")
		mustSucceed(t, tc, "CTL revenue 50 dividend")
		mustSucceed(t, tc, "Alice sells 1 CTL")
		mustSucceed(t, tc, "Carol pass")
		mustSucceed(t, tc, "Alice sells 1 ATA")
		mustSucceed(t, tc, "next OR")
		got := tc.State().ORQueue
		want := []string{"AFG", "CTL", "ATA"}
		if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
			t.Errorf("pass reset: operating order %v, want %v", got, want)
		}
	})

	t.Run("old per-round keys in a save are ignored", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "AFG par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 AFG from AFG")
		mustSucceed(t, tc, "ATA par 100 Bob")
		mustSucceed(t, tc, "Carol buys 2 ATA from ATA")
		// Leftover keys from an old save's per-round tracking.
		state := tc.State()
		state.SaleBundles["saleorder|1"] = "set"
		state.SaleBundles["saleorder|1|AFG"] = "0"
		state.SaleBundles["salemoved|1|AFG"] = "1"
		mustSucceed(t, tc, "AFG revenue 50 dividend")
		mustSucceed(t, tc, "ATA revenue 50 dividend")
		mustSucceed(t, tc, "Bob sells 1 ATA")   // 100 -> 95
		mustSucceed(t, tc, "Alice sells 2 AFG") // 100 -> 95, second turn
		mustSucceed(t, tc, "next OR")
		got := tc.State().ORQueue
		want := []string{"ATA", "AFG"}
		if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
			t.Errorf("old save keys must not affect order: got %v, want %v", got, want)
		}
	})

	t.Run("same player may sell, buy another company, then sell", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "AFG par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 AFG from AFG")
		mustSucceed(t, tc, "ATA par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 ATA from ATA")
		mustSucceed(t, tc, "CTL par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 CTL from CTL")
		mustSucceed(t, tc, "AFG revenue 50 dividend")
		mustSucceed(t, tc, "ATA revenue 50 dividend")
		mustSucceed(t, tc, "CTL revenue 50 dividend")
		mustSucceed(t, tc, "Alice sells 1 CTL")
		mustSucceed(t, tc, "Alice buys 1 ATA from ATA")
		mustSucceed(t, tc, "Alice sells 1 AFG")
		mustSucceed(t, tc, "next OR")
		got := tc.State().ORQueue
		want := []string{"ATA", "AFG", "CTL"}
		if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
			t.Errorf("sell-buy-sell: operating order %v, want %v", got, want)
		}
	})
}
