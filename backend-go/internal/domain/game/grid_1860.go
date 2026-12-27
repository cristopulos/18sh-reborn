// internal/domain/game/grid_1860.go
//
// Printed data of 1860 (Railways on the Isle of Wight): the stock market, the
// eight companies in their four layers and the train roster.
//
// The market is printed in two tiers. It is one row of 55 cells here, with the
// zigzag movement 1862 uses: a dividend space is two cells (the next cell on
// the same tier), a share sold is one cell (the cell on the other tier).
//
// Source: docs/1860-rules-plan.md, checked against the printed chart.
package game

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"18sh-backend/internal/domain/entity"
)

// Market1860Cells is the printed 1860 market.
//
// p par cell, r cell where only a bankrupt company may start again, i the
// first share sold does not move the price (red numbers), c bankruptcy,
// e end of the game.
const Market1860Cells = "" +
	"0c 7i 14i 20i 26i 31i 36i 40r 44r 47r 50r 52r 54p 56r 58p 60r 62p 65r 68p 71r 74p 78r " +
	"82p 86r 90p 95r 100p 105 110 116 122 128 134 142 150 158i 166i 174i 182i 191i 200i " +
	"210i 220i 230i 240i 250i 260i 270i 280i 290i 300i 310i 320i 330i 340e"

// Market1860Size is the number of printed cells.
const Market1860Size = 55

func parse1860Cells() ([]MarketCell, []CellZones) {
	fields := strings.Fields(Market1860Cells)
	cells := make([]MarketCell, 0, len(fields))
	zones := make([]CellZones, 0, len(fields))
	for _, field := range fields {
		number := strings.TrimRight(field, "price")
		value, err := strconv.Atoi(number)
		if err != nil {
			panic(fmt.Sprintf("1860 market: bad cell %q", field))
		}
		cell, zone := MarketCell{Value: value}, CellZones{}
		switch field[len(number):] {
		case "p":
			cell.Par, zone.Par = true, true
		case "r":
			zone.Repar = true
		case "i":
			zone.IgnoreOne = true
		case "c":
			zone.Close = true
		case "e":
			zone.Endgame, zone.IgnoreOne = true, true // above 150 like the rest
		}
		cells = append(cells, cell)
		zones = append(zones, zone)
	}
	return cells, zones
}

// market1860 is a package variable, not something init builds: the rules profile
// reads the par cells while the package variables are initialised.
var market1860 = newMarket1860()

func newMarket1860() *LinearMarket {
	cells, zones := parse1860Cells()
	return &LinearMarket{
		ID:        "1860",
		Cells:     cells,
		Zones:     zones,
		Zigzag:    true,
		CloseZone: "close",
	}
}

func init() { RegisterLinearMarket(market1860) }

// Market1860 returns the 1860 row.
func Market1860() *LinearMarket { return market1860 }

// Company1860 is one printed company.
type Company1860 struct {
	Ticker string
	Name   string
	Layer  int
	MinPar int
	MaxPar int
	Bases  int
	Home   string
}

// Companies1860 lists the companies in printed order.
var Companies1860 = []Company1860{
	{"C&N", "Cowes & Newport", 1, 74, 100, 4, "Cowes"},
	{"IOW", "Isle of Wight (Eastern Section)", 1, 74, 100, 4, "Ryde Esplanade"},
	{"IWNJ", "Isle of Wight, Newport Junction", 2, 62, 82, 3, "Merstone"},
	{"FYN", "Freshwater, Yarmouth & Newport", 2, 62, 82, 3, "Yarmouth"},
	{"NGSTL", "Newport, Godshill & St. Lawrence", 3, 58, 68, 2, "Godshill"},
	{"BHI&R", "Brading Harbour Improvement & Railway", 3, 58, 68, 2, "Bembridge"},
	{"S&C", "Shanklin & Chale", 4, 54, 62, 2, "Chale"},
	{"VY&SC", "Ventnor, Yarmouth & South Coast", 4, 54, 62, 2, "Shorwell"},
}

// Layers1860 is the number of company layers.
const Layers1860 = 4

// CompanyInfo1860 resolves a typed ticker to a printed company. Punctuation
// does not matter, so VYSC finds VY&SC and NGStL finds NGSTL.
func CompanyInfo1860(token string) (Company1860, bool) {
	needle := normalizeCompanyToken(strings.ToUpper(strings.TrimSpace(token)))
	if needle != "" {
		for _, company := range Companies1860 {
			if normalizeCompanyToken(company.Ticker) == needle {
				return company, true
			}
		}
	}
	return Company1860{}, false
}

// ParPrices1860 lists the prices a company may start at. A company that starts
// again after a bankruptcy may use any cell from 40 to its highest par.
func ParPrices1860(company Company1860, again bool) []int {
	var prices []int
	for _, cell := range parCells1860() {
		if again && cell.Value <= company.MaxPar ||
			!again && cell.Par && cell.Value >= company.MinPar && cell.Value <= company.MaxPar {
			prices = append(prices, cell.Value)
		}
	}
	return prices
}

// parCells1860 lists every cell a company may start on, the par cells and the
// ones open to a bankrupt company.
func parCells1860() []MarketCell {
	m := Market1860()
	var cells []MarketCell
	for i, cell := range m.Cells {
		if zone := m.ZonesAt(i); zone.Par || zone.Repar {
			cells = append(cells, cell)
		}
	}
	return cells
}

// AllParPrices1860 lists the printed par cells.
func AllParPrices1860() []int {
	var prices []int
	for _, cell := range parCells1860() {
		if cell.Par {
			prices = append(prices, cell.Value)
		}
	}
	return prices
}

// MarketPosition1860 returns the cell with exactly this price.
func MarketPosition1860(price int) (int, bool) {
	for i, cell := range Market1860().Cells {
		if cell.Value == price {
			return i, true
		}
	}
	return 0, false
}

// Train1860 is one train type; the first one sold opens Phase.
type Train1860 struct {
	Name  string
	Cost  int
	Count int // 0 = unlimited
	Phase string
	Rusts string // the train type that is scrapped, "" = none
	Large int    // large stations, the only allowance a leased train has
	Limit int    // trains per company from this phase on
	ORs   int    // operating rounds between stock rounds from this phase on
}

// Trains1860 lists the trains in the order they are sold.
var Trains1860 = []Train1860{
	{"2+1", 250, 5, "2", "", 2, 4, 1},
	{"3+2", 300, 4, "3", "", 3, 4, 2},
	{"4+2", 350, 3, "4", "2+1", 4, 3, 2},
	{"5+3", 400, 2, "5", "", 5, 3, 3},
	{"6+3", 500, 2, "6", "3+2", 6, 2, 3},
	{"7+4", 600, 1, "7", "4+2", 7, 2, 3},
	{"8+4", 700, 1, "8", "5+3", 8, 2, 3},
	{"9+5", 800, 0, "9", "", 9, 2, 3},
}

// TrainInfo1860 resolves a typed train ("3+2", "3") to its type.
func TrainInfo1860(token string) (Train1860, bool) {
	for _, train := range Trains1860 {
		if token == train.Name || token+"+" == train.Name[:2] {
			return train, true
		}
	}
	return Train1860{}, false
}

// phaseTrain1860 returns the train type that opened a phase.
func phaseTrain1860(phase string) Train1860 {
	for _, train := range Trains1860 {
		if train.Phase == phase {
			return train
		}
	}
	return Trains1860[0]
}

// Names of the game options.
const (
	Option1860FullValue     = "fullvalue"     // unoperated companies' shares sell at the full price
	Option1860AnyOrder      = "anyorder"      // no layers
	Option1860TwoSevens     = "two7"          // two 7+4 trains
	Option1860NoTrainLimit  = "notrainlimit"  // any number of trains
	Option1860OriginalLease = "originallease" // a leased train earns half its revenue
	Option1860SimpleLease   = "simplelease"   // a leased train earns the most it can
)

// Is1860 reports whether the game runs the 1860 engine.
func (s *State) Is1860() bool { return s.Rules().Island.Enabled }

// Phase1860 returns the train type whose first sale opened the current phase.
func (s *State) Phase1860() Train1860 { return phaseTrain1860(s.Phase) }

// PhaseAtLeast1860 reports whether the phase has been reached.
func (s *State) PhaseAtLeast1860(phase string) bool { return s.Phase >= phase }

// NextNewTrain1860 returns the train type on top of the bank's stock of new trains.
func (s *State) NextNewTrain1860() Train1860 {
	for _, train := range Trains1860 {
		count := train.Count
		if train.Name == "7+4" && s.Options[Option1860TwoSevens] {
			count = 2
		}
		if count == 0 || s.TrainsSold[train.Name] < count {
			return train
		}
	}
	return Trains1860[len(Trains1860)-1]
}

// SmallestBankTrain1860 returns the smallest train the bank has for sale, new or
// returned: the one an insolvent company leases and the cheapest one to buy.
func (s *State) SmallestBankTrain1860() Train1860 {
	smallest := s.NextNewTrain1860()
	for _, name := range s.BankTrains {
		if train, ok := TrainInfo1860(name); ok && train.Large < smallest.Large {
			smallest = train
		}
	}
	return smallest
}

// Leasing1860 reports whether a company runs a leased train: it has none of its
// own and is insolvent, or in receivership, where that needs no declaration.
func (s *State) Leasing1860(comp *entity.Company) bool {
	return len(comp.Trains) == 0 && (comp.Insolvent || comp.Receivership)
}

// TrainLimit1860 is the most trains a company may own (0 = no limit).
func (s *State) TrainLimit1860() int {
	if s.Options[Option1860NoTrainLimit] {
		return 0
	}
	return s.Phase1860().Limit
}

// certLimitLifted reports whether the certificate limit is gone for good: from
// the first 8+4 train in 1860, and once the LNER has formed in 1862.
func (s *State) certLimitLifted() bool {
	return s.LNERFormed || s.Is1860() && s.PhaseAtLeast1860("8")
}

// TracksClosed1860 reports whether the stock round after the first 9+5 train
// has started: no more track or bases, and halts no longer count.
func (s *State) TracksClosed1860() bool {
	return s.SouthernRound > 0 && s.RoundNumber > s.SouthernRound
}

// SalePrice1860 is what a player gets for one share: the market price, or half
// of it (rounded down for each share) while the company has no train.
func (s *State) SalePrice1860(company string) int {
	comp := s.Companies[company]
	if comp == nil {
		return 0
	}
	if len(comp.Trains) > 0 || s.Options[Option1860FullValue] && !comp.Operated {
		return comp.Value
	}
	return comp.Value / 2
}

// ReservedShares1860 is the number of unsold shares kept for the owner of a
// private company: one while that private is open.
func (s *State) ReservedShares1860(company string) int {
	for _, private := range s.Privates {
		if private.ExchangeFor == company && !private.Closed {
			return 1
		}
	}
	return 0
}

// remove1860Train takes one train of a type out of a list.
func remove1860Train(trains []string, name string) []string {
	if i := slices.Index(trains, name); i >= 0 {
		return slices.Delete(slices.Clone(trains), i, i+1)
	}
	return trains
}

// RemoveTrain1860 takes one train of a type from a company.
func (s *State) RemoveTrain1860(company, name string) {
	comp := s.Companies[company]
	comp.Trains = remove1860Train(comp.Trains, name)
	comp.Trainless = len(comp.Trains) == 0
}

// TakeBankTrain1860 takes a returned train from the bank.
func (s *State) TakeBankTrain1860(name string) { s.BankTrains = remove1860Train(s.BankTrains, name) }
