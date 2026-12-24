# 18SH Backend (Go)

Modern 18xx game tracking backend built with Go, tview, and WebSocket.

## Quick Start

```bash
# Build both binaries
make build

# Run TUI (interactive)
make run-tui

# Run WebSocket server
make run-ws
```

## Commands

Entity form: `<entity> <action> <params>`; global commands are bare words.
Run the TUI and press F1/`?` for the full list.

- `player <name> <cash>` - Create player (short: `p`)
- `<name> float <cash> [shareSize]` - Create/float a tracker company; market variants auto-float after `par` and the `float` command accepts only `cash 0`
- `<name> par <price> [size] [president] [by <starter>]` - Par + issue shares (market variants). 1830/1889 buy the president certificate, 18USA seats the named president, 1846 leaves the seat to the first buy
- `<name> split <newSize>` - Tracker stock dividend: raise the share size (market corporations resize unsold stock with `float 0 <size>`)
- `<name> done` (alias `end`) - Mark the corporation finished for the current OR
- `<buyer> buys [n] <company> [@price] [from <source>]` - Buy shares. `<source>` is the company (its unsold stock) or `BANK` (the pool); without it the company's unsold stock is drawn first
- `<seller> sells [n] <company> [@price]` - Sell shares (market variants move them to the bank pool)
- `<player> short <n> <company> [@price]` - Short shares (18USA/trackers)
- `<entity> cash <amount>` - Adjust cash (relative; use `+100` / `-50`)
- `<company> revenue <amount> keep|div|half` - Pay revenue (aliases: `rev`, `div`)
- `<company> loan <n>` (alias `ln`) / `<company> repay <n>` (`rep`) / `<company> interest` (`int`) - 18USA loans
- `<company> red` / `<company> unred` - Mark/clear a pending liquidation marker (18USA)
- `<company> liquidate <bid> [<acquirer>]` (`liq`) / `<company> acquire <acquirer> <bid> [friendly]` (`acq`) - Record a liquidation/acquisition result directly (18USA)
- `<player> pass` - Pass in the stock round
- `order <p1> <p2> ...` (alias `turnorder`) - Set the stock-round player rotation (each player once)
- `merge <a> + <b>`, `<company> convert`, `<player> transfer <n> <company> to <player2>` - 18USA M&A round actions
- `next SR|OR|MA` - Round transitions (`AR` and `draft` are retired)
- `buy [<private>]` - Record a private purchase at face value (no draft/auction)
- `closeprivates` - Close all closable private companies
- `variant <name>`, `colors`, `banksize <amount>`, `rounding <method>`,
  `sharestobank on|off`, `companycredits`, `end_game`
- `undo` - Undo last command
- `help` - Show commands

## Rules Model

- Rounds are `SR`, `OR` and `MA` only. Acquisition rounds and the 1846 private
  draft are played at the table and their results recorded directly
  (`acquire`, `liquidate`, `red`, `merge`, `buy`).
- Only players, corporations and the bank hold shares — there is no separate
  IPO/escrow owner bucket. 1830/1889 pre-float purchases put the buyer in
  possession and accumulate the money in the corporation's escrow; 1846/18USA
  credit the treasury on every sale (incremental capitalization); post-float
  unsold stock sits in the bank pool.
- 18USA loans are $100 each from a shared 70-loan pool. The rate is frozen at
  OR start; taking a loan moves the price 2 columns left and repaying 2 right.
- Privates are exempt from the certificate limit; a president certificate
  counts as one certificate.

## Architecture

- `cmd/tui/` - TUI entry point; `cmd/server/` - WebSocket-only entry point
- `internal/application/` - `GameService` and command handlers (`shares.go`,
  `loans`/interest in `game_service.go`, `liquidation.go`, `merger.go`,
  `operating_round.go`, `private_commands.go`)
- `internal/domain/game/` - state, parser, commands, rules profiles, market,
  loans and color maps
- `internal/domain/entity/` - Player, Company, Share
- `internal/infrastructure/` - WebSocket hub, JSON persistence, logging
- `internal/ui/tui/` - tview UI (help overlay, company picker)
- `internal/testutil/` - test helpers

`internal/domain/game/parser.go` is the command grammar reference; the TUI help
text and this list must stay in sync with it.

## Tests

```bash
go test ./...
```
