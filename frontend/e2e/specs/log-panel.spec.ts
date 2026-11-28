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

  test('renders log entries chronologically (newest at the bottom) with round-boundary separators', async ({ page }) => {
    await mockWebSocketState(page, fullMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.log-panel')).toBeVisible();

    // Oldest entry (seq 2) first, newest (seq 5) last — the rail is
    // chronological with the tail anchored at the bottom.
    const entries = page.locator('.log-entries .log-entry');
    await expect(entries.first()).toContainText('Alice buys 2 PRR');
    await expect(entries.last()).toContainText('Bob shorts 2 PRR');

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
    await expect(page.locator('.log-entries .log-entry')).toHaveCount(220);
    // Newest still last (chronological, tail anchored at the bottom)
    await expect(page.locator('.log-entries .log-entry').last()).toContainText('#220');
  });

  test('appends live updates when a new state arrives', async ({ page }) => {
    await mockWebSocketState(page, [legacyMockState, fullMockState]);
    await page.goto('/?game=LogTestGame&port=9998');

    // First state is legacy: empty log, bare round label
    await expect(page.locator('.log-panel')).toContainText('No events yet.');
    await expect(page.locator('.round-badge')).toHaveText('OR2');

    // Second state brings the log and the 18USA round label
    await expect(page.locator('.round-badge')).toHaveText('OR 3.2');
    await expect(page.locator('.log-entries .log-entry').last()).toContainText('Bob shorts 2 PRR');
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
