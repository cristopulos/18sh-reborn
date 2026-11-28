package application_test

import (
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// TestMarketLayout spot-checks the exact 18USA market row (70 cells).
func TestMarketLayout(t *testing.T) {
	if len(game.MarketCells) != 70 {
		t.Fatalf("expected 70 market cells, got %d", len(game.MarketCells))
	}
	checks := []struct {
		idx   int
		value int
		par   bool
		safe  bool
		liq   bool
		acq   bool
	}{
		{0, 0, false, false, true, false}, // 0l
		{1, 0, false, false, false, true}, // 0a
		{3, 0, false, false, false, true}, // 0a
		{4, 42, false, false, false, false},
		{8, 50, true, false, false, false},   // lowest par
		{9, 53, false, true, false, false},   // safe marker, NOT par-able
		{15, 74, false, true, false, false},  // safe marker
		{25, 120, false, true, false, false}, // safe marker
		{35, 200, true, false, false, false}, // highest par
		{36, 210, false, false, false, false},
		{69, 800, false, false, false, false},
	}
	for _, c := range checks {
		cell := game.MarketCellAt(c.idx)
		if cell.Value != c.value || cell.Par != c.par || cell.Safe != c.safe || cell.Liquidation != c.liq || cell.Acquisition != c.acq {
			t.Errorf("col %d: want {v:%d p:%v s:%v l:%v a:%v}, got {v:%d p:%v s:%v l:%v a:%v}",
				c.idx, c.value, c.par, c.safe, c.liq, c.acq, cell.Value, cell.Par, cell.Safe, cell.Liquidation, cell.Acquisition)
		}
	}
}

// TestSnapPar verifies par = min(input, 200) snapped DOWN to the nearest
// par-able cell.
func TestSnapPar(t *testing.T) {
	cases := []struct {
		in  int
		col int
		par int
	}{
		{100, 21, 100},
		{50, 8, 50},
		{53, 8, 50},  // safe cell 53 is not par-able → snap down to 50
		{87, 18, 86}, // snap down
		{200, 35, 200},
		{250, 35, 200}, // capped at 200
		{1000, 35, 200},
	}
	for _, c := range cases {
		col, par := game.SnapPar(c.in)
		if col != c.col || par != c.par {
			t.Errorf("SnapPar(%d): want (%d, $%d), got (%d, $%d)", c.in, c.col, c.par, col, par)
		}
	}
}

// TestDividendMovementTiers verifies the 18USA dividend→price tiers.
func TestDividendMovementTiers(t *testing.T) {
	cases := []struct {
		payout int
		price  int
		want   int
	}{
		{0, 100, -1}, // withheld → 1 left
		{49, 100, 0}, // <50% → no movement
		{50, 100, 1}, // ≥0.5× → 1 right
		{99, 100, 1},
		{100, 100, 2}, // ≥1× → 2 right
		{149, 100, 2},
		{150, 100, 3}, // ≥1.5× → 3 right
		{199, 100, 3},
		{200, 100, 4}, // ≥2× → 4 right
		// acquisition zone: price treated as $40
		{20, 40, 1},
		{40, 40, 2},
		{60, 40, 3},
		{80, 40, 4},
	}
	for _, c := range cases {
		if got := game.DividendMovement(c.payout, c.price); got != c.want {
			t.Errorf("DividendMovement(%d, %d): want %d, got %d", c.payout, c.price, c.want, got)
		}
	}
}

// TestIPOFlow covers the 18USA par + float + incremental capitalization flow.
func TestIPOFlow(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 1000")

	// float without a par must fail
	if tc.ExecuteSilent("PRR float 0 10") {
		t.Error("float must require a par in 18USA")
	}

	// par is validated and snapped down
	if tc.ExecuteSilent("PRR par 30") {
		t.Error("par below $50 must fail")
	}
	tc.Execute("PRR par 87")
	tc.Assert().CompanyValue("PRR", 86)

	// float with arbitrary creation cash must fail
	if tc.ExecuteSilent("PRR float 500 10") {
		t.Error("18USA float must not accept creation cash")
	}

	// float: par already issued all shares to the company treasury
	tc.Execute("PRR float 0 10")
	tc.Assert().
		CompanyCash("PRR", 0).
		CompanyValue("PRR", 86)
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 10 {
		t.Fatalf("expected 10 company-held shares, got %d", held)
	}

	// buying from CO capitalizes the company at the paid price; the 4-share
	// presidential purchase reaches the 2-share certificate and floats 18USA.
	tc.Execute("Alice buys 4 PRR @86 from PRR")
	if !tc.State().Companies["PRR"].Floated {
		t.Fatal("18USA must float on the president-certificate purchase")
	}
	tc.Assert().
		PlayerCash("ALICE", 1000-4*86).
		PlayerShares("ALICE", "PRR", 4).
		CompanyCash("PRR", 4*86)
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 6 {
		t.Errorf("expected 6 company-held shares left, got %d", held)
	}

	// a price rise: post-float buys pay the company the price actually paid
	tc.Execute("PRR revenue 200 dividend") // ≥2×86 → 4 right: col 18 → 22 ($105)
	tc.Assert().CompanyValue("PRR", 105)

	tc.Execute("Alice buys 1 PRR @105 from PRR")
	// Alice also received $80 of dividends (4 shares × $20) from the payout
	tc.Assert().
		PlayerCash("ALICE", 1000-4*86+80-105).
		CompanyCash("PRR", 4*86+105) // paid price honored post-float
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 5 {
		t.Errorf("expected 5 company-held shares left, got %d", held)
	}

	// sold shares land in the POOL
	tc.Execute("Alice sells 1 PRR @105")
	if pool := tc.State().GetPoolShares("PRR"); pool != 1 {
		t.Errorf("expected 1 sold share in the bank pool, got %d", pool)
	}
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 5 {
		t.Errorf("company stock must be untouched by a player sale, got %d", held)
	}
	tc.Assert().PlayerShares("ALICE", "PRR", 4)
}

// TestParOutsideMarketVariant verifies `par` is rejected without the market.
func TestParOutsideMarketVariant(t *testing.T) {
	tc := testutil.NewContext(t)
	if tc.ExecuteSilent("PRR par 100") {
		t.Error("par must be rejected in non-market variants")
	}
}

// TestValueBlockedOnMarket verifies `value` cannot override a market price.
func TestValueBlockedOnMarket(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("PRR par 100")
	if tc.ExecuteSilent("PRR value 500") {
		t.Error("value must be derived from the market in 18USA")
	}
}

// TestDividendPriceMovement verifies price movement flows end-to-end.
func TestDividendPriceMovement(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 2000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 4 PRR @100 from PRR")

	// payout 200 ≥ 2×100 → 4 right: col 21 → 25 ($120)
	tc.Execute("PRR revenue 200 dividend")
	tc.Assert().CompanyValue("PRR", 120)

	// withheld → 1 left: col 25 → 24 ($115)
	tc.Execute("PRR revenue 0 keep")
	tc.Assert().CompanyValue("PRR", 115)

	// half payout 60 → shareholders get 30 (default rounding) < 0.5×115 → no move
	tc.Execute("PRR revenue 60 half")
	tc.Assert().CompanyValue("PRR", 115)
}

// TestEndOfSRMarketAdjustments verifies sold-out +1 and pool −2/share at the
// SR boundary, floored at the liquidation zone.
func TestEndOfSRMarketAdjustments(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 2000")
	tc.Execute("PRR par 50")
	tc.Execute("PRR float 0 10")

	// Alice owns all 10, then sells 2 into the pool
	tc.Execute("Alice buys 10 PRR @50 from PRR")
	tc.Assert().CompanyCash("PRR", 500) // incremental capitalization at par
	tc.Execute("Alice sells 2 PRR @50")

	// End of SR (SR→OR, i.e. `next OR`): not sold out (8 < 10); 2 sold pool
	// shares → 4 left: col 8 → col 4 ($42)
	tc.Execute("next OR")
	tc.Assert().CompanyValue("PRR", 42)

	// Buy the pool shares back → fully sold out at the next SR exit:
	// 1 right → $44
	tc.Execute("Alice buys 2 PRR @42")
	tc.Execute("next SR") // SR2 (no adjustment on SR entry)
	tc.Execute("next OR") // SR2→OR2: sold out bump
	tc.Assert().CompanyValue("PRR", 44)
}

// TestEndOfSRPoolFloorAtLiquidation verifies the clamp at column 0.
func TestEndOfSRPoolFloorAtLiquidation(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 2000")
	tc.Execute("PRR par 50")
	tc.Execute("PRR float 0 10")

	// All 10 shares sold into the pool → 20 left: col 8 → col 0 (clamped)
	tc.Execute("Alice buys 10 PRR @50 from PRR")
	tc.Execute("Alice sells 10 PRR @50")
	tc.Execute("next OR")
	tc.Assert().CompanyValue("PRR", 0)

	// Further SR exits stay at the floor
	tc.Execute("next SR")
	tc.Execute("next OR")
	tc.Assert().CompanyValue("PRR", 0)
}

// TestLegacyVariantsUnaffected verifies non-market variants keep float/value.
func TestLegacyVariantsUnaffected(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 420 10")
	tc.Execute("PRR value 100")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Assert().
		CompanyCash("PRR", 420+100). // legacy: arbitrary float cash + sale credit
		CompanyValue("PRR", 100)
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Errorf("legacy variants must not pool shares, got %d", pool)
	}
}
