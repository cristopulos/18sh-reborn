import type { Page, Locator } from '@playwright/test';

/**
 * Page Object for the Game Display page (single-screen dashboard view)
 * Handles interactions with the game state display
 */
export class GameDisplayPage {
  readonly page: Page;
  readonly dashboard: Locator;
  readonly header: Locator;
  readonly gameName: Locator;
  readonly round: Locator;
  readonly connectionStatus: Locator;
  readonly errorBanner: Locator;
  readonly playersSection: Locator;
  readonly companiesSection: Locator;
  readonly holdingsSection: Locator;
  readonly refreshButton: Locator;
  readonly settingsButton: Locator;
  readonly loadingOverlay: Locator;

  constructor(page: Page) {
    this.page = page;
    this.dashboard = page.locator('.game-dashboard');
    this.header = page.locator('.dashboard-header');
    this.gameName = page.locator('.dashboard-header h1');
    this.round = page.locator('.round-badge');
    this.connectionStatus = page.locator('.connection-status');
    this.errorBanner = page.locator('.error-banner');
    this.playersSection = page.locator('.players-section');
    this.companiesSection = page.locator('.companies-section');
    this.holdingsSection = page.locator('.holdings-section');
    this.refreshButton = page.locator('button[title="Refresh connection"]');
    this.settingsButton = page.locator('button[title="Settings"]');
    this.loadingOverlay = page.locator('.loading-overlay');
  }

  /**
   * Navigate directly to a game by URL
   */
  async gotoGame(gameName: string, port: number = 9998): Promise<void> {
    await this.page.goto(`/?game=${encodeURIComponent(gameName)}&port=${port}`);
    await this.waitForDashboard();
  }

  /**
   * Wait for the dashboard to be visible (game view loaded)
   */
  async waitForDashboard(): Promise<void> {
    await this.dashboard.waitFor({ state: 'visible', timeout: 10000 });
  }

  /**
   * Wait for connection to be established
   */
  async waitForConnected(): Promise<void> {
    await this.page.waitForFunction(() => {
      const status = document.querySelector('.connection-status');
      return status && status.textContent?.includes('Connected');
    }, { timeout: 10000 });
  }

  /**
   * Get displayed game name
   */
  async getGameName(): Promise<string | null> {
    return await this.gameName.textContent();
  }

  /**
   * Get current round text
   */
  async getRound(): Promise<string | null> {
    return await this.round.textContent();
  }

  /**
   * Click refresh connection button
   */
  async clickRefresh(): Promise<void> {
    await this.refreshButton.click();
  }

  /**
   * Click settings button
   */
  async clickSettings(): Promise<void> {
    await this.settingsButton.click();
  }

  /**
   * Check if settings panel is open
   */
  async isSettingsOpen(): Promise<boolean> {
    const settingsPanel = this.page.locator('.settings-panel');
    return await settingsPanel.isVisible().catch(() => false);
  }

  /**
   * Check if error banner is displayed
   */
  async hasError(): Promise<boolean> {
    return await this.errorBanner.isVisible().catch(() => false);
  }

  /**
   * Get error banner text
   */
  async getErrorText(): Promise<string | null> {
    if (!(await this.hasError())) return null;
    return await this.errorBanner.textContent();
  }

  /**
   * Wait for dashboard content to be ready
   */
  async waitForContent(): Promise<void> {
    // Wait for loading to disappear or sections to appear
    await Promise.race([
      this.playersSection.waitFor({ state: 'visible', timeout: 10000 }),
      this.loadingOverlay.waitFor({ state: 'hidden', timeout: 10000 }).catch(() => {})
    ]);
  }

  /**
   * Check if players section contains specific text
   */
  async playersSectionContains(text: string): Promise<boolean> {
    const contentText = await this.playersSection.textContent();
    return contentText?.includes(text) ?? false;
  }

  /**
   * Check if companies section contains specific text
   */
  async companiesSectionContains(text: string): Promise<boolean> {
    const contentText = await this.companiesSection.textContent();
    return contentText?.includes(text) ?? false;
  }

  /**
   * Check if holdings section contains specific text
   */
  async holdingsSectionContains(text: string): Promise<boolean> {
    const contentText = await this.holdingsSection.textContent();
    return contentText?.includes(text) ?? false;
  }
}
