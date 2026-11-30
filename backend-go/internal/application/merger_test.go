package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// TestTwoShareCorporation verifies 2-share corporations: 50% certificates, two
// players can own the company, and the shares are unsellable (U1).
func TestTwoShareCorporation(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")

	tc.Assert().CompanyShareSize("PRR", 2)
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 2 {
		t.Fatalf("expected 2 company-held shares, got %d", held)
	}

	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Assert().President("PRR", "ALICE").PlayerShares("ALICE", "PRR", 1)
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	tc.Assert().
		PlayerShares("BOB", "PRR", 1).
		CertCount("ALICE", 1).
		CertCount("BOB", 1)

	// U1: 2-share certificates are unsellable and unshortable.
	if tc.ExecuteSilent("Alice sells 1 PRR @100") {
		t.Error("2-share corporation shares must be unsellable")
	}
	if tc.ExecuteSilent("Bob short 1 PRR @100") {
		t.Error("2-share corporations cannot be shorted")
	}
}

// TestConvertTwoToFiveShares verifies the 2→5 conversion re-denominates the
// president certificate to 40% (2 of 5 shares), keeps the other holders' counts,
// and issues the remaining 20% shares to the company's own stock. Price
// unchanged (g_1817#convert, `when 2`).
func TestConvertTwoToFiveShares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Bob buys 1 PRR @100 from PRR")

	// Conversions only happen in the M&A round.
	if tc.ExecuteSilent("PRR convert") {
		t.Error("convert must require the M&A round")
	}

	tc.Execute("next MA")
	tc.Assert().Round("MA").CompanyValue("PRR", 100) // no sold-out bump for a 2-share corporation

	tc.Execute("PRR convert")
	tc.Assert().
		CompanyShareSize("PRR", 5).
		CompanyValue("PRR", 100). // price unchanged by the conversion
		President("PRR", "ALICE").
		PlayerShares("ALICE", "PRR", 2). // the 50% president cert becomes the 40% (2-of-5) cert
		PlayerShares("BOB", "PRR", 1)    // the other 50% cert is one 20% share of the new size
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 2 {
		t.Errorf("expected 2 new 20%% company-held shares, got %d", held)
	}
	// Total share records still add up to the share size.
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 5 {
		t.Errorf("expected 5 total shares, got %d", total)
	}
}

// TestConvertTwoToFivePresidentCert covers the engine's normal 2→5 shape: the
// president holds the only sold certificate (1 of 2 shares, the other still in
// the company treasury). The president ends at 40% (2 of 5) and exactly 3 × 20%
// shares sit in the company treasury; the price does not move.
func TestConvertTwoToFivePresidentCert(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")

	tc.Execute("next MA")
	tc.Execute("PRR convert")

	tc.Assert().
		CompanyShareSize("PRR", 5).
		CompanyValue("PRR", 100). // conversion never moves the price
		President("PRR", "ALICE").
		PlayerShares("ALICE", "PRR", 2) // 40% president certificate
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 3 {
		t.Errorf("expected 3 × 20%% shares in the company treasury, got %d", held)
	}
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 5 {
		t.Errorf("expected 5 total shares, got %d", total)
	}
}

// TestConvertFiveToTenShares verifies the 5→10 conversion is an ISSUANCE, not a
// split: holder counts are unchanged (each 20% certificate becomes a 10%
// certificate), 5 new 10% shares go to the company treasury and the price is
// unchanged (g_1817#convert, `when 5`).
func TestConvertFiveToTenShares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 5")
	tc.Execute("Alice buys 2 PRR @100 from PRR")
	tc.Execute("Bob buys 2 PRR @100 from PRR")

	tc.Execute("next MA")
	tc.Execute("PRR convert")

	tc.Assert().
		CompanyShareSize("PRR", 10).
		CompanyValue("PRR", 100).        // the price is kept — never halved
		PlayerShares("ALICE", "PRR", 2). // 40% → 20%: the count does not double
		PlayerShares("BOB", "PRR", 2).
		CertCount("ALICE", 1) // president cert covers 2 shares of the 10-share size

	// 1 old unsold share + 5 new 10% shares in the company treasury.
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 6 {
		t.Errorf("expected 6 company-held shares (1 old + 5 issued), got %d", held)
	}
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 10 {
		t.Errorf("expected 10 total shares, got %d", total)
	}
	// Percentages halve: Alice and Bob held 40% each of the 5-share company and
	// hold 20% each of the 10-share company, with 60% in the company treasury.
	if pct := tc.State().GetSharesHeld("ALICE", "PRR") * 100 / tc.State().Companies["PRR"].ShareSize; pct != 20 {
		t.Errorf("Alice's percentage must halve to 20%%, got %d%%", pct)
	}
}

// TestMergeTwoPlusTwo verifies the 2+2→5 merger: sum price snapped down,
// 1-for-1 conversion of every share into the survivor, the 5th share placed
// in the survivor's treasury, survivor president, and the absorbed
// corporation retired.
func TestMergeTwoPlusTwo(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	tc.Execute("Alice buys 1 B&O @100 from B&O")
	tc.Execute("Bob buys 1 B&O @100 from B&O")

	aliceCash, bobCash := 4800, 4800 // 5000 − 200 of par purchases

	tc.Execute("next MA")
	// A 2-share corporation never takes the sold-out bump (engine
	// g_1817#sold_out?: `total_shares > 2`), so both prices stay at $100.
	tc.Execute("merge PRR + B&O")

	tc.Assert().
		CompanyShareSize("B&O", 5).
		CompanyValue("B&O", 200). // $100 + $100 snapped down
		CompanyStatus("PRR", "LIQUIDATED").
		CompanyStatus("B&O", "").
		PlayerCash("ALICE", aliceCash). // no cash compensation in a 1-for-1 conversion
		PlayerCash("BOB", bobCash).
		PlayerShares("ALICE", "PRR", 0).
		PlayerShares("ALICE", "B&O", 2). // 1 PRR + 1 B&O share convert 1-for-1
		PlayerShares("BOB", "B&O", 2)
	if got := tc.State().GetSharesHeld("B&O", "B&O"); got != 1 {
		t.Errorf("expected 1 treasury share for the survivor, got %d", got)
	}

	if total := tc.State().GetTotalSharesHeld("B&O"); total != 5 {
		t.Errorf("expected 5 total shares after the merger, got %d", total)
	}
	if tc.ExecuteSilent("PRR convert") {
		t.Error("a liquidated corporation cannot convert")
	}
}

// TestMergeFivePlusFive verifies the 5+5→10 merger: average price snapped down,
// 1-for-1 exchange, and the presidency going to the LARGEST holder of the
// survivor — not the priority-deal player (engine g_1817#migrate_shares).
func TestMergeFivePlusFive(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	// Registration order sets priority: CAROL acts in the M&A round, but the
	// presidency must follow the merged holdings, not the priority deal.
	tc.Execute("player Carol 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("player Alice 5000")

	// A player may hold at most 60% of a 5-share corporation, so each company
	// is filled by more than one holder.
	tc.Execute("PRR par 100 Bob")
	tc.Execute("PRR float 0 5")
	tc.Execute("B&O par 100 Alice")
	tc.Execute("B&O float 0 5")
	tc.Execute("Bob buys 3 PRR @100 from PRR")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Carol buys 1 PRR @100 from PRR")
	tc.Execute("Alice buys 3 B&O @100 from B&O")
	tc.Execute("Bob buys 2 B&O @100 from B&O")
	tc.Assert().President("B&O", "ALICE").Secure("B&O", true)

	tc.Execute("next MA")
	// PRR (3 + 1 + 1) and B&O (3 + 2) are both 100% player-held → each takes
	// the sold-out +1 right (100 → 105) before the merger averages the prices.
	tc.Execute("merge PRR B&O")

	tc.Assert().
		CompanyShareSize("B&O", 10).
		CompanyValue("B&O", 105). // avg(105, 105)
		PlayerShares("ALICE", "B&O", 4).
		PlayerShares("BOB", "B&O", 5).
		PlayerShares("CAROL", "B&O", 1).
		President("B&O", "BOB"). // Bob holds 5 (largest); Carol's priority deal is irrelevant
		CompanyStatus("PRR", "LIQUIDATED")
	if total := tc.State().GetTotalSharesHeld("B&O"); total != 10 {
		t.Errorf("expected 10 total shares after the merger, got %d", total)
	}
	if tc.State().PriorityDeal != "CAROL" {
		t.Errorf("priority deal should remain Carol's, got %q", tc.State().PriorityDeal)
	}
}

// TestMARoundOrder verifies `next MA` switches rounds without touching the
// counters and orders players by operating value.
func TestMARoundOrder(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("player Carol 5000")

	tc.Execute("PRR par 100 Alice")
	tc.Execute("B&O par 100 Bob")
	tc.Execute("C&O par 50 Carol")

	tc.Execute("next MA")
	tc.Assert().
		Round("MA").
		RoundNumber(1). // untouched
		ORNumber(1).    // untouched
		TurnOrder("ALICE", "BOB", "CAROL")

	// Back to a normal round: counters still advance from where they were.
	tc.Execute("next SR")
	tc.Assert().Round("SR").RoundNumber(2).ORNumber(1)
}

// TestFriendlyShareTransfer verifies voluntary transfers at the current price
// and the presidency transfer they can trigger.
func TestFriendlyShareTransfer(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 5")
	tc.Execute("Alice buys 3 PRR @100 from PRR")
	tc.Execute("Alice cash -300")
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	tc.Assert().President("PRR", "ALICE").Secure("PRR", true)

	if tc.ExecuteSilent("Alice transfer 2 PRR to Bob") {
		t.Error("transfers must require the M&A round")
	}

	tc.Execute("next MA")
	tc.Execute("Alice transfer 2 PRR to Bob @100")

	tc.Assert().
		PlayerShares("ALICE", "PRR", 1).
		PlayerShares("BOB", "PRR", 3).
		President("PRR", "BOB") // Bob now holds more and Alice is below 60%
	if tc.State().Players["BOB"].Cash != 5000-100-200 {
		t.Errorf("Bob should pay $200 for 2 shares, has %d", tc.State().Players["BOB"].Cash)
	}
}

// TestMACommandsLegacyRejected verifies every E3 command cleanly errors outside
// 18USA.
func TestMACommandsLegacyRejected(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR float 500 10")
	tc.Execute("B&O float 500 10")

	if tc.ExecuteSilent("next MA") {
		t.Error("next MA must be rejected outside 18USA")
	}
	if tc.ExecuteSilent("PRR convert") {
		t.Error("convert must be rejected outside 18USA")
	}
	if tc.ExecuteSilent("merge PRR + B&O") {
		t.Error("merge must be rejected outside 18USA")
	}
	if tc.ExecuteSilent("Alice transfer 1 PRR to Bob") {
		t.Error("transfer must be rejected outside 18USA")
	}
	if tc.ExecuteSilent("PRR liquidate 0") {
		t.Error("liquidate must be rejected outside 18USA")
	}
}

// TestMergeTwoPlusTwoWithCompanyStock verifies the 2+2→5 merger when each
// corporation still holds its own unsold share. The presidents differ, so the
// cross-owner payment applies: Bob buys the merged president certificate and
// Alice receives one share free, leaving the two presidents at 2 shares each
// and exactly one 20% share in the survivor's treasury.
func TestMergeTwoPlusTwoWithCompanyStock(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	// Each 2-share corporation: president to a player, 1 share unsold.
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Bob buys 1 B&O @100 from B&O")

	tc.Execute("next MA")
	tc.Execute("merge PRR + B&O")

	tc.Assert().
		CompanyShareSize("B&O", 5).
		President("B&O", "BOB").         // the payer keeps the seat
		PlayerShares("ALICE", "B&O", 2). // PRR share converted + 1 free share
		PlayerShares("BOB", "B&O", 2).   // B&O share converted + the bought cert share
		PlayerCash("BOB", 4700).         // 5000 − 100 (B&O buy) − 200 (presidency payment)
		CompanyCash("B&O", 400).         // $100 B&O purchase + $100 absorbed treasury + $200 payment
		CompanyStatus("PRR", "LIQUIDATED")

	// The 5-share company holds four player shares and exactly one treasury
	// share; the absorbed charter's unsold stock retires with it. No POOL
	// records (nobody sold).
	if held := tc.State().GetSharesHeld("B&O", "B&O"); held != 1 {
		t.Errorf("expected 1 treasury share for the survivor, got %d", held)
	}
	if pool := tc.State().GetPoolShares("B&O"); pool != 0 {
		t.Errorf("expected no bank-pool shares for the survivor, got %d", pool)
	}
	if total := tc.State().GetTotalSharesHeld("B&O"); total != 5 {
		t.Errorf("expected all 5 survivor shares issued, got %d", total)
	}
}

// TestMergeTwoPlusTwoCrossOwnerPayment verifies the cross-owner 2+2→5 merger
// (engine g_1817/conversion.rb:121-129): the survivor's president pays the new
// share price into the survivor's treasury and forms the 2-share president
// certificate, while the absorbed president receives one share free.
func TestMergeTwoPlusTwoCrossOwnerPayment(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	// Two 2-share corporations with DIFFERENT presidents: Alice runs PRR
	// (absorbed), Bob runs B&O (survivor). Each has one unsold share.
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Bob buys 1 B&O @100 from B&O")
	tc.Assert().
		President("PRR", "ALICE").
		President("B&O", "BOB").
		PlayerCash("BOB", 4900). // 5000 − 100 for the B&O share
		CompanyCash("B&O", 100). // Bob's purchase capitalized B&O
		PlayerShares("ALICE", "PRR", 1).
		PlayerShares("BOB", "B&O", 1)

	tc.Execute("next MA")
	// The merger price is $100 + $100 = $200 (2-share corporations never take
	// the sold-out bump); Bob buys the merged president certificate at $200.
	mergeRes := tc.Service().Execute(mustParse(t, "merge PRR + B&O"))
	if !mergeRes.Success {
		t.Fatalf("merge failed: %s", mergeRes.Message)
	}

	tc.Assert().
		CompanyShareSize("B&O", 5).
		CompanyValue("B&O", 200).
		CompanyStatus("PRR", "LIQUIDATED").
		President("B&O", "BOB").         // the payer keeps the seat; Alice's free share does not flip it
		PlayerCash("BOB", 4900-200).     // 5000 − 100 (B&O buy) − 200 (presidency payment)
		PlayerCash("ALICE", 4900).       // pays nothing for the free share
		CompanyCash("B&O", 400).         // $100 B&O purchase + $100 absorbed treasury + $200 payment
		PlayerShares("ALICE", "B&O", 2). // 1 PRR share converted + 1 free share
		PlayerShares("BOB", "B&O", 2).   // 1 converted + 1 bought = the 2-share cert
		PlayerShares("ALICE", "PRR", 0)
	if held := tc.State().GetSharesHeld("B&O", "B&O"); held != 1 {
		t.Errorf("expected 1 treasury share for the survivor, got %d", held)
	}
	if total := tc.State().GetTotalSharesHeld("B&O"); total != 5 {
		t.Errorf("expected 5 total shares after the merger, got %d", total)
	}

	// The payment and the free share are logged as separate statements.
	foundPay, foundFree := false, false
	for _, line := range mergeRes.Effects {
		if line == "BOB pays $200 for the B&O presidency" {
			foundPay = true
		}
		if line == "ALICE receives 1 B&O share free" {
			foundFree = true
		}
	}
	if !foundPay || !foundFree {
		t.Errorf("missing payment/free-share effects in %v", mergeRes.Effects)
	}

	if tc.ExecuteSilent("PRR convert") {
		t.Error("a liquidated corporation cannot convert")
	}
}

// TestMergeTwoPlusTwoCrossOwnerPaymentUnaffordable verifies the cross-owner
// payment is validated before ANY mutation: if the survivor's president cannot
// afford the new share price, the merge is rejected and the state is untouched.
func TestMergeTwoPlusTwoCrossOwnerPaymentUnaffordable(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Bob buys 1 B&O @100 from B&O")

	// The survivor's president is $200 short of the $200 presidency payment.
	tc.State().Players["BOB"].Cash = 50

	tc.Execute("next MA")
	res := tc.Service().Execute(mustParse(t, "merge PRR + B&O"))
	if res.Success {
		t.Fatal("merge must fail when the survivor's president cannot afford the presidency payment")
	}
	if !strings.Contains(res.Message, "cannot afford") ||
		!strings.Contains(res.Message, "$200") ||
		!strings.Contains(res.Message, "BOB") {
		t.Errorf("unexpected rejection message: %q", res.Message)
	}

	// Nothing moved: cash, holdings, prices and statuses are all unchanged.
	tc.Assert().
		Round("MA").
		CompanyShareSize("PRR", 2).
		CompanyShareSize("B&O", 2).
		CompanyValue("PRR", 100).
		CompanyValue("B&O", 100).
		CompanyStatus("PRR", "").
		CompanyStatus("B&O", "").
		President("PRR", "ALICE").
		President("B&O", "BOB").
		PlayerCash("ALICE", 4900).
		PlayerCash("BOB", 50).
		CompanyCash("PRR", 100). // Alice's treasury purchase capitalized PRR
		CompanyCash("B&O", 100). // Bob's treasury purchase capitalized B&O
		PlayerShares("ALICE", "PRR", 1).
		PlayerShares("BOB", "B&O", 1).
		PlayerShares("ALICE", "B&O", 0).
		PlayerShares("BOB", "PRR", 0)
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 1 {
		t.Errorf("PRR treasury must be untouched, got %d", held)
	}
	if held := tc.State().GetSharesHeld("B&O", "B&O"); held != 1 {
		t.Errorf("B&O treasury must be untouched, got %d", held)
	}
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 2 {
		t.Errorf("PRR shares must be untouched, got %d", total)
	}
	if total := tc.State().GetTotalSharesHeld("B&O"); total != 2 {
		t.Errorf("B&O shares must be untouched, got %d", total)
	}
}

// TestConvertStationTokenPurchaseIsMandatory pins §14.1.1 (user ruling
// 2026-11-29): a conversion MUST buy station tokens — $50 for 2→5, $100 for
// 5→10 — and a company that cannot afford the purchase is forced into
// liquidation (the conversion itself still stands).
func TestConvertStationTokenPurchaseIsMandatory(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("PRR cash 200") // $400: comfortably covers the $50 token

	tc.Execute("next MA")
	res := tc.Service().Execute(mustParse(t, "PRR convert"))
	if !res.Success {
		t.Fatalf("convert rejected: %s", res.Message)
	}
	paid := false
	for _, e := range res.Effects {
		if strings.Contains(e, "pays $50 for 1 additional station token") {
			paid = true
		}
	}
	if !paid {
		t.Errorf("expected the mandatory token-payment effect, got %v", res.Effects)
	}
	tc.Assert().
		CompanyShareSize("PRR", 5).
		CompanyCash("PRR", 250) // 100 (float buy) + 200 (+cash) − 50 (token)

	// 5→10 buys TWO tokens for $100.
	tc.Execute("next MA")
	tc.Execute("PRR cash 200") // $450 — affordable
	res = tc.Service().Execute(mustParse(t, "PRR convert"))
	if !res.Success {
		t.Fatalf("5→10 convert rejected: %s", res.Message)
	}
	paid = false
	for _, e := range res.Effects {
		if strings.Contains(e, "pays $100 for 2 additional station tokens") {
			paid = true
		}
	}
	if !paid {
		t.Errorf("expected the 2-token payment effect, got %v", res.Effects)
	}
	tc.Assert().
		CompanyShareSize("PRR", 10).
		CompanyCash("PRR", 350)
}

// TestConvertUnaffordableTokensForceLiquidation pins the §14.1.1 consequence:
// a company short of the mandatory token price is liquidated — the share-size
// change stands, the price token goes to the red liquidation area.
func TestConvertUnaffordableTokensForceLiquidation(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("PRR cash 30")   // $130 total
	tc.Execute("PRR cash -220") // $−90 — short of the mandatory $50

	tc.Execute("next MA")
	res := tc.Service().Execute(mustParse(t, "PRR convert"))
	if !res.Success {
		t.Fatalf("convert rejected: %s", res.Message)
	}
	tc.Assert().
		CompanyShareSize("PRR", 5). // the conversion stands
		CompanyCash("PRR", -90).    // no partial payment
		CompanyStatus("PRR", "RED") // token forced to the liquidation area
	liq := false
	for _, e := range res.Effects {
		if strings.Contains(e, "cannot afford the mandatory $50") {
			liq = true
		}
	}
	if !liq {
		t.Errorf("expected the forced-liquidation effect, got %v", res.Effects)
	}
}

// TestFriendlySaleRules pins §14.2.3 (user request 2026-11-29): `acquire …
// friendly` enforces the market-value minimum bid (share price × share size)
// and the bank compensates the target for its treasury shares before the
// treasury transfers to the buyer. The plain acquisition path is unchanged.
func TestFriendlySaleRules(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 5")
	tc.Execute("Alice buys 2 PRR @100 from PRR") // floats; 3 treasury shares remain
	tc.Execute("Bob buys 2 PRR @100 from PRR")
	tc.Execute("BO par 100")
	tc.Execute("BO float 0 5")
	tc.Execute("Alice buys 2 BO @100 from BO") // floats BO, the acquirer
	tc.Execute("BO cash 500")

	// Minimum bid = market value: $100 × 5 shares = $500.
	if res := tc.Service().Execute(mustParse(t, "PRR acquire BO 490 friendly")); res.Success {
		t.Fatalf("below-market friendly bid accepted: %s", res.Message)
	} else if !strings.Contains(res.Message, "the minimum bid is the market value $100 × 5 shares = $500") {
		t.Fatalf("friendly floor message wrong: %s", res.Message)
	}

	res := tc.Service().Execute(mustParse(t, "PRR acquire BO 500 friendly"))
	if !res.Success {
		t.Fatalf("friendly sale rejected: %s", res.Message)
	}

	// Treasury compensation: 1 remaining treasury share × $100 from the bank,
	// flowing to the buyer with the treasury cash.
	compensated := false
	for _, e := range res.Effects {
		if strings.Contains(e, "receives $100 from the bank for 1 treasury share") {
			compensated = true
		}
	}
	if !compensated {
		t.Errorf("expected the treasury-share compensation effect, got %v", res.Effects)
	}
	st := tc.Service().GetState()
	if got := st.Companies["PRR"].Cash; got != 0 {
		t.Errorf("PRR shell cash: want 0, got %d", got)
	}
	if got := st.Companies["PRR"].Status; got != game.CompanyStatusLiquidated {
		t.Errorf("PRR shell status: want LIQUIDATED, got %q", got)
	}
	// Buyer: 200 (Alice's float buy) + 500 (+cash) + 500 (PRR treasury: the
	// two float buys' 400 + 100 bank compensation) − 500 (bid).
	if got := st.Companies["BO"].Cash; got != 700 {
		t.Errorf("BO cash: want 700, got %d", got)
	}
	// Shareholders: bid ÷ size = $100 per share; Alice held 2, Bob held 2.
	if got := st.Players["ALICE"].Cash; got != 5000-200-200+200 {
		t.Errorf("ALICE cash: want 4800, got %d", got)
	}
	if got := st.Players["BOB"].Cash; got != 5000-200+200 {
		t.Errorf("BOB cash: want 5000, got %d", got)
	}

	// The plain acquisition path is unchanged: treasury shares are cleared
	// WITHOUT compensation (§14.2.2), and the $10 floor still applies.
	tc.Execute("N&W par 100")
	tc.Execute("N&W float 0 5")
	tc.Execute("Alice buys 2 N&W @100 from N&W") // floats; 3 treasury shares
	tc.Execute("UPR par 100")
	tc.Execute("UPR float 0 5")
	tc.Execute("Alice buys 2 UPR @100 from UPR")

	res = tc.Service().Execute(mustParse(t, "N&W acquire UPR 10"))
	if !res.Success {
		t.Fatalf("plain acquisition rejected: %s", res.Message)
	}
	for _, e := range res.Effects {
		if strings.Contains(e, "from the bank") {
			t.Errorf("plain acquisition must not compensate treasury shares, got effect %q", e)
		}
	}
	st = tc.Service().GetState()
	// Buyer: 200 (float buy) + 200 (target treasury: Alice's two-share buy) − 10 (bid); no compensation.
	if got := st.Companies["UPR"].Cash; got != 390 {
		t.Errorf("UPR cash: want 390, got %d", got)
	}
}
