package application_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"18sh-backend/internal/testutil"
)

// Cases from the second rules review of 1849 (rules version 6) and 1862.

// typeAll types commands that must all be accepted.
func typeAll(t *testing.T, tc *testutil.Context, commands ...string) {
	t.Helper()
	for _, command := range commands {
		mustSucceed(t, tc, command)
	}
}

// refuseUnchanged types a command that must be refused and change nothing.
func refuseUnchanged(t *testing.T, tc *testutil.Context, command, want string) {
	t.Helper()
	before := tableJSON(tc.State())
	mustRefuse(t, tc, command, want)
	if after := tableJSON(tc.State()); after != before {
		t.Errorf("%q was refused but changed the game: %s", command, firstDifference(before, after))
	}
}

// table1849 seats players A, B, C ... with the given money.
func table1849(t *testing.T, cash ...int) *testutil.Context {
	t.Helper()
	tc := testutil.NewContext(t)
	tc.Execute("variant 1849")
	for i, money := range cash {
		tc.Execute(fmt.Sprintf("player %c %d", 'A'+i, money))
	}
	return tc
}

func certsOf(t *testing.T, tc *testutil.Context, player string, want int) {
	t.Helper()
	if got := tc.State().GetCertCount(player); got != want {
		t.Errorf("%s holds %d certificates, want %d", player, got, want)
	}
}

// 9.1: the limit counts certificates, not shares. The last certificate is two
// shares and one certificate.
func Test1849LastCertificateIsOneCertificate(t *testing.T) {
	atEight := func(t *testing.T) *testutil.Context {
		tc := table1849(t, 1000, 1000, 1000, 1000, 1600)
		typeAll(t, tc, "AFG par 68 A", "ATA par 68 B", "CTL par 68 C", "IFT par 68 D",
			"B buys 2 AFG from AFG", "C buys 2 AFG from AFG", "D buys 2 AFG from AFG",
			"E buys 3 ATA from ATA", "E buys 3 CTL from CTL", "E buys 2 IFT from IFT",
			"RCS par 68 E", "E buys 1 RCS from RCS")
		certsOf(t, tc, "E", 8)
		return tc
	}
	t.Run("eight and the last certificate", func(t *testing.T) {
		tc := atEight(t)
		mustSucceed(t, tc, "E buys 2 AFG from AFG")
		certsOf(t, tc, "E", 9)
		if got := tc.State().Companies["AFG"].LastCert; got != "E" {
			t.Errorf("the last AFG certificate is with %q, want E", got)
		}
	})
	t.Run("eight and two single certificates", func(t *testing.T) {
		refuseUnchanged(t, atEight(t), "E buys 2 RCS from RCS", "limit 9")
	})
	t.Run("nine and the last certificate", func(t *testing.T) {
		tc := atEight(t)
		mustSucceed(t, tc, "E buys 1 RCS from RCS")
		certsOf(t, tc, "E", 9)
		refuseUnchanged(t, tc, "E buys 2 AFG from AFG", "limit 9")
	})
	// A third IFT share makes E president: the exchange of two single
	// certificates would bring E back to nine, but at nine E may not buy.
	t.Run("nine and a presidency", func(t *testing.T) {
		tc := atEight(t)
		mustSucceed(t, tc, "E buys 1 RCS from RCS")
		refuseUnchanged(t, tc, "E buys 1 IFT from IFT", "limit 9")
	})
	// At eight the same purchase is fine, and leaves E at eight again.
	t.Run("eight and a presidency", func(t *testing.T) {
		tc := atEight(t)
		mustSucceed(t, tc, "E buys 1 IFT from IFT")
		certsOf(t, tc, "E", 8)
	})
}

// 9.2: no sale before the company has completed an operating round.
func Test1849NoSaleBeforeTheFirstTurnEnds(t *testing.T) {
	start := func(t *testing.T) *testutil.Context {
		tc := table1849(t, 1000, 1000, 1000)
		typeAll(t, tc, "AFG par 68 A", "B buys 2 AFG from AFG", "ATA par 100 A", "next OR",
			"ATA revenue 0 keep", "ATA done", "AFG revenue 0 keep")
		return tc
	}
	t.Run("refused until done", func(t *testing.T) {
		tc := start(t)
		refuseUnchanged(t, tc, "B sells 1 AFG", "operat")
		typeAll(t, tc, "AFG done", "B sells 1 AFG")
	})
	// The round also ends when the table skips `done`.
	t.Run("the round ended without done", func(t *testing.T) {
		tc := start(t)
		typeAll(t, tc, "next SR", "B sells 1 AFG")
	})
}

// 11: the private companies of a closed company leave the game.
func Test1849ClosedCompanyTakesItsPrivatesAlong(t *testing.T) {
	for _, closing := range []string{"close AFG", "bankrupt AFG"} {
		t.Run(closing, func(t *testing.T) {
			tc := table1849(t, 1000, 1000, 1000)
			typeAll(t, tc, "A buy SCE", "AFG par 100 A", "phase 6H", "next OR", "AFG buy SCE 40", closing)
			sce := tc.State().GetPrivate("SCE")
			if sce == nil || !sce.Closed {
				t.Fatalf("SCE should be closed: %+v", sce)
			}
			typeAll(t, tc, "next SR", "AFG par 100 B")
			if got := tc.State().Companies["AFG"].Income; got != 0 {
				t.Errorf("the new AFG has an income of %d, want 0", got)
			}
			if owner := tc.State().GetPrivate("SCE").Owner; owner == "AFG" {
				t.Errorf("the new AFG owns the SCE")
			}
			cash := tc.State().Companies["AFG"].Cash
			mustSucceed(t, tc, "next OR")
			if got := tc.State().Companies["AFG"].Cash; got != cash {
				t.Errorf("the new AFG received %d from a private that left the game", got-cash)
			}
			refuseUnchanged(t, tc, "buy SCE B", "")
		})
	}
	// The private of a player stays.
	tc := table1849(t, 1000, 1000, 1000)
	typeAll(t, tc, "A buy SCE", "AFG par 100 A", "close AFG")
	if tc.State().GetPrivate("SCE").Closed {
		t.Errorf("SCE belongs to A and should stay open")
	}
}

// 2.2: with five corporations the one with place card 6 is removed.
func Test1849FiveCompaniesWhateverTheOrderOfSetup(t *testing.T) {
	five, all := []string{"AFG", "ATA", "CTL", "IFT", "RCS"}, []string{"AFG", "ATA", "CTL", "IFT", "RCS", "SFA"}
	const order = "corporder AFG ATA CTL IFT RCS SFA"
	players := []string{"player A 2000", "player B 2000", "player C 2000", "player D 2000", "player E 2000"}
	cases := []struct {
		name  string
		setup []string
		want  []string
	}{
		{"option after the order", append(slices.Clone(players[:4]), order, "option fivecorps on"), five},
		{"order after the option", append(slices.Clone(players[:4]), "option fivecorps on", order), five},
		{"order and option before the players", append([]string{order, "option fivecorps on"}, players[:4]...), five},
		{"order before three players", append([]string{order}, players[:3]...), five},
		{"order before four players", append([]string{order}, players[:4]...), all},
		{"order after three of four players", append(append(slices.Clone(players[:3]), order), players[3]), all},
		{"option taken back", append(slices.Clone(players[:4]), order, "option fivecorps on", "option fivecorps off"), all},
		{"five players use six", append([]string{order, "option fivecorps on"}, players...), all},
		{"one of four leaves before the start", append(slices.Clone(players[:4]), order, "remove D"), five},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tc := testutil.NewContext(t)
			tc.Execute("variant 1849")
			typeAll(t, tc, c.setup...)
			if got := tc.State().StartOrder; !slices.Equal(got, c.want) {
				t.Fatalf("order %v, want %v", got, c.want)
			}
			for i, company := range five {
				mustSucceed(t, tc, fmt.Sprintf("%s par 68 %c", company, 'A'+i%3))
			}
			if len(c.want) == 5 {
				refuseUnchanged(t, tc, "SFA par 68 A", "order")
			} else {
				mustSucceed(t, tc, "SFA par 68 A")
			}
		})
	}
	// A company that closes goes to the end; nobody else is dropped for it.
	tc := table1849(t, 1000, 1000, 1000, 1000)
	typeAll(t, tc, order, "AFG par 68 A", "close AFG")
	refuseUnchanged(t, tc, "option fivecorps on", "before the first par")
	refuseUnchanged(t, tc, order, "before the first par")
	if got := tc.State().StartOrder; !slices.Equal(got, []string{"ATA", "CTL", "IFT", "RCS", "SFA", "AFG"}) {
		t.Errorf("order after closing the AFG: %v", got)
	}
}

// 8.1: the RSA brings one president's certificate. When that company closes
// the RSA stays open but brings no second one.
func Test1849RSAFundsOneCompany(t *testing.T) {
	start := func(t *testing.T) *testutil.Context {
		tc := table1849(t, 1000, 1000, 1000)
		typeAll(t, tc, "A buy RSA", "AFG par 68 A", "next OR", "AFG done", "close AFG", "next SR")
		if tc.State().GetPrivate("RSA").Closed {
			t.Fatalf("the RSA stays open until phase 12")
		}
		return tc
	}
	for _, player := range []string{"A", "B"} {
		t.Run(player, func(t *testing.T) {
			tc := start(t)
			cash := tc.State().Players[player].Cash
			mustSucceed(t, tc, "ATA par 68 "+player)
			if got := tc.State().Players[player].Cash; got != cash-136 {
				t.Errorf("%s paid %d for the president's certificate, want 136", player, cash-got)
			}
		})
	}
}

// 10.7: a sale during an operating round may not change the presidency of the
// company that is operating.
func Test1849SaleKeepsThePresidentOfTheOperatingCompany(t *testing.T) {
	tc := table1849(t, 1000, 1000, 1000)
	typeAll(t, tc, "AFG par 68 A", "A buys 1 AFG from AFG", "B buys 2 AFG from AFG",
		"ATA par 100 A", "A buys 1 ATA from ATA", "B buys 2 ATA from ATA",
		"next OR", "ATA done", "AFG done", "next OR")
	if got := tc.State().ActiveCompany; got != "ATA" {
		t.Fatalf("%s operates first, want ATA", got)
	}
	refuseUnchanged(t, tc, "A sells 2 ATA", "presiden")
	// One share less leaves both with two: A stays president.
	mustSucceed(t, tc, "A sells 1 ATA")
	// Another company may change hands.
	mustSucceed(t, tc, "A sells 2 AFG")
	if got := tc.State().Companies["AFG"].President; got != "B" {
		t.Errorf("AFG is run by %q, want B", got)
	}
	// In the stock round there is no operating company.
	typeAll(t, tc, "next SR", "A sells 2 ATA")
	if got := tc.State().Companies["ATA"].President; got != "B" {
		t.Errorf("ATA is run by %q, want B", got)
	}
}

// 14.2: a bond is issued and repaid in the company's own operating turn.
func Test1849BondsOnlyInTheOwnTurn(t *testing.T) {
	tc := table1849(t, 1000, 1000, 1000)
	typeAll(t, tc, "option bonds on", "AFG par 68 A", "ATA par 100 B", "phase 8H")
	refuseUnchanged(t, tc, "ATA loan 1", "operating turn")
	mustSucceed(t, tc, "next OR")
	refuseUnchanged(t, tc, "AFG loan 1", "operating turn")
	typeAll(t, tc, "ATA loan 1", "ATA done")
	refuseUnchanged(t, tc, "ATA repay 1", "operating turn")
	typeAll(t, tc, "AFG done", "ATA cash +500")
	refuseUnchanged(t, tc, "ATA repay 1", "operating turn")
	mustSucceed(t, tc, "next SR")
	refuseUnchanged(t, tc, "ATA repay 1", "operating turn")
	typeAll(t, tc, "next OR", "ATA repay 1", "ATA done")
	refuseUnchanged(t, tc, "ATA loan 1", "operating turn")
}

// 13: the game ends when only one player is left in it.
func Test1849EndsWithOnePlayerLeft(t *testing.T) {
	start := func(t *testing.T) *testutil.Context {
		tc := table1849(t, 1000, 1000, 1000)
		typeAll(t, tc, "ATA par 68 B", "CTL par 68 C", "next OR", "bankrupt ATA", "bankrupt CTL")
		if tc.State().GameOver {
			t.Fatalf("B and C may still take the loan of L.500")
		}
		return tc
	}
	for _, round := range []string{"next OR", "next SR"} {
		t.Run(round, func(t *testing.T) {
			tc := start(t)
			res := mustSucceed(t, tc, round)
			if !tc.State().GameOver || !strings.Contains(res.Message, "one player") {
				t.Errorf("want game over with one player left, got %q", res.Message)
			}
			if got := tc.State().FinalScores["A"]; got != 1000 {
				t.Errorf("A scores %d, want 1000", got)
			}
		})
		t.Run(round+" after a rescue", func(t *testing.T) {
			tc := start(t)
			typeAll(t, tc, "C rescue", round)
			if tc.State().GameOver {
				t.Errorf("A and C are both in the game")
			}
		})
	}
	t.Run("players removed", func(t *testing.T) {
		tc := table1849(t, 1000, 1000, 1000)
		typeAll(t, tc, "ATA par 68 A", "remove B", "remove C", "next OR")
		if !tc.State().GameOver {
			t.Errorf("only A is left")
		}
	})
}

// 13: the bank is broken by payments, not by a typing error that is corrected.
func Test1849BankBrokenByMistake(t *testing.T) {
	start := func(t *testing.T) *testutil.Context {
		tc := table1849(t, 1000, 1000, 1000)
		typeAll(t, tc, "AFG par 68 A")
		return tc
	}
	goesOn := func(t *testing.T, tc *testutil.Context, want bool) {
		t.Helper()
		typeAll(t, tc, "next OR", "AFG done", "next SR")
		if over := tc.State().GameOver; over == want {
			t.Errorf("game over: %v, want %v", over, !want)
		}
	}
	t.Run("cash corrected", func(t *testing.T) {
		tc := start(t)
		typeAll(t, tc, "A cash +10000", "A cash -10000")
		goesOn(t, tc, true)
	})
	t.Run("cash corrected in the operating round", func(t *testing.T) {
		tc := start(t)
		typeAll(t, tc, "next OR", "A cash +10000", "AFG revenue 100 keep", "A cash -10000", "AFG done", "next SR")
		if tc.State().GameOver {
			t.Errorf("the bank was never broken")
		}
	})
	t.Run("cash not corrected", func(t *testing.T) {
		tc := start(t)
		mustSucceed(t, tc, "A cash +10000")
		goesOn(t, tc, false)
	})
	t.Run("cash corrected too late", func(t *testing.T) {
		tc := start(t)
		typeAll(t, tc, "A cash +10000", "next OR", "A cash -10000", "AFG done", "next SR")
		if !tc.State().GameOver {
			t.Errorf("the round in which the bank broke is over")
		}
	})
	t.Run("bank size corrected", func(t *testing.T) {
		tc := start(t)
		typeAll(t, tc, "banksize 776", "banksize 7760")
		goesOn(t, tc, true)
	})
	t.Run("broken by payments", func(t *testing.T) {
		tc := start(t)
		typeAll(t, tc, "next OR", "AFG revenue 6000 keep", "AFG cash -2000", "AFG done", "next SR")
		if !tc.State().GameOver {
			t.Errorf("the bank ran out of money and buying a train does not change that")
		}
	})
}

// 7.5.6: all trains go to the merged company; 7.14: acquisitions work alike.
func Test1862MergedCompanyHasTheTrainsOfBoth(t *testing.T) {
	for _, c := range []struct{ name, merge string }{
		{"merger", "merge IB + NE by MARTIN redeem MARTIN RACHEL CHARLES HELEN"},
		{"acquisition", "merge IB + NE norun by MARTIN redeem MARTIN RACHEL CHARLES HELEN"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tc := setup1862Example2(t)
			if ne, ib := tc.State().Companies["NE"], tc.State().Companies["IB"]; !ne.Trainless || ib.Trainless {
				t.Fatalf("5.2.7: the N&E has no train and the I&B has one")
			}
			mustSucceed(t, tc, c.merge)
			ne := tc.State().Companies["NE"]
			if ne.Trainless || ne.Value != 86 {
				t.Fatalf("the N&E is trainless: %v, at %d; want the train of the I&B and 86", ne.Trainless, ne.Value)
			}
			typeAll(t, tc, "NE value 78", "next SR")
			cash := tc.State().Players["MARTIN"].Cash
			mustSucceed(t, tc, "MARTIN sells 1 NE")
			if got := tc.State().Players["MARTIN"].Cash - cash; got != 78 {
				t.Errorf("Martin received %d, want 78", got)
			}
		})
	}
	t.Run("neither has a train", func(t *testing.T) {
		tc := setup1862Example2(t)
		typeAll(t, tc, "IB trainless", "merge IB + NE by MARTIN")
		if !tc.State().Companies["NE"].Trainless {
			t.Errorf("no company brought a train")
		}
	})
	t.Run("only the absorbed one has none", func(t *testing.T) {
		tc := setup1862Example2(t)
		mustSucceed(t, tc, "merge NE + IB by MARTIN")
		if tc.State().Companies["IB"].Trainless {
			t.Errorf("the I&B still has its train")
		}
	})
}

// 6.5.2: a player on the certificate limit may not buy, even when the exchange
// for the director's certificate would bring the number down again.
func Test1862NoPurchaseAtTheLimit(t *testing.T) {
	start := func(t *testing.T, esr int) *testutil.Context {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1862")
		typeAll(t, tc, "player A 5000", "player B 5000", "player C 5000",
			"ECR par 54 A bid 0", "A buys 2 ECR", "B buys 2 ECR", "next OR", "ECR done", "next SR",
			"A sells 3 ECR", "ENR par 54 B bid 0", "B buys 7 ENR", "ESR par 54 B bid 0",
			fmt.Sprintf("B buys %d ESR", esr))
		certsOf(t, tc, "B", 11+esr)
		return tc
	}
	t.Run("at the limit", func(t *testing.T) {
		refuseUnchanged(t, start(t, 7), "B buys 1 ECR", "limit 18")
	})
	t.Run("one below", func(t *testing.T) {
		tc := start(t, 6)
		mustSucceed(t, tc, "B buys 1 ECR")
		certsOf(t, tc, "B", 16) // 17 + 1 - 2: three shares for the director's certificate
		if got := tc.State().Companies["ECR"].President; got != "B" {
			t.Errorf("ECR is run by %q, want B", got)
		}
	})
}

// Company names are typed the way they are printed, `N&E`, in every place.
func Test1862PrintedNamesInOptions(t *testing.T) {
	for _, choice := range []string{"redeem", "sell"} {
		plain, printed := setup1862Example1(t, 100, 20), setup1862Example1(t, 100, 20)
		cmd := "merge %s + %s sell LINDA redeem RICHARD EMMA"
		tail := " " + choice + " "
		typeAll(t, plain, fmt.Sprintf(cmd, "WSTI", "NE")+tail+"NE")
		typeAll(t, printed, fmt.Sprintf(cmd, "WStI", "N&E")+tail+"N&E")
		if a, b := tableJSON(plain.State()), tableJSON(printed.State()); a != b {
			t.Errorf("%s N&E: %s", choice, firstDifference(a, b))
		}
	}
	tc := setup1862Example1(t, 100, 20)
	refuseUnchanged(t, tc, "merge WSTI + NE sell NE redeem N&E", "twice")
	refuseUnchanged(t, tc, "merge WSTI + NE redeem Q&Z", "unknown holder")
	typeAll(t, tc, "N&E sells 1 N&E @40 flat", "N&E refinance redeem N&E")
}

// 10.1 ends the game when a company reaches the top of the market; a price
// typed by mistake and corrected is not a price that was reached.
func Test1862TopOfTheMarketByMistake(t *testing.T) {
	start := func(t *testing.T) *testutil.Context {
		tc := new1862(t, "A", "B", "C")
		typeAll(t, tc, "ECR par 100 A bid 0", "A buys 2 ECR", "ENR par 100 B bid 0", "B buys 2 ENR", "next OR")
		return tc
	}
	for _, c := range []struct {
		name  string
		typed []string
		over  bool
	}{
		{"corrected", []string{"ECR value 1000", "ECR value 100"}, false},
		{"not corrected", []string{"ECR value 1000"}, true},
		{"another company corrected", []string{"ECR value 1000", "ENR value 90"}, true},
		{"both corrected", []string{"ECR value 1000", "ENR value 1000", "ECR value 90", "ENR value 90"}, false},
		{"reached and sold", []string{"ECR value 900", "ECR revenue 9000 dividend", "A sells 3 ECR", "ENR value 90"}, true},
		{"reached, sold, corrected below top", []string{"ECR value 900", "ECR revenue 9000 dividend", "A sells 3 ECR", "ECR value 700"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			tc := start(t)
			typeAll(t, tc, c.typed...)
			mustSucceed(t, tc, "next SR")
			if got := tc.State().GameOver; got != c.over {
				t.Errorf("game over: %v, want %v", got, c.over)
			}
		})
	}
}
