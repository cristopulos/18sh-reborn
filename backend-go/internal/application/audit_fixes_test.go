package application_test

// Regression tests for the 2026-11-29 tracker audit (Agents/2026-11-29-tracker-audit):
// money and share conservation on ordinary legal command sequences.

import (
	"strings"
	"testing"

	"18sh-backend/internal/testutil"
)

// totalCash sums every player and company cash balance — the conservation
// invariant the bank's derived remainder rests on.
func totalCash(tc *testutil.Context) int {
	total := 0
	for _, p := range tc.State().Players {
		total += p.Cash
	}
	for _, c := range tc.State().Companies {
		total += c.Cash
	}
	return total
}

// F1: a rejected cash transfer must not debit the sender.
func TestRejectedTransferDestroysNoMoney(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 1000")

	before := totalCash(tc)
	if tc.ExecuteSilent("Alice give 100 to Nobody") {
		t.Fatal("transfer to an unknown recipient must fail")
	}
	if got := tc.State().Players["ALICE"].Cash; got != 1000 {
		t.Errorf("rejected transfer must leave the sender's cash intact, got %d", got)
	}
	if after := totalCash(tc); after != before {
		t.Errorf("rejected transfer destroyed money: %d → %d", before, after)
	}
}

// F2: a company-funded dividend destroys no money — the treasury cut is paid
// back to the company and withheld cuts stay in the treasury.
func TestDividendConservesMoney(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 6 PRR @100 from PRR") // floats
	tc.Execute("Bob buys 4 PRR @100 from PRR")   // treasury drained

	// All 10 shares player-held, odd amount: the floor remainder must stay in
	// the treasury instead of being debited away.
	before := totalCash(tc)
	tc.Execute("PRR dividends 105")
	if after := totalCash(tc); after != before {
		t.Errorf("full dividend destroyed money: %d → %d (want equal)", before, after)
	}
	if alice := tc.State().Players["ALICE"].Cash; alice != 5000-600+60 {
		t.Errorf("Alice dividend: want 4460, got %d", alice)
	}
	if treasury := tc.State().Companies["PRR"].Cash; treasury != 750 {
		t.Errorf("the $5 floor remainder must stay in the treasury (1000 - 150 tokens - 100 paid), got %d", treasury)
	}

	// Treasury cut: sell one back to the pool, pay again — the pool share is
	// withheld (bank keeps nothing), the treasury cut returns to the company.
	tc.SeasonCompany("PRR")
	tc.Execute("Alice sells 1 PRR @100")
	before = totalCash(tc)
	tc.Execute("PRR dividends 100")
	if after := totalCash(tc); after != before {
		t.Errorf("dividend with pool/treasury cuts destroyed money: %d → %d", before, after)
	}
}

// F2 (revenue path): a payout does not create or destroy money — the
// distribution is funded by the revenue, cuts stay with the company.
func TestRevenueDividendConservesMoney(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 6 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR")

	// The revenue itself is bank money; the company passes it through and
	// keeps nothing (all shares player-held here). The floor remainder is
	// absorbed by the bank (the source of the revenue), not by the company.
	companyBefore := tc.State().Companies["PRR"].Cash
	tc.Execute("PRR revenue 105 dividend")
	if got := tc.State().Companies["PRR"].Cash; got != companyBefore {
		t.Errorf("revenue payout must pass through the company unchanged: want %d, got %d", companyBefore, got)
	}
	if alice := tc.State().Players["ALICE"].Cash; alice != 5000-600+60 {
		t.Errorf("Alice revenue dividend: want 4460, got %d", alice)
	}
}

// F3: bankruptcy moves open shorts to POOL instead of deleting them, so the
// minted pool share stays paired with its obligation.
func TestBankruptcyKeepsShortLedgerBalanced(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 500")
	tc.Execute("player Bob 5000")
	tc.Execute("player Carol 5000")

	// Alice holds nothing but shorts: B&O is fully held by Bob and Carol, and
	// her only position is the 2-share short (unwindable only by buying).
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 10")
	tc.Execute("Bob buys 6 B&O @100 from B&O")
	tc.Execute("Carol buys 4 B&O @100 from B&O")
	tc.State().Companies["B&O"].Operated = true
	tc.Execute("next SR")
	tc.Execute("Alice short 2 B&O @100") // +$200

	// Same bankruptcy cascade as TestLiquidationBankruptcy, with Alice's cash
	// drained to $0 so the $100 interest is uncoverable.
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("PRR loan 10")
	tc.Execute("PRR cash -1900")
	tc.Execute("Alice cash -200")
	tc.Execute("next OR")
	tc.Execute("PRR interest")

	if !tc.State().Players["ALICE"].Bankrupt {
		t.Fatal("ALICE should be bankrupt after an uncovered interest failure")
	}
	// §15: her shorts and their minted counterparts meet in the open market
	// and both return to the short stack.
	if pool := tc.State().GetPoolShares("B&O"); pool != 0 {
		t.Errorf("B&O pool: want 0, got %d", pool)
	}
	if shorts := tc.State().GetShortCountFor("POOL", "B&O"); shorts != 0 {
		t.Errorf("B&O POOL shorts: want 0, got %d", shorts)
	}
}

// F4: merging a shorted corporation converts the short to the survivor and
// keeps both ledgers paired.
func TestMergeConvertsAbsorbedShorts(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 20000")
	tc.Execute("player Bob 20000")
	tc.Execute("player Carol 20000")

	// Two 5-share corporations, both fully player-held.
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 5")
	tc.Execute("Alice buys 3 PRR @100 from PRR")
	tc.Execute("Bob buys 2 PRR @100 from PRR")

	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 5")
	tc.Execute("Alice buys 3 B&O @100 from B&O")
	tc.Execute("Bob buys 2 B&O @100 from B&O")

	// Carol shorts the absorbed corporation.
	tc.State().Companies["PRR"].Operated = true
	tc.Execute("next SR")
	tc.Execute("Carol short 1 PRR @100")

	tc.Execute("next MA")
	if res := tc.Service().Execute(mustParse(t, "merge PRR + B&O")); !res.Success {
		t.Fatalf("merge failed: %s", res.Message)
	}

	// B&O ledger: Alice 3+3, Bob 2+2, Carol's converted short (minted pool 1).
	if pool := tc.State().GetPoolShares("B&O"); pool != 1 {
		t.Errorf("survivor pool: want 1 minted share for the converted short, got %d", pool)
	}
	if shorts := tc.State().GetShortCountFor("CAROL", "B&O"); shorts != 1 {
		t.Errorf("Carol's short must convert to the survivor, got %d", shorts)
	}
	if shorts := tc.State().GetShortCountFor("CAROL", "PRR"); shorts != 0 {
		t.Errorf("absorbed short record must be gone, got %d", shorts)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Errorf("absorbed pool must be cleared, got %d", pool)
	}
	// F11: the absorbed shell leaves the market.
	if pos := tc.State().Companies["PRR"].MarketPos; pos != -1 {
		t.Errorf("absorbed shell must be off the market, got pos %d", pos)
	}
}

// F5: covering a short is legal once the float is fully player-held — the
// minted pool shares are the buyable source.
func TestCoverFromMintedPoolShares(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("player Carol 5000")

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 6 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR")
	tc.State().Companies["PRR"].Operated = true
	tc.Execute("next SR")
	tc.Execute("Carol short 2 PRR @100")

	// F17 (§11.2): a short counts as a sale, so the cover must wait for the
	// next stock round.
	tc.Execute("next SR")

	// Everything player-held, pool = 2 minted shares: Carol must be able to
	// cover from the pool.
	tc.Assert().AvailableShares("PRR", 2)
	res := tc.Service().Execute(mustParse(t, "Carol buys 2 PRR @100"))
	if !res.Success {
		t.Fatalf("cover from the minted pool shares must be legal: %s", res.Message)
	}
	if pool := tc.State().GetPoolShares("PRR"); pool != 0 {
		t.Errorf("cover must consume the minted pool shares, got %d left", pool)
	}
}

// F8: a forced liquidation lands the value on the 0l printed price ($0).
func TestForcedLiquidationZeroesValue(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	// Same uncovered-interest setup as TestLiquidationBankruptcy: Alice holds
	// only shares of the failing corporation and has no cash.
	tc.Execute("player Alice 500")

	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("PRR loan 10")
	tc.Execute("PRR cash -1900")
	tc.Execute("next OR")
	res := tc.Service().Execute(mustParse(t, "PRR interest"))
	if !res.Success {
		t.Fatalf("interest failed: %s", res.Message)
	}
	// Interest failure force-liquidates: token on 0l AND value $0.
	if v := tc.State().Companies["PRR"].Value; v != 0 {
		t.Errorf("forced liquidation must value the company at $0 (0l print), got %d", v)
	}
	if pos := tc.State().Companies["PRR"].MarketPos; pos != 0 {
		t.Errorf("token must be on 0l, got %d", pos)
	}
}

// F9: `unred` must refuse when the token sits on the 0l close cell.
func TestUnredRefusesTokenOnZeroL(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")

	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("PRR loan 10")
	tc.Execute("PRR cash -1900")
	tc.Execute("next OR")
	tc.Execute("PRR interest")
	if tc.ExecuteSilent("PRR unred") {
		t.Error("unred must refuse a corporation whose token is on 0l")
	}
}

// F10: an unfloated corporation takes neither the sold-out bump nor the
// SR-end pool drop (engine: SR-end iterates floated? corporations only).
func TestUnfloatedSkipsSREndMovement(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")

	tc.Execute("PRR par 100")
	tc.Execute("Alice buys 1 PRR @100 from PRR") // pre-float purchase
	tc.SeasonCompany("PRR")
	tc.Execute("Alice sells 1 PRR @100") // pool 1, still unfloated

	res := tc.Service().Execute(mustParse(t, "next OR"))
	if !res.Success {
		t.Fatalf("next OR failed: %s", res.Message)
	}
	if v := tc.State().Companies["PRR"].Value; v != 100 {
		t.Errorf("unfloated corporation must keep its par across the SR end, got %d", v)
	}
}

// F12: tracker-mode sales land the shares in the pool instead of destroying
// the record.
func TestTrackerSaleKeepsShareRecord(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("sharestobank on")
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("PRR revenue 10 keep")

	tc.Execute("Alice buys 5 PRR @100")
	tc.Execute("Alice sells 5 PRR @100")

	if pool := tc.State().GetPoolShares("PRR"); pool != 5 {
		t.Errorf("tracker-mode sale must move the shares to the pool, got %d", pool)
	}
	if held := tc.State().GetSharesHeld("ALICE", "PRR"); held != 0 {
		t.Errorf("seller's record must be gone, got %d", held)
	}
}

// F6: a bid-only liquidation warns that no buyer-side payment was debited.
func TestBidOnlyLiquidationWarnsAboutExternalBid(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 20000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 6 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR")
	tc.Execute("PRR cash 300")
	tc.Execute("PRR red")

	res := tc.Service().Execute(mustParse(t, "PRR liquidate 100"))
	if !res.Success {
		t.Fatalf("bid-only liquidation failed: %s", res.Message)
	}
	warned := false
	for _, eff := range res.Effects {
		if strings.Contains(eff, "no buyer-side payment was debited") {
			warned = true
		}
	}
	if !warned {
		t.Errorf("bid-only liquidation must warn about the external bid, got %v", res.Effects)
	}
}
