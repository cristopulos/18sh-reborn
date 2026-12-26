package application_test

import (
	"encoding/json"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/testutil"
)

// TestEndgameCellTrigger verifies the synthetic `e` cell: a price landing on it
// sets the endgame flag and a `current_or` profile ends the game at the next
// round transition.
func TestEndgameCellTrigger(t *testing.T) {
	game.RegisterGridMarket("test-endgame-grid", [][]game.GridCell{
		{
			{Value: 10, Zones: game.CellZones{Par: true}},
			{Value: 20, Zones: game.CellZones{Endgame: true}},
		},
	})
	game.RegisterRulesProfile("test-endgame", game.RulesProfile{
		Market: game.MarketRules{
			Type:             game.MarketGrid,
			Layout:           "test-endgame-grid",
			DividendRule:     game.DividendRuleSimpleUp,
			WithholdSpaces:   1,
			SaleMode:         game.SaleModePerShare,
			SaleDropPerShare: 1,
			MinPar:           10,
			MaxPar:           10,
			ParPrices:        []int{10},
		},
		Float:         game.FloatRules{Mode: game.FloatFull, Percent: 50, AutoFloatOnBuy: true},
		Certs:         game.CertRules{Rule: game.CertRuleNone},
		EndgameTiming: "current_or",
		Presets:       game.Presets{DefaultShareSize: 10},
	})

	// The broadcast layout exposes the endgame zone.
	layout := game.ProfileFor("test-endgame").BuildMarketLayout()
	if layout == nil || len(layout.Rows) != 1 || len(layout.Rows[0]) != 2 {
		t.Fatalf("synthetic layout: got %+v", layout)
	}
	if layout.Rows[0][1].Zone != "endgame" {
		t.Errorf("layout zone: want endgame, got %q", layout.Rows[0][1].Zone)
	}

	repo := persistence.NewRepository(t.TempDir())
	svc := application.NewGameService("endgame", "test-endgame", repo)
	exec := func(cmd string) {
		t.Helper()
		if r := svc.Execute(mustParse(t, cmd)); !r.Success {
			t.Fatalf("%q failed: %s", cmd, r.Message)
		}
	}

	exec("player Alice 1000")
	exec("player Bob 1000")
	exec("PRR par 10")
	exec("Alice buys 6 PRR @10 from PRR")
	if !svc.GetState().Companies["PRR"].Floated {
		t.Fatal("synthetic company must float at 50%")
	}
	if svc.GetState().EndgameTriggered {
		t.Fatal("the endgame flag must start unset")
	}

	// A $10 payout at price $10 moves 1 right onto the e cell.
	exec("PRR revenue 10 dividend")
	if !svc.GetState().EndgameTriggered {
		t.Fatalf("the e cell must set the endgame flag (pos %v)", svc.GetState().Companies["PRR"].MarketPos)
	}

	// current_or: the game ends at the next round transition.
	res := svc.Execute(mustParse(t, "next OR"))
	if !res.Success {
		t.Fatalf("next OR failed: %s", res.Message)
	}
	state := svc.GetState()
	if !state.GameOver {
		t.Error("the game must end at the end of the current OR set")
	}
	if len(state.FinalScores) != 2 {
		t.Errorf("expected final scores for 2 players, got %v", state.FinalScores)
	}
}

// TestDownPer10SaleMovement verifies the `:down_per_10` sale mode floors the
// percentage, so a 5% share does not move the price.
func TestDownPer10SaleMovement(t *testing.T) {
	per10 := game.RulesProfile{
		Market: game.MarketRules{
			Type:             game.MarketGrid,
			Layout:           "1889-grid",
			SaleMode:         game.SaleModePer10Percent,
			SaleDropPerShare: 1,
		},
	}
	start := game.GridPos(0, 0) // $75

	// 3 of 20 shares = 15% → floor(15/10) = 1 row down.
	if pos, moved := per10.SalePosition(start, 3, 20, false); !moved || pos != game.GridPos(1, 0) {
		t.Errorf("15%% bundle: want (1,0), moved; got %v moved=%v", pos, moved)
	}
	// 2 of 20 = 10% → 1 row down.
	if pos, moved := per10.SalePosition(start, 2, 20, false); !moved || pos != game.GridPos(1, 0) {
		t.Errorf("10%% bundle: want (1,0), moved; got %v moved=%v", pos, moved)
	}
	// 1 of 20 = 5% → floor(5/10) = 0 → no movement.
	if pos, moved := per10.SalePosition(start, 1, 20, false); moved || pos != start {
		t.Errorf("5%% bundle must not move, got %v moved=%v", pos, moved)
	}

	// per_share treats every share as one move (1830/1889 behavior).
	perShare := game.RulesProfile{
		Market: game.MarketRules{
			Type:             game.MarketGrid,
			Layout:           "1889-grid",
			SaleMode:         game.SaleModePerShare,
			SaleDropPerShare: 1,
		},
	}
	if pos, moved := perShare.SalePosition(start, 3, 20, false); !moved || pos != game.GridPos(3, 0) {
		t.Errorf("per_share 3 shares: want (3,0), got %v", pos)
	}
	if pos, moved := perShare.SalePosition(start, 1, 20, false); !moved || pos != game.GridPos(1, 0) {
		t.Errorf("per_share 1 share: want (1,0), got %v", pos)
	}
}

// TestMustSellInBlocksFlagWiring pins the flag per profile.
func TestMustSellInBlocksFlagWiring(t *testing.T) {
	cases := []struct {
		variant string
		want    bool
	}{
		{"1889 Shikkoku", false},
		{"1830", false},
		{"1846", false}, // repeat sales of the same corporation are allowed
		{"18USA", false},
	}
	for _, c := range cases {
		if got := game.ProfileFor(c.variant).Market.MustSellInBlocks; got != c.want {
			t.Errorf("%s MustSellInBlocks: want %v, got %v", c.variant, c.want, got)
		}
	}
}

// TestSaleModeWiring pins the sale-movement mode per profile.
func TestSaleModeWiring(t *testing.T) {
	cases := []struct {
		variant string
		want    game.SaleMode
	}{
		{"1889 Shikkoku", game.SaleModePerShare},
		{"1830", game.SaleModePerShare},
		{"1846", game.SaleModePresidentBlock},
		{"18USA", game.SaleModeNone},
	}
	for _, c := range cases {
		if got := game.ProfileFor(c.variant).Market.SaleMode; got != c.want {
			t.Errorf("%s SaleMode: want %q, got %q", c.variant, c.want, got)
		}
	}
}

// TestProfileCurrencyBroadcast verifies the per-profile currency in the state
// and in the rulesProfile payload.
func TestProfileCurrencyBroadcast(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1889 Shikkoku")
	if got := tc.State().Currency; got != game.CurrencyYen {
		t.Errorf("state currency: want ¥, got %q", got)
	}

	raw, err := json.Marshal(tc.State())
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	summary := payload["rulesProfile"].(map[string]interface{})
	if summary["currency"] != "¥" {
		t.Errorf("rulesProfile currency: want ¥, got %v", summary["currency"])
	}

	// 1830 uses dollars.
	tc2 := testutil.NewContext(t)
	tc2.Execute("variant 1830")
	summary2 := marshalState(t, tc2)["rulesProfile"].(map[string]interface{})
	if summary2["currency"] != "$" {
		t.Errorf("1830 currency: want $, got %v", summary2["currency"])
	}

	// Tracker variants keep the default currency and omit the field.
	tc3 := testutil.NewContext(t)
	tc3.Execute("variant 18Mex")
	summary3 := marshalState(t, tc3)["rulesProfile"].(map[string]interface{})
	if _, ok := summary3["currency"]; ok {
		t.Errorf("tracker variants must not broadcast a currency, got %v", summary3["currency"])
	}
	if got := tc3.State().Currency; got != game.CurrencyDollar {
		t.Errorf("tracker currency: want $ default, got %q", got)
	}
}
