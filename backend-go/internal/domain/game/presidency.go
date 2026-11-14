// internal/domain/game/presidency.go
package game

// 18USA presidency rules (Phase E2, scan U3/U6).
//
// Rule: shorts make a 50% holding unsafe, so a president is only secure at
// 60% of the shares. Presidency transfers when another single player's
// holding strictly exceeds the president's while the president is below the
// 60% threshold. 2-share corporations are exempt from the 60% math (their
// president certificate is 50% = 1 share; U1), so their threshold is the
// whole share count.

// PresidentSecurePercent is the share percentage at which a presidency is safe.
const PresidentSecurePercent = 60

// PresidentThreshold returns the number of shares a president needs to be
// secure in a company of the given share size.
func PresidentThreshold(shareSize int) int {
	if shareSize <= 2 {
		// 2-share corporations: the president certificate is half the company
		// and the plan keeps the 60% math out of it (max ownership is 100%).
		return shareSize
	}
	return (shareSize*PresidentSecurePercent + 99) / 100
}

// UpdateSecurity recomputes the president-security flag for a company.
// Returns true when the flag changed.
func (s *State) UpdateSecurity(company string) bool {
	comp := s.Companies[company]
	if comp == nil {
		return false
	}
	secure := comp.President != "" &&
		s.GetSharesHeld(comp.President, company) >= PresidentThreshold(comp.ShareSize)
	if comp.Secure == secure {
		return false
	}
	comp.Secure = secure
	return true
}

// MayTransferPresidency applies the tracker-scope transfer rule: the seat
// moves only when another single player holds strictly more shares than the
// president AND the president is below the 60% security threshold.
// Returns the new president when a transfer is due.
func (s *State) MayTransferPresidency(company string) (string, bool) {
	comp := s.Companies[company]
	if comp == nil || comp.President == "" {
		return "", false
	}

	presidentHolding := s.GetSharesHeld(comp.President, company)
	if presidentHolding >= PresidentThreshold(comp.ShareSize) {
		// Secure presidency: no transfer regardless of other holdings.
		return "", false
	}

	bestName, bestHolding := "", presidentHolding
	for name := range s.Players {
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
