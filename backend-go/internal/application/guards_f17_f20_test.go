package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// ---------------------------------------------------------------------------
// F17 — short-selling guards per the printed 18USA rulebook (§11.2)
// ---------------------------------------------------------------------------

// TestShortRejectedOnLiquidationAndAcquisitionCells covers the missing F17
// guard: a company in liquidation (0l / RED) or on an acquisition cell (0a)
// cannot be shorted.
func TestShortRejectedOnLiquidationAndAcquisitionCells(t *testing.T) {
	t.Run("RED / 0l company cannot be shorted", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 18USA")
		tc.Execute("banksize 500000")
		tc.Execute("player Alice 1000")
		tc.Execute("PRR par 100")
		tc.Execute("PRR float 0 10")
		tc.Execute("PRR revenue 10 keep") // operated — every other short guard passes
		tc.Execute("PRR red")             // manual liquidation marker (0l pending)

		res := tc.Service().Execute(mustParse(t, "Alice short 1 PRR @100"))
		if res.Success {
			t.Fatal("a RED company must not be shortable")
		}
		if !strings.Contains(res.Message, "PRR is in liquidation or acquisition") {
			t.Errorf("unexpected message: %q", res.Message)
		}
		tc.Assert().PlayerShorts("ALICE", "PRR", 0)
		if cash := tc.State().Players["ALICE"].Cash; cash != 1000 {
			t.Errorf("a rejected short must not pay proceeds, got $%d", cash)
		}
	})

	t.Run("acquisition-cell company cannot be shorted", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 18USA")
		tc.Execute("banksize 500000")
		tc.Execute("player Alice 1000")
		tc.Execute("PRR par 50") // index 8
		tc.Execute("PRR float 0 5")
		tc.Execute("PRR revenue 10 keep")
		tc.Execute("PRR loan 3") // −6 columns → index 2 (0a acquisition cell)

		comp := tc.State().Companies["PRR"]
		zones := game.ProfileFor("18USA").Ops().Zones(comp.MarketPos)
		if !zones.Acquisition || zones.Close || comp.MarketPos > 3 {
			t.Fatalf("setup: PRR should sit on a 0a cell (index 1–3), got %d (%+v)", comp.MarketPos, zones)
		}

		res := tc.Service().Execute(mustParse(t, "Alice short 1 PRR @100"))
		if res.Success {
			t.Fatal("an acquisition-cell company must not be shortable")
		}
		if !strings.Contains(res.Message, "PRR is in liquidation or acquisition") {
			t.Errorf("unexpected message: %q", res.Message)
		}
		tc.Assert().PlayerShorts("ALICE", "PRR", 0)
	})
}

// TestShortCapEqualsShareSize pins the manual's company-wide cap: five shorts
// for a 5-share company (not the engine's one-less bound) and no per-SR limit.
func TestShortCapEqualsShareSize(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 2000")
	tc.Execute("player Bob 2000")
	tc.Execute("player Charlie 2000")
	tc.Execute("player Dave 2000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 5")
	tc.Execute("PRR revenue 10 keep")
	tc.Execute("next SR")

	// 18USA §11.2: "no more than five … shares may be sold short" for a
	// 5-share company.
	tc.Execute("Alice short 1 PRR @100")
	tc.Execute("Alice short 1 PRR @100") // same SR, same player: no once-per-SR limit
	tc.Execute("Bob short 2 PRR @100")
	tc.Execute("Charlie short 1 PRR @100")
	tc.Assert().
		PlayerShorts("ALICE", "PRR", 2).
		TotalShorts("PRR", 5)

	res := tc.Service().Execute(mustParse(t, "Dave short 1 PRR @100"))
	if res.Success {
		t.Fatal("the sixth short must be rejected — the cap is the share size")
	}
	if !strings.Contains(res.Message, "max 5 for a 5-share company") {
		t.Errorf("unexpected cap message: %q", res.Message)
	}
	tc.Assert().TotalShorts("PRR", 5)
}

// TestShortBlocksPurchaseUntilNextSR covers the manual's consequence rule: a
// short sale counts as a sale, so the shorter may not buy the company back —
// covering included — for the rest of the stock round.
func TestShortBlocksPurchaseUntilNextSR(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("player Carol 1000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR revenue 10 keep")
	tc.Execute("next SR")

	tc.Execute("Carol short 1 PRR @100")
	tc.Assert().PlayerShorts("CAROL", "PRR", 1)
	cashAfterShort := tc.State().Players["CAROL"].Cash

	// A same-SR purchase is a cover (covered = 1, longCount = 0) — it must be
	// rejected by the short marker, not silently processed.
	res := tc.Service().Execute(mustParse(t, "Carol buys 1 PRR @100 from PRR"))
	if res.Success {
		t.Fatal("a player who shorted this SR must not be able to buy/cover back")
	}
	if !strings.Contains(res.Message, "CAROL shorted PRR this stock round — no purchase of it until the next stock round") {
		t.Errorf("unexpected message: %q", res.Message)
	}
	tc.Assert().
		PlayerShorts("CAROL", "PRR", 1).
		PlayerCash("CAROL", cashAfterShort)

	// The next stock round clears the marker: the same purchase now succeeds
	// (and, as before, covers the open short).
	tc.Execute("next SR")
	buyResult(t, "Carol buys 1 PRR @100 from PRR", tc)
	tc.Assert().PlayerShorts("CAROL", "PRR", 0)
}

// ---------------------------------------------------------------------------
// F20 — shares on a liquidation/acquisition cell cannot be sold
// ---------------------------------------------------------------------------

// TestSellRejectedOnLiquidationCell covers the sale prohibition: a company on
// 0l (RED) cannot be sold, while a healthy company still can.
func TestSellRejectedOnLiquidationCell(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 1000")

	// Healthy company: still sellable.
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 5")
	tc.Execute("Alice buys 1 B&O @100 from B&O")
	tc.SeasonCompany("B&O")
	tc.Execute("Alice sells 1 B&O @100")
	tc.Assert().PlayerShares("ALICE", "B&O", 0)

	// Company marked RED (0l pending): its shares cannot be sold.
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("PRR red")

	res := tc.Service().Execute(mustParse(t, "Alice sells 1 PRR @100"))
	if res.Success {
		t.Fatal("shares of a RED/0l company must not be sellable")
	}
	if !strings.Contains(res.Message, "PRR is on a liquidation/acquisition cell — its shares cannot be sold") {
		t.Errorf("unexpected message: %q", res.Message)
	}
	tc.Assert().
		PlayerShares("ALICE", "PRR", 1).
		PlayerCash("ALICE", 900) // 1000 − 100 (B&O buy) + 100 (B&O sale) − 100 (PRR buy)

	// The organic 0l position (token on index 0, RED derived) is equally
	// unsellable.
	comp := tc.State().Companies["PRR"]
	comp.MarketPos = 0
	comp.Status = game.CompanyStatusRed
	if tc.ExecuteSilent("Alice sells 1 PRR @100") {
		t.Error("a company on the 0l token must not be sellable")
	}
}

// ---------------------------------------------------------------------------
// F20 — the forced-sale cascade (interest failure / bankruptcy) skips
// unsellable holdings instead of crediting cash for them
// ---------------------------------------------------------------------------

// TestBankruptcySkipsUnsellableHoldings models TestLiquidationForcedSaleCascade
// with the liquid asset marked RED (stale $100 price, unsellable holdings): the
// cascade must not sell them, so the president goes straight to bankruptcy.
func TestBankruptcySkipsUnsellableHoldings(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 410")
	tc.Execute("player Bob 5000")
	tc.Execute("player Carol 5000")

	// Alice's only holding: two 5-share B&O certificates at $100, marked RED.
	tc.Execute("B&O par 100 Alice")
	tc.Execute("B&O float 0 5")
	tc.Execute("Alice buys 2 B&O @100 from B&O") // Alice: $210 left
	tc.Execute("Bob buys 2 B&O @100 from B&O")
	tc.Execute("B&O red")

	// `red` moves the token to the liquidation space and zeros the price, so
	// the cascade must skip the unsellable holding.
	if comp := tc.State().Companies["B&O"]; comp.Value != 0 || comp.MarketPos != 0 || comp.Status != game.CompanyStatusRed {
		t.Fatalf("setup: want B&O RED at $0 on 0l, got value $%d pos %d status %q", comp.Value, comp.MarketPos, comp.Status)
	}

	// PRR: 2 shares, 2 loans, no cash. Interest $10 takes Alice to $0, then the
	// $200 liquidation deficit exceeds her cash — the old cascade covered it by
	// selling the two B&O shares.
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 2")
	tc.Execute("Alice buys 2 PRR @100 from PRR") // Alice: $10 left
	tc.Execute("PRR loan 2")
	tc.Execute("PRR cash -400")
	tc.Execute("next OR")
	tc.Execute("PRR interest")

	tc.Execute("PRR liquidate 0")

	if !tc.State().Players["ALICE"].Bankrupt {
		t.Fatal("ALICE must go bankrupt: her only stock sits on a liquidation cell")
	}
	tc.Assert().PlayerCash("ALICE", 0)
	tc.Assert().PlayerShares("ALICE", "B&O", 0) // written off to the pool
	if tc.State().GameOver {
		t.Error("the game must continue while two solvent players remain")
	}
}
