package application_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
)

// Cases of the 1830/1889 rules review. Numbers in brackets are the rules of the
// 1830 rulebook and of the owner's 1889 edition.

// fourPlayers starts a table with four players of 2000 each.
func fourPlayers(cmds ...string) []string {
	return append([]string{"player ALICE 2000", "player BOB 2000", "player CAT 2000", "player DAN 2000"}, cmds...)
}

func mustPlay(t *testing.T, svc *application.GameService, cmds ...string) *game.Result {
	t.Helper()
	var res *game.Result
	for _, cmd := range cmds {
		var crash string
		if res, crash = execute(svc, cmd); crash != "" || !res.Success {
			t.Fatalf("%q was refused: %s%s", cmd, res.Message, crash)
		}
	}
	return res
}

func TestSecureCountsRivalAndBuyableShares(t *testing.T) {
	tests := []struct {
		name, variant, company string
		cmds                   []string
		want                   bool
	}{
		{"1889 rival can reach 6 against 4", "1889 Shikkoku", "AR",
			[]string{"AR par 65 10 ALICE", "ALICE buys 2 AR from AR", "BOB buys 3 AR from AR"}, false},
		{"5 of 10", "1889 Shikkoku", "AR",
			[]string{"AR par 65 10 ALICE", "ALICE buys 3 AR from AR"}, true},
		{"5 of 10 and a rival", "1830", "PRR",
			[]string{"PRR par 82 10 ALICE", "ALICE buys 3 PRR from PRR", "BOB buys 4 PRR from PRR"}, true},
		{"4 of 10, the rest split over three", "1830", "PRR",
			[]string{"PRR par 82 10 ALICE", "ALICE buys 2 PRR from PRR", "BOB buys 3 PRR from PRR", "CAT buys 2 PRR from PRR"}, true},
		{"4 of 10, two still for sale", "1830", "PRR",
			[]string{"PRR par 82 10 ALICE", "ALICE buys 2 PRR from PRR", "BOB buys 3 PRR from PRR", "CAT buys 1 PRR from PRR"}, false},
		{"split puts ten more up for sale", "1830", "PRR",
			[]string{"PRR par 82 10 ALICE", "ALICE buys 3 PRR from PRR", "PRR split 20"}, false},
		// A short sale puts another share up for sale, so 5 of 10 is not enough
		// in 18USA. Nobody may hold more than 60%.
		{"18USA 5 of 10", "18USA", "PRR",
			[]string{"PRR par 100 10 ALICE", "ALICE buys 5 PRR from PRR", "BOB buys 4 PRR from PRR"}, false},
		{"18USA 6 of 10", "18USA", "PRR",
			[]string{"PRR par 100 10 ALICE", "ALICE buys 6 PRR from PRR"}, true},
		{"18USA 3 of 5", "18USA", "PRR",
			[]string{"PRR par 100 5 ALICE", "ALICE buys 3 PRR from PRR"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, res := playList(t, tt.variant, fourPlayers(tt.cmds...)...)
			if !res.Success {
				t.Fatalf("setup refused: %s", res.Message)
			}
			if got := svc.GetState().Companies[tt.company].Secure; got != tt.want {
				t.Errorf("secure = %v, want %v", got, tt.want)
			}
		})
	}
}

// A save from before the check has the flag wrong: loading corrects it.
func TestSecureCorrectedOnLoad(t *testing.T) {
	svc, _ := playList(t, "1889 Shikkoku", fourPlayers("AR par 65 10 ALICE", "ALICE buys 2 AR from AR", "BOB buys 3 AR from AR")...)
	st := svc.GetState()
	st.Companies["AR"].Secure = true
	loaded := reload(t, st)
	if loaded.Companies["AR"].Secure {
		t.Error("AR is still secure after loading")
	}
}

// reload saves and loads a table.
func reload(t *testing.T, st *game.State) *game.State {
	t.Helper()
	data, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	loaded := &game.State{}
	if err := json.Unmarshal(data, loaded); err != nil {
		t.Fatal(err)
	}
	loaded.Migrate()
	return loaded
}

func TestPrivateSoldBetweenPlayers1830(t *testing.T) {
	svc, _ := playList(t, "1830", fourPlayers("buy M&H ALICE", "next OR", "next SR")...)
	before := svc.GetState().Clone()
	mustPlay(t, svc, "BOB buy M&H 150")
	st := svc.GetState()
	if got := st.Players["ALICE"].Cash - before.Players["ALICE"].Cash; got != 150 {
		t.Errorf("ALICE got %d, want 150", got)
	}
	if got := st.Players["BOB"].Cash - before.Players["BOB"].Cash; got != -150 {
		t.Errorf("BOB paid %d, want 150", -got)
	}
	if st.Players["ALICE"].Income != 0 || st.Players["BOB"].Income != 20 {
		t.Errorf("income ALICE %d, BOB %d, want 0 and 20", st.Players["ALICE"].Income, st.Players["BOB"].Income)
	}
	if st.CertCounts["ALICE"] != 0 || st.CertCounts["BOB"] != 1 {
		t.Errorf("certificates %v, want ALICE 0 and BOB 1", st.CertCounts)
	}
	for _, p := range st.Privates {
		if p.Name == "M&H" && p.Owner != "BOB" {
			t.Errorf("M&H belongs to %s", p.Owner)
		}
	}
	// It is no turn of its own: it happens during the buyer's or seller's turn.
	if st.NextSRPlayer != before.NextSRPlayer || st.PriorityDeal != before.PriorityDeal {
		t.Errorf("the turn moved from %s to %s", before.NextSRPlayer, st.NextSRPlayer)
	}
}

func TestPrivateBetweenPlayersRefused(t *testing.T) {
	bought := func(cmds ...string) []string { return fourPlayers(append([]string{"buy M&H ALICE"}, cmds...)...) }
	for name, cmds := range map[string][]string{
		"first stock round":   bought("BOB buy M&H 150"),
		"own private":         bought("next OR", "next SR", "ALICE buy M&H 150"),
		"without a price":     bought("next OR", "next SR", "BOB buy M&H"),
		"not enough cash":     bought("next OR", "next SR", "BOB buy M&H 2001"),
		"nobody buys a train": bought("next OR", "BOB buy M&H 150"),
		"closed":              bought("next OR", "next SR", "closeprivates", "BOB buy M&H 150"),
		"auction starter":     bought("next OR", "next SR", "BOB buy M&H 150 by CAT"),
	} {
		t.Run(name, func(t *testing.T) { refusedUnchanged(t, "1830", cmds...) })
	}
	// 1889 7.3.1 and 8.8: only corporations buy privates from players. The other
	// rulebooks say the same.
	for variant, private := range map[string]string{"1889 Shikkoku": "MF", "1846": "MS", "1849": "SCE", "18USA": "P14"} {
		t.Run(variant, func(t *testing.T) {
			refusedUnchanged(t, variant, fourPlayers("ALICE buy "+private, "next OR", "next SR", "BOB buy "+private+" 50")...)
		})
	}
}

// 6.6.3: the president may sell privates to pay for a train.
func TestPrivateSoldForTrainMoney1830(t *testing.T) {
	svc, _ := playList(t, "1830", fourPlayers("buy M&H ALICE", "PRR par 67 ALICE", "ALICE buys 4 PRR from PRR", "next OR")...)
	mustPlay(t, svc, "BOB buy M&H 0")
	for _, p := range svc.GetState().Privates {
		if p.Name == "M&H" && p.Owner != "BOB" {
			t.Errorf("M&H belongs to %s", p.Owner)
		}
	}
}

func TestValueKeepsOrPicksNearestCell(t *testing.T) {
	soldOut := fourPlayers("PRR par 82 10 ALICE", "ALICE buys 4 PRR from PRR", "BOB buys 4 PRR from PRR")
	svc, _ := playList(t, "1830", soldOut...)
	pos := svc.GetState().Companies["PRR"].MarketPos
	mustPlay(t, svc, "PRR value 82")
	if got := svc.GetState().Companies["PRR"].MarketPos; got != pos {
		t.Errorf("the token moved from %d to %d", pos, got)
	}
	mustPlay(t, svc, "next OR")
	if got := svc.GetState().Companies["PRR"].Value; got != 90 {
		t.Errorf("sold out at 82: %d, want 90", got)
	}

	// The nearest cell is the one with the fewest rows plus columns from the
	// token; among equals the higher one.
	for _, tt := range []struct{ par, value, price, row, col string }{
		{"82", "90", "90", "1", "6"}, // R1C6 and R2C7 are one step away
		{"82", "60", "60", "2", "2"}, // R2C2 and R3C3 are four steps away, R0C0 is eight
		{"82", "85", "82", "2", "6"}, // no 85: the next lower price, where it stands
		{"67", "82", "82", "2", "6"}, // R2C6, R3C7 and R4C8 are three steps away, R0C4 is seven
		{"67", "65", "65", "5", "5"}, // the first 65 from the top is R2C3
	} {
		svc, _ := playList(t, "1830", fourPlayers("PRR par "+tt.par+" 10 ALICE")...)
		mustPlay(t, svc, "PRR value "+tt.value)
		comp := svc.GetState().Companies["PRR"]
		row, col := game.GridCoords(comp.MarketPos)
		if got := fmt.Sprint(comp.Value, row, col); got != fmt.Sprintf("%s %s %s", tt.price, tt.row, tt.col) {
			t.Errorf("from %s to %s: %s, want %s R%sC%s", tt.par, tt.value, got, tt.price, tt.row, tt.col)
		}
	}
}

// Correcting a price to what it already is does not send the company behind
// another one that stands on the same price.
func TestValueUnchangedKeepsOperatingPlace(t *testing.T) {
	svc, _ := playList(t, "1830", fourPlayers("PRR par 82 ALICE", "NYC par 82 BOB", "ALICE buys 4 PRR from PRR",
		"BOB buys 4 NYC from NYC", "PRR value 82", "next OR")...)
	if got := svc.GetState().ActiveCompany; got != "PRR" {
		t.Errorf("%s operates first, want PRR", got)
	}
}

// 1830 4.3, 1889 7.3: a player over a limit must sell first. The table is the
// authority, so the command is carried out and says so.
func TestOverLimitReminder(t *testing.T) {
	for _, tt := range []struct{ variant, company, other, par, low string }{
		{"1830", "PRR", "NYC", "67", "39"},
		{"1889 Shikkoku", "AR", "IR", "65", "30"},
	} {
		t.Run(tt.variant, func(t *testing.T) {
			// Above 60%: ALICE buys a seventh share while the token is in the
			// orange area, and the price then goes up again.
			c := tt.company
			svc, _ := playList(t, tt.variant, fourPlayers(c+" par "+tt.par+" ALICE", "ALICE buys 4 "+c+" from "+c,
				tt.other+" par "+tt.par+" BOB", c+" value "+tt.low, "ALICE buys 1 "+c+" from "+c)...)
			if got := svc.GetState().OverHolding["ALICE"]; len(got) != 0 {
				t.Errorf("orange area: over the holding limit with %v", got)
			}
			mustPlay(t, svc, c+" value "+tt.par)
			if got := svc.GetState().OverHolding["ALICE"]; len(got) != 1 || got[0] != c {
				t.Errorf("over the holding limit: %v, want %s", got, c)
			}
			want := "ALICE must sell first: 7 of 10 " + c + " is over the 60% limit"
			if res := mustPlay(t, svc, "ALICE pass"); !hasEffect(res, want) {
				t.Errorf("pass: %q, want %q", res.Effects, want)
			}
			if res := mustPlay(t, svc, "ALICE buys 1 "+tt.other+" from "+tt.other); !hasEffect(res, want) {
				t.Errorf("buys: %q, want %q", res.Effects, want)
			}
			if res := mustPlay(t, svc, "BOB pass"); hasEffect(res, "must sell first") {
				t.Errorf("BOB is within the limits: %q", res.Effects)
			}
			mustPlay(t, svc, "next OR", "next SR", "ALICE sells 1 "+c, c+" value "+tt.par)
			if got := svc.GetState().OverHolding["ALICE"]; len(got) != 0 {
				t.Errorf("after the sale: still over the limit with %v", got)
			}
			if res := mustPlay(t, svc, "ALICE pass"); hasEffect(res, "must sell first") {
				t.Errorf("after the sale: %q", res.Effects)
			}
		})
	}
}

func TestOverCertificateLimitReminder(t *testing.T) {
	// Six players may hold 11 certificates (1830). ALICE has 5 + 5 + 1 of
	// companies that count, and 2 of one in the yellow area.
	svc, _ := playList(t, "1830", "player ALICE 5000", "player BOB 500", "player CAT 500", "player DAN 500", "player EVE 500", "player FAY 500",
		"PRR par 67 ALICE", "ALICE buys 4 PRR from PRR", "NYC par 67 ALICE", "ALICE buys 4 NYC from NYC", "CPR par 67 ALICE",
		"B&O par 67 BOB", "B&O value 60", "ALICE buys 2 B&O from B&O")
	want := "ALICE must sell first: 13 certificates, the limit is 11"
	if res := mustPlay(t, svc, "ALICE pass"); hasEffect(res, "must sell first") {
		t.Errorf("within the limit: %q", res.Effects)
	}
	mustPlay(t, svc, "B&O value 67")
	if res := mustPlay(t, svc, "ALICE pass"); !hasEffect(res, want) {
		t.Errorf("pass: %q, want %q", res.Effects, want)
	}
}

// 1846, 1849 and 18USA keep their own wording: no reminder there.
func TestNoSellFirstReminderElsewhere(t *testing.T) {
	svc, _ := playList(t, "18USA", fourPlayers("PRR par 100 10 ALICE", "ALICE buys 6 PRR from PRR")...)
	svc.GetState().AddShares("ALICE", "PRR", 1)
	if res := mustPlay(t, svc, "ALICE pass"); hasEffect(res, "must sell first") {
		t.Errorf("18USA: %q", res.Effects)
	}
}

func TestOperatingRoundSaleKeepsPresident(t *testing.T) {
	// 1889 8.7.6: no president's certificate may change hands, whichever
	// company it is of and whoever operates.
	for _, company := range []string{"AR", "IR"} {
		refusedUnchanged(t, "1889 Shikkoku", fourPlayers("AR par 65 ALICE", "ALICE buys 2 AR from AR", "BOB buys 4 AR from AR",
			"IR par 65 ALICE", "ALICE buys 2 IR from IR", "BOB buys 4 IR from IR", "next OR", "ALICE sells 1 "+company)...)
	}
	// As long as nobody takes over, the sale is fine, and so it is in a stock
	// round.
	setup := fourPlayers("AR par 65 ALICE", "ALICE buys 3 AR from AR", "BOB buys 4 AR from AR")
	svc, _ := playList(t, "1889 Shikkoku", append(setup, "next OR", "ALICE sells 1 AR")...)
	if got := svc.GetState().Companies["AR"].President; got != "ALICE" {
		t.Errorf("AR's president is %s", got)
	}
	refusedUnchanged(t, "1889 Shikkoku", append(setup, "next OR", "ALICE sells 2 AR")...)
	svc, res := playList(t, "1889 Shikkoku", append(setup, "next OR", "next SR", "ALICE sells 2 AR")...)
	if got := svc.GetState().Companies["AR"].President; !res.Success || got != "BOB" {
		t.Errorf("stock round: AR's president is %s: %s", got, res.Message)
	}

	// 1830 6.6.3: only the railroad without a train keeps its president. PRR
	// operates first.
	setup = fourPlayers("PRR par 82 ALICE", "ALICE buys 2 PRR from PRR", "BOB buys 4 PRR from PRR",
		"NYC par 67 ALICE", "ALICE buys 2 NYC from NYC", "BOB buys 4 NYC from NYC", "next OR")
	refusedUnchanged(t, "1830", append(setup, "ALICE sells 1 PRR")...)
	svc, res = playList(t, "1830", append(setup, "ALICE sells 1 NYC")...)
	if got := svc.GetState().Companies["NYC"].President; !res.Success || got != "BOB" {
		t.Errorf("NYC's president is %s: %s", got, res.Message)
	}
}

func TestCompaniesDoNotTradeShares(t *testing.T) {
	for _, tt := range []struct{ variant, a, b string }{{"1830", "PRR", "C&O"}, {"1889 Shikkoku", "AR", "IR"}} {
		setup := fourPlayers(tt.a+" par 67 ALICE", "ALICE buys 4 "+tt.a+" from "+tt.a, tt.b+" par 67 BOB")
		if tt.variant != "1830" {
			setup = fourPlayers(tt.a+" par 65 ALICE", "ALICE buys 4 "+tt.a+" from "+tt.a, tt.b+" par 65 BOB")
		}
		for _, cmd := range []string{
			tt.a + " buys 1 " + tt.b + " from " + tt.b,
			tt.a + " buys 1 " + tt.a + " from " + tt.a,
			tt.a + " sells 4 " + tt.a,
		} {
			refusedUnchanged(t, tt.variant, append(append([]string{}, setup...), cmd)...)
			refusedUnchanged(t, tt.variant, append(append([]string{}, setup...), "next OR", "next SR", cmd)...)
		}
	}
}

func TestCorporations1830(t *testing.T) {
	const unknown = "not an official"
	for _, name := range []string{"PRR", "NYC", "CPR", "B&O", "C&O", "ERIE", "NYNH", "NNH", "B&M"} {
		svc, res := playList(t, "1830", fourPlayers(name+" par 67 ALICE")...)
		if !res.Success || hasEffect(res, unknown) {
			t.Errorf("%s: %s %q", name, res.Message, res.Effects)
		}
		want := name
		if name == "NNH" {
			want = "NYNH"
		}
		if comp := svc.GetState().Companies[want]; comp == nil || comp.Color == "" {
			t.Errorf("%s: no company %s with a colour", name, want)
		}
	}
	for _, name := range []string{"IC", "LV"} {
		if _, res := playList(t, "1830", fourPlayers(name+" par 67 ALICE")...); !hasEffect(res, unknown) {
			t.Errorf("%s is no 1830 corporation: %q", name, res.Effects)
		}
	}
	// NNH also works for a started NYNH.
	svc, _ := playList(t, "1830", fourPlayers("NYNH par 67 ALICE")...)
	mustPlay(t, svc, "BOB buys 2 NNH from NNH")
	if got := svc.GetState().GetSharesHeld("BOB", "NYNH"); got != 2 {
		t.Errorf("BOB holds %d NYNH, want 2", got)
	}
}

// Saves with the old names keep loading, with the colours they had.
func TestOld1830NamesLoad(t *testing.T) {
	svc, _ := playList(t, "1830", fourPlayers("IC par 67 ALICE", "LV par 67 BOB")...)
	st := svc.GetState()
	st.Companies["IC"].Color, st.Companies["IC"].TextColor = "#4A5A5A", "#FFFFFF"
	loaded := reload(t, st)
	if got := loaded.Companies["IC"]; got == nil || got.Color != "#4A5A5A" || got.President != "ALICE" {
		t.Errorf("IC after loading: %+v", got)
	}
	if got := loaded.GetSharesHeld("BOB", "LV"); got != 2 {
		t.Errorf("BOB holds %d LV, want 2", got)
	}
}

// TestLeavingPresidentTieGoesClockwise: when a player leaves, equal holders are
// counted clockwise from the seat that became free (1830 4.4).
func TestLeavingPresidentTieGoesClockwise(t *testing.T) {
	for _, tc := range []struct{ variant, company, par string }{{"1830", "PRR", "82"}, {"1889 Shikkoku", "AR", "80"}} {
		svc, _ := playList(t, tc.variant, "player AMY 2000", "player BOB 2000", "player CARL 2000", "player DAN 2000",
			tc.company+" par "+tc.par+" 10 CARL", "CARL buys 3 "+tc.company+" from "+tc.company,
			"AMY buys 2 "+tc.company+" from "+tc.company, "DAN buys 2 "+tc.company+" from "+tc.company, "remove CARL")
		if got := svc.GetState().Companies[tc.company].President; got != "DAN" {
			t.Errorf("%s: president: got %q, want DAN", tc.variant, got)
		}
	}
}
