package application_test

import (
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// Closing a company outside 1846 keeps the privates in the game.
func TestCloseKeepsPrivatesOutside1846(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("PRR par 90")
	tc.State().Privates = append(tc.State().Privates, &game.PrivateCompany{Name: "TEST", Owner: "PRR"})
	before := len(tc.State().Privates)
	tc.Execute("close PRR")
	if got := len(tc.State().Privates); got != before {
		t.Errorf("privates after close: got %d, want %d", got, before)
	}
	if got := tc.State().ClosedCorps; got != 0 {
		t.Errorf("closed count outside 1846: got %d, want 0", got)
	}
}
