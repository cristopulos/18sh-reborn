// E2E Testing exports

// Fixtures
export { test, expect } from './fixtures/test';

// Page Objects
export { GameSelectorPage } from './pages/GameSelectorPage';
export { GameDisplayPage } from './pages/GameDisplayPage';

// Test Utilities
export {
  createTestGame,
  deleteTestGame,
  cleanupTestGames,
  listSavedGames,
  gameExists,
  sampleGames,
} from './fixtures/games';
export type {
  TestGameState,
  TestPlayer,
  TestCompany,
  TestShare,
} from './fixtures/games';
