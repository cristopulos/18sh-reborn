package application_test

import (
	"reflect"
	"strings"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
)

// typedGame starts a game and types its opening lines.
func typedGame(t *testing.T, variant string, lines ...string) *application.GameService {
	t.Helper()
	svc := application.NewGameService("typed", variant, persistence.NewRepository(t.TempDir()))
	for _, line := range lines {
		cmd, refusal := svc.Parse(line)
		if refusal != nil || cmd == nil {
			t.Fatalf("setup %q was not read: %v", line, refusal)
		}
		if res := svc.Execute(cmd); !res.Success {
			t.Fatalf("setup %q was refused: %s", line, res.Message)
		}
	}
	return svc
}

// reads checks that a typed line reads as the strict command `want`; an empty
// want means that the strict grammar already reads the line itself.
func reads(t *testing.T, svc *application.GameService, typed, want string) {
	t.Helper()
	got, refusal := svc.Parse(typed)
	if refusal != nil {
		t.Errorf("%q was refused: %s", typed, refusal.Message)
		return
	}
	if meaning(got) != meaning(mustParse(t, want)) {
		t.Errorf("%q reads as %s, want %q", typed, meaning(got), want)
	}
}

// refuses checks that a typed line is refused with every given text.
func refuses(t *testing.T, svc *application.GameService, typed string, says ...string) {
	t.Helper()
	cmd, refusal := svc.Parse(typed)
	if refusal == nil {
		t.Errorf("%q reads as %s, want a refusal", typed, meaning(cmd))
		return
	}
	if refusal.Success || refusal.StateChanged {
		t.Errorf("%q: a refusal must not succeed", typed)
	}
	for _, text := range says {
		if !strings.Contains(refusal.Message, text) {
			t.Errorf("%q was refused with %q, want it to say %q", typed, refusal.Message, text)
		}
	}
}

func game1830(t *testing.T, more ...string) *application.GameService {
	t.Helper()
	return typedGame(t, "1830", append([]string{
		"player Alice 900", "player Bob 900", "player Carol 900", "PRR par 67 CAROL", "CAROL buys 3 PRR from PRR",
	}, more...)...)
}

func TestTypedShareTrades(t *testing.T) {
	svc := game1830(t)
	for typed, want := range map[string]string{
		"ALICE buy 2 PRR":                               "ALICE buys 2 PRR",
		"ALICE buy PRR":                                 "ALICE buys 1 PRR",
		"alice buy 2 prr from ipo":                      "ALICE buys 2 PRR from PRR",
		"ALICE buys 2 PRR from the IPO":                 "ALICE buys 2 PRR from PRR",
		"ALICE buys 2 PRR from the initial offering":    "ALICE buys 2 PRR from PRR",
		"ALICE buy 2 shares of PRR at $67 from the IPO": "ALICE buys 2 PRR @67 from PRR",
		"ALICE buys 2 PRR from the bank pool":           "ALICE buys 2 PRR from POOL",
		"ALICE buys 2 PRR from the market":              "ALICE buys 2 PRR from POOL",
		"ALICE buys2 PRR@67":                            "ALICE buys 2 PRR @67",
		"ALICE buys 2x PRR @ 67":                        "ALICE buys 2 PRR @67",
		"ALICE buy a share of PRR":                      "ALICE buys 1 PRR",
		"buy 2 PRR ALICE":                               "ALICE buys 2 PRR",
		"buy ALICE 2 PRR":                               "ALICE buys 2 PRR",
		"CAROL sell 2 PRR":                              "CAROL sells 2 PRR",
		"CAROL sold 2 PRR to the bank":                  "CAROL sells 2 PRR",
		"CAROL sells all PRR":                           "CAROL sells 5 PRR",
		"CAROL sell 2 PRR for $67 each":                 "CAROL sells 2 PRR @67",
		"CAROL sell 2 PRR 134 total":                    "CAROL sells 2 PRR @134 total",
		"CAROL shorts PRR":                              "CAROL short 1 PRR",
		"ALICE buys PRR 2":                              "ALICE buys 1 PRR @2",
		"ALICE buys PRR 2 from IPO":                     "ALICE buys 1 PRR @2 from PRR",
		"ALICE buys PRR 2 from the IPO":                 "ALICE buys 1 PRR @2 from PRR",
		"ALICE buys PRR 2 from treasury":                "ALICE buys 1 PRR @2 from PRR",
		"ALICE buy PRR 1 from PRR":                      "ALICE buys 1 PRR @1 from PRR",
		"ALICE buys PRR 2 from PRR":                     "ALICE buys 1 PRR @2 from PRR",
		"ALICE buys PRR 2 shares":                       "ALICE buys 2 PRR",
		"CAROL sells PRR 2":                             "CAROL sells 1 PRR @2",
		"CAROL sells PRR 67":                            "CAROL sells 1 PRR @67",
	} {
		reads(t, svc, typed, want)
	}

	refuses(t, svc, "Alise buys 1 PRR", "no player or company ALISE", "did you mean ALICE")
	refuses(t, svc, "buys 2 PRR", "The name comes first", "ALICE buys 1 PRR")
	refuses(t, svc, "ALICE buys 2 PRX", "no company or private PRX", "did you mean PRR", "ALICE buys 1 PRR")
	refuses(t, svc, "ALICE buys 2 NYC", "NYC has not started", "NYC par ")
	refuses(t, svc, "ALICE buys 2 PRR from BOB", "not from BOB", "ALICE buys 1 PRR")
	refuses(t, svc, "CAROL sells 2 PRR to BOB", "not to BOB", "CAROL sells 1 PRR")
	refuses(t, svc, "BOB sells all PRR", "BOB has no PRR shares")
	refuses(t, svc, "BOB byus 2 PRR", `"byus" is not a command`, "BOB buys 1 PRR")
	// A number after the company is the price; two numbers after it are refused.
	refuses(t, svc, "ALICE sells PRR 2 @67", "ALICE sells 2 PRR @67")
	refuses(t, svc, "CAROL sell 2 PRR for 134", "@134 or @67")
}

func TestTypedTradesNumberPosition(t *testing.T) {
	svc := typedGame(t, "1889 Shikkoku", "player Alice 900", "player Bob 900", "AR par 65 ALICE")
	reads(t, svc, "ALICE buys AR 2 from IPO", "ALICE buys 1 AR @2 from AR")
	reads(t, svc, "ALICE buys 2 AR", "ALICE buys 2 AR")

	// In 1862 the typed line is read the same way and gets the same fixed-price refusal.
	svc1862 := typedGame(t, "1862", "player Alice 900", "player Bob 900", "LH par 100 ALICE")
	cmd, refusal := svc1862.Parse("BOB buys LH 2")
	if refusal != nil || cmd == nil {
		t.Fatalf("BOB buys LH 2 was not read: %v", refusal)
	}
	if meaning(cmd) != meaning(mustParse(t, "BOB buys 1 LH @2")) {
		t.Errorf("BOB buys LH 2 reads as %s, want one share at price 2", meaning(cmd))
	}
	if res := svc1862.Execute(cmd); res.Success {
		t.Errorf("BOB buys LH 2 at a fixed price must be refused, got %s", res.Message)
	}

	// The result names both the count and the price so a slip is visible.
	svcTracker := typedGame(t, "18Mex", "player Alice 900", "player Bob 900", "PRR float 0 10")
	buyCmd, refusal := svcTracker.Parse("BOB buys PRR 120 from PRR")
	if refusal != nil || buyCmd == nil {
		t.Fatalf("BOB buys PRR 120 from PRR was not read: %v", refusal)
	}
	if res := svcTracker.Execute(buyCmd); !res.Success || !strings.Contains(res.Message, "BOB buys 1 PRR") || !strings.Contains(res.Message, "120") {
		t.Errorf("buy result should show one share at 120, got %+v", res)
	}
	sellCmd, refusal := svcTracker.Parse("BOB sells PRR 120")
	if refusal != nil || sellCmd == nil {
		t.Fatalf("BOB sells PRR 120 was not read: %v", refusal)
	}
	if res := svcTracker.Execute(sellCmd); !res.Success || !strings.Contains(res.Message, "BOB sells 1 PRR") || !strings.Contains(res.Message, "120") {
		t.Errorf("sell result should show one share at 120, got %+v", res)
	}
}

func TestTypedBig4Private(t *testing.T) {
	for _, tc := range []struct {
		line, owner string
		cash, sold  int
	}{
		{"ALICE buy Big 4", "ALICE", 800, 100},
		{"buy Big 4", "ALICE", 800, 100},
		{"buy Big 4 ALICE", "ALICE", 800, 100},
		{"ALICE buys Big 4", "ALICE", 800, 100},
		{"ALICE buy Big 4 90", "ALICE", 810, 90},
		{"ALICE buy private Big 4", "ALICE", 800, 100},
		{"ALICE buys private Big 4", "ALICE", 800, 100},
		{"buy private Big 4 ALICE", "ALICE", 800, 100},
		{"buys private Big 4 ALICE", "ALICE", 800, 100},
		{"ALICE buys private Big 4 90", "ALICE", 810, 90},
	} {
		t.Run(tc.line, func(t *testing.T) {
			svc := typedGame(t, "1846", "player Alice 900", "player Bob 900")
			res, crash := execute(svc, tc.line)
			if crash != "" || !res.Success {
				t.Fatalf("%q failed: %s %s", tc.line, res.Message, crash)
			}
			big4 := svc.GetState().GetPrivate("BIG4")
			if big4 == nil || big4.Owner != tc.owner || big4.SoldFor != tc.sold {
				t.Errorf("Big 4 after %q: %+v, want owner %s for %d", tc.line, big4, tc.owner, tc.sold)
			}
			if got := svc.GetState().Players["ALICE"].Cash; got != tc.cash {
				t.Errorf("Alice cash after %q: %d, want %d", tc.line, got, tc.cash)
			}
		})
	}
}

func TestTypedBankSizeUnsigned(t *testing.T) {
	svc := typedGame(t, "18Mex")
	reads(t, svc, "bank 500", "banksize 500")
	reads(t, svc, "bank size 500", "banksize 500")
	refuses(t, svc, "bank +500", "unsigned", "bank 500")
	refuses(t, svc, "bank -500", "unsigned", "bank 500")
	if got := svc.GetState().BankSize; got != 0 {
		t.Errorf("a refused bank command must change nothing, bankSize %d", got)
	}

	// BANK as a player or company is a cash adjustment, not the bank size.
	playerBank := typedGame(t, "18Mex", "player BANK 900")
	reads(t, playerBank, "BANK +500", "BANK cash +500")
	reads(t, playerBank, "BANK -500", "BANK cash -500")
	companyBank := typedGame(t, "18Mex")
	companyBank.GetState().AddCompany(entity.NewCompany("BANK", 500, 10))
	reads(t, companyBank, "BANK +500", "BANK cash +500")
	reads(t, companyBank, "BANK -500", "BANK cash -500")
}

func TestTypedExtraWordsAndRemoveCompany(t *testing.T) {
	svc := game1830(t, "NYC par 67 BOB")
	refuses(t, svc, "ALICE par NYC 67 BOB", "BOB", "NYC par ")
	refuses(t, svc, "pass BOB ALICE", "ALICE", "BOB pass")
	refuses(t, svc, "done PRR NYC", "NYC", "PRR done")
	refuses(t, svc, "ALICE buys 1 PRR @", "@", "needs a price")
	refuses(t, svc, "NYC acquires PRR for 100", "PRR acquire NYC 100")
	refuses(t, svc, "remove PRR", "company, not a player", "close PRR")
}

func TestClosePrefixNamesPrivateAndRailroad(t *testing.T) {
	svc := game1830(t, "B&O par 67 ALICE", "ALICE buy DH 70")
	before := tableJSON(svc.GetState())
	res, crash := execute(svc, "close B")
	if crash != "" || res.Success {
		t.Fatalf("close B should be refused, got %+v %s", res, crash)
	}
	for _, want := range []string{"private", "railroad", "close BO", "close B&O"} {
		if !strings.Contains(res.Message, want) {
			t.Errorf("close B refusal %q should say %q", res.Message, want)
		}
	}
	if after := tableJSON(svc.GetState()); after != before {
		t.Errorf("refused close B changed the game: %s", firstDifference(before, after))
	}
	if res, crash = execute(svc, "close BO"); crash != "" || !res.Success {
		t.Fatalf("close BO should close the private: %+v %s", res, crash)
	}
	if res, crash = execute(svc, "close B&O"); crash != "" || !res.Success {
		t.Fatalf("close B&O should close the railroad: %+v %s", res, crash)
	}
}

// B&O is a private and a railroad in 1830, TR in 1889. With the keyword
// `private` a line always means the private; a count before the name means
// shares; anything else is refused and shows both working lines.
func TestTypedNameOfPrivateAndRailroad(t *testing.T) {
	svc := game1830(t)
	refuses(t, svc, "ALICE buy B&O 220", "both a private and a railroad", "ALICE buy private B&O 220", "ALICE buys 1 B&O")
	refuses(t, svc, "ALICE buys B&O", "both a private and a railroad", "ALICE buy private B&O 220", "ALICE buys 1 B&O")
	refuses(t, svc, "ALICE buy B & O 220", "ALICE buy private B&O 220", "ALICE buys 1 B&O")
	reads(t, svc, "ALICE buy private B&O 220", "ALICE buy B&O 220")
	reads(t, svc, "ALICE buys private B&O 220", "ALICE buy B&O 220")
	reads(t, svc, "ALICE buy private B & O 220", "ALICE buy B&O 220")
	reads(t, svc, "ALICE buy private B&O", "ALICE buy B&O")
	reads(t, svc, "ALICE buys private B&O", "ALICE buy B&O")
	refuses(t, svc, "ALICE buys 2 B&O", "B&O has not started")

	svc = game1830(t, "B&O par 67 ALICE")
	refuses(t, svc, "BOB buy B&O", "both a private and a railroad", "BOB buy private B&O 220", "BOB buys 1 B&O")
	refuses(t, svc, "BOB buys B&O", "both a private and a railroad", "BOB buy private B&O 220", "BOB buys 1 B&O")
	refuses(t, svc, "BOB buy B&O from IPO", "both a private and a railroad", "BOB buy private B&O 220", "BOB buys 1 B&O")
	reads(t, svc, "BOB buy 1 B&O", "BOB buys 1 B&O")
	reads(t, svc, "BOB buy 2 B&O", "BOB buys 2 B&O")
	reads(t, svc, "BOB buys 1 B&O", "BOB buys 1 B&O")
	reads(t, svc, "BOB buys 1 B&O from the IPO", "BOB buys 1 B&O from B&O")
	reads(t, svc, "BOB buy private B&O", "BOB buy B&O")
	reads(t, svc, "BOB buys private B&O 200", "BOB buy B&O 200")
	reads(t, svc, "BOB buy private BO 220", "BOB buy B&O 220")

	svc = game1830(t, "B&O par 67 ALICE", "BOB buy private B&O 220")
	refuses(t, svc, "CAROL buy B&O", "both a private and a railroad", "CAROL buy private B&O 220", "CAROL buys 1 B&O")
	refuses(t, svc, "CAROL buy B&O 250", "both a private and a railroad", "CAROL buy private B&O 250", "CAROL buys 1 B&O")
	reads(t, svc, "CAROL buy 1 B&O", "CAROL buys 1 B&O")
	reads(t, svc, "CAROL buy private B&O 250", "CAROL buy B&O 250") // Bob sells it to Carol

	svc = typedGame(t, "1889 Shikkoku", "player Alice 420", "player Bob 420", "ALICE buy private TR 20", "TR par 65 ALICE")
	refuses(t, svc, "BOB buy TR", "both a private and a railroad", "BOB buy private TR 20", "BOB buys 1 TR")
	refuses(t, svc, "BOB buys TR", "both a private and a railroad", "BOB buy private TR 20", "BOB buys 1 TR")
	reads(t, svc, "BOB buy 1 TR", "BOB buys 1 TR")
	reads(t, svc, "BOB buy private TR 20", "BOB buy TR-PRIV 20")
	reads(t, svc, "TR buy private TR 20", "TR buy TR-PRIV 20")
	refuses(t, svc, "TR buy TR 20", "both a private and a railroad", "TR buy private TR 20", "TR buys 1 TR")

	// TR-PRIV is the private's own ID, not any railroad's name or alias.
	svc = typedGame(t, "1889 Shikkoku", "player Alice 420", "TR par 65 ALICE")
	reads(t, svc, "ALICE buy TR-PRIV 20", "ALICE buy TR-PRIV 20")
	reads(t, svc, "ALICE buys private TR-PRIV 20", "ALICE buy TR-PRIV 20")

	// A railroad started under a private's name makes the name shared too.
	svc = typedGame(t, "1846", "player Alice 600", "player Bob 600", "LSL par 112 BOB", "ALICE buys 2 LSL from LSL")
	refuses(t, svc, "ALICE buy LSL", "both a private and a railroad", "ALICE buy private LSL 40", "ALICE buys 1 LSL")
	reads(t, svc, "ALICE buy private LSL", "ALICE buy LSL")
	reads(t, svc, "LSL buys 1 LSL from the bank pool", "LSL buys 1 LSL from POOL")
}

func TestTypedPrivateTrades(t *testing.T) {
	svc := game1830(t, "ALICE buy DH 70")
	for typed, want := range map[string]string{
		"BOB buys MH 110":                "BOB buy M&H 110",
		"BOB buys Mohawk & Hudson 110":   "BOB buy M&H 110",
		"BOB buy Mohawk and Hudson 110":  "BOB buy M&H 110",
		"BOB buys the MH for 110":        "BOB buy M&H 110",
		"BOB buy MH from the bank":       "BOB buy M&H",
		"BOB buys DH from ALICE 90":      "BOB buy D&H 90",
		"ALICE sells DH to PRR 75":       "PRR buy D&H 75",
		"ALICE sells DH to PRR for $75":  "PRR buy D&H 75",
		"buy MH":                         "buy MH",
		"buy MH BOB":                     "buy MH BOB",
		"buy MH BOB 115 by CAROL":        "buy MH BOB 115 by CAROL",
		"BOB buys MH 115 by CAROL":       "BOB buy M&H 115 by CAROL",
		"PRR buys DH 100":                "PRR buy D&H 100",
		"PRR buys Delaware & Hudson 100": "PRR buy D&H 100",
	} {
		reads(t, svc, typed, want)
	}
	refuses(t, svc, "BOB buys 2 MH", "there is only one", "BOB buy M&H 110")
	refuses(t, svc, "BOB buys DH from CAROL 90", "D&H is owned by ALICE")
	refuses(t, svc, "BOB sells DH to PRR 75", "D&H is owned by ALICE")
	refuses(t, svc, "ALICE sells DH", "The buyer comes first")
	refuses(t, svc, "BOB buys C", "C is ambiguous", "C&SL", "C&A")
}

func TestTypedOtherCommands(t *testing.T) {
	svc := game1830(t)
	for typed, want := range map[string]string{
		"ALICE gives BOB 50":             "ALICE give 50 to BOB",
		"ALICE pays $1,000 to PRR":       "ALICE give 1000 to PRR",
		"ALICE +50":                      "ALICE cash +50",
		"ALICE cash + 50":                "ALICE cash +50",
		"PRR withholds 100":              "PRR revenue 100 keep",
		"PRR revenue pay 100":            "PRR revenue 100 dividend",
		"PRR revenue 100 withheld":       "PRR revenue 100 keep",
		"PRR runs for 100 and pays":      "PRR revenue 100 dividend",
		"PRR runs for 100 and pays half": "PRR revenue 100 half",
		"PRR dividend 100":               "PRR dividends 100",
		"PRR price 70":                   "PRR value 70",
		"PRR takes 2 loans":              "PRR loan 2",
		"ALICE passes":                   "ALICE pass",
		"pass ALICE":                     "ALICE pass",
		"PRR finished":                   "PRR done",
		"ALICE par NYC 100":              "NYC par 100 ALICE",
		"NYC par ALICE 100":              "NYC par 100 ALICE",
		"par FOO 100 ALICE":              "FOO par 100 ALICE",
		"NYC pars at 100 by BOB ALICE":   "NYC par 100 ALICE by BOB",
		"next operating round":           "next OR",
		"stock round":                    "next SR",
		"OR":                             "next OR",
		"end game":                       "end_game",
		"close privates":                 "closeprivates",
		"bank size 12,000":               "banksize 12000",
		"order ALICE, BOB, CAROL":        "order ALICE BOB CAROL",
		"remove player BOB":              "remove BOB",
		"add player Dave 600":            "player Dave 600",
		"player 600 Dave":                "player Dave 600",
		"player div 600":                 "player div 600",
		"merge PRR into NYC":             "merge PRR + NYC",
	} {
		reads(t, svc, typed, want)
	}
	refuses(t, svc, "player Dave", "DAVE needs starting cash", "player DAVE ")
	refuses(t, svc, "player Mary Ann 600", "one word", "player MARYANN 600")
	refuses(t, svc, "PRR revenue 1OO dividend", `"1OO" is not a whole number`, "PRR revenue 120 dividend")
	refuses(t, svc, "PRR revenue 100", "keep, dividend or half")
	refuses(t, svc, "PRR pays 50", "PRR revenue 50 dividend", "PRR give 50 to")
	refuses(t, svc, "ALICE give 50 to Bobb", "did you mean BOB")
	refuses(t, svc, "NYC value 80", "NYC has not started", "NYC par ")
	refuses(t, svc, "merge PRR with NYC", "Which company stays?")
	refuses(t, svc, "PRR acquires NYC 120", "NYC acquire PRR 120")
	refuses(t, svc, "next", "next SR", "next OR")

	if cmd, refusal := svc.Parse("hello there"); cmd != nil || refusal != nil {
		t.Errorf("an unknown line should read as nothing, got %v %v", cmd, refusal)
	}
}

// The one whose turn it is passes or is done.
func TestTypedTurnShortcuts(t *testing.T) {
	svc := game1830(t)
	mover := svc.GetState().NextSRPlayer
	if mover == "" {
		t.Fatal("somebody should be to move")
	}
	reads(t, svc, "pass", mover+" pass")
	refuses(t, svc, "done", "PRR done")

	svc = typedGame(t, "1849", "player Alice 500", "player Bob 500", "player Carol 500",
		"corporder AFG CTL RCS ATA IFT SFA", "ALICE par AFG 68", "next OR")
	reads(t, svc, "done", "AFG done")
	refuses(t, svc, "pass", "Who passes?")
}

// Names that are also command words stay names.
func TestTypedNamesLikeCommands(t *testing.T) {
	svc := typedGame(t, "1830", "player P 900", "player B 900", "player U 900", "PRR par 67 P")
	reads(t, svc, "B b 2 PRR", "B buys 2 PRR")
	for _, name := range []string{"P", "U"} { // `p` adds a player, `u` undoes
		cmd, refusal := svc.Parse(name + " buys 2 PRR")
		if refusal != nil || cmd == nil || cmd.Type != game.CmdBuyShares || cmd.Params["buyer"] != name {
			t.Errorf("`%[1]s buys 2 PRR` should be a purchase by %[1]s, got %[2]v %[3]v", name, cmd, refusal)
		}
	}
}

func TestTypedLinesUseTheGamesCurrency(t *testing.T) {
	svc := typedGame(t, "1862", "player Alice 800", "player Bob 800", "LH par 100 ALICE")
	reads(t, svc, "BOB buy LH for £100", "BOB buys 1 LH @100")
	refuses(t, svc, "BOB buys 2 LH for £200", "£200", "@100")
}

func TestPrivateNamesPerVariant(t *testing.T) {
	names := map[string]map[string]string{
		"1830": {
			"CS": "C&SL", "csl": "C&SL", "Champlain": "C&SL", "DH": "D&H", "d&h": "D&H", "Delaware": "D&H",
			"moh": "M&H", "CA": "C&A", "Camden & Amboy": "C&A", "BO": "B&O", "sv": "SVN", "Schuylkill Valley": "SVN",
		},
		"1846":          {"big 4": "BIG4", "Big Four": "BIG4", "Michigan Southern": "MS", "oi": "O&I", "Steamboat": "SC", "Little Miami": "LM"},
		"1849":          {"sce": "SCE", "Corriere": "SCE", "rsa": "RSA"},
		"1889 Shikkoku": {"Takamatsu": "TR", "mitsubishi": "MF", "Ehime Railway": "ER", "Dogo": "DR"},
		"18USA":         {"p1": "P1", "P10": "P10", "Boom Town": "P9"},
	}
	for variant, typed := range names {
		for name, want := range typed {
			t.Run(variant+"/"+name, func(t *testing.T) {
				line := "ALICE buy " + name + " 40"
				if variant == "1830" && strings.EqualFold(name, "BO") {
					line = "ALICE buy private " + name + " 40" // B&O is also the railroad's name
				}
				svc := typedGame(t, variant, "player Alice 5000", "player Bob 5000", "player Carol 5000", line)
				for _, private := range svc.GetState().Privates {
					if owned := private.Owner == "ALICE"; owned != (private.Name == want) {
						t.Errorf("%q bought %s: owned = %v, want %s", name, private.Name, owned, want)
					}
				}
			})
		}
	}

	lists := []struct {
		variant, typed string
		candidates     []string
	}{
		{"1830", "C", []string{"C&SL", "C&A"}},
		{"1849", "S", []string{"SCE", "SIGI", "SMS"}},
	}
	for _, list := range lists {
		svc := typedGame(t, list.variant, "player Alice 500", "player Bob 500", "player Carol 500")
		refuses(t, svc, "ALICE buy "+list.typed+" 40", append([]string{"ambiguous"}, list.candidates...)...)
	}
	// An unknown name lists what there is.
	svc := typedGame(t, "1830", "player Alice 500", "player Bob 500")
	refuses(t, svc, "ALICE buy XYZ 40", "no company or private XYZ", "D&H", "ALICE buy ")
}

// `close` tells the railroad B&O from the private by the spelling, as before.
func TestCloseByShortName(t *testing.T) {
	setup := []string{"player Alice 900", "player Bob 900", "ALICE buy private BO 220", "BOB buy MH 110", "B&O par 67 ALICE"}
	closed := func(svc *application.GameService) (names []string) {
		for _, private := range svc.GetState().Privates {
			if private.Closed {
				names = append(names, private.Name)
			}
		}
		return names
	}
	for typed, want := range map[string][]string{
		"close Mohawk & Hudson": {"M&H"}, "close MOH": {"M&H"}, "close BO": {"B&O"}, "close B&O": nil,
	} {
		svc := typedGame(t, "1830", append(append([]string{}, setup...), typed)...)
		if got := closed(svc); !reflect.DeepEqual(got, want) {
			t.Errorf("%q closed privates %v, want %v", typed, got, want)
		}
		if _, open := svc.GetState().Companies["B&O"]; open != (typed != "close B&O") {
			t.Errorf("%q: railroad B&O in play = %v", typed, open)
		}
	}
}
