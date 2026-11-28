// internal/domain/game/types.go
package game

// RoundType represents the current round type
type RoundType string

const (
	RoundSR RoundType = "SR" // Stock Round
	RoundOR RoundType = "OR" // Operating Round
	RoundMA RoundType = "MA" // M&A round (18USA conversions/mergers; counters untouched)
	// RoundAR is the retired Acquisition Round value. Acquisition rounds are
	// played physically at the table (user decision 2026-11-28) and the results
	// are recorded directly with acquire/liquidate/red. The constant is kept so
	// older saves (and the frontend round label) still deserialize; `next AR`
	// returns a rejection pointing at the direct commands.
	RoundAR RoundType = "AR"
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
