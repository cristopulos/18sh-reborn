package application_test

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// new1862 builds a fresh 1862 game with the named players (1000 cash each
// unless overridden by the caller through the player command).
func new1862(t *testing.T, players ...string) *testutil.Context {
	t.Helper()
	tc := testutil.NewContext(t)
	tc.Execute("variant 1862")
	for _, name := range players {
		tc.Execute("player " + name + " 1000")
	}
	return tc
}

// idx1862 returns the printed index of a cell value in the 1862 row.
func idx1862(t *testing.T, value int) int {
	t.Helper()
	for idx, cell := range game.Market1862().Cells {
		if cell.Value == value {
			return idx
		}
	}
	t.Fatalf("1862 market has no cell worth %d", value)
	return -1
}

// ---------------------------------------------------------------------------
// Step 1 — profile, market, certificates
// ---------------------------------------------------------------------------

func Test1862ProfileSetup(t *testing.T) {
	profile := game.ProfileFor("1862")
	if profile.TrackerMode() {
		t.Fatal("1862 must be a full engine profile, not tracker mode")
	}
	if profile.Market.Type != game.MarketLinear || profile.Market.Layout != "1862" {
		t.Errorf("market: want linear/1862, got %q/%q", profile.Market.Type, profile.Market.Layout)
	}
	if profile.Market.DividendRule != game.DividendRule1862 {
		t.Errorf("dividend rule: want 1862, got %q", profile.Market.DividendRule)
	}
	if profile.Market.SaleMode != game.SaleModePerShareDown || profile.Market.SaleDropPerShare != 1 {
		t.Errorf("sale mode: want per-share-down/1, got %q/%d", profile.Market.SaleMode, profile.Market.SaleDropPerShare)
	}
	if profile.Currency != "£" {
		t.Errorf("currency: want £, got %q", profile.Currency)
	}
	if profile.Presets.Bank != 15000 {
		t.Errorf("bank preset: want 15000, got %d", profile.Presets.Bank)
	}
	wantCash := map[int]int{2: 1200, 3: 800, 4: 600, 5: 480, 6: 400, 7: 345, 8: 300}
	for players, want := range wantCash {
		if got := profile.Presets.StartingCashFor(players); got != want {
			t.Errorf("starting cash %dp: want %d, got %d", players, want, got)
		}
	}
	if profile.Float.Percent != 50 || !profile.Float.AutoFloatOnBuy {
		t.Errorf("float: got %+v", profile.Float)
	}
	if profile.Certs.Rule != game.CertRuleTable {
		t.Fatalf("cert rule: want table, got %q", profile.Certs.Rule)
	}
	wantLimits := map[int]int{2: 25, 3: 18, 4: 13, 5: 11, 6: 10, 7: 9, 8: 8}
	for players, want := range wantLimits {
		if got := profile.Certs.LimitFor(players); got != want {
			t.Errorf("cert limit %dp: want %d, got %d", players, want, got)
		}
	}
	if profile.Certs.PresidentCertShares != 3 {
		t.Errorf("director certificate shares: want 3, got %d", profile.Certs.PresidentCertShares)
	}
	if profile.ShortsEnabled || profile.LoansEnabled || profile.MAEnabled || profile.LiquidationEnabled {
		t.Error("1862 must not enable shorts, loans, M&A or liquidation")
	}

	// Game setup: bank, currency, 4-player preset roster.
	tc := testutil.NewContext(t)
	tc.Execute("variant 1862")
	for _, name := range []string{"Alice", "Bob", "Carol", "Dave"} {
		tc.Execute(fmt.Sprintf("player %s %d", name, profile.Presets.StartingCashFor(4)))
	}
	state := tc.State()
	if state.BankSize != 15000 {
		t.Errorf("bank size: want 15000, got %d", state.BankSize)
	}
	if state.Currency != game.Currency("£") {
		t.Errorf("state currency: want £, got %q", state.Currency)
	}
	for name, player := range state.Players {
		if player.Cash != 600 {
			t.Errorf("player %s starting cash: want 600, got %d", name, player.Cash)
		}
	}
}

func Test1862MarketShapeAndZones(t *testing.T) {
	market := game.Market1862()
	if market == nil {
		t.Fatal("1862 market is not registered")
	}
	if len(market.Cells) != game.Market1862Size {
		t.Fatalf("1862 row: want %d cells, got %d", game.Market1862Size, len(market.Cells))
	}
	wantValues := []int{
		0, 7, 14, 20, 26, 31, 36, 40, 44, 47, 50, 52,
		54, 56, 58, 60, 62, 65, 68, 71, 74, 78,
		82, 86, 90, 95, 100, 105, 110, 116, 122, 128, 134, 142, 150, 158, 166, 174, 182,
		191, 200, 210, 220, 232, 245, 260, 275, 292, 310, 330, 350, 375, 400, 430, 460,
		495, 530, 570, 610, 655, 700, 750, 800, 850, 900, 950, 1000,
	}
	for idx, want := range wantValues {
		if got := market.Cells[idx].Value; got != want {
			t.Errorf("cell %d: want %d, got %d", idx, want, got)
		}
	}
	zones := []struct {
		idx  int
		zone game.CellZones
	}{
		{0, game.CellZones{Close: true}},
		{1, game.CellZones{IgnoreOne: true}},
		{12, game.CellZones{Par: true}},
		{13, game.CellZones{Repar: true}},
		{18, game.CellZones{Par: true}},
		{19, game.CellZones{Repar: true}},
		{41, game.CellZones{IgnoreOne: true}},
		{52, game.CellZones{IgnoreTwo: true}},
		{65, game.CellZones{IgnoreTwo: true}},
		{66, game.CellZones{Endgame: true}},
	}
	for _, check := range zones {
		if got := market.ZonesAt(check.idx); got != check.zone {
			t.Errorf("cell %d zones: want %+v, got %+v", check.idx, check.zone, got)
		}
	}

	// Par cells: chartered p cells only; unchartered r ∪ p.
	wantChartered := []int{54, 58, 62, 68, 74, 82, 90, 100}
	if got := fmt.Sprint(game.ParPrices1862Chartered()); got != fmt.Sprint(wantChartered) {
		t.Errorf("chartered par prices: want %v, got %s", wantChartered, got)
	}
	unchartered := game.ParPrices1862Unchartered()
	if len(unchartered) != 29 || unchartered[0] != 54 || unchartered[len(unchartered)-1] != 200 {
		t.Errorf("unchartered par prices: want 54…200 (29 cells), got %v", unchartered)
	}
	for _, value := range []int{56, 71, 86, 105, 200} {
		if !containsInt(unchartered, value) {
			t.Errorf("unchartered par prices missing %d: %v", value, unchartered)
		}
	}

	// Chartered SnapPar only accepts p cells; unchartered accepts r or p.
	if pos, par, ok := game.SnapPar1862(90, false); !ok || pos != idx1862(t, 90) || par != 90 {
		t.Errorf("chartered SnapPar(90): got pos %d par %d ok %v", pos, par, ok)
	}
	if pos, par, ok := game.SnapPar1862(71, true); !ok || pos != idx1862(t, 71) || par != 71 {
		t.Errorf("unchartered SnapPar(71): got pos %d par %d ok %v", pos, par, ok)
	}
	if _, _, ok := game.SnapPar1862(71, false); ok {
		t.Error("chartered par must reject 71 (an r cell)")
	}
	if _, _, ok := game.SnapPar1862(105, false); ok {
		t.Error("chartered par must reject 105 (an r cell)")
	}
	if _, _, ok := game.SnapPar1862(120, true); ok {
		t.Error("unchartered par must reject 120 (no printed cell)")
	}
	if pos, par, ok := game.SnapPar1862(54, true); !ok || pos != idx1862(t, 54) || par != 54 {
		t.Errorf("unchartered SnapPar(54p): got pos %d par %d ok %v", pos, par, ok)
	}
	if _, par := game.SnapDownPar1862(71); par != 68 {
		t.Errorf("SnapDownPar(71): want 68, got %d", par)
	}
	if _, par := game.SnapDownPar1862(200); par != 100 {
		t.Errorf("SnapDownPar(200): want 100, got %d", par)
	}

	// Layout payload carries the broadcast zone strings.
	data, err := json.Marshal(game.NewState("t", "1862"))
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	layout, ok := payload["marketLayout"].(map[string]interface{})
	if !ok {
		t.Fatal("state JSON is missing marketLayout")
	}
	rows := layout["rows"].([]interface{})
	if len(rows) != 1 {
		t.Fatalf("layout rows: want 1, got %d", len(rows))
	}
	row := rows[0].([]interface{})
	if len(row) != 67 {
		t.Fatalf("layout row: want 67 cells, got %d", len(row))
	}
	wantZones := map[int]string{
		0: "close", 1: "ignore-one", 12: "par", 13: "repar",
		41: "ignore-one", 52: "ignore-two", 65: "ignore-two", 66: "endgame",
	}
	for idx, want := range wantZones {
		cell := row[idx].(map[string]interface{})
		if got, _ := cell["zone"].(string); got != want {
			t.Errorf("layout cell %d zone: want %q, got %q", idx, want, got)
		}
	}
}

func containsInt(list []int, want int) bool {
	for _, value := range list {
		if value == want {
			return true
		}
	}
	return false
}

func Test1862MarketMovement(t *testing.T) {
	profile := game.ProfileFor("1862")
	ops := profile.Ops()
	if !ops.Valid() {
		t.Fatal("1862 profile has no market ops")
	}

	// Zigzag ledge movement from 90p (index 24).
	pos90 := idx1862(t, 90)
	if got := ops.Right(pos90, 1); got != idx1862(t, 100) {
		t.Errorf("right from 90p: want 100p, got %d", ops.Price(got))
	}
	if got := ops.Left(pos90, 1); got != idx1862(t, 82) {
		t.Errorf("left from 90p: want 82p, got %d", ops.Price(got))
	}
	if got := ops.Up(pos90, 1); got != idx1862(t, 95) {
		t.Errorf("up from 90p: want 95r, got %d", ops.Price(got))
	}
	if got := ops.Down(pos90, 1); got != idx1862(t, 86) {
		t.Errorf("down from 90p: want 86r, got %d", ops.Price(got))
	}
	// Clamps at both ends.
	if got := ops.Right(idx1862(t, 950), 1); got != 66 || ops.Price(got) != 1000 {
		t.Errorf("right from 950j: want 1000e, got pos %d value %d", got, ops.Price(got))
	}
	if got := ops.Right(66, 1); got != 66 {
		t.Errorf("right from 1000e: want to stay at 66, got %d", got)
	}
	if got := ops.Up(66, 1); got != 66 {
		t.Errorf("up from 1000e: want to stay at 66, got %d", got)
	}
	if got := ops.Left(idx1862(t, 7), 1); got != 0 || ops.Price(got) != 0 {
		t.Errorf("left 1 from 7i: want 0c, got pos %d value %d", got, ops.Price(got))
	}
	if got := ops.Left(0, 1); got != 0 {
		t.Errorf("left from 0c: want to stay at 0, got %d", got)
	}
	if got := ops.Down(0, 1); got != 0 {
		t.Errorf("down from 0c: want to stay at 0, got %d", got)
	}
	// Multi-step: right 4 from 90p = +8 cells.
	if got := ops.Right(pos90, 4); got != pos90+8 {
		t.Errorf("right 4 from 90p: want index %d, got %d", pos90+8, got)
	}

	// Dividend tiers compare the revenue with the share price.
	divCases := []struct {
		payout, price int
		wantValue     int
	}{
		{90, 90, 100},  // ≥ 1× → 1 right
		{95, 90, 100},  // still < 2× → 1 right
		{180, 90, 110}, // ≥ 2× → 2 right
		{270, 90, 122}, // ≥ 3× → 3 right
		{360, 90, 134}, // ≥ 4× → 4 right
		{80, 90, 90},   // above zero but below price → no move
		{0, 90, 82},    // withhold → 1 left
	}
	for _, c := range divCases {
		pos := profile.DividendPosition(idx1862(t, c.price), c.payout, c.price)
		if got := ops.Price(pos); got != c.wantValue {
			t.Errorf("dividend %d at price %d: want %d, got %d", c.payout, c.price, c.wantValue, got)
		}
	}

	// Sales: 1 down per 10% share (1 cell per share on the zigzag row).
	if pos, moved := profile.SalePosition(pos90, 1, 10, false); !moved || ops.Price(pos) != 86 {
		t.Errorf("sale 1 from 90p: want 86r, got pos %d value %d moved %v", pos, ops.Price(pos), moved)
	}
	if pos, moved := profile.SalePosition(pos90, 3, 10, false); !moved || ops.Price(pos) != 78 {
		t.Errorf("sale 3 from 90p: want 78r, got pos %d value %d moved %v", pos, ops.Price(pos), moved)
	}

	// Sold out at SR end moves nothing; no pool drop.
	if pos, moved := profile.SoldOutPosition(pos90); moved || pos != pos90 {
		t.Errorf("1862 sold-out must not move the price, got pos %d moved %v", pos, moved)
	}
	if pos, moved := profile.PoolDropPosition(pos90, 4); moved || pos != pos90 {
		t.Errorf("1862 has no pool drop, got pos %d moved %v", pos, moved)
	}

	// Merger price: 182 & 100 → 191 (snapped down).
	if _, price := game.MergerPrice1862(182, 100); price != 191 {
		t.Errorf("merger price of 182 and 100: want 191, got %d", price)
	}
	if _, price := game.MergerPrice1862(182, 101); price != 191 {
		t.Errorf("merger price of 182 and 101 (192.5 → 191): want 191, got %d", price)
	}
	if _, price := game.MergerPrice1862(100, 100); price != 150 {
		t.Errorf("merger price of 100 and 100 (100 + 100/2 → 150): want 150, got %d", price)
	}
	if _, price := game.MergerPrice1862(80, 80); price != 116 {
		t.Errorf("merger price of 80 and 80 (120 snapped down): want 116, got %d", price)
	}
	if got := game.EffectivePrice1862(91, true); got != 45 {
		t.Errorf("trainless effective price: want 45, got %d", got)
	}
	if got := game.EffectivePrice1862(91, false); got != 91 {
		t.Errorf("effective price: want 91, got %d", got)
	}
	if got := game.HudsonDelta1862(40, 68); got != 30 {
		t.Errorf("Hudson delta (40 at 68): want 30, got %d", got)
	}
	if got := game.HudsonDelta1862(40, 60); got != 20 {
		t.Errorf("Hudson delta (40 at 60, already round): want 20, got %d", got)
	}
	if got := game.HudsonDelta1862(70, 68); got != 0 {
		t.Errorf("Hudson delta above price: want 0, got %d", got)
	}
}

func Test1862CertificateCounts(t *testing.T) {
	state := game.NewState("t", "1862")

	ecr := entity.NewCompany("ECR", 0, 10)
	ecr.Par = 90
	ecr.Floated = true
	ecr.President = "ALICE"
	state.AddCompany(ecr)
	state.AddShares("ALICE", "ECR", 3)

	// The 30% director certificate is three shares but one certificate.
	if got := state.GetCertCount("ALICE"); got != 1 {
		t.Errorf("director certificate count: want 1, got %d", got)
	}

	// Two single 10% shares of another corporation add two certificates.
	esr := entity.NewCompany("ESR", 0, 10)
	esr.Par = 56
	esr.Floated = true
	esr.President = "BOB"
	state.AddCompany(esr)
	state.AddShares("ALICE", "ESR", 2)
	if got := state.GetCertCount("ALICE"); got != 3 {
		t.Errorf("director cert + 2 singles: want 3, got %d", got)
	}

	// Another director (3 shares) counts 1; a plain holder of 3 counts 3.
	state.AddShares("BOB", "ESR", 3)
	if got := state.GetCertCount("BOB"); got != 1 {
		t.Errorf("second director certificate count: want 1, got %d", got)
	}
	state.AddShares("CAROL", "ESR", 2)
	state.AddShares("CAROL", "ECR", 1)
	if got := state.GetCertCount("CAROL"); got != 3 {
		t.Errorf("plain 3 shares (2 + 1): want 3 certs, got %d", got)
	}

	// Prospective purchase forming the director certificate: adding 3 shares
	// to an empty hand counts 1 cert, not 3.
	if got := state.CertCountAfter("DAVE", "ECR", 1); got != 1 {
		t.Errorf("plain prospective single: want 1, got %d", got)
	}
}

var _ = rand.New // used by the randomized test at the end of the file

func Test1862ColorAliases(t *testing.T) {
	aliases := map[string]string{
		"E&H": "EH", "I&B": "IB", "L&D": "LD", "L&E": "LE", "L&H": "LH",
		"N&B": "NB", "N&E": "NE", "N&S": "NS", "Y&N": "YN", "W&F": "WF",
		"WStI": "WSTI",
	}
	for alias, canonical := range aliases {
		gotAlias, ok := game.GetCompanyColor("1862", alias)
		if !ok {
			t.Errorf("1862 color alias %q missing", alias)
			continue
		}
		gotCanonical, ok := game.GetCompanyColor("1862", canonical)
		if !ok {
			t.Errorf("1862 canonical ticker %q missing", canonical)
			continue
		}
		if gotAlias != gotCanonical {
			t.Errorf("1862 color alias %q: want %+v, got %+v", alias, gotCanonical, gotAlias)
		}
	}
}

// ---------------------------------------------------------------------------
// Step 2 — corporations
// ---------------------------------------------------------------------------

// run1862 executes a command through the service and refreshes the cached
// state pointer (commands may swap it, e.g. undo).
func run1862(t *testing.T, tc *testutil.Context, command string) *game.Result {
	t.Helper()
	res := tc.Service().Execute(mustParse(t, command))
	tc.Sync()
	return res
}

func has1862(res *game.Result, sub string) bool {
	for _, effect := range res.Effects {
		if strings.Contains(effect, sub) {
			return true
		}
	}
	return strings.Contains(res.Message, sub)
}

// moneyTotal1862 sums player and company cash (the bank holds the rest).
func moneyTotal1862(state *game.State) int {
	total := 0
	for _, player := range state.Players {
		total += player.Cash
	}
	for _, comp := range state.Companies {
		total += comp.Cash
	}
	return total
}

func Test1862CharteredParAndBid(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1862")
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 1000")

	// Refusals before any state change.
	mustRefuse(t, tc, "ECR par 90", "name the president")
	mustRefuse(t, tc, "ECR par 71 Alice", "must be one of")
	mustRefuse(t, tc, "ECR par 95 Alice", "must be one of")
	mustRefuse(t, tc, "XXX par 90 Alice", "not an 1862 corporation")
	mustRefuse(t, tc, "ECR par 90 Alice bid 3", "multiple of £5")
	mustRefuse(t, tc, "ECR par 90 Alice bid 800", "at most")
	mustRefuse(t, tc, "ECR par 90 Alice bid 105 unchartered", "only for chartered")
	if len(tc.State().Companies) != 0 || tc.State().Players["ALICE"].Cash != 600 {
		t.Fatal("a refused par must not change the state")
	}
	tcLow := testutil.NewContext(t)
	tcLow.Execute("variant 1862")
	tcLow.Execute("player Alice 200")
	mustRefuse(t, tcLow, "ECR par 68 Alice", "needs £204")

	// Acceptance: ECR par 90 Alice bid 105 (Alice 600).
	res := mustSucceed(t, tc, "ECR par 90 Alice bid 105")
	state := tc.State()
	ecr := state.Companies["ECR"]
	if ecr == nil {
		t.Fatal("ECR missing after par")
	}
	if state.Players["ALICE"].Cash != 225 {
		t.Errorf("Alice cash: want 225 (600 - 270 - 105), got %d", state.Players["ALICE"].Cash)
	}
	if got := state.GetSharesHeld("ALICE", "ECR"); got != 3 {
		t.Errorf("Alice director certificate: want 3 shares, got %d", got)
	}
	if got := state.GetSharesHeld("ECR", "ECR"); got != 7 {
		t.Errorf("ECR unsold IPO: want 7 shares, got %d", got)
	}
	if ecr.Par != 90 || ecr.Value != 90 || ecr.MarketPos != idx1862(t, 90) {
		t.Errorf("ECR par/value/pos: %d/%d/%v", ecr.Par, ecr.Value, ecr.MarketPos)
	}
	if !ecr.Chartered || ecr.President != "ALICE" || ecr.Floated || ecr.Cash != 0 || ecr.Tokens != 0 || ecr.OriginalPar != 90 {
		t.Errorf("ECR chartered state: chartered %v president %q floated %v cash %d tokens %d originalPar %d",
			ecr.Chartered, ecr.President, ecr.Floated, ecr.Cash, ecr.Tokens, ecr.OriginalPar)
	}
	if !has1862(res, "105") || !has1862(res, "270") {
		t.Errorf("par effects should explain the bid and the director certificate: %v", res.Effects)
	}
	mustRefuse(t, tc, "ECR par 90 Alice", "already trading")
	mustRefuse(t, tc, "ECR par 100 Alice", "already trading")

	// Bob buys 2 ECR @90 → attains 50%, floats: bank pays 10×90, 3 tokens 180.
	res = mustSucceed(t, tc, "Bob buys 2 ECR @90")
	ecr = state.Companies["ECR"]
	if !ecr.Floated || ecr.Cash != 720 || ecr.Tokens != 3 {
		t.Fatalf("ECR float: floated %v cash %d tokens %d (want 720 and 3)", ecr.Floated, ecr.Cash, ecr.Tokens)
	}
	if state.Players["BOB"].Cash != 820 {
		t.Errorf("Bob paid 180 at par: got %d", state.Players["BOB"].Cash)
	}
	if state.GetSharesHeld("BOB", "ECR") != 2 || state.GetSharesHeld("ECR", "ECR") != 5 || state.GetTotalSharesHeld("ECR") != 10 {
		t.Errorf("ECR holdings after float: Bob %d ECR %d total %d",
			state.GetSharesHeld("BOB", "ECR"), state.GetSharesHeld("ECR", "ECR"), state.GetTotalSharesHeld("ECR"))
	}
	if !has1862(res, "floats") || !has1862(res, "3 station tokens") {
		t.Errorf("float effects missing: %v", res.Effects)
	}

	// Chartered IPO shares always cost par and the money goes to the bank.
	mustRefuse(t, tc, "Bob buys 1 ECR @100", "par price")
	mustSucceed(t, tc, "Bob buys 2 ECR @90 from ECR")
	if ecr.Cash != 720 {
		t.Errorf("chartered IPO money goes to the bank, company stays at 720: got %d", ecr.Cash)
	}
	if state.Players["BOB"].Cash != 640 || state.GetSharesHeld("BOB", "ECR") != 4 || state.GetSharesHeld("ECR", "ECR") != 3 {
		t.Errorf("second IPO buy: Bob cash %d shares %d IPO %d",
			state.Players["BOB"].Cash, state.GetSharesHeld("BOB", "ECR"), state.GetSharesHeld("ECR", "ECR"))
	}

	// Undo restores the second purchase.
	tc.Execute("undo")
	state = tc.State()
	if state.Players["BOB"].Cash != 820 || state.GetSharesHeld("BOB", "ECR") != 2 || state.GetSharesHeld("ECR", "ECR") != 5 {
		t.Errorf("undo buy: Bob cash %d shares %d IPO %d",
			state.Players["BOB"].Cash, state.GetSharesHeld("BOB", "ECR"), state.GetSharesHeld("ECR", "ECR"))
	}

	// Undo of par removes the fresh company and returns the cash.
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "ECR par 90 Alice bid 105")
	tc2.Execute("undo")
	if tc2.State().Companies["ECR"] != nil || tc2.State().Players["ALICE"].Cash != 1000 {
		t.Errorf("undo par: company %v Alice cash %d", tc2.State().Companies["ECR"], tc2.State().Players["ALICE"].Cash)
	}
}

func Test1862UncharteredTokensAndDividends(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustRefuse(t, tc, "ESR par 56 Bob", "chartered par prices")
	mustRefuse(t, tc, "ESR par 56 Bob bid 10 unchartered", "only for chartered")

	// Acceptance: ESR par 56 Bob unchartered.
	mustSucceed(t, tc, "ESR par 56 Bob unchartered")
	state := tc.State()
	esr := state.Companies["ESR"]
	if esr == nil {
		t.Fatal("ESR missing after par")
	}
	if esr.Chartered || esr.Par != 56 || esr.Value != 56 || esr.MarketPos != idx1862(t, 56) || esr.OriginalPar != 54 {
		t.Errorf("ESR unchartered state: chartered %v par %d value %d pos %v originalPar %d",
			esr.Chartered, esr.Par, esr.Value, esr.MarketPos, esr.OriginalPar)
	}
	if state.Players["BOB"].Cash != 832 || esr.Cash != 168 || state.GetSharesHeld("BOB", "ESR") != 3 || state.GetSharesHeld("ESR", "ESR") != 7 {
		t.Errorf("unchartered par money: Bob %d ESR cash %d Bob shares %d treasury %d",
			state.Players["BOB"].Cash, esr.Cash, state.GetSharesHeld("BOB", "ESR"), state.GetSharesHeld("ESR", "ESR"))
	}
	if esr.Floated {
		t.Error("30% must not float a corporation")
	}

	// Bob buys 2 ESR from the treasury at the market price (56) → float.
	res := mustSucceed(t, tc, "Bob buys 2 ESR")
	if state.Players["BOB"].Cash != 720 || esr.Cash != 280 {
		t.Errorf("treasury buy: Bob %d ESR cash %d (want 720 / 280)", state.Players["BOB"].Cash, esr.Cash)
	}
	if !esr.Floated || esr.Tokens != 0 {
		t.Errorf("ESR float: floated %v tokens %d", esr.Floated, esr.Tokens)
	}
	if state.GetSharesHeld("BOB", "ESR") != 5 || state.GetSharesHeld("ESR", "ESR") != 5 {
		t.Errorf("ESR holdings at float: Bob %d ESR %d", state.GetSharesHeld("BOB", "ESR"), state.GetSharesHeld("ESR", "ESR"))
	}
	if !has1862(res, "tokens") {
		t.Errorf("unchartered float should ask for the token choice: %v", res.Effects)
	}

	mustRefuse(t, tc, "ESR tokens 1", "choose 2 to 7")
	mustRefuse(t, tc, "ESR tokens 8", "choose 2 to 7")
	res = mustSucceed(t, tc, "ESR tokens 5")
	if esr.Cash != 80 || esr.Tokens != 5 {
		t.Errorf("ESR tokens 5: cash %d tokens %d (want 80 / 5)", esr.Cash, esr.Tokens)
	}
	if !has1862(res, "5 station tokens") || !has1862(res, "200") {
		t.Errorf("tokens message: %q %v", res.Message, res.Effects)
	}
	mustRefuse(t, tc, "ESR tokens 2", "already chose")

	// Acceptance: ESR dividends 60 → Bob +30 (5 shares), ESR 50 (treasury
	// self-pay is a wash), price right 1 step = +2 cells: 56r (13) → 60r (15).
	// (The plan text says 58p; the source zigzag moves right by 2 cells.)
	bobBefore := state.Players["BOB"].Cash
	res = mustSucceed(t, tc, "ESR dividends 60")
	if state.Players["BOB"].Cash != bobBefore+30 {
		t.Errorf("Bob dividend: want +30, got %d", state.Players["BOB"].Cash-bobBefore)
	}
	if esr.Cash != 50 {
		t.Errorf("ESR treasury after dividends 60: want 50, got %d", esr.Cash)
	}
	if esr.Value != 60 || esr.MarketPos != idx1862(t, 60) {
		t.Errorf("ESR price after dividend 60 from 56: want 60r (+2 cells), got %d at %v", esr.Value, esr.MarketPos)
	}
	if !has1862(res, "BOB +£30") {
		t.Errorf("dividend details should pay Bob: %v / %q", res.Effects, res.Message)
	}
	mustRefuse(t, tc, "ESR halfdividends 60", "no half dividend")
	mustRefuse(t, tc, "ESR revenue 60 half", "no half dividend")

	// Undo restores the dividend.
	tc.Execute("undo")
	state = tc.State()
	esr = state.Companies["ESR"]
	if esr.Cash != 80 || state.Players["BOB"].Cash != bobBefore || esr.Value != 56 || esr.MarketPos != idx1862(t, 56) {
		t.Errorf("undo dividend: ESR cash %d Bob %d price %d pos %v",
			esr.Cash, state.Players["BOB"].Cash, esr.Value, esr.MarketPos)
	}

	// Undo of the token choice.
	tc.Execute("undo")
	state = tc.State()
	esr = state.Companies["ESR"]
	if esr.Cash != 280 || esr.Tokens != 0 {
		t.Errorf("undo tokens: ESR cash %d tokens %d", esr.Cash, esr.Tokens)
	}

	// An unchartered par on an r cell snaps its original par DOWN to the
	// nearest p cell (71 → 68).
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "ESR par 71 Bob unchartered")
	esr2 := tc2.State().Companies["ESR"]
	if esr2.Par != 71 || esr2.OriginalPar != 68 || esr2.MarketPos != idx1862(t, 71) {
		t.Errorf("unchartered par 71: par %d originalPar %d pos %v", esr2.Par, esr2.OriginalPar, esr2.MarketPos)
	}

	// Chartered corporations get their tokens automatically.
	tc3 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc3, "ECR par 90 Alice")
	mustSucceed(t, tc3, "ECR cash +500")
	mustRefuse(t, tc3, "ECR tokens 3", "chartered")
	// Unchartered tokens only after float and with enough treasury cash.
	tc4 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc4, "ESR par 56 Bob unchartered")
	mustRefuse(t, tc4, "ESR tokens 5", "must float")
	mustSucceed(t, tc4, "Bob buys 2 ESR")
	esr4 := tc4.State().Companies["ESR"]
	if esr4.Cash != 280 {
		t.Fatalf("ESR cash before tokens: %d", esr4.Cash)
	}
	mustSucceed(t, tc4, "ESR cash -100") // 180 < 7 × 40 = 280
	mustRefuse(t, tc4, "ESR tokens 7", "needs £280")
	mustSucceed(t, tc4, "ESR tokens 3")
}

func Test1862CharteredDividendsAndKeep(t *testing.T) {
	// Acceptance: WNR dividends 100 (price 90, 5 shares held, 5 bank IPO) →
	// Alice +30, Bob +20, WNR pays 50 only, price 100p.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "WNR par 90 Alice")
	mustSucceed(t, tc, "Bob buys 2 WNR @90")
	state := tc.State()
	wnr := state.Companies["WNR"]
	if wnr.Cash != 720 {
		t.Fatalf("WNR treasury at float: want 720, got %d", wnr.Cash)
	}
	res := mustSucceed(t, tc, "WNR dividends 100")
	if state.Players["ALICE"].Cash != 760 {
		t.Errorf("Alice: want 760 (1000 - 270 + 30), got %d", state.Players["ALICE"].Cash)
	}
	if state.Players["BOB"].Cash != 840 {
		t.Errorf("Bob: want 840 (1000 - 180 + 20), got %d", state.Players["BOB"].Cash)
	}
	if wnr.Cash != 670 {
		t.Errorf("WNR pays only what leaves it: want 670 (720 - 50), got %d", wnr.Cash)
	}
	if wnr.Value != 100 || wnr.MarketPos != idx1862(t, 100) {
		t.Errorf("WNR price after dividend 100 from 90: want 100p, got %d at %v", wnr.Value, wnr.MarketPos)
	}
	if !has1862(res, "ALICE +£30") || !has1862(res, "BOB +£20") {
		t.Errorf("dividend details: %v", res.Effects)
	}
	if has1862(res, "WNR +$") {
		t.Errorf("unsold chartered IPO must pay nothing: %v", res.Effects)
	}
	// No half dividend in 1862.
	mustRefuse(t, tc, "WNR halfdividends 100", "no half dividend")
	// Treasury cannot cover the payout to others.
	mustSucceed(t, tc, "WNR cash -650") // 20 < 50
	mustRefuse(t, tc, "WNR dividends 100", "would cost £50")

	// Withhold: WNR revenue 150 keep → treasury +150, price 1 left.
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "WNR par 90 Alice")
	mustSucceed(t, tc2, "Bob buys 2 WNR @90")
	mustSucceed(t, tc2, "WNR revenue 150 keep")
	state = tc2.State()
	wnr = state.Companies["WNR"]
	if wnr.Cash != 870 {
		t.Errorf("keep: want treasury 720 + 150 = 870, got %d", wnr.Cash)
	}
	if wnr.Value != 82 || wnr.MarketPos != idx1862(t, 82) {
		t.Errorf("withhold from 90p: want 82p, got %d at %v", wnr.Value, wnr.MarketPos)
	}
	if !wnr.Operated {
		t.Error("revenue must mark the company as operated")
	}

	// Revenue dividend: players are paid, unsold chartered IPO is not.
	alice := state.Players["ALICE"].Cash
	bob := state.Players["BOB"].Cash
	mustSucceed(t, tc2, "WNR revenue 100 dividend")
	if state.Players["ALICE"].Cash != alice+30 || state.Players["BOB"].Cash != bob+20 {
		t.Errorf("revenue dividend: Alice %d Bob %d", state.Players["ALICE"].Cash-alice, state.Players["BOB"].Cash-bob)
	}
	if wnr.Cash != 870 {
		t.Errorf("revenue dividend nets the company zero: want 870, got %d", wnr.Cash)
	}
	if wnr.Value != 90 || wnr.MarketPos != idx1862(t, 90) {
		t.Errorf("revenue dividend 100 from 82p: want 90p, got %d at %v", wnr.Value, wnr.MarketPos)
	}
}

func Test1862Hudson(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "WNR par 68 Alice")
	mustSucceed(t, tc, "Bob buys 2 WNR @68")
	mustSucceed(t, tc, "Bob buys 5 WNR @68 from WNR") // all ten shares with players
	mustSucceed(t, tc, "WNR cash -450")               // treasury 50
	state := tc.State()
	wnr := state.Companies["WNR"]
	if wnr.Value != 68 || wnr.MarketPos != idx1862(t, 68) || wnr.Cash != 50 {
		t.Fatalf("Hudson setup: price %d pos %v treasury %d", wnr.Value, wnr.MarketPos, wnr.Cash)
	}
	alice := state.Players["ALICE"].Cash
	bob := state.Players["BOB"].Cash

	// Acceptance: hudson 40 at 68 → delta 30, holders paid 70 total,
	// treasury 20, price 74p.
	res := mustSucceed(t, tc, "WNR hudson 40")
	if wnr.Cash != 20 {
		t.Errorf("treasury after hudson 40: want 20, got %d", wnr.Cash)
	}
	if wnr.Value != 74 || wnr.MarketPos != idx1862(t, 74) {
		t.Errorf("price after hudson: want 74p, got %d at %v", wnr.Value, wnr.MarketPos)
	}
	paid := (state.Players["ALICE"].Cash - alice) + (state.Players["BOB"].Cash - bob)
	if paid != 70 {
		t.Errorf("holders paid: want 70 (Alice 3×7, Bob 7×7), got %d", paid)
	}
	if state.Players["ALICE"].Cash-alice != 21 || state.Players["BOB"].Cash-bob != 49 {
		t.Errorf("Hudson payouts: Alice %d Bob %d", state.Players["ALICE"].Cash-alice, state.Players["BOB"].Cash-bob)
	}
	if !has1862(res, "Hudson") || !has1862(res, "30") || !has1862(res, "70") {
		t.Errorf("Hudson message/effects: %q %v", res.Message, res.Effects)
	}

	// Undo restores treasury, price and payouts; redo works.
	tc.Execute("undo")
	state = tc.State()
	wnr = state.Companies["WNR"]
	if wnr.Cash != 50 || wnr.Value != 68 || state.Players["ALICE"].Cash != alice || state.Players["BOB"].Cash != bob {
		t.Errorf("undo hudson: treasury %d price %d Alice %d Bob %d",
			wnr.Cash, wnr.Value, state.Players["ALICE"].Cash, state.Players["BOB"].Cash)
	}
	mustSucceed(t, tc, "WNR hudson 40")

	// Refusals. Revenue of exactly £10 is legal (7.8.6 "£10 or more"); below
	// £10 is refused.
	mustRefuse(t, tc, "WNR hudson 5", "£10 or more")
	mustRefuse(t, tc, "WNR hudson 74", "below the share price")
	mustSucceed(t, tc, "WNR cash -20") // treasury 0
	mustRefuse(t, tc, "WNR hudson 40", "treasury")
	if state.Companies["WNR"].Cash != 0 || state.Companies["WNR"].Value != 74 {
		t.Error("a refused Hudson manoeuvre must not change the state")
	}
}

func Test1862SalesPriceMovement(t *testing.T) {
	// Acceptance: Alice sells 1 ECR from 100p → 95r.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ECR par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 ECR @100")   // float
	mustSucceed(t, tc, "Alice buys 2 ECR @100") // from the bank IPO (default after float)
	mustSucceed(t, tc, "ECR trainless")         // it has a train now
	state := tc.State()
	ecr := state.Companies["ECR"]
	if ecr.Value != 100 || ecr.MarketPos != idx1862(t, 100) || state.GetSharesHeld("ALICE", "ECR") != 5 {
		t.Fatalf("sale setup: price %d pos %v Alice %d", ecr.Value, ecr.MarketPos, state.GetSharesHeld("ALICE", "ECR"))
	}
	aliceCash := state.Players["ALICE"].Cash
	res := mustSucceed(t, tc, "Alice sells 1 ECR")
	if state.GetSharesHeld("ALICE", "ECR") != 4 {
		t.Errorf("Alice after selling 1: holds %d", state.GetSharesHeld("ALICE", "ECR"))
	}
	if ecr.Value != 95 || ecr.MarketPos != idx1862(t, 95) {
		t.Errorf("sale from 100p: want 95r, got %d at %v", ecr.Value, ecr.MarketPos)
	}
	if state.Players["ALICE"].Cash != aliceCash+100 {
		t.Errorf("bank pays the market price 100: got +%d", state.Players["ALICE"].Cash-aliceCash)
	}
	if state.GetPoolShares("ECR") != 1 {
		t.Errorf("sold shares go to the pool: got %d", state.GetPoolShares("ECR"))
	}
	if ecr.President != "ALICE" || !has1862(res, "price") {
		t.Errorf("president/effect: %q / %v", ecr.President, res.Effects)
	}

	// One sale bundle per corporation per stock-round turn.
	mustRefuse(t, tc, "Alice sells 1 ECR", "already sold")
	// No re-buying a corporation sold this stock round.
	mustRefuse(t, tc, "Alice buys 1 ECR", "cannot buy it back")
	// A non-flat sale at another price is refused with the flat hint.
	mustRefuse(t, tc, "Bob sells 1 ECR @99", "market price")

	// Next SR resets the bundle restriction; selling 3 from 95r moves 3 down:
	// 95r (25) → 82p (22). Alice (4→1) drops below 30%: nobody holds 3
	// (Bob 2) → receivership and her remaining director share joins the pool.
	mustSucceed(t, tc, "next SR")
	res = mustSucceed(t, tc, "Alice sells 3 ECR")
	if ecr.Value != 82 || ecr.MarketPos != idx1862(t, 82) {
		t.Errorf("3 shares sold from 95r: want 82p, got %d at %v", ecr.Value, ecr.MarketPos)
	}
	if ecr.President != "" || !ecr.Receivership {
		t.Errorf("receivership expected: president %q receivership %v", ecr.President, ecr.Receivership)
	}
	// The sale took the 30% director certificate to the pool; Alice's one
	// remaining plain 10% share stays with her (share_pool.rb handle_partial).
	if state.GetSharesHeld("ALICE", "ECR") != 1 || state.GetPoolShares("ECR") != 4 {
		t.Errorf("director certificate in the pool, plain share stays: Alice %d pool %d",
			state.GetSharesHeld("ALICE", "ECR"), state.GetPoolShares("ECR"))
	}
	if !has1862(res, "receivership") {
		t.Errorf("sale effects should report receivership: %v", res.Effects)
	}

	// Treasury sale (unchartered emergency raise): ESR sells 2 ESR @65.
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "ESR par 56 Bob unchartered")
	mustSucceed(t, tc2, "Bob buys 2 ESR")
	mustSucceed(t, tc2, "ESR tokens 5") // treasury 80
	state = tc2.State()
	esr := state.Companies["ESR"]
	res = mustSucceed(t, tc2, "ESR sells 2 ESR @65")
	if esr.Cash != 210 {
		t.Errorf("treasury sale: want 80 + 130 = 210, got %d", esr.Cash)
	}
	if state.GetSharesHeld("ESR", "ESR") != 3 || state.GetPoolShares("ESR") != 2 {
		t.Errorf("treasury sale holdings: ESR %d pool %d", state.GetSharesHeld("ESR", "ESR"), state.GetPoolShares("ESR"))
	}
	// 56 (13) down 2 → 52 (11).
	if esr.Value != 52 || esr.MarketPos != idx1862(t, 52) {
		t.Errorf("treasury sale price: want 52, got %d at %v", esr.Value, esr.MarketPos)
	}
	if !has1862(res, "treasury") {
		t.Errorf("treasury sale message: %q", res.Message)
	}
	// Chartered corporations can never sell treasury stock.
	tc3 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc3, "ECR par 90 Alice")
	mustRefuse(t, tc3, "ECR sells 1 ECR @90", "chartered")

	// Ignore-one cell: a non-president selling 2 on 220i moves only 1 cell.
	tc4 := new1862(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc4, "ECR par 100 Alice")
	mustSucceed(t, tc4, "Bob buys 2 ECR @100") // float
	mustSucceed(t, tc4, "Carol buys 2 ECR @100 from ECR")
	mustSucceed(t, tc4, "ECR value 220") // 220i (42)
	mustSucceed(t, tc4, "Carol sells 2 ECR")
	ecr4 := tc4.State().Companies["ECR"]
	if ecr4.Value != 210 || ecr4.MarketPos != idx1862(t, 210) {
		t.Errorf("ignore-one on 220i selling 2: want 210i (only 1 down), got %d at %v", ecr4.Value, ecr4.MarketPos)
	}

	// Ignore-two cell: selling 2 on a j cell moves nothing; selling 3 moves 1.
	tc5 := new1862(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc5, "ECR par 100 Alice")
	mustSucceed(t, tc5, "Bob buys 2 ECR @100")
	mustSucceed(t, tc5, "Alice buys 2 ECR @100 from ECR") // Alice 5
	mustSucceed(t, tc5, "Bob buys 2 ECR @100 from ECR")   // Bob 4
	mustSucceed(t, tc5, "ECR value 400")                  // 400j (52)
	mustSucceed(t, tc5, "Bob sells 2 ECR")
	ecr5 := tc5.State().Companies["ECR"]
	if ecr5.Value != 400 {
		t.Errorf("ignore-two on 400j selling 2: price must not move, got %d", ecr5.Value)
	}
	mustSucceed(t, tc5, "next SR")
	mustSucceed(t, tc5, "Bob sells 2 ECR") // Bob 2 → no move again
	if ecr5.Value != 400 {
		t.Errorf("ignore-two second sale: price must not move, got %d", ecr5.Value)
	}
	// Alice (president) selling 2 is never ignored: 400j → 350i → 375? down 2:
	// 400 (52) → 350 (50).
	mustSucceed(t, tc5, "Alice sells 2 ECR")
	if ecr5.Value != 350 || ecr5.MarketPos != idx1862(t, 350) {
		t.Errorf("president selling 2 on 400j: want 350 (2 down), got %d at %v", ecr5.Value, ecr5.MarketPos)
	}
}

func Test1862BuyCharterShares(t *testing.T) {
	t.Run("chartered IPO and redeemed", func(t *testing.T) {
		tc := new1862(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "Alice cash +5000")
		mustSucceed(t, tc, "Bob cash +5000")
		mustSucceed(t, tc, "Carol cash +5000")
		mustSucceed(t, tc, "ECR par 90 Alice")   // chartered: Alice 3, IPO 7
		mustSucceed(t, tc, "Bob buys 4 ECR @90") // IPO 3, Bob 4; floats
		mustSucceed(t, tc, "Bob sells 1 ECR")    // pool 1, price 90 -> 86
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "ECR buys 1 ECR from pool") // redeemed 1, price 86
		mustSucceed(t, tc, "next SR")
		state := tc.State()
		ecr := state.Companies["ECR"]
		if state.GetSharesHeld("ECR", "ECR") != 3 || state.GetSharesHeld(game.RedeemedOwner, "ECR") != 1 {
			t.Fatalf("setup: IPO %d redeemed %d", state.GetSharesHeld("ECR", "ECR"), state.GetSharesHeld(game.RedeemedOwner, "ECR"))
		}
		// A price matching neither channel lists both prices.
		mustRefuse(t, tc, "Carol buys 1 ECR @100 from ECR", "par price of chartered IPO shares")
		// No price: IPO first, at par, money to the bank.
		ecrCash := ecr.Cash
		bankBefore := state.GetBankRemaining()
		res := mustSucceed(t, tc, "Carol buys 1 ECR from ECR")
		if got := state.GetSharesHeld("ECR", "ECR"); got != 2 {
			t.Errorf("IPO first: IPO left %d, want 2", got)
		}
		if got := ecr.Cash; got != ecrCash {
			t.Errorf("chartered IPO money goes to the bank: ECR cash %d -> %d", ecrCash, got)
		}
		if got := state.GetBankRemaining(); got != bankBefore+90 {
			t.Errorf("bank should receive the par 90: %d -> %d", bankBefore, got)
		}
		if !has1862(res, "from the bank") {
			t.Errorf("IPO buy should say from the bank: %q", res.Message)
		}
		// Price @86 takes the redeemed share and pays the company.
		ecrCash = ecr.Cash
		res = mustSucceed(t, tc, "Carol buys 1 ECR @86 from ECR")
		if got := state.GetSharesHeld(game.RedeemedOwner, "ECR"); got != 0 {
			t.Errorf("redeemed shares left: %d", got)
		}
		if got := ecr.Cash; got != ecrCash+86 {
			t.Errorf("redeemed share pays the company 86: %d -> %d", ecrCash, got)
		}
		if !has1862(res, "company charter") {
			t.Errorf("redeemed buy should say from the company charter: %q", res.Message)
		}
		// Make another redeemed share: IPO 2, redeemed 1.
		mustSucceed(t, tc, "Bob sells 1 ECR") // pool 1, price 86 -> 82
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "ECR buys 1 ECR from pool")
		mustSucceed(t, tc, "next SR")
		mustSucceed(t, tc, "Carol buys 1 ECR @90 from ECR") // IPO 1, redeemed 1
		// A command for 2 must not mix the two channels.
		mustRefuse(t, tc, "Carol buys 2 ECR from ECR", "Only 1")
		mustRefuse(t, tc, "Carol buys 2 ECR @82 from ECR", "Only 1")
		// Explicit @90 takes the last IPO share; @82 takes the redeemed one.
		ecrCash = ecr.Cash
		mustSucceed(t, tc, "Carol buys 1 ECR @90 from ECR")
		if got := ecr.Cash; got != ecrCash {
			t.Errorf("IPO money goes to the bank: ECR cash %d -> %d", ecrCash, got)
		}
		mustSucceed(t, tc, "Carol buys 1 ECR @82 from ECR")
		if got := ecr.Cash; got != ecrCash+82 {
			t.Errorf("redeemed money goes to the company: ECR cash %d -> %d", ecrCash, got)
		}
	})
	t.Run("unchartered treasury and redeemed", func(t *testing.T) {
		tc := new1862(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "Alice cash +5000")
		mustSucceed(t, tc, "Bob cash +5000")
		mustSucceed(t, tc, "Carol cash +5000")
		mustSucceed(t, tc, "ESR par 90 Alice unchartered") // Alice 3, treasury 7
		mustSucceed(t, tc, "Bob buys 4 ESR")               // treasury 3, Bob 4; floats
		mustSucceed(t, tc, "Bob sells 1 ESR")              // pool 1, price 90 -> 86
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "ESR buys 1 ESR from pool") // redeemed 1, price 86
		mustSucceed(t, tc, "next SR")
		mustRefuse(t, tc, "Carol buys 1 ESR @90 from ESR", "market price")
		// Treasury 3 + redeemed 1 = 4 at market 86, all to the company.
		before := tc.State().Companies["ESR"].Cash
		res := mustSucceed(t, tc, "Carol buys 4 ESR from ESR")
		if got := tc.State().Companies["ESR"].Cash; got != before+4*86 {
			t.Errorf("unchartered treasury+redeemed: ESR cash %d -> %d, want +%d", before, got, 4*86)
		}
		if got := tc.State().GetSharesHeld("ESR", "ESR"); got != 0 {
			t.Errorf("treasury left: %d", got)
		}
		if got := tc.State().GetSharesHeld(game.RedeemedOwner, "ESR"); got != 0 {
			t.Errorf("redeemed left: %d", got)
		}
		if !has1862(res, "treasury") {
			t.Errorf("unchartered buy should say from the treasury: %q", res.Message)
		}
	})
}

func Test1862PresidencyAfterSaleAndBuy(t *testing.T) {
	// Dropping below 30% with a qualifying holder: Bob takes over, shares keep
	// their counts.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ECR par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 ECR @100")
	mustSucceed(t, tc, "Alice buys 2 ECR @100 from ECR") // Alice 5
	mustSucceed(t, tc, "Bob buys 2 ECR @100 from ECR")   // Bob 4, ECR 1
	state := tc.State()
	if state.Companies["ECR"].President != "ALICE" {
		t.Fatalf("president should still be ALICE, got %q", state.Companies["ECR"].President)
	}
	res := mustSucceed(t, tc, "Alice sells 3 ECR") // Alice 2 < 30%; Bob 4
	ecr := state.Companies["ECR"]
	if ecr.President != "BOB" || ecr.Receivership {
		t.Errorf("successor presidency: got %q receivership %v", ecr.President, ecr.Receivership)
	}
	if state.GetSharesHeld("ALICE", "ECR") != 2 || state.GetSharesHeld("BOB", "ECR") != 4 {
		t.Errorf("presidency change must not alter share counts: Alice %d Bob %d",
			state.GetSharesHeld("ALICE", "ECR"), state.GetSharesHeld("BOB", "ECR"))
	}
	if !has1862(res, "Presidency") {
		t.Errorf("effects should report the presidency change: %v", res.Effects)
	}
	// Price 100 down 3 → 86r (23).
	if ecr.Value != 86 {
		t.Errorf("price after selling 3: want 86, got %d", ecr.Value)
	}

	// Receivership ends when a player reaches 30%.
	mustSucceed(t, tc, "Bob buys 1 ECR @100 from ECR") // Bob 5
	mustSucceed(t, tc, "next SR")
	mustSucceed(t, tc, "Bob sells 5 ECR") // Bob 0, Alice 2 <3 → receivership
	state = tc.State()
	ecr = state.Companies["ECR"]
	if ecr.President != "" || !ecr.Receivership {
		t.Fatalf("receivership expected after Bob's sale: president %q receivership %v", ecr.President, ecr.Receivership)
	}
	if state.GetSharesHeld("BOB", "ECR") != 0 {
		t.Errorf("Bob sold all: holds %d", state.GetSharesHeld("BOB", "ECR"))
	}
	// Alice holds 2 < 3, the IPO is empty and the pool holds 8 shares.
	if got := state.GetSharesHeld("ALICE", "ECR"); got != 2 {
		t.Fatalf("Alice should hold 2 shares, got %d", got)
	}
	if got := state.GetPoolShares("ECR"); got != 8 {
		t.Fatalf("pool should hold 8 shares, got %d", got)
	}
	// Bob sold 5 from 86: 23 - 5 = 18 → 68p.
	if ecr.Value != 68 || ecr.MarketPos != idx1862(t, 68) {
		t.Fatalf("price after Bob's sale: want 68p, got %d at %v", ecr.Value, ecr.MarketPos)
	}
	// Buying 1 from the pool gives Alice 3 shares: she takes the vacant seat
	// and the receivership ends.
	res = mustSucceed(t, tc, "Alice buys 1 ECR @68 from POOL")
	if ecr.President != "ALICE" || ecr.Receivership {
		t.Errorf("buying out of receivership: president %q receivership %v", ecr.President, ecr.Receivership)
	}
	if state.GetSharesHeld("ALICE", "ECR") != 3 || state.GetPoolShares("ECR") != 7 {
		t.Errorf("holdings after buying out: Alice %d pool %d",
			state.GetSharesHeld("ALICE", "ECR"), state.GetPoolShares("ECR"))
	}
	if !has1862(res, "presidency") {
		t.Errorf("effects should report the new presidency: %v", res.Effects)
	}

	// Buying a larger stake takes the presidency from a smaller holder.
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "ECR par 100 Alice")
	mustSucceed(t, tc2, "Bob buys 2 ECR @100")
	mustSucceed(t, tc2, "Bob buys 2 ECR @100 from ECR") // Bob 4 > Alice 3
	ecr2 := tc2.State().Companies["ECR"]
	if ecr2.President != "BOB" {
		t.Errorf("largest holder should be president: got %q", ecr2.President)
	}
}

func Test1862ObligationHintAndClose(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ECR par 90 Alice") // Alice 1000 → 730, unfloated chartered
	res := mustSucceed(t, tc, "next OR")
	found := false
	for _, effect := range res.Effects {
		if strings.Contains(effect, "ALICE owes £450") {
			found = true
		}
	}
	if !found {
		t.Errorf("next OR must print the obligation hint (ALICE owes £450): %v", res.Effects)
	}
	if got := tc.State().Players["ALICE"].Cash; got != 730 {
		t.Errorf("the obligation must not be charged automatically: Alice %d", got)
	}
	// The hint prints only on the SR→OR transition, not between ORs.
	res = mustSucceed(t, tc, "next OR")
	for _, effect := range res.Effects {
		if strings.Contains(effect, "Obligation:") {
			t.Errorf("no obligation hint between ORs: %v", res.Effects)
		}
	}

	// Trainless corporations show the half-value in the hint.
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "ECR par 90 Alice")
	mustSucceed(t, tc2, "ECR trainless")
	res = mustSucceed(t, tc2, "next OR")
	hint := ""
	for _, effect := range res.Effects {
		if strings.Contains(effect, "Obligation:") {
			hint = effect
		}
	}
	if !strings.Contains(hint, "ALICE owes £450") || !strings.Contains(hint, "£45") {
		t.Errorf("trainless obligation hint should show the half value: %q", hint)
	}

	// Settle manually and close the corporation; parring it again starts fresh.
	mustSucceed(t, tc2, "ECR trainless")   // back to full price / running trains
	mustSucceed(t, tc2, "Alice cash -450") // 730 → 280
	closed := mustSucceed(t, tc2, "close ECR")
	if tc2.State().Companies["ECR"] != nil {
		t.Errorf("close ECR must delete the corporation: %v", tc2.State().Companies["ECR"])
	}
	if !has1862(closed, "closed") {
		t.Errorf("close message: %q", closed.Message)
	}
	if !sameTakeovers(tc2.State().Takeovers, game.Takeover{Company: "ECR"}) {
		t.Errorf("close ECR must record a takeover entry: %v", tc2.State().Takeovers)
	}
	mustSucceed(t, tc2, "ECR par 90 Alice") // 280 - 270 = 10
	ecr := tc2.State().Companies["ECR"]
	if ecr == nil || ecr.Par != 90 || ecr.Floated || ecr.Chartered != true || tc2.State().Players["ALICE"].Cash != 10 {
		t.Errorf("fresh par after close: comp %+v cash %d", ecr, tc2.State().Players["ALICE"].Cash)
	}
	if tc2.State().GetSharesHeld("ALICE", "ECR") != 3 || tc2.State().GetTotalSharesHeld("ECR") != 10 {
		t.Errorf("fresh shares: Alice %d total %d",
			tc2.State().GetSharesHeld("ALICE", "ECR"), tc2.State().GetTotalSharesHeld("ECR"))
	}
	// Undo of close restores the corporation and removes the takeover entry.
	tc3 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc3, "ECR par 90 Alice")
	mustSucceed(t, tc3, "close ECR")
	if !sameTakeovers(tc3.State().Takeovers, game.Takeover{Company: "ECR"}) {
		t.Errorf("close ECR takeover before undo: %v", tc3.State().Takeovers)
	}
	tc3.Execute("undo")
	if tc3.State().Companies["ECR"] == nil || tc3.State().GetSharesHeld("ALICE", "ECR") != 3 {
		t.Error("undo close must restore the corporation and its shares")
	}
	if got := tc3.State().Takeovers; len(got) != 0 {
		t.Errorf("undo close must remove the takeover entry: %v", got)
	}
}

func Test1862Bankrupt(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "WNR par 54 Alice")
	mustSucceed(t, tc, "Bob buys 2 WNR @54")
	mustSucceed(t, tc, "WNR value 40")
	mustSucceed(t, tc, "WNR cash +50")
	state := tc.State()
	aliceBefore := state.Players["ALICE"].Cash // 1000 - 162 = 838
	res := mustSucceed(t, tc, "WNR bankrupt")
	wnr := state.Companies["WNR"]
	if wnr == nil || wnr.Par != 0 || wnr.Value != 0 || wnr.Floated || wnr.Trainless || wnr.Chartered ||
		wnr.Tokens != 0 || wnr.President != "" || wnr.MarketPos != game.NotOnMarket || !wnr.Done {
		t.Errorf("bankrupt company must be wiped for a restart: %+v", wnr)
	}
	// Trainless at 40: effective 20, Alice's 3 shares pay 3 × 20 = 60.
	if got := state.Players["ALICE"].Cash; got != aliceBefore+60 {
		t.Errorf("Alice bankruptcy payout: want +60 (%d), got %d", aliceBefore+60, got)
	}
	// Bob holds 2 shares: 1000 − 2×54 (float purchase) + 2×20 (bankruptcy) = 932.
	if state.Players["BOB"].Cash != 1000-108+40 {
		t.Errorf("Bob bankruptcy payout: want %d, got %d", 1000-108+40, state.Players["BOB"].Cash)
	}
	if state.GetTotalSharesHeld("WNR") != 0 || state.GetSharesHeld("WNR", "WNR") != 0 {
		t.Errorf("bankrupt company shares must be cleared: total %d treasury %d",
			state.GetTotalSharesHeld("WNR"), state.GetSharesHeld("WNR", "WNR"))
	}
	if !has1862(res, "bankrupt") || !has1862(res, "20") {
		t.Errorf("bankrupt message/effects: %q %v", res.Message, res.Effects)
	}
	if !sameTakeovers(state.Takeovers, game.Takeover{Company: "WNR"}) {
		t.Errorf("bankrupt must record a takeover entry: %v", state.Takeovers)
	}
	// The company can be parred again later.
	mustSucceed(t, tc, "WNR par 54 Alice")
	wnr = tc.State().Companies["WNR"]
	if wnr == nil || wnr.Floated || !wnr.Trainless || tc.State().GetSharesHeld("ALICE", "WNR") != 3 {
		t.Errorf("re-par after bankruptcy failed: %+v", wnr)
	}

	// A price landing on 0c bankrupts the company automatically.
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "ECR par 54 Alice")
	mustSucceed(t, tc2, "Bob buys 2 ECR @54")
	mustSucceed(t, tc2, "ECR value 7") // 7i (index 1)
	res = mustSucceed(t, tc2, "ECR revenue 1 keep")
	ecr := tc2.State().Companies["ECR"]
	if ecr.Par != 0 || ecr.MarketPos != game.NotOnMarket {
		t.Errorf("reaching 0c must bankrupt the company: par %d pos %v", ecr.Par, ecr.MarketPos)
	}
	if !strings.Contains(strings.ToLower(res.Message), "revenue") {
		t.Errorf("automatic bankruptcy must not replace the triggering command's message: %q", res.Message)
	}
	if !has1862(res, "bankrupt") {
		t.Errorf("the 0c bankruptcy should be reported as an effect: %q %v", res.Message, res.Effects)
	}
	if got := tc2.State().GetTotalSharesHeld("ECR"); got != 0 {
		t.Errorf("0c bankruptcy clears the shares: %d", got)
	}
	if !sameTakeovers(tc2.State().Takeovers, game.Takeover{Company: "ECR"}) {
		t.Errorf("0c bankruptcy must record a takeover entry: %v", tc2.State().Takeovers)
	}
	tc2.Execute("undo")
	if st := tc2.State(); len(st.Takeovers) != 0 || st.Companies["ECR"].Par != 54 {
		t.Errorf("undo 0c bankruptcy must remove takeover and restore ECR: %v par %d",
			st.Takeovers, st.Companies["ECR"].Par)
	}

	// Unstarted company cannot go bankrupt.
	tc3 := new1862(t, "Alice", "Bob")
	mustRefuse(t, tc3, "WNR bankrupt", "not in play")
	// Undo removes the bankruptcy takeover entry.
	mustSucceed(t, tc3, "WNR par 54 Alice")
	mustSucceed(t, tc3, "WNR bankrupt")
	if !sameTakeovers(tc3.State().Takeovers, game.Takeover{Company: "WNR"}) {
		t.Errorf("bankrupt takeover before undo: %v", tc3.State().Takeovers)
	}
	tc3.Execute("undo")
	if got := tc3.State().Takeovers; len(got) != 0 {
		t.Errorf("undo bankruptcy must remove the takeover entry: %v", got)
	}
}

func Test1862RejectedCommands(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ECR par 90 Alice")
	for _, command := range []string{
		"ECR loan 1",
		"ECR repay 1",
		"ECR interest",
		"Alice short 1 ECR",
		"next MA",
		"ECR split 5",
		"closeprivates",
		"ECR liquidate 10",
		"ECR acquire ESR 10",
		"ECR convert 5",
		"ECR float 0 10",
	} {
		res := run1862(t, tc, command)
		if res.Success {
			t.Errorf("%q must be rejected in 1862, got success: %s", command, res.Message)
		}
	}
	// Half dividends are rejected explicitly.
	tcHalf := new1862(t, "Alice", "Bob")
	mustSucceed(t, tcHalf, "ECR par 90 Alice")
	mustRefuse(t, tcHalf, "ECR halfdividends 100", "no half dividend")
	mustSucceed(t, tcHalf, "ECR cash +500")
	mustRefuse(t, tcHalf, "ECR revenue 100 half", "no half dividend")

	// New 1862 commands are refused with a clear message elsewhere.
	other := testutil.NewContext(t) // 18Mex tracker
	for _, command := range []string{
		"WNR tokens 5",
		"WNR trainless",
		"WNR hudson 40",
	} {
		res := run1862(t, other, command)
		if res.Success {
			t.Errorf("%q must be rejected outside 1862", command)
		} else if !strings.Contains(res.Message, "only available in 1862") {
			t.Errorf("%q outside 1862: message %q should say only available in 1862", command, res.Message)
		}
	}
}

func Test1862StateJSONFields(t *testing.T) {
	tc := new1862(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "ECR par 90 Alice")
	mustSucceed(t, tc, "Bob buys 2 ECR @90") // float → tokens 3
	mustSucceed(t, tc, "ESR par 56 Bob unchartered")
	mustSucceed(t, tc, "Carol buys 2 ESR") // Bob 3, Carol 2, ESR 5 → float
	mustSucceed(t, tc, "Bob buys 2 ESR")   // Bob 5
	mustSucceed(t, tc, "next SR")
	mustSucceed(t, tc, "Bob sells 5 ESR") // Bob 0, Carol 2 < 3 → receivership
	state := tc.State()
	esr := state.Companies["ESR"]
	if !esr.Receivership || esr.President != "" {
		t.Fatalf("ESR should be in receivership: president %q receivership %v", esr.President, esr.Receivership)
	}

	data, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	companies := payload["companies"].(map[string]interface{})
	ecr := companies["ECR"].(map[string]interface{})
	if ecr["chartered"] != true || ecr["trainless"] != true || ecr["tokens"] != float64(3) {
		t.Errorf("ECR JSON fields: chartered %v trainless %v tokens %v", ecr["chartered"], ecr["trainless"], ecr["tokens"])
	}
	if ecr["originalPar"] != float64(90) {
		t.Errorf("ECR JSON originalPar: %v", ecr["originalPar"])
	}
	esrJSON := companies["ESR"].(map[string]interface{})
	if esrJSON["receivership"] != true {
		t.Errorf("ESR JSON receivership: %v", esrJSON["receivership"])
	}
	if _, ok := esrJSON["chartered"]; ok {
		t.Errorf("chartered should be omitted when false, got %v", esrJSON["chartered"])
	}

	// Round trip through JSON + Migrate.
	var loaded game.State
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	loaded.Migrate()
	lecr := loaded.Companies["ECR"]
	if lecr == nil || !lecr.Chartered || !lecr.Trainless || lecr.Tokens != 3 || lecr.OriginalPar != 90 {
		t.Errorf("ECR round trip: %+v", lecr)
	}
	lesr := loaded.Companies["ESR"]
	if lesr == nil || lesr.Chartered || !lesr.Receivership || lesr.Par != 56 || lesr.OriginalPar != 54 {
		t.Errorf("ESR round trip: %+v", lesr)
	}
	if got := loaded.GetSharesHeld("CAROL", "ESR"); got != 2 {
		t.Errorf("ESR Carol shares after load: %d", got)
	}
	if got := loaded.GetPoolShares("ESR"); got != 5 {
		t.Errorf("ESR pool shares after load: %d", got)
	}
	if loaded.Players["BOB"].Cash != state.Players["BOB"].Cash {
		t.Errorf("cash round trip: %d vs %d", loaded.Players["BOB"].Cash, state.Players["BOB"].Cash)
	}
}

// ---------------------------------------------------------------------------
// Step 3 — corporate actions
// ---------------------------------------------------------------------------

const (
	mergerPool  = game.PoolOwner
	mergerAlice = "ALICE"
	mergerBob   = "BOB"
	mergerCarol = "CAROL"
)

func mergerPlayers() map[string]bool {
	return map[string]bool{mergerAlice: true, mergerBob: true, mergerCarol: true}
}

func Test1862MergerExchangeTable(t *testing.T) {
	type want struct {
		holdings  map[string]int
		poolNS    int
		options   []game.MergerOption1862
		cash      map[string]int
		wantError bool
	}
	cases := []struct {
		name  string
		input game.MergerInput1862
		want  want
	}{
		{
			name: "acceptance: chartered nonsurvivor IPO to pool, odd-free merge",
			// A 182r (Alice 4, bank IPO 6), B 100p (Bob 6, treasury 4).
			input: game.MergerInput1862{
				Type: "merge", Originator: "B", NewPrice: 191, Players: mergerPlayers(),
				Holders:  []string{mergerBob, mergerAlice, "B"},
				Survivor: game.MergerParty1862{Name: "B", Price: 100, President: mergerBob, Holders: map[string]int{mergerBob: 6, "B": 4}},
				Nonsurvivor: game.MergerParty1862{Name: "A", Price: 182, President: mergerAlice, Chartered: true,
					Holders: map[string]int{mergerAlice: 4, "A": 6}},
			},
			want: want{
				holdings: map[string]int{mergerBob: 3, mergerAlice: 2, "B": 2, mergerPool: 3},
				poolNS:   10,
			},
		},
		{
			name: "refinance 50% holder returns 2, keeps 3 with an option",
			input: game.MergerInput1862{
				Type: "refinance", Originator: "ESR", NewPrice: 110, Players: mergerPlayers(),
				Holders: []string{mergerBob, "ESR"},
				Survivor: game.MergerParty1862{Name: "ESR", Price: 110, President: mergerBob,
					Holders: map[string]int{mergerBob: 5, "ESR": 5}},
			},
			want: want{
				holdings: map[string]int{mergerBob: 3, "ESR": 3, mergerPool: 4},
				options: []game.MergerOption1862{
					{Holder: mergerBob, Corp: "ESR", Percent: 50, Shares: 3, SellPrice: 275, RedeemPrice: 55},
					{Holder: "ESR", Corp: "ESR", Percent: 10, Shares: 1, SellPrice: 55, RedeemPrice: 55},
				},
			},
		},
		{
			name: "refinance director certificate 30% only becomes a 30% option (1.5x)",
			input: game.MergerInput1862{
				Type: "refinance", Originator: "A", NewPrice: 110, Players: mergerPlayers(),
				Holders: []string{mergerAlice, "A"},
				Survivor: game.MergerParty1862{Name: "A", Price: 110, President: mergerAlice,
					Holders: map[string]int{mergerAlice: 3, "A": 7}},
			},
			want: want{
				holdings: map[string]int{mergerAlice: 3, "A": 4, mergerPool: 3},
				options: []game.MergerOption1862{
					{Holder: mergerAlice, Corp: "A", Percent: 30, Shares: 3, SellPrice: 165, RedeemPrice: 165},
					{Holder: "A", Corp: "A", Percent: 10, Shares: 1, SellPrice: 55, RedeemPrice: 55},
				},
			},
		},
		{
			name: "refinance director swaps for 3 plain shares when the pool has them",
			input: game.MergerInput1862{
				Type: "refinance", Originator: "A", NewPrice: 110, Players: mergerPlayers(),
				Holders: []string{mergerAlice, "A"},
				Survivor: game.MergerParty1862{Name: "A", Price: 110, President: mergerAlice,
					Holders: map[string]int{mergerAlice: 3, "A": 4, mergerPool: 3}},
			},
			want: want{
				holdings: map[string]int{mergerAlice: 2, "A": 2, mergerPool: 6},
				options: []game.MergerOption1862{
					{Holder: mergerAlice, Corp: "A", Percent: 10, Shares: 1, SellPrice: 55, RedeemPrice: 55},
				},
			},
		},
		{
			name: "merge: two 50% presidents, director options and a sold option certificate",
			input: game.MergerInput1862{
				Type: "merge", Originator: "S", NewPrice: 100, Players: mergerPlayers(),
				Holders: []string{mergerBob, mergerAlice, "S"},
				Survivor: game.MergerParty1862{Name: "S", Price: 100, President: mergerBob,
					Holders: map[string]int{mergerBob: 5, "S": 5}},
				Nonsurvivor: game.MergerParty1862{Name: "N", Price: 100, President: mergerAlice,
					Holders: map[string]int{mergerAlice: 5, "N": 5}},
			},
			want: want{
				holdings: map[string]int{mergerBob: 3, "S": 5, mergerPool: 2},
				poolNS:   10,
				options: []game.MergerOption1862{
					{Holder: mergerBob, Corp: "S", Percent: 50, Shares: 3, SellPrice: 250, RedeemPrice: 50},
				},
				cash: map[string]int{mergerAlice: 250},
			},
		},
		{
			name: "merge: 60% presidents, three swaps of non-survivor shares",
			input: game.MergerInput1862{
				Type: "merge", Originator: "S", NewPrice: 100, Players: mergerPlayers(),
				Holders: []string{mergerBob, mergerAlice, "S"},
				Survivor: game.MergerParty1862{Name: "S", Price: 100, President: mergerBob,
					Holders: map[string]int{mergerBob: 6, "S": 4}},
				Nonsurvivor: game.MergerParty1862{Name: "N", Price: 100, President: mergerAlice,
					Holders: map[string]int{mergerAlice: 6, "N": 4}},
			},
			want: want{
				holdings: map[string]int{mergerBob: 3, mergerAlice: 3, "S": 4},
				poolNS:   10,
			},
		},
		{
			name: "merge: receivership pool director certificate is the donor",
			input: game.MergerInput1862{
				Type: "merge", Originator: "S", NewPrice: 100, Players: mergerPlayers(),
				Holders: []string{mergerAlice, mergerBob, "S"},
				Survivor: game.MergerParty1862{Name: "S", Price: 100, President: "",
					Holders: map[string]int{mergerPool: 3, mergerBob: 7}},
				Nonsurvivor: game.MergerParty1862{Name: "N", Price: 100, President: mergerAlice,
					Holders: map[string]int{mergerAlice: 3, "N": 7}},
			},
			want: want{
				holdings: map[string]int{mergerAlice: 3, mergerBob: 4, "S": 3},
				poolNS:   10,
				options: []game.MergerOption1862{
					{Holder: mergerAlice, Corp: "S", Percent: 30, Shares: 3, SellPrice: 150, RedeemPrice: 150},
					{Holder: mergerBob, Corp: "S", Percent: 10, Shares: 1, SellPrice: 50, RedeemPrice: 50},
				},
				cash: map[string]int{"S": 50},
			},
		},
		{
			name: "merge: president under 30% swaps for three market shares; remaining options",
			input: game.MergerInput1862{
				Type: "merge", Originator: "S", NewPrice: 100, Players: mergerPlayers(),
				Holders: []string{mergerAlice, mergerBob, mergerCarol, "S"},
				Survivor: game.MergerParty1862{Name: "S", Price: 100, President: mergerBob,
					Holders: map[string]int{mergerBob: 3, mergerPool: 4, mergerCarol: 3}},
				Nonsurvivor: game.MergerParty1862{Name: "N", Price: 100, President: mergerAlice,
					Holders: map[string]int{mergerAlice: 3, "N": 7}},
			},
			want: want{
				holdings: map[string]int{mergerAlice: 2, mergerBob: 3, mergerCarol: 2, "S": 3},
				poolNS:   10,
				options: []game.MergerOption1862{
					{Holder: mergerAlice, Corp: "S", Percent: 10, Shares: 1, SellPrice: 50, RedeemPrice: 50},
					{Holder: mergerBob, Corp: "S", Percent: 30, Shares: 3, SellPrice: 150, RedeemPrice: 150},
					{Holder: mergerCarol, Corp: "S", Percent: 10, Shares: 1, SellPrice: 50, RedeemPrice: 50},
				},
				cash: map[string]int{"S": 50},
			},
		},
		{
			name: "merge: chartered survivor IPO moves to the pool; treasury holder swaps",
			input: game.MergerInput1862{
				Type: "merge", Originator: "S", NewPrice: 100, Players: mergerPlayers(),
				Holders: []string{mergerBob, mergerAlice, "S"},
				Survivor: game.MergerParty1862{Name: "S", Price: 100, President: mergerBob, Chartered: true,
					Holders: map[string]int{mergerBob: 6, "S": 4}},
				Nonsurvivor: game.MergerParty1862{Name: "N", Price: 100, President: mergerAlice,
					Holders: map[string]int{mergerAlice: 6, "N": 4}},
			},
			want: want{
				holdings: map[string]int{mergerBob: 3, mergerAlice: 3, "S": 2, mergerPool: 2},
				poolNS:   10,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, msg := game.ExchangeMerger1862(tc.input)
			if tc.want.wantError {
				if msg == "" {
					t.Fatal("expected an exchange error")
				}
				return
			}
			if msg != "" {
				t.Fatalf("unexpected exchange error: %s", msg)
			}
			for owner, wantCount := range tc.want.holdings {
				if got.SurvivorHoldings[owner] != wantCount {
					t.Errorf("survivor holding %s: want %d, got %d (all %v)",
						owner, wantCount, got.SurvivorHoldings[owner], got.SurvivorHoldings)
				}
			}
			for owner, count := range got.SurvivorHoldings {
				if _, ok := tc.want.holdings[owner]; !ok && count != 0 {
					t.Errorf("unexpected survivor holder %s with %d shares", owner, count)
				}
			}
			if tc.want.poolNS != 0 && got.NonsurvivorPool != tc.want.poolNS {
				t.Errorf("nonsurvivor pool: want %d, got %d", tc.want.poolNS, got.NonsurvivorPool)
			}
			if len(got.Options) != len(tc.want.options) {
				t.Fatalf("options: want %v, got %v", tc.want.options, got.Options)
			}
			for i, wantOpt := range tc.want.options {
				if got.Options[i] != wantOpt {
					t.Errorf("option %d: want %+v, got %+v", i, wantOpt, got.Options[i])
				}
			}
			for owner, wantCash := range tc.want.cash {
				if got.Cash[owner] != wantCash {
					t.Errorf("cash %s: want %d, got %d", owner, wantCash, got.Cash[owner])
				}
			}
			for owner, cash := range got.Cash {
				if _, ok := tc.want.cash[owner]; !ok && cash != 0 {
					t.Errorf("unexpected cash for %s: %d", owner, cash)
				}
			}
		})
	}
}

func Test1862MergeCommand(t *testing.T) {
	// WNR (chartered) at 182r merges into ESR (unchartered) at 100p:
	// new price 191r, new par 100p.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "WNR par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 WNR @100")            // WNR floats: cash 820, 3 tokens
	mustSucceed(t, tc, "Alice buys 1 WNR @100 from WNR") // Alice 4, WNR IPO 4
	mustSucceed(t, tc, "WNR value 182")
	mustSucceed(t, tc, "ESR par 74 Bob unchartered")
	mustSucceed(t, tc, "Bob buys 2 ESR") // Bob 5, ESR 5, floats
	mustSucceed(t, tc, "ESR value 100")
	state := tc.State()
	wnrCash := state.Companies["WNR"].Cash
	esr := state.Companies["ESR"]
	if esr.Value != 100 || esr.MarketPos != idx1862(t, 100) {
		t.Fatalf("ESR price before merge: %d at %v", esr.Value, esr.MarketPos)
	}
	if state.Companies["WNR"].Value != 182 {
		t.Fatalf("WNR price before merge: %d", state.Companies["WNR"].Value)
	}
	esrCashBefore := esr.Cash

	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "WNR trainless") // both have a train now
	mustSucceed(t, tc, "ESR trainless")
	res := mustSucceed(t, tc, "merge WNR + ESR")
	if esr.Value != 191 || esr.MarketPos != idx1862(t, 191) {
		t.Errorf("new price: want 191r, got %d at %v", esr.Value, esr.MarketPos)
	}
	if esr.Par != 100 || esr.OriginalPar != 100 {
		t.Errorf("new par: want 100p, got %d (original %d)", esr.Par, esr.OriginalPar)
	}
	if !has1862(res, "New share price: £191") || !has1862(res, "par: £100") {
		t.Errorf("merge effects should announce the new price and par: %v", res.Effects)
	}
	if !sameTakeovers(state.Takeovers, game.Takeover{Company: "WNR", By: "ESR"}) {
		t.Errorf("merge must record a takeover entry: %v", state.Takeovers)
	}
	// Survivor holdings from the hand trace: BOB 4, ALICE 2, ESR company 3, pool 1.
	wantHold := map[string]int{"BOB": 4, "ALICE": 2, "ESR": 3, game.PoolOwner: 1}
	for _, owner := range []string{"BOB", "ALICE", "ESR", game.PoolOwner} {
		if got := state.GetSharesHeld(owner, "ESR"); got != wantHold[owner] {
			t.Errorf("ESR holding %s: want %d, got %d", owner, wantHold[owner], got)
		}
	}
	if got := state.GetTotalSharesHeld("ESR"); got != 10 {
		t.Errorf("survivor total shares: want 10, got %d", got)
	}
	// Assets moved; survivor tokens union; WNR restarts.
	if got := state.Companies["ESR"].Cash; got != esrCashBefore+wnrCash {
		t.Errorf("WNR cash moved to ESR: want %d, got %d", esrCashBefore+wnrCash, got)
	}
	if got := state.Companies["ESR"].Tokens; got != 3 {
		t.Errorf("tokens union: want 3, got %d", got)
	}
	w := state.Companies["WNR"]
	if w == nil || w.Par != 0 || w.Floated || w.MarketPos != game.NotOnMarket || w.Tokens != 0 || !w.Done || w.President != "" {
		t.Errorf("nonsurvivor must restart: %+v", w)
	}
	if got := state.GetTotalSharesHeld("WNR"); got != 0 {
		t.Errorf("nonsurvivor shares cleared on restart: got %d", got)
	}
	if state.Companies["ESR"].President != "BOB" {
		t.Errorf("survivor president: want BOB, got %q", state.Companies["ESR"].President)
	}
	// Two option certificates (10% each at 191/2 = 95) are announced.
	optionLines := 0
	for _, effect := range res.Effects {
		if strings.Contains(effect, "option certificate") && strings.Contains(effect, "sell for") {
			optionLines++
		}
	}
	if optionLines != 2 {
		t.Errorf("want 2 option certificate lines, got %d: %v", optionLines, res.Effects)
	}
	// The restarted WNR can start again.
	mustSucceed(t, tc, "WNR par 100 Alice")

	// Merge eligibility refusals and LNER.
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "WNR par 100 Alice")
	mustSucceed(t, tc2, "ESR par 100 Bob")
	mustSucceed(t, tc2, "next OR")
	mustRefuse(t, tc2, "merge WNR + ESR", "has not floated")
	mustRefuse(t, tc2, "merge WNR + WNR", "cannot merge with itself")
	mustRefuse(t, tc2, "merge NOPE + ESR", "not found")
	mustRefuse(t, tc2, "merge WNR + NOPE", "not found")

	// Undo removes the merge takeover entry.
	tcUndo := new1862(t, "Alice", "Bob")
	mustSucceed(t, tcUndo, "WNR par 100 Alice")
	mustSucceed(t, tcUndo, "Bob buys 2 WNR @100")
	mustSucceed(t, tcUndo, "WNR value 182")
	mustSucceed(t, tcUndo, "ESR par 100 Bob unchartered")
	mustSucceed(t, tcUndo, "Alice buys 2 ESR")
	mustSucceed(t, tcUndo, "ESR value 100")
	mustSucceed(t, tcUndo, "next OR")
	mustSucceed(t, tcUndo, "merge WNR + ESR")
	if !sameTakeovers(tcUndo.State().Takeovers, game.Takeover{Company: "WNR", By: "ESR"}) {
		t.Fatalf("merge takeover before undo: %v", tcUndo.State().Takeovers)
	}
	tcUndo.Execute("undo")
	if got := tcUndo.State().Takeovers; len(got) != 0 {
		t.Errorf("undo merge must remove the takeover entry: %v", got)
	}
}

func Test1862MergeNorunAndLNER(t *testing.T) {
	// Acquisition (norun): the survivor is marked done this OR; merge leaves
	// the survivor free to run if it had not run.
	buildPair := func(t *testing.T) *testutil.Context {
		tc := new1862(t, "Alice", "Bob")
		mustSucceed(t, tc, "WNR par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 WNR @100")
		mustSucceed(t, tc, "WNR value 100")
		mustSucceed(t, tc, "ESR par 100 Bob unchartered")
		mustSucceed(t, tc, "Alice buys 2 ESR") // Alice 5, ESR 5, floats
		mustSucceed(t, tc, "ESR value 100")
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "WNR trainless") // both have a train now
		mustSucceed(t, tc, "ESR trainless")
		return tc
	}
	tc := buildPair(t)
	mustSucceed(t, tc, "merge WNR + ESR norun")
	if !sameTakeovers(tc.State().Takeovers, game.Takeover{Company: "WNR", By: "ESR"}) {
		t.Errorf("acquisition must record the merge takeover entry: %v", tc.State().Takeovers)
	}
	if !tc.State().Companies["ESR"].Done {
		t.Error("norun must mark the survivor done for this OR")
	}
	if tc.State().Companies["ESR"].Par != 100 {
		t.Errorf("norun survivor par: %d", tc.State().Companies["ESR"].Par)
	}
	// Merge (no norun) does not mark the survivor done.
	tc2 := buildPair(t)
	res := mustSucceed(t, tc2, "merge WNR + ESR")
	if tc2.State().Companies["ESR"].Done {
		t.Error("an OR-start merge must not mark the survivor done")
	}
	if !has1862(res, "merges into") {
		t.Errorf("merge message: %q", res.Message)
	}

	// LNER: cert limit = largest portfolio, chartered IPO to the pool, no new
	// corporation, no mergers, selling no longer moves prices, end after OR 3.
	tc3 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc3, "Alice cash +5000")
	mustSucceed(t, tc3, "ECR par 100 Alice")
	mustSucceed(t, tc3, "Alice buys 2 ECR @100")
	mustSucceed(t, tc3, "Alice buys 5 ECR @100 from ECR") // Alice 10 ECR
	mustSucceed(t, tc3, "WNR par 100 Alice")
	mustSucceed(t, tc3, "Alice buys 2 WNR @100")
	mustSucceed(t, tc3, "Alice buys 1 WNR @100 from WNR") // Alice 6 WNR, WNR IPO 4
	state := tc3.State()
	if got := state.GetSharesHeld("ALICE", "ECR") + state.GetSharesHeld("ALICE", "WNR"); got != 16 {
		t.Fatalf("Alice portfolio: want 16 shares, got %d", got)
	}
	if got := state.GetSharesHeld("WNR", "WNR"); got != 4 {
		t.Fatalf("WNR IPO before LNER: want 4, got %d", got)
	}
	res = mustSucceed(t, tc3, "lner")
	if !state.LNERFormed {
		t.Fatal("lner must set LNERFormed")
	}
	if got := state.CertLimit; got != 16 {
		t.Errorf("LNER cert limit: want 16 (160%% / 10), got %d", got)
	}
	if got := state.GetSharesHeld("WNR", "WNR"); got != 0 {
		t.Errorf("chartered IPO must move to the pool: company holds %d", got)
	}
	if got := state.GetPoolShares("WNR"); got != 4 {
		t.Errorf("chartered IPO in the pool: want 4, got %d", got)
	}
	if !has1862(res, "16") || !has1862(res, "OR 3") {
		t.Errorf("LNER effects: %v / %q", res.Effects, res.Message)
	}
	mustRefuse(t, tc3, "lner", "already formed")
	mustRefuse(t, tc3, "SVR par 100 Bob", "LNER")
	mustRefuse(t, tc3, "merge ECR + WNR", "no more mergers")
	// Selling no longer moves prices after the LNER.
	wnr := state.Companies["WNR"]
	priceBefore := wnr.Value
	mustSucceed(t, tc3, "Alice sells 1 WNR")
	if wnr.Value != priceBefore {
		t.Errorf("selling after the LNER must not move the price: %d → %d", priceBefore, wnr.Value)
	}
	if state.GetPoolShares("WNR") != 5 {
		t.Errorf("pool after the LNER sale: want 5, got %d", state.GetPoolShares("WNR"))
	}
	// Final SR + three ORs, then the game ends on the next transition.
	mustSucceed(t, tc3, "next SR")
	mustSucceed(t, tc3, "next OR") // OR 1
	mustSucceed(t, tc3, "next OR") // OR 2
	mustSucceed(t, tc3, "next OR") // OR 3
	if state.GameOver {
		t.Fatal("the game must not end before the third OR finishes")
	}
	res = mustSucceed(t, tc3, "next SR")
	if !state.GameOver {
		t.Fatal("the game must end after the third OR transition")
	}
	if !has1862(res, "LNER") {
		t.Errorf("end message should mention the LNER: %q", res.Message)
	}
	if len(state.FinalScores) != 2 {
		t.Errorf("final scores: %v", state.FinalScores)
	}
}

func Test1862RefinanceCommand(t *testing.T) {
	// ESR unchartered parred at 71 (original par snaps to 68), now 110, Bob
	// holds 50%: returns 2 to the pool, keeps 3 (one option), bank pays 680.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ESR par 71 Bob unchartered")
	mustSucceed(t, tc, "Bob buys 2 ESR") // Bob 5, ESR 5, floats
	mustSucceed(t, tc, "ESR value 110")
	state := tc.State()
	esr := state.Companies["ESR"]
	cashBefore := esr.Cash
	bobBefore := state.Players["BOB"].Cash

	res := mustSucceed(t, tc, "ESR refinance")
	if got := state.GetSharesHeld("BOB", "ESR"); got != 3 {
		t.Errorf("Bob after refinance: want 3, got %d", got)
	}
	if got := state.GetSharesHeld("ESR", "ESR"); got != 3 {
		t.Errorf("ESR treasury after refinance: want 3, got %d", got)
	}
	if got := state.GetPoolShares("ESR"); got != 4 {
		t.Errorf("pool after refinance: want 4, got %d", got)
	}
	if got := state.GetTotalSharesHeld("ESR"); got != 10 {
		t.Errorf("total shares after refinance: want 10, got %d", got)
	}
	if esr.Cash != cashBefore+680 {
		t.Errorf("refinance payment: want +680 (%d), got %d", cashBefore+680, esr.Cash)
	}
	if esr.Value != 110 {
		t.Errorf("refinance must not move the price: %d", esr.Value)
	}
	if state.Players["BOB"].Cash != bobBefore {
		t.Errorf("refinance pays no cash to holders: Bob %d → %d", bobBefore, state.Players["BOB"].Cash)
	}
	if esr.President != "BOB" || esr.Receivership {
		t.Errorf("refinance presidency: president %q receivership %v", esr.President, esr.Receivership)
	}
	if !has1862(res, "reorganized") || !has1862(res, "680") {
		t.Errorf("refinance effects: %v / %q", res.Effects, res.Message)
	}
	if len(state.Takeovers) != 0 {
		t.Errorf("refinance must not record a takeover entry: %v", state.Takeovers)
	}
	// Option prices: Bob's 50% certificate 275/55, the treasury's 10% 55/55.
	if !has1862(res, "50% option certificate") || !has1862(res, "275") || !has1862(res, "55") {
		t.Errorf("refinance option lines missing: %v", res.Effects)
	}
	// Undo restores everything.
	tc.Execute("undo")
	state = tc.State()
	esr = state.Companies["ESR"]
	if state.GetSharesHeld("BOB", "ESR") != 5 || state.GetSharesHeld("ESR", "ESR") != 5 ||
		state.GetPoolShares("ESR") != 0 || esr.Cash != cashBefore || esr.Value != 110 {
		t.Errorf("undo refinance: Bob %d ESR %d pool %d cash %d value %d",
			state.GetSharesHeld("BOB", "ESR"), state.GetSharesHeld("ESR", "ESR"),
			state.GetPoolShares("ESR"), esr.Cash, esr.Value)
	}
	// Unstarted company cannot refinance.
	mustRefuse(t, tc, "WNR refinance", "not in play")

	// President ends below 30% → receivership.
	tc2 := new1862(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "ESR par 56 Bob unchartered")
	mustSucceed(t, tc2, "Bob buys 2 ESR")      // Bob 5
	mustSucceed(t, tc2, "Alice buys 2 ESR")    // Alice 2, ESR 3
	res = mustSucceed(t, tc2, "ESR refinance") // Bob 50% → 3 kept incl option; Alice 20%→1; ESR 3→1; pool?
	esr2 := tc2.State().Companies["ESR"]
	if esr2.President != "BOB" && !esr2.Receivership {
		t.Errorf("refinance presidency outcome: %+v", esr2)
	}
	_ = res
	_ = tc
}

func Test1862EndConditionsAndScores(t *testing.T) {
	// 1000e ends the game at the end of the current OR (existing e-cell flow).
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ECR par 100 Alice")
	mustSucceed(t, tc, "ECR value 1000") // 1000e (66)
	if tc.State().Companies["ECR"].MarketPos != idx1862(t, 1000) {
		t.Fatalf("value 1000 should snap to 1000e, got %v", tc.State().Companies["ECR"].MarketPos)
	}
	if tc.State().GameOver {
		t.Fatal("1000e sets the endgame flag; the next `next` finishes")
	}
	res := mustSucceed(t, tc, "next OR")
	if !tc.State().GameOver {
		t.Fatal("the next transition after 1000e must end the game")
	}
	if !has1862(res, "endgame") {
		t.Errorf("end message: %q", res.Message)
	}

	// Bank below £0 before the LNER: hint, then end_game records it.
	tc2 := new1862(t, "Alice", "Bob")
	res = mustSucceed(t, tc2, "banksize 1000")
	if !tc2.State().BankBroken || !has1862(res, "bank is below") {
		t.Errorf("empty bank hint missing: bankBroken %v effects %v", tc2.State().BankBroken, res.Effects)
	}
	if tc2.State().GameOver {
		t.Fatal("the bank hint must not end the game by itself")
	}
	mustSucceed(t, tc2, "end_game")
	if !tc2.State().GameOver {
		t.Fatal("end_game must record the end of the game")
	}

	// Trainless corporations score at half price; the rest at market price.
	tc3 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc3, "WNR par 100 Alice") // Alice 1000 − 300 = 700
	mustSucceed(t, tc3, "WNR value 100")
	mustSucceed(t, tc3, "end_game")
	state := tc3.State()
	// Alice: £700 cash + 3 shares × £50 (half of 100) = 850.
	if got := state.FinalScores["ALICE"]; got != 850 {
		t.Errorf("trainless final score: want 850, got %d", got)
	}
	if got := state.FinalScores["BOB"]; got != 1000 {
		t.Errorf("Bob score: want 1000, got %d", got)
	}
}

// ---------------------------------------------------------------------------
// Randomized commands: share invariant, non-negative cash, refusals
// ---------------------------------------------------------------------------

func Test1862RandomCommandsKeepInvariants(t *testing.T) {
	companies := game.Tickers1862()
	players := []string{"ALICE", "BOB", "CAROL", "DAVE", "EVE"}
	parPrices := append([]int{}, game.ParPrices1862Unchartered()...)
	phases := []int{54, 56, 58, 60, 62, 68, 71, 74, 82, 90, 100, 144, 182, 220, 400, 1000}

	for _, count := range []int{3, 4, 5} {
		count := count
		t.Run(fmt.Sprintf("%d players", count), func(t *testing.T) {
			tc := testutil.NewContext(t)
			tc.Execute("variant 1862")
			for i := 0; i < count; i++ {
				tc.Execute("player " + players[i] + " 1000")
			}
			rng := rand.New(rand.NewPCG(uint64(count), 1862))
			pick := func(list []string) string { return list[rng.IntN(len(list))] }
			pickCompany := func() string { return pick(companies) }
			pickPlayer := func() string { return players[rng.IntN(count)] }
			pickPar := func() int { return parPrices[rng.IntN(len(parPrices))] }

			randomCommand := func() string {
				switch rng.IntN(24) {
				case 0:
					if rng.IntN(3) == 0 {
						return fmt.Sprintf("%s par %d %s unchartered", pickCompany(), pickPar(), pickPlayer())
					}
					return fmt.Sprintf("%s par %d %s", pickCompany(), pickPar(), pickPlayer())
				case 1:
					return fmt.Sprintf("%s buys %d %s", pickPlayer(), rng.IntN(3)+1, pickCompany())
				case 2:
					return fmt.Sprintf("%s buys %d %s from %s", pickPlayer(), rng.IntN(3)+1, pickCompany(), pickCompany())
				case 3:
					return fmt.Sprintf("%s buys %d %s from POOL", pickPlayer(), rng.IntN(3)+1, pickCompany())
				case 4:
					return fmt.Sprintf("%s sells %d %s", pickPlayer(), rng.IntN(4)+1, pickCompany())
				case 5:
					return fmt.Sprintf("%s sells %d %s @%d flat", pickPlayer(), rng.IntN(3)+1, pickCompany(), rng.IntN(300))
				case 6:
					return fmt.Sprintf("%s tokens %d", pickCompany(), rng.IntN(8)+1)
				case 7:
					return pickCompany() + " trainless"
				case 8:
					return fmt.Sprintf("%s dividends %d", pickCompany(), rng.IntN(400))
				case 9:
					return fmt.Sprintf("%s revenue %d %s", pickCompany(), rng.IntN(400), pick([]string{"keep", "dividend"}))
				case 10:
					return fmt.Sprintf("%s hudson %d", pickCompany(), rng.IntN(200))
				case 11:
					return pickCompany() + " refinance"
				case 12:
					if rng.IntN(2) == 0 {
						return fmt.Sprintf("merge %s + %s", pickCompany(), pickCompany())
					}
					return fmt.Sprintf("merge %s + %s norun", pickCompany(), pickCompany())
				case 13:
					return pickCompany() + " bankrupt"
				case 14:
					return "close " + pickCompany()
				case 15:
					return fmt.Sprintf("%s value %d", pickCompany(), phases[rng.IntN(len(phases))])
				case 16:
					return pickPlayer() + " cash +100"
				case 17:
					if rng.IntN(2) == 0 {
						return "next OR"
					}
					return "next SR"
				case 18:
					return "lner"
				case 19:
					return fmt.Sprintf("%s sells %d %s @%d", pickCompany(), rng.IntN(3)+1, pickCompany(), rng.IntN(300))
				case 20:
					return fmt.Sprintf("%s buys %d %s @%d", pickPlayer(), rng.IntN(3)+1, pickCompany(), rng.IntN(300))
				case 21:
					return fmt.Sprintf("%s par %d %s bid %d", pickCompany(), pickPar(), pickPlayer(), 5*(rng.IntN(40)))
				case 22:
					return "end_game"
				default:
					return "undo"
				}
			}

			cashNeutral := func(command, cmdType string, delta int) bool {
				switch cmdType {
				case "next", "value", "trainless", "lner", "dividends":
					return delta == 0
				case "buy":
					return delta <= 0
				case "sell":
					return delta >= 0
				case "par":
					return delta <= 0
				case "tokens":
					return delta <= 0
				case "revenue":
					return delta >= 0
				case "refinance", "merge":
					return delta >= 0
				case "close":
					return delta <= 0
				}
				return true
			}

			executed := 0
			for i := 0; i < 1500; i++ {
				command := randomCommand()
				cmd, err := game.ParseCommand(command)
				if err != nil || cmd == nil {
					continue
				}
				before := tc.State()
				beforeJSON, _ := json.Marshal(before)
				beforeMoney := moneyTotal1862(before)
				res := tc.Service().Execute(cmd)
				tc.Sync()
				state := tc.State()
				executed++

				if !res.Success {
					afterJSON, _ := json.Marshal(state)
					if string(beforeJSON) != string(afterJSON) {
						t.Fatalf("%q failed (%s) but changed the state", command, res.Message)
					}
					continue
				}
				if !res.StateChanged {
					continue
				}
				// Every started corporation always has exactly ten shares.
				for name, comp := range state.Companies {
					if comp == nil {
						continue
					}
					if comp.Par > 0 {
						if got := state.GetTotalSharesHeld(name); got != 10 {
							t.Fatalf("after %q: started %s has %d shares (want 10)", command, name, got)
						}
					}
				}
				// No negative player or company cash.
				for pname, player := range state.Players {
					if player.Cash < 0 {
						t.Fatalf("after %q: player %s has negative cash %d", command, pname, player.Cash)
					}
				}
				for cname, comp := range state.Companies {
					if comp != nil && comp.Cash < 0 {
						t.Fatalf("after %q: company %s has negative cash %d", command, cname, comp.Cash)
					}
				}
				// Money: the explicit bank balance is always BankSize minus the
				// tracked cash, and total cash changes only where a rule allows.
				if moneyTotal1862(state)+state.GetBankRemaining() != state.BankSize {
					t.Fatalf("after %q: money is not conserved (cash %d + bank %d != %d)",
						command, moneyTotal1862(state), state.GetBankRemaining(), state.BankSize)
				}
				if cmd.Type != game.CmdUndo && cmd.Type != game.CmdEndGame && cmd.Type != game.CmdBankrupt && cmd.Type != game.CmdHudson {
					if !cashNeutral(command, string(cmd.Type), moneyTotal1862(state)-beforeMoney) {
						t.Fatalf("after %q: money changed by %d in a way the rules do not allow",
							command, moneyTotal1862(state)-beforeMoney)
					}
				}
				if state.GameOver {
					// Only undo is available after the game ended; undo and continue.
					undo := tc.Service().Execute(mustParse(t, "undo"))
					tc.Sync()
					if !undo.Success {
						t.Fatalf("undo after game over failed: %s", undo.Message)
					}
				}
			}
			if executed < 1000 {
				t.Errorf("expected most random commands to parse, executed %d", executed)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Review checks: finishing without revenue, shared parser shapes,
// half-certificate sales, step order
// ---------------------------------------------------------------------------

func Test1862DoneWithoutRevenueWithholds(t *testing.T) {
	// Finishing the turn without a revenue decision runs the engine's skip!
	// withhold: counts as operated and moves the price 1 left (2 cells) with
	// an effect line.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "WNR par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 WNR @100") // float
	mustSucceed(t, tc, "next OR")
	res := mustSucceed(t, tc, "WNR done")
	state := tc.State()
	wnr := state.Companies["WNR"]
	if !wnr.Operated || wnr.LastRevenue != 0 {
		t.Errorf("done without revenue must mark operated: operated %v lastRevenue %d",
			wnr.Operated, wnr.LastRevenue)
	}
	if wnr.Value != 90 || wnr.MarketPos != idx1862(t, 90) {
		t.Errorf("withhold from 100p must go 1 left (2 cells): want 90p, got %d at %v",
			wnr.Value, wnr.MarketPos)
	}
	if !has1862(res, "withholds") || !has1862(res, "price") {
		t.Errorf("done without revenue should report the withhold movement: %v", res.Effects)
	}
	if got := state.GetTotalSharesHeld("WNR"); got != 10 {
		t.Errorf("total WNR shares: want 10, got %d", got)
	}

	// A revenue decision already taken this turn is not moved a second time.
	tc2 := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc2, "WNR par 100 Alice")
	mustSucceed(t, tc2, "Bob buys 2 WNR @100")
	mustSucceed(t, tc2, "next OR")
	mustSucceed(t, tc2, "WNR revenue 100 keep") // 100p → 90p
	res = mustSucceed(t, tc2, "WNR done")
	if got := tc2.State().Companies["WNR"].Value; got != 90 {
		t.Errorf("done after revenue must not move again: want 90, got %d", got)
	}
	if has1862(res, "withholds") {
		t.Errorf("done after revenue must not report a zero withhold: %v", res.Effects)
	}
}

func Test1862AcquisitionEndsTurnWithoutWithhold(t *testing.T) {
	buildPair := func(t *testing.T) *testutil.Context {
		tc := new1862(t, "Alice", "Bob")
		mustSucceed(t, tc, "WNR par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 WNR @100")
		mustSucceed(t, tc, "WNR value 100")
		mustSucceed(t, tc, "ESR par 100 Bob unchartered")
		mustSucceed(t, tc, "Alice buys 2 ESR") // ESR floats
		mustSucceed(t, tc, "ESR value 100")
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "WNR trainless") // both have a train now
		mustSucceed(t, tc, "ESR trainless")
		return tc
	}
	// 7.14: an acquisition ends the survivor's operating turn without a
	// zero-withhold price drop (the new price 150 must stay 150).
	tc := buildPair(t)
	res := mustSucceed(t, tc, "merge WNR + ESR norun")
	esr := tc.State().Companies["ESR"]
	if !esr.Done {
		t.Error("norun acquisition must finish the survivor's turn")
	}
	if esr.Value != 150 {
		t.Errorf("acquisition must not withhold-drop the survivor: want 150, got %d", esr.Value)
	}
	if has1862(res, "withholds") {
		t.Errorf("acquisition must not withhold $0: %v", res.Effects)
	}

	// If the surviving corporation already took its revenue decision this
	// turn, the acquisition only marks it done and does not move the price.
	tc2 := buildPair(t)
	mustSucceed(t, tc2, "ESR revenue 50 dividend") // no price move, decision recorded
	res = mustSucceed(t, tc2, "merge WNR + ESR norun")
	esr2 := tc2.State().Companies["ESR"]
	if !esr2.Done {
		t.Error("norun acquisition must mark the survivor done")
	}
	if esr2.Value != 150 {
		t.Errorf("acquisition after a revenue decision moved the survivor: want 150, got %d", esr2.Value)
	}
	if has1862(res, "withholds") {
		t.Errorf("acquisition after a revenue decision must not withhold again: %v", res.Effects)
	}
}

func Test1862PartialDirectorSaleRestrictions(t *testing.T) {
	// A president holding only the 30% director certificate cannot sell a
	// partial certificate to the pool when no other player holds 30% and the
	// pool lacks the shares to make change (can_dump?).
	tc := new1862(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "ECR par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 ECR @100") // float; Alice holds the cert only
	mustRefuse(t, tc, "Alice sells 1 ECR", "director certificate")
	mustRefuse(t, tc, "Alice sells 2 ECR", "director certificate")
	if got := tc.State().GetSharesHeld("ALICE", "ECR"); got != 3 {
		t.Errorf("refused partial director sale changed holdings: Alice %d", got)
	}

	// With another player holding 30% the partial sale is allowed and the
	// presidency changes hands.
	mustSucceed(t, tc, "Bob buys 1 ECR @100") // Bob 3 (30%)
	res := mustSucceed(t, tc, "Alice sells 1 ECR")
	state := tc.State()
	ecr := state.Companies["ECR"]
	if ecr.President != "BOB" || state.GetSharesHeld("ALICE", "ECR") != 2 {
		t.Errorf("sale with a 30%% successor: president %q Alice %d", ecr.President, state.GetSharesHeld("ALICE", "ECR"))
	}
	if ecr.Value != 95 || ecr.MarketPos != idx1862(t, 95) {
		t.Errorf("sale from 100p: want 95r, got %d at %v", ecr.Value, ecr.MarketPos)
	}
	if !has1862(res, "Presidency") {
		t.Errorf("sale effects should report the presidency change: %v", res.Effects)
	}

	// With the pool holding enough shares, the partial sale is allowed even
	// without a 30% successor; dropping below 30% enters receivership.
	tc2 := new1862(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "ECR par 100 Alice")
	mustSucceed(t, tc2, "Bob buys 2 ECR @100")          // float
	mustSucceed(t, tc2, "Bob buys 2 ECR @100 from ECR") // Bob 4 → president
	mustSucceed(t, tc2, "Bob sells 2 ECR")              // pool 2; Alice becomes president
	res = mustSucceed(t, tc2, "Alice sells 1 ECR")      // pool 2 covers the 2-share diff
	state = tc2.State()
	ecr = state.Companies["ECR"]
	if !ecr.Receivership || ecr.President != "" {
		t.Errorf("receivership expected: president %q receivership %v", ecr.President, ecr.Receivership)
	}
	if got := state.GetPoolShares("ECR"); got != 3 {
		t.Errorf("pool after partial sale: want 3, got %d", got)
	}
	if got := state.GetSharesHeld("ALICE", "ECR"); got != 2 {
		t.Errorf("Alice keeps her plain 10%% shares: want 2, got %d", got)
	}
	if !has1862(res, "receivership") {
		t.Errorf("sale effects should report receivership: %v", res.Effects)
	}

	// The 30% director certificate cannot be bought directly from the pool,
	// and while in receivership it occupies three of the pool's shares: only
	// the ordinary pool shares beyond those three can be bought.
	mustRefuse(t, tc2, "Carol buys 1 ECR from POOL", "director certificate")
	mustRefuse(t, tc2, "Carol buys 2 ECR from POOL", "director certificate")
	mustRefuse(t, tc2, "Carol buys 3 ECR from POOL", "president's share")
	if got := tc2.State().GetPoolShares("ECR"); got != 3 {
		t.Errorf("refused pool purchases must leave the pool at 3, got %d", got)
	}
	// Reaching 30% with ordinary shares makes Carol president and exchanges
	// three ordinary shares for the director certificate (counts unchanged).
	mustSucceed(t, tc2, "Carol buys 3 ECR @100 from ECR")
	if ecr = tc2.State().Companies["ECR"]; ecr.President != "CAROL" || ecr.Receivership {
		t.Errorf("Carol should take the presidency and end receivership: president %q receivership %v",
			ecr.President, ecr.Receivership)
	}
	if tc2.State().GetSharesHeld("CAROL", "ECR") != 3 || tc2.State().GetPoolShares("ECR") != 3 {
		t.Errorf("exchange keeps counts: Carol %d pool %d",
			tc2.State().GetSharesHeld("CAROL", "ECR"), tc2.State().GetPoolShares("ECR"))
	}
}

func Test1862SharedParserShapes(t *testing.T) {
	// Parser shapes added for 1862 must not leak into other variants.
	other := testutil.NewContext(t) // 18Mex tracker: market-less company
	other.Execute("player Alice 1000")
	other.Execute("PRR float 100 10")
	mustRefuse(t, other, "Alice sells 1 PRR flat", "only available in 1862")
	mustRefuse(t, other, "merge PRR + B&O norun", "only available in 1862")

	// `buys` still reaches the share parser for ordinary share purchases.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ECR par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 ECR @100")
	if got := tc.State().GetSharesHeld("BOB", "ECR"); got != 2 {
		t.Errorf("buys share parser: Bob holds %d ECR, want 2", got)
	}
}

// ---------------------------------------------------------------------------
// Dashboard bug fixes and review round 2
// ---------------------------------------------------------------------------

func Test1862DepartingCompanyLeavesOperatingQueue(t *testing.T) {
	buildActive := func(t *testing.T) *testutil.Context {
		t.Helper()
		tc := new1862(t, "Alice", "Bob")
		mustSucceed(t, tc, "WNR par 100 Alice")
		mustSucceed(t, tc, "Bob buys 2 WNR @100")
		mustSucceed(t, tc, "WNR value 182")
		mustSucceed(t, tc, "ESR par 100 Bob unchartered")
		mustSucceed(t, tc, "Alice buys 2 ESR")
		mustSucceed(t, tc, "ESR value 100")
		mustSucceed(t, tc, "next OR")
		st := tc.State()
		if fmt.Sprint(st.ORQueue) != "[WNR ESR]" || st.ActiveCompany != "WNR" {
			t.Fatalf("setup queue: want [WNR ESR] active WNR, got %v active %q", st.ORQueue, st.ActiveCompany)
		}
		return tc
	}

	// A merged-away company must leave the frozen operating queue; when it
	// was active the spotlight moves to the next eligible corporation.
	tc := buildActive(t)
	res := mustSucceed(t, tc, "merge WNR + ESR")
	st := tc.State()
	if fmt.Sprint(st.ORQueue) != "[ESR]" || st.ActiveCompany != "ESR" {
		t.Errorf("after merge WNR + ESR: queue %v active %q (want [ESR] active ESR)", st.ORQueue, st.ActiveCompany)
	}
	if has1862(res, "All 10") || !has1862(res, "cancelled") {
		t.Errorf("merge message must agree the absorbed shares are cleared: %q %v", res.Message, res.Effects)
	}

	// Bankruptcy removes the active corporation from the queue too.
	tc2 := buildActive(t)
	mustSucceed(t, tc2, "WNR bankrupt")
	st = tc2.State()
	if fmt.Sprint(st.ORQueue) != "[ESR]" || st.ActiveCompany != "ESR" {
		t.Errorf("after bankrupt WNR: queue %v active %q (want [ESR] active ESR)", st.ORQueue, st.ActiveCompany)
	}

	// Closing the active corporation advances the spotlight.
	tc3 := buildActive(t)
	mustSucceed(t, tc3, "close WNR")
	st = tc3.State()
	if _, exists := st.Companies["WNR"]; exists {
		t.Error("close WNR must delete the company")
	}
	if fmt.Sprint(st.ORQueue) != "[ESR]" || st.ActiveCompany != "ESR" {
		t.Errorf("after close WNR: queue %v active %q (want [ESR] active ESR)", st.ORQueue, st.ActiveCompany)
	}

	// Closing a corporation that is not active removes it without disturbing
	// the active company.
	tc4 := buildActive(t)
	mustSucceed(t, tc4, "close ESR")
	st = tc4.State()
	if fmt.Sprint(st.ORQueue) != "[WNR]" || st.ActiveCompany != "WNR" {
		t.Errorf("after close ESR: queue %v active %q (want [WNR] active WNR)", st.ORQueue, st.ActiveCompany)
	}
}

func Test1862DividendsStoresLastRevenue(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "WNR par 90 Alice")
	mustSucceed(t, tc, "Bob buys 2 WNR @90")
	mustSucceed(t, tc, "WNR dividends 100")
	wnr := tc.State().Companies["WNR"]
	if wnr.LastRevenue != 100 || !wnr.Operated {
		t.Errorf("1862 dividends must record LastRevenue and Operated like revenue: lastRevenue %d operated %v",
			wnr.LastRevenue, wnr.Operated)
	}

	// Same consistency in 1849.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "ATA par 100 Alice")
	mustSucceed(t, tc2, "ATA dividends 100")
	ata := tc2.State().Companies["ATA"]
	if ata.LastRevenue != 100 || !ata.Operated {
		t.Errorf("1849 dividends must record LastRevenue and Operated like revenue: lastRevenue %d operated %v",
			ata.LastRevenue, ata.Operated)
	}
}

func Test1862UncharteredTreasurySharePayouts(t *testing.T) {
	// Price 68, treasury 50, five treasury shares, five shares with Bob.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ESR par 68 Bob unchartered")
	mustSucceed(t, tc, "Bob buys 2 ESR")
	mustSucceed(t, tc, "ESR tokens 2")
	mustSucceed(t, tc, "ESR cash -210")
	state := tc.State()
	esr := state.Companies["ESR"]
	bob := state.Players["BOB"]
	if esr.Cash != 50 || esr.Value != 68 ||
		state.GetSharesHeld("BOB", "ESR") != 5 || state.GetSharesHeld("ESR", "ESR") != 5 {
		t.Fatalf("setup: cash %d value %d Bob %d treasury %d",
			esr.Cash, esr.Value, state.GetSharesHeld("BOB", "ESR"), state.GetSharesHeld("ESR", "ESR"))
	}

	// revenue 60 dividend: per share 6; Bob +30, and the bank pays the five
	// treasury shares' 30 to the company (not the company paying itself).
	bobBefore := bob.Cash
	res := mustSucceed(t, tc, "ESR revenue 60 dividend")
	if esr.Cash != 80 || bob.Cash != bobBefore+30 {
		t.Errorf("unchartered revenue 60 dividend: ESR cash %d (want 80), Bob +%d (want 30)",
			esr.Cash, bob.Cash-bobBefore)
	}
	if !has1862(res, "ESR +£30") {
		t.Errorf("treasury share payout should be reported: %v", res.Effects)
	}

	// Undo, then hudson 40: delta 30; company pays 30, bank pays 7 per share
	// to all ten shares. Five treasury shares bring back 35, so cash 50-30+35=55.
	tc.Execute("undo")
	state = tc.State()
	esr = state.Companies["ESR"]
	bob = state.Players["BOB"]
	bobBefore = bob.Cash
	res = mustSucceed(t, tc, "ESR hudson 40")
	if esr.Cash != 55 || bob.Cash != bobBefore+35 {
		t.Errorf("unchartered hudson 40: ESR cash %d (want 55), Bob +%d (want 35)",
			esr.Cash, bob.Cash-bobBefore)
	}
	if esr.Value != 74 || esr.MarketPos != idx1862(t, 74) {
		t.Errorf("hudson 40 from 68: want 74p, got %d at %v", esr.Value, esr.MarketPos)
	}

	// Undo, then dividends 40 stays as it was: the company pays Bob 20 and
	// gets nothing from the bank for its treasury shares.
	tc.Execute("undo")
	state = tc.State()
	esr = state.Companies["ESR"]
	bob = state.Players["BOB"]
	bobBefore = bob.Cash
	mustSucceed(t, tc, "ESR dividends 40")
	if esr.Cash != 30 || bob.Cash != bobBefore+20 {
		t.Errorf("unchartered dividends 40: ESR cash %d (want 30), Bob +%d (want 20)",
			esr.Cash, bob.Cash-bobBefore)
	}
}

func Test1862PresidencyTakeoverAndReceivershipPool(t *testing.T) {
	// Normal purchase: at least 30% AND strictly more than the sitting
	// president. A tie keeps Alice; one more share makes Bob president.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ECR par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 ECR @100")
	mustSucceed(t, tc, "Bob buys 1 ECR @100 from ECR") // Bob 3 == Alice 3
	if got := tc.State().Companies["ECR"].President; got != "ALICE" {
		t.Errorf("a tie must not take the presidency: got %q", got)
	}
	res := mustSucceed(t, tc, "Bob buys 1 ECR @100 from ECR") // Bob 4 > Alice 3
	if got := tc.State().Companies["ECR"].President; got != "BOB" {
		t.Errorf("strictly larger 30%% holder must take the presidency: got %q", got)
	}
	if !has1862(res, "Presidency") {
		t.Errorf("presidency change should be reported: %v", res.Effects)
	}

	// Receivership: pool 4 = 3-share director certificate + 1 ordinary share.
	tc2 := new1862(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "ECR par 100 Alice")
	mustSucceed(t, tc2, "Bob buys 2 ECR @100")
	mustSucceed(t, tc2, "Bob buys 1 ECR @100 from ECR")   // Bob 3, ECR 4
	mustSucceed(t, tc2, "Carol buys 2 ECR @100 from ECR") // Carol 2, ECR 2
	mustSucceed(t, tc2, "Bob sells 3 ECR")                // Bob 0; pool 3; Alice 3 president
	mustSucceed(t, tc2, "Alice sells 1 ECR")              // Alice 2; pool 4; receivership
	state := tc2.State()
	ecr := state.Companies["ECR"]
	if !ecr.Receivership || ecr.President != "" || state.GetPoolShares("ECR") != 4 {
		t.Fatalf("receivership setup: president %q receivership %v pool %d",
			ecr.President, ecr.Receivership, state.GetPoolShares("ECR"))
	}
	mustRefuse(t, tc2, "Carol buys 2 ECR from POOL", "director certificate")
	mustRefuse(t, tc2, "Alice buys 2 ECR from POOL", "director certificate")
	mustRefuse(t, tc2, "Carol buys 3 ECR from POOL", "president's share")
	// Buying the single ordinary pool share gives Carol exactly 3 shares;
	// she becomes president and exchanges three shares for the certificate.
	res = mustSucceed(t, tc2, "Carol buys 1 ECR from POOL")
	if ecr.President != "CAROL" || ecr.Receivership {
		t.Errorf("buying out of receivership: president %q receivership %v", ecr.President, ecr.Receivership)
	}
	if state.GetSharesHeld("CAROL", "ECR") != 3 || state.GetPoolShares("ECR") != 3 {
		t.Errorf("exchange keeps counts: Carol %d pool %d",
			state.GetSharesHeld("CAROL", "ECR"), state.GetPoolShares("ECR"))
	}
	if !has1862(res, "exchanges") {
		t.Errorf("receivership exit should mention the certificate exchange: %v", res.Effects)
	}
}

func Test1862MergerAndRefinancePresidentHolderOrder(t *testing.T) {
	// Merge tie: BOB and ALICE both end with 3 shares. Holders order starts at
	// the originator's president BOB (TurnOrder starts with ALICE), so the
	// first holder with the most shares is BOB.
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ESR par 100 Bob")
	mustSucceed(t, tc, "Bob buys 2 ESR @100")
	mustSucceed(t, tc, "Bob buys 1 ESR @100 from ESR") // Bob 6, ESR 4
	mustSucceed(t, tc, "WNR par 100 Alice unchartered")
	mustSucceed(t, tc, "Alice buys 2 WNR")
	mustSucceed(t, tc, "Alice buys 1 WNR") // Alice 6, WNR 4
	mustSucceed(t, tc, "ESR value 100")
	mustSucceed(t, tc, "WNR value 100")
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "merge WNR + ESR")
	state := tc.State()
	esr := state.Companies["ESR"]
	if state.GetSharesHeld("ALICE", "ESR") != 3 || state.GetSharesHeld("BOB", "ESR") != 3 {
		t.Fatalf("merge tie holdings: Alice %d Bob %d",
			state.GetSharesHeld("ALICE", "ESR"), state.GetSharesHeld("BOB", "ESR"))
	}
	if esr.President != "BOB" || esr.Receivership {
		t.Errorf("merge tie must pick the first holder in holder order (BOB): president %q receivership %v",
			esr.President, esr.Receivership)
	}
	if state.GetTotalSharesHeld("WNR") != 0 {
		t.Errorf("absorbed shares must be cleared: %d", state.GetTotalSharesHeld("WNR"))
	}

	// Refinance tie: CAROL (originator president) and ALICE both keep 3
	// shares. TurnOrder starts with ALICE; holder order starts with CAROL.
	tc2 := new1862(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "ECR par 100 Carol")
	mustSucceed(t, tc2, "Carol buys 2 ECR @100")
	mustSucceed(t, tc2, "Alice buys 5 ECR @100 from ECR") // Alice 5 == Carol 5
	if got := tc2.State().Companies["ECR"].President; got != "CAROL" {
		t.Fatalf("setup president: want CAROL, got %q", got)
	}
	mustSucceed(t, tc2, "ECR refinance")
	state = tc2.State()
	ecr := state.Companies["ECR"]
	if state.GetSharesHeld("ALICE", "ECR") != 3 || state.GetSharesHeld("CAROL", "ECR") != 3 {
		t.Fatalf("refinance tie holdings: Alice %d Carol %d",
			state.GetSharesHeld("ALICE", "ECR"), state.GetSharesHeld("CAROL", "ECR"))
	}
	if ecr.President != "CAROL" || ecr.Receivership {
		t.Errorf("refinance tie must pick the first holder in holder order (CAROL): president %q receivership %v",
			ecr.President, ecr.Receivership)
	}
}

// `done` outside an operating round ends no turn: the price stays put.
func Test1862DoneInStockRoundChangesNothing(t *testing.T) {
	tc := new1862(t, "A", "B", "C")
	typeAll(t, tc, "ECR par 100 A bid 0", "A buys 2 ECR")
	typeAll(t, tc, "ECR done")
	ecr := tc.State().Companies["ECR"]
	if ecr.Value != 100 || ecr.Operated {
		t.Errorf("ECR done in SR: value %d, operated %v; want 100, false", ecr.Value, ecr.Operated)
	}
}

// Item 18: recording revenue above 0 means the company has a train, so the
// trainless mark clears with an effect line; revenue 0 changes nothing and a
// later `CO trainless` can set it again.
func Test1862RevenueClearsTrainless(t *testing.T) {
	setup := func(t *testing.T) (*testutil.Context, *game.Result) {
		t.Helper()
		tc := new1862(t, "Alice", "Bob")
		mustSucceed(t, tc, "ESR par 74 Alice unchartered")
		mustSucceed(t, tc, "Alice buys 2 ESR")
		if !tc.State().Companies["ESR"].Trainless {
			t.Fatal("a new company starts without a train")
		}
		mustSucceed(t, tc, "next OR")
		return tc, nil
	}

	t.Run("revenue 0 changes nothing", func(t *testing.T) {
		tc, _ := setup(t)
		res := mustSucceed(t, tc, "ESR revenue 0 keep")
		if !tc.State().Companies["ESR"].Trainless {
			t.Error("revenue 0 must leave the trainless mark")
		}
		if has1862(res, "has a train now") {
			t.Errorf("revenue 0 must not announce a train: %v", res.Effects)
		}
	})

	for _, command := range []string{"ESR revenue 40 keep", "ESR revenue 40 dividend", "ESR dividends 40", "ESR hudson 40"} {
		t.Run(command, func(t *testing.T) {
			tc, _ := setup(t)
			res := mustSucceed(t, tc, command)
			if tc.State().Companies["ESR"].Trainless {
				t.Errorf("%q must clear the trainless mark", command)
			}
			if !has1862(res, "has a train now") {
				t.Errorf("%q must add a short effect line: %v", command, res.Effects)
			}
		})
	}

	t.Run("undo restores it and trainless can set it again", func(t *testing.T) {
		tc, _ := setup(t)
		mustSucceed(t, tc, "ESR revenue 40 keep")
		if tc.State().Companies["ESR"].Trainless {
			t.Fatal("revenue must clear the mark before undo")
		}
		tc.Execute("undo")
		if !tc.State().Companies["ESR"].Trainless {
			t.Error("undo must restore the trainless mark")
		}
		mustSucceed(t, tc, "ESR revenue 40 keep")
		mustSucceed(t, tc, "ESR trainless")
		if !tc.State().Companies["ESR"].Trainless {
			t.Error("a later `CO trainless` must set the mark again")
		}
	})
}

// Item 18: two companies that both recorded revenue merge at full prices
// without extra typing. At price 60 each, the full-price merger is 90; while
// both were wrongly trainless it was 44.
func Test1862RevenueTrainlessMergerUsesFullPrice(t *testing.T) {
	tc := new1862(t, "Alice", "Bob")
	mustSucceed(t, tc, "ESR par 60 Alice unchartered")
	mustSucceed(t, tc, "Alice buys 2 ESR")
	mustSucceed(t, tc, "NE par 60 Bob unchartered")
	mustSucceed(t, tc, "Bob buys 2 NE")
	if !tc.State().Companies["ESR"].Trainless || !tc.State().Companies["NE"].Trainless {
		t.Fatal("both new companies start without a train")
	}
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "ESR revenue 10 keep")
	mustSucceed(t, tc, "ESR done")
	mustSucceed(t, tc, "NE revenue 10 keep")
	mustSucceed(t, tc, "NE done")
	if tc.State().Companies["ESR"].Trainless || tc.State().Companies["NE"].Trainless {
		t.Fatal("both earned revenue, so both have a train now")
	}
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "ESR value 60")
	mustSucceed(t, tc, "NE value 60")
	mustSucceed(t, tc, "merge NE + ESR")
	esr := tc.State().Companies["ESR"]
	if esr.Value != 90 {
		t.Errorf("merger price after both earned revenue: want 90 full-price, got %d", esr.Value)
	}
}
