package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// Test1846MarketLayout spot-checks the 31-cell row, the par menu and the close
// cell.
func Test1846MarketLayout(t *testing.T) {
	if len(game.Market1846) != 31 {
		t.Fatalf("expected 31 market cells, got %d", len(game.Market1846))
	}
	checks := []struct {
		idx   int
		value int
		par   bool
		close bool
	}{
		{0, 0, false, true},   // 0c
		{3, 30, false, false}, // 30
		{4, 40, true, false},  // first par
		{10, 100, true, false},
		{14, 150, true, false}, // last par
		{15, 165, false, false},
		{20, 250, false, false},
		{30, 550, false, false},
	}
	for _, c := range checks {
		cell := game.Market1846CellAt(c.idx)
		if cell.Value != c.value || cell.Par != c.par || cell.Liquidation != c.close {
			t.Errorf("idx %d: want {v:%d p:%v c:%v}, got {v:%d p:%v c:%v}",
				c.idx, c.value, c.par, c.close, cell.Value, cell.Par, cell.Liquidation)
		}
	}

	pars := game.ParPrices1846()
	if len(pars) != 11 || pars[0] != 40 || pars[10] != 150 {
		t.Errorf("par menu: got %v", pars)
	}
}

// Test1846MovementAndDividendTiers verifies the single-row movement and the
// five-tier dividend table (withhold = 1 left, 3× only at ≥ $165).
func Test1846MovementAndDividendTiers(t *testing.T) {
	ops := game.ProfileFor("1846").Ops()
	if got := ops.Move(0, game.MoveLeft, 1); got != 0 {
		t.Errorf("left clamp: want 0, got %d", got)
	}
	if got := ops.Move(30, game.MoveRight, 1); got != 30 {
		t.Errorf("right clamp: want 30, got %d", got)
	}

	cases := []struct {
		payout int
		price  int
		want   int
	}{
		{0, 100, -1},  // withhold → 1 left
		{49, 100, -1}, // below half → 1 left
		{50, 100, 0},  // exactly half → no movement
		{99, 100, 0},  // below price → no movement
		{100, 100, 1}, // ≥ price → 1 right
		{199, 100, 1},
		{200, 100, 2}, // ≥ 2× → 2 right
		{300, 100, 2}, // 3× below the $165 floor stays 2
		{494, 165, 2},
		{495, 165, 3}, // ≥ 3× and price ≥ $165 → 3 right
	}
	for _, c := range cases {
		if got := game.DividendSpaces1846(c.payout, c.price); got != c.want {
			t.Errorf("DividendSpaces1846(%d, %d): want %d, got %d", c.payout, c.price, c.want, got)
		}
	}
}

// Test1846ParMenu verifies the discrete $40–$150 par menu.
func Test1846ParMenu(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1846")
	tc.Execute("player Alice 1000")

	if tc.ExecuteSilent("PRR par 45") {
		t.Error("1846 must reject a par that is not on the par menu")
	}
	if tc.ExecuteSilent("PRR par 200") {
		t.Error("1846 must reject a par above $150")
	}
	tc.Execute("PRR par 60")
	comp := tc.State().Companies["PRR"]
	if comp.MarketPos != 6 || comp.Value != 60 {
		t.Errorf("par 60: got pos %v value %d", comp.MarketPos, comp.Value)
	}
	// The company treasury holds the 10-share issue until it floats.
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 10 {
		t.Errorf("expected 10 treasury shares at par, got %d", held)
	}
}

// Test1846IncrementalFloat verifies the 20% president-certificate float and the
// incremental capitalization (treasury = only what was paid).
func Test1846IncrementalFloat(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1846")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("player Carol 1000")
	tc.Execute("player Dave 1000")
	tc.Execute("PRR par 60")
	if comp := tc.State().Companies["PRR"]; comp.Floated || comp.President != "" {
		t.Fatalf("1846 par must leave the corporation unfloated with a vacant presidency, got floated=%v president=%q",
			comp.Floated, comp.President)
	}
	// A par-designated president still waits for the certificate purchase.
	tc2 := testutil.NewContext(t)
	tc2.Execute("variant 1846")
	tc2.Execute("player Alice 1000")
	tc2.Execute("player Bob 1000")
	tc2.Execute("C&O par 60 Alice")
	if pres := tc2.State().Companies["C&O"].President; pres != "" {
		t.Errorf("1846 par must leave the presidency vacant for the first buy, got %q", pres)
	}
	tc2.Execute("Alice buys 2 C&O @60 from C&O")
	tc2.Assert().
		President("C&O", "ALICE").
		CompanyCash("C&O", 2*60)

	tc.Execute("Alice buys 2 PRR @60 from PRR")

	comp := tc.State().Companies["PRR"]
	if !comp.Floated {
		t.Fatal("buying the president certificate must float the company")
	}
	if comp.Cash != 2*60 {
		t.Errorf("incremental capitalization: want treasury $%d, got $%d", 2*60, comp.Cash)
	}
	if comp.President != "ALICE" {
		t.Errorf("the certificate buyer must become president, got %q", comp.President)
	}
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 8 {
		t.Errorf("expected 8 treasury shares left, got %d", held)
	}

	// A further share adds exactly its par to the treasury.
	tc.Execute("Bob buys 2 PRR @60 from PRR")
	if comp.Cash != 4*60 {
		t.Errorf("after 4 shares: want treasury $%d, got $%d", 4*60, comp.Cash)
	}
}

// Test1846Dividends verifies full-payout movement and the 1846 half-dividend
// retention formula.
func Test1846Dividends(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1846")
	tc.Execute("player Alice 2000")
	tc.Execute("player Bob 2000")
	tc.Execute("player Carol 2000")
	tc.Execute("player Dave 2000")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")
	tc.Execute("Bob buys 2 PRR @60 from PRR")

	// Keep: withhold → 1 left: idx 6 ($60) → idx 5 ($50).
	tc.Execute("PRR revenue 0 keep")
	if comp := tc.State().Companies["PRR"]; comp.Value != 50 {
		t.Errorf("withhold: want $50, got $%d", comp.Value)
	}

	// Full payout 100 at price 50: ≥ 2× → 2 right → idx 7 ($70).
	tc.Execute("PRR revenue 100 dividend")
	comp := tc.State().Companies["PRR"]
	if comp.Value != 70 {
		t.Errorf("2× dividend: want $70, got $%d", comp.Value)
	}

	// Half dividend 100: retained = floor(50/10)×10 = 50; distributed 50
	// ($5/share). 4 player-held shares get $20 and the 6 treasury shares get
	// $30 (6.71): treasury +50 retained +30 = +80.
	// 50 < price/2? price 70 → 35, so 50 ≥ 35 and < 70 → no movement.
	before := comp.Cash
	tc.Execute("PRR revenue 100 half")
	if got := tc.State().Companies["PRR"].Cash; got != before+80 {
		t.Errorf("half dividend: want +$80 (50 retained + 6×$5 treasury), got %+d", got-before)
	}
	if got := tc.State().Companies["PRR"].Value; got != 70 {
		t.Errorf("half dividend must not move the price here: got $%d", got)
	}
}

// Test1846SaleMovement verifies that only the president's sale moves the price,
// that the president may sell in the first stock round, and that a player may
// sell the same corporation again in the same stock round.
func Test1846SaleMovement(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1846")
	tc.Execute("player Alice 2000")
	tc.Execute("player Bob 2000")
	tc.Execute("player Carol 2000")
	tc.Execute("player Dave 2000")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")
	tc.Execute("Bob buys 2 PRR @60 from PRR")
	tc.Execute("Carol buys 2 PRR @60 from PRR")
	tc.Execute("Dave buys 2 PRR @60 from PRR")

	// Operate + full dividend of 60 at price 60 → 1 right → idx 7 ($70).
	tc.Execute("PRR revenue 60 dividend")

	// SR1: the president may sell before/without the first-round ban (5.23).
	if !tc.ExecuteSilent("Alice sells 1 PRR @70") {
		t.Error("1846 must allow the president to sell in the first stock round")
	}
	comp := tc.State().Companies["PRR"]
	// President sale moves one left total (idx 7 → idx 6, $60).
	if comp.Value != 60 {
		t.Errorf("president sale movement: want $60, got $%d", comp.Value)
	}
	// Alice is down to 1 share; Bob takes the presidency (tie clockwise).
	if comp.President != "BOB" {
		t.Errorf("presidency after Alice's sale: want BOB, got %q", comp.President)
	}

	// A non-president's sale must not move the price.
	tc.Execute("Carol sells 1 PRR @70")
	if comp.Value != 60 {
		t.Errorf("non-president sale must not move the price: got $%d", comp.Value)
	}

	// The same player may sell the same corporation again later in the same SR.
	if !tc.ExecuteSilent("Carol sells 1 PRR @70") {
		t.Error("1846 must allow selling the same corporation again in the same stock round")
	}
	if comp.Value != 60 {
		t.Errorf("second non-president sale must not move the price: got $%d", comp.Value)
	}

	// In the next SR the president's sale still moves the price one left per
	// sale command.
	tc.Execute("next SR")
	if !tc.ExecuteSilent("Bob sells 1 PRR @70") {
		t.Error("president sale in the next stock round must succeed")
	}
	if comp.Value != 50 {
		t.Errorf("president sale movement in SR2: want $50, got $%d", comp.Value)
	}
}

// Test1846PoolDropAndSoldOut verifies the SR-end pool drop (1 left total)
// and the sold-out bump (1 right).
func Test1846PoolDropAndSoldOut(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1846")
	tc.Execute("player Alice 2000")
	tc.Execute("player Bob 2000")
	tc.Execute("player Carol 2000")
	tc.Execute("player Dave 2000")
	tc.Execute("PRR par 60")
	tc.Execute("B&O par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")
	tc.Execute("Bob buys 2 PRR @60 from PRR")
	tc.Execute("Carol buys 2 PRR @60 from PRR")
	tc.Execute("Dave buys 2 PRR @60 from PRR")

	// B&O is fully held → sold out.
	tc.Execute("Alice buys 2 B&O @60 from B&O")
	tc.Execute("Bob buys 2 B&O @60 from B&O")
	tc.Execute("Carol buys 2 B&O @60 from B&O")
	tc.Execute("Dave buys 2 B&O @60 from B&O")
	tc.Execute("Alice buys 2 B&O @60 from B&O")

	tc.Execute("next SR")               // SR2
	tc.Execute("Alice sells 1 PRR @60") // president: 1 left → idx 5 ($50), pool 1
	if got := tc.State().Companies["PRR"].Value; got != 50 {
		t.Fatalf("president sale: want $50, got $%d", got)
	}

	// End of SR2 (SR→OR): pool drop 1 left ($50 → $40); B&O is sold out →
	// +1 right ($60 → $70). The sold-out bump applies at every SR exit, so the
	// price is still 60 here (the SR1→SR2 transition did not adjust it).
	tc.Execute("next OR")
	if got := tc.State().Companies["PRR"].Value; got != 40 {
		t.Errorf("pool drop: want $40, got $%d", got)
	}
	if got := tc.State().Companies["B&O"].Value; got != 70 {
		t.Errorf("sold-out bump: want $70, got $%d", got)
	}
}

// Test1846CertLimitByCorps verifies the (players, corps-in-play) table: the
// count starts at the variant's number for the player count (4 players: 6)
// including unlaunched corporations, and falls when one closes.
func Test1846CertLimitByCorps(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1846")
	for _, name := range []string{"Alice", "Bob", "Carol", "Dave"} {
		tc.Execute("player " + name + " 3000")
	}

	corps := []string{"PRR", "NYC", "B&O", "C&O"}
	for _, co := range corps {
		tc.Execute(co + " par 60")
		tc.Execute("Alice buys 2 " + co + " @60 from " + co)
	}
	// 4 players, 6 corporations in play (the starting number, whether launched
	// or not) → limit 12.
	tc.Assert().PlayerCount(4).CertLimit(12)

	tc.Execute("ERIE par 60")
	tc.Execute("Alice buys 2 ERIE @60 from ERIE")
	// Still 6 in play → limit 12.
	tc.Assert().CertLimit(12)

	tc.Execute("close ERIE")
	// One closed → 5 in play → limit 10.
	tc.Assert().CertLimit(10)
}

// Test1846DraftRetired verifies the private draft is gone (a clear retirement
// message instead of an unknown-round error) while 1846 privates remain
// acquirable with the manual `buy <name>` command.
func Test1846DraftRetired(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1846")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")

	// `next draft` fails with a pointer to the manual command.
	res := tc.Service().Execute(&game.Command{
		Type:   game.CmdNextRound,
		Params: map[string]interface{}{"round": "draft"},
	})
	if res.Success {
		t.Fatal("next draft must fail after the draft was retired")
	}
	if !strings.Contains(res.Message, "retired") || !strings.Contains(res.Message, "buy <name>") {
		t.Errorf("retirement message: got %q", res.Message)
	}

	// Manual purchase records ownership and charges face value.
	tc.Execute("buy MS")
	ms := tc.State().GetPrivate("MS")
	if ms == nil || ms.Owner != "ALICE" {
		t.Fatalf("buy MS must assign the private to the priority-deal holder, got %+v", ms)
	}
	if cash := tc.State().Players["ALICE"].Cash; cash != 1000-140 {
		t.Errorf("ALICE cash after buying MS: want $860, got $%d", cash)
	}

	// A second private can still be recorded.
	tc.Execute("buy BIG4 Alice")
	big4 := tc.State().GetPrivate("BIG4")
	if big4 == nil || big4.Owner != "ALICE" {
		t.Fatalf("buy BIG4 failed: %+v", big4)
	}
	if cash := tc.State().Players["ALICE"].Cash; cash != 1000-140-100 {
		t.Errorf("ALICE cash after two privates: want $760, got $%d", cash)
	}
}

// Test1846Presets verifies the player-count bank and starting-cash presets.
func Test1846Presets(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1846")
	// The bank depends on the roster, so it is applied at the roster lock.
	if bank := tc.State().BankSize; bank != 0 {
		t.Errorf("1846 bank must wait for the player count, got %d", bank)
	}
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR") // locks at 2 players
	if bank := tc.State().BankSize; bank != 7000 {
		t.Errorf("2-player 1846 bank: want 7000, got %d", bank)
	}

	presets := game.ProfileFor("1846").Presets
	if presets.StartingCashFor(3) != 400 || presets.BankFor(4) != 7500 || presets.BankFor(5) != 9000 {
		t.Errorf("1846 presets: bank=%v cash=%v", presets.BankByPlayers, presets.StartingCash)
	}
}

// Test1846OwnershipCap verifies the 60% cap (70% in 2-player games).
func Test1846OwnershipCap(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1846")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")

	// 2 players → 70% = 7 shares.
	tc.Execute("Alice buys 5 PRR @60 from PRR")
	if held := tc.State().GetSharesHeld("ALICE", "PRR"); held != 7 {
		t.Fatalf("expected 7 shares held, got %d", held)
	}
	if tc.ExecuteSilent("Alice buys 1 PRR @60 from PRR") {
		t.Error("1846 2-player ownership cap must be 70%")
	}
	if !tc.ExecuteSilent("Bob buys 3 PRR @60 from PRR") {
		t.Error("3 shares (30%) is within Bob's cap and must be allowed")
	}
}
