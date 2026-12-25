import { test, expect, type Page } from '@playwright/test';
import { createTestGame, cleanupTestGames } from '../fixtures/games';
import { candidates } from '../../src/lib/board';
import type { Board, MapDef } from '../../src/lib/types';

// Runs against the real backend: tiles are saved beside the game file.
const url = '/map?game=maptest&host=localhost&port=9998';

const company = (name: string, done = false) => ({
  name, cash: 100, value: 100, shareSize: 10, floated: true, done,
});

test.beforeEach(() => {
  cleanupTestGames();
  createTestGame('maptest', {
    gameVariant: '1889 Shikkoku',
    currency: '¥',
    round: 'OR',
    roundNumber: 1,
    orNumber: 1,
    companies: { AR: company('AR', true), IR: company('IR') },
    orQueue: ['AR', 'IR'],
    activeCompany: 'IR',
  } as never);
});
test.afterAll(() => cleanupTestGames());

const hex = (page: Page, name: string) => page.getByRole('button', { name, exact: true });

test('lays, rotates, upgrades and shares tiles', async ({ page, context }) => {
  await page.goto(url);
  await expect(page.getByTestId('turn')).toHaveText('IR · OR 1.1');
  await expect(page.getByTestId('missed')).toContainText('AR · OR 1.1');

  const other = await context.newPage();
  await other.goto(url);
  await expect(hex(other, 'E2 Matsuyama')).toBeVisible();

  const matsuyama = hex(page, 'E2 Matsuyama');
  await matsuyama.click();
  await page.getByRole('button', { name: 'Tile 57' }).click();
  await expect(matsuyama).toHaveAttribute('data-tile', /^57\//);
  await expect(hex(other, 'E2 Matsuyama')).toHaveAttribute('data-tile', /^57\//);
  await expect(page.getByTestId('turn')).toContainText('✓');

  const before = await matsuyama.getAttribute('data-tile');
  await page.getByRole('button', { name: 'Tile 6', exact: true }).click();
  await page.getByRole('button', { name: /Rotate/ }).click();
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(matsuyama).toHaveAttribute('data-tile', '');
  await page.getByRole('button', { name: 'Tile 57' }).click();
  await expect(matsuyama).toHaveAttribute('data-tile', before!);
  await page.getByRole('button', { name: 'Close' }).click();

  await page.reload();
  await expect(matsuyama).toHaveAttribute('data-tile', before!);
  await matsuyama.click();
  await expect(page.getByRole('button', { name: 'Tile 57' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Tile 205' }).click();
  await expect(matsuyama).toHaveAttribute('data-tile', /^205\//);
});

test('clears a missed turn and places a station', async ({ page }) => {
  await page.goto(url);
  await page.getByTestId('missed').getByRole('button').click();
  await expect(page.getByTestId('turn')).toHaveText('AR · OR 1.1');
  await page.getByRole('button', { name: 'No tile laid' }).click();
  await expect(page.getByTestId('missed')).toHaveCount(0);
  await expect(page.getByTestId('turn')).toHaveText('IR · OR 1.1');

  await hex(page, 'B7 Uwajima').click();
  const sheet = page.getByLabel('Edit hex');
  await sheet.getByRole('button', { name: 'IR' }).click();
  await expect(sheet.getByRole('button', { name: 'IR' })).toHaveAttribute('aria-pressed', 'true');
  await sheet.getByRole('button', { name: 'SR' }).click();
  await expect(page.getByRole('alert')).toContainText('no free station slot');
});

test('works on a phone and links from the dashboard', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto('/?game=maptest&host=localhost&port=9998');
  await page.getByRole('link', { name: 'Map' }).click();
  await hex(page, 'D3').click();
  await page.getByRole('button', { name: 'Tile 9' }).click();
  await expect(hex(page, 'D3')).toHaveAttribute('data-tile', /^9\//);
  await page.screenshot({ path: '/tmp/opencode/map-phone.png' });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.screenshot({ path: '/tmp/opencode/map-desktop.png' });
});

test('offers only legal tiles', async ({ page }) => {
  const opened = new Promise<{ def: MapDef; board: Board }>((resolve) => {
    page.on('websocket', (ws) =>
      ws.on('framereceived', ({ payload }) => {
        const message = JSON.parse(String(payload));
        if (message.type === 'map' && message.payload.def) resolve(message.payload);
      })
    );
  });
  await page.goto(url);
  const { def, board } = await opened;
  const offer = (coord: string, tiles: Board['tiles'] = {}, base = tiles[coord]) =>
    Object.fromEntries(
      candidates(def, { ...board, tiles }, def.hexes.find((h) => h.coord === coord)!, base)
        .map((c) => [c.tile.id, [...c.rots].sort()])
    );

  expect(offer('I4')).toHaveProperty('438'); // H label
  expect(Object.keys(offer('I4'))).toEqual(['438']);
  expect(offer('K4')).toEqual({ '440': [0] }); // printed track must be kept
  expect(offer('F9')).toEqual({ '465': [2] });
  expect(Object.keys(offer('J5')).sort()).toEqual(['3', '58']); // no port tile
  expect(offer('B11')).toHaveProperty('437');
  // A10: only edges 3 and 4 and 5 lead anywhere.
  expect(offer('A10')).toEqual({ '5': [3, 4], '6': [3] });
  // Straight track along 0-3 keeps that line when upgraded.
  expect(offer('D7', { D7: { tile: '9', rot: 0 } })['23']).toEqual([0, 3]);
  // Both #7 used elsewhere.
  expect(offer('D7', { D3: { tile: '7', rot: 0 }, D5: { tile: '7', rot: 0 } })).not.toHaveProperty('7');
});

test('built pages join by QR on one port', async ({ page }) => {
  // The backend itself serves these, without ?host or ?port.
  await page.goto('http://localhost:9998/?game=maptest');
  await page.getByRole('button', { name: 'Join' }).click();
  await expect(page.getByRole('img', { name: 'QR code' })).toBeVisible();
  await expect(page.getByRole('link', { name: /^http:.*:9998\/map\?game=maptest$/ })).toBeVisible();
  await page.screenshot({ path: 'test-results/join.png' });
  await page.goto('http://localhost:9998/map?game=maptest');
  await expect(hex(page, 'E2 Matsuyama')).toBeVisible();
});
