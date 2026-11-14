// internal/domain/game/private_company.go
package game

import (
	"sort"
)

// PrivateCompany represents a private company available in the auction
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
	// Closed marks a Phase III reminder (1846 privates close) — bookkeeping.
	Closed bool `json:"closed,omitempty"`
}

// AuctionStatus represents the current state of the auction
type AuctionStatus string

const (
	AuctionInactive AuctionStatus = ""         // No auction running
	AuctionActive   AuctionStatus = "active"   // Normal auction flow
	AuctionPaused   AuctionStatus = "paused"   // Waiting for external resolution
	AuctionComplete AuctionStatus = "complete" // Auction finished
)

// Bid represents a bid placed by a player on a private company
type Bid struct {
	Player string `json:"player"`
	Amount int    `json:"amount"`
}

// AuctionState represents the complete auction state
type AuctionState struct {
	Active           bool              `json:"active"`
	Companies        []*PrivateCompany `json:"companies"`
	CurrentOffer     string            `json:"currentOffer"` // Name of currently offered company
	Bids             map[string][]Bid  `json:"bids"`         // company name -> bids
	BidderCash       map[string]int    `json:"bidderCash"`   // player name -> committed cash
	TurnIndex        int               `json:"turnIndex"`    // Index in State.TurnOrder
	Status           AuctionStatus     `json:"status"`
	StatusMessage    string            `json:"statusMessage"`
	LastBuyer        string            `json:"lastBuyer"`        // For setting Priority Deal at end
	PassCount        int               `json:"passCount"`        // Consecutive passes (resets on bid/buy)
	AnyCompanyBought bool              `json:"anyCompanyBought"` // True once any private is bought in this auction
}

// NewAuctionState creates a new auction state with the given private companies
func NewAuctionState(companies []*PrivateCompany) *AuctionState {
	return &AuctionState{
		Active:           true,
		Companies:        companies,
		Bids:             make(map[string][]Bid),
		BidderCash:       make(map[string]int),
		TurnIndex:        0,
		Status:           AuctionActive,
		LastBuyer:        "",
		PassCount:        0,
		AnyCompanyBought: false,
	}
}

// IsCompanyInAuction checks if a company name exists in the auction
func (a *AuctionState) IsCompanyInAuction(companyName string) bool {
	for _, c := range a.Companies {
		if c.Name == companyName {
			return true
		}
	}
	return false
}

// GetCompany returns a company by name
func (a *AuctionState) GetCompany(companyName string) *PrivateCompany {
	for _, c := range a.Companies {
		if c.Name == companyName {
			return c
		}
	}
	return nil
}

// GetCurrentHighestBid returns the highest bid amount for a company
func (a *AuctionState) GetCurrentHighestBid(companyName string) (int, bool) {
	bids, exists := a.Bids[companyName]
	if !exists || len(bids) == 0 {
		return 0, false
	}

	highest := 0
	for _, bid := range bids {
		if bid.Amount > highest {
			highest = bid.Amount
		}
	}
	return highest, true
}

// GetPlayerBids returns all bids placed by a player on a specific company
func (a *AuctionState) GetPlayerBids(companyName string, playerName string) []Bid {
	var result []Bid
	bids, exists := a.Bids[companyName]
	if !exists {
		return result
	}

	for _, bid := range bids {
		if bid.Player == playerName {
			result = append(result, bid)
		}
	}
	return result
}

// GetMinimumBid returns the minimum valid bid amount for a company
func (a *AuctionState) GetMinimumBid(companyName string) int {
	company := a.GetCompany(companyName)
	if company == nil {
		return 0
	}

	highest, exists := a.GetCurrentHighestBid(companyName)
	if !exists {
		// First bid: face value + 5
		return company.FaceValue + 5
	}
	// Subsequent bids: highest + 5
	return highest + 5
}

// RecordBid records a new bid for a player on a company
func (a *AuctionState) RecordBid(companyName string, player string, amount int) {
	a.Bids[companyName] = append(a.Bids[companyName], Bid{Player: player, Amount: amount})
	a.BidderCash[player] += amount
}

// GetAvailableCash returns the available cash for a player (total - committed)
func (a *AuctionState) GetAvailableCash(totalCash int, player string) int {
	committed := a.BidderCash[player]
	return totalCash - committed
}

// CanPlaceBid checks if a player can place a bid of the given amount
func (a *AuctionState) CanPlaceBid(companyName string, player string, amount int, totalCash int) (bool, string) {
	// Check company exists
	company := a.GetCompany(companyName)
	if company == nil {
		return false, "Company not found"
	}

	// Check not already sold
	if company.Owner != "" {
		return false, "Company already sold"
	}

	// Check amount is positive
	if amount <= 0 {
		return false, "Bid must be positive"
	}

	// Check minimum bid
	minBid := a.GetMinimumBid(companyName)
	if amount < minBid {
		return false, "Minimum bid is $" + formatInt(minBid)
	}

	// Check sufficient available cash
	available := a.GetAvailableCash(totalCash, player)
	if amount > available {
		return false, "Insufficient available cash"
	}

	return true, ""
}

// ResolveAuction resolves an auction for a company
// Returns the remaining bidders after resolution and any error
func (a *AuctionState) ResolveAuction(companyName string, winner string, amount int) error {
	// Mark company as sold
	company := a.GetCompany(companyName)
	if company == nil {
		return nil
	}

	company.Owner = winner
	company.SoldFor = amount

	// Return committed cash to losers
	bids, exists := a.Bids[companyName]
	if exists {
		for _, bid := range bids {
			if bid.Player != winner {
				a.BidderCash[bid.Player] -= bid.Amount
			}
		}
	}

	// Remove bids for this company
	delete(a.Bids, companyName)

	// Record last buyer for Priority Deal tracking
	a.LastBuyer = winner

	// Resume auction
	a.Status = AuctionActive
	a.StatusMessage = ""

	return nil
}

// GetCheapestUnsold returns the cheapest unsold company (regardless of bids)
func (a *AuctionState) GetCheapestUnsold() *PrivateCompany {
	var cheapest *PrivateCompany
	for _, c := range a.Companies {
		if c.Owner != "" {
			continue
		}
		if cheapest == nil || c.FaceValue < cheapest.FaceValue {
			cheapest = c
		}
	}
	return cheapest
}

// GetCheapestUnsoldNoBid returns the cheapest unsold company with no bids
func (a *AuctionState) GetCheapestUnsoldNoBid() *PrivateCompany {
	var cheapest *PrivateCompany
	for _, c := range a.Companies {
		if c.Owner != "" {
			continue
		}
		// Check if has bids
		if bids, exists := a.Bids[c.Name]; exists && len(bids) > 0 {
			continue
		}
		if cheapest == nil || c.FaceValue < cheapest.FaceValue {
			cheapest = c
		}
	}
	return cheapest
}

// GetAllUnsoldCompanies returns all companies not yet sold
func (a *AuctionState) GetAllUnsoldCompanies() []*PrivateCompany {
	var unsold []*PrivateCompany
	for _, c := range a.Companies {
		if c.Owner == "" {
			unsold = append(unsold, c)
		}
	}
	return unsold
}

// GetAllUnsoldCompaniesSorted returns all unsold companies sorted by face value (ascending)
func (a *AuctionState) GetAllUnsoldCompaniesSorted() []*PrivateCompany {
	var unsold []*PrivateCompany
	for _, c := range a.Companies {
		if c.Owner == "" {
			unsold = append(unsold, c)
		}
	}
	sort.Slice(unsold, func(i, j int) bool {
		return unsold[i].FaceValue < unsold[j].FaceValue
	})
	return unsold
}

// AreAllCompaniesProcessed checks if all companies have been sold
func (a *AuctionState) AreAllCompaniesProcessed() bool {
	for _, c := range a.Companies {
		if c.Owner == "" {
			return false
		}
	}
	return true
}

// GetPlayerCommittedCash returns the total committed cash for a player
func (a *AuctionState) GetPlayerCommittedCash(player string) int {
	return a.BidderCash[player]
}

// AdvanceTurn moves to the next player
func (a *AuctionState) AdvanceTurn(turnOrder []string) {
	if len(turnOrder) == 0 {
		return
	}
	a.TurnIndex = (a.TurnIndex + 1) % len(turnOrder)
}

// ResetPassCount resets the pass count (when a player buys or bids)
func (a *AuctionState) ResetPassCount() {
	// Pass count is tracked in the game service level, not in AuctionState
	// This is a placeholder for the concept
}

// EndRound evaluates what happens when all players have passed consecutively.
// action: "income" if any private was bought in the auction, "price_drop" otherwise.
// message: a human-readable description of what happened.
func (a *AuctionState) EndRound() (action string, message string) {
	if a.AnyCompanyBought {
		return "income", "All privates generate income for owners!"
	}
	// No purchase yet — drop unsold prices
	for _, c := range a.Companies {
		if c.Owner == "" {
			if c.FaceValue > 5 {
				c.FaceValue -= 5
			} else {
				c.FaceValue = 0
			}
		}
	}
	return "price_drop", "All unsold privates drop by $5!"
}

// formatInt is a helper to format int as string
func formatInt(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	// For larger numbers, we need a proper implementation
	// This is a simplified version
	result := ""
	for n > 0 {
		result = string(rune('0'+n%10)) + result
		n /= 10
	}
	return result
}
