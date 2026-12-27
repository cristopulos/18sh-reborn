import { test, expect } from '@playwright/test';
import type { Page } from '@playwright/test';
import type { Company, GameState, LogEntry, MarketCell } from '../../src/lib/types';
import { fullMockState, mockWebSocketState } from '../fixtures/mock-state';

/** 1849 and 1862: market zones, phase, badges, rules facts and history wording. */

const cell = (value: number, zone = ''): MarketCell => ({ value, zone });
const company = (name: string, extra: Partial<Company>): Company => ({
  name, cash: 300, value: 100, shareSize: 10, income: 0, lastRevenue: 0,
  par: 100, floated: true, marketPos: -1, ...extra,
});
const player = (name: string, extra = {}) => ({ name, cash: 500, income: 0, color: '#6B9BC3', ...extra });
const entry = (seq: number, actor: string, command: string, summary: string, effects: string[] = []): LogEntry => ({
  seq, time: '10:00', round: 'OR', roundNumber: 2, orNumber: 1, actor, command, summary, effects,
});

const base: GameState = {
  ...fullMockState,
  round: 'OR', roundNumber: 2, orNumber: 1,
  players: { ANNA: player('ANNA'), BRUNO: player('BRUNO', { penalty: 750 }) },
  shorts: [], log: [], certLimit: 11, certCounts: { ANNA: 3, BRUNO: 1 },
  turnOrder: ['ANNA', 'BRUNO'], priorityDeal: 'ANNA', activeCompany: 'AFG',
};

const state1849: GameState = {
  ...base,
  gameVariant: '1849', currency: 'L.', phase: '6H',
  options: { bonds: true, tokens: true, electric: false, fivecorps: false, lateift: false },
  startOrder: ['AFG', 'IFT', 'CTL', 'SFA'],
  companies: {
    AFG: company('AFG', { president: 'ANNA', loans: 1, lastCert: 'BRUNO', marketCell: { row: 1, col: 1 } }),
    IFT: company('IFT', { president: 'BRUNO', eToken: true, lastCert: 'IFT', marketCell: { row: 0, col: 1 } }),
    // Closed: it starts again only after the others.
    CTL: company('CTL', { status: 'LIQUIDATED', par: 0, value: 0 }),
  },
  shares: [
    { owner: 'ANNA', company: 'AFG', count: 3 },
    { owner: 'BRUNO', company: 'AFG', count: 2 },
  ],
  loanState: { poolSize: 70, rate: 5, nextRate: 10, loansToNextRate: 4, brackets: [5, 10] },
  rulesProfile: {
    variant: '1849', marketType: 'grid', floatMode: 'incremental', certRule: 'table',
    presidentRule: 'president-20', features: ['market', 'par', 'certLimits'], currency: 'L.',
  },
  marketLayout: {
    rows: [
      [cell(72), cell(144, 'par-green'), cell(216, 'par-brown'), cell(306, 'blue'), cell(377, 'endgame')],
      [cell(63), cell(68, 'par'), cell(75)],
      [cell(0, 'close'), cell(24)],
    ],
  },
};

const zones1862 = (i: number) =>
  i === 0 ? 'close' : i < 7 ? 'ignore-one' : i < 12 ? '' : i < 27 ? (i % 2 ? 'repar' : 'par')
    : i < 41 ? 'repar' : i < 52 ? 'ignore-one' : i < 66 ? 'ignore-two' : 'endgame';

const state1862: GameState = {
  ...base,
  gameVariant: '1862', currency: '£', activeCompany: 'ECR',
  companies: {
    ECR: company('ECR', { president: 'ANNA', chartered: true, trainless: true, tokens: 3, value: 95, marketPos: 25, color: '#4A5A7A', textColor: '#8A6A8A' }),
    ESR: company('ESR', { president: 'BRUNO', tokens: 5, marketPos: 26 }),
    WVR: company('WVR', { receivership: true, chartered: true, tokens: 3, marketPos: 8 }),
    WNR: company('WNR', { par: 0, value: 0, floated: false }),
  },
  shares: [{ owner: 'ANNA', company: 'ECR', count: 5 }],
  rulesProfile: {
    variant: '1862', marketType: 'linear', floatMode: 'full', certRule: 'table',
    presidentRule: 'president-20', features: ['market', 'par', 'certLimits'], currency: '£',
  },
  marketLayout: { rows: [Array.from({ length: 67 }, (_, i) => cell(i === 66 ? 1000 : i * 14, zones1862(i)))] },
};

const open = async (page: Page, state: GameState, width = 1920, height = 1080) => {
  await page.setViewportSize({ width, height });
  await mockWebSocketState(page, state);
  await page.goto('/?game=LogTestGame&port=9998');
  await expect(page.locator('.players-card')).toBeVisible();
};
const card = (page: Page, name: string) =>
  page.locator('.company-card').filter({ has: page.getByText(name, { exact: true }) });

/** Every market cell lies inside the market tile, and no text sticks out of a cell. */
const expectMarketFits = async (page: Page, cells: number) => {
  await expect(page.locator('.market-cell')).toHaveCount(cells);
  const problems = await page.evaluate(() => {
    const area = document.querySelector('.market-scroll')!.getBoundingClientRect();
    return [...document.querySelectorAll<HTMLElement>('.market-cell')]
      .filter((el) => {
        const box = el.getBoundingClientRect();
        return box.top < area.top - 1 || box.bottom > area.bottom + 1 || el.scrollWidth > el.clientWidth + 1;
      })
      .map((el) => el.dataset.value);
  });
  expect(problems).toEqual([]);
};

test.describe('1849', () => {
  test('marks each zone and says whether the phase has opened it', async ({ page }) => {
    await open(page, state1849);
    await expect(page.locator('.legend-label')).toHaveText([
      'Par', 'Par, 6H: open', 'Par, 10H: not yet', 'Blue zone, 16H: not yet', 'Company closes', 'Ends the game',
    ]);
    await expect(page.locator('.market-cell.is-closed')).toHaveCount(2);
    await expect(page.locator('.market-cell[data-value="216"] .zone-mark')).toHaveText('10H');
    await expect(page.locator('.market-cell[data-value="216"]')).toHaveAttribute('aria-label', /not open yet/);
    await expect(page.locator('.market-cell[data-value="144"] .zone-mark')).toHaveText('P');
  });

  test('shows the last phase with every zone open', async ({ page }) => {
    await open(page, { ...state1849, phase: '16H' });
    await expect(page.locator('.dashboard-header .stage-badge')).toHaveText('Phase 16H');
    await expect(page.locator('.market-cell.is-closed')).toHaveCount(0);
  });

  test('shows the start order, options, bond, E-token and last certificate', async ({ page }) => {
    await open(page, state1849, 1920, 1080);
    await expect(page.locator('.start-slot')).toHaveText(['✓AFG', '✓IFT', 'CTL next', 'SFA']);
    await expect(page.locator('.feature-pill')).toHaveText(['Bonds', 'Station tokens']);
    await expect(card(page, 'AFG')).toContainText('Last 20%: BRUNO');
    await expect(card(page, 'AFG').locator('.bond-row')).toHaveText(/Bond L\.500\s*L\.50 each OR/);
    await expect(card(page, 'IFT').locator('.flag-chip')).toHaveText(['E-token']);
    // 3 × (100 − 100 for the bond) + 500, and 750 off after a rescue.
    await expect(page.locator('.player-row', { hasText: 'ANNA' }).locator('.total-value')).toHaveText('L.500');
    await expect(page.locator('.player-row', { hasText: 'BRUNO' }).locator('.total-value')).toHaveText('L.-250');
  });

  test('no start order once every company has started', async ({ page }) => {
    await open(page, { ...state1849, startOrder: ['AFG', 'IFT'] });
    await expect(card(page, 'AFG')).toBeVisible();
    await expect(page.locator('.start-order')).toHaveCount(0);
  });

  test('phone: phase in the bar, bond and last certificate in your section', async ({ page }) => {
    await page.addInitScript(() => {
      if (!localStorage.getItem('18sh-me:LogTestGame')) localStorage.setItem('18sh-me:LogTestGame', 'ANNA');
    });
    await open(page, state1849, 390, 844);
    await expect(page.locator('.phone-bar .stage-badge')).toHaveText('Phase 6H');
    await expect(page.locator('#zone-you .company')).toContainText(/Bond\s*L\.500\s*Interest each OR\s*L\.50/);
    await page.evaluate(() => localStorage.setItem('18sh-me:LogTestGame', 'BRUNO'));
    await page.reload();
    await expect(page.locator('#zone-you .holding')).toContainText('with the last 20%');
  });
});

test.describe('1862', () => {
  for (const [width, height] of [[1920, 1080], [1366, 768], [390, 844]]) {
    test(`all 67 market cells fit at ${width}x${height}`, async ({ page }) => {
      await open(page, state1862, width, height);
      await expectMarketFits(page, 67);
      const size = await page.locator('.cell-value').first().evaluate((el) => parseFloat(getComputedStyle(el).fontSize));
      expect(size).toBeGreaterThanOrEqual(width === 1920 ? 18 : 12);
      await expect(page.locator('.legend-label')).toHaveText([
        'Par, any company', 'Par, unchartered only', 'First share sold: price stays',
        'First two sold: price stays', 'Company closes', 'Ends the game',
      ]);
    });
  }

  test('badges say what is special about a company', async ({ page }) => {
    await open(page, state1862);
    await expect(card(page, 'ECR').locator('.flag-chip')).toHaveText(['Chartered', 'No trains: half value', '3 station tokens']);
    await expect(card(page, 'ESR').locator('.flag-chip')).toHaveText(['Unchartered', '5 station tokens']);
    await expect(card(page, 'WVR').locator('.flag-chip')).toHaveText(['Receivership', 'Chartered', '3 station tokens']);
    await expect(card(page, 'WNR').locator('.flag-chip')).toHaveText(['Can start again']);
    // Purple on navy is unreadable: the letters keep their hue and turn light.
    await expect(card(page, 'ECR').locator('.company-name')).toHaveCSS('color', 'rgb(220, 210, 220)');
    // Shares without trains count at 47, half of 95 rounded down.
    await expect(page.locator('.player-row', { hasText: 'ANNA' }).locator('.total-value')).toHaveText('£735');
    await expect(page.locator('.stage-badge')).toHaveCount(0);
  });

  test('says when the LNER has formed', async ({ page }) => {
    await open(page, { ...state1862, lnerFormed: true });
    await expect(page.locator('.dashboard-header .stage-badge')).toHaveText('LNER formed');
    // Selling moves no price any more, so those cells are plain.
    await expect(page.locator('.legend-label', { hasText: 'price stays' })).toHaveCount(0);
    await expect(card(page, 'WNR').locator('.flag-chip')).toHaveCount(0);
  });
});

test('rules facts give the float percentage of each game', async ({ page }) => {
  await open(page, state1862);
  const fact = (key: string) => page.locator(`.rule-fact[data-fact="${key}"]`);
  await expect(fact('float')).toHaveText('Floats at 50%');
  await expect(fact('presidency')).toHaveText('30% director cert');

  const profile = state1849.rulesProfile!;
  await open(page, state1849);
  await expect(fact('float')).toHaveText('Floats at 20%');
  for (const [variant, percent] of [['1889 Shikkoku', '50%'], ['1830', '60%']]) {
    await open(page, { ...state1849, gameVariant: variant, rulesProfile: { ...profile, variant, floatMode: 'full' } });
    await expect(fact('float')).toHaveText('Full cap');
    await expect(fact('float')).toHaveAttribute('title', new RegExp(`floats at ${percent} sold`));
  }
});

test('history reads well with the new commands', async ({ page }) => {
  const log = [
    entry(1, 'AFG', 'loan', 'AFG issues a L.500 bond (+L.500)', ['AFG price L.77 → L.68']),
    entry(2, 'AFG', 'pay_revenue', 'AFG pays full dividends (L.140 @ L.14/share)', ['ANNA +L.42']),
    entry(3, 'AFG', 'company_done', 'AFG done for OR 2.1', ['AFG pays L.50 bond interest']),
    entry(4, 'IFT', 'company_done', 'IFT done for OR 2.1', ['IFT does not run — withholds L.0, price L.100 → L.90']),
    entry(5, '', 'phase', 'Phase 10H', ['10H: par 216 is now available']),
    entry(6, 'BONDS', 'option', 'Option bonds on'),
  ];
  await open(page, { ...state1849, log });
  const rows = page.locator('.log-entry');
  await expect(rows).toHaveCount(4);
  await expect(rows.nth(0)).toHaveText('Option bonds on');
  await expect(rows.nth(1)).toContainText('par 216 is now available');
  await expect(rows.nth(1)).not.toContainText('10H: ');
  await expect(rows.nth(2)).toContainText('does not run');
  await expect(rows.nth(2).locator('.entry-price')).toHaveText('L.100 → L.90');
  await expect(rows.nth(3).locator('.entry-summary')).toHaveText(['issues a L.500 bond', /^pays full dividends/]);
  await expect(rows.nth(3).locator('.entry-effects')).toHaveText('ANNA +L.42 · pays L.50 bond interest');

  await open(page, {
    ...state1862,
    log: [
      entry(1, 'ECR', 'par', 'ECR par set to £54 (chartered)', ['ANNA wins the obligation with a £20 bid and buys the 3-share director certificate for £162']),
      entry(2, 'ANNA', 'buy', 'ANNA buys 2 ESR @ £56 from the treasury', ['ESR floats at 50% — choose 2–7 tokens from the treasury: ESR tokens <n>']),
      entry(3, 'ESR', 'merge', 'WNR merges into ESR at £100 (par £100)', [
        'New share price: £100 (par: £100)', 'ANNA returns a 30% share of WNR to the market',
        'WNR moves £235 to ESR', 'All 10 WNR shares are in the market; WNR restarts',
      ]),
    ],
  });
  await expect(rows.nth(2)).toContainText('starts at par £54, chartered');
  await expect(rows.nth(2)).toContainText('ANNA bids £20 and buys the 30% certificate for £162');
  await expect(rows.nth(1).locator('.entry-effects')).toHaveText('ESR floats');
  await expect(rows.nth(0).locator('.entry-effects')).toHaveText('WNR moves £235 to ESR · WNR can start again');
});
