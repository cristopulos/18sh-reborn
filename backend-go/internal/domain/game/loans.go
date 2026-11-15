// internal/domain/game/loans.go
package game

// 18USA loans and company status (Phase E4, scan U9).
//
// Source: 18usa-constants.md — loans are $100 each; the shared pool is 70
// (<5 players) or 76 (5+ players); taking a loan moves the price 2 left and
// repaying moves it 2 right; interest is charged in $5 steps as the pool is
// drawn down.

const (
	// LoanValue is the face value of one loan.
	LoanValue = 100

	// LoanPoolSmall / LoanPoolLarge are the shared loan pool sizes.
	LoanPoolSmall = 70
	LoanPoolLarge = 76
)

// Company status markers (E5).
const (
	CompanyStatusRed        = "RED"
	CompanyStatusLiquidated = "LIQUIDATED"
)

// LoanPoolSize returns the shared loan pool for the current roster.
func (s *State) LoanPoolSize() int {
	if s.PlayerCountForLimit() >= 5 {
		return LoanPoolLarge
	}
	return LoanPoolSmall
}

// LoanInterestRate returns the per-loan interest rate for the given number of
// loans taken from the pool.
//
// The rate starts at $5 and rises by $5 per bracket:
//   - fewer than 5 players: brackets of 5 loans (70 = 14 × 5),
//   - 5+ players: a first bracket of 4 loans, then brackets of 6
//     (76 = 4 + 12 × 6).
func LoanInterestRate(loansTaken, playerCount int) int {
	if loansTaken <= 0 {
		return 0
	}
	if playerCount >= 5 {
		if loansTaken <= 4 {
			return 5
		}
		bracket := 1 + (loansTaken-4+5)/6 // ceil((n-4)/6)
		return bracket * 5
	}
	bracket := (loansTaken + 4) / 5 // ceil(n/5)
	return bracket * 5
}

// MaxLoansFor returns the per-company loan cap: one per share (2/5/10), plus
// one when the company owns private P15 (Western Land Grant).
//
// Tracker note: privates are player-owned in this app (the auction assigns
// them to players), so the P15 bonus effectively never triggers; it is still
// evaluated in case an imported save assigns P15 to a corporation.
func (s *State) MaxLoansFor(company string) int {
	comp := s.Companies[company]
	if comp == nil {
		return 0
	}
	maxLoans := comp.ShareSize
	if s.Auction != nil && s.Rules().LoanPrivateID != "" {
		if bonus := s.Auction.GetCompany(s.Rules().LoanPrivateID); bonus != nil && bonus.Owner == company {
			maxLoans++
		}
	}
	return maxLoans
}
