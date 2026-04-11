# 18sh-reborn

A modern 18xx game tracking application with a Go TUI backend and SvelteKit web frontend. Track cash, shares, dividends, and company values with real-time WebSocket updates.

```
┌─────────────────┐       WebSocket        ┌─────────────────┐
│  Go TUI Backend │◄────── (state) ───────►│  SvelteKit      │
│                 │                        │  Web Frontend   │
│ - Command input │                        │                 │
│ - Game logic    │                        │ - Display only  │
│ - WebSocket srv │                        │ - Real-time     │
│ - JSON storage  │                        │   updates       │
└─────────────────┘                        └─────────────────┘
```

## Features

### TUI Backend (Go)
- **Interactive terminal interface** with tview
- **Full 18xx command set**: players, companies, shares, cash, dividends
- **Company color schemes** for 7 game variants (1846, 18USA, 18Mex, 1849, 1862, 1830, 1889 Shikkoku)
- **Revenue commands** with keep/dividend/half strategies
- **Share operations**: buy, sell, short, split
- **Undo history** with unlimited snapshots for reverting mistakes
- **Command history** with arrow key navigation (last 50 commands)
- **JSON persistence** to `data/` directory
- **Variable share sizes**: Support for 5-share, 10-share, and custom companies
- **Half dividends** with multiple rounding methods (default, up, 1837)

### Frontend (Web Display)
- **Real-time updates** via WebSocket connection
- **Player view**: Cash, income, share values, net worth
- **Company view**: Share prices, treasury, ownership percentages
- **Company cards** with game-specific color schemes
- **Holdings table**: Detailed share ownership breakdown
- **Auto-reconnect** on connection interruptions
- **Mobile responsive** design for phones, tablets, and desktops

## Quick Start

```bash
# Start with game selector
./start.sh

# Start with specific game
./start.sh MyGame
```

The TUI will start with the frontend automatically launching on http://localhost:5173.

## Installation

### Prerequisites
- Go 1.21+ (for backend)
- Node.js 18+ (for frontend)
- npm or yarn

### Backend Setup

```bash
cd backend-go
make build
```

This will compile the TUI binary to `backend-go/bin/tui`.

### Frontend Setup

```bash
cd frontend
npm install
npm run build
```

## Usage

### Starting the Application

```bash
# Start with game selector (recommended)
./start.sh

# Start with specific game
./start.sh MyGame

# Start with specific game and variant
./start.sh MyGame --variant 18USA
```

### TUI Commands

#### Players
```
player Alice 600           # Create player with $600
p Bob 600                  # Short form
remove Alice              # Remove player
```

#### Companies
```
PRR float 0 10            # Float PRR as 10-share company
PRR float 500             # Float with default 10 shares
B&O float 0 5             # Float as 5-share company
PRR value 100             # Set PRR share price to $100
PRR val 100               # Short form
PRR split 20              # Increase share size from 10 to 20
close B&O                 # Close company
```

#### Shares
```
Alice buys 2 PRR @100     # Buy 2 PRR shares at $100
Alice b 2 PRR @100        # Short form
Alice buys PRR            # Buy 1 share at current value
Alice buys 2 PRR from PRR # Buy from company treasury
Bob sells 1 PRR @120      # Sell 1 share at $120
Bob s 2 PRR               # Sell 2 shares at current value
Charlie short 1 PRR @100  # Short 1 PRR share
```

#### Cash & Transfers
```
Alice cash 100            # Give Alice $100
Alice cash -50            # Take $50 from Alice
PRR give 100 to Alice     # Company pays Alice $100
```

#### Income & Revenue
```
PRR income 20             # Set PRR's operating income
Alice income 100          # Set player's private income
PRR revenue 200 keep      # Keep all revenue (growth strategy)
PRR revenue 200 dividend  # Pay full dividends
PRR revenue 200 div       # Short form
PRR revenue 200 d         # Short form
PRR revenue 200 half      # Half dividend strategy
PRR revenue 200 h         # Short form
PRR dividends 200         # Legacy: pay full dividends
PRR halfdividends 200     # Legacy: pay half dividends
```

#### Game Flow
```
next OR                   # Move to next Operating Round
next SR                   # Move to next Stock Round
undo                      # Undo last command
u                         # Short form
```

#### Settings
```
banksize 12000            # Set bank size to $12,000
rounding 1837             # Set rounding method (default/up/1837)
sharestobank on           # New shares go to bank pool
sharestobank off          # New shares go to company treasury
companycredits            # Toggle company credits mode
```

#### Game Variants & Colors
```
variant                   # Open variant selector
v                         # Short form
variant 18USA             # Directly set to 18USA
colors                    # Show company color palette
c                         # Short form
```

#### Navigation
```
↑ / ↓                     # Navigate command history (last 50)
F1 or ? or help           # Show/hide help
ESC                       # Close help or modals
exit                      # Return to game selector
quit or q                 # Quit TUI
```

## Supported Game Variants

Each variant provides unique company color schemes for the frontend display:

| Variant | Description | Sample Companies |
|---------|-------------|------------------|
| **1846** | Grand Rails (Eastern US) | GT, PRR, B&O, ERIE, IC, C&O, NYC |
| **18USA** | USA Tour | CO, GNR, MKTR, SPR, MPR, ATSF, NPR, UPR, ... |
| **18Mex** | Mexican Railway | NRM, CPR, PR, MCR, MR, SPRM, TMR, URY, ... |
| **1849** | Sardinia | AFG, ATA, CTL, IFT, RCS, SFA |
| **1862** | Railway Mania | LH, NB, WVR, YN, LE, ESR, LD, ECR, EUR, ... |
| **1830** | Private Railway | PRR, NYC, C&O, B&O, IC, CPR, NYNH, LV, ERIE |
| **1889 Shikkoku** | Shikkoku (Japan) | SAN, IYO, TAKA, TER, TKR, AWA, UWA |

## Commands Reference

| Command | Description | Example |
|---------|-------------|---------|
| `player NAME CASH` (`p`) | Create player | `Alice player 600` |
| `remove NAME` | Remove player | `remove Alice` |
| `NAME float CASH [SIZE]` | Float company | `PRR float 0 10` |
| `close NAME` | Close company | `close PRR` |
| `NAME value PRICE` (`val`, `v`) | Set share price | `PRR value 100` |
| `NAME split NEWSIZE` | Increase share size | `PRR split 20` |
| `NAME cash AMOUNT` | Adjust cash | `Alice cash 100` |
| `FROM give AMOUNT to TO` | Transfer cash | `PRR give 100 to Alice` |
| `BUYER buys [n] CO [@price] [from SRC]` | Buy shares | `Alice buys 2 PRR @100 from PRR` |
| `SELLER sells [n] CO [@price]` | Sell shares | `Bob sells 1 PRR @120` |
| `PLAYER short n CO [@price]` | Short shares | `Charlie short 1 PRR @100` |
| `CO revenue AMT DECISION` | Generate revenue | `PRR revenue 200 keep` |
| `CO dividends TOTAL` | Pay full dividends | `PRR dividends 200` |
| `CO halfdividends TOTAL` | Pay half dividends | `PRR halfdividends 200` |
| `ENTITY income AMOUNT` | Set OR income | `PRR income 20` |
| `next SR\|OR` | Advance round | `next OR` |
| `undo` (`u`) | Undo last command | `undo` |
| `banksize AMOUNT` | Set bank size | `banksize 12000` |
| `rounding METHOD` | Set rounding | `rounding 1837` |
| `companycredits` | Toggle company credits | `companycredits` |
| `sharestobank on\|off` | Configure share destination | `sharestobank off` |
| `variant [NAME]` | Set/change game variant | `variant 18USA` |
| `colors` (`c`) | Show company colors | `colors` |

## Testing

### Unit Tests
```bash
./test.sh
```
Runs all Go backend tests.

### Integration Tests
```bash
./test_integration.sh
```
Tests WebSocket connectivity and frontend serving.

### Manual Testing
```bash
cd backend-go
go test ./internal/testing/... -v
```

## Project Structure

```
.
├── backend-go/           # Go TUI Backend
│   ├── cmd/
│   │   ├── tui/         # TUI application entry
│   │   └── server/      # WebSocket-only server
│   ├── internal/
│   │   ├── application/ # Game service logic
│   │   ├── domain/      # Entities & game state
│   │   ├── infrastructure/  # Persistence, WebSocket
│   │   ├── testing/     # Unit tests
│   │   └── ui/tui/     # Terminal UI (tview)
│   ├── bin/             # Compiled binaries
│   ├── data/            # Saved games
│   ├── logs/            # Application logs
│   ├── Makefile        # Build commands
│   ├── go.mod          # Go module
│   └── go.sum          # Go dependencies
├── backend/             # Node.js legacy backend (deprecated)
├── frontend/           # SvelteKit Web Frontend
│   ├── src/
│   │   ├── routes/      # SvelteKit pages
│   │   └── lib/         # Components, stores, WebSocket
│   ├── package.json
│   └── svelte.config.js
├── data/               # Game data storage
├── logs/               # Log files
├── start.sh           # Full-stack launcher
├── test.sh            # Test runner
├── test_integration.sh # Integration tests
└── README.md          # This file
```

## WebSocket Protocol

The backend broadcasts game state via WebSocket at `ws://localhost:8080/ws?game=<name>`.

### Message Format
```json
{
  "type": "state",
  "payload": {
    "gameName": "mygame",
    "gameVariant": "18USA",
    "players": {
      "ALICE": { "name": "ALICE", "cash": 500, "income": 20, "color": "#E57373" }
    },
    "companies": {
      "PRR": { "name": "PRR", "cash": 1000, "value": 100, "shareSize": 10, "income": 30, "lastRevenue": 200 }
    },
    "shares": [
      { "owner": "ALICE", "company": "PRR", "count": 2 },
      { "owner": "PRR", "company": "PRR", "count": 8 }
    ],
    "bankSize": 12000,
    "currency": "$",
    "round": "OR",
    "roundNumber": 3,
    "roundingMethod": "1837",
    "companyCredits": true,
    "sharesToBank": false
  }
}
```

## Development

### Backend Development
```bash
cd backend-go
make build        # Build binaries
make run          # Run TUI
make test         # Run tests
```

### Frontend Development
```bash
cd frontend
npm run dev       # Dev server with HMR
npm run check     # Type-check Svelte files
npm run build     # Production build
npm run test      # Playwright e2e tests
```

## Troubleshooting

### Backend won't start
- Check if port 8080 is in use: `lsof -i :8080`
- Try a different port: `./start.sh MyGame` then use `./bin/tui -game MyGame -ws 9000`

### Frontend can't connect
- Ensure backend is running
- Check game name matches in URL: `http://localhost:5173/?game=MyGame`
- Verify WebSocket URL: `ws://localhost:8080/ws?game=MyGame`

### Undo not working
- Must have at least one command in history
- History is cleared when loading a different game

### Company colors not showing
- Check variant is set: `variant` command shows current
- Change variant: `variant 1846` (or other supported variant)
- Frontend receives colors automatically via WebSocket

## License

MIT

## Credits

Inspired by [18SH](https://github.com/msaari/18sh) by Mikko Saari.
