package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/testutil"
)

// forceTwoSharePrivatization leaves PRR (2 shares, 2 loans, $0 cash) on 0l
// through an unpayable interest charge. Alice is the president and holds one
// share; Bob holds the other. Return values are the cash positions after the
// interest step.
func forceTwoSharePRR(t *testing.T, tc *testutil.Context) {
	t.Helper()
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	tc.Execute("PRR loan 2")
	tc.Execute("PRR cash -400") // spend the loan proceeds and the share capital
	tc.Execute("next OR")       // 2 loans → $5 rate → owes $10
	tc.Execute("PRR interest")  // cash $0, cap reached → forced liquidation
}

// TestLiquidationSurplusSplit verifies the 0l waterfall with a positive pot:
// debt is paid first, then the remainder splits per share to players only.
func TestLiquidationSurplusSplit(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	forceTwoSharePRR(t, tc)
	tc.Assert().CompanyStatus("PRR", "RED")
	if pos := tc.State().Companies["PRR"].MarketPos; pos != 0 {
		t.Fatalf("interest failure must force the token to 0l, got position %d", pos)
	}

	// A $500 external bid: pot 500 − debt 200 = 300 → $150/share.
	tc.Execute("PRR liquidate 500")

	tc.Assert().
		PlayerCash("ALICE", 5000-100-10+150).
		PlayerCash("BOB", 5000-100+150).
		CompanyCash("PRR", 0).
		CompanyLoans("PRR", 0).
		LoansTaken(0).
		CompanyStatus("PRR", "LIQUIDATED")
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 0 {
		t.Errorf("liquidated company must have no share records, got %d", total)
	}

	// A liquidated corporation re-pars and floats again.
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Assert().CompanyStatus("PRR", "")
	if held := tc.State().GetSharesHeld("PRR", "PRR"); held != 10 {
		t.Errorf("re-parred company must hold its 10 issued shares, got %d", held)
	}
}

// TestLiquidationDeficitFromPresident verifies the president personally covers
// loans × $100 above the pot.
func TestLiquidationDeficitFromPresident(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 4 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR")

	tc.Execute("PRR loan 10")
	tc.Execute("PRR cash -1800") // treasury 0, debt $1000
	tc.Execute("next OR")        // 10 loans → $10 rate → owes $100
	tc.Execute("PRR interest")   // president pays $100; token 0l
	tc.Assert().CompanyStatus("PRR", "RED")

	// B$120 bid: pot 120 − debt 1000 = −880 → the president pays $880.
	tc.Execute("PRR liquidate 120")

	tc.Assert().
		PlayerCash("ALICE", 5000-400-100-880).
		PlayerCash("BOB", 5000-400).
		CompanyStatus("PRR", "LIQUIDATED").
		CompanyLoans("PRR", 0).
		CompanyCash("PRR", 0).
		LoansTaken(0)
}

// TestLiquidationForcedSaleCascade verifies the personal-liability cascade:
// cash first, then forced share sales, then (only if still short) bankruptcy.
func TestLiquidationForcedSaleCascade(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 310")
	tc.Execute("player Bob 5000")

	// Alice's liquid asset: two 5-share B&O certificates at $100.
	tc.Execute("B&O par 100 Bob")
	tc.Execute("B&O float 0 5")
	tc.Execute("Alice buys 2 B&O @100 from B&O") // Alice: $110 left
	tc.Execute("Bob buys 2 B&O @100 from B&O")   // 40% each: Bob keeps the seat

	// PRR: 2 shares, 2 loans, no cash. Interest $10, then liquidation debt
	// $200 — more than her remaining cash, covered by selling both B&O shares.
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR") // Alice: $10 left
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	tc.Execute("PRR loan 2")
	tc.Execute("PRR cash -400")
	tc.Execute("next OR")
	tc.Execute("PRR interest") // $10 personally → Alice $0

	tc.Execute("PRR liquidate 0") // pot 0 − debt 200 → Alice pays $200

	tc.Assert().
		PlayerCash("ALICE", 0). // −$200 + 2 × $100 forced sales
		PlayerShares("ALICE", "B&O", 0).
		President("B&O", "BOB") // Bob's 40% is still the president certificate
}

// TestLiquidationBankruptcy verifies an uncovered deficit bankrupts the
// president. Their other presidencies (T4) move to the pool and are forced to
// 0l, and the game continues while two solvent players remain.
func TestLiquidationBankruptcy(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 500")
	tc.Execute("player Bob 5000")
	tc.Execute("player Carol 5000")

	// Alice is also the (shareless) president of a floated B&O: T4 must
	// liquidate it. Floated is set directly because a float now requires 60%
	// player-held and Alice has no cash to buy up B&O here.
	tc.Execute("B&O par 100 Alice")
	tc.State().Companies["B&O"].Floated = true

	// PRR: 5 shares to Alice, $1000 of debt, no cash. The $100 interest charge
	// is unpayable and Alice has no sellable holdings → bankruptcy.
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR")
	tc.Execute("PRR loan 10")
	tc.Execute("PRR cash -1900")
	tc.Execute("next OR")
	tc.Execute("PRR interest")

	if !tc.State().Players["ALICE"].Bankrupt {
		t.Fatal("ALICE should be bankrupt after an uncovered interest failure")
	}
	tc.Assert().TurnOrder("BOB", "CAROL")
	if pos := tc.State().Companies["B&O"].MarketPos; pos != 0 {
		t.Errorf("bankrupt president's other presidency must be forced to 0l, got position %d", pos)
	}
	tc.Assert().CompanyStatus("B&O", "RED")
	if tc.State().GameOver {
		t.Error("the game must continue while two solvent players remain")
	}
}

// TestAllButOneBankruptEndsGame verifies the bankruptcy end hook.
func TestAllButOneBankruptEndsGame(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 500")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("Bob buys 4 PRR @100 from PRR")
	tc.Execute("PRR loan 10")
	tc.Execute("PRR cash -1900")
	tc.Execute("next OR")
	tc.Execute("PRR interest")

	if !tc.State().GameOver {
		t.Fatal("all-but-one bankruptcy must end the game")
	}
	if winner, got := tc.State().FinalScores["BOB"], tc.State().FinalScores; got == nil || winner != 4600 {
		t.Errorf("unexpected final scores: %v", got)
	}
}

// TestManualRedDirectLiquidation verifies the manual marker: `red` works on an
// unfloated company at any market position and the recorded liquidation settles
// it (no Acquisition Round transition).
func TestManualRedDirectLiquidation(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 100") // unfloated, 10 shares company-held

	res := tc.Service().Execute(mustParse(t, "PRR red"))
	if !res.Success {
		t.Fatalf("manual red must succeed: %s", res.Message)
	}
	tc.Assert().CompanyStatus("PRR", "RED")

	res = tc.Service().Execute(mustParse(t, "PRR red"))
	if !res.Success || !strings.Contains(res.Message, "already marked RED") {
		t.Errorf("idempotent red should be graceful, got success=%v %q", res.Success, res.Message)
	}

	// The liquidation waterfall accepts a RED-marked company regardless of
	// position or float state.
	tc.Execute("PRR liquidate 0")
	tc.Assert().
		CompanyStatus("PRR", "LIQUIDATED").
		CompanyCash("PRR", 0).
		CompanyLoans("PRR", 0)
	if total := tc.State().GetTotalSharesHeld("PRR"); total != 0 {
		t.Errorf("liquidated shell must have no shares, got %d", total)
	}

	// A liquidated shell cannot be marked or unmarked.
	if tc.ExecuteSilent("PRR red") {
		t.Error("red on a liquidated shell must fail")
	}
	if tc.ExecuteSilent("PRR unred") {
		t.Error("unred on a liquidated shell must fail")
	}
}

// TestUnredClearsMarker verifies `unred` clears a mistaken marker so a later
// liquidation no longer treats the company as liquidating.
func TestUnredClearsMarker(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR red")

	tc.Execute("PRR unred")
	tc.Assert().CompanyStatus("PRR", "")

	res := tc.Service().Execute(mustParse(t, "PRR unred"))
	if !res.Success || !strings.Contains(res.Message, "not marked RED") {
		t.Errorf("unred on a non-RED company should be graceful, got success=%v %q", res.Success, res.Message)
	}

	if tc.ExecuteSilent("PRR liquidate 0") {
		t.Error("an unred company must not be liquidatable without 0l/RED")
	}

	// Outside 18USA the marker commands are rejected.
	legacy := testutil.NewContext(t)
	legacy.Execute("variant 1830")
	legacy.Execute("player Alice 3000")
	legacy.Execute("PRR par 90")
	if legacy.ExecuteSilent("PRR red") {
		t.Error("red must be rejected outside 18USA")
	}
	if legacy.ExecuteSilent("PRR unred") {
		t.Error("unred must be rejected outside 18USA")
	}
}

// TestLoanDrawsStopAtAcquisition verifies leftward loan movement stops at 0a:
// 0l is reachable only through the forced path (interest failure, bankruptcy or
// the manual `red` marker), never through ordinary market movement.
func TestLoanDrawsStopAtAcquisition(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 50") // index 8, unfloated

	tc.Execute("PRR loan 3") // −6 columns → index 2 (0a)
	comp := tc.State().Companies["PRR"]
	if comp.MarketPos != 2 || comp.Status != "" {
		t.Fatalf("after 3 loans: want index 2/no RED, got index %d status %q", comp.MarketPos, comp.Status)
	}

	tc.Execute("PRR loan 1") // −2 columns → absorbed at index 1 (0a), never 0l
	if comp.MarketPos != 1 {
		t.Fatalf("normal loan movement must stop at 0a (index 1), got index %d", comp.MarketPos)
	}
	if comp.Status != "" {
		t.Fatalf("normal movement must never RED the company, got %q", comp.Status)
	}

	// Domain check: ordinary left moves stop at the first 0a cell.
	ops := game.ProfileFor("18USA").Ops()
	if got := ops.Left(1, 1); got != 1 {
		t.Errorf("left −1 from 0a: want index 1 (absorbed), got %d", got)
	}
	if got := ops.Left(2, 2); got != 1 {
		t.Errorf("left −2 from 0a: want index 1 (absorbed), got %d", got)
	}
	// The forced path may cross into 0l.
	if got := ops.MoveForced(1, game.MoveLeft, 1); got != 0 {
		t.Errorf("forced left from 0a: want 0l, got %d", got)
	}

	// The manual RED marker is the forced route for a table liquidation; the
	// recorded liquidation then settles the company.
	tc.Execute("PRR red")
	tc.Assert().CompanyStatus("PRR", "RED")
	tc.Execute("PRR liquidate 0")
	tc.Assert().CompanyStatus("PRR", "LIQUIDATED").LoansTaken(0)
}

// TestRepayFromLiquidationKeepsRed verifies RED is sticky: once set, moving the
// token right (repaying a loan) does not clear the marker. The setup uses the
// manual marker because no command can put a token on 0l without liquidating.
func TestRepayFromLiquidationKeepsRed(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 50")

	tc.Execute("PRR loan 4") // −8 columns → absorbed at index 1 (0a)
	comp := tc.State().Companies["PRR"]
	if comp.MarketPos != 1 || comp.Status != "" {
		t.Fatalf("setup: want index 1/no RED, got %d/%q", comp.MarketPos, comp.Status)
	}
	tc.Execute("PRR red")
	if comp.Status != game.CompanyStatusRed {
		t.Fatalf("manual red must set the marker, got %q", comp.Status)
	}

	tc.Execute("PRR repay 1") // +2 columns → index 3
	if comp.MarketPos != 3 {
		t.Errorf("repay must move right, got index %d", comp.MarketPos)
	}
	if comp.Status != game.CompanyStatusRed {
		t.Errorf("moving off the marker path must NOT clear RED, got %q", comp.Status)
	}
	if comp.Loans != 3 {
		t.Errorf("after repaying 1 of 4 loans: want 3, got %d", comp.Loans)
	}
}

// TestReFloatClearsStaleEscrow (T13) verifies a re-floated corporation does
// not re-credit a stale escrow after the liquidation reset.
func TestReFloatClearsStaleEscrow(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	forceTwoSharePRR(t, tc)
	tc.Execute("PRR liquidate 0")
	tc.Assert().CompanyStatus("PRR", "LIQUIDATED")

	// Simulate the stale escrow (legacy-save scenario).
	tc.State().Companies["PRR"].Escrow = 500

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Assert().CompanyStatus("PRR", "")
	if escrow := tc.State().Companies["PRR"].Escrow; escrow != 0 {
		t.Errorf("re-float must clear the stale escrow, got $%d", escrow)
	}
}

// TestAcquisitionCellsRefuseNormalMovement covers the ops level: ordinary left
// movement stops at the first 0a cell, and only the forced path enters 0l.
func TestAcquisitionCellsRefuseNormalMovement(t *testing.T) {
	ops := game.ProfileFor("18USA").Ops()
	for _, from := range []int{1, 2, 3, 5, 8} {
		if got := ops.Left(from, from); got != 1 {
			t.Errorf("left from index %d must stop at 0a (index 1), got %d", from, got)
		}
		if got := ops.MoveForced(from, game.MoveLeft, from); got != 0 {
			t.Errorf("forced left from index %d must reach 0l, got %d", from, got)
		}
	}
}

// TestAcquisitionWaterfall verifies the acquisition waterfall: the buyer
// receives cash, privates and loans, pays the bid (shareholders get it per
// share), and each unpaid acquired loan drops the buyer's price 2 columns.
func TestAcquisitionWaterfall(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	// PRR at $50 loses 6 columns to 3 loans → index 2 (0a), $0 price.
	tc.Execute("PRR par 50 Alice")
	tc.Execute("Alice buys 4 PRR @50 from PRR")
	tc.Execute("Bob buys 4 PRR @50 from PRR")
	tc.Execute("PRR loan 3") // treasury $700, 3 loans

	// Give PRR a corporate-owned private to transfer.
	tc.Execute("buy P1")
	tc.State().GetPrivate("P1").Owner = "PRR"

	// Buyer: B&O at par $100 with $200 cash (marked floated; the 60% float
	// path would require six player-held shares and change the numbers here).
	tc.Execute("B&O par 100 Bob")
	tc.State().Companies["B&O"].Floated = true
	tc.Execute("Bob buys 2 B&O @100 from B&O")

	tc.Execute("PRR acquire B&O 200")

	// B&O: 200 cash + 700 target treasury − 200 bid = 700; inherits 3 loans
	// (pool unchanged) and drops 6 columns for the unpaid loans: $100 → $74.
	tc.Assert().
		CompanyCash("B&O", 700).
		CompanyLoans("B&O", 3).
		CompanyValue("B&O", 74).
		LoansTaken(3).
		PrivateOwner("P1", "B&O").
		CompanyStatus("PRR", "LIQUIDATED").
		CompanyCash("PRR", 0).
		CompanyLoans("PRR", 0).
		PlayerCash("ALICE", 5000-200-30+80). // P1 costs $30 before it is reassigned to PRR
		PlayerCash("BOB", 5000-200-200+80)

	if total := tc.State().GetTotalSharesHeld("PRR"); total != 0 {
		t.Errorf("acquired shell must have no share records, got %d", total)
	}
	if par := tc.State().Companies["PRR"].Par; par != 0 {
		t.Errorf("acquired shell must be unparred, got par %d", par)
	}
}

// TestAcquireWithoutAcquisitionCell verifies `acquire` is free-standing direct
// entry: the target sits on an ordinary market cell (never 0a) and the full
// waterfall still runs — assets to the buyer, loans inherited, bid paid (with
// loans if needed), unpaid loans drop the buyer's price 2 each, the bid is the
// players' final dividend, and the shell resets.
func TestAcquireWithoutAcquisitionCell(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	// Target PRR at the ordinary $100 cell (index 21, neither 0a nor 0l).
	tc.Execute("PRR par 100 Alice")
	tc.State().Companies["PRR"].Floated = true
	tc.Execute("Alice buys 2 PRR @100 from PRR")
	tc.Execute("Bob buys 2 PRR @100 from PRR") // PRR treasury $400 from the par sales
	tc.Execute("PRR cash -100")                // target treasury $300
	tc.Execute("PRR loan 1")                   // +$100 treasury, price $100 → $90, 1 loan
	if z := game.ProfileFor("18USA").Ops().Zones(tc.State().Companies["PRR"].MarketPos); z.Acquisition || z.Close {
		t.Fatalf("fixture must keep the target on a normal cell, got %+v", z)
	}

	tc.Execute("buy P1")
	tc.State().GetPrivate("P1").Owner = "PRR"

	// Buyer B&O at par $100 with $200 cash from two share sales.
	tc.Execute("B&O par 100 Bob")
	tc.State().Companies["B&O"].Floated = true
	tc.Execute("Bob buys 2 B&O @100 from B&O")

	// Direct entry — no `next AR`, no 0a requirement.
	tc.Execute("PRR acquire B&O 200")

	tc.Assert().
		CompanyCash("B&O", 400). // 200 own + 400 target treasury − 200 bid
		CompanyLoans("B&O", 1).  // the target's loan moved over
		CompanyValue("B&O", 90). // −2 columns for the unpaid acquired loan
		LoansTaken(1).
		PrivateOwner("P1", "B&O").
		CompanyStatus("PRR", "LIQUIDATED").
		CompanyCash("PRR", 0).
		CompanyLoans("PRR", 0).
		PlayerCash("ALICE", 5000-200-30+40). // 2 PRR par buys, P1, $20/share dividend
		PlayerCash("BOB", 5000-200-200+40)   // 2 PRR + 2 B&O par buys, $20/share dividend

	if total := tc.State().GetTotalSharesHeld("PRR"); total != 0 {
		t.Errorf("acquired shell must have no share records, got %d", total)
	}
	if par := tc.State().Companies["PRR"].Par; par != 0 {
		t.Errorf("acquired shell must be unparred, got par %d", par)
	}
}

// TestLiquidationWithAcquirer verifies a 0l sale to a named buyer: the bid joins
// the pot, the buyer pays it (borrowing if needed) and receives the corporate
// private, while shareholders receive only the debt-free remainder.
func TestLiquidationWithAcquirer(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	// PRR: 2 shares, debt $200, forced RED; Alice holds a share.
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 2")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	tc.Execute("buy P1")
	tc.State().GetPrivate("P1").Owner = "PRR"
	tc.Execute("PRR loan 2")
	tc.Execute("PRR cash -400")
	tc.Execute("next OR")
	tc.Execute("PRR interest") // Alice pays $10

	// Buyer B&O floats par $100 with no cash; it borrows to pay the $100 bid.
	// Floated is set directly (60% player-held would alter the cash numbers).
	tc.Execute("B&O par 100 Bob")
	tc.State().Companies["B&O"].Floated = true

	tc.Execute("PRR liquidate 100 B&O")

	tc.Assert().
		PrivateOwner("P1", "B&O").
		CompanyLoans("B&O", 1).
		CompanyCash("B&O", 0).
		CompanyValue("B&O", 90).                 // $100 − 2 columns for the loan drawn to bid
		PlayerCash("ALICE", 5000-100-30-10-100). // incl. the $30 P1 purchase
		PlayerCash("BOB", 5000-100).
		CompanyStatus("PRR", "LIQUIDATED").
		LoansTaken(1)
}

// TestAcquisitionRoundRemoved verifies the AR phase is gone: `next AR` returns a
// helpful rejection pointing at the direct record commands, liquidation and
// acquisition no longer need a round transition, and non-18USA variants reject
// all of it.
func TestAcquisitionRoundRemoved(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")

	res := tc.Service().Execute(mustParse(t, "next AR"))
	if res.Success {
		t.Fatal("next AR must be rejected — the Acquisition Round is no longer a round")
	}
	// The verb is case-insensitive; the alias `next ar` must reject identically.
	if tc.ExecuteSilent("next ar") {
		t.Error("next ar (alias) must be rejected too")
	}
	for _, want := range []string{"handled at the table", "acquire", "merge", "liquidate"} {
		if !strings.Contains(res.Message, want) {
			t.Errorf("next AR rejection must mention %q, got %q", want, res.Message)
		}
	}
	if tc.State().Round != game.RoundSR {
		t.Errorf("a rejected next AR must not change the round, got %q", tc.State().Round)
	}

	// Liquidation still needs a 0l/RED target (that is a rules gate, not an AR
	// gate); acquisition validation proceeds without any round transition.
	if tc.ExecuteSilent("PRR liquidate 0") {
		t.Error("liquidate requires a 0l target or the RED marker")
	}

	// Non-18USA variants have no Acquisition Round at all.
	legacy := testutil.NewContext(t)
	legacy.Execute("variant 1830")
	if legacy.ExecuteSilent("next AR") {
		t.Error("next AR must be rejected outside 18USA")
	}
}

// TestAcquisitionValidation verifies bid, target-position and buyer checks.
func TestAcquisitionValidation(t *testing.T) {
	// The parser refuses an acquisition without a buyer.
	if cmd, _ := game.ParseCommand("PRR acquire 200"); cmd != nil {
		t.Errorf("acquire without a buyer must not parse, got %+v", cmd)
	}

	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	// PRR on a normal cell (floated directly; 60% player-held would change the
	// setup). The acquisition target's market cell is the operator's choice.
	tc.Execute("PRR par 50 Alice")
	tc.State().Companies["PRR"].Floated = true
	tc.Execute("PRR loan 3") // treasury $300; 8 − 6 = index 2
	tc.Execute("B&O par 100 Bob")
	tc.State().Companies["B&O"].Floated = true

	cases := []struct {
		name string
		cmd  string
		want string
	}{
		{"bad increment", "PRR acquire B&O 25", "multiple of $10"},
		{"below floor", "PRR acquire B&O 0", "at least $10"},
		{"self acquisition", "PRR acquire PRR 100", "cannot acquire itself"},
		{"unknown acquirer", "PRR acquire XYZ 100", "not found"},
		{"unaffordable", "PRR acquire B&O 99990", "cannot afford"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			res := tc.Service().Execute(mustParse(t, tt.cmd))
			if res.Success {
				t.Fatalf("%q should fail", tt.cmd)
			}
			if !strings.Contains(strings.ToLower(res.Message), strings.ToLower(tt.want)) {
				t.Errorf("%q message: want substring %q, got %q", tt.cmd, tt.want, res.Message)
			}
		})
	}

	// A floated, non-0a corporation is a legal buyer (validation proceeds to
	// the bid/buying-power checks).
	res := tc.Service().Execute(mustParse(t, "PRR acquire B&O 10"))
	if !res.Success {
		t.Errorf("legal acquisition should succeed, got %q", res.Message)
	}
}

// TestLiquidationBidValidation verifies the 0l bid rules and buyer checks.
func TestLiquidationBidValidation(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	forceTwoSharePRR(t, tc)

	if tc.ExecuteSilent("PRR liquidate 5") {
		t.Error("bid must be a $10 multiple")
	}
	if tc.ExecuteSilent("PRR liquidate 100 NOPE") {
		t.Error("unknown acquirer must be rejected")
	}
	// An acquirer must bid at least $10.
	tc.Execute("B&O par 100 Bob")
	tc.Execute("B&O float 0 10")
	if tc.ExecuteSilent("PRR liquidate 0 B&O") {
		t.Error("a named acquirer cannot bid $0")
	}
}

// TestInstructionShortsExtinguished verifies target shorts are deleted with no
// settlement during liquidation.
func TestInstructionShortsExtinguished(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")

	forceTwoSharePRR(t, tc)
	tc.State().AddShort("BOB", "PRR", 1)
	tc.Execute("PRR liquidate 500")

	if got := tc.State().GetShortCount("PRR"); got != 0 {
		t.Errorf("target shorts must be extinguished, got %d", got)
	}
}

// TestLoadDerivesRedFromToken verifies the load path derives RED from the
// market token and keeps the marker sticky: a corporation on 0l becomes RED,
// while a saved RED on a healthy cell is preserved until explicitly unred.
func TestLoadDerivesRedFromToken(t *testing.T) {
	repo := persistence.NewRepository(t.TempDir())
	state := game.NewState("load-red", "18USA")

	onLiquidation := entity.NewCompany("PRR", 0, 10)
	onLiquidation.MarketPos = 0 // 0l
	onLiquidation.Value = 0
	onLiquidation.Par = 100 // keep the legacy D1 migration from clearing the position
	onLiquidation.Floated = true
	state.AddCompany(onLiquidation)

	sticky := entity.NewCompany("B&O", 0, 10)
	sticky.MarketPos = 21 // $100 par cell
	sticky.Value = 100
	sticky.Floated = true
	sticky.Status = game.CompanyStatusRed // manual/pending marker, preserved
	state.AddCompany(sticky)

	if err := repo.Save(state); err != nil {
		t.Fatalf("save fixture: %v", err)
	}
	loaded, err := repo.Load("load-red")
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	if got := loaded.Companies["PRR"].Status; got != game.CompanyStatusRed {
		t.Errorf("0l corporation on load: want RED, got %q", got)
	}
	if got := loaded.Companies["B&O"].Status; got != game.CompanyStatusRed {
		t.Errorf("saved RED marker must stay sticky on load, got %q", got)
	}
}
