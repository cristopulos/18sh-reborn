package tui

import (
	"fmt"
	"slices"
	"sort"

	"18sh-backend/internal/domain/game"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const (
	minListHeight    = 10 // the lists' height when they need no more
	minMessageHeight = 8  // the lists never grow into the last messages
	listFrame        = 3  // border lines and the heading row
)

// companiesInOrder lists the companies in play in an order that commands do not
// disturb: in an operating round the operating order, otherwise by name. Share
// prices would reorder the list on nearly every sale.
func companiesInOrder(state *game.State) (names []string, operating bool) {
	inPlay := func(name string) bool {
		// Closed shells stay in the state so that they can start again.
		company := state.Companies[name]
		return company != nil && company.Status != game.CompanyStatusLiquidated
	}
	if state.Round == game.RoundOR {
		for _, name := range state.ORQueue {
			if inPlay(name) && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	operating = len(names) > 0
	var rest []string
	for name := range state.Companies {
		if inPlay(name) && !slices.Contains(names, name) {
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	return append(names, rest...), operating
}

// listHeight is the height of the two lists: enough for every row, as long as
// the messages keep some room.
func listHeight(rows, screenHeight int) int {
	most := max(screenHeight-minMessageHeight-2, screenHeight/2) // 2: status and input lines
	return max(1, min(max(rows+listFrame, minListHeight), most))
}

// fitLists gives the lists their height for the current terminal size.
func (a *App) fitLists(screenHeight int) {
	rows := max(a.playerList.GetRowCount(), a.companyList.GetRowCount()) - 1
	a.mainLayout.ResizeItem(a.topFlex, listHeight(rows, screenHeight), 0)
}

// addScrolling keeps a list's scroll position inside its rows, keeps a row that
// must be seen in view, and says on the lower border what is hidden.
func addScrolling(list *tview.Table, reveal *int) {
	list.SetFixed(1, 0)
	list.SetDrawFunc(func(screen tcell.Screen, x, y, width, height int) (int, int, int, int) {
		rows, visible := list.GetRowCount()-1, max(height-listFrame, 0)
		offset, _ := list.GetOffset()
		if reveal != nil && *reveal >= 0 {
			offset = max(min(offset, *reveal), *reveal-visible+1)
			*reveal = -1
		}
		offset = max(0, min(offset, rows-visible))
		list.SetOffset(offset, 0)
		if hidden := hiddenRows(offset, rows-visible-offset); hidden != "" {
			tview.Print(screen, hidden, x+1, y+height-1, width-2, tview.AlignRight, tcell.ColorYellow)
		}
		return x + 1, y + 1, width - 2, height - 2
	})
}

func hiddenRows(above, below int) string {
	switch {
	case above > 0 && below > 0:
		return fmt.Sprintf(" %d above, %d below: PgUp/PgDn ", above, below)
	case above > 0:
		return fmt.Sprintf(" %d hidden above: PgUp ", above)
	case below > 0:
		return fmt.Sprintf(" %d hidden below: PgDn ", below)
	}
	return ""
}

// scrollLists moves both lists by a page, keeping one row of overlap.
func (a *App) scrollLists(direction int) {
	for _, list := range []*tview.Table{a.playerList, a.companyList} {
		_, _, _, height := list.GetRect()
		offset, _ := list.GetOffset()
		// Drawing keeps the offset inside the list.
		list.SetOffset(max(0, offset+direction*max(height-listFrame-1, 1)), 0)
	}
}

// statusText is the line above the input: the round, whose turn it is, the bank.
func statusText(state *game.State, wsPort int) string {
	round := fmt.Sprintf("%s%d", state.Round, state.RoundNumber)
	if state.Round == game.RoundOR && state.ORNumber > 0 {
		round = fmt.Sprintf("%s%d.%d", state.Round, state.RoundNumber, state.ORNumber)
	}
	status := " " + round
	if turn := turnText(state); turn != "" {
		status += " | " + turn
	}
	sharesMode := "SB:OFF"
	if state.SharesToBank {
		sharesMode = "SB:ON"
	}
	companies, _ := companiesInOrder(state)
	return fmt.Sprintf("%s | Bank: %s | %dP %dC | %s | WS: %d",
		status, bankText(state), len(state.Players), len(companies), sharesMode, wsPort)
}

// turnText names the player or company whose turn it is.
func turnText(state *game.State) string {
	if state.GameOver {
		return "Game over"
	}
	if player := state.PlayerToMove(); player != "" {
		return "Turn: " + player
	}
	company := state.Companies[state.ActiveCompany]
	if state.Round != game.RoundOR || company == nil {
		return ""
	}
	if company.President == "" {
		return "Turn: " + company.Name
	}
	return fmt.Sprintf("Turn: %s (%s)", company.Name, company.President)
}

// bankText shows what the bank has left. The 18USA bank never runs out; other
// variants have no size only until `banksize` sets one.
func bankText(state *game.State) string {
	switch {
	case state.Nationalised: // 1860: "the bank is now considered to be infinite"
		return "unlimited"
	case state.BankSize > 0:
		return money(state, state.GetBankRemaining())
	case state.Rules().MAEnabled:
		return "unlimited"
	}
	return "not set"
}

// money writes an amount in the game's own currency.
func money(state *game.State, amount int) string {
	symbol := string(state.Currency)
	if symbol == "" {
		symbol = "$"
	}
	if amount < 0 {
		return fmt.Sprintf("-%s%d", symbol, -amount)
	}
	return fmt.Sprintf("%s%d", symbol, amount)
}
