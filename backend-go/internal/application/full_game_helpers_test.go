package application_test

// Shared helper for the full-game tests (full_game_<variant>_test.go).
//
// Those tests replay complete games through the text commands. Every expected
// number is worked out by hand from the rulebook of the game in question and
// the working is quoted next to the step; nothing is copied from the program.
//
// The helper does four things:
//   - play:   runs one command and checks that money and shares are conserved;
//   - refuse: runs an illegal command and checks that nothing changed;
//   - check:  compares the whole table (cash, prices, holdings, presidents,
//             certificates, operating order, priority deal) with a hand-worked one;
//   - finish: undoes the whole game command by command, back to the empty table.

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
)

// step is one command of a scripted game.
type step struct {
	cmd string // what is typed into the tracker
	// bank is the money this command moves INTO the bank (negative: out of the
	// bank), worked out by hand. Zero means the money only changes hands between
	// players and companies, or that no money moves.
	bank int
	why  string // rule section and arithmetic
}

// corp is the expected state of one company.
type corp struct {
	cash, price int
	pres        string
	// shares lists every holder, "AMY 3, POOL 2, GT 5": players, the open market
	// (POOL) and the company's own unsold stock (its own name). A holder that is
	// not listed must hold nothing.
	shares string
	loans  int    // 18USA loans, 1849 bond
	status string // 18USA: "RED" or "LIQUIDATED"
}

// table is the expected state of the whole game at the end of a round.
type table struct {
	round    string // "SR 1", "OR 1.2", "MA 1"
	bank     int    // money left in the bank
	cash     map[string]int
	corps    map[string]corp
	certs    map[string]int // certificates that count towards the limit
	limit    int
	order    string // operating order; checked only in an operating round
	priority string
	shorts   string // 18USA open short positions, "ANN PRR 2"
	rate     int    // 18USA interest per loan, checked only in an operating round
}

// fullGame drives one scripted game.
type fullGame struct {
	t     *testing.T
	repo  *persistence.Repository
	svc   *application.GameService
	twin  *application.GameService // copy loaded from disk; plays along after saveAndLoad
	size  int                      // the printed bank: all the money of the game
	bank  int                      // hand-kept bank: size plus every stated step.bank
	snaps []string                 // state after every successful command, snaps[0] = empty table
	last  string                   // the last successful command
}

// newFullGame starts a game. bankSize is the printed bank of the variant; it is
// the total amount of money, which no command may change.
func newFullGame(t *testing.T, variant string, bankSize int) *fullGame {
	t.Helper()
	repo := persistence.NewRepository(t.TempDir())
	g := &fullGame{t: t, repo: repo, size: bankSize, bank: bankSize,
		svc: application.NewGameService("full-game", variant, repo)}
	g.snaps = append(g.snaps, snapshot(t, g.svc))
	return g
}

// snapshot renders the state without its log, whose entries carry the time.
func snapshot(t *testing.T, svc *application.GameService) string {
	t.Helper()
	data, err := json.Marshal(svc.GetState())
	if err != nil {
		t.Fatalf("cannot render the state: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("cannot read the state back: %v", err)
	}
	delete(fields, "log")
	if svc.GetState().GameVariant == "1862" {
		// A refinancing lists the new shareholders in random order
		// (TestKnownIssue_1862RefinanceShareOrder); compare them sorted.
		shares := append([]*entity.Share(nil), svc.GetState().Shares...)
		sort.Slice(shares, func(i, j int) bool {
			if shares[i].Company != shares[j].Company {
				return shares[i].Company < shares[j].Company
			}
			return shares[i].Owner < shares[j].Owner
		})
		if fields["shares"], err = json.Marshal(shares); err != nil {
			t.Fatalf("cannot render the shares: %v", err)
		}
	}
	data, err = json.Marshal(fields)
	if err != nil {
		t.Fatalf("cannot render the state: %v", err)
	}
	return string(data)
}

// run types one command into a service.
func (g *fullGame) run(svc *application.GameService, cmd string) *game.Result {
	g.t.Helper()
	parsed, err := game.ParseCommand(cmd)
	if err != nil || parsed == nil || parsed.Type == game.CmdInvalid {
		g.t.Fatalf("%q is not a command of the tracker", cmd)
	}
	return svc.Execute(parsed)
}

// play runs the steps in order, checking conservation after every command.
func (g *fullGame) play(steps ...step) {
	g.t.Helper()
	for _, s := range steps {
		if res := g.run(g.svc, s.cmd); !res.Success {
			g.t.Fatalf("step %d %q was refused: %s (%s)", len(g.snaps), s.cmd, res.Message, s.why)
		}
		if g.twin != nil {
			if res := g.run(g.twin, s.cmd); !res.Success {
				g.t.Fatalf("%q was refused after loading the saved game: %s", s.cmd, res.Message)
			}
		}
		g.bank += s.bank
		g.conserved(fmt.Sprintf("step %d %q (%s)", len(g.snaps), s.cmd, s.why))
		g.snaps = append(g.snaps, snapshot(g.t, g.svc))
		g.last = s.cmd
	}
}

// undoRedo undoes the last command and types it again: the first must give back
// the state before it, the second the state after it.
func (g *fullGame) undoRedo() {
	g.t.Helper()
	after := len(g.snaps) - 1
	for i, cmd := range []string{"undo", g.last} {
		if res := g.run(g.svc, cmd); !res.Success {
			g.t.Fatalf("%q was refused while undoing and repeating %q: %s", cmd, g.last, res.Message)
		}
		if got, want := snapshot(g.t, g.svc), g.snaps[after-1+i]; got != want {
			g.t.Errorf("%q while undoing and repeating %q gave another state\n got %s\nwant %s", cmd, g.last, got, want)
		}
	}
}

// conserved checks that no command creates or destroys money or shares: the
// bank left by the hand-kept account must be the bank the tracker shows, and
// the shares of every company must add up to its size (plus open shorts).
// Money held in escrow for a company that has not floated is still in the bank.
func (g *fullGame) conserved(where string) {
	g.t.Helper()
	st := g.svc.GetState()
	outside := 0
	for _, p := range st.Players {
		outside += p.Cash
	}
	for _, c := range st.Companies {
		outside += c.Cash
	}
	if got := g.size - outside; got != g.bank {
		g.t.Errorf("%s: the bank holds %d, want %d", where, got, g.bank)
		g.bank = got // report each mistake once
	}
	held := map[string]int{}
	for _, s := range st.Shares {
		held[s.Company] += s.Count
	}
	shorted := map[string]int{}
	for _, s := range st.Shorts {
		shorted[s.Company] += s.Count
	}
	for name, c := range st.Companies {
		want := c.ShareSize + shorted[name]
		if c.Status == "LIQUIDATED" {
			want = 0 // out of the game, all its shares are returned
		}
		if returned1862(st, c) {
			want = 0
		}
		if held[name] != want {
			g.t.Errorf("%s: %s has %d shares in play, want %d", where, name, held[name], want)
		}
	}
}

// returned1862 reports whether an 1862 corporation went back to the IPO after a
// merger or a bankruptcy. The tracker keeps its name; it must be empty.
func returned1862(st *game.State, c *entity.Company) bool {
	return st.GameVariant == "1862" && c.Par == 0 && c.Cash == 0 && c.President == "" && !c.Floated
}

// refuse runs a command the rules forbid: it must be refused and change nothing.
func (g *fullGame) refuse(cmd, why string) {
	g.t.Helper()
	before := snapshot(g.t, g.svc)
	if res := g.run(g.svc, cmd); res.Success {
		g.t.Fatalf("%q was accepted: %s; the rules forbid it: %s", cmd, res.Message, why)
	}
	if snapshot(g.t, g.svc) != before {
		g.t.Errorf("%q was refused but changed the game", cmd)
	}
}

// check compares the whole table with a hand-worked one.
func (g *fullGame) check(want table) {
	g.t.Helper()
	st := g.svc.GetState()
	same := func(what string, got, want interface{}) {
		g.t.Helper()
		if !reflect.DeepEqual(got, want) {
			g.t.Errorf("%s: %s is %v, want %v", roundName(st), what, got, want)
		}
	}

	round := fmt.Sprintf("%s %d", st.Round, st.RoundNumber)
	if st.Round == game.RoundOR {
		round = fmt.Sprintf("OR %d.%d", st.RoundNumber, st.ORNumber)
		same("operating order", strings.Join(st.ORQueue, " "), want.order)
		if want.rate != 0 {
			same("interest rate", st.ORInterestRate, want.rate)
		}
	}
	same("round", round, want.round)
	same("priority deal", st.PriorityDeal, want.priority)
	same("certificate limit", st.CertLimit, want.limit)
	same("bank", st.GetBankRemaining(), want.bank)

	cash := map[string]int{}
	for name, p := range st.Players {
		cash[name] = p.Cash
	}
	same("player cash", cash, want.cash)
	g.certs(want.certs)

	for name, c := range st.Companies {
		if _, ok := want.corps[name]; !ok && !returned1862(st, c) {
			g.t.Errorf("%s: company %s should not be in the game", roundName(st), name)
		}
	}
	for name, w := range want.corps {
		c := st.Companies[name]
		if c == nil {
			g.t.Errorf("%s: company %s is missing", roundName(st), name)
			continue
		}
		same(name+"'s treasury", c.Cash, w.cash)
		same(name+"'s share price", c.Value, w.price)
		same(name+"'s president", c.President, w.pres)
		same(name+"'s shareholders", g.holders(name), parseHolders(g.t, w.shares))
		same(name+"'s loans", c.Loans, w.loans)
		same(name+"'s status", string(c.Status), w.status)
	}

	var shorts []string
	for _, s := range st.Shorts {
		shorts = append(shorts, fmt.Sprintf("%s %s %d", s.Owner, s.Company, s.Count))
	}
	sort.Strings(shorts)
	same("short positions", strings.Join(shorts, ", "), want.shorts)
}

// certs checks how many certificates count towards the limit.
func (g *fullGame) certs(want map[string]int) {
	g.t.Helper()
	for name, n := range want {
		if got := g.svc.GetState().GetCertCount(name); got != n {
			g.t.Errorf("%s has %d certificates that count, want %d", name, got, n)
		}
	}
}

// roundName names the current round in failure messages.
func roundName(st *game.State) string {
	return fmt.Sprintf("table in %s %d.%d", st.Round, st.RoundNumber, st.ORNumber)
}

func (g *fullGame) holders(company string) map[string]int {
	held := map[string]int{}
	for _, s := range g.svc.GetState().Shares {
		if s.Company == company && s.Count != 0 {
			held[s.Owner] += s.Count
		}
	}
	return held
}

// parseHolders reads "AMY 3, POOL 2" into a map.
func parseHolders(t *testing.T, list string) map[string]int {
	t.Helper()
	held := map[string]int{}
	for _, item := range strings.Split(list, ",") {
		if strings.TrimSpace(item) == "" {
			continue
		}
		fields := strings.Fields(item)
		n, err := strconv.Atoi(fields[len(fields)-1])
		if err != nil || len(fields) != 2 {
			t.Fatalf("bad shareholder %q in the test", item)
		}
		held[fields[0]] = n
	}
	return held
}

// worth checks each player's cash plus shares at market price.
func (g *fullGame) worth(want map[string]int) {
	g.t.Helper()
	st := g.svc.GetState()
	for name, w := range want {
		total := st.Players[name].Cash
		for _, s := range st.Shares {
			if s.Owner == name {
				total += s.Count * st.Companies[s.Company].Value
			}
		}
		if total != w {
			g.t.Errorf("%s: %s's cash and shares are worth %d, want %d", roundName(st), name, total, w)
		}
	}
}

// saveAndLoad saves the game, loads it into a second service and lets that copy
// play every later command too. finish compares the two games.
func (g *fullGame) saveAndLoad() {
	g.t.Helper()
	if err := g.repo.Save(g.svc.GetState()); err != nil {
		g.t.Fatalf("cannot save the game: %v", err)
	}
	twin, err := application.LoadGame("full-game", g.repo)
	if err != nil {
		g.t.Fatalf("cannot load the saved game: %v", err)
	}
	// The loaded copy autosaves; give it its own directory.
	other := persistence.NewRepository(g.t.TempDir())
	if err := other.Save(twin.GetState()); err != nil {
		g.t.Fatalf("cannot save the loaded game: %v", err)
	}
	if twin, err = application.LoadGame("full-game", other); err != nil {
		g.t.Fatalf("cannot load the game again: %v", err)
	}
	g.twin = twin
	if got, want := snapshot(g.t, twin), snapshot(g.t, g.svc); got != want {
		g.t.Errorf("the loaded game differs from the saved one\n got %s\nwant %s", got, want)
	}
}

// scores ends the game and checks the final scores.
func (g *fullGame) scores(want map[string]int) {
	g.t.Helper()
	g.play(step{"end_game", 0, "final scoring"})
	st := g.svc.GetState()
	if !st.GameOver {
		g.t.Errorf("the game should be over")
	}
	if !reflect.DeepEqual(st.FinalScores, want) {
		g.t.Errorf("final scores are %v, want %v", st.FinalScores, want)
	}
}

// undoDepth is how many commands the tracker can undo (its history holds 200
// states, one of them the current one).
const undoDepth = 199

// finish compares the game with its loaded copy, then undoes every command and
// checks that each undo restores exactly the state before that command. Of a
// longer game it undoes the last undoDepth commands.
func (g *fullGame) finish() {
	g.t.Helper()
	if g.twin != nil {
		if got, want := snapshot(g.t, g.twin), snapshot(g.t, g.svc); got != want {
			g.t.Errorf("the game continued from the save file ended differently\n got %s\nwant %s", got, want)
		}
	}
	first := max(0, len(g.snaps)-1-undoDepth)
	for i := len(g.snaps) - 2; i >= first; i-- {
		if res := g.run(g.svc, "undo"); !res.Success {
			g.t.Fatalf("undo back to step %d was refused: %s", i, res.Message)
		}
		if got := snapshot(g.t, g.svc); got != g.snaps[i] {
			g.t.Fatalf("undo back to step %d gave another state\n got %s\nwant %s", i, got, g.snaps[i])
		}
	}
	g.t.Logf("%d commands played, %d undone", len(g.snaps)-1, len(g.snaps)-1-first)
	if first > 0 {
		return
	}
	st := g.svc.GetState()
	if len(st.Players) != 0 || len(st.Companies) != 0 || len(st.Shares) != 0 {
		g.t.Errorf("after undoing everything the table should be empty")
	}
}
