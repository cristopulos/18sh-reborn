package testing_test

import (
	stdtesting "testing"

	"18sh-backend/internal/testing"
)

func TestUndoPlayerCreation(t *stdtesting.T) {
	tc := testing.NewContext(t)

	tc.Execute("player Alice 600")
	tc.Assert().PlayerExists("ALICE").PlayerCash("ALICE", 600)

	tc.Execute("undo")
	tc.Assert().PlayerNotExists("ALICE")
}

func TestUndoPlayerCashAdjustment(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("player Alice 600")

	tc.Execute("Alice cash 100")
	tc.Assert().PlayerCash("ALICE", 700)

	tc.Execute("undo")
	tc.Assert().PlayerCash("ALICE", 600)
}

func TestUndoCompanyFloat(t *stdtesting.T) {
	tc := testing.NewContext(t)

	tc.Execute("PRR float 0 10")
	tc.Assert().CompanyExists("PRR").CompanyShareSize("PRR", 10)

	tc.Execute("undo")
	tc.Assert().CompanyNotExists("PRR")
}

func TestUndoBuyShares(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("Alice buys 2 PRR @100 from PRR")

	tc.Assert().
		PlayerCash("ALICE", 400).
		PlayerShares("ALICE", "PRR", 2)

	tc.Execute("undo")

	tc.Assert().
		PlayerCash("ALICE", 600).
		PlayerShares("ALICE", "PRR", 0)
}

func TestUndoSellShares(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("Alice buys 2 PRR @100 from PRR")
	tc.Execute("Alice sells 1 PRR @120")

	tc.Assert().
		PlayerCash("ALICE", 520).
		PlayerShares("ALICE", "PRR", 1)

	tc.Execute("undo")

	tc.Assert().
		PlayerCash("ALICE", 400).
		PlayerShares("ALICE", "PRR", 2)
}

func TestUndoDividends(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")
	tc.Execute("Alice buys 5 PRR @100 from PRR")
	tc.Execute("PRR dividends 100")

	tc.Assert().PlayerCash("ALICE", 150) // 600 - 500 + 50

	tc.Execute("undo")

	tc.Assert().PlayerCash("ALICE", 100) // 600 - 500 (dividends undone, but not the buy)
}

func TestMultipleUndos(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")
	tc.Execute("PRR float 0 10")

	tc.Assert().
		PlayerExists("ALICE").
		PlayerExists("BOB").
		CompanyExists("PRR")

	tc.Execute("undo")
	tc.Assert().CompanyNotExists("PRR")

	tc.Execute("undo")
	tc.Assert().PlayerNotExists("BOB").PlayerExists("ALICE")

	tc.Execute("undo")
	tc.Assert().PlayerNotExists("ALICE")
}

func TestUndoShort(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("banksize 12000")
	tc.Execute("player Alice 600")
	tc.Execute("PRR float 0 10")
	tc.Execute("PRR value 100")

	tc.Execute("PRR revenue 10 keep") // mark as operated

	tc.Execute("Alice short 3 PRR @100")
	tc.Assert().
		PlayerCash("ALICE", 900). // 600 + 300 from short
		PlayerShorts("ALICE", "PRR", 3)

	tc.Execute("undo")
	tc.Assert().
		PlayerCash("ALICE", 600).
		PlayerShorts("ALICE", "PRR", 0)
}

func TestUndoTransfer(t *stdtesting.T) {
	tc := testing.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")

	tc.Execute("Alice give 150 to Bob")
	tc.Assert().
		PlayerCash("ALICE", 450).
		PlayerCash("BOB", 750)

	tc.Execute("undo")
	tc.Assert().
		PlayerCash("ALICE", 600).
		PlayerCash("BOB", 600)
}
