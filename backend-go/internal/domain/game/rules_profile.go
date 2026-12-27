// internal/domain/game/rules_profile.go
//
// Phase F1: per-variant rules profiles.
//
// A RulesProfile is the declarative description of how a variant behaves: the
// stock-market model, how corporations capitalize at float, certificate
// limits, presidency rules, which optional modules (loans, M&A, liquidation)
// are enabled, the suggested presets (bank, starting cash, share sizes) and
// the canonical corporation color table.
//
// Variants without engine support stay in "tracker mode": no market, manual
// `value`, arbitrary `float <cash>`, no cert limits and none of the 18USA
// modules. F2/F3 promote 1830 and 1846 out of tracker mode by changing their
// entries here — this registry is the single place where a variant's rules
// live.
package game

import (
	"fmt"
	"sort"
	"strings"

	"18sh-backend/internal/domain/entity"
)

// ---------------------------------------------------------------------------
// Market model
// ---------------------------------------------------------------------------

// MarketType identifies the stock-market model used by a variant.
type MarketType string

const (
	// MarketNone = tracker mode: manual `value`, no price movement.
	MarketNone MarketType = "none"
	// MarketLinear = a single registered market row (18USA, 1846).
	MarketLinear MarketType = "linear"
	// MarketGrid = a two-dimensional market grid (1830, 1889).
	MarketGrid MarketType = "grid"
)

// DividendRule names the dividend→price movement strategy of a market.
type DividendRule string

const (
	DividendRuleNone      DividendRule = "none"       // tracker: no movement
	DividendRuleUSATiers  DividendRule = "usa-tiers"  // 18USA: 0/1/2/3/4 spaces by payout ratio
	DividendRuleSimpleUp  DividendRule = "simple-up"  // 1830: revenue > 0 → 1 right, withhold → 1 left
	DividendRule1846Tiers DividendRule = "1846-tiers" // 1846: 5-tier ratio table incl. 3× at ≥ $165
	DividendRule1849      DividendRule = "1849"       // 1849: ≥ price → 1 right; 0 < payout < price → none; 0 → 1 left
	DividendRule1862      DividendRule = "1862"       // 1862: revenue vs price tiers 1–4 right; below price none; 0 → 1 left
)

// SaleMode names the share-sale price-movement model.
type SaleMode string

const (
	// SaleModeNone: sales never move the price (18USA).
	SaleModeNone SaleMode = "none"
	// SaleModePerShare: one move per share sold (1830, 1889 `:down_share`).
	SaleModePerShare SaleMode = "per_share"
	// SaleModePer10Percent: floor(percent/10) moves (`:down_per_10`).
	SaleModePer10Percent SaleMode = "down_per_10"
	// SaleModePresidentBlock: only the president's block moves, once (1846).
	SaleModePresidentBlock SaleMode = "president_block"
	// SaleModePerShareDown: one move down per 10% share sold (1862; the i/j
	// cells ignore the first shares of a non-president seller).
	SaleModePerShareDown SaleMode = "per-share-down"
)

// ORSaleRule names the companies whose presidency may not change through a
// player's sale in an operating round. Empty means no such rule.
type ORSaleRule string

const (
	ORSaleOperating ORSaleRule = "operating"
	ORSaleAll       ORSaleRule = "all"
)

// IPOSourceKind identifies where a newly par'd corporation's unissued shares
// live, which also decides how an IPO purchase capitalizes the company.
type IPOSourceKind string

const (
	// IPOSourceNone: no IPO module (tracker mode). Shares sit in the
	// corporation's own treasury by convention and sell at the given price.
	IPOSourceNone IPOSourceKind = ""
	// IPOSourceEscrow: the printed IPO escrow (1830, 1889). Pre-float the
	// company itself possesses the unissued shares; payments accumulate in
	// escrow and release at the float. With IPOSeparate the remaining shares
	// stay in the initial offering, distinct from the bank pool.
	IPOSourceEscrow IPOSourceKind = "escrow"
	// IPOSourceTreasury: the corporation's own treasury, capitalized at par
	// on every sale (1846, 18USA). The company possesses its unissued shares.
	IPOSourceTreasury IPOSourceKind = "treasury"
	// IPOSourcePool: the bank pool, capitalized at par on every sale. Kept for
	// synthetic profiles; no built-in variant uses it (18USA issues its stock
	// to the company treasury and the pool holds only player-sold shares).
	IPOSourcePool IPOSourceKind = "pool"
)

// MarketRules is the resolved stock-market behaviour of a variant.
//
// Movement sign convention: positive spaces move the price UP (right) and
// negative spaces move it DOWN (left), matching MoveIndex.
type MarketRules struct {
	Type MarketType `json:"type"`
	// Layout is a stable identifier for the market layout ("18usa-row-70",
	// "1830-grid", "1846-grid"). The layout resolves to a registered linear or
	// grid market — no core path branches on the string itself.
	Layout string `json:"layout,omitempty"`

	// IPOSource is where the corporation's unissued shares live and how an
	// IPO purchase capitalizes the company. It replaces the market-type and
	// layout checks in the buy / initial-issue paths.
	IPOSource IPOSourceKind `json:"ipoSource,omitempty"`
	// IPOSeparate keeps the initial offering under the company after the
	// float, distinct from the bank pool (1830, 1889). IPO shares pay no
	// dividends, cost par and pay the bank after the float; pool shares pay
	// dividends to the treasury.
	IPOSeparate bool `json:"ipoSeparate,omitempty"`

	// DividendRule selects the payout→price movement strategy.
	DividendRule DividendRule `json:"dividendRule,omitempty"`
	// WithholdSpaces is the movement when revenue is withheld (0 = no move).
	WithholdSpaces int `json:"withholdSpaces"`

	// Sale movement (per-share vs per-block; 0 = sales never move the price
	// during a stock round).
	SaleMode                  SaleMode `json:"saleMode,omitempty"`
	SaleDropPerShare          int      `json:"saleDropPerShare"`
	SaleDropPerBlock          int      `json:"saleDropPerBlock"`
	SaleMovesOnlyForPresident bool     `json:"saleMovesOnlyForPresident"`
	PresidentExtraDrop        int      `json:"presidentExtraDrop"`

	// End-of-stock-round adjustments.
	EndOfSRSoldOutSpaces int    `json:"endOfSRSoldOutSpaces"`
	SoldOutDirection     string `json:"soldOutDirection,omitempty"`
	PoolShareDropSpaces  int    `json:"poolShareDropSpaces"`
	PoolDropDirection    string `json:"poolDropDirection,omitempty"`
	PoolDropsAtSREnd     bool   `json:"poolDropsAtSREnd"`
	PriceOrderAtSREnd    bool   `json:"priceOrderAtSREnd,omitempty"`
	// PoolDropOnce drops the price once per stock round when any share sits in
	// the pool (1846, 1849) instead of once per pool share (18USA).
	PoolDropOnce bool `json:"poolDropOnce,omitempty"`
	// FirstORReverse operates the first operating round of the game in reverse
	// price order (1846 6.1).
	FirstORReverse bool `json:"firstORReverse,omitempty"`
	// CloseAtZero lets normal price movement reach the $0 close cell and
	// closes the corporation immediately (1846 5.26/8). 18USA's liquidation
	// cell stays non-enterable by normal movement.
	CloseAtZero bool `json:"closeAtZero,omitempty"`
	// IssueRedeem enables the 1846 issue/redeem step: a corporation sells its
	// own shares (issued at one column left) or buys pool shares back (paying
	// one column right).
	IssueRedeem bool `json:"issueRedeem,omitempty"`

	// Selling restrictions.
	NoSaleFirstSR         bool `json:"noSaleFirstSR,omitempty"`
	NoRebuySameSR         bool `json:"noRebuySameSR,omitempty"`
	MustSellInBlocks      bool `json:"mustSellInBlocks,omitempty"`
	PresidentSellAnytime  bool `json:"presidentSellAnytime,omitempty"`
	OthersRequireOperated bool `json:"othersRequireOperated,omitempty"`
	PoolShareLimitPercent int  `json:"poolShareLimitPercent,omitempty"`
	// PresidentSaleNeedsSuccessor forbids a president from selling below the
	// president's certificate unless another solvent player holds the
	// certificate and can take over (1830, 1889).
	PresidentSaleNeedsSuccessor bool `json:"presidentSaleNeedsSuccessor,omitempty"`

	// PlayersOnlyTrade forbids companies to buy or sell shares (1830, 1889).
	PlayersOnlyTrade bool `json:"playersOnlyTrade,omitempty"`
	// ORSaleKeepsPresident refuses a president's sale in an operating round
	// that would hand the presidency over: of the operating company only
	// (1830 6.6.3, 1846 6.88) or of any company (1889 8.7.6).
	ORSaleKeepsPresident ORSaleRule `json:"orSaleKeepsPresident,omitempty"`

	// Par constraints. MinPar/MaxPar bound a continuous par range; ParPrices
	// lists the discrete par values of a variant that only allows a menu.
	MinPar    int   `json:"minPar,omitempty"`
	MaxPar    int   `json:"maxPar,omitempty"`
	ParPrices []int `json:"parPrices,omitempty"`
	// PresidentCertParMultiplier is the par purchase's cash requirement in
	// multiples of par (1889: the president cert costs 2 × par; 0 = no check).
	PresidentCertParMultiplier int `json:"presidentCertParMultiplier,omitempty"`

	// PhaseGated turns on the phase-limited market cells (1849): par cells
	// open with the named phases, blue cells block normal movement until the
	// blue phase, and `RightUpBeforeBlue` cells step up instead of right.
	PhaseGated    bool   `json:"phaseGated,omitempty"`
	ParGreenPhase string `json:"parGreenPhase,omitempty"`
	ParBrownPhase string `json:"parBrownPhase,omitempty"`
	BluePhase     string `json:"bluePhase,omitempty"`
	// NoHalfDividend rejects the half-dividend decision (1849).
	NoHalfDividend bool `json:"noHalfDividend,omitempty"`
	// NoSaleBeforeOperated forbids selling a company's shares before the
	// company has operated (1849).
	NoSaleBeforeOperated bool `json:"noSaleBeforeOperated,omitempty"`
	// DoneWithholds makes a corporation that finishes its operating turn
	// without a revenue decision count as having operated and run the
	// zero-revenue withhold (price movement as for a 0 payout): 1830, 1846,
	// 1849, 1862 and 1889.
	DoneWithholds bool `json:"doneWithholds,omitempty"`
	// LiveOperatingOrder re-sorts the corporations still to go in an operating
	// round when a price changes (1830, 1846, 1849, 1889).
	LiveOperatingOrder bool `json:"liveOperatingOrder,omitempty"`
	// PreserveSaleOrder keeps the relative operating order of corporations
	// moved through sales when they land on the same price cell (1849
	// reorder_corps: moved corporations follow unmoved ones in their order
	// from before the stock round).
	PreserveSaleOrder bool `json:"preserveSaleOrder,omitempty"`
}

// Active reports whether the variant runs the market module.
func (m MarketRules) Active() bool {
	return m.Type != MarketNone
}

// ---------------------------------------------------------------------------
// Float / capitalization
// ---------------------------------------------------------------------------

// FloatMode identifies how a corporation is capitalized at float.
type FloatMode string

const (
	// FloatNone = tracker mode: `float <cash>` with arbitrary creation cash.
	FloatNone FloatMode = "none"
	// FloatFull = full capitalization (1830): the treasury receives
	// ParMultiplier × par in one go when the company floats.
	FloatFull FloatMode = "full"
	// FloatIncremental = incremental capitalization (18USA, 1846): every
	// share sold pays the company at par.
	FloatIncremental FloatMode = "incremental"
)

// FloatRules is the capitalization model of a variant.
type FloatRules struct {
	Mode FloatMode `json:"mode"`
	// Percent is the percentage of player-held shares at which the company
	// floats (0 = the tracker's explicit `float` command decides, used by
	// tracker variants). 1830 uses 60, 1889 50, 1846 20. 18USA is gated by
	// FloatByCert instead (Percent 20 kept for documentation).
	Percent int `json:"percent"`
	// ParMultiplier is used by full-capitalization variants: the treasury
	// receives ParMultiplier × par when the company floats.
	ParMultiplier int `json:"parMultiplier,omitempty"`
	// AutoFloatOnBuy triggers the float automatically when a purchase brings
	// the player-held total to Percent (1830, 1889, 1846).
	AutoFloatOnBuy bool `json:"autoFloatOnBuy,omitempty"`
	// FloatByCert floats when the PRESIDENT's player-held count reaches the
	// corporation's president-certificate size instead of the raw Percent
	// (18USA incremental: 2 shares).
	FloatByCert bool `json:"floatByCert,omitempty"`
	// LaunchNeedsPresidentCert requires a corporation's first purchase of its
	// unsold stock to be at least the president certificate (1830, 1846, 1889).
	LaunchNeedsPresidentCert bool `json:"launchNeedsPresidentCert,omitempty"`
	// LaunchBonusCompany names the ticker that receives its par price from
	// the bank into its treasury when it launches (1846: IC, 5.35).
	LaunchBonusCompany string `json:"launchBonusCompany,omitempty"`
}

// ---------------------------------------------------------------------------
// Certificate limits
// ---------------------------------------------------------------------------

// CertRuleType names the certificate-limit model of a variant.
type CertRuleType string

const (
	CertRuleNone  CertRuleType = "none"  // tracker mode: unlimited
	CertRuleTable CertRuleType = "table" // per-player-count table (18USA, 1830)
	CertRuleFixed CertRuleType = "fixed" // a single limit regardless of count
	CertRuleCorps CertRuleType = "corps" // keyed by (players, corporations in play) — 1846
)

// CertRules is the certificate-limit model of a variant.
type CertRules struct {
	Rule  CertRuleType `json:"rule"`
	Table map[int]int  `json:"table,omitempty"`
	Fixed int          `json:"fixed,omitempty"`
	// ByCorps is keyed by player count then by the minimum number of
	// corporations in play: the smallest key >= the live count wins (1846).
	ByCorps map[int]map[int]int `json:"byCorps,omitempty"`
	// PrivatesCount reports whether player-owned privates count as certs.
	PrivatesCount bool `json:"privatesCount"`
	// SellOverLimitFirst: a player over the certificate or ownership limit
	// must sell at the start of their stock-round turn (1830 4.3, 1846 5.43,
	// 1849 9.1, 1862 6.5.2 until the LNER forms, 1889 7.3).
	SellOverLimitFirst bool `json:"sellOverLimitFirst,omitempty"`
	// PresidentCertShares is the number of shares covered by a president
	// certificate in a 10-share corporation (0 = no president-cert cover).
	PresidentCertShares int `json:"presidentCertShares,omitempty"`
	// OptionTables override the per-player-count limit while the named game
	// option is on (1849: fivecorps → 4 players use 9).
	OptionTables map[string]map[int]int `json:"optionTables,omitempty"`
	// StartingCorps is the number of corporations in play at the start by
	// player count (1846: 2p:5, 3p:5, 4p:6, 5p:7). When set, CorpsInPlay is
	// this starting number minus the closed corporations.
	StartingCorps map[int]int `json:"startingCorps,omitempty"`
}

// LimitFor returns the certificate limit for a player count under this rule.
// 0 means "unlimited / not enforced".
func (c CertRules) LimitFor(playerCount int) int {
	switch c.Rule {
	case CertRuleFixed:
		return c.Fixed
	case CertRuleTable:
		if playerCount < 2 {
			return 0
		}
		if playerCount > 8 {
			playerCount = 8
		}
		if limit, ok := c.Table[playerCount]; ok {
			return limit
		}
		// Tables without an 8-player entry keep the 7-player limit (18USA).
		return c.Table[7]
	default:
		return 0
	}
}

// LimitForWith returns the certificate limit for a player count under this
// rule, honoring the option-specific tables first (1849 fivecorps).
func (c CertRules) LimitForWith(playerCount int, options map[string]bool) int {
	if c.Rule == CertRuleTable || c.Rule == CertRuleFixed {
		for name, table := range c.OptionTables {
			if !options[name] {
				continue
			}
			if value, ok := table[playerCount]; ok {
				return value
			}
		}
	}
	return c.LimitFor(playerCount)
}

// LimitForCorps returns the certificate limit for a player count and a live
// corporation count, using the smallest corps key >= corps (1846).
func (c CertRules) LimitForCorps(playerCount, corps int) int {
	table, ok := c.ByCorps[playerCount]
	if !ok {
		// Fall back to the closest supported player count.
		best := 0
		for players := range c.ByCorps {
			if players <= playerCount && players > best {
				best = players
			}
		}
		if best == 0 {
			for players := range c.ByCorps {
				if best == 0 || players < best {
					best = players
				}
			}
		}
		table = c.ByCorps[best]
	}
	if len(table) == 0 {
		return 0
	}
	chosenKey, limit := 0, 0
	for key, value := range table {
		if key >= corps && (chosenKey == 0 || key < chosenKey) {
			chosenKey, limit = key, value
		}
	}
	if chosenKey == 0 {
		// More corporations in play than any key: use the largest key.
		for key, value := range table {
			if key > chosenKey {
				chosenKey, limit = key, value
			}
		}
	}
	return limit
}

// StartingCorpsFor returns the number of corporations in play at the start
// for a player count (1846 cert table). 0 means the profile has no such table.
func (c CertRules) StartingCorpsFor(playerCount int) int {
	if len(c.StartingCorps) == 0 {
		return 0
	}
	if n, ok := c.StartingCorps[playerCount]; ok {
		return n
	}
	bestKey, best := 0, 0
	for key, value := range c.StartingCorps {
		if key <= playerCount && key > bestKey {
			bestKey, best = key, value
		}
	}
	if bestKey != 0 {
		return best
	}
	for key, value := range c.StartingCorps {
		if bestKey == 0 || key < bestKey {
			bestKey, best = key, value
		}
	}
	return best
}

// Describe renders the rule as a compact, machine-friendly token for the
// broadcast profile summary ("none", "table", "fixed 6", "corps").
func (c CertRules) Describe() string {
	switch c.Rule {
	case CertRuleFixed:
		return fmt.Sprintf("fixed %d", c.Fixed)
	default:
		return string(c.Rule)
	}
}

// ---------------------------------------------------------------------------
// Presidency
// ---------------------------------------------------------------------------

const (
	// PresidentRuleNone = tracker mode: no presidency module.
	PresidentRuleNone = "none"
	// PresidentRuleUSA = 18USA: 60% security threshold, transfer on a strict
	// majority when the president is below the threshold.
	PresidentRuleUSA = "60%-secure"
	// PresidentRulePres20 = 20% president certificate (1830, 1846).
	PresidentRulePres20 = "president-20"
)

// PresidencyRules is the presidency model of a variant.
type PresidencyRules struct {
	Rule string `json:"rule"`
	// CertPercent is the share percentage of the president certificate.
	CertPercent int `json:"certPercent,omitempty"`
	// SecurePercent is informational profile data retained for compatibility:
	// presidency security is derived from actual holdings (see
	// game.UpdateSecurity), not from a percentage threshold.
	SecurePercent int `json:"securePercent,omitempty"`
	// TransferRule names the transfer model.
	TransferRule string `json:"transferRule,omitempty"`
	// MaxOwnershipPercent caps a single player's holding (0 = uncapped).
	MaxOwnershipPercent int `json:"maxOwnershipPercent,omitempty"`
	// MaxOwnershipTwoPlayerPercent overrides the cap in 2-player games.
	MaxOwnershipTwoPlayerPercent int `json:"maxOwnershipTwoPlayerPercent,omitempty"`
}

// CharteredRules configures the 1862 chartered / unchartered corporation
// system: the director certificate, float token purchases, the obligation
// fine, and the 1862 corporate-action module (refinance, merger exchange,
// flat sales, LNER and half-value trainless shares).
type CharteredRules struct {
	Enabled bool `json:"enabled,omitempty"`
	// DirectorPercent is the share percentage of the director certificate
	// (30% = 3 shares of a 10-share corporation, counted as one certificate).
	DirectorPercent int `json:"directorPercent,omitempty"`
	// CharteredTokenCount / CharteredTokenCost: 3 tokens at £60 each, paid by
	// a chartered corporation when it floats.
	CharteredTokenCount int `json:"charteredTokenCount,omitempty"`
	CharteredTokenCost  int `json:"charteredTokenCost,omitempty"`
	// UncharteredTokenCost / MinTokens / MaxTokens: an unchartered corporation
	// chooses 2–7 tokens at £40 each from its treasury at float.
	UncharteredTokenCost int `json:"uncharteredTokenCost,omitempty"`
	MinTokens            int `json:"minTokens,omitempty"`
	MaxTokens            int `json:"maxTokens,omitempty"`
	// ObligationFineMultiplier is the unfloated-chartered obligation fine
	// (5 × par, hinted at the end of the stock round).
	ObligationFineMultiplier int `json:"obligationFineMultiplier,omitempty"`
	// RefinanceBankMultiplier is the refinance payout to the company
	// (10 × original par).
	RefinanceBankMultiplier int `json:"refinanceBankMultiplier,omitempty"`
}

// IslandRules configures the 1860 module: the opening auction, company layers,
// trains and phases, insolvency, receivership, bankruptcy and nationalisation.
// Its printed tables are in grid_1860.go.
type IslandRules struct {
	Enabled bool `json:"enabled,omitempty"`
	// MinBid is the smallest auction bid.
	MinBid int `json:"minBid,omitempty"`
	// PrivateSaleFee is what the bank keeps when it buys a private back.
	PrivateSaleFee int `json:"privateSaleFee,omitempty"`
	// LeaseBase and LeasePerStation are the revenue of a leased train.
	LeaseBase       int `json:"leaseBase,omitempty"`
	LeasePerStation int `json:"leasePerStation,omitempty"`
}

// ---------------------------------------------------------------------------
// Phases, options and 1849 modules
// ---------------------------------------------------------------------------

// PhaseRules describes a variant whose game phase is tracked explicitly
// instead of being derived from trains (1849).
type PhaseRules struct {
	Enabled bool     `json:"enabled,omitempty"`
	Order   []string `json:"order,omitempty"`
	Start   string   `json:"start,omitempty"`
	// ORsPerSet is the number of operating rounds in a set from each phase on
	// (1849: 4H 1, 6H 2, 8H 2, 10H 3, 12H 3, 16H 3).
	ORsPerSet map[string]int `json:"orsPerSet,omitempty"`
}

// BondRules configures the fixed-value corporate bond module (1849).
type BondRules struct {
	Enabled           bool `json:"enabled,omitempty"`
	Value             int  `json:"value,omitempty"`
	MaxPerCompany     int  `json:"maxPerCompany,omitempty"`
	Interest          int  `json:"interest,omitempty"`
	MoveSpaces        int  `json:"moveSpaces,omitempty"`
	LiabilityPerShare int  `json:"liabilityPerShare,omitempty"`
}

// ETokenPrice is the price of an E-token at one phase: the first one sold and
// every later one.
type ETokenPrice struct {
	Phase string `json:"phase"`
	First int    `json:"first"`
	Later int    `json:"later"`
}

// ETokenRules configures the E-token module (1849 electric option).
type ETokenRules struct {
	Enabled bool          `json:"enabled,omitempty"`
	Prices  []ETokenPrice `json:"prices,omitempty"`
}

// OptionRule describes one per-game option: its name is the map key in
// RulesProfile.GameOptions.
type OptionRule struct {
	// Requires lists other options that must be on (1849 electric needs
	// bonds and tokens).
	Requires []string `json:"requires,omitempty"`
}

// CorpCountRule reduces the number of corporations that take part for a given
// roster (1849: 3 players, or 4 with fivecorps → five companies).
type CorpCountRule struct {
	Players int    `json:"players"`
	Option  string `json:"option,omitempty"`
	Count   int    `json:"count"`
}

// ---------------------------------------------------------------------------
// Presets
// ---------------------------------------------------------------------------

// Presets are suggested game-setup values. They are broadcast so the TUI and
// frontend can suggest them, but they never override an explicit command.
type Presets struct {
	Bank             int         `json:"bank,omitempty"`
	BankByPlayers    map[int]int `json:"bankByPlayers,omitempty"`
	StartingCash     map[int]int `json:"startingCash,omitempty"`
	DefaultShareSize int         `json:"defaultShareSize,omitempty"`
	ShareSizes       []int       `json:"shareSizes,omitempty"`
	// CompanyCredits marks companies that use their own credits, which never
	// come out of the bank (1860).
	CompanyCredits bool `json:"companyCredits,omitempty"`
}

// BankFor returns the suggested bank size for a player count.
func (p Presets) BankFor(playerCount int) int {
	if len(p.BankByPlayers) == 0 {
		return p.Bank
	}
	if bank, ok := p.BankByPlayers[playerCount]; ok {
		return bank
	}
	// Closest supported count (prefer the largest key <= playerCount).
	bestKey, bank := 0, 0
	for players, value := range p.BankByPlayers {
		if players <= playerCount && players > bestKey {
			bestKey, bank = players, value
		}
	}
	if bestKey != 0 {
		return bank
	}
	for players, value := range p.BankByPlayers {
		if bestKey == 0 || players < bestKey {
			bestKey, bank = players, value
		}
	}
	return bank
}

// StartingCashFor returns the suggested per-player starting cash.
func (p Presets) StartingCashFor(playerCount int) int {
	if cash, ok := p.StartingCash[playerCount]; ok {
		return cash
	}
	return p.StartingCash[4]
}

// ---------------------------------------------------------------------------
// Profile
// ---------------------------------------------------------------------------

// RulesProfile is the resolved ruleset of one variant.
//
// Returned by value from ProfileFor. The Colors map and preset maps are shared
// package data: callers must treat them as read-only.
type RulesProfile struct {
	Variant string `json:"variant"`

	Market     MarketRules     `json:"market"`
	Float      FloatRules      `json:"float"`
	Certs      CertRules       `json:"certs"`
	Presidency PresidencyRules `json:"presidency"`

	// Chartered enables the 1862 chartered/unchartered corporation system
	// and its corporate-action module (refinance, merger exchange, LNER).
	Chartered CharteredRules `json:"chartered,omitempty"`
	// Island enables the 1860 rules module.
	Island IslandRules `json:"island,omitempty"`

	LoansEnabled       bool `json:"loansEnabled"`
	MAEnabled          bool `json:"maEnabled"`
	LiquidationEnabled bool `json:"liquidationEnabled"`
	ShortsEnabled      bool `json:"shortsEnabled"`
	// PrivateSet selects the roster-aware private-company composition rule
	// (the variants registry keys its deck builders by this id). Empty = the
	// variant's full private list.
	PrivateSet string `json:"privateSet,omitempty"`
	// PrivateKeepOpen lists privates that stay open when a player owns them
	// as privates close, with the revenue they rise to (1889 UTF).
	PrivateKeepOpen []PrivateKeepOpenRule `json:"privateKeepOpen,omitempty"`
	// PrivateCloseCompanyExempt lists privates that stay open when a
	// corporation owns them (1846 Mail Contract).
	PrivateCloseCompanyExempt []string `json:"privateCloseCompanyExempt,omitempty"`
	// PrivateDraft marks privates handed out in a draft before play, so buying
	// one is no stock-round turn (1846).
	PrivateDraft bool `json:"privateDraft,omitempty"`
	// PrivatePurchase configures a corporation buying a player's private.
	PrivatePurchase PrivatePurchaseRules `json:"privatePurchase,omitempty"`
	// LoanPrivateID is the private that grants its corporate owner one extra
	// loan (18USA P15 Western Land Grant). Empty = no loan bonus.
	LoanPrivateID string `json:"loanPrivateId,omitempty"`
	// EndgameTiming selects the game-end timing for an `e` market cell
	// ("current_or" = finish at the end of the current OR set; "" = ignore).
	EndgameTiming string `json:"endgameTiming,omitempty"`
	// Currency is the printed currency symbol of the variant.
	Currency string `json:"currency,omitempty"`

	// Phases enables the explicit phase tracker (1849).
	Phases PhaseRules `json:"phases,omitempty"`
	// Phase is the live phase of the game. It is filled in by State.Rules()
	// (never serialized into the profile itself).
	Phase string `json:"-"`
	// CompanyOrder lists the variant's corporations in their default starting
	// order (1849). Non-empty enables the `corporder` command and the
	// company-order start gate.
	CompanyOrder []string `json:"companyOrder,omitempty"`
	// CorpCountRules reduce the number of companies that take part (1849).
	CorpCountRules []CorpCountRule `json:"corpCountRules,omitempty"`
	// TokenFees is the fixed token fee each company pays to the bank when it
	// floats (1849).
	TokenFees map[string]int `json:"tokenFees,omitempty"`
	// Bonds enables the fixed-value bond module through `loan`/`repay`.
	Bonds BondRules `json:"bonds,omitempty"`
	// EToken enables the E-token purchase through `etoken`.
	EToken ETokenRules `json:"eToken,omitempty"`
	// GameOptions lists the per-game options accepted by `option`.
	GameOptions map[string]OptionRule `json:"gameOptions,omitempty"`
	// PrivateBuyPhase / PrivateClosePhase bound when a company may buy a
	// private from a player (1849: from 6H until 12H).
	PrivateBuyPhase   string `json:"privateBuyPhase,omitempty"`
	PrivateClosePhase string `json:"privateClosePhase,omitempty"`
	// LastCertificate enables the 1849 share structure: a 20% president
	// certificate, six 10% certificates and a 20% last certificate whose
	// holder is Company.LastCert.
	LastCertificate bool `json:"lastCertificate,omitempty"`

	Presets Presets `json:"presets"`

	// Colors is the canonical corporation color table of the variant, keyed
	// by ticker. Empty for variants without a palette.
	Colors map[string]CompanyColor `json:"-"`
}

// TrackerMode reports whether the variant runs without an engine (no market,
// no cert limits, no optional modules). In tracker mode the tracker keeps its
// classic manual bookkeeping semantics.
func (p RulesProfile) TrackerMode() bool {
	return p.Market.Type == MarketNone
}

// PrivateKeepOpenRule is a private company that survives the closing of
// privates while a player owns it and raises its revenue.
type PrivateKeepOpenRule struct {
	Name       string `json:"name"`
	NewRevenue int    `json:"newRevenue"`
}

// PrivateKeepOpenRevenue returns the raised revenue of a private that stays
// open while a player owns it.
func (p RulesProfile) PrivateKeepOpenRevenue(name string) (int, bool) {
	for _, rule := range p.PrivateKeepOpen {
		if rule.Name == name {
			return rule.NewRevenue, true
		}
	}
	return 0, false
}

// PrivatePurchaseRules bounds a corporation's purchase of a player's private.
type PrivatePurchaseRules struct {
	Enabled bool `json:"enabled,omitempty"`
	// MinPercent/MaxPercent bound the price as a percentage of face value
	// (1830, 1889: 50 and 200; an odd half rounds up).
	MinPercent int `json:"minPercent,omitempty"`
	MaxPercent int `json:"maxPercent,omitempty"`
	// MinPrice is an absolute floor when MinPercent is zero (1846: $1).
	MinPrice int `json:"minPrice,omitempty"`
	// ListPriceMax caps the price at the list price (face value, or Treasury
	// for the 1846 Independent Railroads) instead of a percentage.
	ListPriceMax bool `json:"listPriceMax,omitempty"`
	// NotSellable lists privates a corporation may never buy (1830 B&O).
	NotSellable []string `json:"notSellable,omitempty"`
	// BetweenPlayers lets a player buy another player's private at any price
	// (1830 3.1, 6.6.3). The other rulebooks let only corporations buy from
	// players.
	BetweenPlayers bool `json:"betweenPlayers,omitempty"`
}

// PrivateNotSellable reports whether the named private may not be sold to a
// corporation.
func (r PrivatePurchaseRules) PrivateNotSellable(name string) bool {
	for _, blocked := range r.NotSellable {
		if blocked == name {
			return true
		}
	}
	return false
}

// PrivateSurvivesCorporateOwner reports whether the named private stays open
// when a corporation (rather than a player) owns it.
func (p RulesProfile) PrivateSurvivesCorporateOwner(name string) bool {
	for _, exempt := range p.PrivateCloseCompanyExempt {
		if exempt == name {
			return true
		}
	}
	return false
}

// RulesProfileSummary is the compact per-variant descriptor broadcast with the
// game state so the frontend can render variant-specific UI.
type RulesProfileSummary struct {
	Variant       string      `json:"variant"`
	MarketType    string      `json:"marketType"`
	MarketLayout  string      `json:"marketLayout,omitempty"`
	FloatMode     string      `json:"floatMode"`
	FloatPercent  int         `json:"floatPercent,omitempty"`
	CertRule      string      `json:"certRule"`
	PresidentRule string      `json:"presidentRule"`
	Features      []string    `json:"features"`
	BankSize      int         `json:"bankSize,omitempty"`
	StartingCash  map[int]int `json:"startingCash,omitempty"`
	DefaultSize   int         `json:"defaultShareSize,omitempty"`
	ShareSizes    []int       `json:"shareSizes,omitempty"`
	Currency      string      `json:"currency,omitempty"`
}

// FeatureList returns the enabled optional modules, for the broadcast summary.
func (p RulesProfile) FeatureList() []string {
	features := make([]string, 0, 8)
	if p.Market.Active() {
		features = append(features, "market", "par")
	}
	if p.LoansEnabled {
		features = append(features, "loans")
	}
	if p.MAEnabled {
		features = append(features, "mergers", "conversions")
	}
	if p.LiquidationEnabled {
		features = append(features, "liquidation")
	}
	if p.ShortsEnabled {
		features = append(features, "shorts")
	}
	if p.Certs.Rule != CertRuleNone {
		features = append(features, "certLimits")
	}
	return features
}

// Summary builds the broadcast descriptor for this profile.
func (p RulesProfile) Summary() *RulesProfileSummary {
	return &RulesProfileSummary{
		Variant:       p.Variant,
		MarketType:    string(p.Market.Type),
		MarketLayout:  p.Market.Layout,
		FloatMode:     string(p.Float.Mode),
		FloatPercent:  p.Float.Percent,
		CertRule:      p.Certs.Describe(),
		PresidentRule: p.Presidency.Rule,
		Features:      p.FeatureList(),
		BankSize:      p.Presets.Bank,
		StartingCash:  p.Presets.StartingCash,
		DefaultSize:   p.Presets.DefaultShareSize,
		ShareSizes:    p.Presets.ShareSizes,
		Currency:      p.Currency,
	}
}

// ---------------------------------------------------------------------------
// Canonical corporation palettes (single backend source of truth)
// ---------------------------------------------------------------------------

// variantPalettes holds the canonical ticker colors per variant. This is the
// only backend copy of the data: company_colors.go exposes it through
// ProfileFor, and the frontend consumes the per-company color fields (with its
// own local table as a fallback until it retires it).
var variantPalettes = map[string]map[string]CompanyColor{
	"1846": {
		"GT":   {"#D9A066", "#3D3D3D"},
		"PRR":  {"#C45C5C", "#FFFFFF"},
		"B&O":  {"#4A6FA5", "#FFFFFF"},
		"B_O":  {"#4A6FA5", "#FFFFFF"},
		"BO":   {"#4A6FA5", "#FFFFFF"},
		"ERIE": {"#E6D96B", "#3D3D3D"},
		"IC":   {"#4A7C59", "#FFFFFF"},
		"C&O":  {"#A8C5D9", "#3D3D3D"},
		"C_O":  {"#A8C5D9", "#3D3D3D"},
		"CO":   {"#A8C5D9", "#3D3D3D"},
		"NYC":  {"#3D4852", "#FFFFFF"},
	},
	"18USA": {
		// Official 18USA tickers (scan U14): ATSF, B&O, C&O, DRG, GN, IC, KCS,
		// MILW, MKT, MP, NYC, N&W, NP, PRR, SP, SR, SLSF, TP, UP, WP.
		// Colors are the OFFICIAL liveries from tobymao/18xx
		// g_18_usa/entities.rb (extracted 2026-11-29) — CSS names resolved to
		// hex (Sienna #A0522D, LightSkyBlue #87CEFA, Red #FF0000, Gray
		// #808080, Indigo #4B0082, DarkRed #8B0000, Black #000000,
		// YellowGreen #9ACD32, ForestGreen #228B22, Purple #800080, Gold
		// #FFD700, Brown #A52A2A). Text ink: white, or the palette's soft
		// dark where the engine prints black.
		"ATSF": {"#7090c9", "#FFFFFF"},
		"B&O":  {"#025aaa", "#FFFFFF"},
		"C&O":  {"#ADD8E6", "#3D3D3D"},
		"DRG":  {"#A0522D", "#FFFFFF"},
		"GN":   {"#87CEFA", "#3D3D3D"},
		"IC":   {"#32763f", "#FFFFFF"},
		"KCS":  {"#FF0000", "#FFFFFF"},
		"MILW": {"#808080", "#FFFFFF"},
		"MKT":  {"#018471", "#FFFFFF"},
		"MP":   {"#4B0082", "#FFFFFF"},
		"NYC":  {"#110a0c", "#FFFFFF"},
		"N&W":  {"#8B0000", "#FFFFFF"},
		"NP":   {"#000000", "#FFFFFF"},
		"PRR":  {"#9ACD32", "#3D3D3D"},
		"SP":   {"#f48221", "#FFFFFF"},
		"SR":   {"#228B22", "#FFFFFF"},
		"SLSF": {"#d02020", "#FFFFFF"},
		"TP":   {"#800080", "#FFFFFF"},
		"UP":   {"#FFD700", "#3D3D3D"},
		"WP":   {"#A52A2A", "#FFFFFF"},
		// Legacy aliases (pre-official palette names + engine asset spellings)
		// → their company's colors. NW/GR are the engine's own logo filenames
		// for N&W/GN; AT&SF is the printed railroad spelling.
		"CO":    {"#ADD8E6", "#3D3D3D"},
		"C_O":   {"#ADD8E6", "#3D3D3D"},
		"BO":    {"#025aaa", "#FFFFFF"},
		"B_O":   {"#025aaa", "#FFFFFF"},
		"PR":    {"#9ACD32", "#3D3D3D"},
		"GNR":   {"#87CEFA", "#3D3D3D"},
		"GR":    {"#87CEFA", "#3D3D3D"},
		"NW":    {"#8B0000", "#FFFFFF"},
		"AT&SF": {"#7090c9", "#FFFFFF"},
		"MKTR":  {"#018471", "#FFFFFF"},
		"SPR":   {"#f48221", "#FFFFFF"},
		"MPR":   {"#4B0082", "#FFFFFF"},
		"SLSFR": {"#d02020", "#FFFFFF"},
		"WPR":   {"#A52A2A", "#FFFFFF"},
		"KCSR":  {"#FF0000", "#FFFFFF"},
		"TPR":   {"#800080", "#FFFFFF"},
		"UPR":   {"#FFD700", "#3D3D3D"},
		"NPR":   {"#000000", "#FFFFFF"},
		"NWR":   {"#8B0000", "#FFFFFF"},
		"ICR":   {"#32763f", "#FFFFFF"},
	},
	"18Mex": {
		"NRM":  {"#7A9A5A", "#FFFFFF"},
		"CPR":  {"#B55A5A", "#FFFFFF"},
		"PR":   {"#E6D96B", "#3D3D3D"},
		"MCR":  {"#3D4852", "#FFFFFF"},
		"MR":   {"#8A8A8A", "#FFFFFF"},
		"SPRM": {"#5A9AC0", "#FFFFFF"},
		"TMR":  {"#C08A5A", "#FFFFFF"},
		"URY":  {"#8A4A5A", "#FFFFFF"},
		"IR":   {"#3D4852", "#FFFFFF"},
		"SB":   {"#3D4852", "#FFFFFF"},
		"SER":  {"#3D4852", "#FFFFFF"},
	},
	"1849": {
		"AFG": {"#B86A5A", "#FFFFFF"},
		"ATA": {"#5A8A5C", "#3D3D3D"},
		"CTL": {"#E6D96B", "#3D3D3D"},
		"IFT": {"#4A5A7A", "#FFFFFF"},
		"RCS": {"#C08A6A", "#3D3D3D"},
		"SFA": {"#A86A8A", "#3D3D3D"},
	},
	"1862": {
		"LH":   {"#A8C5D9", "#9A4A5A"},
		"NB":   {"#B8B5A8", "#B06A4A"},
		"WVR":  {"#8A6A8A", "#C09AAA"},
		"YN":   {"#3D4842", "#B06A5A"},
		"LE":   {"#B05A6A", "#E6D96B"},
		"ESR":  {"#5A6A5C", "#9AB09A"},
		"LD":   {"#B86A5A", "#5A5A7A"},
		"ECR":  {"#4A5A7A", "#8A6A8A"},
		"EUR":  {"#B05A6A", "#8A4A6A"},
		"ENR":  {"#E6D9A8", "#4A8A9A"},
		"FDR":  {"#C09A7A", "#A84A5A"},
		"NGC":  {"#E6D9A8", "#4A4A3D"},
		"EH":   {"#E6E6A8", "#B86A5A"},
		"WSTI": {"#8A5A7A", "#E6D98A"},
		"NS":   {"#A8C5D9", "#6A5A8A"},
		"IB":   {"#3D4842", "#B8B5A8"},
		"NE":   {"#B8B5A8", "#5A6A5C"},
		"WF":   {"#4A8A5C", "#B8C59A"},
		"WNR":  {"#B8A88A", "#A84A5A"},
		"SVR":  {"#B0A08A", "#5A6A5C"},
		// Printed &-tickers as aliases of the official tickers.
		"E&H":  {"#E6E6A8", "#B86A5A"},
		"I&B":  {"#3D4842", "#B8B5A8"},
		"L&D":  {"#B86A5A", "#5A5A7A"},
		"L&E":  {"#B05A6A", "#E6D96B"},
		"L&H":  {"#A8C5D9", "#9A4A5A"},
		"N&B":  {"#B8B5A8", "#B06A4A"},
		"N&E":  {"#B8B5A8", "#5A6A5C"},
		"N&S":  {"#A8C5D9", "#6A5A8A"},
		"Y&N":  {"#3D4842", "#B06A5A"},
		"W&F":  {"#4A8A5C", "#B8C59A"},
		"WStI": {"#8A5A7A", "#E6D98A"},
	},
	"1860": {
		"C&N":   {"#00BFFF", "#000000"},
		"IOW":   {"#FF0000", "#FFFFFF"},
		"IWNJ":  {"#000000", "#FFFFFF"},
		"FYN":   {"#008000", "#FFFFFF"},
		"NGSTL": {"#FFFF00", "#000000"},
		"BHI&R": {"#8B008B", "#FFFFFF"},
		"S&C":   {"#00008B", "#FFFFFF"},
		"VY&SC": {"#9ACD32", "#000000"},
		// Printed spellings as aliases of the tracker's tickers.
		"NGStL": {"#FFFF00", "#000000"},
		"VYSC":  {"#9ACD32", "#000000"},
	},
	"1830": {
		"PRR":  {"#4A8A5C", "#3D3D3D"},
		"NYC":  {"#3D4852", "#FFFFFF"},
		"C&O":  {"#4A6FA5", "#E6D96B"},
		"CO":   {"#4A6FA5", "#E6D96B"},
		"C_O":  {"#4A6FA5", "#E6D96B"},
		"B&O":  {"#4A6FA5", "#FFFFFF"},
		"BO":   {"#4A6FA5", "#FFFFFF"},
		"B_O":  {"#4A6FA5", "#FFFFFF"},
		"CPR":  {"#A05060", "#E6D96B"},
		"NYNH": {"#8A4A4A", "#FFFFFF"},
		"NNH":  {"#8A4A4A", "#FFFFFF"},
		"B&M":  {"#9AB85A", "#3D3D3D"},
		"ERIE": {"#E6D96B", "#3D3D3D"},
	},
	"1889 Shikkoku": {
		// Official 1889 corporation tickers and livery colors
		// (1889-constants.md): AR Awa, IR Iyo, SR Sanuki, KO Takamatsu &
		// Kotohira, TR Tosa Electric, KU Tosa Kuroshio, UR Uwajima.
		"AR": {"#37383A", "#FFFFFF"},
		"IR": {"#F48221", "#3D3D3D"},
		"SR": {"#76A042", "#FFFFFF"},
		"KO": {"#D81E3E", "#FFFFFF"},
		"TR": {"#00A993", "#3D3D3D"},
		"KU": {"#0189D1", "#FFFFFF"},
		"UR": {"#6F533E", "#FFFFFF"},
		// Legacy aliases from the pre-promotion palette (old saves).
		"SAN":  {"#76A042", "#FFFFFF"},
		"IYO":  {"#F48221", "#3D3D3D"},
		"TAKA": {"#D81E3E", "#FFFFFF"},
		"TER":  {"#00A993", "#3D3D3D"},
		"TKR":  {"#0189D1", "#FFFFFF"},
		"AWA":  {"#37383A", "#FFFFFF"},
		"UWA":  {"#6F533E", "#FFFFFF"},
	},
}

// ---------------------------------------------------------------------------
// Registry
// ---------------------------------------------------------------------------

// Profile18USA is the exact current (Phase A–E) behavior of the 18USA engine.
func Profile18USA() RulesProfile {
	return withPalette(RulesProfile{
		Variant: "18USA",
		Market: MarketRules{
			Type:   MarketLinear,
			Layout: "18usa-row-70",
			// 18USA issued stock is the company's own: par issues the full
			// share size to the company treasury and sales there capitalize
			// the company at the price paid. The bank pool holds only shares
			// players sold.
			IPOSource:            IPOSourceTreasury,
			DividendRule:         DividendRuleUSATiers,
			WithholdSpaces:       -1,
			SaleMode:             SaleModeNone, // 18USA: no price movement from SR sales
			SaleDropPerShare:     0,
			SaleDropPerBlock:     0,
			NoRebuySameSR:        true, // §11.3
			EndOfSRSoldOutSpaces: 1,
			PoolShareDropSpaces:  -2,
			PoolDropsAtSREnd:     true,
			MinPar:               MinParPrice,
			MaxPar:               MaxParPrice,
		},
		Float: FloatRules{
			// Source: Agents/2026-11-14-18xx-18usa-compliance-scan/
			// 18usa-constants.md line 69 — "corporations start 2-share
			// (float_percent 20, max_ownership 100 for 2-share)".
			//
			// 18USA floats when the PRESIDENT reaches the president-certificate
			// size (always 2 shares), i.e. on the
			// presidential certificate purchase, not at a raw player-held
			// percentage. Percent 20 is kept for documentation/compatibility.
			// Simplification: real 18USA corporations START 2-share; the
			// tracker still accepts any profile-listed size (2/5/10) at par.
			Mode:           FloatIncremental,
			Percent:        20,
			AutoFloatOnBuy: true,
			FloatByCert:    true,
		},
		Certs: CertRules{
			Rule:  CertRuleTable,
			Table: CertLimitTable,
			// 18USA inherits g_1817's CERT_LIMIT_INCLUDES_PRIVATES = false:
			// player-owned privates are exempt from the certificate limit.
			PrivatesCount: false,
			// Documentation only: the president certificate always covers 2
			// shares — see PresidentCertShares.
			PresidentCertShares: 2,
		},
		Presidency: PresidencyRules{
			Rule:          PresidentRuleUSA,
			CertPercent:   20,
			SecurePercent: PresidentSecurePercent,
			TransferRule:  "strict-exceed-below-secure",
			// engine g_1817#size_corporation: a 2-share corporation keeps the
			// 100% cap; converting to 5/10 shares drops it to 60%
			// (ownershipCap applies the per-size value).
			MaxOwnershipPercent: 60,
		},
		LoansEnabled:       true,
		MAEnabled:          true,
		LiquidationEnabled: true,
		ShortsEnabled:      true,
		LoanPrivateID:      "P15",
		Presets: Presets{
			Bank:             0, // unlimited
			StartingCash:     map[int]int{2: 630, 3: 420, 4: 315, 5: 300, 6: 250, 7: 225},
			DefaultShareSize: 10,
			ShareSizes:       []int{2, 5, 10},
		},
		Currency: "$",
	})
}

// profileTracker is the engine-less default: the classic manual bookkeeping
// behavior (no market, arbitrary float cash, no cert limits, no modules).
// Shorts stay available here: the tracker's short bookkeeping predates the
// profile engine (Phase C1) and the legacy variants (18Mex, 1849, 1862) rely
// on it; the full-engine profiles (1830/1846/1889) turn shorts off explicitly.
func profileTracker(variant string) RulesProfile {
	return withPalette(RulesProfile{
		Variant: variant,
		Market: MarketRules{
			Type:         MarketNone,
			DividendRule: DividendRuleNone,
		},
		Float:         FloatRules{Mode: FloatNone},
		Certs:         CertRules{Rule: CertRuleNone},
		ShortsEnabled: true,
		Presidency: PresidencyRules{
			Rule: PresidentRuleNone,
		},
		Presets: Presets{
			DefaultShareSize: 10,
			ShareSizes:       []int{10},
		},
	})
}

// Profile1830 is the 1830 engine: 2D grid market, full capitalization at 60%,
// 20% president certificate, 6-value par menu, no close cells.
func Profile1830() RulesProfile {
	return withPalette(RulesProfile{
		Variant: "1830",
		Market: MarketRules{
			Type:                        MarketGrid,
			Layout:                      "1830-grid",
			IPOSource:                   IPOSourceEscrow,
			IPOSeparate:                 true,
			DividendRule:                DividendRuleSimpleUp,
			WithholdSpaces:              1,
			SaleMode:                    SaleModePerShare, // 1 row down per share sold
			SaleDropPerShare:            1,
			SaleDropPerBlock:            0,
			EndOfSRSoldOutSpaces:        1,
			SoldOutDirection:            MoveUp,
			PoolShareDropSpaces:         0, // 1830: no pool drop at SR end
			PoolDropsAtSREnd:            false,
			MinPar:                      67,
			MaxPar:                      100,
			ParPrices:                   ParPrices1830(),
			NoSaleFirstSR:               true,
			NoRebuySameSR:               true,
			PoolShareLimitPercent:       50,
			PresidentSaleNeedsSuccessor: true,
			DoneWithholds:               true, // 4.5: no payout moves the price left
			LiveOperatingOrder:          true, // 6.0
			PlayersOnlyTrade:            true,
			ORSaleKeepsPresident:        ORSaleOperating,
		},
		Float: FloatRules{
			Mode:                     FloatFull,
			Percent:                  60,
			AutoFloatOnBuy:           true,
			LaunchNeedsPresidentCert: true, // 5.2
		},
		Certs: CertRules{
			Rule:                CertRuleTable,
			Table:               map[int]int{2: 28, 3: 20, 4: 16, 5: 13, 6: 11},
			PrivatesCount:       true,
			SellOverLimitFirst:  true,
			PresidentCertShares: 2,
		},
		Presidency: PresidencyRules{
			Rule:                         PresidentRulePres20,
			CertPercent:                  20,
			TransferRule:                 "strict-exceed",
			MaxOwnershipPercent:          60,
			MaxOwnershipTwoPlayerPercent: 60,
		},
		LoansEnabled:       false,
		MAEnabled:          false,
		LiquidationEnabled: false,
		ShortsEnabled:      false,
		PrivatePurchase: PrivatePurchaseRules{
			Enabled:        true,
			MinPercent:     50,
			MaxPercent:     200,
			NotSellable:    []string{"B&O"}, // the BO private may not be sold to a corporation
			BetweenPlayers: true,
		},
		Presets: Presets{
			Bank:             12000,
			StartingCash:     map[int]int{2: 1200, 3: 800, 4: 600, 5: 480, 6: 400},
			DefaultShareSize: 10,
			ShareSizes:       []int{10},
		},
		Currency: "$",
	})
}

// Profile1846 is the 1846 engine: single-row market, 20% incremental float,
// corps-in-play certificate table, full private roster.
func Profile1846() RulesProfile {
	return withPalette(RulesProfile{
		Variant: "1846",
		Market: MarketRules{
			Type:                      MarketLinear,
			Layout:                    "1846-row-31",
			IPOSource:                 IPOSourceTreasury,
			DividendRule:              DividendRule1846Tiers,
			WithholdSpaces:            1,
			SaleMode:                  SaleModePresidentBlock,
			SaleDropPerShare:          0,
			SaleDropPerBlock:          1, // president's block: 1 left total
			SaleMovesOnlyForPresident: true,
			EndOfSRSoldOutSpaces:      1,
			SoldOutDirection:          MoveRight,
			PoolShareDropSpaces:       -1,
			PoolDropDirection:         MoveLeft,
			PoolDropsAtSREnd:          true,
			PoolDropOnce:              true, // one column total, however many pool shares
			PriceOrderAtSREnd:         true,
			FirstORReverse:            true, // OR 1.1 operates in reverse price order
			CloseAtZero:               true, // $0 closes the corporation (5.26/8)
			IssueRedeem:               true, // issue one column left, redeem one right
			MinPar:                    40,
			MaxPar:                    150,
			ParPrices:                 ParPrices1846(),
			// MustSellInBlocks is off: a player may sell the same company again
			// on a later turn in the same stock round.
			NoRebuySameSR:               true,
			PoolShareLimitPercent:       50,
			PresidentSellAnytime:        true, // 5.23: the president may sell before operation
			OthersRequireOperated:       true,
			PresidentSaleNeedsSuccessor: true, // 5.25: president certificate never enters the pool
			DoneWithholds:               true, // 6.75: no payout moves the price one left
			LiveOperatingOrder:          true, // 6.88
			ORSaleKeepsPresident:        ORSaleOperating,
		},
		Float: FloatRules{
			Mode:                     FloatIncremental,
			Percent:                  20, // buying the president certificate floats the company
			AutoFloatOnBuy:           true,
			LaunchNeedsPresidentCert: true, // 5.34 first purchase is the 2-share certificate
			LaunchBonusCompany:       "IC", // 5.35 Illinois Central par bonus
		},
		Certs: CertRules{
			Rule: CertRuleCorps,
			ByCorps: map[int]map[int]int{
				2: {5: 19, 4: 16},
				3: {5: 14, 4: 11},
				4: {6: 12, 5: 10, 4: 8},
				5: {7: 11, 6: 10, 5: 8, 4: 6},
			},
			StartingCorps:       map[int]int{2: 5, 3: 5, 4: 6, 5: 7},
			PrivatesCount:       true,
			SellOverLimitFirst:  true,
			PresidentCertShares: 2,
		},
		Presidency: PresidencyRules{
			Rule:                         PresidentRulePres20,
			CertPercent:                  20,
			TransferRule:                 "strict-exceed",
			MaxOwnershipPercent:          60,
			MaxOwnershipTwoPlayerPercent: 70,
		},
		LoansEnabled:       false,
		MAEnabled:          false,
		LiquidationEnabled: false,
		ShortsEnabled:      false,
		// The Mail Contract stays open while a corporation owns it.
		PrivateCloseCompanyExempt: []string{"MAIL"},
		PrivateDraft:              true, // 4.1A: the Priority Deal stays where it is
		PrivatePurchase: PrivatePurchaseRules{
			Enabled:      true,
			MinPrice:     1,
			ListPriceMax: true,
		},
		Presets: Presets{
			BankByPlayers:    map[int]int{2: 7000, 3: 6500, 4: 7500, 5: 9000},
			StartingCash:     map[int]int{2: 600, 3: 400, 4: 400, 5: 400},
			DefaultShareSize: 10,
			ShareSizes:       []int{10},
		},
		Currency: "$",
	})
}

// Profile1889 is the 1889 Shikkoku engine (Phase G): 2D grid, full
// capitalization at 50%, 20% president certificate, repeat sales of the same
// corporation within one stock round, ¥ currency.
func Profile1889() RulesProfile {
	return withPalette(RulesProfile{
		Variant: "1889 Shikkoku",
		Market: MarketRules{
			Type:                        MarketGrid,
			Layout:                      "1889-grid",
			IPOSource:                   IPOSourceEscrow,
			IPOSeparate:                 true,
			DividendRule:                DividendRuleSimpleUp,
			WithholdSpaces:              1,
			SaleMode:                    SaleModePerShare,
			SaleDropPerShare:            1,
			EndOfSRSoldOutSpaces:        1,
			SoldOutDirection:            MoveUp,
			PoolShareDropSpaces:         0, // 1889: no pool drop at SR end
			PoolDropsAtSREnd:            false,
			MinPar:                      65,
			MaxPar:                      100,
			ParPrices:                   ParPrices1889(),
			NoSaleFirstSR:               true,
			NoRebuySameSR:               true,
			PoolShareLimitPercent:       50,
			PresidentSaleNeedsSuccessor: true,
			PlayersOnlyTrade:            true,
			ORSaleKeepsPresident:        ORSaleAll,
			PresidentCertParMultiplier:  2,
			DoneWithholds:               true, // 8.6.2: no payout moves the price left
			LiveOperatingOrder:          true,
		},
		Float: FloatRules{
			Mode:                     FloatFull,
			Percent:                  50, // 1889 float_percent 50 (1830 uses 60)
			AutoFloatOnBuy:           true,
			LaunchNeedsPresidentCert: true, // 7.2.1
		},
		Certs: CertRules{
			Rule:                CertRuleTable,
			Table:               map[int]int{2: 25, 3: 19, 4: 14, 5: 12, 6: 11},
			PrivatesCount:       true,
			SellOverLimitFirst:  true,
			PresidentCertShares: 2,
		},
		Presidency: PresidencyRules{
			Rule:                         PresidentRulePres20,
			CertPercent:                  20,
			TransferRule:                 "strict-exceed",
			MaxOwnershipPercent:          60,
			MaxOwnershipTwoPlayerPercent: 60,
		},
		LoansEnabled:       false,
		MAEnabled:          false,
		LiquidationEnabled: false,
		ShortsEnabled:      false,
		// The Uno-Takamatsu Ferry stays open with ¥50 revenue while a player
		// owns it when privates close (rule 15 G).
		PrivateKeepOpen: []PrivateKeepOpenRule{{Name: "UTF", NewRevenue: 50}},
		PrivatePurchase: PrivatePurchaseRules{
			Enabled:    true,
			MinPercent: 50,
			MaxPercent: 200,
		},
		PrivateSet: "1889", // roster-aware private composition
		Presets: Presets{
			Bank:             7000,
			StartingCash:     map[int]int{2: 420, 3: 420, 4: 420, 5: 390, 6: 390},
			DefaultShareSize: 10,
			ShareSizes:       []int{10},
		},
		Currency: "¥",
	})
}

// Profile1849 is the 1849 engine: ragged 2D grid with phase-limited cells
// (par 144 from 6H, 216 from 10H, blue zone from 16H), 20% incremental float,
// L. currency, phases tracked by hand, the 20%-10%-last certificate share
// structure, privates bought by companies, bonds, E-tokens and the company
// starting order.
//
// Source: docs/1849-rules-plan.md + tobymao/18xx g_1849.
func Profile1849() RulesProfile {
	return withPalette(RulesProfile{
		Variant: "1849",
		Market: MarketRules{
			Type:                       MarketGrid,
			Layout:                     "1849-grid",
			IPOSource:                  IPOSourceTreasury,
			DividendRule:               DividendRule1849,
			WithholdSpaces:             1,
			SaleMode:                   SaleModePerShare,
			SaleDropPerShare:           1,
			EndOfSRSoldOutSpaces:       1,
			SoldOutDirection:           MoveUp,
			PoolShareDropSpaces:        -1,
			PoolDropDirection:          MoveDown,
			PoolDropsAtSREnd:           true,
			PoolDropOnce:               true,
			NoHalfDividend:             true,
			NoSaleBeforeOperated:       true,
			NoRebuySameSR:              true, // 9.3: sold this SR → no buying back until next SR
			PoolShareLimitPercent:      50,
			MinPar:                     68,
			MaxPar:                     216,
			ParPrices:                  ParPrices1849(),
			PresidentCertParMultiplier: 2,
			PhaseGated:                 true,
			ParGreenPhase:              "6H",
			ParBrownPhase:              "10H",
			BluePhase:                  "16H",
			DoneWithholds:              true,
			PreserveSaleOrder:          true,
			LiveOperatingOrder:         true, // 10
		},
		Float: FloatRules{
			Mode:           FloatIncremental,
			Percent:        20,
			AutoFloatOnBuy: true,
		},
		Certs: CertRules{
			Rule:                CertRuleTable,
			Table:               map[int]int{3: 12, 4: 11, 5: 9},
			OptionTables:        map[string]map[int]int{"fivecorps": {4: 9}},
			PrivatesCount:       true,
			SellOverLimitFirst:  true,
			PresidentCertShares: 2,
		},
		Presidency: PresidencyRules{
			Rule:                PresidentRulePres20,
			CertPercent:         20,
			TransferRule:        "strict-exceed",
			MaxOwnershipPercent: 60,
		},
		LoansEnabled:       false,
		MAEnabled:          false,
		LiquidationEnabled: false,
		ShortsEnabled:      false,
		LastCertificate:    true,
		Phases: PhaseRules{
			Enabled: true,
			Order:   []string{"4H", "6H", "8H", "10H", "12H", "16H"},
			Start:   "4H",
			ORsPerSet: map[string]int{
				"4H": 1, "6H": 2, "8H": 2, "10H": 3, "12H": 3, "16H": 3,
			},
		},
		CompanyOrder: []string{"AFG", "ATA", "CTL", "IFT", "RCS", "SFA"},
		CorpCountRules: []CorpCountRule{
			{Players: 3, Count: 5},
			{Players: 4, Option: "fivecorps", Count: 5},
		},
		TokenFees: map[string]int{"AFG": 40, "ATA": 30, "CTL": 40, "IFT": 90, "RCS": 130, "SFA": 40},
		Bonds:     BondRules{Enabled: true, Value: 500, MaxPerCompany: 1, Interest: 50, MoveSpaces: 1, LiabilityPerShare: 100},
		EToken: ETokenRules{
			Enabled: true,
			Prices: []ETokenPrice{
				{Phase: "12H", First: 1100, Later: 800},
				{Phase: "16H", First: 800, Later: 550},
			},
		},
		GameOptions: map[string]OptionRule{
			"bonds":     {},
			"tokens":    {},
			"electric":  {Requires: []string{"bonds", "tokens"}},
			"fivecorps": {},
			"lateift":   {},
		},
		PrivateBuyPhase:   "6H",
		PrivateClosePhase: "12H",
		Presets: Presets{
			Bank:             7760,
			StartingCash:     map[int]int{3: 500, 4: 375, 5: 300},
			DefaultShareSize: 10,
			ShareSizes:       []int{10},
		},
		Currency: "L.",
	})
}

// Profile1862 is the 1862 Railway Mania in Eastern Counties engine: the
// 67-cell zigzag row (chartered p / unchartered r par cells, i/j sale-ignore
// cells, 0c close, 1000e endgame), 30% director certificates, 50% float,
// £ currency, 20 corporations with 10 shares each, and the chartered /
// unchartered split.
//
// Source: docs/1862-rules-plan.md + tobymao/18xx g_1862.
func Profile1862() RulesProfile {
	return withPalette(RulesProfile{
		Variant: "1862",
		Market: MarketRules{
			Type:                  MarketLinear,
			Layout:                "1862",
			IPOSource:             IPOSourceTreasury,
			DividendRule:          DividendRule1862,
			WithholdSpaces:        1,
			SaleMode:              SaleModePerShareDown,
			SaleDropPerShare:      1,
			PoolShareLimitPercent: 100,
			NoRebuySameSR:         true,
			MustSellInBlocks:      true,
			DoneWithholds:         true,
			MinPar:                54,
			MaxPar:                200,
			ParPrices:             ParPrices1862Chartered(),
		},
		Float: FloatRules{
			Mode:           FloatFull,
			Percent:        50,
			AutoFloatOnBuy: true,
		},
		Certs: CertRules{
			Rule:                CertRuleTable,
			Table:               map[int]int{2: 25, 3: 18, 4: 13, 5: 11, 6: 10, 7: 9, 8: 8},
			SellOverLimitFirst:  true,
			PresidentCertShares: 3,
		},
		Presidency: PresidencyRules{
			Rule:                PresidentRulePres20,
			CertPercent:         30,
			MaxOwnershipPercent: 100,
		},
		Chartered: CharteredRules{
			Enabled:                  true,
			DirectorPercent:          30,
			CharteredTokenCount:      3,
			CharteredTokenCost:       60,
			UncharteredTokenCost:     40,
			MinTokens:                2,
			MaxTokens:                7,
			ObligationFineMultiplier: 5,
			RefinanceBankMultiplier:  10,
		},
		LoansEnabled:       false,
		MAEnabled:          false,
		LiquidationEnabled: false,
		ShortsEnabled:      false,
		Presets: Presets{
			Bank: 15000,
			StartingCash: map[int]int{
				2: 1200, 3: 800, 4: 600, 5: 480, 6: 400, 7: 345, 8: 300,
			},
			DefaultShareSize: 10,
			ShareSizes:       []int{10},
		},
		CompanyOrder: []string{
			"LH", "NB", "WVR", "YN", "LE", "ESR", "LD", "ECR", "EUR", "ENR",
			"FDR", "NGC", "EH", "WSTI", "NS", "IB", "NE", "WF", "WNR", "SVR",
		},
		EndgameTiming: "current_or",
		Currency:      "£",
	})
}

// Profile1860 is 1860, Railways on the Isle of Wight: a two-tier zigzag market,
// full capitalization in company credits once players hold 50%, companies that
// open in four layers, trains and phases, insolvency, receivership, bankruptcy
// and the nationalisation that ends the game.
//
// Source: docs/1860-rules-plan.md (third edition of the rulebook).
func Profile1860() RulesProfile {
	return withPalette(RulesProfile{
		Variant: "1860",
		Market: MarketRules{
			Type:                  MarketLinear,
			Layout:                "1860",
			IPOSource:             IPOSourceTreasury,
			DividendRule:          DividendRule1862,
			WithholdSpaces:        1,
			SaleMode:              SaleModePerShareDown,
			SaleDropPerShare:      1,
			PoolShareLimitPercent: 100,
			NoRebuySameSR:         true,
			NoHalfDividend:        true,
			PlayersOnlyTrade:      true,
			DoneWithholds:         true,
			MinPar:                54,
			MaxPar:                100,
			ParPrices:             AllParPrices1860(),
		},
		Float: FloatRules{
			Mode:           FloatFull,
			Percent:        50,
			ParMultiplier:  10,
			AutoFloatOnBuy: true,
		},
		Certs: CertRules{
			Rule:                CertRuleTable,
			Table:               map[int]int{2: 32, 3: 21, 4: 16},
			PrivatesCount:       true,
			SellOverLimitFirst:  true,
			PresidentCertShares: 2,
		},
		Presidency: PresidencyRules{
			Rule:                PresidentRulePres20,
			CertPercent:         20,
			TransferRule:        "strict-exceed",
			MaxOwnershipPercent: 100,
		},
		Island: IslandRules{
			Enabled:         true,
			MinBid:          5,
			PrivateSaleFee:  30,
			LeaseBase:       40,
			LeasePerStation: 20,
		},
		GameOptions: map[string]OptionRule{
			Option1860FullValue:     {},
			Option1860AnyOrder:      {},
			Option1860TwoSevens:     {},
			Option1860NoTrainLimit:  {},
			Option1860OriginalLease: {},
			Option1860SimpleLease:   {},
		},
		EndgameTiming: "current_or",
		Presets: Presets{
			Bank:             10000,
			StartingCash:     map[int]int{2: 1000, 3: 670, 4: 500},
			DefaultShareSize: 10,
			ShareSizes:       []int{10},
			CompanyCredits:   true,
		},
		Currency: "£",
	})
}

// withPalette attaches the variant's canonical color table.
func withPalette(p RulesProfile) RulesProfile {
	p.Colors = variantPalettes[p.Variant]
	return p
}

// rulesProfileRegistry is keyed by the exact variant names used by the color
// palette / `variant` command.
var rulesProfileRegistry = map[string]RulesProfile{
	"18USA":         Profile18USA(),
	"1830":          Profile1830(),
	"1846":          Profile1846(),
	"1889 Shikkoku": Profile1889(),
	"18Mex":         profileTracker("18Mex"),
	"1849":          Profile1849(),
	"1862":          Profile1862(),
	"1860":          Profile1860(),
}

// ProfileFor resolves the rules profile of a variant. Unknown variants get the
// tracker-mode default so imports and forward-compatible saves never fail.
func ProfileFor(variant string) RulesProfile {
	if profile, ok := rulesProfileRegistry[variant]; ok {
		return profile
	}
	return profileTracker(variant)
}

// IssueInitialShares places a newly par'd corporation's shares at the
// variant's IPO source. In every channel the company itself possesses them:
// grid variants (1830/1889) accumulate money in escrow and keep the remaining
// shares in the initial offering at the float; 1846/18USA capitalize the
// company treasury on each sale.
func (s *State) IssueInitialShares(comp *entity.Company) {
	if comp == nil {
		return
	}
	switch s.Rules().Market.IPOSource {
	case IPOSourceEscrow, IPOSourceTreasury:
		s.AddShares(comp.Name, comp.Name, comp.ShareSize)
	}
}

// CanonicalVariantName resolves a user-typed variant name case-insensitively
// and returns the exact registry spelling.
func CanonicalVariantName(name string) (string, bool) {
	for variant := range variantPalettes {
		if strings.EqualFold(variant, name) {
			return variant, true
		}
	}
	return "", false
}

// RegisterRulesProfile installs (or replaces) a variant profile. Used by tests
// for synthetic profiles and available for future variants.
//
// A profile that only declares its market type keeps the pre-T23 behavior: a
// grid market issues its shares into the printed IPO escrow. Built-in profiles
// declare IPOSource explicitly in the registry below.
func RegisterRulesProfile(variant string, profile RulesProfile) {
	profile.Variant = variant
	if profile.Colors == nil {
		profile.Colors = variantPalettes[variant]
	}
	if profile.Market.IPOSource == IPOSourceNone && profile.Market.Type == MarketGrid {
		profile.Market.IPOSource = IPOSourceEscrow
	}
	rulesProfileRegistry[variant] = profile
}

// VariantProfiles returns the whole registry (for diagnostics/tests).
func VariantProfiles() map[string]RulesProfile {
	out := make(map[string]RulesProfile, len(rulesProfileRegistry))
	for name, profile := range rulesProfileRegistry {
		out[name] = profile
	}
	return out
}

// VariantNames returns the registered variant names in sorted order. It is the
// single source of truth for the `variant` command's valid-variant list and the
// TUI variant picker.
func VariantNames() []string {
	names := make([]string, 0, len(rulesProfileRegistry))
	for name := range rulesProfileRegistry {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
