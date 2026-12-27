/**
 * Rules-profile presentation helpers (Phase F).
 *
 * The backend broadcasts a compact per-variant descriptor as
 * `state.rulesProfile`. Two shapes are accepted here:
 *
 *  - the planned summary (`marketType: 'linear' | 'grid' | ''`,
 *    `certRule: '18usa' | '1830' | '1846'`, `presidentRule: '60-security' | '20-cert'`,
 *    `features: ['loans','ma','liquidation','shorts']`), and
 *  - the Go engine's actual summary (`marketType: 'none' | 'linear' | 'grid'`,
 *    `certRule: 'none' | 'table' | 'fixed 6' | 'corps'`,
 *    `presidentRule: 'none' | '60%-secure' | 'president-20'`,
 *    `features: ['market','par','loans','mergers','conversions',…]`).
 *
 * Everything is optional and unknown tokens degrade to "nothing to show".
 */
import type { Company, GameState, RulesProfile } from './types';

export interface FeatureBadge {
  key: string;
  label: string;
  title: string;
}

export interface RuleFact {
  key: string;
  label: string;
  title: string;
}

// --- Market zones ---------------------------------------------------------

/** Normalized market zones. Unknown tokens normalize to '' (plain cell). */
export type ZoneKind =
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
  | 'ignore-two';

/** Long names and engine one-letter tokens both resolve. */
const ZONE_ALIASES: Record<string, ZoneKind> = {
  par: 'par',
  safe: 'safe',
  close: 'close',
  liquidation: 'liquidation',
  acquisition: 'acquisition',
  e: 'endgame',
  endgame: 'endgame',
  'end-game': 'endgame',
  end: 'endgame',
  i: 'ignore-one-sale',
  'ignore-one-sale': 'ignore-one-sale',
  ignore_one_sale: 'ignore-one-sale',
  'ignore-sale': 'ignore-one-sale',
  ignoresale: 'ignore-one-sale',
  'par-green': 'par-green',
  'par-brown': 'par-brown',
  blue: 'blue',
  repar: 'repar',
  'ignore-one': 'ignore-one',
  'ignore-two': 'ignore-two',
};

/** Normalize a raw zone token; unrecognised values stay neutral. */
export function normalizeZone(zone: unknown): ZoneKind {
  if (typeof zone !== 'string') return '';
  return ZONE_ALIASES[zone.trim().toLowerCase()] ?? '';
}

const ZONE_LABELS: Record<Exclude<ZoneKind, ''>, string> = {
  par: 'Par',
  safe: 'Safe',
  close: 'Close',
  liquidation: 'Liquidation',
  acquisition: 'Acquisition',
  endgame: 'Endgame',
  'ignore-one-sale': 'Ignore one sale',
  'par-green': 'Par from 6H',
  'par-brown': 'Par from 10H',
  blue: 'Blue zone from 16H',
  repar: 'Par, unchartered only',
  'ignore-one': 'First share sold: price stays',
  'ignore-two': 'First two sold: price stays',
};

const ZONE_TITLES: Record<Exclude<ZoneKind, ''>, string> = {
  par: 'Companies can par here',
  safe: 'Safe cell — companies cannot par here',
  close: 'Close cell — the price is close to collapsing',
  liquidation: 'Liquidation cell',
  acquisition: 'Acquisition cell',
  endgame: 'Game-ending cell — hitting this price ends the game',
  'ignore-one-sale': 'First share sold here does not move the price',
  'par-green': 'Companies can par here from phase 6H',
  'par-brown': 'Companies can par here from phase 10H',
  blue: 'Prices can only enter these cells from phase 16H',
  repar: 'Only unchartered companies can par here',
  'ignore-one': 'The first share sold here does not move the price, unless the president sells',
  'ignore-two': 'The first two shares sold here do not move the price, unless the president sells',
};

export function zoneLabel(zone: ZoneKind): string {
  return zone ? ZONE_LABELS[zone] : '';
}

export function zoneTitle(zone: ZoneKind): string {
  return zone ? ZONE_TITLES[zone] : '';
}

// --- 1849, 1860 and 1862 ----------------------------------------------------------

/** 1849 phases, in order. */
const PHASES = ['4H', '6H', '8H', '10H', '12H', '16H'];

/** The phase, or the last stage of 1860 and 1862; '' when the game has neither. */
export function stageLabel(state: GameState | null | undefined): string {
  if (state?.gameVariant === '1849' && state.phase) return `Phase ${state.phase}`;
  if (state?.gameVariant === '1862' && state.lnerFormed) return 'LNER formed';
  if (state?.gameVariant === '1860') {
    if (state.nationalised) return 'Nationalised';
    if (state.phase) return `Phase ${state.phase}`;
  }
  return '';
}

export function stageTitle(state: GameState | null | undefined): string {
  if (state?.gameVariant === '1862') {
    return 'The LNER has formed: selling no longer moves prices, and the game ends after operating round 3 of this set';
  }
  if (state?.gameVariant === '1860' && state.nationalised) {
    return 'No more stock rounds: everything is paid out, and the lowest dividends close after each round';
  }
  if (state?.gameVariant === '1860' && state.phase === '9') {
    return 'The Southern Railway has formed: no track, bases or halts from the next stock round on';
  }
  return 'Current phase';
}

/** A 1849 bond arrives as the company's one loan; its amounts are fixed. */
export const BOND = { value: 500, interest: 50, perShare: 100 };

export function hasBond(state: GameState | null | undefined, company: Company): boolean {
  return state?.gameVariant === '1849' && (company.loans ?? 0) > 0;
}

/** Who holds the last 20% certificate; '' while the company still has it. */
export function lastCertHolder(company: Company): string {
  if (!company.lastCert || company.lastCert === company.name) return '';
  return company.lastCert === 'POOL' ? 'bank pool' : company.lastCert;
}

/** How a market zone looks on the 1849, 1860 and 1862 boards. */
export interface ZoneNote {
  /** Short text in the cell and in the legend, so color is never the only sign. */
  mark: string;
  label: string;
  /** Tooltip, when the general one does not fit the game. */
  title?: string;
  /** Not open in the current phase. */
  closed?: boolean;
}

export function zoneNotes(
  state: GameState | null | undefined
): Partial<Record<ZoneKind, ZoneNote>> {
  const close: ZoneNote = { mark: '✕', label: 'Company closes' };
  const endgame: ZoneNote = { mark: 'END', label: 'Ends the game' };
  if (state?.gameVariant === '1849') {
    const now = PHASES.indexOf(state.phase ?? '');
    const from = (phase: string, what: string, openMark: string): ZoneNote =>
      now >= PHASES.indexOf(phase)
        ? { mark: openMark, label: `${what}, ${phase}: open` }
        : { mark: phase, label: `${what}, ${phase}: not yet`, closed: true };
    return {
      par: { mark: 'P', label: 'Par' },
      'par-green': from('6H', 'Par', 'P'),
      'par-brown': from('10H', 'Par', 'P'),
      blue: from('16H', 'Blue zone', '16H'),
      close,
      endgame,
    };
  }
  if (state?.gameVariant === '1860') {
    return {
      par: { mark: 'P', label: 'Par' },
      repar: {
        mark: 'R',
        label: 'Par after a bankruptcy',
        title: 'Only a company that went bankrupt can start here',
      },
      'ignore-one': {
        mark: '•',
        label: ZONE_LABELS['ignore-one'],
        title: 'The first share sold here does not move the price',
      },
      close: { mark: '✕', label: 'Bankrupt', title: 'The company goes bankrupt' },
      endgame,
    };
  }
  if (state?.gameVariant === '1862') {
    return {
      par: { mark: 'C', label: 'Par, any company' },
      repar: { mark: 'U', label: ZONE_LABELS.repar },
      'ignore-one': { mark: '•', label: ZONE_LABELS['ignore-one'] },
      'ignore-two': { mark: '••', label: ZONE_LABELS['ignore-two'] },
      close,
      endgame,
    };
  }
  return {};
}

const OPTION_BADGES: Record<string, { label: string; title: string }> = {
  bonds: { label: 'Bonds', title: 'From phase 8H each company may issue one bond of L.500' },
  tokens: { label: 'Station tokens', title: 'From phase 6H a company may buy a station token from another company' },
  electric: { label: 'E-trains', title: 'From phase 12H each company may buy one E-token' },
  fivecorps: { label: 'Five companies', title: 'Four players use only five companies' },
  lateift: { label: 'IFT later', title: 'IFT is never among the first three companies to start' },
};

const OPTION_BADGES_1860: Record<string, { label: string; title: string }> = {
  fullvalue: { label: 'Full value', title: 'Shares of a company that has not operated sell at the full price' },
  anyorder: { label: 'Any order', title: 'Companies may start in any order; only one may wait for its first turn' },
  two7: { label: 'Two 7+4', title: 'The bank has two 7+4 trains' },
  notrainlimit: { label: 'No train limit', title: 'A company may own any number of trains' },
  originallease: { label: 'Half-revenue lease', title: 'An insolvent company earns half of the normal revenue' },
  simplelease: { label: 'Fixed lease', title: 'A leased train always earns the most it can' },
};

/** The 1849 and 1860 optional rules that are on, or the 1846 corporations removed at setup. */
export function buildOptionBadges(state: GameState | null | undefined): FeatureBadge[] {
  if (state?.gameVariant === '1846' && state.removedCorps?.length) {
    const names = state.removedCorps.join(', ');
    return [{ key: 'removed', label: `Not in this game: ${names}`, title: 'Removed at setup; trains cannot run through their home cities' }];
  }
  const badges = { '1849': OPTION_BADGES, '1860': OPTION_BADGES_1860 }[state?.gameVariant ?? ''];
  if (!badges) return [];
  return Object.entries(badges)
    .filter(([key]) => state?.options?.[key])
    .map(([key, badge]) => ({ key, ...badge }));
}

export interface StartSlot {
  name: string;
  status: 'started' | 'next' | 'later';
}

/** The 1849 company order; empty once every company has started. */
export function startOrder(state: GameState | null | undefined): StartSlot[] {
  if (state?.gameVariant !== '1849') return [];
  let nextFound = false;
  const slots = (state.startOrder ?? []).map((name): StartSlot => {
    const company = state.companies?.[name];
    if (company && (company.par ?? 0) > 0 && company.status !== 'LIQUIDATED') {
      return { name, status: 'started' };
    }
    const status = nextFound ? 'later' : 'next';
    nextFound = true;
    return { name, status };
  });
  return nextFound ? slots : [];
}

// --- Currency -------------------------------------------------------------

/**
 * Per-variant currency symbol from the rules profile, trimmed; '' when the
 * payload omits it (old payloads / plain-number market cells).
 */
export function marketCurrency(profile: RulesProfile | null | undefined): string {
  const raw = profile?.currency;
  return typeof raw === 'string' ? raw.trim() : '';
}

/** Market price with the variant's currency in front, like every other amount ($82, ¥100). */
export function formatMarketPrice(value: number, symbol: string): string {
  return `${symbol.trim()}${value.toLocaleString()}`;
}

/**
 * Flags never rendered as badges:
 *  - market/par/cert limits are already spelled out by the market/cert facts;
 *  - `draft` is retired (the 1846 private draft is no longer supported), but a
 *    legacy payload may still carry it, so it stays silently ignored;
 *  - `auction` is retired too (the 1830-style private auction was removed from
 *    the engine); a stale payload must not grow a stray "Auction" chip.
 */
const HIDDEN_FEATURES = new Set(['market', 'par', 'certlimits', 'draft', 'auction', 'auctions']);

/** Feature key aliases folded into one badge. */
const FEATURE_ALIASES: Record<string, string> = {
  mergers: 'ma',
  conversion: 'ma',
  conversions: 'ma',
  m_a: 'ma',
};

const FEATURE_LABELS: Record<string, string> = {
  loans: 'Loans',
  ma: 'M&A',
  liquidation: 'Liquidation',
  shorts: 'Shorts',
};

const FEATURE_TITLES: Record<string, string> = {
  loans: 'Companies can borrow from the shared loan pool',
  ma: 'Mergers and acquisitions (including share conversions) are in play',
  liquidation: 'Companies can be liquidated when they cannot pay',
  shorts: 'Players can take short positions',
};

const FEATURE_RANK: Record<string, number> = {
  loans: 1,
  ma: 2,
  liquidation: 3,
  shorts: 4,
};

function humanize(flag: string): string {
  return flag
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .replace(/[_-]+/g, ' ')
    .replace(/^\w/, (c) => c.toUpperCase());
}

/**
 * Turn the raw `features` array into display badges.
 * Mergers/conversions collapse into one M&A badge; infrastructure flags that
 * the rule facts already spell out (market, par, cert limits) are dropped.
 */
export function buildFeatureBadges(features: unknown): FeatureBadge[] {
  if (!Array.isArray(features)) return [];

  const seen = new Set<string>();
  const badges: Array<FeatureBadge & { rank: number; order: number }> = [];

  features.forEach((raw, index) => {
    if (typeof raw !== 'string' || !raw.trim()) return;
    const lower = raw.trim().toLowerCase();
    if (HIDDEN_FEATURES.has(lower)) return;

    const key = FEATURE_ALIASES[lower] ?? lower;
    if (seen.has(key)) return;
    seen.add(key);

    badges.push({
      key,
      label: FEATURE_LABELS[key] ?? humanize(raw),
      title: FEATURE_TITLES[key] ?? 'Enabled in this variant',
      rank: FEATURE_RANK[key] ?? 99,
      order: index,
    });
  });

  return badges
    .sort((a, b) => a.rank - b.rank || a.order - b.order)
    .map(({ key, label, title }) => ({ key, label, title }));
}

export interface CertRuleHint {
  badge: string;
  title: string;
}

/**
 * Certificate-limit wording for the players table column header.
 * Prefers the variant name (unambiguous) and falls back to the rule token.
 */
export function certRuleInfo(profile: RulesProfile | null | undefined): CertRuleHint | null {
  if (!profile) return null;

  const variant = profile.variant ?? '';
  const rule = (profile.certRule ?? '').toLowerCase();

  if (variant === '18USA' || rule === '18usa') {
    return {
      badge: 'incl. privates',
      title:
        'Certificates held / 18USA limit — privates count as certificates, short positions do not, and the president certificate counts once',
    };
  }
  if (variant === '1830' || rule === '1830') {
    return {
      badge: '6 max',
      title:
        'Certificates held / 1830 limit — six certificates per player; privates count, the president certificate counts once',
    };
  }
  if (variant === '1846' || rule === '1846' || rule === 'corps') {
    return {
      badge: 'by corps',
      title:
        'Certificates held / 1846 limit — the limit depends on the number of corporations in play and the player count',
    };
  }
  if (variant === '1849') {
    return {
      badge: 'by count',
      title:
        'Certificates held / limit — 12 with 3 players, 11 with 4 (9 when four players use five companies), 9 with 5; privates count, 20% certificates count once',
    };
  }
  if (variant === '1860') {
    return {
      badge: 'by count',
      title:
        "Certificates held / limit — 32, 21 or 16 with 2, 3 or 4 players; privates count, the director's certificate counts once; no limit after the first 8+4 train",
    };
  }
  if (variant === '1862') {
    return {
      badge: 'by count',
      title:
        'Certificates held / limit — 25, 18, 13, 11, 10, 9 or 8 with 2 to 8 players; the 30% director certificate counts once; the limit changes when the LNER forms',
    };
  }
  if (rule === 'table') {
    return {
      badge: 'by count',
      title: 'Certificates held / limit — taken from the player-count table for this variant',
    };
  }
  if (rule.startsWith('fixed')) {
    return {
      badge: 'fixed',
      title: 'Certificates held / limit — a fixed limit for this variant',
    };
  }
  return null;
}

/**
 * Fallback percentages for older servers that predate the summary's
 * `floatPercent` field. New payloads always take the backend value.
 */
const LEGACY_FLOAT_PERCENT: Record<string, number> = {
  '1830': 60,
  '1846': 20,
  '1849': 20,
  '1860': 50,
  '1862': 50,
  '1889 Shikkoku': 50,
};

type RulesProfileWithFloatPercent = RulesProfile & { floatPercent?: number };

function floatFact(profile: RulesProfile): RuleFact | null {
  const embedded = (profile as RulesProfileWithFloatPercent).floatPercent;
  const percent =
    profile.variant === '18USA'
      ? 0 // 18USA floats on the president's certificate, not a raw percentage
      : typeof embedded === 'number' && embedded > 0
        ? embedded
        : (LEGACY_FLOAT_PERCENT[profile.variant ?? ''] ?? 0);
  const floats = percent
    ? `the company floats at ${percent}% sold`
    : profile.variant === '18USA'
      ? "the company floats when the president's certificate is bought"
      : 'the company floats';
  const label = percent ? `Floats at ${percent}%` : 'Floats';
  if (profile.variant === '1849') {
    return {
      key: 'float',
      label,
      title: `Incremental capitalization — ${floats}; it is paid for its shares as they are bought`,
    };
  }
  if (profile.variant === '1860') {
    return {
      key: 'float',
      label,
      title: 'Full capitalization — the company floats when players hold 50% and receives 10× par in company credits',
    };
  }
  if (profile.variant === '1862') {
    return {
      key: 'float',
      label,
      title: `Chartered: ${floats} and the bank pays it 10× par. Unchartered: ${floats} and is paid for its shares as they are bought`,
    };
  }
  switch ((profile.floatMode ?? '').toLowerCase()) {
    case 'full':
      return {
        key: 'float',
        label: 'Full cap',
        title: `Full capitalization — ${floats} and its treasury receives 10× par`,
      };
    case 'incremental':
      return {
        key: 'float',
        label: 'Incremental cap',
        title: `Incremental capitalization — ${floats}; treasury shares are issued as they are bought`,
      };
    default:
      return null;
  }
}

function marketFact(profile: RulesProfile): RuleFact {
  switch ((profile.marketType ?? '').toLowerCase()) {
    case 'linear':
      return { key: 'market', label: 'Linear market', title: 'Single-row stock market' };
    case 'grid':
      return { key: 'market', label: 'Grid market', title: 'Grid stock market (rows and columns)' };
    default:
      return {
        key: 'market',
        label: 'No market',
        title: 'Tracker mode — this game has no stock market',
      };
  }
}

function certFact(profile: RulesProfile): RuleFact | null {
  const hint = certRuleInfo(profile);
  if (!hint) return null;

  const variant = profile.variant ?? '';
  const label =
    variant === '18USA' || profile.certRule === '18usa'
      ? '18USA certs'
      : variant === '1830' || profile.certRule === '1830'
        ? '1830 certs'
        : variant === '1846' || profile.certRule === '1846' || profile.certRule === 'corps'
          ? '1846 certs'
          : 'Cert limits';

  return { key: 'certs', label, title: hint.title };
}

function presidencyFact(profile: RulesProfile): RuleFact | null {
  if (profile.variant === '1860') {
    return {
      key: 'presidency',
      label: "20% director's cert",
      title: "The director holds a 20% certificate; when nobody has two shares the company is in receivership",
    };
  }
  if (profile.variant === '1862') {
    return {
      key: 'presidency',
      label: '30% director cert',
      title: 'The president holds a 30% director certificate; without a holder of 30% the company is in receivership',
    };
  }
  switch ((profile.presidentRule ?? '').toLowerCase()) {
    case '60-security':
    case '60%-secure':
      return {
        key: 'presidency',
        label: '60% presidency',
        title: 'The president stays protected while holding the 60% security threshold',
      };
    case '20-cert':
    case 'president-20':
      return {
        key: 'presidency',
        label: '20% president cert',
        title: 'The president holds a 20% president certificate',
      };
    default:
      return null;
  }
}

/** Resolved ruleset facts shown on the right side of the rules band. */
export function buildRuleFacts(profile: RulesProfile | null | undefined): RuleFact[] {
  if (!profile) return [];
  const facts: RuleFact[] = [marketFact(profile)];
  const float = floatFact(profile);
  if (float) facts.push(float);
  const cert = certFact(profile);
  if (cert) facts.push(cert);
  const presidency = presidencyFact(profile);
  if (presidency) facts.push(presidency);
  return facts;
}
