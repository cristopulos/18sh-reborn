# AGENTS.md - 18sh-reborn

Quick reference for AI assistants working on this codebase.

## Project Structure

**Monorepo with two main packages:**
- `backend-go/` - Go TUI application + WebSocket server (canonical)
- `frontend/` - SvelteKit 5 web display: read-only dashboard and an editable map page

(The legacy Node.js `backend/` was deleted on 2026-11-15; git history preserves it.)

## Essential Commands

### Backend (Go)
```bash
cd backend-go

# Build
make build              # Builds bin/tui and bin/wsserver

# Test
make test               # Run all Go tests
./test.sh               # From repo root, runs tests with summary

# Run
make run-tui            # Interactive TUI mode
make run-ws             # WebSocket-only server on :8080
./start.sh              # From repo root: TUI + server with the built web pages (:8080)
./dev-setup.sh          # From repo root: headless server + Vite dev server
```

### Frontend (SvelteKit)
```bash
cd frontend

npm run dev             # Dev server on :5173
npm run check           # Type check (required before commit)
npm run build           # Production build
npm run test:e2e        # Playwright tests
```

## Architecture

**Go Backend (`backend-go/internal/`):**
- `cmd/tui/` - TUI entry point (terminal app)
- `cmd/server/` - WebSocket-only entry point
- `application/` - GameService, command handlers
- `domain/game/` - State, parser, commands, color maps
- `domain/entity/` - Player, Company, Share structs
- `infrastructure/` - WebSocket hub, JSON persistence, logging
- `ui/tui/` - Terminal UI (tview framework)
- `testutil/` - Test helpers (fluent assertions)

**Frontend (`frontend/src/lib/`):**
- `stores.ts` - Svelte stores (legacy `writable`/`derived` API) consumed from Svelte 5 runes components via `$store` auto-subscription — all components read `$gameState` directly; no gameState props
- `websocket.ts` - WebSocket client with auto-reconnect
- `companyColors.ts` - Color maps (must sync with backend!)
- `components/` - Svelte components

## Critical Conventions

### Command Parsing
Commands are parsed in `backend-go/internal/domain/game/parser.go`:
- Format: `<entity> <action> <params>` or global commands like `player`, `variant`
- Examples: `Alice buys 2 PRR @100`, `PRR revenue 200 keep`, `variant 18USA`

### Adding New Commands
1. Add `CmdNewCommand` constant in `commands.go`
2. Add parsing logic in `parser.go` `ParseCommandParts()`; loose spellings that
   mean the same (`ALICE buy 2 PRR`) belong in `internal/application/typed_commands.go`
3. Add handler in `game_service.go` `executeCommand()` switch
4. Add test in `internal/application/` (co-located, `package application_test`)

### Game Variants & Colors
- 8 variants: 1846, 18USA, 18Mex, 1849, 1860, 1862, 1830, 1889 Shikkoku
- Colors defined in TWO places (must match!):
  - `backend-go/internal/domain/game/rules_profile.go`
  - `frontend/src/lib/companyColors.ts`
- Frontend displays company cards with variant-specific colors

### WebSocket Protocol
- Endpoint: `ws://localhost:8080/ws?game=<name>`
- Message: `{type: "state", payload: GameState}`
- Frontend auto-reconnects on disconnect

### Testing
```go
// Test pattern (from internal/testutil/; scenario tests live in
// internal/application/ next to the code they exercise)
tc := testutil.NewContext(t)
tc.Execute("player Alice 600")
tc.Execute("PRR float 0 10")
tc.Assert().
    PlayerCash("ALICE", 600).
    CompanyCash("PRR", 0).
    PlayerShares("ALICE", "PRR", 0)
```

`TestRandomGames` (`random_games_test.go`) plays seeded random games and checks
the rules of `random_checks_test.go` after every command. After a change to the
engine run it longer: `RANDOM_GAMES=500 RANDOM_SEED=1000 go test
./internal/application -run TestRandomGames -v -timeout 0` (also
`RANDOM_LENGTH`, `RANDOM_VARIANTS`, `RANDOM_KEEP_GOING`). A new command type needs
a choice in `random_commands_test.go` and an entry in `expectedMoney` and
`checkSharesMoved`. Fixed random-game bugs are kept as regression tests in
`random_regressions_test.go`. An open bug is listed in `knownIssues` there with
a skipped `knownBug` test; when you fix it, delete its entry in `knownIssues`
and the `knownBug` line of its test (the list is currently empty).

## Gotchas

1. **State broadcasts**: Backend broadcasts after EVERY state-changing command. Frontend updates automatically.

2. **Game variants**: Changing variant (`variant 18USA`) updates colors in real-time. Companies keep existing names, colors change based on variant mapping.

3. **Shares to bank**: `sharestobank on/off` affects NEW companies only. Existing companies keep their shares.

4. **Undo**: Works for all commands except loading/creating games. History is per-session.

5. **Cash adjustments**: `Alice cash +100` not `Alice cash 100` for relative changes.

6. **Go module**: `18sh-backend` - imports use full module path.

## Type Sync

Backend (`backend-go/internal/domain/game/state.go`) and Frontend (`frontend/src/lib/types.ts`) must stay in sync:
- `GameState` interface
- `Player`, `Company`, `Share` structs
- `gameVariant` field (recently added)

If you add fields to backend State, update frontend types.ts.
