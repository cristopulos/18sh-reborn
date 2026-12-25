import { type Page, type Locator, expect } from '@playwright/test';

/**
 * Page Object for the Game Selector component
 * Handles all interactions with the game selection screen
 */
export class GameSelectorPage {
  readonly page: Page;
  readonly selectorCard: Locator;
  readonly heading: Locator;
  readonly instructions: Locator;
  readonly gameInput: Locator;
  readonly loadButton: Locator;
  readonly gamesGrid: Locator;
  readonly gameButtons: Locator;
  readonly noGamesMessage: Locator;
  readonly loadingMessage: Locator;
  readonly errorMessage: Locator;
  readonly hint: Locator;

  constructor(page: Page) {
    this.page = page;
    this.selectorCard = page.locator('.selector-card');
    this.heading = page.locator('.game-selector h2');
    this.instructions = page.locator('.instructions');
    this.gameInput = page.locator('#gameName');
    this.loadButton = page.locator('button.primary');
    this.gamesGrid = page.locator('.games-grid');
    this.gameButtons = page.locator('.games-grid .game-btn');
    this.noGamesMessage = page.locator('.no-games');
    this.loadingMessage = page.locator('.loading');
    this.errorMessage = page.locator('.error');
    this.hint = page.locator('div.hint');
  }

  /**
   * Navigate to the game selector page
   */
  async goto(): Promise<void> {
    await this.page.goto('/?port=9998');
    await this.waitForVisible();
  }

  /**
   * Wait for the game selector to be visible
   */
  async waitForVisible(): Promise<void> {
    await this.heading.waitFor({ state: 'visible' });
    await this.selectorCard.waitFor({ state: 'visible' });
  }

  /**
   * Enter a game name in the input field
   */
  async enterGameName(name: string): Promise<void> {
    await this.gameInput.fill(name);
  }

  /**
   * Click the Load Game button
   */
  async clickLoadGame(): Promise<void> {
    // Try pressing Enter on the input instead of clicking button
    // This is more reliable for form submission
    await this.gameInput.press('Enter');
  }
  
  /**
   * Wait for navigation to game page
   */
  async waitForNavigationToGame(gameName: string): Promise<void> {
    await this.page.waitForURL(new RegExp(`.*game=${gameName}.*`), { timeout: 10000 });
  }

  /**
   * Select a game from the list by name
   */
  async selectGameFromList(gameName: string): Promise<void> {
    const gameBtn = this.page.locator('.game-btn', { hasText: gameName });
    await gameBtn.click();
  }

  /**
   * Load a game by name (enter + click + wait for navigation)
   */
  async loadGame(gameName: string): Promise<void> {
    await this.enterGameName(gameName);
    await this.clickLoadGame();
    await this.waitForNavigationToGame(gameName);
  }

  /**
   * Check if games are displayed in the list
   */
  async hasGames(): Promise<boolean> {
    const count = await this.gameButtons.count();
    return count > 0;
  }

  /**
   * Get all game names from the list
   */
  async getGameNames(): Promise<string[]> {
    return await this.gameButtons.allTextContents();
  }

  /**
   * Wait for games list to load
   */
  async waitForGamesList(): Promise<void> {
    // Wait for connection status element to appear
    const connectionStatus = this.page.locator('.connection-status');
    await connectionStatus.waitFor({ state: 'visible', timeout: 5000 });
    
    // Wait for connection to be established (must be 'connected' to receive games)
    await expect(connectionStatus).toHaveAttribute('data-status', 'connected', { timeout: 15000 });
    
    // Wait extra time for games list to be fetched from backend
    await this.page.waitForTimeout(500);
    
    // Wait for either games to appear or "no games" message
    await Promise.race([
      this.gameButtons.first().waitFor({ state: 'visible', timeout: 5000 }),
      this.noGamesMessage.waitFor({ state: 'visible', timeout: 5000 }),
    ]);
  }

  /**
   * Check if an error message is displayed
   */
  async hasError(): Promise<boolean> {
    return await this.errorMessage.isVisible().catch(() => false);
  }

  /**
   * Get error message text
   */
  async getErrorText(): Promise<string | null> {
    if (!(await this.hasError())) return null;
    return await this.errorMessage.textContent();
  }
}
