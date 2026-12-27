package application_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
)

// Saves written by the version before the rules review of 1830, 1846 and 1889
// lack some markers. fromOldSave loads the game as if that version had saved
// it: without them, and with the changes the test asks for.
func fromOldSave(t *testing.T, svc *application.GameService, change func(save map[string]any)) *application.GameService {
	t.Helper()
	data, err := json.Marshal(svc.GetState())
	if err != nil {
		t.Fatal(err)
	}
	save := map[string]any{}
	if err := json.Unmarshal(data, &save); err != nil {
		t.Fatal(err)
	}
	delete(save, "bankSetBy")
	delete(save, "takeovers")
	if marks, ok := save["saleBundles"].(map[string]any); ok {
		for key := range marks {
			if strings.HasPrefix(key, "revdecision|") || strings.HasPrefix(key, "top|") {
				delete(marks, key)
			}
		}
	}
	if change != nil {
		change(save)
	}
	if data, err = json.Marshal(save); err != nil {
		t.Fatal(err)
	}
	loaded, err := application.LoadGame("old", &memoryStore{data: data})
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

func threeRich(cmds ...string) []string {
	return append([]string{"player A 2000", "player B 2000", "player C 2000"}, cmds...)
}

func TestOldSaveDoneAfterRevenue(t *testing.T) {
	setup1846 := threeRich("GT par 100 10 A", "A buys 3 GT from GT", "B buys 2 GT from GT", "PRR par 90 10 B", "B buys 2 PRR from PRR", "next OR")
	setup1830 := threeRich("PRR par 90 A", "A buys 4 PRR from PRR", "NYC par 100 B", "B buys 4 NYC from NYC", "next OR")
	setup1889 := threeRich("AR par 90 A", "A buys 4 AR from AR", "IR par 100 B", "B buys 4 IR from IR", "next OR")
	for _, c := range []struct {
		name, variant, company, other string
		setup                         []string
	}{
		{"1846 revenue", "1846", "PRR", "GT", append(slices.Clone(setup1846), "PRR revenue 100 dividend")},
		{"1846 kept", "1846", "PRR", "GT", append(slices.Clone(setup1846), "PRR revenue 100 keep")},
		{"1846 dividends", "1846", "PRR", "GT", append(slices.Clone(setup1846), "PRR dividends 100")},
		{"1846 halfdividends", "1846", "PRR", "GT", append(slices.Clone(setup1846), "PRR halfdividends 100")},
		{"1830 revenue", "1830", "NYC", "PRR", append(slices.Clone(setup1830), "NYC revenue 100 dividend")},
		{"1830 dividends", "1830", "NYC", "PRR", append(slices.Clone(setup1830), "NYC dividends 100")},
		{"1889 revenue", "1889 Shikkoku", "IR", "AR", append(slices.Clone(setup1889), "IR revenue 100 dividend")},
		{"1889 dividends", "1889 Shikkoku", "IR", "AR", append(slices.Clone(setup1889), "IR dividends 100")},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, res := playList(t, c.variant, c.setup...)
			if !res.Success {
				t.Fatal(res.Message)
			}
			want, other := svc.GetState().Companies[c.company].Value, svc.GetState().Companies[c.other].Value

			loaded := fromOldSave(t, svc, nil)
			mustPlay(t, loaded, c.company+" done")
			price(t, loaded, c.company, want)
			mustPlay(t, loaded, c.other+" done") // it recorded no revenue
			if got := loaded.GetState().Companies[c.other].Value; got >= other {
				t.Errorf("%s did not run: price %d, was %d", c.other, got, other)
			}

			// Without the log nobody can tell: the price stays.
			loaded = fromOldSave(t, svc, func(save map[string]any) { delete(save, "log") })
			mustPlay(t, loaded, c.company+" done", c.other+" done")
			price(t, loaded, c.company, want)
			price(t, loaded, c.other, other)

			// The next operating round starts afresh.
			loaded = fromOldSave(t, svc, nil)
			mustPlay(t, loaded, "next OR", c.company+" done")
			if got := loaded.GetState().Companies[c.company].Value; got >= want {
				t.Errorf("next round: %s stays at %d", c.company, got)
			}

			// An undone revenue does not count.
			mustPlay(t, svc, "undo")
			before := svc.GetState().Companies[c.company].Value
			loaded = fromOldSave(t, svc, nil)
			mustPlay(t, loaded, c.company+" done")
			if got := loaded.GetState().Companies[c.company].Value; got >= before {
				t.Errorf("undone revenue: %s stays at %d", c.company, got)
			}
		})
	}
}

func TestOldSaveOrderExample1846(t *testing.T) {
	svc, _ := playList(t, "1846", threeRich("GT par 100 10 A", "A buys 3 GT from GT", "B buys 2 GT from GT",
		"PRR par 90 10 B", "B buys 2 PRR from PRR", "next OR", "PRR revenue 100 dividend")...)
	price(t, svc, "PRR", 100)
	loaded := fromOldSave(t, svc, nil)
	mustPlay(t, loaded, "PRR done")
	price(t, loaded, "PRR", 100)
}

func TestOldSaveBankByHand(t *testing.T) {
	bank := func(svc *application.GameService, want int) {
		t.Helper()
		if got := svc.GetState().BankSize; got != want {
			t.Errorf("bank %d, want %d", got, want)
		}
	}
	for _, players := range [][]string{nil, {"player A 400"}, {"player A 400", "player B 400", "player C 400"}} {
		svc, _ := playList(t, "1846", append(players, "banksize 9000")...)
		loaded := fromOldSave(t, svc, nil)
		mustPlay(t, loaded, "player D 400", "player E 400")
		bank(loaded, 9000)
	}
	// The preset still follows the players.
	svc, _ := playList(t, "1846", "player A 400", "player B 400", "variant 1846")
	loaded := fromOldSave(t, svc, func(save map[string]any) { save["bankSize"] = 7000 })
	mustPlay(t, loaded, "player C 400")
	bank(loaded, 6500)
	// So it does with one player left, and after a loss during play.
	mustPlay(t, loaded, "remove B", "remove C")
	if got := fromOldSave(t, loaded, nil).GetState().BankSetBy; got != "" {
		t.Errorf("one player left: bank set by %q", got)
	}
	svc, _ = playList(t, "1846", threeRich("variant 1846", "GT par 100 10 A", "A buys 2 GT from GT", "remove C")...)
	if got := fromOldSave(t, svc, nil).GetState().BankSetBy; got != "" {
		t.Errorf("after a bankruptcy: bank set by %q", got)
	}
}

func TestOldSaveDraft1846(t *testing.T) {
	draft := threeRich("buy BIG4 C 40", "buy C&WI B 60", "buy MS A 60")
	turn := func(svc *application.GameService, want string) {
		t.Helper()
		if s := svc.GetState(); s.NextSRPlayer != want || s.PriorityDeal != want {
			t.Errorf("next %q, priority %q, want %q", s.NextSRPlayer, s.PriorityDeal, want)
		}
	}
	moved := func(save map[string]any) { save["nextSRPlayer"], save["priorityDeal"] = "B", "B" }
	svc, _ := playList(t, "1846", draft...)
	turn(fromOldSave(t, svc, moved), "A")
	svc, _ = playList(t, "1846", append(slices.Clone(draft), "order C A B")...)
	turn(fromOldSave(t, svc, moved), "C")

	// Play has begun, or the save does not tell: it stays.
	svc, _ = playList(t, "1846", append(slices.Clone(draft), "GT par 100 10 A", "A buys 2 GT from GT")...)
	turn(fromOldSave(t, svc, moved), "B")
	svc, _ = playList(t, "1846", append(slices.Clone(draft), "A pass")...)
	if got := fromOldSave(t, svc, nil).GetState(); got.NextSRPlayer != "B" || got.PriorityDeal != "A" {
		t.Errorf("after a pass: next %q, priority %q", got.NextSRPlayer, got.PriorityDeal)
	}
	svc, _ = playList(t, "1846", draft...)
	turn(fromOldSave(t, svc, func(save map[string]any) { moved(save); delete(save, "log") }), "B")
	svc, _ = playList(t, "1846", append(slices.Clone(draft), "next OR", "next SR")...)
	turn(fromOldSave(t, svc, moved), "B")
}

func TestOldSaveTopPriceByMistake1862(t *testing.T) {
	setup := threeRich("ECR par 100 A bid 0", "A buys 2 ECR", "ENR par 100 B bid 0", "B buys 2 ENR", "next OR")
	for _, c := range []struct {
		name          string
		before, after []string
		over          bool
	}{
		{"corrected", []string{"ECR value 1000"}, []string{"ECR value 100", "ECR done"}, false},
		{"not corrected", []string{"ECR value 1000"}, []string{"ENR value 90"}, true},
		{"reached", []string{"ECR value 900", "ECR revenue 9000 dividend"}, []string{"ENR value 90"}, true},
		{"reached, fell, another corrected", []string{"ECR value 900", "ECR revenue 9000 dividend", "A sells 3 ECR", "ENR value 1000"}, []string{"ENR value 90"}, true},
		{"reached and fell", []string{"ECR value 900", "ECR revenue 9000 dividend", "A sells 3 ECR"}, []string{"ECR value 90"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, res := playList(t, "1862", append(slices.Clone(setup), c.before...)...)
			if !res.Success || !svc.GetState().EndgameTriggered {
				t.Fatalf("setup: %s, triggered %v", res.Message, svc.GetState().EndgameTriggered)
			}
			loaded := fromOldSave(t, svc, nil)
			mustPlay(t, loaded, append(c.after, "next SR")...)
			if got := loaded.GetState().GameOver; got != c.over {
				t.Errorf("game over: %v, want %v", got, c.over)
			}
		})
	}
}

// TestOldSave1862StandingAtTop: before the per-company mark, a company
// standing on the top cell still counts as having reached it; correcting
// another company's value must not cancel that end of the game.
func TestOldSave1862StandingAtTop(t *testing.T) {
	setup := threeRich("ECR par 100 A bid 0", "A buys 2 ECR", "ENR par 100 B bid 0", "B buys 2 ENR", "next OR")
	for _, c := range []struct {
		name   string
		before []string
		change func(map[string]any)
	}{
		{"at top", []string{"ECR value 900", "ECR revenue 9000 dividend"}, nil},
		{"at top, no endgame flag", []string{"ECR value 900", "ECR revenue 9000 dividend"}, func(save map[string]any) { delete(save, "endgame") }},
		{"at top after another fell back", []string{
			"ENR value 900", "ENR revenue 9000 dividend", "B sells 3 ENR",
			"ECR value 900", "ECR revenue 9000 dividend",
		}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, res := playList(t, "1862", append(slices.Clone(setup), c.before...)...)
			if !res.Success {
				t.Fatalf("setup: %s", res.Message)
			}
			loaded := fromOldSave(t, svc, c.change)
			mustPlay(t, loaded, "ENR value 1000", "ENR value 90", "next SR")
			if !loaded.GetState().GameOver {
				t.Error("game over: false, want true (ECR stands on the top cell)")
			}
		})
	}
}

// TestOldSaveClosedCompanyPrivate1849: a private owned by a closed company
// leaves the game on load, matching closing (1849 11).
func TestOldSaveClosedCompanyPrivate1849(t *testing.T) {
	svc, res := playList(t, "1849", "player A 1500", "player B 1500", "player C 1500",
		"corporder AFG ATA CTL", "A buy SCE", "AFG par 100 A", "phase 6H", "next OR",
		"AFG buy SCE 30", "close AFG")
	if !res.Success {
		t.Fatalf("setup: %s", res.Message)
	}
	loaded := fromOldSave(t, svc, func(save map[string]any) {
		for _, raw := range save["privates"].([]any) {
			p := raw.(map[string]any)
			if p["name"] == "SCE" {
				p["closed"] = false
				p["owner"] = "AFG"
				delete(p, "incomeRemoved")
			}
		}
	})
	sce := loaded.GetState().GetPrivate("SCE")
	if sce == nil || !sce.Closed {
		t.Fatalf("SCE should be closed on load: %+v", sce)
	}
	if sce.Owner != "" {
		t.Errorf("SCE owner: %q, want empty", sce.Owner)
	}
}

func TestOldSaveTopPriceByMistake1849(t *testing.T) {
	svc, _ := playList(t, "1849", "player A 1500", "player B 1500", "player C 1500", "corporder AFG ATA CTL IFT RCS",
		"AFG par 100 A", "A buys 1 AFG from AFG", "next OR", "AFG value 377")
	loaded := fromOldSave(t, svc, nil)
	mustPlay(t, loaded, "AFG value 100", "AFG done", "next SR")
	if loaded.GetState().GameOver {
		t.Error("the corrected price ended the game")
	}
}

func TestOldSaveIndependentBought(t *testing.T) {
	svc, _ := playList(t, "1846", threeRich("buy MS A 60", "buy BIG4 B 40", "GT par 100 10 A", "A buys 2 GT from GT", "next OR", "GT buy MS 60")...)
	want := []game.Takeover{{Company: "MS", By: "GT"}}
	if got := svc.GetState().Takeovers; !slices.Equal(got, want) {
		t.Fatalf("takeovers %v", got)
	}
	loaded := fromOldSave(t, svc, nil)
	if got := loaded.GetState().Takeovers; !slices.Equal(got, want) {
		t.Errorf("takeovers after loading %v, want %v", got, want)
	}
}
