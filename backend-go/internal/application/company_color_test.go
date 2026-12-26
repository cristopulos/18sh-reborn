package application_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/testutil"
)

// TestCanonicalCompanyColorOnFloat18USA verifies companies get the canonical
// ticker colors of their variant when they float.
func TestCanonicalCompanyColorOnFloat18USA(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")

	tc.Execute("PRR par 100")
	tc.Execute("PRR float 0 10")
	prr := tc.State().Companies["PRR"]
	if prr.Color != "#9ACD32" || prr.TextColor != "#3D3D3D" {
		t.Errorf("PRR colors: want #9ACD32/#3D3D3D, got %q/%q", prr.Color, prr.TextColor)
	}

	tc.Execute("ATSF par 100")
	tc.Execute("ATSF float 0 10")
	atsf := tc.State().Companies["ATSF"]
	if atsf.Color != "#7090c9" || atsf.TextColor != "#FFFFFF" {
		t.Errorf("ATSF colors: want #7090c9/#FFFFFF, got %q/%q", atsf.Color, atsf.TextColor)
	}

	// Legacy aliases resolve to their official company's colors.
	tc.Execute("GNR par 100")
	tc.Execute("GNR float 0 10")
	gnColor := game.GetVariantColors("18USA")["GN"].Background
	if got := tc.State().Companies["GNR"].Color; got != gnColor {
		t.Errorf("GNR alias color: got %q, want GN color %q", got, gnColor)
	}

	// The colors are part of the broadcast company record.
	if prr.Color == "" || prr.TextColor == "" {
		t.Error("company colors must be present on the broadcast company record")
	}
}

// TestCompanyColorFallbackForUnknownTicker verifies unknown tickers keep an
// empty color so the frontend falls back to its own table.
func TestCompanyColorFallbackForUnknownTicker(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")
	tc.Execute("ZZZ par 100")
	tc.Execute("ZZZ float 0 10")
	if comp := tc.State().Companies["ZZZ"]; comp.Color != "" || comp.TextColor != "" {
		t.Errorf("unknown ticker must have no canonical color, got %q/%q", comp.Color, comp.TextColor)
	}

	// Tracker-mode float path with an unknown ticker behaves the same way.
	tc2 := testutil.NewContext(t)
	tc2.Execute("variant 18Mex")
	tc2.Execute("player Alice 1000")
	tc2.Execute("XYZ float 420 10")
	if comp := tc2.State().Companies["XYZ"]; comp.Color != "" {
		t.Errorf("unknown tracker-mode ticker must have no color, got %q", comp.Color)
	}
}

// TestCompanyColorSurvivesUndoAndSaveLoad verifies the colors are persisted,
// cloned by undo snapshots and re-stamped on legacy saves.
func TestCompanyColorSurvivesUndoAndSaveLoad(t *testing.T) {
	dir := t.TempDir()
	repo := persistence.NewRepository(dir)
	svc := application.NewGameService("colortest", "18USA", repo)

	exec := func(cmd string) {
		t.Helper()
		if r := svc.Execute(mustParse(t, cmd)); !r.Success {
			t.Fatalf("%q failed: %s", cmd, r.Message)
		}
	}

	exec("player Alice 5000")
	exec("PRR par 100")
	exec("PRR float 0 10")
	exec("Alice buys 2 PRR @100 from PRR")

	if got := svc.GetState().Companies["PRR"].Color; got != "#9ACD32" {
		t.Fatalf("PRR color after float: got %q", got)
	}

	// Undo restores a snapshot that still carries the color.
	if r := svc.Execute(mustParse(t, "undo")); !r.Success {
		t.Fatalf("undo failed: %s", r.Message)
	}
	if got := svc.GetState().Companies["PRR"].Color; got != "#9ACD32" {
		t.Errorf("color lost on undo: got %q", got)
	}

	// The persisted save stores the color field…
	saved, err := os.ReadFile(filepath.Join(dir, "colortest.json"))
	if err != nil {
		t.Fatalf("read save: %v", err)
	}
	if !strings.Contains(string(saved), `"color": "#9ACD32"`) {
		t.Errorf("save file does not persist the company color:\n%s", string(saved))
	}

	// …and a reload keeps it.
	loaded, err := application.LoadGame("colortest", repo)
	if err != nil {
		t.Fatalf("load save: %v", err)
	}
	comp := loaded.GetState().Companies["PRR"]
	if comp.Color != "#9ACD32" || comp.TextColor != "#3D3D3D" {
		t.Errorf("color lost on load: %q/%q", comp.Color, comp.TextColor)
	}
}

// TestLegacySaveGetsCanonicalColors verifies the migration stamps colors onto
// companies from saves that predate the field.
func TestLegacySaveGetsCanonicalColors(t *testing.T) {
	dir := t.TempDir()
	legacy := `{
  "gameName": "legacycolors",
  "gameVariant": "18USA",
  "players": {"ALICE": {"name": "ALICE", "cash": 5000}},
  "companies": {
    "PRR": {"name": "PRR", "cash": 0, "value": 100, "shareSize": 10, "marketPos": 21, "par": 100, "floated": true}
  },
  "shares": [{"owner": "POOL", "company": "PRR", "count": 10}],
  "bankSize": 12000
}`
	if err := os.WriteFile(filepath.Join(dir, "legacycolors.json"), []byte(legacy), 0644); err != nil {
		t.Fatalf("write legacy save: %v", err)
	}

	svc, err := application.LoadGame("legacycolors", persistence.NewRepository(dir))
	if err != nil {
		t.Fatalf("load legacy save: %v", err)
	}
	comp := svc.GetState().Companies["PRR"]
	if comp.Color != "#9ACD32" || comp.TextColor != "#3D3D3D" {
		t.Errorf("legacy company was not colorized: %q/%q", comp.Color, comp.TextColor)
	}
}

// TestVariantColorReassignment verifies a company whose ticker exists in the
// new variant's table is re-stamped (domain-level, used by `variant`).
func TestVariantColorReassignment(t *testing.T) {
	state := game.NewState("recolor", "1846")
	state.AddCompany(&entity.Company{Name: "PRR", ShareSize: 10})
	if !state.AssignVariantColor(state.Companies["PRR"]) {
		t.Fatal("PRR should match the 1846 palette")
	}
	if got := state.Companies["PRR"].Color; got != "#C45C5C" {
		t.Fatalf("1846 PRR color: got %q", got)
	}

	// A company outside the new palette keeps its existing color.
	state.AddCompany(&entity.Company{Name: "GT", ShareSize: 10})
	state.AssignVariantColor(state.Companies["GT"])

	state.GameVariant = "18USA"
	state.RefreshRulesProfile()
	if !state.AssignVariantColor(state.Companies["PRR"]) {
		t.Fatal("PRR should match the 18USA palette")
	}
	if got := state.Companies["PRR"].Color; got != "#9ACD32" {
		t.Errorf("PRR was not recolored for 18USA: got %q", got)
	}
	if got := state.Companies["GT"].Color; got != "#D9A066" {
		t.Errorf("GT (not in the 18USA palette) must keep its 1846 color, got %q", got)
	}
}

// TestTrackerModeVariantColorAssignment verifies tracker-mode variants keep
// their classic float semantics while still stamping canonical colors.
func TestTrackerModeVariantColorAssignment(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18Mex")
	tc.Execute("player Alice 1000")
	tc.Execute("NRM float 420 10")
	tc.Assert().
		CompanyCash("NRM", 420).
		CompanyValue("NRM", 0) // still manual: no market in tracker mode
	if comp := tc.State().Companies["NRM"]; comp.Color != "#7A9A5A" || comp.TextColor != "#FFFFFF" {
		t.Errorf("tracker-mode canonical color: got %q/%q", comp.Color, comp.TextColor)
	}

	// A second tracker company gets its own palette color (18Mex CPR).
	tc2 := testutil.NewContext(t)
	tc2.Execute("variant 18Mex")
	tc2.Execute("player Alice 1000")
	tc2.Execute("CPR float 100 10")
	if comp := tc2.State().Companies["CPR"]; comp.Color != "#B55A5A" {
		t.Errorf("18Mex CPR canonical color: got %q", comp.Color)
	}
}

// TestEngineSpellingAliasesGetColors pins the engine-logo spellings (NW, GR,
// AT&SF — the asset names/printed forms the tobymao engine uses) resolving to
// their corporation's colors, and that a genuinely unknown ticker warns the
// operator about the uncolored ghost company.
func TestEngineSpellingAliasesGetColors(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 30000")

	palette := game.GetVariantColors("18USA")
	for _, tc_ := range []struct{ typed, canonical string }{
		{"NW", "N&W"}, {"GR", "GN"}, {"AT&SF", "ATSF"},
	} {
		res := tc.Service().Execute(mustParse(t, tc_.typed+" par 100"))
		if !res.Success {
			t.Fatalf("%s par rejected: %s", tc_.typed, res.Message)
		}
		want := palette[tc_.canonical]
		comp := tc.State().Companies[tc_.typed]
		if comp == nil {
			t.Fatalf("%s: company record missing after par", tc_.typed)
		}
		if comp.Color != want.Background || comp.TextColor != want.Text {
			t.Errorf("%s: got %q/%q, want %s %q/%q", tc_.typed, comp.Color, comp.TextColor, tc_.canonical, want.Background, want.Text)
		}
	}

	// A typo ticker still creates the company (custom names are allowed) but
	// now warns immediately about the missing color.
	res := tc.Service().Execute(mustParse(t, "TCR par 200"))
	if !res.Success {
		t.Fatalf("TCR par rejected: %s", res.Message)
	}
	warned := false
	for _, e := range res.Effects {
		if strings.Contains(e, "not an official 18USA ticker") {
			warned = true
		}
	}
	if !warned {
		t.Errorf("unknown ticker must warn about the missing canonical color, effects: %v", res.Effects)
	}
	ghost := tc.State().Companies["TCR"]
	if ghost == nil {
		t.Fatal("TCR record missing (custom names must still work)")
	}
	if ghost.Color != "" {
		t.Errorf("TCR must have no canonical color, got %q", ghost.Color)
	}
}

// TestMixedEntityTokensResolveCompanies pins the '&' stripping on the
// mixed-entity commands (bug report 2026-11-29): `cash`, `income`, `give`
// and M&A `buys` must resolve stripped/prefixed company tokens
// (nw → N&W, bo → B&O) — while an exact player token always wins.
func TestMixedEntityTokensResolveCompanies(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")
	tc.Execute("player Bob 2000")
	tc.Execute("N&W par 100")
	tc.Execute("N&W float 0 10")
	tc.Execute("N&W cash 300")
	tc.Execute("Alice buys 2 N&W @100 from N&W") // float on the presidency cert
	tc.Execute("B&O par 100")
	tc.Execute("B&O float 0 10")
	tc.Execute("B&O cash 100")
	tc.Execute("Alice buys 2 B&O @100 from B&O")

	// Stripped + prefixed company tokens on `cash`.
	res := tc.Service().Execute(mustParse(t, "nw cash +50"))
	if !res.Success || !strings.Contains(res.Message, "N&W cash $350 → $400") {
		t.Fatalf("nw cash: %q", res.Message)
	}
	if res := tc.Service().Execute(mustParse(t, "b&o cash +50")); !res.Success || !strings.Contains(res.Message, "B&O cash $150 → $200") {
		t.Fatalf("b&o cash: %q", res.Message)
	}

	// `income` resolves the same way.
	if res := tc.Service().Execute(mustParse(t, "nw income 90")); !res.Success || !strings.Contains(res.Message, "N&W income") {
		t.Fatalf("nw income: %q", res.Message)
	}

	// `give` resolves both endpoints.
	if res := tc.Service().Execute(mustParse(t, "bo give 40 to nw")); !res.Success || !strings.Contains(res.Message, "B&O gives $40 to N&W") {
		t.Fatalf("bo give to nw: %q", res.Message)
	}
	tc.Assert().CompanyCash("B&O", 160).CompanyCash("N&W", 440)

	// Company buys resolve the buyer (§11.7 open-market repurchase).
	tc.SeasonCompany("N&W")
	tc.Execute("Alice buys 1 N&W @100 from N&W")
	tc.Execute("Alice sells 1 N&W @100")
	if res := tc.Service().Execute(mustParse(t, "nw buys 1 N&W @100")); !res.Success {
		t.Fatalf("nw buys: %s", res.Message)
	}

	// An exact player token wins over company resolution.
	if res := tc.Service().Execute(mustParse(t, "Alice cash +10")); !res.Success || !strings.Contains(res.Message, "ALICE cash") {
		t.Fatalf("player cash must not be company-resolved: %q", res.Message)
	}
}
