// playerSummary.ts - one shared derivation of player totals for every view.
//
// PlayerList, HoldingsTable and the dashboard scoreboard all need the same
// numbers (net worth, short liability, certificates, per-player holdings).
// Keeping the math in one pure function means the compact rail and the detail
// table can never drift apart.
//
// Tolerant to both short representations: the separate `shorts` structure
// (new backend) and legacy negative `Share.count` values inside `shares`.

import { BOND, hasBond } from './rulesProfile';
import type { Company, GameState, Player } from './types';

export interface ShortDisplay {
  company: string;
  count: number;
}

export interface HoldingDisplay {
  company: string;
  count: number;
  value: number;
  /** Share of the company's shares, 0–100. */
  percentage: number;
}

export interface PlayerSummary {
  name: string;
  player: Player;
  /** Cash on hand. */
  cash: number;
  /** Share value net of short liability. */
  shareValue: number;
  /** Net worth by the variant's final scoring, from the backend — the number the ranking is built on. */
  total: number;
  shorts: ShortDisplay[];
  shortLiability: number;
  certCount: number;
  certLimit: number;
  overCertLimit: boolean;
  /** Companies held above the ownership limit. */
  overHolding: string[];
  /** Long positions only, in company order. */
  holdings: HoldingDisplay[];
  /** Market value of the long positions only (no short deduction). */
  holdingsValue: number;
}

/** What one share adds to a player's score, which can differ from its market price. */
function scoreValue(state: GameState, company: Company): number {
  if (state.gameVariant === '1860' && state.options?.fullvalue && !company.operated) return company.value;
  if (['1860', '1862'].includes(state.gameVariant) && company.trainless) return Math.floor(company.value / 2);
  if (hasBond(state, company)) return company.value - BOND.perShare;
  return company.value;
}

export function buildPlayerSummaries(state: GameState | null): PlayerSummary[] {
  if (!state?.players) return [];

  // (owner|company) pairs already carried by the `shorts` structure, so the
  // matching legacy negative share counts are not netted in a second time.
  const legacyCovered = new Set(
    (state.shorts ?? []).filter((s) => s.count > 0).map((s) => `${s.owner}|${s.company}`)
  );

  const certLimit = typeof state.certLimit === 'number' && state.certLimit > 0 ? state.certLimit : 0;

  const result: PlayerSummary[] = [];

  for (const [name, player] of Object.entries(state.players)) {
    let shareValue = 0;
    let holdingsValue = 0;
    const holdings: HoldingDisplay[] = [];

    for (const share of state.shares ?? []) {
      if (share.owner !== name) continue;
      const company = state.companies?.[share.company];
      if (!company) continue;

      const count = share.count ?? 0;

      // Legacy short positions arrive as negative counts. A legacy negative
      // count that also appears in `shorts` is skipped here — its liability is
      // subtracted below exactly once (this is the only short-dedupe path).
      if (count < 0 && legacyCovered.has(`${share.owner}|${share.company}`)) continue;

      shareValue += scoreValue(state, company) * count;

      if (count > 0) {
        const value = company.value * count;
        holdingsValue += value;
        holdings.push({
          company: share.company,
          count,
          value,
          percentage: company.shareSize > 0 ? (count / company.shareSize) * 100 : 0,
        });
      }
    }

    // Shorts from the separate `shorts` structure are liabilities; legacy
    // negative counts above already netted out.
    const shorts: ShortDisplay[] = [];
    let shortLiability = 0;
    for (const short of state.shorts ?? []) {
      if (short.owner !== name || (short.count ?? 0) <= 0) continue;
      shorts.push({ company: short.company, count: short.count });
      shortLiability += (state.companies?.[short.company]?.value ?? 0) * short.count;
    }
    // Legacy shorts (negative counts with no matching `shorts` entry) still
    // belong in the shorts column even though they already netted out.
    for (const share of state.shares ?? []) {
      if (share.owner !== name || (share.count ?? 0) >= 0) continue;
      if (legacyCovered.has(`${share.owner}|${share.company}`)) continue;
      shorts.push({ company: share.company, count: -share.count });
    }

    shareValue -= shortLiability;

    const certCount = state.certCounts?.[name] ?? 0;

    result.push({
      name,
      player,
      cash: player.cash,
      shareValue,
      total: state.netWorth?.[name] ?? player.cash + shareValue - (player.penalty ?? 0),
      shorts,
      shortLiability,
      certCount,
      certLimit,
      overCertLimit: certLimit > 0 && certCount > certLimit,
      overHolding: state.overHolding?.[name] ?? [],
      holdings,
      holdingsValue,
    });
  }

  return result.sort((a, b) => b.total - a.total);
}

export interface FinalScoreRow {
  name: string;
  netWorth: number;
  color: string;
  bankrupt: boolean;
}

/** Final scores sorted best-first; empty until the backend reports gameOver. */
export function finalStandings(state: GameState | null): FinalScoreRow[] {
  if (!state?.gameOver || !state.finalScores) return [];

  return Object.entries(state.finalScores)
    .map(([name, netWorth]) => {
      const player = state.players?.[name];
      return {
        name,
        netWorth,
        color: player?.color ?? '#888888',
        bankrupt: player?.bankrupt === true,
      };
    })
    .sort((a, b) => b.netWorth - a.netWorth);
}

/** Compact money for tiles: `$9,830`, and `—` for zero. */
export function formatMoney(currency: string, value: number): string {
  return value === 0 ? '—' : `${currency}${value.toLocaleString()}`;
}
