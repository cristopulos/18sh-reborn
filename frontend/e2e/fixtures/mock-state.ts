import type { Page } from '@playwright/test';
import type { GameState, LogEntry, MarketCell } from '../../src/lib/types';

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
  // The engine's derived loan snapshot (state.RefreshLoanState): 5 loans taken
  // at 4 players → first bracket exactly exhausted, next rate $10.
  loanState: {
    poolSize: 70,
    rate: 5,
    nextRate: 10,
    loansToNextRate: 0,
    brackets: [5, 10, 15, 20, 25, 30, 35, 40, 45, 50, 55, 60, 65, 70],
  },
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
  // The payload keeps the last acting company after the final OR — the UI
  // must not light it up once the game has ended.
  activeCompany: 'PRR',
  players: {
    ...phaseEMockState.players,
    Carol: { name: 'Carol', cash: 0, income: 0, color: '#16a085', bankrupt: true },
  },
  finalScores: { Alice: 4200, Bob: 5100, Carol: 0 },
};

/** A bankrupt player during a live game: the players table grays the row out. */
export const bankruptMockState: GameState = {
  ...phaseEMockState,
  players: {
    ...phaseEMockState.players,
    Carol: { name: 'Carol', cash: 0, income: 0, color: '#16a085', bankrupt: true },
  },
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
 * Phase F: linear market (18USA-shaped) plus the resolved rules profile.
 *
 * One row, mixed zones (liquidation / acquisition / par / safe / close),
 * companies at `marketPos`, two companies stacked on one cell, one company
 * off the market and one still waiting to par (drives the par-cell outline).
 */
const linearRow: MarketCell[] = [
  { value: 0, zone: 'liquidation' },
  { value: 0, zone: 'acquisition' },
  { value: 42, zone: '' },
  { value: 46, zone: '' },
  { value: 50, zone: 'par' },
  { value: 53, zone: 'safe' },
  { value: 56, zone: 'par' },
  { value: 59, zone: 'par' },
  { value: 62, zone: 'par' },
  { value: 66, zone: 'par' },
  { value: 70, zone: 'par' },
  { value: 74, zone: 'safe' },
  { value: 78, zone: 'par' },
  { value: 82, zone: 'close' },
  { value: 86, zone: 'par' },
  { value: 90, zone: 'par' },
];

export const linearMarketMockState: GameState = {
  ...baseState,
  gameVariant: '18USA',
  playerCount: 4,
  certLimit: 16,
  certCounts: { Alice: 7, Bob: 16 },
  rulesProfile: {
    marketType: 'linear',
    floatMode: 'full',
    certRule: '18usa',
    presidentRule: '60-security',
    features: ['loans', 'ma', 'liquidation'],
  },
  marketLayout: { rows: [linearRow] },
  companies: {
    PRR: {
      name: 'PRR', cash: 200, value: 50, shareSize: 10, income: 0, lastRevenue: 0,
      president: 'Alice', secure: true, marketPos: 4, par: 50,
    },
    NYC: {
      name: 'NYC', cash: 0, value: 70, shareSize: 10, income: 0, lastRevenue: 40, operated: true,
      president: 'Bob', marketPos: 10, par: 70,
    },
    SP: {
      name: 'SP', cash: 0, value: 70, shareSize: 10, income: 0, lastRevenue: 0,
      marketPos: 10, par: 70, status: 'RED',
    },
    'B&O': {
      name: 'B&O', cash: 0, value: 0, shareSize: 10, income: 0, lastRevenue: 0,
      marketPos: -1,
    },
    GT: {
      name: 'GT', cash: 0, value: 0, shareSize: 10, income: 0, lastRevenue: 0,
    },
  },
};

/**
 * Phase F: grid market (1830-shaped, 2 × 8) with `marketCell` positions.
 * `SP` also carries a stale `marketPos: 0` — the grid cell must win.
 */
export const gridMarketMockState: GameState = {
  ...baseState,
  gameVariant: '1830',
  playerCount: 4,
  certLimit: 6,
  certCounts: { Alice: 3, Bob: 6 },
  rulesProfile: {
    marketType: 'grid',
    floatMode: 'full',
    certRule: '1830',
    presidentRule: '20-cert',
    features: [],
  },
  marketLayout: {
    rows: [
      [
        { value: 100, zone: 'par' },
        { value: 90, zone: 'par' },
        { value: 80, zone: 'par' },
        { value: 70, zone: 'par' },
        { value: 60, zone: 'par' },
        { value: 50, zone: 'safe' },
        { value: 40, zone: 'close' },
        { value: 0, zone: 'liquidation' },
      ],
      [
        { value: 110, zone: 'par' },
        { value: 100, zone: 'par' },
        { value: 90, zone: 'par' },
        { value: 80, zone: 'par' },
        { value: 70, zone: 'par' },
        { value: 60, zone: 'par' },
        { value: 50, zone: 'safe' },
        { value: 0, zone: 'liquidation' },
      ],
    ],
  },
  companies: {
    PRR: {
      name: 'PRR', cash: 0, value: 80, shareSize: 10, income: 0, lastRevenue: 0,
      president: 'Alice', marketCell: { row: 0, col: 2 }, par: 80,
    },
    NYC: {
      name: 'NYC', cash: 0, value: 80, shareSize: 10, income: 0, lastRevenue: 0,
      president: 'Bob', marketCell: { row: 0, col: 2 }, par: 80,
    },
    SP: {
      name: 'SP', cash: 0, value: 60, shareSize: 10, income: 0, lastRevenue: 0,
      marketPos: 0, marketCell: { row: 1, col: 5 }, par: 60,
    },
    // Grid positions are also encoded as row × 100 + col (engine GridPosStride).
    BO: {
      name: 'BO', cash: 0, value: 100, shareSize: 10, income: 0, lastRevenue: 0,
      marketPos: 101, par: 100,
    },
  },
};

/**
 * Phase F: 1846 draft. `features` carries `draft`, `draftState` lists the
 * remaining privates and who already took one.
 */
export const draftMockState: GameState = {
  ...baseState,
  gameVariant: '1846',
  playerCount: 3,
  certLimit: 9,
  certCounts: { Alice: 2, Bob: 1 },
  rulesProfile: {
    marketType: 'linear',
    floatMode: 'incremental',
    certRule: '1846',
    presidentRule: '20-cert',
    features: ['draft'],
  },
  marketLayout: {
    rows: [[
      { value: 0, zone: 'liquidation' },
      { value: 40, zone: '' },
      { value: 50, zone: 'par' },
      { value: 60, zone: 'par' },
      { value: 70, zone: 'par' },
      { value: 80, zone: 'par' },
      { value: 90, zone: 'par' },
      { value: 100, zone: 'close' },
    ]],
  },
  companies: {
    PRR: {
      name: 'PRR', cash: 0, value: 50, shareSize: 5, income: 0, lastRevenue: 0,
      president: 'Alice', marketPos: 2, par: 50,
    },
    NYC: {
      name: 'NYC', cash: 0, value: 60, shareSize: 5, income: 0, lastRevenue: 0,
      president: 'Bob', marketPos: 3, par: 60,
    },
  },
  draftState: {
    available: [
      { id: 'meteor', name: 'Meteor', face: 40, income: 10 },
      { id: 'steamboat', name: 'Steamboat', face: 160, income: 30 },
    ],
    takenBy: { sluice: 'Alice' },
  },
};

/**
 * Phase F: payload-assigned company colors.
 * - PRR: explicit `color` + `textColor` (overrides the 18USA palette).
 * - NYC: `color` only → the UI picks a readable text color.
 * - SP: no color at all → the local palette is still the fallback.
 */
export const payloadColorMockState: GameState = {
  ...linearMarketMockState,
  companies: {
    ...linearMarketMockState.companies,
    PRR: { ...linearMarketMockState.companies.PRR, color: '#123456', textColor: '#FFEEDD' },
    NYC: { ...linearMarketMockState.companies.NYC, color: '#f5f5f5' },
  },
};

/**
 * Phase F: the Go engine's actual summary shape (tokens + full feature list)
 * and its `draft` block. The UI must normalize both to the same display.
 */
export const engineSummaryMockState: GameState = {
  ...linearMarketMockState,
  rulesProfile: {
    variant: '18USA',
    marketType: 'linear',
    marketLayout: '18usa-row-70',
    floatMode: 'incremental',
    certRule: 'table',
    presidentRule: '60%-secure',
    features: [
      'market',
      'par',
      'loans',
      'mergers',
      'conversions',
      'liquidation',
      'shorts',
      'certLimits',
    ],
    bankSize: 12000,
    startingCash: { 3: 600, 4: 450, 5: 400, 6: 350 },
    defaultShareSize: 10,
    shareSizes: [10],
  },
  draftState: undefined,
};

export const engineDraftMockState: GameState = {
  ...draftMockState,
  draftState: undefined,
  draft: {
    active: true,
    order: ['Alice', 'Bob'],
    turnIndex: 0,
    visible: [
      { name: 'MS', fullName: 'Michigan Southern', faceValue: 40, revenue: 10 },
      { name: 'BIG4', faceValue: 80, revenue: 20 },
    ],
    deck: [{ name: 'C&O' }],
    passes: 0,
    cycle: 1,
  },
};

/**
 * Phase F follow-up: per-variant currency in front on market prices.
 */
export const currencyMarketMockState: GameState = {
  ...linearMarketMockState,
  rulesProfile: {
    marketType: 'linear',
    floatMode: 'full',
    certRule: '18usa',
    presidentRule: '60-security',
    features: ['loans'],
    currency: '¥',
  },
};

/**
 * Dollar games print the market like every other dollar amount: prefix on the
 * cell, no "Prices in $" chip (the currency is already unambiguous).
 */
export const dollarMarketMockState: GameState = {
  ...linearMarketMockState,
  rulesProfile: {
    ...linearMarketMockState.rulesProfile,
    currency: '$',
  },
};

/**
 * Phase F follow-up: engine zone tokens ('e' endgame, 'i' ignore-one-sale)
 * plus an unknown token that must stay neutral.
 */
export const zoneTokensMockState: GameState = {
  ...baseState,
  gameVariant: '1830',
  playerCount: 3,
  certLimit: 8,
  certCounts: { Alice: 3 },
  rulesProfile: {
    marketType: 'linear',
    floatMode: 'full',
    certRule: '1830',
    presidentRule: '20-cert',
    features: [],
  },
  marketLayout: {
    rows: [[
      { value: 100, zone: 'par' },
      { value: 90, zone: 'e' },
      { value: 80, zone: 'i' },
      { value: 70, zone: 'close' },
      { value: 60, zone: 'liquidation' },
      { value: 65, zone: 'made-up-zone' },
      { value: 75, zone: '' },
    ]],
  },
  companies: {
    PRR: {
      name: 'PRR', cash: 0, value: 90, shareSize: 10, income: 0, lastRevenue: 0,
      president: 'Alice', marketPos: 1, par: 100,
    },
    NYC: {
      name: 'NYC', cash: 0, value: 80, shareSize: 10, income: 0, lastRevenue: 0,
      marketPos: 2, par: 80,
    },
  },
};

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

/**
 * Mock the games-list handshake used by the GameSelector: the page connects
 * with a dummy game name and sends `{ type: 'list_games' }`; the mock answers
 * with a `games_list` payload. No real backend connection is made.
 */
export async function mockGamesList(page: Page, games: string[]): Promise<void> {
  await page.routeWebSocket(/\/ws/, (ws) => {
    ws.onMessage((message) => {
      const raw = typeof message === 'string' ? message : JSON.stringify(message);
      try {
        if (JSON.parse(raw).type === 'list_games') {
          ws.send(JSON.stringify({ type: 'games_list', payload: games }));
        }
      } catch {
        // Ignore client frames we can't parse — only list_games matters here.
      }
    });
  });
}
