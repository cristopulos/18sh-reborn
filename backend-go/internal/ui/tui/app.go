package tui

import (
	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/entity"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/logger"
	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/infrastructure/websocket"
	"fmt"
	"net/http"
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
	playerList   *tview.Table
	companyList  *tview.Table
	messageLog   *tview.TextView
	statusBar    *tview.TextView
	inputField   *tview.InputField
	auctionPanel *tview.TextView
	pages        *tview.Pages
	mainLayout   *tview.Flex // Reference to main layout for dynamic resizing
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
	// Start HTTP server for WebSocket connections
	if a.hub != nil && a.wsPort > 0 {
		http.HandleFunc("/ws", a.hub.ServeWs)
		go func() {
			addr := fmt.Sprintf(":%d", a.wsPort)
			logger.Printf("[HTTP] Starting WebSocket server on port %d", a.wsPort)
			if err := http.ListenAndServe(addr, nil); err != nil {
				logger.Printf("[HTTP] WebSocket server error: %v", err)
			}
		}()
	}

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
	// Start HTTP server for WebSocket connections
	if a.hub != nil && a.wsPort > 0 {
		http.HandleFunc("/ws", a.hub.ServeWs)
		go func() {
			addr := fmt.Sprintf(":%d", a.wsPort)
			logger.Printf("[HTTP] Starting WebSocket server on port %d", a.wsPort)
			if err := http.ListenAndServe(addr, nil); err != nil {
				logger.Printf("[HTTP] WebSocket server error: %v", err)
			}
		}()
	}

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

	// Create auction panel (hidden by default)
	a.auctionPanel = tview.NewTextView().
		SetDynamicColors(true).
		SetScrollable(true).
		SetWrap(false)
	a.auctionPanel.SetTitle(" AUCTION ").SetBorder(true)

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

	// Layout: Top row with player and company lists side by side
	topFlex := tview.NewFlex().
		AddItem(a.playerList, 0, 1, false).
		AddItem(a.companyList, 0, 1, false)

	// Layout: Main vertical layout with auction panel (hidden initially)
	a.mainLayout = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(topFlex, 10, 0, false).
		AddItem(a.auctionPanel, 0, 0, false). // Initially hidden (0 height, 0 proportion)
		AddItem(a.messageLog, 0, 1, false).
		AddItem(a.statusBar, 1, 0, false).
		AddItem(a.inputField, 1, 0, true)

	// Add main UI and help modal to existing pages
	a.pages.AddPage("main", a.mainLayout, true, true).
		AddPage("help", a.createHelpModal(), true, false)

	// Global key bindings
	a.app.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyCtrlC:
			a.app.Stop()
			return nil
		case tcell.KeyF1:
			a.pages.ShowPage("help")
			return nil
		case tcell.KeyEsc:
			a.pages.HidePage("help")
			return nil
		case tcell.KeyUp:
			// Navigate to previous command in history
			if a.navigateHistory(-1) {
				return nil
			}
		case tcell.KeyDown:
			// Navigate to next command in history
			if a.navigateHistory(1) {
				return nil
			}
		}
		return event
	})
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
		a.playerList.SetCell(row, 1, tview.NewTableCell(fmt.Sprintf("$%d", player.Cash)))

		if player.Income > 0 {
			a.playerList.SetCell(row, 2, tview.NewTableCell(fmt.Sprintf("+$%d", player.Income)).SetTextColor(tcell.ColorGreen))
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
	for _, company := range state.Companies {
		a.companyList.SetCell(row, 0, tview.NewTableCell(company.Name))
		a.companyList.SetCell(row, 1, tview.NewTableCell(fmt.Sprintf("%d", company.ShareSize)))
		if company.Value > 0 {
			a.companyList.SetCell(row, 2, tview.NewTableCell(fmt.Sprintf("$%d", company.Value)))
		} else {
			a.companyList.SetCell(row, 2, tview.NewTableCell("-"))
		}
		a.companyList.SetCell(row, 3, tview.NewTableCell(fmt.Sprintf("$%d", company.Cash)))

		// Build shares string with treasury highlighted
		var regularShares []string
		var treasuryShares int

		for _, shr := range state.Shares {
			if shr.Company == company.Name && shr.Count > 0 {
				if shr.Owner == company.Name {
					treasuryShares += shr.Count
				} else {
					regularShares = append(regularShares, fmt.Sprintf("%sx%d", shr.Owner, shr.Count))
				}
			}
		}

		var sharesText string
		if len(regularShares) > 0 {
			sharesText = strings.Join(regularShares, ", ")
		}
		if treasuryShares > 0 {
			if sharesText != "" {
				sharesText += ", "
			}
			sharesText += fmt.Sprintf("[cyan]SELFx%d[-]", treasuryShares)
		}

		if sharesText != "" {
			a.companyList.SetCell(row, 4, tview.NewTableCell(sharesText))
		} else {
			a.companyList.SetCell(row, 4, tview.NewTableCell("-"))
		}

		row++
	}

	// Update status bar
	bank := state.GetBankRemaining()
	sharesMode := "SB:OFF"
	if state.SharesToBank {
		sharesMode = "SB:ON"
	}
	status := fmt.Sprintf(" %s%d | Bank: %s%d | %dP %dC | %s | WS: %d",
		state.Round, state.RoundNumber,
		state.Currency, bank,
		len(state.Players), len(state.Companies),
		sharesMode,
		a.wsPort)
	a.statusBar.SetText(status)

	// Update auction panel
	a.updateAuctionPanel(state)

	// Broadcast state
	if a.hub != nil {
		a.hub.BroadcastState(state.GameName, state)
	}
}

func (a *App) updateAuctionPanel(state *game.State) {
	// Check if auction is active
	if state.Auction == nil || !state.Auction.Active {
		// Hide auction panel by setting size to 0
		a.mainLayout.ResizeItem(a.auctionPanel, 0, 0)
		a.auctionPanel.Clear()
		return
	}

	// Show auction panel - set fixed height based on content (about 15 rows)
	a.mainLayout.ResizeItem(a.auctionPanel, 15, 0)

	var builder strings.Builder

	// Header: Status, Turn, Priority
	auction := state.Auction
	statusColor := "green"
	if auction.Status == game.AuctionPaused {
		statusColor = "yellow"
	}

	currentPlayer := ""
	if len(state.TurnOrder) > 0 && auction.TurnIndex < len(state.TurnOrder) {
		currentPlayer = state.TurnOrder[auction.TurnIndex]
	}

	builder.WriteString(fmt.Sprintf("[%s]Status: %s[-] | ", statusColor, auction.Status))
	builder.WriteString(fmt.Sprintf("Turn: [yellow]%s[-] | ", currentPlayer))
	builder.WriteString(fmt.Sprintf("Priority: [cyan]%s[-]\n", state.PriorityDeal))

	if auction.StatusMessage != "" {
		builder.WriteString(fmt.Sprintf("[yellow]%s[-]\n", auction.StatusMessage))
	}
	builder.WriteString("\n")

	// Private companies table header
	builder.WriteString("[yellow]COMPANY    FACE    BIDS[-]\n")
	builder.WriteString("─────────────────────────────\n")

	// Sort privates by face value
	sortedPrivates := make([]*game.PrivateCompany, 0, len(auction.Companies))
	for _, c := range auction.Companies {
		sortedPrivates = append(sortedPrivates, c)
	}
	sort.Slice(sortedPrivates, func(i, j int) bool {
		return sortedPrivates[i].FaceValue < sortedPrivates[j].FaceValue
	})

	// Find cheapest unsold with no bids
	cheapestNoBid := auction.GetCheapestUnsoldNoBid()

	// Display each private
	for _, c := range sortedPrivates {
		if c.Owner != "" {
			// Sold - show owner and price
			builder.WriteString(fmt.Sprintf("[gray]%-6s  $%-4d  → %s $%d[-]\n",
				c.Name, c.FaceValue, c.Owner, c.SoldFor))
			continue
		}

		// Unsold - show bids or availability
		bids := auction.Bids[c.Name]
		isCheapest := cheapestNoBid != nil && c.Name == cheapestNoBid.Name

		if len(bids) == 0 {
			// No bids
			if isCheapest {
				builder.WriteString(fmt.Sprintf("[green]%-6s  $%-4d  [CHEAPEST] buy at face[-]\n",
					c.Name, c.FaceValue))
			} else {
				builder.WriteString(fmt.Sprintf("%-6s  $%-4d  no bids\n",
					c.Name, c.FaceValue))
			}
		} else if len(bids) == 1 {
			// Single bid - will auto-resolve
			builder.WriteString(fmt.Sprintf("[cyan]%-6s  $%-4d  %s $%d (auto)[-]\n",
				c.Name, c.FaceValue, bids[0].Player, bids[0].Amount))
		} else {
			// Multiple bids - needs resolution
			var bidStrs []string
			for _, b := range bids {
				bidStrs = append(bidStrs, fmt.Sprintf("%s $%d", b.Player, b.Amount))
			}
			builder.WriteString(fmt.Sprintf("[yellow]%-6s  $%-4d  %s[-]\n",
				c.Name, c.FaceValue, strings.Join(bidStrs, ", ")))
		}
	}

	// Committed cash section
	if len(auction.BidderCash) > 0 {
		hasCommitted := false
		var committedLines []string
		for player, cash := range auction.BidderCash {
			if cash > 0 {
				hasCommitted = true
				committedLines = append(committedLines, fmt.Sprintf("%s $%d", player, cash))
			}
		}
		if hasCommitted {
			builder.WriteString("\n")
			builder.WriteString("[yellow]Committed Cash:[-] ")
			builder.WriteString(strings.Join(committedLines, ", "))
		}
	}

	a.auctionPanel.SetText(builder.String())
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

	// Quick commands
	switch cmd {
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
		a.appendMessage(result.Message, a.resultColor(result))
		a.refreshData()
		return
	case "help", "h", "?":
		a.pages.ShowPage("help")
		return
	case "colors", "c":
		a.showColorsModal()
		return
	case "variant", "v":
		// Bare "variant" opens the selector; "variant 18USA" falls through to
		// the parser so the documented direct form works from the TUI too.
		if len(parts) == 1 {
			a.showVariantSelectorModal()
			return
		}
	}

	// Build command
	command := game.ParseCommandParts(parts)
	if command == nil {
		a.appendMessage("Unknown command. Type 'help' for commands.", tcell.ColorRed)
		return
	}

	// Execute
	result := a.service.Execute(command)
	a.appendMessage(result.Message, a.resultColor(result))

	if result.StateChanged {
		a.refreshData()
	}
}

// resetToGameSelector returns to the game selector screen
func (a *App) resetToGameSelector() {
	// Clear game state
	a.service = nil
	a.gameLoaded = false

	// Create new repository and hub for fresh state
	repo := persistence.NewRepository("data")
	a.repo = repo
	a.hub = websocket.NewHub(repo)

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
		"  [yellow]NAME[-] [aqua]cash[-] [yellow]AMOUNT[-]           Adjust cash ([yellow]+/-[-], relative)\n" +
		"  [yellow]FROM[-] [aqua]give[-] [yellow]AMOUNT[-] [aqua]to[-] [yellow]TO[-]   Transfer cash\n" +
		"  [yellow]NAME[-] [aqua]income[-] [yellow]AMOUNT[-]         Set OR income ([aqua]i[-])\n\n" +
		"[green]COMPANIES[-]\n" +
		"  [yellow]NAME[-] [aqua]float[-] [yellow]CASH[-][[yellow]SIZE[-]]   Float company ([aqua]f[-], default 10)\n" +
		"  [yellow]NAME[-] [aqua]par[-] [yellow]PRICE[-] [[yellow]PRES[-]]    IPO par (market variants)\n" +
		"  [yellow]NAME[-] [aqua]value[-] [yellow]PRICE[-]          Set share price ([aqua]val[-], [aqua]v[-])\n" +
		"  [yellow]NAME[-] [aqua]split[-] [yellow]NEWSIZE[-]         Increase share size\n" +
		"  [aqua]close[-] [yellow]NAME[-]                  Close company\n\n" +
		"[green]SHARES[-] ([yellow]n[-] defaults to 1, [yellow]@price[-] to company value)\n" +
		"  [yellow]NAME[-] [aqua]buys[-][[yellow]n[-]] [yellow]CORP[-][[yellow]@price[-]]     Buy shares ([aqua]b[-])\n" +
		"  [yellow]NAME[-] [aqua]sells[-][[yellow]n[-]] [yellow]CORP[-][[yellow]@price[-]]    Sell shares ([aqua]s[-])\n" +
		"  [yellow]NAME[-] [aqua]short[-] [yellow]n CORP[-][[yellow]@price[-]]       Short shares (18USA/trackers)\n" +
		"  [aqua]from[-] [yellow]SOURCE[-]                  Buy from treasury/IPO\n" +
		"  [yellow]NAME[-] [aqua]transfer[-] [yellow]n CORP[-] [aqua]to[-] [yellow]P2[-]  Friendly sale (M&A)\n\n" +
		"[green]REVENUE[-]\n" +
		"  [yellow]NAME[-] [aqua]revenue[-] [yellow]AMT[-] [cyan]DEC[-]    Generate revenue ([aqua]rev[-])\n" +
		"       [cyan]DEC[-] = keep | dividend ([aqua]div[-]/[aqua]d[-]) | half ([aqua]halfdividend[-])\n" +
		"  [yellow]NAME[-] [aqua]dividends[-] [yellow]TOTAL[-]       Pay full dividends\n" +
		"  [yellow]NAME[-] [aqua]halfdividends[-] [yellow]TOT[-]     Pay half dividends\n\n" +
		"[green]AUCTION & DRAFT[-] (initial private sale / 1846 draft)\n" +
		"  [aqua]set_order[-] [yellow]P1 P2 P3[-]          Set player turn order\n" +
		"  [aqua]start_auction[-]                  Start auction with variant privates\n" +
		"  [aqua]buy[-]                          Buy cheapest private at face value\n" +
		"  [aqua]bid[-] [yellow]AMT COMPANY[-]            Bid on a private (min face+5)\n" +
		"  [aqua]pass[-]                        Pass your turn\n" +
		"  [aqua]resolve[-] [yellow]PLAYER AMT[-]          Resolve paused multi-bid auction\n" +
		"  [aqua]end_auction[-]                 End auction (all must be sold)\n" +
		"  [aqua]force_end_auction[-]           Force end auction (any state)\n" +
		"  [aqua]next[-] [yellow]draft[-]                  Start the 1846 private draft\n" +
		"  [yellow]NAME[-] [aqua]draft[-] [yellow]CARD[-]            Draft a visible private\n\n" +
		"[green]LOANS & LIQUIDATION[-] (18USA)\n" +
		"  [yellow]NAME[-] [aqua]loan[-] [yellow]n[-]               Take [yellow]n[-] loans\n" +
		"  [yellow]NAME[-] [aqua]repay[-] [yellow]n[-]              Repay [yellow]n[-] loans\n" +
		"  [yellow]NAME[-] [aqua]interest[-]                Pay this OR's interest\n" +
		"  [yellow]NAME[-] [aqua]red[-]                     Flag corporation RED\n" +
		"  [yellow]NAME[-] [aqua]liquidate[-]               Liquidate a RED corporation\n\n" +
		"[green]M&A & PHASES[-] (M&A: 18USA)\n" +
		"  [yellow]NAME[-] [aqua]convert[-]                 Convert 2→5 or 5→10 shares\n" +
		"  [aqua]merge[-] [yellow]A + B[-]                 Merge A into B (also: merge A B)\n" +
		"  [aqua]phase[-] [yellow]TOKEN[-]                 Record phase (1830/1846/1889)\n" +
		"       [yellow]TOKEN[-] = [yellow]I-VI[-], [yellow]D[-], or a number\n\n" +
		"[green]GAME FLOW & SETTINGS[-]\n" +
		"  [aqua]next[-] [yellow]SR|OR|MA[-]               Advance round\n" +
		"  [aqua]banksize[-] [yellow]AMOUNT[-]             Set bank size\n" +
		"  [aqua]rounding[-] [yellow]default|up|1837[-]    Dividend rounding\n" +
		"  [aqua]sharestobank[-] [yellow]on|off[-]         Shares to bank/treasury\n" +
		"  [aqua]companycredits[-]             Toggle (affects bank calc)\n" +
		"  [aqua]undo[-]                       Undo last command ([aqua]u[-])\n" +
		"  [aqua]end_game[-]                   Finish game and score\n\n" +
		"[green]NAVIGATION[-]\n" +
		"  [yellow]↑[-]/[yellow]↓[-] arrow keys           Recall command history (last 50)\n" +
		"  [yellow]F1[-] or [yellow]?[-]                  Show/hide help\n" +
		"  [yellow]ESC[-]                         Close help\n" +
		"  [aqua]colors[-] or [aqua]c[-]                  Show company colors\n" +
		"  [aqua]variant[-] or [aqua]v[-]                 Change game variant\n" +
		"  [yellow]exit[-]                        Return to game selector\n" +
		"  [yellow]quit[-] [yellow]/[-] [yellow]q[-]                     Quit TUI"

	textView := tview.NewTextView().
		SetText(helpText).
		SetScrollable(true).
		SetDynamicColors(true).
		SetWrap(false)
	textView.SetBorder(true).SetTitle(" HELP (Press ESC to close) ")

	// Center the modal on screen - make it wider
	return tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(textView, 40, 1, true).
			AddItem(nil, 0, 1, false), 90, 1, true).
		AddItem(nil, 0, 1, false)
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
					a.appendMessage(result.Message, a.resultColor(result))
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
	default:
		colorTag = "[white]"
	}

	fmt.Fprintf(a.messageLog, "%s%s[-]\n", colorTag, text)
	a.messageLog.ScrollToEnd()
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
