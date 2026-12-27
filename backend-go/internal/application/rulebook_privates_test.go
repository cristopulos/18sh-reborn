package application_test

import (
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

func float1830Company(t *testing.T, tc *testutil.Context, company, president string) {
	t.Helper()
	tc.Execute(company + " par 100 10 " + president)
	for i := 0; i < 4; i++ {
		tc.Execute(president + " buys 1 " + company + " from " + company)
	}
	if !tc.State().Companies[company].Floated {
		t.Fatalf("%s must float for the test", company)
	}
}

func float1889Company(t *testing.T, tc *testutil.Context, company, president string) {
	t.Helper()
	tc.Execute(company + " par 65 10 " + president)
	for i := 0; i < 3; i++ {
		tc.Execute(president + " buys 1 " + company + " from " + company)
	}
	if !tc.State().Companies[company].Floated {
		t.Fatalf("%s must float for the test", company)
	}
}

// TestRule_1830PrivatePurchase pins 1830 3.1: "The price paid may not be less
// than half or more than twice the face value of the company"; the BO private
// "may not be sold to any corporation" (3.2 effects).
func TestRule_1830PrivatePurchase(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("banksize 12000")
	tc.Execute("player ALICE 2000")
	tc.Execute("player BOB 2000")
	tc.Execute("buy D&H ALICE")         // face 70, revenue 15
	tc.Execute("buy private B&O ALICE") // face 220, revenue 30
	tc.Execute("buy SVN ALICE")         // face 20, revenue 5
	float1830Company(t, tc, "PRR", "BOB")
	prrBefore := tc.State().Companies["PRR"].Cash
	aliceBefore := tc.State().Players["ALICE"].Cash
	certsBefore := tc.State().GetCertCount("ALICE")

	// D&H face 70: half 35, twice 140.
	mustRefuse(t, tc, "PRR buy D&H 34", "must be $35 to $140")
	mustRefuse(t, tc, "PRR buy D&H 141", "must be $35 to $140")
	// The BO private may not be sold to any corporation.
	mustRefuse(t, tc, "PRR buy private B&O 440", "cannot be sold to a corporation")
	mustRefuse(t, tc, "PRR buy private BO 220", "cannot be sold to a corporation")

	mustSucceed(t, tc, "PRR buy D&H 140")
	st := tc.State()
	if got := st.Companies["PRR"].Cash; got != prrBefore-140 {
		t.Errorf("PRR cash after buying D&H: got %d, want %d", got, prrBefore-140)
	}
	if got := st.Players["ALICE"].Cash; got != aliceBefore+140 {
		t.Errorf("Alice cash after selling D&H: got %d, want %d", got, aliceBefore+140)
	}
	if d := st.GetPrivate("D&H"); d.Owner != "PRR" || d.SoldFor != 140 {
		t.Errorf("D&H after sale: owner %q soldFor %d", d.Owner, d.SoldFor)
	}
	if got := st.Players["ALICE"].Income; got != 35 {
		t.Errorf("Alice income after selling D&H (15): got %d, want 35", got)
	}
	if got := st.Companies["PRR"].Income; got != 15 {
		t.Errorf("PRR income after buying D&H: got %d, want 15", got)
	}
	if got := st.GetCertCount("ALICE"); got != certsBefore-1 {
		t.Errorf("Alice certificates after sale: got %d, want %d", got, certsBefore-1)
	}
}

// TestRule_1830OddFaceHalfRoundsUp pins "half" as the exact lower bound:
// face 25 -> minimum integer price 13.
func TestRule_1830OddFaceHalfRoundsUp(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("banksize 12000")
	tc.Execute("player ALICE 2000")
	tc.Execute("player BOB 2000")
	float1830Company(t, tc, "PRR", "BOB")
	tc.State().Privates = append(tc.State().Privates, &game.PrivateCompany{
		Name: "ODD", FaceValue: 25, Owner: "ALICE",
	})

	mustRefuse(t, tc, "PRR buy ODD 12", "must be $13 to $50")
	mustSucceed(t, tc, "PRR buy ODD 13")
	if got := tc.State().GetPrivate("ODD").Owner; got != "PRR" {
		t.Errorf("ODD owner: got %q, want PRR", got)
	}
}

// TestRule_1830ClosePrivateNames pins `close BO` / `close MH` closing only the
// private company while `close B&O` still closes the railroad (3.2).
func TestRule_1830ClosePrivateNames(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player ALICE 2000")
	tc.Execute("player BOB 2000")
	tc.Execute("buy private B&O ALICE")
	tc.Execute("buy M&H ALICE")
	tc.Execute("B&O par 100 10 BOB")

	mustSucceed(t, tc, "close BO")
	st := tc.State()
	if priv := st.GetPrivate("B&O"); priv == nil || !priv.Closed {
		t.Error("close BO must close the BO private company")
	}
	if _, ok := st.Companies["B&O"]; !ok {
		t.Error("close BO must leave the B&O railroad alone")
	}

	mustSucceed(t, tc, "close B&O")
	st = tc.State()
	if _, ok := st.Companies["B&O"]; ok {
		t.Error("close B&O must close the B&O railroad")
	}
	if priv := st.GetPrivate("B&O"); priv == nil {
		t.Error("close B&O must leave the BO private record")
	}

	mustSucceed(t, tc, "close MH")
	if priv := tc.State().GetPrivate("M&H"); priv == nil || !priv.Closed {
		t.Error("close MH must close the Mohawk & Hudson private")
	}
}

// TestRule_1846PrivatePurchase pins 1846 6.91: "a corporation may purchase one
// or more Private Companies from players ... paying for each one at least $1
// and no more than its list price." The Independent Railroads' list prices are
// $60 (MS) and $40 (Big 4); a corporate Mail Contract stays open on closeprivates.
func TestRule_1846PrivatePurchase(t *testing.T) {
	tc := new1846(t, "Alice", "Bob")
	tc.Execute("buy LSL Alice")  // list 40, revenue 15
	tc.Execute("buy MS Alice")   // face 140, list/treasury 60
	tc.Execute("buy BIG4 Alice") // face 100, list/treasury 40
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")
	if !tc.State().Companies["PRR"].Floated {
		t.Fatal("PRR must float")
	}
	prrBefore := tc.State().Companies["PRR"].Cash
	aliceBefore := tc.State().Players["ALICE"].Cash

	mustRefuse(t, tc, "PRR buy LSL 0", "must be $1 to $40")
	mustRefuse(t, tc, "PRR buy LSL 41", "must be $1 to $40")
	// The Independent Railroads are capped at their $60 / $40 list price.
	mustRefuse(t, tc, "PRR buy MS 61", "must be $1 to $60")
	mustRefuse(t, tc, "PRR buy MS 141", "must be $1 to $60")
	mustRefuse(t, tc, "PRR buy BIG4 41", "must be $1 to $40")

	mustSucceed(t, tc, "PRR buy LSL 1")
	st := tc.State()
	if got := st.Companies["PRR"].Cash; got != prrBefore-1 {
		t.Errorf("PRR cash after buying LSL for $1: got %d, want %d", got, prrBefore-1)
	}
	if got := st.Players["ALICE"].Cash; got != aliceBefore+1 {
		t.Errorf("Alice cash after selling LSL: got %d, want %d", got, aliceBefore+1)
	}
	if got := st.Players["ALICE"].Income; got != 0 {
		t.Errorf("Alice income after selling LSL: got %d, want 0", got)
	}
	if got := st.Companies["PRR"].Income; got != 15 {
		t.Errorf("PRR income after buying LSL: got %d, want 15", got)
	}
	mustSucceed(t, tc, "PRR buy MS 60")
	if ms := tc.State().GetPrivate("MS"); ms.Owner != "PRR" || ms.SoldFor != 60 {
		t.Errorf("MS after sale: owner %q soldFor %d, want PRR/60", ms.Owner, ms.SoldFor)
	}
	mustSucceed(t, tc, "PRR buy BIG4 40")
	if big4 := tc.State().GetPrivate("BIG4"); big4.Owner != "PRR" || big4.SoldFor != 40 {
		t.Errorf("BIG4 after sale: owner %q soldFor %d, want PRR/40", big4.Owner, big4.SoldFor)
	}
}

// TestRule_1846MailContractStaysOpenForCorporation pins the exception in the
// 1846 phase III rules: the Mail Contract owned by a corporation is not removed.
func TestRule_1846MailContractStaysOpenForCorporation(t *testing.T) {
	tc := new1846(t, "Alice", "Bob")
	tc.Execute("buy MAIL Alice")
	tc.Execute("PRR par 60")
	tc.Execute("Alice buys 2 PRR @60 from PRR")
	mustSucceed(t, tc, "PRR buy MAIL 80")
	if mail := tc.State().GetPrivate("MAIL"); mail.Owner != "PRR" {
		t.Fatalf("MAIL owner: got %q, want PRR", mail.Owner)
	}
	mustSucceed(t, tc, "closeprivates")
	if tc.State().GetPrivate("MAIL").Closed {
		t.Error("corporate-owned Mail Contract must stay open on closeprivates")
	}
}

// TestRule_1889PrivatePurchaseAndFerry pins 1889 8.8: "the Corporation may
// purchase any number of Private Companies from owning players for mutually
// agreed upon prices from half to double their face value (inclusive)" and the
// UTF rule in 15 (G): once player-owned at phase 5 it may no longer be sold to
// a Corporation; an unowned or corporate-owned UTF closes.
func TestRule_1889PrivatePurchaseAndFerry(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	tc.Execute("player ALICE 2000")
	tc.Execute("player BOB 2000")
	tc.Execute("player CAROL 2000")
	tc.Execute("player DAVE 2000")
	tc.Execute("buy ER ALICE")  // face 40, revenue 10
	tc.Execute("buy UTF ALICE") // face 150, revenue 30
	float1889Company(t, tc, "UR", "ALICE")
	urBefore := tc.State().Companies["UR"].Cash
	aliceBefore := tc.State().Players["ALICE"].Cash

	// ER face 40: half 20, twice 80.
	mustRefuse(t, tc, "UR buy ER 19", "must be ¥20 to ¥80")
	mustRefuse(t, tc, "UR buy ER 81", "must be ¥20 to ¥80")
	mustSucceed(t, tc, "UR buy ER 80")
	st := tc.State()
	if got := st.Companies["UR"].Cash; got != urBefore-80 {
		t.Errorf("UR cash after buying ER: got %d, want %d", got, urBefore-80)
	}
	if got := st.Players["ALICE"].Cash; got != aliceBefore+80 {
		t.Errorf("Alice cash after selling ER: got %d, want %d", got, aliceBefore+80)
	}
	if got := st.Players["ALICE"].Income; got != 30 {
		t.Errorf("Alice income after selling ER (10): got %d, want 30", got)
	}
	if got := st.Companies["UR"].Income; got != 10 {
		t.Errorf("UR income after buying ER: got %d, want 10", got)
	}

	mustSucceed(t, tc, "closeprivates")
	utf := tc.State().GetPrivate("UTF")
	if utf.Closed || utf.Revenue != 50 {
		t.Fatalf("player-owned UTF after closeprivates: closed=%v revenue=%d", utf.Closed, utf.Revenue)
	}
	if got := tc.State().Players["ALICE"].Income; got != 50 {
		t.Errorf("Alice income after ferry rises 30 -> 50: got %d, want 50", got)
	}
	if !tc.State().GetPrivate("ER").Closed {
		t.Error("corporate-owned ER must close at phase 5")
	}
	mustRefuse(t, tc, "UR buy UTF 300", "may no longer be sold to a corporation")
}

func TestRule_1889UTFClosesWhenNotPlayerOwned(t *testing.T) {
	t.Run("corporate-owned", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1889 Shikkoku")
		tc.Execute("player ALICE 2000")
		tc.Execute("player BOB 2000")
		tc.Execute("player CAROL 2000")
		tc.Execute("player DAVE 2000")
		tc.Execute("buy UTF ALICE")
		float1889Company(t, tc, "UR", "ALICE")
		mustSucceed(t, tc, "UR buy UTF 200")
		mustSucceed(t, tc, "closeprivates")
		if !tc.State().GetPrivate("UTF").Closed {
			t.Error("corporate-owned UTF must close")
		}
		if got := tc.State().Companies["UR"].Income; got != 0 {
			t.Errorf("UR income after its UTF closes: got %d, want 0", got)
		}
	})
	t.Run("unowned", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1889 Shikkoku")
		tc.Execute("player ALICE 1000")
		tc.Execute("player BOB 1000")
		tc.Execute("player CAROL 1000")
		tc.Execute("player DAVE 1000")
		tc.Execute("buy ER ALICE") // materialise the roster; UTF stays unowned
		mustSucceed(t, tc, "closeprivates")
		if !tc.State().GetPrivate("UTF").Closed {
			t.Error("unowned UTF must close (exception is only for a player-owned UTF)")
		}
	})
}

// TestRule_1889PurchasesRequireFloatedBuyer pins that the buying company must
// be floated, and that 18USA keeps refusing company purchases.
func TestRule_PrivatePurchaseGuards(t *testing.T) {
	t.Run("1846 unfloated buyer", func(t *testing.T) {
		tc := new1846(t, "Alice", "Bob")
		tc.Execute("buy LSL Alice")
		tc.Execute("PRR par 60")
		res := tc.Service().Execute(mustParse(t, "PRR buy LSL 1"))
		if res.Success {
			t.Fatal("an unfloated company must not buy a private")
		}
	})
	t.Run("18USA refuses", func(t *testing.T) {
		tc := newUSA(t, "A", "B", "C")
		tc.Execute("buy P1 A")
		mustRefuse(t, tc, "PRR buy P1 30", "only available in 1849")
	})
	t.Run("1889 odd face half rounds up", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1889 Shikkoku")
		tc.Execute("player ALICE 2000")
		tc.Execute("player BOB 2000")
		tc.Execute("player CAROL 2000")
		tc.Execute("player DAVE 2000")
		float1889Company(t, tc, "UR", "ALICE")
		tc.State().Privates = append(tc.State().Privates, &game.PrivateCompany{
			Name: "ODD", FaceValue: 25, Owner: "ALICE",
		})
		mustRefuse(t, tc, "UR buy ODD 12", "must be ¥13 to ¥50")
		mustSucceed(t, tc, "UR buy ODD 13")
	})
}

// The 1889 TR private shares its ticker with the TR railroad.
func TestRule_1889BuysPrivateNamedLikeRailroad(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	tc.Execute("player ALICE 2000")
	tc.Execute("player BOB 2000")
	tc.Execute("player CAROL 2000")
	mustSucceed(t, tc, "buy private TR ALICE") // face 20, revenue 5
	float1889Company(t, tc, "UR", "ALICE")
	mustSucceed(t, tc, "UR buy private TR 40")
	if p := tc.State().GetPrivate("TR"); p.Owner != "UR" || p.SoldFor != 40 {
		t.Errorf("TR private: owner %q sold for %d, want UR for 40", p.Owner, p.SoldFor)
	}
	if got := tc.State().Companies["UR"].Income; got != 5 {
		t.Errorf("UR income: got %d, want 5", got)
	}
}
