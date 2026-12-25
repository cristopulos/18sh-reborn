// types.ts - Frontend types (copied from backend)

/** 'MA' is the 18USA merger/acquisition round; 'AR' the acquisition round. Old payloads only ever send SR/OR. */
export type RoundType = 'SR' | 'OR' | 'MA' | 'AR';

export type RoundingMethod = 'default' | 'up' | '1837';

export type Currency = '$' | '£' | '€' | '¥';

// --- Phase F: per-variant ruleset display ---------------------------------
// Every field below is optional on the wire: old payloads (tracker mode) omit
// them entirely and must keep rendering exactly as before.

/** '' / 'none' = tracker mode (no stock market at all). */
export type MarketType = '' | 'none' | 'linear' | 'grid';

export type FloatMode = '' | 'none' | 'full' | 'incremental';

/**
 * Database tokens: the planned summary sends '18usa' | '1830' | '1846'; the Go
 * engine's summary sends compact rule tokens ('none' | 'table' | 'fixed 6' | 'corps').
 * The UI prefers `RulesProfile.variant` and falls back to these tokens.
 */
export type CertRule =
  | 'none'
  | '18usa'
  | '1830'
  | '1846'
  | 'table'
  | 'fixed'
  | 'corps'
  | (string & {});

/** '60-security' | '20-cert' planned; '60%-secure' | 'president-20' from the engine. */
export type PresidentRule = 'none' | '60-security' | '20-cert' | '60%-secure' | 'president-20' | (string & {});

/**
 * '' = plain cell; the rest drive the cell tint in MarketPanel.
 *
 * Zones arrive as free-form strings. Both the long names and the engine's
 * one-letter tokens are accepted ('e' = endgame, 'i' = ignore first sale);
 * anything unrecognised renders neutral so future zone types are safe.
 */
export type MarketZone =
  | ''
  | 'par'
  | 'safe'
  | 'close'
  | 'liquidation'
  | 'acquisition'
  | 'endgame'
  | 'ignore-one-sale'
  | 'e'
  | 'i'
  | (string & {});

/** One printed cell of the stock market. */
export interface MarketCell {
  value: number;
  zone: MarketZone;
}

/** Resolved market layout: linear markets are a single row, 1830/1846 grids use several. */
export interface MarketLayout {
  rows: MarketCell[][];
}

/**
 * Broadcast loan-track state (council contract). All numbers are computed by
 * the engine; the display never re-derives the pool size or rate ladder.
 */
export interface LoanState {
  /** Loan pool size for this game. */
  poolSize: number;
  /** Per-loan interest rate in force now. */
  rate: number;
  /** Rate once the current bracket is exhausted (== rate at cap). */
  nextRate: number;
  /** Loans still available in the current bracket (0 at cap). */
  loansToNextRate: number;
  /** Cumulative loan counts per rate step, e.g. [5, 10, …, 70]. */
  brackets: number[];
}

/** Resolved ruleset summary, broadcast per game. */
export interface RulesProfile {
  /** Variant name (present in the engine summary; lets the UI disambiguate cert tokens). */
  variant?: string;
  /** '' / 'none' means the game has no stock market (tracker mode). */
  marketType: MarketType;
  /** Layout identifier broadcast by the engine summary (not cell data). */
  marketLayout?: string;
  floatMode: FloatMode;
  certRule: CertRule;
  presidentRule: PresidentRule;
  /** Enabled optional rules, e.g. ['loans','ma','liquidation','draft']. */
  features: string[];
  /**
   * Per-variant currency symbol (e.g. '$', '¥'). When present the market prints
   * prices as a suffix (100¥, 340£); when absent the cells stay plain numbers.
   */
  currency?: string;
  /** Preset hints from the engine summary (unused by the display for now). */
  bankSize?: number;
  startingCash?: Record<number, number>;
  defaultShareSize?: number;
  shareSizes?: number[];
}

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
  /** Unpaid starting station tokens (18USA 10-share). Optional — absent when nothing is owed. */
  tokensDue?: number;
  /** Red-zone / liquidation marker. Optional — old payloads omit it. */
  status?: CompanyStatus;
  /** Index into the 18USA market row (−1 = not on market). Optional — old payloads omit it. */
  marketPos?: number;
  /** Row/column on a grid market (1830/1846). Takes precedence over `marketPos` when present. */
  marketCell?: { row: number; col: number };
  /** IPO par price (0 = unset). Optional — old payloads omit it. */
  par?: number;
  /** Variant-assigned background color (hex) from the rules profile. Optional — old payloads omit it. */
  color?: string;
  /** Text color that pairs with `color`. Optional — old payloads omit it. */
  textColor?: string;
  /** True once the corporation finished its actions for the current OR (cleared by `next OR`). Optional — old payloads omit it. */
  done?: boolean;
  /** True once the IPO float has been completed. Optional — old payloads omit it. */
  floated?: boolean;
  /** State.MarketClock value when the corporation took its current market position (operating-order seniority). Optional — 0/absent on legacy saves. */
  marketSince?: number;
}

export interface Share {
  owner: string;      // player or company name, or 'POOL' for bank pool
  company: string;    // company name
  count: number;      // can be negative for short positions
}

/**
 * Private-company roster entry (backend `State.Privates`). The engine records
 * ownership from the manual `buy <private>` console command; the display does
 * not render the roster, the type just mirrors the wire payload.
 */
export interface PrivateCompany {
  name: string;
  closed?: boolean;
  faceValue: number;
  revenue: number;
  owner: string;   // "" if unsold
  soldFor: number; // 0 if unsold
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
  /** The current M&A round follows an operating round (backend bookkeeping). */
  maAfterOr?: boolean;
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
  /** Per-loan interest rate frozen at the start of the current OR (0/absent = not frozen). Optional. */
  orInterestRate?: number;
  /** True once the game has ended (backend freezes commands). Optional. */
  gameOver?: boolean;
  /** Final net worth per player name; only present when gameOver. Optional. */
  finalScores?: Record<string, number>;
  /** True once the variant froze at the first game action. Optional — old payloads omit it. */
  variantLocked?: boolean;
  /** True once a corporation's price landed on an endgame cell. Optional. */
  endgame?: boolean;
  /** Round token ("SR3") in which a player sold a company (1830 no-rebuy / 1846 must-sell-in-blocks). Optional. */
  saleBundles?: Record<string, string>;
  /** Resolved per-variant ruleset summary. Optional — old payloads omit it (tracker mode). */
  rulesProfile?: RulesProfile;
  /** Loan pool + rate track from the engine. Optional — old payloads render no loan UI. */
  loanState?: LoanState;
  /** Resolved stock-market layout (single row for linear markets). Optional — omitted without a market. */
  marketLayout?: MarketLayout;
  roundingMethod: RoundingMethod;
  companyCredits: boolean;
  sharesToBank: boolean;
  turnOrder: string[];
  priorityDeal: string;
  /** Private-company roster and ownership (manual `buy <private>`). Optional — absent without privates. */
  privates?: PrivateCompany[];
  /** Auto-derived corporation operating now: first undone entry of the queue frozen at `next OR`; advanced only by `<CO> done` (""/absent = none). */
  activeCompany?: string;
  /** Operating order frozen at `next OR` (price desc → market position desc → name); not re-sorted mid-round. Optional — may still carry the previous OR's queue during a stock round. */
  orQueue?: string[];
  /** Monotonic counter of market-position occupations; pairs with Company.marketSince for seniority. Optional. */
  marketClock?: number;
  /** Player to highlight next in the stock round. Set on `next SR`, advanced by player actions. */
  nextSRPlayer?: string;
  /** Consecutive stock-round passes. Optional — absent when zero. */
  srPasses?: number;
  /** 18USA companies that merged, were sold or were liquidated. */
  takeovers?: { company: string; by?: string }[];
}

/** One company's turn in an operating round, as tracked for the map. */
export interface MapTurn {
  round: number;
  or: number;
  company: string;
  /** Track recorded, or confirmed that none was laid. */
  entered: boolean;
}

export interface Tile {
  id?: string;
  color: string;
  count?: number;
  kind?: 'city' | 'town' | 'offboard';
  revenue?: string;
  slots?: number;
  label?: string;
  /** Edges joined to the stop, clockwise from the bottom side (lower left when the map is pointy). */
  edges?: number[];
  /** Edges joined to a second, separate city (New York). */
  second?: number[];
  /** Only for this hex, where it replaces the ordinary tiles. */
  hex?: string;
  /** Special tile: 'city' replaces a city, 'any' goes on any empty space. */
  fits?: 'city' | 'any';
  /** Edges joined to each other. */
  paths?: [number, number][];
  port?: boolean;
}

export interface MapHex {
  coord: string;
  name?: string;
  cost?: number;
  port?: boolean;
  /** Hexes with the same group are one place (Mexico). */
  group?: string;
  tile: Tile;
}

export interface MapDef {
  /** Hexes have a corner on top. */
  pointy?: boolean;
  tiles: Tile[];
  hexes: MapHex[];
  /** Company → home hex; empty when homes are chosen during the game. */
  homes: Record<string, string>;
  trains: Train[];
  /** Value tokens for the red areas. */
  values?: string[];
  /** Starting tiles of the possible metropolises. */
  metros?: Record<string, Placed>;
  /** Private companies that change how trains run. */
  powers?: string[];
}

/** A kind of train, listed from the first to the last. */
export interface Train {
  name: string;
  /** The train whose first purchase removes this one. */
  rusts?: string;
  step?: number;
  /** Runs once more after rusting. */
  lingers?: boolean;
  /** The Pullman car. */
  car?: boolean;
}

export interface Placed {
  tile: string;
  rot: number;
}

export interface Board {
  tiles: Record<string, Placed>;
  tokens: Record<string, string[]>;
  turns: MapTurn[];
  /** Company → trains, rusted ones included. */
  trains: Record<string, string[]>;
  /** Latest train bought by anyone; '' before the first. */
  newest: string;
  /** Red area → its value token. */
  values: Record<string, string>;
  bonuses: Record<string, Bonus[]>;
  /** Company → private companies switched on by hand. */
  powers: Record<string, string[]>;
}

/** A token that adds to every train through its hex, or only to one company's. */
export interface Bonus {
  value: string;
  company?: string;
}

/** One train's run. `from` and `to` are edges, or -1 for the hex's stop. */
export interface Route {
  train: string;
  value: number;
  stops: string[];
  track: { hex: string; from: number; to: number }[];
  pullman?: boolean;
  /** City passed without stopping. */
  skips?: string;
  /** Made one stop more than the train's number. */
  extra?: boolean;
}

export interface Routes {
  company: string;
  total: number;
  /** False when time ran out before the best combination was certain. */
  proven: boolean;
  routes: Route[];
}

/** `def` comes only when the map is opened; no `board` means no map for the variant. */
export interface MapPayload {
  def?: MapDef;
  board?: Board;
}

/** How to open the game on another device. */
export interface JoinInfo {
  url: string;
  /** Rows of the QR code, '1' for a dark module. */
  qr: string[];
  warning?: string;
}

export interface MapEdit {
  op: 'tile' | 'token' | 'train' | 'newest' | 'value' | 'bonus' | 'power' | 'turn';
  value?: string;
  /** Station in the hex's second city. */
  second?: boolean;
  train?: string;
  hex?: string;
  tile?: string;
  rot?: number;
  company?: string;
  on?: boolean;
  turn?: MapTurn;
}

export interface WebSocketMessage {
  type: 'state' | 'error' | 'connected' | 'games_list' | 'map' | 'map_error' | 'routes' | 'join';
  payload: GameState | MapPayload | Routes | JoinInfo | string | string[];
}
