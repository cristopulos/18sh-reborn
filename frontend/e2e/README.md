# E2E Testing for 18SH Frontend

This directory contains end-to-end tests for the 18SH frontend using [Playwright](https://playwright.dev/).

## Overview

The E2E test suite provides:
- **Automated browser testing** - Tests run in real Chromium browser
- **Self-contained execution** - Backend and frontend auto-start via configuration
- **Page Object pattern** - Maintainable, reusable test code
- **Test fixtures** - Easy creation of test game data
- **Regression prevention** - Validates existing functionality
- **TDD support** - Write tests first for new features

## Project Structure

```
e2e/
├── playwright.config.ts         # Playwright configuration
├── run-tests.sh                 # Convenient test runner script
├── README.md                    # This file
├── fixtures/
│   ├── test.ts                  # Extended test fixtures with page objects
│   └── games.ts                 # Test game data utilities
├── pages/
│   ├── GameSelectorPage.ts      # Page object for game selector
│   └── GameDisplayPage.ts       # Page object for game display
├── specs/
│   ├── session-flow.spec.ts     # Complete user session flow tests
│   ├── game-selector.spec.ts    # Game selector tests
│   ├── game-display.spec.ts     # Game display tests
│   ├── navigation.spec.ts       # URL/navigation tests
│   └── websocket.spec.ts        # WebSocket connection tests
└── utils/
    └── websocket.ts             # WebSocket message interception utility
```

## Running Tests

### Quick Start (Headless)
```bash
cd frontend
npm run test:e2e
```

### With Visible Browser
```bash
npm run test:e2e:headed
```

### With Playwright UI (Interactive)
```bash
npm run test:e2e:ui
```

### Debug Mode
```bash
npm run test:e2e:debug
```

### Using the Helper Script
```bash
cd frontend/e2e
./run-tests.sh run                    # Headless mode
./run-tests.sh run-headed             # Visible browser
./run-tests.sh run-ui                 # Interactive UI mode
./run-tests.sh debug                  # Debug mode
./run-tests.sh report                 # View test report
```

### Filter Tests
```bash
# Run specific test file
npm run test:e2e -- game-selector.spec.ts

# Run tests matching pattern
npm run test:e2e -- --grep "Game Selector"

# Run specific project
npm run test:e2e -- --project=chromium
```

## Test Coverage

### Session Flow Tests (`session-flow.spec.ts`) ⭐ **Main Test Suite**

Complete end-to-end user journey tests (29 tests across 5 phases):

**Phase 1: Application Load** (6 tests)
- ✓ Frontend loads successfully
- ✓ Game selector displays by default
- ✓ Loading state shown initially
- ✓ WebSocket connection established
- ✓ Games list fetched via WebSocket
- ✓ Backend unavailable handled gracefully

**Phase 2: Game Selection** (8 tests)
- ✓ Saved games displayed when available
- ✓ "No games" message when empty
- ✓ Game selection highlights
- ✓ Manual entry allowed
- ✓ Selection clears when typing
- ✓ Empty form validation
- ✓ Enter key submission
- ✓ Button text updates with selection

**Phase 3: Game Display** (7 tests)
- ✓ Navigation to game view
- ✓ Game name in header
- ✓ Connection status visible
- ✓ Players tab default
- ✓ Player data displayed
- ✓ Tab switching works
- ✓ WebSocket state received

**Phase 4: End-to-End Integration** (4 tests)
- ✓ Complete flow: no games scenario
- ✓ Complete flow: with saved games
- ✓ Complete flow: URL direct access
- ✓ Complete flow: game switching

**Phase 5: Edge Cases** (4 tests)
- ✓ Game names with spaces
- ✓ Special characters in names
- ✓ Non-existent game handling
- ✓ TUI instructions display

### Game Selector Tests (`game-selector.spec.ts`)
- ✓ Displays on initial load
- ✓ Shows "no games" message when empty
- ✓ Lists saved games from backend
- ✓ Selects game by clicking
- ✓ Loads game via form input
- ✓ Shows error for empty form
- ✓ Displays TUI instructions
- ✓ Updates URL correctly

### Game Display Tests (`game-display.spec.ts`)
- ✓ Shows game header with connection status
- ✓ Displays Players/Companies/Holdings tabs
- ✓ Defaults to Players tab
- ✓ Switches tabs correctly
- ✓ Shows round information
- ✓ Refresh and settings buttons
- ✓ Opens settings panel
- ✓ Displays player data
- ✓ Displays company data
- ✓ Shows loading state

### Navigation Tests (`navigation.spec.ts`)
- ✓ Shows selector without game param
- ✓ Loads game with game param
- ✓ Uses custom WebSocket port
- ✓ Updates URL on game switch
- ✓ Handles URL-encoded names
- ✓ Browser back/forward handling

### WebSocket Tests (`websocket.spec.ts`)
- ✓ Shows connection status
- ✓ Receives game state via WebSocket
- ✓ Fetches games list via WebSocket
- ✓ Handles connection errors gracefully

## Writing New Tests

### Basic Test Structure
```typescript
import { test, expect } from '../fixtures/test';

test.describe('Feature Name', () => {
  test.beforeEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  test.afterEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  test('should do something', async ({ gameSelector, createGame }) => {
    // Create test game
    await createGame('MyTestGame', 'minimal');
    
    // Navigate and interact
    await gameSelector.goto();
    await gameSelector.loadGame('MyTestGame');
    
    // Assert
    await expect(gameSelector.page).toHaveURL(/.*game=MyTestGame.*/);
  });
});
```

### Available Fixtures

#### `gameSelector: GameSelectorPage`
- `goto()` - Navigate to selector
- `loadGame(name)` - Enter name and click Load
- `selectGameFromList(name)` - Click game in list
- `getGameNames()` - Get all game names from list
- `hasGames()` - Check if games exist
- Plus all Playwright Locator methods

#### `gameDisplay: GameDisplayPage`
- `gotoGame(name, port?)` - Navigate directly to game
- `clickPlayersTab()` / `clickCompaniesTab()` / `clickHoldingsTab()`
- `clickSettings()` / `clickRefresh()`
- `waitForContent()` - Wait for game data to load
- Plus connection status, tab state checks

#### `createGame(gameName, type?)`
Creates a test game file in the data directory.
Types: `'minimal' | 'fullGame' | 'empty'`

```typescript
await createGame('TestGame', 'minimal');
await createGame('FullGame', 'fullGame');
```

#### `cleanupGames()`
Removes all test game files after tests.

### Creating Page Objects

For new components, create a page object:

```typescript
// e2e/pages/YourComponentPage.ts
import type { Page, Locator } from '@playwright/test';

export class YourComponentPage {
  readonly page: Page;
  readonly someButton: Locator;

  constructor(page: Page) {
    this.page = page;
    this.someButton = page.locator('.some-button');
  }

  async clickButton(): Promise<void> {
    await this.someButton.click();
  }
}
```

Add to fixtures:
```typescript
// e2e/fixtures/test.ts
yourComponent: async ({ page }, use) => {
  await use(new YourComponentPage(page));
},
```

## TDD Workflow

1. **Write failing test** first:
```bash
npm run test:e2e:headed -- --grep "New Feature"
# Watch it fail
```

2. **Implement feature** in frontend

3. **Run test again** to verify
```bash
npm run test:e2e -- --grep "New Feature"
# Should pass
```

4. **Refactor** with confidence tests pass

## Configuration

### playwright.config.ts
- Auto-starts backend WebSocket server on port 9998
- Auto-starts frontend dev server on port 5173
- Uses Chromium browser
- Screenshots/videos on failure
- 30s timeout per test

### Test Data Location
Test games are created in `../data/` (relative to frontend directory).

## Troubleshooting

### Tests fail with "Server not started"
The webServer config should auto-start servers. If it fails:
```bash
# Check if ports are free
lsof -i :9998
lsof -i :5173

# Kill any existing processes
kill $(lsof -ti :9998)
kill $(lsof -ti :5173)
```

### Tests fail with "Browser not found"
```bash
npx playwright install chromium
```

### Tests pass locally but fail in CI
- Increase timeouts: edit `playwright.config.ts`
- Add retries: already configured for CI (2 retries)
- Check headless mode: CI runs headless by default

### Debug failing test
```bash
npm run test:e2e:debug -- game-selector.spec.ts
# Opens browser with Playwright Inspector
```

### View test report after failure
```bash
npm run test:e2e:report
# Opens HTML report with screenshots/videos
```

## Best Practices

1. **Use page objects** - Keeps tests maintainable
2. **Clean up test data** - Always use `cleanupGames()`
3. **Wait for elements** - Use `waitForVisible()`, `waitForContent()`
4. **Assert on user-visible text** - Not implementation details
5. **One assertion per test** - Or logically grouped assertions
6. **Descriptive test names** - "should do X when Y"
7. **Test error states** - Not just happy paths

## WebSocket Message Interception

For tests that need to verify WebSocket communication:

```typescript
import { setupWebSocketInterception } from '../utils/websocket';

test('should verify WebSocket messages', async ({ page, gameSelector }) => {
  // Setup interception before navigation
  const wsInterceptor = await setupWebSocketInterception(page);
  
  await gameSelector.goto();
  
  // Wait for specific message
  const listGamesMsg = await wsInterceptor.waitForMessage('list_games', 'sent');
  expect(listGamesMsg).not.toBeNull();
  
  // Check received messages
  const hasState = await wsInterceptor.hasMessage('state', 'received');
  expect(hasState).toBe(true);
  
  // Get all messages
  const allMessages = await wsInterceptor.getMessages();
  console.log('WebSocket messages:', allMessages);
});
```

### WebSocket Interceptor API

- `getMessages()` - Get all captured messages
- `getMessagesByType(type, direction?)` - Filter by type and direction
- `waitForMessage(type, direction, timeout?)` - Wait for specific message
- `hasMessage(type, direction?)` - Check if message exists
- `clearMessages()` - Clear captured messages
- `getLastMessage(type, direction?)` - Get most recent message of type
