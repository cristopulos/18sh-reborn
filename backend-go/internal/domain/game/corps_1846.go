package game

import "slices"

// PrintedCorporation returns the exact name of one of the variant's own
// corporations, typed with or without its punctuation.
func PrintedCorporation(variant, token string) (string, bool) {
	needle := normalizeCompanyToken(token)
	for _, name := range variantCompanyOrder[variant] {
		if normalizeCompanyToken(name) == needle {
			return name, true
		}
	}
	return "", false
}

// OutOfPlay says why an 1846 corporation can never start (again): it was
// removed at setup (2.3) or closed (8.1). It returns "" when it still can.
func (s *State) OutOfPlay(token string) string {
	name, printed := PrintedCorporation(s.GameVariant, token)
	if !printed || s.GameVariant != "1846" {
		return ""
	}
	if slices.Contains(s.RemovedCorps, name) {
		return name + " is not in this game"
	}
	for _, gone := range s.Takeovers {
		if closed, ok := PrintedCorporation(s.GameVariant, gone.Company); ok && closed == name {
			return name + " has closed and cannot start again"
		}
	}
	return ""
}
