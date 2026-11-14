import { test, expect } from '@playwright/test';
import {
  phaseEMockState,
  gameOverMockState,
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

    // PRR: loans + explicit interestDue from the backend.
    const prrLoans = page.locator('.company-card', { hasText: 'PRR' }).locator('.company-loans');
    await expect(prrLoans).toBeVisible();
    await expect(prrLoans).toContainText('Loans:');
    await expect(prrLoans.locator('.loan-count')).toHaveText('3');
    await expect(prrLoans).toContainText('Interest due $15');

    // SP: no interestDue → derived from state.interestRate (2 × $5).
    const spLoans = page.locator('.company-card', { hasText: 'SP' }).locator('.company-loans');
    await expect(spLoans).toContainText('Interest due $10');

    // NYC has no loans → no loans row.
    await expect(
      page.locator('.company-card', { hasText: 'NYC' }).locator('.company-loans')
    ).toHaveCount(0);
  });

  test('RED companies get the red border/label, LIQUIDATED are muted', async ({ page }) => {
    await mockWebSocketState(page, phaseEMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    const nyc = page.locator('.company-card', { hasText: 'NYC' });
    await expect(nyc).toHaveClass(/is-red/);
    await expect(nyc.locator('.status-tag.status-red')).toContainText('RED');
    // 2px solid #c0392b → rgb(192, 57, 43)
    await expect(nyc).toHaveCSS('border-top-color', 'rgb(192, 57, 43)');

    const bo = page.locator('.company-card', { hasText: 'B&O' });
    await expect(bo).toHaveClass(/is-liquidated/);
    await expect(bo.locator('.status-tag.status-liquidated')).toHaveText('LIQUIDATED');
    // Muted: grayscaled and translucent.
    await expect(bo).toHaveCSS('filter', /grayscale/);
    const opacity = await bo.evaluate((el) => parseFloat(getComputedStyle(el).opacity));
    expect(opacity).toBeLessThan(1);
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
  test('shows cert counts as held/limit and flags over-limit players', async ({ page }) => {
    await mockWebSocketState(page, phaseEMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.players-table thead .col-certs')).toHaveText('Certs');

    const alice = page.locator('.players-table .player-row', { hasText: 'Alice' });
    await expect(alice.locator('.certs-value')).toHaveText('7/16');
    await expect(alice.locator('.certs-value')).not.toHaveClass(/is-over-limit/);

    const bob = page.locator('.players-table .player-row', { hasText: 'Bob' });
    await expect(bob.locator('.certs-value')).toHaveText('17/16');
    await expect(bob.locator('.certs-value')).toHaveClass(/is-over-limit/);
    // Warning color, not the default grey.
    await expect(bob.locator('.certs-value')).toHaveCSS('color', 'rgb(231, 76, 60)');
  });

  test('hides the cert column entirely when certLimit is absent (legacy payload)', async ({
    page,
  }) => {
    await mockWebSocketState(page, legacyMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.players-table')).toBeVisible();
    await expect(page.locator('.col-certs')).toHaveCount(0);
    // Five legacy columns only.
    await expect(page.locator('.players-table thead th')).toHaveCount(5);
  });

  test('hides the cert column when certLimit is 0', async ({ page }) => {
    await mockWebSocketState(page, { ...phaseEMockState, certLimit: 0 });
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.players-table')).toBeVisible();
    await expect(page.locator('.col-certs')).toHaveCount(0);
  });
});

test.describe('Bank row: loans & interest rate', () => {
  test('shows loans taken against the 70-loan pool and the interest rate', async ({ page }) => {
    await mockWebSocketState(page, phaseEMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    const bankStats = page.locator('.bank-stats');
    await expect(bankStats).toContainText('Bank: $12,000');
    await expect(bankStats.locator('.loans-stat')).toHaveText('Loans taken: 5/70');
    await expect(bankStats.locator('.interest-stat')).toHaveText('Interest rate: $5');
  });

  test('uses a 76-loan pool at 5+ players', async ({ page }) => {
    await mockWebSocketState(page, { ...phaseEMockState, playerCount: 5 });
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.bank-stats .loans-stat')).toHaveText('Loans taken: 5/76');
  });

  test('legacy payload shows the bank row unchanged', async ({ page }) => {
    await mockWebSocketState(page, legacyMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.bank-info')).toHaveText('Bank: $12,000');
    await expect(page.locator('.bank-stat')).toHaveCount(0);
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
  test('renders the final-scores table sorted desc with a winner crown', async ({ page }) => {
    await mockWebSocketState(page, gameOverMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    const band = page.locator('.game-over-band');
    await expect(band).toBeVisible();
    await expect(band).toContainText('Final scores');

    const rows = band.locator('.final-row');
    await expect(rows).toHaveCount(3);

    // Sorted highest net worth first.
    await expect(rows.nth(0).locator('.final-name')).toHaveText('Bob');
    await expect(rows.nth(1).locator('.final-name')).toHaveText('Alice');
    await expect(rows.nth(2).locator('.final-name')).toHaveText('Carol');

    // Winner row: crown + gold highlight, and only one of them.
    await expect(rows.nth(0)).toHaveClass(/is-winner/);
    await expect(rows.nth(0).locator('.winner-crown')).toBeVisible();
    await expect(band.locator('.final-row.is-winner')).toHaveCount(1);
    await expect(rows.nth(0).locator('.net-worth')).toHaveText('$5,100');

    // Cash + shares net worth columns from the payload.
    await expect(rows.nth(0).locator('td').nth(2)).toHaveText('$450');
    await expect(rows.nth(1)).toContainText('$4,200');
  });

  test('hides the round badge and marks the game final', async ({ page }) => {
    await mockWebSocketState(page, gameOverMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.game-over-band')).toBeVisible();
    await expect(page.locator('.round-badge')).toHaveCount(0);
    await expect(page.locator('.final-badge')).toHaveText('Final');
  });

  test('does not render the band or hide the round badge during a live game', async ({ page }) => {
    await mockWebSocketState(page, phaseEMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.round-badge')).toBeVisible();
    await expect(page.locator('.game-over-band')).toHaveCount(0);
  });
});

test.describe('Bankrupt players', () => {
  test('gray out and strike through the row, with a Bankrupt tag', async ({ page }) => {
    await mockWebSocketState(page, gameOverMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    const carol = page.locator('.players-table .player-row', { hasText: 'Carol' });
    await expect(carol).toHaveClass(/is-bankrupt/);
    await expect(carol.locator('.bankrupt-tag')).toHaveText('Bankrupt');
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

  test('legacy payload without bankrupt field renders normal rows', async ({ page }) => {
    await mockWebSocketState(page, legacyMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.players-table .player-row')).toHaveCount(2);
    await expect(page.locator('.player-row.is-bankrupt')).toHaveCount(0);
    await expect(page.locator('.bankrupt-tag')).toHaveCount(0);
  });
});
