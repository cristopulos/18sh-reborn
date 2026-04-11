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

- `player <name> <cash>` - Create player
- `company <name> <cash> [shares]` - Float company  
- `buy <player> <count> <company> <price>` - Buy shares
- `sell <player> <count> <company> <price>` - Sell shares
- `cash <entity> <amount>` - Adjust cash
- `undo` - Undo last command
- `help` - Show commands
