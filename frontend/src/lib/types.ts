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

export type AuctionStatus = '' | 'active' | 'paused' | 'complete';

export interface Bid {
  player: string;
  amount: number;
}

export interface PrivateCompany {
  name: string;
  faceValue: number;
  revenue: number;
  owner: string;   // "" if unsold
  soldFor: number; // 0 if unsold
}

export interface AuctionState {
  active: boolean;
  companies: PrivateCompany[];  // all private companies in the auction
  currentOffer: string;  // name of currently offered company (for bid command default)
  bids: Record<string, Bid[]>;  // company name -> array of all bids
  bidderCash: Record<string, number>; // player name -> committed cash
  turnIndex: number;
  status: AuctionStatus;
  statusMessage: string;  // for error/success messages to display
  passCount: number;
  lastBuyer: string;  // for Priority Deal tracking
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
  turnOrder: string[];
  priorityDeal: string;
  auction: AuctionState | null;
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
