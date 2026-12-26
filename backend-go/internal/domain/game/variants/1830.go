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
			// privates live in State.Privates while corporations live in
			// State.Companies. State.GetPrivate only sees privates (so
			// GetPrivate("B&O") can never return the corporation) and every
			// corporation lookup (par, float, cash, income, dividends) uses
			// State.Companies only. `close` resolves an exact corporation
			// name first (`close B&O` closes the railroad) and otherwise
			// resolves the private token (`close BO` closes this private).
			Name:      "B&O",
			FaceValue: 220,
			Revenue:   30,
			Owner:     "",
			SoldFor:   0,
		},
	}
}
