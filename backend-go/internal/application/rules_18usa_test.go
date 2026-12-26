package application_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// Rule regressions for 18USA; section numbers refer to the 18USA rulebook.

func newUSA(t *testing.T, players ...string) *testutil.Context {
	t.Helper()
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	for _, name := range players {
		tc.Execute("player " + name + " 2000")
	}
	return tc
}

func reject(t *testing.T, tc *testutil.Context, command, why string) {
	t.Helper()
	res := tc.Service().Execute(mustParse(t, command))
	if res.Success {
		t.Errorf("%q must be rejected", command)
	} else if !strings.Contains(res.Message, why) {
		t.Errorf("%q rejected with %q, want a message about %q", command, res.Message, why)
	}
}

// checkShares asserts that every company's share records equal its size plus
// its open shorts.
func checkShares(t *testing.T, tc *testutil.Context) {
	t.Helper()
	s := tc.State()
	for name, comp := range s.Companies {
		if comp.Status == game.CompanyStatusLiquidated {
			continue
		}
		if got, want := s.GetTotalSharesHeld(name), comp.ShareSize+s.GetShortCount(name); got != want {
			t.Errorf("%s has %d share records, want %d (size %d + shorts)", name, got, want, comp.ShareSize)
		}
	}
}

// openUP leaves UP (5 shares, $100) operated and in SR 2 with A holding 3.
func openUP(t *testing.T, tc *testutil.Context) {
	t.Helper()
	tc.Execute("UP par 100 5 A")
	tc.Execute("A buys 3 UP from UP")
	tc.Execute("next OR")
	tc.Execute("UP revenue 60 dividend") // 50%+ → one step right
	tc.Execute("next SR")
	tc.Execute("UP value 100")
}

func TestCrossOwnerMergerKeepsFiveShares(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("UP par 100 2 A")
	tc.Execute("A buys 2 UP from UP")
	tc.Execute("SP par 100 2 B")
	tc.Execute("B buys 2 SP from SP")
	tc.Execute("next MA")
	tc.Execute("merge SP + UP")
	tc.Assert().PlayerShares("A", "UP", 2).PlayerShares("B", "UP", 1).
		PlayerShares("UP", "UP", 2).President("UP", "A").PlayerCash("A", 1600)
	checkShares(t, tc)
	reject(t, tc, "UP convert", "already converted or merged")
}

func TestMergeNetsLongAgainstShort(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	openUP(t, tc)
	tc.Execute("SP par 100 5 B")
	tc.Execute("B buys 2 SP from SP")
	tc.Execute("C buys 1 SP from SP")
	tc.Execute("C short 1 UP")
	tc.Execute("next MA")
	tc.Execute("merge SP + UP")
	tc.Assert().PlayerShares("C", "UP", 0).PlayerShorts("C", "UP", 0)
	checkShares(t, tc)
}

func TestSeatsAndORNumbersSurviveMARounds(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("UP par 100 2 C")
	tc.Execute("C buys 2 UP from UP")
	tc.Execute("next OR")
	tc.Execute("next MA")
	res := tc.Service().Execute(mustParse(t, "next OR"))
	if res.Message != "Next OR 1.2" {
		t.Errorf("OR after MA: got %q, want OR 1.2", res.Message)
	}
	tc.Execute("next MA")
	tc.Execute("next SR")
	tc.Execute("next MA")
	res = tc.Service().Execute(mustParse(t, "next OR"))
	if res.Message != "Next OR 2.1" {
		t.Errorf("first OR after SR→MA: got %q, want OR 2.1", res.Message)
	}
	tc.Assert().TurnOrder("A", "B", "C")
}

// TestShortFormedThisStockRoundRule pins §11.2: a 5- or 10-share company
// formed in the current stock round cannot be shorted, while one formed in an
// earlier stock round is shortable even if it has never operated.
func TestShortFormedThisStockRoundRule(t *testing.T) {
	for _, size := range []int{5, 10} {
		t.Run(fmt.Sprintf("%d-share", size), func(t *testing.T) {
			tc := newUSA(t, "A", "B", "C")
			tc.Execute(fmt.Sprintf("UP par 100 %d A", size))

			reject(t, tc, "C short 1 UP", "formed this stock round")

			tc.Execute("next SR")
			if tc.State().Companies["UP"].Operated {
				t.Fatal("setup: UP must not have operated yet")
			}
			tc.Execute("C short 1 UP")
			tc.Assert().PlayerShorts("C", "UP", 1)
		})
	}
}

func TestShortsPayTheBank(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	openUP(t, tc)
	tc.Execute("C short 1 UP")
	company, short := tc.State().Companies["UP"].Cash, tc.State().Players["C"].Cash
	tc.Execute("UP revenue 100 dividend")
	// 2 treasury shares × $20; C's $20 goes to the bank.
	tc.Assert().CompanyCash("UP", company+40).PlayerCash("C", short-20)
}

func TestHalfDividendPaysTreasuryShares(t *testing.T) {
	tc := newUSA(t, "A", "B")
	tc.Execute("UP par 100 5 A")
	tc.Execute("A buys 2 UP from UP") // $200 - $50 token
	tc.Execute("UP revenue 100 half") // $50 kept + 3 × $10
	tc.Assert().CompanyCash("UP", 230).PlayerCash("A", 1820)
}

func TestDividendCashCrisis(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	openUP(t, tc)
	tc.Execute("C short 1 UP")
	tc.State().Players["C"].Cash = 5
	tc.Execute("UP revenue 100 dividend")
	if !tc.State().Players["C"].Bankrupt {
		t.Fatal("a short seller who cannot pay the dividend must go bankrupt")
	}
	if got := tc.State().CertLimit; got != 32 {
		t.Errorf("certificate limit with 2 players left: got %d, want 32", got)
	}
	checkShares(t, tc)
}

func TestShortsSettleWhenCompanyIsSold(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	openUP(t, tc)
	tc.Execute("SP par 200 5 B")
	tc.Execute("B buys 3 SP from SP")
	tc.Execute("C short 1 UP")
	before := tc.State().Players["C"].Cash
	tc.Execute("UP acquire SP 500 friendly")
	tc.Assert().PlayerCash("C", before-100)
}

func TestRejectedFriendlySaleKeepsTreasury(t *testing.T) {
	tc := newUSA(t, "A", "B")
	openUP(t, tc)
	tc.Execute("SP par 50 2 B")
	tc.Execute("B buys 2 SP from SP")
	cash := tc.State().Companies["UP"].Cash
	reject(t, tc, "UP acquire SP 5000 friendly", "cannot afford")
	tc.Assert().CompanyCash("UP", cash)
}

func TestTradingLimits(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("UP par 100 10 A")
	tc.Execute("A buys 5 UP from UP")
	reject(t, tc, "A sells 1 UP", "formed this stock round")
	tc.Execute("next SR")
	tc.Execute("A sells 1 UP")
	reject(t, tc, "A buys 1 UP", "sold UP this stock round")
	reject(t, tc, "A sells 3 UP", "president's certificate")
	reject(t, tc, "B buys 1 UP @-50 from UP", "negative")
	tc.Execute("SP par 100 5 B")
	tc.Execute("B buys 2 SP from SP")
	reject(t, tc, "SP buys 1 UP", "never hold shares of other companies")
	reject(t, tc, "SP buys 1 SP from SP", "open market")
	tc.Execute("SP red")
	reject(t, tc, "C buys 1 SP from SP", "liquidation or acquisition")
	reject(t, tc, "SP loan 1", "in liquidation")
	tc.Execute("next MA")
	reject(t, tc, "SP convert", "liquidation or acquisition")
	reject(t, tc, "C short 1 UP", "M&A round")
}

func TestTransferRespectsOwnershipCap(t *testing.T) {
	tc := newUSA(t, "A", "B")
	tc.Execute("UP par 50 10 A")
	tc.Execute("A buys 6 UP from UP")
	tc.Execute("B buys 2 UP from UP")
	tc.Execute("next MA")
	reject(t, tc, "B transfer 2 UP to A", "cannot hold more than 6")
}

func TestLoanRepaymentRules(t *testing.T) {
	tc := newUSA(t, "A", "B")
	tc.Execute("UP par 200 5 A")
	tc.Execute("A buys 2 UP from UP")
	tc.Execute("UP loan 2")
	tc.Execute("next OR")
	reject(t, tc, "UP repay 1", "interest before repaying")
	tc.Execute("UP interest")
	tc.Execute("UP repay 1")
	tc.Execute("UP loan 1") // taken after the interest step → nothing due this OR
	if tc.ExecuteSilent("UP interest") {
		t.Fatal("a loan taken after the interest step must not owe interest this OR")
	}
	reject(t, tc, "UP repay 1", "took a loan this operating round")
	tc.Execute("next MA")
	tc.Execute("next OR")
	tc.Execute("UP interest")
	tc.Execute("UP repay 1") // a new OR in the same set
}

func TestBankruptPresidencyIsNotInherited(t *testing.T) {
	tc := newUSA(t, "A", "B", "C")
	tc.Execute("UP par 50 5 A")
	tc.Execute("A buys 2 UP from UP")
	tc.Execute("B buys 2 UP from UP")
	tc.Execute("UP loan 5")
	tc.State().Companies["UP"].Cash = 0
	tc.State().Players["A"].Cash = 7
	bob := tc.State().Players["B"].Cash
	tc.Execute("next OR")
	tc.Execute("UP interest") // $25 due
	// A's last $7 lands on the charter (§15); B neither presides nor pays.
	tc.Assert().President("UP", "").CompanyCash("UP", 7).PlayerCash("B", bob)
	tc.Execute("UP liquidate 0")
	tc.Assert().PlayerCash("B", bob).LoansTaken(0)
}

func TestEqualPricesKeepOperatingOrderAtSREnd(t *testing.T) {
	tc := newUSA(t, "A", "B")
	tc.Execute("WP par 127 10 A")
	tc.Execute("A buys 5 WP from WP")
	tc.Execute("DRG par 115 10 B")
	tc.Execute("B buys 5 DRG from DRG")
	tc.Execute("next SR")
	tc.Execute("A sells 2 WP")
	tc.Execute("B sells 1 DRG")
	tc.Execute("next OR") // both land on $105; WP moved first
	if got, want := tc.State().ORQueue, []string{"WP", "DRG"}; !reflect.DeepEqual(got, want) {
		t.Errorf("operating order = %v, want %v", got, want)
	}
}

func TestRejectedCommandsChangeNothing(t *testing.T) {
	tc := newUSA(t, "A", "B")
	reject(t, tc, "next foo", "Unknown round type")
	reject(t, tc, "UP revenue 1OO dividend", "Invalid command")
	reject(t, tc, "A par 100", "already a player")
	tc.Execute("player C 100") // still unlocked
	tc.Execute("UP par 100 5 A")
	tc.Execute("A buys 2 UP from UP")
	reject(t, tc, "UP par 200", "already trading")
	tc.Assert().CompanyValue("UP", 100)
}

func TestStartingStationTokens(t *testing.T) {
	tc := newUSA(t, "A", "B")
	tc.Execute("UP par 100 2 A")
	tc.Execute("A buys 2 UP from UP")
	tc.Execute("SP par 100 5 A")
	tc.Execute("A buys 2 SP from SP")
	tc.Execute("PRR par 100 10 B")
	tc.Execute("B buys 2 PRR from PRR")
	tc.Assert().CompanyCash("UP", 200).CompanyCash("SP", 150).CompanyCash("PRR", 50)
}

func TestUnpaidStationTokens(t *testing.T) {
	open := func(t *testing.T) *testutil.Context {
		tc := newUSA(t, "A", "B")
		tc.Execute("UP par 50 10 A")
		tc.Execute("A buys 2 UP from UP") // $100 is short of $150
		tc.Assert().CompanyCash("UP", 100)
		if due := tc.State().Companies["UP"].TokensDue; due != 150 {
			t.Fatalf("TokensDue = %d, want 150", due)
		}
		return tc
	}
	due := func(tc *testutil.Context) int { return tc.State().Companies["UP"].TokensDue }

	t.Run("a loan pays", func(t *testing.T) {
		tc := open(t)
		tc.Execute("UP loan 1")
		tc.Assert().CompanyCash("UP", 50)
		if due(tc) != 0 {
			t.Error("tokens must be paid at once")
		}
		tc.Execute("undo")
		if tc.Service().GetState().Companies["UP"].TokensDue != 150 {
			t.Error("undo must bring the debt back")
		}
	})
	t.Run("a share sale pays", func(t *testing.T) {
		tc := open(t)
		tc.Execute("B buys 1 UP from UP")
		tc.Assert().CompanyCash("UP", 0)
		tc.Execute("next OR")
		tc.Assert().CompanyStatus("UP", "")
	})
	t.Run("unpaid means liquidation", func(t *testing.T) {
		tc := open(t)
		tc.Execute("next OR")
		tc.Assert().CompanyStatus("UP", "RED").CompanyCash("UP", 100)
		if due(tc) != 0 {
			t.Error("liquidation must clear the debt")
		}
		tc.Execute("UP liquidate 0")
		tc.Execute("next SR")
		tc.Execute("UP par 100 5 A")
		tc.Execute("A buys 2 UP from UP")
		tc.Assert().CompanyCash("UP", 150).CompanyStatus("UP", "")
	})
}

func TestSizeChangesPayForTokens(t *testing.T) {
	tc := newUSA(t, "A", "B")
	tc.Execute("UP par 100 2 A")
	tc.Execute("A buys 2 UP from UP")
	tc.Execute("SP par 100 5 B")
	tc.Execute("SP float 0 10") // resized before the certificate is bought
	tc.Execute("B buys 2 SP from SP")
	tc.Assert().CompanyCash("SP", 50)
	reject(t, tc, "UP split 5", "UP convert")

	tc.Execute("next MA")
	tc.Execute("UP convert") // 2→5: $50
	tc.Assert().CompanyCash("UP", 150)
	tc.Execute("next OR")
	tc.Execute("next MA")
	tc.Execute("UP convert") // 5→10: $100
	tc.Assert().CompanyCash("UP", 50).CompanyShareSize("UP", 10)
}

func TestMergerBuysNoTokens(t *testing.T) {
	tc := newUSA(t, "A", "B")
	tc.Execute("UP par 100 2 A")
	tc.Execute("A buys 2 UP from UP")
	tc.Execute("SP par 100 2 A")
	tc.Execute("A buys 2 SP from SP")
	tc.Execute("next MA")
	tc.Execute("merge SP UP")
	tc.Assert().CompanyCash("UP", 400).CompanyShareSize("UP", 5)
	if got := tc.State().Takeovers; !reflect.DeepEqual(got, []game.Takeover{{Company: "SP", By: "UP"}}) {
		t.Errorf("takeovers %v", got)
	}
	tc.Execute("undo")
	if got := tc.Service().GetState().Takeovers; len(got) != 0 {
		t.Errorf("undo must remove the takeover, got %v", got)
	}
}
