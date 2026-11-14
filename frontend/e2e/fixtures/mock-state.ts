import type { Page } from '@playwright/test';
import type { GameState, LogEntry } from '../../src/lib/types';

/**
 * Mock game states for LogPanel / round-label / short-exposure e2e tests.
 *
 * These states are pushed directly into the page via a mocked WebSocket
 * (see mockWebSocketState), so they don't depend on the Go backend having
 * shipped the `log` / `orNumber` fields yet — but they use exactly the shapes
 * the backend is planned to broadcast.
 */

const baseState: GameState = {
  gameName: 'LogTestGame',
  gameVariant: '18USA',
  players: {
    Alice: { name: 'Alice', cash: 600, income: 0, color: '#9b59b6' },
    Bob: { name: 'Bob', cash: 450, income: 0, color: '#e67e22' },
  },
  companies: {
    PRR: { name: 'PRR', cash: 200, value: 100, shareSize: 10, income: 0, lastRevenue: 0 },
    NYC: { name: 'NYC', cash: 0, value: 90, shareSize: 10, income: 0, lastRevenue: 40, operated: true },
  },
  shares: [
    { owner: 'Alice', company: 'PRR', count: 2 },
    { owner: 'Bob', company: 'NYC', count: 1 },
  ],
  bankSize: 12000,
  currency: '$',
  round: 'OR',
  roundNumber: 3,
  roundingMethod: 'default',
  companyCredits: false,
  sharesToBank: false,
  turnOrder: ['Alice', 'Bob'],
  priorityDeal: '',
  auction: null,
};

/** Full game with log + orNumber + shorts (new backend shape). */
export const fullMockState: GameState = {
  ...baseState,
  orNumber: 2,
  shorts: [{ owner: 'Bob', company: 'PRR', count: 2 }],
  log: [
    {
      seq: 1, time: '2026-11-14 10:00', round: 'SR', roundNumber: 2,
      actor: '', command: 'next SR', summary: 'SR 2 begins', effects: [],
    },
    {
      seq: 2, time: '2026-11-14 10:01', round: 'SR', roundNumber: 2,
      actor: 'Alice', command: 'Alice buys 2 PRR @100', summary: 'Alice buys 2 PRR @ $100',
      effects: ['Alice −$200'],
    },
    {
      seq: 3, time: '2026-11-14 10:02', round: 'OR', roundNumber: 3, orNumber: 1,
      actor: '', command: 'next OR', summary: 'OR 3.1 begins', effects: [],
    },
    {
      seq: 4, time: '2026-11-14 10:03', round: 'OR', roundNumber: 3, orNumber: 2,
      actor: 'NYC', command: 'NYC revenue 40 keep', summary: 'NYC runs for $40 (keep)',
      effects: [],
    },
    {
      seq: 5, time: '2026-11-14 10:04', round: 'OR', roundNumber: 3, orNumber: 2,
      actor: 'Bob', command: 'Bob short 2 PRR', summary: 'Bob shorts 2 PRR',
      effects: ['Bob +$200'],
    },
  ],
};

/** Legacy payload without log / orNumber / shorts — must still render. */
export const legacyMockState: GameState = {
  ...baseState,
  round: 'OR',
  roundNumber: 2,
};

/**
 * Phase E fields: company president / security / loans / status, plus the state-level
 * cert limit, cert counts, loan counter and interest rate.
 *
 * `SP` intentionally omits `interestDue` so the UI has to derive it from `interestRate`.
 */
export const phaseEMockState: GameState = {
  ...baseState,
  playerCount: 4,
  certLimit: 16,
  certCounts: { Alice: 7, Bob: 17 },
  loansTaken: 5,
  interestRate: 5,
  companies: {
    PRR: {
      name: 'PRR', cash: 200, value: 100, shareSize: 10, income: 0, lastRevenue: 0,
      president: 'Alice', secure: true, loans: 3, interestDue: 15,
    },
    NYC: {
      name: 'NYC', cash: 80, value: 90, shareSize: 10, income: 0, lastRevenue: 40, operated: true,
      president: 'Bob', secure: false, status: 'RED',
    },
    'B&O': {
      name: 'B&O', cash: 0, value: 0, shareSize: 10, income: 0, lastRevenue: 0,
      president: 'Bob', status: 'LIQUIDATED',
    },
    SP: {
      name: 'SP', cash: 0, value: 50, shareSize: 10, income: 0, lastRevenue: 0,
      loans: 2,
    },
  },
};

/** Game over: final scores present, round badge must disappear, winner gets the crown. */
export const gameOverMockState: GameState = {
  ...phaseEMockState,
  round: 'OR',
  roundNumber: 5,
  orNumber: 3,
  gameOver: true,
  players: {
    ...phaseEMockState.players,
    Carol: { name: 'Carol', cash: 0, income: 0, color: '#16a085', bankrupt: true },
  },
  finalScores: { Alice: 4200, Bob: 5100, Carol: 0 },
};

/** 18USA M&A round: dashboard badge and log separators must spell it "M&A". */
export const maMockState: GameState = {
  ...phaseEMockState,
  round: 'MA',
  roundNumber: 4,
  log: [
    {
      seq: 1, time: '2026-11-14 11:00', round: 'OR', roundNumber: 3,
      actor: '', command: 'next OR', summary: 'OR 3 begins', effects: [],
    },
    {
      seq: 2, time: '2026-11-14 11:05', round: 'MA', roundNumber: 4,
      actor: '', command: 'next MA', summary: 'M&A 4 begins', effects: [],
    },
    {
      seq: 3, time: '2026-11-14 11:06', round: 'MA', roundNumber: 4,
      actor: 'Alice', command: 'Alice buys 2 PRR @100', summary: 'Alice buys 2 PRR @ $100',
      effects: ['Alice −$200'],
    },
  ],
};

/** State with `count` log entries to exercise the rendered-list cap. */
export function stateWithManyLogEntries(count: number): GameState {
  const log: LogEntry[] = [];
  for (let i = 1; i <= count; i++) {
    log.push({
      seq: i,
      time: `10:${String(i % 60).padStart(2, '0')}`,
      round: 'OR',
      roundNumber: 3,
      orNumber: 2,
      actor: 'Alice',
      command: `Alice buys 1 PRR #${i}`,
      summary: `Alice buys 1 PRR (#${i})`,
      effects: [],
    });
  }
  return { ...baseState, orNumber: 2, log };
}

/**
 * Intercept the app's WebSocket and push the given states as
 * `{ type: 'state', payload }` messages, in order, spaced by `intervalMs`.
 * No real backend connection is made.
 */
export async function mockWebSocketState(
  page: Page,
  states: GameState | GameState[],
  intervalMs = 400
): Promise<void> {
  const list = Array.isArray(states) ? states : [states];
  await page.routeWebSocket(/\/ws/, (ws) => {
    ws.onMessage(() => {}); // ignore client messages (e.g. list_games)
    list.forEach((state, i) => {
      if (i === 0) {
        ws.send(JSON.stringify({ type: 'state', payload: state }));
      } else {
        setTimeout(() => {
          ws.send(JSON.stringify({ type: 'state', payload: state }));
        }, i * intervalMs);
      }
    });
  });
}
