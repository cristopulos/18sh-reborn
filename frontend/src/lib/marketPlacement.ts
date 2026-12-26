// marketPlacement.ts - what lies where on the stock market.

import { resolveCompanyColors, type CompanyColorEntry } from './companyColors';
import { normalizeZone, zoneNotes, type ZoneKind } from './rulesProfile';
import type { Company, GameState, MarketCell } from './types';

export interface PlacedCompany {
  name: string;
  colors: CompanyColorEntry;
  value: number;
  par: number;
  red: boolean;
  liquidated: boolean;
  done: boolean;
}

/** The broadcast board: one row for linear markets, several for grid markets. */
export function marketRows(state: GameState | null): MarketCell[][] {
  const source = state?.marketLayout?.rows;
  if (!Array.isArray(source)) return [];
  return source.map((row) => (Array.isArray(row) ? row : []));
}

export function marketZone(state: GameState | null, cell: MarketCell | null | undefined): ZoneKind {
  const zone = normalizeZone(cell?.zone);
  // Selling no longer moves any price once the LNER has formed.
  if (state?.lnerFormed && (zone === 'ignore-one' || zone === 'ignore-two')) return '';
  return zone;
}

/** The zones on this board, in legend order. */
export function zonesOnBoard(state: GameState | null, rows: MarketCell[][]): ZoneKind[] {
  const present = new Set<ZoneKind>();
  for (const row of rows) {
    for (const cell of row) {
      const zone = marketZone(state, cell);
      if (zone) present.add(zone);
    }
  }
  const order: ZoneKind[] = [
    'par',
    'par-green',
    'par-brown',
    'repar',
    'blue',
    'ignore-one',
    'ignore-two',
    'safe',
    'close',
    'liquidation',
    'acquisition',
    'endgame',
    'ignore-one-sale',
  ];
  return order.filter((zone) => present.has(zone));
}

/** Cell a company occupies, or null when it is not on the market. */
function resolveCell(rows: MarketCell[][], company: Company): { row: number; col: number } | null {
  const cell = company.marketCell;
  if (
    cell &&
    Number.isInteger(cell.row) &&
    Number.isInteger(cell.col) &&
    cell.row >= 0 &&
    cell.col >= 0 &&
    cell.row < rows.length &&
    cell.col < (rows[cell.row]?.length ?? 0)
  ) {
    return { row: cell.row, col: cell.col };
  }

  const pos = company.marketPos;
  if (typeof pos !== 'number' || pos < 0) return null;

  // Grid markets encode the position as row × 100 + col (GridPosStride).
  if (rows.length > 1 && pos >= 100) {
    const row = Math.floor(pos / 100);
    const col = pos % 100;
    if (row < rows.length && col < (rows[row]?.length ?? 0)) return { row, col };
  }

  // Linear markets carry the position as an index into the single row.
  if (rows.length > 0 && pos < (rows[0]?.length ?? 0)) {
    return { row: 0, col: pos };
  }
  return null;
}

function toPlaced(state: GameState, name: string, company: Company): PlacedCompany {
  return {
    name,
    colors: resolveCompanyColors(state.gameVariant || '1846', name, company),
    value: typeof company.value === 'number' ? company.value : 0,
    par: typeof company.par === 'number' && company.par > 0 ? company.par : 0,
    red: company.status === 'RED',
    liquidated: company.status === 'LIQUIDATED',
    done: company.done === true,
  };
}

/** Companies per cell, keyed `row:col`, alphabetical within a cell. */
export function companiesByCell(
  state: GameState | null,
  rows: MarketCell[][]
): Map<string, PlacedCompany[]> {
  const map = new Map<string, PlacedCompany[]>();
  for (const [name, company] of Object.entries(state?.companies ?? {})) {
    const at = resolveCell(rows, company);
    if (!state || !at) continue;
    const key = `${at.row}:${at.col}`;
    const list = map.get(key) ?? [];
    list.push(toPlaced(state, name, company));
    map.set(key, list);
  }

  for (const list of map.values()) list.sort((a, b) => a.name.localeCompare(b.name));
  return map;
}

/** Companies with no market cell yet — shown as a muted footer strip. */
export function companiesOffMarket(state: GameState | null, rows: MarketCell[][]): PlacedCompany[] {
  if (!state) return [];
  return Object.entries(state.companies ?? {})
    .filter(([, company]) => company.status !== 'LIQUIDATED' && resolveCell(rows, company) === null)
    .map(([name, company]) => toPlaced(state, name, company))
    .sort((a, b) => a.name.localeCompare(b.name));
}

/**
 * A linear market with a company still waiting to par: its par-able cells are
 * outlined so the table shows where it can enter.
 */
export function awaitsPar(state: GameState | null, rows: MarketCell[][]): boolean {
  const marked = Object.keys(zoneNotes(state)).length > 0;
  if (!state || rows.length !== 1 || marked) return false;
  const marketType = state.rulesProfile?.marketType ?? 'linear';
  if (marketType !== 'linear') return false;
  return Object.values(state.companies ?? {}).some(
    (company) =>
      // A liquidated company is off the market with par/price zeroed; it is
      // not waiting to par, so it must not outline the par cells.
      company.status !== 'LIQUIDATED' &&
      resolveCell(rows, company) === null &&
      !(typeof company.par === 'number' && company.par > 0)
  );
}
