// internal/domain/game/types.go
package game

// RoundType represents the current round type
type RoundType string

const (
	RoundSR    RoundType = "SR"    // Stock Round
	RoundOR    RoundType = "OR"    // Operating Round
	RoundMA    RoundType = "MA"    // M&A round (18USA conversions/mergers; counters untouched)
	RoundDraft RoundType = "DRAFT" // private-company draft round (1846)
)

// RoundingMethod represents the dividend rounding method
type RoundingMethod string

const (
	RoundingDefault RoundingMethod = "default"
	RoundingUp      RoundingMethod = "up"
	Rounding1837    RoundingMethod = "1837"
)

// Currency represents the game currency
type Currency string

const (
	CurrencyDollar Currency = "$"
	CurrencyPound  Currency = "£"
	CurrencyEuro   Currency = "€"
	CurrencyYen    Currency = "¥"
)
