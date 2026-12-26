import { test, expect } from '@playwright/test';
import {
  phaseEMockState,
  gameOverMockState,
  bankruptMockState,
  maMockState,
  legacyMockState,
  mockWebSocketState,
} from '../fixtures/mock-state';

/**
 * Phase E display: presidency/security badges, certificates, loans + RED/LIQUIDATED
 * company status, the M&A round label, and the game-over final-scores band.
 *
 * The WebSocket state payload is mocked (no backend needed), so these tests pin the
 * frontend contract while the Go lane ships the same fields. Every field is optional:
 * legacy payloads must keep rendering exactly as before.
 */

test.describe('Company president & security', () => {
  test('shows the president badge with the player color dot', async ({ page }) => {
    await mockWebSocketState(page, phaseEMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    const prr = page.locator('.company-card', { hasText: 'PRR' });
    await expect(prr).toBeVisible();

    const president = prr.locator('.president-chip');
    await expect(president).toBeVisible();
    await expect(president.locator('.president-name')).toHaveText('Alice');
    // Alice's palette color in the fixture.
    await expect(president.locator('.president-dot')).toHaveCSS(
      'background-color',
      'rgb(155, 89, 182)'
    );
  });

  test('shows secured ✓ vs unsecured ⚠ indicators', async ({ page }) => {
    await mockWebSocketState(page, phaseEMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    const prr = page.locator('.company-card', { hasText: 'PRR' });
    await expect(prr.locator('.secure-chip.is-secure')).toContainText('Secured');
    await expect(prr.locator('.secure-chip.is-secure')).not.toContainText('Unsecured');
    await expect(prr.locator('.chip-icon')).toHaveText('✓');

    const nyc = page.locator('.company-card', { hasText: 'NYC' });
    await expect(nyc.locator('.secure-chip.is-unsecured')).toContainText('Unsecured');
    await expect(nyc.locator('.chip-icon')).toHaveText('⚠');
  });

  test('legacy payload without president/secure renders no meta chips', async ({ page }) => {
    await mockWebSocketState(page, legacyMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.company-card').first()).toBeVisible();
    await expect(page.locator('.company-meta')).toHaveCount(0);
    await expect(page.locator('.president-chip')).toHaveCount(0);
    await expect(page.locator('.secure-chip')).toHaveCount(0);
  });
});

test.describe('Company loans & status', () => {
  test('renders a loans row with interest due when loans > 0', async ({ page }) => {
    await mockWebSocketState(page, phaseEMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    // PRR: loans + explicit interestDue from the backend (debt-row format).
    const prrLoans = page.locator('.company-card', { hasText: 'PRR' }).locator('.company-loans');
    await expect(prrLoans).toBeVisible();
    await expect(prrLoans.locator('.loan-count')).toHaveText('3');
    await expect(prrLoans.locator('.loans-amount')).toContainText('$15');
    await expect(prrLoans.locator('.loans-amount')).toContainText('due');

    // SP: no interestDue → derived from state.interestRate (2 × $5).
    const spLoans = page.locator('.company-card', { hasText: 'SP' }).locator('.company-loans');
    await expect(spLoans.locator('.loans-amount')).toContainText('$10');

    // NYC has no loans → no loans row.
    await expect(
      page.locator('.company-card', { hasText: 'NYC' }).locator('.company-loans')
    ).toHaveCount(0);
  });

  test('RED companies get the red border/label, LIQUIDATED are hidden', async ({ page }) => {
    await mockWebSocketState(page, phaseEMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    const nyc = page.locator('.company-card', { hasText: 'NYC' });
    await expect(nyc).toHaveClass(/is-red/);
    await expect(nyc.locator('.status-tag.status-red')).toContainText('RED');
    // 2px solid #c0392b → rgb(192, 57, 43)
    await expect(nyc).toHaveCSS('border-top-color', 'rgb(192, 57, 43)');

    // LIQUIDATED shells are hidden from the grid entirely (display contract
    // since the engine hides closed companies): no card, no status tag.
    const boCard = page.locator('.company-card', { hasText: 'B&O' });
    await expect(boCard).toHaveCount(0);
  });

  test('legacy payload without loans/status renders no loans row or tags', async ({ page }) => {
    await mockWebSocketState(page, legacyMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.company-card').first()).toBeVisible();
    await expect(page.locator('.company-loans')).toHaveCount(0);
    await expect(page.locator('.status-tag')).toHaveCount(0);
    await expect(page.locator('.company-card.is-red')).toHaveCount(0);
    await expect(page.locator('.company-card.is-liquidated')).toHaveCount(0);
  });
});

test.describe('Certificate limits', () => {
  test('shows cert counts as a held/limit badge and flags over-limit players', async ({
    page,
  }) => {
    await mockWebSocketState(page, phaseEMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    // Certificates are a compact badge beside the name, not a table column.
    const alice = page.locator('.players-table .player-row', { hasText: 'Alice' });
    await expect(alice.locator('.cert-badge')).toHaveText('7/16');
    await expect(alice.locator('.cert-badge')).not.toHaveClass(/is-over/);

    const bob = page.locator('.players-table .player-row', { hasText: 'Bob' });
    await expect(bob.locator('.cert-badge')).toHaveText('17/16');
    await expect(bob.locator('.cert-badge')).toHaveClass(/is-over/);
  });

  test('hides the cert badge entirely when certLimit is absent (legacy payload)', async ({
    page,
  }) => {
    await mockWebSocketState(page, legacyMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.players-table')).toBeVisible();
    await expect(page.locator('.cert-badge')).toHaveCount(0);
    // Legacy table keeps its three columns: player, cash, net worth.
    await expect(page.locator('.players-table thead th')).toHaveCount(3);
  });

  test('hides the cert badge when certLimit is 0', async ({ page }) => {
    await mockWebSocketState(page, { ...phaseEMockState, certLimit: 0 });
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.players-table')).toBeVisible();
    await expect(page.locator('.cert-badge')).toHaveCount(0);
  });
});

test.describe('Bank total & loan meter', () => {
  test('shows the bank total in the header and the live interest rate', async ({ page }) => {
    await mockWebSocketState(page, phaseEMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    // The header carries the bank total (bankSize minus money held by players
    // and companies: 12000 − 600 − 450 − 200 − 80) and the per-loan rate; the
    // loan pool ladder lives in the players column (pool totals are
    // deliberately not rendered — the bracket tiles show remaining counts).
    await expect(page.locator('.hstat-bank')).toContainText('Bank $10,670');
    await expect(page.locator('.loan-meter-rate')).toHaveText('$5/loan');

    const panel = page.locator('.loan-panel');
    await expect(panel).toBeVisible();
    await expect(panel.locator('.loan-rate-value')).toHaveText('$5');
    // 4 players: 14 brackets (5..70, step 5).
    await expect(panel.locator('.loan-bracket')).toHaveCount(14);
    // 5 loans taken: bracket 1 exhausted, bracket 2 is the active one.
    await expect(panel.locator('.loan-bracket.is-exhausted')).toHaveCount(1);
    await expect(panel.locator('.loan-bracket.is-active')).toHaveCount(1);
  });

  test('uses the 4-then-6 bracket ladder at 5+ players (pool stays 70)', async ({ page }) => {
    await mockWebSocketState(page, {
      ...phaseEMockState,
      playerCount: 5,
      loanState: {
        poolSize: 70,
        rate: 10,
        nextRate: 15,
        loansToNextRate: 5,
        brackets: [4, 10, 16, 22, 28, 34, 40, 46, 52, 58, 64, 70],
      },
    });
    await page.goto('/?game=LogTestGame&port=9998');

    // Engine audit: the pool is 70 loans at every player count — the
    // EXTENDED_* constants suggesting 76 are defined but unused in the engine.
    await expect(page.locator('.loan-meter-rate')).toHaveText('$10/loan');
    await expect(page.locator('.loan-bracket')).toHaveCount(12);
    // 5 loans taken: the 4-loan first bracket is drained, bracket 2 is active.
    await expect(page.locator('.loan-bracket.is-exhausted')).toHaveCount(1);
    await expect(page.locator('.loan-bracket.is-active')).toHaveCount(1);
  });

  test('legacy payload shows the bank total but no loan meter', async ({ page }) => {
    await mockWebSocketState(page, legacyMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    // Legacy: bankSize minus player/company cash (12000 − 600 − 450 − 200).
    await expect(page.locator('.hstat-bank')).toContainText('Bank $10,750');
    await expect(page.locator('.loan-meter')).toHaveCount(0);
    await expect(page.locator('.loan-panel')).toHaveCount(0);
  });
});

test.describe('M&A round', () => {
  test('renders MA as M&A in the round badge and log separators', async ({ page }) => {
    await mockWebSocketState(page, maMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.round-badge')).toHaveText('M&A 4');

    const separators = page.locator('.log-entries .log-separator');
    await expect(separators).toHaveCount(2);
    // Newest-first: M&A 4 above the earlier OR boundary.
    await expect(separators.first()).toContainText('M&A 4');
    await expect(separators.first()).toHaveText('— M&A 4 —');
    await expect(separators.nth(1)).toContainText('OR 3.1');
  });
});

test.describe('Game over', () => {
  test('renders the final-scores list sorted desc with a winner crown', async ({ page }) => {
    await mockWebSocketState(page, gameOverMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    // The players zone switches to a final-scores list.
    const list = page.locator('.final-list');
    await expect(list).toBeVisible();

    const rows = list.locator('.final-row');
    await expect(rows).toHaveCount(3);

    // Sorted highest net worth first.
    await expect(rows.nth(0).locator('.final-name')).toContainText('Bob');
    await expect(rows.nth(1).locator('.final-name')).toContainText('Alice');
    await expect(rows.nth(2).locator('.final-name')).toContainText('Carol');

    // Winner row: crown + winner class, and only one of them.
    await expect(rows.nth(0)).toHaveClass(/is-winner/);
    await expect(rows.nth(0).locator('.final-rank')).toHaveText('👑');
    await expect(list.locator('.final-row.is-winner')).toHaveCount(1);
    await expect(rows.nth(0).locator('.final-net')).toHaveText('$5,100');
    await expect(rows.nth(1).locator('.final-net')).toHaveText('$4,200');
  });

  test('hides the round badge, marks the game final and renames the players zone', async ({
    page,
  }) => {
    await mockWebSocketState(page, gameOverMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.final-list')).toBeVisible();
    await expect(page.locator('.round-badge')).toHaveCount(0);
    await expect(page.locator('.final-badge')).toHaveText('Final');
    await expect(page.locator('.players-card .zone-head h2')).toHaveText('Final scores');
  });

  test('does not render the final list or hide the round badge during a live game', async ({
    page,
  }) => {
    await mockWebSocketState(page, phaseEMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.round-badge')).toBeVisible();
    await expect(page.locator('.final-list')).toHaveCount(0);
  });

  test('no company is marked ACTIVE once the game is over', async ({ page }) => {
    await mockWebSocketState(page, gameOverMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    // The payload still carries activeCompany from the final OR; the cards
    // must not light it (or any stale DONE flag) after the game has ended.
    await expect(page.locator('.company-card.is-active')).toHaveCount(0);
    await expect(page.locator('.active-tag')).toHaveCount(0);
    await expect(page.locator('.done-tag')).toHaveCount(0);
  });
});

test.describe('Companies header count', () => {
  test('the header counts the cards the grid renders (liquidated excluded)', async ({
    page,
  }) => {
    await mockWebSocketState(page, phaseEMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    // phaseE: PRR, NYC and SP render; B&O is liquidated and filtered out by
    // the grid, so the header must not claim it.
    const chipText = await page.locator('.companies-card .zone-chip').textContent();
    expect(parseInt(chipText ?? '', 10)).toBe(3);
    await expect(page.locator('.company-card')).toHaveCount(3);
  });
});

test.describe('Bankrupt players', () => {
  test('gray out and strike through the row, with an out tag', async ({ page }) => {
    await mockWebSocketState(page, bankruptMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    const carol = page.locator('.players-table .player-row', { hasText: 'Carol' });
    await expect(carol).toHaveClass(/is-bankrupt/);
    await expect(carol.locator('.bankrupt-tag')).toHaveText('out');
    await expect(carol.locator('.player-name-text')).toHaveCSS(
      'text-decoration-line',
      'line-through'
    );
    const opacity = await carol.evaluate((el) => parseFloat(getComputedStyle(el).opacity));
    expect(opacity).toBeLessThan(1);

    // Healthy players are untouched.
    const alice = page.locator('.players-table .player-row', { hasText: 'Alice' });
    await expect(alice).not.toHaveClass(/is-bankrupt/);
  });

  test('the final-scores list keeps bankrupt players marked', async ({ page }) => {
    await mockWebSocketState(page, gameOverMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    const carol = page.locator('.final-row', { hasText: 'Carol' });
    await expect(carol.locator('.bankrupt-tag')).toHaveText('bankrupt');
  });

  test('legacy payload without bankrupt field renders normal rows', async ({ page }) => {
    await mockWebSocketState(page, legacyMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.players-table .player-row')).toHaveCount(2);
    await expect(page.locator('.player-row.is-bankrupt')).toHaveCount(0);
    await expect(page.locator('.bankrupt-tag')).toHaveCount(0);
  });
});
