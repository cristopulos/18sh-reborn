import { test, expect } from '../fixtures/test';
import type { GameState } from '../../src/lib/types';
import { fullMockState, mockWebSocketState } from '../fixtures/mock-state';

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

// Bank pool populated: PRR 6 + BnO 5 unsold shares parked in the bank, fed
// straight over the mocked socket like the other display states.
const bankPoolState: GameState = {
  ...fullMockState,
  companies: {
    ...fullMockState.companies,
    BnO: { name: 'BnO', cash: 1000, value: 100, shareSize: 10, income: 50, lastRevenue: 0 },
  },
  shares: [
    ...fullMockState.shares,
    { owner: 'POOL', company: 'BnO', count: 5 },
    { owner: 'POOL', company: 'PRR', count: 6 },
  ],
};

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

  // Dashboard sections are fed by the mocked WebSocket state.
  test('should display dashboard sections', async ({ page, gameDisplay }) => {
    await mockWebSocketState(page, fullMockState);
    await gameDisplay.gotoGame('DashboardTestGame');

    await expect(gameDisplay.playersSection).toBeVisible();
    await expect(gameDisplay.companiesSection).toBeVisible();
    await expect(gameDisplay.holdingsSection).toBeVisible();
  });

  // The bank-pool block renders one chip per company with unsold shares in
  // the bank, in the players column under the portfolio — and stays hidden
  // when the pool is empty (fullMockState carries no POOL shares).
  test('should display bank pool shares under the portfolio', async ({ page, gameDisplay }) => {
    await mockWebSocketState(page, bankPoolState);
    await gameDisplay.gotoGame('BankPoolTestGame');

    const pool = page.locator('.bank-pool');
    await expect(pool).toBeVisible();
    await expect(pool.locator('.pool-chip')).toHaveCount(2);
    await expect(pool.locator('.pool-chip', { hasText: 'PRR' })).toContainText('×6');
    await expect(pool.locator('.pool-chip', { hasText: 'BnO' })).toContainText('×5');
  });

  test('should hide bank pool section when empty', async ({ page, gameDisplay }) => {
    await mockWebSocketState(page, fullMockState);
    await gameDisplay.gotoGame('NoBankPoolTestGame');

    await expect(page.locator('.bank-pool')).toHaveCount(0);
  });

  // Round information comes from the mocked state (fullMockState is in OR 3).
  test('should display round information', async ({ page, gameDisplay }) => {
    await mockWebSocketState(page, fullMockState);
    await gameDisplay.gotoGame('RoundTestGame');

    await expect(gameDisplay.round).toBeVisible();
    await expect(gameDisplay.round).toContainText('OR');
  });

  test('should show refresh and settings buttons', async ({ gameDisplay, createGame }) => {
    await createGame('ButtonsTestGame', 'minimal');
    await gameDisplay.gotoGame('ButtonsTestGame');

    await expect(gameDisplay.refreshButton).toBeVisible();
    await expect(gameDisplay.settingsButton).toBeVisible();
  });

  // Svelte 5 onclick handlers work under Playwright; the mocked state keeps
  // the dashboard rendered so the settings button is clickable. Wait for the
  // data-driven render (players section only exists after hydration) before
  // clicking — a click on the SSR shell would be lost.
  test('should open settings panel when settings button clicked', async ({ page, gameDisplay }) => {
    await mockWebSocketState(page, fullMockState);
    await gameDisplay.gotoGame('SettingsTestGame');

    await expect(gameDisplay.playersSection).toBeVisible();
    await gameDisplay.clickSettings();

    await expect(gameDisplay.page.locator('.settings-panel')).toBeVisible();
    await expect(gameDisplay.page.locator('.settings-panel')).toContainText('Game Settings');
  });

  // Player data comes from the mocked state.
  test('should display player data in Players section', async ({ page, gameDisplay }) => {
    await mockWebSocketState(page, fullGamePlayersState);
    await gameDisplay.gotoGame('PlayerDataGame');

    // Should show player names from the mocked state in players section
    expect(await gameDisplay.playersSectionContains('Alice')).toBe(true);
    expect(await gameDisplay.playersSectionContains('Bob')).toBe(true);
    expect(await gameDisplay.playersSectionContains('Charlie')).toBe(true);
  });

  // Company data comes from the mocked state.
  test('should display company data in Companies section', async ({ page, gameDisplay }) => {
    await mockWebSocketState(page, fullGameCompaniesState);
    await gameDisplay.gotoGame('CompanyDataGame');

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
