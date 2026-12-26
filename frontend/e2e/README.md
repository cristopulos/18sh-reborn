# Browser tests

[Playwright](https://playwright.dev/) tests for the web dashboard, the game
selector and the map page. They run in Chromium against a real Go server.

## Running

From `frontend/`:

```bash
npx playwright install chromium             # once
npm run test:e2e                            # everything, headless
npm run test:e2e -- map.spec.ts             # one file
npm run test:e2e -- --grep "Game Selector"  # matching tests
npm run test:e2e:headed                     # visible browser
npm run test:e2e:ui                         # Playwright UI
npm run test:e2e:debug                      # step through with the inspector
npm run test:e2e:report                     # open the last HTML report, if one was made
```

`e2e/run-tests.sh` wraps the same commands; `./run-tests.sh help` lists them.

`playwright.config.ts` (in `frontend/`) builds the web pages and starts two
servers: the Go server on port 9998 and the Vite dev server on port 5173. Outside
CI it reuses a server that is already running on either port, so stop old ones if
the tests seem to use outdated code.

## Test data

Tests write game files to `data-e2e/` in the repository root, which git ignores.
Real saves in `backend-go/data/` are never touched. `cleanupGames()` deletes every
`.json` file in `data-e2e/`, so tests run one at a time.

## Layout

```
e2e/
├── fixtures/
│   ├── test.ts          Playwright test extended with the fixtures below
│   ├── games.ts         Creates and removes game files
│   └── mock-state.ts    Ready-made game states sent through a mocked WebSocket
├── pages/               Page objects: GameSelectorPage, GameDisplayPage
├── specs/               The tests
├── utils/websocket.ts   Records WebSocket messages
└── run-tests.sh
```

| Spec | Covers |
|------|--------|
| `game-selector` | Listing saved games and opening one |
| `game-display` | Dashboard header, sections, connection status and settings |
| `session-flow` | From an empty selector to an open game, and unusual game names |
| `navigation` | URL parameters, back and forward |
| `websocket` | Connection, game state and games list |
| `log-panel` | History |
| `phase-e-display`, `phase-f-display` | Presidents, markets and variant-specific details |
| `map` | Map page, best routes, 18USA setup and joining by phone |

## Writing a test

```typescript
import { test, expect } from '../fixtures/test';

test.describe('Feature', () => {
  test.beforeEach(async ({ cleanupGames }) => cleanupGames());
  test.afterEach(async ({ cleanupGames }) => cleanupGames());

  test('shows the players', async ({ createGame, gameDisplay }) => {
    await createGame('MyGame', 'fullGame');
    await gameDisplay.gotoGame('MyGame');
    await expect(gameDisplay.playersSection).toBeVisible();
  });
});
```

- `createGame(name, type)` writes a game file. `type` is `'minimal'` (the
  default), `'fullGame'`, `'empty'` or a complete game state.
- `gameSelector` and `gameDisplay` are the page objects. The dashboard has no
  tabs: use `playersSection`, `companiesSection` and `holdingsSection`.
- `mockWebSocketState` in `fixtures/mock-state.ts` shows a state without the
  server, for cases that are hard to reach with a real game.
- `setupWebSocketInterception(page)` in `utils/websocket.ts` records messages.
  Call it before opening the page.
