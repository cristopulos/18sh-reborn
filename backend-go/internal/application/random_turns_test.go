package application_test

// Properties of the random games about operating turns, the private draft and
// the 1846 corporations, worked out from the rulebooks.

import (
	"cmp"
	"fmt"
	"slices"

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
