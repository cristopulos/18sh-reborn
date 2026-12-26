package application_test

import (
	"testing"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// Test1830MarketLayout spot-checks the 11-row grid, its par cells and zones.
func Test1830MarketLayout(t *testing.T) {
	if len(game.Market1830) != 11 {
		t.Fatalf("expected 11 market rows, got %d", len(game.Market1830))
	}

	checks := []struct {
		row, col int
		value    int
		par      bool
		noCert   bool // y
		unlHold  bool // o
		multiBuy bool // b
	}{
		{0, 0, 60, false, true, false, false},  // 60y
		{0, 6, 100, true, false, false, false}, // 100p
		{1, 6, 90, true, false, false, false},  // 90p
		{2, 6, 82, true, false, false, false},  // 82p
		{3, 6, 76, true, false, false, false},  // 76p
		{4, 6, 71, true, false, false, false},  // 71p
		{5, 6, 67, true, false, false, false},  // 67p
		{3, 0, 39, false, false, true, false},  // 39o
		{5, 0, 25, false, false, false, true},  // 25b
		{10, 3, 10, false, false, false, true}, // 10b (R10 starts at col 3)
		{10, 6, 40, false, false, true, false}, // 40o
	}
	for _, c := range checks {
		cell := game.Market1830[c.row][c.col]
		zones := cell.Zones
		if cell.Value != c.value || zones.Par != c.par || zones.NoCertLimit != c.noCert ||
			zones.UnlimitedHold != c.unlHold || zones.MultipleBuy != c.multiBuy {
			t.Errorf("(%d,%d): want {v:%d p:%v y:%v o:%v b:%v}, got {v:%d p:%v y:%v o:%v b:%v}",
				c.row, c.col, c.value, c.par, c.noCert, c.unlHold, c.multiBuy,
				cell.Value, zones.Par, zones.NoCertLimit, zones.UnlimitedHold, zones.MultipleBuy)
		}
	}

	// 1830 has no close/liquidation cells.
	for row, cells := range game.Market1830 {
		for col, cell := range cells {
			if cell.Zones.Close {
				t.Errorf("1830 must not have a close cell at (%d,%d)", row, col)
			}
		}
	}

	// Six par cells, all in column 6, descending 100…67.
	wantPars := []int{100, 90, 82, 76, 71, 67}
	gotPars := game.ParPrices1830()
	if len(gotPars) != len(wantPars) {
		t.Fatalf("expected %d par cells, got %v", len(wantPars), gotPars)
	}
	for i := range wantPars {
		if gotPars[i] != wantPars[i] {
			t.Errorf("par %d: want %d, got %d", i, wantPars[i], gotPars[i])
		}
	}
}

// Test1830MarketMovement verifies TwoDimensionalMovement: horizontal steps with
// row wrap (left → down, right → up) and vertical clamping.
func Test1830MarketMovement(t *testing.T) {
	ops := game.ProfileFor("1830").Ops()

	// Left at col 0 wraps down to the next row (same column).
	if got := ops.Move(game.GridPos(0, 0), game.MoveLeft, 1); got != game.GridPos(1, 0) {
		t.Errorf("left from (0,0): want (%d,0), got %v", 1, got)
	}
	// Right at the end of a row wraps up.
	if got := ops.Move(game.GridPos(2, 15), game.MoveRight, 1); got != game.GridPos(1, 15) {
		t.Errorf("right from (2,15): want (1,15), got %v", got)
	}
	// Right on the top row is a no-op at the max price.
	if got := ops.Move(game.GridPos(0, 18), game.MoveRight, 1); got != game.GridPos(0, 18) {
		t.Errorf("right at top-right must be a no-op, got %v", got)
	}
	// Down/up clamp.
	if got := ops.Move(game.GridPos(10, 6), game.MoveDown, 1); got != game.GridPos(10, 6) {
		t.Errorf("down in the bottom row must be a no-op, got %v", got)
	}
	if got := ops.Move(game.GridPos(0, 6), game.MoveUp, 1); got != game.GridPos(0, 6) {
		t.Errorf("up in the top row must be a no-op, got %v", got)
	}
	// Down from a cell with no cell below is a no-op (ragged rows).
	if got := ops.Move(game.GridPos(1, 18), game.MoveDown, 1); got != game.GridPos(1, 18) {
		t.Errorf("down into padding must be a no-op, got %v", got)
	}

	// Prices at the destinations.
	if got := ops.Price(game.GridPos(1, 6)); got != 90 {
		t.Errorf("price at (1,6): want 90, got %d", got)
	}
	if got := ops.Price(game.GridPos(10, 3)); got != 10 {
		t.Errorf("price at (10,3): want 10, got %d", got)
	}
}

// Test1830ParMenu verifies the discrete 6-value par menu (no snapping).
func Test1830ParMenu(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")

	if tc.ExecuteSilent("PRR par 99") {
		t.Error("1830 must reject a par that is not on the par menu")
	}
	if tc.ExecuteSilent("PRR par 50") {
		t.Error("1830 must reject a par below $67")
	}

	tc.Execute("PRR par 90")
	comp := tc.State().Companies["PRR"]
	if comp.MarketPos != game.GridPos(1, 6) || comp.Value != 90 || comp.Par != 90 {
		t.Errorf("par 90: got pos %v value %d par %d", comp.MarketPos, comp.Value, comp.Par)
	}
	// The company itself possesses all ten shares until they are bought.
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 10 {
		t.Errorf("expected 10 company-held shares, got %d", held)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Errorf("par must not put shares in the bank pool, got %d", pool)
	}
}

// Test1830FullCapitalizationFloat verifies the 60% float and the 10×par
// treasury, plus the sold-out end-of-SR bump.
func Test1830FullCapitalizationFloat(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute("PRR par 90")

	tc.Execute("Alice buys 2 PRR @90 from PRR")
	tc.Execute("Bob buys 2 PRR @90 from PRR")
	if tc.State().Companies["PRR"].Floated {
		t.Fatal("a company must not float below 60%")
	}
	if escrow := tc.State().Companies["PRR"].Escrow; escrow != 4*90 {
		t.Errorf("escrow before the float: want %d, got %d", 4*90, escrow)
	}

	// Sixth share: floats, treasury receives 10 × par (full capitalization).
	tc.Execute("Alice buys 2 PRR @90 from PRR")
	comp := tc.State().Companies["PRR"]
	if !comp.Floated {
		t.Fatal("company must float at 60%")
	}
	if comp.Cash != 10*90 {
		t.Errorf("full capitalization: want treasury $%d, got $%d", 10*90, comp.Cash)
	}
	if comp.Escrow != 0 {
		t.Errorf("escrow must be released at the float, got %d", comp.Escrow)
	}
	// The remaining IPO shares stay under the company after the float.
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Errorf("the float must not move IPO shares to the bank pool, got %d", pool)
	}
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 4 {
		t.Errorf("expected 4 company-held IPO shares after the float, got %d", held)
	}

	// Buy the remaining IPO stock from the company: Alice to 6 (the 60%
	// ownership cap), Carol to 2. Post-float IPO purchases cost par.
	tc.Execute("Alice buys 2 PRR @90 from PRR")
	tc.Execute("Carol buys 2 PRR @90 from PRR")
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Errorf("expected the bank pool to be empty, got %d", pool)
	}
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 0 {
		t.Errorf("expected the IPO to be empty, got %d", held)
	}

	// End of SR (SR→OR): sold out → one row up: (1,6) $90 → (0,6) $100.
	tc.Execute("next OR")
	if comp.MarketPos != game.GridPos(0, 6) || comp.Value != 100 {
		t.Errorf("sold-out bump: want (0,6) $100, got %v $%d", comp.MarketPos, comp.Value)
	}
}

// Test1830SaleMovementAndPresidency verifies the per-share row drop, the pool
// destination and presidency transfer on a strict majority.
func Test1830SaleMovementAndPresidency(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute("PRR par 100")
	tc.Execute("Alice buys 2 PRR @100 from PRR")
	tc.Execute("Bob buys 2 PRR @100 from PRR")
	tc.Execute("Alice buys 2 PRR @100 from PRR") // floats at 60% (4 IPO shares remain)
	tc.Execute("Alice buys 2 PRR @100 from PRR") // Alice 6 (cap), Bob 2, Carol 0
	tc.Execute("Carol buys 2 PRR @100 from PRR")

	tc.Execute("next SR") // selling needs SR2 (SELL_AFTER :first)

	// President sells 2 → 2 rows down: (0,6) $100 → (2,6) $82.
	tc.Execute("Alice sells 2 PRR @100")
	comp := tc.State().Companies["PRR"]
	if comp.MarketPos != game.GridPos(2, 6) || comp.Value != 82 {
		t.Errorf("sale drop: want (2,6) $82, got %v $%d", comp.MarketPos, comp.Value)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 2 {
		t.Errorf("expected 2 shares in the pool, got %d", pool)
	}
	if comp.President != "ALICE" {
		t.Errorf("Alice should still be president (4 > 2), got %q", comp.President)
	}

	// Bob sells 1 → another row down: (3,6) $76.
	tc.Execute("Bob sells 1 PRR @100")
	comp = tc.State().Companies["PRR"]
	if comp.MarketPos != game.GridPos(3, 6) || comp.Value != 76 {
		t.Errorf("second sale drop: want (3,6) $76, got %v $%d", comp.MarketPos, comp.Value)
	}
}

// Test1830SellingRestrictions verifies no selling in SR1, the 50% pool cap and
// the no-rebuy-until-next-SR rule.
func Test1830SellingRestrictions(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute("PRR par 100")
	tc.Execute("Alice buys 2 PRR @100 from PRR")
	tc.Execute("Bob buys 2 PRR @100 from PRR")
	tc.Execute("Alice buys 2 PRR @100 from PRR") // floats at 60% (4 IPO shares remain)
	tc.Execute("Alice buys 2 PRR @100 from PRR") // Alice 6 (cap), Bob 2, IPO 2
	tc.Execute("Carol buys 2 PRR @100 from PRR") // Carol 2, IPO 0

	// SR1: no selling at all.
	if tc.ExecuteSilent("Alice sells 1 PRR @100") {
		t.Error("1830 must forbid selling in the first stock round")
	}

	tc.Execute("next SR")
	tc.Execute("Alice sells 1 PRR @100") // bank pool 1

	// The seller cannot buy the same corporation back in the same SR.
	if tc.ExecuteSilent("Alice buys 1 PRR @100") {
		t.Error("1830 must forbid re-buying a corporation sold this SR")
	}

	// Build a real pool of five player-sold shares.
	tc.Execute("Bob sells 2 PRR @100")   // bank pool 3
	tc.Execute("Carol sells 2 PRR @100") // bank pool 5 (cap)
	if tc.ExecuteSilent("Alice sells 1 PRR @100") {
		t.Error("1830 bank pool must be capped at 50% of the shares")
	}
}

// Test1830CertLimitAndZones verifies the included-privates table and the y-zone
// certificate exemption.
func Test1830CertLimitAndZones(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute("player Dave 3000")
	tc.Execute("PRR par 100")
	tc.Execute("Alice buys 2 PRR @100 from PRR") // locks the roster at 4
	tc.Assert().PlayerCount(4).CertLimit(16)

	// President certificate: 2 shares = 1 certificate.
	tc.Assert().CertCount("ALICE", 1)

	// Domain check: a company sitting on a y (no-cert-limit) cell contributes
	// zero certificates.
	state := game.NewState("zone", "1830")
	state.AddPlayer(entity.NewPlayer("ALICE", 1000))
	zoneComp := entity.NewCompany("PRR", 0, 10)
	zoneComp.MarketPos = game.GridPos(0, 0) // 60y
	state.AddCompany(zoneComp)
	state.AddShares("ALICE", "PRR", 4)
	if got := state.GetCertCount("ALICE"); got != 0 {
		t.Errorf("y-zone shares must not count as certificates, got %d", got)
	}

	// Moving the company to a normal cell makes them count again.
	zoneComp.MarketPos = game.GridPos(1, 3)
	if got := state.GetCertCount("ALICE"); got == 0 {
		t.Error("shares on a normal cell must count as certificates")
	}
}

// Test1830Presets verifies the bank preset and the suggested starting cash.
func Test1830Presets(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	if bank := tc.State().BankSize; bank != 12000 {
		t.Errorf("1830 bank preset: want 12000, got %d", bank)
	}
	presets := game.ProfileFor("1830").Presets
	if presets.StartingCashFor(4) != 600 || presets.StartingCashFor(3) != 800 {
		t.Errorf("1830 starting cash: got %v", presets.StartingCash)
	}
	// The preset never overrides an explicit bank size.
	tc.Execute("banksize 15000")
	if bank := tc.State().BankSize; bank != 15000 {
		t.Errorf("explicit bank size must win, got %d", bank)
	}
}

// Test1830NoPoolDropAtSREnd verifies that pool shares do not move the price at
// the end of a stock round (unlike 18USA/1846) and that an unsold-out company
// keeps its price.
func Test1830NoPoolDropAtSREnd(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute("PRR par 100")
	tc.Execute("Alice buys 2 PRR @100 from PRR")
	tc.Execute("Bob buys 2 PRR @100 from PRR")
	tc.Execute("Alice buys 2 PRR @100 from PRR") // float at 60% (4 IPO shares remain)
	tc.Execute("next SR")                        // SR2
	tc.Execute("Alice sells 1 PRR @100")         // 1 row down → $90, pool 1

	comp := tc.State().Companies["PRR"]
	if comp.Value != 90 {
		t.Fatalf("sale price: want $90, got $%d", comp.Value)
	}
	// Leaving the stock round is when the end-of-SR adjustments run; 1830 has
	// no pool drop, so the price must stay put.
	tc.Execute("next OR")
	if comp.Value != 90 {
		t.Errorf("1830 must not drop the price for pool shares at SR end: got $%d", comp.Value)
	}
}
