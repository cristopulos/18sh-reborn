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
- **Interactive terminal interface** with tview and a scrollable in-app
  command reference (F1 / `?`)
- **Full 18xx command set**: players, companies, shares, cash, revenue, privates
- **Company color palettes** for the 7 registered variants: 1830, 1846,
  1889 Shikkoku and 18USA (full rules engines) plus 18Mex, 1849 and 1862
  (tracker profiles with palettes)
- **Revenue commands** with keep/dividend/half strategies
- **Share operations**: buy, sell, short, split and friendly transfer, with
  treasury / bank-pool sources
- **18USA modules**: loans and interest, shorts, liquidation/acquisition
  recording, and M&A conversion
- **Privates recorded directly** — the draft and the auction are played at
  the table, not in the tracker
- **Operating-round tracking**: `<CO> done`, a frozen operating queue and a
  configurable stock-round rotation
- **Undo history** with unlimited snapshots for reverting mistakes
- **Command history** with arrow key navigation (last 50 commands)
- **JSON persistence** to `data/` directory
- **Variable share sizes**: 5-share, 10-share and custom companies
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

The TUI also serves the web pages, on http://localhost:8080.

## Installation

### Prerequisites
- Go 1.24+ (for backend)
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
```

`start.sh` only takes the game name; the variant is picked in the new-game
dialog or with `variant <name>` before the first game action.

### TUI Commands

The grammar is `<entity> <action> <params>` for entity commands plus a set of
global commands. Amounts are integers; `@price` is optional and defaults to the
company's current value, and a bare share count defaults to 1. Company names
may be typed as unambiguous prefixes (`bo`, `b&o`, `ny`).

#### Players
```
player Alice 600          # Create player with $600
p Bob 600                 # Short form
remove Alice              # Remove player
```

#### Companies
```
PRR par 100               # Market variant: par at $100 (issues the shares)
PRR par 100 10 ALICE      # 10 shares; ALICE buys the president certificate (1830/1889)
PRR par 100 5 ALICE by BOB  # BOB started the auction, ALICE won it
PRR float 0 10            # Tracker variant: create a company with $0 and 10 shares
PRR float 500             # Tracker variant: create a company with $500
PRR float 0 20            # Market variant: re-issue unsold stock at 20 shares
PRR value 100             # Set share price (trackers / off-market only; val/v)
PRR split 20              # Raise the share size, not 18USA (new stock to treasury/bank)
PRR done                  # Corporation finished its actions this OR
close B&O                 # Close company
```

`par` takes `[SIZE] [PRES]` after the price. For 1830/1889 the president
certificate is bought as part of par; 18USA seats the named president and
floats on the president certificate; 1846 leaves the seat to the first buy.

`split` is a tracker stock-dividend tool: it raises the share size and issues
the difference without re-denominating existing certificates. To resize a market
corporation's unsold stock, use `<NAME> float 0 <SIZE>` before any share has
been sold.

#### Shares
```
Alice buys 2 PRR @100     # Buy 2 PRR shares at $100
Alice b 2 PRR @100        # Short form
Alice buys PRR            # Buy 1 share at current value
Alice buys 2 PRR from PRR # Buy the company's unsold stock (treasury/escrow)
Alice buys 2 PRR from BANK # Buy from the bank pool
Bob sells 1 PRR @120      # Sell 1 share at $120
Bob s 2 PRR               # Sell 2 shares at current value
Charlie short 1 PRR @100  # Short 1 PRR share (18USA/trackers)
Alice transfer 2 PRR to Bob  # Friendly sale at market price (18USA M&A round)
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

#### Privates
```
buy                       # Buy the cheapest unsold private at face value
buy P15                   # Buy a named private (buyer = the player whose turn it is)
buy P15 Alice             # Buy a named private, naming the buyer
Alice buy P15             # Same, buyer named first
closeprivates             # Close all closable privates — income stops
```

The 1830 zipper auction and the 1846 private draft are played physically at the
table; the tracker records the result with `buy <NAME>`. There is no auction or
draft machinery in the backend.

#### Loans & Liquidation (18USA)
```
PRR loan 2                # Take 2 loans ($100 each; max = share size)
PRR repay 1               # Repay 1 loan
PRR interest              # Pay this OR's interest (int)
PRR red                   # Mark RED (pending liquidation)
PRR unred                 # Clear a mistaken RED marker
PRR liquidate 40 NASA     # Record a 0l sale to NASA for $40 (liq)
PRR acquire NASA 120      # Record an acquisition by NASA for $120 (acq)
PRR acquire NASA 500 friendly  # Record a friendly sale (minimum: price × share size)
```

Loans are $100 from a shared 70-loan pool. The per-loan rate is frozen at the
start of the operating round; taking a loan moves the price 2 columns left and
repaying moves it 2 right. `interest` pays the amount due at the frozen rate,
drawing loans automatically if the treasury is short; if it still cannot pay,
the corporation is forced into liquidation. Loans can only be repaid after the
interest is paid, and not in an operating round in which the corporation
borrowed.

The price token's area decides the sale: gray companies are acquired, white ones
need `friendly`, red ones use `liquidate`.

A new company pays for its station tokens when the president's certificate is
bought: $50 with 5 shares, $150 with 10. A 10-share company that cannot pay owes
the money until its treasury reaches $150; if it still owes when the stock round
ends, it goes into liquidation.

#### M&A (18USA, M&A round)
```
PRR convert               # 2→5 or 5→10 conversion (shares to treasury, price kept)
merge A + B               # Merge A into B (also: merge A B)
```
`convert`, `merge` and `transfer` require the M&A round (`next MA`). The
Acquisition Round itself was retired: record each acquisition at the table with
`acquire`, `liquidate`, `red` or `merge` (directly, without `next AR`).

#### Game Flow
```
next OR                   # Move to next Operating Round
next SR                   # Move to next Stock Round
next MA                   # Move to the M&A round (18USA)
Alice pass                # Pass in the stock round
order Alice Bob Charlie   # Set the stock-round rotation (also: turnorder)
PRR done                  # Corporation finished its actions this OR (also: end)
undo                      # Undo last command (u)
end_game                  # Finish the game and score (endgame)
```

Every stock-round action, including a president acting for a company, moves the
turn and the priority deal (★) to the next player. A pass moves only the turn.
The next stock round starts with the priority deal holder.

`next` accepts only `SR`, `OR` and `MA`. `next AR` returns a rejection that
points at the direct recording commands, and `next draft` is rejected because
the private draft was retired. `phase` and `set-order` were removed along with
the draft. The status bar labels an operating round `OR1.3` (stock round 1,
operating round 3).

#### Settings
```
banksize 12000            # Set bank size to $12,000
rounding 1837             # Set rounding method (default/up/1837)
sharestobank on           # New stock goes to the bank pool
sharestobank off          # New stock goes to the company treasury
companycredits            # Toggle: on = company cash not counted against the bank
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
| **1830** | Engine (2D market grid, full capitalization, company-held escrow) | PRR, NYC, C&O, B&O, IC, CPR, NYNH, LV, ERIE |
| **1846** | Engine (linear market, incremental capitalization from the treasury) | GT, PRR, B&O, ERIE, IC, C&O, NYC |
| **1889 Shikkoku** | Engine (market grid, company-held escrow, president's certificate) | AR, IR, SR, KO, TR, KU, UR |
| **18USA** | Engine (linear market, 2/5/10-share, loans, shorts, M&A) | ATSF, B&O, C&O, DRG, GN, IC, KCS, MILW, MKT, MP, NYC, N&W, NP, PRR, SP, SR, SLSF, TP, UP, WP |
| **18Mex** | Tracker (palette + manual tracking, no market engine) | NRM, CPR, PR, MCR, MR, SPRM, TMR, URY, IR, SB, SER |
| **1849** | Tracker (palette + manual tracking, no market engine) | AFG, ATA, CTL, IFT, RCS, SFA |
| **1862** | Tracker (palette + manual tracking, no market engine) | LH, NB, WVR, YN, LE, ESR, LD, ECR, EUR, ENR, FDR, NGC, EH, WSTI, NS, IB, NE, WF, WNR, SVR |

Engine profiles implement automatic market movement, float/par rules,
certificate limits and the optional modules; tracker profiles have no market
model, so prices are set manually with `NAME value PRICE`. Both are fully
playable in the tracker sense. Legacy 1889 tickers (SAN, IYO, TAKA, TER, TKR,
AWA, UWA) remain as aliases so old saves keep their colors.

### Share ownership model

Only players, corporations and the bank possess shares — there are no separate
IPO or escrow owner buckets.

- `buys … from <CO>` takes the corporation's own unissued stock. 1830/1889
  accumulate the money in the corporation's escrow and release it at the float
  (the buyer possesses the shares immediately); 1846/18USA credit the treasury
  on every sale (incremental capitalization).
- After the float, unsold stock and player sales sit in the bank pool and are
  bought at the market price. An unprefixed `buys` draws the corporation's
  unsold stock first, then the pool. Before the float, only `from <CO>` works;
  a bank purchase is rejected.
- Privates are exempt from the certificate limit. A president certificate
  (2-of-5, 2-of-10, 1-of-2) counts as one certificate.

## Commands Reference

| Command | Description | Example |
|---------|-------------|---------|
| `player NAME CASH` (`p`) | Create player | `player Alice 600` |
| `remove NAME` | Remove player | `remove Alice` |
| `NAME float CASH [SIZE]` (`f`) | Create/float a tracker company. Market variants auto-float and accept only `CASH 0` after par | `PRR float 0 10` |
| `close NAME` | Close company | `close PRR` |
| `NAME par PRICE [SIZE] [PRES] [by STARTER]` | Par + issue shares (market variants) | `PRR par 100` |
| `NAME value PRICE` (`val`, `v`) | Set share price (trackers/off-market) | `PRR value 100` |
| `NAME split NEWSIZE` | Raise the share size (new stock to treasury/bank; not 18USA) | `PRR split 20` |
| `NAME done` (`end`) | Mark the corporation finished for this OR | `PRR done` |
| `NAME cash AMOUNT` (`c`) | Adjust cash (relative) | `Alice cash +100` |
| `FROM give AMOUNT to TO` | Transfer cash | `PRR give 100 to Alice` |
| `BUYER buys [n] CO [@price] [from CORP\|BANK]` | Buy shares | `Alice buys 2 PRR @100 from PRR` |
| `SELLER sells [n] CO [@price]` | Sell shares (market variants drop them into the pool) | `Bob sells 1 PRR @120` |
| `PLAYER short n CO [@price]` | Short shares (18USA/trackers) | `Charlie short 1 PRR @100` |
| `PLAYER transfer n CO to PLAYER2` | Friendly sale (18USA M&A round) | `Alice transfer 2 PRR to Bob` |
| `CO revenue AMT DECISION` (`rev`) | Generate revenue | `PRR revenue 200 keep` |
| `CO dividends TOTAL` (`div`, `d`) | Pay full dividends | `PRR dividends 200` |
| `CO halfdividends TOTAL` (`half`) | Pay half dividends | `PRR halfdividends 200` |
| `ENTITY income AMOUNT` (`i`) | Set OR income | `PRR income 20` |
| `CO loan n` (`ln`) / `CO repay n` (`rep`) | Take/repay $100 loans (18USA) | `PRR loan 2` |
| `CO interest` (`int`) | Pay this OR's interest | `PRR interest` |
| `CO red` / `CO unred` | Mark/clear a pending liquidation (18USA) | `PRR red` |
| `CO liquidate BID [BUYER]` (`liq`) | Record a 0l liquidation (18USA) | `PRR liquidate 40 NASA` |
| `CO acquire BUYER BID [friendly]` (`acq`) | Record an acquisition or friendly sale (18USA) | `PRR acquire NASA 120` |
| `CO convert` | 2→5 / 5→10 conversion (18USA M&A round) | `PRR convert` |
| `merge A + B` | Merge corporations (18USA M&A round) | `merge A + B` |
| `next SR\|OR\|MA` | Advance the round | `next OR` |
| `PLAYER pass` | Pass in the stock round | `Alice pass` |
| `order P1 P2 ...` (`turnorder`) | Set the stock-round rotation | `order Alice Bob` |
| `buy [NAME]` | Record a private purchase at face value | `buy P15` |
| `closeprivates` (`closeprivs`) | Close all closable privates | `closeprivates` |
| `undo` (`u`) | Undo last command | `undo` |
| `qr` | Show a QR code to open the game on a phone (TUI) | `qr` |
| `end_game` (`endgame`) | Finish and score the game | `end_game` |
| `banksize AMOUNT` | Set bank size | `banksize 12000` |
| `rounding METHOD` | Set rounding | `rounding 1837` |
| `companycredits` | Toggle whether company cash counts against the bank | `companycredits` |
| `sharestobank on\|off` | Destination of new stock (bank or treasury) | `sharestobank off` |
| `variant [NAME]` (`var`) | Set/change game variant | `variant 18USA` |
| `colors` (`c`) | Show company colors | `colors` |

The private auction (`set_order`, `start_auction`, `bid`, `pass`, `resolve`,
`end_auction`, `force_end_auction`) and the draft (`next draft`, `draft CARD`)
were removed — see [README_AUCTION.md](README_AUCTION.md) for the historical
reference. Privates are now bought with `buy <NAME>`.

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
│   │   ├── application/ # Game service, command handlers
│   │   ├── domain/      # Entities, game state, parser, rules profiles
│   │   ├── infrastructure/  # Persistence, WebSocket, logging
│   │   ├── testutil/    # Test helpers
│   │   └── ui/tui/     # Terminal UI (tview)
│   ├── tools/           # Scenario driver (sample-scenario.sh)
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
├── data-e2e/           # Fixtures for the end-to-end suite
├── logs/               # Log files
├── start.sh           # Full-stack launcher
├── sample-scenario.sh # Scripted demo game
├── test.sh            # Test runner
├── test_integration.sh # Integration tests
└── README.md          # This file
```

## Map page (1889 and 18USA)

The **Map** link on an 1889 or 18USA dashboard opens `/map?game=<name>`, a copy of the
board to keep up to date while you play on the physical one.

- Tap a hex, then a tile. Only legal tiles are offered, already turned to join
  existing track. Tap the tile again, or **Rotate**, for the next legal rotation.
- Tap a city to add or remove stations. Home stations are shown automatically.
- The page follows the operating company and lists the turns with no tile
  entered. Pick one to fill it in, or press **No tile laid**.
- **Best routes** shows the most a company can earn with its trains and draws each
  route. Tap **+** to add a train, or a train to remove it. The routes follow every
  change, so you can try out a tile or a train and take it back.
- A train uses each hex only once, even on separate track.
- A new train rusts older ones and raises the red areas' values. Set **Newest
  train bought** if you do not enter every company's trains.
- **Show all tiles** allows any fitting tile in any rotation, for corrections.

Nothing in the game waits for the map. It is saved as `<name>.map.json` beside
the game and is not affected by the TUI's `undo`.

### 18USA

- **Setup**: pick the three metropolises and each red area's value token.
- **Home stations** are not fixed. Tap the city where a company starts, then the
  company. New York has two cities until its brown tile.
- **Bonus** in a hex's panel adds +10, +20 or +10/20 (20 from phase 5) for every
  train through that hex. Use it for coal, oil, ore, bridges and city subsidies. For
  Express Freight (P8), choose the company under **for** and put +10 on the red area.
- **Show all tiles** also offers Rural Junction (P26), Company Town (P27) and
  Regional Headquarters (P16).
- **Best routes** has the Pullman car and switches for P17, P19 and P30. Those a
  company owns in the tracker are already on. "+" trains stay after rusting,
  marked "last run": remove them after that run.
- Mergers, acquisitions and liquidations entered in the TUI move or remove the
  company's stations and trains. Undoing one also takes back later station, train
  and bonus changes on the map.
- The search stops after five seconds and says so if a better total may exist.
  That happens mostly with Union Switch (P19) on crowded late maps.

### Joining by phone

Press **Join** on the dashboard or type `qr` in the TUI, then scan the code. It
opens the map, or the dashboard for games without one. The plain `/map` address
always shows the game open in the TUI, so it can be bookmarked and reused.

Phones must be on the same Wi-Fi, port 8080 must be allowed by the firewall, and
the web pages must be built (`start.sh` does that). Anyone on that network can
view the game and edit the map.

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
    "shorts": [],
    "bankSize": 12000,
    "currency": "$",
    "round": "OR",
    "roundNumber": 3,
    "orNumber": 1,
    "roundingMethod": "1837",
    "companyCredits": true,
    "sharesToBank": false,
    "turnOrder": ["ALICE", "BOB"],
    "activeCompany": "PRR",
    "loanState": {
      "poolSize": 70, "rate": 5, "nextRate": 5, "loansToNextRate": 5,
      "brackets": [5, 10, 15, 20, 25, 30, 35, 40, 45, 50, 55, 60, 65, 70]
    }
  }
}
```

The payload is the full `game.State` struct (see
`backend-go/internal/domain/game/state.go`); the example shows the fields the
dashboard consumes. Optional fields such as `privates`, the market layout and
the resolved rules profile are omitted when empty.

## Development

### Backend Development
```bash
cd backend-go
make build        # Build binaries
make run-tui      # Run TUI
make run-ws       # WebSocket-only server
make test         # Run tests
```

### Frontend Development
```bash
cd frontend
npm run dev       # Dev server with HMR
npm run check     # Type-check Svelte files
npm run build     # Production build
npm run test:e2e  # Playwright e2e tests
```

## Troubleshooting

### Backend won't start
- Check if port 8080 is in use: `lsof -i :8080`
- Try a different port: `cd backend-go && ./bin/tui -game MyGame -ws 9000`

### Frontend can't connect
- Ensure backend is running
- Check game name matches in URL: `http://localhost:8080/?game=MyGame`
- Verify WebSocket URL: `ws://localhost:8080/ws?game=MyGame`

### Undo not working
- Must have at least one command in history
- History is cleared when loading a different game

### Company colors not showing
- Check the variant: `variant` opens the selector (its title shows the current one)
- Set it with `variant 1846` (or another supported variant) before the first game action — it locks afterwards
- Frontend receives colors automatically via WebSocket

## License

MIT

## Credits

Inspired by [18SH](https://github.com/msaari/18sh) by Mikko Saari.
