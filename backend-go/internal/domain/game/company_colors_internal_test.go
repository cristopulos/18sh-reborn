package game

import (
	"reflect"
	"testing"

	"18sh-backend/internal/domain/entity"
)

func coloredState(variant string) *State {
	state := NewState("colors-test", variant)
	return state
}

func tickers(candidates []ColoredCompany) []string {
	out := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		out = append(out, candidate.Ticker)
	}
	return out
}

// TestUnfloatedColoredCompaniesOrderAndFilter pins official order, existing
// record filtering, and canonical colors.
func TestUnfloatedColoredCompaniesOrderAndFilter(t *testing.T) {
	state := coloredState("18USA")

	candidates := UnfloatedColoredCompanies("18USA", state)
	if len(candidates) != 20 {
		t.Fatalf("18USA: want 20 official tickers, got %d (%v)", len(candidates), tickers(candidates))
	}
	if candidates[0].Ticker != "ATSF" || candidates[1].Ticker != "B&O" {
		t.Errorf("official order: want ATSF, B&O first, got %v", tickers(candidates))
	}
	if candidates[0].Color.Background == "" {
		t.Error("candidates must carry their color scheme")
	}

	// An already-present company is excluded (here after a par/float record).
	state.AddCompany(&entity.Company{Name: "GN", ShareSize: 10})
	candidates = UnfloatedColoredCompanies("18USA", state)
	if len(candidates) != 19 {
		t.Fatalf("after GN: want 19, got %d", len(candidates))
	}
	for _, candidate := range candidates {
		if candidate.Ticker == "GN" {
			t.Error("floated GN must not be offered")
		}
	}
}

// TestUnfloatedColoredCompaniesAliasDedup verifies legacy aliases resolve to
// their canonical ticker: a floated alias excludes the canonical company and
// alias tickers never appear in the picker.
func TestUnfloatedColoredCompaniesAliasDedup(t *testing.T) {
	tests := []struct {
		variant string
		alias   string
		hidden  string
	}{
		{"18USA", "GNR", "GN"},
		{"18USA", "BO", "B&O"},
		{"18USA", "PR", "PRR"},
		{"1830", "CO", "C&O"},
		{"1846", "BO", "B&O"},
		{"1889 Shikkoku", "SAN", "SR"},
	}

	for _, tt := range tests {
		t.Run(tt.variant+"/"+tt.alias, func(t *testing.T) {
			state := coloredState(tt.variant)
			state.AddCompany(&entity.Company{Name: tt.alias, ShareSize: 10})

			candidates := UnfloatedColoredCompanies(tt.variant, state)
			seen := make(map[string]int, len(candidates))
			for _, candidate := range candidates {
				seen[candidate.Ticker]++
			}
			if seen[tt.hidden] != 0 {
				t.Errorf("%s alias %s must hide canonical %s, got %v",
					tt.variant, tt.alias, tt.hidden, tickers(candidates))
			}
			if seen[tt.alias] != 0 {
				t.Errorf("alias %s must never be offered", tt.alias)
			}
			baseLen := len(UnfloatedColoredCompanies(tt.variant, coloredState(tt.variant)))
			if len(candidates) != baseLen-1 {
				t.Errorf("alias %s: want %d candidates after hiding one, got %d (%v)",
					tt.alias, baseLen-1, len(candidates), tickers(candidates))
			}
		})
	}
}

// TestUnfloatedColoredCompaniesLockedVariant verifies the locked variant wins
// over the caller's argument (the engine rejects variant changes post-lock).
func TestUnfloatedColoredCompaniesLockedVariant(t *testing.T) {
	state := coloredState("18USA")
	state.VariantLocked = true

	candidates := UnfloatedColoredCompanies("1830", state)
	if len(candidates) != 20 || candidates[0].Ticker != "ATSF" {
		t.Errorf("locked 18USA must win over the 1830 argument, got %v", tickers(candidates))
	}

	state.VariantLocked = false
	candidates = UnfloatedColoredCompanies("1830", state)
	if candidates[0].Ticker != "PRR" {
		t.Errorf("unlocked variant argument should be honored, got %v", tickers(candidates))
	}
}

// TestUnfloatedColoredCompaniesEmptyCases covers map-less and fully-floated
// variants.
func TestUnfloatedColoredCompaniesEmptyCases(t *testing.T) {
	if got := UnfloatedColoredCompanies("made-up", coloredState("made-up")); len(got) != 0 {
		t.Errorf("map-less variant must return no candidates, got %v", tickers(got))
	}

	state := coloredState("1862")
	for _, ticker := range []string{
		"LH", "NB", "WVR", "YN", "LE", "ESR", "LD", "ECR", "EUR", "ENR",
		"FDR", "NGC", "EH", "WSTI", "NS", "IB", "NE", "WF", "WNR", "SVR",
	} {
		state.AddCompany(&entity.Company{Name: ticker, ShareSize: 10})
	}
	if got := UnfloatedColoredCompanies("1862", state); len(got) != 0 {
		t.Errorf("all-floated variant must return no candidates, got %v", tickers(got))
	}
}

// TestUnfloatedColoredCompaniesDeterministic verifies repeated calls return the
// same official order.
func TestUnfloatedColoredCompaniesDeterministic(t *testing.T) {
	state := coloredState("1862")
	first := UnfloatedColoredCompanies("1862", state)
	second := UnfloatedColoredCompanies("1862", state)
	if !reflect.DeepEqual(first, second) {
		t.Errorf("helper is not deterministic:\nfirst:  %v\nsecond: %v", tickers(first), tickers(second))
	}
	if len(first) != 20 || first[0].Ticker != "LH" {
		t.Errorf("1862 official order: want LH first, got %v", tickers(first))
	}
}
