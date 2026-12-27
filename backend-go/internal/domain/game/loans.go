// internal/domain/game/loans.go
package game

// 18USA loans and company status (Phase E, scan U9).
//
// Source: 18usa-constants.md + tobymao/18xx g_18_usa/game.rb (loans_per_increment,
// max_loan overrides) and g_1817/game.rb#init_loans — loans are $100 each; the
// shared pool is 70 loans for EVERY player count (2–4p: 14 brackets × 5; 5+p:
// first bracket 4 then 11 × 6); taking a loan moves the price 2 left and
// repaying moves it 2 right; interest is charged in $5 steps as the pool is
// drawn down, at the rate frozen when the operating round began.

const (
	// LoanValue is the face value of one loan.
	LoanValue = 100

	// LoanPoolSize is the shared loan pool: 70 for every player count
	// (verified against g_18_usa/game.rb — the EXTENDED_MAX_LOAN/EXTENDED_
	// LOANS_PER_INCREMENT constants suggesting 76 are defined but unused).
	LoanPoolSize = 70
)

// Company status markers (E5).
const (
	CompanyStatusRed        = "RED"
	CompanyStatusLiquidated = "LIQUIDATED"
	// 1860: a bankrupt company waits for a new director, a nationalised one no
	// longer operates and keeps its price.
	CompanyStatusBankrupt     = "BANKRUPT"
	CompanyStatusNationalised = "NATIONALISED"
)

// LoanPoolSize returns the shared loan pool: 70 loans for every player count.
func (s *State) LoanPoolSize() int {
	return LoanPoolSize
}

// LoanInterestRate returns the per-loan interest rate for the given number of
// loans taken from the pool.
//
// The rate is the bracket threshold reached as the pool is drawn down
// (g_1817/game.rb#future_interest_rate): $5 per bracket, brackets of 5 loans
// for 2–4 players and a first bracket of 4 then brackets of 6 for 5+ players.
// The pool size self-caps the rate ($70 / $60 at the last bracket).
func LoanInterestRate(loansTaken, playerCount int) int {
	// The rate floors at min_loan ($5) even with no loans taken
	// (g_1817#future_interest_rate: [[min_loan, interest].max, max_loan].min).
	if loansTaken <= 0 {
		return 5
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

// LoanBrackets returns the cumulative loan counts at each rate step: 14 × 5
// for 2–4 players ([5,10,…,70]) and 4 + 11 × 6 for 5+ players
// ([4,10,16,…,70]). The last entry is always the full pool (70).
func LoanBrackets(playerCount int) []int {
	step, first := 5, 5
	if playerCount >= 5 {
		step, first = 6, 4
	}
	brackets := make([]int, 0, (LoanPoolSize-first)/step+1)
	for n := first; n <= LoanPoolSize; n += step {
		brackets = append(brackets, n)
	}
	return brackets
}

// RefreshLoanState re-derives the broadcast loan block from LoansTaken and the
// effective player count, and mirrors the current rate onto the legacy
// InterestRate field so the two can never disagree. It must run after every
// change to LoansTaken or PlayerCount.
//
// The rate written here is the live bracket rate. During an operating round the
// charged rate is the one frozen in ORInterestRate instead — see
// FreezeORInterestRate and FrozenInterestRate.
func (s *State) RefreshLoanState() {
	playerCount := s.PlayerCountForLimit()

	loans := s.LoansTaken
	if loans < 0 {
		loans = 0
	}
	if loans > LoanPoolSize {
		loans = LoanPoolSize
	}

	brackets := LoanBrackets(playerCount)
	rate := LoanInterestRate(loans, playerCount)

	// NextRate/LoansToNextRate describe the bracket the pool is currently in:
	// how many loans remain before the rate steps up, and what that step is.
	// At the cap there is no next bracket, so both collapse onto the cap rate.
	nextRate := rate
	loansToNext := 0
	if loans < LoanPoolSize {
		for _, boundary := range brackets {
			if loans <= boundary {
				loansToNext = boundary - loans
				if boundary >= LoanPoolSize {
					nextRate = LoanInterestRate(LoanPoolSize, playerCount)
				} else {
					nextRate = LoanInterestRate(boundary+1, playerCount)
				}
				break
			}
		}
	}

	s.LoanState = LoanState{
		PoolSize:        LoanPoolSize,
		Rate:            rate,
		NextRate:        nextRate,
		LoansToNextRate: loansToNext,
		Brackets:        brackets,
	}
	s.InterestRate = rate
}

// FreezeORInterestRate captures the live bracket rate as the rate for the
// operating round that is starting, and returns it. The freeze mirrors 18xx's
// `@interest_fixed = interest_rate` in `operating_round` (g_1817/game.rb:342-344,
// also in g_18_usa): the rate does not move again until the stock round clears
// it, even when loans drawn during the OR push the pool into a higher bracket.
func (s *State) FreezeORInterestRate() int {
	s.ORInterestRate = LoanInterestRate(s.LoansTaken, s.PlayerCountForLimit())
	return s.ORInterestRate
}

// ClearORInterestRate drops the frozen OR rate; the next operating round
// freezes a fresh one from the then-current bracket.
func (s *State) ClearORInterestRate() {
	s.ORInterestRate = 0
}

// FrozenInterestRate returns the per-loan interest rate in force for the
// current operating round: the rate frozen at OR start when one is set,
// otherwise the live bracket rate (pre-OR commands — stock round, first setup —
// and legacy saves loaded mid-round).
//
// Interest math must call this rather than reading InterestRate/LoanState.Rate,
// which are re-derived from LoansTaken after every draw and so do not represent
// what an in-progress OR charges.
func (s *State) FrozenInterestRate() int {
	if s.ORInterestRate > 0 {
		return s.ORInterestRate
	}
	return LoanInterestRate(s.LoansTaken, s.PlayerCountForLimit())
}

// MaxLoansFor returns the per-company loan cap: one per share (2/5/10), plus
// one when the company owns private P15 (Western Land Grant).
//
// Tracker note: privates are player-owned in this app (the manual `buy`
// command assigns them to players), so the P15 bonus effectively never
// triggers; it is still evaluated in case an imported save assigns P15 to a
// corporation.
func (s *State) MaxLoansFor(company string) int {
	comp := s.Companies[company]
	if comp == nil {
		return 0
	}
	maxLoans := comp.ShareSize
	if s.Rules().LoanPrivateID != "" {
		if bonus := s.GetPrivate(s.Rules().LoanPrivateID); bonus != nil && bonus.Owner == company {
			maxLoans++
		}
	}
	return maxLoans
}
