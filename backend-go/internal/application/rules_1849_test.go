package application_test

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/domain/game/variants"
	"18sh-backend/internal/testutil"
)

// new1849 builds a 1849 game with the named players (1000 cash each).
func new1849(t *testing.T, players ...string) *testutil.Context {
	t.Helper()
	tc := testutil.NewContext(t)
	tc.Execute("variant 1849")
	for _, name := range players {
		tc.Execute("player " + name + " 1000")
	}
	return tc
}

// run1849 executes a command through the service and refreshes the cached
// state pointer (a refused 1849 command may replace the state).
func run1849(t *testing.T, tc *testutil.Context, command string) *game.Result {
	t.Helper()
	res := tc.Service().Execute(mustParse(t, command))
	tc.Sync()
	return res
}

// mustSucceed fails the test unless the command succeeds.
func mustSucceed(t *testing.T, tc *testutil.Context, command string) *game.Result {
	t.Helper()
	res := run1849(t, tc, command)
	if !res.Success {
		t.Fatalf("%q failed: %s", command, res.Message)
	}
	return res
}

// mustRefuse fails the test unless the command is refused with a message
// mentioning want.
func mustRefuse(t *testing.T, tc *testutil.Context, command, want string) *game.Result {
	t.Helper()
	res := run1849(t, tc, command)
	if res.Success {
		t.Fatalf("%q should be refused, got success: %s", command, res.Message)
	}
	if want != "" && !strings.Contains(strings.ToLower(res.Message), strings.ToLower(want)) {
		t.Errorf("%q refusal message %q does not mention %q", command, res.Message, want)
	}
	return res
}

func pos1849(row, col int) int { return game.GridPos(row, col) }

func hasEffect1849(res *game.Result, substr string) bool {
	for _, effect := range res.Effects {
		if strings.Contains(effect, substr) {
			return true
		}
	}
	return strings.Contains(res.Message, substr)
}

func assertInvariant(t *testing.T, state *game.State) {
	t.Helper()
	if problem := state.LastCertProblem(); problem != "" {
		t.Errorf("last certificate invariant broken: %s", problem)
	}
}

func sameTakeovers(got []game.Takeover, want ...game.Takeover) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func assertNoNegativeCash(t *testing.T, state *game.State) {
	t.Helper()
	for name, player := range state.Players {
		if player.Cash < 0 {
			t.Errorf("player %s cash is negative: %d", name, player.Cash)
		}
	}
	for name, comp := range state.Companies {
		if comp.Cash < 0 {
			t.Errorf("company %s cash is negative: %d", name, comp.Cash)
		}
	}
}

// ---------------------------------------------------------------------------
// Setup, profile, grid, layout
// ---------------------------------------------------------------------------

func Test1849ProfileSetup(t *testing.T) {
	profile := game.ProfileFor("1849")
	if profile.TrackerMode() {
		t.Fatal("1849 must be a full engine profile, not tracker mode")
	}
	if profile.Market.Layout != "1849-grid" || profile.Market.Type != game.MarketGrid {
		t.Errorf("market: got %q/%q", profile.Market.Type, profile.Market.Layout)
	}
	if profile.Currency != "L." {
		t.Errorf("currency: want L., got %q", profile.Currency)
	}
	if profile.Presets.Bank != 7760 {
		t.Errorf("bank: want 7760, got %d", profile.Presets.Bank)
	}
	wantCash := map[int]int{3: 500, 4: 375, 5: 300}
	for players, want := range wantCash {
		if got := profile.Presets.StartingCashFor(players); got != want {
			t.Errorf("starting cash %dp: want %d, got %d", players, want, got)
		}
	}
	if profile.Certs.Rule != game.CertRuleTable || !profile.Certs.PrivatesCount {
		t.Errorf("certs: got %+v", profile.Certs)
	}
	for players, want := range map[int]int{3: 12, 4: 11, 5: 9} {
		if got := profile.Certs.LimitFor(players); got != want {
			t.Errorf("cert limit %dp: want %d, got %d", players, want, got)
		}
	}
	if got := profile.Certs.LimitForWith(4, map[string]bool{"fivecorps": true}); got != 9 {
		t.Errorf("cert limit 4p fivecorps: want 9, got %d", got)
	}
	if got := profile.Certs.LimitForWith(4, nil); got != 11 {
		t.Errorf("cert limit 4p without fivecorps: want 11, got %d", got)
	}
	if profile.Float.Mode != game.FloatIncremental || profile.Float.Percent != 20 {
		t.Errorf("float: got %+v", profile.Float)
	}
	if profile.Market.SaleMode != game.SaleModePerShare || profile.Market.SaleDropPerShare != 1 {
		t.Errorf("sale movement: got %q/%d", profile.Market.SaleMode, profile.Market.SaleDropPerShare)
	}
	if profile.ShortsEnabled || profile.MAEnabled || profile.LiquidationEnabled || profile.LoansEnabled {
		t.Error("1849 must not enable the 18USA modules")
	}
	if !profile.LastCertificate || !profile.Phases.Enabled || profile.Phases.Start != "4H" {
		t.Errorf("1849 module flags: got %+v", profile.Phases)
	}
	if len(profile.CompanyOrder) != 6 || profile.CompanyOrder[0] != "AFG" {
		t.Errorf("company order: got %v", profile.CompanyOrder)
	}

	// Privates: SCE 20/5, SIGI 45/10, CNM 75/15, SMS 110/20, RSA 150/25.
	privates := variants.GetPrivateCompaniesForPlayers("1849", 4)
	wantPrivates := map[string][2]int{
		"SCE": {20, 5}, "SIGI": {45, 10}, "CNM": {75, 15}, "SMS": {110, 20}, "RSA": {150, 25},
	}
	if len(privates) != len(wantPrivates) {
		t.Fatalf("1849 privates: want %d, got %d", len(wantPrivates), len(privates))
	}
	for _, p := range privates {
		want, ok := wantPrivates[p.Name]
		if !ok || p.FaceValue != want[0] || p.Revenue != want[1] {
			t.Errorf("private %s: got %d/%d, want %v", p.Name, p.FaceValue, p.Revenue, want)
		}
	}

	// Game setup: bank, currency, starting phase, options map.
	tc := new1849(t, "Alice", "Bob", "Carol")
	state := tc.State()
	if state.BankSize != 7760 {
		t.Errorf("bank size: want 7760, got %d", state.BankSize)
	}
	if state.Currency != game.Currency("L.") {
		t.Errorf("currency: want L., got %q", state.Currency)
	}
	if state.Phase != "4H" {
		t.Errorf("phase: want 4H, got %q", state.Phase)
	}
	if state.Options == nil || state.StartOrder != nil {
		t.Errorf("options/start order default: %v / %v", state.Options, state.StartOrder)
	}
}

func Test1849GridShapeAndZones(t *testing.T) {
	if len(game.Market1849) != 10 {
		t.Fatalf("1849 grid: want 10 rows, got %d", len(game.Market1849))
	}
	for row, want := range game.Market1849RowLengths {
		if got := len(game.Market1849[row]); got != want {
			t.Errorf("row %d length: want %d, got %d", row, want, got)
		}
	}
	checks := []struct {
		row, col int
		value    int
		zone     string
	}{
		{3, 5, 100, "par"},
		{4, 2, 68, "par"},
		{2, 8, 144, "par-green"},
		{1, 11, 216, "par-brown"},
		{0, 13, 306, "blue"},
		{0, 14, 340, "blue"},
		{1, 15, 328, "blue"},
		{2, 13, 242, "blue"},
		{2, 15, 298, "blue"},
		{0, 15, 377, "endgame"},
		{9, 0, 0, "close"},
		{0, 0, 72, ""},
		{9, 3, 31, ""},
	}
	for _, c := range checks {
		cell := game.Market1849[c.row][c.col]
		if cell.Value != c.value {
			t.Errorf("(%d,%d): want value %d, got %d", c.row, c.col, c.value, cell.Value)
			continue
		}
		z := cell.Zones
		var zone string
		switch {
		case z.Endgame:
			zone = "endgame"
		case z.Close:
			zone = "close"
		case z.Par:
			zone = "par"
		case z.ParGreen:
			zone = "par-green"
		case z.ParBrown:
			zone = "par-brown"
		case z.Blue:
			zone = "blue"
		}
		if zone != c.zone {
			t.Errorf("(%d,%d)=%d: want zone %q, got %q", c.row, c.col, c.value, c.zone, zone)
		}
	}
	for _, coord := range [][2]int{{2, 12}, {1, 12}, {0, 12}} {
		if !game.Market1849[coord[0]][coord[1]].Zones.RightUpBeforeBlue {
			t.Errorf("cell (%d,%d) must be a right-up ledge before the blue zone", coord[0], coord[1])
		}
	}
	if got := game.Market1849[3][13].Value; got != 230 {
		t.Errorf("(3,13): want 230, got %d", got)
	}

	// Phase-gated par menu: 68/100 at 4H (plus 216 dy... layout order).
	profile := game.ProfileFor("1849")
	menu := profile.ParMenu()
	want := []int{100, 68}
	if fmt.Sprint(menu) != fmt.Sprint(want) {
		t.Errorf("4H par menu: want %v, got %v", want, menu)
	}
	profile.Phase = "6H"
	if got := fmt.Sprint(profile.ParMenu()); got != fmt.Sprint([]int{144, 100, 68}) {
		t.Errorf("6H par menu: got %s", got)
	}
	profile.Phase = "10H"
	if got := fmt.Sprint(profile.ParMenu()); got != fmt.Sprint([]int{216, 144, 100, 68}) {
		t.Errorf("10H par menu: got %s", got)
	}
}

func Test1849MarketLayoutAndStateJSON(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "AFG par 100 Alice")
	data, err := json.Marshal(tc.State())
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	if payload["phase"] != "4H" {
		t.Errorf("state JSON phase: got %v", payload["phase"])
	}
	if _, ok := payload["options"].(map[string]interface{}); !ok {
		t.Errorf("state JSON options missing: %v", payload["options"])
	}
	companies := payload["companies"].(map[string]interface{})
	afg := companies["AFG"].(map[string]interface{})
	if afg["lastCert"] != "AFG" {
		t.Errorf("company JSON lastCert: got %v", afg["lastCert"])
	}
	if _, ok := afg["eToken"]; ok {
		t.Errorf("company JSON eToken should be omitted when false, got %v", afg["eToken"])
	}

	layout, ok := payload["marketLayout"].(map[string]interface{})
	if !ok {
		t.Fatal("state payload is missing marketLayout")
	}
	rows := layout["rows"].([]interface{})
	if len(rows) != 10 {
		t.Fatalf("layout rows: want 10, got %d", len(rows))
	}
	zoneAt := func(row, col int) string {
		cell := rows[row].([]interface{})[col].(map[string]interface{})
		zone, _ := cell["zone"].(string)
		return zone
	}
	if got := zoneAt(3, 5); got != "par" {
		t.Errorf("layout (3,5) zone: want par, got %q", got)
	}
	if got := zoneAt(4, 2); got != "par" {
		t.Errorf("layout (4,2) zone: want par, got %q", got)
	}
	if got := zoneAt(2, 8); got != "par-green" {
		t.Errorf("layout (2,8) zone: want par-green, got %q", got)
	}
	if got := zoneAt(1, 11); got != "par-brown" {
		t.Errorf("layout (1,11) zone: want par-brown, got %q", got)
	}
	if got := zoneAt(0, 13); got != "blue" {
		t.Errorf("layout (0,13) zone: want blue, got %q", got)
	}
	if got := zoneAt(0, 15); got != "endgame" {
		t.Errorf("layout (0,15) zone: want endgame, got %q", got)
	}
	if got := zoneAt(9, 0); got != "close" {
		t.Errorf("layout (9,0) zone: want close, got %q", got)
	}
}

// ---------------------------------------------------------------------------
// Market movement: blue zone, ledges, dividend thresholds, SR-end moves
// ---------------------------------------------------------------------------

func Test1849BlueZoneBlocking(t *testing.T) {
	profile := game.ProfileFor("1849") // 4H: blue zone closed
	early := profile.Ops()
	if got := early.Right(pos1849(2, 12), 1); got != pos1849(1, 12) {
		t.Errorf("4H right from 218: want 240 (up instead), got %v", got)
	}
	if got := early.Right(pos1849(1, 12), 1); got != pos1849(0, 12) {
		t.Errorf("4H right from 240: want 276 (up instead), got %v", got)
	}
	if got := early.Right(pos1849(0, 12), 1); got != pos1849(0, 12) {
		t.Errorf("4H right from 276: want to stay (no cell above), got %v", got)
	}
	if got := early.Up(pos1849(3, 13), 1); got != pos1849(3, 13) {
		t.Errorf("4H up from 230: want to stay, got %v", got)
	}
	if got := early.Right(pos1849(3, 13), 1); got != pos1849(3, 13) {
		t.Errorf("4H right from 230 (row end, up into blue): want to stay, got %v", got)
	}
	// No price enters a blue cell before 16H.
	if got := early.Left(pos1849(0, 15), 1); got != pos1849(0, 15) {
		t.Errorf("4H left from 377: blue cell 340 must block, got %v", got)
	}
	if got := early.Left(pos1849(1, 15), 1); got != pos1849(1, 15) {
		t.Errorf("4H left from 328: blue cell 295 must block, got %v", got)
	}
	// Ordinary 1849 grid movement outside the ledges.
	if got := early.Right(pos1849(3, 5), 1); got != pos1849(3, 6) {
		t.Errorf("right from 100: want 111, got %v", got)
	}
	if got := early.Left(pos1849(3, 0), 1); got != pos1849(4, 0) {
		t.Errorf("left at row start from 54: want 52 (down), got %v", got)
	}
	if got := early.Right(pos1849(4, 12), 1); got != pos1849(3, 12) {
		t.Errorf("right at row end from 198: want 208 (up), got %v", got)
	}
	if got := early.Left(pos1849(9, 1), 1); got != pos1849(9, 0) {
		t.Errorf("left from 24: want the 0 close cell, got %v", got)
	}

	profile.Phase = "16H" // blue zone open
	late := profile.Ops()
	if got := late.Right(pos1849(2, 12), 1); got != pos1849(2, 13) {
		t.Errorf("16H right from 218: want 242u, got %v", got)
	}
	if got := late.Right(pos1849(1, 12), 1); got != pos1849(1, 13) {
		t.Errorf("16H right from 240: want 266u, got %v", got)
	}
	if got := late.Right(pos1849(0, 12), 1); got != pos1849(0, 13) {
		t.Errorf("16H right from 276: want 306u, got %v", got)
	}
	if got := late.Up(pos1849(3, 13), 1); got != pos1849(2, 13) {
		t.Errorf("16H up from 230: want 242u, got %v", got)
	}
	if got := late.Right(pos1849(3, 13), 1); got != pos1849(2, 13) {
		t.Errorf("16H right from 230: want 242u, got %v", got)
	}
	if got := late.Right(pos1849(1, 15), 1); got != pos1849(0, 15) {
		t.Errorf("16H right from 328u: want 377, got %v", got)
	}
}

func Test1849DividendThresholds(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "ATA par 100 Alice")
	ata := tc.State().Companies["ATA"]
	if ata.Value != 100 || ata.MarketPos != pos1849(3, 5) {
		t.Fatalf("par 100: got value %d pos %v", ata.Value, ata.MarketPos)
	}

	// A lower dividend above zero: no move.
	mustSucceed(t, tc, "ATA revenue 99 dividend")
	if ata.Value != 100 || ata.MarketPos != pos1849(3, 5) {
		t.Errorf("dividend 99 at price 100 must not move: value %d pos %v", ata.Value, ata.MarketPos)
	}
	// Dividend total at least the share price: 1 right.
	mustSucceed(t, tc, "ATA revenue 100 dividend")
	if ata.Value != 111 || ata.MarketPos != pos1849(3, 6) {
		t.Errorf("dividend 100 at price 100: want 111, got %d pos %v", ata.Value, ata.MarketPos)
	}
	// Nothing paid: 1 left.
	mustSucceed(t, tc, "ATA revenue 50 keep")
	if ata.Value != 100 || ata.MarketPos != pos1849(3, 5) {
		t.Errorf("keep: want 100 (1 left), got %d pos %v", ata.Value, ata.MarketPos)
	}
	// Above the price: still 1 right (not more).
	mustSucceed(t, tc, "ATA revenue 200 dividend")
	if ata.Value != 111 || ata.MarketPos != pos1849(3, 6) {
		t.Errorf("dividend 200 at price 100: want 111, got %d pos %v", ata.Value, ata.MarketPos)
	}
	// There is no half dividend.
	mustRefuse(t, tc, "ATA revenue 100 half", "no half dividend")
	mustRefuse(t, tc, "ATA revenue 100 halfdividend", "no half dividend")
	mustRefuse(t, tc, "ATA halfdividends 100", "no half dividend")
	if ata.Value != 111 {
		t.Errorf("half-dividend refusal changed the price: %d", ata.Value)
	}
}

func Test1849EndOfStockRoundMoves(t *testing.T) {
	// Sold out: players hold all ten shares → 1 up.
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "AFG par 100 Alice")
	mustSucceed(t, tc, "Alice buys 2 AFG from AFG") // Alice 4
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")   // Bob 2
	mustSucceed(t, tc, "Carol buys 2 AFG from AFG") // Carol 2, treasury 2 (last)
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")   // Bob 4 incl. last cert; players hold 10
	state := tc.State()
	if got := state.GetTotalSharesHeld("AFG"); got != 10 {
		t.Fatalf("expected 10 shares outstanding, got %d", got)
	}
	mustSucceed(t, tc, "next OR")
	afg := state.Companies["AFG"]
	if afg.Value != 105 || afg.MarketPos != pos1849(2, 5) {
		t.Errorf("sold out at SR end: want 105 (1 up), got %d pos %v", afg.Value, afg.MarketPos)
	}
	assertInvariant(t, state)

	// Pool holds shares: 1 down once, not per share.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "AFG par 100 Alice")
	mustSucceed(t, tc2, "AFG revenue 100 keep") // price 100 → 90, operated
	mustSucceed(t, tc2, "Bob buys 2 AFG from AFG")
	mustSucceed(t, tc2, "Bob sells 2 AFG") // pool 2; price 90 → 78 (2 down)
	afg2 := tc2.State().Companies["AFG"]
	if afg2.Value != 78 {
		t.Fatalf("after sale: want 78, got %d", afg2.Value)
	}
	if got := tc2.State().GetPoolShares("AFG"); got != 2 {
		t.Fatalf("pool shares: want 2, got %d", got)
	}
	mustSucceed(t, tc2, "next OR")
	// 1 down from 78 (5,4) → 68 (6,4); a per-share drop would land on 57.
	if afg2.Value != 68 || afg2.MarketPos != pos1849(6, 4) {
		t.Errorf("pool drop at SR end: want 68 (1 down once), got %d pos %v", afg2.Value, afg2.MarketPos)
	}
}

// ---------------------------------------------------------------------------
// Phases, options, company order
// ---------------------------------------------------------------------------

func Test1849PhaseCommand(t *testing.T) {
	tc := new1849(t, "Alice")
	mustRefuse(t, tc, "phase 5H", "unknown phase")
	mustRefuse(t, tc, "phase 4H", "forward")
	res := mustSucceed(t, tc, "phase 6H")
	if tc.State().Phase != "6H" {
		t.Fatalf("phase: want 6H, got %q", tc.State().Phase)
	}
	if !hasEffect1849(res, "144") {
		t.Errorf("phase 6H effects must announce par 144: %v", res.Effects)
	}
	mustRefuse(t, tc, "phase 4H", "forward")
	mustRefuse(t, tc, "phase 6H", "forward")

	// Skipping applies the effects of the skipped phases too.
	res = mustSucceed(t, tc, "phase 12H")
	if tc.State().Phase != "12H" {
		t.Fatalf("phase: want 12H, got %q", tc.State().Phase)
	}
	if !hasEffect1849(res, "Messina") {
		t.Errorf("12H must mention the Messina earthquake: %v", res.Effects)
	}
	if len(tc.State().Privates) != 5 {
		t.Fatalf("12H must close all five privates, roster: %d", len(tc.State().Privates))
	}
	for _, p := range tc.State().Privates {
		if !p.Closed {
			t.Errorf("private %s must be closed at 12H", p.Name)
		}
	}
	mustSucceed(t, tc, "phase 16H")

	// Undo of phase.
	tc2 := new1849(t, "Alice")
	mustSucceed(t, tc2, "phase 6H")
	tc2.Execute("undo")
	if tc2.State().Phase != "4H" {
		t.Errorf("undo phase: want 4H, got %q", tc2.State().Phase)
	}

	// Other variants: clear message.
	tc3 := testutil.NewContext(t)
	mustRefuse(t, tc3, "phase 6H", "only available in 1849")
}

func Test1849Options(t *testing.T) {
	tc := new1849(t, "Alice")
	mustRefuse(t, tc, "option bogus on", "unknown option")
	mustSucceed(t, tc, "option bonds on")
	if !tc.State().Options["bonds"] {
		t.Fatal("option bonds on must set Options[bonds]")
	}
	mustSucceed(t, tc, "option bonds off")
	if tc.State().Options["bonds"] {
		t.Fatal("option bonds off must clear Options[bonds]")
	}
	// Undo of option.
	mustSucceed(t, tc, "option bonds on")
	tc.Execute("undo")
	if tc.State().Options["bonds"] {
		t.Error("undo option: bonds should be off again")
	}

	// electric needs bonds and tokens.
	mustRefuse(t, tc, "option electric on", "needs bonds and tokens")
	mustSucceed(t, tc, "option tokens on")
	mustRefuse(t, tc, "option electric on", "needs bonds and tokens")
	mustSucceed(t, tc, "option bonds on")
	mustSucceed(t, tc, "option electric on")
	mustRefuse(t, tc, "option bonds off", "turn electric off")
	mustRefuse(t, tc, "option tokens off", "turn electric off")
	mustSucceed(t, tc, "option lateift on")
	mustSucceed(t, tc, "option fivecorps on")

	// Options only before the first par.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "AFG par 100 Alice")
	mustRefuse(t, tc2, "option bonds on", "before the first par")

	// fivecorps locks the 4-player certificate limit at 9 instead of 11.
	tcFive := new1849(t, "Alice", "Bob", "Carol", "Dave")
	mustSucceed(t, tcFive, "option fivecorps on")
	mustSucceed(t, tcFive, "AFG par 100 Alice")
	if got := tcFive.State().CertLimit; got != 9 {
		t.Errorf("4-player fivecorps cert limit: want 9, got %d", got)
	}
	tcFour := new1849(t, "Alice", "Bob", "Carol", "Dave")
	mustSucceed(t, tcFour, "AFG par 100 Alice")
	if got := tcFour.State().CertLimit; got != 11 {
		t.Errorf("4-player cert limit: want 11, got %d", got)
	}

	// Other variants: clear message.
	tc3 := testutil.NewContext(t)
	mustRefuse(t, tc3, "option bonds on", "only available in 1849")
}

func Test1849CorpOrder(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "corporder ATA AFG")
	if got := fmt.Sprint(tc.State().StartOrder); got != "[ATA AFG]" {
		t.Fatalf("start order: got %s", got)
	}
	mustRefuse(t, tc, "AFG par 100 Alice", "only ata may start now")
	mustRefuse(t, tc, "RCS par 100 Alice", "not in the company starting order")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "AFG par 100 Bob")
	mustRefuse(t, tc, "corporder random", "before the first par")

	// Explicit order validation.
	tcV := new1849(t, "Alice")
	mustRefuse(t, tcV, "corporder AFG AFG", "appears twice")
	mustRefuse(t, tcV, "corporder PRR", "not an 1849 company")

	// An explicit list with too many names drops the tail like a random draw.
	tcSix := new1849(t, "Alice", "Bob", "Carol")
	resSix := mustSucceed(t, tcSix, "corporder AFG ATA CTL IFT RCS SFA")
	if got := fmt.Sprint(tcSix.State().StartOrder); got != "[AFG ATA CTL IFT RCS]" {
		t.Errorf("explicit 3-player order: want the first five, got %s", got)
	}
	if !hasEffect1849(resSix, "SFA out of play") {
		t.Errorf("explicit drop should name SFA: %v", resSix.Effects)
	}

	// Random draw: 3 players → five companies take part, last drawn is out.
	tc3 := new1849(t, "Alice", "Bob", "Carol")
	res := mustSucceed(t, tc3, "corporder random")
	if len(tc3.State().StartOrder) != 5 {
		t.Fatalf("3-player random order: want 5 companies, got %v", tc3.State().StartOrder)
	}
	if !hasEffect1849(res, "out of play") {
		t.Errorf("random 3p should mention the dropped company: %v", res.Effects)
	}
	seen := map[string]bool{}
	for _, name := range tc3.State().StartOrder {
		if !containsStr(game.ProfileFor("1849").CompanyOrder, name) || seen[name] {
			t.Errorf("bad company in random order: %v", tc3.State().StartOrder)
		}
		seen[name] = true
	}

	// 4 players: six companies; with fivecorps: five.
	tc4 := new1849(t, "Alice", "Bob", "Carol", "Dave")
	mustSucceed(t, tc4, "corporder random")
	if len(tc4.State().StartOrder) != 6 {
		t.Errorf("4-player random order: want 6, got %v", tc4.State().StartOrder)
	}
	mustSucceed(t, tc4, "option fivecorps on")
	mustSucceed(t, tc4, "corporder random")
	if len(tc4.State().StartOrder) != 5 {
		t.Errorf("4-player fivecorps random order: want 5, got %v", tc4.State().StartOrder)
	}

	// lateift: IFT is never among the first three of a random draw (in a
	// five-company draw it may be the company left out).
	tcL := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcL, "option lateift on")
	sawIFT := false
	for i := 0; i < 120; i++ {
		mustSucceed(t, tcL, "corporder random")
		order := tcL.State().StartOrder
		idx := -1
		for j, name := range order {
			if name == "IFT" {
				idx = j
			}
		}
		if idx < 0 {
			continue
		}
		sawIFT = true
		if idx < 3 {
			t.Fatalf("lateift must keep IFT out of the first three, got %v", order)
		}
	}
	if !sawIFT {
		t.Fatal("lateift random draws never included IFT in 120 tries")
	}

	// Other variants: clear message.
	tcO := testutil.NewContext(t)
	mustRefuse(t, tcO, "corporder random", "only available in 1849")
}

func containsStr(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Starting companies
// ---------------------------------------------------------------------------

func Test1849ParStartAndFees(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustRefuse(t, tc, "AFG par 100", "name the president")
	mustRefuse(t, tc, "PRR par 100 Alice", "not an 1849 company")
	mustRefuse(t, tc, "CTL par 144 Alice", "must be one of")
	mustRefuse(t, tc, "CTL par 216 Alice", "must be one of")
	mustRefuse(t, tc, "CTL par 70 Alice", "must be one of")
	mustRefuse(t, tc, "CTL par 60 Alice", "at least")
	tcLow := testutil.NewContext(t)
	tcLow.Execute("variant 1849")
	tcLow.Execute("player Bob 100")
	mustRefuse(t, tcLow, "AFG par 100 Bob", "needs L.200")

	res := mustSucceed(t, tc, "AFG par 100 Alice")
	state := tc.State()
	afg := state.Companies["AFG"]
	if afg == nil {
		t.Fatal("AFG missing after par")
	}
	if afg.Cash != 160 { // 2 × 100 received, 40 token fee paid to the bank
		t.Errorf("AFG cash: want 160 (200 - 40 fee), got %d", afg.Cash)
	}
	if afg.Par != 100 || afg.Value != 100 || afg.MarketPos != pos1849(3, 5) {
		t.Errorf("AFG par: got par %d value %d pos %v", afg.Par, afg.Value, afg.MarketPos)
	}
	if !afg.Floated || afg.President != "ALICE" || afg.ShareSize != 10 {
		t.Errorf("AFG float/president/size: %v/%q/%d", afg.Floated, afg.President, afg.ShareSize)
	}
	if afg.LastCert != "AFG" {
		t.Errorf("new company last certificate: want AFG, got %q", afg.LastCert)
	}
	tc.Assert().
		PlayerCash("ALICE", 800).
		PlayerShares("ALICE", "AFG", 2).
		CompanyShares("AFG", "AFG", 8).
		TotalShares("AFG", 10)
	if !hasEffect1849(res, "token fee") {
		t.Errorf("par should report the token fee: %v", res.Effects)
	}
	if got := state.GetBankRemaining(); got != 7760-800-1000-1000-160 {
		t.Errorf("bank remaining: got %d", got)
	}
	// Re-par of a trading company is refused; the same par is a no-op.
	mustRefuse(t, tc, "AFG par 100 Bob", "already trading")
	noop := mustSucceed(t, tc, "AFG par 100 Alice")
	if noop.StateChanged {
		t.Error("re-par with the same values must not change state")
	}
	// The tracker float command does not apply to 1849.
	mustRefuse(t, tc, "AFG float 0 10", "par")
	assertInvariant(t, state)

	// Different token fees (CTL 40, SFA 40, ATA 30).
	tc2 := new1849(t, "Alice", "Bob")
	mustSucceed(t, tc2, "SFA par 68 Alice")
	if got := tc2.State().Companies["SFA"].Cash; got != 68*2-40 {
		t.Errorf("SFA at 68: want %d cash, got %d", 68*2-40, got)
	}
	mustSucceed(t, tc2, "ATA par 100 Bob")
	if got := tc2.State().Companies["ATA"].Cash; got != 200-30 {
		t.Errorf("ATA at 100: want %d cash, got %d", 200-30, got)
	}

	// 144 from 6H, 216 from 10H.
	tc3 := new1849(t, "Alice", "Bob")
	mustSucceed(t, tc3, "phase 6H")
	mustSucceed(t, tc3, "AFG par 144 Alice")
	mustRefuse(t, tc3, "CTL par 216 Bob", "must be one of")
	mustSucceed(t, tc3, "phase 10H")
	mustSucceed(t, tc3, "CTL par 216 Bob")

	// Undo of par restores the cash and removes the company.
	tc4 := new1849(t, "Alice")
	mustSucceed(t, tc4, "AFG par 100 Alice")
	tc4.Execute("undo")
	if tc4.State().Companies["AFG"] != nil {
		t.Error("undo par must remove the company")
	}
	if got := tc4.State().Players["ALICE"].Cash; got != 1000 {
		t.Errorf("undo par cash: want 1000, got %d", got)
	}
}

func Test1849RSAStart(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 1849")
	tc.Execute("player Alice 250")
	tc.Execute("player Bob 1000")
	tc.Execute("player Carol 1000")
	mustSucceed(t, tc, "buy RSA Alice")
	alice := tc.State().Players["ALICE"]
	if alice.Cash != 100 || alice.Income != 25 {
		t.Fatalf("RSA purchase: got cash %d income %d", alice.Cash, alice.Income)
	}
	mustRefuse(t, tc, "AFG par 100 Bob", "owns rsa")
	res := mustSucceed(t, tc, "AFG par 100 Alice")
	if alice.Cash != 100 {
		t.Errorf("RSA owner must pay nothing: got cash %d", alice.Cash)
	}
	afg := tc.State().Companies["AFG"]
	if afg.Cash != 160 {
		t.Errorf("bank pays the company 2 × par then the fee: want 160, got %d", afg.Cash)
	}
	if !hasEffect1849(res, "RSA") {
		t.Errorf("par effects should mention the RSA payment: %v", res.Effects)
	}
	tc.Assert().PlayerShares("ALICE", "AFG", 2).President("AFG", "ALICE")
	if afg.LastCert != "AFG" {
		t.Errorf("last certificate: want AFG, got %q", afg.LastCert)
	}
	assertInvariant(t, tc.State())

	// RSA closes with `close RSA`; its income stops.
	closed := mustSucceed(t, tc, "close RSA")
	if !hasEffect1849(closed, "RSA closed") {
		t.Errorf("close RSA message: %q", closed.Message)
	}
	if rsa := tc.State().GetPrivate("RSA"); rsa == nil || !rsa.Closed {
		t.Error("RSA must be closed")
	}
	mustSucceed(t, tc, "next OR")
	if got := alice.Cash; got != 100 {
		t.Errorf("closed RSA must pay no income: Alice cash %d", got)
	}
}

// ---------------------------------------------------------------------------
// Certificates, presidency, sales
// ---------------------------------------------------------------------------

func Test1849CertificatesAndLastCert(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	state := tc.State()
	mustSucceed(t, tc, "AFG par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")   // Bob 2, treasury 6 (4 tens + last)
	mustSucceed(t, tc, "Carol buys 2 AFG from AFG") // Carol 2, treasury 4 (2 tens + last)

	// Treasury has 2 tens + last: buying 3 crosses the last cert while other
	// certificates remain → refused.
	mustRefuse(t, tc, "Bob buys 3 AFG from AFG", "last certificate")

	mustSucceed(t, tc, "Bob buys 2 AFG from AFG") // Bob 4, treasury 2 (last cert only)
	if state.GetSharesHeld("BOB", "AFG") != 4 || state.GetSharesHeld("AFG", "AFG") != 2 {
		t.Fatalf("unexpected holdings before last cert: Bob %d treasury %d",
			state.GetSharesHeld("BOB", "AFG"), state.GetSharesHeld("AFG", "AFG"))
	}
	// Buying the only remaining certificate takes 2 shares and it becomes the
	// last certificate.
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")
	afg := state.Companies["AFG"]
	if state.GetSharesHeld("BOB", "AFG") != 6 || afg.LastCert != "BOB" {
		t.Fatalf("last cert purchase: Bob %d LastCert %q", state.GetSharesHeld("BOB", "AFG"), afg.LastCert)
	}
	// Bob holds the presidency (6 shares: president cert 2 + two tens + last
	// cert 2) = 4 certificates.
	if got := state.GetCertCount("BOB"); got != 4 {
		t.Errorf("Bob cert count with president + last cert: want 4, got %d", got)
	}
	mustRefuse(t, tc, "Bob buys 1 AFG from AFG", "only 0")
	assertInvariant(t, state)

	// Holding limit 60%: 6 shares max.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "SFA par 100 Alice")
	mustSucceed(t, tc2, "Alice buys 2 SFA from SFA") // Alice 4
	mustSucceed(t, tc2, "Alice buys 2 SFA from SFA") // Alice 6
	mustRefuse(t, tc2, "Alice buys 2 SFA from SFA", "cannot hold more than 6")
	assertInvariant(t, tc2.State())

	// Certificate limit: 3 players → 12 (privates count).
	tc3 := testutil.NewContext(t)
	tc3.Execute("variant 1849")
	tc3.Execute("player Alice 1000")
	tc3.Execute("player Bob 1000")
	tc3.Execute("player Carol 1000")
	mustSucceed(t, tc3, "AFG par 100 Alice")
	// The roster locks at the first par with the 3-player limit (12).
	if got := tc3.State().CertLimit; got != 12 {
		t.Errorf("3-player cert limit: want 12, got %d", got)
	}

	// President + last certificate: 4 shares count as 2 certificates.
	tc4 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc4, "AFG par 100 Alice")
	mustSucceed(t, tc4, "Alice buys 2 AFG from AFG") // Alice 4 (pres + 2 tens)
	mustSucceed(t, tc4, "Carol buys 2 AFG from AFG") // Carol 2
	mustSucceed(t, tc4, "Bob buys 2 AFG from AFG")   // Bob 2, treasury 2 (last)
	mustSucceed(t, tc4, "Alice buys 2 AFG from AFG") // Alice 6: pres + 2 tens + last
	s4 := tc4.State()
	if s4.Companies["AFG"].LastCert != "ALICE" {
		t.Fatalf("last cert should be ALICE, got %q", s4.Companies["AFG"].LastCert)
	}
	// 6 shares: president cert (1) + two tens (2) + last cert (1) = 4 certs.
	if got := s4.GetCertCount("ALICE"); got != 4 {
		t.Errorf("president cert count with last cert: want 4, got %d", got)
	}
	assertInvariant(t, s4)
}

func Test1849PresidencyChange(t *testing.T) {
	// With the last certificate: the incoming president hands it to the old
	// president.
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "AFG par 100 Alice")
	mustSucceed(t, tc, "Alice buys 2 AFG from AFG") // Alice 4
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")   // Bob 2, treasury 4 (2 tens + last)
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")   // Bob 4 = Alice 4: tie keeps Alice
	state := tc.State()
	if state.Companies["AFG"].President != "ALICE" {
		t.Fatalf("tie must keep the president, got %q", state.Companies["AFG"].President)
	}
	res := mustSucceed(t, tc, "Bob buys 2 AFG from AFG") // buys the last cert: Bob 6 > Alice 4
	afg := state.Companies["AFG"]
	if afg.President != "BOB" {
		t.Fatalf("presidency: want BOB, got %q", afg.President)
	}
	if afg.LastCert != "ALICE" {
		t.Errorf("incoming president holds the last cert: it must go to the old president, got %q", afg.LastCert)
	}
	if !hasEffect1849(res, "last certificate goes to ALICE") {
		t.Errorf("effects should explain the last certificate swap: %v", res.Effects)
	}
	if state.GetSharesHeld("ALICE", "AFG") != 4 || state.GetSharesHeld("BOB", "AFG") != 6 {
		t.Errorf("presidency swap must not change counts: Alice %d Bob %d",
			state.GetSharesHeld("ALICE", "AFG"), state.GetSharesHeld("BOB", "AFG"))
	}
	assertInvariant(t, state)

	// Without the last certificate: the incoming president pays two tens; the
	// last certificate stays where it is.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "AFG par 100 Alice")
	mustSucceed(t, tc2, "Carol buys 2 AFG from AFG") // Carol 2, treasury 6 (4 tens + last)
	mustSucceed(t, tc2, "Bob buys 2 AFG from AFG")   // Bob 2, treasury 4 (2 tens + last)
	mustSucceed(t, tc2, "Bob buys 2 AFG from AFG")   // Bob 4 > Alice 2: presidency moves
	s2 := tc2.State()
	afg2 := s2.Companies["AFG"]
	if afg2.President != "BOB" {
		t.Fatalf("presidency: want BOB, got %q", afg2.President)
	}
	if afg2.LastCert != "AFG" {
		t.Errorf("last certificate must stay with the company, got %q", afg2.LastCert)
	}
	if s2.GetSharesHeld("ALICE", "AFG") != 2 || s2.GetSharesHeld("BOB", "AFG") != 4 {
		t.Errorf("counts after two-ten swap: Alice %d Bob %d",
			s2.GetSharesHeld("ALICE", "AFG"), s2.GetSharesHeld("BOB", "AFG"))
	}
	// Alice holds 2 shares as two 10% certificates; Bob holds 4 shares as
	// president (president cert + two tens = 3 certs).
	if got := s2.GetCertCount("ALICE"); got != 2 {
		t.Errorf("Alice cert count after losing presidency: want 2, got %d", got)
	}
	if got := s2.GetCertCount("BOB"); got != 3 {
		t.Errorf("Bob cert count as president without last cert: want 3, got %d", got)
	}
	assertInvariant(t, s2)
}

func Test1849PresidentSellingIntoPool(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "AFG par 100 Alice")
	mustSucceed(t, tc, "AFG revenue 100 keep") // operated; price 100 → 90
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")
	state := tc.State()
	if got := state.Companies["AFG"].Value; got != 90 {
		t.Fatalf("price after keep: want 90, got %d", got)
	}
	res := mustSucceed(t, tc, "Alice sells 2 AFG")
	afg := state.Companies["AFG"]
	if state.GetSharesHeld("ALICE", "AFG") != 0 {
		t.Errorf("Alice should have sold the president's certificate, holds %d", state.GetSharesHeld("ALICE", "AFG"))
	}
	if got := state.GetPoolShares("AFG"); got != 2 {
		t.Errorf("pool shares: want 2, got %d", got)
	}
	if afg.President != "BOB" {
		t.Errorf("Bob must take over the presidency, got %q", afg.President)
	}
	if afg.LastCert != "AFG" {
		t.Errorf("last certificate should stay with the company, got %q", afg.LastCert)
	}
	if afg.Value != 78 { // 2 shares sold: 2 down from 90
		t.Errorf("price after sale: want 78, got %d", afg.Value)
	}
	if !hasEffect1849(res, "Presidency") {
		t.Errorf("sale effects should report the presidency change: %v", res.Effects)
	}
	assertInvariant(t, state)

	// No sale before the company has operated.
	tcNo := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcNo, "AFG par 100 Alice")
	mustRefuse(t, tcNo, "Alice sells 1 AFG", "has not operated yet")

	// Pool limit 50%: at most five shares.
	tcPool := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcPool, "AFG par 100 Alice")
	mustSucceed(t, tcPool, "AFG revenue 100 keep")
	mustSucceed(t, tcPool, "Bob buys 4 AFG from AFG")
	mustSucceed(t, tcPool, "Bob sells 4 AFG")
	if got := tcPool.State().GetPoolShares("AFG"); got != 4 {
		t.Fatalf("pool shares: want 4, got %d", got)
	}
	mustSucceed(t, tcPool, "Carol buys 2 AFG from AFG")
	mustRefuse(t, tcPool, "Carol sells 2 AFG", "bank pool can hold at most")

	// 20% certificates cannot be split: selling 3 from pres + two tens + last
	// shares (tens first, then 1 left of the last) is refused.
	tcSplit := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcSplit, "AFG par 100 Alice")
	mustSucceed(t, tcSplit, "AFG revenue 100 keep")
	mustSucceed(t, tcSplit, "Alice buys 2 AFG from AFG") // Alice 4
	mustSucceed(t, tcSplit, "Carol buys 2 AFG from AFG") // Carol 2
	mustSucceed(t, tcSplit, "Bob buys 2 AFG from AFG")   // Bob 2, treasury 2
	mustSucceed(t, tcSplit, "Alice buys 2 AFG from AFG") // Alice 6 incl. last cert
	mustRefuse(t, tcSplit, "Alice sells 3 AFG", "20% certificate cannot be split")
	if got := tcSplit.State().GetSharesHeld("ALICE", "AFG"); got != 6 {
		t.Errorf("refused split sale must not change holdings: Alice %d", got)
	}
	// Selling 4 (tens then the last certificate whole) is legal: the last
	// certificate moves to the pool and Alice keeps the president's certificate.
	mustSucceed(t, tcSplit, "Alice sells 4 AFG")
	s := tcSplit.State()
	if s.Companies["AFG"].LastCert != game.PoolOwner {
		t.Errorf("sold last certificate: want POOL, got %q", s.Companies["AFG"].LastCert)
	}
	if s.GetSharesHeld("ALICE", "AFG") != 2 || s.Companies["AFG"].President != "ALICE" {
		t.Errorf("Alice should keep 2 shares and the presidency: %d/%q",
			s.GetSharesHeld("ALICE", "AFG"), s.Companies["AFG"].President)
	}
	assertInvariant(t, s)
}

func Test1849PoolLastCertificate(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "AFG par 100 Alice")
	mustSucceed(t, tc, "AFG revenue 100 keep")
	mustSucceed(t, tc, "Alice buys 2 AFG from AFG") // Alice 4
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")   // Bob 2, treasury 4
	mustSucceed(t, tc, "Alice buys 2 AFG from AFG") // Alice 6, treasury 2 (last cert only)
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")   // Bob 4 (last cert), treasury 0
	state := tc.State()
	if state.Companies["AFG"].LastCert != "BOB" {
		t.Fatalf("last cert: want BOB, got %q", state.Companies["AFG"].LastCert)
	}
	// Bob sells his four shares: two tens first, then the last certificate to
	// the pool.
	mustSucceed(t, tc, "Bob sells 4 AFG")
	afg := state.Companies["AFG"]
	if afg.LastCert != game.PoolOwner {
		t.Fatalf("last cert must go to the pool, got %q", afg.LastCert)
	}
	if got := state.GetPoolShares("AFG"); got != 4 {
		t.Fatalf("pool shares: want 4 (2 tens + last cert), got %d", got)
	}
	// Pool holds two tens + the last certificate: buying 3 crosses the last
	// certificate while certificates remain → refused.
	mustRefuse(t, tc, "Carol buys 3 AFG from POOL", "last certificate")
	// Buying the two 10% certificates leaves only the last certificate.
	mustSucceed(t, tc, "Carol buys 2 AFG from POOL")
	if got := state.GetPoolShares("AFG"); got != 2 {
		t.Fatalf("pool: want 2 (last cert only), got %d", got)
	}
	// Bob sold AFG this stock round, so rules v6 9.3 bars him from buying it
	// back until the next stock round.
	mustRefuse(t, tc, "Bob buys 2 AFG from POOL", "sold AFG this stock round")
	mustSucceed(t, tc, "next SR")
	// The last certificate cannot be split: 1 share is refused.
	mustRefuse(t, tc, "Bob buys 1 AFG from POOL", "last certificate")
	// Buying it takes the whole certificate (2 shares) and makes it the
	// buyer's last certificate.
	mustSucceed(t, tc, "Bob buys 2 AFG from POOL")
	if afg.LastCert != "BOB" {
		t.Errorf("pool last cert purchase: want BOB, got %q", afg.LastCert)
	}
	if got := state.GetPoolShares("AFG"); got != 0 {
		t.Errorf("pool after last cert purchase: want 0, got %d", got)
	}
	assertInvariant(t, state)
}

func Test1849NoShortSelling(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "AFG par 100 Alice")
	res := mustRefuse(t, tc, "Bob short 1 AFG", "short selling is not available")
	if !strings.Contains(res.Message, "1849") {
		t.Errorf("short message should name the variant: %q", res.Message)
	}
}

func Test1849LastCertCommand(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "SFA par 100 Alice")
	mustRefuse(t, tc, "lastcert SFA BOB", "needs at least 2")
	mustSucceed(t, tc, "Bob buys 2 SFA from SFA")
	mustSucceed(t, tc, "lastcert SFA BOB")
	if tc.State().Companies["SFA"].LastCert != "BOB" {
		t.Fatalf("last cert: want BOB, got %q", tc.State().Companies["SFA"].LastCert)
	}
	mustRefuse(t, tc, "lastcert SFA BOB", "already holds")
	mustRefuse(t, tc, "lastcert SFA NOPE", "not found")
	// Alice is the president with 2 shares: the last certificate needs 4.
	mustRefuse(t, tc, "lastcert SFA ALICE", "needs at least 4")
	assertInvariant(t, tc.State())

	// A president with 4 shares may hold the last certificate.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "SFA par 100 Alice")
	mustSucceed(t, tc2, "Alice buys 2 SFA from SFA") // Alice 4
	mustSucceed(t, tc2, "lastcert SFA ALICE")
	if tc2.State().Companies["SFA"].LastCert != "ALICE" {
		t.Errorf("last cert: want ALICE, got %q", tc2.State().Companies["SFA"].LastCert)
	}
	assertInvariant(t, tc2.State())

	// Other variants: clear message.
	tc3 := testutil.NewContext(t)
	mustRefuse(t, tc3, "lastcert AFG ALICE", "only available in 1849")

	// Removing a last-certificate holder keeps the invariant (pool gets shares
	// and the designation).
	tc4 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc4, "SFA par 100 Alice")
	mustSucceed(t, tc4, "Bob buys 2 SFA from SFA")
	mustSucceed(t, tc4, "lastcert SFA BOB")
	tc4.Execute("remove BOB")
	if problem := tc4.State().LastCertProblem(); problem != "" {
		t.Errorf("removing the last certificate holder broke the invariant: %s", problem)
	}
	// The designation returns to the corporation, which still holds shares in
	// its treasury (the pool would be chosen if it had none).
	if got := tc4.State().Companies["SFA"].LastCert; got != "SFA" && got != game.PoolOwner {
		t.Errorf("last cert after removal: want SFA or POOL, got %q", got)
	}

	// A president cannot sell the president's certificate without a successor.
	tc5 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc5, "SFA par 100 Alice")
	mustSucceed(t, tc5, "SFA revenue 100 keep")
	mustSucceed(t, tc5, "Alice buys 2 SFA from SFA") // Alice 4
	mustRefuse(t, tc5, "Alice sells 4 SFA", "no other player holds enough shares")
}

// ---------------------------------------------------------------------------
// Company turns: issue / redeem, private purchase, token, E-token, bond
// ---------------------------------------------------------------------------

func Test1849IssueRedeemSecondTurn(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "ATA par 100 Alice")
	state := tc.State()
	ata := state.Companies["ATA"]
	if ata.Cash != 170 { // 200 - 30 fee
		t.Fatalf("ATA cash after par: want 170, got %d", ata.Cash)
	}
	mustSucceed(t, tc, "next OR")
	mustRefuse(t, tc, "ATA issue 1", "second operating turn")
	mustSucceed(t, tc, "ATA done") // first operating turn done: withholds 0 → 1 left (100 → 90)
	mustRefuse(t, tc, "ATA issue 1", "turn is over")
	mustRefuse(t, tc, "ATA redeem 1", "turn is over")
	// D1: finishing the turn without revenue counts as operated and moves the
	// price like a withheld zero, so the second-turn issue starts from 90.
	if state.Companies["ATA"].Value != 90 || state.Companies["ATA"].MarketPos != pos1849(3, 4) {
		t.Fatalf("done without revenue: want 90 at (3,4), got %d at %v",
			state.Companies["ATA"].Value, state.Companies["ATA"].MarketPos)
	}

	mustSucceed(t, tc, "next OR") // second operating turn
	mustSucceed(t, tc, "ATA issue 2")
	// Undo restores the issue completely, then issue again. Undo swaps in a
	// fresh state pointer, so re-read it.
	tc.Execute("undo")
	state = tc.State()
	ata = state.Companies["ATA"]
	if state.GetPoolShares("ATA") != 0 || state.GetSharesHeld("ATA", "ATA") != 8 ||
		ata.Cash != 170 || ata.Value != 90 || ata.MarketPos != pos1849(3, 4) {
		t.Fatalf("undo issue: pool %d treasury %d cash %d value %d pos %v",
			state.GetPoolShares("ATA"), state.GetSharesHeld("ATA", "ATA"), ata.Cash, ata.Value, ata.MarketPos)
	}
	mustSucceed(t, tc, "ATA issue 2")
	if state.GetPoolShares("ATA") != 2 || state.GetSharesHeld("ATA", "ATA") != 6 {
		t.Errorf("issue 2: pool %d treasury %d", state.GetPoolShares("ATA"), state.GetSharesHeld("ATA", "ATA"))
	}
	if ata.Cash != 170+2*90 {
		t.Errorf("issue proceeds: want %d, got %d", 170+2*90, ata.Cash)
	}
	// 1 down per share from 90 (3,4): 86 (4,4), 78 (5,4).
	if ata.Value != 78 || ata.MarketPos != pos1849(5, 4) {
		t.Errorf("issue price movement: want 78 at (5,4), got %d at %v", ata.Value, ata.MarketPos)
	}
	// Once per turn: not both issue and redeem.
	mustRefuse(t, tc, "ATA issue 1", "already issued or redeemed")
	mustRefuse(t, tc, "ATA redeem 1", "already issued or redeemed")

	// D4: one certificate per turn — two 10% certificates in the pool cannot
	// be redeemed together; redeem 1 takes one 10% certificate.
	mustSucceed(t, tc, "next OR")
	mustRefuse(t, tc, "ATA redeem 2", "one certificate per turn")
	mustRefuse(t, tc, "ATA redeem 3", "one certificate per turn")
	res := mustSucceed(t, tc, "ATA redeem 1")
	if !hasEffect1849(res, "redeems 1 certificate") {
		t.Errorf("redeem message: %q", res.Message)
	}
	if state.GetPoolShares("ATA") != 1 || state.GetSharesHeld("ATA", "ATA") != 7 {
		t.Errorf("redeem 1: pool %d treasury %d", state.GetPoolShares("ATA"), state.GetSharesHeld("ATA", "ATA"))
	}
	if ata.Cash != 170+2*90-78 {
		t.Errorf("redeem cost: want %d, got %d", 170+2*90-78, ata.Cash)
	}
	if ata.Value != 78 {
		t.Errorf("redeem must not move the price: got %d", ata.Value)
	}
	// One issue/redeem action per turn.
	mustRefuse(t, tc, "ATA redeem 1", "already issued or redeemed")
	// Third turn: the second 10% certificate.
	mustSucceed(t, tc, "next OR")
	res = mustSucceed(t, tc, "ATA redeem 1")
	if state.GetPoolShares("ATA") != 0 || state.GetSharesHeld("ATA", "ATA") != 8 {
		t.Errorf("redeem second certificate: pool %d treasury %d", state.GetPoolShares("ATA"), state.GetSharesHeld("ATA", "ATA"))
	}
	if ata.Cash != 170+2*90-2*78 {
		t.Errorf("redeem second cost: want %d, got %d", 170+2*90-2*78, ata.Cash)
	}
	assertInvariant(t, state)

	// Last certificate from the treasury: issuing it needs it to be the only
	// certificate left, then it goes as two shares to the pool.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "ATA par 100 Alice")
	mustSucceed(t, tc2, "Bob buys 2 ATA from ATA")   // Bob 2
	mustSucceed(t, tc2, "Carol buys 2 ATA from ATA") // Carol 2
	mustSucceed(t, tc2, "Alice buys 2 ATA from ATA") // Alice 4, treasury 2 (last cert)
	mustSucceed(t, tc2, "next OR")
	mustSucceed(t, tc2, "ATA done")
	mustSucceed(t, tc2, "next OR")
	s2 := tc2.State()
	res = mustSucceed(t, tc2, "ATA issue 2")
	if s2.Companies["ATA"].LastCert != game.PoolOwner {
		t.Errorf("issuing the last certificate: want POOL, got %q", s2.Companies["ATA"].LastCert)
	}
	if s2.GetPoolShares("ATA") != 2 || s2.GetSharesHeld("ATA", "ATA") != 0 {
		t.Errorf("issue last cert: pool %d treasury %d", s2.GetPoolShares("ATA"), s2.GetSharesHeld("ATA", "ATA"))
	}
	if !hasEffect1849(res, "issue") {
		t.Errorf("issue message: %q", res.Message)
	}
	// Next turn: redeem the last certificate — one certificate, two shares, at
	// the current price, no move. `redeem 1` is accepted for it, `redeem 3` is
	// not (anything other than 1 or 2 for the lone last certificate).
	mustSucceed(t, tc2, "next OR")
	priceBefore := s2.Companies["ATA"].Value
	cashBefore := s2.Companies["ATA"].Cash
	mustRefuse(t, tc2, "ATA redeem 3", "one certificate per turn")
	res = mustSucceed(t, tc2, "ATA redeem 1")
	if s2.Companies["ATA"].LastCert != "ATA" {
		t.Errorf("redeemed last certificate: want ATA, got %q", s2.Companies["ATA"].LastCert)
	}
	if s2.GetPoolShares("ATA") != 0 || s2.GetSharesHeld("ATA", "ATA") != 2 {
		t.Errorf("redeem last cert: pool %d treasury %d", s2.GetPoolShares("ATA"), s2.GetSharesHeld("ATA", "ATA"))
	}
	if s2.Companies["ATA"].Cash != cashBefore-2*priceBefore {
		t.Errorf("redeem last cert cost: want %d, got %d", cashBefore-2*priceBefore, s2.Companies["ATA"].Cash)
	}
	if s2.Companies["ATA"].Value != priceBefore {
		t.Errorf("redeem must not move the price: %d → %d", priceBefore, s2.Companies["ATA"].Value)
	}
	assertInvariant(t, s2)

	// The lone last certificate also accepts `redeem 2`.
	tcLast2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcLast2, "ATA par 100 Alice")
	mustSucceed(t, tcLast2, "Bob buys 2 ATA from ATA")
	mustSucceed(t, tcLast2, "Carol buys 2 ATA from ATA")
	mustSucceed(t, tcLast2, "Alice buys 2 ATA from ATA")
	mustSucceed(t, tcLast2, "next OR")
	mustSucceed(t, tcLast2, "ATA done")
	mustSucceed(t, tcLast2, "next OR")
	mustSucceed(t, tcLast2, "ATA issue 2")
	mustSucceed(t, tcLast2, "next OR")
	sLast2 := tcLast2.State()
	lastPrice := sLast2.Companies["ATA"].Value
	lastCash := sLast2.Companies["ATA"].Cash
	mustSucceed(t, tcLast2, "ATA redeem 2")
	if sLast2.Companies["ATA"].LastCert != "ATA" || sLast2.GetPoolShares("ATA") != 0 ||
		sLast2.GetSharesHeld("ATA", "ATA") != 2 {
		t.Errorf("redeem 2 last cert: lastcert %q pool %d treasury %d",
			sLast2.Companies["ATA"].LastCert, sLast2.GetPoolShares("ATA"), sLast2.GetSharesHeld("ATA", "ATA"))
	}
	if sLast2.Companies["ATA"].Cash != lastCash-2*lastPrice {
		t.Errorf("redeem 2 last cert cost: want %d, got %d", lastCash-2*lastPrice, sLast2.Companies["ATA"].Cash)
	}
	assertInvariant(t, sLast2)

	// Pool may hold five shares.
	tc3 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc3, "ATA par 100 Alice")
	mustSucceed(t, tc3, "next OR")
	mustSucceed(t, tc3, "ATA done")
	mustSucceed(t, tc3, "next OR")
	mustSucceed(t, tc3, "ATA issue 2")
	mustSucceed(t, tc3, "next OR")
	mustSucceed(t, tc3, "next OR")
	mustRefuse(t, tc3, "ATA issue 4", "at most five")
	mustSucceed(t, tc3, "ATA issue 3")
	if got := tc3.State().GetPoolShares("ATA"); got != 5 {
		t.Errorf("pool after issue 3: want 5, got %d", got)
	}
	assertInvariant(t, tc3.State())

	// Other variants: clear message.
	tc4 := testutil.NewContext(t)
	mustRefuse(t, tc4, "ATA issue 2", "only available in 1849")
	mustRefuse(t, tc4, "ATA redeem 1", "only available in 1849")
}

func Test1849PrivateSaleToCompany(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "AFG par 100 Alice")
	mustSucceed(t, tc, "buy SCE Alice")
	state := tc.State()
	if state.Players["ALICE"].Cash != 1000-200-20 || state.Players["ALICE"].Income != 5 {
		t.Fatalf("after private buy: cash %d income %d", state.Players["ALICE"].Cash, state.Players["ALICE"].Income)
	}
	// Not from 6H yet.
	mustRefuse(t, tc, "AFG buy SCE 30", "from phase 6H")
	mustSucceed(t, tc, "phase 6H")
	// Price must be 1 … 2× value.
	mustRefuse(t, tc, "AFG buy SCE 0", "price")
	mustRefuse(t, tc, "AFG buy SCE 41", "price")

	// Use a clean context for the exact-price assertions.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "phase 6H")
	mustSucceed(t, tc2, "AFG par 100 Alice")
	mustSucceed(t, tc2, "buy SCE Alice")
	s := tc2.State()
	alice := s.Players["ALICE"]
	afg := s.Companies["AFG"]
	aliceCashBefore, afgCashBefore := alice.Cash, afg.Cash
	res := mustSucceed(t, tc2, "AFG buy SCE 30")
	if alice.Cash != aliceCashBefore+30 {
		t.Errorf("player receives the price: want %d, got %d", aliceCashBefore+30, alice.Cash)
	}
	if afg.Cash != afgCashBefore-30 {
		t.Errorf("company pays the price: want %d, got %d", afgCashBefore-30, afg.Cash)
	}
	sce := s.GetPrivate("SCE")
	if sce.Owner != "AFG" || sce.SoldFor != 30 {
		t.Errorf("SCE owner/price: %q/%d", sce.Owner, sce.SoldFor)
	}
	if alice.Income != 0 || afg.Income != 5 {
		t.Errorf("income transfers to the company: Alice %d AFG %d", alice.Income, afg.Income)
	}
	if !hasEffect1849(res, "SCE") {
		t.Errorf("effects should mention SCE: %v", res.Effects)
	}
	// The company receives the private income at the next OR.
	mustSucceed(t, tc2, "next OR")
	if afg.Cash != afgCashBefore-30+5 {
		t.Errorf("company income at next OR: want %d, got %d", afgCashBefore-30+5, afg.Cash)
	}
	if alice.Cash != aliceCashBefore+30 {
		t.Errorf("player must keep the sale price only: Alice %d", alice.Cash)
	}

	// RSA cannot be sold to a company; unowned privates cannot be bought.
	mustSucceed(t, tc2, "buy RSA Alice")
	mustRefuse(t, tc2, "AFG buy RSA 100", "RSA cannot be sold to a company")
	mustRefuse(t, tc2, "AFG buy CNM 30", "not owned")

	// From 12H companies can no longer buy privates.
	tc3 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc3, "phase 6H")
	mustSucceed(t, tc3, "AFG par 100 Alice")
	mustSucceed(t, tc3, "buy SIGI Alice")
	mustSucceed(t, tc3, "phase 12H")
	mustRefuse(t, tc3, "AFG buy SIGI 30", "no longer buy privates")

	// Other variants: clear message.
	tc4 := testutil.NewContext(t)
	mustRefuse(t, tc4, "ATA buy SCE 30", "only available in 1849")
}

func Test1849Bond(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "option bonds on")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustRefuse(t, tc, "ATA loan 1", "from phase 8H")
	mustSucceed(t, tc, "phase 8H")
	state := tc.State()
	ata := state.Companies["ATA"]
	alice := state.Players["ALICE"]

	mustSucceed(t, tc, "next OR")
	res := mustSucceed(t, tc, "ATA loan 1")
	if ata.Cash != 170+500 || ata.Loans != 1 {
		t.Fatalf("bond issue: cash %d loans %d", ata.Cash, ata.Loans)
	}
	// 1 left from 100 (3,5) → 90 (3,4).
	if ata.Value != 90 || ata.MarketPos != pos1849(3, 4) {
		t.Errorf("bond issue price movement: want 90 at (3,4), got %d at %v", ata.Value, ata.MarketPos)
	}
	if !hasEffect1849(res, "bond") {
		t.Errorf("bond message: %q", res.Message)
	}
	mustRefuse(t, tc, "ATA loan 1", "already has a bond")
	mustRefuse(t, tc, "ATA repay 1", "already issued or repaid its bond this turn")
	mustRefuse(t, tc, "ATA loan 2", "one bond only")

	// Interest is due when the company's turn ends — 50 per OR.
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "ATA done")
	if ata.Cash != 170+500-50 {
		t.Errorf("bond interest at turn end: want %d, got %d", 170+500-50, ata.Cash)
	}
	if alice.Cash != 800 {
		t.Errorf("president should not pay when the company can: Alice %d", alice.Cash)
	}

	// Not in the turn the bond is issued.
	tcSkip := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcSkip, "option bonds on")
	mustSucceed(t, tcSkip, "phase 8H")
	mustSucceed(t, tcSkip, "ATA par 100 Alice")
	mustSucceed(t, tcSkip, "next OR")
	mustSucceed(t, tcSkip, "ATA loan 1")
	s := tcSkip.State()
	mustSucceed(t, tcSkip, "ATA done")
	if s.Companies["ATA"].Cash != 170+500 {
		t.Errorf("no interest in the turn the bond is issued: want %d, got %d", 170+500, s.Companies["ATA"].Cash)
	}
	mustSucceed(t, tcSkip, "next OR")
	mustSucceed(t, tcSkip, "ATA done")
	if s.Companies["ATA"].Cash != 170+500-50 {
		t.Errorf("interest next OR: want %d, got %d", 170+500-50, s.Companies["ATA"].Cash)
	}

	// The president pays the rest when the company is short.
	tcPres := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcPres, "option bonds on")
	mustSucceed(t, tcPres, "phase 8H")
	mustSucceed(t, tcPres, "ATA par 100 Alice")
	mustSucceed(t, tcPres, "next OR")
	mustSucceed(t, tcPres, "ATA loan 1")
	mustSucceed(t, tcPres, "ATA cash -650") // company cash 20
	sp := tcPres.State()
	mustSucceed(t, tcPres, "next OR")
	res = mustSucceed(t, tcPres, "ATA done")
	if sp.Companies["ATA"].Cash != 0 {
		t.Errorf("company pays all it has: want 0, got %d", sp.Companies["ATA"].Cash)
	}
	if sp.Players["ALICE"].Cash != 800-30 {
		t.Errorf("president pays the rest: want %d, got %d", 800-30, sp.Players["ALICE"].Cash)
	}
	if !hasEffect1849(res, "ALICE pays L.30") || !hasEffect1849(res, "bond interest") {
		t.Errorf("bond interest effects: %v", res.Effects)
	}

	// Refusal when even the president cannot cover the interest: no state change.
	tcRef := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcRef, "option bonds on")
	mustSucceed(t, tcRef, "phase 8H")
	mustSucceed(t, tcRef, "ATA par 100 Alice")
	mustSucceed(t, tcRef, "next OR")
	mustSucceed(t, tcRef, "ATA loan 1")
	mustSucceed(t, tcRef, "ATA cash -650")
	mustSucceed(t, tcRef, "Alice cash -800")
	mustSucceed(t, tcRef, "next OR")
	mustRefuse(t, tcRef, "ATA done", "bond interest")
	if tcRef.State().Companies["ATA"].Done {
		t.Error("refused done must not mark the company done")
	}
	if tcRef.State().Players["ALICE"].Cash != 0 || tcRef.State().Companies["ATA"].Cash != 20 {
		t.Errorf("refused done must not move cash: Alice %d ATA %d",
			tcRef.State().Players["ALICE"].Cash, tcRef.State().Companies["ATA"].Cash)
	}

	// Undo of a bond issue restores cash, loan count and the market price.
	tcUndo := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcUndo, "option bonds on")
	mustSucceed(t, tcUndo, "phase 8H")
	mustSucceed(t, tcUndo, "ATA par 100 Alice")
	mustSucceed(t, tcUndo, "next OR")
	mustSucceed(t, tcUndo, "ATA loan 1")
	tcUndo.Execute("undo")
	if su := tcUndo.State().Companies["ATA"]; su.Loans != 0 || su.Cash != 170 || su.Value != 100 || su.MarketPos != pos1849(3, 5) {
		t.Errorf("undo bond: loans %d cash %d value %d pos %v", su.Loans, su.Cash, su.Value, su.MarketPos)
	}

	// Repay: 500, 1 right, and not both in one turn.
	tcRepay := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcRepay, "option bonds on")
	mustSucceed(t, tcRepay, "phase 8H")
	mustSucceed(t, tcRepay, "ATA par 100 Alice")
	mustSucceed(t, tcRepay, "next OR")
	mustSucceed(t, tcRepay, "ATA loan 1")
	mustSucceed(t, tcRepay, "next OR")
	mustSucceed(t, tcRepay, "ATA repay 1")
	sr := tcRepay.State()
	if sr.Companies["ATA"].Loans != 0 || sr.Companies["ATA"].Cash != 170 {
		t.Errorf("repay: cash %d loans %d", sr.Companies["ATA"].Cash, sr.Companies["ATA"].Loans)
	}
	if sr.Companies["ATA"].Value != 100 || sr.Companies["ATA"].MarketPos != pos1849(3, 5) {
		t.Errorf("repay price movement: want 100 at (3,5), got %d at %v",
			sr.Companies["ATA"].Value, sr.Companies["ATA"].MarketPos)
	}
	mustRefuse(t, tcRepay, "ATA loan 1", "already issued or repaid")
	mustRefuse(t, tcRepay, "ATA repay 1", "no bond to repay")

	// A bond takes 100 per share off each holder's worth.
	tcScore := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcScore, "option bonds on")
	mustSucceed(t, tcScore, "phase 8H")
	mustSucceed(t, tcScore, "ATA par 100 Alice")
	mustSucceed(t, tcScore, "next OR")
	mustSucceed(t, tcScore, "ATA loan 1") // price 90
	mustSucceed(t, tcScore, "end_game")
	// Alice: 800 cash + 2 × max(0, 90 − 100) = 800 (rules v6 14.2: each share
	// with an outstanding bond is worth L.100 less, minimum L.0).
	if got := tcScore.State().FinalScores["ALICE"]; got != 800 {
		t.Errorf("bond liability in the final score: want 800, got %d", got)
	}
	if got := tcScore.State().FinalScores["BOB"]; got != 1000 {
		t.Errorf("Bob's score: want 1000, got %d", got)
	}

	// Option off / other variants.
	tcOff := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcOff, "phase 8H")
	mustSucceed(t, tcOff, "ATA par 100 Alice")
	mustRefuse(t, tcOff, "ATA loan 1", "bonds option is off")
	tcOther := testutil.NewContext(t)
	mustRefuse(t, tcOther, "ATA loan 1", "18USA")
}

func Test1849BuyToken(t *testing.T) {
	// Option off.
	tcOff := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcOff, "ATA par 100 Alice")
	mustSucceed(t, tcOff, "SFA par 100 Bob")
	mustSucceed(t, tcOff, "phase 6H")
	mustRefuse(t, tcOff, "ATA buys token SFA 100", "tokens option is off")

	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "option tokens on")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "SFA par 100 Bob")
	state := tc.State()
	mustRefuse(t, tc, "ATA buys token SFA 100", "from phase 6H")
	mustSucceed(t, tc, "phase 6H")
	res := mustSucceed(t, tc, "ATA buys token SFA 100")
	if state.Companies["ATA"].Cash != 170-100 || state.Companies["SFA"].Cash != 160+100 {
		t.Errorf("token payment: ATA %d SFA %d", state.Companies["ATA"].Cash, state.Companies["SFA"].Cash)
	}
	if !hasEffect1849(res, "station token") {
		t.Errorf("token message: %q", res.Message)
	}
	mustRefuse(t, tc, "ATA buys token SFA 100", "already bought a station token this turn")
	mustRefuse(t, tc, "ATA buys token ATA 100", "own station token")
	mustRefuse(t, tc, "ATA buys token CTL 100", "has not started")
	// Next turn another token is fine (give ATA cash to cover it).
	mustSucceed(t, tc, "ATA cash +100")
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "ATA buys token SFA 100")

	// A company without a president cannot sell its token.
	state.Companies["SFA"].President = ""
	mustSucceed(t, tc, "next OR")
	mustRefuse(t, tc, "ATA buys token SFA 100", "has no president")

	tcOther := testutil.NewContext(t)
	mustRefuse(t, tcOther, "ATA buys token SFA 100", "only available in 1849")
}

func Test1849EToken(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "option bonds on")
	mustSucceed(t, tc, "option tokens on")
	mustSucceed(t, tc, "option electric on")
	mustRefuse(t, tc, "ATA etoken", "phase") // phase 4H: not available yet
	mustSucceed(t, tc, "phase 12H")
	// A company must have started.
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "ATA cash +2000")
	state := tc.State()
	ata := state.Companies["ATA"]

	res := mustSucceed(t, tc, "ATA etoken")
	if !ata.EToken || ata.Cash != 170+2000-1100 {
		t.Errorf("first E-token in 12H: eToken %v cash %d", ata.EToken, ata.Cash)
	}
	if !hasEffect1849(res, "E-token") {
		t.Errorf("etoken message: %q", res.Message)
	}
	mustRefuse(t, tc, "ATA etoken", "already has an E-token")

	// Second in 12H: 800.
	mustSucceed(t, tc, "SFA par 100 Bob")
	mustSucceed(t, tc, "SFA cash +2000")
	mustSucceed(t, tc, "SFA etoken")
	if sfa := state.Companies["SFA"]; !sfa.EToken || sfa.Cash != 160+2000-800 {
		t.Errorf("second E-token in 12H: cash %d", sfa.Cash)
	}
	// Third in 12H: 800.
	mustSucceed(t, tc, "CTL par 100 Carol")
	mustSucceed(t, tc, "CTL cash +2000")
	mustSucceed(t, tc, "CTL etoken")
	if ctl := state.Companies["CTL"]; !ctl.EToken || ctl.Cash != 160+2000-800 {
		t.Errorf("later E-token in 12H: cash %d", ctl.Cash)
	}
	// In 16H a later one costs 550.
	mustSucceed(t, tc, "phase 16H")
	mustSucceed(t, tc, "RCS par 100 Alice")
	mustSucceed(t, tc, "RCS cash +2000")
	mustSucceed(t, tc, "RCS etoken")
	if rcs := state.Companies["RCS"]; !rcs.EToken || rcs.Cash != 70+2000-550 {
		t.Errorf("later E-token in 16H: cash %d", rcs.Cash)
	}

	// First one sold in 16H costs 800, then 550.
	tc2 := new1849(t, "Alice", "Bob")
	mustSucceed(t, tc2, "option bonds on")
	mustSucceed(t, tc2, "option tokens on")
	mustSucceed(t, tc2, "option electric on")
	mustSucceed(t, tc2, "phase 16H")
	mustSucceed(t, tc2, "ATA par 100 Alice")
	mustSucceed(t, tc2, "ATA cash +2000")
	mustSucceed(t, tc2, "ATA etoken")
	if got := tc2.State().Companies["ATA"].Cash; got != 170+2000-800 {
		t.Errorf("first E-token in 16H: want %d, got %d", 170+2000-800, got)
	}
	mustSucceed(t, tc2, "SFA par 100 Bob")
	mustSucceed(t, tc2, "SFA cash +2000")
	mustSucceed(t, tc2, "SFA etoken")
	if got := tc2.State().Companies["SFA"].Cash; got != 160+2000-550 {
		t.Errorf("second E-token in 16H: want %d, got %d", 160+2000-550, got)
	}

	// Before 12H refused.
	tc3 := new1849(t, "Alice", "Bob")
	mustSucceed(t, tc3, "option bonds on")
	mustSucceed(t, tc3, "option tokens on")
	mustSucceed(t, tc3, "option electric on")
	mustSucceed(t, tc3, "phase 8H")
	mustSucceed(t, tc3, "ATA par 100 Alice")
	mustRefuse(t, tc3, "ATA etoken", "from phase 12H")

	// Missing options refused.
	tc4 := new1849(t, "Alice", "Bob")
	mustSucceed(t, tc4, "phase 12H")
	mustSucceed(t, tc4, "ATA par 100 Alice")
	mustRefuse(t, tc4, "ATA etoken", "electric, bonds and tokens")
	// Not enough cash.
	tc5 := new1849(t, "Alice", "Bob")
	mustSucceed(t, tc5, "option bonds on")
	mustSucceed(t, tc5, "option tokens on")
	mustSucceed(t, tc5, "option electric on")
	mustSucceed(t, tc5, "phase 12H")
	mustSucceed(t, tc5, "ATA par 100 Alice")
	mustRefuse(t, tc5, "ATA etoken", "needs L.1100")

	tcOther := testutil.NewContext(t)
	mustRefuse(t, tcOther, "ATA etoken", "only available in 1849")
}

// ---------------------------------------------------------------------------
// End of game, closure, bankruptcy/rescue
// ---------------------------------------------------------------------------

func Test1849EndBy377(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "ATA value 377")
	state := tc.State()
	if state.Companies["ATA"].Value != 377 || state.Companies["ATA"].MarketPos != pos1849(0, 15) {
		t.Fatalf("value 377: got %d pos %v", state.Companies["ATA"].Value, state.Companies["ATA"].MarketPos)
	}
	mustSucceed(t, tc, "next OR")
	if state.GameOver {
		t.Fatal("the game must not end before that company finishes operating")
	}
	res := mustSucceed(t, tc, "ATA done")
	if !state.GameOver {
		t.Fatal("377 reached: the game must end when the company finishes operating")
	}
	if !hasEffect1849(res, "377") {
		t.Errorf("end message should mention 377: %q", res.Message)
	}
	if len(state.FinalScores) != 3 {
		t.Errorf("final scores missing: %v", state.FinalScores)
	}
}

func Test1849End377ManualValueAndRestart(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "ATA par 100 Alice")
	state := tc.State()
	// A mistyped value 377 corrected down by hand must not doom the game.
	mustSucceed(t, tc, "ATA value 377")
	if !state.Companies["ATA"].Reached377 {
		t.Fatal("value 377 must mark the company as having reached 377")
	}
	mustSucceed(t, tc, "ATA value 328")
	if state.Companies["ATA"].Reached377 {
		t.Fatal("correcting the value down must clear the reached flag")
	}
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "ATA done")
	if state.GameOver {
		t.Fatal("a corrected 377 must not end the game")
	}

	// Setting 377 by hand counts; closing and restarting starts afresh.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "ATA par 100 Alice")
	mustSucceed(t, tc2, "ATA value 377")
	mustSucceed(t, tc2, "close ATA")
	if tc2.State().Companies["ATA"].Reached377 {
		t.Fatal("closing must clear the reached flag")
	}
	mustSucceed(t, tc2, "next SR")
	mustSucceed(t, tc2, "ATA par 100 Bob")
	mustSucceed(t, tc2, "next OR")
	mustSucceed(t, tc2, "ATA done")
	if tc2.State().GameOver {
		t.Fatal("a restarted company must start afresh")
	}

	// Old saves: a company standing at 377 still counts.
	tc3 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc3, "ATA par 100 Alice")
	mustSucceed(t, tc3, "ATA value 377")
	st3 := tc3.State()
	st3.Companies["ATA"].Reached377 = false
	st3.Migrate()
	if !st3.Companies["ATA"].Reached377 {
		t.Fatal("migration must mark a company standing at 377")
	}
}

func Test1849ClosedCompanyWaitsForNextStockRound(t *testing.T) {
	t.Run("closed in a stock round", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "ATA par 100 Alice")
		mustSucceed(t, tc, "close ATA")
		mustRefuse(t, tc, "ATA par 100 Bob", "next stock round")
		// Still the same stock round in the following operating round.
		mustSucceed(t, tc, "next OR")
		mustRefuse(t, tc, "ATA par 100 Bob", "next stock round")
		mustSucceed(t, tc, "next SR")
		mustSucceed(t, tc, "ATA par 100 Bob")
	})
	t.Run("closed in an operating round", func(t *testing.T) {
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "ATA par 100 Alice")
		mustSucceed(t, tc, "next OR")
		mustSucceed(t, tc, "close ATA")
		mustRefuse(t, tc, "ATA par 100 Bob", "next stock round")
		// A company that was never closed is not affected.
		mustSucceed(t, tc, "AFG par 100 Bob")
		mustSucceed(t, tc, "next OR")
		mustRefuse(t, tc, "ATA par 100 Carol", "next stock round")
		mustSucceed(t, tc, "next SR")
		mustSucceed(t, tc, "ATA par 100 Carol")
	})
}

func Test1849EndByBank(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "ATA par 100 Alice")
	state := tc.State()
	res := mustSucceed(t, tc, "banksize 100")
	if !state.BankBroken {
		t.Fatal("an empty bank must set BankBroken")
	}
	if state.GameOver {
		t.Fatal("an empty bank must not end the game immediately")
	}
	if !hasEffect1849(res, "bank is empty") {
		t.Errorf("empty bank should be announced: %v / %q", res.Effects, res.Message)
	}
	// The current set of operating rounds still finishes.
	mustSucceed(t, tc, "next OR")
	if state.GameOver {
		t.Fatal("the game must survive the operating rounds after the bank broke")
	}
	res = mustSucceed(t, tc, "next SR")
	if !state.GameOver {
		t.Fatal("the game must end when the next stock round would start")
	}
	if !strings.Contains(res.Message, "bank") {
		t.Errorf("end message should mention the bank: %q", res.Message)
	}
	if len(state.FinalScores) != 3 {
		t.Errorf("final scores missing: %v", state.FinalScores)
	}
}

func Test1849CloseAtZeroAndRestart(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "ATA par 100 Alice")
	state := tc.State()
	mustSucceed(t, tc, "ATA value 24") // (9,1)
	res := mustSucceed(t, tc, "ATA revenue 100 keep")
	ata := state.Companies["ATA"]
	if ata.Value != 0 {
		t.Fatalf("price must reach 0 on the close cell: value %d", ata.Value)
	}
	if !hasEffect1849(res, "closed") {
		t.Errorf("closing should be reported: %v / %q", res.Effects, res.Message)
	}
	if ata.Status != game.CompanyStatusLiquidated || ata.Floated || ata.President != "" || ata.Par != 0 {
		t.Errorf("closed company state: status %q floated %v president %q par %d",
			ata.Status, ata.Floated, ata.President, ata.Par)
	}
	if ata.LastCert != "" {
		t.Errorf("closed company must clear its last certificate, got %q", ata.LastCert)
	}
	if got := state.GetTotalSharesHeld("ATA"); got != 0 {
		t.Errorf("closed company shares must be cleared, got %d", got)
	}
	if state.GetSharesHeld("ALICE", "ATA") != 0 {
		t.Error("holders lose their shares when the company closes")
	}
	if !sameTakeovers(state.Takeovers, game.Takeover{Company: "ATA"}) {
		t.Errorf("closing at 0 must record a takeover entry: %v", state.Takeovers)
	}
	assertInvariant(t, state)

	// Not in the same stock round.
	mustRefuse(t, tc, "ATA par 100 Bob", "next stock round")
	mustSucceed(t, tc, "next SR")
	state = tc.State()
	res = mustSucceed(t, tc, "ATA par 100 Bob")
	ata = state.Companies["ATA"]
	if !ata.Floated || ata.President != "BOB" || ata.Status != "" || ata.LastCert != "ATA" || ata.Par != 100 {
		t.Errorf("restart: floated %v president %q status %q lastCert %q par %d",
			ata.Floated, ata.President, ata.Status, ata.LastCert, ata.Par)
	}
	if state.GetSharesHeld("BOB", "ATA") != 2 || state.GetTotalSharesHeld("ATA") != 10 {
		t.Errorf("restart shares: Bob %d total %d", state.GetSharesHeld("BOB", "ATA"), state.GetTotalSharesHeld("ATA"))
	}
	assertInvariant(t, state)

	// `close ATA` closes a company manually (shares void, can restart later).
	mustSucceed(t, tc, "close ATA")
	if state.Companies["ATA"].Status != game.CompanyStatusLiquidated || state.GetTotalSharesHeld("ATA") != 0 {
		t.Error("close ATA must close the company and void its shares")
	}
	if !sameTakeovers(state.Takeovers,
		game.Takeover{Company: "ATA"}, game.Takeover{Company: "ATA"}) {
		t.Errorf("manual close must append a takeover entry: %v", state.Takeovers)
	}
	assertInvariant(t, state)

	// A closed company moves to the end of the starting order.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "corporder ATA AFG")
	mustSucceed(t, tc2, "ATA par 100 Alice")
	mustSucceed(t, tc2, "close ATA")
	if got := fmt.Sprint(tc2.State().StartOrder); got != "[AFG ATA]" {
		t.Fatalf("closed company must go to the end of the order, got %s", got)
	}
	mustSucceed(t, tc2, "next SR")
	mustRefuse(t, tc2, "ATA par 100 Bob", "only afg may start now")
	mustSucceed(t, tc2, "AFG par 100 Bob")
	mustSucceed(t, tc2, "ATA par 100 Carol")
	assertInvariant(t, tc2.State())

	// Undo removes the takeover entries for both a 0-price close and a manual close.
	tcUndo := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tcUndo, "ATA par 100 Alice")
	mustSucceed(t, tcUndo, "ATA value 24")
	mustSucceed(t, tcUndo, "ATA revenue 100 keep")
	if !sameTakeovers(tcUndo.State().Takeovers, game.Takeover{Company: "ATA"}) {
		t.Fatalf("0-price close takeover before undo: %v", tcUndo.State().Takeovers)
	}
	tcUndo.Execute("undo")
	st := tcUndo.State()
	if len(st.Takeovers) != 0 || st.Companies["ATA"].Par != 100 {
		t.Errorf("undo 0-price close must remove takeover and restore ATA: %v par %d",
			st.Takeovers, st.Companies["ATA"].Par)
	}
	mustSucceed(t, tcUndo, "close ATA")
	tcUndo.Execute("undo")
	if got := tcUndo.State().Takeovers; len(got) != 0 {
		t.Errorf("undo manual close must remove the takeover entry: %v", got)
	}
}

func Test1849BankruptAndRescue(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "ATA cash +300")
	state := tc.State()
	presCash := state.Players["ALICE"].Cash // 800
	res := mustSucceed(t, tc, "bankrupt ATA")
	ata := state.Companies["ATA"]
	if ata.Status != game.CompanyStatusLiquidated || state.GetTotalSharesHeld("ATA") != 0 {
		t.Error("bankrupt ATA must close the company")
	}
	if state.Players["ALICE"].Cash != 0 {
		t.Errorf("all of the president's cash goes to the company: Alice %d", state.Players["ALICE"].Cash)
	}
	if !hasEffect1849(res, fmt.Sprintf("L.%d", presCash)) {
		t.Errorf("bankruptcy effects should mention the president's cash: %v", res.Effects)
	}
	// A president left without shares is out until they rescue.
	if !state.Players["ALICE"].Bankrupt {
		t.Error("a president left without shares is out of the game")
	}
	assertInvariant(t, state)
	res = mustSucceed(t, tc, "ALICE rescue")
	if state.Players["ALICE"].Bankrupt || state.Players["ALICE"].Cash != 500 || state.Players["ALICE"].Penalty != 750 {
		t.Errorf("rescue: bankrupt %v cash %d penalty %d",
			state.Players["ALICE"].Bankrupt, state.Players["ALICE"].Cash, state.Players["ALICE"].Penalty)
	}
	if !hasEffect1849(res, "rescue") {
		t.Errorf("rescue message: %q", res.Message)
	}
	// The penalty comes off the final score, down to a minimum of 0 (rules
	// v6 section 13): 500 - 750 → 0.
	mustSucceed(t, tc, "end_game")
	if got := state.FinalScores["ALICE"]; got != 0 {
		t.Errorf("rescue penalty in final score: want 0, got %d", got)
	}

	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "ATA par 100 Alice")
	mustRefuse(t, tc2, "ALICE rescue", "still holds shares")
	mustRefuse(t, tc2, "NOPE rescue", "not found")
	mustRefuse(t, tc2, "bankrupt CTL", "not in play")
	mustSucceed(t, tc2, "bankrupt ATA")
	if !sameTakeovers(tc2.State().Takeovers, game.Takeover{Company: "ATA"}) {
		t.Errorf("bankrupt must record a takeover entry: %v", tc2.State().Takeovers)
	}
	tc2.Execute("undo")
	if got := tc2.State().Takeovers; len(got) != 0 {
		t.Errorf("undo bankruptcy must remove the takeover entry: %v", got)
	}

	tcOther := testutil.NewContext(t)
	mustRefuse(t, tcOther, "bankrupt ATA", "only available in 1849")
	mustRefuse(t, tcOther, "ALICE rescue", "only available in 1849")
}

// ---------------------------------------------------------------------------
// Save / load round trip
// ---------------------------------------------------------------------------

func Test1849SaveLoadRoundTrip(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "option bonds on")
	mustSucceed(t, tc, "option tokens on")
	mustSucceed(t, tc, "option electric on")
	mustSucceed(t, tc, "phase 12H")
	mustSucceed(t, tc, "corporder ATA AFG")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "ATA done")
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "ATA loan 1")
	mustSucceed(t, tc, "ATA cash +1500")
	mustSucceed(t, tc, "ATA etoken")
	state := tc.State()
	state.BankBroken = true // exercise the flag in the round trip

	data, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var loaded game.State
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	loaded.Migrate()

	if loaded.Phase != state.Phase || loaded.Phase != "12H" {
		t.Errorf("phase round trip: got %q", loaded.Phase)
	}
	if !loaded.Options["bonds"] || !loaded.Options["tokens"] || !loaded.Options["electric"] {
		t.Errorf("options round trip: %v", loaded.Options)
	}
	if fmt.Sprint(loaded.StartOrder) != "[ATA AFG]" {
		t.Errorf("start order round trip: %v", loaded.StartOrder)
	}
	if !loaded.BankBroken {
		t.Error("bank broken flag round trip failed")
	}
	ata := loaded.Companies["ATA"]
	if ata == nil {
		t.Fatal("ATA missing after load")
	}
	if ata.LastCert != "ATA" || !ata.EToken || ata.OperatedTurns != 1 || ata.Loans != 1 {
		t.Errorf("company round trip: lastCert %q eToken %v turns %d loans %d",
			ata.LastCert, ata.EToken, ata.OperatedTurns, ata.Loans)
	}
	if got := loaded.GetSharesHeld("ALICE", "ATA"); got != 2 {
		t.Errorf("shares round trip: Alice %d", got)
	}
	if got := loaded.GetSharesHeld("ATA", "ATA"); got != 8 {
		t.Errorf("treasury round trip: %d", got)
	}
	if loaded.Players["ALICE"].Cash != state.Players["ALICE"].Cash {
		t.Errorf("cash round trip: %d vs %d", loaded.Players["ALICE"].Cash, state.Players["ALICE"].Cash)
	}
	if got := loaded.Rules().Currency; got != "L." {
		t.Errorf("currency after load: %q", got)
	}
	if problem := loaded.LastCertProblem(); problem != "" {
		t.Errorf("invariant after load: %s", problem)
	}
	// The state JSON keys the frontend reads.
	var payload map[string]interface{}
	_ = json.Unmarshal(data, &payload)
	if payload["phase"] != "12H" {
		t.Errorf("JSON phase: %v", payload["phase"])
	}
	if _, ok := payload["startOrder"]; !ok {
		t.Error("JSON startOrder missing")
	}
	companies := payload["companies"].(map[string]interface{})
	ataJSON := companies["ATA"].(map[string]interface{})
	if ataJSON["lastCert"] != "ATA" || ataJSON["eToken"] != true {
		t.Errorf("JSON company fields: %v / %v", ataJSON["lastCert"], ataJSON["eToken"])
	}
}

func Test1849LegacySaveMigration(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "AFG par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")

	data, err := json.Marshal(tc.State())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	// Simulate a save written before the 1849 fields existed.
	for _, key := range []string{"phase", "options", "startOrder", "bankBroken", "lastCert", "eToken", "operatedTurns"} {
		delete(payload, key)
	}
	for _, company := range payload["companies"].(map[string]interface{}) {
		fields := company.(map[string]interface{})
		delete(fields, "lastCert")
		delete(fields, "eToken")
		delete(fields, "operatedTurns")
	}
	legacy, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal legacy: %v", err)
	}
	var loaded game.State
	if err := json.Unmarshal(legacy, &loaded); err != nil {
		t.Fatalf("unmarshal legacy: %v", err)
	}
	loaded.Migrate()

	if loaded.Phase != "4H" {
		t.Errorf("legacy phase: want 4H, got %q", loaded.Phase)
	}
	if loaded.Options == nil {
		t.Error("legacy options must be initialised")
	}
	for name := range game.ProfileFor("1849").GameOptions {
		if _, ok := loaded.Options[name]; !ok {
			t.Errorf("legacy options missing %s", name)
		}
	}
	// RepairLastCert picks a valid holder for the company that had none.
	afg := loaded.Companies["AFG"]
	if afg == nil {
		t.Fatal("AFG missing after legacy load")
	}
	if problem := loaded.LastCertProblem(); problem != "" {
		t.Errorf("legacy load broke the last certificate invariant: %s", problem)
	}
	if afg.LastCert == "" {
		t.Error("legacy load must repair the last certificate holder")
	}
	if got := loaded.GetSharesHeld("BOB", "AFG"); got != 2 {
		t.Errorf("legacy shares: Bob %d", got)
	}
}

// ---------------------------------------------------------------------------
// Randomized commands: invariant and non-negative cash
// ---------------------------------------------------------------------------

func Test1849RandomCommandsKeepInvariant(t *testing.T) {
	companies := []string{"AFG", "ATA", "CTL", "IFT", "RCS", "SFA"}
	players := []string{"ALICE", "BOB", "CAROL", "DAVE", "EVE"}
	pars := []string{"68", "100", "144", "216"}
	phases := []string{"6H", "8H", "10H", "12H", "16H"}
	options := []string{"bonds", "tokens", "electric", "fivecorps", "lateift"}
	privates := []string{"SCE", "SIGI", "CNM", "SMS", "RSA"}
	prices := []string{"24", "68", "100", "144", "216", "230", "276", "377"}

	for _, count := range []int{3, 4, 5} {
		count := count
		t.Run(fmt.Sprintf("%d players", count), func(t *testing.T) {
			tc := testutil.NewContext(t)
			tc.Execute("variant 1849")
			for i := 0; i < count; i++ {
				tc.Execute("player " + players[i] + " 1000")
			}
			rng := rand.New(rand.NewPCG(uint64(count), 1849))
			pick := func(list []string) string { return list[rng.IntN(len(list))] }
			active := players[:count]

			randomCommand := func() string {
				switch rng.IntN(28) {
				case 0:
					return "phase " + pick(phases)
				case 1:
					return "option " + pick(options) + " on"
				case 2:
					return "option " + pick(options) + " off"
				case 3:
					if rng.IntN(2) == 0 {
						return "corporder random"
					}
					return "corporder " + pick(companies) + " " + pick(companies)
				case 4:
					return pick(companies) + " par " + pick(pars) + " " + pick(active)
				case 5:
					return pick(active) + fmt.Sprintf(" buys %d %s from %s", rng.IntN(4)+1, pick(companies), pick(companies))
				case 6:
					return pick(active) + fmt.Sprintf(" buys %d %s", rng.IntN(3)+1, pick(companies))
				case 7:
					return pick(active) + fmt.Sprintf(" sells %d %s", rng.IntN(4)+1, pick(companies))
				case 8:
					amount := []int{0, 50, 100, 200, 377}[rng.IntN(5)]
					return fmt.Sprintf("%s revenue %d %s", pick(companies), amount, pick([]string{"keep", "dividend", "half"}))
				case 9:
					return fmt.Sprintf("%s dividends %d", pick(companies), rng.IntN(300))
				case 10:
					return pick(companies) + " done"
				case 11:
					return fmt.Sprintf("%s issue %d", pick(companies), rng.IntN(4)+1)
				case 12:
					return fmt.Sprintf("%s redeem %d", pick(companies), rng.IntN(3)+1)
				case 13:
					return pick(companies) + " loan 1"
				case 14:
					return pick(companies) + " repay 1"
				case 15:
					return pick(companies) + " etoken"
				case 16:
					return fmt.Sprintf("%s buys token %s %d", pick(companies), pick(companies), rng.IntN(200))
				case 17:
					return fmt.Sprintf("%s buy %s %d", pick(companies), pick(privates), rng.IntN(300))
				case 18:
					return "buy " + pick(privates) + " " + pick(active)
				case 19:
					return fmt.Sprintf("lastcert %s %s", pick(companies), pick(append([]string{"POOL"}, active...)))
				case 20:
					return "close " + pick(append([]string{"RSA"}, companies...))
				case 21:
					return "bankrupt " + pick(companies)
				case 22:
					return pick(active) + " rescue"
				case 23:
					if rng.IntN(2) == 0 {
						return "next OR"
					}
					return "next SR"
				case 24:
					return pick(companies) + " value " + pick(prices)
				case 25:
					return pick(active) + " cash +100"
				case 26:
					return pick(active) + fmt.Sprintf(" short 1 %s", pick(companies))
				default:
					return "undo"
				}
			}

			executed := 0
			for i := 0; i < 1500; i++ {
				command := randomCommand()
				cmd, err := game.ParseCommand(command)
				if err != nil || cmd == nil {
					continue // malformed by construction: must be ignored
				}
				res := tc.Service().Execute(cmd)
				tc.Sync()
				executed++
				state := tc.State()
				assertInvariant(t, state)
				assertNoNegativeCash(t, state)
				if res.Success && state.GameOver {
					// The game ended (377 or empty bank): only undo works now.
					undo := tc.Service().Execute(mustParse(t, "undo"))
					tc.Sync()
					if !undo.Success {
						t.Fatalf("undo after game over failed: %s", undo.Message)
					}
					assertInvariant(t, tc.State())
				}
			}
			if executed < 1000 {
				t.Errorf("expected most random commands to parse, executed %d", executed)
			}
		})
	}
}

// Test1849OtherVariantsUntouched verifies the new commands are refused outside
// 1849 and the 18USA loan behavior is unchanged.
func Test1849OtherVariantsUntouched(t *testing.T) {
	tc := testutil.NewContext(t)
	for _, command := range []string{
		"phase 6H", "corporder random", "option bonds on", "ATA issue 2",
		"ATA redeem 1", "ATA buy SCE 30", "ATA buys token SFA 100",
		"ATA etoken", "bankrupt ATA", "ALICE rescue", "lastcert AFG ALICE",
	} {
		mustRefuse(t, tc, command, "only available in 1849")
	}
	// 18USA loans are untouched.
	tcUSA := testutil.NewContext(t)
	tcUSA.Execute("variant 18USA")
	tcUSA.Execute("player Alice 5000")
	tcUSA.Execute("player Bob 5000")
	tcUSA.Execute("PRR par 100")
	tcUSA.Execute("PRR float 0 10")
	tcUSA.Execute("Alice buys 2 PRR @100 from PRR")
	cashBefore := tcUSA.State().Companies["PRR"].Cash
	tcUSA.Execute("PRR loan 1")
	if got := tcUSA.State().Companies["PRR"].Loans; got != 1 {
		t.Errorf("18USA loan: coupons %d", got)
	}
	if got := tcUSA.State().Companies["PRR"].Cash; got != cashBefore+game.LoanValue {
		t.Errorf("18USA loan cash: want %d, got %d", cashBefore+game.LoanValue, got)
	}
}

// ---------------------------------------------------------------------------
// Review regression tests (1849 review fixes D1-D9)
// ---------------------------------------------------------------------------

func Test1849DoneWithoutRevenueWithholds(t *testing.T) {
	// D1: finishing the turn without any revenue command counts as operated
	// and moves the price like a withheld zero (1 left) with an effect line.
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "AFG par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")
	mustSucceed(t, tc, "next OR")
	res := mustSucceed(t, tc, "AFG done")
	state := tc.State()
	afg := state.Companies["AFG"]
	if !afg.Operated || afg.LastRevenue != 0 {
		t.Errorf("done without revenue must mark operated with no revenue: operated %v lastRevenue %d",
			afg.Operated, afg.LastRevenue)
	}
	if afg.Value != 90 || afg.MarketPos != pos1849(3, 4) {
		t.Errorf("done without revenue: want 90 at (3,4), got %d at %v", afg.Value, afg.MarketPos)
	}
	if !hasEffect1849(res, "withholds") || !hasEffect1849(res, "price") {
		t.Errorf("done without revenue must report the withhold movement: %v", res.Effects)
	}
	// Shares are sellable after `done` with no revenue workaround.
	res = mustSucceed(t, tc, "Alice sells 2 AFG")
	if afg.President != "BOB" {
		t.Errorf("Bob must take over the presidency after the sale, got %q", afg.President)
	}
	if afg.Value != 78 {
		t.Errorf("2 shares sold from 90: want 78, got %d", afg.Value)
	}
	if !hasEffect1849(res, "Presidency") {
		t.Errorf("sale after done should report presidency: %v", res.Effects)
	}
	assertInvariant(t, state)

	// A revenue decision already taken this turn is not moved a second time.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "AFG par 100 Alice")
	mustSucceed(t, tc2, "Bob buys 2 AFG from AFG")
	mustSucceed(t, tc2, "next OR")
	mustSucceed(t, tc2, "AFG revenue 100 keep") // 100 → 90, decision recorded
	res = mustSucceed(t, tc2, "AFG done")
	if got := tc2.State().Companies["AFG"].Value; got != 90 {
		t.Errorf("done after revenue must not move again: want 90, got %d", got)
	}
	if hasEffect1849(res, "withholds") {
		t.Errorf("done after revenue must not report a zero withhold: %v", res.Effects)
	}
}

func Test1849BuyPrivateTrailingPriceCompatibility(t *testing.T) {
	// D2: in 1849 a player purchase records the auction price (any price ≥ 1).
	tc := new1849(t, "Alice", "Bob")
	res := mustSucceed(t, tc, "ALICE buy SCE 25")
	state := tc.State()
	sce := state.GetPrivate("SCE")
	if sce == nil || sce.Owner != "ALICE" || sce.SoldFor != 25 {
		t.Fatalf("1849 player private purchase: %+v", sce)
	}
	if state.Players["ALICE"].Cash != 975 || state.Players["ALICE"].Income != 5 {
		t.Errorf("1849 auction price: cash %d income %d", state.Players["ALICE"].Cash, state.Players["ALICE"].Income)
	}
	if !hasEffect1849(res, "25") {
		t.Errorf("purchase message should record the price: %q", res.Message)
	}
	mustRefuse(t, tc, "ALICE buy SIGI 0", "at least")

	// A typed price records the auction result in every variant with privates:
	// `ALICE buy SC 60` (player + trailing price) pays $60 in 1830/1846/1889/18USA
	// too (1849's minimum $1 is unchanged; the others accept $0).
	cases := []struct {
		variant string
		private string
	}{
		{"1830", "SVN"},
		{"1846", "MS"},
		{"1889 Shikkoku", "MF"},
		{"18USA", "P1"},
	}
	for _, c := range cases {
		t.Run(c.variant, func(t *testing.T) {
			other := testutil.NewContext(t)
			other.Execute("variant " + c.variant)
			other.Execute("player Alice 1000")
			mustSucceed(t, other, "Alice buy "+c.private+" 60")
			priv := other.State().GetPrivate(c.private)
			if priv == nil || priv.Owner != "ALICE" || priv.SoldFor != 60 {
				t.Fatalf("%s player purchase: %+v (want price 60)", c.variant, priv)
			}
			if got := other.State().Players["ALICE"].Cash; got != 940 {
				t.Errorf("%s cash: want 940, got %d", c.variant, got)
			}
		})
	}
}

func Test1849BondRepaidStillOwesInterest(t *testing.T) {
	// D3: the interest step precedes the bond step (g_1849/game.rb 511-512):
	// a bond repaid this turn still owes this turn's 50 interest.
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "option bonds on")
	mustSucceed(t, tc, "phase 8H")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "ATA loan 1") // cash 670
	mustSucceed(t, tc, "next OR")
	mustSucceed(t, tc, "ATA repay 1") // cash 170, loans 0
	res := mustSucceed(t, tc, "ATA done")
	state := tc.State()
	ata := state.Companies["ATA"]
	if ata.Loans != 0 || ata.Cash != 120 {
		t.Errorf("bond repaid this turn still owes 50 interest: want cash 120 loans 0, got cash %d loans %d",
			ata.Cash, ata.Loans)
	}
	if !hasEffect1849(res, "bond interest") || !hasEffect1849(res, "50") {
		t.Errorf("interest charge should be reported: %v", res.Effects)
	}
}

func Test1849RSAWithCompanyOrder(t *testing.T) {
	// D6: without an order any company may start by the RSA owner; other
	// players still need to own RSA for the first start.
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "buy RSA Alice")
	mustRefuse(t, tc, "AFG par 100 Bob", "owns rsa")
	mustSucceed(t, tc, "AFG par 100 Alice")

	// With an order the RSA owner may only start the first company in it.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "buy RSA Alice")
	mustSucceed(t, tc2, "corporder ATA AFG")
	mustRefuse(t, tc2, "AFG par 100 Alice", "only ata may start now")
	mustRefuse(t, tc2, "AFG par 100 Bob", "only ata may start now")
	mustRefuse(t, tc2, "ATA par 100 Bob", "owns rsa")
	mustSucceed(t, tc2, "ATA par 100 Alice")
}

func Test1849PresidentHalfCertificateSale(t *testing.T) {
	// D7: a president holding only the 20% president's certificate may sell
	// 1 share when another player holding at least 20% takes over.
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "AFG par 100 Alice")
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")
	mustSucceed(t, tc, "AFG revenue 100 keep") // operated; 100 → 90
	res := mustSucceed(t, tc, "Alice sells 1 AFG")
	state := tc.State()
	afg := state.Companies["AFG"]
	if state.GetSharesHeld("ALICE", "AFG") != 1 || state.GetSharesHeld("BOB", "AFG") != 2 {
		t.Errorf("half president certificate sale holdings: Alice %d Bob %d",
			state.GetSharesHeld("ALICE", "AFG"), state.GetSharesHeld("BOB", "AFG"))
	}
	if afg.President != "BOB" {
		t.Errorf("Bob must take over the presidency, got %q", afg.President)
	}
	if got := state.GetPoolShares("AFG"); got != 1 {
		t.Errorf("pool after 1 share sold: want 1, got %d", got)
	}
	if !hasEffect1849(res, "Presidency") {
		t.Errorf("sale should report the presidency change: %v", res.Effects)
	}
	assertInvariant(t, state)

	// With the incoming president holding only the last certificate, the
	// exchange must use it, and the last certificate cannot be split: the
	// 1-share sale is impossible.
	tc2 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2, "AFG par 100 Alice")
	mustSucceed(t, tc2, "Bob buys 2 AFG from AFG")
	mustSucceed(t, tc2, "AFG revenue 100 keep")
	mustSucceed(t, tc2, "lastcert AFG Bob")
	mustRefuse(t, tc2, "Alice sells 1 AFG", "20% certificate cannot be split")
	if got := tc2.State().GetSharesHeld("ALICE", "AFG"); got != 2 {
		t.Errorf("refused half-president sale changed holdings: Alice %d", got)
	}
	assertInvariant(t, tc2.State())

	// With the last certificate and two 10% certificates, the incoming
	// president gives the two 10% certificates instead, so the sale works and
	// the last certificate stays with the new president.
	tc2b := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc2b, "AFG par 100 Alice")
	mustSucceed(t, tc2b, "Bob buys 2 AFG from AFG")
	mustSucceed(t, tc2b, "Bob buys 2 AFG from AFG")
	mustSucceed(t, tc2b, "AFG revenue 100 keep")
	mustSucceed(t, tc2b, "lastcert AFG Bob")
	mustSucceed(t, tc2b, "Alice sells 1 AFG")
	state2b := tc2b.State()
	afg2b := state2b.Companies["AFG"]
	if afg2b.President != "BOB" {
		t.Errorf("presidency with last certificate: want BOB, got %q", afg2b.President)
	}
	if afg2b.LastCert != "BOB" {
		t.Errorf("last certificate should stay with the new president, got %q", afg2b.LastCert)
	}
	if state2b.GetSharesHeld("ALICE", "AFG") != 1 || state2b.GetSharesHeld("BOB", "AFG") != 4 {
		t.Errorf("two-tens exchange holdings: Alice %d Bob %d",
			state2b.GetSharesHeld("ALICE", "AFG"), state2b.GetSharesHeld("BOB", "AFG"))
	}
	assertInvariant(t, state2b)

	// Without a qualifying successor the 1-share sale is refused.
	tc3 := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc3, "AFG par 100 Alice")
	mustSucceed(t, tc3, "AFG revenue 100 keep")
	mustRefuse(t, tc3, "Alice sells 1 AFG", "no other player holds enough shares")
	if got := tc3.State().GetSharesHeld("ALICE", "AFG"); got != 2 {
		t.Errorf("refused half-president sale changed holdings: Alice %d", got)
	}
	assertInvariant(t, tc3.State())
}

func Test1849SaleOrderPreserved(t *testing.T) {
	// D8: two corporations moved through sales by the same player in one turn
	// keep their relative operating order from before the turn even when the
	// sales happen in the reverse order.
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "phase 6H")
	// AFG starts at 144 (row 2, col 8); three withholds move it left to 105
	// (row 2, col 5). ATA opens at 100 (row 3, col 5).
	mustSucceed(t, tc, "AFG par 144 Alice")
	mustSucceed(t, tc, "Bob buys 2 AFG from AFG")
	mustSucceed(t, tc, "AFG revenue 1 keep")
	mustSucceed(t, tc, "AFG revenue 1 keep")
	mustSucceed(t, tc, "AFG revenue 1 keep")
	mustSucceed(t, tc, "ATA par 100 Bob")
	mustSucceed(t, tc, "Alice buys 2 ATA from ATA")
	mustSucceed(t, tc, "ATA revenue 50 dividend") // no move, operated
	state := tc.State()
	if state.Companies["AFG"].Value != 105 || state.Companies["ATA"].Value != 100 {
		t.Fatalf("setup prices: AFG %d ATA %d", state.Companies["AFG"].Value, state.Companies["ATA"].Value)
	}
	// Sell ATA first (row 3 → row 4) then AFG (row 2 → row 4): both land on
	// the same cell (4,5) = 95. Both sales are Bob's in one turn.
	mustSucceed(t, tc, "Bob sells 1 ATA")
	mustSucceed(t, tc, "Bob sells 2 AFG")
	afg, ata := state.Companies["AFG"], state.Companies["ATA"]
	if afg.MarketPos != pos1849(4, 5) || ata.MarketPos != pos1849(4, 5) {
		t.Fatalf("both sales must land on (4,5): AFG %v ATA %v", afg.MarketPos, ata.MarketPos)
	}
	if afg.Value != 95 || ata.Value != 95 {
		t.Fatalf("both sales must land on 95: AFG %d ATA %d", afg.Value, ata.Value)
	}
	// Pre-round order was AFG before ATA; the OR queue must keep it.
	mustSucceed(t, tc, "next OR")
	state = tc.State()
	got := state.ORQueue
	if len(got) != 2 || got[0] != "AFG" || got[1] != "ATA" {
		t.Errorf("operating order after same-cell sales: want [AFG ATA], got %v", got)
	}
	assertInvariant(t, state)
}

func Test1849MessagesAndPhaseORs(t *testing.T) {
	// D9: unknown company buyer makes sense.
	tc := new1849(t, "Alice", "Bob")
	mustRefuse(t, tc, "ZZZ buy SCE 30", "not an 1849 company")
	mustRefuse(t, tc, "PRR buy SCE 30", "not an 1849 company")

	// D9: RSA check before the phase gate in company purchases.
	tcRSA := new1849(t, "Alice", "Bob")
	mustSucceed(t, tcRSA, "AFG par 100 Alice")
	mustSucceed(t, tcRSA, "buy RSA Alice")
	res := mustRefuse(t, tcRSA, "AFG buy RSA 100", "RSA cannot be sold to a company")
	if strings.Contains(res.Message, "phase") {
		t.Errorf("RSA refusal must not mention the phase gate: %q", res.Message)
	}

	// D9: every phase result names the operating rounds per set after the next
	// stock round (rules v6 section 6).
	profile := game.ProfileFor("1849")
	wantORs := map[string]int{"4H": 1, "6H": 2, "8H": 2, "10H": 3, "12H": 3, "16H": 3}
	for phase, want := range wantORs {
		if got := profile.Phases.ORsPerSet[phase]; got != want {
			t.Errorf("profile ORsPerSet[%s]: want %d, got %d", phase, want, got)
		}
	}
	tcP := new1849(t, "Alice")
	for _, step := range []struct {
		phase string
		want  string
	}{
		{"6H", "2 operating rounds per set after the next stock round"},
		{"8H", "2 operating rounds per set after the next stock round"},
		{"10H", "3 operating rounds per set after the next stock round"},
		{"12H", "3 operating rounds per set after the next stock round"},
		{"16H", "3 operating rounds per set after the next stock round"},
	} {
		res := mustSucceed(t, tcP, "phase "+step.phase)
		if !hasEffect1849(res, step.want) {
			t.Errorf("phase %s effects must mention %q: %v", step.phase, step.want, res.Effects)
		}
	}
}

// ---------------------------------------------------------------------------
// Review round 2 / dashboard fixes
// ---------------------------------------------------------------------------

func Test1849DepartingCompanyLeavesOperatingQueue(t *testing.T) {
	buildActive := func(t *testing.T) *testutil.Context {
		t.Helper()
		tc := new1849(t, "Alice", "Bob", "Carol")
		mustSucceed(t, tc, "ATA par 100 Alice")
		mustSucceed(t, tc, "AFG par 100 Bob")
		mustSucceed(t, tc, "ATA value 144")
		mustSucceed(t, tc, "next OR")
		st := tc.State()
		if fmt.Sprint(st.ORQueue) != "[ATA AFG]" || st.ActiveCompany != "ATA" {
			t.Fatalf("setup queue: want [ATA AFG] active ATA, got %v active %q", st.ORQueue, st.ActiveCompany)
		}
		return tc
	}

	// close <CO> while active removes it and advances the spotlight.
	tc := buildActive(t)
	mustSucceed(t, tc, "close ATA")
	st := tc.State()
	if fmt.Sprint(st.ORQueue) != "[AFG]" || st.ActiveCompany != "AFG" {
		t.Errorf("after close ATA: queue %v active %q (want [AFG] active AFG)", st.ORQueue, st.ActiveCompany)
	}

	// bankrupt <CO> goes through the same closure path.
	tc2 := buildActive(t)
	mustSucceed(t, tc2, "bankrupt ATA")
	st = tc2.State()
	if fmt.Sprint(st.ORQueue) != "[AFG]" || st.ActiveCompany != "AFG" {
		t.Errorf("after bankrupt ATA: queue %v active %q (want [AFG] active AFG)", st.ORQueue, st.ActiveCompany)
	}

	// A price hitting the 0 close cell closes the active company after the
	// command and advances the queue too.
	tc3 := buildActive(t)
	mustSucceed(t, tc3, "ATA value 24")
	mustSucceed(t, tc3, "ATA revenue 100 keep")
	st = tc3.State()
	if fmt.Sprint(st.ORQueue) != "[AFG]" || st.ActiveCompany != "AFG" {
		t.Errorf("after ATA closes at 0: queue %v active %q (want [AFG] active AFG)", st.ORQueue, st.ActiveCompany)
	}
}

func Test1849DividendsStoresLastRevenue(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "ATA par 100 Alice")
	mustSucceed(t, tc, "ATA dividends 100")
	ata := tc.State().Companies["ATA"]
	if ata.LastRevenue != 100 || !ata.Operated {
		t.Errorf("1849 dividends must record LastRevenue and Operated like revenue: lastRevenue %d operated %v",
			ata.LastRevenue, ata.Operated)
	}
}

func Test1849GameLevelLogActorsEmpty(t *testing.T) {
	tc := new1849(t, "Alice", "Bob", "Carol")
	mustSucceed(t, tc, "option bonds on")
	mustSucceed(t, tc, "phase 6H")
	mustSucceed(t, tc, "corporder ATA AFG")
	seen := map[string]bool{"set_option": false, "set_phase": false, "corp_order": false}
	for _, entry := range tc.State().Log {
		if _, ok := seen[entry.Command]; !ok {
			continue
		}
		seen[entry.Command] = true
		if entry.Actor != "" {
			t.Errorf("game-level command %s must log no actor, got %q", entry.Command, entry.Actor)
		}
	}
	for cmd, ok := range seen {
		if !ok {
			t.Errorf("missing log entry for %s", cmd)
		}
	}
}

// `done` outside an operating round ends no turn: no withhold movement, not
// operated, and no sale before the first operating turn (9.2).
func Test1849DoneInStockRoundChangesNothing(t *testing.T) {
	tc := table1849(t, 1000, 1000, 1000)
	typeAll(t, tc, "AFG par 68 A", "B buys 2 AFG from AFG")
	typeAll(t, tc, "AFG done")
	afg := tc.State().Companies["AFG"]
	if afg.Value != 68 || afg.Operated {
		t.Errorf("AFG done in SR1: value %d, operated %v; want 68, false", afg.Value, afg.Operated)
	}
	refuseUnchanged(t, tc, "B sells 1 AFG", "operat")
}
