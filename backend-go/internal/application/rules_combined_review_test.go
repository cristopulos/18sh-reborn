package application_test

import (
	"slices"
	"testing"
)

// 1846 6.88: no sale that changes the presidency of the corporation that is
// operating, or closes it.
func Test1846SaleKeepsOperatingCorporation(t *testing.T) {
	setup := threeRich("GT par 100 10 A", "A buys 2 GT from GT", "B buys 2 GT from GT", "PRR par 90 10 B", "B buys 2 PRR from PRR",
		"next OR", "PRR done", "GT revenue 100 keep")
	refusedUnchanged(t, "1846", append(slices.Clone(setup), "A sells 1 GT")...)
	refusedUnchanged(t, "1846", append(slices.Clone(setup), "GT value 10", "A sells 2 GT")...)
}

func Test1846SaleClosesOperatingCorporation(t *testing.T) {
	setup := threeRich("GT par 100 10 A", "A buys 5 GT from GT", "PRR par 90 10 B", "B buys 3 PRR from PRR", "A buys 3 PRR from PRR", "next OR")
	refusedUnchanged(t, "1846", append(slices.Clone(setup), "PRR done", "GT value 10", "A sells 1 GT")...)
	for _, c := range []struct {
		name string
		cmds []string
	}{
		{"above the last column", []string{"PRR done", "GT value 20", "A sells 1 GT"}},
		{"another corporation closes", []string{"GT value 10", "A sells 1 GT"}}, // PRR operates
		{"another presidency changes", []string{"PRR done", "B sells 3 PRR"}},
		{"stock round", []string{"PRR done", "GT value 10", "next SR", "A sells 1 GT"}},
	} {
		if _, res := playList(t, "1846", append(slices.Clone(setup), c.cmds...)...); !res.Success {
			t.Errorf("%s: refused: %s", c.name, res.Message)
		}
	}
}

func TestNotDoneNamedAtNextRound(t *testing.T) {
	setup := threeRich("PRR par 100 A", "A buys 4 PRR from PRR", "NYC par 90 B", "B buys 4 NYC from NYC",
		"CPR par 82 C", "C buys 4 CPR from CPR", "next OR")
	for _, next := range []string{"next OR", "next SR"} {
		svc, _ := playList(t, "1830", setup...)
		if res := mustPlay(t, svc, next); !hasEffect(res, "Not done, price unchanged: PRR, NYC, CPR") {
			t.Errorf("%s: %q", next, res.Effects)
		}
		price(t, svc, "PRR", 100)
		price(t, svc, "NYC", 90)

		svc, _ = playList(t, "1830", append(slices.Clone(setup), "PRR done")...)
		if res := mustPlay(t, svc, next); !hasEffect(res, "Not done, price unchanged: NYC, CPR") {
			t.Errorf("%s after PRR done: %q", next, res.Effects)
		}
		// A revenue command took the decision: `done` would change nothing.
		svc, _ = playList(t, "1830", append(slices.Clone(setup), "PRR revenue 100 dividend", "NYC done", "CPR done")...)
		if res := mustPlay(t, svc, next); hasEffect(res, "Not done") {
			t.Errorf("%s after everybody: %q", next, res.Effects)
		}
	}
	svc, _ := playList(t, "1830", setup[:len(setup)-1]...)
	if res := mustPlay(t, svc, "next OR"); hasEffect(res, "Not done") {
		t.Errorf("leaving a stock round: %q", res.Effects)
	}
	svc, _ = playList(t, "18USA", fourPlayers("PRR par 100 10 ALICE", "ALICE buys 6 PRR from PRR", "next OR")...)
	if res := mustPlay(t, svc, "next OR"); hasEffect(res, "Not done") {
		t.Errorf("18USA: %q", res.Effects)
	}
}

// 1846 5.43, 1849 9.1, 1862 6.5.2: a player over the certificate limit sells
// first.
func TestSellFirstReminderByVariant(t *testing.T) {
	reminder := func(variant, player, want string, cmds ...string) {
		t.Helper()
		svc, res := playList(t, variant, cmds...)
		if !res.Success {
			t.Fatalf("%s: %s", variant, res.Message)
		}
		s := svc.GetState()
		if want == "" {
			if res := mustPlay(t, svc, player+" pass"); hasEffect(res, "must sell first") {
				t.Errorf("%s: %q", variant, res.Effects)
			}
			return
		}
		s.Players[player].Cash = 0
		if res := mustPlay(t, svc, player+" pass"); !hasEffect(res, want) {
			t.Errorf("%s: %d certificates, limit %d: %q, want %q", variant, s.GetCertCount(player), s.CertLimit, res.Effects, want)
		}
	}

	// 1846, three players and five corporations: 14, and 11 once one closes.
	hold12 := []string{"player A 9000", "player B 2000", "player C 2000", "GT par 100 10 A", "A buys 5 GT from GT",
		"NYC par 100 10 A", "A buys 5 NYC from NYC", "IC par 100 10 A", "A buys 5 IC from IC", "ERIE par 40 10 B", "B buys 2 ERIE from ERIE"}
	reminder("1846", "A", "", hold12...)
	reminder("1846", "A", "A must sell first: 12 certificates, the limit is 11", append(slices.Clone(hold12), "close ERIE")...)

	// 1849, three players: 12. Losing the presidency gives A one more.
	hold := []string{"player A 5000", "player B 5000", "player C 5000", "corporder AFG ATA CTL IFT RCS",
		"AFG par 100 A", "A buys 1 AFG from AFG", "ATA par 100 A", "A buys 4 ATA from ATA", "CTL par 100 A", "A buys 4 CTL from CTL"}
	reminder("1849", "A", "", hold...)
	reminder("1849", "A", "A must sell first: 13 certificates, the limit is 12", append(slices.Clone(hold), "B buys 4 AFG from AFG")...)

	// 1862, three players: 18 until the LNER forms.
	hold = []string{"player A 9000", "player B 5000", "player C 5000", "ECR par 100 A bid 0", "A buys 7 ECR", "ENR par 100 A bid 0", "A buys 7 ENR",
		"LE par 100 A bid 0", "A buys 1 LE"}
	reminder("1862", "A", "", hold...)
	hold = append(hold, "B buys 5 LE")
	reminder("1862", "A", "A must sell first: 20 certificates, the limit is 18", hold...)
	svc, _ := playList(t, "1862", hold...)
	mustPlay(t, svc, "lner")
	if res := mustPlay(t, svc, "A pass"); hasEffect(res, "must sell first") {
		t.Errorf("1862 after the LNER: %q", res.Effects)
	}
}

// 1862 6.5.2: the limit the LNER sets stays, even when nobody holds a share.
func TestLoadKeepsLimitOfLNER(t *testing.T) {
	svc, _ := playList(t, "1862", threeRich("lner")...)
	want := svc.GetState().CertLimit
	if got := fromOldSave(t, svc, nil).GetState().CertLimit; got != want {
		t.Errorf("limit after loading %d, was %d", got, want)
	}
}
