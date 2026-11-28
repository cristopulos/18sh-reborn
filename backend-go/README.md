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
- `<name> float <cash> [shareSize]` - Tracker creation / market-variant compatibility alias (market floats are automatic)
- `<name> par <price> [size] [president]` - IPO par + initial shares (full-cap variants buy the president certificate)
- `<buyer> buys [n] <company> [@price] [from <source>]` - Buy shares
- `<seller> sells [n] <company> [@price]` - Sell shares
- `<player> short <n> <company> [@price]` - Short shares
- `<entity> cash <amount>` - Adjust cash (relative; use `+100` / `-50`)
- `<company> revenue <amount> keep|div|half` - Pay revenue (aliases: `rev`, `div`)
- `<company> loan <n>` (alias `ln`) / `<company> repay <n>` (`rep`) / `<company> interest` (`int`) - Loans
- `<company> liquidate <bid> [<acquirer>]` (`liq`) / `<company> acquire <acquirer> <bid>` (`acq`) - Acquisition Round settlement (18USA)
- `<company> red` / `<company> unred` - Mark/clear a pending liquidation marker (18USA)
- `<company> done` (alias `end`) - Mark the corporation finished for the current OR; cleared by `next OR`
- `order <p1> <p2> ...` (alias `turnorder`) - Set the stock-round player rotation (each player once)
- `merge <a> + <b>`, `<company> convert`, `<player> transfer <n> <company> to <player2>` - M&A
- `next SR|OR|MA|AR` - Rounds
- `buy [<private>]` - Manual private purchase at face value
- `closeprivates` - Close all private companies (they stop paying income)
- `variant <name>`, `colors`, `banksize <amount>`, `rounding <method>`,
  `sharestobank on|off`, `companycredits`, `end_game`
- `undo` - Undo last command
- `help` - Show commands
