package application_test

// Operating-round bookkeeping: per-corporation `done` flags, the operating
// queue frozen at OR start, the explicit stock-round rotation order and the
// NextSRPlayer pointer.

import (
	"reflect"
	"strings"
	"testing"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// seedCorp adds a floated corporation directly with the fields the operating
// queue reads (tracker-mode `float` does not set Floated).
func seedCorp(tc *testutil.Context, name string, value, pos int) *entity.Company {
	comp := entity.NewCompany(name, 0, 10)
	comp.Floated = true
	comp.Value = value
	comp.MarketPos = pos
	tc.State().AddCompany(comp)
	return comp
}

func active(tc *testutil.Context) string {
	return tc.State().ActiveCompany
}

func assertQueue(t *testing.T, tc *testutil.Context, want ...string) {
	t.Helper()
	got := tc.State().ORQueue
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ORQueue = %v, want %v", got, want)
	}
}

// TestCompanyDoneCommand covers the message, the flag and idempotency.
func TestCompanyDoneCommand(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	seedCorp(tc, "PRR", 100, 2)
	tc.Execute("next OR")

	res := tc.Service().Execute(mustParse(t, "PRR done"))
	if !res.Success || !res.StateChanged {
		t.Fatalf("PRR done: success=%v changed=%v message=%q", res.Success, res.StateChanged, res.Message)
	}
	if want := "PRR done for OR 1.1"; res.Message != want {
		t.Errorf("message = %q, want %q", res.Message, want)
	}
	if !tc.State().Companies["PRR"].Done {
		t.Fatal("PRR.Done = false, want true")
	}

	// Idempotent: same flag, message without a state change.
	again := tc.Service().Execute(mustParse(t, "PRR done"))
	if !again.Success || again.StateChanged {
		t.Fatalf("second PRR done: success=%v changed=%v", again.Success, again.StateChanged)
	}
	if want := "PRR already done for this OR"; again.Message != want {
		t.Errorf("idempotent message = %q, want %q", again.Message, want)
	}

	// `end` alias.
	tc.Execute("next OR")
	tc.Execute("PRR end")
	if !tc.State().Companies["PRR"].Done {
		t.Error("PRR end alias did not mark the corporation done")
	}

	// Unknown corporation.
	if tc.ExecuteSilent("NOPE done") {
		t.Error("NOPE done should fail")
	}
	// Liquidated corporations cannot operate.
	tc.State().Companies["PRR"].Status = game.CompanyStatusLiquidated
	if tc.ExecuteSilent("PRR done") {
		t.Error("done on a liquidated corporation should fail")
	}
}

// TestORQueueBuildOrder pins the engine sort order: price desc, then market
// position desc, then name.
func TestORQueueBuildOrder(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	seedCorp(tc, "PRR", 100, 2)
	seedCorp(tc, "B&O", 90, 5)
	seedCorp(tc, "C&O", 120, 1)

	tc.Execute("next OR")
	assertQueue(t, tc, "C&O", "PRR", "B&O")
	if got := active(tc); got != "C&O" {
		t.Fatalf("active = %q, want C&O (first queue entry)", got)
	}
}

// TestORQueueTiebreak pins higher market position first, then name.
func TestORQueueTiebreak(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	seedCorp(tc, "PRR", 100, 5)
	seedCorp(tc, "B&O", 100, 3)
	seedCorp(tc, "C&O", 100, 5)

	tc.Execute("next OR")
	// Same value and position: alphabetically first wins.
	assertQueue(t, tc, "C&O", "PRR", "B&O")
}

// TestORQueueSeniority pins the user ruling (2026-11-29): corporations on the
// same printed price operate in the order they OCCUPIED that price — not
// alphabetically. A corporation that leaves and returns to the price counts
// as the most recent occupant.
func TestORQueueSeniority(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	seedCorp(tc, "PRR", 100, 5) // alphabetically LAST
	seedCorp(tc, "B&O", 100, 5) // alphabetically first
	seedCorp(tc, "C&O", 100, 5)

	// Occupation order: PRR first, then B&O, then C&O.
	tc.State().StampMarketPosition(tc.State().Companies["PRR"])
	tc.State().StampMarketPosition(tc.State().Companies["B&O"])
	tc.State().StampMarketPosition(tc.State().Companies["C&O"])

	tc.Execute("next OR")
	assertQueue(t, tc, "PRR", "B&O", "C&O")

	// PRR leaves and re-occupies → it becomes the newest occupant.
	tc.State().StampMarketPosition(tc.State().Companies["PRR"])
	tc.Execute("next OR")
	assertQueue(t, tc, "B&O", "C&O", "PRR")
}

// TestORQueueExclusions covers unfloated, RED and liquidated corporations.
func TestORQueueExclusions(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")

	unfloated := entity.NewCompany("PRR", 0, 10)
	unfloated.Value = 999
	tc.State().AddCompany(unfloated)

	red := seedCorp(tc, "B&O", 500, 1)
	red.Status = game.CompanyStatusRed

	liquidated := seedCorp(tc, "C&O", 400, 1)
	liquidated.Status = game.CompanyStatusLiquidated

	seedCorp(tc, "NYC", 50, 1)

	tc.Execute("next OR")
	assertQueue(t, tc, "NYC")
	if got := active(tc); got != "NYC" {
		t.Fatalf("active = %q, want NYC", got)
	}
}

// TestDoneWalksStoredQueue verifies the spotlight advances through the frozen
// queue, stays put when a non-active corporation finishes, and empties when
// every corporation is done.
func TestDoneWalksStoredQueue(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	seedCorp(tc, "PRR", 100, 2)
	seedCorp(tc, "B&O", 90, 5)
	seedCorp(tc, "C&O", 120, 1)

	tc.Execute("next OR")
	tc.Execute("C&O done")
	if got := active(tc); got != "PRR" {
		t.Fatalf("active after C&O done = %q, want PRR", got)
	}
	// Finishing a corporation that is not active does not steal the spotlight.
	tc.Execute("B&O done")
	if got := active(tc); got != "PRR" {
		t.Fatalf("non-active done moved the spotlight to %q, want PRR", got)
	}
	tc.Execute("PRR done")
	if got := active(tc); got != "" {
		t.Fatalf("active with every corporation done = %q, want empty", got)
	}
}

// TestDoneSkipsRedAndLiquidated mirrors start_operating: queued corporations
// that went RED or liquidated mid-round are skipped.
func TestDoneSkipsRedAndLiquidated(t *testing.T) {
	setup := func(t *testing.T) *testutil.Context {
		tc := testutil.NewContext(t)
		tc.Execute("player Alice 600")
		seedCorp(tc, "PRR", 100, 3)
		seedCorp(tc, "B&O", 90, 2)
		seedCorp(tc, "C&O", 80, 1)
		tc.Execute("next OR")
		assertQueue(t, tc, "PRR", "B&O", "C&O")
		return tc
	}

	t.Run("RED skipped", func(t *testing.T) {
		tc := setup(t)
		tc.State().Companies["B&O"].Status = game.CompanyStatusRed
		tc.Execute("PRR done")
		if got := active(tc); got != "C&O" {
			t.Fatalf("active after PRR done = %q, want C&O (B&O is RED)", got)
		}
		tc.Execute("C&O done")
		if got := active(tc); got != "" {
			t.Fatalf("active = %q, want empty (only RED remains)", got)
		}
	})

	t.Run("liquidated skipped", func(t *testing.T) {
		tc := setup(t)
		tc.State().Companies["B&O"].Status = game.CompanyStatusLiquidated
		tc.Execute("PRR done")
		if got := active(tc); got != "C&O" {
			t.Fatalf("active after PRR done = %q, want C&O (B&O liquidated)", got)
		}
		// A liquidated corporation cannot mark itself done, but the queue walk
		// still sees it as ineligible.
		if tc.ExecuteSilent("B&O done") {
			t.Error("B&O done should fail for a liquidated corporation")
		}
	})
}

// TestPriceMoveDoesNotResortQueue verifies a mid-OR price move changes neither
// the stored queue nor the spotlight in 18Mex. TestPriceMoveResortsCompaniesToGo
// covers the games whose rules say otherwise.
func TestPriceMoveDoesNotResortQueue(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	seedCorp(tc, "PRR", 100, 3)
	seedCorp(tc, "B&O", 90, 2)
	seedCorp(tc, "C&O", 80, 1)

	tc.Execute("next OR")
	assertQueue(t, tc, "PRR", "B&O", "C&O")

	tc.Execute("C&O value 999")
	assertQueue(t, tc, "PRR", "B&O", "C&O")
	if got := active(tc); got != "PRR" {
		t.Fatalf("price move stole the spotlight: active = %q, want PRR", got)
	}

	tc.Execute("PRR done")
	if got := active(tc); got != "B&O" {
		t.Fatalf("active after PRR done = %q, want B&O (stored queue)", got)
	}

	// The next OR rebuilds the queue from the current prices.
	tc.Execute("next OR")
	assertQueue(t, tc, "C&O", "PRR", "B&O")
	if got := active(tc); got != "C&O" {
		t.Fatalf("active after next OR = %q, want C&O", got)
	}
}

// TestActiveQueueUndoRestoresVerbatim verifies undo restores the queue and the
// spotlight from the snapshot instead of recomputing them.
func TestActiveQueueUndoRestoresVerbatim(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	seedCorp(tc, "PRR", 100, 3)
	seedCorp(tc, "B&O", 90, 2)
	seedCorp(tc, "C&O", 80, 1)

	tc.Execute("next OR") // queue PRR, B&O, C&O; active PRR
	tc.Execute("C&O value 999")
	tc.Execute("PRR done") // active B&O from the stored queue
	if got := active(tc); got != "B&O" {
		t.Fatalf("active = %q, want B&O", got)
	}

	tc.Execute("undo")
	if got := active(tc); got != "PRR" {
		t.Fatalf("undo recomputed the spotlight: active = %q, want stored PRR", got)
	}
	assertQueue(t, tc, "PRR", "B&O", "C&O")
	if tc.State().Companies["PRR"].Done {
		t.Error("undo did not restore PRR.Done")
	}
}

// TestDoneSurvivesStockRound pins that only `next OR` refreshes the companies:
// the stock round leaves the flags, the queue and the spotlight untouched.
func TestDoneSurvivesStockRound(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	seedCorp(tc, "PRR", 100, 1)
	seedCorp(tc, "B&O", 90, 2)

	tc.Execute("next OR")
	tc.Execute("B&O done")
	if got := active(tc); got != "PRR" {
		t.Fatalf("active = %q, want PRR", got)
	}
	tc.Execute("next SR")
	if !tc.State().Companies["B&O"].Done {
		t.Error("next SR must not clear the done flags")
	}
	assertQueue(t, tc, "PRR", "B&O")
	if got := active(tc); got != "PRR" {
		t.Errorf("next SR changed the spotlight: got %q, want PRR", got)
	}
	tc.Execute("next OR")
	if tc.State().Companies["B&O"].Done {
		t.Error("next OR must clear the done flags")
	}
	assertQueue(t, tc, "PRR", "B&O")
}

// TestNextSRPlayerLifecycle covers SR start, rotation through player actions
// and wraparound; company actions must not move the pointer.
func TestNextSRPlayerLifecycle(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")
	tc.Execute("player Carol 600")
	tc.Execute("PRR float 0 10")

	tc.Execute("next SR")
	if got := tc.State().NextSRPlayer; got != "ALICE" {
		t.Fatalf("NextSRPlayer after next SR = %q, want ALICE (first registered)", got)
	}

	tc.Execute("Alice buys 1 PRR @100 from PRR")
	if got := tc.State().NextSRPlayer; got != "BOB" {
		t.Fatalf("NextSRPlayer after Alice = %q, want BOB", got)
	}
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	if got := tc.State().NextSRPlayer; got != "CAROL" {
		t.Fatalf("NextSRPlayer after Bob = %q, want CAROL", got)
	}
	tc.Execute("Carol buys 1 PRR @100 from PRR")
	if got := tc.State().NextSRPlayer; got != "ALICE" {
		t.Fatalf("NextSRPlayer after Carol = %q, want ALICE (wraparound)", got)
	}

	// A company-actor command changes state but must not advance the seat.
	tc.Execute("PRR cash +100")
	if got := tc.State().NextSRPlayer; got != "ALICE" {
		t.Fatalf("company command advanced NextSRPlayer to %q, want ALICE", got)
	}
	// Global commands are inert too.
	tc.Execute("banksize 12000")
	if got := tc.State().NextSRPlayer; got != "ALICE" {
		t.Fatalf("global command advanced NextSRPlayer to %q, want ALICE", got)
	}

	// Undo restores the seat.
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("undo")
	if got := tc.State().NextSRPlayer; got != "ALICE" {
		t.Fatalf("undo did not restore NextSRPlayer: got %q", got)
	}

	// Standard rule: the next SR starts with the player after the LAST one
	// who acted. Bob was the last actor here (pointer CAROL); an OR detour
	// and a fresh `next SR` must keep CAROL, not reset to the first seat.
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	if got := tc.State().NextSRPlayer; got != "CAROL" {
		t.Fatalf("NextSRPlayer after Bob = %q, want CAROL", got)
	}
	tc.Execute("next OR")
	tc.Execute("PRR revenue 100 keep")
	tc.Execute("PRR done")
	tc.Execute("next SR")
	if got := tc.State().NextSRPlayer; got != "CAROL" {
		t.Fatalf("next SR reset the starting player to %q, want CAROL (seat after last actor Bob)", got)
	}
}

// TestOrderCommand sets the rotation, resets the pointer and validates input.
func TestOrderCommand(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")
	tc.Execute("player Carol 600")

	res := tc.Service().Execute(mustParse(t, "order Alice Bob Carol"))
	if !res.Success {
		t.Fatalf("order failed: %s", res.Message)
	}
	if want := "Turn order: ALICE → BOB → CAROL"; res.Message != want {
		t.Errorf("message = %q, want %q", res.Message, want)
	}
	tc.Assert().TurnOrder("ALICE", "BOB", "CAROL")
	if got := tc.State().NextSRPlayer; got != "ALICE" {
		t.Errorf("NextSRPlayer = %q, want ALICE (first of the new order)", got)
	}

	// turnorder alias.
	tc.Execute("turnorder Carol Alice Bob")
	tc.Assert().TurnOrder("CAROL", "ALICE", "BOB")
	if got := tc.State().NextSRPlayer; got != "CAROL" {
		t.Errorf("NextSRPlayer = %q, want CAROL", got)
	}

	// Unknown name.
	if tc.ExecuteSilent("order Alice Bob Dave") {
		t.Error("order with an unknown player should fail")
	}
	// Duplicate.
	if tc.ExecuteSilent("order Alice Bob Bob") {
		t.Error("order with a duplicate player should fail")
	}
	// Missing player.
	if tc.ExecuteSilent("order Alice Bob") {
		t.Error("order missing a player should fail")
	}

	// Failure leaves the previous order intact.
	tc.Assert().TurnOrder("CAROL", "ALICE", "BOB")
}

// TestOrderUndoAndAdvance verifies undo reverts order+pointer and that SR
// advancement follows the new rotation.
func TestOrderUndoAndAdvance(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")
	tc.Execute("player Carol 600")
	tc.Execute("PRR float 0 10")

	tc.Execute("order Alice Bob Carol")
	tc.Execute("order Carol Alice Bob")
	if got := tc.State().NextSRPlayer; got != "CAROL" {
		t.Fatalf("NextSRPlayer = %q, want CAROL", got)
	}

	tc.Execute("undo")
	tc.Assert().TurnOrder("ALICE", "BOB", "CAROL")
	if got := tc.State().NextSRPlayer; got != "ALICE" {
		t.Fatalf("undo did not restore the pointer: got %q, want ALICE", got)
	}

	tc.Execute("next SR")
	if got := tc.State().NextSRPlayer; got != "ALICE" {
		t.Fatalf("NextSRPlayer = %q, want ALICE", got)
	}
	// Without an explicit order the rotation follows registration order (A B C).
	tc.Execute("Bob buys 1 PRR @100 from PRR")
	if got := tc.State().NextSRPlayer; got != "CAROL" {
		t.Fatalf("NextSRPlayer after Bob = %q, want CAROL", got)
	}

	// Reorder mid-SR: the pointer restarts at the first seat of the new order
	// and subsequent actions follow it.
	tc.Execute("order Carol Bob Alice")
	if got := tc.State().NextSRPlayer; got != "CAROL" {
		t.Fatalf("order reset pointer to %q, want CAROL", got)
	}
	tc.Execute("Carol buys 1 PRR @100 from PRR")
	if got := tc.State().NextSRPlayer; got != "BOB" {
		t.Fatalf("NextSRPlayer after Carol in new order = %q, want BOB", got)
	}
}

// TestActiveCommandIsGone pins that the revision removed `PRR active`: it no
// longer parses as a command.
func TestActiveCommandIsGone(t *testing.T) {
	cmd, err := game.ParseCommand("PRR active")
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if cmd != nil {
		t.Fatalf("PRR active should not parse, got %+v", cmd)
	}
	tc := testutil.NewContext(t)
	if tc.ExecuteSilent("PRR active") {
		t.Error("PRR active should not execute")
	}
}

// TestDoneSettlesOutstandingInterest pins the table pattern revenue →
// interest → done (user request 2026-11-29): marking a corporation done pays
// its outstanding interest automatically. The second done is idempotent — no
// double settlement.
func TestDoneSettlesOutstandingInterest(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR loan 5")    // $500 cash
	tc.Execute("PRR cash -450") // $50 left
	tc.Execute("next OR")       // freezes the $5 bracket, owes 5×$5

	res := tc.Service().Execute(mustParse(t, "PRR done"))
	if !res.Success {
		t.Fatalf("done rejected: %s", res.Message)
	}
	found := false
	for _, e := range res.Effects {
		if e == "PRR pays $25 interest" {
			found = true
		}
	}
	if !found {
		t.Errorf("interest settlement must ride as an effect, got %v", res.Effects)
	}
	tc.Assert().
		CompanyCash("PRR", 25).
		CompanyInterestDue("PRR", 0)
	if !tc.State().Companies["PRR"].Done {
		t.Error("PRR must be done after the settlement")
	}

	// Idempotent: the second done is a no-op without a second settlement.
	res2 := tc.Service().Execute(mustParse(t, "PRR done"))
	if res2.StateChanged {
		t.Error("second done must not change state")
	}
	tc.Assert().CompanyCash("PRR", 25)
}

// TestDoneAutoLoansForInterest pins Path A through `done`: a short treasury
// takes mandatory loans before paying.
func TestDoneAutoLoansForInterest(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR loan 5")    // $500 cash
	tc.Execute("PRR cash -490") // $10 left
	tc.Execute("next OR")       // freezes $5, owes $25

	res := tc.Service().Execute(mustParse(t, "PRR done"))
	if !res.Success {
		t.Fatalf("done rejected: %s", res.Message)
	}
	tc.Assert().
		CompanyLoans("PRR", 6). // one mandatory auto-loan
		CompanyCash("PRR", 10+100-30).
		CompanyInterestDue("PRR", 0)
	if !tc.State().Companies["PRR"].Done {
		t.Error("PRR must be done after the settlement")
	}
}

// TestDoneUnpayableInterestForcesLiquidation pins the failure branch: done on
// a corporation whose debt exceeds cash + loan capacity forces liquidation
// and grants NO done flag.
func TestDoneUnpayableInterestForcesLiquidation(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 10000")
	tc.Execute("PRR par 100 Alice")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR loan 10")    // at the 10-share cap, $1000 cash
	tc.Execute("PRR cash -1000") // $0 left
	tc.Execute("next OR")        // freezes $10, owes $100

	res := tc.Service().Execute(mustParse(t, "PRR done"))
	if !res.Success {
		t.Fatalf("done rejected: %s", res.Message)
	}
	tc.Assert().CompanyStatus("PRR", "RED")
	if tc.State().Companies["PRR"].Done {
		t.Error("a force-liquidated corporation must not get a done flag")
	}
}

// TestConsecutiveUndosReportEachRevertedCommand pins the undo REPORT (TUI
// bug report 2026-11-29): several undos in a row must each name the command
// THEY revert — not repeatedly the newest command.
func TestConsecutiveUndosReportEachRevertedCommand(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")

	first := tc.Service().Execute(mustParse(t, "undo"))
	if !first.Success || first.Message != "Undone: BOB add player" {
		t.Fatalf("first undo message = %q, want %q", first.Message, "Undone: BOB add player")
	}
	if tc.Service().GetState().Players["BOB"] != nil {
		t.Error("first undo must revert Bob's addition")
	}

	second := tc.Service().Execute(mustParse(t, "undo"))
	if !second.Success || second.Message != "Undone: ALICE add player" {
		t.Fatalf("second undo message = %q, want %q", second.Message, "Undone: ALICE add player")
	}
	if tc.Service().GetState().Players["ALICE"] != nil {
		t.Error("second undo must revert Alice's addition")
	}
}

// expectTurn checks whose turn it is and who holds the priority deal.
func expectTurn(t *testing.T, tc *testutil.Context, next, priority string) {
	t.Helper()
	s := tc.Service().GetState()
	if s.NextSRPlayer != next || s.PriorityDeal != priority {
		t.Fatalf("turn %q, priority deal %q; want %q, %q", s.NextSRPlayer, s.PriorityDeal, next, priority)
	}
}

func TestPassingKeepsPriorityDeal(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("UP par 100 5 A")
	tc.Execute("A buys 2 UP from UP")
	expectTurn(t, tc, "B", "B")

	tc.Execute("B pass")
	expectTurn(t, tc, "C", "B")
	tc.Execute("undo")
	expectTurn(t, tc, "B", "B")

	tc.Execute("B pass")
	tc.Execute("C buys 1 UP from UP") // resets the run of passes
	expectTurn(t, tc, "A", "A")
	tc.Execute("A pass")
	tc.Execute("B pass")
	res := tc.Service().Execute(mustParse(t, "C pass"))
	if len(res.Effects) != 1 || !strings.Contains(res.Effects[0], "all players passed") {
		t.Errorf("third pass must announce the end of the round, got %v", res.Effects)
	}
	tc.Execute("next OR")
	tc.Execute("next SR")
	expectTurn(t, tc, "A", "A")

	// Nobody acts: the deal stays, wherever the passing stopped.
	tc.Execute("A pass")
	tc.Execute("next OR")
	reject(t, tc, "B pass", "stock rounds")
	tc.Execute("next SR")
	expectTurn(t, tc, "A", "A")
}

func TestCompanyActionsAndCorrections(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("UP par 100 5 A")
	tc.Execute("A buys 2 UP from UP")
	tc.Execute("B buys 1 UP from UP")
	tc.Execute("C buys 1 UP from UP")
	tc.Execute("next OR")
	tc.Execute("next SR")
	expectTurn(t, tc, "A", "A")

	tc.Execute("A cash +10") // a correction is not a turn
	expectTurn(t, tc, "A", "A")

	// Company and president's own commands are the same player's turn.
	tc.Execute("UP loan 1")
	expectTurn(t, tc, "B", "B")
	tc.Execute("B sells 1 UP")
	expectTurn(t, tc, "C", "C")
	tc.Execute("C pass")
	tc.Execute("UP buys 1 UP")
	expectTurn(t, tc, "B", "B")
}

func TestAuctionStarterSetsTurn(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("UP par 100 5 A by B") // B started, A won
	expectTurn(t, tc, "C", "C")
	tc.Execute("A buys 2 UP from UP") // the certificate just won: no extra turn
	expectTurn(t, tc, "C", "C")
	tc.Execute("C pass")
	tc.Execute("A buys 1 UP from UP") // an ordinary turn
	expectTurn(t, tc, "B", "B")
	reject(t, tc, "SP par 100 5 A by Z", "not found")
}

func TestLeavingPlayerHandsOnTurn(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("A cash +0")
	tc.Execute("order A B C")
	tc.Execute("A pass")
	expectTurn(t, tc, "B", "A")
	tc.Execute("remove B")
	expectTurn(t, tc, "C", "A")
	tc.Execute("remove A")
	expectTurn(t, tc, "C", "C")
}

// Saves from before the priority deal was tracked keep the turn pointer.
func TestStalePriorityDealIsHealed(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.State().NextSRPlayer = "C" // PriorityDeal still says A
	tc.Execute("next OR")
	tc.Execute("next SR")
	expectTurn(t, tc, "C", "C")
}
