package tui

import (
	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/infrastructure/serverboot"
	"18sh-backend/internal/infrastructure/websocket"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// App represents the TUI application
type App struct {
	app        *tview.Application
	service    *application.GameService
	repo       *persistence.Repository
	hub        *websocket.Hub
	wsPort     int
	gameLoaded bool

	// Command history
	commandHistory []string // Stores last 50 executed commands
	historyIndex   int      // Current position in history (-1 = not navigating)

	// UI components
	playerList  *tview.Table
	companyList *tview.Table
	messageLog  *tview.TextView
	statusBar   *tview.TextView
	inputField  *tview.InputField
	pages       *tview.Pages
	mainLayout  *tview.Flex // Reference to main layout
	topFlex     *tview.Flex // the player and company lists

	shownActive string // company whose turn the list last scrolled to
	revealRow   int    // company row to bring into view at the next draw, -1 = none

	// Help overlay
	helpView        *tview.TextView // scrollable help content (focused while shown)
	helpReturnFocus tview.Primitive // focus to restore when help closes

	// Float company picker (bare `float`)
	companyPickerList        *tview.List
	companyPickerHeader      *tview.TextView
	companyPickerItems       []game.ColoredCompany
	companyPickerQuery       string
	companyPickerArgs        string
	companyPickerVerb        string
	companyPickerOriginal    string
	companyPickerReturnFocus tview.Primitive
}

const historyMax = 50 // Maximum number of commands to keep in history

// NewApp creates a new TUI application
func NewApp(repo *persistence.Repository, hub *websocket.Hub, wsPort int) *App {
	return &App{
		app:        tview.NewApplication(),
		repo:       repo,
		hub:        hub,
		wsPort:     wsPort,
		gameLoaded: false,
	}
}

// Run starts the TUI application (assumes game is already loaded)
func (a *App) Run() error {
	a.startWebSocketServer()

	// Setup UI if not already done
	if a.pages == nil {
		a.pages = tview.NewPages()
		a.setupUI()
		a.refreshData()
		a.app.SetRoot(a.pages, true)
	}
	return a.app.Run()
}

// RunWithGameSelector starts the TUI with game selection
func (a *App) RunWithGameSelector() error {
	a.startWebSocketServer()

	// Use pages to switch between selector and main UI
	pages := tview.NewPages()

	// Create the game selector
	selectorUI := a.createGameSelectorUI(pages)
	pages.AddPage("selector", selectorUI, true, true)

	// Set up app with pages as root
	a.pages = pages
	a.app.SetRoot(pages, true)

	return a.app.Run()
}

// startWebSocketServer boots the shared WebSocket endpoint once per process
// via the serverboot package (fresh mux per call, so a restart can never
// panic on a duplicate /ws registration). No-op without a hub or port.
func (a *App) startWebSocketServer() {
	if a.hub != nil && a.wsPort > 0 {
		serverboot.Serve(a.hub)
	}
}

// createGameSelectorUI creates the game selector interface
func (a *App) createGameSelectorUI(pages *tview.Pages) tview.Primitive {
	games, err := a.repo.ListGames()
	if err != nil {
		games = []string{}
	}

	list := tview.NewList()
	list.SetTitle(" SELECT GAME ").SetBorder(true)

	// Add "New Game" option
	list.AddItem("New Game", "Create a new game", 'n', nil)

	// Add saved games
	for _, game := range games {
		list.AddItem(game, "Load saved game", 0, nil)
	}

	list.SetSelectedFunc(func(index int, mainText string, secondaryText string, shortcut rune) {
		if index == 0 {
			// New Game selected
			a.showNewGamePrompt(pages)
		} else {
			// Load existing game
			if err := a.LoadOrCreateGame(mainText, ""); err != nil {
				a.showErrorModal(pages, fmt.Sprintf("Error loading game: %v", err))
				return
			}
			a.setupUI()
			a.refreshData()
			pages.SwitchToPage("main")
		}
	})

	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Rune() == 'd' || event.Rune() == 'D' {
			index := list.GetCurrentItem()
			if index > 0 {
				gameName, _ := list.GetItemText(index)
				a.showDeleteConfirm(pages, list, index, gameName)
			}
			return nil
		}
		if event.Key() == tcell.KeyEscape {
			a.app.Stop()
			return nil
		}
		return event
	})

	// Create actions panel
	actions := tview.NewTextView().
		SetDynamicColors(true).
		SetText(`[green]ENTER[white] Load Game  [green]N[white] New Game  [red]D[white] Delete  [gray]ESC[white] Quit`)
	actions.SetBorder(true).SetTitle(" ACTIONS ")

	// Create main layout with list and actions panel
	contentFlex := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(list, 0, 1, true).
		AddItem(actions, 3, 0, false)

	// Center the content
	return tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(contentFlex, 24, 1, true).
			AddItem(nil, 0, 1, false), 60, 1, true).
		AddItem(nil, 0, 1, false)
}

// showDeleteConfirm shows confirmation for deleting a game
func (a *App) showDeleteConfirm(pages *tview.Pages, list *tview.List, index int, gameName string) {
	modal := tview.NewModal().
		SetText(fmt.Sprintf("Delete game '%s'?", gameName)).
		AddButtons([]string{"Yes", "No"}).
		SetDoneFunc(func(buttonIndex int, buttonLabel string) {
			if buttonLabel == "Yes" {
				a.repo.Delete(gameName)
				list.RemoveItem(index)
			}
			pages.RemovePage("confirm")
		})

	pages.AddPage("confirm", modal, true, true)
}

// Game variants: derived from the rules-profile registry (the single source of
// truth for the selectable variants).
var gameVariants = game.VariantNames()

// showNewGamePrompt prompts for new game name
func (a *App) showNewGamePrompt(pages *tview.Pages) {
	defaultName := time.Now().Format("2006-01-02_15-04-05")

	input := tview.NewInputField().
		SetLabel("Game name: ").
		SetText(defaultName).
		SetFieldWidth(30)

	// Variant dropdown (1846 stays the default selection).
	variantIndex := 0
	for i, variant := range gameVariants {
		if variant == "1846" {
			variantIndex = i
			break
		}
	}
	variantDropDown := tview.NewDropDown().
		SetLabel("Game variant: ").
		SetOptions(gameVariants, func(option string, index int) {
			variantIndex = index
		}).
		SetCurrentOption(variantIndex)

	form := tview.NewForm().
		AddFormItem(input).
		AddFormItem(variantDropDown).
		AddButton("Create", func() {
			gameName := input.GetText()
			if gameName == "" {
				gameName = defaultName
			}
			gameVariant := gameVariants[variantIndex]

			if err := a.LoadOrCreateGame(gameName, gameVariant); err != nil {
				a.showErrorModal(pages, fmt.Sprintf("Error creating game: %v", err))
				return
			}

			a.setupUI()
			a.refreshData()
			pages.SwitchToPage("main")
		}).
		AddButton("Cancel", func() {
			pages.RemovePage("newgame")
		})

	form.SetBorder(true).SetTitle(" NEW GAME ")

	// Center the form
	flex := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(form, 10, 1, true).
			AddItem(nil, 0, 1, false), 60, 1, true).
		AddItem(nil, 0, 1, false)

	pages.AddPage("newgame", flex, true, true)
}

// showErrorModal displays an error message
func (a *App) showErrorModal(pages *tview.Pages, message string) {
	modal := tview.NewModal().
		SetText(message).
		AddButtons([]string{"OK"}).
		SetDoneFunc(func(int, string) {
			pages.RemovePage("error")
		})

	pages.AddPage("error", modal, true, true)
}

// showGameSelectorSync shows the game selector and waits for selection

// LoadOrCreateGame loads an existing game or creates a new one
func (a *App) LoadOrCreateGame(gameName string, gameVariant string) error {
	var err error

	// Try to load existing game
	if _, loadErr := a.repo.Load(gameName); loadErr == nil {
		a.service, err = application.LoadGame(gameName, a.repo)
		if err != nil {
			return err
		}
	} else {
		// Create new game
		a.service = application.NewGameService(gameName, gameVariant, a.repo)
	}

	a.gameLoaded = true

	// Broadcast initial state
	if a.hub != nil {
		a.hub.BroadcastState(gameName, a.service.GetState())
	}

	return nil
}

func (a *App) setupUI() {
	// Create player list
	a.playerList = tview.NewTable().
		SetBorders(false).
		SetSelectable(false, false)
	a.playerList.SetTitle(" PLAYERS ").SetBorder(true)

	// Create company list
	a.companyList = tview.NewTable().
		SetBorders(false).
		SetSelectable(false, false)
	a.companyList.SetTitle(" COMPANIES ").SetBorder(true)

	// Create message log
	a.messageLog = tview.NewTextView().
		SetDynamicColors(true).
		SetScrollable(true).
		SetChangedFunc(func() {
			a.app.Draw()
		})
	a.messageLog.SetTitle(" MESSAGES ").SetBorder(true)

	// Create status bar
	a.statusBar = tview.NewTextView().
		SetDynamicColors(true)

	// Create input field
	a.inputField = tview.NewInputField().
		SetLabel("> ").
		SetFieldBackgroundColor(tcell.ColorBlack).
		SetFieldTextColor(tcell.ColorWhite).
		SetDoneFunc(func(key tcell.Key) {
			if key == tcell.KeyEnter {
				text := a.inputField.GetText()
				if text != "" {
					// Add to history (filter consecutive duplicates)
					if len(a.commandHistory) == 0 || a.commandHistory[len(a.commandHistory)-1] != text {
						a.commandHistory = append(a.commandHistory, text)
						// Trim to max size
						if len(a.commandHistory) > historyMax {
							a.commandHistory = a.commandHistory[len(a.commandHistory)-historyMax:]
						}
					}
					a.historyIndex = -1 // Reset navigation
					a.handleCommand(text)
					a.inputField.SetText("")
				}
			}
		})

	addScrolling(a.playerList, nil)
	a.revealRow = -1
	addScrolling(a.companyList, &a.revealRow)

	// Layout: Top row with player and company lists side by side
	a.topFlex = tview.NewFlex().
		AddItem(a.playerList, 0, 1, false).
		AddItem(a.companyList, 0, 1, false)

	// Layout: Main vertical layout
	a.mainLayout = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(a.topFlex, minListHeight, 0, false).
		AddItem(a.messageLog, 0, 1, false).
		AddItem(a.statusBar, 1, 0, false).
		AddItem(a.inputField, 1, 0, true)

	// Add main UI and help modal to existing pages
	a.pages.AddPage("main", a.mainLayout, true, true).
		AddPage("help", a.createHelpModal(), true, false)

	// Global key bindings
	a.app.SetInputCapture(a.handleGlobalKey)

	// The lists take the height they need, whatever the terminal's size.
	a.app.SetBeforeDrawFunc(func(screen tcell.Screen) bool {
		_, height := screen.Size()
		a.fitLists(height)
		return false
	})
}

// handleGlobalKey is the application-level key filter: F1 toggles the help
// overlay, ESC closes it, and Up/Down recall command history only while the
// help overlay is not focused (there they belong to the help TextView).
func (a *App) handleGlobalKey(event *tcell.EventKey) *tcell.EventKey {
	switch event.Key() {
	case tcell.KeyCtrlC:
		a.app.Stop()
		return nil
	case tcell.KeyF1:
		a.toggleHelp()
		return nil
	case tcell.KeyEsc:
		// ESC closes the help overlay; other views keep their own ESC handling.
		if a.isHelpVisible() {
			a.closeHelp()
			return nil
		}
	case tcell.KeyUp:
		if !a.isHelpVisible() && !a.isCompanyPickerVisible() && a.navigateHistory(-1) {
			return nil
		}
	case tcell.KeyDown:
		if !a.isHelpVisible() && !a.isCompanyPickerVisible() && a.navigateHistory(1) {
			return nil
		}
	case tcell.KeyPgUp, tcell.KeyPgDn:
		if page, _ := a.pages.GetFrontPage(); page == "main" {
			if event.Key() == tcell.KeyPgUp {
				a.scrollLists(-1)
			} else {
				a.scrollLists(1)
			}
			return nil
		}
	}
	return event
}

func (a *App) refreshData() {
	state := a.service.GetState()

	// Update player list
	a.playerList.Clear()
	a.playerList.SetCell(0, 0, tview.NewTableCell("NAME").SetTextColor(tcell.ColorYellow).SetAttributes(tcell.AttrBold))
	a.playerList.SetCell(0, 1, tview.NewTableCell("CASH").SetTextColor(tcell.ColorYellow).SetAttributes(tcell.AttrBold))
	a.playerList.SetCell(0, 2, tview.NewTableCell("INCOME").SetTextColor(tcell.ColorYellow).SetAttributes(tcell.AttrBold))
	a.playerList.SetCell(0, 3, tview.NewTableCell("SHARES").SetTextColor(tcell.ColorYellow).SetAttributes(tcell.AttrBold))

	// Sort players by name for consistent ordering
	sortedPlayers := make([]*entity.Player, 0, len(state.Players))
	for _, player := range state.Players {
		sortedPlayers = append(sortedPlayers, player)
	}
	sort.Slice(sortedPlayers, func(i, j int) bool {
		return sortedPlayers[i].Name < sortedPlayers[j].Name
	})

	row := 1
	for _, player := range sortedPlayers {
		a.playerList.SetCell(row, 0, tview.NewTableCell(player.Name))
		a.playerList.SetCell(row, 1, tview.NewTableCell(money(state, player.Cash)))

		if player.Income > 0 {
			a.playerList.SetCell(row, 2, tview.NewTableCell("+"+money(state, player.Income)).SetTextColor(tcell.ColorGreen))
		} else {
			a.playerList.SetCell(row, 2, tview.NewTableCell("-"))
		}

		// Build shares string
		var shares []string
		for _, share := range state.Shares {
			if share.Owner == player.Name && share.Count > 0 {
				shares = append(shares, fmt.Sprintf("%sx%d", share.Company, share.Count))
			}
		}
		if len(shares) > 0 {
			a.playerList.SetCell(row, 3, tview.NewTableCell(strings.Join(shares, ", ")))
		} else {
			a.playerList.SetCell(row, 3, tview.NewTableCell("-"))
		}

		row++
	}

	// Update company list
	a.companyList.Clear()
	a.companyList.SetCell(0, 0, tview.NewTableCell("NAME").SetTextColor(tcell.ColorYellow).SetAttributes(tcell.AttrBold))
	a.companyList.SetCell(0, 1, tview.NewTableCell("SIZE").SetTextColor(tcell.ColorYellow).SetAttributes(tcell.AttrBold))
	a.companyList.SetCell(0, 2, tview.NewTableCell("PRICE").SetTextColor(tcell.ColorYellow).SetAttributes(tcell.AttrBold))
	a.companyList.SetCell(0, 3, tview.NewTableCell("CASH").SetTextColor(tcell.ColorYellow).SetAttributes(tcell.AttrBold))
	a.companyList.SetCell(0, 4, tview.NewTableCell("SHARES").SetTextColor(tcell.ColorYellow).SetAttributes(tcell.AttrBold))

	row = 1
	names, operating := companiesInOrder(state)
	title := " COMPANIES (by name) "
	if operating {
		title = " COMPANIES (operating order) "
	}
	a.companyList.SetTitle(title)
	if i := slices.Index(names, state.ActiveCompany); state.ActiveCompany != a.shownActive {
		a.shownActive, a.revealRow = state.ActiveCompany, i
	}
	for _, name := range names {
		company := state.Companies[name]
		nameCell := company.Name
		if company.Done {
			nameCell += " ✓"
		}
		a.companyList.SetCell(row, 0, tview.NewTableCell(nameCell))
		a.companyList.SetCell(row, 1, tview.NewTableCell(fmt.Sprintf("%d", company.ShareSize)))
		if company.Value > 0 {
			a.companyList.SetCell(row, 2, tview.NewTableCell(money(state, company.Value)))
		} else {
			a.companyList.SetCell(row, 2, tview.NewTableCell("-"))
		}
		a.companyList.SetCell(row, 3, tview.NewTableCell(money(state, company.Cash)))

		// Build shares string with company-held stock highlighted (IPO for
		// the separate-IPO variants, treasury/self elsewhere).
		var regularShares []string
		var companyShares int
		heldLabel := "SELF"
		if state.Rules().Market.IPOSeparate {
			heldLabel = "IPO"
		}

		for _, shr := range state.Shares {
			if shr.Company == company.Name && shr.Count > 0 {
				if shr.Owner == company.Name || shr.Owner == game.RedeemedOwner {
					companyShares += shr.Count
				} else {
					regularShares = append(regularShares, fmt.Sprintf("%sx%d", shr.Owner, shr.Count))
				}
			}
		}

		var sharesText string
		if len(regularShares) > 0 {
			sharesText = strings.Join(regularShares, ", ")
		}
		if companyShares > 0 {
			if sharesText != "" {
				sharesText += ", "
			}
			sharesText += fmt.Sprintf("[cyan]%sx%d[-]", heldLabel, companyShares)
		}

		if sharesText != "" {
			a.companyList.SetCell(row, 4, tview.NewTableCell(sharesText))
		} else {
			a.companyList.SetCell(row, 4, tview.NewTableCell("-"))
		}

		row++
	}

	// Update status bar
	a.statusBar.SetText(statusText(state, a.wsPort))

	// Broadcast state
	if a.hub != nil {
		a.hub.BroadcastState(state.GameName, state)
	}
}

func (a *App) handleCommand(input string) {
	input = strings.TrimSpace(input)
	if input == "" {
		return
	}

	// Echo command
	a.appendMessage("> "+input, tcell.ColorGray)

	// Parse and execute
	parts := strings.Fields(input)
	if len(parts) == 0 {
		return
	}

	cmd := strings.ToLower(parts[0])

	// Quick commands. `C buys 2 PRR` is about a player or company C.
	quick := cmd
	if len(parts) > 1 && a.service.Knows(parts[0]) {
		quick = ""
	}
	switch quick {
	case "exit":
		a.appendMessage("Returning to game selector...", tcell.ColorYellow)
		a.resetToGameSelector()
		return
	case "quit", "q":
		a.appendMessage("Goodbye!", tcell.ColorGreen)
		a.app.Stop()
		return
	case "undo", "u":
		result := a.service.Undo()
		a.appendResult(result)
		a.refreshData()
		return
	case "help", "h", "?":
		a.showHelp()
		return
	case "colors", "c":
		a.showColorsModal()
		return
	case "qr":
		if len(parts) == 1 {
			a.showJoinModal()
			return
		}
	case "variant", "v":
		// Bare "variant" opens the selector; "variant 18USA" falls through to
		// the parser so the documented direct form works from the TUI too.
		if len(parts) == 1 {
			a.showVariantSelectorModal()
			return
		}
	}

	// Build command. Parsing first keeps entity names that happen to match a
	// verb intact: `<PAR> par 100` / `<F> float ...` still parse as commands.
	command, refusal := a.service.Parse(input)
	if refusal != nil {
		a.appendResult(refusal)
		return
	}
	if command == nil {
		// Bare `float [cash] [size]` / `par [price] [president]` opens the
		// colored-company picker. The user may still type any custom name as
		// `<NAME> float|par ...`; this is assist-only.
		switch cmd {
		case "float", "f":
			a.showCompanyPicker(cmd, strings.Join(parts[1:], " "))
			return
		case "par":
			a.showCompanyPicker("par", strings.Join(parts[1:], " "))
			return
		}
		a.appendMessage("Unknown command. Type 'help' for commands.", tcell.ColorRed)
		return
	}

	// Execute
	result := a.service.Execute(command)
	a.appendResult(result)

	// Passive name assist: a custom name is always allowed, but tell the player
	// which colored corporations are still available. Shared by float (creates
	// a tracker company) and par (opens a market company).
	var assistedName string
	switch command.Type {
	case game.CmdAddCompany:
		assistedName, _ = command.Params["name"].(string)
	case game.CmdSetPar:
		assistedName, _ = command.Params["company"].(string)
	}
	if assistedName != "" {
		a.suggestColoredCompany(assistedName)
	}

	if result.StateChanged {
		a.refreshData()
	}
}

// suggestColoredCompany logs the unfloated colored tickers when a custom float
// or par name is used. It never blocks the command (custom names stay allowed).
func (a *App) suggestColoredCompany(name string) {
	if a.service == nil {
		return
	}
	state := a.service.GetState()
	variant := state.GameVariant
	name = strings.ToUpper(name)
	if !game.HasVariantColors(variant) {
		return // map-less variant: degrade silently
	}
	if _, colored := game.GetCompanyColor(variant, name); colored {
		return
	}

	candidates := game.UnfloatedColoredCompanies(variant, state)
	if len(candidates) == 0 {
		a.appendMessage(fmt.Sprintf("%s is not a colored company — no unfloated colored companies remain", name), tcell.ColorYellow)
		return
	}
	tickers := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		tickers = append(tickers, candidate.Ticker)
	}
	a.appendMessage(fmt.Sprintf("%s is not a colored company — unfloated colored companies: %s",
		name, strings.Join(tickers, ", ")), tcell.ColorYellow)
}

// resetToGameSelector returns to the game selector screen
func (a *App) resetToGameSelector() {
	// Drop the hub's cached snapshot for the game being left: it may be
	// deleted, rewound or renamed afterwards, and late joiners must never
	// see a phantom state.
	if a.hub != nil && a.service != nil {
		if st := a.service.GetState(); st != nil {
			a.hub.Purge(st.GameName)
		}
	}

	// Clear game state. Keep the injected repository and hub: the /ws handler
	// is bound to the original hub's ServeWs (re-registering would panic and
	// the replacement would never be started), and a fresh repository would
	// ignore the configured data directory. Both read/write the data dir on
	// every call, so nothing goes stale by reusing them.
	a.service = nil
	a.gameLoaded = false

	// Rebuild pages with game selector
	pages := tview.NewPages()
	selectorUI := a.createGameSelectorUI(pages)
	pages.AddPage("selector", selectorUI, true, true)

	// Add main page (but don't show it yet)
	a.pages = pages
	a.app.SetRoot(pages, true)
}

func (a *App) createHelpModal() tview.Primitive {
	// Use TextView with color tags for proper syntax highlighting
	// Note: color tags like [aqua] don't consume display space, so alignment is based on visible text only
	helpText := "[yellow::b]18SH Commands[-:-:-]\n\n" +
		"[green]PLAYERS & CASH[-]\n" +
		"  [aqua]player[-] [yellow]NAME CASH[-]          Create player ([aqua]p[-])\n" +
		"  [aqua]remove[-] [yellow]NAME[-]               Remove player\n" +
		"  [yellow]NAME[-] [aqua]cash[-] [yellow]AMOUNT[-]           Adjust cash (relative: [yellow]+/-[-])\n" +
		"  [yellow]FROM[-] [aqua]give[-] [yellow]AMOUNT[-] [aqua]to[-] [yellow]TO[-]   Transfer cash\n" +
		"  [yellow]NAME[-] [aqua]income[-] [yellow]AMOUNT[-]         Set OR income ([aqua]i[-])\n\n" +
		"[green]COMPANIES[-]\n" +
		"  [yellow]NAME[-] [aqua]float[-] [yellow]CASH[-][[yellow]SIZE[-]]   Create/float (market: CASH 0 + par first; bare [aqua]float[-] = picker)\n" +
		"  [yellow]NAME[-] [aqua]par[-] [yellow]PRICE[-] [[yellow]SIZE[-]] [[yellow]PRES[-]]  Par + issue (1830/1889 buy pres cert; bare [aqua]par[-] = picker)\n" +
		"       add [aqua]by[-] [yellow]PLAYER[-] when somebody else started the auction\n" +
		"  [yellow]NAME[-] [aqua]value[-] [yellow]PRICE[-]          Set price ([aqua]val[-], [aqua]v[-]; on the market snaps to a cell)\n" +
		"  [yellow]NAME[-] [aqua]split[-] [yellow]NEWSIZE[-]         Raise share size (not 18USA; market: [aqua]float 0 SIZE[-])\n" +
		"  [yellow]NAME[-] [aqua]done[-]                After its OR actions; no revenue recorded = withhold $0, price left ([aqua]end[-])\n" +
		"  [aqua]close[-] [yellow]NAME[-]                  Close company; a private token closes that private (close BO vs close B&O)\n" +
		"       1846 setup: also records a corporation that is not in this game\n" +
		"  [yellow]NAME[-] [aqua]red[-] / [aqua]unred[-]           Pending liquidation: red moves token to 0l (price $0); unred clears a stray mark\n\n" +
		"[green]PRIVATES[-] (recorded directly — no draft/auction)\n" +
		"  [aqua]buy[-] [[aqua]private[-]] [[yellow]COMPANY[-]] [[yellow]PLAYER[-]]  Buy a private at face value (cheapest if omitted)\n" +
		"  [yellow]PLAYER[-] [aqua]buy[s][-] [[aqua]private[-]] [[yellow]COMPANY[-]] [[yellow]PRICE[-]]  Same, naming the buyer and optional price first\n" +
		"       buyer omitted = the player whose turn it is; add [aqua]by[-] [yellow]STARTER[-] for the auction starter\n" +
		"       1846 draft: name the player; the turn does not move\n" +
		"  [yellow]NAME[-] [aqua]buy[s][-] [[aqua]private[-]] [yellow]PRIVATE PRICE[-]  Company buys a player's private (1830/1889: half–2× face; 1846: $1–list; 1849: 1–2×)\n" +
		"       phases not tracked (1846 I–II, 1830 and 1889 3–4); buyer must be floated with cash\n" +
		"       names: token, printed name or their start, any case, & optional (D&H, dh, Delaware)\n" +
		"       buy and buys mean the same; private right after the verb always means the private\n" +
		"       shared name (1830 B&O, 1889 TR): a count before it means shares, otherwise refused with both lines\n" +
		"  [aqua]closeprivates[-]              Close all closable privates; income leaves the owner once ([aqua]closeprivs[-])\n\n" +
		"[green]SHARES[-] ([yellow]n[-] defaults to 1, [yellow]@price[-] to company value; 1830/1889 IPO buys to par; [yellow]@0[-] = free)\n" +
		"  [yellow]NAME[-] [aqua]buys[-] [[yellow]n[-]] [yellow]CORP[-] [[yellow]@price[-]]   Buy shares ([aqua]buy[-], [aqua]b[-]): ALICE buys 2 PRR @67\n" +
		"  [yellow]NAME[-] [aqua]sells[-] [[yellow]n[-]] [yellow]CORP[-] [[yellow]@price[-]]  Sell shares ([aqua]sell[-], [aqua]s[-])\n" +
		"  [yellow]NAME[-] [aqua]short[-] [yellow]n CORP[-] [[yellow]@price[-]]    Short shares (18USA/trackers)\n" +
		"  [yellow]NAME[-] [aqua]buys[-] [yellow]n CORP[-] [aqua]from[-] [yellow]SRC[-]   Buy unsold stock or pool (SRC = [yellow]CORP[-]/[aqua]IPO[-]/[aqua]treasury[-], or [aqua]BANK[-]/[aqua]POOL[-])\n" +
		"       a number before the company is the share count, after it the price: ALICE buys PRR 2 = 1 share at 2\n" +
		"  [yellow]NAME[-] [aqua]transfer[-] [yellow]n CORP[-] [aqua]to[-] [yellow]P2[-]  Friendly sale (M&A round)\n\n" +
		"[green]REVENUE[-]\n" +
		"  [yellow]NAME[-] [aqua]revenue[-] [yellow]AMT[-] [cyan]DEC[-]    Generate revenue ([aqua]rev[-])\n" +
		"       [cyan]DEC[-] = keep | dividend ([aqua]div[-]/[aqua]d[-]) | half ([aqua]halfdividend[-])\n" +
		"  [yellow]NAME[-] [aqua]dividends[-] [yellow]TOTAL[-]       Pay full dividends ([aqua]div[-], [aqua]d[-])\n" +
		"  [yellow]NAME[-] [aqua]halfdividends[-] [yellow]TOT[-]     Pay half dividends\n\n" +
		"[green]LOANS & LIQUIDATION[-] (18USA)\n" +
		"  [yellow]NAME[-] [aqua]loan[-] [yellow]n[-]               Take [yellow]n[-] loans ($100 each; [aqua]ln[-])\n" +
		"  [yellow]NAME[-] [aqua]repay[-] [yellow]n[-]              Repay [yellow]n[-] loans ([aqua]rep[-])\n" +
		"  [yellow]NAME[-] [aqua]interest[-]                Pay this OR's interest ([aqua]int[-]; shortfall → loans → RED)\n" +
		"  [yellow]NAME[-] [aqua]liquidate[-] [yellow]BID [BUYER][-]  Liquidate a RED/0l corporation ([aqua]liq[-])\n" +
		"  [yellow]NAME[-] [aqua]acquire[-] [yellow]BUYER BID[-]      Acquire a corporation in the gray area ([aqua]acq[-])\n" +
		"       white area: add [aqua]friendly[-] (minimum price x share size)\n" +
		"       add [aqua]repay[-] [yellow]N[-] to pay off N acquired loans at once\n" +
		"       max [yellow]n[-] = share size; shared pool 70 (14x5 / 4+11x6 brackets)\n" +
		"       rate frozen at OR start; loans move price 2 columns left (repay 2 right)\n\n" +
		"[green]M&A[-] (18USA, M&A round)\n" +
		"  [yellow]NAME[-] [aqua]convert[-] [[aqua]loans[-] [yellow]N[-]]         Convert 2→5 or 5→10 (new shares → treasury, price kept)\n" +
		"  [aqua]merge[-] [yellow]A + B [[aqua]by[-] [yellow]P][-]         Merge A into B (merge A B; presidency = largest holder; [aqua]by[-] = initiator)\n\n" +
		"[green]1849 ENGINE[-]\n" +
		"  [aqua]phase[-] [yellow]4H|6H|8H|10H|12H|16H[-]  Move the phase forward (may skip; effects apply)\n" +
		"  [aqua]corporder[-] [yellow]AFG RCS ...[-]       Starting order ([aqua]corporder random[-]; before the first par)\n" +
		"  [aqua]option[-] [yellow]bonds|tokens|electric|fivecorps|lateift on|off[-]   Before the first par\n" +
		"  [yellow]NAME[-] [aqua]par[-] [yellow]PRICE PRESIDENT[-]     20% president cert; twice par in cash (RSA pays)\n" +
		"  [yellow]NAME[-] [aqua]issue[-] [yellow]n[-] / [aqua]redeem[-] [yellow]n[-]   From the 2nd turn: sell own stock / buy back (once a turn)\n" +
		"  [yellow]NAME[-] [aqua]buy[s][-] [[aqua]private[-]] [yellow]PRIVATE PRICE[-]  Company buys a player's private (6H–12H, 1–2× value)\n" +
		"  [yellow]NAME[-] [aqua]buys token[-] [yellow]CORP PRICE[-]     Station token (option tokens, from 6H, once a turn)\n" +
		"  [yellow]NAME[-] [aqua]etoken[-]                 E-token (option electric + bonds + tokens, from 12H)\n" +
		"  [yellow]NAME[-] [aqua]loan 1[-] / [aqua]repay 1[-]       Bond of $500 (option bonds, from 8H; $50 interest per OR)\n" +
		"  [aqua]lastcert[-] [yellow]CORP HOLDER[-]          Move the 20% last certificate (player, POOL or the company)\n" +
		"  [aqua]close[-] [yellow]RSA[-]                    Close a private; [aqua]close[-] [yellow]CORP[-] closes a company\n" +
		"  [aqua]bankrupt[-] [yellow]CORP[-] / [yellow]PLAYER[-] [aqua]rescue[-]   President cash → company, company closes; rescue +$500 (−$750 score)\n" +
		"       company at 0 closes; one that reached 377 ends after it operates; closed company restarts next SR\n\n" +
		"[green]1860 ENGINE[-]\n" +
		"  [aqua]buy[-] [yellow]PRIVATE PLAYER[-] [[yellow]PRICE[-]]   Auction: PRICE is value + bid (from £5); later: from the bank at its value\n" +
		"  [yellow]NAME[-] [aqua]par[-] [yellow]PRICE PLAYER[-] [[aqua]bid[-] [yellow]N[-]]   Director's certificate, twice par; bid only in the auction (C&N, IOW)\n" +
		"  [yellow]PLAYER[-] [aqua]buys[-] [yellow]1 CO[-] [aqua]from[-] [yellow]IPO|POOL[-]   One certificate a turn: IPO at par, pool at the price\n" +
		"  [yellow]PLAYER[-] [aqua]sells[-] [yellow]n CO[-]            All shares of a company at once; half price without a train\n" +
		"  [yellow]PLAYER[-] [aqua]exchange[-] [yellow]PRIVATE[-]         Private for its reserved share; no action. [yellow]PLAYER[-] [aqua]sells[-] [yellow]PRIVATE[-] = value − £30\n" +
		"  [yellow]NAME[-] [aqua]revenue[-] [yellow]N[-] [aqua]keep|dividend[-] [[aqua]subsidy[-] [yellow]N[-]]   subsidy = £10 per halt, always to the company\n" +
		"  [yellow]NAME[-] [aqua]train[-] [yellow]2+1[-]               From the bank; [yellow]NAME[-] [aqua]train[-] [yellow]3+2 250[-] [aqua]from[-] [yellow]CO[-] = from a company\n" +
		"  [yellow]NAME[-] [aqua]discard[-] [yellow]2+1[-]             Return a train over the limit at the start of the turn\n" +
		"  [yellow]NAME[-] [aqua]done[-] [[aqua]noroute[-]]            No train = insolvent, unless it has no route; must buy when it can pay\n" +
		"  [aqua]option[-] [yellow]fullvalue|anyorder|two7|notrainlimit|originallease|simplelease on|off[-]   Before the auction\n" +
		"       phases, rust, limits, bankruptcy, Southern Railway, nationalisation and closures are automatic; C&N cash -60 pays terrain and bases\n\n" +
		"[green]1862 ENGINE[-]\n" +
		"  [yellow]NAME[-] [aqua]par[-] [yellow]PRICE PRESIDENT [[bid N] | unchartered][-]\n" +
		"       chartered on a p cell with optional Parliament bid; unchartered on r/p cells\n" +
		"  [yellow]NAME[-] [aqua]tokens[-] [yellow]N[-]              Unchartered tokens at float (2–7, £40 each)\n" +
		"  [yellow]NAME[-] [aqua]trainless[-]                 Train / no train: half-value shares (a new company has none; revenue above 0 clears it)\n" +
		"  [yellow]NAME[-] [aqua]hudson[-] [yellow]REVENUE[-]        G Hudson Manoeuvre (revenue + treasury delta)\n" +
		"  [yellow]NAME[-] [aqua]sells[-] [yellow]n CORP @PRICE flat[-]  Off-market sale (no price move)\n" +
		"  [yellow]NAME[-] [aqua]refinance[-] [yellow][sell|redeem H...][-]   Refinance exchange (half shares back, 10×original par)\n" +
		"  [aqua]merge[-] [yellow]A + B [norun] [by P] [sell|redeem H...][-]  Merge into B; B continues if A was active and B has not operated; norun = acquisition, B is done; operating rounds only; option choices in seat order\n" +
		"  [aqua]buys[-] [yellow]from CO[-]                   Chartered IPO at par (bank) or redeemed at market (company); @price picks, IPO first\n" +
		"  [aqua]lner[-]                         Form the LNER (IPO→pool, cert limit, final OR set)\n" +
		"  [yellow]NAME[-] [aqua]bankrupt[-] / [aqua]close[-] [yellow]NAME[-]   Pay holders and restart / delete company\n" +
		"  [aqua]next[-] [yellow]SR|OR[-]                   Stock round / operating round transition\n\n" +
		"[green]GAME FLOW & SETTINGS[-]\n" +
		"  [aqua]next[-] [yellow]SR|OR|MA[-]              Advance round (AR/draft retired — record results directly)\n" +
		"  [yellow]PLAYER[-] [aqua]pass[-]              Pass in the stock round (bare [aqua]pass[-] = whose turn it is; bare [aqua]done[-] = the active company)\n" +
		"  [aqua]order[-] [yellow]P1 P2 ...[-]             Set stock-round rotation ([aqua]turnorder[-]; every player once)\n" +
		"  [aqua]banksize[-] [yellow]AMOUNT[-]             Set bank size\n" +
		"  [aqua]rounding[-] [yellow]default|up|1837[-]    Dividend rounding\n" +
		"  [aqua]sharestobank[-] [yellow]on|off[-]         New stock: on = bank, off = treasury (trackers)\n" +
		"  [aqua]companycredits[-]             Toggle: on = company cash not counted in bank\n" +
		"  [aqua]undo[-]                       Undo last command ([aqua]u[-])\n" +
		"  [aqua]end_game[-]                   Finish game and score\n\n" +
		"[green]NAVIGATION[-]\n" +
		"  [yellow]↑[-]/[yellow]↓[-] arrow keys           Recall command history (last 50)\n" +
		"  [yellow]PgUp[-]/[yellow]PgDn[-]                   Scroll the lists when rows are hidden\n" +
		"  [yellow]F1[-] or [yellow]?[-] or [aqua]help[-]              Show/hide help\n" +
		"  [yellow]ESC[-]                         Close help\n" +
		"  [aqua]qr[-]                          QR code to open the game on a phone\n" +
		"  [aqua]colors[-] or [aqua]c[-]                  Show company colors\n" +
		"  [aqua]variant[-] [[yellow]NAME[-]]              Change variant (e.g. 18USA; [aqua]v[-] = picker)\n" +
		"  [yellow]exit[-]                        Return to game selector\n" +
		"  [yellow]quit[-] [yellow]/[-] [yellow]q[-]                     Quit TUI"

	textView := tview.NewTextView().
		SetText(helpText).
		SetScrollable(true).
		SetDynamicColors(true).
		SetWrap(false)
	textView.SetBorder(true).SetTitle(" HELP (↑/↓ scroll, ESC to close) ")
	a.helpView = textView

	// Fill the available height (one-row margins) instead of a fixed 40 rows:
	// taller terminals show more of the reference at once and the TextView
	// scrolls internally when the content exceeds the screen, so every line
	// stays reachable by keyboard.
	modal := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 1, 0, false).
		AddItem(textView, 0, 1, true).
		AddItem(nil, 1, 0, false)

	// Center the modal on screen - make it wider
	return tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(modal, 90, 1, true).
		AddItem(nil, 0, 1, false)
}

// isHelpVisible reports whether the help overlay is the front page.
func (a *App) isHelpVisible() bool {
	if a.pages == nil {
		return false
	}
	name, _ := a.pages.GetFrontPage()
	return name == "help"
}

// showHelp opens the help overlay and gives it keyboard focus so arrow keys,
// PageUp/PageDown and Home/End scroll the command reference.
func (a *App) showHelp() {
	if a.helpView == nil || a.pages == nil || !a.pages.HasPage("help") || a.isHelpVisible() {
		return
	}
	a.helpReturnFocus = a.app.GetFocus()
	a.pages.ShowPage("help")
	a.app.SetFocus(a.helpView)
}

// closeHelp hides the help overlay and restores the focus it interrupted
// (normally the command input), so typing and command-history recall resume.
func (a *App) closeHelp() {
	if !a.isHelpVisible() {
		return
	}
	a.pages.HidePage("help")
	target := a.helpReturnFocus
	a.helpReturnFocus = nil
	if target == nil && a.gameLoaded {
		target = a.inputField
	}
	if target != nil {
		a.app.SetFocus(target)
	}
}

// toggleHelp shows or hides the help overlay (F1).
func (a *App) toggleHelp() {
	if a.isHelpVisible() {
		a.closeHelp()
		return
	}
	a.showHelp()
}

// companyPickerPage is the tview page name of the colored-company picker.
const companyPickerPage = "companypicker"

// showCompanyPicker opens the colored-company picker for a bare company verb
// (float or par). args preserves whatever the user typed after the verb (e.g.
// "600 10" or "100 ALICE") so the completion can be `<TICKER> <verb> <args>`.
// It never executes the command and never blocks a custom name.
func (a *App) showCompanyPicker(verb, args string) {
	if a.service == nil || a.pages == nil || a.inputField == nil || a.isCompanyPickerVisible() {
		return
	}

	state := a.service.GetState()
	a.companyPickerItems = game.UnfloatedColoredCompanies(state.GameVariant, state)
	a.companyPickerQuery = ""
	a.companyPickerVerb = strings.ToLower(strings.TrimSpace(verb))
	a.companyPickerArgs = strings.TrimSpace(args)
	a.companyPickerOriginal = a.inputField.GetText()
	a.companyPickerReturnFocus = a.app.GetFocus()

	header := tview.NewTextView().SetDynamicColors(true)
	list := tview.NewList().
		ShowSecondaryText(false).
		SetUseStyleTags(true, false).
		SetSelectedFunc(func(index int, mainText, secondaryText string, shortcut rune) {
			filtered := a.filteredCompanyPickerItems()
			if index < 0 || index >= len(filtered) {
				return // empty-state line: Enter is a safe no-op
			}
			a.completeCompanyPicker(filtered[index].Ticker)
		})
	list.SetInputCapture(a.handleCompanyPickerKey)

	a.companyPickerHeader = header
	a.companyPickerList = list
	a.rebuildCompanyPicker()

	modal := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(header, 1, 0, false).
		AddItem(list, 0, 1, true)
	modal.SetBorder(true).
		SetTitle(fmt.Sprintf(" PICK A COMPANY — %s (type to filter, Enter select, ESC cancel) ",
			strings.ToUpper(a.companyPickerDisplayVerb())))

	overlay := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 1, 0, false).
			AddItem(modal, 0, 1, true).
			AddItem(nil, 1, 0, false), 72, 1, true).
		AddItem(nil, 0, 1, false)

	a.pages.AddPage(companyPickerPage, overlay, true, true)
	a.app.SetFocus(list)
}

// companyPickerDisplayVerb returns the canonical verb for human-readable picker
// copy; the short float alias still completes with the token the user typed.
func (a *App) companyPickerDisplayVerb() string {
	if a.companyPickerVerb == "f" {
		return "float"
	}
	return a.companyPickerVerb
}

// isCompanyPickerVisible reports whether the picker overlay is the front page.
func (a *App) isCompanyPickerVisible() bool {
	if a.pages == nil {
		return false
	}
	name, _ := a.pages.GetFrontPage()
	return name == companyPickerPage
}

// filteredCompanyPickerItems applies the type-to-filter ticker prefix.
func (a *App) filteredCompanyPickerItems() []game.ColoredCompany {
	query := strings.ToUpper(a.companyPickerQuery)
	if query == "" {
		return a.companyPickerItems
	}
	out := make([]game.ColoredCompany, 0, len(a.companyPickerItems))
	for _, candidate := range a.companyPickerItems {
		if strings.HasPrefix(strings.ToUpper(candidate.Ticker), query) {
			out = append(out, candidate)
		}
	}
	return out
}

// rebuildCompanyPicker redraws the list for the current filter (and the empty
// state when nothing matches).
func (a *App) rebuildCompanyPicker() {
	if a.companyPickerList == nil {
		return
	}
	a.companyPickerList.Clear()

	filtered := a.filteredCompanyPickerItems()
	if len(filtered) == 0 {
		a.companyPickerList.AddItem(
			fmt.Sprintf("[gray]No colored companies available — type a name after %s to use a custom one[-]",
				a.companyPickerDisplayVerb()),
			"", 0, nil)
	} else {
		for _, candidate := range filtered {
			a.companyPickerList.AddItem(fmt.Sprintf("[%s]████[-]  [white]%s[-]",
				candidate.Color.Background, candidate.Ticker), "", 0, nil)
		}
		a.companyPickerList.SetCurrentItem(0)
	}

	if a.companyPickerHeader != nil {
		a.companyPickerHeader.SetText(fmt.Sprintf("[yellow]Filter:[-] %s", a.companyPickerQuery))
	}
}

// handleCompanyPickerKey implements type-to-filter, backspace and ESC; Up/Down
// and Enter fall through to tview's List navigation/selection.
func (a *App) handleCompanyPickerKey(event *tcell.EventKey) *tcell.EventKey {
	switch event.Key() {
	case tcell.KeyEsc:
		a.cancelCompanyPicker()
		return nil
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if a.companyPickerQuery != "" {
			runes := []rune(a.companyPickerQuery)
			a.companyPickerQuery = string(runes[:len(runes)-1])
			a.rebuildCompanyPicker()
		}
		return nil
	case tcell.KeyRune:
		if event.Modifiers() == tcell.ModNone || event.Modifiers() == tcell.ModShift {
			if r := event.Rune(); r != ' ' {
				a.companyPickerQuery += string(r)
				a.rebuildCompanyPicker()
			}
		}
		return nil
	}
	return event
}

// clearCompanyPicker removes the overlay and its transient state.
func (a *App) clearCompanyPicker() {
	if a.pages != nil {
		a.pages.RemovePage(companyPickerPage)
	}
	a.companyPickerList = nil
	a.companyPickerHeader = nil
	a.companyPickerItems = nil
	a.companyPickerQuery = ""
	a.companyPickerArgs = ""
	a.companyPickerVerb = ""
	a.companyPickerOriginal = ""
}

// completeCompanyPicker prefills the input with `<TICKER> <verb> <args>` and
// returns focus to the input. It deliberately does not execute the command.
func (a *App) completeCompanyPicker(ticker string) {
	if !a.isCompanyPickerVisible() {
		return
	}
	command := ticker + " " + a.companyPickerVerb
	if args := a.companyPickerArgs; args != "" {
		command += " " + args
	}
	a.clearCompanyPicker()
	a.companyPickerReturnFocus = nil
	a.inputField.SetText(command)
	a.app.SetFocus(a.inputField)
}

// cancelCompanyPicker closes the picker, restoring the original input text and
// focus (ESC semantics).
func (a *App) cancelCompanyPicker() {
	if !a.isCompanyPickerVisible() {
		return
	}
	original := a.companyPickerOriginal
	target := a.companyPickerReturnFocus
	a.clearCompanyPicker()
	a.companyPickerReturnFocus = nil
	a.inputField.SetText(original)
	if target == nil {
		target = a.inputField
	}
	a.app.SetFocus(target)
}

// showColorsModal displays a panel showing company colors for the current game variant
func (a *App) showColorsModal() {
	if a.service == nil {
		a.appendMessage("No game loaded", tcell.ColorRed)
		return
	}

	state := a.service.GetState()
	variant := state.GameVariant
	if variant == "" {
		variant = "1846" // Default variant
	}

	colors := game.GetVariantColors(variant)
	if colors == nil {
		a.appendMessage(fmt.Sprintf("No color mappings for variant: %s", variant), tcell.ColorYellow)
		return
	}

	// Build the color list text
	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("[yellow::b]COMPANY COLORS - %s[-:-:-]\n\n", variant))

	// Sort company names for consistent display
	var companies []string
	for name := range colors {
		companies = append(companies, name)
	}
	sort.Strings(companies)

	for _, name := range companies {
		color := colors[name]
		// Show company name, color swatch (using the background color), and text color info
		builder.WriteString(fmt.Sprintf("[white]%-6s[-]  [%s]██████[-]  bg: %s  text: %s\n",
			name, color.Background, color.Background, color.Text))
	}

	builder.WriteString("\n[gray]Press any key or ESC to close[-]")

	textView := tview.NewTextView().
		SetText(builder.String()).
		SetScrollable(true).
		SetDynamicColors(true).
		SetWrap(false)
	textView.SetBorder(true).SetTitle(" Company Colors ")

	// Create a centered text view for better formatting
	colorsView := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(textView, 35, 1, true).
			AddItem(nil, 0, 1, false), 80, 1, true).
		AddItem(nil, 0, 1, false)

	colorsView.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		// Close on any key press
		a.pages.RemovePage("colors")
		return nil
	})

	a.pages.AddPage("colors", colorsView, true, true)
}

// showVariantSelectorModal displays a dropdown to select a new game variant
func (a *App) showVariantSelectorModal() {
	if a.service == nil {
		a.appendMessage("No game loaded", tcell.ColorRed)
		return
	}

	state := a.service.GetState()
	currentVariant := state.GameVariant
	if currentVariant == "" {
		currentVariant = "1846"
	}

	// Find current index
	currentIndex := 0
	for i, v := range gameVariants {
		if v == currentVariant {
			currentIndex = i
			break
		}
	}

	selectedIndex := currentIndex

	variantDropDown := tview.NewDropDown().
		SetLabel("Select variant: ").
		SetOptions(gameVariants, func(option string, index int) {
			selectedIndex = index
		}).
		SetCurrentOption(currentIndex)

	form := tview.NewForm().
		AddFormItem(variantDropDown).
		AddButton("Confirm", func() {
			newVariant := gameVariants[selectedIndex]
			if newVariant != currentVariant {
				// Execute the variant change command
				parts := []string{"variant", newVariant}
				command := game.ParseCommandParts(parts)
				if command != nil {
					result := a.service.Execute(command)
					a.appendResult(result)
					if result.StateChanged {
						a.refreshData()
					}
				}
			}
			a.pages.RemovePage("variantselect")
		}).
		AddButton("Cancel", func() {
			a.pages.RemovePage("variantselect")
		})

	form.SetBorder(true).SetTitle(fmt.Sprintf(" SELECT VARIANT (current: %s) ", currentVariant))

	// Center the form
	flex := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(form, 10, 1, true).
			AddItem(nil, 0, 1, false), 60, 1, true).
		AddItem(nil, 0, 1, false)

	a.pages.AddPage("variantselect", flex, true, true)
}

func (a *App) appendMessage(text string, color tcell.Color) {
	colorTag := ""
	switch color {
	case tcell.ColorGreen:
		colorTag = "[green]"
	case tcell.ColorRed:
		colorTag = "[red]"
	case tcell.ColorGray, tcell.ColorDarkGray:
		colorTag = "[gray]"
	case tcell.ColorYellow:
		colorTag = "[yellow]"
	default:
		colorTag = "[white]"
	}

	fmt.Fprintf(a.messageLog, "%s%s[-]\n", colorTag, text)
	a.messageLog.ScrollToEnd()
}

// appendResult prints the command's main message and, underneath it, its side
// effects as gray footnote lines. The backend keeps the main text to the action
// itself and reports consequences as effects; the TUI mirrors that split.
func (a *App) appendResult(result *game.Result) {
	a.appendMessage(result.Message, a.resultColor(result))
	for _, effect := range result.Effects {
		a.appendMessage("  · "+effect, tcell.ColorGray)
	}
}

func (a *App) resultColor(result *game.Result) tcell.Color {
	if result.Success {
		return tcell.ColorGreen
	}
	return tcell.ColorRed
}

// navigateHistory moves through command history with Up/Down arrows
// direction: -1 for up (older), +1 for down (newer)
// returns true if navigation was performed
func (a *App) navigateHistory(direction int) bool {
	if len(a.commandHistory) == 0 {
		return false
	}

	if a.historyIndex == -1 {
		// Start navigating from current position
		if direction < 0 {
			// Going up - start from end
			a.historyIndex = len(a.commandHistory) - 1
		} else {
			// Going down but not in history mode - do nothing
			return false
		}
	} else {
		a.historyIndex += direction
	}

	// Boundary check
	if a.historyIndex < 0 {
		a.historyIndex = 0
		return false
	}
	if a.historyIndex >= len(a.commandHistory) {
		// Beyond end - clear input and exit history mode
		a.historyIndex = -1
		a.inputField.SetText("")
		return true
	}

	// Set text (cursor automatically moves to end)
	cmd := a.commandHistory[a.historyIndex]
	a.inputField.SetText(cmd)
	return true
}
