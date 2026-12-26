package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/testutil"
)

// Results and the history use the variant's own currency.
func TestResultsUseTheVariantCurrency(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	tc.Execute("player Alice 1000")
	tc.Execute("Alice cash +50")
	log := tc.State().Log
	if got := log[len(log)-1].Summary; !strings.Contains(got, "¥1050") || strings.Contains(got, "$") {
		t.Errorf("summary %q", got)
	}
}
