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
	tc.Execute("next AR")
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
	if pool := tc.State().GetPoolShares("PRR"); pool != 10 {
		t.Errorf("re-floated company must have 10 pool shares, got %d", pool)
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
	tc.Execute("next AR")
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
	tc.Execute("Bob buys 1 B&O @100 from B&O")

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

	tc.Execute("next AR")
	tc.Execute("PRR liquidate 0") // pot 0 − debt 200 → Alice pays $200

	tc.Assert().
		PlayerCash("ALICE", 0). // −$200 + 2 × $100 forced sales
		PlayerShares("ALICE", "B&O", 0).
		President("B&O", "BOB") // Bob's single share now leads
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
	tc.Execute("set_order Alice Bob Carol")

	// Alice is also the (shareless) president of a floated B&O: T4 must
	// liquidate it.
	tc.Execute("B&O par 100 Alice")
	tc.Execute("B&O float 0 10")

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

// TestManualRedRetired verifies the manual `<company> red` toggle is gone and
// explains the derived-RED rules instead of mutating status.
func TestManualRedRetired(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	res := tc.Service().Execute(mustParse(t, "PRR red"))
	if res.Success {
		t.Fatal("red must no longer set status manually")
	}
	if !strings.Contains(res.Message, "derived from the market token") {
		t.Errorf("retirement message should explain auto-RED, got %q", res.Message)
	}
	tc.Assert().CompanyStatus("PRR", "")

	// Legacy variants get the same explanation (the command never mutates).
	tc2 := testutil.NewContext(t)
	tc2.Execute("player Alice 5000")
	tc2.Execute("PRR float 500 10")
	if tc2.ExecuteSilent("PRR red") {
		t.Error("red must be rejected outside 18USA")
	}
	tc2.Assert().CompanyStatus("PRR", "")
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
	tc.Execute("next AR")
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

// TestNormalMovementStopsAtAcquisitionCell verifies ordinary price movement
// (loans here) never enters 0l: it clamps at the first 0a cell and the company
// is not RED.
func TestNormalMovementStopsAtAcquisitionCell(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 50 Alice")
	tc.Execute("PRR float 0 10")

	tc.Execute("PRR loan 10") // 10 × 2 columns left from $50 → would reach 0l

	comp := tc.State().Companies["PRR"]
	if comp.MarketPos != 1 {
		t.Errorf("normal movement must stop at index 1 (0a), got %d", comp.MarketPos)
	}
	if comp.Value != 0 {
		t.Errorf("0a cell price: want 0, got %d", comp.Value)
	}
	tc.Assert().CompanyStatus("PRR", "")
}

// TestAcquisitionWaterfall verifies the 0a path: the buyer receives cash,
// privates and loans, pays the bid (shareholders get it per share), and each
// unpaid acquired loan drops the buyer's price 2 columns.
func TestAcquisitionWaterfall(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("set_order Alice Bob")

	// PRR at $50 loses 8 columns to 4 loans → 0a, $0 price.
	tc.Execute("PRR par 50 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 4 PRR @50 from PRR")
	tc.Execute("Bob buys 4 PRR @50 from PRR")
	tc.Execute("PRR loan 4") // treasury $800, 4 loans

	// Give PRR a corporate-owned private to transfer.
	tc.Execute("buy P1")
	tc.State().GetPrivate("P1").Owner = "PRR"

	// Buyer: B&O at par $100 with $200 cash.
	tc.Execute("B&O par 100 Bob")
	tc.Execute("B&O float 0 10")
	tc.Execute("Bob buys 2 B&O @100 from B&O")

	tc.Execute("next AR")
	tc.Execute("PRR acquire B&O 200")

	// B&O: 200 cash + 800 target treasury − 200 bid = 800; inherits 4 loans
	// (pool unchanged) and drops 8 columns for the unpaid loans: $100 → $66.
	tc.Assert().
		CompanyCash("B&O", 800).
		CompanyLoans("B&O", 4).
		CompanyValue("B&O", 66).
		LoansTaken(4).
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

// TestLiquidationWithAcquirer verifies a 0l sale to a named buyer: the bid joins
// the pot, the buyer pays it (borrowing if needed) and receives the corporate
// private, while shareholders receive only the debt-free remainder.
func TestLiquidationWithAcquirer(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("set_order Alice Bob")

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
	tc.Execute("B&O par 100 Bob")
	tc.Execute("B&O float 0 10")

	tc.Execute("next AR")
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

// TestARRoundGating verifies liquidation/acquisition are Acquisition Round
// actions and that `next AR` is 18USA-only.
func TestARRoundGating(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")

	if tc.ExecuteSilent("PRR liquidate 0") {
		t.Error("liquidate must be rejected outside the Acquisition Round")
	}
	if tc.ExecuteSilent("PRR acquire B&O 10") {
		t.Error("acquire must be rejected outside the Acquisition Round")
	}
	tc.Execute("next MA")
	if tc.ExecuteSilent("PRR liquidate 0") {
		t.Error("liquidate must not run in the M&A round")
	}
	tc.Execute("next AR")
	tc.Assert().Round("AR")
	if tc.ExecuteSilent("PRR liquidate 0") {
		t.Error("liquidate requires a 0l target")
	}
	if tc.ExecuteSilent("PRR acquire B&O 10") {
		t.Error("acquire requires a 0a target")
	}

	// Non-18USA variants have no Acquisition Round.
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

	// PRR in 0a.
	tc.Execute("PRR par 50 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR loan 4")
	tc.Execute("B&O par 100 Bob")
	tc.Execute("B&O float 0 10")
	tc.Execute("next AR")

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
	tc.Execute("next AR")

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
	tc.Execute("next AR")
	tc.Execute("PRR liquidate 500")

	if got := tc.State().GetShortCount("PRR"); got != 0 {
		t.Errorf("target shorts must be extinguished, got %d", got)
	}
}

// TestLoadDerivesRedFromToken verifies the load path derives RED from the
// market token: a corporation on 0l becomes RED regardless of its saved label,
// and a stale RED label on a healthy cell is cleared.
func TestLoadDerivesRedFromToken(t *testing.T) {
	repo := persistence.NewRepository(t.TempDir())
	state := game.NewState("load-red", "18USA")

	onLiquidation := entity.NewCompany("PRR", 0, 10)
	onLiquidation.MarketPos = 0 // 0l
	onLiquidation.Value = 0
	onLiquidation.Par = 100 // keep the legacy D1 migration from clearing the position
	onLiquidation.Floated = true
	state.AddCompany(onLiquidation)

	stale := entity.NewCompany("B&O", 0, 10)
	stale.MarketPos = 21 // $100 par cell
	stale.Value = 100
	stale.Floated = true
	stale.Status = game.CompanyStatusRed // stale, must be cleared
	state.AddCompany(stale)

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
	if got := loaded.Companies["B&O"].Status; got != "" {
		t.Errorf("healthy corporation on load: want no status, got %q", got)
	}
}
