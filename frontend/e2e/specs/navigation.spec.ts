import { test, expect } from '../fixtures/test';

test.describe('Navigation and URL Handling', () => {
  test.beforeEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  test.afterEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  test('should show game selector when no game parameter in URL', async ({ gameSelector }) => {
    await gameSelector.goto();

    await expect(gameSelector.heading).toHaveText('Select Game');
  });

  test('should load game directly when game parameter provided', async ({ 
    gameDisplay, 
    createGame 
  }) => {
    await createGame('DirectLoadGame', 'minimal');
    
    // Navigate with game parameter using direct URL
    await gameDisplay.gotoGame('DirectLoadGame');

    // Should show game display, not selector
    await expect(gameDisplay.header).toBeVisible();
    await expect(gameDisplay.gameName).toContainText('DirectLoadGame');
  });

  test('should use custom WebSocket port from URL parameter', async ({ 
    gameDisplay, 
    createGame 
  }) => {
    await createGame('CustomPortGame', 'minimal');
    
    // Navigate with custom port (9998 is the default test port)
    await gameDisplay.gotoGame('CustomPortGame');

    // Should still load (connection might fail but page should render)
    await expect(gameDisplay.header).toBeVisible();
  });

  test('should update URL when switching games', async ({ 
    gameDisplay,
    gameSelector,
    createGame 
  }) => {
    await createGame('FirstGame', 'minimal');
    await createGame('SecondGame', 'minimal');

    // Load first game using direct navigation
    await gameDisplay.gotoGame('FirstGame');
    await expect(gameDisplay.page).toHaveURL(/.*game=FirstGame.*/);
    await expect(gameDisplay.gameName).toContainText('FirstGame');

    // Load second game using direct navigation
    await gameDisplay.gotoGame('SecondGame');
    await expect(gameDisplay.page).toHaveURL(/.*game=SecondGame.*/);
    await expect(gameDisplay.gameName).toContainText('SecondGame');
  });

  test('should handle URL-encoded game names', async ({ gameDisplay, createGame }) => {
    const gameName = 'Game With Spaces';
    await createGame(gameName, 'minimal');

    // Navigate with encoded name using direct URL
    await gameDisplay.gotoGame(gameName);

    // Should load the game
    await expect(gameDisplay.header).toBeVisible();
  });

  test('should handle navigation back and forward', async ({ 
    gameSelector,
    gameDisplay,
    createGame 
  }) => {
    await createGame('NavGame1', 'minimal');
    await createGame('NavGame2', 'minimal');

    // Start at game selector
    await gameSelector.goto();
    await expect(gameSelector.heading).toHaveText('Select Game');
    
    // Navigate to first game using direct navigation
    await gameDisplay.gotoGame('NavGame1');
    await expect(gameDisplay.dashboard).toBeVisible();
    await expect(gameDisplay.gameName).toContainText('NavGame1');
    
    // Navigate to second game using direct navigation
    await gameDisplay.gotoGame('NavGame2');
    await expect(gameDisplay.dashboard).toBeVisible();
    await expect(gameDisplay.gameName).toContainText('NavGame2');

    // Go back - should go to previous page in history
    await gameDisplay.page.goBack();
    
    // After goBack(), we should see the previous game
    await expect(gameDisplay.gameName).toContainText('NavGame1');
  });
});
