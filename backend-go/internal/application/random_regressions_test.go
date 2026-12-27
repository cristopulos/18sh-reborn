package application_test

// Regression tests for bugs found by the random games, plus the known-issue
// matcher the random games use while a bug is still open. knownIssues is empty
// now that every discovered bug has been fixed; the mechanism stays for the
// next one.

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
)

// knownIssue is one bug that the random games must step over. match must be as
// narrow as the bug: the property stays in force for everything else.
type knownIssue struct {
	name  string // the name of its test
	match func(variant string, cmd *game.Command, p problem, before, after *tableView) bool
}

var knownIssues = []knownIssue{}

// knownIssueFor names the known issue behind a problem, or "".
func knownIssueFor(variant string, cmd *game.Command, p problem, before, after *tableView) string {
	if cmd == nil { // not a command at all, but the game was loaded after it
		cmd = &game.Command{Type: game.CmdInvalid}
	}
	for _, issue := range knownIssues {
		if issue.match(variant, cmd, p, before, after) {
			return issue.name
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// Regression tests and the skipped-test helper for an open known bug
// ---------------------------------------------------------------------------

// knownBug skips a test of a bug that is not fixed yet. KNOWN_ISSUES=1 runs it
// anyway. Once the bug is fixed, delete its entry in knownIssues and this call.
func knownBug(t *testing.T, actual string) {
	t.Helper()
	if os.Getenv("KNOWN_ISSUES") == "" {
		t.Skip("known bug: " + actual)
	}
}

// playList plays commands in a new game and returns the game with the answer
// to the last one. Every command before the last must be accepted.
func playList(t *testing.T, variant string, cmds ...string) (*application.GameService, *game.Result) {
	t.Helper()
	svc := application.NewGameService("known", variant, &memoryStore{})
	var res *game.Result
	for i, cmd := range cmds {
		var crash string
		if res, crash = execute(svc, cmd); crash != "" {
			t.Fatalf("%q crashed: %s", cmd, crash)
		}
		if !res.Success && i < len(cmds)-1 {
			t.Fatalf("%q was refused: %s", cmd, res.Message)
		}
	}
	return svc, res
}

// refusedUnchanged plays the last command after the others: it must be refused
// and leave the table as it was.
func refusedUnchanged(t *testing.T, variant string, cmds ...string) {
	t.Helper()
	svc, _ := playList(t, variant, cmds[:len(cmds)-1]...)
	before := tableJSON(svc.GetState())
	last := cmds[len(cmds)-1]
	if res, _ := execute(svc, last); res.Success {
		t.Errorf("%q was accepted: %s", last, res.Message)
	} else if after := tableJSON(svc.GetState()); after != before {
		t.Errorf("%q was refused but changed %v", last, differingFields(before, after))
	}
}

func TestRefusedPrivatePurchaseWritesNothing(t *testing.T) {
	refusedUnchanged(t, "1830", "player AMY 100", "AMY buy ZED")
}

func TestRefusedParChangesNothing(t *testing.T) {
	// Six players may hold 11 certificates (1889 p. 6). AMY holds 5 + 5 + 1, so
	// a twelfth is refused.
	refusedUnchanged(t, "1889 Shikkoku",
		"player AMY 5000", "player BOB 390", "player CAT 390", "player DAN 390", "player EVE 390", "player FAY 390",
		"AR par 65 AMY", "AMY buys 4 AR from AR", "IR par 65 AMY", "AMY buys 4 IR from IR", "KO par 65 AMY",
		"SR par 65 AMY")
}

func TestBankSizeKeepsCurrency(t *testing.T) {
	for variant, want := range map[string]string{"1849": "L.", "1862": "£", "1889 Shikkoku": "¥"} {
		svc, _ := playList(t, variant, "banksize 9000")
		if got := string(svc.GetState().Currency); got != want {
			t.Errorf("%s: the currency is %q after banksize, want %q", variant, got, want)
		}
	}
}

func TestRemovedPlayerReleasesPrivates(t *testing.T) {
	svc, _ := playList(t, "1830", "player AMY 800", "player BOB 800", "AMY buy SVN", "remove AMY")
	for _, p := range svc.GetState().Privates {
		if p.Owner == "AMY" {
			t.Errorf("%s belongs to AMY, who has left the game", p.Name)
		}
	}
	if res, _ := execute(svc, "BOB buy SVN"); !res.Success {
		t.Errorf("nobody can buy the private back: %s", res.Message)
	}
}

func TestClosedCompanyReleasesHoldings(t *testing.T) {
	svc, _ := playList(t, "1830", "player AMY 1600", "player BOB 1600", "NYC par 82 AMY", "PRR par 67 BOB",
		"AMY buys 4 NYC from NYC")
	// Saves from before companies were refused as buyers can hold this.
	svc.GetState().AddShares("PRR", "PRR", -2)
	svc.GetState().AddShares("NYC", "PRR", 2)
	mustPlay(t, svc, "close NYC")
	for _, s := range svc.GetState().Shares {
		if s.Owner == "NYC" && s.Count > 0 {
			t.Errorf("NYC has left the game and holds %d %s", s.Count, s.Company)
		}
	}

	// The same when the price falls to 0 (1846).
	svc, _ = playList(t, "1846", "player AMY 800", "player BOB 800", "C&O par 80 AMY", "BOB buys 2 C&O from C&O",
		"IC par 60 BOB", "BOB buys 2 IC from IC", "C&O buys 1 IC from IC", "C&O value 0")
	for _, s := range svc.GetState().Shares {
		if s.Owner == "C&O" && s.Count > 0 {
			t.Errorf("C&O has closed at 0 and holds %d %s", s.Count, s.Company)
		}
	}

	svc, _ = playList(t, "1889 Shikkoku", "player AMY 840", "player BOB 840",
		"IR par 80 AMY", "AMY buys 3 IR from IR", "AMY buy TR-PRIV", "IR buy TR-PRIV 20", "close IR")
	for _, p := range svc.GetState().Privates {
		if p.Owner == "IR" && !p.Closed {
			t.Errorf("%s belongs to IR, which has left the game", p.Name)
		}
	}
}

func TestClosedCompanyReleasesLoans(t *testing.T) {
	svc, _ := playList(t, "18USA", "player AMY 500", "player BOB 500",
		"B&O par 100 10 AMY", "AMY buys 2 B&O from B&O", "B&O loan 6", "close B&O")
	st := svc.GetState()
	if st.LoansTaken != 0 || st.InterestRate != 5 {
		t.Errorf("no company has a loan, but %d are lent at %d each; want 0 at 5", st.LoansTaken, st.InterestRate)
	}
}

func TestMergedCompanyStopsCollectingIncome(t *testing.T) {
	svc, _ := playList(t, "18USA", "player AMY 420", "player CAT 420", "SR par 70 5 CAT", "DRG par 150 5 AMY",
		"next MA", "SR income 30", "merge SR + DRG", "next OR")
	if got := svc.GetState().Companies["SR"].Cash; got != 0 {
		t.Errorf("SR has left the game and has %d", got)
	}
}

func TestValueRefusedForRemovedCompany(t *testing.T) {
	svc, _ := playList(t, "18USA", "player BOB 500", "player DAN 500", "DRG par 150 5 DAN", "DAN buys 2 DRG from DRG",
		"NP par 60 5 BOB", "BOB buys 2 NP from NP", "DRG value 40", "DRG acquire NP 90", "DRG value 90")
	if c := svc.GetState().Companies["DRG"]; c.MarketPos == game.NotOnMarket && c.Value != 0 {
		t.Errorf("DRG is worth %d and is not on the market", c.Value)
	}
	svc, _ = playList(t, "1849", "player AMY 500", "player BOB 500", "player CAT 500", "AFG par 68 AMY", "bankrupt AFG", "AFG value 108")
	if c := svc.GetState().Companies["AFG"]; c.MarketPos == game.NotOnMarket && c.Value != 0 {
		t.Errorf("1849: AFG is closed, worth %d and not on the market", c.Value)
	}
	svc, _ = playList(t, "1862", "player AMY 1200", "player BOB 1200", "LH par 54 AMY unchartered", "BOB buys 2 LH from LH", "LH bankrupt", "LH value 110")
	if c := svc.GetState().Companies["LH"]; c.MarketPos == game.NotOnMarket && c.Value != 0 {
		t.Errorf("1862: LH is out of the game, worth %d and not on the market", c.Value)
	}
}

func TestMarketPoolCannotSellShares(t *testing.T) {
	refusedUnchanged(t, "1830", "player AMY 1200", "player BOB 1200", "PRR par 100 AMY", "AMY buys 4 PRR from PRR",
		"next SR", "AMY sells 1 PRR", "POOL sells 1 PRR")
}

func TestMergerPresidentIsLargestHolder(t *testing.T) {
	// AMY's two shares close her two shorts. "The player with the most shares is
	// the president of the new company" (18usa.txt 14.1.2): that is CAT.
	svc, _ := playList(t, "18USA", "player AMY 420", "player CAT 420", "UP par 55 5 CAT", "TP par 120 5 AMY", "next SR",
		"CAT buys 2 UP from UP", "AMY buys 2 TP from TP", "CAT short 1 TP", "AMY short 2 UP", "next MA", "merge UP + TP")
	if got := svc.GetState().Companies["TP"].President; got != "CAT" {
		t.Errorf("TP is run by %s, want CAT", got)
	}
}

func TestBankruptPlayerCannotBuyOrTakeTurns(t *testing.T) {
	// 1849: without stock the president can "either leave the game (finishing
	// with L. 0) or take a L. 500 loan from the bank" (10.7 B; `rescue`).
	list := []string{"player AMY 500", "player BOB 500", "player CAT 500", "RCS par 100 AMY", "bankrupt RCS", "AMY cash +300", "CTL par 68 BOB"}
	refusedUnchanged(t, "1849", append(list, "AMY buys 1 CTL from CTL")...)
	refusedUnchanged(t, "1849", append(list, "AMY buy SCE")...)
	svc, _ := playList(t, "1849", append(list, "CAT buys 1 CTL from CTL")...)
	if got := svc.GetState().NextSRPlayer; got != "BOB" {
		t.Errorf("the turn passes from CAT to %s, want BOB: AMY is out of the game", got)
	}
}

func TestMergerKeepsBorrowedSharesPaired(t *testing.T) {
	// DAN shorts 2 C&O and EVE buys the two borrowed shares. Five shares, two
	// borrowed, become ten shares of SP with the same two borrowed ones
	// (18usa.txt 14.1: shares and short shares are exchanged one for one).
	svc, _ := playList(t, "18USA", "player BOB 600", "player CAT 600", "player DAN 600", "player EVE 600",
		"C&O par 70 5 EVE", "EVE buys 2 C&O from C&O", "SP par 70 5 BOB", "BOB buys 2 SP from SP", "next OR", "next SR",
		"DAN short 2 C&O", "CAT buys 2 C&O from BANK", "next MA", "merge C&O + SP")
	st := svc.GetState()
	total, shorts := 0, 0
	for _, s := range st.Shares {
		if s.Company == "SP" {
			total += s.Count
		}
	}
	for _, s := range st.Shorts {
		shorts += s.Count
	}
	if total != 12 || shorts != 2 {
		t.Errorf("SP has %d shares in play and %d are short, want 12 and 2", total, shorts)
	}
}

func TestCompanyBuysOwnUnsoldSharesAtNoCost(t *testing.T) {
	for _, variant := range []string{"1830", "1889 Shikkoku"} {
		company := map[string]string{"1830": "PRR", "1889 Shikkoku": "AR"}[variant]
		svc, _ := playList(t, variant, "player AMY 2000", "player BOB 2000",
			company+" par 100 AMY", "AMY buys 4 "+company+" from "+company)
		before := svc.GetState().Companies[company].Cash
		execute(svc, company+" buys 1 "+company+" from "+company)
		if after := svc.GetState().Companies[company].Cash; after != before {
			t.Errorf("%s: %s's cash went from %d to %d and it has no share more", variant, company, before, after)
		}
	}
}

func TestTransferRequiresSuccessorWithTwoShares(t *testing.T) {
	// 18USA 11.5: a president may sell shares of the president's certificate
	// only "so long as another player holds at least two shares in the company".
	refusedUnchanged(t, "18USA", "player AMY 500", "player BOB 500",
		"UP par 50 5 AMY", "AMY buys 2 UP from UP", "next MA", "AMY transfer 1 UP to BOB")
	// BOB gets two shares, but one closes his short: AMY has no share left and
	// is still president.
	refusedUnchanged(t, "18USA", "player AMY 500", "player BOB 500", "B&O par 100 10 AMY", "AMY buys 2 B&O from B&O",
		"next SR", "BOB short 1 B&O", "next MA", "AMY transfer 2 B&O to BOB")
}

func TestTotalRefusedOutside1862(t *testing.T) {
	svc, res := playList(t, "1830", "player AMY 1200", "player BOB 1200", "next SR", "B&M par 100 BOB",
		"AMY buys 2 B&M from B&M", "AMY sells 2 B&M @190 total")
	// 1200 - 2 x 100 = 1000. Either 190 is paid or the command is refused.
	if got := svc.GetState().Players["AMY"].Cash; res.Success && got != 1190 {
		t.Errorf("AMY has %d, want 1190", got)
	}
}

func TestDividendsPayOwnSharesFromTreasury(t *testing.T) {
	// `dividends` pays out of the treasury (README). 1846: GT has 120 from the
	// two shares it sold. Of 100, BOB's 2 shares get 20 and GT's own 8 get 80,
	// from GT to GT: GT keeps 120 - 100 + 80 = 100 and no money comes from the bank.
	svc, _ := playList(t, "1846", "player AMY 400", "player BOB 400", "GT par 60 BOB", "BOB buys 2 GT from GT", "GT dividends 100")
	st := svc.GetState()
	if got := st.Companies["GT"].Cash; got != 100 {
		t.Errorf("GT has %d, want 100", got)
	}
	if got := st.Players["BOB"].Cash; got != 300 { // 400 - 120 + 20
		t.Errorf("BOB has %d, want 300", got)
	}
}

func TestDividendsPayBorrowedSharesFromTreasury(t *testing.T) {
	// The other side of the bug above. CAT is short one share and BOB holds the
	// borrowed one: CAT's 10 pay for it (18usa.txt 12.5), so ATSF pays 100.
	svc, _ := playList(t, "18USA", "player AMY 2000", "player BOB 2000", "player CAT 2000",
		"ATSF par 100 10 AMY", "AMY buys 6 ATSF from ATSF", "BOB buys 4 ATSF from ATSF", "next OR", "next SR",
		"CAT short 1 ATSF", "BOB buys 1 ATSF", "next OR")
	before := svc.GetState().Companies["ATSF"].Cash
	execute(svc, "ATSF dividends 100")
	if paid := before - svc.GetState().Companies["ATSF"].Cash; paid != 100 {
		t.Errorf("ATSF paid %d, want 100", paid)
	}
}

func TestSplitToBankKeepsShares(t *testing.T) {
	svc, _ := playList(t, "1830", "player AMY 960", "player BOB 960", "ERIE par 82 AMY", "sharestobank on", "ERIE split 20")
	total := 0
	for _, s := range svc.GetState().Shares {
		total += s.Count
	}
	if size := svc.GetState().Companies["ERIE"].ShareSize; total != size {
		t.Errorf("ERIE has %d shares in play, want %d", total, size)
	}
}

func TestFlatSaleUsesHalfPriceWhenTrainless(t *testing.T) {
	// 1862 6.4.1: "If the company does not own a train, share sales take place
	// at half Stock Market value, rounded down." 54 / 2 = 27.
	svc, _ := playList(t, "1862", "player AMY 1200", "player BOB 1200", "WF par 54 AMY unchartered",
		"BOB buys 2 WF from WF", "next OR", "WF done", "next SR", "WF value 54", "WF trainless")
	before := svc.GetState().Players["BOB"].Cash
	if res, _ := execute(svc, "BOB sells 1 WF flat"); !res.Success {
		t.Fatalf("the sale was refused: %s", res.Message)
	}
	if got := svc.GetState().Players["BOB"].Cash - before; got != 27 {
		t.Errorf("BOB gets %d, want 27", got)
	}
}

func TestHugeTypedNumbersRefused(t *testing.T) {
	svc, res := playList(t, "1830", "player BOB 600", "BOB cash +9223372036854775807")
	if got := svc.GetState().Players["BOB"].Cash; res.Success && got < 600 {
		t.Errorf("BOB was given money and has %d", got)
	}
}

func TestLoadingKeeps1862OperatingOrder(t *testing.T) {
	// NB reached 54 before LH, so NB is higher in the stack and operates first
	// (1862 7.1). WNR is chartered and has not floated yet; its missing stamp
	// makes the loader stamp every company again, in alphabetical order.
	svc, _ := playList(t, "1862", "player AMY 2400", "player BOB 2400",
		"NB par 54 AMY unchartered", "BOB buys 2 NB from NB", "LH par 54 BOB unchartered", "AMY buys 2 LH from LH",
		"WNR par 100 AMY bid 0")
	data, err := json.Marshal(svc.GetState())
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := application.LoadGame("known", &memoryStore{data: data})
	if err != nil {
		t.Fatal(err)
	}
	execute(svc, "next OR")
	execute(loaded, "next OR")
	want, got := svc.GetState().ORQueue, loaded.GetState().ORQueue
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the loaded game operates in the order %v, the original in %v", got, want)
	}
}

func TestLoadingKeepsUnfloatedCharteredCompanyUnstamped(t *testing.T) {
	svc, _ := playList(t, "1862", "player EVE 300", "LD par 58 EVE bid 0")
	st := svc.GetState()
	st.Migrate()
	if since := st.Companies["LD"].MarketSince; since != 0 || st.MarketClock != 0 {
		t.Errorf("LD is stamped %d at clock %d; an unfloated chartered company has no stamp", since, st.MarketClock)
	}
}

func TestLiquidatedCompanyCannotBeShorted(t *testing.T) {
	refusedUnchanged(t, "18USA", "player FAY 250", "NYC par 55 2 FAY", "FAY buys 2 NYC from NYC", "NYC revenue 999999 dividend",
		"SR par 200 10 FAY", "FAY buys 2 SR from SR", "SR loan 2", "SR acquire NYC 1800 friendly", "next SR", "FAY short 1 SR")
}

func TestMergerPresidentMayHoldOneShare(t *testing.T) {
	svc, _ := playList(t, "18USA", "player AMY 840", "player BOB 840", "player CAT 840", "TP par 120 5 AMY",
		"AMY buys 2 TP @129 from TP", "DRG par 60 5 CAT", "remove AMY", "next MA", "BOB buys 1 TP", "merge DRG + TP")
	if got := svc.GetState().Companies["TP"].President; got != "BOB" {
		t.Errorf("TP is run by %q, want BOB, who holds the most shares (14.1.2)", got)
	}
}

func TestDividendRoundingWithBorrowedShare(t *testing.T) {
	// 33 on 5 shares is 6 each. GN pays 30 for its five shares and gets 18 back
	// for the three it holds; EVE pays the 6 on the borrowed share.
	svc, _ := playList(t, "18USA", "player CAT 450", "player EVE 450", "player FAY 450", "GN par 150 5 FAY",
		"FAY buys 2 GN from GN", "next SR", "EVE short 1 GN", "CAT buys 1 GN @144")
	before := svc.GetState().Companies["GN"].Cash
	if res := svc.Execute(mustParse(t, "GN dividends 33")); !res.Success {
		t.Fatal(res.Message)
	}
	if got := svc.GetState().Companies["GN"].Cash - before; got != -12 {
		t.Errorf("GN's cash changed by %d, want -12", got)
	}
}
