import { test, expect } from '@playwright/test';
import type { Page } from '@playwright/test';
import type { GameState } from '../../src/lib/types';
import { mockWebSocketState, phaseEMockState, gameOverMockState } from '../fixtures/mock-state';

/** "That's me" on a phone: pick a name once, then see your own things first. */

// PRR (president Alice) operates; the stock-round pointer rests on Bob.
const orState: GameState = {
  ...phaseEMockState,
  orNumber: 1,
  activeCompany: 'PRR',
  nextSRPlayer: 'Bob',
  rulesProfile: {
    variant: '1889 Shikkoku',
    marketType: 'none',
    floatMode: 'full',
    certRule: 'table',
    presidentRule: 'president-20',
    features: [],
  },
  privates: [
    { name: 'Mitsubishi Ferry', faceValue: 30, revenue: 5, owner: 'Alice', soldFor: 30 },
    { name: 'Closed Line', faceValue: 20, revenue: 5, owner: 'Alice', soldFor: 20, closed: true },
  ],
};
const srState: GameState = { ...orState, round: 'SR', activeCompany: '' };

const open = async (page: Page) => {
  await page.goto('/?game=LogTestGame&port=9998');
  await expect(page.locator('.players-card')).toBeVisible();
};
const you = (page: Page) => page.locator('#zone-you');
const pick = (page: Page, name: string) =>
  you(page).getByRole('button', { name, exact: true }).click();

test.describe('Your own view on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test('pick a name, see your own things first, and keep it after a reload', async ({ page }) => {
    await mockWebSocketState(page, orState);
    await open(page);

    await expect(you(page).getByRole('heading', { name: 'Who are you?' })).toBeVisible();
    // The question sits above the dashboard, it does not cover it.
    const box = (await page.locator('.players-card').boundingBox())!;
    expect(box.y).toBeLessThan(844);
    for (const button of await you(page).getByRole('button').all()) {
      expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    }

    await pick(page, 'Alice');
    for (let visit = 0; visit < 2; visit++) {
      const panel = you(page);
      await expect(panel.getByRole('heading', { name: 'You Alice' })).toBeVisible();
      await expect(panel.locator('.money')).toContainText('$600');
      await expect(panel.locator('.money')).toContainText('$800');
      await expect(panel.locator('.money')).toContainText('7 of 16');
      await expect(panel.locator('.holding')).toHaveText(/PRR\s*20%\s*President\s*\$200/);
      await expect(panel.locator('.private')).toHaveText(/Mitsubishi Ferry\s*pays \$5/);
      await expect(panel.locator('.company')).toHaveCount(1);
      await expect(panel.locator('.company')).toContainText(/Interest due\s*\$15/);
      await expect(panel.getByRole('link', { name: 'Open the map' })).toHaveAttribute(
        'href',
        /^\/map\?game=LogTestGame/
      );
      const mine = (await panel.boundingBox())!;
      expect(mine.y).toBeLessThan((await page.locator('.players-card').boundingBox())!.y);
      if (visit === 0) await page.reload();
    }
  });

  test('"Not you?" asks again and "Not now" is remembered', async ({ page }) => {
    await mockWebSocketState(page, orState);
    await open(page);
    await pick(page, 'Alice');
    await you(page).getByRole('button', { name: 'Not you?' }).click();
    await pick(page, 'Bob');
    await expect(you(page).getByRole('heading', { name: 'You Bob' })).toBeVisible();
    await expect(you(page).locator('.over')).toHaveText('Over the limit');
    // Bob also presides over the liquidated B&O, which is gone.
    await expect(you(page).locator('.company')).toHaveCount(1);

    await you(page).getByRole('button', { name: 'Not you?' }).click();
    await you(page).getByRole('button', { name: 'Not now' }).click();
    await expect(you(page)).toHaveCount(0);
    await page.reload();
    const later = page.locator('.phone-bar').getByRole('button', { name: 'Who are you?' });
    await expect(later).toBeVisible();
    await expect(you(page)).toHaveCount(0);
    await later.click();
    await expect(you(page)).toBeInViewport();
  });

  test('a saved name that is no longer in the game counts as not chosen', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('18sh-me:LogTestGame', 'Zoe'));
    await mockWebSocketState(page, orState);
    await open(page);
    await expect(you(page).getByRole('heading', { name: 'Who are you?' })).toBeVisible();
  });

  test('works while the browser blocks storage', async ({ page }) => {
    await page.addInitScript(() => {
      Object.defineProperty(window, 'localStorage', {
        get() {
          throw new Error('blocked');
        },
      });
    });
    await mockWebSocketState(page, orState);
    await open(page);
    await pick(page, 'Alice');
    await expect(you(page).getByRole('heading', { name: 'You Alice' })).toBeVisible();
  });

  test('says when it is your turn, and only then', async ({ page }) => {
    // The operating round first, then a stock round where Bob acts.
    await page.addInitScript(() => {
      if (!localStorage.getItem('18sh-me:LogTestGame')) {
        localStorage.setItem('18sh-me:LogTestGame', 'Alice');
      }
    });
    await mockWebSocketState(page, [orState, srState], 2500);
    await open(page);
    const bar = page.locator('.phone-bar-row');

    await expect(you(page).getByRole('status')).toContainText('PRR is operating');
    await expect(you(page).locator('.company')).toContainText('Operating now');
    await expect(bar).toContainText(/Your turn\s*PRR/);

    await expect(bar).toContainText('SR');
    await expect(bar).not.toContainText('Your turn');
    await expect(you(page).getByRole('status')).toBeEmpty();

    await you(page).getByRole('button', { name: 'Not you?' }).click();
    await pick(page, 'Bob');
    await expect(you(page).getByRole('status')).toContainText('Stock round');
    await expect(bar).toContainText('Your turn');
  });

  test('a finished game shows the final score, also for a bankrupt player', async ({ page }) => {
    await mockWebSocketState(page, gameOverMockState);
    await open(page);
    await pick(page, 'Alice');
    await expect(you(page).locator('.money')).toContainText(/Final score\s*\$4,200/);
    await expect(you(page).getByRole('status')).toBeEmpty();
    await expect(you(page).getByRole('link')).toHaveCount(0); // no map for this variant

    await you(page).getByRole('button', { name: 'Not you?' }).click();
    await pick(page, 'Carol');
    await expect(you(page).getByRole('heading')).toContainText(['Bankrupt', 'Your shares']);
    await expect(you(page)).toContainText('You have no shares.');
  });
});

test('nothing is added on a desktop screen', async ({ page }) => {
  await page.setViewportSize({ width: 1366, height: 768 });
  await page.addInitScript(() => localStorage.setItem('18sh-me:LogTestGame', 'Alice'));
  await mockWebSocketState(page, orState);
  await open(page);
  await expect(you(page)).toHaveCount(0);
  await expect(page.locator('.phone-me')).toHaveCount(0);
  await expect(page.locator('.my-turn')).toHaveCount(0);
});
