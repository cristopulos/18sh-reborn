package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// shellSnapshot captures the fields a liquidated shell must not lose when a
// command is rejected. Rejected commands are not snapshotted, so any mutation
// here would be unrecoverable via `undo`.
type shellSnapshot struct {
	status    string
	marketPos int
	value     int
	par       int
	cash      int
	shares    int
	floated   bool
}

func snapshotShell(tc *testutil.Context, company string) shellSnapshot {
	comp := tc.State().Companies[company]
	return shellSnapshot{
		status:    comp.Status,
		marketPos: comp.MarketPos,
		value:     comp.Value,
		par:       comp.Par,
		cash:      comp.Cash,
		shares:    tc.State().GetTotalSharesHeld(company),
		floated:   comp.Floated,
	}
}

func assertShellUntouched(t *testing.T, tc *testutil.Context, company string, want shellSnapshot) {
	t.Helper()
	comp := tc.State().Companies[company]
	if comp.Status != want.status {
		t.Errorf("%s status changed by a rejected command: want %q, got %q", company, want.status, comp.Status)
	}
	if comp.MarketPos != want.marketPos {
		t.Errorf("%s market position changed by a rejected command: want %d, got %d", company, want.marketPos, comp.MarketPos)
	}
	if comp.Value != want.value {
		t.Errorf("%s value changed by a rejected command: want $%d, got $%d", company, want.value, comp.Value)
	}
	if comp.Par != want.par {
		t.Errorf("%s par changed by a rejected command: want $%d, got $%d", company, want.par, comp.Par)
	}
	if comp.Cash != want.cash {
		t.Errorf("%s cash changed by a rejected command: want $%d, got $%d", company, want.cash, comp.Cash)
	}
	if comp.Floated != want.floated {
		t.Errorf("%s floated changed by a rejected command: want %v, got %v", company, want.floated, comp.Floated)
	}
	if got := tc.State().GetTotalSharesHeld(company); got != want.shares {
		t.Errorf("%s shares changed by a rejected command: want %d, got %d", company, want.shares, got)
	}
}

// retireShell turns an existing corporation record into the LIQUIDATED shell
// that `liquidate`/`acquire` leaves behind (resetCorporation's end state).
// Test 2 needs such a shell in a full-capitalization variant, where liquidation
// itself is not available (18USA-only), so the shell is recorded directly — the
// same state surgery other tests use for `Floated`.
func retireShell(tc *testutil.Context, company string) {
	comp := tc.State().Companies[company]
	tc.State().ClearCompanyShares(company)
	tc.State().ClearCompanyShorts(company)
	comp.Status = game.CompanyStatusLiquidated
	comp.Cash = 0
	comp.Loans = 0
	comp.InterestDue = 0
	comp.President = ""
	comp.Secure = false
	comp.Floated = false
	comp.Operated = false
	comp.Income = 0
	comp.LastRevenue = 0
	comp.MarketPos = game.NotOnMarket
	comp.MarketCell = nil
	comp.Par = 0
	comp.Value = 0
	comp.Escrow = 0
}

// TestF18FloatRejectLeavesShellIntact verifies `float <cash>` on a liquidated
// shell is rejected BEFORE the shell is reset: the cash rejection used to run
// after the reset, wiping status/market/value/par on an unsnapshotted command.
func TestF18FloatRejectLeavesShellIntact(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")

	// A real LIQUIDATED shell: unparred, off-market, no shares, $0 cash.
	tc.Execute("PRR par 100")
	tc.Execute("PRR red")
	tc.Execute("PRR liquidate 0")
	tc.Assert().CompanyStatus("PRR", "LIQUIDATED")

	before := snapshotShell(tc, "PRR")

	res := tc.Service().Execute(mustParse(t, "PRR float 100"))
	if res.Success {
		t.Fatalf("PRR float 100 on a liquidated shell must be rejected, got %q", res.Message)
	}
	if !strings.Contains(res.Message, "capitalized from share sales") {
		t.Errorf("cash rejection should keep its message, got %q", res.Message)
	}
	assertShellUntouched(t, tc, "PRR", before)
	tc.Assert().
		CompanyStatus("PRR", "LIQUIDATED").
		CompanyCash("PRR", 0)
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 0 {
		t.Errorf("liquidated shell must keep no shares, got %d", total)
	}
}

// TestF18ParCertCashRejectLeavesShellIntact verifies a par that fails the
// president-certificate cash check on a liquidated shell is rejected BEFORE the
// shell reset. Uses 1830: full capitalization (FloatFull) bills the president
// certificate inside setPar, after the old reset.
func TestF18ParCertCashRejectLeavesShellIntact(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 100") // $180 needed for the 2-share certificate at par $90

	tc.Execute("PRR par 90") // creates the corporation record
	retireShell(tc, "PRR")
	tc.Assert().CompanyStatus("PRR", "LIQUIDATED")

	before := snapshotShell(tc, "PRR")

	res := tc.Service().Execute(mustParse(t, "PRR par 90 Alice"))
	if res.Success {
		t.Fatalf("an unaffordable president certificate must abort the par, got %q", res.Message)
	}
	if !strings.Contains(res.Message, "president certificate") || !strings.Contains(res.Message, "$180") {
		t.Errorf("cert cash rejection should keep its message, got %q", res.Message)
	}
	assertShellUntouched(t, tc, "PRR", before)
	tc.Assert().
		CompanyStatus("PRR", "LIQUIDATED").
		CompanyCash("PRR", 0).
		CompanyValue("PRR", 0)
	if par := tc.State().Companies["PRR"].Par; par != 0 {
		t.Errorf("rejected re-par must leave the shell unparred, got par $%d", par)
	}
	if pos := tc.State().Companies["PRR"].MarketPos; pos != game.NotOnMarket {
		t.Errorf("rejected re-par must leave the shell off-market, got position %d", pos)
	}
}

// TestF18ReFloatLiquidatedShellUnchanged verifies the success path is byte-for-
// byte the pre-fix behavior: a legal re-par + re-float of a liquidated shell
// still clears the terminal state and issues a fresh 10-share IPO.
func TestF18ReFloatLiquidatedShellUnchanged(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("PRR par 100")
	tc.Execute("PRR red")
	tc.Execute("PRR liquidate 0")
	tc.Assert().CompanyStatus("PRR", "LIQUIDATED")

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	tc.Assert().
		CompanyStatus("PRR", "").
		CompanyCash("PRR", 0).
		CompanyShareSize("PRR", 10).
		TotalShares("PRR", 10).
		CompanyShares("PRR", "PRR", 10).
		CompanyValue("PRR", 100)
	if comp := tc.State().Companies["PRR"]; comp.Floated || comp.Par != 100 {
		t.Errorf("re-par must leave the fresh corporation unfloated at par $100, got floated=%v par $%d",
			comp.Floated, comp.Par)
	}
	if escrow := tc.State().Companies["PRR"].Escrow; escrow != 0 {
		t.Errorf("re-float must clear the stale escrow, got $%d", escrow)
	}
}
