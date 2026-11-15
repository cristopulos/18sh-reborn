import { test, expect } from '../fixtures/test';
import type { GameState } from '../../src/lib/types';
import { fullMockState, mockWebSocketState, mockGamesList } from '../fixtures/mock-state';

// fullGame-shaped mock states served straight over the mocked socket: same
// data the real 'fullGame' fixture writes to disk, but deterministic and
// backend-independent (same pattern as phase-e-display.spec.ts).
const fullGamePlayersState: GameState = {
  ...fullMockState,
  players: {
    ...fullMockState.players,
    Charlie: { name: 'Charlie', cash: 400, income: 0, color: '#16a085' },
  },
};

const fullGameCompaniesState: GameState = {
  ...fullMockState,
  companies: {
    ...fullMockState.companies,
    BnO: { name: 'BnO', cash: 1000, value: 100, shareSize: 10, income: 50, lastRevenue: 0 },
  },
};

/**
 * Session Flow Test Suite
 * 
 * Comprehensive E2E tests covering the complete user journey:
 * 1. Application Load - Initial page load and WebSocket connection
 * 2. Game Selection - Choosing or entering a game name
 * 3. Game Display - Viewing game state after selection
 * 4. Complete Flows - End-to-end integration scenarios
 * 5. Edge Cases - Error handling and special situations
 */

test.describe('Session Flow: Initial User Experience', () => {
  // Clean up before each test to ensure isolation
  test.beforeEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  // Clean up after all tests
  test.afterAll(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  // ============================================================================
  // PHASE 1: APPLICATION LOAD
  // ============================================================================
  test.describe('Phase 1: Application Load', () => {
    test('should load frontend successfully', async ({ page, gameSelector }) => {
      await gameSelector.goto();

      await expect(page).toHaveURL(/http:\/\/localhost:5173\//);
      await expect(gameSelector.selectorCard).toBeVisible();
    });

    test('should display game selector by default', async ({ gameSelector }) => {
      await gameSelector.goto();

      await expect(gameSelector.heading).toHaveText('Select Game');
      await expect(gameSelector.instructions).toBeVisible();
      await expect(gameSelector.gameInput).toBeVisible();
      await expect(gameSelector.loadButton).toBeVisible();
    });

    test('should show loading state initially', async ({ gameSelector }) => {
      await gameSelector.goto();

      // Initially should show loading or connecting state
      const isLoadingVisible = await gameSelector.loadingMessage.isVisible().catch(() => false);
      const isNoGamesVisible = await gameSelector.noGamesMessage.isVisible().catch(() => false);
      
      // Either loading message or no games message should be visible
      expect(isLoadingVisible || isNoGamesVisible).toBeTruthy();
    });

    // The real backend is started by playwright's webServer on :9998, so the
    // selector's list socket must actually reach 'connected' — asserting the
    // attribute's presence alone would not prove the connection works.
    test('should connect to backend WebSocket', async ({ page, gameSelector }) => {
      await gameSelector.goto();

      const connectionStatus = page.locator('.connection-status');
      await expect(connectionStatus).toBeVisible();

      // Web-first assertion (retries until the socket opens).
      await expect(connectionStatus).toHaveAttribute('data-status', 'connected', { timeout: 15000 });
      await expect(connectionStatus.locator('.status-text')).toHaveText('Connected');
      await expect(connectionStatus.locator('.status-dot')).toHaveClass(/connected/);
    });

    // Saved-games fetch runs against a mocked socket: the selector's
    // `list_games` request is answered with a deterministic games_list frame.
    test('should fetch saved games list via WebSocket', async ({ page, gameSelector }) => {
      await mockGamesList(page, ['SavedGameA', 'SavedGameB']);

      await gameSelector.goto();
      await gameSelector.waitForGamesList();

      // Both names from the games_list payload must render, in order.
      await expect(gameSelector.gameButtons).toHaveCount(2);
      await expect(gameSelector.gameButtons.nth(0)).toHaveText('SavedGameA');
      await expect(gameSelector.gameButtons.nth(1)).toHaveText('SavedGameB');
      expect(await gameSelector.getGameNames()).toEqual(['SavedGameA', 'SavedGameB']);

      // A delivered list must never fall back to the empty state.
      await expect(gameSelector.noGamesMessage).toHaveCount(0);
    });

    test('should handle backend unavailable gracefully', async ({ page }) => {
      // Navigate to page (backend is running from webServer config)
      await page.goto('http://localhost:5173/');

      // Page should still render even if connection issues occur
      await expect(page.locator('.selector-card')).toBeVisible();
      
      // Connection status should be visible
      await expect(page.locator('.game-selector')).toBeVisible();
    });
  });

  // ============================================================================
  // PHASE 2: GAME SELECTION
  // ============================================================================
  test.describe('Phase 2: Game Selection', () => {
    // Saved games are served by the mocked socket (deterministic order).
    test('should display saved games when available', async ({ page, gameSelector }) => {
      await mockGamesList(page, ['AvailableGame1', 'AvailableGame2']);

      await gameSelector.goto();
      await gameSelector.waitForGamesList();

      // Verify games appear as clickable buttons
      await expect(gameSelector.gameButtons).toHaveCount(2);
      await expect(gameSelector.gameButtons.nth(0)).toBeVisible();
      await expect(gameSelector.gameButtons.nth(1)).toBeVisible();
    });

    test('should show no games message when empty', async ({ gameSelector }) => {
      await gameSelector.goto();
      await gameSelector.waitForGamesList();

      await expect(gameSelector.noGamesMessage).toBeVisible();
      await expect(gameSelector.noGamesMessage).toContainText('No saved games found');
      await expect(gameSelector.noGamesMessage).toContainText('TUI');
    });

    // Selection highlighting is exercised against the mocked games list.
    test('should highlight selected game', async ({ page, gameSelector }) => {
      await mockGamesList(page, ['SelectableGame']);

      await gameSelector.goto();
      await gameSelector.waitForGamesList();

      // Click on the game
      await gameSelector.selectGameFromList('SelectableGame');

      // Verify the button has selected class/style
      const selectedButton = gameSelector.page.locator('.game-btn.selected');
      await expect(selectedButton).toBeVisible();
      await expect(selectedButton).toHaveText('SelectableGame');

      // Verify input is populated
      await expect(gameSelector.gameInput).toHaveValue('SelectableGame');
    });

    test('should allow manual game name entry', async ({ gameSelector }) => {
      await gameSelector.goto();

      // Type a game name
      await gameSelector.enterGameName('ManualEntryGame');

      // Verify input reflects typed text
      await expect(gameSelector.gameInput).toHaveValue('ManualEntryGame');
    });

    // Selection + manual typing are exercised against the mocked games list.
    test('should clear selection when typing manually', async ({ page, gameSelector }) => {
      await mockGamesList(page, ['InitialSelection']);

      await gameSelector.goto();
      await gameSelector.waitForGamesList();

      // First select from list by clicking
      const gameBtn = gameSelector.page.locator('.game-btn', { hasText: 'InitialSelection' });
      await gameBtn.click();
      await expect(gameSelector.gameInput).toHaveValue('InitialSelection');

      // Now type manually - this should update the input
      await gameSelector.enterGameName('NewManualName');

      // Input should have new value
      await expect(gameSelector.gameInput).toHaveValue('NewManualName');
    });

    test('should validate empty submission', async ({ gameSelector }) => {
      await gameSelector.goto();

      // Clear input
      await gameSelector.gameInput.fill('');
      
      // Verify error state when trying to submit empty form
      // We can check that the load button is visible but form won't submit without name
      await expect(gameSelector.loadButton).toBeVisible();
      await expect(gameSelector.gameInput).toHaveValue('');
      
      // Form validation prevents empty submission
      // Test passes if we're still on the selector page
      await expect(gameSelector.heading).toHaveText('Select Game');
    });

    // Enter-key submit: a real `keyboard` press in the selector input must run
    // the same submit path as the button and navigate to the game view.
    test('should submit with Enter key', async ({ page, gameSelector, gameDisplay }) => {
      await mockGamesList(page, ['EnterKeyGame']);

      await gameSelector.goto();
      await gameSelector.waitForGamesList();

      // The mocked list offers the game, but this test types the name by hand.
      await gameSelector.enterGameName('EnterKeyGame');
      await expect(gameSelector.gameInput).toHaveValue('EnterKeyGame');

      // Physical Enter key (no direct goto): the selector's keydown handler
      // must submit and the app must transition to the dashboard.
      await gameSelector.gameInput.press('Enter');

      await expect(page).toHaveURL(/[?&]game=EnterKeyGame(&|$)/);
      await expect(page.locator('.game-selector')).toHaveCount(0);
      await expect(gameDisplay.header).toBeVisible();
    });

    // Button label follows the selection against the mocked games list.
    test('should update button text with selection', async ({ page, gameSelector }) => {
      await mockGamesList(page, ['ButtonTextGame']);

      await gameSelector.goto();
      await gameSelector.waitForGamesList();

      // Initially button should say "Load Game"
      await expect(gameSelector.loadButton).toHaveText('Load Game');

      // Select a game
      await gameSelector.selectGameFromList('ButtonTextGame');

      // Button should now show game name
      await expect(gameSelector.loadButton).toHaveText('Load ButtonTextGame');
    });
  });

  // ============================================================================
  // PHASE 3: GAME DISPLAY
  // ============================================================================
  test.describe('Phase 3: Game Display', () => {
    // Selection → navigation is driven entirely from the rendered list: click
    // the entry, then submit the form. No direct URL mutation.
    test('should navigate to game view on selection', async ({ page, gameSelector, gameDisplay }) => {
      await mockGamesList(page, ['NavTargetGame']);

      await gameSelector.goto();
      await gameSelector.waitForGamesList();

      // Clicking the rendered list item must select it and fill the form.
      await gameSelector.selectGameFromList('NavTargetGame');
      await expect(gameSelector.gameInput).toHaveValue('NavTargetGame');
      await expect(gameSelector.loadButton).toHaveText('Load NavTargetGame');

      // Submitting the populated form navigates to the game view.
      await gameSelector.loadButton.click();

      await expect(page).toHaveURL(/[?&]game=NavTargetGame(&|$)/);
      await expect(page.locator('.game-selector')).toHaveCount(0);
      await expect(gameDisplay.dashboard).toBeVisible();
    });

    test('should show game name in header', async ({ gameDisplay, createGame }) => {
      await createGame('HeaderGame', 'minimal');

      // Navigate directly to game
      await gameDisplay.gotoGame('HeaderGame');

      // Wait for game display dashboard
      await gameDisplay.waitForDashboard();

      // Game name should be visible in header
      await expect(gameDisplay.gameName).toContainText('HeaderGame');
    });

    test('should show connection status', async ({ gameDisplay, createGame }) => {
      await createGame('ConnectionGame', 'minimal');

      // Navigate directly to game
      await gameDisplay.gotoGame('ConnectionGame');

      await gameDisplay.waitForDashboard();

      // Connection status should be visible
      await expect(gameDisplay.connectionStatus).toBeVisible();
    });

    // Player data is delivered by the mocked WebSocket state.
    test('should display player data from state', async ({ page, gameDisplay }) => {
      await mockWebSocketState(page, fullGamePlayersState);

      // Navigate directly to game
      await gameDisplay.gotoGame('PlayerDataGame');

      // Player data from the mocked state should be visible in players section
      expect(await gameDisplay.playersSectionContains('Alice')).toBe(true);
      expect(await gameDisplay.playersSectionContains('Bob')).toBe(true);
      expect(await gameDisplay.playersSectionContains('Charlie')).toBe(true);
    });

    // Company data is delivered by the mocked WebSocket state.
    test('should display company data from state', async ({ page, gameDisplay }) => {
      await mockWebSocketState(page, fullGameCompaniesState);

      // Navigate directly to game
      await gameDisplay.gotoGame('CompanyDataGame');

      // Company data from the mocked state should be visible in companies section
      expect(await gameDisplay.companiesSectionContains('BnO')).toBe(true);
      expect(await gameDisplay.companiesSectionContains('PRR')).toBe(true);
    });

    test('should receive game state via WebSocket', async ({ page, gameDisplay, createGame }) => {
      const gameState = {
        gameName: 'WsStateGame',
        players: {
          TestPlayer: { name: 'TestPlayer', cash: 1000, income: 50 }
        },
        companies: {
          TestCorp: { name: 'TestCorp', cash: 5000, value: 100, shareSize: 10, income: 100 }
        },
        shares: [
          { owner: 'TestPlayer', company: 'TestCorp', count: 5 },
          { owner: 'POOL', company: 'TestCorp', count: 5 }
        ],
        bankSize: 12000,
        currency: '$' as const,
        round: 'OR' as const,
        roundNumber: 3,
        roundingMethod: 'default' as const,
        companyCredits: true,
        sharesToBank: false
      };

      await createGame('WsStateGame', gameState);

      // Navigate directly to game
      await gameDisplay.gotoGame('WsStateGame');

      await gameDisplay.waitForDashboard();
      
      // Wait for WebSocket data to arrive
      await page.waitForTimeout(5000);
      
      await gameDisplay.waitForContent();

      // Verify specific WebSocket data is displayed in appropriate sections
      expect(await gameDisplay.playersSectionContains('TestPlayer')).toBe(true);
      await expect(gameDisplay.round).toContainText('OR');
      expect(await gameDisplay.companiesSectionContains('TestCorp')).toBe(true);
    });
  });

  // ============================================================================
  // PHASE 4: END-TO-END INTEGRATION FLOWS
  // ============================================================================
  test.describe('Phase 4: End-to-End Flow', () => {
    test('complete flow: no games scenario', async ({ gameSelector, gameDisplay }) => {
      // User opens app with no saved games
      await gameSelector.goto();

      // Sees "no games" message
      await expect(gameSelector.noGamesMessage).toBeVisible();
      await expect(gameSelector.noGamesMessage).toContainText('No saved games found');

      // User types a game name manually
      await gameSelector.enterGameName('NewSessionGame');

      // Navigate directly to game display
      await gameDisplay.gotoGame('NewSessionGame');

      // Should navigate to game display
      await expect(gameSelector.page).toHaveURL(/.*game=NewSessionGame.*/);
      await expect(gameSelector.page.locator('.dashboard-header')).toBeVisible();
    });

    // The whole flow runs against one mocked socket endpoint: it answers
    // `list_games` while the selector page is open, and pushes the game
    // state once the URL carries a `game` param (i.e. the dashboard socket).
    test('complete flow: with saved games', async ({ page, gameSelector, gameDisplay }) => {
      const savedGames = ['SavedGame1', 'SavedGame2'];
      const savedGameState: GameState = {
        ...fullMockState,
        gameName: 'SavedGame2',
      };

      await page.routeWebSocket(/\/ws/, (ws) => {
        const url = new URL(page.url());
        if (url.searchParams.has('game')) {
          ws.onMessage(() => {});
          ws.send(JSON.stringify({ type: 'state', payload: savedGameState }));
          return;
        }
        ws.onMessage((message) => {
          const raw = typeof message === 'string' ? message : JSON.stringify(message);
          try {
            if (JSON.parse(raw).type === 'list_games') {
              ws.send(JSON.stringify({ type: 'games_list', payload: savedGames }));
            }
          } catch {
            // Ignore client frames we can't parse — only list_games matters.
          }
        });
      });

      // User opens app
      await gameSelector.goto();
      await gameSelector.waitForGamesList();

      // Sees list of saved games
      await expect(gameSelector.gameButtons).toHaveCount(2);

      // User selects a game from the list
      await gameSelector.selectGameFromList('SavedGame2');
      await expect(gameSelector.gameInput).toHaveValue('SavedGame2');

      // Navigate directly to game
      await gameDisplay.gotoGame('SavedGame2');

      // Game display loads with data
      await expect(gameDisplay.gameName).toContainText('SavedGame2');
      await expect(gameDisplay.playersSection).toContainText('Alice');
    });

    test('complete flow: URL direct access', async ({ gameDisplay, createGame }) => {
      // Setup: Create a game
      await createGame('DirectAccessGame', 'fullGame');

      // User navigates directly to URL with game parameter
      await gameDisplay.gotoGame('DirectAccessGame');

      // Game display should load directly (no selector)
      await expect(gameDisplay.header).toBeVisible();
      await expect(gameDisplay.gameName).toContainText('DirectAccessGame');

      // Selector should not be visible
      const selector = gameDisplay.page.locator('.game-selector');
      const isSelectorVisible = await selector.isVisible().catch(() => false);
      expect(isSelectorVisible).toBeFalsy();
    });

    test('complete flow: game switching', async ({ gameSelector, gameDisplay, createGame }) => {
      // Setup: Create two games
      await createGame('FirstSwitchGame', 'minimal');
      await createGame('SecondSwitchGame', 'fullGame');

      // Load first game
      await gameDisplay.gotoGame('FirstSwitchGame');
      await gameDisplay.waitForDashboard();
      await expect(gameDisplay.gameName).toContainText('FirstSwitchGame');

      // Go back to selector
      await gameSelector.goto();

      // Load second game
      await gameSelector.waitForGamesList();
      await gameDisplay.gotoGame('SecondSwitchGame');
      await gameDisplay.waitForDashboard();
      await expect(gameDisplay.gameName).toContainText('SecondSwitchGame');

      // Verify different data is shown
      await gameDisplay.waitForContent();
      await expect(gameDisplay.playersSection).toContainText('Alice');
    });
  });

  // ============================================================================
  // EDGE CASES & ERROR HANDLING
  // ============================================================================
  test.describe('Edge Cases & Error Handling', () => {
    test('should handle game name with spaces', async ({ gameSelector, gameDisplay, createGame }) => {
      await createGame('Game With Spaces', 'minimal');

      await gameSelector.goto();
      await gameSelector.waitForGamesList();

      // Select game with spaces
      await gameSelector.selectGameFromList('Game With Spaces');

      // Navigate directly to game
      await gameDisplay.gotoGame('Game With Spaces');

      // Should navigate successfully (URL-encoded)
      await expect(gameSelector.page).toHaveURL(/.*game=Game.*/);
      await expect(gameSelector.page.locator('.dashboard-header')).toBeVisible();
    });

    test('should handle special characters in name', async ({ page, gameSelector, gameDisplay }) => {
      // The backend sanitizes game names (alphanumerics, space, _ -) and
      // filters everything else out of games_list, so a real backend list can
      // never deliver 'Test@#$Game'. The frontend contract — render a listed
      // name as-is and URL-encode it on navigation — is verified via the
      // mocked list instead.
      await mockGamesList(page, ['Test@#$Game']);

      await gameSelector.goto();
      await gameSelector.waitForGamesList();

      // Select game with special characters
      await gameSelector.selectGameFromList('Test@#$Game');

      // Navigate directly to game
      await gameDisplay.gotoGame('Test@#$Game');

      // Should navigate without error
      await expect(gameSelector.page.locator('.dashboard-header')).toBeVisible();
    });

    test('should show appropriate state for non-existent game', async ({ gameDisplay }) => {
      // Navigate directly to a non-existent game
      await gameDisplay.gotoGame('NonExistentGameXYZ');

      // Should navigate to game display
      await expect(gameDisplay.header).toBeVisible();
      await expect(gameDisplay.gameName).toContainText('NonExistentGameXYZ');

      // Should show loading overlay since no game data exists
      await expect(gameDisplay.loadingOverlay).toBeVisible();
    });

    test('should display TUI instructions in hint', async ({ gameSelector }) => {
      await gameSelector.goto();

      // Hint should be visible with TUI instructions
      await expect(gameSelector.hint).toBeVisible();
      await expect(gameSelector.hint).toContainText('TUI');
      await expect(gameSelector.hint).toContainText('player');
      await expect(gameSelector.hint).toContainText('float');
      await expect(gameSelector.hint).toContainText('read-only display');
    });
  });
});
