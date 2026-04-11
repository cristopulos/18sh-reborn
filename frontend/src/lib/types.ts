// types.ts - Frontend types (copied from backend)

export type RoundType = 'SR' | 'OR';

export type RoundingMethod = 'default' | 'up' | '1837';

export type Currency = '$' | '£' | '€' | '¥';

export interface Player {
  name: string;
  cash: number;
  income: number;
  color: string; // Assigned color from palette (hex)
}

export interface Company {
  name: string;
  cash: number;
  value: number;
  shareSize: number;
  income: number;
  lastRevenue: number;
}

export interface Share {
  owner: string;      // player or company name, or 'POOL' for bank pool
  company: string;    // company name
  count: number;      // can be negative for short positions
}

export interface GameState {
  gameName: string;
  gameVariant: string;
  players: Record<string, Player>;
  companies: Record<string, Company>;
  shares: Share[];
  bankSize: number;
  currency: Currency;
  round: RoundType;
  roundNumber: number;
  roundingMethod: RoundingMethod;
  companyCredits: boolean;
  sharesToBank: boolean;
}

export interface WebSocketMessage {
  type: 'state' | 'error' | 'connected' | 'games_list';
  payload: GameState | string | string[];
}

export interface PlayerValue {
  name: string;
  cash: number;
  shares: number;
  total: number;
}
