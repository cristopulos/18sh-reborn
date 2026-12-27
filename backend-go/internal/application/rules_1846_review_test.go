package application_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
)

var four1846 = []string{"player AMY 400", "player BOB 400", "player CARL 400", "player DAN 400"}

func price(t *testing.T, svc *application.GameService, company string, want int) {
	t.Helper()
	if got := svc.GetState().Companies[company].Value; got != want {
		t.Errorf("%s price: got %d, want %d", company, got, want)
	}
}

func isActive(t *testing.T, svc *application.GameService, want string) {
	t.Helper()
	if got := svc.GetState().ActiveCompany; got != want {
		t.Errorf("active company: got %q, want %q (order %v)", got, want, svc.GetState().ORQueue)
	}
}

// Test1846RemovedAtSetup (2.3, 6.62): `close` takes a corporation out before
// play. The certificate limit already counts without it.
func Test1846RemovedAtSetup(t *testing.T) {
	svc, res := playList(t, "1846", append(slices.Clone(four1846), "close b&o", "close PRR")...)
	if !res.Success || !res.StateChanged {
		t.Fatalf("close PRR: %+v", res)
	}
	if got := strings.Join(svc.GetState().RemovedCorps, " "); got != "B&O PRR" {
		t.Errorf("removed: got %q, want B&O PRR", got)
	}
	if again, _ := execute(svc, "close PRR"); !again.Success || again.StateChanged {
		t.Errorf("a second close must change nothing: %+v", again)
	}
	for _, cmd := range []string{"PRR par 100 10 AMY", "BO par 100 10 AMY"} {
		if refused, _ := execute(svc, cmd); refused.Success {
			t.Errorf("%q was accepted", cmd)
		}
	}
	for _, c := range game.UnfloatedColoredCompanies("1846", svc.GetState()) {
		if c.Ticker == "PRR" || c.Ticker == "B&O" {
			t.Errorf("%s must not be offered", c.Ticker)
		}
	}

	saved, err := json.Marshal(svc.GetState())
	if err != nil {
		t.Fatal(err)
	}
	var loaded game.State
	if err := json.Unmarshal(saved, &loaded); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(loaded.RemovedCorps, " "); got != "B&O PRR" {
		t.Errorf("after loading: got %q, want B&O PRR", got)
	}

	svc.Undo()
	if got := strings.Join(svc.GetState().RemovedCorps, " "); got != "B&O" {
		t.Errorf("after undo: got %q, want B&O", got)
	}
	if again, _ := execute(svc, "PRR par 100 10 AMY"); !again.Success {
		t.Errorf("PRR is back in the game: %s", again.Message)
	}
	execute(svc, "AMY buys 2 PRR from PRR")
	if got := svc.GetState().CertLimit; got != 12 {
		t.Errorf("4 players: limit %d, want 12", got)
	}
}

// Test1846CloseAtSetupOnly: removing a corporation that never started is a
// setup step; once a corporation has parred or the first stock round is over,
// the command is refused and changes nothing.
func Test1846CloseAtSetupOnly(t *testing.T) {
	// The draft belongs to setup and keeps working before any par.
	svc, res := playList(t, "1846", append(slices.Clone(four1846), "buy BIG4 CARL", "close PRR")...)
	if !res.Success {
		t.Fatalf("close PRR after the draft: %s", res.Message)
	}
	if got := strings.Join(svc.GetState().RemovedCorps, " "); got != "PRR" {
		t.Fatalf("removed at setup after draft: %q, want PRR", got)
	}

	// After the first par.
	svc, _ = playList(t, "1846", append(slices.Clone(four1846), "GT par 100 10 AMY")...)
	before := tableJSON(svc.GetState())
	r, _ := execute(svc, "close PRR")
	if r.Success {
		t.Fatal("close PRR after a par was accepted")
	}
	if !strings.Contains(r.Message, "before play starts") {
		t.Errorf("refusal %q should say it can only be done before play starts", r.Message)
	}
	if tableJSON(svc.GetState()) != before {
		t.Error("the refused close changed the table")
	}

	// First stock round over without any par.
	svc, _ = playList(t, "1846", append(slices.Clone(four1846), "next OR", "next SR")...)
	before = tableJSON(svc.GetState())
	if r, _ = execute(svc, "close PRR"); r.Success {
		t.Fatal("close PRR after the first stock round was accepted")
	} else if !strings.Contains(r.Message, "before play starts") {
		t.Errorf("refusal %q should say it can only be done before play starts", r.Message)
	}
	if tableJSON(svc.GetState()) != before {
		t.Error("the refused close changed the table")
	}
}

// TestCloseStillNeedsACompanyElsewhere: only 1846 removes corporations at setup.
func TestCloseStillNeedsACompanyElsewhere(t *testing.T) {
	refusedUnchanged(t, "1830", "player AMY 800", "player BOB 800", "close PRR")
	refusedUnchanged(t, "1846", "player AMY 800", "player BOB 800", "close XYZ")
}

// Test1846IndependentLeavesThroughTheGame (6.92, 8): the map learns who took
// over an Independent Railroad, or that it closed unbought.
func Test1846IndependentLeavesThroughTheGame(t *testing.T) {
	svc, _ := playList(t, "1846", append(slices.Clone(four1846),
		"buy MS AMY", "buy BIG4 BOB", "GT par 100 10 AMY", "AMY buys 2 GT from GT", "next OR", "GT buy MS 60")...)
	want := []game.Takeover{{Company: "MS", By: "GT"}}
	if got := svc.GetState().Takeovers; !slices.Equal(got, want) {
		t.Errorf("bought: got %v, want %v", got, want)
	}
	if res, _ := execute(svc, "closeprivates"); !res.Success {
		t.Fatal(res.Message)
	}
	want = append(want, game.Takeover{Company: "BIG4"})
	if got := svc.GetState().Takeovers; !slices.Equal(got, want) {
		t.Errorf("phase III: got %v, want %v", got, want)
	}
}

// Test1846DraftKeepsPriorityDeal (2.1, 4.1A): the private draft does not
// change who starts.
func Test1846DraftKeepsPriorityDeal(t *testing.T) {
	for _, by := range []string{"", " by BOB"} {
		svc, _ := playList(t, "1846", "player AMY 400", "player BOB 400", "player CARL 400",
			"buy BIG4 CARL", "buy C&WI BOB", "buy MS AMY"+by)
		s := svc.GetState()
		if s.NextSRPlayer != "AMY" || s.PriorityDeal != "AMY" {
			t.Errorf("draft%s: next %q, priority %q, want AMY for both", by, s.NextSRPlayer, s.PriorityDeal)
		}
	}
	// Auctions elsewhere: play goes on to the starter's left.
	svc, _ := playList(t, "1830", "player AMY 800", "player BOB 800", "player CARL 800", "buy SVN CARL by AMY")
	if got := svc.GetState().NextSRPlayer; got != "BOB" {
		t.Errorf("1830 auction started by AMY: next %q, want BOB", got)
	}
}

// Test1846DoneWithoutRevenueWithholds (6.75): no payout, one column left. The
// company counts as operated, so other holders may sell.
func Test1846DoneWithoutRevenueWithholds(t *testing.T) {
	start := append(slices.Clone(four1846), "GT par 60 10 AMY", "AMY buys 2 GT from GT", "BOB buys 1 GT from GT")
	svc, _ := playList(t, "1846", append(start, "next OR", "GT done")...)
	price(t, svc, "GT", 50)
	for _, cmd := range []string{"next OR", "GT done"} {
		execute(svc, cmd)
	}
	price(t, svc, "GT", 40)
	execute(svc, "next SR")
	if res, _ := execute(svc, "BOB sells 1 GT"); !res.Success {
		t.Errorf("GT has operated, BOB may sell: %s", res.Message)
	}

	t.Run("not after a decision", func(t *testing.T) {
		for cmd, want := range map[string]int{
			"GT revenue 100 keep":     50,
			"GT revenue 100 dividend": 70,
			"GT revenue 100 half":     60,
			"GT dividends 100":        70,
			"GT halfdividends 100":    60,
		} {
			svc, _ := playList(t, "1846", append(slices.Clone(start), "next OR", cmd)...)
			after := svc.GetState().Companies["GT"].Value
			if after != want {
				t.Errorf("%s: price %d, want %d", cmd, after, want)
			}
			execute(svc, "GT done")
			price(t, svc, "GT", after)
		}
	})
	t.Run("not outside an operating round", func(t *testing.T) {
		svc, _ := playList(t, "1846", append(slices.Clone(start), "GT done")...)
		price(t, svc, "GT", 60)
	})
	t.Run("closes at $0", func(t *testing.T) {
		svc, _ := playList(t, "1846", append(slices.Clone(start), "next OR", "GT value 10", "GT done")...)
		if svc.GetState().Companies["GT"] != nil || svc.GetState().ClosedCorps != 1 {
			t.Errorf("GT must close: closed corporations %d", svc.GetState().ClosedCorps)
		}
		svc.Undo()
		price(t, svc, "GT", 10)
	})
}

// TestDoneWithoutRevenueWithholdsIn1830And1889 (1830 4.5, 1889 8.6.2).
func TestDoneWithoutRevenueWithholdsIn1830And1889(t *testing.T) {
	svc, _ := playList(t, "1889 Shikkoku", "player ALICE 600", "player BOB 600",
		"AR par 100 10 ALICE", "ALICE buys 3 AR from AR", "next OR", "AR done")
	price(t, svc, "AR", 90)

	svc, _ = playList(t, "1830", "player ALICE 1200", "player BOB 1200",
		"PRR par 100 10 ALICE", "ALICE buys 4 PRR from PRR", "next OR", "PRR done")
	price(t, svc, "PRR", 90)
}

// TestDividendsCountAsOperated: `dividends` and `halfdividends` are a revenue
// decision like `revenue`.
func TestDividendsCountAsOperated(t *testing.T) {
	for _, cmd := range []string{"GT dividends 100", "GT halfdividends 100"} {
		svc, _ := playList(t, "1846", append(slices.Clone(four1846),
			"GT par 60 10 AMY", "AMY buys 2 GT from GT", "BOB buys 1 GT from GT", "next OR", cmd)...)
		if gt := svc.GetState().Companies["GT"]; !gt.Operated || gt.LastRevenue != 100 {
			t.Errorf("%s: operated %v, last revenue %d", cmd, gt.Operated, gt.LastRevenue)
		}
		execute(svc, "next SR")
		if res, _ := execute(svc, "BOB sells 1 GT"); !res.Success {
			t.Errorf("%s: BOB may sell: %s", cmd, res.Message)
		}
	}
}

// TestPriceMoveResortsCompaniesToGo: a price change during an operating round
// alters the order of the companies still to go (1846 6.88, 1849 10, 1830 6.0).
func TestPriceMoveResortsCompaniesToGo(t *testing.T) {
	t.Run("1846", func(t *testing.T) {
		svc, _ := playList(t, "1846", "player AMY 2000", "player BOB 2000", "player CARL 2000",
			"NYC par 100 10 BOB", "BOB buys 2 NYC from NYC",
			"GT par 80 10 AMY", "AMY buys 3 GT from GT",
			"IC par 70 10 CARL", "CARL buys 2 IC from IC",
			"next OR", "NYC revenue 50 dividend", "GT revenue 40 dividend", "IC revenue 40 dividend",
			"next OR", "NYC revenue 50 dividend", "AMY sells 1 GT", "NYC done")
		price(t, svc, "NYC", 100)
		price(t, svc, "GT", 70)
		price(t, svc, "IC", 70)
		isActive(t, svc, "IC")
	})
	t.Run("1849", func(t *testing.T) {
		svc, _ := playList(t, "1849", "player A 1500", "player B 1500", "player C 1500",
			"AFG par 100 A", "ATA par 100 B", "CTL par 68 C",
			"A buys 1 AFG from AFG", "B buys 3 AFG from AFG", "A buys 3 ATA from ATA", "next OR",
			"AFG revenue 0 keep", "AFG done", "ATA revenue 0 keep", "ATA done", "CTL revenue 100 dividend", "CTL done",
			"next SR", "next OR", "A sells 3 ATA", "AFG done")
		price(t, svc, "CTL", 77)
		price(t, svc, "ATA", 68)
		isActive(t, svc, "CTL")
	})
	t.Run("1830", func(t *testing.T) {
		svc, _ := playList(t, "1830", "player ALICE 2000", "player BOB 2000", "player CAROL 2000",
			"PRR par 100 10 ALICE", "ALICE buys 4 PRR from PRR",
			"NYC par 90 10 BOB", "BOB buys 1 NYC from NYC", "ALICE buys 3 NYC from NYC",
			"C&O par 82 10 CAROL", "CAROL buys 4 C&O from C&O",
			"next OR", "PRR revenue 0 keep", "ALICE sells 2 NYC", "PRR done")
		price(t, svc, "NYC", 76)
		isActive(t, svc, "C&O")
		svc.Undo()
		isActive(t, svc, "PRR")
	})
}

// Test1846CloseOfUnprintedCompany (5.4, 8.1): the limit counts the printed
// corporations; a closed one is out of the game.
func Test1846CloseOfUnprintedCompany(t *testing.T) {
	svc, _ := playList(t, "1846", "player AMY 2000", "player BOB 2000", "player CARL 2000",
		"XYZ par 60 10 AMY", "AMY buys 2 XYZ from XYZ", "PRR par 60 10 BOB", "BOB buys 2 PRR from PRR", "close XYZ")
	if got := svc.GetState().CertLimit; got != 14 {
		t.Errorf("limit after closing XYZ: %d, want 14", got)
	}
	execute(svc, "BO par 60 10 CARL") // typed without the punctuation
	if res, _ := execute(svc, "close B&O"); !res.Success || len(svc.GetState().RemovedCorps) != 0 || svc.GetState().CertLimit != 11 {
		t.Errorf("close B&O: %+v, removed %v, limit %d", res, svc.GetState().RemovedCorps, svc.GetState().CertLimit)
	}
	svc.Undo()
	execute(svc, "close PRR")
	if got := svc.GetState().CertLimit; got != 11 {
		t.Errorf("limit after closing PRR: %d, want 11", got)
	}
	before := tableJSON(svc.GetState())
	if res, _ := execute(svc, "PRR par 60 10 BOB"); res.Success {
		t.Error("a closed corporation cannot start again")
	}
	if tableJSON(svc.GetState()) != before {
		t.Error("the refused par changed the table")
	}
}

// Test1846LeavingPresidentTieGoesClockwise (5.24).
func Test1846LeavingPresidentTieGoesClockwise(t *testing.T) {
	svc, _ := playList(t, "1846", append(slices.Clone(four1846), "GT par 40 10 CARL", "CARL buys 3 GT from GT",
		"AMY buys 2 GT from GT", "DAN buys 2 GT from GT", "remove CARL")...)
	if got := svc.GetState().Companies["GT"].President; got != "DAN" {
		t.Errorf("president: got %q, want DAN", got)
	}
	if got := strings.Join(svc.GetState().TurnOrder, " "); got != "AMY BOB DAN" {
		t.Errorf("seats: got %q", got)
	}
}

// Test1846BankFollowsRoster: a preset bank fits the players who start the
// game; a size set by hand stays.
func Test1846BankFollowsRoster(t *testing.T) {
	bank := func(want int, cmds ...string) {
		t.Helper()
		svc, _ := playList(t, "18USA", cmds...)
		if got := svc.GetState().BankSize; got != want {
			t.Errorf("%v: bank %d, want %d", cmds, got, want)
		}
	}
	early := append(slices.Clone(four1846[:3]), "variant 1846", four1846[3])
	bank(7500, early...)
	bank(6500, append(slices.Clone(early), "remove DAN")...)
	bank(9000, append(slices.Clone(early), "player EVE 400")...)
	bank(8000, append([]string{"banksize 8000"}, early...)...)
	bank(8000, append(slices.Clone(four1846[:3]), "variant 1846", "banksize 8000", four1846[3],
		"GT par 40 10 AMY", "AMY buys 2 GT from GT")...)
	bank(7500, append(slices.Clone(early), "GT par 40 10 AMY", "AMY buys 2 GT from GT", "remove DAN")...)
}

// Test1846ReadmeCrisisSteps plays the README's steps for a forced share issue
// (6.86) and a bankruptcy (7.11 to 7.13).
func Test1846ReadmeCrisisSteps(t *testing.T) {
	svc, _ := playList(t, "1846", "player AMY 1000", "player BOB 1000", "player CARL 1000",
		"GT par 100 10 AMY", "AMY buys 5 GT from GT", "BOB buys 1 GT from GT",
		"IC par 80 10 BOB", "BOB buys 2 IC from IC", "AMY buys 1 IC from IC", "next OR")
	s := svc.GetState()
	cash, limit := s.Companies["GT"].Cash, s.CertLimit
	for _, cmd := range []string{"GT value 80", "GT sells 2 GT"} { // two shares: 100 -> 90 -> 80, paid at 70
		if res, _ := execute(svc, cmd); !res.Success {
			t.Fatalf("%s: %s", cmd, res.Message)
		}
	}
	if got := s.Companies["GT"].Cash - cash; got != 140 {
		t.Errorf("forced issue of two shares brought %d, want 140", got)
	}

	amy := s.Players["AMY"].Cash
	for _, cmd := range []string{fmt.Sprintf("AMY give %d to GT", amy), "remove AMY", "GT cash +480"} { // 5 GT at 80, 1 IC at 80
		if res, _ := execute(svc, cmd); !res.Success {
			t.Fatalf("%s: %s", cmd, res.Message)
		}
	}
	price(t, svc, "GT", 80)
	price(t, svc, "IC", 80)
	if got := s.Companies["GT"].Cash; got != cash+140+amy+480 {
		t.Errorf("GT treasury %d, want %d", got, cash+140+amy+480)
	}
	if got := s.GetPoolShares("GT"); got != 7 {
		t.Errorf("GT in the pool: %d, want 7", got)
	}
	if s.Companies["GT"].President != "" || s.CertLimit != limit {
		t.Errorf("president %q, limit %d (was %d)", s.Companies["GT"].President, s.CertLimit, limit)
	}
	execute(svc, "next SR")
	if res, _ := execute(svc, "BOB buys 1 GT"); !res.Success {
		t.Fatal(res.Message)
	}
	if got := s.Companies["GT"].President; got != "BOB" {
		t.Errorf("BOB reaches 20%%: president %q", got)
	}
}
