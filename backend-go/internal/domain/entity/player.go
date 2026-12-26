// internal/domain/entity/player.go
package entity

// PlayerColorPalette defines the 6 available player colors
var PlayerColorPalette = []string{
	"#E07070", // Muted Coral
	"#6B9BC3", // Muted Sky
	"#6BB37A", // Muted Sage
	"#9B7BB8", // Muted Lavender
	"#D4956A", // Muted Peach
	"#5BA3A3", // Muted Teal
}

// Player represents a player in the game
type Player struct {
	Name     string `json:"name"`
	Cash     int    `json:"cash"`
	Income   int    `json:"income"`
	Color    string `json:"color"`    // Assigned color from palette (hex)
	Bankrupt bool   `json:"bankrupt"` // Liquidation left the player unable to cover a deficit
	// Penalty is the end-of-game score deduction accumulated from rescues
	// (1849: 750 per rescue).
	Penalty int `json:"penalty,omitempty"`
}

// NewPlayer creates a new player with initial cash
func NewPlayer(name string, cash int) *Player {
	return &Player{
		Name:   name,
		Cash:   cash,
		Income: 0,
		Color:  "", // Color will be assigned when added to game
	}
}

// AdjustCash adjusts the player's cash by the given amount
func (p *Player) AdjustCash(amount int) {
	p.Cash += amount
}

// SetIncome sets the player's income
func (p *Player) SetIncome(amount int) {
	p.Income = amount
}

// Clone creates a deep copy of the player
func (p *Player) Clone() *Player {
	return &Player{
		Name:     p.Name,
		Cash:     p.Cash,
		Income:   p.Income,
		Color:    p.Color,
		Bankrupt: p.Bankrupt,
		Penalty:  p.Penalty,
	}
}
