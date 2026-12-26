package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/testutil"
)

// Test18USAParSpawnsIPOSharesAndBuyWorks pins the new 18USA par flow: par
// creates the corporation and issues its full share size to the company's own
// treasury, so an IPO buy works immediately.
func Test18USAParSpawnsIPOSharesAndBuyWorks(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("NYC par 100 2")
	nyc := tc.State().Companies["NYC"]
	if nyc == nil {
		t.Fatal("par must create the corporation")
	}
	if nyc.ShareSize != 2 || nyc.Floated || nyc.Par != 100 || nyc.Value != 100 {
		t.Errorf("NYC after par: size=%d floated=%v par=%d value=%d",
			nyc.ShareSize, nyc.Floated, nyc.Par, nyc.Value)
	}
	tc.Assert().
		TotalShares("NYC", 2).
		AvailableShares("NYC", 2).
		CompanyCash("NYC", 0)

	tc.Execute("Bob b 2 NYC @100 from NYC")
	tc.Assert().
		PlayerShares("BOB", "NYC", 2).
		PlayerCash("BOB", 4800).
		CompanyCash("NYC", 200). // capitalized at par × count
		President("NYC", "BOB")
	if !tc.State().Companies["NYC"].Floated {
		t.Error("a 2-share corporation must float on its 1-share president certificate")
	}
}

// Test18USAParDefaultSizeIsTen verifies the backward-compatible default size.
func Test18USAParDefaultSizeIsTen(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("NYC par 100")
	tc.Assert().
		CompanyShareSize("NYC", 10).
		TotalShares("NYC", 10).
		AvailableShares("NYC", 10)
}

// Test18USAParExplicitSizes verifies all three legal corporation sizes.
func Test18USAParExplicitSizes(t *testing.T) {
	tests := []struct {
		company string
		size    int
	}{
		{"NYC", 2},
		{"C&O", 5},
		{"PRR", 10},
	}
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	for _, tt := range tests {
		tc.Execute(tt.company + " par 100 " + itoa(tt.size))
		tc.Assert().
			CompanyShareSize(tt.company, tt.size).
			TotalShares(tt.company, tt.size)
	}
}

// Test18USAParInvalidSizeRejected verifies only 2/5/10 are accepted.
func Test18USAParInvalidSizeRejected(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	res := tc.Service().Execute(mustParse(t, "NYC par 100 7"))
	if res.Success {
		t.Fatal("share size 7 must be rejected")
	}
	if !strings.Contains(res.Message, "2, 5 or 10") {
		t.Errorf("size error should list the legal sizes, got %q", res.Message)
	}
	tc.Assert().CompanyNotExists("NYC")
}

// Test18USAParReParPreserved verifies re-par keeps its current behavior and
// does not change the issued share size.
func Test18USAParReParPreserved(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("NYC par 100 5")
	tc.Execute("NYC par 120") // re-par: allowed; 120 is a legal par (safe cell)
	tc.Assert().
		CompanyValue("NYC", 120).
		CompanyShareSize("NYC", 5).
		TotalShares("NYC", 5)
	if par := tc.State().Companies["NYC"].Par; par != 120 {
		t.Errorf("re-par: want par 120, got %d", par)
	}
}

// Test18USAFloatAliasAfterPar verifies `float 0 [size]` remains legal after par
// and may only resize unsold shares.
func Test18USAFloatAliasAfterPar(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("NYC par 100") // default 10
	tc.Execute("NYC float 0 5")
	tc.Assert().
		CompanyShareSize("NYC", 5).
		TotalShares("NYC", 5).
		AvailableShares("NYC", 5)

	tc.Execute("NYC float 0 10") // same alias can grow unsold shares
	tc.Assert().
		CompanyShareSize("NYC", 10).
		TotalShares("NYC", 10)

	tc.Execute("Bob buys 1 NYC @100 from NYC") // shares are now sold
	res := tc.Service().Execute(mustParse(t, "NYC float 0 2"))
	if res.Success {
		t.Fatal("float alias must not resize shares after a sale")
	}
	if !strings.Contains(res.Message, "already been sold") {
		t.Errorf("sold-shares rejection should be explicit, got %q", res.Message)
	}
	tc.Assert().
		CompanyShareSize("NYC", 10).
		PlayerShares("BOB", "NYC", 1)
}

// Test18USAFloatCashStillRejected verifies the improved cash rejection is
// unchanged by the par flow.
func Test18USAFloatCashStillRejected(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("NYC par 100")
	res := tc.Service().Execute(mustParse(t, "NYC float 240"))
	if res.Success {
		t.Fatal("market float must still reject creation cash")
	}
	if !strings.Contains(res.Message, "use: NYC float 0 <size>") {
		t.Errorf("cash rejection should carry the actionable form, got %q", res.Message)
	}
}

// TestTrackerParUnchanged verifies tracker variants still create via float and
// reject par.
func TestTrackerParUnchanged(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18Mex")
	tc.Execute("player Alice 1000")

	tc.Execute("PRR float 420 10")
	tc.Assert().CompanyCash("PRR", 420)
	if tc.ExecuteSilent("PRR par 100") {
		t.Error("tracker variants must still reject par")
	}

	// 1830 par keeps its pre-float state (shares company-held, not floated)
	// and rejects non-10-share sizes.
	tc2 := testutil.NewContext(t)
	tc2.Execute("variant 1830")
	tc2.Execute("player Alice 3000")
	if tc2.ExecuteSilent("PRR par 90 5") {
		t.Error("1830 must reject a 5-share corporation")
	}
	tc2.Execute("PRR par 90")
	if comp := tc2.State().Companies["PRR"]; comp.Floated {
		t.Error("1830 must keep its pre-float state after par")
	}
}

// Test18USAParCertCountTwoShares verifies a 2-share corporation's certificate
// counting and roster lock at par creation.
func Test18USAParCertCountTwoShares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("NYC par 100 2")
	tc.Assert().PlayerCount(2) // par locks the roster like float did
	tc.Execute("Bob buys 2 NYC @100 from NYC")
	tc.Assert().
		CertCount("BOB", 1).
		President("NYC", "BOB")
}

// itoa avoids importing strconv for the table-driven size test.
func itoa(n int) string {
	if n == 10 {
		return "10"
	}
	return string(rune('0' + n))
}

// Test1830ParBuysPresidentCertAndFloatsAt60 verifies the full-capitalization
// flow: par issues escrow shares, the named president buys the 2-share
// certificate at par, and the 60% buy releases 10×par into the treasury.
func Test1830ParBuysPresidentCertAndFloatsAt60(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")

	tc.Execute("PRR par 90 Alice")
	tc.Assert().
		PlayerShares("ALICE", "PRR", 2).
		PlayerCash("ALICE", 3000-2*90).
		President("PRR", "ALICE").
		CompanyCash("PRR", 0)
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 8 {
		t.Errorf("after the president cert: want 8 company-held IPO shares, got %d", held)
	}
	if escrow := tc.State().Companies["PRR"].Escrow; escrow != 2*90 {
		t.Errorf("president cert escrow: want $%d, got $%d", 2*90, escrow)
	}
	if tc.State().Companies["PRR"].Floated {
		t.Fatal("1830 must not float on the president certificate alone")
	}

	tc.Execute("Bob buys 2 PRR @90 from PRR") // 40% held
	if tc.State().Companies["PRR"].Floated {
		t.Fatal("1830 must not float below 60%")
	}

	tc.Execute("Alice buys 2 PRR @90 from PRR") // 60% held → float
	comp := tc.State().Companies["PRR"]
	if !comp.Floated {
		t.Fatal("1830 must float at 60%")
	}
	if comp.Cash != 10*90 || comp.Escrow != 0 {
		t.Errorf("full capitalization: want treasury $%d escrow $0, got $%d/$%d", 10*90, comp.Cash, comp.Escrow)
	}
	tc.Assert().
		PlayerShares("ALICE", "PRR", 4).
		PlayerCash("ALICE", 3000-4*90).
		PlayerCash("BOB", 3000-2*90)
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 4 {
		t.Errorf("after the float: want 4 company-held IPO shares, got %d", held)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Errorf("after the float: bank pool must be empty, got %d", pool)
	}
}

// Test1889ParBuysPresidentCertAndFloatsAt50 verifies the same flow with 1889's
// 50% float and ¥2×par president certificate.
func Test1889ParBuysPresidentCertAndFloatsAt50(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	tc.Execute("player Alice 3000")
	tc.Execute("player Bob 3000")
	tc.Execute("player Carol 3000")

	tc.Execute("PRR par 80 Alice")
	tc.Assert().
		PlayerShares("ALICE", "PRR", 2).
		PlayerCash("ALICE", 3000-2*80).
		President("PRR", "ALICE")
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 8 {
		t.Errorf("after the president cert: want 8 company-held IPO shares, got %d", held)
	}
	if escrow := tc.State().Companies["PRR"].Escrow; escrow != 2*80 {
		t.Errorf("president cert escrow: want ¥%d, got ¥%d", 2*80, escrow)
	}

	tc.Execute("Bob buys 2 PRR @80 from PRR") // 40%
	if tc.State().Companies["PRR"].Floated {
		t.Fatal("1889 must not float below 50%")
	}
	tc.Execute("Alice buys 1 PRR @80 from PRR") // 50% → float
	comp := tc.State().Companies["PRR"]
	if !comp.Floated {
		t.Fatal("1889 must float at 50%")
	}
	if comp.Cash != 10*80 || comp.Escrow != 0 {
		t.Errorf("full capitalization: want treasury ¥%d escrow ¥0, got ¥%d/¥%d", 10*80, comp.Cash, comp.Escrow)
	}
	tc.Assert().
		PlayerShares("ALICE", "PRR", 3).
		PlayerCash("ALICE", 3000-3*80).
		PlayerCash("BOB", 3000-2*80)
}

// Test18USAParFloatsOnPresidentCert verifies the 10-share 18USA flow: par
// issues the shares to the company unfloated, and the president-certificate
// size (2 shares) floats the corporation immediately.
func Test18USAParFloatsOnPresidentCert(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("NYC par 100")
	tc.Assert().
		TotalShares("NYC", 10).
		CompanyCash("NYC", 0)
	if tc.State().Companies["NYC"].Floated {
		t.Fatal("18USA must not float at par")
	}

	tc.Execute("Alice buys 1 NYC @100 from NYC") // below the cert size → seat stays vacant
	tc.Assert().
		PlayerShares("ALICE", "NYC", 1).
		PlayerCash("ALICE", 5000-100).
		CompanyCash("NYC", 100).
		President("NYC", "")
	if tc.State().Companies["NYC"].Floated {
		t.Fatal("a 1-share presidential holding must not float a 10-share corporation")
	}

	tc.Execute("Bob buys 1 NYC @100 from NYC") // non-president, no float
	if tc.State().Companies["NYC"].Floated {
		t.Fatal("a non-president purchase below the cert size must not float")
	}

	tc.Execute("Alice buys 1 NYC @100 from NYC") // president reaches the 2-share cert
	if !tc.State().Companies["NYC"].Floated {
		t.Fatal("18USA must float when the president reaches the 2-share certificate")
	}
	tc.Assert().
		PlayerShares("ALICE", "NYC", 2).
		PlayerCash("ALICE", 5000-2*100).
		PlayerCash("BOB", 5000-100).
		CompanyCash("NYC", 3*100-150) // incremental: only the shares sold, less station tokens
	if held := tc.State().GetSharesHeld("NYC", "NYC"); held != 7 {
		t.Errorf("after the float: want 7 company-held shares, got %d", held)
	}
	if pool := tc.State().GetPoolShares("NYC"); pool != 0 {
		t.Errorf("18USA floats do not move unsold stock to the bank pool, got %d", pool)
	}
}

// Test18USAParFiveShareFloatsOnCert verifies the 5-share corporation floats on
// its 2-share president certificate.
func Test18USAParFiveShareFloatsOnCert(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("C&O par 100 5")
	tc.Execute("Alice buys 1 C&O @100 from C&O") // president, 1 < cert size
	if tc.State().Companies["C&O"].Floated {
		t.Fatal("5-share corporation must not float on a 1-share presidential holding")
	}
	tc.Execute("Bob buys 1 C&O @100 from C&O") // non-president, no float
	if tc.State().Companies["C&O"].Floated {
		t.Fatal("non-president holding must not float")
	}
	tc.Execute("Alice buys 1 C&O @100 from C&O") // president cert reached
	if !tc.State().Companies["C&O"].Floated {
		t.Fatal("5-share corporation must float at the 2-share president certificate")
	}
	tc.Assert().
		CompanyCash("C&O", 3*100-50).
		PlayerShares("ALICE", "C&O", 2).
		PlayerShares("BOB", "C&O", 1)
}

// Test18USATwoShareFloatsOnFirstCert: a 2-share corporation is sold as one 100%
// president certificate (§7.2) and floats on it.
func Test18USATwoShareFloatsOnFirstCert(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("PRR par 100 2")
	if tc.ExecuteSilent("Bob buys 1 PRR @100 from PRR") {
		t.Error("the 100% president certificate cannot be split")
	}
	tc.Execute("Bob buys 2 PRR @100 from PRR")
	if !tc.State().Companies["PRR"].Floated {
		t.Fatal("a 2-share corporation must float on its president certificate")
	}
	tc.Assert().
		PlayerShares("BOB", "PRR", 2).
		PlayerCash("BOB", 5000-200).
		CompanyCash("PRR", 200).
		President("PRR", "BOB")
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 0 {
		t.Errorf("after the float: want no company-held share, got %d", held)
	}
}

// Test18USAParDesignatedPresidentWaitsForCert verifies a par-designated
// president does not float until their holding reaches the certificate size.
func Test18USAParDesignatedPresidentWaitsForCert(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Carol 5000")

	tc.Execute("NYC par 100 Carol")
	if tc.State().Companies["NYC"].Floated {
		t.Fatal("par-designated president with no shares must not float")
	}
	tc.Execute("Carol buys 1 NYC @100 from NYC")
	if tc.State().Companies["NYC"].Floated {
		t.Fatal("1 share is below the 2-share certificate")
	}
	tc.Execute("Carol buys 1 NYC @100 from NYC")
	if !tc.State().Companies["NYC"].Floated {
		t.Fatal("the designated president must float on reaching the certificate")
	}
	tc.Assert().
		President("NYC", "CAROL").
		PlayerShares("CAROL", "NYC", 2).
		CompanyCash("NYC", 2*100-150)
}

// Test1830ParPresidentCertCashRequired verifies a failed president-certificate
// purchase aborts the par without leaving a corporation behind.
func Test1830ParPresidentCertCashRequired(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 100")
	tc.Execute("player Bob 3000")

	if tc.ExecuteSilent("PRR par 90 Alice") {
		t.Fatal("par must fail when the president cannot buy the certificate")
	}
	tc.Assert().
		CompanyNotExists("PRR").
		PlayerCash("ALICE", 100)
}
