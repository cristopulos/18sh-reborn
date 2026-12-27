package application_test

import (
	"reflect"
	"strings"
	"testing"

	"18sh-backend/internal/application"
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
	// Two meanings: the count or the price, per share or for all of them.
	refuses(t, svc, "ALICE buys PRR 2", "`ALICE buys 2 PRR`", "`ALICE buys 1 PRR @2`")
	refuses(t, svc, "CAROL sells PRR 2", "`CAROL sells 2 PRR`")
	refuses(t, svc, "CAROL sell 2 PRR for 134", "@134 or @67")
}

// B&O is a private and a railroad in 1830, TR in 1889. `buy` stays the verb for
// the private and `buys` the one for shares as long as both can be meant.
func TestTypedNameOfPrivateAndRailroad(t *testing.T) {
	svc := game1830(t)
	reads(t, svc, "ALICE buy B&O 220", "ALICE buy B&O 220")
	reads(t, svc, "ALICE buy B & O 220", "ALICE buy B&O 220")
	refuses(t, svc, "ALICE buys B&O", "both a private and a railroad", "ALICE buy B&O 220", "B&O par ")
	refuses(t, svc, "ALICE buys 2 B&O", "B&O has not started")

	svc = game1830(t, "B&O par 67 ALICE")
	reads(t, svc, "BOB buy B&O", "BOB buy B&O")
	reads(t, svc, "BOB buys B&O", "BOB buys 1 B&O")
	reads(t, svc, "BOB buy 2 B&O", "BOB buys 2 B&O")
	reads(t, svc, "BOB buy B&O from IPO", "BOB buys 1 B&O from B&O")
	refuses(t, svc, "BOB buy 1 B&O", "BOB buy B&O 220", "BOB buys 1 B&O")

	svc = game1830(t, "B&O par 67 ALICE", "BOB buy B&O 220")
	refuses(t, svc, "CAROL buy B&O", "CAROL buy B&O 220", "CAROL buys 1 B&O")
	reads(t, svc, "CAROL buy 1 B&O", "CAROL buys 1 B&O")
	reads(t, svc, "CAROL buy B&O 250", "CAROL buy B&O 250") // Bob sells it to Carol

	svc = typedGame(t, "1889 Shikkoku", "player Alice 420", "player Bob 420", "ALICE buy TR 20", "TR par 65 ALICE")
	refuses(t, svc, "BOB buy TR", "already owned by ALICE", "BOB buys 1 TR")
	reads(t, svc, "BOB buys TR", "BOB buys 1 TR")
	reads(t, svc, "TR buy TR 20", "TR buy TR 20")

	// A corporation that redeems its own shares, named like a private.
	svc = typedGame(t, "1846", "player Alice 600", "player Bob 600", "LSL par 112 BOB", "ALICE buys 2 LSL from LSL")
	reads(t, svc, "LSL buy 1 LSL from the bank pool", "LSL buys 1 LSL from POOL")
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
				svc := typedGame(t, variant, "player Alice 5000", "player Bob 5000", "player Carol 5000", "ALICE buy "+name+" 40")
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
	setup := []string{"player Alice 900", "player Bob 900", "ALICE buy BO 220", "BOB buy MH 110", "B&O par 67 ALICE"}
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
