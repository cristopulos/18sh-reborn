package application_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// Batch 1 of the 2026-12 rules audit (share sales, directors, floating, order,
// game end). Expected numbers are worked out from the rulebook, not the old
// code.

// 6.4.1: a company without a train sells its shares at half market value,
// rounded down; the market still drops the normal number of spaces.
func Test1862AuditTrainlessShareSale(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ESR par 74 Alice unchartered") // Alice 3, company 7
	mustSucceed(t, tc, "Alice buys 2 ESR")             // Alice 5, floats; no train yet
	state := tc.State()
	esr := state.Companies["ESR"]
	aliceBefore := state.Players["ALICE"].Cash

	// @74 is no longer the sale price for a trainless company; @37 is.
	mustRefuse(t, tc, "Alice sells 1 ESR @74", "market price")
	mustSucceed(t, tc, "Alice sells 1 ESR @37")
	if got := state.Players["ALICE"].Cash - aliceBefore; got != 37 {
		t.Errorf("trainless sale proceeds: want 37 (74/2), got %d", got)
	}
	if esr.Value != 71 || esr.MarketPos != idx1862(t, 71) {
		t.Errorf("trainless sale price drop: want 71, got %d at %v", esr.Value, esr.MarketPos)
	}
	if state.GetPoolShares("ESR") != 1 {
		t.Errorf("sold share must land in the pool: got %d", state.GetPoolShares("ESR"))
	}

	// Plain `sells` also uses half price rounded down (65 -> 32).
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "ESR par 65 Alice unchartered")
	mustSucceed(t, tc2, "Alice buys 2 ESR")
	state2 := tc2.State()
	alice2 := state2.Players["ALICE"].Cash
	mustSucceed(t, tc2, "Alice sells 1 ESR")
	if got := state2.Players["ALICE"].Cash - alice2; got != 32 {
		t.Errorf("trainless plain sale at 65: want 32, got %d", got)
	}
	if state2.Companies["ESR"].Value != 62 {
		t.Errorf("trainless price drop from 65: want 62, got %d", state2.Companies["ESR"].Value)
	}
}

// 10.3: entering the LNER during an OR set means that set is not the final
// one — a stock round and a full three-OR set follow.
func Test1862AuditLNERFinalSetTiming(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "next OR") // OR 1.1
	mustSucceed(t, tc, "next OR") // OR 1.2
	mustSucceed(t, tc, "next OR") // OR 1.3
	mustSucceed(t, tc, "lner")
	if got := tc.State().LNERFinalRound; got != 2 {
		t.Errorf("LNER entered in OR 1.3 must target the next set (2), got %d", got)
	}
	// Save/load and clone keep the final-set marker.
	raw, err := json.Marshal(tc.State())
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	var loaded game.State
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	if loaded.LNERFinalRound != 2 || loaded.Clone().LNERFinalRound != 2 {
		t.Errorf("LNERFinalRound lost across save/load/clone: loaded %d clone %d",
			loaded.LNERFinalRound, loaded.Clone().LNERFinalRound)
	}
	// Undo restores it too.
	tc.Execute("undo")
	if tc.State().LNERFormed || tc.State().LNERFinalRound != 0 {
		t.Fatalf("undo lner: formed %v finalRound %d",
			tc.State().LNERFormed, tc.State().LNERFinalRound)
	}
	mustSucceed(t, tc, "lner")

	mustSucceed(t, tc, "next SR")
	if tc.State().GameOver {
		t.Fatal("LNER entered in OR 1.3 must not end the game at the next SR")
	}
	mustSucceed(t, tc, "next OR") // OR 2.1
	mustSucceed(t, tc, "next OR") // OR 2.2
	mustSucceed(t, tc, "next OR") // OR 2.3
	if tc.State().GameOver {
		t.Fatal("the game must not end before the full final OR set has been played")
	}
	mustSucceed(t, tc, "next SR")
	if !tc.State().GameOver {
		t.Fatal("the game must end after the final OR set (OR 2.3)")
	}

	// Entered after next SR: the upcoming set is the final one (ends after
	// OR 2.3).
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "next OR")
	mustSucceed(t, tc2, "next OR")
	mustSucceed(t, tc2, "next OR")
	mustSucceed(t, tc2, "next SR")
	mustSucceed(t, tc2, "lner")
	if got := tc2.State().LNERFinalRound; got != 2 {
		t.Errorf("LNER entered after next SR targets set 2, got %d", got)
	}
	mustSucceed(t, tc2, "next OR") // OR 2.1
	mustSucceed(t, tc2, "next OR") // OR 2.2
	if tc2.State().GameOver {
		t.Fatal("LNER after next SR must not end before OR 2.3")
	}
	mustSucceed(t, tc2, "next OR") // OR 2.3
	mustSucceed(t, tc2, "next SR")
	if !tc2.State().GameOver {
		t.Fatal("LNER entered after next SR must end after OR 2.3")
	}
}

// 6.3: the director changes when a sale leaves another player strictly larger,
// even if the outgoing director keeps 30% or more. Equal holdings keep it.
func Test1862AuditDirectorChangesWhileKeepingThree(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ECR par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 ECR @100")            // Bob 2, float
	mustSucceed(t, tc, "Alice buys 2 ECR @100 from ECR") // Alice 5
	mustSucceed(t, tc, "Bob buys 2 ECR @100 from ECR")   // Bob 4
	mustSucceed(t, tc, "Alice sells 2 ECR")              // Alice 3, Bob 4
	state := tc.State()
	if state.GetSharesHeld("ALICE", "ECR") != 3 || state.GetSharesHeld("BOB", "ECR") != 4 {
		t.Fatalf("holdings: Alice %d Bob %d",
			state.GetSharesHeld("ALICE", "ECR"), state.GetSharesHeld("BOB", "ECR"))
	}
	if got := state.Companies["ECR"].President; got != "BOB" {
		t.Errorf("Alice 5 sells 2 (keeps 3), Bob 4 must be director; got %q", got)
	}

	// Equal holdings do not change the director.
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "ECR par 100 Alice")
	mustSucceed(t, tc2, "Bob buys 2 ECR @100")
	mustSucceed(t, tc2, "Alice buys 2 ECR @100 from ECR") // Alice 5
	mustSucceed(t, tc2, "Bob buys 1 ECR @100 from ECR")   // Bob 3
	mustSucceed(t, tc2, "Alice sells 2 ECR")              // Alice 3, Bob 3
	if got := tc2.State().Companies["ECR"].President; got != "ALICE" {
		t.Errorf("equal holdings must not change the director: got %q", got)
	}
}

// 7.13: redeem one own share per OR from the pool at market price, paid by the
// treasury, no price move; redeemed shares pay dividends to the company and
// are distinct from unsold chartered IPO stock.
func Test1862AuditRedeemShare(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ECR par 74 Alice") // chartered; Alice 3, IPO 7
	mustSucceed(t, tc, "Bob buys 2 ECR @74")
	state := tc.State()
	ecr := state.Companies["ECR"]
	if ecr.Cash != 560 { // 10*74 - 3*60
		t.Fatalf("float treasury: want 560, got %d", ecr.Cash)
	}
	mustSucceed(t, tc, "Bob sells 2 ECR") // pool 2, price 74 -> 68 (2 spaces down)
	if ecr.Value != 68 || state.GetPoolShares("ECR") != 2 {
		t.Fatalf("setup: price %d pool %d", ecr.Value, state.GetPoolShares("ECR"))
	}
	mustSucceed(t, tc, "next OR")
	cashBefore := ecr.Cash
	mustSucceed(t, tc, "ECR buys 1 ECR from pool")
	if ecr.Cash != cashBefore-68 {
		t.Errorf("redemption cost: want -68, got %+d", ecr.Cash-cashBefore)
	}
	if state.GetPoolShares("ECR") != 1 || state.GetSharesHeld(game.RedeemedOwner, "ECR") != 1 {
		t.Errorf("redemption holdings: pool %d redeemed %d",
			state.GetPoolShares("ECR"), state.GetSharesHeld(game.RedeemedOwner, "ECR"))
	}
	if ecr.Value != 68 {
		t.Errorf("redemption must not move the price: got %d", ecr.Value)
	}
	// Second redemption in the same OR is refused.
	mustRefuse(t, tc, "ECR buys 1 ECR from pool", "already redeemed")

	// Redeemed share pays dividends to the company; the five unsold IPO shares
	// pay nothing. revenue 100 dividend -> 10/share: Alice 3 shares +30,
	// redeemed 1 share +10 to ECR, IPO 5 +0.
	aliceBefore := state.Players["ALICE"].Cash
	res := mustSucceed(t, tc, "ECR revenue 100 dividend")
	if got := state.Players["ALICE"].Cash - aliceBefore; got != 30 {
		t.Errorf("Alice dividend: want 30, got %d", got)
	}
	if got := ecr.Cash - (cashBefore - 68); got != 10 {
		t.Errorf("company dividend on redeemed share: want 10, got %d", got)
	}
	if !has1862(res, "ECR +£10") {
		t.Errorf("redeemed-share payout should be reported: %v", res.Effects)
	}
	// State/clone/undo survive the redeemed holding.
	if tc.State().Clone().GetSharesHeld(game.RedeemedOwner, "ECR") != 1 {
		t.Error("clone lost the redeemed share")
	}
	priceBefore := ecr.Value
	cashBeforeSale := ecr.Cash
	mustSucceed(t, tc, "ECR sells 1 ECR flat")
	if ecr.Value != priceBefore {
		t.Errorf("flat company sale moved the price: %d -> %d", priceBefore, ecr.Value)
	}
	if ecr.Cash != cashBeforeSale+priceBefore {
		t.Errorf("redeemed share sale proceeds: want +%d, got %+d", priceBefore, ecr.Cash-cashBeforeSale)
	}
	if state.GetSharesHeld(game.RedeemedOwner, "ECR") != 0 || state.GetPoolShares("ECR") != 2 {
		t.Errorf("after selling redeemed share: redeemed %d pool %d",
			state.GetSharesHeld(game.RedeemedOwner, "ECR"), state.GetPoolShares("ECR"))
	}
	tc.Execute("undo")
	if tc.State().GetSharesHeld(game.RedeemedOwner, "ECR") != 1 {
		t.Error("undo did not restore the redeemed share")
	}
}

// 6.5.4: flotation at 50% bought from IPO or company; pool shares count.
func Test1862AuditFloatCountsPoolShares(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ECR par 74 Alice") // chartered Alice 3, IPO 7
	mustSucceed(t, tc, "Bob buys 1 ECR @74")
	state := tc.State()
	ecr := state.Companies["ECR"]
	mustSucceed(t, tc, "Bob sells 1 ECR") // players 3, pool 1: still 4 bought
	if ecr.Floated {
		t.Fatal("30% players + 10% pool is only 40% — must not float yet")
	}
	// Alice buys one more from the IPO: players 4 + pool 1 = 50% -> floats.
	res := mustSucceed(t, tc, "Alice buys 1 ECR @74")
	if !ecr.Floated {
		t.Fatal("players 4 + pool 1 = 50% must float the company")
	}
	if ecr.Cash != 740-180 { // 10*74 - 3*60 = 560
		t.Errorf("chartered float treasury: want 560 (bank pays 740, tokens 180), got %d", ecr.Cash)
	}
	if !has1862(res, "740") {
		t.Errorf("float effect should report the 740 capitalization: %v", res.Effects)
	}
}

// Company share sales: flat leaves the price unchanged, no price fall before
// the float or after the LNER, full price even when trainless (7.11.1).
func Test1862AuditCompanyShareSales(t *testing.T) {
	// Flat sale at 74 leaves 74.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ESR par 74 Alice unchartered")
	mustSucceed(t, tc, "Alice buys 2 ESR") // floats, price 74
	mustSucceed(t, tc, "next OR")
	state := tc.State()
	esr := state.Companies["ESR"]
	cashBefore := esr.Cash
	mustSucceed(t, tc, "ESR sells 1 ESR @37 flat")
	if esr.Value != 74 || esr.MarketPos != idx1862(t, 74) {
		t.Errorf("flat company sale left price %d at %v; want 74", esr.Value, esr.MarketPos)
	}
	if esr.Cash != cashBefore+37 {
		t.Errorf("flat company sale cash: want +37, got %+d", esr.Cash-cashBefore)
	}
	// Non-flat company sale still drops one space per share at full price, even
	// when trainless.
	mustSucceed(t, tc, "ESR trainless")
	cashBefore = esr.Cash
	mustSucceed(t, tc, "ESR sells 1 ESR")
	if esr.Value != 71 {
		t.Errorf("company sale after float: want 71, got %d", esr.Value)
	}
	if esr.Cash != cashBefore+74 {
		t.Errorf("company sale proceeds must be full price 74 (7.11.1), got %+d", esr.Cash-cashBefore)
	}
	// After the LNER a company sale does not lower the price.
	mustSucceed(t, tc, "lner")
	priceBefore := esr.Value
	cashBefore = esr.Cash
	mustSucceed(t, tc, "ESR sells 1 ESR")
	if esr.Value != priceBefore {
		t.Errorf("company sale after LNER moved the price: %d -> %d", priceBefore, esr.Value)
	}
	if esr.Cash != cashBefore+priceBefore {
		t.Errorf("company sale after LNER proceeds: want +%d, got %+d", priceBefore, esr.Cash-cashBefore)
	}

	// Before the float the price does not fall either.
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "ESR par 74 Alice unchartered") // unfloated, 7 treasury
	esr2 := tc2.State().Companies["ESR"]
	mustSucceed(t, tc2, "ESR sells 1 ESR @74")
	if esr2.Value != 74 {
		t.Errorf("company sale before float moved the price: got %d", esr2.Value)
	}
	if tc2.State().GetPoolShares("ESR") != 1 {
		t.Errorf("pre-float company sale pool: got %d", tc2.State().GetPoolShares("ESR"))
	}
}

// 6.3: ties for director go to the tied player closest to the previous
// director's left, not alphabetically.
func Test1862AuditDirectorTieSeatingOrder(t *testing.T) {
	tc := new1862(t, "Zed", "Mia", "Yan", "Ann")
	mustSucceed(t, tc, "ESR par 74 Zed unchartered") // Zed 3
	mustSucceed(t, tc, "Mia buys 3 ESR")             // Mia 3
	mustSucceed(t, tc, "Ann buys 3 ESR")             // Ann 3
	mustSucceed(t, tc, "Zed sells 3 ESR")            // Zed 0; Mia/Ann tied at 3
	state := tc.State()
	if state.GetSharesHeld("MIA", "ESR") != 3 || state.GetSharesHeld("ANN", "ESR") != 3 {
		t.Fatalf("tie setup: Mia %d Ann %d",
			state.GetSharesHeld("MIA", "ESR"), state.GetSharesHeld("ANN", "ESR"))
	}
	if got := state.Companies["ESR"].President; got != "MIA" {
		t.Errorf("tie must go to Mia (closest to Zed's left): got %q", got)
	}
}

// 6.3: part-exchange of the director certificate counts ordinary certificates
// in the pool AND already held.
func Test1862AuditPartialDirectorCertificateExchange(t *testing.T) {
	// Director 4 (cert + 1 ordinary), pool 1, no other holder with 30%:
	// selling 2 leaves 2, needing 2 ordinary certificates: 1 held + 1 pool.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ECR par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 ECR @100")            // float
	mustSucceed(t, tc, "Alice buys 1 ECR @100 from ECR") // Alice 4, Bob 2
	mustSucceed(t, tc, "Bob sells 1 ECR")                // pool 1, Bob 1
	res := mustSucceed(t, tc, "Alice sells 2 ECR")       // Alice 2
	state := tc.State()
	if state.GetSharesHeld("ALICE", "ECR") != 2 || state.GetPoolShares("ECR") != 3 {
		t.Errorf("partial exchange sale: Alice %d pool %d",
			state.GetSharesHeld("ALICE", "ECR"), state.GetPoolShares("ECR"))
	}
	if state.Companies["ECR"].President != "" || !state.Companies["ECR"].Receivership {
		t.Errorf("bankrupting the certificate enters receivership: president %q receivership %v",
			state.Companies["ECR"].President, state.Companies["ECR"].Receivership)
	}
	_ = res

	// Same holding with an empty pool: refused (example in 6.3).
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "ECR par 100 Alice")
	mustSucceed(t, tc2, "Bob buys 2 ECR @100")
	mustSucceed(t, tc2, "Alice buys 1 ECR @100 from ECR") // Alice 4, Bob 2, pool 0
	mustRefuse(t, tc2, "Alice sells 2 ECR", "director certificate")

	// Cert only (3), pool 1, selling 1 leaves 2 needing 2 ordinary: only 1
	// available -> refused.
	tc3 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc3, "ECR par 100 Alice")
	mustSucceed(t, tc3, "Bob buys 2 ECR @100") // float; Alice 3, Bob 2
	mustSucceed(t, tc3, "Bob sells 1 ECR")     // pool 1, Bob 1
	mustRefuse(t, tc3, "Alice sells 1 ECR", "director certificate")
	// Pool 2 makes keeping 2 ordinary certificates possible: allowed.
	mustSucceed(t, tc3, "next SR")
	mustSucceed(t, tc3, "Bob sells 1 ECR") // pool 2, Bob 0
	mustSucceed(t, tc3, "Alice sells 1 ECR")
}

// 7.8.6: the Hudson manoeuvre allows revenue of exactly 10.
func Test1862AuditHudsonTenIsLegal(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "WNR par 68 Alice")
	mustSucceed(t, tc, "Bob buys 2 WNR @68")
	mustSucceed(t, tc, "Bob buys 5 WNR @68 from WNR") // Alice 3, Bob 7, all ten
	state := tc.State()
	wnr := state.Companies["WNR"]
	// price 68, revenue 10 -> delta 60 (rounded up to next 10), total 70 = 7/share.
	aliceBefore := state.Players["ALICE"].Cash
	bobBefore := state.Players["BOB"].Cash
	res := mustSucceed(t, tc, "WNR hudson 10")
	if wnr.Cash != 500-60 {
		t.Errorf("Hudson 10 treasury: want 440, got %d", wnr.Cash)
	}
	if state.Players["ALICE"].Cash-aliceBefore != 21 || state.Players["BOB"].Cash-bobBefore != 49 {
		t.Errorf("Hudson 10 payouts: Alice %d Bob %d (want 21/49)",
			state.Players["ALICE"].Cash-aliceBefore, state.Players["BOB"].Cash-bobBefore)
	}
	if wnr.Value != 74 {
		t.Errorf("Hudson 10 price from 68: want 74, got %d", wnr.Value)
	}
	if !has1862(res, "60") || !has1862(res, "70") {
		t.Errorf("Hudson 10 effects: %v / %q", res.Effects, res.Message)
	}
	mustRefuse(t, tc, "WNR hudson 9", "£10 or more")
}

// 4.1: a chartered `par ... bid` (Parliament) does not move the priority deal;
// ordinary share purchases still do.
func Test1862AuditParliamentDoesNotMovePriorityDeal(t *testing.T) {
	tc := new1862(t, "Alice", "Bob", "Cat")
	state := tc.State()
	if state.PriorityDeal != "ALICE" {
		t.Fatalf("initial priority deal: want ALICE, got %q", state.PriorityDeal)
	}
	mustSucceed(t, tc, "ECR par 90 Bob bid 5")
	if got := tc.State().PriorityDeal; got != "ALICE" {
		t.Errorf("charter bid must not move the priority deal: got %q, want ALICE", got)
	}
	mustSucceed(t, tc, "Bob buys 2 ECR @90") // ordinary purchase
	if got := tc.State().PriorityDeal; got != "CAT" {
		t.Errorf("ordinary share purchase must move the priority deal left of Bob (CAT): got %q", got)
	}
}

// 7.1/4.2: the market marker goes to the bottom of its price stack when the
// company operates (even without a price move) and when it moves; a chartered
// marker is placed at flotation, not par.
func Test1862AuditMarkerBottomOnOperateAndFloat(t *testing.T) {
	// Chartered NE is parred at 90 first but floats after IB: at float its
	// marker goes below IB's, so IB operates first.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "NE par 90 Alice") // chartered, marker not placed until float
	if ms := tc.State().Companies["NE"].MarketSince; ms != 0 {
		t.Errorf("chartered marker must not be stamped at par: MarketSince %d", ms)
	}
	mustSucceed(t, tc, "IB par 90 Bob unchartered") // unchartered marker at 90
	mustSucceed(t, tc, "Bob buys 2 IB")             // IB floats
	mustSucceed(t, tc, "Alice buys 2 NE @90")       // NE floats last
	if ms := tc.State().Companies["NE"].MarketSince; ms == 0 {
		t.Error("chartered marker must be stamped when it floats")
	}
	mustSucceed(t, tc, "next OR")
	queue := tc.State().ORQueue
	if len(queue) != 2 || queue[0] != "IB" || queue[1] != "NE" {
		t.Errorf("chartered marker placed at float: order want [IB NE], got %v", queue)
	}

	// IB withholds and falls 100 -> 90 while NE is already at 90, then NE pays
	// 50 without moving: NE operates and goes to the bottom, so next OR runs
	// IB then NE.
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "NE par 90 Alice unchartered")
	mustSucceed(t, tc2, "Alice buys 2 NE") // floats at 90
	mustSucceed(t, tc2, "IB par 100 Bob unchartered")
	mustSucceed(t, tc2, "Bob buys 2 IB") // floats at 100
	mustSucceed(t, tc2, "next OR")
	if q := tc2.State().ORQueue; len(q) != 2 || q[0] != "IB" || q[1] != "NE" {
		t.Fatalf("setup OR queue: want [IB NE], got %v", q)
	}
	mustSucceed(t, tc2, "IB revenue 50 keep") // 100 -> 90
	mustSucceed(t, tc2, "IB done")
	mustSucceed(t, tc2, "NE dividends 50") // 50 < 90: stays 90
	mustSucceed(t, tc2, "NE done")
	if tc2.State().Companies["IB"].Value != 90 || tc2.State().Companies["NE"].Value != 90 {
		t.Fatalf("both must be at 90: IB %d NE %d",
			tc2.State().Companies["IB"].Value, tc2.State().Companies["NE"].Value)
	}
	mustSucceed(t, tc2, "next OR")
	if q := tc2.State().ORQueue; len(q) != 2 || q[0] != "IB" || q[1] != "NE" {
		t.Errorf("next OR order: want [IB NE], got %v", q)
	}
}

// ---------------------------------------------------------------------------
// Batch 2 of the 2026-12 rules audit: mergers, acquisitions and changes.
// ---------------------------------------------------------------------------

// 5.2.4/5.2.6 Example #1: options resolve player by player in seating order;
// Linda declines (the bank pays her 67 and the share enters the pool) before
// the N&E acts, so the N&E swaps its option for that share and redeems it for
// 67. Final N&E holdings: Richard 5, Emma 2, Peter 1, Linda 0, N&E 2, pool 0.
func Test1862AuditMergerExample1(t *testing.T) {
	in := game.MergerInput1862{
		Type:       "merge",
		Originator: "N&E",
		NewPrice:   134,
		Players: map[string]bool{
			"RICHARD": true, "EMMA": true, "PETER": true, "LINDA": true,
		},
		Holders: []string{"RICHARD", "EMMA", "PETER", "LINDA", "N&E"},
		Survivor: game.MergerParty1862{
			Name: "N&E", Price: 90, President: "RICHARD",
			Holders: map[string]int{"RICHARD": 4, "EMMA": 3, "PETER": 1, "N&E": 2},
		},
		Nonsurvivor: game.MergerParty1862{
			Name: "WStI", Price: 90,
			// The WStI IPO share is already in the pool after 5.2.2:
			// original pool 1 + IPO 1 = 2; its charter still holds 1.
			Holders: map[string]int{
				"RICHARD": 5, "PETER": 1, "LINDA": 1, "WStI": 1, game.PoolOwner: 2,
			},
		},
		OptionChoices: map[string]string{
			"RICHARD": "redeem", "EMMA": "redeem", "LINDA": "sell", "N&E": "redeem",
		},
	}
	res, msg := game.ExchangeMerger1862(in)
	if msg != "" {
		t.Fatalf("Example #1 exchange refused: %s", msg)
	}
	want := map[string]int{"RICHARD": 5, "EMMA": 2, "PETER": 1, "N&E": 2}
	total := 0
	for owner, count := range res.SurvivorHoldings {
		total += count
		if want[owner] != count {
			t.Errorf("holding %s: want %d, got %d (all %v)", owner, want[owner], count, res.SurvivorHoldings)
		}
	}
	for owner, count := range want {
		if res.SurvivorHoldings[owner] != count {
			t.Errorf("missing holding %s: want %d, got %v", owner, count, res.SurvivorHoldings)
		}
	}
	if total != 10 {
		t.Errorf("survivor shares: want 10 in total, got %d (%v)", total, res.SurvivorHoldings)
	}
	if res.NonsurvivorPool != 10 {
		t.Errorf("nonsurvivor pool: want 10, got %d", res.NonsurvivorPool)
	}
	// Richard pays 67, Emma pays 67, Linda receives 67 (declines), N&E pays 67.
	for owner, wantCash := range map[string]int{"RICHARD": -67, "EMMA": -67, "LINDA": 67, "N&E": -67} {
		if got := res.Cash[owner]; got != wantCash {
			t.Errorf("cash %s: want %+d, got %+d", owner, wantCash, got)
		}
	}
	for owner, cash := range res.Cash {
		if owner != "RICHARD" && owner != "EMMA" && owner != "LINDA" && owner != "N&E" && cash != 0 {
			t.Errorf("unexpected cash for %s: %d", owner, cash)
		}
	}
}

// 7.5: a merger in which either constituent already operated this OR ends the
// turn; the survivor neither withholds/pays nor moves the price again.
func Test1862AuditMergeAfterOtherOperatedEndsTurn(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "Alice cash +5000")
	mustSucceed(t, tc, "Bob cash +5000")
	// Three corporations so the queue visibly moves on after the merge.
	mustSucceed(t, tc, "NE par 100 Alice unchartered")
	mustSucceed(t, tc, "Alice buys 2 NE")
	mustSucceed(t, tc, "IB par 90 Bob unchartered")
	mustSucceed(t, tc, "Bob buys 2 IB")
	mustSucceed(t, tc, "WNR par 74 Alice unchartered")
	mustSucceed(t, tc, "Alice buys 2 WNR")
	mustSucceed(t, tc, "NE value 110")
	mustSucceed(t, tc, "IB value 90")
	mustSucceed(t, tc, "WNR value 78")
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "NE trainless") // both have a train now
	mustSucceed(t, tc, "IB trainless")
	st := tc.State()
	if st.ActiveCompany != "NE" {
		t.Fatalf("setup active company: want NE, got %q (%v)", st.ActiveCompany, st.ORQueue)
	}
	// NE operates (100 < 110: price does not move) and finishes.
	mustSucceed(t, tc, "NE dividends 100")
	mustSucceed(t, tc, "NE done")
	if st.ActiveCompany != "IB" {
		t.Fatalf("after NE done active: want IB, got %q", st.ActiveCompany)
	}
	ib := st.Companies["IB"]
	ibCash := ib.Cash
	neCash := st.Companies["NE"].Cash
	res := mustSucceed(t, tc, "merge NE + IB")
	if !ib.Done {
		t.Error("a merge where NE already operated must mark IB done for this OR")
	}
	if ib.Value != 142 { // 90 + 110/2 = 145, rounded down to the printed 142
		t.Errorf("IB price after merger: want 142 (no further withhold), got %d", ib.Value)
	}
	if got := ib.Cash; got != ibCash+neCash {
		t.Errorf("IB cash after merger: want only the transferred NE treasury %d, got %d",
			ibCash+neCash, got)
	}
	if has1862(res, "does not run") || has1862(res, "withholds") {
		t.Errorf("ended merger turn must not withhold or pay: %v", res.Effects)
	}
	if st.ActiveCompany != "WNR" {
		t.Errorf("queue must move on to WNR after IB's turn ends: active %q queue %v",
			st.ActiveCompany, st.ORQueue)
	}
}

// 7.14: an acquisition ends the turn without a zero-withhold price drop;
// 90 + 90/2 = 134 must stay 134 (not fall to 122).
func Test1862AuditAcquisitionDoesNotWithholdDrop(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "WNR par 90 Alice")
	mustSucceed(t, tc, "Bob buys 2 WNR @90") // WNR floats at 90
	mustSucceed(t, tc, "ESR par 90 Bob unchartered")
	mustSucceed(t, tc, "Alice buys 2 ESR") // ESR floats at 90
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "WNR trainless") // both have a train now
	mustSucceed(t, tc, "ESR trainless")
	res := mustSucceed(t, tc, "merge WNR + ESR norun by BOB")
	esr := tc.State().Companies["ESR"]
	if esr.Value != 134 || esr.MarketPos != idx1862(t, 134) {
		t.Errorf("acquisition price: want 134, got %d at %v", esr.Value, esr.MarketPos)
	}
	if !esr.Done {
		t.Error("acquisition must mark the survivor done")
	}
	if has1862(res, "withholds") || has1862(res, "does not run") {
		t.Errorf("acquisition must not withhold or move the price again: %v", res.Effects)
	}
}

// 5.2.4/5.2.5: option order and director ties start from the director who
// initiated the merger, even when that company is absorbed.
func Test1862AuditMergerInitiatorOrderAndDirectorTie(t *testing.T) {
	setup := func(t *testing.T) *testutil.Context {
		tc := new1862(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "ESR par 100 Bob")
		mustSucceed(t, tc, "Bob buys 2 ESR @100")
		mustSucceed(t, tc, "Bob buys 1 ESR @100 from ESR") // Bob 6, ESR 4
		mustSucceed(t, tc, "WNR par 100 Alice unchartered")
		mustSucceed(t, tc, "Alice buys 2 WNR")
		mustSucceed(t, tc, "Alice buys 1 WNR") // Alice 6, WNR 4
		mustSucceed(t, tc, "ESR value 100")
		mustSucceed(t, tc, "WNR value 100")
		return tc
	}

	// Explicit initiator: Alice directs the absorbed WNR, yet choice of ESR as
	// survivor. Her tie on 3 shares beats Bob's, and the holders order starts at
	// Alice.
	tc := setup(t)
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "merge WNR + ESR by ALICE")
	st := tc.State()
	if got := st.Companies["ESR"].President; got != "ALICE" {
		t.Errorf("5.2.5 tie must go to the initiating director ALICE, got %q", got)
	}

	// No initiator and no company in its turn: the command must refuse and name
	// the optional syntax.
	tc2 := setup(t)
	mustSucceed(t, tc2, "next OR")
	mustSucceed(t, tc2, "ESR done")
	mustSucceed(t, tc2, "WNR done")
	mustRefuse(t, tc2, "merge WNR + ESR", "by <player>")
	mustSucceed(t, tc2, "merge WNR + ESR by ALICE")

	// During an OR the active company's director is derived without an
	// argument (WNR is active and absorbed into ESR; Alice still initiates).
	tc3 := setup(t)
	mustSucceed(t, tc3, "WNR value 110")
	mustSucceed(t, tc3, "next OR")
	if tc3.State().ActiveCompany != "WNR" {
		t.Fatalf("setup active: want WNR, got %q", tc3.State().ActiveCompany)
	}
	mustSucceed(t, tc3, "merge WNR + ESR")
	if got := tc3.State().Companies["ESR"].President; got != "ALICE" {
		t.Errorf("active-company director ALICE initiates and wins the tie, got %q", got)
	}
}

// 5.2.4 director options: at market price 74 the 30/40/50% options sell for
// 111/148/185 in total; the suggested command, copied verbatim, must run and
// pay exactly that (redeem values 111/74/37).
func Test1862AuditDirectorOptionCommandAmounts(t *testing.T) {
	cases := []struct {
		percent    int
		buyExtra   int
		wantSell   int
		wantRedeem int
	}{
		{30, 0, 111, 111},
		{40, 1, 148, 74},
		{50, 2, 185, 37},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%d%%", c.percent), func(t *testing.T) {
			tc := new1862(t, "Alice", "Bob")
			mustSucceed(t, tc, "ECR par 74 Alice unchartered")
			for i := 0; i < c.buyExtra; i++ {
				mustSucceed(t, tc, "Alice buys 1 ECR @74 from ECR")
			}
			res := mustSucceed(t, tc, "ECR refinance")
			var line string
			for _, effect := range res.Effects {
				if strings.Contains(effect, "ALICE keeps a") && strings.Contains(effect, "sell for £") {
					line = effect
					break
				}
			}
			if line == "" {
				t.Fatalf("no Alice option line in %v", res.Effects)
			}
			if !strings.Contains(line, fmt.Sprintf("sell for £%d", c.wantSell)) ||
				!strings.Contains(line, fmt.Sprintf("redeem for £%d", c.wantRedeem)) {
				t.Errorf("option line amounts: want sell %d / redeem %d, got %q", c.wantSell, c.wantRedeem, line)
			}
			cmd := firstBacktickCommand(t, line)
			before := tc.State().Players["ALICE"].Cash
			mustSucceed(t, tc, cmd)
			if got := tc.State().Players["ALICE"].Cash - before; got != c.wantSell {
				t.Errorf("suggested command %q paid %d, want %d in total", cmd, got, c.wantSell)
			}
			if got := tc.State().GetSharesHeld("ALICE", "ECR"); got != 0 {
				t.Errorf("suggested sale %q removed the wrong number of shares: Alice still holds %d", cmd, got)
			}
		})
	}
}

func firstBacktickCommand(t *testing.T, line string) string {
	t.Helper()
	start := strings.Index(line, "(`")
	if start < 0 {
		t.Fatalf("no suggested command in %q", line)
	}
	rest := line[start+2:]
	end := strings.Index(rest, "`)")
	if end < 0 {
		t.Fatalf("unterminated suggested command in %q", line)
	}
	return rest[:end]
}

// 5.2.4(3): a non-survivor option share that still cannot be swapped is sold
// at half the new share price rounded UP. At 95, half is 47.5 → 48.
func Test1862AuditForcedOptionSaleRoundsUp(t *testing.T) {
	in := game.MergerInput1862{
		Type: "merge", Originator: "S", NewPrice: 95,
		Players: map[string]bool{"ALICE": true, "BOB": true},
		Holders: []string{"ALICE", "BOB", "S"},
		Survivor: game.MergerParty1862{
			Name: "S", Price: 95, President: "ALICE",
			Holders: map[string]int{"ALICE": 10},
		},
		Nonsurvivor: game.MergerParty1862{
			Name: "N", Price: 95, President: "BOB",
			// Alice returns all 9 N shares, leaving no survivor share in the
			// pool or after Bob; Bob's odd N share cannot be swapped.
			Holders: map[string]int{"ALICE": 9, "BOB": 1},
		},
	}
	res, msg := game.ExchangeMerger1862(in)
	if msg != "" {
		t.Fatalf("exchange refused: %s", msg)
	}
	if got := res.Cash["BOB"]; got != 48 {
		t.Errorf("forced option sale at price 95: want 48 (ceil 47.5), got %d", got)
	}
	total := 0
	for _, count := range res.SurvivorHoldings {
		total += count
	}
	if total != 10 {
		t.Errorf("survivor shares: want 10, got %d (%v)", total, res.SurvivorHoldings)
	}
}

// 7.13 consequence: shares under REDEEMED are held by the company. Every walk
// of holders or the company's own shares must count them, nothing may create
// or lose shares (10 in total), and closing/bankruptcy removes them.
func Test1862AuditRedeemedSharesAcrossOperations(t *testing.T) {
	setup := func(t *testing.T, withCarol bool) *testutil.Context {
		t.Helper()
		tc := new1862(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "Alice cash +5000")
		mustSucceed(t, tc, "Bob cash +5000")
		mustSucceed(t, tc, "Carol cash +5000")
		mustSucceed(t, tc, "ECR par 90 Alice") // chartered: Alice 3, IPO 7
		mustSucceed(t, tc, "Bob buys 2 ECR @90")
		if withCarol {
			mustSucceed(t, tc, "Carol buys 1 ECR @90")
		}
		mustSucceed(t, tc, "Bob sells 2 ECR")
		if withCarol {
			mustSucceed(t, tc, "Carol sells 1 ECR")
		}
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "ECR buys 1 ECR from pool")
		if got := tc.State().GetSharesHeld(game.RedeemedOwner, "ECR"); got != 1 {
			t.Fatalf("setup redeemed shares: want 1, got %d", got)
		}
		if got := tc.State().GetTotalSharesHeld("ECR"); got != 10 {
			t.Fatalf("setup total shares: want 10, got %d", got)
		}
		return tc
	}

	t.Run("refinance", func(t *testing.T) {
		tc := setup(t, false)
		mustSucceed(t, tc, "ECR refinance")
		if got := tc.State().GetTotalSharesHeld("ECR"); got != 10 {
			t.Errorf("after refinance: want 10 shares, got %d", got)
		}
	})
	t.Run("lner", func(t *testing.T) {
		tc := setup(t, false)
		mustSucceed(t, tc, "lner")
		st := tc.State()
		if got := st.GetTotalSharesHeld("ECR"); got != 10 {
			t.Errorf("after LNER: want 10 shares, got %d", got)
		}
		if got := st.GetSharesHeld(game.RedeemedOwner, "ECR"); got != 1 {
			t.Errorf("LNER must not move redeemed shares as IPO stock: got %d redeemed", got)
		}
		if got := st.GetSharesHeld("ECR", "ECR"); got != 0 {
			t.Errorf("LNER must move the 5 unsold chartered IPO shares: company still has %d", got)
		}
	})
	t.Run("receivership", func(t *testing.T) {
		tc := setup(t, true)
		mustSucceed(t, tc, "ECR dividends 90") // does not move the price at 90? just record
		mustSucceed(t, tc, "next SR")
		mustSucceed(t, tc, "Alice sells 1 ECR")
		state := tc.State()
		ecr := state.Companies["ECR"]
		if !ecr.Receivership || ecr.President != "" {
			t.Errorf("sale below 30%% must enter receivership: president %q receivership %v",
				ecr.President, ecr.Receivership)
		}
		if got := state.GetTotalSharesHeld("ECR"); got != 10 {
			t.Errorf("after receivership: want 10 shares, got %d", got)
		}
		if got := state.GetSharesHeld(game.RedeemedOwner, "ECR"); got != 1 {
			t.Errorf("receivership must keep the company's redeemed share: got %d", got)
		}
	})
	t.Run("bankrupt", func(t *testing.T) {
		tc := setup(t, false)
		mustSucceed(t, tc, "ECR bankrupt")
		st := tc.State()
		if got := st.GetTotalSharesHeld("ECR"); got != 0 {
			t.Errorf("bankruptcy must clear all shares including redeemed: got %d", got)
		}
		if got := st.GetSharesHeld(game.RedeemedOwner, "ECR"); got != 0 {
			t.Errorf("bankruptcy left redeemed shares: %d", got)
		}
	})
	t.Run("close", func(t *testing.T) {
		tc := setup(t, false)
		mustSucceed(t, tc, "close ECR")
		st := tc.State()
		if _, ok := st.Companies["ECR"]; ok {
			t.Error("close must delete ECR")
		}
		if got := st.GetTotalSharesHeld("ECR"); got != 0 {
			t.Errorf("close must clear all shares including redeemed: got %d", got)
		}
		if got := st.GetSharesHeld(game.RedeemedOwner, "ECR"); got != 0 {
			t.Errorf("close left redeemed shares: %d", got)
		}
	})
	t.Run("final scoring", func(t *testing.T) {
		tc := setup(t, false)
		mustSucceed(t, tc, "end_game")
		st := tc.State()
		if _, ok := st.FinalScores["REDEEMED"]; ok {
			t.Errorf("REDEEMED must not score as a player: %v", st.FinalScores)
		}
		if len(st.FinalScores) != 3 {
			t.Errorf("final scores must list only the players: %v", st.FinalScores)
		}
		if got := st.GetTotalSharesHeld("ECR"); got != 10 {
			t.Errorf("scoring must not change share totals: got %d", got)
		}
	})
	t.Run("merger service keeps shares", func(t *testing.T) {
		tc := setup(t, false)
		mustSucceed(t, tc, "WNR par 90 Bob")
		mustSucceed(t, tc, "Alice buys 2 WNR @90") // WNR floats
		mustSucceed(t, tc, "merge ECR + WNR by ALICE")
		st := tc.State()
		if got := st.GetTotalSharesHeld("WNR"); got != 10 {
			t.Errorf("merged survivor total shares: want 10, got %d", got)
		}
		if got := st.GetTotalSharesHeld("ECR"); got != 0 {
			t.Errorf("absorbed shares must be cleared: got %d", got)
		}
		redeemed := st.GetSharesHeld(game.RedeemedOwner, "WNR")
		mustSucceed(t, tc, "lner")
		if got := st.GetSharesHeld(game.RedeemedOwner, "WNR"); got != redeemed {
			t.Errorf("LNER moved merged company treasury shares as IPO: %d -> %d", redeemed, got)
		}
		if got := st.GetTotalSharesHeld("WNR"); got != 10 {
			t.Errorf("after LNER merged survivor total shares: want 10, got %d", got)
		}
	})
	t.Run("merger and acquisition", func(t *testing.T) {
		cases := []struct {
			name string
			typ  string
			surv game.MergerParty1862
			non  game.MergerParty1862
		}{
			{
				name: "unchartered survivor and absorbed with redeemed shares",
				typ:  "merge",
				surv: game.MergerParty1862{Name: "S", Price: 100, President: "BOB",
					Holders: map[string]int{"BOB": 5, "S": 4, game.RedeemedOwner: 1}},
				non: game.MergerParty1862{Name: "N", Price: 100, President: "ALICE",
					Holders: map[string]int{"ALICE": 5, "N": 4, game.RedeemedOwner: 1}},
			},
			{
				name: "chartered absorbed redeemed share and survivor",
				typ:  "merge",
				surv: game.MergerParty1862{Name: "S", Price: 100, President: "BOB", Chartered: true,
					Holders: map[string]int{"BOB": 5, "S": 4, game.RedeemedOwner: 1}},
				non: game.MergerParty1862{Name: "N", Price: 100, President: "ALICE", Chartered: true,
					Holders: map[string]int{"ALICE": 5, "N": 4, game.RedeemedOwner: 1}},
			},
			{
				name: "acquisition with redeemed shares",
				typ:  "acquisition",
				surv: game.MergerParty1862{Name: "S", Price: 100, President: "BOB", Chartered: true,
					Holders: map[string]int{"BOB": 6, "S": 3, game.RedeemedOwner: 1}},
				non: game.MergerParty1862{Name: "N", Price: 100, President: "ALICE",
					Holders: map[string]int{"ALICE": 6, "N": 3, game.RedeemedOwner: 1}},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				res, msg := game.ExchangeMerger1862(game.MergerInput1862{
					Type: tc.typ, Originator: "S", NewPrice: 100,
					Players:  map[string]bool{"ALICE": true, "BOB": true},
					Holders:  []string{"BOB", "ALICE", "S"},
					Survivor: tc.surv, Nonsurvivor: tc.non,
				})
				if msg != "" {
					t.Fatalf("exchange refused: %s", msg)
				}
				total := 0
				for _, count := range res.SurvivorHoldings {
					total += count
				}
				if total != 10 {
					t.Errorf("survivor shares: want 10, got %d (%v)", total, res.SurvivorHoldings)
				}
				if res.NonsurvivorPool != 10 {
					t.Errorf("nonsurvivor pool: want 10, got %d", res.NonsurvivorPool)
				}
				if got := res.SurvivorHoldings[game.RedeemedOwner]; got != 0 {
					t.Errorf("redeemed shares must fold into the company, not remain a third holder: %d", got)
				}
			})
		}
	})
}

// ---------------------------------------------------------------------------
// Batch 2 follow-up: option choices on the merge/refinance commands.
// ---------------------------------------------------------------------------

func stateJSON1862(t *testing.T, st *game.State) string {
	t.Helper()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	return string(raw)
}

func setup1862Example1(t *testing.T, neCash, wstiCash int) *testutil.Context {
	t.Helper()
	tc := new1862(t, "Richard", "Emma", "Peter", "Linda")
	mustSucceed(t, tc, "NE par 90 RICHARD")
	mustSucceed(t, tc, "WSTI par 90 RICHARD")
	st := tc.State()
	st.ClearCompanyShares("NE")
	st.ClearCompanyShares("WSTI")
	// 5.2.6 Example #1 initial holdings.
	st.AddShares("RICHARD", "NE", 4)
	st.AddShares("EMMA", "NE", 3)
	st.AddShares("PETER", "NE", 1)
	st.AddShares(game.RedeemedOwner, "NE", 2)
	st.AddShares("RICHARD", "WSTI", 5)
	st.AddShares("PETER", "WSTI", 1)
	st.AddShares("LINDA", "WSTI", 1)
	st.AddShares(game.RedeemedOwner, "WSTI", 1)
	st.AddShares(game.PoolOwner, "WSTI", 1)
	st.AddShares("WSTI", "WSTI", 1) // one unsold chartered IPO share
	st.Players["RICHARD"].Cash = 100
	st.Players["EMMA"].Cash = 100
	st.Players["PETER"].Cash = 0
	st.Players["LINDA"].Cash = 0
	for _, name := range []string{"NE", "WSTI"} {
		comp := st.Companies[name]
		comp.Floated = true
		comp.Trainless = false
		comp.President = "RICHARD"
		comp.Cash = neCash
		if name == "WSTI" {
			comp.Cash = wstiCash
		}
		comp.Par = 90
		comp.OriginalPar = 90
		comp.Value = 90
		comp.MarketPos = idx1862(t, 90)
	}
	st.RefreshCertCounts()
	// A zero cash command seeds the undo history with the setup state.
	mustSucceed(t, tc, "RICHARD cash +0")
	mustSucceed(t, tc, "next OR")
	return tc
}

func setup1862Example2(t *testing.T) *testutil.Context {
	t.Helper()
	tc := new1862(t, "Helen", "Martin", "Rachel", "Charles")
	mustSucceed(t, tc, "NE par 100 MARTIN")
	mustSucceed(t, tc, "Martin buys 1 NE")
	mustSucceed(t, tc, "Helen buys 1 NE")
	mustSucceed(t, tc, "Charles buys 3 NE")
	mustSucceed(t, tc, "IB par 74 MARTIN unchartered")
	mustSucceed(t, tc, "Martin buys 2 IB")
	mustSucceed(t, tc, "Rachel buys 3 IB")
	mustSucceed(t, tc, "IB trainless") // it has a train, the N&E none
	st := tc.State()
	// Example #2 starts both treasuries empty; the I&B share it sells to the
	// bank later adds exactly £86.
	st.Companies["NE"].Cash = 0
	st.Companies["IB"].Cash = 0
	mustSucceed(t, tc, "NE cash +0")
	mustSucceed(t, tc, "next OR")
	return tc
}

func assertExample1Final1862(t *testing.T, tc *testutil.Context) {
	t.Helper()
	st := tc.State()
	for owner, want := range map[string]int{
		"RICHARD": 5, "EMMA": 2, "PETER": 1, "LINDA": 0,
	} {
		if got := st.GetSharesHeld(owner, "NE"); got != want {
			t.Errorf("Example #1 holding %s: want %d N&E, got %d", owner, want, got)
		}
	}
	if got := st.GetSharesHeld(game.RedeemedOwner, "NE"); got != 2 {
		t.Errorf("Example #1 N&E treasury: want 2, got %d", got)
	}
	if got := st.GetSharesHeld("NE", "NE"); got != 0 {
		t.Errorf("Example #1 chartered survivor must not keep IPO stock: got %d", got)
	}
	if got := st.GetPoolShares("NE"); got != 0 {
		t.Errorf("Example #1 N&E pool: want 0, got %d", got)
	}
	if got := st.GetTotalSharesHeld("NE"); got != 10 {
		t.Errorf("Example #1 N&E shares total: want 10, got %d", got)
	}
	if got := st.GetTotalSharesHeld("WSTI"); got != 0 {
		t.Errorf("Example #1 absorbed WStI shares must be cleared: got %d", got)
	}
	if w := st.Companies["WSTI"]; w == nil || w.Par != 0 || w.Floated || w.President != "" {
		t.Errorf("Example #1 WStI must be back in the starting pool: %+v", w)
	}
	for owner, want := range map[string]int{
		"RICHARD": 33, "EMMA": 33, "PETER": 0, "LINDA": 67,
	} {
		if got := st.Players[owner].Cash; got != want {
			t.Errorf("Example #1 cash %s: want £%d, got £%d", owner, want, got)
		}
	}
	if got := st.Companies["NE"].Cash; got != 53 {
		t.Errorf("Example #1 N&E treasury cash (100+20−67): want £53, got £%d", got)
	}
	if got := st.Companies["NE"].Value; got != 134 || st.Companies["NE"].MarketPos != idx1862(t, 134) {
		t.Errorf("Example #1 new N&E price: want £134 at its cell, got £%d at %v", got, st.Companies["NE"].MarketPos)
	}
}

func Test1862AuditExample1ThroughCommands(t *testing.T) {
	tc := setup1862Example1(t, 100, 20)
	res := mustSucceed(t, tc, "merge WSTI + NE sell LINDA redeem RICHARD EMMA NE")
	assertExample1Final1862(t, tc)
	effects := strings.ToLower(strings.Join(res.Effects, "\n"))
	if strings.Contains(effects, "keeps a") {
		t.Errorf("Example #1 all options were named; no option line expected: %v", res.Effects)
	}
	if strings.Contains(effects, "options are settled in seat order") {
		t.Errorf("Example #1 resolved every option; hint should not appear: %v", res.Effects)
	}
	// WStI restarts and can be parred again with its ten shares back.
	mustSucceed(t, tc, "RICHARD cash +300")
	mustSucceed(t, tc, "WSTI par 90 RICHARD")
	if got := tc.State().GetTotalSharesHeld("WSTI"); got != 10 {
		t.Errorf("restarted WStI shares: want 10, got %d", got)
	}
}

func Test1862AuditExample2ThroughCommands(t *testing.T) {
	tc := setup1862Example2(t)
	st := tc.State()
	// Sanity-check the setup against 5.2.7.
	for _, h := range []struct {
		owner string
		want  int
	}{{"HELEN", 1}, {"MARTIN", 4}, {"CHARLES", 3}, {"NE", 2}} {
		if got := st.GetSharesHeld(h.owner, "NE"); got != h.want {
			t.Fatalf("Example #2 setup N&E %s: want %d, got %d", h.owner, h.want, got)
		}
	}
	for _, h := range []struct {
		owner string
		want  int
	}{{"MARTIN", 5}, {"RACHEL", 3}, {"IB", 2}} {
		if got := st.GetSharesHeld(h.owner, "IB"); got != h.want {
			t.Fatalf("Example #2 setup I&B %s: want %d, got %d", h.owner, h.want, got)
		}
	}
	before := map[string]int{}
	for _, name := range []string{"HELEN", "MARTIN", "RACHEL", "CHARLES"} {
		before[name] = st.Players[name].Cash
	}
	res := mustSucceed(t, tc, "merge IB + NE redeem MARTIN RACHEL CHARLES HELEN")
	st = tc.State()
	for owner, want := range map[string]int{
		"HELEN": 1, "MARTIN": 5, "RACHEL": 2, "CHARLES": 2,
	} {
		if got := st.GetSharesHeld(owner, "NE"); got != want {
			t.Errorf("Example #2 final N&E %s: want %d, got %d", owner, want, got)
		}
	}
	if got := st.GetTotalSharesHeld("NE"); got != 10 {
		t.Errorf("Example #2 N&E shares total: want 10, got %d", got)
	}
	if got := st.GetSharesHeld("NE", "NE"); got != 0 {
		t.Errorf("Example #2 N&E company treasury shares: want 0, got %d", got)
	}
	if got := st.GetPoolShares("NE"); got != 0 {
		t.Errorf("Example #2 N&E pool: want 0, got %d", got)
	}
	if got := st.GetTotalSharesHeld("IB"); got != 0 {
		t.Errorf("Example #2 absorbed I&B shares must be cleared: got %d", got)
	}
	if got := st.Companies["NE"].Value; got != 86 || st.Companies["NE"].MarketPos != idx1862(t, 86) {
		t.Errorf("Example #2 new N&E price: want £86 at its cell, got £%d at %v", got, st.Companies["NE"].MarketPos)
	}
	if got := st.Companies["NE"].Par; got != 82 {
		t.Errorf("Example #2 new N&E par: want £82, got £%d", got)
	}
	if got := st.Companies["NE"].Cash; got != 86 {
		t.Errorf("Example #2 I&B share sale to the bank: want +£86 in treasury, got £%d", got)
	}
	for _, name := range []string{"HELEN", "MARTIN", "RACHEL", "CHARLES"} {
		if got := st.Players[name].Cash - before[name]; got != -43 {
			t.Errorf("Example #2 option redemption %s: want -£43, got %+d", name, got)
		}
	}
	effects := strings.ToLower(strings.Join(res.Effects, "\n"))
	if strings.Contains(effects, "keeps a") {
		t.Errorf("Example #2 all options were resolved; no option line expected: %v", res.Effects)
	}
}

func Test1862AuditMergeChoicesCombinedWithNorunAndBy(t *testing.T) {
	tc := setup1862Example1(t, 100, 20)
	res := mustSucceed(t, tc, "merge WSTI + NE norun sell LINDA by RICHARD redeem RICHARD EMMA NE")
	assertExample1Final1862(t, tc)
	if !has1862(res, "is acquired by") {
		t.Errorf("norun with choices must be an acquisition: %q", res.Message)
	}
	if !tc.State().Companies["NE"].Done {
		t.Error("norun acquisition with choices must mark the survivor done")
	}
}

func Test1862AuditMergeCompanyRedeemUsesCombinedTreasury(t *testing.T) {
	// Neither treasury alone has £67 (30 and 40), but together they do.
	tc := setup1862Example1(t, 30, 40)
	mustSucceed(t, tc, "merge WSTI + NE sell LINDA redeem RICHARD EMMA NE")
	st := tc.State()
	if got := st.Companies["NE"].Cash; got != 3 {
		t.Errorf("combined treasury after paying £67: want £3, got £%d", got)
	}
	if got := st.Players["RICHARD"].Cash; got != 33 {
		t.Errorf("Richard after redeem: want £33, got £%d", got)
	}
}

func Test1862AuditMergeChoiceRefusals(t *testing.T) {
	check := func(t *testing.T, tc *testutil.Context, command, want string) {
		t.Helper()
		before := stateJSON1862(t, tc.State())
		mustRefuse(t, tc, command, want)
		if after := stateJSON1862(t, tc.State()); after != before {
			t.Errorf("%q refusal changed state", command)
		}
	}
	t.Run("unknown holder", func(t *testing.T) {
		tc := setup1862Example1(t, 100, 20)
		check(t, tc, "merge WSTI + NE sell NOBODY", "Unknown holder NOBODY")
	})
	t.Run("holder named twice", func(t *testing.T) {
		tc := setup1862Example1(t, 100, 20)
		check(t, tc, "merge WSTI + NE sell LINDA redeem LINDA", "named twice")
	})
	t.Run("holder has no option", func(t *testing.T) {
		tc := setup1862Example1(t, 100, 20)
		check(t, tc, "merge WSTI + NE sell PETER", "PETER has no option")
	})
	t.Run("player cannot pay redeem", func(t *testing.T) {
		tc := setup1862Example1(t, 100, 20)
		check(t, tc, "merge WSTI + NE redeem LINDA", "LINDA cannot pay 67")
	})
	t.Run("company cannot pay redeem", func(t *testing.T) {
		// Both treasuries together are still £30, short of £67.
		tc := setup1862Example1(t, 10, 20)
		check(t, tc, "merge WSTI + NE sell LINDA redeem RICHARD EMMA NE", "NE cannot pay 67")
	})
}

func Test1862AuditOptionChoiceErrorsStable(t *testing.T) {
	tc := setup1862Example1(t, 100, 20)
	first := ""
	for i := 0; i < 50; i++ {
		res := run1862(t, tc, "merge WSTI + NE sell ZED sell AMY")
		if res.Success {
			t.Fatal("unknown holders must be refused")
		}
		if i == 0 {
			first = res.Message
		} else if res.Message != first {
			t.Fatalf("the same command gives %q and then %q", first, res.Message)
		}
	}
}

func Test1862AuditMergeChoicesUndo(t *testing.T) {
	tc := setup1862Example1(t, 100, 20)
	before := stateJSON1862(t, tc.State())
	mustSucceed(t, tc, "merge WSTI + NE sell LINDA redeem RICHARD EMMA NE")
	mustSucceed(t, tc, "undo")
	if after := stateJSON1862(t, tc.State()); after != before {
		t.Error("undo must restore the full pre-merge state including options choices")
	}
}

func Test1862AuditRefinanceOptionChoices(t *testing.T) {
	setup := func(t *testing.T) *testutil.Context {
		tc := new1862(t, "Alice", "Bob")
		mustSucceed(t, tc, "ESR par 71 Bob unchartered")
		mustSucceed(t, tc, "Bob buys 2 ESR") // Bob 5, ESR 5, floats
		mustSucceed(t, tc, "ESR value 110")
		return tc
	}
	t.Run("redeem", func(t *testing.T) {
		tc := setup(t)
		before := stateJSON1862(t, tc.State())
		bobBefore := tc.State().Players["BOB"].Cash
		res := mustSucceed(t, tc, "ESR refinance redeem BOB")
		st := tc.State()
		if got := st.Players["BOB"].Cash - bobBefore; got != -55 {
			t.Errorf("50%% option redemption at £110: want -£55, got %+d", got)
		}
		if got := st.GetSharesHeld("BOB", "ESR"); got != 3 {
			t.Errorf("Bob after redeeming his option: want 3 ESR, got %d", got)
		}
		if strings.Contains(strings.ToLower(strings.Join(res.Effects, "\n")), "bob keeps a") {
			t.Errorf("redeemed option must not print an unresolved option line: %v", res.Effects)
		}
		mustSucceed(t, tc, "undo")
		if after := stateJSON1862(t, tc.State()); after != before {
			t.Error("undo must restore the pre-refinance state")
		}
	})
	t.Run("unknown holder", func(t *testing.T) {
		tc := setup(t)
		before := stateJSON1862(t, tc.State())
		mustRefuse(t, tc, "ESR refinance sell NOBODY", "Unknown holder NOBODY")
		if stateJSON1862(t, tc.State()) != before {
			t.Error("unknown holder changed state")
		}
	})
	t.Run("holder named twice", func(t *testing.T) {
		tc := setup(t)
		before := stateJSON1862(t, tc.State())
		mustRefuse(t, tc, "ESR refinance redeem BOB redeem BOB", "named twice")
		if stateJSON1862(t, tc.State()) != before {
			t.Error("duplicate holder changed state")
		}
	})
	t.Run("holder has no option", func(t *testing.T) {
		tc := new1862(t, "Alice", "Bob")
		mustSucceed(t, tc, "ESR par 71 Bob unchartered")
		mustSucceed(t, tc, "Bob buys 2 ESR")
		mustSucceed(t, tc, "Alice buys 2 ESR") // 2 -> returns 1, keeps 1, no option
		mustSucceed(t, tc, "ESR value 110")
		before := stateJSON1862(t, tc.State())
		mustRefuse(t, tc, "ESR refinance sell ALICE", "ALICE has no option")
		if stateJSON1862(t, tc.State()) != before {
			t.Error("holder with no option changed state")
		}
	})
	t.Run("cannot pay redeem", func(t *testing.T) {
		tc := setup(t)
		tc.State().Players["BOB"].Cash = 0
		mustSucceed(t, tc, "BOB cash +0")
		before := stateJSON1862(t, tc.State())
		mustRefuse(t, tc, "ESR refinance redeem BOB", "BOB cannot pay 55")
		if stateJSON1862(t, tc.State()) != before {
			t.Error("unaffordable redemption changed state")
		}
	})
}

func Test1862AuditOptionChoiceKeywordHolder(t *testing.T) {
	cases := []struct {
		keyword string
		holder  string
		delta   int
	}{
		{"sell", "Sell", 275},
		{"redeem", "Redeem", -55},
	}
	for _, c := range cases {
		t.Run(c.keyword, func(t *testing.T) {
			tc := new1862(t, "Alice", c.holder)
			mustSucceed(t, tc, fmt.Sprintf("ESR par 71 %s unchartered", c.holder))
			mustSucceed(t, tc, fmt.Sprintf("%s buys 2 ESR", c.holder))
			mustSucceed(t, tc, "ESR value 110")
			before := tc.State().Players[strings.ToUpper(c.holder)].Cash
			res := mustSucceed(t, tc, fmt.Sprintf("ESR refinance %s %s", c.keyword, c.holder))
			if got := tc.State().Players[strings.ToUpper(c.holder)].Cash - before; got != c.delta {
				t.Errorf("holder named %s with %s: want cash %+d, got %+d", c.holder, c.keyword, c.delta, got)
			}
			if strings.Contains(strings.ToLower(strings.Join(res.Effects, "\n")), strings.ToLower(c.holder)+" keeps a") {
				t.Errorf("named holder %s must have its choice applied: %v", c.holder, res.Effects)
			}
		})
	}
}

func Test1862AuditMergeUndecidedOptionsAndHint(t *testing.T) {
	t.Run("no choices", func(t *testing.T) {
		tc := setup1862Example1(t, 100, 20)
		res := mustSucceed(t, tc, "merge WSTI + NE")
		effects := strings.ToLower(strings.Join(res.Effects, "\n"))
		if !strings.Contains(effects, "options are settled in seat order") ||
			!strings.Contains(effects, "`undo`") {
			t.Errorf("unresolved options need the seat-order/undo hint: %v", res.Effects)
		}
		if !strings.Contains(effects, "keeps a") || !strings.Contains(effects, "sells") {
			t.Errorf("unnamed holders must still get option lines with follow-up commands: %v", res.Effects)
		}
	})
	t.Run("one holder named leaves the others unchanged", func(t *testing.T) {
		tc := setup1862Example1(t, 100, 20)
		res := mustSucceed(t, tc, "merge WSTI + NE sell LINDA")
		effects := strings.ToLower(strings.Join(res.Effects, "\n"))
		if !strings.Contains(effects, "options are settled in seat order") {
			t.Errorf("partly resolved options still need the hint: %v", res.Effects)
		}
		if strings.Contains(effects, "linda keeps a") {
			t.Errorf("Linda was named sell and must not keep an option line: %v", res.Effects)
		}
		if !strings.Contains(effects, "richard keeps a") {
			t.Errorf("unnamed Richard must keep his option line: %v", res.Effects)
		}
		if got := tc.State().Players["LINDA"].Cash; got != 67 {
			t.Errorf("Linda named sell: want £67, got £%d", got)
		}
	})
}

func Test1862AuditOptionChoicesAcceptOnlyRedeemOrSell(t *testing.T) {
	in := game.MergerInput1862{
		Type: "refinance", Originator: "A", NewPrice: 110,
		Players: map[string]bool{"ALICE": true},
		Holders: []string{"ALICE", "A"},
		Survivor: game.MergerParty1862{
			Name: "A", Price: 110, President: "ALICE",
			Holders: map[string]int{"ALICE": 3, "A": 7},
		},
		OptionChoices: map[string]string{"ALICE": "pay"},
	}
	if _, msg := game.ExchangeMerger1862(in); !strings.Contains(msg, "must be redeem or sell") {
		t.Errorf("synonym 'pay' must no longer be accepted; got message %q", msg)
	}
}
