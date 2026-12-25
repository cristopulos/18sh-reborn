package tui

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// qrText draws a QR code two rows per line, with the light border scanners
// need.
func qrText(rows []string) string {
	const border = 2
	size := len(rows) + 2*border
	dark := func(x, y int) bool {
		x, y = x-border, y-border
		return y >= 0 && y < len(rows) && x >= 0 && x < len(rows) && rows[y][x] == '1'
	}
	var b strings.Builder
	for y := 0; y < size; y += 2 {
		b.WriteString("[#000000:#ffffff]")
		for x := 0; x < size; x++ {
			switch top, bottom := dark(x, y), dark(x, y+1); {
			case top && bottom:
				b.WriteRune('█')
			case top:
				b.WriteRune('▀')
			case bottom:
				b.WriteRune('▄')
			default:
				b.WriteRune(' ')
			}
		}
		b.WriteString("[-:-]\n")
	}
	return b.String()
}

// showJoinModal shows the QR code that opens the game on a phone.
func (a *App) showJoinModal() {
	if a.hub == nil {
		a.appendMessage("The web server is not running", tcell.ColorRed)
		return
	}
	state := a.service.GetState()
	info, err := a.hub.Join(state.GameName, state.GameVariant)
	if err != nil {
		a.appendMessage("No QR code: "+err.Error(), tcell.ColorRed)
		return
	}
	a.appendMessage("Join at "+info.URL, tcell.ColorGreen)
	text := qrText(info.QR) + "\n" + tview.Escape(info.URL) + "\n"
	if info.Warning != "" {
		a.appendMessage(info.Warning, tcell.ColorYellow)
		text += "[yellow]" + tview.Escape(info.Warning) + "[-]\n"
	}
	text += "[gray]Press any key to close[-]"

	view := tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignCenter).SetText(text)
	view.SetBorder(true).SetTitle(" Scan to join ")
	focus := a.app.GetFocus()
	view.SetInputCapture(func(*tcell.EventKey) *tcell.EventKey {
		a.pages.RemovePage("qr")
		a.app.SetFocus(focus)
		return nil
	})
	a.pages.AddPage("qr", view, true, true)
	a.app.SetFocus(view)
}
