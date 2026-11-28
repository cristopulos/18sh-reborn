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
- `<name> float <cash> [shareSize]` - Float company (default 10 shares)
- `<name> par <price> [president]` - IPO par (market variants)
- `<buyer> buys [n] <company> [@price] [from <source>]` - Buy shares
- `<seller> sells [n] <company> [@price]` - Sell shares
- `<player> short <n> <company> [@price]` - Short shares
- `<entity> cash <amount>` - Adjust cash (relative; use `+100` / `-50`)
- `<company> revenue <amount> keep|div|half` - Pay revenue
- `<company> loan <n>` / `<company> repay <n>` / `<company> interest` - Loans
- `<company> liquidate <bid> [<acquirer>]` / `<company> acquire <acquirer> <bid>` - Acquisition Round settlement (18USA)
- `merge <a> + <b>`, `<company> convert`, `<player> transfer <n> <company> to <player2>` - M&A
- `next SR|OR|MA|AR`, `phase <token>` - Rounds/phases
- `set_order ...`, `buy [<private>]` - Turn order / manual private purchase at face value
- `variant <name>`, `colors`, `banksize <amount>`, `rounding <method>`,
  `sharestobank on|off`, `companycredits`, `end_game`
- `undo` - Undo last command
- `help` - Show commands
