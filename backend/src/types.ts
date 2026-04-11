// types.ts - Core type definitions for 18xx game

export type RoundType = 'SR' | 'OR';

export type RoundingMethod = 'default' | 'up' | '1837';

export type Currency = '$' | '£' | '€' | '¥';

export interface Player {
  name: string;
  cash: number;
  income: number;
}

export interface Company {
  name: string;
  cash: number;
  value: number;
  shareSize: number;
  income: number;
}

export interface Share {
  owner: string;      // player or company name, or 'POOL' for bank pool
  company: string;    // company name
  count: number;      // can be negative for short positions
}

export interface GameState {
  gameName: string;
  players: Map<string, Player>;
  companies: Map<string, Company>;
  shares: Share[];
  bankSize: number;
  currency: Currency;
  round: RoundType;
  roundNumber: number;
  roundingMethod: RoundingMethod;
  companyCredits: boolean;  // true if company money is separate from bank
}

// Serializable version for JSON/WebSocket
export interface SerializableGameState {
  gameName: string;
  players: Record<string, Player>;
  companies: Record<string, Company>;
  shares: Share[];
  bankSize: number;
  currency: Currency;
  round: RoundType;
  roundNumber: number;
  roundingMethod: RoundingMethod;
  companyCredits: boolean;
}

export interface CommandResult {
  success: boolean;
  message: string;
  stateChanged: boolean;
}

export interface WebSocketMessage {
  type: 'state' | 'error' | 'connected';
  payload: SerializableGameState | string;
}

// Helper to serialize Map to Record
export function serializeGameState(state: GameState): SerializableGameState {
  return {
    gameName: state.gameName,
    players: Object.fromEntries(state.players),
    companies: Object.fromEntries(state.companies),
    shares: state.shares,
    bankSize: state.bankSize,
    currency: state.currency,
    round: state.round,
    roundNumber: state.roundNumber,
    roundingMethod: state.roundingMethod,
    companyCredits: state.companyCredits,
  };
}

// Helper to deserialize Record to Map
export function deserializeGameState(data: SerializableGameState): GameState {
  return {
    gameName: data.gameName,
    players: new Map(Object.entries(data.players)),
    companies: new Map(Object.entries(data.companies)),
    shares: data.shares,
    bankSize: data.bankSize,
    currency: data.currency,
    round: data.round,
    roundNumber: data.roundNumber,
    roundingMethod: data.roundingMethod,
    companyCredits: data.companyCredits,
  };
}

export interface ParsedCommand {
  command: string;
  args: string[];
  original: string;
}
