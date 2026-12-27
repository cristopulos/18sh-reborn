// internal/domain/game/company_colors.go
//
// Corporation color lookups. The canonical palette data lives in
// rules_profile.go (variantPalettes) so there is a single backend source of
// truth: the rules profile carries the same table and the backend stamps the
// canonical colors onto each Company record at float.
//
// The frontend keeps its own local table as a fallback, but now also consumes
// the per-company `color`/`textColor` fields from the payload.

package game

import (
	"sort"
	"strings"

	"18sh-backend/internal/domain/entity"
)

// CompanyColor represents a color scheme for a company
type CompanyColor struct {
	Background string
	Text       string
}

// GetVariantColors returns all company colors for a game variant
func GetVariantColors(variant string) map[string]CompanyColor {
	return ProfileFor(variant).Colors
}

// GetCompanyColor returns colors for a specific company in a variant
func GetCompanyColor(variant, companyName string) (CompanyColor, bool) {
	color, ok := ProfileFor(variant).Colors[companyName]
	if !ok {
		return CompanyColor{}, false
	}
	return color, true
}

// HasVariantColors checks if a variant has color mappings defined
func HasVariantColors(variant string) bool {
	return len(ProfileFor(variant).Colors) > 0
}

// AssignVariantColor stamps the variant's canonical colors onto a company when
// its ticker is in the palette. It returns true when a color was assigned.
//
// Unknown tickers keep whatever they already have (empty = the frontend falls
// back to its own table), which is what allows legacy games to keep working
// after a variant change.
func (s *State) AssignVariantColor(company *entity.Company) bool {
	if company == nil {
		return false
	}
	color, ok := s.Rules().Colors[company.Name]
	if !ok {
		return false
	}
	company.Color = color.Background
	company.TextColor = color.Text
	return true
}

// ColoredCompany is one picker candidate: an official ticker and its variant
// color scheme.
type ColoredCompany struct {
	Ticker string
	Color  CompanyColor
}

// variantCompanyOrder is the official corporation order per variant (printed /
// rules-book order). Aliases are deliberately absent: they are folded into
// their canonical ticker so the same corporation is never listed twice.
var variantCompanyOrder = map[string][]string{
	"1846":          {"GT", "PRR", "B&O", "ERIE", "IC", "C&O", "NYC"},
	"18USA":         {"ATSF", "B&O", "C&O", "DRG", "GN", "IC", "KCS", "MILW", "MKT", "MP", "NYC", "N&W", "NP", "PRR", "SP", "SR", "SLSF", "TP", "UP", "WP"},
	"18Mex":         {"NRM", "CPR", "PR", "MCR", "MR", "SPRM", "TMR", "URY", "IR", "SB", "SER"},
	"1849":          {"AFG", "ATA", "CTL", "IFT", "RCS", "SFA"},
	"1862":          {"LH", "NB", "WVR", "YN", "LE", "ESR", "LD", "ECR", "EUR", "ENR", "FDR", "NGC", "EH", "WSTI", "NS", "IB", "NE", "WF", "WNR", "SVR"},
	"1860":          {"C&N", "IOW", "IWNJ", "FYN", "NGSTL", "BHI&R", "S&C", "VY&SC"},
	"1830":          {"PRR", "NYC", "CPR", "B&O", "C&O", "ERIE", "NYNH", "B&M"},
	"1889 Shikkoku": {"AR", "IR", "SR", "KO", "TR", "KU", "UR"},
}

// variantColorAliases maps legacy/invented tickers to the official ticker so a
// save that floated "GNR" or "BO" still resolves to GN / B&O.
var variantColorAliases = map[string]map[string]string{
	"1846": {
		"B_O": "B&O", "BO": "B&O",
		"C_O": "C&O", "CO": "C&O",
	},
	"18USA": {
		"CO": "C&O", "C_O": "C&O",
		"BO": "B&O", "B_O": "B&O",
		"PR": "PRR", "GNR": "GN", "GR": "GN", "NW": "N&W", "AT&SF": "ATSF",
		"MKTR": "MKT", "SPR": "SP", "MPR": "MP",
		"SLSFR": "SLSF", "WPR": "WP", "KCSR": "KCS", "TPR": "TP", "UPR": "UP",
		"NPR": "NP", "NWR": "N&W", "ICR": "IC",
	},
	"1830": {
		"CO": "C&O", "C_O": "C&O",
		"BO": "B&O", "B_O": "B&O",
		"NNH": "NYNH", // the ticker in the rulebook
	},
	"1860": {"VYSC": "VY&SC"},
	"1889 Shikkoku": {
		"SAN": "SR", "IYO": "IR", "TAKA": "KO", "TER": "TR", "TKR": "KU",
		"AWA": "AR", "UWA": "UR",
	},
	"1862": {
		"E&H": "EH", "I&B": "IB", "L&D": "LD", "L&E": "LE", "L&H": "LH",
		"N&B": "NB", "N&E": "NE", "N&S": "NS", "Y&N": "YN", "W&F": "WF",
		"WSTI": "WSTI",
	},
}

// typedCompanyAliases are the tickers a player may type for a company that this
// tracker names differently. They never replace a company of that very name.
var typedCompanyAliases = map[string]map[string]string{
	"1830": {"NNH": "NYNH"},
	"1860": {"VYSC": "VY&SC"},
}

// CompanyAlias returns the tracker's ticker for another printed one.
func (s *State) CompanyAlias(token string) (string, bool) {
	name, ok := typedCompanyAliases[s.GameVariant][strings.ToUpper(strings.TrimSpace(token))]
	return name, ok
}

// UnfloatedColoredCompanies returns the variant's official colored
// corporations that are not already company records, in official order. Alias
// tickers are folded to their canonical name (and a floating alias counts as
// the canonical corporation), so the picker never lists the same company twice.
//
// Roster-lock aware: once the variant is locked, the locked variant wins over
// the caller's argument (the engine rejects a variant change after the first
// action), so the picker never offers names from a palette the game cannot use.
// Variants without a color map return nil and the caller degrades silently.
func UnfloatedColoredCompanies(variant string, state *State) []ColoredCompany {
	if state != nil && state.VariantLocked && state.GameVariant != "" {
		variant = state.GameVariant
	}
	if canonical, ok := CanonicalVariantName(variant); ok {
		variant = canonical
	}

	colors := ProfileFor(variant).Colors
	if len(colors) == 0 {
		return nil
	}

	aliases := variantColorAliases[variant]
	order, ok := variantCompanyOrder[variant]
	if !ok || len(order) == 0 {
		// Unknown palette with colors (a registered synthetic variant): keep a
		// deterministic order by sorting the keys; aliases are folded below.
		keys := make([]string, 0, len(colors))
		for key := range colors {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		order = keys
	}

	present := make(map[string]bool, len(colors))
	if state != nil {
		for name := range state.Companies {
			upper := strings.ToUpper(name)
			present[upper] = true
			if canonical, ok := aliases[upper]; ok {
				present[canonical] = true
			}
		}
	}

	seen := make(map[string]bool, len(order))
	out := make([]ColoredCompany, 0, len(order))
	for _, raw := range order {
		ticker := strings.ToUpper(raw)
		if canonical, ok := aliases[ticker]; ok {
			ticker = canonical
		}
		if seen[ticker] {
			continue
		}
		seen[ticker] = true
		color, ok := colors[ticker]
		if !ok || present[ticker] || state != nil && state.OutOfPlay(ticker) != "" {
			continue
		}
		out = append(out, ColoredCompany{Ticker: ticker, Color: color})
	}
	return out
}
