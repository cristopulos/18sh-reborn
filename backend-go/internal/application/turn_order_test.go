package application_test

import (
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// TestRegistrationTurnOrder verifies turn order now follows player registration
// order and survives player removal.
func TestRegistrationTurnOrder(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")
	tc.Execute("player Carol 600")
	tc.Assert().TurnOrder("ALICE", "BOB", "CAROL").PriorityDeal("ALICE")

	tc.Execute("remove BOB")
	tc.Assert().
		PlayerNotExists("BOB").
		TurnOrder("ALICE", "CAROL").
		PriorityDeal("ALICE")
}

// TestSetOrderRetired verifies both spellings parse to the retirement command
// and produce the documented message instead of "unknown command".
func TestSetOrderRetired(t *testing.T) {
	const want = "`set-order` is retired — the private draft was removed; turn order follows player registration order (`player <name>` adds players in seat order)"

	for _, input := range []string{"set_order ALICE BOB", "set-order ALICE BOB"} {
		cmd, err := game.ParseCommand(input)
		if err != nil {
			t.Fatalf("parse %q: %v", input, err)
		}
		if cmd == nil || cmd.Type != game.CmdRetiredSetOrder {
			t.Fatalf("%q should parse to the retirement command, got %+v", input, cmd)
		}

		tc := testutil.NewContext(t)
		res := tc.Service().Execute(cmd)
		if res.Success {
			t.Errorf("%q must be rejected", input)
		}
		if res.Message != want {
			t.Errorf("%q retirement message:\n want %q\n  got %q", input, want, res.Message)
		}
	}

	// Removed auction verbs must still fail to parse.
	for _, retired := range []string{"auction", "start_auction", "pass", "resolve ALICE 50", "end_auction", "force_end_auction", "bid 50 C&SL"} {
		if got, _ := game.ParseCommand(retired); got != nil {
			t.Errorf("%q should no longer parse, got %+v", retired, got)
		}
	}
}
