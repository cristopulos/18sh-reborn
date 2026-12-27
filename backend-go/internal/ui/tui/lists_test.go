package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"

	"github.com/gdamore/tcell/v2"
)

// screenLines draws the app at a size and returns what the terminal shows.
func (h *pickerHarness) screenLines(t *testing.T, width, height int) []string {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(width, height)
	h.do(func() {
		h.app.fitLists(height)
		h.app.pages.SetRect(0, 0, width, height)
		h.app.pages.Draw(screen)
		screen.Show()
	})
	cells, w, _ := screen.GetContents()
	lines := make([]string, 0, height)
	for at := 0; at+w <= len(cells); at += w {
		var line strings.Builder
		for _, cell := range cells[at : at+w] {
			line.WriteString(string(cell.Runes))
		}
		lines = append(lines, line.String())
	}
	return lines
}

// companiesShown returns the names of the company rows on the screen, in order.
func companiesShown(lines []string, state *game.State) (names []string) {
	for _, line := range lines {
		panels := strings.Split(line, "││")
		if len(panels) != 2 {
			continue
		}
		if fields := strings.Fields(panels[1]); len(fields) > 0 && state.Companies[fields[0]] != nil {
			names = append(names, fields[0])
		}
	}
	return names
}

func (h *pickerHarness) typeLine(line string) {
	h.do(func() { h.app.handleCommand(line) })
}

func usaGame(t *testing.T) *pickerHarness {
	h := newPickerTestApp(t, "18USA")
	h.typeLine("player Bob 9000")
	for i, name := range []string{"WP", "UP", "ATSF", "TP", "SLSF", "SR", "SP", "PRR", "NP", "N&W", "NYC", "MP", "MKT", "MILW", "KCS", "IC", "GN", "DRG", "C&O", "B&O"} {
		h.typeLine(fmt.Sprintf("%s par %d 5 Bob", name, 50+5*(i%7)))
	}
	if n := len(h.svc.GetState().Companies); n != 20 {
		t.Fatalf("setup: %d companies, want 20", n)
	}
	return h
}

func TestCompanyListKeepsItsOrder(t *testing.T) {
	h := usaGame(t)
	want := companiesShown(h.screenLines(t, 120, 60), h.svc.GetState())
	if len(want) != 20 || !slices.IsSorted(want) {
		t.Fatalf("a tall terminal should show all 20 companies by name, got %v", want)
	}
	for i := range 12 {
		h.typeLine(fmt.Sprintf("Alice cash +%d", i+1))
		if got := companiesShown(h.screenLines(t, 120, 60), h.svc.GetState()); !slices.Equal(got, want) {
			t.Fatalf("command %d reordered the list: %v, want %v", i, got, want)
		}
	}
}

func TestCompanyListFollowsTheOperatingOrder(t *testing.T) {
	h := newPickerTestApp(t, "1849")
	for _, line := range []string{"player Bob 1000", "player Carol 1000", "corporder AFG CTL RCS ATA IFT SFA",
		"AFG par 68 Alice", "CTL par 100 Bob", "RCS par 68 Carol", "next OR"} {
		h.typeLine(line)
	}
	for _, line := range []string{"", "CTL revenue 0 keep", "CTL done"} {
		if line != "" {
			h.typeLine(line)
		}
		lines := h.screenLines(t, 120, 30)
		if got := companiesShown(lines, h.svc.GetState()); !slices.Equal(got, []string{"CTL", "AFG", "RCS"}) {
			t.Errorf("after %q the list shows %v, want the operating order", line, got)
		}
		if !strings.Contains(strings.Join(lines, "\n"), "COMPANIES (operating order)") {
			t.Error("the title should name the order")
		}
	}
}

func TestCompanyListSaysWhatIsHidden(t *testing.T) {
	h := usaGame(t)
	all := companiesShown(h.screenLines(t, 120, 60), h.svc.GetState())
	for _, size := range [][2]int{{80, 24}, {80, 16}, {120, 30}} {
		h.do(func() { h.app.companyList.SetOffset(0, 0) })
		var seen []string
		for page := 0; page < 20; page++ {
			lines := h.screenLines(t, size[0], size[1])
			shown := companiesShown(lines, h.svc.GetState())
			if len(shown) == 0 {
				t.Fatalf("%v: no company on the screen:\n%s", size, strings.Join(lines, "\n"))
			}
			above, below := slices.Index(all, shown[0]), 19-slices.Index(all, shown[len(shown)-1])
			if note := hiddenRows(above, below); note != "" && !strings.Contains(strings.Join(lines, "\n"), strings.TrimSpace(note)) {
				t.Errorf("%v: %d above and %d below are hidden, but the screen does not say %q", size, above, below, note)
			}
			for _, name := range shown {
				if !slices.Contains(seen, name) {
					seen = append(seen, name)
				}
			}
			if below == 0 {
				break
			}
			h.key(t, tcell.KeyPgDn, 0)
		}
		if !slices.Equal(seen, all) {
			t.Errorf("%v: paging down showed %v, want all 20", size, seen)
		}
	}
	h.key(t, tcell.KeyPgUp, 0)
	h.key(t, tcell.KeyPgUp, 0)
	if first := companiesShown(h.screenLines(t, 120, 30), h.svc.GetState())[0]; first != all[0] {
		t.Errorf("PgUp should go back to the top, first is %s", first)
	}
}

func TestListHeight(t *testing.T) {
	for _, c := range []struct{ rows, screen, want int }{
		{3, 24, 10}, {11, 24, 14}, {20, 24, 14}, {20, 50, 23}, {3, 50, 10}, {20, 12, 6}, {0, 1, 1},
	} {
		if got := listHeight(c.rows, c.screen); got != c.want {
			t.Errorf("listHeight(%d, %d) = %d, want %d", c.rows, c.screen, got, c.want)
		}
	}
}

func TestStatusNamesTheTurnAndTheBank(t *testing.T) {
	h := newPickerTestApp(t, "18USA")
	h.typeLine("player Bob 1000")
	status := func() (text string) {
		h.do(func() { text = h.app.statusBar.GetText(true) })
		return text
	}
	expect := func(parts ...string) {
		t.Helper()
		for _, part := range parts {
			if !strings.Contains(status(), part) {
				t.Errorf("status %q should contain %q", status(), part)
			}
		}
	}
	expect("SR1", "Turn: ALICE", "Bank: unlimited")

	h = newPickerTestApp(t, "18Mex")
	h.typeLine("player Bob 1000")
	expect("Turn: ALICE", "Bank: not set")
	h.typeLine("alice pass")
	expect("Turn: BOB")
	h.typeLine("bank size 10,000")
	expect("Bank: $8000")

	h = newPickerTestApp(t, "1849")
	h.typeLine("player Bob 1000")
	h.typeLine("player Carol 1000")
	h.typeLine("corporder AFG CTL RCS ATA IFT SFA")
	h.typeLine("AFG par 68 Bob")
	h.typeLine("next operating round")
	expect("OR1.1", "Turn: AFG (BOB)")
	h.typeLine("end game")
	expect("Game over")
}

func TestListsUseTheGamesCurrency(t *testing.T) {
	for variant, par := range map[string]struct{ line, cash, price string }{
		"1862":          {"LH par 100 Alice", "£700", "£100"},
		"1849":          {"Alice par AFG 68", "L.864", "L.68"},
		"1889 Shikkoku": {"TR par 65 Alice", "¥870", "¥65"},
	} {
		h := newPickerTestApp(t, variant)
		h.typeLine("player Bob 1000")
		h.typeLine("player Carol 1000")
		h.typeLine(par.line)
		screen := strings.Join(h.screenLines(t, 120, 30)[:12], "\n")
		if !strings.Contains(screen, par.cash) || !strings.Contains(screen, par.price) || strings.Contains(screen, "$") {
			t.Errorf("%s: want %s and %s and no dollar sign in\n%s", variant, par.cash, par.price, screen)
		}
	}
}

// A player whose name is also a quick command can still act.
func TestQuickCommandsLeaveNamesAlone(t *testing.T) {
	h := newPickerTestApp(t, "18Mex")
	h.typeLine("player C 1000")
	h.typeLine("player U 1000")
	h.typeLine("C cash +5")
	h.typeLine("U cash +5")
	players := h.svc.GetState().Players
	if players["C"].Cash != 1005 || players["U"].Cash != 1005 {
		t.Errorf("C has %d and U %d, want 1005 each", players["C"].Cash, players["U"].Cash)
	}
}
