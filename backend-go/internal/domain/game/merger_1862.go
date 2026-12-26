// internal/domain/game/merger_1862.go
//
// Pure share exchange for 1862 refinancing, mergers and acquisitions. It
// mirrors g_1862/game.rb #return_half_and_swap!, #reorder_shares,
// #affected_shares and #find_donor_share on the tracker's holding model:
// every holder owns a whole number of 10% shares; a corporation's president
// (or the pool when the corporation is in receivership) holds the 30%
// director certificate, which counts as one certificate of 3 shares.
//
// The function never touches GameService state: it returns the survivor's
// new holdings, bank payments for unswappable shares and the odd option
// certificates that stay in their holder's name for the table to resolve.
package game

import (
	"fmt"
	"sort"
	"strings"
)

// MergerCert1862 is one certificate in the exchange.
type MergerCert1862 struct {
	Corp      string
	Owner     string
	Percent   int // 10 (plain) or 30 (director)
	President bool
}

// MergerParty1862 describes one corporation's share data for the exchange.
type MergerParty1862 struct {
	Name      string
	Price     int
	President string // "" = receivership/vacant
	Chartered bool
	Holders   map[string]int // owner -> shares held (10% shares, 10 = 100%)
}

// MergerOption1862 is an odd certificate left in a holder's name as an
// option: the table may sell it (flat) or redeem it (pay the cash).
type MergerOption1862 struct {
	Holder      string
	Corp        string
	Percent     int // pricing basis: the holder's original percent for a director option
	Shares      int // shares represented by the option certificate (1 normally, 3 for the director certificate)
	SellPrice   int
	RedeemPrice int
}

// MergerInput1862 is the input of the pure exchange.
type MergerInput1862 struct {
	Type        string // "merge", "acquisition" or "refinance"
	Originator  string
	Survivor    MergerParty1862
	Nonsurvivor MergerParty1862 // zero value for refinance
	Holders     []string        // ordered holder list (share_holder_list)
	NewPrice    int
	Players     map[string]bool // who is a player (everything else is a corporation)
	// OptionChoices resolves an odd share/director option in player order:
	// holder -> "redeem" (pay, keep the share) or "sell" (relinquish to the
	// bank pool for the option value). A missing holder leaves the option
	// unresolved in the result.
	OptionChoices map[string]string
	// AvailableCash is the cash each holder has before the exchange (for a
	// company holder, the combined treasuries) used to validate a redeem
	// choice. Nil skips the affordability check (pure exchange callers).
	AvailableCash map[string]int
}

// MergerResult1862 is the outcome of the pure exchange.
type MergerResult1862 struct {
	SurvivorHoldings map[string]int // owner -> shares of the survivor
	NonsurvivorPool  int            // shares of the nonsurvivor in the pool (sanity: 10)
	Cash             map[string]int // bank payments to holders (unswappable shares)
	Options          []MergerOption1862
	Logs             []string
}

func certSumPercent1862(certs []*MergerCert1862) int {
	total := 0
	for _, cert := range certs {
		total += cert.Percent
	}
	return total
}

// sortedOptionChoiceHolders1862 returns the option-choice holders in a stable
// order so error messages do not depend on Go map iteration.
func sortedOptionChoiceHolders1862(choices map[string]string) []string {
	holders := make([]string, 0, len(choices))
	for holder := range choices {
		holders = append(holders, holder)
	}
	sort.Strings(holders)
	return holders
}

// ExchangeMerger1862 runs the 1862 share exchange. It returns a non-empty
// error message when the sanity checks fail (the caller then refuses before
// mutating any state).
func ExchangeMerger1862(in MergerInput1862) (MergerResult1862, string) {
	result := MergerResult1862{
		SurvivorHoldings: make(map[string]int),
		Cash:             make(map[string]int),
	}
	survivor := in.Survivor.Name
	refinance := in.Type == "refinance"
	nonsurvivor := ""
	if !refinance {
		nonsurvivor = in.Nonsurvivor.Name
	}
	if survivor == "" {
		return result, "merger exchange: no survivor corporation"
	}
	newPrice := in.NewPrice
	if newPrice <= 0 {
		newPrice = in.Survivor.Price
	}
	corps := []string{survivor}
	if !refinance {
		corps = append(corps, nonsurvivor)
	}

	// Build the certificate list of each corporation from the share counts.
	certsByCorp := make(map[string][]*MergerCert1862, len(corps))
	addCerts := func(party MergerParty1862) {
		if party.Name == "" {
			return
		}
		owners := make([]string, 0, len(party.Holders))
		for owner := range party.Holders {
			owners = append(owners, owner)
		}
		sort.Strings(owners)
		for _, owner := range owners {
			n := party.Holders[owner]
			if n <= 0 {
				continue
			}
			director := false
			if party.President != "" {
				director = owner == party.President && n >= 3
			} else if owner == PoolOwner {
				// Receivership: the director certificate sits in the pool.
				director = n >= 3
			}
			if director {
				certsByCorp[party.Name] = append(certsByCorp[party.Name], &MergerCert1862{
					Corp: party.Name, Owner: owner, Percent: 30, President: true,
				})
				n -= 3
			}
			for i := 0; i < n; i++ {
				certsByCorp[party.Name] = append(certsByCorp[party.Name], &MergerCert1862{
					Corp: party.Name, Owner: owner, Percent: 10,
				})
			}
		}
	}
	addCerts(in.Survivor)
	if !refinance {
		addCerts(in.Nonsurvivor)
	}

	// A choice for an unknown holder is a caller error, never a silent no-op.
	if len(in.OptionChoices) > 0 {
		held := make(map[string]bool, len(in.Holders))
		for _, holder := range in.Holders {
			held[holder] = true
		}
		for _, holder := range sortedOptionChoiceHolders1862(in.OptionChoices) {
			raw := in.OptionChoices[holder]
			if strings.TrimSpace(raw) == "" {
				continue
			}
			if !held[holder] {
				return result, fmt.Sprintf("merger exchange: unknown holder %s", holder)
			}
		}
	}

	logf := func(format string, args ...interface{}) {
		result.Logs = append(result.Logs, fmt.Sprintf(format, args...))
	}

	// Step 2: move any chartered IPO shares of the corporations to the pool.
	for _, name := range corps {
		party := in.Survivor
		if name == nonsurvivor {
			party = in.Nonsurvivor
		}
		if !party.Chartered {
			continue
		}
		moved := 0
		for _, cert := range certsByCorp[name] {
			if cert.Owner == name {
				cert.Owner = PoolOwner
				moved += cert.Percent / 10
			}
		}
		if moved > 0 {
			logf("Moved %d shares from %s IPO to the market", moved, name)
		}
	}

	// REDEEMED shares belong to the company that redeemed them. After the
	// chartered IPO move they are ordinary self-held stock, not IPO stock, so
	// fold them into the company's own holding before the treasury move.
	for _, name := range corps {
		for _, cert := range certsByCorp[name] {
			if cert.Owner == RedeemedOwner {
				cert.Owner = name
			}
		}
	}

	// Step 3: move all self-held shares of every corporation except the
	// originator to the originator.
	for _, name := range corps {
		if name == in.Originator {
			continue
		}
		for _, cert := range certsByCorp[name] {
			if cert.Owner == name {
				cert.Owner = in.Originator
			}
		}
	}

	// affected_shares(entity, corps): survivor certs by percent desc, then
	// nonsurvivor certs by percent desc.
	affected := func(owner string) []*MergerCert1862 {
		var out []*MergerCert1862
		var s []*MergerCert1862
		for _, cert := range certsByCorp[survivor] {
			if cert.Owner == owner {
				s = append(s, cert)
			}
		}
		sort.SliceStable(s, func(i, j int) bool { return s[i].Percent > s[j].Percent })
		out = append(out, s...)
		if !refinance {
			var ns []*MergerCert1862
			for _, cert := range certsByCorp[nonsurvivor] {
				if cert.Owner == owner {
					ns = append(ns, cert)
				}
			}
			sort.SliceStable(ns, func(i, j int) bool { return ns[i].Percent > ns[j].Percent })
			out = append(out, ns...)
		}
		return out
	}

	// reorder_shares: nonsurvivor certs by percent desc (director first) then
	// survivor certs by percent asc (director last); refinance: survivor asc.
	reorder := func(shares []*MergerCert1862) []*MergerCert1862 {
		if refinance {
			var out []*MergerCert1862
			for _, cert := range shares {
				if cert.Corp == survivor {
					out = append(out, cert)
				}
			}
			sort.SliceStable(out, func(i, j int) bool { return out[i].Percent < out[j].Percent })
			return out
		}
		var ns, s []*MergerCert1862
		for _, cert := range shares {
			switch cert.Corp {
			case nonsurvivor:
				ns = append(ns, cert)
			case survivor:
				s = append(s, cert)
			}
		}
		sort.SliceStable(ns, func(i, j int) bool { return ns[i].Percent > ns[j].Percent })
		sort.SliceStable(s, func(i, j int) bool { return s[i].Percent < s[j].Percent })
		return append(ns, s...)
	}

	// find_donor_share: a corporation looks only in the pool; a player looks
	// in the pool first, then in the holders after it in the holder list.
	findDonor := func(entity, corp string, percent int) *MergerCert1862 {
		firstOwnedBy := func(owner string) *MergerCert1862 {
			for _, cert := range certsByCorp[corp] {
				if cert.Owner == owner && cert.Percent == percent {
					return cert
				}
			}
			return nil
		}
		if !in.Players[entity] {
			return firstOwnedBy(PoolOwner)
		}
		if cert := firstOwnedBy(PoolOwner); cert != nil {
			return cert
		}
		idx := -1
		for i, holder := range in.Holders {
			if holder == entity {
				idx = i
				break
			}
		}
		if idx < 0 {
			idx = len(in.Holders) - 1
		}
		for _, holder := range in.Holders[idx+1:] {
			if cert := firstOwnedBy(holder); cert != nil {
				return cert
			}
		}
		return nil
	}

	// return_half_and_swap! per holder.
	appliedChoices := make(map[string]bool)
	for _, entity := range in.Holders {
		entityShares := affected(entity)
		presOptionPercent := 0
		swapCorp := ""
		var oddShare *MergerCert1862

		// A: director holding less than 60% across the affected corporations.
		hasPresidentCert := false
		var presShare *MergerCert1862
		for _, cert := range entityShares {
			if cert.President {
				hasPresidentCert = true
				presShare = cert
				break
			}
		}
		if hasPresidentCert && certSumPercent1862(entityShares) < 60 {
			swapCorp = presShare.Corp
			var marketPlain []*MergerCert1862
			for _, cert := range affected(PoolOwner) {
				if !cert.President {
					marketPlain = append(marketPlain, cert)
				}
			}
			if certSumPercent1862(marketPlain) >= 30 {
				for i := 0; i < 3 && i < len(marketPlain); i++ {
					marketPlain[i].Owner = entity
				}
				presShare.Owner = PoolOwner
				logf("%s swaps the %s director's certificate for 3 plain shares from the market", entity, swapCorp)
				entityShares = affected(entity)
			} else {
				presOptionPercent = certSumPercent1862(entityShares)
				oddShare = presShare
				moved := 0
				for _, cert := range entityShares {
					if !cert.President {
						cert.Owner = PoolOwner
						moved += cert.Percent / 10
					}
				}
				entityShares = affected(entity)
				logf("%s cannot return the %s director's certificate: %d plain shares go to the market and the director's certificate is an option certificate",
					entity, swapCorp, moved)
			}
		}

		var remaining []*MergerCert1862
		if presOptionPercent == 0 {
			// B: return half the remaining shares, rounded down to 10%s.
			totalPercent := certSumPercent1862(entityShares)
			returnPercent := (totalPercent / 20) * 10
			reordered := reorder(entityShares)
			returned := 0
			for returned < returnPercent && len(reordered) > 0 {
				share := reordered[0]
				reordered = reordered[1:]
				returned += share.Percent
				share.Owner = PoolOwner
				logf("%s returns a %d%% share of %s to the market", entity, share.Percent, share.Corp)
			}
			if totalPercent != returnPercent*2 && len(reordered) > 0 {
				oddShare = reordered[0]
			}
			remaining = reordered
		}

		if refinance {
			// C is skipped for refinancing.
		} else if presOptionPercent != 0 && swapCorp == nonsurvivor {
			// Director-certificate option of the nonsurvivor.
			oldShare := (*MergerCert1862)(nil)
			for _, cert := range entityShares {
				if cert.President {
					oldShare = cert
					break
				}
			}
			if oldShare == nil {
				return result, fmt.Sprintf("merger exchange: %s has no nonsurvivor director certificate to swap", entity)
			}
			if swap := findDonor(entity, survivor, 30); swap != nil {
				donor := swap.Owner
				oldShare.Owner = donor
				swap.Owner = entity
				oddShare = swap
				logf("%s swaps the director's certificate with %s", entity, donor)
			} else {
				var price int
				switch presOptionPercent {
				case 50:
					price = newPrice * 5 / 2
				case 40:
					price = newPrice * 2
				default:
					price = newPrice * 3 / 2
				}
				oldShare.Owner = PoolOwner
				result.Cash[entity] += price
				oddShare = nil
				logf("%s sells the non-survivor director certificate option for %d", entity, price)
			}
		} else if presOptionPercent == 0 {
			// Remaining nonsurvivor certificates: swap for survivor shares if a
			// donor exists, otherwise sell to the bank (odd share at half).
			var oldShares []*MergerCert1862
			for i := len(remaining) - 1; i >= 0; i-- {
				if remaining[i].Corp == nonsurvivor {
					oldShares = append(oldShares, remaining[i])
				}
			}
			for _, os := range oldShares {
				if os.Percent != 10 {
					return result, fmt.Sprintf("merger exchange: a %d%% non-survivor certificate of %s remained for %s",
						os.Percent, nonsurvivor, entity)
				}
				if swap := findDonor(entity, survivor, 10); swap != nil {
					donor := swap.Owner
					os.Owner = donor
					swap.Owner = entity
					if os == oddShare {
						oddShare = swap
					}
					logf("%s swaps a %s share for a %s share from %s", entity, nonsurvivor, survivor, donor)
				} else {
					price := newPrice
					if os == oddShare {
						// 5.2.4(3): option shares sold this way are sold at half the
						// current share price, rounded UP.
						price = (newPrice + 1) / 2
					}
					os.Owner = PoolOwner
					result.Cash[entity] += price
					if os == oddShare {
						logf("%s sells a non-survivor option share for %d", entity, price)
						oddShare = nil
					} else {
						logf("%s sells a non-survivor share for %d", entity, price)
					}
				}
			}
		}

		// D: the odd option share / option director certificate stays in the
		// holder's name; the tracker reports the sell and redeem prices.
		if oddShare != nil {
			if !refinance && oddShare.Corp == nonsurvivor {
				return result, fmt.Sprintf("merger exchange: odd share is a non-survivor share of %s", nonsurvivor)
			}
			var sellPrice, redeemPrice, percent, shares int
			if presOptionPercent != 0 {
				sellPrice = newPrice * presOptionPercent / 20
				redeemPrice = newPrice * (60 - presOptionPercent) / 20
				percent = presOptionPercent
				shares = 3 // the director's certificate
			} else {
				sellPrice = newPrice / 2
				redeemPrice = sellPrice
				percent = 10
				shares = 1
			}
			choice := strings.ToLower(strings.TrimSpace(in.OptionChoices[entity]))
			switch choice {
			case "":
				result.Options = append(result.Options, MergerOption1862{
					Holder: entity, Corp: oddShare.Corp, Percent: percent, Shares: shares,
					SellPrice: sellPrice, RedeemPrice: redeemPrice,
				})
				logf("%s keeps a %d%% option certificate of %s (sell %d / redeem %d)", entity, percent, oddShare.Corp, sellPrice, redeemPrice)
			case "redeem":
				if in.AvailableCash != nil {
					available := in.AvailableCash[entity] + result.Cash[entity]
					if available < redeemPrice {
						return result, fmt.Sprintf("%s cannot pay %d to redeem the option certificate (available %d)", entity, redeemPrice, available)
					}
				}
				result.Cash[entity] -= redeemPrice
				appliedChoices[entity] = true
				logf("%s redeems a %d%% option certificate of %s for %d", entity, percent, oddShare.Corp, redeemPrice)
			case "sell":
				oddShare.Owner = PoolOwner
				result.Cash[entity] += sellPrice
				appliedChoices[entity] = true
				logf("%s relinquishes a %d%% option certificate of %s for %d", entity, percent, oddShare.Corp, sellPrice)
			default:
				return result, fmt.Sprintf("merger exchange: option choice for %s must be redeem or sell", entity)
			}
		}
	}

	// A named holder with no option in this exchange is refused.
	for _, holder := range sortedOptionChoiceHolders1862(in.OptionChoices) {
		raw := in.OptionChoices[holder]
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if !appliedChoices[holder] {
			return result, fmt.Sprintf("merger exchange: %s has no option in this exchange", holder)
		}
	}

	// Survivor holdings from the final certificate list. The combined company
	// holder may be the initiating (absorbed) corporation; its resulting
	// survivor shares belong to the survivor.
	for _, cert := range certsByCorp[survivor] {
		owner := cert.Owner
		if owner == in.Originator && in.Originator != survivor {
			owner = survivor
		}
		result.SurvivorHoldings[owner] += cert.Percent / 10
	}
	totalSurvivor := 0
	for _, count := range result.SurvivorHoldings {
		totalSurvivor += count
	}
	if totalSurvivor != 10 {
		return result, fmt.Sprintf("merger exchange: %s totals %d%% instead of 100%%", survivor, totalSurvivor*10)
	}
	if !refinance {
		poolNS := 0
		for _, cert := range certsByCorp[nonsurvivor] {
			if cert.Owner == PoolOwner {
				poolNS += cert.Percent / 10
			}
		}
		if poolNS != 10 {
			return result, fmt.Sprintf("merger exchange: the market holds %d%% of %s instead of 100%%", poolNS*10, nonsurvivor)
		}
		result.NonsurvivorPool = poolNS
	}
	return result, ""
}
