// internal/domain/game/presidency.go
package game

import "sort"

// 18USA presidency rules (Phase E2, scan U3/U6).
//
// Presidency transfers when another single player's holding strictly exceeds
// the president's. Security is computed from the actual board position rather
// than a fixed percentage (see UpdateSecurity): a president is only safe when
// no single buyer could take the seat in a sellout.

// PresidentSecurePercent is retained as profile information (18USA documents a
// 60% comfortable-majority guideline). Security itself is derived from
// holdings, not from this percentage.
const PresidentSecurePercent = 60

// PresidentCertShares returns the number of shares in a corporation's
// president certificate: 2 shares for 5- and 10-share corporations (40% / 20%)
// and 1 share for a 2-share corporation (50%). This is the engine's
// `Corporation#presidents_percent` expressed in shares — the minimum holding a
// player needs to take (or keep) the presidency.
func PresidentCertShares(shareSize int) int {
	if shareSize <= 2 {
		return 1
	}
	return 2
}

// UpdateSecurity recomputes the president-security flag for a company.
//
// A presidency is SECURE when no single buyer could take the seat in a
// sellout: the president must hold strictly more shares than are still
// buyable (the bank pool plus the company's own unsold stock, i.e.
// GetAvailableShares) and strictly more than every other single player. The
// percentage threshold is gone — a 20% president of a 1830 corporation is not
// secure while most of the stock is still buyable, and a 60% president is.
//
// Returns true when the flag changed.
func (s *State) UpdateSecurity(company string) bool {
	comp := s.Companies[company]
	if comp == nil {
		return false
	}
	secure := false
	if comp.President != "" {
		held := s.GetSharesHeld(comp.President, company)
		secure = held > 0 && held > s.GetAvailableShares(company)
		if secure {
			for name := range s.Players {
				if name == comp.President {
					continue
				}
				if s.GetSharesHeld(name, company) >= held {
					secure = false
					break
				}
			}
		}
	}
	if comp.Secure == secure {
		return false
	}
	comp.Secure = secure
	return true
}

// MayTransferPresidency applies the engine's transfer rule: the seat moves
// when another single player holds strictly more shares than the president
// (ties keep the seat) AND that player holds at least the president
// certificate (`presidents_percent`: 40% of a 5-share, 20% of a 10-share, 50%
// of a 2-share corporation). Without the floor a 20% holder of a 5-share
// corporation would be handed a 40% presidency. When no candidate qualifies
// the seat stays with the current president.
// Returns the new president when a transfer is due.
func (s *State) MayTransferPresidency(company string) (string, bool) {
	comp := s.Companies[company]
	if comp == nil || comp.President == "" {
		return "", false
	}

	presidentHolding := s.GetSharesHeld(comp.President, company)

	// Deterministic order: the map iteration order must not decide ties.
	names := make([]string, 0, len(s.Players))
	for name := range s.Players {
		names = append(names, name)
	}
	sort.Strings(names)

	bestName, bestHolding := "", presidentHolding
	for _, name := range names {
		if name == comp.President {
			continue
		}
		if held := s.GetSharesHeld(name, company); held > bestHolding {
			bestName, bestHolding = name, held
		}
	}
	if bestName == "" {
		return "", false
	}
	if bestHolding < PresidentCertShares(comp.ShareSize) {
		// The leading holder cannot hold the president certificate.
		return "", false
	}
	return bestName, true
}
