// internal/domain/entity/share.go
package entity

// Share represents share ownership
type Share struct {
	Owner   string `json:"owner"`   // Player or company name
	Company string `json:"company"` // Company name
	Count   int    `json:"count"`   // Can be negative for short positions
}

// NewShare creates a new share record
func NewShare(owner, company string, count int) *Share {
	return &Share{
		Owner:   owner,
		Company: company,
		Count:   count,
	}
}

// Clone creates a deep copy of the share
func (s *Share) Clone() *Share {
	return &Share{
		Owner:   s.Owner,
		Company: s.Company,
		Count:   s.Count,
	}
}
