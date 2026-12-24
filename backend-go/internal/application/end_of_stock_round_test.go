package application_test

// End-of-stock-round timing and bucket semantics (18USA): the market
// adjustments fire when a transition LEAVES the SR (next OR/MA/AR), never at
// `next SR`, and the pool drop counts only shares sitting in the bank pool
// (player-sold stock). The company's own unsold shares are never in the pool,
// so they never penalize the price.

import (
	"reflect"
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// TestEndOfSRSkipsCompanyStock verifies par issues the shares to the company
// itself: a fully issued corporation sitting in its own treasury does not move
// the price at either stock-round boundary.
func TestEndOfSRSkipsCompanyStock(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 2000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	// The 10-share issue is the company's own stock, none of it sold.
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 10 {
		t.Fatalf("company-held shares: want 10, got %d", held)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Fatalf("bank pool shares: want 0, got %d", pool)
	}

	// `next SR` must not apply the drop any more.
	res := tc.Service().Execute(mustParse(t, "next SR"))
	tc.Assert().CompanyValue("PRR", 100)
	if strings.Contains(res.Message, "pool share") {
		t.Errorf("next SR must not report a pool drop: %q", res.Message)
	}

	// Leaving the SR (SR→OR) still ignores the company's own stock: no sold
	// shares, no drop (the corporation is not sold out either — nobody holds it).
	tc.Execute("next OR")
	tc.Assert().CompanyValue("PRR", 100)
}

// TestEndOfSRDropAtORTansition verifies the timing: the drop lands on the
// SR→OR transition, its effects are reported, and the operating queue is
// frozen from the post-drop prices.
func TestEndOfSRDropAtORTansition(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 50")
	tc.Execute("PRR float 0 10")
	tc.Execute("B&O par 50")
	tc.Execute("B&O float 0 10")

	tc.Execute("Alice buys 6 PRR @50 from PRR") // 60% ownership cap
	tc.Execute("Bob buys 4 PRR @50 from PRR")
	tc.Execute("Alice buys 6 B&O @50 from B&O") // 4 B&O shares stay in the company treasury
	tc.SeasonCompany("PRR")
	tc.Execute("Alice sells 2 PRR @50") // 2 sold shares, price unmoved (SaleModeNone)
	// B&O keeps a low revenue → 1 column left → $48, sitting between its old
	// price and PRR's post-drop price.
	tc.Execute("B&O revenue 40 keep")
	tc.Assert().CompanyValue("PRR", 50).CompanyValue("B&O", 48)

	res := tc.Service().Execute(mustParse(t, "next OR"))

	// 2 sold shares → 4 columns left: $50 → $42.
	tc.Assert().CompanyValue("PRR", 42)
	if strings.Contains(res.Message, "pool share") {
		t.Errorf("message must not echo the drop (footnote only), got %q", res.Message)
	}
	foundEffect := false
	for _, effect := range res.Effects {
		if strings.Contains(effect, "PRR 2 pool shares: $50 → $42") {
			foundEffect = true
		}
	}
	if !foundEffect {
		t.Errorf("effects must carry the drop, got %v", res.Effects)
	}

	// The queue is frozen after the drop: B&O ($48) now leads PRR ($42).
	if got, want := tc.State().ORQueue, []string{"B&O", "PRR"}; !reflect.DeepEqual(got, want) {
		t.Errorf("ORQueue = %v, want %v (post-drop prices)", got, want)
	}
	if got := tc.State().ActiveCompany; got != "B&O" {
		t.Errorf("active company = %q, want B&O", got)
	}
}

// TestEndOfSRSoldCountOnly verifies that only bank-pool shares feed the drop:
// a company holding its own unsold stock never drops, and the sold count is
// what moves the price.
func TestEndOfSRSoldCountOnly(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 10")

	tc.Execute("Alice buys 4 PRR @100 from PRR") // 6 company-held shares remain
	tc.SeasonCompany("PRR")
	tc.Execute("Alice sells 2 PRR @100") // 2 player-sold shares in the pool
	if pool := tc.State().GetPoolShares("PRR"); pool != 2 {
		t.Fatalf("PRR pool shares: want 2 player-sold, got %d", pool)
	}
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 6 {
		t.Fatalf("PRR company-held shares: want 6, got %d", held)
	}

	// A default buy targets THE BANK (user ruling 2026-11-29): the pool
	// record is consumed; treasury stock needs an explicit "from PRR".
	tc.Execute("Bob buys 1 PRR @100")
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 6 {
		t.Errorf("company-held PRR shares must be untouched by a bank buy: want 6, got %d", held)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 1 {
		t.Errorf("pool PRR shares after the bank buy: want 1, got %d", pool)
	}
	tc.Execute("Bob buys 1 PRR @100 from PRR") // explicit treasury buy: 6 → 5
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 5 {
		t.Errorf("company-held PRR shares after the treasury buy: want 5, got %d", held)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 1 {
		t.Errorf("pool PRR shares must be untouched by a treasury buy: got %d", pool)
	}

	tc.Execute("next OR")

	// PRR drops for its 1 remaining pool share ($100 → $90, 2 columns per
	// pool share); B&O keeps $100 with all 10 shares sitting in its own
	// treasury.
	tc.Assert().CompanyValue("PRR", 90).CompanyValue("B&O", 100)
}

// TestEndOfSRBankPoolOnlyPlayerSold pins the bucket model: selling is the only
// way a share reaches the bank pool. Issued stock (par, conversion fills) is
// company-held and never appears in POOL.
func TestEndOfSRBankPoolOnlyPlayerSold(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Fatalf("par must not put issued stock in the bank pool, got %d", pool)
	}
	tc.Execute("Alice buys 3 PRR @100 from PRR")
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Fatalf("a company-stock buy must not create pool shares, got %d", pool)
	}
	tc.SeasonCompany("PRR")
	tc.Execute("Alice sells 1 PRR @100")
	if pool := tc.State().GetPoolShares("PRR"); pool != 1 {
		t.Fatalf("the sold share must land in the bank pool, got %d", pool)
	}
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 7 {
		t.Errorf("company-held stock after the sale: want 7, got %d", held)
	}
}

// TestSoldOutRightAtSROTransit verifies the sold-out bump is also an
// end-of-SR rule: it fires at the SR→OR transition, once per stock round.
func TestSoldOutRightAtSROTransit(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 6 PRR @100 from PRR") // 60% player cap → need two holders
	tc.Execute("Bob buys 4 PRR @100 from PRR")   // 100% player-held → sold out

	res := tc.Service().Execute(mustParse(t, "next SR"))
	tc.Assert().CompanyValue("PRR", 100) // `next SR` no longer adjusts
	if strings.Contains(res.Message, "sold out") {
		t.Errorf("next SR must not report a sold-out bump: %q", res.Message)
	}

	res = tc.Service().Execute(mustParse(t, "next OR"))
	tc.Assert().CompanyValue("PRR", 105) // +1 right
	if strings.Contains(res.Message, "sold out") {
		t.Errorf("message must not echo the sold-out bump (footnote only), got %q", res.Message)
	}
	foundBump := false
	for _, effect := range res.Effects {
		if strings.Contains(effect, "PRR sold out → $105") {
			foundBump = true
		}
	}
	if !foundBump {
		t.Errorf("effects must carry the sold-out bump, got %v", res.Effects)
	}
}

// TestUndoAfterSREndRestoresTransit verifies a single undo after the SR→OR
// transition restores prices, counters and the operating queue verbatim.
func TestUndoAfterSREndRestoresTransit(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 50")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 6 PRR @50 from PRR")
	tc.Execute("Bob buys 4 PRR @50 from PRR")
	tc.SeasonCompany("PRR")
	tc.Execute("Alice sells 2 PRR @50")

	before := map[string]int{
		"value":       tc.State().Companies["PRR"].Value,
		"marketPos":   tc.State().Companies["PRR"].MarketPos,
		"sold":        tc.State().GetPoolShares("PRR"),
		"roundNumber": tc.State().RoundNumber,
		"orNumber":    tc.State().ORNumber,
	}
	beforeQueue := append([]string(nil), tc.State().ORQueue...)
	beforeActive := tc.State().ActiveCompany

	tc.Execute("next OR")
	tc.Assert().CompanyValue("PRR", 42).Round(game.RoundOR)
	if got := tc.State().ORQueue; !reflect.DeepEqual(got, []string{"PRR"}) {
		t.Fatalf("ORQueue after the transition = %v, want [PRR]", got)
	}

	undo := tc.Service().Undo()
	if !undo.Success {
		t.Fatalf("undo failed: %s", undo.Message)
	}
	// The context caches the state pointer; Undo swaps it on the service.
	restored := tc.Service().GetState()

	comp := restored.Companies["PRR"]
	if comp.Value != before["value"] || comp.MarketPos != before["marketPos"] {
		t.Errorf("undo price = $%d @%d, want $%d @%d",
			comp.Value, comp.MarketPos, before["value"], before["marketPos"])
	}
	if sold := restored.GetPoolShares("PRR"); sold != before["sold"] {
		t.Errorf("undo sold count = %d, want %d", sold, before["sold"])
	}
	if restored.RoundNumber != before["roundNumber"] || restored.ORNumber != before["orNumber"] {
		t.Errorf("undo counters = %s%d.%d, want %s%d.%d",
			restored.Round, restored.RoundNumber, restored.ORNumber,
			game.RoundSR, before["roundNumber"], before["orNumber"])
	}
	if got := restored.ORQueue; !reflect.DeepEqual(got, beforeQueue) {
		t.Errorf("undo ORQueue = %v, want %v", got, beforeQueue)
	}
	if got := restored.ActiveCompany; got != beforeActive {
		t.Errorf("undo active company = %q, want %q", got, beforeActive)
	}
}
