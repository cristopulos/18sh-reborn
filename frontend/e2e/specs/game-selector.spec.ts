import { test, expect } from '../fixtures/test';
import { mockGamesList, mockWebSocketState, fullMockState } from '../fixtures/mock-state';

test.describe('Game Selector', () => {
  test.beforeEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  test.afterEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  test('should display game selector on initial load', async ({ page, gameSelector }) => {
    await gameSelector.goto();

    await expect(gameSelector.heading).toHaveText('Select Game');
    await expect(gameSelector.instructions).toBeVisible();
    await expect(gameSelector.gameInput).toBeVisible();
    await expect(gameSelector.loadButton).toBeVisible();
  });

  // The games list is mocked at the socket level, so the empty-list rendering
  // is deterministic instead of depending on real backend timing.
  test('should show "no games" message when no saved games exist', async ({ page, gameSelector }) => {
    await mockGamesList(page, []);

    await gameSelector.goto();
    await gameSelector.waitForGamesList();

    await expect(gameSelector.noGamesMessage).toBeVisible();
    await expect(gameSelector.noGamesMessage).toContainText('No saved games found');
  });

  // The games list is mocked at the socket level: the selector's list_games
  // request is answered with a games_list payload.
  test('should display list of saved games', async ({ page, gameSelector }) => {
    await mockGamesList(page, ['TestGame1', 'TestGame2']);

    await gameSelector.goto();
    await gameSelector.waitForGamesList();

    // Verify games are displayed
    await expect(gameSelector.gameButtons).toHaveCount(2);
    await expect(gameSelector.gameButtons).toContainText(['TestGame1', 'TestGame2']);
  });

  test('should select game from list by clicking', async ({ gameSelector, createGame }) => {
    await createGame('MyTestGame', 'minimal');

    await gameSelector.goto();
    await gameSelector.waitForGamesList();

    // Click on the game
    await gameSelector.selectGameFromList('MyTestGame');

    // Verify input is populated with selected game name
    await expect(gameSelector.gameInput).toHaveValue('MyTestGame');
    
    // Verify the button text updates
    await expect(gameSelector.loadButton).toHaveText('Load MyTestGame');
  });

  // Manual-name load path end-to-end: type → submit → navigate → render. The
  // dashboard state comes from the mocked socket (same helper as the phase-e/f
  // specs), so no game file or backend write is involved.
  test('should load game after entering name manually', async ({ page, gameSelector, gameDisplay }) => {
    await mockWebSocketState(page, { ...fullMockState, gameName: 'ManualGame' });

    await gameSelector.goto();

    // Wait for the selector to be hydrated/interactive before typing (the
    // mocked socket answers instantly, so visibility alone can precede
    // hydration and swallow the submit click).
    await gameSelector.waitForGamesList();

    await gameSelector.enterGameName('ManualGame');
    await expect(gameSelector.gameInput).toHaveValue('ManualGame');
    await gameSelector.loadButton.click();

    // Form submission must carry the typed name into the URL...
    await expect(page).toHaveURL(/[?&]game=ManualGame(&|$)/);
    // ...and the dashboard must render the mocked state.
    await expect(gameDisplay.dashboard).toBeVisible();
    await expect(gameDisplay.gameName).toContainText('ManualGame');
    await expect(gameDisplay.playersSection).toContainText('Alice');
  });

  test('should show error when loading non-existent game', async ({ gameDisplay }) => {
    // Navigate directly to non-existent game
    await gameDisplay.gotoGame('NonExistentGame123');

    // Should show dashboard but with loading state
    await expect(gameDisplay.dashboard).toBeVisible();
    await expect(gameDisplay.loadingOverlay).toBeVisible();
  });

  test('should show form validation', async ({ gameSelector }) => {
    await gameSelector.goto();

    // Verify form elements exist and are properly structured
    await expect(gameSelector.gameInput).toBeVisible();
    await expect(gameSelector.loadButton).toBeVisible();
    await expect(gameSelector.loadButton).toHaveText('Load Game');
    
    // Test that input accepts text
    await gameSelector.enterGameName('TestGame');
    await expect(gameSelector.gameInput).toHaveValue('TestGame');
    
    // Clear and verify empty state
    await gameSelector.gameInput.clear();
    await expect(gameSelector.gameInput).toHaveValue('');
  });

  test('should display hint with TUI instructions', async ({ gameSelector }) => {
    await gameSelector.goto();

    await expect(gameSelector.hint).toBeVisible();
    await expect(gameSelector.hint).toContainText('TUI');
    await expect(gameSelector.hint).toContainText('player');
    await expect(gameSelector.hint).toContainText('float');
  });

  test('should update URL when loading game', async ({ gameDisplay, createGame }) => {
    await createGame('URLTestGame', 'minimal');

    // Navigate directly to game
    await gameDisplay.gotoGame('URLTestGame');

    // Verify URL contains game parameter
    const url = gameDisplay.page.url();
    expect(url).toContain('game=URLTestGame');
  });
});
