package testing_test

import (
	stdtesting "testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/domain/game/variants"
	"18sh-backend/internal/testing"
)

// Test1889GridLayout spot-checks the 11-row 1889 grid, its ragged shape, the
// col-3 par cells and the absence of b/close/endgame cells.
func Test1889GridLayout(t *stdtesting.T) {
	if len(game.Market1889) != 11 {
		t.Fatalf("expected 11 rows, got %d", len(game.Market1889))
	}
	for row, want := range game.Market1889RowLengths {
		if got := len(game.Market1889[row]); got != want {
			t.Errorf("row %d length: want %d, got %d", row, want, got)
		}
	}

	checks := []struct {
		row, col int
		value    int
		par      bool
		noCert   bool // y
		unlHold  bool // o
	}{
		{0, 0, 75, false, false, false},
		{0, 3, 100, true, false, false},
		{1, 3, 90, true, false, false},
		{2, 3, 80, true, false, false},
		{3, 3, 75, true, false, false},
		{4, 3, 70, true, false, false},
		{5, 3, 65, true, false, false},
		{5, 0, 50, false, true, false},
		{7, 0, 40, false, true, false},
		{8, 0, 30, false, false, true},
		{10, 0, 10, false, false, true},
	}
	for _, c := range checks {
		cell := game.Market1889[c.row][c.col]
		zones := cell.Zones
		if cell.Value != c.value || zones.Par != c.par || zones.NoCertLimit != c.noCert || zones.UnlimitedHold != c.unlHold {
			t.Errorf("(%d,%d): want {v:%d p:%v y:%v o:%v}, got {v:%d p:%v y:%v o:%v}",
				c.row, c.col, c.value, c.par, c.noCert, c.unlHold,
				cell.Value, zones.Par, zones.NoCertLimit, zones.UnlimitedHold)
		}
	}

	// 1889 has no multiple-buy, close or endgame cells.
	for row, cells := range game.Market1889 {
		for col, cell := range cells {
			if cell.Zones.MultipleBuy || cell.Zones.Close || cell.Zones.Endgame {
				t.Errorf("1889 must not have b/close/endgame cells, found one at (%d,%d)", row, col)
			}
		}
	}

	wantPars := []int{100, 90, 80, 75, 70, 65}
	gotPars := game.ParPrices1889()
	if len(gotPars) != len(wantPars) {
		t.Fatalf("par menu: want %v, got %v", wantPars, gotPars)
	}
	for i := range wantPars {
		if gotPars[i] != wantPars[i] {
			t.Errorf("par %d: want %d, got %d", i, wantPars[i], gotPars[i])
		}
	}
}

// Test1889GridMovement verifies TwoDimensionalMovement on the 1889 grid and the
// ragged-edge dead cells (down into a shorter row is a no-op).
func Test1889GridMovement(t *stdtesting.T) {
	ops := game.ProfileFor("1889 Shikkoku").Ops()

	// Right at a row end wraps up: (2,11)=200 → (1,11)=225.
	if got := ops.Move(game.GridPos(2, 11), game.MoveRight, 1); got != game.GridPos(1, 11) {
		t.Errorf("right from (2,11): want (1,11), got %v", got)
	}
	// Left at col 0 wraps down: (5,0)=50y → (6,0)=45y.
	if got := ops.Move(game.GridPos(5, 0), game.MoveLeft, 1); got != game.GridPos(6, 0) {
		t.Errorf("left from (5,0): want (6,0), got %v", got)
	}

	// Ragged-edge dead cells: down is a no-op.
	dead := []struct{ row, col int }{
		{1, 12}, {1, 14}, {2, 10}, {3, 8}, {4, 7}, {5, 6}, {6, 5}, {7, 4}, {10, 1},
	}
	for _, cell := range dead {
		pos := game.GridPos(cell.row, cell.col)
		if got := ops.Move(pos, game.MoveDown, 1); got != pos {
			t.Errorf("down from (%d,%d) must be a no-op, got %v", cell.row, cell.col, got)
		}
	}
	// A down move into an existing cell still works: (0,0) → (1,0).
	if got := ops.Move(game.GridPos(0, 0), game.MoveDown, 1); got != game.GridPos(1, 0) {
		t.Errorf("down from (0,0): want (1,0), got %v", got)
	}

	if got := ops.Price(game.GridPos(2, 11)); got != 200 {
		t.Errorf("price at (2,11): want 200, got %d", got)
	}
	if got := ops.Price(game.GridPos(10, 0)); got != 10 {
		t.Errorf("price at (10,0): want 10, got %d", got)
	}
}

// Test1889ParMenu verifies the discrete par menu and the 2×par president-cert
// cash requirement.
func Test1889ParMenu(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 1889 Shikkoku") // multi-word variant is now typable
	tc.Execute("player Alice 100")
	tc.Execute("player Bob 1000")

	if tc.ExecuteSilent("PRR par 60") {
		t.Error("1889 must reject a par below the $65 menu")
	}
	if tc.ExecuteSilent("PRR par 95") {
		t.Error("1889 must reject a par that is not on the menu")
	}
	// Opening at 80 needs 2 × 80 = 160 cash.
	if tc.ExecuteSilent("PRR par 80 Alice") {
		t.Error("1889 par must require 2 × par from the president")
	}
	tc.Execute("PRR par 80 Bob")
	comp := tc.State().Companies["PRR"]
	if comp.MarketPos != game.GridPos(2, 3) || comp.Value != 80 || comp.Par != 80 {
		t.Errorf("par 80: got pos %v value %d par %d", comp.MarketPos, comp.Value, comp.Par)
	}
	if held := tc.State().GetSharesHeld(game.IPOOwner, "PRR"); held != 10 {
		t.Errorf("expected 10 IPO shares, got %d", held)
	}
}

// Test1889Float50FullCap verifies float_percent 50 and full capitalization,
// plus the sold-out up-bump at SR end.
func Test1889Float50FullCap(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute("PRR par 80")

	// 40% held: no float yet (1889 floats at 50%).
	tc.Execute("Alice buys 2 PRR @80 from PRR")
	tc.Execute("Bob buys 2 PRR @80 from PRR")
	if tc.State().Companies["PRR"].Floated {
		t.Fatal("1889 must not float below 50%")
	}

	// Fifth share: floats, treasury receives 10 × par.
	tc.Execute("Alice buys 1 PRR @80 from PRR")
	comp := tc.State().Companies["PRR"]
	if !comp.Floated {
		t.Fatal("1889 must float at 50%")
	}
	if comp.Cash != 10*80 {
		t.Errorf("full capitalization: want $%d, got $%d", 10*80, comp.Cash)
	}

	// Complete the sale and check the sold-out bump: (2,3) $80 → (1,3) $90.
	tc.Execute("Alice buys 3 PRR @80 from PRR") // Alice 6 (60% cap)
	tc.Execute("Carol buys 2 PRR @80 from PRR") // 10 held
	if held := tc.State().GetSharesHeld(game.IPOOwner, "PRR"); held != 0 {
		t.Errorf("expected the IPO empty, got %d", held)
	}
	tc.Execute("next SR")
	if comp.MarketPos != game.GridPos(1, 3) || comp.Value != 90 {
		t.Errorf("sold-out bump: want (1,3) $90, got %v $%d", comp.MarketPos, comp.Value)
	}
}

// Test1889MustSellInBlocks verifies the 1889 one-sale-bundle rule (1830 has no
// such rule; 1846 already bundles).
func Test1889MustSellInBlocks(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute("PRR par 80")
	tc.Execute("Alice buys 2 PRR @80 from PRR")
	tc.Execute("Bob buys 2 PRR @80 from PRR")
	tc.Execute("Alice buys 2 PRR @80 from PRR") // floats at 50%
	tc.Execute("Alice buys 2 PRR @80 from PRR") // Alice 6

	// No selling in SR1.
	if tc.ExecuteSilent("Alice sells 1 PRR @80") {
		t.Error("1889 must forbid selling in the first stock round")
	}
	tc.Execute("next SR")

	// One sale bundle per corporation per turn.
	tc.Execute("Alice sells 1 PRR @80")
	if tc.ExecuteSilent("Alice sells 1 PRR @80") {
		t.Error("1889 must allow only one sale action per corporation per turn")
	}
	// Another player's first bundle is fine.
	if !tc.ExecuteSilent("Bob sells 1 PRR @80") {
		t.Error("Bob's first sale bundle must be allowed")
	}
}

// Test1889PrivatesComposition verifies the 7 privates, the namespaced TR id and
// the roster-size composition.
func Test1889PrivatesComposition(t *stdtesting.T) {
	all := variants.GetPrivateCompaniesForPlayers("1889 Shikkoku", 4)
	if len(all) != 7 {
		t.Fatalf("4p: want 7 privates, got %d", len(all))
	}
	byName := make(map[string]*game.PrivateCompany, len(all))
	for _, private := range all {
		byName[private.Name] = private
	}
	values := map[string]int{"TR": 20, "MF": 30, "ER": 40, "SMR": 50, "DR": 60, "SIR": 80, "UTF": 150}
	for name, value := range values {
		private, ok := byName[name]
		if !ok {
			t.Errorf("missing 1889 private %q", name)
			continue
		}
		if private.FaceValue != value {
			t.Errorf("%s value: want %d, got %d", name, value, private.FaceValue)
		}
	}
	// The TR private is namespaced so it never collides with the TR corporation.
	if byName["TR"].ID != "TR-PRIV" {
		t.Errorf("TR private ID: want TR-PRIV, got %q", byName["TR"].ID)
	}

	// 3p drops UTF (min_players 4), 2p also drops SIR.
	if got := variants.GetPrivateCompaniesForPlayers("1889 Shikkoku", 3); len(got) != 6 {
		t.Errorf("3p: want 6 privates, got %d", len(got))
	} else {
		for _, private := range got {
			if private.Name == "UTF" {
				t.Error("3p must drop UTF")
			}
		}
	}
	two := variants.GetPrivateCompaniesForPlayers("1889 Shikkoku", 2)
	if len(two) != 5 {
		t.Fatalf("2p: want 5 privates, got %d", len(two))
	}
	for _, private := range two {
		if private.Name == "UTF" || private.Name == "SIR" {
			t.Errorf("2p must drop UTF and SIR, kept %q", private.Name)
		}
	}

	// End-to-end: the waterfall auction uses the composition.
	tc := testing.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("player Carol 1000")
	tc.Execute("set_order ALICE BOB CAROL")
	tc.Execute("auction")
	if auction := tc.State().Auction; auction == nil || len(auction.Companies) != 6 {
		t.Errorf("3p auction must hold 6 privates, got %v", auction)
	}
}

// Test1889Presets verifies the bank, starting cash and currency presets.
func Test1889Presets(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	if bank := tc.State().BankSize; bank != 7000 {
		t.Errorf("1889 bank preset: want 7000, got %d", bank)
	}
	if currency := tc.State().Currency; currency != game.CurrencyYen {
		t.Errorf("1889 currency: want ¥, got %q", currency)
	}

	presets := game.ProfileFor("1889 Shikkoku").Presets
	if presets.StartingCashFor(3) != 420 || presets.StartingCashFor(5) != 390 {
		t.Errorf("1889 starting cash: got %v", presets.StartingCash)
	}
	if presets.BankFor(4) != 7000 {
		t.Errorf("1889 bank: got %d", presets.BankFor(4))
	}
}

// Test1889CertLimit verifies the cert table (privates included) and the y-zone
// exemption.
func Test1889CertLimit(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")
	tc.Execute("player Dave 3000")
	tc.Execute("PRR par 80")
	tc.Execute("Alice buys 2 PRR @80 from PRR") // locks the roster at 4 players
	tc.Assert().PlayerCount(4).CertLimit(14)

	// President certificate: 2 shares = 1 certificate.
	tc.Assert().CertCount("ALICE", 1)

	// Player-owned privates count as certificates.
	tc.Execute("set_order ALICE BOB CAROL DAVE")
	tc.Execute("auction")
	tc.Execute("buy") // cheapest private (TR, ¥20)
	tc.Assert().CertCount("ALICE", 2)
}

// Test1889RegistryProfile pins the promoted engine profile.
func Test1889RegistryProfile(t *stdtesting.T) {
	profile := game.ProfileFor("1889 Shikkoku")
	if profile.Market.Type != game.MarketGrid || profile.Market.Layout != "1889-grid" {
		t.Errorf("1889 market: got %q/%q", profile.Market.Type, profile.Market.Layout)
	}
	if profile.Float.Mode != game.FloatFull || profile.Float.Percent != 50 || !profile.Float.AutoFloatOnBuy {
		t.Errorf("1889 float: got %+v", profile.Float)
	}
	if !profile.PhasesEnabled || profile.PrivateClosePhase != 5 {
		t.Errorf("1889 phases: got enabled=%v close=%d", profile.PhasesEnabled, profile.PrivateClosePhase)
	}
	if profile.Currency != "¥" {
		t.Errorf("1889 currency: got %q", profile.Currency)
	}
	if !profile.Market.MustSellInBlocks || !profile.Market.NoSaleFirstSR {
		t.Errorf("1889 sale rules: got %+v", profile.Market)
	}
	if profile.Market.PresidentCertParMultiplier != 2 {
		t.Errorf("1889 par multiplier: got %d", profile.Market.PresidentCertParMultiplier)
	}
	if got := profile.Certs.LimitFor(4); got != 14 {
		t.Errorf("1889 4p cert limit: want 14, got %d", got)
	}
}

// Test1889PhaseClosing verifies the phase command and the 5-train private
// closing reminder (UTF never closes).
func Test1889PhaseClosing(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	if tc.State().Phase != 2 {
		t.Fatalf("1889 starts in phase 2, got %d", tc.State().Phase)
	}
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("player Carol 1000")
	tc.Execute("player Dave 1000")
	tc.Execute("set_order ALICE BOB CAROL DAVE")
	tc.Execute("auction")

	tc.Execute("phase 5")
	closed := 0
	var utfClosed bool
	for _, private := range tc.State().Auction.Companies {
		if private.Closed {
			closed++
			if private.Name == "UTF" {
				utfClosed = true
			}
		}
	}
	if utfClosed {
		t.Error("UTF must never close")
	}
	if closed != 6 {
		t.Errorf("phase 5 must close the 6 non-UTF privates, got %d", closed)
	}
	if tc.ExecuteSilent("phase 1") {
		t.Error("1889 has no phase 1")
	}
	tc.Execute("phase D")
	if tc.State().Phase != 7 {
		t.Errorf("phase D: want 7, got %d", tc.State().Phase)
	}
}
