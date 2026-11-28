package application_test

// Broadcast loan-state block: exact wire numbers for the frontend contract.
// The block is derived from LoansTaken + the effective player count, so these
// tests pin both the bracket math and the refresh points (OR start, mid-SR
// draws, undo).

import (
	"reflect"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// seq builds [first, first+step, …, last].
func seq(first, step, last int) []int {
	out := make([]int, 0, (last-first)/step+1)
	for n := first; n <= last; n += step {
		out = append(out, n)
	}
	return out
}

// newLoanContext sets up an 18USA game with the given roster and two
// corporations sized 10 and 2 (12 loans of headroom in total).
func newLoanContext(t *testing.T, players []string) *testutil.Context {
	t.Helper()
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	for _, name := range players {
		tc.Execute("player " + name + " 10000")
	}
	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 2")
	return tc
}

// TestLoanStateBeforeFirstOR pins the pre-OR floor: the block must be a valid
// $5/pool-70 snapshot, never the zero value.
func TestLoanStateBeforeFirstOR(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 10000")
	tc.Execute("player Bob 10000")

	got := tc.State().LoanState
	if got.PoolSize != 70 {
		t.Errorf("PoolSize = %d, want 70", got.PoolSize)
	}
	if got.Rate != 5 {
		t.Errorf("Rate = %d, want the $5 floor (never 0)", got.Rate)
	}
	if tc.State().InterestRate != 5 {
		t.Errorf("InterestRate = %d, want 5 (kept in sync with LoanState.Rate)", tc.State().InterestRate)
	}
	if got.NextRate != 10 {
		t.Errorf("NextRate = %d, want 10", got.NextRate)
	}
	if got.LoansToNextRate != 5 {
		t.Errorf("LoansToNextRate = %d, want 5", got.LoansToNextRate)
	}
	if want := seq(5, 5, 70); !reflect.DeepEqual(got.Brackets, want) {
		t.Errorf("Brackets = %v, want %v", got.Brackets, want)
	}
}

// TestLoanStateAtTwelveLoans pins the exact block for 12 loans at both player
// counts: 2–4p rate 15 / next 20 / 3 to next / 14×5 brackets; 5+p rate 15 /
// next 20 / 4 to next / 4+11×6 brackets.
func TestLoanStateAtTwelveLoans(t *testing.T) {
	cases := []struct {
		name         string
		players      []string
		wantBrackets []int
		wantToNext   int
	}{
		{"two-four-players", []string{"Alice", "Bob"}, seq(5, 5, 70), 3},
		{"five-plus-players", []string{"Alice", "Bob", "Carol", "Dave", "Erin"}, seq(4, 6, 70), 4},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tc := newLoanContext(t, c.players)
			tc.Execute("PRR loan 10")
			tc.Execute("B&O loan 2")

			if got := tc.State().LoansTaken; got != 12 {
				t.Fatalf("LoansTaken = %d, want 12", got)
			}
			got := tc.State().LoanState
			if got.PoolSize != 70 {
				t.Errorf("PoolSize = %d, want 70", got.PoolSize)
			}
			if got.Rate != 15 {
				t.Errorf("Rate = %d, want 15", got.Rate)
			}
			if got.NextRate != 20 {
				t.Errorf("NextRate = %d, want 20", got.NextRate)
			}
			if got.LoansToNextRate != c.wantToNext {
				t.Errorf("LoansToNextRate = %d, want %d", got.LoansToNextRate, c.wantToNext)
			}
			if !reflect.DeepEqual(got.Brackets, c.wantBrackets) {
				t.Errorf("Brackets = %v, want %v", got.Brackets, c.wantBrackets)
			}
			if tc.State().InterestRate != 15 {
				t.Errorf("InterestRate = %d, want 15", tc.State().InterestRate)
			}
		})
	}
}

// TestLoanStateUpdatesMidStockRound verifies a loan drawn during the SR (no
// `next OR`) refreshes the block immediately, bracket step included.
func TestLoanStateUpdatesMidStockRound(t *testing.T) {
	tc := newLoanContext(t, []string{"Alice", "Bob"})

	tc.Execute("PRR loan 1")
	got := tc.State().LoanState
	if got.Rate != 5 || got.NextRate != 10 || got.LoansToNextRate != 4 {
		t.Errorf("after 1 loan = rate %d / next %d / toNext %d, want 5/10/4",
			got.Rate, got.NextRate, got.LoansToNextRate)
	}

	tc.Execute("PRR loan 4") // 5 total — last loan in the $5 bracket
	got = tc.State().LoanState
	if got.Rate != 5 || got.NextRate != 10 || got.LoansToNextRate != 0 {
		t.Errorf("after 5 loans = rate %d / next %d / toNext %d, want 5/10/0",
			got.Rate, got.NextRate, got.LoansToNextRate)
	}

	tc.Execute("PRR loan 1") // 6 total — steps into $10
	got = tc.State().LoanState
	if got.Rate != 10 || got.NextRate != 15 || got.LoansToNextRate != 4 {
		t.Errorf("after 6 loans = rate %d / next %d / toNext %d, want 10/15/4",
			got.Rate, got.NextRate, got.LoansToNextRate)
	}
}

// TestLoanStateUndoRestores verifies undo brings the block back with the
// rolled-back pool draw.
func TestLoanStateUndoRestores(t *testing.T) {
	tc := newLoanContext(t, []string{"Alice", "Bob"})

	tc.Execute("PRR loan 5")
	if got := tc.State().LoanState; got.LoansToNextRate != 0 {
		t.Fatalf("after 5 loans LoansToNextRate = %d, want 0", got.LoansToNextRate)
	}

	tc.Execute("undo")

	if got := tc.State().LoansTaken; got != 0 {
		t.Errorf("LoansTaken after undo = %d, want 0", got)
	}
	got := tc.State().LoanState
	if got.Rate != 5 || got.NextRate != 10 || got.LoansToNextRate != 5 {
		t.Errorf("after undo = rate %d / next %d / toNext %d, want 5/10/5",
			got.Rate, got.NextRate, got.LoansToNextRate)
	}
	if want := seq(5, 5, 70); !reflect.DeepEqual(got.Brackets, want) {
		t.Errorf("after undo Brackets = %v, want %v", got.Brackets, want)
	}
}

// TestLoanStateCapCollapses pins the cap: no next bracket, NextRate == Rate.
func TestLoanStateCapCollapses(t *testing.T) {
	for _, c := range []struct {
		playerCount int
		wantRate    int
	}{
		{2, 70},
		{5, 60},
	} {
		state := game.NewState("cap", "18USA")
		state.PlayerCount = c.playerCount
		state.LoansTaken = game.LoanPoolSize
		state.RefreshLoanState()

		if state.LoanState.Rate != c.wantRate {
			t.Errorf("%dp cap Rate = %d, want %d", c.playerCount, state.LoanState.Rate, c.wantRate)
		}
		if state.LoanState.NextRate != c.wantRate {
			t.Errorf("%dp cap NextRate = %d, want %d", c.playerCount, state.LoanState.NextRate, c.wantRate)
		}
		if state.LoanState.LoansToNextRate != 0 {
			t.Errorf("%dp cap LoansToNextRate = %d, want 0", c.playerCount, state.LoanState.LoansToNextRate)
		}
	}
}
