package application_test

import (
	"fmt"
	"strings"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/testutil"
)

// TestLogAppendedPerCommandType verifies entries are appended for each major
// command family with round context, actor, summary and effects.
func TestLogAppendedPerCommandType(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("variant 18Mex")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("PRR revenue 100 dividend")
	tc.Execute("Bob short 1 PRR @100") // legacy save content
	tc.Execute("Alice give 50 to Bob")
	tc.Execute("next OR")
	tc.Execute("next SR")

	log := tc.State().Log
	if len(log) != 12 {
		t.Fatalf("expected 12 log entries, got %d", len(log))
	}

	type expectation struct {
		cmd    string
		round  string
		actor  string
		hasSub string
	}
	expectations := []expectation{
		{"set_bank_size", "SR", "", "Bank size set"},
		{"set_variant", "SR", "", "Variant set"},
		{"add_player", "SR", "ALICE", "Player ALICE created"},
		{"add_player", "SR", "BOB", "Player BOB created"},
		{"add_company", "SR", "PRR", "PRR floated"},
		{"set_value", "SR", "PRR", "PRR value set"},
		{"buy_shares", "SR", "ALICE", "ALICE buys 5 PRR"},
		{"pay_revenue", "SR", "PRR", "PRR generates $100 revenue"},
		{"short_shares", "SR", "BOB", "BOB shorts 1 PRR"},
		{"transfer_cash", "SR", "ALICE", "ALICE gives $50 to BOB"},
		{"next_round", "OR", "", "Next OR 1.1"},
		{"next_round", "SR", "", "Next SR 2"},
	}

	for i, exp := range expectations {
		e := log[i]
		if e.Command != exp.cmd {
			t.Errorf("entry %d: command %q, want %q", i, e.Command, exp.cmd)
		}
		if e.Round != exp.round {
			t.Errorf("entry %d: round %q, want %q", i, e.Round, exp.round)
		}
		if e.Actor != exp.actor {
			t.Errorf("entry %d: actor %q, want %q", i, e.Actor, exp.actor)
		}
		if exp.hasSub != "" && !contains(e.Summary, exp.hasSub) {
			t.Errorf("entry %d: summary %q missing %q", i, e.Summary, exp.hasSub)
		}
		if e.Seq != i+1 {
			t.Errorf("entry %d: seq %d, want %d", i, e.Seq, i+1)
		}
		if e.Time == "" {
			t.Errorf("entry %d: missing timestamp", i)
		}
	}

	// Round context on the next OR entry must reflect the post-transition state.
	if log[10].ORNumber != 1 || log[10].RoundNumber != 1 {
		t.Errorf("next OR entry round context: got ORNumber=%d RoundNumber=%d", log[10].ORNumber, log[10].RoundNumber)
	}
	// SR transition entry: round number advanced, OR reset.
	if log[11].RoundNumber != 2 || log[11].ORNumber != 1 {
		t.Errorf("next SR entry round context: got ORNumber=%d RoundNumber=%d", log[11].ORNumber, log[11].RoundNumber)
	}
}

// TestLogIncomeEffects verifies income payouts are logged as effects of the
// OR transition entry.
func TestLogIncomeEffects(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice income 50")
	tc.Execute("PRR income 25")
	tc.Execute("next OR")

	var found bool
	for _, e := range tc.State().Log {
		if e.Command == "next_round" {
			found = true
			if len(e.Effects) != 2 {
				t.Fatalf("expected 2 income effects, got %v", e.Effects)
			}
			if !contains(e.Effects[0], "ALICE +$50") || !contains(e.Effects[1], "PRR +$25") {
				t.Errorf("unexpected income effects: %v", e.Effects)
			}
			break
		}
	}
	if !found {
		t.Fatal("no next_round log entry found")
	}
}

// TestLogUncapped verifies the log keeps the FULL history (a full game runs
// thousands of entries; the display renders them scrollable and the log is
// the record to search when doubts arise).
func TestLogUncapped(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 1000")

	for i := 0; i < 600; i++ {
		tc.Execute("Alice cash +1")
	}

	log := tc.State().Log
	if len(log) != 601 {
		t.Fatalf("expected all 601 entries kept, got %d", len(log))
	}
	if log[0].Seq != 1 {
		t.Errorf("expected first entry seq 1, got %d", log[0].Seq)
	}
	if last := log[len(log)-1]; last.Seq != 601 {
		t.Errorf("expected last entry seq 601, got %d", last.Seq)
	}
}

// TestLogSurvivesSaveLoad verifies the log is persisted in the game JSON.
func TestLogSurvivesSaveLoad(t *testing.T) {
	repo := persistence.NewRepository(t.TempDir())
	svc := application.NewGameService("loggame", "18Mex", repo)

	execute := func(s string) {
		cmd, err := game.ParseCommand(s)
		if err != nil || cmd == nil {
			t.Fatalf("failed to parse command: %s", s)
		}
		if r := svc.Execute(cmd); !r.Success {
			t.Fatalf("command %q failed: %s", s, r.Message)
		}
	}
	execute("player Alice 600")
	execute("PRR float 0 10")
	execute("PRR value 100")
	execute("Alice buys 2 PRR @100 from PRR")

	if err := svc.Save(); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	loaded, err := application.LoadGame("loggame", repo)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}

	if len(loaded.GetState().Log) != 4 {
		t.Fatalf("expected 4 log entries after load, got %d", len(loaded.GetState().Log))
	}
	if last := loaded.GetState().Log[3]; last.Command != "buy_shares" || !contains(last.Summary, "ALICE buys 2 PRR") {
		t.Errorf("unexpected last entry: %+v", last)
	}
}

// TestUndoRemovesTheLogEntry verifies an undone command leaves the history.
func TestUndoRemovesTheLogEntry(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 1000")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 1 PRR @100 from PRR")
	tc.Execute("undo")

	log := tc.Service().GetState().Log
	if len(log) != 2 || log[1].Command == "buy_shares" || log[1].Command == "undo" {
		t.Fatalf("log after undo: %+v", log)
	}

	// State was actually reverted.
	tc.Assert().PlayerShares("ALICE", "PRR", 0)
}

func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}

// TestRepeatedParLogsOnce pins the history convention for a double-submitted
// par (observed live: SLSF logged "par set to $100" twice). A repeated par that
// changes nothing is a no-op: no state change, no second log entry.
func TestRepeatedParLogsOnce(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("SLSF par 100")

	before := len(tc.State().Log)
	res := tc.Service().Execute(mustParse(t, "SLSF par 100"))
	if !res.Success {
		t.Fatalf("repeated par failed: %s", res.Message)
	}
	if res.StateChanged {
		t.Errorf("repeated par must be a no-op, got %q", res.Message)
	}
	if got := len(tc.State().Log); got != before {
		t.Errorf("repeated par must not log a second entry: log %d → %d", before, got)
	}
}

// TestLoanFeedbackConvention pins the split between the main message (action +
// parameters) and the footnote effects (price move, pool accounting).
func TestLoanFeedbackConvention(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("DRG par 100")

	res := tc.Service().Execute(mustParse(t, "DRG loan 1"))
	if !res.Success {
		t.Fatalf("loan failed: %s", res.Message)
	}
	if want := "DRG takes 1 loan (+$100)"; res.Message != want {
		t.Errorf("loan message:\n want %q\n  got %q", want, res.Message)
	}
	var price, pool bool
	for _, effect := range res.Effects {
		if strings.Contains(effect, "DRG price $100 → $90") {
			price = true
		}
		if strings.Contains(effect, fmt.Sprintf("loan pool: %d left", tc.State().LoanPoolSize()-tc.State().LoansTaken)) && tc.State().LoansTaken == 1 {
			pool = true
		}
	}
	if !price || !pool {
		t.Errorf("loan effects must carry price move and pool accounting, got %v", res.Effects)
	}

	res = tc.Service().Execute(mustParse(t, "DRG repay 1"))
	if !res.Success {
		t.Fatalf("repay failed: %s", res.Message)
	}
	if want := "DRG repays 1 loan (-$100)"; res.Message != want {
		t.Errorf("repay message:\n want %q\n  got %q", want, res.Message)
	}
	wantPool := fmt.Sprintf("loan pool: %d left", tc.State().LoanPoolSize()-tc.State().LoansTaken)
	if !strings.Contains(strings.Join(res.Effects, "\n"), wantPool) {
		t.Errorf("repay effects must carry %q, got %v", wantPool, res.Effects)
	}
}

// TestTrackerFeedbackDoesNotEchoAction pins the message/effect convention for
// the turn-tracking commands: the main message states the action once and the
// effects carry only information the main does not (never the same status
// again). `red` reports where the token went and the pending liquidation;
// `done` and `unred` have no effect at all.
func TestTrackerFeedbackDoesNotEchoAction(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("DRG par 100")

	// A legacy/manual RED marker on a healthy cell can still be cleared.
	tc.State().Companies["DRG"].Status = game.CompanyStatusRed
	res := tc.Service().Execute(mustParse(t, "DRG unred"))
	if !res.Success || res.Message != "DRG RED marker cleared" || len(res.Effects) != 0 {
		t.Errorf("DRG unred: got success=%v message=%q effects=%v", res.Success, res.Message, res.Effects)
	}

	cases := []struct {
		cmd    string
		main   string
		effect []string
	}{
		{"DRG done", "DRG done for OR 1.1", nil},
		{"DRG red", "DRG marked RED", []string{
			"DRG token forced to 0l",
			"liquidation pending — record it directly with `<CO> liquidate <bid> [<buyer>]`",
		}},
	}
	for _, c := range cases {
		res := tc.Service().Execute(mustParse(t, c.cmd))
		if !res.Success {
			t.Fatalf("%s failed: %s", c.cmd, res.Message)
		}
		if res.Message != c.main {
			t.Errorf("%s message:\n want %q\n  got %q", c.cmd, c.main, res.Message)
		}
		if len(res.Effects) != len(c.effect) {
			t.Errorf("%s effects = %v, want %v", c.cmd, res.Effects, c.effect)
		} else {
			for i := range c.effect {
				if res.Effects[i] != c.effect[i] {
					t.Errorf("%s effect %d = %q, want %q", c.cmd, i, res.Effects[i], c.effect[i])
				}
			}
		}
		if joined := strings.ToLower(strings.Join(res.Effects, "\n")); strings.Contains(joined, "status") {
			t.Errorf("%s must not repeat the status in an effect, got %v", c.cmd, res.Effects)
		}
	}
}
