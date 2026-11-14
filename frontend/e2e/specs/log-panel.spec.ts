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

    await expect(page.locator('.log-section')).toBeVisible();
    await expect(page.locator('.round-badge')).toHaveText('OR 3.2');
  });

  test('renders log entries newest-first with round-boundary separators', async ({ page }) => {
    await mockWebSocketState(page, fullMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.log-section')).toBeVisible();

    // Newest entry (seq 5) first, oldest (seq 2, after the first separator) last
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

  test('caps the rendered list at 200 entries for performance', async ({ page }) => {
    await mockWebSocketState(page, stateWithManyLogEntries(220));
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.log-section')).toBeVisible();
    await expect(page.locator('.log-entries .log-entry')).toHaveCount(200);
    // Newest still first
    await expect(page.locator('.log-entries .log-entry').first()).toContainText('#220');
  });

  test('appends live updates when a new state arrives', async ({ page }) => {
    await mockWebSocketState(page, [legacyMockState, fullMockState]);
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

    await expect(page.locator('.log-section')).toBeVisible();
    await expect(page.locator('.log-panel')).toContainText('No events yet.');
    await expect(page.locator('.round-badge')).toHaveText('OR2');
  });
});

test.describe('Short exposure', () => {
  test('shows a short badge row and nets shorts into the total', async ({ page }) => {
    await mockWebSocketState(page, fullMockState);
    await page.goto('/?game=LogTestGame&port=9998');

    await expect(page.locator('.players-table')).toBeVisible();

    // Bob: cash 450 + 1 NYC @90 − 2 PRR @100 = 340
    const bobRow = page.locator('.players-table .player-row', { hasText: 'Bob' });
    await expect(bobRow.locator('.total-value')).toHaveText('$340');

    // Short sub-row lists the position
    const shortRow = page.locator('.short-row');
    await expect(shortRow).toHaveCount(1);
    await expect(shortRow.locator('.short-badge')).toHaveText('short');
    await expect(shortRow.locator('.short-pos')).toHaveText('PRR ×2');
    await expect(shortRow).toContainText('PRR ×2');

    // Alice has no short row
    const aliceRow = page.locator('.players-table .player-row', { hasText: 'Alice' });
    await expect(aliceRow.locator('.total-value')).toHaveText('$800');
    // Exactly one short row exists (Bob's)
    await expect(page.locator('.short-row')).toHaveCount(1);
  });
});
