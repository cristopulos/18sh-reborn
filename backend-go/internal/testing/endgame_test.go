package testing_test

import (
	stdtesting "testing"

	"18sh-backend/internal/testing"
)

// TestScoringWithShortsAndPrivates verifies net worth includes cash, share
// value, short liability (negative) and private face value.
func TestScoringWithShortsAndPrivates(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")

	tc.Execute("Alice buys 5 PRR @100 from PRR") // 4500 + 5 shares
	tc.Execute("PRR revenue 0 keep")             // operated; withheld → 1 left ($95)
	tc.Execute("Bob short 2 PRR @95")            // 5190 − 2 × 95 liability

	// A private held by Alice counts at face value (P1 = $30).
	tc.Execute("set_order Alice Bob")
	tc.Execute("auction")
	tc.Execute("buy")
	if tc.State().Auction == nil {
		t.Fatal("auction state missing")
	}

	tc.Execute("end_game")

	// PRR value is $95: Alice 4500 − 30 (private) + 5×95 + 30 (face) = 4975.
	tc.Assert().
		GameOver(true).
		FinalScore("ALICE", 4975).
		FinalScore("BOB", 5000) // 5190 − 190
}

// TestScoringNonMarketFallback verifies non-market variants score shares at the
// manual company value.
func TestScoringNonMarketFallback(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 50000")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 120")
	tc.Execute("Alice buys 3 PRR @100 from PRR") // 4700 + 3 × 120

	tc.Execute("end_game")
	tc.Assert().
		GameOver(true).
		FinalScore("ALICE", 4700+360).
		FinalScore("BOB", 5000)
}

// TestFreezeAfterEndGame verifies commands are frozen but undo still works.
func TestFreezeAfterEndGame(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 5000")
	tc.Execute("PRR float 0 10")
	tc.Execute("Alice buys 2 PRR @100 from PRR")
	tc.Execute("end_game")
	tc.Assert().GameOver(true)

	if tc.ExecuteSilent("Alice buys 1 PRR @100") {
		t.Error("buys must be rejected after the game ends")
	}
	if tc.ExecuteSilent("next SR") {
		t.Error("round transitions must be rejected after the game ends")
	}
	if tc.ExecuteSilent("end_game") {
		t.Error("ending an ended game must fail")
	}

	// Undo is still allowed and reopens the game.
	if !tc.ExecuteSilent("undo") {
		t.Fatal("undo must remain available after the game ends")
	}
	tc.Assert().GameOver(false)
}

// TestEndGameLogsWinner verifies the result is written to the event log.
func TestEndGameLogsWinner(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("player Alice 6000")
	tc.Execute("player Bob 5000")
	tc.Execute("end_game")

	log := tc.State().Log
	last := log[len(log)-1]
	if last.Command != "end_game" {
		t.Fatalf("expected end_game log entry, got %q", last.Command)
	}
	if !contains(last.Summary, "winner ALICE with $6000") {
		t.Errorf("log summary should name the winner, got %q", last.Summary)
	}
	if len(last.Effects) != 2 {
		t.Errorf("expected per-player score effects, got %v", last.Effects)
	}
}
