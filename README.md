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
- **Company color palettes** for the 7 registered variants: 1830, 1846,
  1889 Shikkoku and 18USA (full rules engines) plus 18Mex, 1849 and 1862
  (tracker profiles with palettes)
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

The grammar is `<entity> <action> <params>` for entity commands plus a set of
global commands. Amounts are integers; `@price` is optional and defaults to the
company's current value.

#### Players
```
player Alice 600          # Create player with $600
p Bob 600                 # Short form
remove Alice              # Remove player
```

#### Companies
```
PRR float 0 10            # Float PRR as a 10-share company with $0
PRR float 500             # Float with the default 10-share size
B&O float 0 5             # Float as a 5-share company
PRR par 100               # 18USA/1830/1846 IPO: par at $100
PRR par 100 Alice         # ... naming Alice president
PRR value 100             # Set share price (tracker variants; val/v)
PRR split 20              # Increase share size from 10 to 20
close B&O                 # Close company
```

#### Shares
```
Alice buys 2 PRR @100     # Buy 2 PRR shares at $100
Alice b 2 PRR @100        # Short form
Alice buys PRR            # Buy 1 share at current value
Alice buys 2 PRR from PRR # Buy from the company's treasury/IPO
Bob sells 1 PRR @120      # Sell 1 share at $120
Bob s 2 PRR               # Sell 2 shares at current value
Charlie short 1 PRR @100  # Short 1 PRR share (18USA/trackers)
Alice transfer 2 PRR to Bob  # Friendly sale (18USA M&A round)
```

#### Cash & Transfers
```
Alice cash +100           # Add $100 to Alice (amount is relative)
Alice cash -50            # Take $50 from Alice
PRR give 100 to Alice     # Company pays Alice $100
```

#### Income & Revenue
```
PRR income 20             # Set PRR's operating income
Alice income 100          # Set player's private income
PRR revenue 200 keep      # Withhold all revenue
PRR revenue 200 dividend  # Pay full dividends (div/d)
PRR revenue 200 half      # Half dividend
PRR dividends 200         # Legacy: pay full dividends
PRR halfdividends 200     # Legacy: pay half dividends (half)
```

#### Loans & Liquidation (18USA)
```
PRR loan 2                # Take 2 loans
PRR repay 1               # Repay 1 loan
PRR interest              # Pay this OR's interest
PRR red                   # Flag the corporation RED
PRR liquidate             # Liquidate a RED corporation
```

#### M&A / Phases / Draft
```
PRR convert               # 2→5 or 5→10 share conversion (18USA M&A round)
merge A + B               # Merge A into B, 18USA (also: merge A B)
phase 3                   # Record phase (I–VI, D; 1830/1846/1889)
next draft                # Start the 1846 private draft
Alice draft CARD          # Draft a private (acting player may omit name)
```

#### Auction (initial private sale)
```
set_order Alice Bob       # Set the buying order
start_auction             # Start the auction (alias: auction)
buy                       # Buy the cheapest unsold private at face value
bid 85 SVN                # Bid on a private (min face value + 5)
pass                      # Pass your turn
resolve Alice 100         # Resolve a paused multi-bid auction
end_auction               # End once every private is sold
force_end_auction         # Abort the auction in any state
```

#### Game Flow
```
next OR                   # Move to next Operating Round
next SR                   # Move to next Stock Round
next MA                   # Move to M&A round (18USA)
undo                      # Undo last command (u)
end_game                  # Finish the game and score (endgame)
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

Every variant registered in `rulesProfileRegistry` (the exact names accepted by
`variant <name>`) has its own company color palette:

| Variant | Rules profile | Sample companies |
|---------|---------------|------------------|
| **1830** | Engine (market grid, cert limits, full capitalization) | PRR, NYC, C&O, B&O, IC, CPR, NYNH, LV, ERIE |
| **1846** | Engine (linear market, private draft, treasury IPO) | GT, PRR, B&O, ERIE, IC, C&O, NYC |
| **1889 Shikkoku** | Engine (market grid, escrow IPO, president's certificate) | AR, IR, SR, KO, TR, KU, UR |
| **18USA** | Engine (linear market, loans, M&A, par menu) | ATSF, B&O, C&O, DRG, GN, IC, KCS, MILW, MKT, MP, NYC, N&W, NP, PRR, SP, SR, SLSF, TP, UP, WP |
| **18Mex** | Tracker (palette + manual tracking, no market engine) | NRM, CPR, PR, MCR, MR, SPRM, TMR, URY, IR, SB, SER |
| **1849** | Tracker (palette + manual tracking, no market engine) | AFG, ATA, CTL, IFT, RCS, SFA |
| **1862** | Tracker (palette + manual tracking, no market engine) | LH, NB, WVR, YN, LE, ESR, LD, ECR, EUR, ENR, FDR, NGC, EH, WSTI, NS, IB, NE, WF, WNR, SVR |

Engine profiles implement automatic market movement, float/par rules,
certificate limits and the optional modules; tracker profiles have no market
model, so prices are set manually with `NAME value PRICE`. Both are fully
playable in the tracker sense. Legacy 1889 tickers (SAN, IYO, TAKA, TER, TKR,
AWA, UWA) remain as aliases so old saves keep their colors.

## Commands Reference

| Command | Description | Example |
|---------|-------------|---------|
| `player NAME CASH` (`p`) | Create player | `player Alice 600` |
| `remove NAME` | Remove player | `remove Alice` |
| `NAME float CASH [SIZE]` (`f`) | Float company | `PRR float 0 10` |
| `close NAME` | Close company | `close PRR` |
| `NAME par PRICE [PRESIDENT]` | IPO par (market variants) | `PRR par 100` |
| `NAME value PRICE` (`val`, `v`) | Set share price (trackers) | `PRR value 100` |
| `NAME split NEWSIZE` | Increase share size | `PRR split 20` |
| `NAME cash AMOUNT` (`c`) | Adjust cash (relative) | `Alice cash +100` |
| `FROM give AMOUNT to TO` | Transfer cash | `PRR give 100 to Alice` |
| `BUYER buys [n] CO [@price] [from SRC]` | Buy shares | `Alice buys 2 PRR @100 from PRR` |
| `SELLER sells [n] CO [@price]` | Sell shares | `Bob sells 1 PRR @120` |
| `PLAYER short n CO [@price]` | Short shares (18USA) | `Charlie short 1 PRR @100` |
| `PLAYER transfer n CO to PLAYER2` | Friendly sale (18USA M&A) | `Alice transfer 2 PRR to Bob` |
| `CO revenue AMT DECISION` | Generate revenue | `PRR revenue 200 keep` |
| `CO dividends TOTAL` (`div`, `d`) | Pay full dividends | `PRR dividends 200` |
| `CO halfdividends TOTAL` (`half`) | Pay half dividends | `PRR halfdividends 200` |
| `ENTITY income AMOUNT` (`i`) | Set OR income | `PRR income 20` |
| `CO loan n` / `CO repay n` | Take/repay loans (18USA) | `PRR loan 2` |
| `CO interest` | Pay this OR's interest | `PRR interest` |
| `CO red` / `CO liquidate` | Flag/liquidate a RED corp (18USA) | `PRR liquidate` |
| `CO convert` | 2→5 / 5→10 conversion (18USA M&A) | `PRR convert` |
| `merge A + B` | Merge corporations (18USA) | `merge A + B` |
| `next SR\|OR\|MA\|draft` | Advance round / start draft | `next OR` |
| `phase TOKEN` | Record phase (I–VI, D) | `phase 3` |
| `NAME draft CARD` | 1846 private draft pick | `Alice draft MC` |
| `undo` (`u`) | Undo last command | `undo` |
| `end_game` (`endgame`) | Finish and score the game | `end_game` |
| `banksize AMOUNT` | Set bank size | `banksize 12000` |
| `rounding METHOD` | Set rounding | `rounding 1837` |
| `companycredits` | Toggle company credits | `companycredits` |
| `sharestobank on\|off` | Configure share destination | `sharestobank off` |
| `variant [NAME]` (`var`) | Set/change game variant | `variant 18USA` |
| `colors` (`c`) | Show company colors | `colors` |

The private-auction commands (`set_order`, `start_auction`, `buy`, `bid`,
`pass`, `resolve`, `end_auction`, `force_end_auction`) are documented in
[README_AUCTION.md](README_AUCTION.md).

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
go test ./... -v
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
