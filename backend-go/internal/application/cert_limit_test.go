package application_test

import (
	"os"
	"path/filepath"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/testutil"
)

// TestCertCountIncludesPresidentCertCover verifies the 18USA certificate
// counting rules: shares count as certs, except a 10-share president cert
// (2 shares) which is a single certificate; privates count 1; shorts count 0.
func TestCertCountIncludesPresidentCertCover(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	// Alice is the first IPO buyer → president; 2 shares form the pres cert.
	tc.Execute("Alice buys 2 PRR @100 from PRR")
	tc.Assert().CertCount("ALICE", 1)

	// Third share is a plain 10% cert → 2 certs.
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Assert().CertCount("ALICE", 2)

	// A non-president buyer pays 1 cert per share.
	tc.Execute("Bob buys 2 PRR @100 from PRR")
	tc.Assert().CertCount("BOB", 2)

	// Shorts are exempt from the cert limit: they add zero certificates.
	tc.Execute("PRR revenue 0 keep") // operated
	tc.SeasonCompany("PRR")
	tc.Execute("Bob sells 2 PRR @100")
	tc.Execute("Bob short 2 PRR @100")
	tc.Assert().
		CertCount("BOB", 0).
		PlayerShorts("BOB", "PRR", 2)

	// Privates are exempt from the 18USA certificate limit (1817's
	// CERT_LIMIT_INCLUDES_PRIVATES = false): buying one changes nothing.
	tc.Execute("buy") // cheapest private (P1) at face value
	tc.Assert().CertCount("ALICE", 2)
}

// TestCertLimitEnforcedOnBuys verifies the 18USA cert-limit table is enforced
// on bank/treasury buys with a message carrying current count and limit.
func TestCertLimitEnforcedOnBuys(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 200000")
	tc.Execute("player Alice 90000")
	tc.Execute("player Bob 1000")
	tc.Execute("player Carol 1000")
	tc.Execute("player Dave 1000")

	// 4 players → cert limit 16.
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Assert().PlayerCount(4).CertLimit(16)

	// 5 corporations × 4 shares = 5 president certs of 2 + 10 plain certs = 15.
	for _, co := range []string{"B&O", "C&O", "DRG", "GN", "IC"} {
		tc.Execute(co + " par 100")
		tc.Execute(co + " float 0 10")
		tc.Execute("Alice buys 4 " + co + " @100 from " + co)
	}
	tc.Assert().CertCount("ALICE", 15)

	// 16th cert fits…
	tc.Execute("KCS par 100")
	tc.Execute("Alice buys 1 KCS @100 from KCS")
	tc.Assert().CertCount("ALICE", 16)

	// …and the 17th is rejected with the count and limit in the message.
	tc.Execute("MILW par 100")
	ok := tc.ExecuteSilent("Alice buys 1 MILW @100 from MILW")
	if ok {
		t.Fatal("buy beyond the cert limit must fail")
	}
	res := tc.Service().Execute(mustParse(t, "Alice buys 1 MILW @100 from MILW"))
	if res.Success {
		t.Fatal("expected cert-limit failure")
	}
	if !contains(res.Message, "17") || !contains(res.Message, "limit 16") {
		t.Errorf("error message should carry count and limit, got %q", res.Message)
	}

	// Limit is per player: Bob is unaffected.
	tc.Execute("Bob buys 1 MILW @100 from MILW")
	tc.Assert().CertCount("BOB", 1)
}

// TestPlayerCountLocksAtGameStart verifies the roster freezes once trading
// starts and the cert limit is derived from the frozen count.
func TestPlayerCountLocksAtGameStart(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 2000")
	tc.Execute("player Bob 2000")
	tc.Execute("player Carol 2000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10") // locks here (3 players → 21)
	tc.Assert().PlayerCount(3).CertLimit(21)

	if tc.ExecuteSilent("player Dave 2000") {
		t.Fatal("adding a player after the lock must fail")
	}
	tc.Assert().PlayerNotExists("DAVE")

	// Before the lock the count tracks the roster.
	tc2 := testutil.NewContext(t)
	tc2.Execute("variant 18USA")
	tc2.Execute("player Alice 2000")
	tc2.Execute("player Bob 2000")
	tc2.Assert().PlayerCount(0).CertLimit(0)
	tc2.Execute("next SR") // locks at 2 → 32
	tc2.Assert().PlayerCount(2).CertLimit(32)
}

// TestLegacySaveWithoutPlayerCountUnenforced verifies a pre-E1 save loads with
// no cert limit and no roster lock.
func TestLegacySaveWithoutPlayerCountUnenforced(t *testing.T) {
	dir := t.TempDir()
	legacy := `{
  "gameName": "legacy",
  "gameVariant": "18USA",
  "players": {
    "ALICE": {"name": "ALICE", "cash": 5000},
    "BOB":   {"name": "BOB", "cash": 5000}
  },
  "companies": {
    "PRR": {"name": "PRR", "cash": 0, "value": 100, "shareSize": 10, "marketPos": 21, "par": 100, "floated": true}
  },
  "shares": [
    {"owner": "PRR", "company": "PRR", "count": 10}
  ],
  "bankSize": 12000
}`
	if err := os.WriteFile(filepath.Join(dir, "legacy.json"), []byte(legacy), 0644); err != nil {
		t.Fatalf("write legacy save: %v", err)
	}

	svc, err := application.LoadGame("legacy", persistence.NewRepository(dir))
	if err != nil {
		t.Fatalf("load legacy save: %v", err)
	}
	st := svc.GetState()
	if st.PlayerCount != 0 || st.CertLimit != 0 {
		t.Fatalf("legacy save must stay unlocked: playerCount=%d certLimit=%d", st.PlayerCount, st.CertLimit)
	}

	// The roster is still open before the save resumes play.
	if r := svc.Execute(mustParse(t, "player Carol 5000")); !r.Success {
		t.Fatalf("legacy save must allow later joins before trading resumes: %s", r.Message)
	}

	// No cert-limit enforcement at load time: the 60% ownership cap is the
	// only bound, so 6 of 10 shares are legal (5 certificates with the
	// president-certificate cover).
	r := svc.Execute(mustParse(t, "ALICE buys 6 PRR @100 from PRR"))
	if !r.Success {
		t.Fatalf("legacy save must not enforce cert limits: %s", r.Message)
	}
	if got := st.GetCertCount("ALICE"); got != 5 { // president cert covers 2 shares
		t.Errorf("expected 5 certs after 6 shares as president, got %d", got)
	}
}

// TestCertLimitCountsFirstPresidencyPurchase (R2-G2) verifies the president
// certificate's cert-limit cover is applied when the purchase itself forms the
// presidency (the seat is still vacant, so `President == buyer` is not yet
// true). A legal purchase at the limit boundary must not be falsely rejected.
func TestCertLimitCountsFirstPresidencyPurchase(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 200000")
	tc.Execute("player Alice 90000")
	tc.Execute("player Bob 1000")
	tc.Execute("player Carol 1000")
	tc.Execute("player Dave 1000")

	// 4 players → cert limit 16.
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	// 5 corporations × 4 shares = 5 president certs (2 shares each) + 10 plain
	// certs = 15 certificates.
	for _, co := range []string{"B&O", "C&O", "DRG", "GN", "IC"} {
		tc.Execute(co + " par 100")
		tc.Execute(co + " float 0 10")
		tc.Execute("Alice buys 4 " + co + " @100 from " + co)
	}
	tc.Assert().CertCount("ALICE", 15)

	// KCS has a vacant presidency: buying the 2-share president certificate
	// counts as ONE cert, so it fits exactly at the limit (15 + 1 = 16).
	tc.Execute("KCS par 100")
	tc.Execute("KCS float 0 10")
	if !tc.ExecuteSilent("Alice buys 2 KCS @100 from KCS") {
		t.Fatal("the president certificate must fit at the limit boundary")
	}
	tc.Assert().
		CertCount("ALICE", 16).
		President("KCS", "ALICE")

	// The next certificate is a plain 10% share → 17 > 16 → rejected.
	if tc.ExecuteSilent("Alice buys 1 KCS @100 from KCS") {
		t.Fatal("a second, non-president certificate beyond the limit must fail")
	}
	tc.Assert().CertCount("ALICE", 16)
}
