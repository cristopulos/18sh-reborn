package application_test

// Random games: long games made of random commands, typed the way a player
// types them, in 1830, 1846, 1849, 1860, 1862, 1889 Shikkoku and 18USA. After every
// command the test checks that
//
//   - shares add up, and every holder is a player, a company, the open market
//     or (1862) the redeemed pile;
//   - money moves only as the command says, and nobody spends what they do not
//     have (random_checks_test.go says how each amount is worked out);
//   - a refused command changes nothing at all;
//   - undo gives back exactly the table before the command, and typing the
//     command again gives exactly the table after it;
//   - a game saved and loaded is the same game and goes on in the same way;
//   - nothing crashes; presidents hold their certificate and nobody holds more
//     than they do; bankrupt players buy nothing; prices are printed on the
//     board; the operating order has no closed or repeated company;
//     certificates and final scores are right.
//
// It cannot tell when a command is refused that should have been accepted.
//
// A failure prints the variant, the seed and the shortest command list that
// still shows it. Bugs that are already known are listed in
// random_regressions_test.go, each with a skipped test of its own (the list is
// currently empty).
//
// The normal run plays a few fixed games. For a long run set any of:
//
//	RANDOM_GAMES=2000      games per variant
//	RANDOM_SEED=5000       seed of the first game (the next ones count up)
//	RANDOM_LENGTH=400      commands per game
//	RANDOM_VARIANTS=1846,18USA
//	RANDOM_KEEP_GOING=1    report every kind of failure, not just the first
//
//	RANDOM_GAMES=2000 RANDOM_SEED=1 go test ./internal/application \
//	    -run TestRandomGames -v -timeout 0
//
// With -v the test also prints how often each command was accepted.

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
)

// The games of the normal run.
const (
	randomGames  = 8
	randomLength = 160
	randomSeed   = 1
)

// loadEvery is how often a game is saved and loaded; the loaded copy then
// plays the next loadedTurns commands next to the original.
const (
	loadEvery   = 40
	loadedTurns = 4
)

func TestRandomGames(t *testing.T) {
	number := func(name string, fallback int) int {
		text := os.Getenv(name)
		if text == "" {
			return fallback
		}
		n, err := strconv.Atoi(text)
		if err != nil {
			t.Fatalf("%s=%q is not a number", name, text)
		}
		return n
	}
	games, length := number("RANDOM_GAMES", randomGames), number("RANDOM_LENGTH", randomLength)
	first := number("RANDOM_SEED", randomSeed)
	keepGoing := os.Getenv("RANDOM_KEEP_GOING") != ""
	only := os.Getenv("RANDOM_VARIANTS")

	for i := range randomVariants {
		v := &randomVariants[i]
		if only != "" && !containsWord(only, v.name) {
			continue
		}
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			stats := newRandomStats()
			reported := map[string]int{}
			for n := 0; n < games; n++ {
				seed := int64(first + n)
				cmds, bad := playRandomGame(v, seed, length, stats)
				if bad == nil {
					continue
				}
				reported[bad.key]++
				if reported[bad.key] > 1 {
					continue
				}
				short := shorten(v.name, cmds, bad.key)
				again := replay(v.name, short)
				if again == nil {
					again = bad
				}
				t.Errorf("%s, seed %d, command %d: [%s] %s\nshortest list (%d commands):\n  %s\nafter it: %s",
					v.name, seed, len(cmds), bad.key, bad.text, len(short), strings.Join(short, "\n  "), again.text)
				if !keepGoing {
					break
				}
			}
			for _, key := range sortedKeys(reported) {
				t.Logf("%s: [%s] in %d games", v.name, key, reported[key])
			}
			stats.report(t, v.name, games)
		})
	}
}

func containsWord(list, word string) bool {
	for _, item := range strings.Split(list, ",") {
		if strings.EqualFold(strings.TrimSpace(item), word) {
			return true
		}
	}
	return false
}

// playRandomGame plays one game and returns the commands typed and the first
// broken property, or nil.
func playRandomGame(v *randomVariant, seed int64, length int, stats *randomStats) ([]string, *problem) {
	g := newGenerator(v, seed)
	run := newRandomRun(v.name, false)
	var cmds []string
	for len(cmds) < length && !run.stuck {
		cmd, spoiled := g.next(run.svc.GetState())
		cmds = append(cmds, cmd)
		bad := run.play(cmd)
		stats.count(run, cmd, spoiled)
		if bad != nil {
			return cmds, bad
		}
	}
	return cmds, nil
}

// replay plays a command list and returns the first broken property. It saves
// and loads the game after every command, so a short list shows save bugs too.
func replay(variant string, cmds []string) *problem {
	run := newRandomRun(variant, true)
	for _, cmd := range cmds {
		if bad := run.play(cmd); bad != nil {
			return bad
		}
		if run.stuck {
			return nil
		}
	}
	return nil
}

// shorten removes commands from a failing list, first in big blocks and then
// one by one, as long as the same kind of failure still turns up.
func shorten(variant string, cmds []string, key string) []string {
	fails := func(list []string) bool {
		bad := replay(variant, list)
		return bad != nil && bad.key == key
	}
	if !fails(cmds) {
		return cmds // only seen on the way there; the full list stays
	}
	for block := len(cmds) / 2; block > 0; {
		removed := false
		for at := 0; at+block <= len(cmds); {
			shorter := append(append([]string{}, cmds[:at]...), cmds[at+block:]...)
			if fails(shorter) {
				cmds, removed = shorter, true
			} else {
				at += block
			}
		}
		if !removed || block > 1 {
			if block == 1 {
				break
			}
			block /= 2
		}
	}
	return cmds
}

// ---------------------------------------------------------------------------
// One game under test
// ---------------------------------------------------------------------------

// memoryStore keeps the saved game in memory, as the JSON a save file holds.
type memoryStore struct{ data []byte }

func (m *memoryStore) Save(*game.State) error { return nil }
func (m *memoryStore) Load(string) (*game.State, error) {
	st := &game.State{}
	if err := json.Unmarshal(m.data, st); err != nil {
		return nil, err
	}
	st.Migrate() // the real store does the same on loading
	return st, nil
}
func (m *memoryStore) Delete(string) error          { return nil }
func (m *memoryStore) ListGames() ([]string, error) { return nil, nil }

type randomRun struct {
	variant   string
	svc       *application.GameService
	view      *tableView
	table     string            // the table now
	bonds     map[string]string // 1849: company -> operating round in which it issued its bond
	past      []string          // the tables undo can go back to, newest last
	played    int
	everyLoad bool

	loaded *application.GameService // copy from a save file
	left   int                      // commands the copy still plays along

	last     outcome
	lastText string // the last command that changed the table; "" after an undo
	stuck    bool   // a known bug left a table that no undo repairs
}

// outcome is what became of the last command.
type outcome struct {
	kind     game.CommandType
	accepted bool
	changed  bool
	known    string // name of the known issue it ran into
}

func newRandomRun(variant string, everyLoad bool) *randomRun {
	r := &randomRun{variant: variant, everyLoad: everyLoad,
		svc: application.NewGameService("random", variant, &memoryStore{})}
	r.view = r.look()
	r.table = tableJSON(r.svc.GetState())
	return r
}

// look copies the table and adds what the state itself does not tell.
func (r *randomRun) look() *tableView {
	v := viewOf(r.svc.GetState())
	v.bonds = r.bonds
	return v
}

// tableJSON is the whole saved state except for two things: the board and
// rules summary, which never change within a variant (they are compared when
// the game is loaded), and the time in the log, which is the wall clock.
func tableJSON(st *game.State) string {
	flat := *st
	flat.MarketLayout, flat.RulesProfile, flat.Log = nil, nil, nil
	data, err := json.Marshal(&flat)
	if err != nil {
		panic(err)
	}
	var b strings.Builder
	b.Write(data)
	fmt.Fprintf(&b, " log:%d", len(st.Log))
	if n := len(st.Log); n > 0 {
		last := st.Log[n-1]
		fmt.Fprintf(&b, " %s %s %d.%d %s %q", last.Command, last.Round, last.RoundNumber, last.ORNumber, last.Actor, last.Summary)
	}
	return b.String()
}

// inOrder sorts the share and short records of a table. Which record comes
// first means nothing in the game, and a command that hands out several at once
// may write them in any order. Undo and refusals are compared without sorting.
func inOrder(table string) string {
	at := strings.LastIndex(table, " log:")
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal([]byte(table[:at]), &fields); err != nil {
		panic(err)
	}
	for _, name := range []string{"shares", "shorts"} {
		var records []json.RawMessage
		if json.Unmarshal(fields[name], &records) == nil {
			sort.Slice(records, func(i, j int) bool { return string(records[i]) < string(records[j]) })
			fields[name], _ = json.Marshal(records)
		}
	}
	data, err := json.Marshal(fields)
	if err != nil {
		panic(err)
	}
	return string(data) + table[at:]
}

// execute types a command into a service. Commands change their parameters
// while they run, so each call parses the text again.
func execute(svc *application.GameService, text string) (res *game.Result, crash string) {
	cmd, refusal := svc.Parse(text)
	if refusal != nil {
		return refusal, ""
	}
	if cmd == nil || cmd.Type == game.CmdInvalid {
		return game.NewResult(false, "not a command", false), ""
	}
	defer func() {
		if r := recover(); r != nil {
			crash = fmt.Sprintf("%v\n%s", r, debug.Stack())
		}
	}()
	return svc.Execute(cmd), ""
}

// play types one command and checks everything. When it runs into known issues
// only, the game goes on from the table before the command.
func (r *randomRun) play(text string) *problem {
	before, past, table, last := r.view, append([]string{}, r.past...), r.table, r.lastText
	cmd, _ := r.svc.Parse(text)
	found := r.step(text)
	r.last.known = ""
	if r.last.changed {
		r.lastText = text
		if r.last.kind == game.CmdUndo {
			r.lastText = ""
		}
	}
	if len(found) == 0 {
		return nil
	}
	onlyLoading := true
	for i := range found {
		issue := knownIssueFor(r.variant, cmd, found[i], before, r.view)
		if issue == "" {
			return &found[i]
		}
		r.last.known = issue
		onlyLoading = onlyLoading && strings.HasPrefix(found[i].key, "loaded game")
	}
	r.loaded = nil
	if onlyLoading {
		return nil // the game itself is fine
	}
	if !r.last.changed && tableJSON(r.svc.GetState()) == table {
		return nil // nothing to repair
	}
	// Undo goes back to the table before the command. A refused command leaves
	// nothing to undo: there the command before it is taken back and repeated.
	repeat := ""
	if !r.last.changed {
		repeat = last
	}
	if r.last.kind != game.CmdUndo && (r.last.changed || repeat != "") {
		execute(r.svc, "undo")
		if repeat != "" {
			execute(r.svc, repeat)
		}
		r.view, r.table = r.look(), tableJSON(r.svc.GetState())
		r.past, r.lastText = past, repeat
		if inOrder(r.table) == inOrder(table) {
			return nil
		}
	}
	r.stuck = true
	return nil
}

func (r *randomRun) step(text string) []problem {
	r.played++
	cmd, _ := r.svc.Parse(text)
	r.last = outcome{kind: game.CmdInvalid}
	if cmd != nil {
		r.last.kind = cmd.Type
	}
	before, tableBefore := r.view, r.table
	if misread := r.checkStrictReading(text); len(misread) > 0 {
		return misread
	}
	misread := r.checkSlips(text)

	res, crash := execute(r.svc, text)
	if crash != "" {
		return []problem{{key: "crash: " + string(r.last.kind), text: crash}}
	}
	st := r.svc.GetState()
	tableAfter := tableJSON(st)

	if !res.Success || !res.StateChanged {
		if tableAfter != tableBefore {
			return []problem{{key: "refused but changed: " + string(r.last.kind), text: fmt.Sprintf("%q answered %q but changed the game: %s", text, res.Message, firstDifference(tableBefore, tableAfter)), fields: differingFields(tableBefore, tableAfter)}}
		}
		r.last.accepted = res.Success
		if strings.Contains(res.Message, "already took its revenue decision") && !before.ran[args(cmd.Params).str("company")] {
			return []problem{{key: "refused: first revenue decision", text: fmt.Sprintf("%q answered %q", text, res.Message)}}
		}
		// 1849 counts the shares itself and refuses a command after which they
		// do not add up. No player can cause that: the command lost some.
		if strings.Contains(res.Message, "shares exist (want") {
			return []problem{{key: "refused: shares do not add up", text: fmt.Sprintf("%q answered %q", text, res.Message)}}
		}
		return r.playLoaded(text, res)
	}
	r.last.accepted, r.last.changed = true, true
	if len(misread) > 0 {
		return misread
	}
	if cmd.Type == game.CmdLoan || cmd.Type == game.CmdRepay {
		// Entries of undone commands do no harm: a bond that is not there costs
		// nothing, and an undone repayment is dropped with the next loan.
		company := args(cmd.Params).str("company")
		bonds := map[string]string{company: before.now(), "repaid by " + company: ""}
		if cmd.Type == game.CmdRepay {
			bonds = map[string]string{"repaid by " + company: before.now()}
		}
		for name, round := range r.bonds {
			if _, again := bonds[name]; !again {
				bonds[name] = round
			}
		}
		r.bonds = bonds
	}
	r.table, r.view = tableAfter, r.look()

	if cmd.Type == game.CmdUndo {
		r.loaded = nil // the copy has no history to go back to
		if len(r.past) == 0 {
			return []problem{{key: "undo: nothing to undo", text: "undo went back beyond the first command"}}
		}
		want := r.past[len(r.past)-1]
		r.past = r.past[:len(r.past)-1]
		if tableAfter != want {
			return []problem{{key: "undo", text: "undo did not give back the earlier table: " + firstDifference(want, tableAfter)}}
		}
		return nil
	}

	// The command as the program understood it: abbreviations written out.
	found := slices.DeleteFunc(checkTable(r.view), func(p problem) bool {
		return p.key == "president: too few shares" && smallPresident(cmd, before, r.view, p.who)
	})
	found = append(found, checkMoney(cmd, before, r.view)...)
	found = append(found, checkClosures(cmd, before, r.view)...)
	found = append(found, checkTurns(cmd, before, r.view)...)
	found = append(found, checkMoments(cmd, before, r.view)...)
	found = append(found, checkRough(cmd, before, r.view)...)
	found = append(found, checkSharesMoved(cmd, before, r.view)...)
	found = append(found, checkLimits(cmd, before, r.view)...)
	found = append(found, checkTrades(cmd, before, r.view)...)
	found = append(found, checkBankrupt(cmd, before, r.view)...)
	found = append(found, checkCompanyTurns(cmd, before, r.view)...)
	found = append(found, checkCompanies1846(r.view)...)
	found = append(found, checkAnswer(cmd, res, before, r.view)...)
	found = append(found, checkScores(r.view)...)
	found = append(found, check1860(cmd, before, r.view)...)
	if len(found) == 0 {
		found = r.undoAndRepeat(cmd, text, tableBefore, tableAfter)
	}
	if !r.last.changed {
		return found // taken back already
	}
	r.past = append(r.past, tableBefore)
	if most := game.MaxUndoHistory - 1; len(r.past) > most {
		r.past = r.past[len(r.past)-most:]
	}
	if len(found) > 0 {
		return found
	}
	return r.playLoaded(text, res)
}

// undoAndRepeat takes the command back and types it again. `corporder random`
// draws a new order each time, so it is taken back and not repeated: a game
// must be the same on every run of the test.
func (r *randomRun) undoAndRepeat(cmd *game.Command, text, before, after string) []problem {
	if _, crash := execute(r.svc, "undo"); crash != "" {
		return []problem{{key: "crash: undo", text: crash}}
	}
	if got := tableJSON(r.svc.GetState()); got != before {
		return []problem{{key: "undo", text: fmt.Sprintf("undo of %q did not give back the table before it: %s", text, firstDifference(before, got))}}
	}
	if cmd.Type == game.CmdCorpOrder && args(cmd.Params).flag("random") {
		r.view, r.table = r.look(), before
		r.loaded, r.last.changed = nil, false
		return nil
	}
	res, crash := execute(r.svc, text)
	if crash != "" {
		return []problem{{key: "crash: " + string(cmd.Type), text: crash}}
	}
	if got := tableJSON(r.svc.GetState()); !res.Success || (got != after && inOrder(got) != inOrder(after)) {
		return []problem{{key: "repeat", text: fmt.Sprintf("%q gave another table after undo (%s): %s", text, res.Message, firstDifference(after, got))}}
	}
	r.view, r.table = r.look(), tableJSON(r.svc.GetState())
	return nil
}

// playLoaded plays the command on the loaded copy, if there is one, and saves
// and loads the game again when it is time.
func (r *randomRun) playLoaded(text string, res *game.Result) []problem {
	if r.loaded != nil && text != "undo" {
		other, crash := execute(r.loaded, text)
		if crash != "" {
			return []problem{{key: "loaded game: crash", text: crash}}
		}
		if other.Success != res.Success || other.Message != res.Message {
			return []problem{{key: "loaded game: other answer", text: fmt.Sprintf("%q answered %q, after loading %q", text, res.Message, other.Message)}}
		}
		if got := tableJSON(r.loaded.GetState()); inOrder(got) != inOrder(r.table) && r.last.kind != game.CmdCorpOrder {
			return []problem{{key: "loaded game: other table", text: fmt.Sprintf("after loading, %q gave another table: %s", text, firstDifference(r.table, got))}}
		}
		if r.left--; r.left <= 0 {
			r.loaded = nil
		}
	}
	if !r.everyLoad && r.played%loadEvery != 0 {
		return nil
	}
	st := r.svc.GetState()
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return []problem{{key: "save", text: err.Error()}}
	}
	loaded, err := application.LoadGame("random", &memoryStore{data: data})
	if err != nil {
		return []problem{{key: "load", text: err.Error()}}
	}
	again, err := json.MarshalIndent(loaded.GetState(), "", "  ")
	if err != nil {
		return []problem{{key: "save", text: err.Error()}}
	}
	if string(again) != string(data) {
		return []problem{{key: "loaded game: other table " + fmt.Sprint(differingFields(string(data), string(again))), text: "the loaded game differs from the saved one: " + firstDifference(string(data), string(again)), fields: differingFields(string(data), string(again))}}
	}
	r.loaded, r.left = loaded, loadedTurns
	return checkOldSave(st, data)
}

// differingFields names the JSON fields in which two tables differ, with "*" for
// the name of a player or company: "companies.*.cash".
func differingFields(a, b string) []string {
	read := func(s string) any {
		if at := strings.LastIndex(s, " log:"); at > 0 {
			s = s[:at]
		}
		var v any
		_ = json.Unmarshal([]byte(s), &v)
		return v
	}
	found := map[string]bool{}
	var walk func(path string, a, b any)
	walk = func(path string, a, b any) {
		if reflect.DeepEqual(a, b) {
			return
		}
		x, okX := a.(map[string]any)
		y, okY := b.(map[string]any)
		if !okX || !okY {
			found[path] = true
			return
		}
		keys := map[string]bool{}
		for k := range x {
			keys[k] = true
		}
		for k := range y {
			keys[k] = true
		}
		for k := range keys {
			name := k
			if path == "players" || path == "companies" {
				name = "*"
			}
			walk(strings.TrimPrefix(path+"."+name, "."), x[k], y[k])
		}
	}
	walk("", read(a), read(b))
	return sortedKeys(found)
}

// firstDifference shows where two tables differ.
func firstDifference(want, got string) string {
	at := 0
	for at < len(want) && at < len(got) && want[at] == got[at] {
		at++
	}
	cut := func(s string) string {
		part := s[max(0, min(at-120, len(s))):min(at+60, len(s))]
		return strings.Join(strings.Fields(part), " ")
	}
	return fmt.Sprintf("want …%s… got …%s…", cut(want), cut(got))
}

// ---------------------------------------------------------------------------
// How often each command was accepted
// ---------------------------------------------------------------------------

type randomStats struct {
	typed, accepted map[string]int
	known           map[string]int
	commands        int
	spoiled         int
	spoiledRefused  int
}

func newRandomStats() *randomStats {
	return &randomStats{typed: map[string]int{}, accepted: map[string]int{}, known: map[string]int{}}
}

func (s *randomStats) count(r *randomRun, cmd string, spoiled bool) {
	s.commands++
	if r.last.known != "" {
		s.known[r.last.known]++
	}
	if spoiled {
		s.spoiled++
		if !r.last.accepted {
			s.spoiledRefused++
		}
		return
	}
	s.typed[string(r.last.kind)]++
	if r.last.accepted {
		s.accepted[string(r.last.kind)]++
	}
}

func (s *randomStats) report(t *testing.T, variant string, games int) {
	t.Helper()
	var lines []string
	typed, accepted := 0, 0
	for _, kind := range sortedKeys(s.typed) {
		typed += s.typed[kind]
		accepted += s.accepted[kind]
		lines = append(lines, fmt.Sprintf("%-20s %7d of %7d  %3d%%", kind, s.accepted[kind], s.typed[kind], 100*s.accepted[kind]/s.typed[kind]))
	}
	sort.Strings(lines)
	t.Logf("%s: %d games, %d commands; accepted %d of %d sensible ones, refused %d of %d spoiled ones\n  %s",
		variant, games, s.commands, accepted, typed, s.spoiledRefused, s.spoiled, strings.Join(lines, "\n  "))
	for _, name := range sortedKeys(s.known) {
		t.Logf("%s: known issue %s met %d times", variant, name, s.known[name])
	}
}
