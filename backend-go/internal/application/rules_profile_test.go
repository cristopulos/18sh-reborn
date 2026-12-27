package application_test

import (
	"encoding/json"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// allVariants is the canonical variant list (the `variant` command universe).
var allVariants = []string{
	"1846", "18USA", "18Mex", "1849", "1860", "1862", "1830", "1889 Shikkoku",
}

// TestRulesProfileRegistryCompleteness verifies every selectable variant
// resolves a profile and that the tracker-mode variants stay engine-less.
func TestRulesProfileRegistryCompleteness(t *testing.T) {
	registry := game.VariantProfiles()
	for _, variant := range allVariants {
		profile, ok := registry[variant]
		if !ok {
			t.Errorf("variant %q has no registered rules profile", variant)
			continue
		}
		if profile.Variant != variant {
			t.Errorf("profile for %q reports variant %q", variant, profile.Variant)
		}
		if !game.HasVariantColors(variant) {
			t.Errorf("variant %q lost its color palette", variant)
		}
		if len(profile.Colors) == 0 {
			t.Errorf("profile for %q has no canonical color table", variant)
		}
	}

	// 18USA and 1846 run a single-row market; 1830 and 1889 run grids.
	if got := game.ProfileFor("18USA").Market.Type; got != game.MarketLinear {
		t.Errorf("18USA market type: want %q, got %q", game.MarketLinear, got)
	}
	if got := game.ProfileFor("1846").Market.Type; got != game.MarketLinear {
		t.Errorf("1846 market type: want %q, got %q", game.MarketLinear, got)
	}
	for _, gridVariant := range []string{"1830", "1889 Shikkoku"} {
		if got := game.ProfileFor(gridVariant).Market.Type; got != game.MarketGrid {
			t.Errorf("%s market type: want %q, got %q", gridVariant, game.MarketGrid, got)
		}
	}

	// The remaining color-palette variant stays in tracker mode. 1830, 1846,
	// 1889, 1849 and 1862 are promoted engine profiles.
	for _, variant := range []string{"18Mex"} {
		profile := game.ProfileFor(variant)
		if !profile.TrackerMode() {
			t.Errorf("%s should be tracker-mode, got market %q", variant, profile.Market.Type)
		}
		if profile.Certs.Rule != game.CertRuleNone {
			t.Errorf("%s should have no cert rule, got %q", variant, profile.Certs.Rule)
		}
		if profile.LoansEnabled || profile.MAEnabled || profile.LiquidationEnabled {
			t.Errorf("%s must not enable 18USA modules", variant)
		}
	}

	// Unknown variants fall back to tracker mode instead of failing.
	unknown := game.ProfileFor("Bogus & Co")
	if !unknown.TrackerMode() || unknown.Variant != "Bogus & Co" {
		t.Errorf("unknown variant must get the tracker default, got %+v", unknown)
	}
	if unknown.Certs.Rule != game.CertRuleNone {
		t.Error("unknown variant must not enforce cert limits")
	}
}

// Test18USAProfileIdentity pins the 18USA profile to the behavior implemented
// in Phases A–E (the refactor must not change any rule).
func Test18USAProfileIdentity(t *testing.T) {
	profile := game.ProfileFor("18USA")

	if profile.Market.Type != game.MarketLinear {
		t.Errorf("market type: want linear, got %q", profile.Market.Type)
	}
	if profile.Market.Layout != "18usa-row-70" {
		t.Errorf("market layout: got %q", profile.Market.Layout)
	}
	if profile.Market.DividendRule != game.DividendRuleUSATiers {
		t.Errorf("dividend rule: got %q", profile.Market.DividendRule)
	}
	if profile.Market.WithholdSpaces != -1 {
		t.Errorf("withhold movement: want -1, got %d", profile.Market.WithholdSpaces)
	}
	if profile.Market.SaleDropPerShare != 0 {
		t.Errorf("18USA has no SR sale movement, got %d", profile.Market.SaleDropPerShare)
	}
	// Issued stock belongs to the company (treasury channel); the bank pool
	// holds only player-sold shares.
	if profile.Market.IPOSource != game.IPOSourceTreasury {
		t.Errorf("18USA IPO source: want treasury, got %q", profile.Market.IPOSource)
	}
	if profile.Market.EndOfSRSoldOutSpaces != 1 || profile.Market.PoolShareDropSpaces != -2 {
		t.Errorf("end-of-SR adjustments: got soldOut=%d pool=%d",
			profile.Market.EndOfSRSoldOutSpaces, profile.Market.PoolShareDropSpaces)
	}
	if profile.Float.Mode != game.FloatIncremental {
		t.Errorf("float mode: want incremental, got %q", profile.Float.Mode)
	}
	if profile.Certs.Rule != game.CertRuleTable || profile.Certs.Table[4] != 16 || profile.Certs.Table[2] != 32 {
		t.Errorf("cert rule: got %q table=%v", profile.Certs.Rule, profile.Certs.Table)
	}
	if profile.Certs.LimitFor(3) != 21 || profile.Certs.LimitFor(1) != 0 {
		t.Errorf("cert limits: got 3p=%d 1p=%d", profile.Certs.LimitFor(3), profile.Certs.LimitFor(1))
	}
	if profile.Certs.PrivatesCount {
		t.Error("18USA privates must be exempt from the certificate limit (CERT_LIMIT_INCLUDES_PRIVATES = false)")
	}
	if profile.Presidency.Rule != game.PresidentRuleUSA || profile.Presidency.SecurePercent != 60 {
		t.Errorf("presidency: got %+v", profile.Presidency)
	}
	// engine g_1817#size_corporation: 60% for 5/10-share corporations; the
	// 2-share 100% case is applied by ownershipCap.
	if profile.Presidency.MaxOwnershipPercent != 60 {
		t.Errorf("max ownership: want 60%%, got %d", profile.Presidency.MaxOwnershipPercent)
	}
	if !profile.LoansEnabled || !profile.MAEnabled || !profile.LiquidationEnabled || !profile.ShortsEnabled {
		t.Errorf("18USA modules must all be enabled: %+v", profile.FeatureList())
	}
	if profile.Presets.StartingCash[4] != 315 || profile.Presets.DefaultShareSize != 10 {
		t.Errorf("presets: got %+v", profile.Presets)
	}
}

// TestVariantLockedAfterFirstAction verifies the variant freezes at the first
// game action and that `variant X` is rejected afterwards.
func TestVariantLockedAfterFirstAction(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	if tc.State().VariantLocked {
		t.Fatal("a new game must not have a locked variant")
	}

	// Switching before any action is fine.
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 1000")
	tc.Execute("PRR par 100")
	if !tc.State().VariantLocked {
		t.Fatal("setting a par must lock the variant")
	}
	if tc.ExecuteSilent("variant 1830") {
		t.Fatal("variant switching after the first game action must fail")
	}
	if tc.State().GameVariant != "18USA" {
		t.Fatalf("variant changed despite the lock: %q", tc.State().GameVariant)
	}

	res := tc.Service().Execute(mustParse(t, "variant 1830"))
	if res.Success {
		t.Fatal("expected the variant lock to reject the command")
	}
	if res.Message != "variant is locked after the first game action" {
		t.Errorf("unexpected lock message: %q", res.Message)
	}

	// A share purchase locks it too (fresh game, no par needed in tracker mode).
	tc2 := testutil.NewContext(t)
	tc2.Execute("player Alice 1000")
	tc2.Execute("PRR float 0 10")
	tc2.Execute("Alice buys 1 PRR @100 from PRR")
	if !tc2.State().VariantLocked {
		t.Fatal("a share purchase must lock the variant")
	}
	if tc2.ExecuteSilent("variant 18USA") {
		t.Fatal("variant switching after a purchase must fail")
	}

	// And a round transition locks it (roster lock trigger).
	tc3 := testutil.NewContext(t)
	tc3.Execute("player Alice 1000")
	tc3.Execute("next SR")
	if !tc3.State().VariantLocked {
		t.Fatal("a round transition must lock the variant")
	}
	if tc3.ExecuteSilent("variant 1830") {
		t.Fatal("variant switching after a round transition must fail")
	}
}

// TestRulesProfileBroadcastPayload verifies the state JSON carries the
// rulesProfile summary the frontend renders from.
func TestRulesProfileBroadcastPayload(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")

	raw, err := json.Marshal(tc.State())
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}

	summary, ok := payload["rulesProfile"].(map[string]interface{})
	if !ok {
		t.Fatal("state payload is missing the rulesProfile summary")
	}
	for _, key := range []string{"marketType", "floatMode", "floatPercent", "certRule", "presidentRule", "features"} {
		if _, ok := summary[key]; !ok {
			t.Errorf("rulesProfile is missing %q", key)
		}
	}
	if summary["floatPercent"] != float64(20) {
		t.Errorf("floatPercent: want 20, got %v", summary["floatPercent"])
	}
	if summary["marketType"] != "linear" {
		t.Errorf("marketType: want linear, got %v", summary["marketType"])
	}
	if summary["floatMode"] != "incremental" {
		t.Errorf("floatMode: want incremental, got %v", summary["floatMode"])
	}
	if summary["certRule"] != "table" {
		t.Errorf("certRule: want table, got %v", summary["certRule"])
	}
	if summary["presidentRule"] != game.PresidentRuleUSA {
		t.Errorf("presidentRule: got %v", summary["presidentRule"])
	}
	features, ok := summary["features"].([]interface{})
	if !ok || len(features) == 0 {
		t.Errorf("features must be a non-empty array, got %v", summary["features"])
	}

	// Tracker variants broadcast an empty feature array (never null).
	tc2 := testutil.NewContext(t)
	tc2.Execute("variant 18Mex")
	raw2, _ := json.Marshal(tc2.State())
	var payload2 map[string]interface{}
	_ = json.Unmarshal(raw2, &payload2)
	summary2, ok := payload2["rulesProfile"].(map[string]interface{})
	if !ok {
		t.Fatal("tracker variant is missing the rulesProfile summary")
	}
	if summary2["marketType"] != "none" {
		t.Errorf("tracker marketType: want none, got %v", summary2["marketType"])
	}
	// Tracker variants broadcast their feature array (never null). The
	// tracker keeps the classic short bookkeeping available (Phase C1), so
	// its only feature is "shorts" — T10 gates shorts on the profile flag
	// rather than silently allowing them everywhere.
	if features2, ok := summary2["features"].([]interface{}); !ok || len(features2) != 1 || features2[0] != "shorts" {
		t.Errorf("tracker features must be [shorts], got %v", summary2["features"])
	}
}

// TestTrackerModeDefaultForColorVariants verifies the engine-less variants keep
// the classic bookkeeping semantics end-to-end.
func TestTrackerModeDefaultForColorVariants(t *testing.T) {
	// Tracker-mode variants keep the classic bookkeeping flow. 1889 Shikkoku,
	// 1849 and 1862 are promoted engine profiles and are covered separately.
	for _, variant := range []string{"18Mex"} {
		t.Run(variant, func(t *testing.T) {
			tc := testutil.NewContext(t)
			tc.Execute("variant " + variant)
			tc.Execute("player Alice 1000")
			tc.Execute("player Bob 1000")

			// Arbitrary float cash + manual value still work.
			tc.Execute("PRR float 420 10")
			tc.Execute("PRR value 100")
			tc.Assert().
				CompanyCash("PRR", 420).
				CompanyValue("PRR", 100)

			// No market module: `par` is rejected.
			if tc.ExecuteSilent("PRR par 100") {
				t.Errorf("%s must reject par (tracker mode)", variant)
			}
			// No roster lock / cert limit.
			tc.Assert().PlayerCount(0).CertLimit(0)
			// No loans / M&A / liquidation modules.
			if tc.ExecuteSilent("PRR loan 1") {
				t.Errorf("%s must reject loans", variant)
			}
			if tc.ExecuteSilent("next MA") {
				t.Errorf("%s must reject M&A rounds", variant)
			}
			if tc.ExecuteSilent("PRR liquidate 0") {
				t.Errorf("%s must reject liquidation", variant)
			}
		})
	}
}

// TestMarketLayoutBroadcast verifies the resolved market layout payload the
// frontend renders from, and the derived grid coordinates on companies.
func TestMarketLayoutBroadcast(t *testing.T) {
	// 18USA: a single 70-cell row with par/safe/liquidation/acquisition zones.
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	payload := marshalState(t, tc)
	layout, ok := payload["marketLayout"].(map[string]interface{})
	if !ok {
		t.Fatal("state payload is missing marketLayout")
	}
	rows, ok := layout["rows"].([]interface{})
	if !ok || len(rows) != 1 {
		t.Fatalf("18USA layout: want 1 row, got %v", layout["rows"])
	}
	row := rows[0].([]interface{})
	if len(row) != 70 {
		t.Errorf("18USA layout: want 70 cells, got %d", len(row))
	}
	parCell := row[8].(map[string]interface{})
	if parCell["value"].(float64) != 50 || parCell["zone"] != "par" {
		t.Errorf("18USA cell 8: got %v", parCell)
	}
	if zone := row[9].(map[string]interface{})["zone"]; zone != "safe" {
		t.Errorf("18USA cell 9 zone: want safe, got %v", zone)
	}
	if zone := row[0].(map[string]interface{})["zone"]; zone != "liquidation" {
		t.Errorf("18USA cell 0 zone: want liquidation, got %v", zone)
	}

	// 1830: 11 ragged rows, par cells in column 6, row/col on companies.
	tc2 := testutil.NewContext(t)
	tc2.Execute("variant 1830")
	tc2.Execute("player Alice 3000")
	tc2.Execute("PRR par 90")
	payload2 := marshalState(t, tc2)
	rows2 := payload2["marketLayout"].(map[string]interface{})["rows"].([]interface{})
	if len(rows2) != 11 {
		t.Fatalf("1830 layout: want 11 rows, got %d", len(rows2))
	}
	par1830 := rows2[1].([]interface{})[6].(map[string]interface{})
	if par1830["value"].(float64) != 90 || par1830["zone"] != "par" {
		t.Errorf("1830 par cell (1,6): got %v", par1830)
	}
	companies := payload2["companies"].(map[string]interface{})
	prr := companies["PRR"].(map[string]interface{})
	cell, ok := prr["marketCell"].(map[string]interface{})
	if !ok || cell["row"].(float64) != 1 || cell["col"].(float64) != 6 {
		t.Errorf("PRR marketCell: want (1,6), got %v", prr["marketCell"])
	}

	// 1846: a single 31-cell row with the close cell at index 0.
	tc3 := testutil.NewContext(t)
	tc3.Execute("variant 1846")
	payload3 := marshalState(t, tc3)
	rows3 := payload3["marketLayout"].(map[string]interface{})["rows"].([]interface{})
	row3 := rows3[0].([]interface{})
	if len(row3) != 31 {
		t.Fatalf("1846 layout: want 31 cells, got %d", len(row3))
	}
	if zone := row3[0].(map[string]interface{})["zone"]; zone != "close" {
		t.Errorf("1846 close cell: got %v", zone)
	}
	if zone := row3[4].(map[string]interface{})["zone"]; zone != "par" {
		t.Errorf("1846 par cell: got %v", zone)
	}
}

// marshalState marshals the state and decodes it into a generic map.
func marshalState(t *testing.T, tc *testutil.Context) map[string]interface{} {
	t.Helper()
	raw, err := json.Marshal(tc.State())
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	return payload
}

// TestParMenusPopulatedAfterPackageLoad (T9) verifies the grid variants' par
// menus survived package initialization. The profile registry is built from
// package-var initializers, which run BEFORE init() registers the stock
// grids — before the fix, Profile1830/Profile1889 captured a nil ParPrices
// from GridMarketFor at that moment.
func TestParMenusPopulatedAfterPackageLoad(t *testing.T) {
	p1830 := game.ProfileFor("1830")
	want1830 := []int{100, 90, 82, 76, 71, 67}
	if len(p1830.Market.ParPrices) != len(want1830) {
		t.Fatalf("1830 par menu: want %v, got %v", want1830, p1830.Market.ParPrices)
	}
	for i := range want1830 {
		if p1830.Market.ParPrices[i] != want1830[i] {
			t.Errorf("1830 par %d: want %d, got %d", i, want1830[i], p1830.Market.ParPrices[i])
		}
	}

	p1889 := game.ProfileFor("1889 Shikkoku")
	if len(p1889.Market.ParPrices) == 0 {
		t.Fatal("1889 Shikkoku par menu must be non-empty after package load")
	}
	if p1889.Market.ParPrices[0] != 100 {
		t.Errorf("1889 par menu must start at 100, got %v", p1889.Market.ParPrices)
	}
}

// TestRulesProfileSummaryFloatPercent verifies the summary broadcasts the
// float percentage the frontend uses instead of its own per-game table.
func TestRulesProfileSummaryFloatPercent(t *testing.T) {
	want := map[string]int{
		"1830":          60,
		"1846":          20,
		"1849":          20,
		"1860":          50,
		"1862":          50,
		"1889 Shikkoku": 50,
		"18USA":         20,
	}
	for variant, pct := range want {
		profile := game.ProfileFor(variant)
		summary := profile.Summary()
		if summary.FloatPercent != pct {
			t.Errorf("%s Summary.FloatPercent: want %d, got %d", variant, pct, summary.FloatPercent)
		}
		raw, err := json.Marshal(summary)
		if err != nil {
			t.Fatalf("%s marshal summary: %v", variant, err)
		}
		var payload map[string]interface{}
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatalf("%s unmarshal summary: %v", variant, err)
		}
		if payload["floatPercent"] != float64(pct) {
			t.Errorf("%s JSON floatPercent: want %d, got %v", variant, pct, payload["floatPercent"])
		}
	}
	if got := game.ProfileFor("18Mex").Summary().FloatPercent; got != 0 {
		t.Errorf("tracker summary floatPercent: want 0, got %d", got)
	}
}
