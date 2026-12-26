package application_test

// Private-closing convenience command: closes every open private (honouring the
// profile's never-closes and corporate-owner exceptions) and the income path
// pays nothing for a closed private — for players and companies alike.

import (
	"testing"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

func closePrivates(t *testing.T, tc *testutil.Context) *game.Result {
	t.Helper()
	return tc.Service().Execute(&game.Command{
		Type:   game.CmdClosePrivates,
		Params: map[string]interface{}{},
	})
}

// TestClosePrivatesZeroesPlayerIncome pins the exact cash: an open private pays
// its revenue each OR, a closed one pays nothing.
func TestClosePrivatesZeroesPlayerIncome(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("buy SVN Alice")  // face 20, revenue 5
	tc.Execute("buy C&SL Alice") // face 40, revenue 10
	tc.Assert().
		PlayerCash("ALICE", 940).
		PlayerIncome("ALICE", 15).
		PrivateOwner("SVN", "ALICE").
		PrivateOwner("C&SL", "ALICE")

	// Open privates pay: 5 + 10 on the SR→OR transition.
	tc.Execute("next OR")
	tc.Assert().PlayerCash("ALICE", 955)

	res := closePrivates(t, tc)
	if !res.Success {
		t.Fatalf("closeprivates failed: %s", res.Message)
	}
	if want := "Closed 6 privates — no longer paying income"; res.Message != want {
		t.Errorf("closeprivates message: want %q, got %q", want, res.Message)
	}

	// Closed privates pay nothing: their revenue leaves the income once at
	// closing, so the next OR leaves ALICE at 955 and income is 0.
	tc.Execute("next OR")
	tc.Assert().
		PlayerCash("ALICE", 955).
		PlayerIncome("ALICE", 0)
}

// TestClosePrivatesUndoRestoresIncome verifies undo reopens the privates so
// their income is paid again.
func TestClosePrivatesUndoRestoresIncome(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("buy SVN Alice")
	tc.Execute("buy C&SL Alice")
	tc.Execute("next OR")
	tc.Assert().PlayerCash("ALICE", 955)

	closePrivates(t, tc)
	tc.Execute("undo")

	for _, private := range tc.State().Privates {
		if private.Closed {
			t.Errorf("%s stayed closed after undo", private.Name)
		}
		if private.IncomeRemoved {
			t.Errorf("%s kept IncomeRemoved after undo", private.Name)
		}
	}
	tc.Execute("next OR")
	tc.Assert().PlayerCash("ALICE", 970) // 5 + 10 paid again
}

// TestLegacyClosedPrivateStillSubtractedFromIncome covers old saves: a private
// closed before IncomeRemoved existed still has its revenue subtracted by
// payIncome.
func TestLegacyClosedPrivateStillSubtractedFromIncome(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("buy SVN Alice") // face 20, revenue 5: Alice 980, income 5
	tc.State().Players["ALICE"].Income = 10
	// Simulate a legacy save: closed without the IncomeRemoved flag.
	tc.State().GetPrivate("SVN").Closed = true

	tc.Execute("next OR")
	tc.Assert().PlayerCash("ALICE", 985) // 10 - 5 legacy subtraction
}

// TestClosePrivateClampsIncomeAtZero verifies closing never drives income below 0.
func TestClosePrivateClampsIncomeAtZero(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("buy SVN Alice")
	tc.Execute("Alice income 0")

	closePrivates(t, tc)
	tc.Assert().PlayerIncome("ALICE", 0)
	if !tc.State().GetPrivate("SVN").IncomeRemoved {
		t.Error("new close must mark IncomeRemoved")
	}
}

// TestClosePrivatesZeroesCompanyIncome covers the company branch: a
// corporation that owns a private loses that revenue once it closes.
func TestClosePrivatesZeroesCompanyIncome(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1846")
	tc.Execute("player Alice 1000")
	tc.Execute("buy C&WI Alice") // face 60, revenue 10 — materialises the 1846 roster

	// Hand C&WI to a corporation: it now collects the private's revenue.
	tc.State().Players["ALICE"].Income = 0
	tc.State().Companies["PRR"] = entity.NewCompany("PRR", 0, 10)
	tc.State().Companies["PRR"].Income = 10
	tc.State().GetPrivate("C&WI").Owner = "PRR"

	tc.Execute("next OR")
	tc.Assert().CompanyCash("PRR", 10)

	closePrivates(t, tc)
	if closed := tc.State().GetPrivate("C&WI").Closed; !closed {
		t.Fatal("C&WI must close")
	}

	tc.Execute("next OR")
	tc.Assert().CompanyCash("PRR", 10) // no private income this OR
}

// TestClosePrivatesKeepsCorporateMail verifies the 1846 Mail Contract stays
// open while a corporation owns it, and closes once a player owns it.
func TestClosePrivatesKeepsCorporateMail(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1846")
	tc.Execute("player Alice 1000")
	tc.Execute("buy C&WI Alice") // materialise the roster

	tc.State().Companies["PRR"] = entity.NewCompany("PRR", 0, 10)
	tc.State().GetPrivate("MAIL").Owner = "PRR"

	closePrivates(t, tc)
	if tc.State().GetPrivate("MAIL").Closed {
		t.Fatal("MAIL must stay open while a corporation owns it")
	}

	// A player-owned Mail Contract has no exemption.
	tc.State().GetPrivate("MAIL").Owner = "ALICE"
	res := closePrivates(t, tc)
	if !res.Success {
		t.Fatalf("closeprivates failed: %s", res.Message)
	}
	if want := "Closed 1 private — no longer paying income"; res.Message != want {
		t.Errorf("closeprivates message: want %q, got %q", want, res.Message)
	}
	if !tc.State().GetPrivate("MAIL").Closed {
		t.Error("player-owned MAIL must close")
	}
}

// TestClosePrivatesIdempotent verifies a second run reports nothing left.
func TestClosePrivatesIdempotent(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("buy SVN Alice")

	closePrivates(t, tc)
	res := closePrivates(t, tc)
	if !res.Success {
		t.Fatalf("idempotent closeprivates must succeed, got %s", res.Message)
	}
	if res.Message != "All privates already closed" {
		t.Errorf("idempotent message: want %q, got %q", "All privates already closed", res.Message)
	}
	if res.StateChanged {
		t.Error("an idempotent closeprivates must not change state (no undo entry)")
	}
}
