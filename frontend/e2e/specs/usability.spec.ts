import { test, expect, type Page } from '@playwright/test';
import type { GameState, LogEntry } from '../../src/lib/types';
import { createTestGame, cleanupTestGames } from '../fixtures/games';
import { fullMockState, mockWebSocketState } from '../fixtures/mock-state';

/** What people at the table stumbled over: small screens, the television, similar colours, the keyboard. */

const PHONE = { width: 390, height: 844 };
const LAPTOP = { width: 1366, height: 768 };
const TV = { width: 1920, height: 1080 };

const company = (name: string, extra = {}) => ({
  name, cash: 300, value: 100, shareSize: 10, par: 100, floated: true, income: 0, lastRevenue: 80, ...extra,
});
const player = (name: string, color: string) => ({ name, cash: 400, income: 0, color });

/** Saved to disk and served by the real backend, with the real market and map. */
function save1830(name = 'table1830') {
  createTestGame(name, {
    gameVariant: '1830', currency: '$', round: 'OR', roundNumber: 2, orNumber: 1,
    players: { ALICE: player('ALICE', '#C45C5C'), BOB: player('BOB', '#4A6FA5') },
    companies: {
      'B&O': company('B&O', { value: 100, marketPos: 6, marketCell: { row: 0, col: 6 }, president: 'ALICE' }),
      'C&O': company('C&O', { value: 90, marketPos: 106, marketCell: { row: 1, col: 6 }, president: 'BOB' }),
      PRR: company('PRR', { value: 90, marketPos: 106, marketCell: { row: 1, col: 6 }, president: 'BOB' }),
    },
    shares: [
      { owner: 'ALICE', company: 'B&O', count: 6 },
      { owner: 'BOB', company: 'C&O', count: 6 },
      { owner: 'BOB', company: 'PRR', count: 6 },
    ],
    privates: [
      { name: 'SVN', faceValue: 20, revenue: 5, owner: 'ALICE', soldFor: 20 },
      { name: 'D&H', faceValue: 70, revenue: 15, owner: 'PRR', soldFor: 70 },
      { name: 'M&H', faceValue: 110, revenue: 20, owner: '', soldFor: 0 },
    ],
    turnOrder: ['ALICE', 'BOB'], orQueue: ['PRR', 'C&O', 'B&O'], activeCompany: 'PRR',
  } as never);
}

const openGame = async (page: Page, name: string, size: { width: number; height: number }) => {
  await page.setViewportSize(size);
  await page.goto(`/?game=${name}&host=localhost&port=9998`);
  await expect(page.locator('.players-card')).toBeVisible();
};

test.beforeEach(() => cleanupTestGames());
test.afterAll(() => cleanupTestGames());

test.describe('Market', () => {
  test('every 1830 price can be read and reached on a phone', async ({ page }) => {
    save1830();
    await openGame(page, 'table1830', PHONE);
    await expect(page.locator('.market-panel .swipe-hint')).toBeVisible();

    const cells = page.locator('.market-panel .cell-value');
    expect(await cells.count()).toBeGreaterThan(90);
    const faulty = await cells.evaluateAll((all) =>
      all.filter((el) => {
        const cell = el.parentElement!;
        const [a, b] = [el.getBoundingClientRect(), cell.getBoundingClientRect()];
        return !/\d/.test(el.textContent!) || parseFloat(getComputedStyle(el).fontSize) < 12 ||
          el.scrollWidth > el.clientWidth + 1 || a.left < b.left - 1 || a.right > b.right + 1;
      }).map((el) => el.textContent)
    );
    expect(faulty).toEqual([]);

    // The last column comes into view by swiping the market, not the page.
    await cells.filter({ hasText: '350' }).scrollIntoViewIfNeeded();
    await expect(cells.filter({ hasText: '350' })).toBeInViewport();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(PHONE.width);
  });

  for (const size of [PHONE, LAPTOP, TV]) {
    test(`tokens carry company names at ${size.width}x${size.height}`, async ({ page }) => {
      save1830();
      await openGame(page, 'table1830', size);
      for (const name of ['B&O', 'C&O', 'PRR']) {
        await expect(page.locator('.market-panel').getByText(name, { exact: true }).first()).toBeVisible();
      }
    });
  }
});

test('companies with the same colour keep it and differ by a band', async ({ page }) => {
  save1830();
  await openGame(page, 'table1830', LAPTOP);
  const card = (name: string) => page.locator('.company-card').filter({ has: page.getByText(name, { exact: true }) });
  await expect(card('B&O')).toHaveCSS('background-color', 'rgb(74, 111, 165)');
  await expect(card('C&O')).toHaveCSS('background-color', 'rgb(74, 111, 165)');

  const band = (name: string) => card(name).evaluate((el) => getComputedStyle(el).backgroundImage);
  const [one, other, plain] = [await band('B&O'), await band('C&O'), await band('PRR')];
  expect(one).not.toBe('none');
  expect(other).not.toBe('none');
  expect(one).not.toBe(other);
  expect(plain).toBe('none');
});

test('the shared screen shows who owns the private companies', async ({ page }) => {
  save1830();
  await openGame(page, 'table1830', TV);
  const owners = page.getByRole('region', { name: 'Private companies' }).getByRole('listitem');
  await expect(owners).toHaveText([/ALICE\s*SVN/, /PRR\s*D&H/]);
});

test('nothing on the television is smaller than 14px or falls off the page', async ({ page }) => {
  save1830();
  await openGame(page, 'table1830', TV);
  await expect(page.locator('.company-card')).toHaveCount(3);
  const found = await page.evaluate(() => {
    const small: string[] = [];
    const above = document.querySelector('.market-panel .crowded')?.textContent ?? '';
    const walk = document.createTreeWalker(document.querySelector('.dashboard-body')!, NodeFilter.SHOW_TEXT);
    for (let node = walk.nextNode(); node; node = walk.nextNode()) {
      const text = node.textContent!.trim();
      const el = node.parentElement!;
      if (!text || !el.checkVisibility()) continue;
      // Two tokens in one market cell are small, so the line above the board names them.
      if (el.closest('.market-grid') && el.matches('.chip-ticker') && above.includes(text)) continue;
      if (parseFloat(getComputedStyle(el).fontSize) < 14) small.push(`${el.className}: ${text}`);
    }
    const root = document.documentElement;
    return { small, over: [root.scrollWidth - innerWidth, root.scrollHeight - innerHeight] };
  });
  expect(found).toEqual({ small: [], over: [0, 0] });
});

test.describe('Map', () => {
  const url = '/map?game=table1830&host=localhost&port=9998';
  const place = (page: Page, coord: string) =>
    page.locator(`[data-hex="${coord}"]`).evaluate((el) => {
      const { x, y, width } = el.getBoundingClientRect();
      return [x, y, width].map(Math.round);
    });

  test('a phone starts at the home of the operating company and keeps the scale', async ({ page }) => {
    save1830();
    await page.setViewportSize(PHONE);
    await page.goto(url);
    const home = page.locator('[data-hex="H12"]'); // Altoona, PRR
    await expect(home).toBeInViewport({ ratio: 1 });

    const before = await place(page, 'H12');
    expect(before[2]).toBeGreaterThanOrEqual(44);
    await page.locator('[data-hex="F12"]').click();
    await expect(page.getByLabel('Edit hex')).toBeVisible();
    expect(await place(page, 'H12')).toEqual(before);
  });

  test('several missed turns fold into one button', async ({ page }) => {
    createTestGame('table1830', {
      gameVariant: '1830', currency: '$', round: 'OR', roundNumber: 1, orNumber: 1,
      companies: {
        PRR: company('PRR', { done: true }), NYC: company('NYC', { done: true }), 'B&O': company('B&O'),
      },
      orQueue: ['PRR', 'NYC', 'B&O'], activeCompany: 'B&O',
    } as never);
    await page.goto(url);
    const missed = page.getByTestId('missed');
    const fold = missed.getByRole('button', { name: '2 turns without a tile' });
    await expect(fold).toHaveAttribute('aria-expanded', 'false');
    await expect(missed.getByRole('button')).toHaveCount(1);
    await fold.click();
    await missed.getByRole('button', { name: 'NYC · OR 1.1' }).click();
    await expect(page.getByTestId('turn')).toHaveText('NYC · OR 1.1');
    await expect(missed.getByRole('button')).toHaveCount(1);
  });

  test('best routes say when the home station is missing', async ({ page }) => {
    createTestGame('usa', {
      gameVariant: '18USA', currency: '$', bankSize: 0, round: 'OR', roundNumber: 1, orNumber: 1,
      companies: { GN: company('GN') }, orQueue: ['GN'], activeCompany: 'GN',
    } as never);
    await page.goto('/map?game=usa&host=localhost&port=9998');
    await page.getByRole('button', { name: 'Best routes' }).click();
    const sheet = page.getByRole('region', { name: 'Best routes' });
    await expect(sheet.getByRole('status')).toContainText('GN has no home station on the map');
    await expect(sheet.getByRole('status')).toContainText('tap the hex of its home city');
    await expect(sheet).not.toContainText('Total');
  });

  test('the keyboard reaches the map in one stop and walks with the arrows', async ({ page }) => {
    save1830();
    await page.setViewportSize(LAPTOP);
    await page.goto(url);
    await expect(page.locator('[data-hex]').first()).toBeVisible();
    await expect(page.locator('[data-hex][tabindex="0"]')).toHaveCount(1);
    const focused = () => page.evaluate(() => document.activeElement?.getAttribute('data-hex'));

    for (let i = 0; i < 6 && !(await focused()); i++) await page.keyboard.press('Tab');
    expect(await focused()).toBe('H12');
    await page.keyboard.press('ArrowRight');
    expect(await focused()).toBe('H14');
    await page.keyboard.press('Enter');
    const sheet = page.getByRole('region', { name: 'Edit hex' });
    await expect(sheet).toBeFocused();
    await expect(sheet).toContainText('H14');
    await page.keyboard.press('Escape');
    await expect(sheet).toHaveCount(0);
    expect(await focused()).toBe('H14');
  });
});

test('each round label stands above the events of its own round', async ({ page }) => {
  const entry = (seq: number, round: 'SR' | 'OR', summary: string, command = 'buy', actor = 'Alice'): LogEntry => ({
    seq, time: '10:00', round, roundNumber: 1, orNumber: round === 'OR' ? 1 : undefined, actor, command, summary, effects: [],
  });
  await mockWebSocketState(page, {
    ...fullMockState,
    log: [
      entry(1, 'SR', 'Alice buys 1 PRR @ $100'),
      entry(2, 'OR', 'Next OR 1.1', 'next_round', ''),
      entry(3, 'OR', 'Alice buys 2 NYC @ $90'),
    ],
  });
  await page.goto('/?game=LogTestGame&port=9998');
  await expect(page.locator('.log-entries > *')).toHaveText([/OR 1\.1/, /NYC/, /SR 1/, /PRR/]);
});

test('a phone says it is offline, also further down the page', async ({ page }) => {
  let connections = 0;
  await page.routeWebSocket(/\/ws/, (ws) => {
    if (connections++) return void ws.close();
    ws.send(JSON.stringify({ type: 'state', payload: fullMockState }));
    setTimeout(() => ws.close(), 1000);
  });
  await openGame(page, 'LogTestGame', PHONE);
  await page.locator('#zone-history').scrollIntoViewIfNeeded();
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  await expect(page.locator('.phone-offline')).toBeInViewport();
  await expect(page.locator('.phone-offline')).toContainText('Offline, reconnecting');
});

test('says that the bank of 18USA is unlimited', async ({ page }) => {
  await mockWebSocketState(page, { ...fullMockState, bankSize: 0 });
  await openGame(page, 'LogTestGame', LAPTOP);
  await expect(page.locator('.hstat-bank')).toHaveText('Bank: unlimited');
});

test('says that an unset bank size of 18Mex is not set', async ({ page }) => {
  await mockWebSocketState(page, { ...fullMockState, gameVariant: '18Mex', bankSize: 0 });
  await openGame(page, 'LogTestGame', LAPTOP);
  await expect(page.locator('.hstat-bank')).toHaveText('Bank: not set');
  await page.getByRole('button', { name: 'Settings', exact: true }).click();
  await expect(page.locator('.settings-panel')).toContainText('Not set');
  await expect(page.locator('.settings-panel')).not.toContainText('Unlimited');
});

for (const [button, title] of [['Settings', 'Game Settings'], ['Join', 'Scan to join']]) {
  test(`${button}: the keyboard stays in the dialog and returns`, async ({ page }) => {
    save1830();
    await openGame(page, 'table1830', LAPTOP);
    const opener = page.getByRole('button', { name: button, exact: true });
    await opener.focus();
    await page.keyboard.press('Enter');
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText(title);
    for (const key of ['Tab', 'Tab', 'Tab', 'Tab', 'Shift+Tab', 'Shift+Tab', 'Shift+Tab']) {
      await page.keyboard.press(key);
      expect(await dialog.evaluate((el) => el.contains(document.activeElement))).toBe(true);
    }
    await page.keyboard.press('Escape');
    await expect(dialog).toHaveCount(0);
    await expect(opener).toBeFocused();
  });
}
