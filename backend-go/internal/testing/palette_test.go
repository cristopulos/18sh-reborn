package testing_test

import (
	stdtesting "testing"

	"18sh-backend/internal/domain/game"
)

// Test18USAOfficialTickersHaveColors verifies the 20 official 18USA
// corporations all have variant colors (Phase A2, scan U14).
func Test18USAOfficialTickersHaveColors(t *stdtesting.T) {
	official := []string{
		"ATSF", "B&O", "C&O", "DRG", "GN", "IC", "KCS", "MILW", "MKT", "MP",
		"NYC", "N&W", "NP", "PRR", "SP", "SR", "SLSF", "TP", "UP", "WP",
	}

	colors := game.GetVariantColors("18USA")
	if colors == nil {
		t.Fatal("18USA has no color map")
	}

	for _, ticker := range official {
		if _, ok := colors[ticker]; !ok {
			t.Errorf("official 18USA ticker %q has no color mapping", ticker)
		}
	}

	// The nonexistent TMR ticker must be gone.
	if _, ok := colors["TMR"]; ok {
		t.Error("TMR should not have a color mapping (not an official 18USA ticker)")
	}
}

// Test18USALegacyAliasesHaveColors keeps old saves colorizing.
func Test18USALegacyAliasesHaveColors(t *stdtesting.T) {
	aliases := []string{
		"CO", "C_O", "BO", "B_O", "PR",
		"GNR", "MKTR", "SPR", "MPR", "SLSFR", "WPR", "KCSR", "TPR", "UPR", "NPR", "NWR", "ICR",
	}

	colors := game.GetVariantColors("18USA")
	for _, ticker := range aliases {
		if _, ok := colors[ticker]; !ok {
			t.Errorf("legacy alias %q lost its color mapping", ticker)
		}
	}

	// Alias colors must match their company's official colors.
	checks := map[string]string{
		"GNR": "GN", "MKTR": "MKT", "SPR": "SP", "MPR": "MP",
		"SLSFR": "SLSF", "WPR": "WP", "KCSR": "KCS", "TPR": "TP",
		"UPR": "UP", "NPR": "NP", "NWR": "N&W", "ICR": "IC",
		"CO": "C&O", "C_O": "C&O", "BO": "B&O", "B_O": "B&O", "PR": "PRR",
	}
	for alias, official := range checks {
		if colors[alias] != colors[official] {
			t.Errorf("alias %q colors %v should match %q colors %v",
				alias, colors[alias], official, colors[official])
		}
	}
}
