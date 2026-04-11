// internal/domain/entity/company.go
package entity

// Company represents a company in the game
type Company struct {
	Name        string `json:"name"`
	Cash        int    `json:"cash"`
	Value       int    `json:"value"`     // Share price
	ShareSize   int    `json:"shareSize"` // 5 or 10 typically
	Income      int    `json:"income"`
	LastRevenue int    `json:"lastRevenue"` // Last revenue generated (for frontend display)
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

// Clone creates a deep copy of the company
func (c *Company) Clone() *Company {
	return &Company{
		Name:        c.Name,
		Cash:        c.Cash,
		Value:       c.Value,
		ShareSize:   c.ShareSize,
		Income:      c.Income,
		LastRevenue: c.LastRevenue,
	}
}
