package application_test

import (
	"encoding/json"
	"testing"

	"18sh-backend/internal/domain/game"
)

// Batch 1 of the 2026-12 rules audit (share sales, directors, floating, order,
// game end). Expected numbers are worked out from the rulebook, not the old
// code.

// 6.4.1: a company without a train sells its shares at half market value,
// rounded down; the market still drops the normal number of spaces.
func Test1862AuditTrainlessShareSale(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ESR par 74 Alice unchartered") // Alice 3, company 7
	mustSucceed(t, tc, "Alice buys 2 ESR")             // Alice 5, floats
	mustSucceed(t, tc, "ESR trainless")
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
	mustSucceed(t, tc2, "ESR trainless")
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
