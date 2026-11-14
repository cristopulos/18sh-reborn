import { test, expect } from '@playwright/test';
import type { Page } from '@playwright/test';
import {
  linearMarketMockState,
  gridMarketMockState,
  draftMockState,
  engineSummaryMockState,
  engineDraftMockState,
  payloadColorMockState,
  currencyMarketMockState,
  zoneTokensMockState,
  legacyMockState,
  mockWebSocketState,
} from '../fixtures/mock-state';

/**
 * Phase F display: generic market renderer (linear strip + grid), the rules
 * badge row, the 1846 draft panel and payload-assigned company colors.
 *
 * The WebSocket state is mocked, so these tests pin the frontend contract
 * while the Go lane ships the same optional fields. Tracker-mode payloads
 * (no `rulesProfile`, no `marketLayout`) must render exactly as before.
 */

const goto = async (page: Page) => {
  await page.goto('/?game=LogTestGame&port=9998');
};

test.describe('Linear market (18USA)', () => {
  test('renders the horizontal strip with zone-tinted cells', async ({ page }) => {
    await mockWebSocketState(page, linearMarketMockState);
    await goto(page);

    const panel = page.locator('.market-panel');
    await expect(panel).toBeVisible();
    await expect(panel).toContainText('Stock Market');
    await expect(panel.locator('.market-kind')).toContainText('Linear');
    await expect(panel.locator('.market-strip')).toHaveCount(1);
    await expect(panel.locator('.market-grid')).toHaveCount(0);

    // One cell per printed column.
    await expect(panel.locator('.market-strip .market-cell')).toHaveCount(16);

    // Zone classes from the payload.
    await expect(panel.locator('.market-cell[data-col="0"]')).toHaveClass(/zone-liquidation/);
    await expect(panel.locator('.market-cell[data-col="1"]')).toHaveClass(/zone-acquisition/);
    await expect(panel.locator('.market-cell[data-col="4"]')).toHaveClass(/zone-par/);
    await expect(panel.locator('.market-cell[data-col="5"]')).toHaveClass(/zone-safe/);
    await expect(panel.locator('.market-cell[data-col="13"]')).toHaveClass(/zone-close/);
    await expect(panel.locator('.market-cell[data-col="2"]')).toHaveClass(/zone-none/);

    // Values are printed in the cell.
    await expect(panel.locator('.market-cell[data-col="4"] .cell-value')).toHaveText('50');
    await expect(panel.locator('.market-cell[data-col="0"] .cell-value')).toHaveText('0');

    // Safe cells carry the marker badge; no other zone does.
    await expect(panel.locator('.market-cell[data-col="5"] .zone-badge')).toHaveCount(1);
    await expect(panel.locator('.zone-badge')).toHaveCount(2);
  });

  test('tints every zone distinctly and flags the par cells', async ({ page }) => {
    await mockWebSocketState(page, linearMarketMockState);
    await goto(page);

    const backgroundImage = (col: number) =>
      page
        .locator(`.market-cell[data-col="${col}"]`)
        .evaluate((el) => getComputedStyle(el).backgroundImage);

    const [liquidation, par, safe, close] = await Promise.all([
      backgroundImage(0),
      backgroundImage(4),
      backgroundImage(5),
      backgroundImage(13),
    ]);

    // Tinted cells use gradients, and no two zones share one.
    for (const bg of [liquidation, par, safe, close]) {
      expect(bg).toContain('linear-gradient');
    }
    expect(new Set([liquidation, par, safe, close]).size).toBe(4);

    // Liquidation cells invert to light text.
    await expect(page.locator('.market-cell[data-col="0"] .cell-value')).toHaveCSS(
      'color',
      'rgb(242, 242, 242)'
    );

    // GT is still waiting to par → every par cell is outlined as a par target.
    const parCells = page.locator('.market-strip .market-cell.zone-par');
    const parTargets = page.locator('.market-strip .market-cell[data-par-target="true"]');
    await expect(parTargets).toHaveCount(await parCells.count());
    await expect(page.locator('.legend-par-target')).toContainText('Par available');
  });

  test('places company chips on their cells and stacks several per cell', async ({ page }) => {
    await mockWebSocketState(page, linearMarketMockState);
    await goto(page);

    // PRR sits at $50 (column 4).
    const prrCell = page.locator('.market-cell[data-col="4"]');
    await expect(prrCell.locator('.company-chip')).toHaveCount(1);
    await expect(prrCell.locator('.company-chip')).toHaveText('PRR');
    await expect(prrCell.locator('.company-chip')).toHaveAttribute('title', /PRR — \$50 · par \$50/);

    // NYC and SP share $70 (column 10) → two tiny chips, stacked vertically.
    const sharedCell = page.locator('.market-cell[data-col="10"]');
    const chips = sharedCell.locator('.company-chip');
    await expect(chips).toHaveCount(2);
    await expect(chips.nth(0)).toHaveText('NYC');
    await expect(chips.nth(1)).toHaveText('SP');

    const first = await chips.nth(0).boundingBox();
    const second = await chips.nth(1).boundingBox();
    expect(first).not.toBeNull();
    expect(second).not.toBeNull();
    expect(second!.y).toBeGreaterThan(first!.y + first!.height - 1);
    expect(Math.abs(second!.x - first!.x)).toBeLessThan(2);

    // RED companies are marked on the chip.
    await expect(chips.nth(1)).toHaveClass(/is-red/);

    // Companies without a market position are listed below the strip.
    const offMarket = page.locator('.off-market');
    await expect(offMarket).toBeVisible();
    await expect(offMarket).toContainText('Not on market');
    await expect(offMarket.locator('.off-chip')).toHaveCount(2);
    await expect(offMarket).toContainText('B&O');
    await expect(offMarket).toContainText('GT');
  });

  test('scrolls horizontally on narrow viewports', async ({ page }) => {
    await page.setViewportSize({ width: 600, height: 900 });
    await mockWebSocketState(page, linearMarketMockState);
    await goto(page);

    const scroller = page.locator('.market-scroll');
    await expect(scroller).toBeVisible();
    const overflow = await scroller.evaluate(
      (el) => el.scrollWidth - el.clientWidth
    );
    expect(overflow).toBeGreaterThan(0);
  });
});

test.describe('Grid market (1830)', () => {
  test('renders rows × columns with chips on their grid cell', async ({ page }) => {
    await mockWebSocketState(page, gridMarketMockState);
    await goto(page);

    const panel = page.locator('.market-panel');
    await expect(panel).toBeVisible();
    await expect(panel.locator('.market-kind')).toContainText('Grid · 2 × 8');
    await expect(panel.locator('.market-grid')).toHaveCount(1);
    await expect(panel.locator('.market-strip')).toHaveCount(0);
    await expect(panel.locator('.market-cell')).toHaveCount(16);

    // Row/column coordinates survive into the DOM.
    await expect(panel.locator('.market-cell[data-row="1"][data-col="0"]')).toBeVisible();
    await expect(panel.locator('.market-cell[data-row="1"][data-col="7"]')).toHaveClass(
      /zone-liquidation/
    );
    await expect(panel.locator('.market-cell[data-row="0"][data-col="5"]')).toHaveClass(/zone-safe/);
    await expect(panel.locator('.market-cell[data-row="0"][data-col="6"]')).toHaveClass(/zone-close/);

    // PRR/NYC share the row 0 col 2 cell; chips stack vertically.
    const shared = panel.locator('.market-cell[data-row="0"][data-col="2"]');
    const chips = shared.locator('.company-chip');
    await expect(chips).toHaveCount(2);
    await expect(chips.nth(0)).toHaveText('NYC');
    await expect(chips.nth(1)).toHaveText('PRR');
    const boxes = await Promise.all([chips.nth(0).boundingBox(), chips.nth(1).boundingBox()]);
    expect(boxes[1]!.y).toBeGreaterThan(boxes[0]!.y);

    // `marketCell` wins over a stale `marketPos: 0` on grid layouts.
    await expect(
      panel.locator('.market-cell[data-row="1"][data-col="5"] .company-chip')
    ).toHaveText('SP');
    await expect(
      panel.locator('.market-cell[data-row="0"][data-col="0"] .company-chip')
    ).toHaveCount(0);

    // Engine-encoded grid positions (row × 100 + col) resolve too.
    await expect(
      panel.locator('.market-cell[data-row="1"][data-col="1"] .company-chip')
    ).toHaveText('BO');
  });
});

test.describe('Rules badge row', () => {
  test('lists 18USA features and the resolved market/float/cert rules', async ({ page }) => {
    await mockWebSocketState(page, linearMarketMockState);
    await goto(page);

    const band = page.locator('.rules-band');
    await expect(band).toBeVisible();

    const features = band.locator('.feature-pill');
    await expect(features).toHaveCount(3);
    await expect(features.nth(0)).toHaveText('Loans');
    await expect(features.nth(0)).toHaveAttribute('data-feature', 'loans');
    await expect(features.nth(1)).toHaveText('M&A');
    await expect(features.nth(2)).toHaveText('Liquidation');

    await expect(band.locator('.rule-fact[data-fact="market"]')).toHaveText('Linear market');
    await expect(band.locator('.rule-fact[data-fact="float"]')).toHaveText('Full cap');
    await expect(band.locator('.rule-fact[data-fact="certs"]')).toHaveText('18USA certs');
    await expect(band.locator('.rule-fact[data-fact="presidency"]')).toHaveText('60% presidency');
  });

  test('shows Draft for 1846 and incremental capitalization', async ({ page }) => {
    await mockWebSocketState(page, draftMockState);
    await goto(page);

    const band = page.locator('.rules-band');
    await expect(band.locator('.feature-pill')).toHaveCount(1);
    await expect(band.locator('.feature-pill')).toHaveText('Draft');
    await expect(band.locator('.rule-fact[data-fact="float"]')).toHaveText('Incremental cap');
    await expect(band.locator('.rule-fact[data-fact="certs"]')).toHaveText('1846 certs');
    await expect(band.locator('.rule-fact[data-fact="presidency"]')).toHaveText('20% president cert');

    // Cert column header explains the variant rule.
    await expect(page.locator('.players-table thead .col-certs')).toContainText('Certs');
    await expect(page.locator('.players-table .cert-rule-badge')).toHaveText('by phase');
  });

  test('company cards show par and capitalization wording', async ({ page }) => {
    await mockWebSocketState(page, linearMarketMockState);
    await goto(page);

    const prr = page.locator('.company-card', { hasText: 'PRR' });
    await expect(prr.locator('.par-chip')).toContainText('Par');
    await expect(prr.locator('.par-chip .par-value')).toHaveText('$50');
    await expect(prr.locator('.float-chip')).toHaveText('Full cap');
    await expect(prr.locator('.float-chip')).toHaveAttribute('title', /10× par/);
  });

  test('normalizes the engine summary tokens (table / 60%-secure / mergers)', async ({ page }) => {
    await mockWebSocketState(page, engineSummaryMockState);
    await goto(page);

    const band = page.locator('.rules-band');

    // market/par/certLimits are folded into the rule facts; mergers+conversions
    // collapse into one M&A badge.
    const features = band.locator('.feature-pill');
    await expect(features).toHaveCount(4);
    await expect(features.nth(0)).toHaveText('Loans');
    await expect(features.nth(1)).toHaveText('M&A');
    await expect(features.nth(2)).toHaveText('Liquidation');
    await expect(features.nth(3)).toHaveText('Shorts');

    await expect(band.locator('.rule-fact[data-fact="certs"]')).toHaveText('18USA certs');
    await expect(band.locator('.rule-fact[data-fact="presidency"]')).toHaveText('60% presidency');
    await expect(band.locator('.rule-fact[data-fact="float"]')).toHaveText('Incremental cap');

    // The variant name resolves the ambiguous 'table' cert token.
    await expect(page.locator('.players-table .cert-rule-badge')).toHaveText('incl. privates');
  });
});

test.describe('1846 private draft', () => {
  test('lists remaining privates with face value, income and who took one', async ({ page }) => {
    await mockWebSocketState(page, draftMockState);
    await goto(page);

    const panel = page.locator('.draft-panel');
    await expect(panel).toBeVisible();
    await expect(panel).toContainText('Private Draft');
    await expect(panel.locator('.draft-progress')).toHaveText('1/3 drafted');

    const cards = panel.locator('.draft-card.is-available');
    await expect(cards).toHaveCount(2);
    await expect(cards.nth(0)).toContainText('Meteor');
    await expect(cards.nth(0)).toContainText('$40');
    await expect(cards.nth(0)).toContainText('$10');
    await expect(cards.nth(1)).toContainText('Steamboat');
    await expect(cards.nth(1)).toContainText('$160');

    await expect(panel.locator('.taken-chip')).toContainText('sluice');
    await expect(panel.locator('.taken-chip')).toContainText('Alice');
  });

  test('renders the engine draft block (visible cards, pick order)', async ({ page }) => {
    await mockWebSocketState(page, engineDraftMockState);
    await goto(page);

    const panel = page.locator('.draft-panel');
    await expect(panel).toBeVisible();
    await expect(panel.locator('.draft-card.is-available')).toHaveCount(2);
    await expect(panel.locator('.draft-card').nth(0)).toContainText('Michigan Southern');
    await expect(panel.locator('.draft-card').nth(0)).toContainText('$40');
    await expect(panel.locator('.draft-card').nth(1)).toContainText('BIG4');
    await expect(panel.locator('.draft-progress')).toHaveText('2 face up');
    await expect(panel.locator('.draft-turn')).toContainText('Alice');
  });
});

test.describe('Market currency & new zones', () => {
  test('prints the variant currency as a suffix on market prices and par chips', async ({ page }) => {
    await mockWebSocketState(page, currencyMarketMockState);
    await goto(page);

    const panel = page.locator('.market-panel');
    await expect(panel.locator('.market-currency')).toHaveText('Prices in ¥');
    await expect(panel.locator('.market-cell[data-col="4"] .cell-value')).toHaveText('50¥');
    await expect(panel.locator('.market-cell[data-col="15"] .cell-value')).toHaveText('90¥');

    // Tooltips use the same suffix convention.
    await expect(
      panel.locator('.market-cell[data-col="4"] .company-chip')
    ).toHaveAttribute('title', /PRR — 50¥ · par 50¥/);

    // Company cards stay consistent: par is printed with the suffix.
    await expect(
      page.locator('.company-card', { hasText: 'PRR' }).locator('.par-chip .par-value')
    ).toHaveText('50¥');
  });

  test('endgame cells get a strong gold emphasis, distinct from close/liquidation', async ({
    page,
  }) => {
    await mockWebSocketState(page, zoneTokensMockState);
    await goto(page);

    const endgame = page.locator('.market-cell[data-col="1"]');
    await expect(endgame).toHaveClass(/zone-endgame/);
    await expect(endgame).toHaveAttribute('data-zone', 'endgame');
    await expect(endgame.locator('.zone-tag-endgame')).toHaveText('END');
    await expect(endgame.locator('.zone-tag-endgame')).toHaveAttribute(
      'title',
      /ends the game/i
    );
    await expect(page.locator('.legend-endgame')).toContainText('Endgame');

    const backgroundImage = (col: number) =>
      page
        .locator(`.market-cell[data-col="${col}"]`)
        .evaluate((el) => getComputedStyle(el).backgroundImage);

    const [endgameBg, closeBg, liquidationBg, neutralBg] = await Promise.all([
      backgroundImage(1),
      backgroundImage(3),
      backgroundImage(4),
      backgroundImage(6),
    ]);
    for (const bg of [endgameBg, closeBg, liquidationBg]) {
      expect(bg).toContain('linear-gradient');
    }
    expect(new Set([endgameBg, closeBg, liquidationBg, neutralBg]).size).toBe(4);
  });

  test('ignore-one-sale cells get a muted tint and a marker with the rule tooltip', async ({
    page,
  }) => {
    await mockWebSocketState(page, zoneTokensMockState);
    await goto(page);

    const ignoreCell = page.locator('.market-cell[data-col="2"]');
    await expect(ignoreCell).toHaveClass(/zone-ignore-one-sale/);
    await expect(ignoreCell).toHaveAttribute('data-zone', 'ignore-one-sale');
    await expect(ignoreCell.locator('.zone-marker-ignore')).toHaveText('–');
    await expect(ignoreCell.locator('.zone-marker-ignore')).toHaveAttribute(
      'title',
      'First share sold here does not move the price'
    );
    await expect(page.locator('.legend-ignore-one-sale')).toContainText('Ignore one sale');

    // Unknown zone tokens stay neutral so future zone types cannot break the table.
    const unknown = page.locator('.market-cell[data-col="5"]');
    await expect(unknown).toHaveClass(/zone-none/);
    await expect(unknown).toHaveAttribute('data-zone', 'none');
    await expect(unknown.locator('.zone-badge, .zone-marker-ignore')).toHaveCount(0);
  });
});

test.describe('Company colors from the payload', () => {
  test('payload color overrides the variant palette (with fallbacks intact)', async ({ page }) => {
    await mockWebSocketState(page, payloadColorMockState);
    await goto(page);

    // PRR: explicit background + text color from the payload.
    const prr = page.locator('.company-card', { hasText: 'PRR' });
    await expect(prr).toHaveCSS('background-color', 'rgb(18, 52, 86)');
    await expect(prr.locator('.company-name')).toHaveCSS('color', 'rgb(255, 238, 221)');

    // NYC: only a background color → dark text is picked for contrast.
    const nyc = page.locator('.company-card', { hasText: 'NYC' });
    await expect(nyc).toHaveCSS('background-color', 'rgb(245, 245, 245)');
    await expect(nyc.locator('.company-name')).toHaveCSS('color', 'rgb(61, 61, 61)');

    // SP: no payload color → the local 18USA palette is still the fallback.
    const sp = page.locator('.company-card', { hasText: 'SP' });
    await expect(sp).toHaveCSS('background-color', 'rgb(90, 138, 92)');

    // Market chips use the same payload-driven colors.
    await expect(
      page.locator('.market-cell[data-col="4"] .company-chip')
    ).toHaveCSS('background-color', 'rgb(18, 52, 86)');
  });
});

test.describe('Tracker mode (no rules profile)', () => {
  test('renders no market panel, rules band or draft panel', async ({ page }) => {
    await mockWebSocketState(page, legacyMockState);
    await goto(page);

    await expect(page.locator('.players-table')).toBeVisible();
    await expect(page.locator('.market-panel')).toHaveCount(0);
    await expect(page.locator('.rules-band')).toHaveCount(0);
    await expect(page.locator('.draft-panel')).toHaveCount(0);
  });

  test('a tracker-mode profile (marketType none, no features) stays quiet', async ({ page }) => {
    await mockWebSocketState(page, {
      ...legacyMockState,
      rulesProfile: {
        variant: '18Mex',
        marketType: 'none',
        floatMode: 'none',
        certRule: 'none',
        presidentRule: 'none',
        features: [],
      },
    });
    await goto(page);

    await expect(page.locator('.players-table')).toBeVisible();
    await expect(page.locator('.rules-band')).toHaveCount(0);
    await expect(page.locator('.market-panel')).toHaveCount(0);
  });

  test('company cards and the player table keep their legacy shape', async ({ page }) => {
    await mockWebSocketState(page, legacyMockState);
    await goto(page);

    // Five legacy columns — no cert column, no rule badge.
    await expect(page.locator('.players-table thead th')).toHaveCount(5);
    await expect(page.locator('.cert-rule-badge')).toHaveCount(0);

    // No par/float/capitalization chips and no meta row.
    await expect(page.locator('.company-meta')).toHaveCount(0);
    await expect(page.locator('.par-chip')).toHaveCount(0);
    await expect(page.locator('.float-chip')).toHaveCount(0);

    // Colors still come from the local 18USA palette (PRR = #A8B88A).
    const prr = page.locator('.company-card', { hasText: 'PRR' });
    await expect(prr).toHaveCSS('background-color', 'rgb(168, 184, 138)');
  });
});
