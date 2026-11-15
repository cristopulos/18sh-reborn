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
	Shorts         []entity.Share             `json:"shorts,omitempty"` // Open short positions (owner/company, positive count)
	BankSize       int                        `json:"bankSize"`
	Currency       Currency                   `json:"currency"`
	Round          RoundType                  `json:"round"`
	RoundNumber    int                        `json:"roundNumber"`
	ORNumber       int                        `json:"orNumber"` // Operating round number within the current stock round
	RoundingMethod RoundingMethod             `json:"roundingMethod"`
	CompanyCredits bool                       `json:"companyCredits"`
	SharesToBank   bool                       `json:"sharesToBank"`
	// Auction and turn order fields
	TurnOrder    []string      `json:"turnOrder"`    // Player names in turn order
	PriorityDeal string        `json:"priorityDeal"` // Player with priority deal token
	Auction      *AuctionState `json:"auction"`      // Current auction state
	// Certificate limits (18USA). PlayerCount is frozen at game start; a zero
	// PlayerCount means "not locked" (legacy saves / unlimited).
	PlayerCount int            `json:"playerCount"`
	CertLimit   int            `json:"certLimit"`
	CertCounts  map[string]int `json:"certCounts,omitempty"`
	// Shared loan pool (18USA): total loans taken and the current $5-step rate.
	LoansTaken   int `json:"loansTaken"`
	InterestRate int `json:"interestRate"`
	// Game end (E6).
	GameOver    bool           `json:"gameOver"`
	FinalScores map[string]int `json:"finalScores,omitempty"`
	// Variant lock (F1): the variant freezes at the first game action so the
	// ruleset cannot change under an in-progress game.
	VariantLocked bool `json:"variantLocked"`
	// Phase is the bookkeeping-only phase counter for 1830/1846 (F2/F3).
	Phase int `json:"phase,omitempty"`
	// Draft is the 1846 private-company draft state.
	Draft *DraftState `json:"draft,omitempty"`
	// EndgameTriggered is set when a corporation's price lands on an `e`
	// (endgame) market cell; the profile's EndgameTiming decides when play
	// actually stops.
	EndgameTriggered bool `json:"endgame,omitempty"`
	// SaleBundles records the round token ("SR3") in which a player sold a
	// company: 1830 no-rebuy-until-next-SR and 1846 must-sell-in-blocks.
	SaleBundles map[string]string `json:"saleBundles,omitempty"`
	// RulesProfile is the broadcast summary of the resolved rules profile.
	RulesProfile *RulesProfileSummary `json:"rulesProfile,omitempty"`
	// MarketLayout is the resolved market layout (one row for linear markets,
	// several for grids). Omitted in tracker mode.
	MarketLayout *MarketLayout `json:"marketLayout,omitempty"`
	// Event log (ring-capped at LogCap, persisted)
	Log []LogEntry `json:"log"`
}

// NewState creates a new game state
func NewState(gameName string, gameVariant string) *State {
	state := &State{
		GameName:       gameName,
		GameVariant:    gameVariant,
		Players:        make(map[string]*entity.Player),
		Companies:      make(map[string]*entity.Company),
		Shares:         make([]*entity.Share, 0),
		BankSize:       0,
		Currency:       CurrencyDollar,
		Round:          RoundSR,
		RoundNumber:    1,
		ORNumber:       1,
		RoundingMethod: RoundingDefault,
		CompanyCredits: false,
		SharesToBank:   false,
		TurnOrder:      make([]string, 0),
		PriorityDeal:   "",
		Auction:        nil,
		CertCounts:     make(map[string]int),
		SaleBundles:    make(map[string]string),
		Log:            make([]LogEntry, 0),
	}
	state.Phase = state.Rules().Presets.InitialPhase
	state.RefreshRulesProfile()
	return state
}

// Rules returns the resolved rules profile of the current variant.
func (s *State) Rules() RulesProfile {
	return ProfileFor(s.GameVariant)
}

// RefreshRulesProfile recomputes the broadcast profile summary from the
// current variant. Called when a game is created, migrated or re-varianted.
func (s *State) RefreshRulesProfile() {
	profile := s.Rules()
	s.RulesProfile = profile.Summary()
	s.MarketLayout = profile.BuildMarketLayout()
	s.SyncMarketCells()
}

// SyncMarketCells recomputes the broadcast row/col coordinates of every
// company from its MarketPos (grid markets only).
func (s *State) SyncMarketCells() {
	if !s.Rules().Market.IsGrid() {
		for _, comp := range s.Companies {
			comp.MarketCell = nil
		}
		return
	}
	for _, comp := range s.Companies {
		if comp.MarketPos == NotOnMarket {
			comp.MarketCell = nil
			continue
		}
		row, col := GridCoords(comp.MarketPos)
		comp.MarketCell = &entity.MarketCoords{Row: row, Col: col}
	}
}

// LockVariant freezes the variant at the first game action. Returns true when
// the lock was taken now.
func (s *State) LockVariant() bool {
	if s.VariantLocked {
		return false
	}
	s.VariantLocked = true
	return true
}

// Migrate applies defaults/migrations for fields added after the initial save format.
// Called on the load path so old saves keep working with new features.
func (s *State) Migrate() {
	// A1: ORNumber was added later; old saves have no value → start at OR 1.
	if s.ORNumber == 0 {
		s.ORNumber = 1
	}

	// C1: legacy saves stored shorts as negative Share.Count entries.
	// Split them out into the dedicated Shorts list so share math only
	// ever sees positive (long) holdings.
	if len(s.Shares) > 0 {
		kept := make([]*entity.Share, 0, len(s.Shares))
		for _, share := range s.Shares {
			if share.Count < 0 {
				s.AddShort(share.Owner, share.Company, -share.Count)
			} else {
				kept = append(kept, share)
			}
		}
		s.Shares = kept
	}

	// D1: the market module is new — legacy saves never had market positions.
	// JSON zero-value (0) would wrongly place companies at the liquidation
	// cell, so mark every loaded company as not on the market (sentinel -1).
	for _, comp := range s.Companies {
		if comp.MarketPos == 0 && comp.Par == 0 {
			comp.MarketPos = NotOnMarket
		}
		// F1: re-stamp the canonical variant colors (legacy saves have none).
		s.AssignVariantColor(comp)
	}

	// E1: cert limits arrived later. A legacy save has no playerCount, which
	// means "never locked" → unlimited certificates (CertLimit stays 0).
	if s.PlayerCount > 0 && s.CertLimit == 0 {
		s.CertLimit = s.Rules().Certs.LimitFor(s.PlayerCount)
	}

	// F2/F3: a save without a phase starts at the variant's first phase.
	if s.Phase == 0 {
		s.Phase = s.Rules().Presets.InitialPhase
	}
	if s.SaleBundles == nil {
		s.SaleBundles = make(map[string]string)
	}

	// Phase G: adopt the variant's currency on legacy saves that still carry
	// the default dollar symbol (1889 uses ¥).
	if currency := s.Rules().Currency; currency != "" && s.Currency == CurrencyDollar {
		s.Currency = Currency(currency)
	}

	// F1: a save that already saw a game action keeps its variant frozen.
	if len(s.Companies) > 0 || len(s.Shares) > 0 || s.PlayerCount > 0 {
		s.VariantLocked = true
	}

	s.RefreshRulesProfile()
	s.RefreshCertCounts()
}

// IPOOwner is the reserved owner key for unissued IPO shares of
// full-capitalization variants (1830): they are bought at par and the payments
// accumulate in the company's escrow until the float.
const IPOOwner = "IPO"

// PoolOwner is the reserved owner key for shares in the bank pool.
// POOL shares are excluded from player/company owner math (no such entity
// exists) but remain visible as bank-held shares in the payload.
const PoolOwner = "POOL"

// AddPlayer adds a player to the game
func (s *State) AddPlayer(player *entity.Player) {
	s.Players[player.Name] = player
}

// RemovePlayer removes a player. Their shares and shorts move to the
// reserved POOL owner instead of vanishing.
func (s *State) RemovePlayer(name string) {
	delete(s.Players, name)

	// Keep the turn order and priority deal consistent with the remaining
	// roster — a stale entry here would shift/panic auction turn indexing.
	filtered := make([]string, 0, len(s.TurnOrder))
	for _, player := range s.TurnOrder {
		if player != name {
			filtered = append(filtered, player)
		}
	}
	s.TurnOrder = filtered
	if s.PriorityDeal == name {
		if len(s.TurnOrder) > 0 {
			s.PriorityDeal = s.TurnOrder[0]
		} else {
			s.PriorityDeal = ""
		}
	}

	// Drop the player from any in-progress auction: their bids vanish and
	// their committed cash returns to them.
	if s.Auction != nil {
		if len(s.TurnOrder) > 0 {
			// Re-clamp the turn index to the filtered order.
			if s.Auction.TurnIndex >= len(s.TurnOrder) {
				s.Auction.TurnIndex %= len(s.TurnOrder)
			}
		} else {
			s.Auction.TurnIndex = 0
		}
		for company, bids := range s.Auction.Bids {
			kept := make([]Bid, 0, len(bids))
			for _, bid := range bids {
				if bid.Player != name {
					kept = append(kept, bid)
				}
			}
			if len(kept) != len(bids) {
				if len(kept) == 0 {
					delete(s.Auction.Bids, company)
				} else {
					s.Auction.Bids[company] = kept
				}
			}
		}
		delete(s.Auction.BidderCash, name)
	}

	// Move long holdings to POOL (merged per company).
	counts := make(map[string]int)
	kept := make([]*entity.Share, 0, len(s.Shares))
	for _, share := range s.Shares {
		if share.Owner == name {
			counts[share.Company] += share.Count
		} else {
			kept = append(kept, share)
		}
	}
	s.Shares = kept
	for company, count := range counts {
		if count != 0 {
			s.AddShares(PoolOwner, company, count)
		}
	}

	// Move open shorts to POOL as well.
	for i := range s.Shorts {
		if s.Shorts[i].Owner == name {
			s.Shorts[i].Owner = PoolOwner
		}
	}
}

// CurrentAuctionPlayer returns the name of the player whose turn it is in the
// active auction, or "" when there is no auction, the turn index is out of
// range, or the indexed player no longer exists (e.g. removed mid-auction).
// Callers must treat "" as an error instead of indexing TurnOrder directly.
func (s *State) CurrentAuctionPlayer() string {
	if s.Auction == nil || s.Auction.TurnIndex < 0 || s.Auction.TurnIndex >= len(s.TurnOrder) {
		return ""
	}
	name := s.TurnOrder[s.Auction.TurnIndex]
	if _, ok := s.Players[name]; !ok {
		return ""
	}
	return name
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
	// Remove any open shorts of this company
	newShorts := make([]entity.Share, 0, len(s.Shorts))
	for _, sh := range s.Shorts {
		if sh.Company != name {
			newShorts = append(newShorts, sh)
		}
	}
	s.Shorts = newShorts
}

// GetSharesHeld returns the number of shares an owner holds in a company.
// Only positive (long) holdings count; short positions live in State.Shorts.
func (s *State) GetSharesHeld(owner, company string) int {
	for _, share := range s.Shares {
		if share.Owner == owner && share.Company == company && share.Count > 0 {
			return share.Count
		}
	}
	return 0
}

// AddShares adds shares to an owner's holding.
//
// A negative count that would create a *new* record is ignored: long
// holdings never start negative. Short positions live in State.Shorts (see
// AddShort) and legacy negative Share records are migrated by Migrate, so no
// caller relies on manufacturing a fresh negative holding here. The guard
// keeps a caller bug (selling shares the owner never had) from poisoning
// every later GetSharesHeld / GetTotalSharesHeld computation with a negative
// balance. Subtracting from an existing record still works (and removing the
// entry when it hits zero is unchanged).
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
	// Create new share entry. Negative fresh records are refused (see above).
	if count > 0 {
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

// ClearCompanyShares removes every Share record of a company (liquidation
// leaves the corporation itself in place for display).
func (s *State) ClearCompanyShares(company string) {
	kept := make([]*entity.Share, 0, len(s.Shares))
	for _, share := range s.Shares {
		if share.Company != company {
			kept = append(kept, share)
		}
	}
	s.Shares = kept
}

// GetPoolShares returns the number of shares of a company sitting in the bank pool.
func (s *State) GetPoolShares(company string) int {
	return s.GetSharesHeld(PoolOwner, company)
}

// GetTotalSharesHeld returns the total number of shares held for a company.
// Only positive counts are summed — short positions are tracked separately in
// Shorts so shorting can no longer inflate share availability beyond ShareSize.
func (s *State) GetTotalSharesHeld(company string) int {
	total := 0
	for _, share := range s.Shares {
		if share.Company == company && share.Count > 0 {
			total += share.Count
		}
	}
	return total
}

// GetAvailableShares returns the number of shares available for purchase
// from the bank. POOL-held shares count as available (they can be bought
// back from the bank pool); only player/company holdings are outstanding.
func (s *State) GetAvailableShares(company string) int {
	comp, exists := s.Companies[company]
	if !exists {
		return 0
	}
	outstanding := 0
	for _, share := range s.Shares {
		if share.Company == company && share.Count > 0 && share.Owner != PoolOwner {
			outstanding += share.Count
		}
	}
	return comp.ShareSize - outstanding
}

// AddShort records/adjusts an open short position (count stored positive).
func (s *State) AddShort(owner, company string, count int) {
	for i := range s.Shorts {
		if s.Shorts[i].Owner == owner && s.Shorts[i].Company == company {
			s.Shorts[i].Count += count
			if s.Shorts[i].Count == 0 {
				s.Shorts = append(s.Shorts[:i], s.Shorts[i+1:]...)
			}
			return
		}
	}
	if count != 0 {
		s.Shorts = append(s.Shorts, entity.Share{Owner: owner, Company: company, Count: count})
	}
}

// GetShortCountFor returns how many shares a specific owner has short in a company.
func (s *State) GetShortCountFor(owner, company string) int {
	for _, sh := range s.Shorts {
		if sh.Owner == owner && sh.Company == company {
			return sh.Count
		}
	}
	return 0
}

// GetShortCount returns the total number of open shorts in a company across all owners.
func (s *State) GetShortCount(company string) int {
	total := 0
	for _, sh := range s.Shorts {
		if sh.Company == company {
			total += sh.Count
		}
	}
	return total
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
	clone.ORNumber = s.ORNumber
	clone.RoundingMethod = s.RoundingMethod
	clone.CompanyCredits = s.CompanyCredits
	clone.SharesToBank = s.SharesToBank
	clone.PriorityDeal = s.PriorityDeal
	clone.PlayerCount = s.PlayerCount
	clone.CertLimit = s.CertLimit
	clone.VariantLocked = s.VariantLocked
	clone.EndgameTriggered = s.EndgameTriggered
	clone.Phase = s.Phase
	clone.LoansTaken = s.LoansTaken
	clone.InterestRate = s.InterestRate
	clone.GameOver = s.GameOver

	if s.FinalScores != nil {
		clone.FinalScores = make(map[string]int, len(s.FinalScores))
		for name, score := range s.FinalScores {
			clone.FinalScores[name] = score
		}
	}

	if s.SaleBundles != nil {
		clone.SaleBundles = make(map[string]string, len(s.SaleBundles))
		for key, value := range s.SaleBundles {
			clone.SaleBundles[key] = value
		}
	}

	if s.Draft != nil {
		clone.Draft = s.Draft.Clone()
	}

	if s.CertCounts != nil {
		clone.CertCounts = make(map[string]int, len(s.CertCounts))
		for name, count := range s.CertCounts {
			clone.CertCounts[name] = count
		}
	}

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

	// Clone shorts
	if s.Shorts != nil {
		clone.Shorts = make([]entity.Share, len(s.Shorts))
		copy(clone.Shorts, s.Shorts)
	}

	// Clone Log entries (deep copy, including Effects slices)
	if s.Log != nil {
		clone.Log = make([]LogEntry, len(s.Log))
		copy(clone.Log, s.Log)
		for i := range clone.Log {
			if clone.Log[i].Effects != nil {
				clone.Log[i].Effects = make([]string, len(clone.Log[i].Effects))
				copy(clone.Log[i].Effects, s.Log[i].Effects)
			}
		}
	}

	// Clone Auction state if exists
	if s.Auction != nil {
		clone.Auction = &AuctionState{
			Active:           s.Auction.Active,
			CurrentOffer:     s.Auction.CurrentOffer,
			Bids:             make(map[string][]Bid),
			BidderCash:       make(map[string]int),
			TurnIndex:        s.Auction.TurnIndex,
			Status:           s.Auction.Status,
			StatusMessage:    s.Auction.StatusMessage,
			PassCount:        s.Auction.PassCount,
			LastBuyer:        s.Auction.LastBuyer,
			AnyCompanyBought: s.Auction.AnyCompanyBought,
		}

		// Clone companies
		for _, c := range s.Auction.Companies {
			clone.Auction.Companies = append(clone.Auction.Companies, &PrivateCompany{
				ID:        c.ID,
				Name:      c.Name,
				FullName:  c.FullName,
				FaceValue: c.FaceValue,
				Revenue:   c.Revenue,
				Owner:     c.Owner,
				SoldFor:   c.SoldFor,
				Treasury:  c.Treasury,
				Closed:    c.Closed,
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

	// Broadcast-derived payloads: undo must restore the profile/layout that
	// were live at snapshot time, so copy them instead of recomputing (that
	// would lose a hand-built or legacy summary). Deep copy the slices/maps:
	// the summary returned by RulesProfile.Summary() shares Presets maps with
	// the package-level variant registry.
	clone.RulesProfile = cloneRulesProfileSummary(s.RulesProfile)
	clone.MarketLayout = cloneMarketLayout(s.MarketLayout)

	return clone
}

// cloneRulesProfileSummary deep-copies a broadcast rules summary.
func cloneRulesProfileSummary(in *RulesProfileSummary) *RulesProfileSummary {
	if in == nil {
		return nil
	}
	out := *in
	if in.Features != nil {
		out.Features = append([]string(nil), in.Features...)
	}
	if in.ShareSizes != nil {
		out.ShareSizes = append([]int(nil), in.ShareSizes...)
	}
	if in.StartingCash != nil {
		out.StartingCash = make(map[int]int, len(in.StartingCash))
		for k, v := range in.StartingCash {
			out.StartingCash[k] = v
		}
	}
	return &out
}

// cloneMarketLayout deep-copies the broadcast market layout.
func cloneMarketLayout(in *MarketLayout) *MarketLayout {
	if in == nil {
		return nil
	}
	out := &MarketLayout{Rows: make([][]MarketCellPayload, len(in.Rows))}
	for i, row := range in.Rows {
		if row == nil {
			continue
		}
		out.Rows[i] = append([]MarketCellPayload(nil), row...)
	}
	return out
}
