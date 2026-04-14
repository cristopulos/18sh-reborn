// internal/domain/game/state.go
package game

import (
	"18sh-backend/internal/domain/entity"
)

// State represents the complete game state
type State struct {
	GameName       string                     `json:"gameName"`
	GameVariant    string                     `json:"gameVariant"`
	Players        map[string]*entity.Player  `json:"players"`
	Companies      map[string]*entity.Company `json:"companies"`
	Shares         []*entity.Share            `json:"shares"`
	BankSize       int                        `json:"bankSize"`
	Currency       Currency                   `json:"currency"`
	Round          RoundType                  `json:"round"`
	RoundNumber    int                        `json:"roundNumber"`
	RoundingMethod RoundingMethod             `json:"roundingMethod"`
	CompanyCredits bool                       `json:"companyCredits"`
	SharesToBank   bool                       `json:"sharesToBank"`
	// Auction and turn order fields
	TurnOrder    []string      `json:"turnOrder"`    // Player names in turn order
	PriorityDeal string        `json:"priorityDeal"` // Player with priority deal token
	Auction      *AuctionState `json:"auction"`      // Current auction state
}

// NewState creates a new game state
func NewState(gameName string, gameVariant string) *State {
	return &State{
		GameName:       gameName,
		GameVariant:    gameVariant,
		Players:        make(map[string]*entity.Player),
		Companies:      make(map[string]*entity.Company),
		Shares:         make([]*entity.Share, 0),
		BankSize:       0,
		Currency:       CurrencyDollar,
		Round:          RoundSR,
		RoundNumber:    1,
		RoundingMethod: RoundingDefault,
		CompanyCredits: false,
		SharesToBank:   false,
		TurnOrder:      make([]string, 0),
		PriorityDeal:   "",
		Auction:        nil,
	}
}

// AddPlayer adds a player to the game
func (s *State) AddPlayer(player *entity.Player) {
	s.Players[player.Name] = player
}

// RemovePlayer removes a player and their shares
func (s *State) RemovePlayer(name string) {
	delete(s.Players, name)
	// Remove shares owned by this player
	newShares := make([]*entity.Share, 0)
	for _, share := range s.Shares {
		if share.Owner != name {
			newShares = append(newShares, share)
		}
	}
	s.Shares = newShares
}

// AddCompany adds a company to the game
func (s *State) AddCompany(company *entity.Company) {
	s.Companies[company.Name] = company
}

// RemoveCompany removes a company and its shares
func (s *State) RemoveCompany(name string) {
	delete(s.Companies, name)
	// Remove shares of this company
	newShares := make([]*entity.Share, 0)
	for _, share := range s.Shares {
		if share.Company != name {
			newShares = append(newShares, share)
		}
	}
	s.Shares = newShares
}

// GetSharesHeld returns the number of shares an owner holds in a company
func (s *State) GetSharesHeld(owner, company string) int {
	for _, share := range s.Shares {
		if share.Owner == owner && share.Company == company {
			return share.Count
		}
	}
	return 0
}

// AddShares adds shares to an owner's holding
func (s *State) AddShares(owner, company string, count int) {
	for _, share := range s.Shares {
		if share.Owner == owner && share.Company == company {
			share.Count += count
			if share.Count == 0 {
				// Remove entry if zero
				s.removeShareEntry(owner, company)
			}
			return
		}
	}
	// Create new share entry
	if count != 0 {
		s.Shares = append(s.Shares, entity.NewShare(owner, company, count))
	}
}

// removeShareEntry removes a share entry
func (s *State) removeShareEntry(owner, company string) {
	newShares := make([]*entity.Share, 0)
	for _, share := range s.Shares {
		if !(share.Owner == owner && share.Company == company) {
			newShares = append(newShares, share)
		}
	}
	s.Shares = newShares
}

// GetTotalSharesHeld returns the total number of shares held for a company
func (s *State) GetTotalSharesHeld(company string) int {
	total := 0
	for _, share := range s.Shares {
		if share.Company == company {
			total += share.Count
		}
	}
	return total
}

// GetAvailableShares returns the number of shares available for purchase
func (s *State) GetAvailableShares(company string) int {
	comp, exists := s.Companies[company]
	if !exists {
		return 0
	}
	// Available = ShareSize - total outstanding shares
	return comp.ShareSize - s.GetTotalSharesHeld(company)
}

// GetBankRemaining calculates remaining bank money
func (s *State) GetBankRemaining() int {
	if s.BankSize == 0 {
		return 0
	}

	totalCash := 0
	for _, player := range s.Players {
		totalCash += player.Cash
	}

	if !s.CompanyCredits {
		for _, company := range s.Companies {
			totalCash += company.Cash
		}
	}

	return s.BankSize - totalCash
}

// Clone creates a deep copy of the state
func (s *State) Clone() *State {
	clone := NewState(s.GameName, s.GameVariant)
	clone.BankSize = s.BankSize
	clone.Currency = s.Currency
	clone.Round = s.Round
	clone.RoundNumber = s.RoundNumber
	clone.RoundingMethod = s.RoundingMethod
	clone.CompanyCredits = s.CompanyCredits
	clone.SharesToBank = s.SharesToBank
	clone.PriorityDeal = s.PriorityDeal

	// Clone TurnOrder
	clone.TurnOrder = make([]string, len(s.TurnOrder))
	copy(clone.TurnOrder, s.TurnOrder)

	for name, player := range s.Players {
		clone.Players[name] = player.Clone()
	}

	for name, company := range s.Companies {
		clone.Companies[name] = company.Clone()
	}

	for _, share := range s.Shares {
		clone.Shares = append(clone.Shares, share.Clone())
	}

	// Clone Auction state if exists
	if s.Auction != nil {
		clone.Auction = &AuctionState{
			Active:        s.Auction.Active,
			CurrentOffer:  s.Auction.CurrentOffer,
			Bids:          make(map[string][]Bid),
			BidderCash:    make(map[string]int),
			TurnIndex:     s.Auction.TurnIndex,
			Status:        s.Auction.Status,
			StatusMessage: s.Auction.StatusMessage,
			PassCount:     s.Auction.PassCount,
			LastBuyer:     s.Auction.LastBuyer,
		}

		// Clone companies
		for _, c := range s.Auction.Companies {
			clone.Auction.Companies = append(clone.Auction.Companies, &PrivateCompany{
				Name:      c.Name,
				FaceValue: c.FaceValue,
				Revenue:   c.Revenue,
				Owner:     c.Owner,
				SoldFor:   c.SoldFor,
			})
		}

		// Clone bids map (slice of bids per company)
		for company, bids := range s.Auction.Bids {
			clone.Auction.Bids[company] = make([]Bid, len(bids))
			copy(clone.Auction.Bids[company], bids)
		}

		// Clone bidder cash
		for player, cash := range s.Auction.BidderCash {
			clone.Auction.BidderCash[player] = cash
		}
	}

	return clone
}
