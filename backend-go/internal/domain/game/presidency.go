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

// MayTransferPresidency applies the tracker-scope transfer rule: the seat
// moves when another single player holds strictly more shares than the
// president. The same condition makes the seat insecure (see UpdateSecurity),
// so no separate percentage gate is needed — a president who holds strictly
// more than the buyable stock and than every other player keeps the seat.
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
	return bestName, true
}
