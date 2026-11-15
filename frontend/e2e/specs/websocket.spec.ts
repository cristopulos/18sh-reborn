import { test, expect } from '../fixtures/test';
import type { GameState } from '../../src/lib/types';
import { fullMockState, mockWebSocketState, mockGamesList } from '../fixtures/mock-state';

test.describe('WebSocket Connection', () => {
  test.beforeEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  test.afterEach(async ({ cleanupGames }) => {
    await cleanupGames();
  });

  test('should show connecting status initially', async ({ gameDisplay, createGame }) => {
    await createGame('ConnectTest', 'minimal');

    await gameDisplay.gotoGame('ConnectTest');

    // Connection status should be visible
    await expect(gameDisplay.connectionStatus).toBeVisible();
  });

  // State delivery is mocked end-to-end through page.routeWebSocket (same
  // pattern as phase-e-display.spec.ts): no backend data-dir dependency, but
  // the full client pipeline (socket → client → store → dashboard) is real.
  test('should receive and display game state via WebSocket', async ({ page, gameDisplay }) => {
    await mockWebSocketState(page, fullMockState);
    await gameDisplay.gotoGame('WsStateGame');

    // Verify game data was received
    await expect(gameDisplay.playersSection).toContainText('Alice');
    await expect(gameDisplay.playersSection).toContainText('Bob');
  });

  // The games list is mocked at the socket level: the selector sends its
  // `list_games` request and the mock answers with a `games_list` payload,
  // making the list rendering deterministic without a real backend.
  test('should display games list via WebSocket request', async ({ page, gameSelector }) => {
    await mockGamesList(page, ['ListedGame1', 'ListedGame2']);

    await gameSelector.goto();
    await gameSelector.waitForGamesList();

    // Games should be displayed (received from WebSocket)
    await expect(gameSelector.gameButtons).toHaveCount(2);
  });

  // The state update on "refresh" is served by the mock: the first socket
  // connection carries the initial state, the reconnection triggered by the
  // Refresh button carries the update — the same contract the real backend
  // provides on reconnect, without touching any data files.
  test('should update when game state changes on backend', async ({ page, gameDisplay }) => {
    const initialState: GameState = { ...fullMockState, players: { ...fullMockState.players } };
    const updatedState: GameState = {
      ...initialState,
      players: { ...initialState.players, Dave: { name: 'Dave', cash: 500, income: 0, color: '#e67e22' } },
    };

    let connections = 0;
    await page.routeWebSocket(/\/ws/, (ws) => {
      connections += 1;
      const payload = connections === 1 ? initialState : updatedState;
      ws.onMessage(() => {});
      ws.send(JSON.stringify({ type: 'state', payload }));
    });

    await gameDisplay.gotoGame('UpdateTestGame');

    // Wait for initial state
    await expect(gameDisplay.playersSection).toContainText('Alice');

    // Trigger a refresh (forces a reconnect → second mocked connection)
    await gameDisplay.clickRefresh();

    // The updated data should appear after reconnect
    await expect(gameDisplay.playersSection).toContainText('Dave');
  });

  test('should handle connection to non-existent game gracefully', async ({ gameDisplay }) => {
    // Navigate to a game that doesn't exist
    await gameDisplay.gotoGame('NonExistentGameXYZ');

    // Page should still render the dashboard structure
    await expect(gameDisplay.header).toBeVisible();
    
    // Should show loading state since no game data exists
    await expect(gameDisplay.loadingOverlay).toBeVisible();
  });
});
