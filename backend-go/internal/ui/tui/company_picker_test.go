package tui

import (
	"strings"
	"testing"
	"time"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// pickerHarness runs the TUI event loop on a tcell SimulationScreen and funnels
// all UI access through QueueUpdate, mirroring how a terminal session drives it.
type pickerHarness struct {
	app  *App
	svc  *application.GameService
	done chan struct{}
}

func newPickerTestApp(t *testing.T, variant string) *pickerHarness {
	t.Helper()

	repo := persistence.NewRepository(t.TempDir())
	svc := application.NewGameService("picker-test", variant, repo)
	exec := func(cmd string) {
		t.Helper()
		parsed := game.ParseCommandParts(strings.Fields(cmd))
		if parsed == nil {
			t.Fatalf("could not parse %q", cmd)
		}
		if res := svc.Execute(parsed); !res.Success {
			t.Fatalf("%q failed: %s", cmd, res.Message)
		}
	}
	exec("player Alice 1000")

	a := NewApp(repo, nil, 0)
	a.service = svc
	a.gameLoaded = true

	screen := tcell.NewSimulationScreen("UTF-8")
	screen.SetSize(90, 30)
	if err := screen.Init(); err != nil {
		t.Fatalf("init simulation screen: %v", err)
	}

	a.app = tview.NewApplication().SetScreen(screen)
	a.pages = tview.NewPages()
	a.setupUI()
	a.app.SetRoot(a.pages, true)

	h := &pickerHarness{app: a, svc: svc, done: make(chan struct{})}
	go func() {
		_ = a.app.Run()
		close(h.done)
	}()

	t.Cleanup(func() {
		a.app.Stop()
		select {
		case <-h.done:
		case <-time.After(2 * time.Second):
			t.Error("TUI event loop did not stop")
		}
	})

	h.do(func() {
		a.refreshData()
		a.app.SetFocus(a.inputField)
	})
	return h
}

// do runs fn on the event-loop goroutine and waits for it to finish.
func (h *pickerHarness) do(fn func()) {
	done := make(chan struct{})
	h.app.app.QueueUpdate(func() {
		fn()
		close(done)
	})
	<-done
}

// key dispatches a tcell key event through the app-level filter and the focused
// primitive, exactly as tview's event loop does.
func (h *pickerHarness) key(t *testing.T, key tcell.Key, r rune) {
	t.Helper()
	h.do(func() {
		event := tcell.NewEventKey(key, r, tcell.ModNone)
		if h.app.handleGlobalKey(event) == nil {
			return
		}
		handler := h.app.app.GetFocus().InputHandler()
		if handler == nil {
			return
		}
		handler(event, func(p tview.Primitive) { h.app.app.SetFocus(p) })
	})
}

func (h *pickerHarness) frontPage() string {
	var name string
	h.do(func() { name, _ = h.app.pages.GetFrontPage() })
	return name
}

// TestBareFloatOpensPicker verifies typed bare `float` never executes and opens
// the modal with the colored candidates.
func TestBareFloatOpensPicker(t *testing.T) {
	h := newPickerTestApp(t, "18Mex")
	h.do(func() { h.app.inputField.SetText("float 600 10") })
	h.key(t, tcell.KeyEnter, 0)

	if got := h.frontPage(); got != companyPickerPage {
		t.Fatalf("bare float should open the picker, front page = %q", got)
	}
	if n := len(h.app.filteredCompanyPickerItems()); n != 11 {
		t.Errorf("18Mex candidates: want 11, got %d", n)
	}
	if companies := h.svc.GetState().Companies; len(companies) != 0 {
		t.Errorf("opening the picker must not execute the float, companies = %v", companies)
	}
	// The real input handler cleared the field after dispatch; ESC must restore.
	var text string
	h.do(func() { text = h.app.inputField.GetText() })
	if text != "" {
		t.Errorf("input should be cleared while the picker is open, got %q", text)
	}
}

// TestFloatPickerTypeToFilterAndEnter verifies prefix typing filters the list
// and Enter prefills the input with the typed args (without executing).
func TestFloatPickerTypeToFilterAndEnter(t *testing.T) {
	h := newPickerTestApp(t, "18Mex")
	h.do(func() { h.app.inputField.SetText("float 600 10") })
	h.key(t, tcell.KeyEnter, 0)

	h.key(t, tcell.KeyRune, 'm') // MCR, MR
	filtered := h.app.filteredCompanyPickerItems()
	if len(filtered) != 2 || filtered[0].Ticker != "MCR" || filtered[1].Ticker != "MR" {
		t.Fatalf("filter 'm' = %v, want MCR, MR", filtered)
	}
	if len(h.svc.GetState().Companies) != 0 {
		t.Fatal("filtering must not execute anything")
	}

	h.key(t, tcell.KeyEnter, 0)

	if got := h.frontPage(); got == companyPickerPage {
		t.Fatal("Enter should close the picker")
	}
	var text string
	var focused tview.Primitive
	h.do(func() {
		text = h.app.inputField.GetText()
		focused = h.app.app.GetFocus()
	})
	if text != "MCR float 600 10" {
		t.Errorf("completed input: want %q, got %q", "MCR float 600 10", text)
	}
	if focused != h.app.inputField {
		t.Error("focus must return to the input field")
	}
	if len(h.svc.GetState().Companies) != 0 {
		t.Error("completion must not auto-execute the float")
	}
}

// TestFloatPickerArrowNavigation verifies ↓ moves the selection and Enter
// completes the highlighted row.
func TestFloatPickerArrowNavigation(t *testing.T) {
	h := newPickerTestApp(t, "18Mex")
	h.do(func() { h.app.inputField.SetText("float 600 10") })
	h.key(t, tcell.KeyEnter, 0)

	h.key(t, tcell.KeyDown, 0)
	h.key(t, tcell.KeyEnter, 0)

	var text string
	h.do(func() { text = h.app.inputField.GetText() })
	if text != "CPR float 600 10" {
		t.Errorf("down+enter should select the second candidate, got %q", text)
	}
}

// TestFloatPickerEscapeRestores verifies ESC closes the picker, restores the
// original input text and focus.
func TestFloatPickerEscapeRestores(t *testing.T) {
	h := newPickerTestApp(t, "18Mex")
	h.do(func() { h.app.inputField.SetText("float 600 10") })
	h.key(t, tcell.KeyEnter, 0)

	h.key(t, tcell.KeyRune, 'n') // filter to NRM
	h.key(t, tcell.KeyEsc, 0)

	if got := h.frontPage(); got == companyPickerPage {
		t.Fatal("ESC must close the picker")
	}
	var text string
	var focused tview.Primitive
	h.do(func() {
		text = h.app.inputField.GetText()
		focused = h.app.app.GetFocus()
	})
	if text != "float 600 10" {
		t.Errorf("ESC should restore the original input, got %q", text)
	}
	if focused != h.app.inputField {
		t.Error("ESC must restore focus to the input field")
	}
}

// TestFloatPickerEmptyState verifies map-less variants open a safe empty state
// for both picker verbs.
func TestFloatPickerEmptyState(t *testing.T) {
	for _, verb := range []string{"float", "par"} {
		t.Run(verb, func(t *testing.T) {
			h := newPickerTestApp(t, "made-up")
			h.do(func() { h.app.inputField.SetText(verb) })
			h.key(t, tcell.KeyEnter, 0)

			if got := h.frontPage(); got != companyPickerPage {
				t.Fatalf("bare %s should still open the picker, front page = %q", verb, got)
			}
			if n := len(h.app.filteredCompanyPickerItems()); n != 0 {
				t.Fatalf("map-less variant should have no candidates, got %d", n)
			}
			var emptyText string
			h.do(func() {
				main, _ := h.app.companyPickerList.GetItemText(0)
				emptyText = main
			})
			if !strings.Contains(emptyText, "No colored companies available") {
				t.Errorf("empty state line missing, got %q", emptyText)
			}
			if !strings.Contains(emptyText, "after "+verb) {
				t.Errorf("empty state should mention the pending verb %q, got %q", verb, emptyText)
			}

			// Enter on the empty state is a safe no-op; ESC closes.
			h.key(t, tcell.KeyEnter, 0)
			if got := h.frontPage(); got != companyPickerPage {
				t.Fatal("Enter on the empty state must not close or select anything")
			}
			h.key(t, tcell.KeyEsc, 0)
			if got := h.frontPage(); got == companyPickerPage {
				t.Fatal("ESC must close the empty-state picker")
			}
			var text string
			h.do(func() { text = h.app.inputField.GetText() })
			if text != verb {
				t.Errorf("ESC should restore %q, got %q", verb, text)
			}
		})
	}
}

// TestCustomFloatLogsSuggestion verifies a custom name still floats and the log
// lists the unfloated colored tickers; a colored name gets no suggestion.
func TestCustomFloatLogsSuggestion(t *testing.T) {
	h := newPickerTestApp(t, "18Mex")

	h.do(func() { h.app.handleCommand("ZZZ float 420 10") })

	zzz := h.svc.GetState().Companies["ZZZ"]
	if zzz == nil || zzz.Cash != 420 {
		t.Fatalf("custom float must execute normally, got %+v", zzz)
	}
	var log string
	h.do(func() { log = h.app.messageLog.GetText(true) })
	if !strings.Contains(log, "ZZZ is not a colored company — unfloated colored companies:") {
		t.Errorf("missing passive suggestion line, log:\n%s", log)
	}
	if !strings.Contains(log, "NRM") {
		t.Errorf("suggestion should list available colored tickers, log:\n%s", log)
	}

	// A recognized colored ticker produces no suggestion.
	h.do(func() { h.app.handleCommand("NRM float 420 10") })
	if got := h.svc.GetState().Companies["NRM"]; got == nil || got.Cash != 420 {
		t.Fatalf("colored float failed: %+v", got)
	}
	h.do(func() { log = h.app.messageLog.GetText(true) })
	if strings.Contains(log, "NRM is not a colored company") {
		t.Error("colored names must not trigger the custom-name suggestion")
	}
}

// TestCustomFloatSilentWithoutColorMap verifies the assist degrades silently
// for variants that have no color table.
func TestCustomFloatSilentWithoutColorMap(t *testing.T) {
	h := newPickerTestApp(t, "made-up")

	h.do(func() { h.app.handleCommand("ZZZ float 420 10") })

	if got := h.svc.GetState().Companies["ZZZ"]; got == nil || got.Cash != 420 {
		t.Fatalf("custom float must still execute, got %+v", got)
	}
	var log string
	h.do(func() { log = h.app.messageLog.GetText(true) })
	if strings.Contains(log, "is not a colored company") {
		t.Errorf("map-less variants must not emit the suggestion, log:\n%s", log)
	}
}

// TestFloatAliasPrefillsTypedVerb verifies the `f` alias opens the picker but
// completes with the token the user typed.
func TestFloatAliasPrefillsTypedVerb(t *testing.T) {
	h := newPickerTestApp(t, "18Mex")
	h.do(func() { h.app.inputField.SetText("f 600") })
	h.key(t, tcell.KeyEnter, 0)

	if got := h.frontPage(); got != companyPickerPage {
		t.Fatalf("bare f should open the picker, front page = %q", got)
	}
	h.key(t, tcell.KeyEnter, 0)

	var text string
	h.do(func() { text = h.app.inputField.GetText() })
	if text != "NRM f 600" {
		t.Errorf("f completion should keep the typed verb, got %q", text)
	}
}

// TestBareParOpensPicker verifies bare par opens the same picker with the
// pending verb recorded and without executing.
func TestBareParOpensPicker(t *testing.T) {
	h := newPickerTestApp(t, "18USA")
	h.do(func() { h.app.inputField.SetText("par 100 ALICE") })
	h.key(t, tcell.KeyEnter, 0)

	if got := h.frontPage(); got != companyPickerPage {
		t.Fatalf("bare par should open the picker, front page = %q", got)
	}
	var verb string
	var candidates int
	h.do(func() {
		verb = h.app.companyPickerVerb
		candidates = len(h.app.companyPickerItems)
	})
	if verb != "par" {
		t.Errorf("pending verb: want par, got %q", verb)
	}
	if candidates != 20 {
		t.Errorf("18USA candidates: want 20, got %d", candidates)
	}
	if companies := h.svc.GetState().Companies; len(companies) != 0 {
		t.Errorf("opening the picker must not execute par, companies = %v", companies)
	}
}

// TestParPickerTypeToFilterAndEnter verifies par completion keeps the optional
// president argument and never executes.
func TestParPickerTypeToFilterAndEnter(t *testing.T) {
	h := newPickerTestApp(t, "18USA")
	h.do(func() { h.app.inputField.SetText("par 100 ALICE") })
	h.key(t, tcell.KeyEnter, 0)

	h.key(t, tcell.KeyRune, 'm') // MILW, MKT, MP
	filtered := h.app.filteredCompanyPickerItems()
	if len(filtered) != 3 || filtered[0].Ticker != "MILW" {
		t.Fatalf("filter 'm' = %v, want MILW, MKT, MP", filtered)
	}

	h.key(t, tcell.KeyEnter, 0)

	var text string
	var focused tview.Primitive
	h.do(func() {
		text = h.app.inputField.GetText()
		focused = h.app.app.GetFocus()
	})
	if text != "MILW par 100 ALICE" {
		t.Errorf("completed input: want %q, got %q", "MILW par 100 ALICE", text)
	}
	if focused != h.app.inputField {
		t.Error("focus must return to the input field")
	}
	if len(h.svc.GetState().Companies) != 0 {
		t.Error("completion must not auto-execute par")
	}
}

// TestParPickerEscapeRestores verifies par ESC restores the original input.
func TestParPickerEscapeRestores(t *testing.T) {
	h := newPickerTestApp(t, "18USA")
	h.do(func() { h.app.inputField.SetText("par 100 ALICE") })
	h.key(t, tcell.KeyEnter, 0)

	h.key(t, tcell.KeyRune, 'n') // N&W, NYC, NP
	h.key(t, tcell.KeyEsc, 0)

	if got := h.frontPage(); got == companyPickerPage {
		t.Fatal("ESC must close the picker")
	}
	var text string
	h.do(func() { text = h.app.inputField.GetText() })
	if text != "par 100 ALICE" {
		t.Errorf("ESC should restore the original input, got %q", text)
	}
}

// TestParCustomLogsSuggestion verifies a custom par name still executes and the
// shared yellow suggestion line is emitted; a colored name gets none.
func TestParCustomLogsSuggestion(t *testing.T) {
	h := newPickerTestApp(t, "18USA")

	h.do(func() { h.app.handleCommand("ZZZ par 100") })
	zzz := h.svc.GetState().Companies["ZZZ"]
	if zzz == nil || zzz.Value != 100 {
		t.Fatalf("custom par must execute normally, got %+v", zzz)
	}
	var log string
	h.do(func() { log = h.app.messageLog.GetText(true) })
	if !strings.Contains(log, "ZZZ is not a colored company — unfloated colored companies:") {
		t.Errorf("missing par suggestion line, log:\n%s", log)
	}

	// A colored ticker executes par and emits no suggestion.
	h.do(func() { h.app.handleCommand("GN par 100") })
	if got := h.svc.GetState().Companies["GN"]; got == nil || got.Value != 100 {
		t.Fatalf("colored par failed: %+v", got)
	}
	h.do(func() { log = h.app.messageLog.GetText(true) })
	if strings.Contains(log, "GN is not a colored company") {
		t.Error("colored par names must not trigger the suggestion")
	}
}

// TestBarePIsNotTheParTrigger verifies the player alias `p` is untouched.
func TestBarePIsNotTheParTrigger(t *testing.T) {
	h := newPickerTestApp(t, "18USA")
	h.do(func() { h.app.inputField.SetText("p") })
	h.key(t, tcell.KeyEnter, 0)

	if got := h.frontPage(); got == companyPickerPage {
		t.Fatal("bare p must not open the company picker")
	}
	var log string
	h.do(func() { log = h.app.messageLog.GetText(true) })
	if !strings.Contains(log, "Unknown command") {
		t.Errorf("bare p should stay an unknown command, log:\n%s", log)
	}
}

// TestVerbNamedEntitiesStillParse verifies a company literally named PAR (or F)
// is not shadowed by the bare-verb picker trigger.
func TestVerbNamedEntitiesStillParse(t *testing.T) {
	h := newPickerTestApp(t, "18USA")
	h.do(func() { h.app.handleCommand("PAR par 100") })
	if got := h.svc.GetState().Companies["PAR"]; got == nil || got.Value != 100 {
		t.Fatalf("PAR par 100 must execute as an entity command, got %+v", got)
	}
	if got := h.frontPage(); got == companyPickerPage {
		t.Error("an entity command must not open the picker")
	}

	h.do(func() { h.app.handleCommand("F par 100") })
	if got := h.svc.GetState().Companies["F"]; got == nil || got.Value != 100 {
		t.Fatalf("F par 100 must execute as an entity command, got %+v", got)
	}
}
