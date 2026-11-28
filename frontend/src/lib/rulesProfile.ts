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
import type { RulesProfile } from './types';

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
  | 'ignore-one-sale';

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
};

const ZONE_TITLES: Record<Exclude<ZoneKind, ''>, string> = {
  par: 'Companies can par here',
  safe: 'Safe cell — companies cannot par here',
  close: 'Close cell — the price is close to collapsing',
  liquidation: 'Liquidation cell',
  acquisition: 'Acquisition cell',
  endgame: 'Game-ending cell — hitting this price ends the game',
  'ignore-one-sale': 'First share sold here does not move the price',
};

export function zoneLabel(zone: ZoneKind): string {
  return zone ? ZONE_LABELS[zone] : '';
}

export function zoneTitle(zone: ZoneKind): string {
  return zone ? ZONE_TITLES[zone] : '';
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

/**
 * Market price formatting: suffix after the value (18xx.games convention),
 * e.g. 100¥ / 340£. With no symbol the value stays a plain number.
 */
export function formatMarketPrice(value: number, symbol: string): string {
  const suffix = symbol.trim();
  return suffix ? `${value.toLocaleString()}${suffix}` : value.toLocaleString();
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
  phases: 'Phases',
};

const FEATURE_TITLES: Record<string, string> = {
  loans: 'Companies can borrow from the shared loan pool',
  ma: 'Mergers and acquisitions (including share conversions) are in play',
  liquidation: 'Companies can be liquidated when they cannot pay',
  shorts: 'Players can take short positions',
  phases: 'Train-less phase counter runs the game clock',
};

const FEATURE_RANK: Record<string, number> = {
  loans: 1,
  ma: 2,
  liquidation: 3,
  shorts: 4,
  phases: 6,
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
      badge: 'by phase',
      title:
        'Certificates held / 1846 limit — the limit depends on the current phase and the number of corporations in play',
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

function floatFact(profile: RulesProfile): RuleFact | null {
  switch ((profile.floatMode ?? '').toLowerCase()) {
    case 'full':
      return {
        key: 'float',
        label: 'Full cap',
        title:
          'Full capitalization — the company floats at 60% sold and its treasury receives 10× par',
      };
    case 'incremental':
      return {
        key: 'float',
        label: 'Incremental cap',
        title:
          'Incremental capitalization — the company floats at 60% sold; treasury shares are issued as they are bought',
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
