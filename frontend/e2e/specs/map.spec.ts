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

test('the open tile picker follows a change made on another page', async ({ page, context }) => {
  await page.goto(url);
  const other = await context.newPage();
  await other.goto(url);
  await hex(page, 'E2 Matsuyama').click();
  await expect(page.getByRole('button', { name: 'Tile 57' })).toBeVisible();

  await hex(other, 'E2 Matsuyama').click();
  await other.getByRole('button', { name: 'Tile 57' }).click();
  await expect(hex(page, 'E2 Matsuyama')).toHaveAttribute('data-tile', /^57\//);

  // The first page now offers upgrades of 57 and has nothing of its own to undo.
  await expect(page.getByRole('button', { name: 'Tile 205' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Undo' })).toHaveCount(0);
  // The page that laid it can still take it back.
  await expect(other.getByRole('button', { name: 'Undo' })).toBeVisible();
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

async function layTurned(page: Page, name: string, tile: string, rot: number) {
  await hex(page, name).click();
  const button = page.getByRole('button', { name: `Tile ${tile}`, exact: true });
  await expect(async () => {
    if ((await hex(page, name).getAttribute('data-tile')) !== `${tile}/${rot}`) await button.click();
    await expect(hex(page, name)).toHaveAttribute('data-tile', `${tile}/${rot}`, { timeout: 300 });
  }).toPass();
}

test('draws the best routes and follows changes', async ({ page }) => {
  await page.goto(url);
  await layTurned(page, 'E2 Matsuyama', '5', 4);

  await page.getByRole('button', { name: 'Best routes' }).click();
  const panel = page.getByLabel('Best routes', { exact: true });
  await panel.getByRole('button', { name: 'Add 3-train' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total ¥50');
  await expect(page.getByTestId('route')).toHaveCount(1);

  // Another tile while the routes stay on the map.
  await layTurned(page, 'F3 Saijou', '57', 2);
  const total = page.getByRole('button', { name: /^IR ¥/ });
  await expect(total).toHaveText('IR ¥70');
  await page.screenshot({ path: 'test-results/routes-hex.png' });
  await total.click();

  await panel.getByRole('button', { name: 'Add D-train' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total ¥140');
  await panel.getByRole('button', { name: 'Add D-train' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total ¥160');
  await expect(page.getByTestId('route')).toHaveCount(2);
  await page.setViewportSize({ width: 390, height: 800 });
  await page.screenshot({ path: 'test-results/routes.png' });
  await panel.getByRole('button', { name: 'Close' }).click();
  await expect(page.getByTestId('route')).toHaveCount(0);
});

test('plays 18USA with its setup, bonuses and private companies', async ({ page }) => {
  createTestGame('usatest', {
    gameVariant: '18USA', currency: '$', round: 'OR', roundNumber: 1, orNumber: 1,
    companies: { PRR: company('PRR'), UP: company('UP') }, orQueue: ['PRR', 'UP'], activeCompany: 'PRR',
  } as never);
  await page.goto('/map?game=usatest&host=localhost&port=9998');
  await expect(page.getByText('7 red areas have no value yet')).toBeVisible();
  await page.getByRole('button', { name: 'Setup' }).click();
  const setup = page.getByLabel('Setup', { exact: true });
  await setup.getByRole('button', { name: 'Denver' }).click();
  await expect(hex(page, 'E11 Denver')).toHaveAttribute('data-tile', 'X04/0');
  await setup.getByLabel('Mexico').selectOption('30/40/50/60');
  await setup.getByRole('button', { name: 'Close' }).click();
  await expect(page.getByText('6 red areas have no value yet')).toBeVisible();

  await layTurned(page, 'B8 Helena', '57', 1);
  await page.getByRole('button', { name: 'PRR', exact: true }).click();
  await layTurned(page, 'B10', '9', 1);
  await layTurned(page, 'B12', '9', 1);
  await page.getByRole('button', { name: 'Add +10', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Remove +10' })).toBeVisible();
  await layTurned(page, 'B14 Fargo', '57', 1);

  // New York has two cities with a slot each.
  await hex(page, 'D28 New York City').click();
  const cities = page.getByRole('button', { name: 'UP', exact: true });
  await expect(cities).toHaveCount(2);
  await cities.nth(1).click();
  await expect(cities.nth(1)).toHaveAttribute('aria-pressed', 'true');
  await expect(cities.nth(0)).toHaveAttribute('aria-pressed', 'false');

  await page.getByRole('button', { name: 'Best routes' }).click();
  const panel = page.getByLabel('Best routes', { exact: true });
  await panel.getByRole('button', { name: 'PRR' }).click();
  await panel.getByRole('button', { name: 'Add 5-train' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total $50');
  await panel.getByRole('button', { name: '+Pullman' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total $90');
  await panel.getByRole('button', { name: /Great Northern/ }).click();
  await expect(page.getByTestId('total')).toHaveText('Total $120');
  await page.setViewportSize({ width: 1500, height: 1250 });
  await page.screenshot({ path: 'test-results/usa.png' });
  await page.setViewportSize({ width: 390, height: 800 });
  await page.screenshot({ path: 'test-results/usa-phone.png' });

  // From phase 5 an empty city starts green.
  await hex(page, 'C17 Minneapolis').click();
  await expect(page.getByRole('button', { name: 'Tile 57' })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Tile 14' })).toBeVisible();
});

test('offers 18USA tiles by phase and around Norfolk', async ({ page }) => {
  createTestGame('usaoffer', {
    gameVariant: '18USA', currency: '$', round: 'OR', roundNumber: 1, orNumber: 1,
    companies: { PRR: company('PRR') }, orQueue: ['PRR'], activeCompany: 'PRR',
  } as never);
  const opened = new Promise<{ def: MapDef; board: Board }>((resolve) => {
    page.on('websocket', (ws) =>
      ws.on('framereceived', ({ payload }) => {
        const message = JSON.parse(String(payload));
        if (message.type === 'map' && message.payload.def) resolve(message.payload);
      })
    );
  });
  await page.goto('/map?game=usaoffer&host=localhost&port=9998');
  const { def, board } = await opened;
  const offer = (coord: string, newest: string, tiles: Board['tiles'] = {}, base = tiles[coord]) =>
    Object.fromEntries(
      candidates(def, { ...board, newest, tiles }, def.hexes.find((h) => h.coord === coord)!, base)
        .map((c) => [c.tile.id, [...c.rots].sort()])
    );

  // Norfolk G27 has its zero-revenue edge at F28, so green city tiles fit.
  expect(Object.keys(offer('G27', '5'))).toContain('15');
  const yellow = offer('G27', '2');
  expect(yellow['5']).toEqual(expect.arrayContaining([0, 1]));
  expect(yellow['6']).toEqual(expect.arrayContaining([0]));
  for (const [tile, rot] of [['5', 0], ['5', 1], ['6', 0]]) {
    expect(offer('G27', '5', { G27: { tile, rot } })).toHaveProperty('15');
  }

  // 18USA: green from phase 3, brown from phase 5, and brown normal cities
  // use the tile with the most exits that fits. Phase 3 can start at the end
  // of the 2nd OR without a 3-train on the map, so an unset or 2/2+ newest
  // train still offers the green upgrade.
  const yellowCity = { C17: { tile: '57', rot: 0 } };
  for (const newest of ['', '2', '2+', '3']) {
    expect(offer('C17', newest, yellowCity)).toHaveProperty('14');
  }
  const yellowTrack = { B10: { tile: '9', rot: 1 } };
  for (const newest of ['', '2', '2+']) {
    expect(Object.keys(offer('B10', newest, yellowTrack))).toContain('82');
  }
  const greenCity = { C17: { tile: '14', rot: 0 } };
  expect(offer('C17', '4', greenCity)).not.toHaveProperty('63');
  expect(Object.keys(offer('C17', '5', greenCity))).toEqual(['63']);
  const empty = offer('C17', '5');
  expect(Object.keys(empty).sort()).toEqual(['14', '15', '619']);
  expect(Object.keys(empty)).not.toContain('57');

  // The metropolis and New York keep their own labelled tiles.
  expect(offer('D28', '3')).toHaveProperty('X12');
  expect(offer('D28', '3')).not.toHaveProperty('X16');
  expect(offer('D28', '5', { D28: { tile: 'X12', rot: 0 } })).toHaveProperty('X16');
  expect(offer('D20', '3', { D20: { tile: 'X02', rot: 1 } })).toHaveProperty('592');
});

test('built pages join by QR on one port', async ({ page }) => {
  // The backend itself serves these, without ?host or ?port.
  await page.goto('http://localhost:9998/?game=maptest');
  await page.getByRole('button', { name: 'Join' }).click();
  await expect(page.getByRole('img', { name: 'QR code' })).toBeVisible();
  await expect(page.getByRole('link', { name: /^http:.*:9998\/\?game=maptest$/ })).toBeVisible();
  await page.screenshot({ path: 'test-results/join.png' });
  await page.goto('http://localhost:9998/map?game=maptest');
  await expect(hex(page, 'E2 Matsuyama')).toBeVisible();
});
test('plays 1830 with two-city New York and a double town', async ({ page }) => {
  createTestGame('map1830', {
    gameVariant: '1830', currency: '$', round: 'OR', roundNumber: 1, orNumber: 1,
    companies: { NYNH: company('NYNH'), PRR: company('PRR') },
    orQueue: ['NYNH', 'PRR'], activeCompany: 'NYNH',
  } as never);
  await page.goto('/map?game=map1830&host=localhost&port=9998');
  await expect(hex(page, 'G19 New York & Newark')).toBeVisible();
  await expect(hex(page, 'H12 Altoona')).toBeVisible();
  await expect(page.locator('.red-join').first()).toBeAttached();

  // New York & Newark has two cities, each with its own station slots.
  await hex(page, 'G19 New York & Newark').click();
  const sheet = page.getByLabel('Edit hex');
  await expect(sheet.getByText('City 1:')).toBeVisible();
  await expect(sheet.getByText('City 2:')).toBeVisible();
  await sheet.getByRole('button', { name: 'PRR', exact: true }).nth(1).click();
  await expect(sheet.getByRole('button', { name: 'PRR', exact: true }).nth(1)).toHaveAttribute('aria-pressed', 'true');
  await expect(sheet.getByRole('button', { name: 'PRR', exact: true }).nth(0)).toHaveAttribute('aria-pressed', 'false');
  await sheet.getByRole('button', { name: 'Close' }).click();

  // New Haven & Hartford is a double town; the 2-train runs from New York through one of them.
  await layTurned(page, 'F20 New Haven & Hartford', '55', 0);
  await page.getByRole('button', { name: 'Best routes' }).click();
  const panel = page.getByLabel('Best routes', { exact: true });
  await panel.getByRole('button', { name: 'NYNH' }).click();
  await panel.getByRole('button', { name: 'Add 2-train' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total $50');
  await page.setViewportSize({ width: 1500, height: 1250 });
  await page.screenshot({ path: '/tmp/opencode/ux/maps/1830-1500x1250.png' });
  await page.setViewportSize({ width: 390, height: 800 });
  await page.screenshot({ path: '/tmp/opencode/ux/maps/1830-390x800.png' });
});

test('plays 1846 with Chicago, east-west routes and the Mail Contract', async ({ page }) => {
  createTestGame('map1846', {
    gameVariant: '1846', currency: '$', round: 'OR', roundNumber: 1, orNumber: 1,
    companies: { PRR: company('PRR'), NYC: company('NYC') },
    orQueue: ['PRR', 'NYC'], activeCompany: 'PRR',
  } as never);
  await page.goto('/map?game=map1846&host=localhost&port=9998');
  await expect(hex(page, 'D6 Chicago')).toBeVisible();
  await expect(page.locator('.port')).toHaveCount(7);
  await expect(page.locator('.ew')).toHaveCount(11);
  await expect(page.locator('.red-join').first()).toBeAttached();

  // Steamboat: +40 is offered at the two-symbol ports Holland and Wheeling.
  await hex(page, 'B8 Holland').click();
  await expect(page.getByLabel('Edit hex').getByRole('button', { name: 'Add +40' })).toBeVisible();
  await page.getByLabel('Edit hex').getByRole('button', { name: 'Close' }).click();
  await hex(page, 'C5 Chicago Connections').click();
  await expect(page.getByLabel('Edit hex').getByRole('button', { name: 'Add +40' })).toHaveCount(0);
  await page.getByLabel('Edit hex').getByRole('button', { name: 'Close' }).click();

  // Chicago starts as four separate cities.
  await hex(page, 'D6 Chicago').click();
  const sheet = page.getByLabel('Edit hex');
  await expect(sheet.getByText('City 4:')).toBeVisible();
  await sheet.getByRole('button', { name: 'Close' }).click();

  // Green tiles need a 4-train; its phase still pays the first offboard values.
  await page.getByRole('button', { name: 'Best routes' }).click();
  let panel = page.getByLabel('Best routes', { exact: true });
  await panel.locator('select').selectOption('4');
  await panel.getByRole('button', { name: 'Close' }).click();

  // C5 W - D6 Chicago - D8 - C9 PRR - C11 - C13 - C15 Detroit - C17 E
  await layTurned(page, 'D6 Chicago', '298', 0);
  await layTurned(page, 'D8', '8', 1);
  await layTurned(page, 'C9 South Bend', '6', 4);
  await layTurned(page, 'C11', '9', 1);
  await layTurned(page, 'C13', '9', 1);
  await layTurned(page, 'C15 Detroit', '294', 0);
  await hex(page, 'C9 South Bend').click();
  const station = page.getByLabel('Edit hex');
  await station.getByRole('button', { name: 'PRR', exact: true }).click();
  await expect(station.getByRole('button', { name: 'PRR', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await station.getByRole('button', { name: 'Close' }).click();

  await page.getByRole('button', { name: 'Best routes' }).click();
  panel = page.getByLabel('Best routes', { exact: true });
  await panel.getByRole('button', { name: 'PRR' }).click();
  await panel.getByRole('button', { name: 'Add 3/5-train' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total $160');
  await panel.getByRole('button', { name: 'Remove 3/5-train' }).click();
  await panel.getByRole('button', { name: 'Add 4/6-train' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total $250');
  await panel.getByRole('button', { name: 'Remove 4/6-train' }).click();
  await panel.getByRole('button', { name: 'Add 5-train' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total $290');

  // Mail Contract adds 10 for each of the five visited stops.
  await panel.getByRole('button', { name: /Mail Contract/ }).click();
  await expect(page.getByTestId('total')).toHaveText('Total $340');
  await expect(panel.getByText('Mail Contract', { exact: true })).toBeVisible();
  await page.setViewportSize({ width: 1500, height: 1250 });
  await page.screenshot({ path: '/tmp/opencode/ux/maps/1846-1500x1250.png' });
  await page.setViewportSize({ width: 390, height: 800 });
  await page.screenshot({ path: '/tmp/opencode/ux/maps/1846-390x800.png' });
});

test('plays 1849 with ports, narrow gauge, the E-train and the earthquake', async ({ page }) => {
  createTestGame('map1849', {
    gameVariant: '1849', currency: '$', round: 'OR', roundNumber: 1, orNumber: 1,
    companies: { RCS: company('RCS'), ATA: company('ATA'), CTL: company('CTL') },
    orQueue: ['RCS', 'ATA', 'CTL'], activeCompany: 'RCS',
  } as never);
  await page.goto('/map?game=map1849&host=localhost&port=9998');
  // Numbers are on the x axis and letters on the y axis, including lower-case rows.
  await expect(hex(page, 'C5 Palermo')).toBeVisible();
  await expect(hex(page, 'a12')).toBeVisible();
  await expect(page.locator('.port')).toHaveCount(4);
  await expect(page.getByRole('button', { name: 'Messina earthquake' })).toHaveCount(0);

  // Palermo - plain track at B4 - Partinico, with the A5 port on the other arm.
  await layTurned(page, 'B4', '7', 5);
  await layTurned(page, 'D4 Partinico', '58', 1);
  await page.getByRole('button', { name: 'Best routes' }).click();
  let panel = page.getByLabel('Best routes', { exact: true });
  await panel.getByRole('button', { name: 'RCS' }).click();
  await panel.getByRole('button', { name: 'Add 4H-train' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total L.70');
  await panel.getByRole('button', { name: 'Remove 4H-train' }).click();

  // Siracusa - narrow track at L12 - Ragusa switches to normal track for Vittoria.
  await layTurned(page, 'L12', '78', 5);
  await layTurned(page, 'N10 Vittoria', '3', 3);
  await page.getByLabel('Edit hex').getByRole('button', { name: 'Close' }).click();
  await panel.getByRole('button', { name: 'ATA' }).click();
  await panel.getByRole('button', { name: 'Add 4H-train' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total L.30');
  await panel.getByRole('button', { name: 'Remove 4H-train' }).click();
  await panel.getByRole('button', { name: 'Add 6H-train' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total L.40');
  await page.setViewportSize({ width: 1500, height: 1250 });
  await page.screenshot({ path: '/tmp/opencode/ux/maps/1849-1500x1250.png' });
  await page.setViewportSize({ width: 390, height: 800 });
  await page.screenshot({ path: '/tmp/opencode/ux/maps/1849-390x800.png' });

  // Buying the first 12H enables the E-train and the Messina earthquake button.
  await panel.locator('select').selectOption('12H');
  await expect(page.getByRole('button', { name: 'Messina earthquake' })).toBeVisible();
  await panel.getByRole('button', { name: 'RCS' }).click();
  await panel.getByRole('button', { name: 'Add E-train' }).click();
  await expect(page.getByTestId('total')).toHaveText('Total L.120');
  await panel.getByRole('button', { name: 'Close' }).click();
  await hex(page, 'B14 Messina').click();
  const sheet = page.getByLabel('Edit hex');
  await sheet.getByRole('button', { name: 'CTL', exact: true }).click();
  await expect(sheet.getByRole('button', { name: 'CTL', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await sheet.getByRole('button', { name: 'Close' }).click();
  await page.getByRole('button', { name: 'Messina earthquake' }).click();
  await hex(page, 'B14 Messina').click();
  await expect(sheet.getByRole('button', { name: 'CTL', exact: true })).toHaveAttribute('aria-pressed', 'false');
  await sheet.getByRole('button', { name: 'Close' }).click();
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.screenshot({ path: '/tmp/opencode/map-desktop.png' });
});

test('plays 1862 with joint routes, subsidy, London link and hidden towns', async ({ page }) => {
  createTestGame('map1862', {
    gameVariant: '1862', currency: '$', round: 'OR', roundNumber: 1, orNumber: 1,
    companies: { 'WSTI': company('WSTI'), 'NE': company('NE') },
    orQueue: ['WSTI', 'NE'], activeCompany: 'WSTI',
  } as never);
  await page.goto('/map?game=map1862&host=localhost&port=9998');
  await expect(page.locator('.port')).toHaveCount(16);
  await expect(page.locator('.red-join').first()).toBeAttached();

  // NE at Bishop's Stortford next to the London offboards: needs the rail link.
  await layTurned(page, "B13 Bishop's Stortford", '57', 2);
  await page.getByRole('button', { name: 'Best routes' }).click();
  let panel = page.getByLabel('Best routes', { exact: true });
  await panel.getByRole('button', { name: 'NE', exact: true }).click();
  await panel.getByRole('button', { name: 'Add 2E*-train' }).click();
  await expect(page.getByTestId('total')).toContainText('Total £0');
  await panel.getByRole('button', { name: /London rail link/ }).click();
  await expect(page.getByTestId('total')).toContainText('Total £120');
  await expect(page.getByTestId('total')).toContainText('Revenue £120');
  await expect(page.getByTestId('total')).toContainText('Subsidy £0');
  await expect(page.getByTestId('route')).toHaveCount(1);
  await panel.getByRole('button', { name: 'Close' }).click();

  // WSTI: Wisbech - March - Cambridge, local 3L pays 80 and earns 30 subsidy.
  await layTurned(page, 'B5 Wisbech', '57', 0);
  await layTurned(page, 'B7 March', '57', 0);
  await layTurned(page, 'B9 Cambridge', '790', 0);
  await page.getByRole('button', { name: 'Best routes' }).click();
  panel = page.getByLabel('Best routes', { exact: true });
  await panel.getByRole('button', { name: 'WSTI', exact: true }).click();
  await panel.getByRole('button', { name: 'Add 3L-train' }).click();
  await expect(page.getByTestId('total')).toContainText('Total £110');
  await expect(page.getByTestId('total')).toContainText('Revenue £80');
  await expect(page.getByTestId('total')).toContainText('Subsidy £30');
  await expect(page.getByTestId('route')).toHaveCount(1);
  await expect(panel).toContainText('Wisbech – March – Cambridge');

  // The starred NE train keeps its last run after the newer 3L is bought.
  await panel.getByRole('button', { name: 'NE', exact: true }).click();
  await expect(panel.getByText('2E* (last run)', { exact: false })).toBeVisible();
  await panel.getByRole('button', { name: 'Close' }).click();

  // Hidden town tiles share parent 18 and are shown under the parent number.
  await hex(page, 'D3 Hunstanton').click();
  await page.getByRole('button', { name: 'Tile 8852' }).click();
  await expect(hex(page, 'D3 Hunstanton')).toHaveAttribute('data-tile', /^8852\//);
  await page.getByRole('button', { name: 'Close' }).click();
  await hex(page, 'D3 Hunstanton').click();
  const firstTown = page.getByRole('button', { name: 'Tile 18_1a' });
  await expect(firstTown).toBeVisible();
  await expect(firstTown).toContainText('#18');
  await expect(firstTown).toContainText('1 town');
  await expect(page.getByRole('button', { name: 'Tile 18_2' })).toHaveCount(0);
  await firstTown.click();
  await expect(hex(page, 'D3 Hunstanton')).toHaveAttribute('data-tile', /^18_1a\//);
  await page.getByRole('button', { name: 'Close' }).click();
  await hex(page, 'D3 Hunstanton').click();
  const secondTown = page.getByRole('button', { name: 'Tile 18_2' });
  await expect(secondTown).toBeVisible();
  await expect(secondTown).toContainText('#18');
  await expect(secondTown).toContainText('2 towns');
  await secondTown.click();
  await expect(hex(page, 'D3 Hunstanton')).toHaveAttribute('data-tile', /^18_2\//);
  await page.getByRole('button', { name: 'Close' }).click();

  await page.getByRole('button', { name: 'Best routes' }).click();
  panel = page.getByLabel('Best routes', { exact: true });
  await panel.getByRole('button', { name: 'WSTI', exact: true }).click();
  await page.setViewportSize({ width: 1500, height: 1250 });
  await page.screenshot({ path: '/tmp/opencode/ux/maps/1862-1500x1250.png' });
  await page.setViewportSize({ width: 390, height: 800 });
  await page.screenshot({ path: '/tmp/opencode/ux/maps/1862-390x800.png' });
});

test('plays 1860 with the trains, leases and stages of the game', async ({ page }) => {
  // The trains come from the game: each step writes the game as the terminal would.
  const table = async (companies: Record<string, object>, trainsSold: Record<string, number>, more = {}) => {
    createTestGame('map1860', {
      gameVariant: '1860', currency: '£', round: 'OR', roundNumber: 1, orNumber: 1, auctionOver: true,
      companies: Object.fromEntries(Object.entries(companies).map(([name, own]) => [name, { ...company(name), ...own }])),
      orQueue: ['C&N', 'IOW'], activeCompany: 'C&N', trainsSold, ...more,
    } as never);
    await page.goto('/map?game=map1860&host=localhost&port=9998');
  };
  const panel = page.getByLabel('Best routes', { exact: true });
  const total = page.getByTestId('total');
  const trains = page.getByTestId('trains');
  const open = async (name: string) => {
    await page.getByRole('button', { name: 'Best routes' }).click();
    await panel.getByRole('button', { name, exact: true }).click();
  };

  // C&N: Cowes with a small station and a halt, the halt at Cement Mills, Newport.
  await table({ 'C&N': { trains: ['2+1'] }, IOW: { insolvent: true } }, { '2+1': 1 });
  await layTurned(page, 'F2 Cowes', '787', 0);
  await layTurned(page, 'F4 Cement Mills', '742', 3);
  await open('C&N');
  await expect(trains).toHaveText('Trains: 2+1');
  await expect(total).toContainText('Total £60');
  await expect(total).toContainText('Revenue £60 · Subsidy £0');
  await expect(panel).toContainText('passes Cowes, Cement Mills');
  await expect(panel.getByRole('button', { name: /^(Add|Remove|Lease) / })).toHaveCount(0);

  // The 2+1 trains are sold out: the insolvent IOW leases a 3+2 now. It runs
  // from Ryde Pier over Ryde Esplanade to Ryde: 40 and 20 for each station.
  await table({ 'C&N': { trains: ['3+2'] }, IOW: { insolvent: true } }, { '2+1': 5, '3+2': 1 });
  await layTurned(page, 'J4 Ryde', '5', 1);
  await layTurned(page, 'I3 Ryde Esp', '758', 0);
  await open('C&N');
  await expect(total).toContainText('Revenue £60 · Subsidy £20');
  await expect(page.getByTestId('route')).toHaveCount(1);
  await panel.getByRole('button', { name: 'IOW', exact: true }).click();
  await expect(trains).toHaveText('No train: leases a 3+2');
  await expect(total).toContainText('Total £100');
  await expect(panel).toContainText('Leased train: the company keeps this revenue');

  await table({ 'C&N': { trains: ['3+2'] }, IOW: { trains: ['3+2'] } }, { '2+1': 5, '3+2': 2 });
  await open('IOW');
  await expect(total).toContainText('Total £90');
  await expect(panel).not.toContainText('Leased train');
  await expect(panel).toContainText('Ryde Pier – Ryde Esp – Ryde');

  // Halts no longer count once the Southern Railway runs the trains, and no
  // more track is laid.
  const all = { '2+1': 5, '3+2': 4, '4+2': 3, '5+3': 2, '6+3': 2, '7+4': 1, '8+4': 1, '9+5': 1 };
  await table({ 'C&N': { trains: ['9+5'] }, IOW: { trains: ['8+4'] } }, all, { phase: '9', southernRound: 1, roundNumber: 2 });
  await open('C&N');
  await expect(page.getByTestId('stage')).toContainText('Southern Railway');
  await expect(total).toContainText('Revenue £60 · Subsidy £0');
  await panel.getByRole('button', { name: 'Close' }).click();
  await hex(page, 'D8').click();
  await expect(page.getByLabel('Edit hex')).toContainText('No tile can be laid here now.');
  await page.getByLabel('Edit hex').getByRole('button', { name: 'Close' }).click();
  await open('C&N');

  await page.setViewportSize({ width: 1500, height: 1250 });
  await page.screenshot({ path: '/tmp/opencode/ux/maps/1860-1500x1250.png' });
  await page.setViewportSize({ width: 390, height: 800 });
  await page.screenshot({ path: '/tmp/opencode/ux/maps/1860-390x800.png' });
});
