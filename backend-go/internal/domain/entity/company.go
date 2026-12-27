// internal/domain/entity/company.go
package entity

import "slices"

// Company represents a company in the game
type Company struct {
	Name        string `json:"name"`
	Cash        int    `json:"cash"`
	Value       int    `json:"value"`     // Share price
	ShareSize   int    `json:"shareSize"` // 5 or 10 typically
	Income      int    `json:"income"`
	LastRevenue int    `json:"lastRevenue"`           // Last revenue generated (for frontend display)
	Operated    bool   `json:"operated"`              // True once the company has run its first operating turn (18USA short prerequisite)
	Floated     bool   `json:"floated"`               // True once the IPO float has been completed
	MarketPos   int    `json:"marketPos"`             // Index into the market row; NotOnMarket (-1) if not on the market
	Par         int    `json:"par"`                   // IPO par price (0 = unset)
	President   string `json:"president,omitempty"`   // President (player) of the corporation; "" = vacant
	Secure      bool   `json:"secure,omitempty"`      // No other player can get more shares than the president (see UpdateSecurity)
	Loans       int    `json:"loans"`                 // Outstanding loans (18USA, $100 each)
	InterestDue int    `json:"interestDue,omitempty"` // Interest owed for the current OR (set at OR start)
	// TokensDue is the unpaid price of the station tokens a new 10-share 18USA
	// company must buy before the stock round ends (§11.6).
	TokensDue int    `json:"tokensDue,omitempty"`
	Status    string `json:"status,omitempty"` // "", "RED", "LIQUIDATED"
	// Canonical variant colors (Phase F1). Stamped at float from the resolved
	// rules profile; empty means "no canonical color" and the frontend falls
	// back to its own ticker table.
	Color     string `json:"color,omitempty"`
	TextColor string `json:"textColor,omitempty"`
	// Escrow accumulates pre-float share payments for full-capitalization
	// variants (1830): released as part of the 10×par treasury at float.
	Escrow int `json:"escrow,omitempty"`
	// MarketCell is the row/column of a two-dimensional market (1830). It is
	// derived from MarketPos (row*100+col) and broadcast for the grid renderer.
	MarketCell *MarketCoords `json:"marketCell,omitempty"`
	// Done marks that the corporation finished its actions for the current
	// operating round. Cleared on every `next OR`; purely user-driven
	// bookkeeping the frontend renders as a completed-operations marker.
	Done bool `json:"done,omitempty"`
	// MarketSince is the value of State.MarketClock when this corporation
	// last occupied its CURRENT market position. Seniority for the operating
	// order: two corporations on the same printed price operate in the order
	// they reached it (oldest first). 0 = never stamped (legacy saves).
	MarketSince uint64 `json:"marketSince,omitempty"`
	// LastCert is the holder of the variant's last certificate (1849: the 20%
	// "last" certificate): the company itself, POOL or a player. "" = unused.
	LastCert string `json:"lastCert,omitempty"`
	// EToken marks that the company bought an E-token (1849 electric option).
	EToken bool `json:"eToken,omitempty"`
	// OperatedTurns counts the operating turns the company has finished
	// (1849: from its second operating turn it may issue or redeem shares).
	OperatedTurns int `json:"operatedTurns,omitempty"`
	// Chartered marks a 1862 chartered corporation (started in Parliament):
	// unsold shares are bank-held IPO stock, later IPO buys cost par and pay
	// the bank, and the first float pays the company 10×par minus its tokens.
	Chartered bool `json:"chartered,omitempty"`
	// Trainless marks an 1862 corporation without trains: its shares count at
	// half price for obligation fines, bankruptcy payouts and final scores.
	Trainless bool `json:"trainless,omitempty"`
	// Receivership marks an 1862 corporation without a president (its
	// director certificate sits in the pool): it still operates, revenue is
	// withheld automatically, and it cannot pay dividends.
	Receivership bool `json:"receivership,omitempty"`
	// Tokens is the number of station tokens the 1862 corporation bought
	// (chartered: 3 at float; unchartered: 2–7 chosen at float).
	Tokens int `json:"tokens,omitempty"`
	// OriginalPar is the 1862 par used for refinance payouts: unchartered
	// pars snap down to the nearest chartered p cell at par time.
	OriginalPar int `json:"originalPar,omitempty"`
	// LastPresident is the most recent 1862 director who vacated the seat
	// (receivership): directorship ties are broken from that player's left.
	LastPresident string `json:"lastPresident,omitempty"`
	// Reached377 marks an 1849 corporation that has reached the L.377 endgame
	// cell at any time (rule 13): it ends the game when it finishes an
	// operating turn even if its price has fallen back. Manual `value` sets or
	// clears it; closing the company clears it.
	Reached377 bool `json:"reached377,omitempty"`
	// Trains lists the trains an 1860 company owns, smallest first.
	Trains []string `json:"trains,omitempty"`
	// Insolvent marks an 1860 company that leases trains until it buys one.
	Insolvent bool `json:"insolvent,omitempty"`
	// Dividend is what an 1860 company paid out this operating round; after
	// nationalisation the lowest ones close.
	Dividend int `json:"dividend,omitempty"`
}

// MarketCoords is a row/column pair on a two-dimensional stock market.
type MarketCoords struct {
	Row int `json:"row"`
	Col int `json:"col"`
}

// NewCompany creates a new company
func NewCompany(name string, cash, shareSize int) *Company {
	if shareSize <= 0 {
		shareSize = 10
	}
	return &Company{
		Name:      name,
		Cash:      cash,
		Value:     0,
		ShareSize: shareSize,
		Income:    0,
		MarketPos: -1, // not on the stock market until par'd (18USA)
	}
}

// AdjustCash adjusts the company's cash by the given amount
func (c *Company) AdjustCash(amount int) {
	c.Cash += amount
}

// SetValue sets the company's share value
func (c *Company) SetValue(value int) {
	c.Value = value
}

// SetIncome sets the company's income
func (c *Company) SetIncome(amount int) {
	c.Income = amount
}

// SetShareSize changes the share size
func (c *Company) SetShareSize(size int) {
	if size > 0 {
		c.ShareSize = size
	}
}

// cloneCoords deep-copies market coordinates.
func cloneCoords(in *MarketCoords) *MarketCoords {
	if in == nil {
		return nil
	}
	out := *in
	return &out
}

// Clone creates a deep copy of the company
func (c *Company) Clone() *Company {
	return &Company{
		Name:          c.Name,
		Cash:          c.Cash,
		Value:         c.Value,
		ShareSize:     c.ShareSize,
		Income:        c.Income,
		LastRevenue:   c.LastRevenue,
		Operated:      c.Operated,
		Floated:       c.Floated,
		MarketPos:     c.MarketPos,
		Par:           c.Par,
		President:     c.President,
		Secure:        c.Secure,
		Loans:         c.Loans,
		InterestDue:   c.InterestDue,
		TokensDue:     c.TokensDue,
		Status:        c.Status,
		Color:         c.Color,
		TextColor:     c.TextColor,
		Escrow:        c.Escrow,
		MarketCell:    cloneCoords(c.MarketCell),
		Done:          c.Done,
		MarketSince:   c.MarketSince,
		LastCert:      c.LastCert,
		EToken:        c.EToken,
		OperatedTurns: c.OperatedTurns,
		Chartered:     c.Chartered,
		Trainless:     c.Trainless,
		Receivership:  c.Receivership,
		Tokens:        c.Tokens,
		OriginalPar:   c.OriginalPar,
		LastPresident: c.LastPresident,
		Reached377:    c.Reached377,
		Trains:        slices.Clone(c.Trains),
		Insolvent:     c.Insolvent,
		Dividend:      c.Dividend,
	}
}
