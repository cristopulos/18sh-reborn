// types.ts - Frontend types (copied from backend)

/** 'MA' is the 18USA merger/acquisition round; old payloads only ever send SR/OR. */
export type RoundType = 'SR' | 'OR' | 'MA';

export type RoundingMethod = 'default' | 'up' | '1837';

export type Currency = '$' | '£' | '€' | '¥';

export interface Player {
  name: string;
  cash: number;
  income: number;
  color: string; // Assigned color from palette (hex)
  /** True once the player is out of the game. Optional — old payloads omit it. */
  bankrupt?: boolean;
}

export type CompanyStatus = '' | 'RED' | 'LIQUIDATED';

export interface Company {
  name: string;
  cash: number;
  value: number;
  shareSize: number;
  income: number;
  lastRevenue: number;
  /** True once the company has operated (first `revenue` after float). Optional — old payloads omit it. */
  operated?: boolean;
  /** President (player name). Optional — old payloads omit it. */
  president?: string;
  /** True when the president holds the 60% security threshold. Optional — old payloads omit it. */
  secure?: boolean;
  /** Outstanding loan count. Optional — old payloads omit it. */
  loans?: number;
  /** Interest owed at the next operating turn. Optional — old payloads omit it. */
  interestDue?: number;
  /** Red-zone / liquidation marker. Optional — old payloads omit it. */
  status?: CompanyStatus;
  /** Index into the 18USA market row (−1 = not on market). Optional — old payloads omit it. */
  marketPos?: number;
  /** IPO par price (0 = unset). Optional — old payloads omit it. */
  par?: number;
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

/** One command executed in the game, mirrored from backend State.Log (ring-capped at 500 backend-side, newest last). */
export interface LogEntry {
  seq: number;          // monotonically increasing
  time: string;         // wall-clock timestamp (format from backend)
  round: string;        // 'SR' | 'OR' round type at time of command
  roundNumber: number;  // round counter at time of command
  orNumber?: number;    // operating-round sub-counter (18USA-style); optional for old payloads
  actor: string;        // player or company name; '' for round transitions
  command: string;      // raw command text (e.g. "next SR", "Alice buys 2 PRR @100")
  summary: string;      // human-readable one-liner
  effects: string[];    // short effect lines (cash/share movements)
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
  /** Operating-round sub-counter (18USA-style: OR 3.2). Optional — old payloads omit it. */
  orNumber?: number;
  /** Event log, newest last, ring-capped at 500 backend-side. Optional — old payloads omit it. */
  log?: LogEntry[];
  /** Open short positions (owner → per-company counts). Shape may arrive as Share[] or negative counts
   *  inside `shares`; rendering tolerates both. Optional — old payloads omit it. */
  shorts?: Share[];
  /** Number of players (drives the loan-pool size: 70, or 76 at 5+ players). Optional. */
  playerCount?: number;
  /** Certificate limit for the current player count; 0/absent means "not applicable". Optional. */
  certLimit?: number;
  /** Certificates held per player name. Optional — old payloads omit it. */
  certCounts?: Record<string, number>;
  /** Total loans taken across all companies. Optional — old payloads omit it. */
  loansTaken?: number;
  /** Current interest rate per loan, in currency units. Optional. */
  interestRate?: number;
  /** True once the game has ended (backend freezes commands). Optional. */
  gameOver?: boolean;
  /** Final net worth per player name; only present when gameOver. Optional. */
  finalScores?: Record<string, number>;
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
