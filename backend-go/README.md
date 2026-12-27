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
Run the TUI and press F1/`?` for the full list. Common variants of these forms
(`ALICE buy 2 PRR from IPO`, `pass ALICE`) are accepted where they mean one thing.

- `player <name> <cash>` - Create player (short: `p`)
- `<name> float <cash> [shareSize]` - Create/float a tracker company; market variants auto-float after `par` and the `float` command accepts only `cash 0`
- `<name> par <price> [size] [president] [by <starter>]` - Par + issue shares (market variants). 1830/1889 buy the president certificate, 18USA seats the named president, 1846 leaves the seat to the first buy
- `<name> split <newSize>` - Tracker stock dividend: raise the share size (market corporations resize unsold stock with `float 0 <size>`)
- `<name> done` (alias `end`) - Mark the corporation finished for the current OR
- `<buyer> buys [n] <company> [@price] [from <source>]` - Buy shares. `<source>` is the company (its unsold stock) or `BANK` (the pool); without it the company's unsold stock is drawn first. `@0` moves no money (a share that comes with a private company)
- `<seller> sells [n] <company> [@price]` - Sell shares (market variants move them to the bank pool)
- `<player> short <n> <company> [@price]` - Short shares (18USA/trackers)
- `<entity> cash <amount>` - Adjust cash (relative; use `+100` / `-50`)
- `<company> revenue <amount> keep|div|half` - Pay revenue, once per operating round (aliases: `rev`, `div`)
- `<company> loan <n>` (alias `ln`) / `<company> repay <n>` (`rep`) / `<company> interest` (`int`) - 18USA loans
- `<company> red` / `<company> unred` - Mark/clear a pending liquidation marker (18USA)
- `<company> liquidate <bid> [<acquirer>]` (`liq`) / `<company> acquire <acquirer> <bid> [friendly] [repay N]` (`acq`) - Record a liquidation/acquisition result directly (18USA); `repay N` pays off N acquired loans at once
- `<player> pass` - Pass in the stock round
- `order <p1> <p2> ...` (alias `turnorder`) - Set the stock-round player rotation (each player once)
- `merge <a> + <b> [by <player>]`, `<company> convert [loans N]`, `<player> transfer <n> <company> to <player2>` - 18USA M&A round actions (`by` names the initiating president; `loans N` is taken under the new size before the station tokens are paid)
- `next SR|OR|MA` - Round transitions (`AR` and `draft` are retired)
- `buy [<private>] [<player>] [price] [by <starter>]` / `<player> buy [<private>] [price] [by <starter>]` - Record a private purchase (face value without a price; 1849 minimum $1, where `buy SCE 0` records 1; others $0; `by` is the auction starter)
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
  OR start; taking a loan moves the price 2 columns left and repaying 2 right
  (a move that cannot change the position does not restamp seniority).
- In a Cash Crisis (§15) the tracker sells the player's most expensive sellable
  share first; a player who wants to sell another share records that sale
  before the command that causes the payment.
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
text and this list must stay in sync with it. `GameService.Parse`
(`internal/application/typed_commands.go`, `typed_trades.go`) reads what people
type: strict lines pass unchanged, unambiguous variants are rewritten to the
strict grammar, and everything else is refused with an example.

## Tests

```bash
go test ./...
```
