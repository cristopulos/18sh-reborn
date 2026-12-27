package application_test

// Properties of the random games about operating turns, the private draft and
// the 1846 corporations, worked out from the rulebooks.

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"18sh-backend/internal/domain/game"
)

// checkTurns checks what a command does to the turns: a company that ends its
// turn without a payout moves left, a changed price changes who goes next, and
// the 1846 draft leaves the Priority Deal alone.
func checkTurns(cmd *game.Command, before, after *tableView) []problem {
	var out []problem
	add := func(key, format string, a ...any) {
		out = append(out, problem{key: key, text: fmt.Sprintf(format, a...)})
	}
	company := args(cmd.Params).str("company")
	was, now := before.companies[company], after.companies[company]
	grid := after.variant == "1830" || after.variant == "1889 Shikkoku"

	switch cmd.Type {
	case game.CmdCompanyDone:
		// 1830 4.5, 1846 6.75, 1889 8.6.2.
		if !grid && after.variant != "1846" || before.round != game.RoundOR || !was.Floated {
			break
		}
		want := was.Value
		if !before.decided[company] {
			want = leftOf(before, was.MarketPos)
		}
		if now.Value != want { // 0: the company has closed and is gone
			add("turn: done without a payout", "%s ended its turn at %d, was %d, want %d (decided: %v)", company, now.Value, was.Value, want, before.decided[company])
		}
	case game.CmdPayRevenue, game.CmdPayDividends:
		if _, there := after.companies[company]; there && !closedNow(before, after)[company] && (!now.Operated || now.LastRevenue != args(cmd.Params).num("amount")) {
			add("turn: not operated", "%s took its revenue decision (%d): operated %v, last revenue %d", company, args(cmd.Params).num("amount"), now.Operated, now.LastRevenue)
		}
	case game.CmdBuyPrivate:
		// 1846 2.1, 4.1A: the draft happens before the first stock round.
		if after.variant == "1846" && (after.priority != before.priority || after.nextInTurn != cmp.Or(before.nextInTurn, before.priority)) {
			add("turn: moved by the draft", "next %q, priority deal %q, were %q and %q", after.nextInTurn, after.priority, before.nextInTurn, before.priority)
		}
	}

	if after.round != game.RoundOR || after.active == "" {
		return out
	}
	switch after.variant {
	case "1830", "1846", "1849", "1889 Shikkoku":
		// 1830 6.0, 1846 6.88, 1849 10: those still to go, by current price.
		at := slices.Index(after.queue, after.active)
		waiting := after.queue[at+1:]
		for _, name := range after.queue[:max(at, 0)] {
			if !after.companies[name].Done {
				add("order: waiting before the active company", "%s has not operated but is before %s in %v", name, after.active, after.queue)
			}
		}
		reverse := after.variant == "1846" && after.roundNumber == 1 && after.or == 1
		for i := 1; i < len(waiting); i++ {
			first, second := after.companies[waiting[i-1]].Value, after.companies[waiting[i]].Value
			if reverse {
				first, second = second, first
			}
			if first < second {
				add("order: not by price", "%v goes on with %s (%d) before %s (%d)", after.queue,
					waiting[i-1], after.companies[waiting[i-1]].Value, waiting[i], after.companies[waiting[i]].Value)
			}
		}
	case "18USA":
		// The order stays as it was when the round started.
		if before.now() == after.now() {
			left := slices.DeleteFunc(slices.Clone(before.queue), func(name string) bool { return !slices.Contains(after.queue, name) })
			if !slices.Equal(left, after.queue) {
				add("order: changed", "the order went from %v to %v", before.queue, after.queue)
			}
		}
	}
	return out
}

// checkMoments checks that a command comes at a moment the rules allow, and how
// a company starts.
func checkMoments(cmd *game.Command, before, after *tableView) []problem {
	var out []problem
	bad := func(key, format string, a ...any) {
		out = append(out, problem{key: key, text: fmt.Sprintf(format, a...)})
	}
	a := args(cmd.Params)
	company := a.str("company")
	was := before.companies[company]
	grid := before.variant == "1830" || before.variant == "1889 Shikkoku"
	free := a.price(1) == 0
	switch cmd.Type {
	case game.CmdPayRevenue, game.CmdPayDividends, game.CmdHudson:
		// A company runs its trains once in its turn and pays out or not.
		if before.round == game.RoundOR && before.ran[company] {
			bad("turn: second revenue decision", "%s decided on its revenue again in %s", company, before.now())
		}
	case game.CmdBuyShares:
		// 1830 5.2, 1846 5.34, 1889 7.2.1: the president's certificate is first.
		// 1830 5.1: a share of the Camden & Amboy or the Mohawk & Hudson may be
		// out earlier; it costs nothing.
		if (grid && !free || before.variant == "1846") && !was.Floated && was.President == "" &&
			moved(before, after, company)[company] < 0 && a.num("count") < 2 {
			bad("start: no president's certificate", "%s bought %d of %s, which nobody runs", a.str("buyer"), a.num("count"), company)
		}
		if free && (before.nextInTurn != after.nextInTurn || before.priority != after.priority) {
			bad("turn: moved by a free share", "next %q, priority deal %q, were %q and %q", after.nextInTurn, after.priority, before.nextInTurn, before.priority)
		}
	case game.CmdSellShares:
		if grid && was.President == "" && !was.Floated && before.held[company][company] >= 2 { // 1830 5.1
			bad("sale: no president yet", "%s sold %s, which nobody has started", a.str("seller"), company)
		}
	case game.CmdSetPar:
		// 1862 6.5.4: money, station markers and a permit, but no train.
		if before.variant == "1862" && !after.companies[company].Trainless {
			bad("start: train", "%s starts with a train", company)
		}
		// 1830 5.2, 1889 7.2.1: who opens a company has its certificate.
		if president := a.str("president"); grid && president != "" && after.companies[company].President != president {
			bad("start: president", "%s opened %s and %q runs it", president, company, after.companies[company].President)
		}
	case game.CmdMerge:
		// 1862 5.1.1, 5.1.2, 7.5, 7.14: at the start or the end of an operating
		// turn. 18USA 14: in the M&A round.
		if want := map[string]game.RoundType{"1862": game.RoundOR, "18USA": game.RoundMA}[before.variant]; before.round != want {
			bad("merger: wrong round", "a merger in %s", before.now())
		}
	}
	return out
}

// leftOf is the price one cell to the left of a token, or below it at the left
// edge of a two-dimensional board.
func leftOf(v *tableView, pos int) int {
	if len(v.layout.Rows) == 1 {
		return v.layout.Rows[0][max(0, pos-1)].Value
	}
	row, col := pos/100, pos%100
	if col > 0 && v.layout.Rows[row][col-1].Value > 0 {
		return v.layout.Rows[row][col-1].Value
	}
	if row+1 < len(v.layout.Rows) && col < len(v.layout.Rows[row+1]) && v.layout.Rows[row+1][col].Value > 0 {
		return v.layout.Rows[row+1][col].Value
	}
	return v.layout.Rows[row][col].Value
}

// limits1846 is the table of 1846 5.4: players, then corporations in the game.
var limits1846 = map[int]map[int]int{
	2: {5: 19, 4: 16},
	3: {5: 14, 4: 11},
	4: {6: 12, 5: 10, 4: 8},
	5: {7: 11, 6: 10, 5: 8, 4: 6},
}

// checkCompanies1846: a printed corporation that closed or was removed at setup
// never comes back (2.3, 8.1), and only closing one lowers the limit (5.4).
func checkCompanies1846(v *tableView) []problem {
	if v.variant != "1846" {
		return nil
	}
	var out []problem
	closed := 0
	for _, name := range append(slices.Clone(v.gone), v.removed...) {
		if name == "MS" || name == "BIG4" {
			continue
		}
		if _, back := v.companies[name]; back {
			out = append(out, problem{key: "1846: company is back", text: name + " left the game and is in it again"})
		}
	}
	for _, corp := range []string{"GT", "PRR", "B&O", "ERIE", "IC", "C&O", "NYC"} {
		if slices.Contains(v.gone, corp) {
			closed++
		}
	}
	if table := limits1846[v.seats]; table != nil {
		left := max(4, map[int]int{2: 5, 3: 5, 4: 6, 5: 7}[v.seats]-closed)
		if v.certLimit != table[left] {
			out = append(out, problem{key: "1846: certificate limit", text: fmt.Sprintf("%d players, %d corporations closed: the limit is %d, want %d", v.seats, closed, v.certLimit, table[left])})
		}
	}
	return out
}

// checkAnswer checks two lines a result must carry: the reminder of a player
// who is over the certificate limit and has to sell first (1830 4.3, 1846 5.43,
// 1849 9.1, 1862 6.5.2, 1889 7.3), and the names of the companies whose turn
// the table skipped.
func checkAnswer(cmd *game.Command, res *game.Result, before, after *tableView) []problem {
	var out []problem
	line := func(part string) string {
		for _, effect := range res.Effects {
			if strings.Contains(effect, part) {
				return effect
			}
		}
		return ""
	}
	who := args(cmd.Params).str(map[game.CommandType]string{game.CmdPass: "player", game.CmdBuyShares: "buyer"}[cmd.Type])
	if _, player := before.players[who]; player && before.round == game.RoundSR && before.certLimit > 0 {
		n := countCertificates(before, who)
		over := n > before.certLimit && before.variant != "18USA" && !before.lner
		if got := line(" certificates, the limit is "); over != (got != "") {
			out = append(out, problem{key: "answer: sell first", text: fmt.Sprintf("%s holds %d certificates, the limit is %d, and is told %q", who, n, before.certLimit, got)})
		}
	}
	if cmd.Type == game.CmdNextRound && !after.gameOver {
		var skipped []string
		for _, name := range before.queue {
			c, there := before.companies[name]
			decided := before.decided[name]
			if before.variant == "1849" || before.variant == "1860" || before.variant == "1862" { // other commands take the decision too
				decided = before.decidedIn[name] == strings.Replace(before.now(), " ", "", 1)
			}
			if there && before.round == game.RoundOR && before.variant != "18USA" && !c.Done && !decided {
				skipped = append(skipped, name)
			}
		}
		want := ""
		if len(skipped) > 0 {
			want = "Not done, price unchanged: " + strings.Join(skipped, ", ")
		}
		if got := line("Not done"); got != want {
			out = append(out, problem{key: "answer: not done", text: fmt.Sprintf("told %q, want %q", got, want)})
		}
	}
	return out
}

// checkOldSave loads the game as a version without the marks of the revenue
// decisions saved it: they are found again.
func checkOldSave(st *game.State, data []byte) []problem {
	if st.Round != game.RoundOR || st.GameVariant == "1860" { // 1860 has had the marks from the start
		return nil
	}
	old := &game.State{}
	if err := json.Unmarshal(data, old); err != nil {
		return []problem{{key: "old save", text: err.Error()}}
	}
	maps.DeleteFunc(old.SaleBundles, func(key, _ string) bool { return strings.HasPrefix(key, "revdecision|") })
	old.Migrate()
	now := fmt.Sprintf("%s%d.%d", st.Round, st.RoundNumber, st.ORNumber)
	for name, c := range st.Companies {
		key := "revdecision|" + name
		if was, is := st.SaleBundles[key] == now, old.SaleBundles[key] == now; !c.Done && was != is {
			return []problem{{key: "old save: revenue decision", text: fmt.Sprintf("%s: decided %v, after loading an old save %v", name, was, is)}}
		}
	}
	return nil
}
