package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/application"
)

// typed1860 is an 1860 game after the auction: Alice has Ryde and the C&N, Bob
// Cowes and the IOW, Carol Yarmouth and Brading.
func typed1860(t *testing.T, more ...string) *application.GameService {
	t.Helper()
	return typedGame(t, "1860", append([]string{
		"player Alice 3000", "player Bob 3000", "player Carol 3000", "buy Ryde ALICE", "BOB buys Cowes for £90",
		"CAROL buy Yarmouth Harbour", "buy BHC CAROL", "ALICE par C&N 74 bid 10", "IOW par 100 BOB",
	}, more...)...)
}

func TestTyped1860Auction(t *testing.T) {
	svc := typedGame(t, "1860", "player Alice 1000", "player Bob 1000")
	refuses(t, svc, "ALICE bids 155 for RYDE", "buy RYDE ALICE 155")
	refuses(t, svc, "ALICE bids 25 on C&N", "C&N par 74 ALICE bid 25")
	refuses(t, svc, "ALICE buys C&N", "C&N has not started", "C&N par 74 ALICE")
	refuses(t, svc, "ALICE buys S&C", "S&C par 54 ALICE")
	reads(t, svc, "ALICE buys the Ryde Pier for £155", "ALICE buy RYDE 155")
	reads(t, svc, "ALICE par C&N at 74 bid 15", "C&N par 74 ALICE bid 15")
	cmd, refusal := svc.Parse("C&N par 74 ALICE 15")
	if refusal != nil {
		t.Fatal(refusal.Message)
	}
	if res := svc.Execute(cmd); res.Success || !strings.Contains(res.Message, "bid 15") {
		t.Errorf("a bare bid: %v %s", res.Success, res.Message)
	}
}

func TestTyped1860StockRound(t *testing.T) {
	svc := typed1860(t)
	if got := svc.GetState().Players["ALICE"].Cash; got != 3000-130-158 {
		t.Errorf("Alice has %d after the auction, want 2712", got)
	}
	for typed, want := range map[string]string{
		"ALICE exchanges RYDE":                 "ALICE exchange RYDE",
		"ALICE exchanges Ryde Pier for 1 IOW":  "ALICE exchange RYDE",
		"ALICE swaps the RPSC for a share":     "ALICE exchange RYDE",
		"exchange Cowes Marina":                "BOB exchange COWES",
		"alice exchange ryde":                  "ALICE exchange RYDE",
		"ALICE sells RYDE":                     "ALICE sells 1 RYDE",
		"ALICE sells Ryde Pier to the bank":    "ALICE sells 1 RYDE",
		"ALICE sells RYDE for £100":            "ALICE sells 1 RYDE @100",
		"BOB buys C&N":                         "BOB buys 1 C&N",
		"bob buys a share of cn from the pool": "BOB buys 1 C&N from POOL",
	} {
		read, refusal := svc.Parse(typed)
		if refusal != nil {
			t.Errorf("%q was refused: %s", typed, refusal.Message)
			continue
		}
		if got := meaning(read); got != meaning(mustParse(t, want)) {
			t.Errorf("%q reads as %s, want %q", typed, got, want)
		}
	}
	refuses(t, svc, "ALICE sells RYDE to BOB", "only sold to the bank")
	refuses(t, svc, "BOB sells RYDE to the bank", "owned by ALICE")
	refuses(t, svc, "ALICE exchange XYZ", "no private company XYZ", "RYDE")
	refuses(t, svc, "C&N exchange RYDE", "Only players")
	refuses(t, svc, "ALICE exchange", "ALICE exchange RYDE")

	// A free share is an exchange in 1860.
	cmd, _ := svc.Parse("BOB buys 1 C&N @0")
	if res := svc.Execute(cmd); res.Success || !strings.Contains(res.Message, "BOB exchange") {
		t.Errorf("a share for nothing: %v %s", res.Success, res.Message)
	}
}

func TestTyped1860OperatingRound(t *testing.T) {
	svc := typed1860(t, "CAROL buys 1 C&N", "ALICE buys 1 C&N", "BOB buys 1 IOW", "CAROL buys 1 C&N",
		"ALICE exchange RYDE", "ALICE buys 1 IOW", "next OR")
	for typed, want := range map[string]string{
		"C&N buys a 2+1":                          "C&N train 2+1",
		"C&N buys 2+1 from the bank for £250":     "C&N train 2+1",
		"CN train 2":                              "CN train 2",
		"C&N train 2 + 1":                         "C&N train 2+1",
		"train 2+1":                               "IOW train 2+1",
		"buy a 2+1 train":                         "IOW train 2+1",
		"C&N buys a 3+2 train from IOW for £250":  "C&N train 3+2 250 from IOW",
		"C&N train 3+2 from IOW for 250":          "C&N train 3+2 250 from IOW",
		"IOW sells a 3+2 to C&N for 250":          "C&N train 3+2 250 from IOW",
		"C&N discards the 2+1":                    "C&N discard 2+1",
		"C&N returns a 2+1 train to the bank":     "C&N discard 2+1",
		"C&N done no route":                       "C&N done noroute",
		"C&N has no route":                        "C&N done noroute",
		"no route":                                "IOW done noroute",
		"C&N revenue 120 subsidy 20 dividend":     "C&N revenue 120 dividend subsidy 20",
		"C&N runs for £120 and pays, subsidy £20": "C&N revenue 120 dividend subsidy 20",
		"C&N revenue 120 keep and 20 subsidy":     "C&N revenue 120 keep subsidy 20",
		"C&N withholds 120 with a subsidy of 20":  "C&N revenue 120 keep subsidy 20",
		"C&N dividends 120 subsidy 20":            "C&N revenue 120 dividend subsidy 20",
		"C&N leases for 80":                       "C&N revenue 80 keep",
		"C&N finished":                            "C&N done",
	} {
		reads(t, svc, typed, want)
	}
	refuses(t, svc, "C&N train 3+3", "2+1 3+2 4+2", "C&N train 2+1")
	refuses(t, svc, "C&N buys 2 trains 2+1", "one at a time")
	refuses(t, svc, "C&N train 2+1 200", "£250", "from <CO>")
	refuses(t, svc, "C&N buys 3+2 from IOW", "agree on a price", "C&N train 3+2 100 from IOW")
	refuses(t, svc, "ALICE buys a 2+1 train", "players do not")
	refuses(t, svc, "IOW sells a 3+2 to the bank", "buys no trains")
	refuses(t, svc, "C&N revenue 120 dividend 20", "not a decision")
	refuses(t, svc, "C&N revenue 120 keep 2 halts", "subsidy 20")
	refuses(t, svc, "C&N done early", "C&N done noroute")
	refuses(t, svc, "C&N leases a train", "C&N revenue 80 keep") // a 2+1: 40 + 2 x 20
}

// 1860 has no half dividend, so the typed help must not offer one; an 1860
// company's buy example names a train instead of a share.
func TestTyped1860Help(t *testing.T) {
	svc := typed1860(t)
	for _, line := range []string{"C&N revenue 120", "C&N revenue 120 somewhat"} {
		if _, refusal := svc.Parse(line); refusal == nil || !strings.Contains(refusal.Message, "keep or dividend") || strings.Contains(refusal.Message, "half") {
			t.Errorf("%q: got %v, want keep or dividend without half", line, refusal)
		}
	}
	if _, refusal := svc.Parse("C&N buys a 2"); refusal == nil || !strings.Contains(refusal.Message, "Example: C&N buys a 2+1") {
		t.Errorf("a company buy example should name a train: %v", refusal)
	}
	if _, refusal := svc.Parse("ALICE buys a 2"); refusal == nil || !strings.Contains(refusal.Message, "Example: ALICE buys 1 ") {
		t.Errorf("a player buy example should still name a share: %v", refusal)
	}
}

// The words of 1860 mean nothing in the other games.
func TestTyped1860WordsElsewhere(t *testing.T) {
	svc := game1830(t)
	for _, line := range []string{"PRR buys a 2+1 train", "PRR has no route", "exchange MH", "PRR returns a 2"} {
		if cmd, refusal := svc.Parse(line); refusal == nil && cmd != nil {
			if res := svc.Execute(cmd); res.Success {
				t.Errorf("%q does something in 1830: %s", line, res.Message)
			}
		}
	}
}
