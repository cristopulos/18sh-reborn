// internal/domain/game/certs.go
package game

import (
	"fmt"
	"sort"

	"18sh-backend/internal/domain/entity"
)

// 18USA certificate limits (Phase E1).
//
// Source: 18usa-constants.md — CERT_LIMIT {2:32, 3:21, 4:16, 5:16, 6:13, 7:11}.
// 18USA inherits g_1817's CERT_LIMIT_INCLUDES_PRIVATES = false, so privates are
// exempt from the limit; short positions never count either (engine
// `num_certs` counts only `counts_for_limit` share certificates).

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
//   - EXCEPT the president's certificate, which covers 2 shares (100% / 40% /
//     20% of a 2-, 5- or 10-share corporation) but is only 1 certificate →
//     subtract 1 for the president when they hold 2+ shares,
//   - player-owned privates count 1 certificate each only for profiles whose
//     Certs.PrivatesCount is set (not 18USA/1817),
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

	ops := s.Rules().Ops()
	inNoCertZone := func(company string) bool {
		comp := s.Companies[company]
		if comp == nil || !ops.Valid() {
			return false
		}
		zones := ops.Zones(comp.MarketPos)
		// Yellow (y), orange (o) and brown (b) boxes exempt the corporation's
		// certificates from the overall certificate limit.
		return zones.NoCertLimit || zones.UnlimitedHold || zones.MultipleBuy
	}

	rules := s.Rules()
	lastCertificate := rules.LastCertificate
	// President certificate cover: 2 shares (20% of a 10-share corporation)
	// for the other variants; 1862 has a 30% director certificate covering
	// three shares, which still counts as one certificate.
	presCoverRule := 2
	if rules.Certs.PresidentCertShares > 0 {
		presCoverRule = rules.Certs.PresidentCertShares
	}
	presCover := func(comp *entity.Company) int {
		cover := presCoverRule
		if comp.ShareSize > 0 && cover > comp.ShareSize {
			cover = comp.ShareSize
		}
		return cover
	}
	total := 0
	for _, share := range s.Shares {
		if share.Owner != player || share.Count <= 0 {
			continue
		}
		// 1830 §4.4: certificates of a company sitting in a yellow, orange or
		// brown box do not count.
		if inNoCertZone(share.Company) {
			continue
		}
		total += share.Count
		if comp := s.Companies[share.Company]; comp != nil {
			if cover := presCover(comp); comp.ShareSize >= 2 && comp.President == player && share.Count >= cover {
				// President certificate: cover shares, 1 cert.
				total -= cover - 1
			}
			// 1849: the last certificate is 2 shares but counts as 1 cert.
			if lastCertificate && comp.LastCert == player && share.Count >= 2 {
				total--
			}
		}
	}

	// Prospective purchase (pure calculation, no mutation).
	if extraCompany != "" && extra > 0 {
		if inNoCertZone(extraCompany) {
			return total + s.privateCertCount(player)
		}
		heldBefore := s.GetSharesHeld(player, extraCompany)
		heldAfter := heldBefore + extra
		total += extra
		// R2-G2: a president certificate of a 5/10-share corporation covers 2
		// shares but counts as one cert. The cover also applies when this very
		// purchase forms the presidency — the seat is still vacant, and the
		// buyer is the one who takes it (see assignPresident), so
		// `President == player` alone misses the first president purchase and
		// over-counts it.
		if comp := s.Companies[extraCompany]; comp != nil && comp.ShareSize >= 2 &&
			(comp.President == player || comp.President == "") {
			if cover := presCover(comp); heldAfter >= cover && heldBefore < cover {
				// The purchase forms the president certificate.
				total -= cover - 1
			}
		}
	}

	return total + s.privateCertCount(player)
}

// privateCertCount returns the certificate contribution of player-owned
// privates (1 each when the variant counts them).
func (s *State) privateCertCount(player string) int {
	if player == "" || !s.Rules().Certs.PrivatesCount {
		return 0
	}
	total := 0
	for _, private := range s.Privates {
		if private.Owner == player && !private.Closed {
			total++
		}
	}
	return total
}

// CorpsInPlay returns how many corporations are in play (1846 cert table):
// the variant's starting count for the player count minus closed corporations
// (unlaunched corporations count). Profiles without StartingCorps fall back to
// the floated count.
func (s *State) CorpsInPlay() int {
	start := s.Rules().Certs.StartingCorpsFor(s.PlayerCountForLimit())
	if start > 0 {
		corps := start - s.ClosedCorps
		if corps < 0 {
			corps = 0
		}
		return corps
	}
	corps := 0
	for _, comp := range s.Companies {
		if comp.Floated {
			corps++
		}
	}
	return corps
}

// CertLimitNow returns the certificate limit implied by the profile and the
// live game state (roster count + corporations in play).
func (s *State) CertLimitNow() int {
	certs := s.Rules().Certs
	switch certs.Rule {
	case CertRuleCorps:
		if s.PlayerCount == 0 {
			return 0
		}
		return certs.LimitForCorps(s.PlayerCount, s.CorpsInPlay())
	case CertRuleNone:
		return 0
	case CertRuleTable:
		// 1849: option-specific tables (fivecorps) can override the limit.
		if len(certs.OptionTables) > 0 && s.PlayerCount > 0 {
			return certs.LimitForWith(s.PlayerCount, s.Options)
		}
		return s.CertLimit
	default:
		return s.CertLimit
	}
}

// ExemptFromLimits reports whether the company's market cell lifts the
// certificate and ownership limits (1830 orange and brown areas).
func (s *State) ExemptFromLimits(company string) bool {
	ops := s.Rules().Ops()
	comp := s.Companies[company]
	if !ops.Valid() || comp == nil {
		return false
	}
	zones := ops.Zones(comp.MarketPos)
	return zones.UnlimitedHold || zones.MultipleBuy
}

// OwnershipPercent returns the maximum ownership percentage for a corporation
// (0 = uncapped). Engine g_1817#size_corporation: 2-share corporations keep
// max_ownership_percent 100; growing to 5/10 shares drops it to the profile's
// 60 (the engine sets 60 for every non-2-share size).
func (s *State) OwnershipPercent(company string) int {
	rules := s.Rules()
	percent := rules.Presidency.MaxOwnershipPercent
	if percent <= 0 {
		return 0
	}
	comp := s.Companies[company]
	if comp == nil || s.ExemptFromLimits(company) {
		return 0
	}
	if comp.ShareSize <= 2 {
		return 100
	}
	if s.PlayerCountForLimit() == 2 && rules.Presidency.MaxOwnershipTwoPlayerPercent > 0 {
		percent = rules.Presidency.MaxOwnershipTwoPlayerPercent
	}
	return percent
}

// HoldingLimit returns the maximum shares a player may hold (0 = uncapped).
func (s *State) HoldingLimit(company string) int {
	percent := s.OwnershipPercent(company)
	if percent <= 0 {
		return 0
	}
	return max(1, (s.Companies[company].ShareSize*percent+99)/100)
}

// overHolding lists the companies of which the player holds more than allowed.
func (s *State) overHolding(player string) []string {
	var over []string
	for name := range s.Companies {
		if limit := s.HoldingLimit(name); limit > 0 && s.GetSharesHeld(player, name) > limit {
			over = append(over, name)
		}
	}
	sort.Strings(over)
	return over
}

// MustSellFirst names the limits the player is over at the start of a
// stock-round turn (1830 4.3, 1846 5.43, 1849 9.1, 1862 6.5.2, 1889 7.3). Empty
// when within the limits or when no such rule applies, as in 1862 once the LNER
// has formed.
func (s *State) MustSellFirst(player string, certLimit int) []string {
	if !s.Rules().Certs.SellOverLimitFirst || s.certLimitLifted() {
		return nil
	}
	var reasons []string
	if count := s.GetCertCount(player); certLimit > 0 && count > certLimit {
		reasons = append(reasons, fmt.Sprintf("%d certificates, the limit is %d", count, certLimit))
	}
	for _, company := range s.overHolding(player) {
		reasons = append(reasons, fmt.Sprintf("%d of %d %s is over the %d%% limit",
			s.GetSharesHeld(player, company), s.Companies[company].ShareSize, company, s.OwnershipPercent(company)))
	}
	return reasons
}

// RefreshCertCounts recomputes the broadcast cert-count and holding-limit maps.
func (s *State) RefreshCertCounts() {
	s.OverHolding = nil
	if s.Rules().Certs.SellOverLimitFirst {
		for name := range s.Players {
			if over := s.overHolding(name); len(over) > 0 {
				if s.OverHolding == nil {
					s.OverHolding = map[string][]string{}
				}
				s.OverHolding[name] = over
			}
		}
	}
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
// Only variants with a certificate-limit model lock the roster: tracker-mode
// variants have no cert limit to derive, so their roster stays open.
func (s *State) LockPlayerCount() bool {
	if s.PlayerCount > 0 {
		return false
	}
	certs := s.Rules().Certs
	if certs.Rule == CertRuleNone {
		return false
	}
	n := len(s.Players)
	if n < 2 {
		return false
	}
	s.PlayerCount = n
	s.CertLimit = certs.LimitForWith(n, s.Options)
	return true
}

// RefreshCertLimit recomputes the stored cert limit after a game event that
// changes it (1846: corporations floating changes the corps-in-play key).
func (s *State) RefreshCertLimit() {
	if s.PlayerCount == 0 {
		return
	}
	if s.Rules().Certs.Rule == CertRuleCorps {
		s.CertLimit = s.CertLimitNow()
	}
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
