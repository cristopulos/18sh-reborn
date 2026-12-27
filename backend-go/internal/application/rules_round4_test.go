package application_test

// The owner's decisions of the fourth rules round: one revenue decision per
// operating turn, a typed price of 0, the president's certificate first (1830,
// 1889), the SCE given away (1849), trainless new companies and mergers in the
// operating round (1862). The numbers are worked out by hand.

import (
	"slices"
	"strings"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
)

// refuse types a command that must be refused, change nothing and name want.
func refuse(t *testing.T, svc *application.GameService, cmd, want string) {
	t.Helper()
	before := tableJSON(svc.GetState())
	res, crash := execute(svc, cmd)
	if crash != "" || res.Success {
		t.Fatalf("%q was accepted: %s%s", cmd, res.Message, crash)
	}
	if !strings.Contains(res.Message, want) {
		t.Errorf("%q answered %q, want something about %q", cmd, res.Message, want)
	}
	if after := tableJSON(svc.GetState()); after != before {
		t.Errorf("%q was refused but changed the game: %s", cmd, firstDifference(before, after))
	}
}

func cashOf(t *testing.T, svc *application.GameService, want map[string]int) {
	t.Helper()
	st := svc.GetState()
	for name, amount := range want {
		got := 0
		if p := st.Players[name]; p != nil {
			got = p.Cash
		} else if c := st.Companies[name]; c != nil {
			got = c.Cash
		} else {
			t.Errorf("%s is not in the game", name)
			continue
		}
		if got != amount {
			t.Errorf("%s has %d, want %d", name, got, amount)
		}
	}
}

// ---------------------------------------------------------------------------
// 1. One revenue decision per operating turn
// ---------------------------------------------------------------------------

var revenueGames = []struct {
	variant, company string
	setup            []string
	half             bool
	kept             int // the treasury after `revenue 100 keep`
}{
	{"1830", "NYC", []string{"NYC par 100 A", "A buys 4 NYC from NYC", "next OR"}, true, 1100},
	{"1889 Shikkoku", "IR", []string{"IR par 100 A", "A buys 3 IR from IR", "next OR"}, true, 1100},
	{"1846", "PRR", []string{"PRR par 100 A", "A buys 3 PRR from PRR", "next OR"}, true, 400},
	// 200 for the president's certificate less 30 for the station.
	{"1849", "ATA", []string{"corporder ATA AFG CTL IFT RCS SFA", "ATA par 100 A", "next OR"}, false, 270},
	// 1000 less 180 for the stations.
	{"1862", "ECR", []string{"ECR par 100 A bid 0", "A buys 2 ECR", "next OR"}, false, 920},
	// 200 less 50 for the station.
	{"18USA", "UP", []string{"UP par 100 5 A", "A buys 2 UP from UP", "next OR"}, true, 250},
	{"18Mex", "CPR", []string{"CPR float 500 10", "next OR"}, true, 600},
}

func TestOneRevenueDecisionPerTurn(t *testing.T) {
	for _, c := range revenueGames {
		t.Run(c.variant, func(t *testing.T) {
			setup := threeRich(c.setup...)
			decisions := []string{" revenue 100 keep", " revenue 100 dividend", " dividends 100"}
			if c.half {
				decisions = append(decisions, " revenue 100 half", " halfdividends 100")
			}
			for _, first := range decisions {
				svc, _ := playList(t, c.variant, setup...)
				mustPlay(t, svc, c.company+first)
				for _, second := range append(decisions, " revenue 0 keep") {
					refuse(t, svc, c.company+second, "undo")
				}
				mustPlay(t, svc, "undo", c.company+" revenue 100 keep")
				cashOf(t, svc, map[string]int{c.company: c.kept})
				mustPlay(t, svc, "next OR", c.company+first) // the same set, a new round
				refuse(t, svc, c.company+first, "already")
			}
		})
	}
}

// The Hudson manoeuvre is a dividend (1862 7.8.6), and `done` without a payout
// is a decision to withhold.
func TestRevenueDecisionByOtherCommands(t *testing.T) {
	setup := threeRich("ECR par 100 A bid 0", "A buys 2 ECR", "next OR")
	svc, _ := playList(t, "1862", setup...)
	mustPlay(t, svc, "ECR hudson 50")
	refuse(t, svc, "ECR revenue 100 keep", "undo")
	refuse(t, svc, "ECR hudson 50", "undo")
	mustPlay(t, svc, "undo", "ECR revenue 100 keep")
	refuse(t, svc, "ECR hudson 50", "undo")

	svc, _ = playList(t, "1830", threeRich("NYC par 100 A", "A buys 4 NYC from NYC", "next OR", "NYC done")...)
	price(t, svc, "NYC", 90)
	refuse(t, svc, "NYC revenue 100 dividend", "undo")
	mustPlay(t, svc, "undo", "NYC revenue 100 dividend", "NYC done")
	price(t, svc, "NYC", 112)
}

func TestRevenueDecisionAfterLoadingOldSave(t *testing.T) {
	for _, c := range revenueGames {
		t.Run(c.variant, func(t *testing.T) {
			svc, _ := playList(t, c.variant, threeRich(c.setup...)...)
			mustPlay(t, svc, c.company+" revenue 100 keep")

			// The log tells that the company has decided.
			loaded := fromOldSave(t, svc, nil)
			refuse(t, loaded, c.company+" revenue 100 keep", "undo")
			mustPlay(t, loaded, "next OR", c.company+" revenue 100 keep")

			// Without the log nobody can tell: one decision goes through.
			loaded = fromOldSave(t, svc, func(save map[string]any) { delete(save, "log") })
			mustPlay(t, loaded, c.company+" revenue 100 keep")
			refuse(t, loaded, c.company+" revenue 100 keep", "undo")

			// Earlier versions kept an undone command in the log, with a line
			// for the undo after it.
			mustPlay(t, svc, "undo")
			loaded = fromOldSave(t, svc, func(save map[string]any) {
				log := save["log"].([]any)
				last := map[string]any{}
				for key, value := range log[len(log)-1].(map[string]any) {
					last[key] = value
				}
				undone := map[string]any{}
				for key, value := range last {
					undone[key] = value
				}
				undone["actor"], undone["command"] = c.company, string(game.CmdPayRevenue)
				last["actor"], last["command"] = "", string(game.CmdUndo)
				save["log"] = append(log, undone, last)
			})
			mustPlay(t, loaded, c.company+" revenue 100 keep")
			cashOf(t, loaded, map[string]int{c.company: c.kept})
		})
	}
}

// ---------------------------------------------------------------------------
// 2. A typed price of 0
// ---------------------------------------------------------------------------

func fourPoor(cmds ...string) []string {
	return append([]string{"player A 600", "player B 600", "player C 600", "player D 600"}, cmds...)
}

// 1830: the Camden & Amboy brings a share of the PRR.
func TestFreeShareWithCamden(t *testing.T) {
	svc, _ := playList(t, "1830", fourPoor("buy C&A A 160", "PRR par 67 B")...)
	turn := svc.GetState().NextSRPlayer
	mustPlay(t, svc, "A buys 1 PRR @0 from PRR")
	st := svc.GetState()
	cashOf(t, svc, map[string]int{"A": 440, "B": 466, "PRR": 0})
	if prr := st.Companies["PRR"]; prr.President != "B" || prr.Escrow != 134 || st.GetSharesHeld("A", "PRR") != 1 {
		t.Fatalf("PRR: president %q, set aside %d, A holds %d", prr.President, prr.Escrow, st.GetSharesHeld("A", "PRR"))
	}
	if st.NextSRPlayer != turn || st.PriorityDeal != turn {
		t.Errorf("the free share took a turn: %s, was %s", st.NextSRPlayer, turn)
	}
	// Without a price the initial offering costs par. The free share counts
	// for the float (5.3): 2 + 1 + 3 = 60%, and the bank adds what is missing.
	mustPlay(t, svc, "C buys 1 PRR from PRR", "D buys 1 PRR from PRR")
	if st.Companies["PRR"].Floated {
		t.Fatal("PRR floated with five shares sold")
	}
	mustPlay(t, svc, "A buys 1 PRR from PRR")
	cashOf(t, svc, map[string]int{"A": 373, "C": 533, "D": 533, "PRR": 670})
	mustPlay(t, svc, "undo", "undo", "undo", "undo")
	if got := svc.GetState().GetSharesHeld("A", "PRR"); got != 0 {
		t.Errorf("after undo A holds %d PRR", got)
	}
}

// 1830: the Baltimore & Ohio brings the president's certificate of the B&O.
func TestFreePresidentCertificateWithBO(t *testing.T) {
	svc, _ := playList(t, "1830", fourPoor("buy private B&O A 220", "B&O par 100", "A buys 2 B&O @0 from B&O")...)
	cashOf(t, svc, map[string]int{"A": 380, "B&O": 0})
	if bo := svc.GetState().Companies["B&O"]; bo.President != "A" || bo.Par != 100 || bo.Value != 100 || bo.Floated {
		t.Fatalf("B&O: president %q, par %d, value %d, floated %v", bo.President, bo.Par, bo.Value, bo.Floated)
	}
	mustPlay(t, svc, "B buys 2 B&O from B&O", "C buys 2 B&O from B&O")
	cashOf(t, svc, map[string]int{"B": 400, "C": 400, "B&O": 1000})
	// After the float a free share moves no money either; from the pool too.
	mustPlay(t, svc, "D buys 1 B&O @0 from B&O", "next OR", "next SR", "C sells 1 B&O", "D buys 1 B&O @0")
	cashOf(t, svc, map[string]int{"D": 600, "B&O": 1000})
	if got := svc.GetState().GetSharesHeld("D", "B&O"); got != 2 {
		t.Errorf("D holds %d B&O, want 2", got)
	}
}

// The free share may come before the president's certificate (1830 5.1). It
// cannot be sold until then, and the president still sets the par price.
func TestFreeShareBeforePresident(t *testing.T) {
	for _, c := range []struct {
		variant, company string
		pars             [2]string
		cash             int // the president's 600 less two shares
	}{
		{"1830", "PRR", [2]string{"67", "82"}, 436},
		{"1889 Shikkoku", "IR", [2]string{"65", "80"}, 440},
	} {
		t.Run(c.variant, func(t *testing.T) {
			setup := fourPoor(c.company+" par "+c.pars[0], "A buys 1 "+c.company+" @0 from "+c.company)
			svc, _ := playList(t, c.variant, setup...)
			if got := svc.GetState().Companies[c.company].President; got != "" {
				t.Fatalf("one free share made %s president", got)
			}
			refuse(t, svc, "B buys 1 "+c.company+" from "+c.company, "president")
			refuse(t, svc, "A buys 1 "+c.company+" from "+c.company, "president")
			mustPlay(t, svc, "next OR", "next SR")
			refuse(t, svc, "A sells 1 "+c.company, "president")
			refuse(t, svc, c.company+" par "+c.pars[1]+" ZED", "no player ZED")
			mustPlay(t, svc, c.company+" par "+c.pars[1]+" B")
			st := svc.GetState()
			comp := st.Companies[c.company]
			if comp.President != "B" || st.GetSharesHeld("B", c.company) != 2 || st.GetSharesHeld("A", c.company) != 1 || comp.Value != comp.Par || comp.Escrow != 2*comp.Par {
				t.Errorf("president %q with %d, A %d, par %d, value %d, set aside %d", comp.President,
					st.GetSharesHeld("B", c.company), st.GetSharesHeld("A", c.company), comp.Par, comp.Value, comp.Escrow)
			}
			cashOf(t, svc, map[string]int{"A": 600, "B": c.cash})
			refuse(t, svc, c.company+" par "+c.pars[0]+" C", "already trading")
			mustPlay(t, svc, "A sells 1 "+c.company)
		})
	}
}

// `par` with a name on a company that was opened without one sells the
// president's certificate to that player.
func TestParNamesPresidentLater(t *testing.T) {
	svc, _ := playList(t, "1830", fourPoor("PRR par 67", "PRR par 67 B")...)
	st := svc.GetState()
	if st.Companies["PRR"].President != "B" || st.GetSharesHeld("B", "PRR") != 2 {
		t.Errorf("president %q, B holds %d", st.Companies["PRR"].President, st.GetSharesHeld("B", "PRR"))
	}
	cashOf(t, svc, map[string]int{"B": 466})

	svc, _ = playList(t, "1830", "player A 100", "player B 100", "PRR par 67")
	refuse(t, svc, "PRR par 67 B", "needs $134")

	// The certificate of a removed president is for sale in the bank pool.
	svc, _ = playList(t, "1830", "player A 600", "player B 600", "PRR par 100 A", "remove A")
	refuse(t, svc, "PRR par 82 B", "already trading")
	mustPlay(t, svc, "B buys 2 PRR")
	if got := svc.GetState().Companies["PRR"].President; got != "B" {
		t.Errorf("PRR is run by %q, want B", got)
	}
}

// A typed 0 is a price of 0 wherever a typed price counts. 1862 sells at the
// printed price only, so there it is a wrong price.
func TestTypedZeroPriceOtherVariants(t *testing.T) {
	svc, _ := playList(t, "18USA", threeRich("UP par 100 5 A", "A buys 2 UP from UP", "B buys 1 UP @0 from UP")...)
	cashOf(t, svc, map[string]int{"B": 2000, "UP": 150})
	mustPlay(t, svc, "next OR", "next SR", "C short 1 UP @0")
	cashOf(t, svc, map[string]int{"C": 2000})

	svc, _ = playList(t, "1846", threeRich("PRR par 100 A")...)
	refuse(t, svc, "A buys 1 PRR @0 from PRR", "president certificate")
	mustPlay(t, svc, "A buys 3 PRR from PRR", "B buys 1 PRR @0 from PRR", "A sells 1 PRR @0")
	cashOf(t, svc, map[string]int{"A": 1700, "B": 2000, "PRR": 300})

	svc, _ = playList(t, "18Mex", threeRich("CPR float 500 10", "CPR value 80", "A buys 1 CPR @0 from CPR", "B buys 1 CPR from CPR", "A sells 1 CPR @0")...)
	cashOf(t, svc, map[string]int{"A": 2000, "B": 1920, "CPR": 580})

	svc, _ = playList(t, "1849", threeRich("corporder ATA AFG CTL IFT RCS SFA", "ATA par 100 A", "B buys 1 ATA @0 from ATA")...)
	cashOf(t, svc, map[string]int{"B": 2000, "ATA": 170})

	svc, _ = playList(t, "1862", threeRich("ECR par 100 A bid 0", "ESR par 54 B unchartered")...)
	refuse(t, svc, "C buys 1 ECR @0 from ECR", "£100")
	refuse(t, svc, "C buys 1 ESR @0", "£54")
	refuse(t, svc, "ESR sells 1 ESR @0", "price")
	mustPlay(t, svc, "A buys 2 ECR")
	refuse(t, svc, "A sells 1 ECR @0", "price")
	refuse(t, svc, "A sells 1 ECR @0 flat", "price")
}

// ---------------------------------------------------------------------------
// 3. The president's certificate comes first
// ---------------------------------------------------------------------------

func TestFirstPurchaseIsPresidentCertificate(t *testing.T) {
	for variant, company := range map[string]string{"1830": "PRR", "1889 Shikkoku": "IR"} {
		t.Run(variant, func(t *testing.T) {
			svc, _ := playList(t, variant, threeRich(company+" par 90")...)
			refuse(t, svc, "A buys 1 "+company+" from "+company, "2-share president")
			refuse(t, svc, "A buys 1 "+company+" @90 from "+company, "2-share president")
			mustPlay(t, svc, "A buys 2 "+company+" from "+company, "B buys 1 "+company+" from "+company)
			cashOf(t, svc, map[string]int{"A": 1820, "B": 1910})
			if got := svc.GetState().Companies[company].President; got != "A" {
				t.Errorf("president %q", got)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 4. 1849: nobody wants the SCE
// ---------------------------------------------------------------------------

func TestSCEGivenAway(t *testing.T) {
	for _, cmd := range []string{"A buy SCE 0", "buy SCE A 0"} {
		svc, _ := playList(t, "1849", threeRich()...)
		mustPlay(t, svc, cmd)
		sce := svc.GetState().GetPrivate("SCE")
		if sce.Owner != "A" || sce.SoldFor != 1 {
			t.Errorf("%q: SCE belongs to %q for %d, want A for 1", cmd, sce.Owner, sce.SoldFor)
		}
		cashOf(t, svc, map[string]int{"A": 1999})
		refuse(t, svc, "B buy SIGI 0", "at least")
	}
}

// ---------------------------------------------------------------------------
// 5. 1862: a new company has no train
// ---------------------------------------------------------------------------

func TestNewCompanyIsTrainless(t *testing.T) {
	svc, _ := playList(t, "1862", threeRich("ECR par 100 A bid 0", "ESR par 74 B unchartered")...)
	for _, name := range []string{"ECR", "ESR"} {
		if !svc.GetState().Companies[name].Trainless {
			t.Errorf("%s has a train at the start", name)
		}
	}
	// 6.4.1: half of 74 until the company has a train.
	mustPlay(t, svc, "B buys 2 ESR", "ESR tokens 2", "C buys 1 ESR", "next OR", "next SR")
	cashOf(t, svc, map[string]int{"C": 1926})
	mustPlay(t, svc, "C sells 1 ESR")
	cashOf(t, svc, map[string]int{"C": 1963})

	// 7.11: a company has a train at the end of its turn, so `done` asks.
	mustPlay(t, svc, "next OR")
	res := mustPlay(t, svc, "ESR done")
	if !has1862(res, "ESR trainless") {
		t.Errorf("done says nothing about the train: %v", res.Effects)
	}
	mustPlay(t, svc, "ESR trainless", "next OR")
	if res = mustPlay(t, svc, "ESR done"); has1862(res, "trainless") {
		t.Errorf("done still asks for a train: %v", res.Effects)
	}

	// 7.12: the company goes bankrupt with its train and starts again without.
	mustPlay(t, svc, "bankrupt ESR", "next SR", "ESR par 54 C unchartered")
	if !svc.GetState().Companies["ESR"].Trainless {
		t.Error("ESR started again with a train")
	}
}

func TestTrainlessInOldSaveStays(t *testing.T) {
	svc, _ := playList(t, "1862", threeRich("ECR par 100 A bid 0", "ESR par 74 B unchartered")...)
	loaded := fromOldSave(t, svc, func(save map[string]any) {
		delete(save["companies"].(map[string]any)["ESR"].(map[string]any), "trainless")
	})
	if c := loaded.GetState().Companies; c["ESR"].Trainless || !c["ECR"].Trainless {
		t.Errorf("trainless after loading: ESR %v, ECR %v", c["ESR"].Trainless, c["ECR"].Trainless)
	}
}

// ---------------------------------------------------------------------------
// 6. 1862: mergers only in the operating round
// ---------------------------------------------------------------------------

func TestMergersOnlyInOperatingRound(t *testing.T) {
	setup := threeRich("ECR par 100 A bid 0", "A buys 2 ECR", "ESR par 54 A unchartered", "A buys 2 ESR", "ESR tokens 2")
	svc, _ := playList(t, "1862", setup...)
	for _, cmd := range []string{"merge ESR + ECR", "merge ESR + ECR by A", "merge ESR + ECR norun by A"} {
		refuse(t, svc, cmd, "operating")
	}
	for _, cmd := range []string{"merge ESR + ECR by A", "merge ESR + ECR norun by A"} {
		svc, _ = playList(t, "1862", append(slices.Clone(setup), "next OR")...)
		mustPlay(t, svc, cmd)
		// Neither has a train: 100/2 = 50 and 54/2 = 27, so 27 + 25 = 52 (7.5.3).
		price(t, svc, "ECR", 52)
	}
}
