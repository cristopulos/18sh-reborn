package application_test

// Co-located tests for the 2026-11-28 18USA shares/capitalization audit fixes
// (Agents/2026-11-28-18usa-audit/00-SUMMARY.md): H4, H5, H6, H7, H8a, H8b,
// M10, M12, M13, M15 and M16. Engine ground truth: tobymao/18xx g_18_usa and
// g_1817.

import (
	"strings"
	"testing"

	"18sh-backend/internal/testutil"
)

// TestSoldOutBumpSkipsTwoShareCorporations (H4) verifies the engine's
// `sold_out?` gate `total_shares > 2`: a fully held 2-share corporation never
// takes the +1 sold-out bump.
func TestSoldOutBumpSkipsTwoShareCorporations(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("B&O par 100 2")
	tc.Execute("Alice buys 2 B&O @100 from B&O")

	if held := tc.State().GetTotalSharesHeld("B&O"); held != 2 {
		t.Fatalf("2-share corporation fully held: got %d shares", held)
	}

	res := tc.Service().Execute(mustParse(t, "next OR"))
	tc.Assert().CompanyValue("B&O", 100)
	for _, effect := range res.Effects {
		if strings.Contains(effect, "B&O sold out") {
			t.Fatalf("a 2-share corporation must not get a sold-out bump, got %v", res.Effects)
		}
	}
}

// TestSoldOutCountsPositivePlayerHoldingsOnly (M10) verifies the engine's
// `player_share_holders.values.select(&:positive?).sum`: an open short neither
// blocks nor inflates the sold-out test.
func TestSoldOutCountsPositivePlayerHoldingsOnly(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("player Carol 5000")

	tc.Execute("PRR par 100")
	tc.Execute("Alice buys 6 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR") // 100% player-held
	tc.State().Companies["PRR"].Operated = true
	tc.Execute("next SR")

	// A net-short player is excluded from the sold-out sum (select positive).
	// Carol's short also mints 2 borrowed pool shares (engine g_1817#short),
	// which count for the end-of-SR pool drop exactly like the engine's
	// num_market_shares — sold-out bump first (+1 to $105), then 2 shares
	// × −2 columns → $86.
	tc.Execute("Carol short 2 PRR @100")
	tc.Assert().TotalShorts("PRR", 2)

	res := tc.Service().Execute(mustParse(t, "next OR"))
	tc.Assert().CompanyValue("PRR", 86)
	found := false
	for _, effect := range res.Effects {
		if strings.Contains(effect, "PRR sold out → $105") {
			found = true
		}
	}
	if !found {
		t.Errorf("an open short must not block the sold-out bump, got %v", res.Effects)
	}
}

// TestCertCoverForFiveSharePresidency (H6) verifies the president certificate
// of a 5-share corporation (2 shares, 40%) counts as ONE certificate, while a
// non-president's two shares count as two.
func TestCertCoverForFiveSharePresidency(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("PRR par 100 5")
	tc.Execute("Alice buys 2 PRR @100 from PRR") // president certificate
	tc.Assert().
		President("PRR", "ALICE").
		CertCount("ALICE", 1)

	tc.Execute("Alice buys 1 PRR @100 from PRR") // + one plain 20% cert
	tc.Assert().CertCount("ALICE", 2)

	tc.Execute("Bob buys 2 PRR @100 from PRR") // non-president: two certs
	tc.Assert().
		CertCount("BOB", 2).
		PlayerShares("BOB", "PRR", 2)
}

// TestMaxOwnershipByShareSize (H7) verifies engine g_1817#size_corporation:
// 60% for 5/10-share corporations, 100% for 2-share corporations.
func TestMaxOwnershipByShareSize(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 200000")
	tc.Execute("player Alice 90000")
	tc.Execute("player Bob 1000")

	tc.Execute("PRR par 100")
	tc.Execute("Alice buys 6 PRR @100 from PRR") // exactly 60%
	tc.Assert().PlayerShares("ALICE", "PRR", 6)

	if tc.ExecuteSilent("Alice buys 1 PRR @100 from PRR") {
		t.Fatal("a 7th share of a 10-share corporation must exceed the 60% cap")
	}
	res := tc.Service().Execute(mustParse(t, "Alice buys 1 PRR @100 from PRR"))
	if !strings.Contains(res.Message, "max ownership 60%") {
		t.Errorf("the rejection must name the 60%% cap, got %q", res.Message)
	}

	// 5-share: 3 of 5 is the cap, the 4th is rejected.
	tc.Execute("B&O par 100 5")
	tc.Execute("Alice buys 3 B&O @100 from B&O")
	if tc.ExecuteSilent("Alice buys 1 B&O @100 from B&O") {
		t.Error("a 4th share of a 5-share corporation must exceed the 60% cap")
	}

	// 2-share: 100% is legal.
	tc.Execute("C&O par 100 2")
	tc.Execute("Alice buys 2 C&O @100 from C&O")
	tc.Assert().PlayerShares("ALICE", "C&O", 2)
}

// TestShortCoverOnBuy (H8a) verifies engine g_1817#process_buy_shares: buying
// shares of a corporation you are short in closes the short first and only the
// remainder becomes a long holding (no stacked long + short records).
func TestShortCoverOnBuy(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")

	tc.Execute("PRR par 100")
	tc.State().Companies["PRR"].Operated = true
	tc.Execute("next SR")

	tc.Execute("Alice short 2 PRR @100")
	tc.Assert().PlayerShorts("ALICE", "PRR", 2)

	// F17 (§11.2): covering is a purchase, so it waits for the next stock round.
	tc.Execute("next SR")

	res := buyResult(t, "Alice buys 1 PRR @100 from PRR", tc)
	tc.Assert().
		PlayerShorts("ALICE", "PRR", 1).
		PlayerShares("ALICE", "PRR", 0)
	if !strings.Contains(res.Message, "covers 1 PRR") {
		t.Errorf("a fully covering purchase must say so, got %q", res.Message)
	}

	res = buyResult(t, "Alice buys 2 PRR @100 from PRR", tc)
	tc.Assert().
		PlayerShorts("ALICE", "PRR", 0).
		PlayerShares("ALICE", "PRR", 1) // cover 1, long 1
	if !hasEffect(res, "covers 1 PRR short") {
		t.Errorf("a partial cover must be footnoted, got %v", res.Effects)
	}
}

// TestShortMintsBorrowedPoolShare (H8b) verifies engine g_1817#short: shorting
// mints the borrowed share into the bank pool, covering consumes it back (the
// cover money goes to the bank, never to the corporation), and the
// corporation's share count survives the cycle intact.
func TestShortMintsBorrowedPoolShare(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")

	tc.Execute("PRR par 100")
	tc.State().Companies["PRR"].Operated = true
	tc.State().Companies["PRR"].Floated = true
	tc.Execute("next SR")

	// Short: the borrowed share lands in the bank pool; the company is not
	// involved (no treasury sale, no capitalization).
	res := buyResult(t, "Alice short 1 PRR @100", tc)
	if pool := tc.State().GetPoolShares("PRR"); pool != 1 {
		t.Errorf("short must mint 1 borrowed pool share, got %d", pool)
	}
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 10 {
		t.Errorf("treasury must stay intact at 10, got %d", held)
	}
	if cash := tc.State().Companies["PRR"].Cash; cash != 0 {
		t.Errorf("shorting must not capitalize the company, got cash %d", cash)
	}
	if !hasEffect(res, "borrowed share → bank pool") {
		t.Errorf("mint must be footnoted, got %v", res.Effects)
	}

	// Market cover: consumes the borrowed pool share; treasury and company cash are
	// untouched — the cover money goes to the bank. F17 (§11.2) moves the cover
	// to the next stock round, because a short counts as a sale.
	tc.Execute("next SR")
	cashBefore := tc.State().Companies["PRR"].Cash
	res = buyResult(t, "Alice buys 1 PRR @100", tc)
	if !strings.Contains(res.Message, "covers 1 PRR") {
		t.Errorf("full cover must be the message, got %q", res.Message)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Errorf("cover must consume the borrowed pool share, got %d left", pool)
	}
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 10 {
		t.Errorf("cover must not consume treasury stock, got %d", held)
	}
	if cash := tc.State().Companies["PRR"].Cash; cash != cashBefore {
		t.Errorf("cover must not capitalize the company, cash %d → %d", cashBefore, cash)
	}
	tc.Assert().PlayerShorts("ALICE", "PRR", 0).PlayerShares("ALICE", "PRR", 0)

	// Company cover (§11.3): the treasury sells and is paid; the borrowed
	// share stays in the market.
	tc.Execute("player Bob 5000")
	tc.Execute("Bob short 1 PRR @100")
	tc.Execute("next SR")
	res = buyResult(t, "Bob buys 1 PRR @100 from PRR", tc)
	if !res.Success {
		t.Fatalf("company cover failed: %s", res.Message)
	}
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 9 {
		t.Errorf("company cover draws from the treasury, got %d", held)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 1 {
		t.Errorf("the borrowed share stays in the market, got %d", pool)
	}
	if cash := tc.State().Companies["PRR"].Cash; cash != 100 {
		t.Errorf("company cover capitalizes the company, got %d", cash)
	}
}

// TestBankShortsCloseAtStockRoundStart (H8b) verifies engine
// g_1817#close_bank_shorts: the bank's shorts close at the start of a stock
// round by buying treasury shares at the market price.
func TestBankShortsCloseAtStockRoundStart(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Carol 5000")

	tc.Execute("PRR par 100")
	tc.State().Companies["PRR"].Operated = true
	tc.Execute("next SR")
	tc.Execute("Carol short 2 PRR @100")

	// Alice buys the borrowed shares, so the shorts have no match in the
	// market once Carol leaves and they move to the bank.
	tc.State().Companies["PRR"].Floated = true
	tc.Execute("Alice buys 2 PRR @100")
	tc.Execute("remove Carol")
	tc.Assert().
		PlayerShorts("CAROL", "PRR", 0).
		TotalShorts("PRR", 2)

	value := tc.State().Companies["PRR"].Value
	treasury := tc.State().GetSharesHeld("PRR", "PRR")
	companyCash := tc.State().Companies["PRR"].Cash

	res := tc.Service().Execute(mustParse(t, "next SR"))
	tc.Assert().
		TotalShorts("PRR", 0).
		CompanyCash("PRR", companyCash+2*value)
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != treasury-2 {
		t.Errorf("treasury after the close: want %d, got %d", treasury-2, held)
	}
	found := false
	for _, effect := range res.Effects {
		if strings.Contains(effect, "Market closes 2 PRR") {
			found = true
		}
	}
	if !found {
		t.Errorf("the close must be logged, got %v", res.Effects)
	}
}

// TestPresidencyTransferRequiresPresidentCertificate (M12): after a dump the
// new president must hold at least the president-certificate percentage
// (engine presidents_percent) — a 10% holder cannot take a 10-share seat.
func TestPresidencyTransferRequiresPresidentCertificate(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("PRR par 100 Alice")
	tc.Execute("Alice buys 2 PRR @100 from PRR") // president certificate
	tc.Execute("Bob buys 1 PRR @100 from PRR")

	tc.SeasonCompany("PRR")
	// Bob's single share cannot take the certificate over, so Alice may not
	// put it in the open market (§11.1).
	if tc.ExecuteSilent("Alice sells 2 PRR @100") {
		t.Fatal("the president's certificate must not be sellable to the market")
	}
	tc.Assert().
		PlayerShares("ALICE", "PRR", 2).
		President("PRR", "ALICE")

	// Once Bob also holds two shares the seat can transfer.
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	tc.Execute("Alice sells 2 PRR @100")
	tc.Assert().President("PRR", "BOB")
}

// TestVacantPresidencyRequiresCertificate (M13): a vacant seat is awarded only
// with the president certificate, not with any first purchase.
func TestVacantPresidencyRequiresCertificate(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("player Carol 5000")

	// 10-share: 2 shares.
	tc.Execute("PRR par 100")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Assert().President("PRR", "")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Assert().President("PRR", "ALICE")

	// 5-share: 2 shares (40%).
	tc.Execute("B&O par 100 5")
	tc.Execute("Bob buys 1 B&O @100 from B&O")
	tc.Assert().President("B&O", "")
	tc.Execute("Bob buys 1 B&O @100 from B&O")
	tc.Assert().President("B&O", "BOB")

	// 2-share: both shares (100%).
	tc.Execute("C&O par 100 2")
	tc.Execute("Carol buys 2 C&O @100 from C&O")
	tc.Assert().President("C&O", "CAROL")
}

// TestDividendCommandMovesPrice (M16): `PRR div N` / `PRR half N` must apply
// the same dividend price movement as the equivalent `revenue` decision.
func TestDividendCommandMovesPrice(t *testing.T) {
	newContext := func() *testutil.Context {
		tc := testutil.NewContext(t)
		tc.Execute("variant 18USA")
		tc.Execute("banksize 50000")
		tc.Execute("player Alice 5000")
		tc.Execute("PRR par 100")
		tc.Execute("Alice buys 2 PRR @100 from PRR") // floated
		tc.Execute("PRR cash +150")
		return tc
	}

	t.Run("full dividend", func(t *testing.T) {
		div := newContext()
		div.Execute("PRR dividends 100")

		rev := newContext()
		rev.Execute("PRR revenue 100 dividend")

		want := rev.State().Companies["PRR"].Value
		if want == 100 {
			t.Fatalf("the revenue path must move the price, got $%d", want)
		}
		div.Assert().CompanyValue("PRR", want)
	})

	t.Run("half dividend", func(t *testing.T) {
		halb := newContext()
		halb.Execute("PRR halfdividends 100")

		rev := newContext()
		rev.Execute("PRR revenue 100 half")

		want := rev.State().Companies["PRR"].Value
		if want == 100 {
			t.Fatalf("the revenue path must move the price, got $%d", want)
		}
		halb.Assert().CompanyValue("PRR", want)
	})
}
