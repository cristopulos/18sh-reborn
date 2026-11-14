// internal/domain/game/certs.go
package game

// 18USA certificate limits (Phase E1).
//
// Source: 18usa-constants.md — CERT_LIMIT {2:32, 3:21, 4:16, 5:16, 6:13, 7:11}
// (privates and shorts are exempt from the limit).

// CertLimitTable is the 18USA certificate limit per player count.
var CertLimitTable = map[int]int{
	2: 32,
	3: 21,
	4: 16,
	5: 16,
	6: 13,
	7: 11,
}

// CertLimitFor returns the certificate limit for a player count.
// A result of 0 means "unlimited / unenforced" (fewer than 2 players or a
// variant without cert limits).
func CertLimitFor(playerCount int) int {
	if playerCount < 2 {
		return 0
	}
	if playerCount > 7 {
		playerCount = 7
	}
	return CertLimitTable[playerCount]
}

// GetCertCount returns the number of certificates a player holds.
//
// Model (tracker approximation):
//   - every player-held Share record contributes `count` certificates,
//   - EXCEPT the president's certificate of a 10-share corporation, which is
//     2 shares (20%) but only 1 certificate → subtract 1 for the president
//     when they hold 2+ shares of a 10-share company,
//   - a 5-share president certificate is 1 share (20%) = 1 certificate, and a
//     2-share president certificate is 1 share (50%) = 1 certificate, so no
//     adjustment is needed for those sizes,
//   - player-owned privates count 1 certificate each (they are auction-owned
//     in this app),
//   - short positions never count (they are liabilities, not certificates).
func (s *State) GetCertCount(player string) int {
	return s.certCount(player, "", 0)
}

// CertCountAfter returns the certificate count the player would have after
// acquiring `added` more shares of `company` (used to reject over-limit buys
// before any state is mutated).
func (s *State) CertCountAfter(player, company string, added int) int {
	return s.certCount(player, company, added)
}

func (s *State) certCount(player, extraCompany string, extra int) int {
	if player == "" {
		return 0
	}

	total := 0
	for _, share := range s.Shares {
		if share.Owner != player || share.Count <= 0 {
			continue
		}
		total += share.Count
		if comp := s.Companies[share.Company]; comp != nil && comp.ShareSize == 10 &&
			comp.President == player && share.Count >= 2 {
			// President certificate: 2 shares, 1 cert.
			total--
		}
	}

	// Prospective purchase (pure calculation, no mutation).
	if extraCompany != "" && extra > 0 {
		heldBefore := s.GetSharesHeld(player, extraCompany)
		heldAfter := heldBefore + extra
		total += extra
		if comp := s.Companies[extraCompany]; comp != nil && comp.ShareSize == 10 &&
			comp.President == player && heldAfter >= 2 && heldBefore < 2 {
			// The purchase forms the president certificate.
			total--
		}
	}

	// Privates: player-owned privates are 1 certificate each.
	if s.Auction != nil {
		for _, private := range s.Auction.Companies {
			if private.Owner == player {
				total++
			}
		}
	}

	return total
}

// RefreshCertCounts recomputes the broadcast cert-count map.
func (s *State) RefreshCertCounts() {
	counts := make(map[string]int, len(s.Players))
	for name := range s.Players {
		counts[name] = s.GetCertCount(name)
	}
	s.CertCounts = counts
}

// LockPlayerCount freezes the player count and derives the cert limit.
//
// Game start is proxied by the first share purchase / float / round
// transition (see the service call sites), not by the literal "second player
// joins": a tracker session adds its whole roster up front, so locking at the
// second join would forbid 3–7 player games. Once locked, adding a player is
// rejected; before the lock the count tracks the roster.
//
// Only market variants (18USA) lock: legacy variants have no cert limit.
func (s *State) LockPlayerCount() bool {
	if s.PlayerCount > 0 {
		return false
	}
	if !s.MarketActive() {
		return false
	}
	n := len(s.Players)
	if n < 2 {
		return false
	}
	s.PlayerCount = n
	s.CertLimit = CertLimitFor(n)
	return true
}

// PlayerCountForLimit returns the effective player count used by rules that
// scale with the roster (loan pool, interest brackets). Falls back to the live
// roster size when the count was never locked.
func (s *State) PlayerCountForLimit() int {
	if s.PlayerCount > 0 {
		return s.PlayerCount
	}
	return len(s.Players)
}
