import { test, expect } from '@playwright/test';
import {
  fullMockState,
  legacyMockState,
  stateWithManyLogEntries,
  mockWebSocketState,
} from '../fixtures/mock-state';

/**
 * LogPanel, round label and short-exposure rendering.
 *
 * These tests mock the WebSocket state payload directly (no backend needed),
 * so they keep passing while the backend lane is still shipping the
 * `log` / `orNumber` / `shorts` fields.
 */

test.describe('LogPanel', () => {
  test('renders round label as OR 3.2 when orNumber is present', async ({ page }) => {
    await mockWebSocketState(page, fullMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.log-panel')).toBeVisible();
    await expect(page.locator('.round-badge')).toHaveText('OR 3.2');
  });

  test('renders log entries newest-first with round-boundary separators', async ({ page }) => {
    await mockWebSocketState(page, fullMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.log-panel')).toBeVisible();

    // Newest entry (seq 5) first at the top, oldest (seq 2) last — the rail
    // reads newest to oldest downward.
    const entries = page.locator('.log-entries .log-entry');
    await expect(entries.first()).toContainText('Bob shorts 2 PRR');
    await expect(entries.last()).toContainText('Alice buys 2 PRR');

    // Round transitions render as separators, not rows
    const separators = page.locator('.log-entries .log-separator');
    await expect(separators).toHaveCount(2);
    await expect(separators.filter({ hasText: 'SR 2' })).toBeVisible();
    await expect(separators.filter({ hasText: 'OR 3.1' })).toBeVisible();
  });

  test('clicking a log entry flashes the matching player card', async ({ page }) => {
    await mockWebSocketState(page, fullMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    const aliceEntry = page.locator('.log-entry', { hasText: 'Alice buys 2 PRR @ $100' }).first();
    await aliceEntry.click();

    const aliceRow = page.locator('.players-table .player-row', { hasText: 'Alice' });
    await expect(aliceRow).toHaveClass(/card-flash/);
  });

  test('clicking a company log entry flashes the matching company card', async ({ page }) => {
    await mockWebSocketState(page, fullMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    const nycEntry = page.locator('.log-entry', { hasText: 'NYC runs for $40' }).first();
    await nycEntry.click();

    const nycCard = page.locator('.company-card', { hasText: 'NYC' });
    await expect(nycCard).toHaveClass(/card-flash/);
  });

  test('keeps the full history — no rendered-list cap', async ({ page }) => {
    await mockWebSocketState(page, stateWithManyLogEntries(220));
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.log-panel')).toBeVisible();
    await expect(page.locator('.log-entries')).toContainText('(#1)');
    // Newest still first (top-anchored rail)
    await expect(page.locator('.log-entries .log-entry').first()).toContainText('#220');
  });

  test('groups a company turn into one row and drops the noise', async ({ page }) => {
    const base = { time: '10:00', round: 'OR', roundNumber: 1, orNumber: 1, actor: 'NYC' };
    const log = [
      { ...base, seq: 1, command: 'pay_revenue', summary: 'NYC generates $1560 revenue (half dividend)',
        effects: ['NYC keeps $780', 'Alice +$468', 'NYC price $59 → $74'] },
      { ...base, seq: 2, command: 'interest', summary: 'NYC pays $240 interest', effects: [] },
      { ...base, seq: 3, command: 'repay', summary: 'NYC repays 1 loan (-$100)',
        effects: ['NYC price $74 → $82', 'loan pool: 50 left'] },
      { ...base, seq: 4, command: 'company_done', summary: 'NYC done for OR 1.1', effects: [] },
      { ...base, seq: 5, command: 'adjust_cash', summary: 'NYC cash ¥10 → ¥-5', effects: [] },
      { ...base, seq: 6, actor: '', command: 'end_game', summary: 'Game over (end_game) — winner Alice with $9178', effects: [] },
    ];
    await mockWebSocketState(page, { ...fullMockState, currency: '¥', log });
    await page.goto('/?game=testgame&host=localhost&port=9998');

    const rows = page.locator('.log-entry');
    await expect(rows).toHaveCount(3);
    await expect(rows.nth(0)).toHaveText('Game over: Alice wins with ¥9,178');
    await expect(rows.nth(1)).toContainText('cash ¥10 → -¥5');
    const turn = rows.nth(2);
    await expect(turn.locator('.entry-price')).toHaveText('¥59 → ¥82');
    await expect(turn.locator('.entry-summary')).toHaveText([
      '¥1,560 revenue, half dividend', 'pays ¥240 interest, repays 1 loan',
    ]);
    await expect(turn.locator('.entry-effects')).toHaveText('keeps ¥780 · Alice +¥468');
    await expect(turn).toHaveAttribute('title', /loan pool: 50 left/);
  });

  test('rewrites 1862 trainless hints without typing instructions', async ({ page }) => {
    const entry = (seq: number, roundNumber: number, summary: string) => ({
      seq, time: `10:0${seq}`, round: 'OR', roundNumber,
      actor: 'ECR', command: 'note', summary, effects: [],
    });
    const log = [
      entry(1, 1, 'ECR has no train yet: its shares count at half price until it earns revenue or you type `ECR trainless`'),
      entry(2, 2, 'ECR is marked as having no train — it clears when the company earns revenue above 0, or type `ECR trainless` if it has one now'),
      entry(3, 3, 'ECR is running trains again — its shares count at full price'),
    ];
    await mockWebSocketState(page, { ...fullMockState, gameVariant: '1862', currency: '£', log });
    await page.goto('/?game=LogTestGame&port=9998');

    const rows = page.locator('.log-entry');
    await expect(rows.nth(0)).toContainText('has trains, shares count in full');
    await expect(rows.nth(0)).not.toContainText('again');
    await expect(rows.nth(1)).toContainText('has no trains');
    await expect(rows.nth(1)).not.toContainText('type');
    await expect(rows.nth(2)).toContainText('has no trains, shares count half');
    await expect(rows.nth(2)).not.toContainText('type');
  });

  test('appends live updates when a new state arrives', async ({ page }) => {
    await mockWebSocketState(page, [legacyMockState, fullMockState], 2500);
    await page.goto('/?game=LogTestGame&port=9998');

    // First state is legacy: empty log, bare round label
    await expect(page.locator('.log-panel')).toContainText('No events yet.');
    await expect(page.locator('.round-badge')).toHaveText('OR2');

    // Second state brings the log and the 18USA round label
    await expect(page.locator('.round-badge')).toHaveText('OR 3.2');
    await expect(page.locator('.log-entries .log-entry').first()).toContainText('Bob shorts 2 PRR');
  });

  test('legacy payload without log renders an empty panel', async ({ page }) => {
    await mockWebSocketState(page, legacyMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.log-panel')).toBeVisible();
    await expect(page.locator('.log-panel')).toContainText('No events yet.');
    await expect(page.locator('.round-badge')).toHaveText('OR2');
  });
});

test.describe('Short exposure', () => {
  test('renders short positions as chips in the holdings column', async ({ page }) => {
    await mockWebSocketState(page, fullMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.players-table')).toBeVisible();

    // The redesigned players table shows shorts as chips in the last column
    // (no second line per position).
    const bobRow = page.locator('.players-table .player-row', { hasText: 'Bob' });
    await expect(bobRow.locator('.short-chip')).toHaveText(/PRR/);
    await expect(bobRow.locator('.short-chip')).toContainText('×2');

    // Alice has no short chips.
    const aliceRow = page.locator('.players-table .player-row', { hasText: 'Alice' });
    await expect(aliceRow.locator('.short-chip')).toHaveCount(0);
  });
});
