import { test, expect } from '../fixtures/test';
import type { GameState } from '../../src/lib/types';
import {
  fullMockState,
  linearMarketMockState,
  phaseEMockState,
  gameOverMockState,
  mockWebSocketState,
} from '../fixtures/mock-state';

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

/**
 * Phone dashboard (≤900px): the mosaic stacks and scrolls, cards go one-per-row
 * with natural heights, the loan panel is shown in full and a sticky bar carries
 * round / actor / section jumps.
 *
 * The eleven-company state mirrors a real mid-game 18USA board: every card has
 * a president, three carry loans, and the market layout is present so the
 * Market jump link exists.
 */
const phoneCompaniesState: GameState = {
  ...phaseEMockState,
  round: 'OR',
  roundNumber: 4,
  orNumber: 2,
  activeCompany: 'PRR',
  marketLayout: linearMarketMockState.marketLayout,
  players: {
    Alice: { name: 'Alice', cash: 600, income: 0, color: '#9b59b6' },
    Bob: { name: 'Bob', cash: 450, income: 0, color: '#e67e22' },
  },
  companies: Object.fromEntries(
    ['WPR', 'KCS', 'BO', 'DRG', 'PRR', 'UPR', 'GNR', 'ICR', 'NPR', 'TPR', 'N&W'].map(
      (name, i) => [
        name,
        {
          name,
          cash: 100 + i,
          value: 60 + i * 10,
          shareSize: 10,
          income: 0,
          lastRevenue: 20,
          president: i % 2 ? 'Bob' : 'Alice',
          ...(i % 3 === 0 ? { loans: 1 + (i % 4), interestDue: (1 + (i % 4)) * 5 } : {}),
        },
      ]
    )
  ),
};

const { orNumber: _droppedOrNumber, ...phoneSrFields } = phoneCompaniesState;
const phoneSrState: GameState = {
  ...phoneSrFields,
  round: 'SR',
  roundNumber: 4,
  // A live payload keeps the OR counter through the following SR; the label
  // then renders "SR 4".
  orNumber: 1,
  activeCompany: '',
  nextSRPlayer: 'Bob',
};

test.describe('Phone dashboard (≤900px)', () => {
  test.beforeEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  test.afterEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  test('company cards fill one readable column with nothing clipped', async ({
    page,
    gameDisplay,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await mockWebSocketState(page, phoneCompaniesState);
    await gameDisplay.gotoGame('PhoneCardsGame');

    const grid = page.locator('.companies');
    const cards = page.locator('.company-card');
    await expect(cards).toHaveCount(11);

    // One column on a phone (the ladder caps at 2 below 900px and 390px only
    // fits one full-tier card per row).
    const tracks = await grid.evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(' ').length);
    expect(tracks).toBe(1);
    await expect(grid).toHaveAttribute('data-density', 'full');

    // Every card holds its content (no vertical clipping) and no row is a
    // squeezed sliver: a company is two lines of large type, over 80px tall.
    const overflow = await cards.evaluateAll((els) =>
      Math.max(0, ...els.map((el) => el.scrollHeight - el.clientHeight))
    );
    expect(overflow).toBe(0);
    const minHeight = await cards.evaluateAll((els) =>
      Math.min(...els.map((el) => el.getBoundingClientRect().height))
    );
    expect(minHeight).toBeGreaterThan(80);

    // The page itself never scrolls sideways.
    const horizontal = await page.evaluate(
      () => document.documentElement.scrollWidth - window.innerWidth
    );
    expect(horizontal).toBe(0);
  });

  test('the sticky bar shows the round, the acting company and jump links', async ({
    page,
    gameDisplay,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await mockWebSocketState(page, phoneCompaniesState);
    await gameDisplay.gotoGame('PhoneBarGame');

    const bar = page.locator('.phone-bar');
    await expect(bar).toBeVisible();
    await expect(bar.locator('.phone-round')).toHaveText('OR 4.2');
    await expect(bar.locator('.phone-actor')).toContainText('PRR');
    await expect(bar.locator('.phone-actor')).toContainText('Alice');

    // Players / Companies / Market / History jumps, each a 44px tap target.
    const links = bar.locator('.phone-jumps a');
    await expect(links).toHaveCount(4);
    const heights = await links.evaluateAll((els) => els.map((el) => el.getBoundingClientRect().height));
    for (const h of heights) expect(h).toBeGreaterThanOrEqual(44);
    const rowHeight = await bar.locator('.phone-bar-row').evaluate((el) => el.getBoundingClientRect().height);
    expect(rowHeight).toBeGreaterThanOrEqual(44);

    // Jumping must land the section below the sticky bar, not under it.
    await links.nth(1).click();
    await page.waitForTimeout(300);
    const barBottom = await bar.evaluate((el) => el.getBoundingClientRect().bottom);
    const companiesTop = await page
      .locator('#zone-companies')
      .evaluate((el) => el.getBoundingClientRect().top);
    expect(companiesTop).toBeGreaterThanOrEqual(barBottom - 1);
  });

  test('the sticky bar stays a phone affordance', async ({ page, gameDisplay }) => {
    await page.setViewportSize({ width: 1366, height: 768 });
    await mockWebSocketState(page, phoneCompaniesState);
    await gameDisplay.gotoGame('DesktopBarGame');

    // The desktop header already carries round and stats; the bar is a
    // phone-only affordance (display:none above 900px).
    await expect(page.locator('.phone-bar')).toBeHidden();
  });

  test('during a stock round the bar names the player whose turn it is', async ({
    page,
    gameDisplay,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await mockWebSocketState(page, phoneSrState);
    await gameDisplay.gotoGame('PhoneSrBarGame');

    const bar = page.locator('.phone-bar');
    await expect(bar.locator('.phone-round')).toHaveText('SR 4');
    await expect(bar.locator('.actor-label')).toHaveText('Turn:');
    await expect(bar.locator('.phone-actor')).toContainText('Bob');
    // No operating company during an SR: no company dot.
    await expect(bar.locator('.actor-dot')).toHaveCount(0);
  });

  test('a finished game shows Final in the bar and no acting company', async ({
    page,
    gameDisplay,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await mockWebSocketState(page, gameOverMockState);
    await gameDisplay.gotoGame('PhoneFinalBarGame');

    const bar = page.locator('.phone-bar');
    await expect(bar.locator('.phone-round')).toHaveText('Final');
    await expect(bar.locator('.phone-actor')).toHaveCount(0);
  });

  test('the loan panel is fully shown on a phone', async ({ page, gameDisplay }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await mockWebSocketState(page, phoneCompaniesState);
    await gameDisplay.gotoGame('PhoneLoansGame');

    const panel = page.locator('.loan-panel');
    await expect(panel).toBeVisible();
    await expect(panel.locator('.loan-hero')).toBeVisible();
    await expect(panel.locator('.loan-rate-value')).toContainText('$5');
    await expect(panel.locator('.loan-bracket')).toHaveCount(14);
    await expect(panel.locator('.ledger-row').first()).toBeVisible();

    // The header chips stay visible on a phone now (they were display:none
    // below 600px): bank total and loan rate remain readable without scrolling.
    await expect(page.locator('.header-stats')).toBeVisible();
    await expect(page.locator('.hstat-bank')).toContainText('Bank $');
    await expect(page.locator('.loan-meter-rate')).toContainText('$5');
  });
});
