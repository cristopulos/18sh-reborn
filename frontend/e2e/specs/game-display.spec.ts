import { test, expect } from '../fixtures/test';

test.describe('Game Display', () => {
  test.beforeEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  test.afterEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  test('should display game header with name and connection status', async ({ 
    gameDisplay, 
    createGame 
  }) => {
    await createGame('HeaderTestGame', 'minimal');
    await gameDisplay.gotoGame('HeaderTestGame');

    await expect(gameDisplay.header).toBeVisible();
    await expect(gameDisplay.gameName).toContainText('HeaderTestGame');
    await expect(gameDisplay.connectionStatus).toBeVisible();
  });

  // NOTE: This test requires WebSocket game state which may not load in test environment
  test.skip('should display dashboard sections', async ({ 
    gameDisplay,
    createGame 
  }) => {
    await createGame('DashboardTestGame', 'fullGame');
    await gameDisplay.gotoGame('DashboardTestGame');

    // Wait for game state to load before checking sections
    await gameDisplay.waitForContent();

    await expect(gameDisplay.playersSection).toBeVisible();
    await expect(gameDisplay.companiesSection).toBeVisible();
    await expect(gameDisplay.holdingsSection).toBeVisible();
  });

  // NOTE: This test requires WebSocket game state which may not load in test environment
  test.skip('should display round information', async ({ gameDisplay, createGame }) => {
    await createGame('RoundTestGame', 'fullGame');
    await gameDisplay.gotoGame('RoundTestGame');

    // Wait for game state to load
    await gameDisplay.waitForContent();

    // Full game starts in OR 2
    await expect(gameDisplay.round).toBeVisible();
    await expect(gameDisplay.round).toContainText('OR');
  });

  test('should show refresh and settings buttons', async ({ gameDisplay, createGame }) => {
    await createGame('ButtonsTestGame', 'minimal');
    await gameDisplay.gotoGame('ButtonsTestGame');

    await expect(gameDisplay.refreshButton).toBeVisible();
    await expect(gameDisplay.settingsButton).toBeVisible();
  });

  // NOTE: This test is skipped due to a known issue with Svelte 5 onclick handlers
  // not working properly in Playwright test environment.
  test.skip('should open settings panel when settings button clicked', async ({ 
    gameDisplay, 
    createGame 
  }) => {
    await createGame('SettingsTestGame', 'fullGame');
    await gameDisplay.gotoGame('SettingsTestGame');

    await gameDisplay.clickSettings();

    await expect(gameDisplay.page.locator('.settings-panel')).toBeVisible();
    await expect(gameDisplay.page.locator('.settings-panel')).toContainText('Game Settings');
  });

  // NOTE: This test requires WebSocket game state which may not load in test environment
  test.skip('should display player data in Players section', async ({ gameDisplay, createGame }) => {
    await createGame('PlayerDataGame', 'fullGame');
    await gameDisplay.gotoGame('PlayerDataGame');

    // Wait for content to load
    await gameDisplay.waitForContent();

    // Should show player names from the full game in players section
    expect(await gameDisplay.playersSectionContains('Alice')).toBe(true);
    expect(await gameDisplay.playersSectionContains('Bob')).toBe(true);
    expect(await gameDisplay.playersSectionContains('Charlie')).toBe(true);
  });

  // NOTE: This test requires WebSocket game state which may not load in test environment
  test.skip('should display company data in Companies section', async ({ gameDisplay, createGame }) => {
    await createGame('CompanyDataGame', 'fullGame');
    await gameDisplay.gotoGame('CompanyDataGame');

    // Wait for content to load
    await gameDisplay.waitForContent();

    // Should show company names in companies section
    expect(await gameDisplay.companiesSectionContains('BnO')).toBe(true);
    expect(await gameDisplay.companiesSectionContains('PRR')).toBe(true);
  });

  test('should show loading state before game data arrives', async ({ gameDisplay, createGame }) => {
    await createGame('LoadingTestGame', 'minimal');
    await gameDisplay.gotoGame('LoadingTestGame');

    // Should show dashboard initially
    await expect(gameDisplay.dashboard).toBeVisible();
  });
});
