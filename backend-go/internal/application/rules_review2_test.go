package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/testutil"
)

// TestConvertLoansCaseA pins 18USA §14.1.1 with loans: the conversion grows the
// company first, then loans may be taken under the NEW size limit before the
// station tokens are paid. Without `loans` a short company that could borrow
// enough is refused unchanged with the number of loans needed.
func TestConvertLoansCaseA(t *testing.T) {
	setup := func(t *testing.T) *testutil.Context {
		tc := newUSA(t, "A", "B", "C")
		tc.Execute("PRR par 50 5 A")
		tc.Execute("A buys 2 PRR from PRR")
		for i := 0; i < 3; i++ {
			tc.Execute("next OR")
			tc.Execute("PRR revenue 0 keep")
			tc.Execute("PRR done")
		}
		tc.Execute("next MA")
		tc.Assert().CompanyCash("PRR", 50).CompanyLoans("PRR", 0).CompanyShareSize("PRR", 5)
		return tc
	}

	t.Run("refuse then borrow", func(t *testing.T) {
		tc := setup(t)
		before := tableJSON(tc.State())
		res := tc.Service().Execute(mustParse(t, "PRR convert"))
		if res.Success {
			t.Fatalf("PRR convert must be refused while $50 short of the $100 token cost")
		}
		if !strings.Contains(res.Message, "1 loan") || !strings.Contains(res.Message, "convert loans 0") {
			t.Errorf("refusal must name 1 loan and `convert loans 0`, got %q", res.Message)
		}
		if after := tableJSON(tc.State()); after != before {
			t.Errorf("refused convert changed the game: %s", firstDifference(before, after))
		}

		res = tc.Service().Execute(mustParse(t, "PRR convert loans 1"))
		if !res.Success {
			t.Fatalf("PRR convert loans 1 rejected: %s", res.Message)
		}
		tc.Assert().
			CompanyCash("PRR", 50).
			CompanyLoans("PRR", 1).
			CompanyShareSize("PRR", 10)
		if status := tc.State().Companies["PRR"].Status; status != "" {
			t.Errorf("PRR must not be in liquidation, status %q", status)
		}
	})

	t.Run("explicit zero liquidates", func(t *testing.T) {
		tc := setup(t)
		res := tc.Service().Execute(mustParse(t, "PRR convert loans 0"))
		if !res.Success {
			t.Fatalf("PRR convert loans 0 rejected: %s", res.Message)
		}
		tc.Assert().
			CompanyLoans("PRR", 0).
			CompanyShareSize("PRR", 10).
			CompanyStatus("PRR", "RED")
	})
}

// TestConvertLoansCaseB pins the 2→5 conversion after a loan already taken
// before the M&A round: the new size 5 raises the loan limit from 2 to 5.
func TestConvertLoansCaseB(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("PRR par 100 2 A")
	tc.Execute("A buys 2 PRR from PRR")
	tc.Execute("PRR loan 2")
	tc.Execute("next OR")
	tc.Execute("PRR cash -370")
	tc.Execute("PRR done")
	tc.Execute("next MA")
	tc.Execute("PRR convert loans 1")
	tc.Assert().
		CompanyCash("PRR", 70).
		CompanyLoans("PRR", 3).
		CompanyValue("PRR", 74).
		CompanyShareSize("PRR", 5)
}

// TestMARoundSaleOnlyBlocksSameMARound pins 18USA §11.3/§14.1.3: a sale in one
// M&A round must not block a purchase in the next M&A round of the same set.
func TestMARoundSaleOnlyBlocksSameMARound(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("PRR par 100 2 A")
	tc.Execute("A buys 2 PRR from PRR")
	tc.Execute("NYC par 80 2 B")
	tc.Execute("B buys 2 NYC from NYC")
	tc.Execute("next OR")
	tc.Execute("PRR revenue 0 keep")
	tc.Execute("PRR done")
	tc.Execute("NYC revenue 0 keep")
	tc.Execute("NYC done")
	tc.Execute("next MA")
	tc.Execute("merge PRR + NYC")
	tc.Execute("A sells 1 NYC")

	// Same M&A round: buying back stays refused.
	reject(t, tc, "A buys 1 NYC from NYC", "sold NYC")

	tc.Execute("next OR")
	tc.Execute("NYC revenue 100 dividend")
	tc.Execute("NYC done")
	tc.Execute("next MA")
	tc.Execute("NYC convert")
	res := tc.Service().Execute(mustParse(t, "A buys 1 NYC from NYC"))
	if !res.Success {
		t.Fatalf("buying in the next M&A round was refused: %s", res.Message)
	}
	tc.Assert().
		CompanyValue("NYC", 172).
		PlayerShares("A", "NYC", 1)
}

// acquireRepaySetup builds the acquisition scenario with the loans on the
// acquired company (NYC) and PRR as the buyer at $50.
func acquireRepaySetup(t *testing.T) *testutil.Context {
	t.Helper()
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("PRR par 50 5 A")
	tc.Execute("A buys 2 PRR from PRR")
	tc.Execute("A buys 1 PRR from PRR")
	tc.Execute("NYC par 50 5 B")
	tc.Execute("B buys 2 NYC from NYC")
	tc.Execute("B&O par 50 5 C")
	tc.Execute("C buys 2 B&O from B&O")
	tc.Execute("NYC loan 5")
	tc.Execute("PRR cash +300")
	tc.Execute("next OR")
	tc.Execute("PRR done")
	tc.Execute("NYC done")
	tc.Execute("B&O done")
	tc.Execute("next MA")
	return tc
}

// TestAcquireRepayAcquiredLoans pins 18USA §14.2.2: only loans left unpaid move
// the token; paying all of them leaves the buyer's price and seniority place
// untouched, and two of five unpaid move the token exactly four spaces.
func TestAcquireRepayAcquiredLoans(t *testing.T) {
	t.Run("all repaid keeps price and place", func(t *testing.T) {
		tc := acquireRepaySetup(t)
		if got := tc.State().Companies["NYC"].Loans; got != 5 {
			t.Fatalf("setup: acquired company NYC must hold 5 loans, has %d", got)
		}
		prrSince := tc.State().Companies["PRR"].MarketSince
		boSince := tc.State().Companies["B&O"].MarketSince
		if prrSince >= boSince {
			t.Fatalf("setup: PRR must be senior to B&O at the same price (%d vs %d)", prrSince, boSince)
		}
		res := tc.Service().Execute(mustParse(t, "NYC acquire PRR 10 repay 5"))
		if !res.Success {
			t.Fatalf("NYC acquire PRR 10 repay 5 rejected: %s", res.Message)
		}
		tc.Assert().
			CompanyCash("PRR", 415).
			CompanyLoans("PRR", 0).
			LoansTaken(0).
			CompanyValue("PRR", 50)
		if got := tc.State().Companies["PRR"].MarketSince; got != prrSince {
			t.Errorf("all loans repaid must not restamp PRR: MarketSince %d -> %d", prrSince, got)
		}
		tc.Execute("next OR")
		queue := tc.State().ORQueue
		if len(queue) < 2 || queue[0] != "PRR" || queue[1] != "B&O" {
			t.Errorf("PRR must keep its place among equal prices: queue %v, want PRR then B&O", queue)
		}
	})

	t.Run("two of five unpaid move four spaces", func(t *testing.T) {
		tc := acquireRepaySetup(t)
		pos := tc.State().Companies["PRR"].MarketPos
		res := tc.Service().Execute(mustParse(t, "NYC acquire PRR 10 repay 3"))
		if !res.Success {
			t.Fatalf("NYC acquire PRR 10 repay 3 rejected: %s", res.Message)
		}
		tc.Assert().
			CompanyCash("PRR", 615).
			CompanyLoans("PRR", 2).
			CompanyValue("PRR", 42)
		if got := tc.State().Companies["PRR"].MarketPos; got != pos-4 {
			t.Errorf("2 unpaid loans must move the token 4 spaces: pos %d -> %d, want %d", pos, got, pos-4)
		}
	})

	t.Run("repaying more than acquired is refused unchanged", func(t *testing.T) {
		tc := acquireRepaySetup(t)
		before := tableJSON(tc.State())
		res := tc.Service().Execute(mustParse(t, "NYC acquire PRR 10 repay 6"))
		if res.Success {
			t.Fatal("repaying 6 of 5 acquired loans must be refused")
		}
		if after := tableJSON(tc.State()); after != before {
			t.Errorf("refused acquire changed the game: %s", firstDifference(before, after))
		}
	})
}

// TestMergeInitiator pins 18USA §14.1.2: `by PLAYER` names the initiating
// company's president, who buys the extra share in a cross-owner 2+2 merger
// and wins a 5+5 presidency tie.
func TestMergeInitiatorTwoPlusTwo(t *testing.T) {
	setup := func(t *testing.T) *testutil.Context {
		tc := newUSA(t, "A", "B", "C")
		tc.Execute("PRR par 100 2 A")
		tc.Execute("A buys 2 PRR from PRR")
		tc.Execute("NYC par 80 2 B")
		tc.Execute("B buys 2 NYC from NYC")
		tc.Execute("next OR")
		tc.Execute("next MA")
		return tc
	}

	t.Run("absorbed president initiates", func(t *testing.T) {
		tc := setup(t)
		res := tc.Service().Execute(mustParse(t, "merge PRR + NYC by A"))
		if !res.Success {
			t.Fatalf("merge PRR + NYC by A rejected: %s", res.Message)
		}
		tc.Assert().
			PlayerCash("A", 1628).
			PlayerCash("B", 1844).
			President("NYC", "A").
			PlayerShares("A", "NYC", 2).
			PlayerShares("B", "NYC", 1)
	})

	t.Run("buyer needs cash only for the initiator", func(t *testing.T) {
		tc := setup(t)
		tc.Execute("B cash -1800")
		res := tc.Service().Execute(mustParse(t, "merge PRR + NYC by A"))
		if !res.Success {
			t.Fatalf("merger must not depend on the survivor president's cash: %s", res.Message)
		}
		tc.Assert().PlayerCash("A", 1628).PlayerCash("B", 44).President("NYC", "A")
	})

	t.Run("initiator cannot pay", func(t *testing.T) {
		tc := setup(t)
		tc.Execute("A cash -1700")
		before := tableJSON(tc.State())
		res := tc.Service().Execute(mustParse(t, "merge PRR + NYC by A"))
		if res.Success {
			t.Fatal("merger must be refused when the initiating president cannot pay")
		}
		if after := tableJSON(tc.State()); after != before {
			t.Errorf("refused merger changed the game: %s", firstDifference(before, after))
		}
	})

	t.Run("initiator must be a president", func(t *testing.T) {
		tc := setup(t)
		before := tableJSON(tc.State())
		for _, cmd := range []string{"merge PRR + NYC by C", "merge PRR + NYC by Z"} {
			res := tc.Service().Execute(mustParse(t, cmd))
			if res.Success {
				t.Errorf("%q must be refused: the player is not president of either company", cmd)
			}
			if after := tableJSON(tc.State()); after != before {
				t.Errorf("refused %q changed the game: %s", cmd, firstDifference(before, after))
			}
		}
	})
}

func TestMergeInitiatorFivePlusFiveTie(t *testing.T) {
	t.Run("tie goes to initiating president", func(t *testing.T) {
		tc := newUSA(t, "A", "B", "C")
		tc.Execute("PRR par 50 5 A")
		tc.Execute("A buys 3 PRR from PRR")
		tc.Execute("NYC par 50 5 B")
		tc.Execute("B buys 3 NYC from NYC")
		tc.Execute("next MA")
		res := tc.Service().Execute(mustParse(t, "merge PRR + NYC by A"))
		if !res.Success {
			t.Fatalf("5+5 merge by A rejected: %s", res.Message)
		}
		tc.Assert().
			President("NYC", "A").
			PlayerShares("A", "NYC", 3).
			PlayerShares("B", "NYC", 3)
	})

	t.Run("most shares wins even without initiating", func(t *testing.T) {
		tc := newUSA(t, "A", "B", "C")
		tc.Execute("PRR par 50 5 A")
		tc.Execute("A buys 3 PRR from PRR")
		tc.Execute("NYC par 50 5 B")
		tc.Execute("B buys 2 NYC from NYC")
		tc.Execute("next MA")
		res := tc.Service().Execute(mustParse(t, "merge PRR + NYC by B"))
		if !res.Success {
			t.Fatalf("5+5 merge by B rejected: %s", res.Message)
		}
		tc.Assert().
			President("NYC", "A").
			PlayerShares("A", "NYC", 3).
			PlayerShares("B", "NYC", 2)
	})
}

// TestPrivateTypedPrice pins the private purchase price: a typed price is
// honoured in every variant with privates (minimum $1 in 1849, $0 elsewhere);
// without a price the face value is used.
func TestPrivateTypedPrice(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player A 50")
	tc.Execute("player B 420")
	tc.Execute("player C 100")

	tc.Execute("A buy P14 5")
	tc.Assert().PlayerCash("A", 45).PrivateOwner("P14", "A").PrivateSoldFor("P14", 5)

	tc.Execute("B buy P15 45")
	tc.Assert().PlayerCash("B", 375).PrivateOwner("P15", "B").PrivateSoldFor("P15", 45)

	// Zero is allowed outside 1849 (1846 lowers prices).
	tc.Execute("C buy P16 0")
	tc.Assert().PlayerCash("C", 100).PrivateOwner("P16", "C").PrivateSoldFor("P16", 0)
}

// TestPrivateBuyByStarter pins `by STARTER` on a private purchase: the turn and
// priority deal pass to the left of the auction starter; without it the buyer
// is the starter, as before.
func TestPrivateBuyByStarter(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("A buy P14 5 by B")
	expectTurn(t, tc, "C", "C")

	before := tableJSON(tc.State())
	reject(t, tc, "B buy P15 5 by Z", "not found")
	if after := tableJSON(tc.State()); after != before {
		t.Errorf("refused private buy changed the game: %s", firstDifference(before, after))
	}

	tc2 := newUSA(t, "A", "B", "C")
	tc2.Execute("A buy P14 5")
	expectTurn(t, tc2, "B", "B")
}

// TestLoanAtLeftEdgeKeepsOperatingPlace pins 18USA §9/§12.9: a loan or
// repayment that cannot move the token must not restamp it, so its place in the
// operating order does not change.
func TestLoanAtLeftEdgeKeepsOperatingPlace(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("PRR par 50 5 A")
	tc.Execute("A buys 2 PRR from PRR")
	tc.Execute("NYC par 50 5 B")
	tc.Execute("B buys 2 NYC from NYC")
	tc.Execute("PRR loan 4")
	tc.Execute("NYC loan 4")
	tc.Execute("next OR")
	tc.Execute("PRR loan 1")
	tc.Execute("PRR done")
	tc.Execute("NYC done")
	tc.Execute("next OR")
	queue := tc.State().ORQueue
	if len(queue) < 2 || queue[0] != "PRR" || queue[1] != "NYC" {
		t.Errorf("loan at the left edge restamped PRR: queue %v, want [PRR NYC]", queue)
	}
}
