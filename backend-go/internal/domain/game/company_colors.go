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

import "18sh-backend/internal/domain/entity"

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
