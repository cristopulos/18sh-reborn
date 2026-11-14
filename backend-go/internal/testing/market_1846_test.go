package testing_test

import (
	"fmt"
	stdtesting "testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testing"
)

// Test1846MarketLayout spot-checks the 31-cell row, the par menu and the close
// cell.
func Test1846MarketLayout(t *stdtesting.T) {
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
func Test1846MovementAndDividendTiers(t *stdtesting.T) {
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
func Test1846ParMenu(t *stdtesting.T) {
	tc := testing.NewContext(t)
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
func Test1846IncrementalFloat(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 1846")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("player Carol 1000")
	tc.Execute("player Dave 1000")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")

	comp := tc.State().Companies["PRR"]
	if !comp.Floated {
		t.Fatal("buying the president certificate must float the company")
	}
	if comp.Cash != 2*60 {
		t.Errorf("incremental capitalization: want treasury $%d, got $%d", 2*60, comp.Cash)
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
func Test1846Dividends(t *stdtesting.T) {
	tc := testing.NewContext(t)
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

	// Half dividend 100: retained = floor(50/10)×10 = 50; distributed 50.
	// 50 < price/2? price 70 → 35, so 50 ≥ 35 and < 70 → no movement.
	before := comp.Cash
	tc.Execute("PRR revenue 100 half")
	if got := tc.State().Companies["PRR"].Cash; got != before+50 {
		t.Errorf("half dividend retention: want +$50, got %+d", got-before)
	}
	if got := tc.State().Companies["PRR"].Value; got != 70 {
		t.Errorf("half dividend must not move the price here: got $%d", got)
	}
}

// Test1846SaleMovement verifies that only the president's sale moves the price
// and that one sale bundle per corporation is allowed.
func Test1846SaleMovement(t *stdtesting.T) {
	tc := testing.NewContext(t)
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

	// SR1: the president cannot sell yet (SELL_AFTER :p_any_operate).
	if tc.ExecuteSilent("Alice sells 1 PRR @70") {
		t.Error("1846 must forbid the president selling in the first stock round")
	}
	tc.Execute("next SR") // SR2

	// President sells 1 → 1 left total (idx 7 → idx 6, $60).
	tc.Execute("Alice sells 1 PRR @70")
	comp := tc.State().Companies["PRR"]
	if comp.Value != 60 {
		t.Errorf("president sale movement: want $60, got $%d", comp.Value)
	}

	// The presidency transfers to the largest holder after Alice's sale, so a
	// different player is the non-president here: Carol's sale must not move.
	tc.Execute("Carol sells 1 PRR @70")
	if comp.Value != 60 {
		t.Errorf("non-president sale must not move the price: got $%d", comp.Value)
	}

	// A second bundle by the same player in the same SR is rejected.
	if tc.ExecuteSilent("Carol sells 1 PRR @70") {
		t.Error("1846 must allow one sale bundle per corporation per turn")
	}
}

// Test1846PoolDropAndSoldOut verifies the SR-end pool drop (1 left per share)
// and the sold-out bump (1 right).
func Test1846PoolDropAndSoldOut(t *stdtesting.T) {
	tc := testing.NewContext(t)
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

	tc.Execute("next SR") // SR3: pool drop 1 left ($50 → $40); B&O sold out +1 right ($60 → $70)
	if got := tc.State().Companies["PRR"].Value; got != 40 {
		t.Errorf("pool drop: want $40, got $%d", got)
	}
	// B&O was already sold out at the previous SR boundary (60 → 70) and
	// bumps again now (70 → 80).
	if got := tc.State().Companies["B&O"].Value; got != 80 {
		t.Errorf("sold-out bump: want $80, got $%d", got)
	}
}

// Test1846CertLimitByCorps verifies the (players, corps-in-play) table and that
// the limit grows when a fifth corporation floats.
func Test1846CertLimitByCorps(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 1846")
	for _, name := range []string{"Alice", "Bob", "Carol", "Dave"} {
		tc.Execute("player " + name + " 3000")
	}

	corps := []string{"PRR", "NYC", "B&O", "C&O"}
	for _, co := range corps {
		tc.Execute(co + " par 60")
		tc.Execute("Alice buys 2 " + co + " @60 from " + co)
	}
	// 4 players, 4 corporations in play → limit 8.
	tc.Assert().PlayerCount(4).CertLimit(8)

	tc.Execute("ERIE par 60")
	tc.Execute("Alice buys 2 ERIE @60 from ERIE")
	// 5 corporations in play → limit 10.
	tc.Assert().CertLimit(10)
}

// Test1846PhaseCommand verifies the bookkeeping-only phase command.
func Test1846PhaseCommand(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 1846")
	if tc.State().Phase != 1 {
		t.Fatalf("1846 starts in phase 1, got %d", tc.State().Phase)
	}
	tc.Execute("phase III")
	if tc.State().Phase != 3 {
		t.Errorf("phase III: want 3, got %d", tc.State().Phase)
	}
	if tc.ExecuteSilent("phase V") {
		t.Error("1846 has no phase V")
	}
	if tc.ExecuteSilent("phase 0") {
		t.Error("1846 has no phase 0")
	}

	// 1830 accepts 2–6 and D (=7).
	tc2 := testing.NewContext(t)
	tc2.Execute("variant 1830")
	tc2.Execute("phase D")
	if tc2.State().Phase != 7 {
		t.Errorf("1830 phase D: want 7, got %d", tc2.State().Phase)
	}
	if tc2.ExecuteSilent("phase 1") {
		t.Error("1830 has no phase 1")
	}

	// Tracker variants have no phases.
	tc3 := testing.NewContext(t)
	if tc3.ExecuteSilent("phase 2") {
		t.Error("tracker variants must reject the phase command")
	}
}

// Test1846DraftFlow verifies the reverse-order draft, the visible batch and a
// full draft to completion.
func Test1846DraftFlow(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 1846")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("player Carol 1000")
	tc.Execute("set_order ALICE BOB CAROL")

	// The 1846 draft replaces the zipper auction.
	if tc.ExecuteSilent("auction") {
		t.Error("1846 must not run the 1830 private auction")
	}

	tc.Execute("next draft")
	draft := tc.State().Draft
	if draft == nil || !draft.Active {
		t.Fatal("draft did not start")
	}
	if tc.State().Round != game.RoundDraft {
		t.Errorf("round: want DRAFT, got %q", tc.State().Round)
	}
	// Reverse seating order: Carol, Bob, Alice.
	if fmt.Sprint(draft.Order) != "[CAROL BOB ALICE]" {
		t.Errorf("draft order: want [CAROL BOB ALICE], got %v", draft.Order)
	}
	// Visible batch = players + 2.
	if len(draft.Visible) != 5 {
		t.Errorf("visible batch: want 5 cards, got %d", len(draft.Visible))
	}
	if len(draft.Deck) != 10 { // 12 privates − 5 visible + 3 pass cards
		t.Errorf("deck: want 10 cards, got %d", len(draft.Deck))
	}

	// Out-of-turn picks are rejected; passing is only allowed on the last card.
	if tc.ExecuteSilent("Alice draft MS") {
		t.Error("the draft must enforce the acting order")
	}
	if tc.ExecuteSilent("pass") {
		t.Error("passing is only allowed on the last private")
	}

	// Carol drafts MS at its draft price.
	tc.Execute("Carol draft MS")
	if cash := tc.State().Players["CAROL"].Cash; cash != 1000-140 {
		t.Errorf("MS draft price: want $860 left, got $%d", cash)
	}
	if owner := tc.State().Draft.Visible[0].Owner; owner != "" {
		t.Errorf("drafted card must leave the visible batch, got owner %q", owner)
	}

	// Complete the draft: every turn drafts the first visible card.
	for i := 0; i < 200 && tc.State().Draft.Active; i++ {
		d := tc.State().Draft
		player := d.Order[d.TurnIndex%len(d.Order)]
		if len(d.Visible) == 0 {
			t.Fatalf("draft stopped with no visible cards but still active")
		}
		cardName := d.Visible[0].Name
		if !tc.ExecuteSilent(player + " draft " + cardName) {
			t.Fatalf("draft pick %s %s failed at step %d", player, cardName, i)
		}
	}
	if tc.State().Draft.Active {
		t.Fatal("draft did not complete")
	}
	if tc.State().Round != game.RoundSR {
		t.Errorf("after the draft the round returns to SR, got %q", tc.State().Round)
	}

	// All 12 privates are owned.
	owned := 0
	for _, card := range tc.State().Auction.Companies {
		if card.Owner != "" {
			owned++
		}
	}
	if owned != 12 {
		t.Errorf("expected all 12 privates owned, got %d", owned)
	}
}

// Test1846Presets verifies the player-count bank and starting-cash presets.
func Test1846Presets(t *stdtesting.T) {
	tc := testing.NewContext(t)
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
func Test1846OwnershipCap(t *stdtesting.T) {
	tc := testing.NewContext(t)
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
