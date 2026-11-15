import { execSync } from 'child_process';
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';

// Get __dirname equivalent in ES modules
const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

const projectRoot = path.resolve(__dirname, '../../..');
// Dedicated data directory for e2e runs: the real TUI saves live in
// ../data — tests must never read or delete those. This must match
// playwright.config.ts (the backend is started with -data-dir data-e2e).
const dataDir = path.join(projectRoot, 'data-e2e');
const backendDir = path.join(projectRoot, 'backend-go');

/**
 * Creates a test game file with the specified state
 */
export function createTestGame(gameName: string, gameState: Partial<TestGameState>): void {
  console.log(`Creating test game: ${gameName} in ${dataDir}`);
  
  const fullState: TestGameState = {
    gameName,
    players: {},
    companies: {},
    shares: [],
    bankSize: 12000,
    currency: '$',
    round: 'SR',
    roundNumber: 1,
    roundingMethod: 'default',
    companyCredits: false,
    sharesToBank: false,
    ...gameState,
  };

  if (!fs.existsSync(dataDir)) {
    console.log(`Creating data directory: ${dataDir}`);
    fs.mkdirSync(dataDir, { recursive: true });
  }

  const filePath = path.join(dataDir, `${gameName}.json`);
  console.log(`Writing game file: ${filePath}`);
  fs.writeFileSync(filePath, JSON.stringify(fullState, null, 2));
  console.log(`Game file written successfully`);
}

/**
 * Deletes a test game file
 */
export function deleteTestGame(gameName: string): void {
  const filePath = path.join(dataDir, `${gameName}.json`);
  if (fs.existsSync(filePath)) {
    fs.unlinkSync(filePath);
  }
}

/**
 * Cleans up all test games (removes all .json files in data directory)
 */
export function cleanupTestGames(): void {
  if (!fs.existsSync(dataDir)) return;

  const files = fs.readdirSync(dataDir);
  for (const file of files) {
    if (file.endsWith('.json')) {
      fs.unlinkSync(path.join(dataDir, file));
    }
  }
}

/**
 * Lists all saved games
 */
export function listSavedGames(): string[] {
  if (!fs.existsSync(dataDir)) return [];

  return fs
    .readdirSync(dataDir)
    .filter((file) => file.endsWith('.json'))
    .map((file) => file.replace('.json', ''));
}

/**
 * Check if a game exists
 */
export function gameExists(gameName: string): boolean {
  const filePath = path.join(dataDir, `${gameName}.json`);
  return fs.existsSync(filePath);
}

/**
 * Test game state interface
 */
export interface TestGameState {
  gameName: string;
  players: Record<string, TestPlayer>;
  companies: Record<string, TestCompany>;
  shares: TestShare[];
  bankSize: number;
  currency: '$' | '£' | '€' | '¥';
  round: 'SR' | 'OR';
  roundNumber: number;
  roundingMethod: 'default' | 'up' | '1837';
  companyCredits: boolean;
  sharesToBank: boolean;
}

export interface TestPlayer {
  name: string;
  cash: number;
  income: number;
}

export interface TestCompany {
  name: string;
  cash: number;
  value: number;
  shareSize: number;
  income: number;
}

export interface TestShare {
  owner: string;
  company: string;
  count: number;
}

/**
 * Sample test games
 */
export const sampleGames = {
  /**
   * A simple game with 2 players and no companies
   */
  minimal: (name: string): TestGameState => ({
    gameName: name,
    players: {
      Alice: { name: 'Alice', cash: 600, income: 0 },
      Bob: { name: 'Bob', cash: 600, income: 0 },
    },
    companies: {},
    shares: [],
    bankSize: 12000,
    currency: '$',
    round: 'SR',
    roundNumber: 1,
    roundingMethod: 'default',
    companyCredits: false,
    sharesToBank: false,
  }),

  /**
   * A game with players and companies
   */
  fullGame: (name: string): TestGameState => ({
    gameName: name,
    players: {
      Alice: { name: 'Alice', cash: 300, income: 20 },
      Bob: { name: 'Bob', cash: 250, income: 15 },
      Charlie: { name: 'Charlie', cash: 400, income: 0 },
    },
    companies: {
      BnO: { name: 'BnO', cash: 1000, value: 100, shareSize: 10, income: 50 },
      PRR: { name: 'PRR', cash: 800, value: 80, shareSize: 10, income: 40 },
    },
    shares: [
      { owner: 'Alice', company: 'BnO', count: 3 },
      { owner: 'Bob', company: 'BnO', count: 2 },
      { owner: 'POOL', company: 'BnO', count: 5 },
      { owner: 'Charlie', company: 'PRR', count: 4 },
      { owner: 'POOL', company: 'PRR', count: 6 },
    ],
    bankSize: 12000,
    currency: '$',
    round: 'OR',
    roundNumber: 2,
    roundingMethod: 'default',
    companyCredits: true,
    sharesToBank: false,
  }),

  /**
   * Empty game with no players
   */
  empty: (name: string): TestGameState => ({
    gameName: name,
    players: {},
    companies: {},
    shares: [],
    bankSize: 12000,
    currency: '$',
    round: 'SR',
    roundNumber: 1,
    roundingMethod: 'default',
    companyCredits: false,
    sharesToBank: false,
  }),
};
