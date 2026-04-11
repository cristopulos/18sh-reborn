import { test as base } from '@playwright/test';
import { GameSelectorPage } from '../pages/GameSelectorPage';
import { GameDisplayPage } from '../pages/GameDisplayPage';
import {
  createTestGame,
  deleteTestGame,
  cleanupTestGames,
  sampleGames,
  type TestGameState,
} from './games';

/**
 * Extended test fixture with page objects and test utilities
 */
export const test = base.extend<{
  gameSelector: GameSelectorPage;
  gameDisplay: GameDisplayPage;
  createGame: (gameName: string, typeOrState?: 'minimal' | 'fullGame' | 'empty' | TestGameState) => Promise<void>;
  cleanupGames: () => Promise<void>;
}>({
  // Page object fixtures
  gameSelector: async ({ page }, use) => {
    await use(new GameSelectorPage(page));
  },
  
  gameDisplay: async ({ page }, use) => {
    await use(new GameDisplayPage(page));
  },
  
  // Utility fixtures
  createGame: async ({}, use) => {
    const createGame = async (
      gameName: string,
      typeOrState: 'minimal' | 'fullGame' | 'empty' | TestGameState = 'minimal'
    ) => {
      let gameState: TestGameState;
      
      if (typeof typeOrState === 'string') {
        // It's a predefined type
        gameState = sampleGames[typeOrState](gameName);
      } else {
        // It's a custom game state object
        gameState = { ...typeOrState, gameName };
      }
      
      createTestGame(gameName, gameState);
    };
    
    await use(createGame);
    
    // Note: We don't cleanup here - the beforeEach hook handles cleanup
    // This ensures games persist throughout the test for the backend to access
  },
  
  cleanupGames: async ({}, use) => {
    await use(async () => {
      cleanupTestGames();
    });
  },
});

export { expect } from '@playwright/test';
