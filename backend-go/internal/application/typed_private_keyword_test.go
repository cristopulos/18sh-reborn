package application_test

import (
	"encoding/json"
	"strings"
	"testing"

	"18sh-backend/internal/application"
)

// The optional word `private` right after buy/buys/sell/sells always means
// the private, and buy/buys mean the same in a private trade.
func TestTypedPrivateKeywordForms(t *testing.T) {
	t.Run("private only name keeps working and undo restores", func(t *testing.T) {
		svc := typedGame(t, "1830", "player Alice 900", "player Bob 900", "player Carol 900")
		before := tableJSON(svc.GetState())
		res, crash := execute(svc, "ALICE buy private SVNRR 20")
		if crash != "" || !res.Success {
			t.Fatalf("ALICE buy private SVNRR 20: %+v %s", res, crash)
		}
		if p := svc.GetState().GetPrivate("SVN"); p == nil || p.Owner != "ALICE" || p.SoldFor != 20 {
			t.Fatalf("SVN after keyword purchase: %+v", p)
		}
		res, crash = execute(svc, "undo")
		if crash != "" || !res.Success || tableJSON(svc.GetState()) != before {
			t.Fatalf("undo did not restore the table: %+v %s", res, crash)
		}
		res, crash = execute(svc, "ALICE buys private SVNRR 20")
		if crash != "" || !res.Success {
			t.Fatalf("ALICE buys private SVNRR 20: %+v %s", res, crash)
		}
		if p := svc.GetState().GetPrivate("SVN"); p == nil || p.Owner != "ALICE" || p.SoldFor != 20 {
			t.Fatalf("SVN after buys keyword purchase: %+v", p)
		}
	})

	t.Run("18USA global buy with keyword and starter", func(t *testing.T) {
		svc := typedGame(t, "18USA", "player Alice 5000", "player Bob 5000", "player Carol 5000")
		res, crash := execute(svc, "buy private P14 5 by BOB")
		if crash != "" || !res.Success {
			t.Fatalf("buy private P14 5 by BOB: %+v %s", res, crash)
		}
		if p := svc.GetState().GetPrivate("P14"); p == nil || p.Owner != "ALICE" || p.SoldFor != 5 {
			t.Fatalf("P14 after global keyword purchase: %+v", p)
		}
		svc = typedGame(t, "1830", "player Alice 900", "player Bob 900")
		res, crash = execute(svc, "buy private B&O ALICE")
		if crash != "" || !res.Success {
			t.Fatalf("buy private B&O ALICE: %+v %s", res, crash)
		}
		if p := svc.GetState().GetPrivate("B&O"); p == nil || p.Owner != "ALICE" || p.SoldFor != 220 {
			t.Fatalf("B&O after global private purchase: %+v", p)
		}
	})

	t.Run("1830 shared B&O keyword is always the private", func(t *testing.T) {
		svc := typedGame(t, "1830", "player Alice 900", "player Bob 900", "B&O par 67 ALICE")
		before := tableJSON(svc.GetState())
		for _, line := range []string{"ALICE buy B&O 220", "ALICE buys B&O", "ALICE buy B&O"} {
			res, crash := execute(svc, line)
			if crash != "" || res.Success {
				t.Fatalf("%q must be refused, got %+v %s", line, res, crash)
			}
			if after := tableJSON(svc.GetState()); after != before {
				t.Errorf("%q changed the table: %s", line, firstDifference(before, after))
			}
			for _, want := range []string{"both a private and a railroad", "ALICE buy private B&O 220", "ALICE buys 1 B&O"} {
				if !strings.Contains(res.Message, want) {
					t.Errorf("%q refusal %q should say %q", line, res.Message, want)
				}
			}
		}
		// The private line offered by the refusal works.
		res, crash := execute(svc, "ALICE buy private B&O 220")
		if crash != "" || !res.Success {
			t.Fatalf("suggested private line: %+v %s", res, crash)
		}
		if p := svc.GetState().GetPrivate("B&O"); p == nil || p.Owner != "ALICE" || p.SoldFor != 220 {
			t.Fatalf("B&O private: %+v", p)
		}
		// A count before the name still means shares, also with @ and from.
		reads(t, svc, "ALICE buy 1 B&O", "ALICE buys 1 B&O")
		reads(t, svc, "ALICE buys 1 B&O @67 from IPO", "ALICE buys 1 B&O @67 from B&O")
		reads(t, svc, "ALICE sells 1 B&O", "ALICE sells 1 B&O")
		res, crash = execute(svc, "ALICE buys private B&O 220")
		if crash == "" && res.Success {
			t.Fatal("B&O private was already owned by ALICE; buying it again must be refused")
		}
	})

	t.Run("1889 shared TR and its private ID", func(t *testing.T) {
		svc := typedGame(t, "1889 Shikkoku", "player Alice 2000", "player Bob 2000", "player Carol 2000")
		before := tableJSON(svc.GetState())
		res, crash := execute(svc, "ALICE buy TR 20")
		if crash != "" || res.Success {
			t.Fatalf("ALICE buy TR 20 must be refused, got %+v %s", res, crash)
		}
		if after := tableJSON(svc.GetState()); after != before {
			t.Errorf("refused TR line changed the table: %s", firstDifference(before, after))
		}
		for _, want := range []string{"both a private and a railroad", "ALICE buy private TR 20", "ALICE buys 1 TR"} {
			if !strings.Contains(res.Message, want) {
				t.Errorf("TR refusal %q should say %q", res.Message, want)
			}
		}
		res, crash = execute(svc, "ALICE buys private TR 20")
		if crash != "" || !res.Success {
			t.Fatalf("ALICE buys private TR 20: %+v %s", res, crash)
		}
		if p := svc.GetState().GetPrivate("TR"); p == nil || p.Owner != "ALICE" || p.SoldFor != 20 {
			t.Fatalf("TR private: %+v", p)
		}

		// The private's own ID TR-PRIV is not a railroad name, so it needs no keyword.
		svc = typedGame(t, "1889 Shikkoku", "player Alice 2000", "player Bob 2000", "TR par 65 10 BOB")
		res, crash = execute(svc, "ALICE buys TR-PRIV 20")
		if crash != "" || !res.Success {
			t.Fatalf("ALICE buys TR-PRIV 20: %+v %s", res, crash)
		}
		if p := svc.GetState().GetPrivate("TR"); p == nil || p.Owner != "ALICE" {
			t.Fatalf("TR private bought by ID: %+v", p)
		}
	})

	t.Run("company buys a shared private with keyword and source", func(t *testing.T) {
		// 1830: the BO private can never be sold to a corporation; the keyword
		// must reach that rule instead of buying shares.
		svc := typedGame(t, "1830", "player Alice 900", "player Bob 900", "ALICE buy private B&O 220",
			"PRR par 67 10 BOB", "BOB buys 1 PRR from PRR", "BOB buys 1 PRR from PRR",
			"BOB buys 1 PRR from PRR", "BOB buys 1 PRR from PRR")
		before := tableJSON(svc.GetState())
		res, crash := execute(svc, "PRR buys private B&O 200 from ALICE")
		if crash != "" || res.Success {
			t.Fatalf("PRR buys private B&O 200 from ALICE must be refused as the private, got %+v %s", res, crash)
		}
		if !strings.Contains(res.Message, "cannot be sold to a corporation") {
			t.Errorf("company shared private refusal: %q", res.Message)
		}
		if after := tableJSON(svc.GetState()); after != before {
			t.Errorf("refused company private purchase changed the table: %s", firstDifference(before, after))
		}

		// 1889: a floated TR corporation buys the TR private with `buys`,
		// `private` and `from`.
		svc = typedGame(t, "1889 Shikkoku", "player Alice 2000", "player Bob 2000", "ALICE buy private TR 20",
			"TR par 65 10 BOB", "BOB buys 1 TR from TR", "BOB buys 1 TR from TR", "BOB buys 1 TR from TR")
		res, crash = execute(svc, "TR buys private TR 40 from ALICE")
		if crash != "" || !res.Success {
			t.Fatalf("TR buys private TR 40 from ALICE: %+v %s", res, crash)
		}
		if p := svc.GetState().GetPrivate("TR"); p == nil || p.Owner != "TR" || p.SoldFor != 40 {
			t.Fatalf("TR private after company purchase: %+v", p)
		}
	})

	t.Run("private sold between players and sell keyword", func(t *testing.T) {
		svc := typedGame(t, "1830", "player Alice 2000", "player Bob 2000",
			"ALICE buy private B&O 110", "next OR", "next SR")
		before := tableJSON(svc.GetState())
		res, crash := execute(svc, "ALICE sells B&O to BOB 150")
		if crash != "" || res.Success {
			t.Fatalf("shared sell without private must be refused, got %+v %s", res, crash)
		}
		if after := tableJSON(svc.GetState()); after != before {
			t.Errorf("refused shared sell changed the table: %s", firstDifference(before, after))
		}
		for _, want := range []string{"both a private and a railroad", "ALICE sell private B&O", "ALICE sells 1 B&O"} {
			if !strings.Contains(res.Message, want) {
				t.Errorf("sell refusal %q should say %q", res.Message, want)
			}
		}
		res, crash = execute(svc, "BOB buys private B&O 150")
		if crash != "" || !res.Success {
			t.Fatalf("BOB buys private B&O 150: %+v %s", res, crash)
		}
		if p := svc.GetState().GetPrivate("B&O"); p == nil || p.Owner != "BOB" || p.SoldFor != 150 {
			t.Fatalf("B&O after resale: %+v", p)
		}
		res, crash = execute(svc, "undo")
		if crash != "" || !res.Success {
			t.Fatalf("undo resale: %+v %s", res, crash)
		}
		res, crash = execute(svc, "ALICE sells private B&O to BOB 150")
		if crash != "" || !res.Success {
			t.Fatalf("ALICE sells private B&O to BOB 150: %+v %s", res, crash)
		}
		if p := svc.GetState().GetPrivate("B&O"); p == nil || p.Owner != "BOB" || p.SoldFor != 150 {
			t.Fatalf("B&O after keyword sell: %+v", p)
		}
	})

	t.Run("player named private keeps working", func(t *testing.T) {
		svc := typedGame(t, "1830", "player Alice 900", "player Bob 900", "player PRIVATE 900", "PRR par 67 10 BOB")
		res, crash := execute(svc, "PRIVATE buys private B&O 220")
		if crash != "" || !res.Success {
			t.Fatalf("PRIVATE buys private B&O 220: %+v %s", res, crash)
		}
		if p := svc.GetState().GetPrivate("B&O"); p == nil || p.Owner != "PRIVATE" || p.SoldFor != 220 {
			t.Fatalf("B&O owned by player PRIVATE: %+v", p)
		}
		res, crash = execute(svc, "PRIVATE buys 1 PRR from PRR")
		if crash != "" || !res.Success {
			t.Fatalf("PRIVATE buys 1 PRR: %+v %s", res, crash)
		}
		res, crash = execute(svc, "PRIVATE cash +10")
		if crash != "" || !res.Success {
			t.Fatalf("PRIVATE cash +10: %+v %s", res, crash)
		}
	})

	t.Run("old save with old logged text keeps its state", func(t *testing.T) {
		svc := typedGame(t, "1830", "player Alice 900", "player Bob 900", "ALICE buy private B&O 220")
		data, err := json.Marshal(svc.GetState())
		if err != nil {
			t.Fatal(err)
		}
		var save map[string]any
		if err := json.Unmarshal(data, &save); err != nil {
			t.Fatal(err)
		}
		// A save whose log carries the old typed line must not be parsed again.
		if log, ok := save["log"].([]any); ok && len(log) > 0 {
			if entry, ok := log[len(log)-1].(map[string]any); ok {
				entry["command"] = "ALICE buy B&O 220"
				entry["summary"] = "ALICE buys B&O for $220"
			}
		}
		data, err = json.Marshal(save)
		if err != nil {
			t.Fatal(err)
		}
		loaded, err := application.LoadGame("old", &memoryStore{data: data})
		if err != nil {
			t.Fatal(err)
		}
		if p := loaded.GetState().GetPrivate("B&O"); p == nil || p.Owner != "ALICE" || p.SoldFor != 220 {
			t.Fatalf("loaded old save lost the private: %+v", p)
		}
		res, crash := execute(loaded, "ALICE buy B&O 220")
		if crash != "" || res.Success {
			t.Fatalf("old line typed now must be refused, got %+v %s", res, crash)
		}
	})
}
