// internal/domain/game/private_company.go
package game

import (
	"sort"
	"strings"
)

// PrivateCompany represents a private company owned by a player or (in
// imported saves) by a corporation. The roster lives in State.Privates; it is
// materialised on the first manual `buy` and persists with the save.
type PrivateCompany struct {
	// ID is the stable internal identifier. It differs from Name only when a
	// private shares its printed ticker with a corporation (1889 TR).
	ID        string `json:"id,omitempty"`
	Name      string `json:"name"`     // Short ID used in commands (P1…, SVN, C&SL, …)
	FullName  string `json:"fullName"` // Official display name (empty for 1830 privates)
	FaceValue int    `json:"faceValue"`
	Revenue   int    `json:"revenue"`
	Owner     string `json:"owner"`   // "" if unsold
	SoldFor   int    `json:"soldFor"` // 0 if unsold
	// Treasury is the minor's starting treasury (1846 MS/BIG4: face value +
	// the 2-train, which the tracker does not model).
	Treasury int `json:"treasury,omitempty"`
	// Closed marks a private company that has closed: it no longer pays
	// income (the roster keeps it for display/history).
	Closed bool `json:"closed,omitempty"`
	// IncomeRemoved records that closing this private already took its
	// revenue off the owner's Income. Legacy saves kept closed privates
	// without this flag; payIncome still subtracts them when it is false.
	IncomeRemoved bool `json:"incomeRemoved,omitempty"`
	// ExchangeFor is the 1860 company whose reserved share the owner may take
	// for this private.
	ExchangeFor string `json:"exchangeFor,omitempty"`
}

// ResolvePrivateToken maps a typed private token to its roster entry. Exact
// name/ID matches win, then punctuation-insensitive exact and unique-prefix
// matches (so "BO" finds the 1830 B&O private and "MH" finds M&H).
func (s *State) ResolvePrivateToken(token string) (*PrivateCompany, []string, bool) {
	raw := strings.ToUpper(strings.TrimSpace(token))
	if raw == "" {
		return nil, nil, false
	}
	if p := s.GetPrivate(raw); p != nil {
		return p, nil, true
	}
	needle := normalizeCompanyToken(raw)
	if needle == "" {
		return nil, nil, false
	}
	seen := make(map[*PrivateCompany]bool)
	var exact, prefix []*PrivateCompany
	for _, private := range s.Privates {
		if seen[private] {
			continue
		}
		seen[private] = true
		matchedExact, matchedPrefix := false, false
		for _, candidate := range []string{private.Name, private.ID} {
			if candidate == "" {
				continue
			}
			normalized := normalizeCompanyToken(candidate)
			if normalized == needle {
				matchedExact = true
			} else if strings.HasPrefix(normalized, needle) {
				matchedPrefix = true
			}
		}
		if matchedExact {
			exact = append(exact, private)
		} else if matchedPrefix {
			prefix = append(prefix, private)
		}
	}
	matches := exact
	if len(matches) == 0 {
		matches = prefix
	}
	switch len(matches) {
	case 0:
		return nil, nil, false
	case 1:
		return matches[0], nil, true
	default:
		names := make([]string, len(matches))
		for i, p := range matches {
			names[i] = p.Name
		}
		sort.Strings(names)
		return nil, names, false
	}
}

// legacyAuctionState is the retired pre-manual-buy save layout. Old saves
// stored the private roster and bid bookkeeping under a top-level "auction"
// object; only Companies carries state worth keeping (ownership, face value,
// income). State.UnmarshalJSON captures it and Migrate moves the companies
// into State.Privates.
type legacyAuctionState struct {
	Companies []*PrivateCompany `json:"companies"`
}

// GetPrivate returns the private company matching name (short name first, then
// the namespaced ID, e.g. 1889 TR-PRIV), or nil when it is not in the roster.
func (s *State) GetPrivate(name string) *PrivateCompany {
	for _, c := range s.Privates {
		if c.Name == name || (c.ID != "" && c.ID == name) {
			return c
		}
	}
	return nil
}

// CheapestUnsoldPrivate returns the lowest-face-value private without an
// owner, or nil when every private is owned / the roster is empty.
func (s *State) CheapestUnsoldPrivate() *PrivateCompany {
	var cheapest *PrivateCompany
	for _, c := range s.Privates {
		if c.Owner != "" {
			continue
		}
		if cheapest == nil || c.FaceValue < cheapest.FaceValue {
			cheapest = c
		}
	}
	return cheapest
}
