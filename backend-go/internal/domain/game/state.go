// internal/domain/game/state.go
package game

import (
	"encoding/json"
	"maps"
	"slices"
	"sort"
	"strings"

	"18sh-backend/internal/domain/entity"
)

// LoanState is the broadcast snapshot of the shared loan pool. It is derived
// from LoansTaken and the player count, so the frontend can render the pool and
// the interest-rate ladder without duplicating the bracket math.
type LoanState struct {
	PoolSize        int   `json:"poolSize"`
	Rate            int   `json:"rate"`            // per-loan interest rate now
	NextRate        int   `json:"nextRate"`        // rate after the current bracket is exhausted (== Rate at cap)
	LoansToNextRate int   `json:"loansToNextRate"` // loans still available in the current bracket (0 at cap)
	Brackets        []int `json:"brackets"`        // cumulative loan counts at each rate step, e.g. [5,10,...,70]
}

// State represents the complete game state
type State struct {
	GameName    string                     `json:"gameName"`
	GameVariant string                     `json:"gameVariant"`
	Players     map[string]*entity.Player  `json:"players"`
	Companies   map[string]*entity.Company `json:"companies"`
	Shares      []*entity.Share            `json:"shares"`
	Shorts      []entity.Share             `json:"shorts,omitempty"` // Open short positions (owner/company, positive count)
	BankSize    int                        `json:"bankSize"`
	// BankSetBy is "hand" once the table chose the bank size itself; a size
	// that depends on the player count (1846) then stays as it is.
	BankSetBy   string    `json:"bankSetBy,omitempty"`
	Currency    Currency  `json:"currency"`
	Round       RoundType `json:"round"`
	RoundNumber int       `json:"roundNumber"`
	ORNumber    int       `json:"orNumber"` // Operating round number within the current stock round
	// MAAfterOR marks an M&A round that follows an operating round, so the next
	// OR advances ORNumber (OR 1.1 → MA → OR 1.2).
	MAAfterOR      bool           `json:"maAfterOr,omitempty"`
	RoundingMethod RoundingMethod `json:"roundingMethod"`
	CompanyCredits bool           `json:"companyCredits"`
	SharesToBank   bool           `json:"sharesToBank"`
	// Turn order and private-company fields
	TurnOrder    []string `json:"turnOrder"`    // Player names in turn order
	PriorityDeal string   `json:"priorityDeal"` // Player with priority deal token
	// Privates is the variant's private-company roster and ownership record.
	// It is materialised on the first manual `buy` (the composition can depend
	// on the player count) and persists with the save.
	Privates []*PrivateCompany `json:"privates,omitempty"`
	// Certificate limits (18USA). PlayerCount is frozen at game start; a zero
	// PlayerCount means "not locked" (legacy saves / unlimited).
	PlayerCount int            `json:"playerCount"`
	CertLimit   int            `json:"certLimit"`
	CertCounts  map[string]int `json:"certCounts,omitempty"`
	// OverHolding lists per player the companies held above the ownership
	// limit, derived like CertCounts.
	OverHolding map[string][]string `json:"overHolding,omitempty"`
	// ClosedCorps counts corporations removed from the game (1846: the
	// certificate limit is starting corporations minus closed ones).
	ClosedCorps int `json:"closedCorps,omitempty"`
	// RemovedCorps lists the 1846 corporations taken out of the game at setup.
	// They do not lower the certificate limit; their home cities are blocked.
	RemovedCorps []string `json:"removedCorps,omitempty"`
	// Shared loan pool (18USA): total loans taken and the current $5-step rate.
	// LoanState is the derived broadcast block; InterestRate is kept in sync
	// with LoanState.Rate for older consumers.
	LoansTaken   int `json:"loansTaken"`
	InterestRate int `json:"interestRate"`
	// ORInterestRate is the per-loan interest rate frozen at the start of the
	// current operating round (g_1817/game.rb#interest_rate: @interest_fixed,
	// set once per OR and cleared when the stock round begins). Every interest
	// charge in that OR uses it, including the loans drawn to pay it. Zero
	// means no rate is frozen (before the first OR, during an SR, legacy
	// save); callers then fall back to the live bracket rate.
	ORInterestRate int       `json:"orInterestRate,omitempty"`
	LoanState      LoanState `json:"loanState"`
	// Game end (E6).
	GameOver    bool           `json:"gameOver"`
	FinalScores map[string]int `json:"finalScores,omitempty"`
	// NetWorth is what each player would score if the game ended now, derived
	// like CertCounts (see Worths).
	NetWorth map[string]int `json:"netWorth,omitempty"`
	// Variant lock (F1): the variant freezes at the first game action so the
	// ruleset cannot change under an in-progress game.
	VariantLocked bool `json:"variantLocked"`
	// EndgameTriggered is set when a corporation's price lands on an `e`
	// (endgame) market cell; the profile's EndgameTiming decides when play
	// actually stops.
	EndgameTriggered bool `json:"endgame,omitempty"`
	// SaleBundles records the round token ("SR3") in which a player sold a
	// company: 1830/1889 no-rebuy-until-next-SR and 1846 must-sell-in-blocks.
	SaleBundles map[string]string `json:"saleBundles,omitempty"`
	// RulesProfile is the broadcast summary of the resolved rules profile.
	RulesProfile *RulesProfileSummary `json:"rulesProfile,omitempty"`
	// MarketLayout is the resolved market layout (one row for linear markets,
	// several for grids). Omitted in tracker mode.
	MarketLayout *MarketLayout `json:"marketLayout,omitempty"`
	// Operating-round tracking (user-driven; the engine never infers an
	// operating order). ORQueue is the operating order frozen at `next OR`
	// (highest price first, engine sort_order_key order). ActiveCompany is the
	// queue entry currently being operated; it only moves forward through the
	// stored queue when a corporation finishes its turn (`<CO> done`). Price
	// moves re-sort the corporations still to go only in variants with
	// Market.LiveOperatingOrder. "" means no corporation is left. NextSRPlayer is
	// the player the frontend should highlight next during the stock round.
	ORQueue       []string `json:"orQueue,omitempty"`
	ActiveCompany string   `json:"activeCompany,omitempty"`
	// MarketClock counts market-position occupations; Company.MarketSince
	// stores the clock value at the moment a corporation took its current
	// position. Ties in the operating order resolve by seniority: whichever
	// corporation occupied the printed price first operates first.
	MarketClock  uint64 `json:"marketClock,omitempty"`
	NextSRPlayer string `json:"nextSRPlayer,omitempty"`
	// SRPasses counts the consecutive passes since the last stock-round action.
	// While it is zero, PriorityDeal and NextSRPlayer name the same seat.
	SRPasses int `json:"srPasses,omitempty"`
	// Takeovers lists the companies that left play (18USA mergers, sales and
	// liquidations; 1849 closures, bankruptcies and 0-price closures; 1862
	// mergers, bankruptcies and closures; 1846 closures and Independent
	// Railroads bought or closed), oldest first. The map moves or
	// removes their stations and trains.
	Takeovers []Takeover `json:"takeovers,omitempty"`
	// 1849 engine state: the hand-tracked phase, the per-game options, the
	// company starting order and the bank-broken flag (the game ends when the
	// next stock round would start).
	Phase      string          `json:"phase,omitempty"`
	Options    map[string]bool `json:"options,omitempty"`
	StartOrder []string        `json:"startOrder,omitempty"`
	// ETokenSold is the number of E-tokens sold in all (1849 electric option).
	// Once the first is sold every later one costs the subsequent price; a
	// closed company's token does not return to the supply.
	ETokenSold int  `json:"eTokenSold,omitempty"`
	BankBroken bool `json:"bankBroken,omitempty"`
	// 1862: the LNER has formed (recorded by `lner`); selling no longer moves
	// prices, chartered IPO stock is in the pool, and the final SR + OR set
	// leads to the end of the game. LNERFinalRound is the round number of the
	// final OR set (0 = legacy save: any OR set counts).
	LNERFormed     bool `json:"lnerFormed,omitempty"`
	LNERFinalRound int  `json:"lnerFinalRound,omitempty"`
	// 1860: the opening auction is over; the highest layer of companies that
	// may start; who held the priority deal card when the stock round began (a
	// bankruptcy counts from there); the new trains sold by type and the trains
	// returned to the bank; the operating rounds of the current set; the round
	// number in which the Southern Railway formed; and whether the railways are
	// nationalised.
	AuctionOver   bool           `json:"auctionOver,omitempty"`
	OpenLayer     int            `json:"openLayer,omitempty"`
	DealCard      string         `json:"dealCard,omitempty"`
	TrainsSold    map[string]int `json:"trainsSold,omitempty"`
	BankTrains    []string       `json:"bankTrains,omitempty"`
	ORsInSet      int            `json:"orsInSet,omitempty"`
	SouthernRound int            `json:"southernRound,omitempty"`
	Nationalised  bool           `json:"nationalised,omitempty"`
	// Event log (ring-capped at LogCap, persisted)
	Log []LogEntry `json:"log"`

	// legacyAuction captures the retired top-level "auction" JSON block while
	// loading an old save. Migrate moves its companies into Privates and clears
	// it; the field is unexported so it is never written back.
	legacyAuction *legacyAuctionState
}

// Takeover is a company that left the game. By is the company that took over
// its stations and trains (18USA mergers, acquisitions and liquidations);
// it is empty when nobody did (1849 and 1862 closures/bankruptcies).
type Takeover struct {
	Company string `json:"company"`
	By      string `json:"by,omitempty"`
}

// UnmarshalJSON decodes a State and captures the retired "auction" save block
// so Migrate can preserve the private-company roster. Every other field keeps
// the default encoding/json behaviour.
func (s *State) UnmarshalJSON(data []byte) error {
	type stateAlias State
	aux := struct {
		*stateAlias
		Auction *legacyAuctionState `json:"auction,omitempty"`
	}{stateAlias: (*stateAlias)(s)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	s.legacyAuction = aux.Auction
	return nil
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
		CertCounts:     make(map[string]int),
		SaleBundles:    make(map[string]string),
		Options:        make(map[string]bool),
		Log:            make([]LogEntry, 0),
	}
	state.CompanyCredits = state.Rules().Presets.CompanyCredits
	state.RefreshRulesProfile()
	state.RefreshLoanState()
	return state
}

// Rules returns the resolved rules profile of the current variant, with the
// live phase filled in for variants that track it (1849).
func (s *State) Rules() RulesProfile {
	profile := ProfileFor(s.GameVariant)
	if profile.Phases.Enabled && s.Phase != "" {
		profile.Phase = s.Phase
	}
	return profile
}

// RefreshRulesProfile recomputes the broadcast profile summary from the
// current variant. Called when a game is created, migrated or re-varianted.
func (s *State) RefreshRulesProfile() {
	profile := s.Rules()
	if profile.Phases.Enabled && s.Phase == "" {
		s.Phase = profile.Phases.Start
	}
	if profile.Island.Enabled {
		if s.Phase == "" {
			s.Phase = Trains1860[0].Phase
		}
		s.OpenLayer = max(1, s.OpenLayer)
	}
	// 1849: materialise every game option so the state JSON always carries the
	// options map (false = off) once the variant is known.
	if len(profile.GameOptions) > 0 {
		if s.Options == nil {
			s.Options = make(map[string]bool)
		}
		for name := range profile.GameOptions {
			if _, ok := s.Options[name]; !ok {
				s.Options[name] = false
			}
		}
	}
	s.RulesProfile = profile.Summary()
	s.MarketLayout = profile.BuildMarketLayout()
	s.SyncMarketCells()
	// RED is derived from the token: re-derive it whenever the profile/layout
	// resolves (new game, load, variant switch) so a stale flag never survives.
	s.SyncCompanyStatuses()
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

	// Auction retirement: old saves stored the private-company roster inside
	// the top-level "auction" block. Move those companies into the first-class
	// Privates collection so ownership, income, certificate counting and
	// scoring survive the load. A save that already has Privates wins — never
	// overwrite a migrated save with a stale roster.
	if len(s.Privates) == 0 && s.legacyAuction != nil && len(s.legacyAuction.Companies) > 0 {
		s.Privates = s.legacyAuction.Companies
	}
	s.legacyAuction = nil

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

	// Market-seniority migration: saves from before MarketClock have no
	// occupation stamps at all. Bootstrap the on-market corporations in the
	// CURRENT operating order (value desc, position desc, name asc) so the
	// visible order is unchanged; future movements re-stamp and seniority
	// applies. A save that already carries stamps keeps them: a missing stamp
	// on one corporation (an unfloated 1862 chartered company) is legitimate.
	stampable := func(comp *entity.Company) bool {
		return comp.MarketPos != NotOnMarket && (comp.Floated || !comp.Chartered && !s.Is1860())
	}
	hasStamp, hasUnstamped := false, false
	for _, comp := range s.Companies {
		if !stampable(comp) {
			continue
		}
		if comp.MarketSince != 0 {
			hasStamp = true
		} else {
			hasUnstamped = true
		}
	}
	if hasUnstamped && !hasStamp {
		names := make([]string, 0, len(s.Companies))
		for name, comp := range s.Companies {
			if stampable(comp) {
				names = append(names, name)
			}
		}
		sort.Slice(names, func(i, j int) bool {
			a, b := s.Companies[names[i]], s.Companies[names[j]]
			if a.Value != b.Value {
				return a.Value > b.Value
			}
			if a.MarketPos != b.MarketPos {
				return a.MarketPos > b.MarketPos
			}
			return a.Name < b.Name
		})
		for _, name := range names {
			s.StampMarketPosition(s.Companies[name])
		}
	}

	// Ownership model migration: earlier builds parked issued stock under the
	// reserved owner "ISSUE" and pre-float IPO shares under "IPO". Both are
	// abstract buckets — the only entities that can possess shares are
	// companies, players and the bank. Issued stock belongs to the issuing
	// company; a floated company's leftover IPO shares belong to the bank pool
	// (they were transferred there at the float).
	if len(s.Shares) > 0 {
		remap := make(map[[2]string]int)
		kept := make([]*entity.Share, 0, len(s.Shares))
		for _, share := range s.Shares {
			var owner string
			switch share.Owner {
			case "ISSUE":
				owner = share.Company
			case "IPO":
				if comp, ok := s.Companies[share.Company]; ok && comp.Floated {
					owner = PoolOwner
				} else {
					owner = share.Company
				}
			default:
				kept = append(kept, share)
				continue
			}
			remap[[2]string{owner, share.Company}] += share.Count
		}
		s.Shares = kept
		for key, count := range remap {
			s.AddShares(key[0], key[1], count)
		}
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
	// Once the 1862 LNER has formed, 0 is the limit it set (nobody held a share).
	if s.PlayerCount > 0 && s.CertLimit == 0 && !s.certLimitLifted() {
		s.CertLimit = s.Rules().Certs.LimitFor(s.PlayerCount)
	}

	if s.SaleBundles == nil {
		s.SaleBundles = make(map[string]string)
	}
	if s.Options == nil {
		s.Options = make(map[string]bool)
	}

	// 1849: a legacy save has no phase yet — start at the first phase. A
	// legacy 1849 save also has no last certificate holder; pick the best
	// available holder so the invariant has a baseline.
	if profile := s.Rules(); profile.Phases.Enabled {
		if s.Phase == "" {
			s.Phase = profile.Phases.Start
		}
		if profile.LastCertificate {
			s.RepairLastCert()
			// Old saves: a corporation standing at 377 now still counts as
			// having reached it (1849 13).
			if ops := profile.Ops(); ops.Valid() {
				for _, comp := range s.Companies {
					if comp != nil && comp.MarketPos != NotOnMarket && ops.Zones(comp.MarketPos).Endgame {
						comp.Reached377 = true
					}
				}
			}
		}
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

	s.migrateReviewedRules()

	s.RefreshRulesProfile()
	s.RefreshCertLimit()
	s.RefreshCertCounts()
	s.RefreshNetWorth()
	// Older saves can carry a wrong flag. 1862 does not keep one.
	if !s.Rules().Chartered.Enabled {
		for name := range s.Companies {
			s.UpdateSecurity(name)
		}
	}
	// LoanState arrived later: always re-derive it on load so a legacy save
	// (or one from before this field existed) gets a valid block — Rate floors
	// at $5 and the pool is 70.
	s.RefreshLoanState()
}

// PoolOwner is the reserved owner key for shares in the bank pool.
// POOL shares are excluded from player/company owner math (no such entity
// exists) but remain visible as bank-held shares in the payload.
//
// The bank is one of the three entities that can possess shares (companies,
// players and the bank). Every other share record belongs to a company or a
// player: unissued IPO stock is possessed by the issuing company itself, not by
// an abstract bucket.
const PoolOwner = "POOL"

// RedeemedOwner is the reserved owner key for 1862 shares a corporation has
// redeemed from the bank pool (7.13). They stay on the company charter and pay
// dividends to the corporation, unlike its unsold IPO stock (owned by the
// company itself, which pays it nothing).
const RedeemedOwner = "REDEEMED"

// AddPlayer adds a player to the game
func (s *State) AddPlayer(player *entity.Player) {
	s.Players[player.Name] = player
}

// SeatAfter returns the player to the left of name, or "" when name has no
// seat in the turn order.
func (s *State) SeatAfter(name string) string {
	for i, seat := range s.TurnOrder {
		if !strings.EqualFold(seat, name) {
			continue
		}
		for step := 1; step <= len(s.TurnOrder); step++ {
			next := s.TurnOrder[(i+step)%len(s.TurnOrder)]
			if player, ok := s.Players[next]; ok && player.Bankrupt {
				continue
			}
			return next
		}
		return ""
	}
	return ""
}

// RemovePlayer removes a player. Their shares and shorts move to the
// reserved POOL owner instead of vanishing; their privates return to the open
// market.
func (s *State) RemovePlayer(name string) {
	delete(s.Players, name)
	for _, private := range s.Privates {
		if private.Owner == name {
			private.Owner = ""
			private.SoldFor = 0
		}
	}

	// Keep the turn order, stock-round pointer and priority deal consistent
	// with the remaining roster: both pass to the leaving player's left.
	next := s.SeatAfter(name)
	if next == name {
		next = ""
	}
	if s.PriorityDeal == name {
		s.PriorityDeal = next
	}
	if s.NextSRPlayer == name {
		s.NextSRPlayer = next
	}
	filtered := make([]string, 0, len(s.TurnOrder))
	for _, player := range s.TurnOrder {
		if player != name {
			filtered = append(filtered, player)
		}
	}
	s.TurnOrder = filtered

	// Move long holdings to POOL (merged per company). A leaving player's
	// shares are a real market dump: they land under PoolOwner and therefore
	// count for the end-of-SR pool drop.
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

// AddCompany adds a company to the game
func (s *State) AddCompany(company *entity.Company) {
	s.Companies[company.Name] = company
}

// RemoveCompany removes a company and its shares. Shares the company held in
// other corporations go to the bank pool, its privates return to the open
// market, and any loans it still had return to the shared loan pool.
func (s *State) RemoveCompany(name string) {
	s.RemoveFromOperatingQueue(name)
	if comp, ok := s.Companies[name]; ok && comp != nil && comp.Loans > 0 {
		if s.Rules().LoansEnabled {
			s.LoansTaken -= comp.Loans
			if s.LoansTaken < 0 {
				s.LoansTaken = 0
			}
			s.RefreshLoanState()
		}
		comp.Loans = 0
	}
	delete(s.Companies, name)
	// Remove shares of this company, and release shares it held in others to
	// the bank pool.
	released := make(map[string]int)
	newShares := make([]*entity.Share, 0)
	for _, share := range s.Shares {
		if share.Company == name {
			continue
		}
		if share.Owner == name && share.Count > 0 {
			released[share.Company] += share.Count
			continue
		}
		newShares = append(newShares, share)
	}
	s.Shares = newShares
	for company, count := range released {
		s.AddShares(PoolOwner, company, count)
	}
	// Remove any open shorts of this company
	newShorts := make([]entity.Share, 0, len(s.Shorts))
	for _, sh := range s.Shorts {
		if sh.Company != name {
			newShorts = append(newShorts, sh)
		}
	}
	s.Shorts = newShorts
	// Privates owned by the closed company return to the open market.
	for _, private := range s.Privates {
		if private.Owner == name {
			private.Owner = ""
			private.SoldFor = 0
		}
	}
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

// ClearCompanyShorts removes every open short position in a company. The
// liquidation/acquisition reset deletes all share records, including negative
// (short) positions, with no settlement.
func (s *State) ClearCompanyShorts(company string) {
	kept := make([]entity.Share, 0, len(s.Shorts))
	for _, short := range s.Shorts {
		if short.Company != company {
			kept = append(kept, short)
		}
	}
	s.Shorts = kept
}

// SyncCompanyStatus derives the broadcast RED label from the market token and
// makes it sticky: a corporation on a close/liquidation cell (0l for 18USA)
// becomes RED, but moving back off the cell does NOT clear it — once RED, only
// the liquidation reset or an explicit `unred` clears it.
// LIQUIDATED shells keep their terminal status, and variants without a
// liquidation model never carry RED.
func (s *State) SyncCompanyStatus(comp *entity.Company) {
	if comp == nil || comp.Status == CompanyStatusLiquidated {
		return
	}
	if !s.Rules().LiquidationEnabled {
		if comp.Status == CompanyStatusRed {
			comp.Status = ""
		}
		return
	}
	ops := s.Rules().Ops()
	if ops.Valid() && comp.MarketPos != NotOnMarket && ops.Zones(comp.MarketPos).Close {
		comp.Status = CompanyStatusRed
	}
}

// SyncCompanyStatuses refreshes the derived RED label for every corporation
// (used on the load path after the rules profile is resolved).
func (s *State) SyncCompanyStatuses() {
	for _, comp := range s.Companies {
		s.SyncCompanyStatus(comp)
	}
}

// SetupOperatingRound starts a fresh operating round: every corporation's done
// flag clears and the operating queue is frozen from the current prices.
//
// The order mirrors 18xx.games' corporation sort_order_key
// ([-price, -marketColumn, marketRow, positionWithinCell, name]) using the flat
// MarketPos this state tracks: higher share price first; equal price → higher
// MarketPos first (on a linear market, farther right; on a grid, farther along
// the row-major flattening); ties still equal → name ascending. Mid-round only
// ResortOperatingQueue changes it.
func (s *State) SetupOperatingRound() {
	for _, comp := range s.Companies {
		comp.Done = false
	}
	s.ORQueue = s.buildOperatingQueue()
	if len(s.ORQueue) > 0 {
		s.ActiveCompany = s.ORQueue[0]
	} else {
		s.ActiveCompany = ""
	}
}

// ResortOperatingQueue puts the corporations still to go in the order of their
// current prices, in variants whose rules say so (1830 6.0, 1846 6.88, 1849 10,
// 1889). Those done and the one operating keep their places.
func (s *State) ResortOperatingQueue() {
	if !s.Rules().Market.LiveOperatingOrder || s.Round != RoundOR || s.ActiveCompany == "" {
		return
	}
	var queue, waiting []string
	for _, name := range s.ORQueue {
		if name != s.ActiveCompany && s.canOperate(name) {
			waiting = append(waiting, name)
		} else if name != s.ActiveCompany {
			queue = append(queue, name)
		}
	}
	s.sortByOperatingOrder(waiting, s.firstOperatingRoundReverse())
	s.ORQueue = append(append(queue, s.ActiveCompany), waiting...)
}

// StampMarketPosition records when a corporation took its current market
// position. The operating order resolves same-price ties by seniority:
// whichever corporation occupied the printed price first operates first.
func (s *State) StampMarketPosition(comp *entity.Company) {
	if comp == nil {
		return
	}
	s.MarketClock++
	comp.MarketSince = s.MarketClock
}

// buildOperatingQueue returns the eligible corporations in operating order:
// floated and not RED/LIQUIDATED (done flags are cleared by the caller).
func (s *State) buildOperatingQueue() []string {
	queue := make([]string, 0, len(s.Companies))
	for name, comp := range s.Companies {
		if !comp.Floated {
			continue
		}
		if comp.Status == CompanyStatusRed || comp.Status == CompanyStatusLiquidated || comp.Status == CompanyStatusNationalised {
			continue
		}
		queue = append(queue, name)
	}
	if s.firstOperatingRoundReverse() {
		s.sortByOperatingOrder(queue, true)
	} else {
		s.SortByOperatingOrder(queue)
	}
	return queue
}

// firstOperatingRoundReverse reports whether the current operating round is
// OR 1.1 and the variant operates that round in reverse price order (1846 6.1).
func (s *State) firstOperatingRoundReverse() bool {
	return s.Rules().Market.FirstORReverse &&
		s.Round == RoundOR && s.RoundNumber == 1 && s.ORNumber == 1
}

// SortByOperatingOrder sorts corporation names into operating order in place.
func (s *State) SortByOperatingOrder(queue []string) {
	s.sortByOperatingOrder(queue, false)
}

// sortByOperatingOrder sorts corporation names into operating order; with
// reversePrice the printed price order is reversed while the within-price
// tie-breakers keep their usual relative order.
func (s *State) sortByOperatingOrder(queue []string, reversePrice bool) {
	grid := s.Rules().Market.IsGrid()
	sort.SliceStable(queue, func(i, j int) bool {
		a, b := s.Companies[queue[i]], s.Companies[queue[j]]
		if a.Value != b.Value {
			if reversePrice {
				return a.Value < b.Value
			}
			return a.Value > b.Value
		}
		if a.MarketPos != b.MarketPos {
			if grid {
				// 1830 §6.0: equal value → token furthest right (higher
				// column) first; same column → furthest up (lower row) first.
				aRow, aCol := GridCoords(a.MarketPos)
				bRow, bCol := GridCoords(b.MarketPos)
				if aCol != bCol {
					return aCol > bCol
				}
				if aRow != bRow {
					return aRow < bRow
				}
			}
			// Row markets keep the plain index order (farther right first).
			return a.MarketPos > b.MarketPos
		}
		// Seniority: the corporation that occupied this price FIRST operates
		// first (user ruling 2026-11-29). Un-stamped legacy entries (0) sort
		// after stamped ones, then alphabetically — deterministic.
		if a.MarketSince != b.MarketSince {
			return a.MarketSince < b.MarketSince
		}
		return a.Name < b.Name
	})
}

// AdvanceActiveCompany moves the spotlight to the next corporation in the
// frozen ORQueue that can still operate: it stays on the current corporation
// while that one is still eligible, otherwise it scans forward (wrapping once)
// for an entry that is not done, RED or LIQUIDATED. No eligible entry → "".
// This mirrors 18xx.games' start_operating, which skips entities that went into
// liquidation.
func (s *State) AdvanceActiveCompany() {
	if len(s.ORQueue) == 0 {
		s.ActiveCompany = ""
		return
	}
	start := 0
	if s.ActiveCompany != "" {
		for i, name := range s.ORQueue {
			if strings.EqualFold(name, s.ActiveCompany) {
				if s.canOperate(name) {
					return
				}
				start = i + 1
				break
			}
		}
	}
	for offset := 0; offset < len(s.ORQueue); offset++ {
		name := s.ORQueue[(start+offset)%len(s.ORQueue)]
		if s.canOperate(name) {
			s.ActiveCompany = name
			return
		}
	}
	s.ActiveCompany = ""
}

// RemoveFromOperatingQueue removes a corporation from the frozen operating
// queue when it leaves play during an operating round (merge, acquisition,
// bankruptcy, closure). When it was the active corporation the spotlight
// advances to the next operable entry after its queue position (wrapping
// once), so a departed corporation can never be shown active again.
func (s *State) RemoveFromOperatingQueue(name string) {
	idx := -1
	for i, queued := range s.ORQueue {
		if strings.EqualFold(queued, name) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	s.ORQueue = append(s.ORQueue[:idx], s.ORQueue[idx+1:]...)
	if !strings.EqualFold(s.ActiveCompany, name) {
		return
	}
	s.ActiveCompany = ""
	for offset := 0; offset < len(s.ORQueue); offset++ {
		candidate := s.ORQueue[(idx+offset)%len(s.ORQueue)]
		if s.canOperate(candidate) {
			s.ActiveCompany = candidate
			return
		}
	}
}

// canOperate reports whether a queued corporation can still take its turn.
func (s *State) canOperate(name string) bool {
	comp, ok := s.Companies[name]
	if !ok || !comp.Floated || comp.Done {
		return false
	}
	return comp.Status != CompanyStatusRed && comp.Status != CompanyStatusLiquidated && comp.Status != CompanyStatusNationalised
}

// GetPoolShares returns the number of shares of a company sitting in the bank
// pool (player-sold or dumped shares). It is the count the end-of-SR pool drop
// uses and the count the bank-pool sales cap counts.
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

// GetAvailableShares returns the number of shares of a company that are
// buyable right now: the bank pool plus the company's own unsold stock.
//
// F5 (audit 2026-11-29): for variants that materialize their shares
// (18USA/1846 treasury, 1830 escrow, pool source) the minted short shares sit
// in the pool and are exactly as buyable as sold ones — sum(long) can exceed
// ShareSize by the open-short count, so the old `ShareSize − outstanding`
// formula rejected legal covers and pool buys once the float was fully held.
// Tracker mode keeps the synthetic budget: ShareSize minus real player
// holdings (unissued stock has no records there).
func (s *State) GetAvailableShares(company string) int {
	comp, exists := s.Companies[company]
	if !exists {
		return 0
	}
	outstanding := 0
	pool := 0
	for _, share := range s.Shares {
		if share.Company != company || share.Count <= 0 {
			continue
		}
		switch share.Owner {
		case PoolOwner:
			pool += share.Count
		case company, RedeemedOwner:
			// Company-owned stock below.
		default:
			outstanding += share.Count
		}
	}

	switch s.Rules().Market.IPOSource {
	case IPOSourceEscrow, IPOSourceTreasury, IPOSourcePool:
		return s.GetSharesHeld(company, company) + pool
	default:
		return comp.ShareSize - outstanding
	}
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
	clone.BankSetBy = s.BankSetBy
	clone.Currency = s.Currency
	clone.Round = s.Round
	clone.RoundNumber = s.RoundNumber
	clone.ORNumber = s.ORNumber
	clone.MAAfterOR = s.MAAfterOR
	clone.RoundingMethod = s.RoundingMethod
	clone.CompanyCredits = s.CompanyCredits
	clone.SharesToBank = s.SharesToBank
	clone.PriorityDeal = s.PriorityDeal
	clone.PlayerCount = s.PlayerCount
	clone.CertLimit = s.CertLimit
	clone.ClosedCorps = s.ClosedCorps
	clone.RemovedCorps = slices.Clone(s.RemovedCorps)
	clone.VariantLocked = s.VariantLocked
	clone.EndgameTriggered = s.EndgameTriggered
	clone.LoansTaken = s.LoansTaken
	clone.InterestRate = s.InterestRate
	clone.ORInterestRate = s.ORInterestRate
	clone.LoanState = s.LoanState
	if s.LoanState.Brackets != nil {
		clone.LoanState.Brackets = append([]int(nil), s.LoanState.Brackets...)
	}
	clone.GameOver = s.GameOver
	clone.ActiveCompany = s.ActiveCompany
	clone.Takeovers = slices.Clone(s.Takeovers)
	clone.Phase = s.Phase
	clone.ETokenSold = s.ETokenSold
	clone.BankBroken = s.BankBroken
	clone.LNERFormed = s.LNERFormed
	clone.LNERFinalRound = s.LNERFinalRound
	clone.AuctionOver = s.AuctionOver
	clone.OpenLayer = s.OpenLayer
	clone.DealCard = s.DealCard
	clone.TrainsSold = maps.Clone(s.TrainsSold)
	clone.BankTrains = slices.Clone(s.BankTrains)
	clone.ORsInSet = s.ORsInSet
	clone.SouthernRound = s.SouthernRound
	clone.Nationalised = s.Nationalised
	clone.StartOrder = slices.Clone(s.StartOrder)
	if s.Options != nil {
		clone.Options = make(map[string]bool, len(s.Options))
		for name, on := range s.Options {
			clone.Options[name] = on
		}
	}
	clone.NextSRPlayer = s.NextSRPlayer
	clone.SRPasses = s.SRPasses
	clone.MarketClock = s.MarketClock
	if s.ORQueue != nil {
		clone.ORQueue = append([]string(nil), s.ORQueue...)
	}

	if s.FinalScores != nil {
		clone.FinalScores = make(map[string]int, len(s.FinalScores))
		for name, score := range s.FinalScores {
			clone.FinalScores[name] = score
		}
	}

	clone.NetWorth = maps.Clone(s.NetWorth)

	if s.SaleBundles != nil {
		clone.SaleBundles = make(map[string]string, len(s.SaleBundles))
		for key, value := range s.SaleBundles {
			clone.SaleBundles[key] = value
		}
	}

	if s.CertCounts != nil {
		clone.CertCounts = make(map[string]int, len(s.CertCounts))
		for name, count := range s.CertCounts {
			clone.CertCounts[name] = count
		}
	}

	if s.OverHolding != nil {
		clone.OverHolding = make(map[string][]string, len(s.OverHolding))
		for name, companies := range s.OverHolding {
			clone.OverHolding[name] = append([]string(nil), companies...)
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

	// Clone the private-company roster (deep copy: each record is mutable).
	for _, c := range s.Privates {
		clone.Privates = append(clone.Privates, &PrivateCompany{
			ID:            c.ID,
			Name:          c.Name,
			FullName:      c.FullName,
			FaceValue:     c.FaceValue,
			Revenue:       c.Revenue,
			Owner:         c.Owner,
			SoldFor:       c.SoldFor,
			Treasury:      c.Treasury,
			Closed:        c.Closed,
			IncomeRemoved: c.IncomeRemoved,
			ExchangeFor:   c.ExchangeFor,
		})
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

// PlayerToMove is the player whose turn it is in a stock round, or "" when no
// player is to move. Before the first action the priority deal starts.
func (s *State) PlayerToMove() string {
	if s.Round != RoundSR || s.GameOver {
		return ""
	}
	if s.NextSRPlayer != "" {
		return s.NextSRPlayer
	}
	if s.PriorityDeal != "" {
		return s.PriorityDeal
	}
	if len(s.TurnOrder) > 0 {
		return s.TurnOrder[0]
	}
	return ""
}
