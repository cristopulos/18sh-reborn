// internal/domain/game/variants/1830.go
package variants

import "18sh-backend/internal/domain/game"

// DefaultPrivates1830 returns the default private companies for 1830
func DefaultPrivates1830() []*game.PrivateCompany {
	return []*game.PrivateCompany{
		{
			Name:      "SVN",
			FaceValue: 20,
			Revenue:   5,
			Owner:     "",
			SoldFor:   0,
		},
		{
			Name:      "C&SL",
			FaceValue: 40,
			Revenue:   10,
			Owner:     "",
			SoldFor:   0,
		},
		{
			Name:      "D&H",
			FaceValue: 70,
			Revenue:   15,
			Owner:     "",
			SoldFor:   0,
		},
		{
			Name:      "M&H",
			FaceValue: 110,
			Revenue:   20,
			Owner:     "",
			SoldFor:   0,
		},
		{
			Name:      "C&A",
			FaceValue: 160,
			Revenue:   25,
			Owner:     "",
			SoldFor:   0,
		},
		{
			// The printed ticker "B&O" is shared with the 1830 B&O
			// corporation, but unlike 1889's TR (which carries the
			// namespaced ID "TR-PRIV") this private needs no separate ID:
			// privates live in State.Auction.Companies while corporations
			// live in State.Companies, and no code path resolves a name
			// across both maps. AuctionState.GetCompany only sees privates
			// (so the auction's GetCompany("B&O") can never return the
			// corporation) and every corporation lookup (par, float, cash,
			// income, dividends) uses State.Companies only. The name is
			// therefore collision-free in the backend; renaming would only
			// churn saves, tests and the payload. If a future feature ever
			// needs a single private+corp namespace (e.g. a combined
			// autocomplete), give this private an ID like "B&O-PRIV" the
			// same way 1889 does.
			Name:      "B&O",
			FaceValue: 220,
			Revenue:   30,
			Owner:     "",
			SoldFor:   0,
		},
	}
}
