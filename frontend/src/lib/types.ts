// types.ts - Frontend types (copied from backend)

/** 'MA' is the 18USA merger/acquisition round; 'AR' the acquisition round. Old payloads only ever send SR/OR. */
export type RoundType = 'SR' | 'OR' | 'MA' | 'AR';

export type RoundingMethod = 'default' | 'up' | '1837';

export type Currency = '$' | '£' | '€' | '¥' | 'L.';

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
  | 'par-green'
  | 'par-brown'
  | 'blue'
  | 'repar'
  | 'ignore-one'
  | 'ignore-two'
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
   * prices (¥100, £340); when absent the cells stay plain numbers.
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
  /** Taken off the final score after rescues (1849). Optional — absent when zero. */
  penalty?: number;
}

/** BANKRUPT and NATIONALISED only in 1860. */
export type CompanyStatus = '' | 'RED' | 'LIQUIDATED' | 'BANKRUPT' | 'NATIONALISED';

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
  /** 1849: who holds the last 20% certificate — the company itself, 'POOL' or a player. */
  lastCert?: string;
  /** 1849: the company bought an E-token. */
  eToken?: boolean;
  /** 1849: operating turns finished. */
  operatedTurns?: number;
  /** 1862: started in Parliament; absent for an unchartered company. */
  chartered?: boolean;
  /** 1860 and 1862: no trains, so its shares count at half price. */
  trainless?: boolean;
  /** 1860 and 1862: no president; the director certificate is in the pool. */
  receivership?: boolean;
  /** 1860: the trains the company owns, like '2+1'. */
  trains?: string[];
  /** 1860: no train; it leases one and keeps the revenue. */
  insolvent?: boolean;
  /** 1860: dividend paid in this operating round; the lowest ones close after nationalisation. */
  dividend?: number;
  /** 1862: station tokens bought. */
  tokens?: number;
  /** 1862: the par a refinancing pays out on. */
  originalPar?: number;
  /** 1849: the company has reached the L.377 endgame cell at any time. */
  reached377?: boolean;
}

export interface Share {
  owner: string;      // player or company name, or 'POOL' for bank pool
  company: string;    // company name
  count: number;      // can be negative for short positions
}

/**
 * Private-company roster entry (backend `State.Privates`). The engine records
 * ownership from the manual `buy <private>` console command.
 */
export interface PrivateCompany {
  name: string;
  fullName?: string;
  closed?: boolean;
  faceValue: number;
  revenue: number;
  owner: string;   // "" if unsold
  soldFor: number; // 0 if unsold
  /** 1860: company whose reserved share the owner can take for it. */
  exchangeFor?: string;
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
  /** 'hand' once the table chose the bank size itself. */
  bankSetBy?: string;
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
  /** Per player the companies held above the ownership limit. */
  overHolding?: Record<string, string[]>;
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
  /** What each player would score if the game ended now. Optional — old payloads omit it. */
  netWorth?: Record<string, number>;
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
  /** Auto-derived corporation operating now: first undone entry of `orQueue`; advanced only by `<CO> done` (""/absent = none). */
  activeCompany?: string;
  /** Operating order from `next OR` (price desc → market position desc → name); in 1830, 1846, 1849 and 1889 a price change re-sorts the companies still to go. Optional — may still carry the previous OR's queue during a stock round. */
  orQueue?: string[];
  /** Monotonic counter of market-position occupations; pairs with Company.marketSince for seniority. Optional. */
  marketClock?: number;
  /** Player to highlight next in the stock round. Set on `next SR`, advanced by player actions. */
  nextSRPlayer?: string;
  /** Consecutive stock-round passes. Optional — absent when zero. */
  srPasses?: number;
  /** Companies that left play: merged, sold, liquidated or closed. */
  takeovers?: { company: string; by?: string }[];
  /** 1846 corporations taken out of the game at setup. */
  removedCorps?: string[];
  /** Current phase: '4H' to '16H' in 1849, '2' to '9' in 1860. */
  phase?: string;
  /** 1849 and 1860: optional rules, false when off. */
  options?: Record<string, boolean>;
  /** 1849: order in which companies may start. Absent when the players track it themselves. */
  startOrder?: string[];
  /** 1849: number of E-tokens sold in all (0 omitted). */
  eTokenSold?: number;
  /** The bank ran out: the game ends after this set of operating rounds. */
  bankBroken?: boolean;
  /** 1862: the LNER has formed. */
  lnerFormed?: boolean;
  /** 1860: the opening auction is over. */
  auctionOver?: boolean;
  /** 1860: companies of layers 1 to this one may start. */
  openLayer?: number;
  /** 1860: holder of the priority deal at the start of the stock round. */
  dealCard?: string;
  /** 1860: new trains sold, by type. */
  trainsSold?: Record<string, number>;
  /** 1860: returned trains the bank sells again. */
  bankTrains?: string[];
  /** 1860: operating rounds in this set. */
  orsInSet?: number;
  /** 1860: stock round number in which the Southern Railway formed. */
  southernRound?: number;
  /** 1860: the railways are nationalised. */
  nationalised?: boolean;
}

/** One company's turn in an operating round, as tracked for the map. */
export interface MapTurn {
  round: number;
  or: number;
  company: string;
  /** Track recorded, or confirmed that none was laid. */
  entered: boolean;
}

export interface TileStop {
  kind?: 'city' | 'town' | 'halt' | 'offboard';
  revenue?: string;
  slots?: number;
  edges?: number[];
  /** Narrow-gauge edges joined to the stop. */
  narrow?: number[];
  /** Dual-gauge edges joined to the stop. */
  dual?: number[];
  /** Offboards in one group are one place (1862 regions and London). */
  group?: string;
}

export interface Tile {
  id?: string;
  color: string;
  count?: number;
  kind?: 'city' | 'town' | 'halt' | 'offboard';
  revenue?: string;
  slots?: number;
  label?: string;
  /** Edges joined to the stop, clockwise from the bottom side (lower left when the map is pointy). */
  edges?: number[];
  /** Narrow-gauge edges joined to the stop. */
  narrow?: number[];
  /** Dual-gauge edges joined to the stop. */
  dual?: number[];
  /** Offboards in one group are one place (1862 regions and London). */
  group?: string;
  /** Further stops on the same tile (OO, New York, double towns, Chicago). */
  more?: TileStop[];
  /** Pairs of stops joined by track inside the tile (1860). */
  joins?: [number, number][];
  /** May only be laid unturned (1860). */
  fixed?: boolean;
  /** Only for this hex, where it replaces the ordinary tiles. */
  hex?: string;
  /** Special tile: 'city' replaces a city, 'any' goes on any empty space. */
  fits?: 'city' | 'any';
  /** Edges joined to each other. */
  paths?: [number, number][];
  /** Narrow-gauge paths. */
  narrowPaths?: [number, number][];
  /** Dual-gauge paths. */
  dualPaths?: [number, number][];
  port?: boolean;
  /** Number printed at this end for 1846's east-west bonus. */
  ew?: number;
}

export interface EdgeCost {
  edge: number;
  cost: number;
}

export interface MapHex {
  coord: string;
  name?: string;
  cost?: number;
  port?: boolean;
  /** Number of port symbols printed on the hex. */
  ports?: number;
  /** Hexes with the same group are one place (Mexico) or one route group. */
  group?: string;
  /** Edges where track does not connect to the neighbour. */
  closed?: number[];
  /** Border costs shown as small numbers on the edge. */
  costs?: EdgeCost[];
  /** Number printed at a 1846 east-west end. */
  ew?: number;
  /** Stop doubled by an 1849 E-train. */
  double?: boolean;
  tile: Tile;
}

export interface MapDef {
  /** Hexes have a corner on top. */
  pointy?: boolean;
  /** Numbers are on the x axis and letters on the y axis (1849). */
  swapAxes?: boolean;
  tiles: Tile[];
  hexes: MapHex[];
  /** Company → home hex; empty when homes are chosen during the game. */
  homes: Record<string, string>;
  /** Company → stop on the home hex where its home station sits. */
  homeStop?: Record<string, number>;
  trains: Train[];
  /** Value tokens for the red areas. */
  values?: string[];
  /** Starting tiles of the possible metropolises. */
  metros?: Record<string, Placed>;
  /** Private companies that change how trains run. */
  powers?: string[];
  /** Values that can be added as hex bonuses. */
  bonusValues?: string[];
  /** Trains count hex edges (1849) instead of stops. */
  edgeCost?: boolean;
  /** A route that uses a port needs at least this many stops. */
  portMinStops?: number;
  /** Hex reset by the quake button after its train is newest. */
  quakeHex?: string;
  quakeTrain?: string;
  /** Group → most routes that may end there. */
  limitedGroups?: Record<string, number>;
  /** 1862's joint solver: routes may share track and stops, local routes earn a subsidy. */
  jointRoutes?: boolean;
  /** 1860's solver: large stations, small stations and halts; halts earn a subsidy, trains can be leased. */
  haltRoutes?: boolean;
  /** Trains, leases and the stage of the game come from the tracker and are not edited here (1860). */
  fromGame?: boolean;
  /** Offboard group that needs the London rail link power (1862). */
  londonGroup?: string;
  /** Map-specific tile rules ("1860" or "1862"). */
  upgradeMode?: string;
  /** Cities whose label may change on upgrade at one hex (1862). */
  labelChanges?: { hex: string; from: string; to: string }[];
  /** Most trains one company can be given on the map page. */
  maxTrains?: number;
}

/** A kind of train, listed from the first to the last. */
export interface Train {
  name: string;
  stops?: number;
  /** Small stations and halts an 1860 train may call at besides `stops` large ones. */
  small?: number;
  visit?: number;
  pay?: number;
  distance?: number;
  double?: 'narrow' | 'broad';
  noNarrow?: boolean;
  doubleStops?: boolean;
  /** The train whose first purchase removes this one. */
  rusts?: string;
  /** Becomes obsolete (runs once more) when this train is bought. */
  obsolete?: string;
  step?: number;
  /** Runs once more after rusting. */
  lingers?: boolean;
  /** The Pullman car. */
  car?: boolean;
  /** Ends company hex bonuses when this train is newest. */
  endsBonuses?: boolean;
  /** Tile colours that may be laid when this train is newest. */
  colors?: string[];
  /** 1862 train kind. */
  kind?: 'freight' | 'local' | 'express';
  /** 1862 train letter A-H (phase and rust group). */
  letter?: string;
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
  /** Company → home station city moved by hand, when not on its printed city. */
  homeStops?: Record<string, number>;
  /** 1846 home cities that do not follow the company's float; 'removed' is a face-down token. */
  homes?: Record<string, 'station' | 'removed' | 'free'>;
  /** Later stage of an 1860 game. */
  era?: 'southern' | 'british';
  /** No more track and bases are built (1860). */
  tracksClosed?: boolean;
  /** Insolvent company → the train it leases (1860). */
  leases?: Record<string, string>;
}

/** A token that adds to every train through its hex, or only to one company's. */
export interface Bonus {
  value: string;
  company?: string;
}

/** One train's run. `from` and `to` are edges, -1 for the hex's stop, or -10 - n for its stop n when joined to another one. */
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
  /** Earned the 1846 Mail Contract. */
  mail?: boolean;
  /** 1862 local route or 1860 halt subsidy, paid to the treasury. */
  subsidy?: number;
  /** Small stations and halts passed without calling (1860). */
  passed?: string[];
}

export interface Routes {
  company: string;
  total: number;
  /** 1860 and 1862 dividend revenue (total minus subsidy). */
  revenue?: number;
  /** 1860 halt or 1862 local subsidy paid to the treasury. */
  subsidy?: number;
  /** Run with a leased train: the company keeps the revenue (1860). */
  leased?: boolean;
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
  op: 'tile' | 'token' | 'train' | 'newest' | 'value' | 'bonus' | 'power' | 'turn' | 'quake';
  value?: string;
  /** Station in the hex's second city. */
  second?: boolean;
  /** Station in the hex's Stop-th city (0-based). */
  stop?: number;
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
