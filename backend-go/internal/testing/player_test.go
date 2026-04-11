package testing_test

import (
	stdtesting "testing"

	"18sh-backend/internal/testing"
)

func TestPlayerCreation(t *stdtesting.T) {
	tc := testing.NewContext(t)

	tc.Execute("player Alice 600")

	tc.Assert().
		PlayerCash("ALICE", 600).
		PlayerIncome("ALICE", 0)
}

func TestPlayerCashAdjustment(t *stdtesting.T) {
	tc := testing.NewContext(t)

	tc.Execute("player Alice 600")

	tc.Execute("Alice cash 100")
	tc.Assert().PlayerCash("ALICE", 700)

	tc.Execute("Alice cash -50")
	tc.Assert().PlayerCash("ALICE", 650)
}

func TestPlayerRemoval(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")

	tc.Assert().PlayerExists("ALICE").PlayerExists("BOB")

	tc.Execute("remove Alice")

	tc.Assert().PlayerNotExists("ALICE").PlayerExists("BOB")
}
