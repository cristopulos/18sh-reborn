// internal/domain/game/presidency.go
package game

import "sort"

// 18USA presidency rules (Phase E2, scan U3/U6).
//
// Presidency transfers when another single player's holding strictly exceeds
// the president's. Security is computed from the actual holdings rather than a
// fixed percentage (see UpdateSecurity): a president is only safe when no
// other player could buy enough shares to take the seat.

// PresidentSecurePercent is retained as profile information (18USA documents a
// 60% comfortable-majority guideline). Security itself is derived from
// holdings, not from this percentage.
const PresidentSecurePercent = 60

// PresidentCertShares returns the number of shares in a corporation's
// president certificate — always 2 (18USA §6.2/§7.2): 100% of a 2-share, 40% of
// a 5-share and 20% of a 10-share corporation. It is the minimum holding a
// player needs to take the presidency.
func PresidentCertShares(shareSize int) int {
	return min(2, shareSize)
}

// UpdateSecurity recomputes the president-security flag for a company.
//
// A presidency is SECURE when no other player could hold more shares than the
// president by buying everything that is for sale: the president holds at
// least as many as the largest rival plus the buyable shares (the bank pool
// and the company's own unsold stock). A tie keeps the seat. Shares that other
// players might sell later are not counted.
//
// Where shares may be sold short every new short puts another share up for
// sale, so those count too, up to the number one player may hold.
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
		rival := 0
		for name := range s.Players {
			if name != comp.President {
				rival = max(rival, s.GetSharesHeld(name, company))
			}
		}
		reach := rival + s.GetAvailableShares(company)
		if rules := s.Rules(); rules.ShortsEnabled && rules.Market.Active() && comp.ShareSize > 2 {
			reach += max(0, comp.ShareSize-s.GetShortCount(company))
			if limit := s.HoldingLimit(company); limit > 0 {
				reach = min(reach, max(limit, rival))
			}
		}
		secure = held > 0 && held >= reach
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
// certificate (`presidents_percent`: 40% of a 5-share, 20% of a 10-share, 100%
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

	// Ties between candidates go to the one closest to the outgoing
	// president's left (§11.5).
	names := s.ClockwiseFrom(comp.President)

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

// ClockwiseFrom lists every player in seat order starting at player's left and
// ending with player. Players missing from TurnOrder (legacy saves, bankrupts)
// follow alphabetically so the result is always deterministic.
func (s *State) ClockwiseFrom(player string) []string {
	start := 0
	for i, name := range s.TurnOrder {
		if name == player {
			start = i + 1
			break
		}
	}
	seen := make(map[string]bool, len(s.Players))
	names := make([]string, 0, len(s.Players))
	for i := range s.TurnOrder {
		name := s.TurnOrder[(start+i)%len(s.TurnOrder)]
		if _, ok := s.Players[name]; ok && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	rest := make([]string, 0)
	for name := range s.Players {
		if !seen[name] {
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	return append(names, rest...)
}
