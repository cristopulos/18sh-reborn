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
		{9, 53, true, true, false, false},    // safe marker — par-able (bid $110 → $53)
		{15, 74, true, true, false, false},   // safe marker — par-able (bid $150 → $74)
		{25, 120, true, true, false, false},  // safe marker — par-able (bid $240 → $120)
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
		{
			100, 21, 100,
		},
		{
			50, 8, 50,
		},
		{
			53, 9, 53,
		}, // safe cell 53 IS par-able (bid $110 → par $53, matches rules text + 18xx.games)
		{
			55, 9, 53,
		}, // 55 is not a market cell → snap down to 53
		{
			74, 15, 74,
		}, // safe cell 74 IS par-able (bid $150)
		{
			120, 25, 120,
		}, // safe cell 120 IS par-able (bid $240)
		{
			87, 18, 86,
		}, // snap down
		{
			200, 35, 200,
		},
		{
			250, 35, 200,
		}, // capped at 200
		{
			1000, 35, 200,
		},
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
		CompanyCash("PRR", 4*86-150)
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 6 {
		t.Errorf("expected 6 company-held shares left, got %d", held)
	}

	// a price rise: post-float buys pay the company the price actually paid
	tc.Execute("PRR revenue 200 dividend") // ≥2×86 → 4 right: col 18 → 22 ($105)
	tc.Assert().CompanyValue("PRR", 105)

	tc.Execute("Alice buys 1 PRR @105 from PRR")
	// Alice also received $80 of dividends (4 shares × $20); the 6 treasury
	// shares' cut ($120) is collected by the company (incremental cap).
	tc.Assert().
		PlayerCash("ALICE", 1000-4*86+80-105).
		CompanyCash("PRR", 4*86-150+120+105) // paid price honored post-float
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 5 {
		t.Errorf("expected 5 company-held shares left, got %d", held)
	}

	// sold shares land in the POOL
	tc.SeasonCompany("PRR")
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

// TestValueManualOverrideOnMarket verifies `value` is a manual override (user
// ruling 2026-11-29): the requested price snaps DOWN to the nearest printed
// market cell and the token moves there, so the position's consequences
// (zones, sale prohibitions) follow the corrected price.
func TestValueManualOverrideOnMarket(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 2000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 4 PRR @100 from PRR")

	// Move up via dividend: $100 → $120.
	tc.Execute("PRR revenue 200 dividend")
	tc.Assert().CompanyValue("PRR", 120)

	// Override snaps DOWN to the printed cell ($125 requested → $120).
	if res := tc.Service().Execute(mustParse(t, "PRR value 125")); !res.Success {
		t.Fatalf("manual value override rejected: %s", res.Message)
	}
	tc.Assert().CompanyValue("PRR", 120)

	// Override down to $100, then the NEXT movement reads the corrected
	// position: the same $200 payout lifts $100 → $120 (identical to a
	// natural $100 position).
	if res := tc.Service().Execute(mustParse(t, "PRR value 100")); !res.Success {
		t.Fatalf("manual value override rejected: %s", res.Message)
	}
	tc.Assert().CompanyValue("PRR", 100)
	tc.Execute("PRR revenue 200 dividend")
	tc.Assert().CompanyValue("PRR", 120)

	// Override onto the bottom of the row: $0 lands on the 0l cell and the
	// position's rules (no selling on 0l) apply immediately.
	if res := tc.Service().Execute(mustParse(t, "PRR value 0")); !res.Success {
		t.Fatalf("manual value override rejected: %s", res.Message)
	}
	tc.Assert().CompanyValue("PRR", 0)
	if tc.ExecuteSilent("Alice sells 1 PRR @0") {
		t.Error("a company parked on the 0l cell must not allow sales")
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
	tc.Execute("player Bob 2000")
	tc.Execute("PRR par 50")
	tc.Execute("PRR float 0 10")

	// Two holders fill the 10 shares (60% cap), then Alice sells 2 into the pool.
	tc.Execute("Alice buys 6 PRR @50 from PRR")
	tc.Execute("Bob buys 4 PRR @50 from PRR")
	tc.Assert().CompanyCash("PRR", 500-150) // incremental capitalization at par, less station tokens
	tc.SeasonCompany("PRR")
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

// TestNormalMovementStopsAtAcquisition verifies the normal-movement floor: the
// three 0a cells (indices 1–3) accept movement, 0l (index 0) does not, and each
// step is absorbed independently.
func TestNormalMovementStopsAtAcquisition(t *testing.T) {
	ops := game.ProfileFor("18USA").Ops()
	if !ops.Valid() {
		t.Fatal("18USA must resolve to a market")
	}

	// 0l refuses normal movement; 0a accepts it.
	if game.MarketCellAt(0).NormalMovement() {
		t.Error("0l must refuse normal movement")
	}
	for _, idx := range []int{1, 2, 3} {
		if !game.MarketCellAt(idx).NormalMovement() {
			t.Errorf("0a cell %d must accept normal movement", idx)
		}
	}

	cases := []struct {
		from, spaces, want int
	}{
		{1, 1, 1}, // 1-left from 0a@1 stays at 0a
		{1, 5, 1}, // longer slide is absorbed step by step
		{2, 1, 1}, // 0a@2 → 0a@1
		{2, 2, 1}, // second step would enter 0l → absorbed
		{3, 9, 1}, // 0a@3 → floor 0a@1
		{4, 1, 3}, // $42 → 0a@3 (a real move)
		{8, 7, 1}, // $50 → 0a@1
		{8, 8, 1}, // never into 0l
	}
	for _, c := range cases {
		if got := ops.Left(c.from, c.spaces); got != c.want {
			t.Errorf("left %d from %d: want %d, got %d", c.spaces, c.from, c.want, got)
		}
		if got := ops.Move(c.from, game.MoveLeft, c.spaces); got != c.want {
			t.Errorf("Move left %d from %d: want %d, got %d", c.spaces, c.from, c.want, got)
		}
	}

	// A forced move is the only way into 0l.
	if got := ops.MoveForced(1, game.MoveLeft, 1); got != 0 {
		t.Errorf("forced left from 0a must reach 0l, got %d", got)
	}
	if got := ops.MoveForced(8, game.MoveLeft, 20); got != 0 {
		t.Errorf("forced long slide must reach 0l, got %d", got)
	}

	// Rightward movement still clamps to the last printed cell.
	if got := ops.Right(69, 5); got != 69 {
		t.Errorf("right from the top cell must clamp at 69, got %d", got)
	}
}

// TestEndOfSRPoolFloorAtAcquisition verifies an end-of-SR pool drop that
// overshoots the row stops at the 0a acquisition floor: 0a prints $0 but is
// not liquidation, so the corporation keeps operating and stays acquirable.
func TestEndOfSRPoolFloorAtAcquisition(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 2000")
	tc.Execute("player Bob 2000")
	tc.Execute("PRR par 50")
	tc.Execute("PRR float 0 10")

	// 8 shares sold into the pool (Bob must keep the certificate) → 16 left: col 8 → absorbed at col 1 (0a).
	tc.Execute("Alice buys 6 PRR @50 from PRR")
	tc.Execute("Bob buys 4 PRR @50 from PRR")
	tc.SeasonCompany("PRR")
	tc.Execute("Alice sells 6 PRR @50")
	tc.Execute("Bob sells 2 PRR @50")
	tc.Execute("next OR")

	comp := tc.State().Companies["PRR"]
	if comp.MarketPos != 1 {
		t.Fatalf("pool drop must stop at 0a (index 1), got index %d", comp.MarketPos)
	}
	if comp.Status == game.CompanyStatusRed {
		t.Fatalf("a corporation on 0a must not be RED, got status %q", comp.Status)
	}
	tc.Assert().CompanyValue("PRR", 0) // 0a prints $0, like 0l

	// Further SR exits stay at the 0a floor — never a liquidation slide.
	tc.Execute("next SR")
	tc.Execute("next OR")
	if comp.MarketPos != 1 {
		t.Fatalf("repeat pool drop must stay at 0a, got index %d", comp.MarketPos)
	}
	if comp.Status == game.CompanyStatusRed {
		t.Fatalf("repeat pool drop must not RED the corporation, got status %q", comp.Status)
	}
}

// TestLoanDrawsPoolAtAcquisition verifies repeated loan draws (−2 each) pool up
// at 0a without manufacturing a liquidation: the 0l clamp bug is gone.
func TestLoanDrawsPoolAtAcquisition(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 50") // col 8

	want := []int{6, 4, 2, 1, 1, 1}
	for i, pos := range want {
		tc.Execute("PRR loan 1")
		comp := tc.State().Companies["PRR"]
		if comp.MarketPos != pos {
			t.Fatalf("after %d loans: want index %d, got %d", i+1, pos, comp.MarketPos)
		}
		if comp.Status == game.CompanyStatusRed {
			t.Fatalf("after %d loans: normal movement must not RED the corporation", i+1)
		}
	}
	tc.Assert().CompanyLoans("PRR", 6)
}

// TestWithheldDividendAtAcquisitionStays verifies a withheld dividend (−1) on
// 0a is absorbed there and does not slide into 0l.
func TestWithheldDividendAtAcquisitionStays(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 50")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 6 PRR @50 from PRR")

	tc.Execute("PRR loan 3") // col 8 → col 2
	tc.Execute("PRR loan 1") // −2 absorbed at col 1 (0a)
	comp := tc.State().Companies["PRR"]
	if comp.MarketPos != 1 {
		t.Fatalf("setup: want 0a (index 1), got %d", comp.MarketPos)
	}

	tc.Execute("PRR revenue 0 keep") // withheld → 1 left, absorbed at 0a
	if comp.MarketPos != 1 {
		t.Fatalf("withheld dividend on 0a must stay at 0a, got index %d", comp.MarketPos)
	}
	if comp.Status == game.CompanyStatusRed {
		t.Fatalf("withheld dividend must not RED the corporation, got %q", comp.Status)
	}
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
