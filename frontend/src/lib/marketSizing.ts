// marketSizing.ts - how large the market cells, prices and company chips are.
//
// Sizing contract (no scrolling, ever):
//  - a linear track solves its column count so the cells are as large and as
//    square as the area allows, then wraps onto exactly that many lines;
//  - a grid market keeps its printed shape and shrinks its cells to fit;
//  - type size follows the solved cell: ≥56px cells use the full scale,
//    36–56px the dense scale (smaller price + ticker), below that the ticker
//    collapses to a company-colour dot.
//  - the price label keeps its solved size; the company chips take the height
//    that is left, stepping down (or into a two-column mini-grid, then a
//    "+N" badge) so a pile never crosses the cell border.
//
// `marked` boards (1849, 1860 and 1862) print a mark in every zone and have small
// cells with short tickers, so some limits differ.

import type { PlacedCompany } from './marketPlacement';

const GAP = 3;
const MIN_CELL_W = 34; // price + colour dot
const MIN_CELL_H = 34;
const MAX_CELL_H = 96;

export interface Track {
  cols: number;
  rows: number;
  cellW: number;
  cellH: number;
}

/** Fits a board of `lineCount` rows and `cells` columns into `w` × `h` px. */
export function solveTrack(lineCount: number, cells: number, w: number, h: number): Track {
  if (cells === 0 || w <= 0 || h <= 0) {
    return { cols: Math.max(1, cells), rows: Math.max(1, lineCount), cellW: 0, cellH: 0 };
  }

  // Grid markets keep their printed row/column shape.
  if (lineCount !== 1) {
    return {
      cols: cells,
      rows: lineCount,
      cellW: (w - (cells - 1) * GAP) / cells,
      cellH: Math.min(MAX_CELL_H, (h - (lineCount - 1) * GAP) / lineCount),
    };
  }

  // Linear track: pick the column count that makes the cells biggest
  // (min of width and height, height weighted slightly) while still
  // fitting vertically at the minimum readable height.
  const maxCols = Math.max(1, Math.floor((w + GAP) / (MIN_CELL_W + GAP)));
  const maxRows = Math.max(1, Math.floor((h + GAP) / (MIN_CELL_H + GAP)));
  const minCols = Math.min(cells, Math.ceil(cells / maxRows));
  const lastCol = Math.max(minCols, Math.min(cells, maxCols));

  let best: Track | null = null;
  let bestScore = -1;
  for (let cols = minCols; cols <= lastCol; cols++) {
    const lines = Math.ceil(cells / cols);
    const cellW = (w - (cols - 1) * GAP) / cols;
    const cellH = Math.min(MAX_CELL_H, (h - (lines - 1) * GAP) / lines);
    if (cellH < 16) continue;
    const score = Math.min(cellW, cellH * 1.15);
    if (score > bestScore) {
      bestScore = score;
      best = { cols, rows: lines, cellW, cellH };
    }
  }
  return best ?? { cols: 1, rows: cells, cellW: w, cellH: MIN_CELL_H };
}

export type MarketDensity = 'normal' | 'dense' | 'micro';

/** Type density follows the solved cell size. */
export function marketDensity(track: Track, marked: boolean): MarketDensity {
  if (track.cellW === 0) return 'normal';
  if (track.cellW >= 56 && track.cellH >= 40) return 'normal';
  if (track.cellW >= 36 && track.cellH >= 34) return 'dense';
  // 1849 is 16 cells wide, but its tickers have three letters: they still fit.
  if (marked && track.cellW >= 18 && track.cellH >= 24) return 'dense';
  return 'micro';
}

export function priceFontSize(track: Track, marked: boolean): number {
  if (track.cellW === 0) return 15;
  const size = Math.min(track.cellW * 0.26, track.cellH * 0.36);
  if (marked && track.cellW < 24) return 10;
  return Math.round(Math.min(19, Math.max(11, size)));
}

export function tickerFontSize(priceSize: number): number {
  return Math.round(Math.min(11.5, Math.max(8, priceSize * 0.58)));
}

export type ChipMode = 'normal' | 'compact' | 'dense' | 'dots';

export interface ChipPlan {
  mode: ChipMode;
  columns: number;
  visible: PlacedCompany[];
  hidden: PlacedCompany[];
}

/** What the solved track leaves for the chips in one cell. */
export interface ChipRoom {
  cellW: number;
  cellH: number;
  density: MarketDensity;
  priceSize: number;
  tickerSize: number;
  /** The cell carries the END tag in the flow. */
  hasEndTag: boolean;
}

const CHIP_GAP = 1;

/**
 * The price label keeps the size the track solved for it; the chips take the
 * height that is left. The plan is computed per cell (not just per count)
 * because the board solves its own cell height: three chips are comfortable
 * at 1080p and need the two-column mini-grid at 768p.
 */
export function planChips(placed: PlacedCompany[], room: ChipRoom): ChipPlan {
  const all = (mode: ChipMode, columns = 1): ChipPlan => ({
    mode,
    columns,
    visible: placed,
    hidden: [],
  });

  if (placed.length === 0) return all('normal');
  // Before the track is measured there is nothing on screen yet; render the
  // calm layout instead of a flash of the overflow badge.
  if (room.cellH <= 0 || room.cellW <= 0) return all('normal');

  // Cell borders (2) + vertical padding (0.1rem × 2 ≈ 3) + the flex gap
  // between the price and the chips (2). Endgame cells also carry the END
  // tag in the flow.
  const tag = room.hasEndTag ? 9 : 0;
  const avail = room.cellH - 2 - 3 - room.priceSize - 2 - tag;

  const rowCount = (count: number, columns: number) => Math.ceil(count / columns);
  const fits = (count: number, line: number, columns: number) => {
    const rows = rowCount(count, columns);
    return rows * line + (rows - 1) * CHIP_GAP <= avail;
  };
  const overflow = (mode: ChipMode, columns: number, line: number): ChipPlan => {
    const rowsFit = Math.max(0, Math.floor((avail + CHIP_GAP) / (line + CHIP_GAP)));
    const slots = rowsFit * columns;
    // One slot in the last row becomes the "+N" badge.
    const visibleCount = Math.max(0, Math.min(placed.length, slots - 1));
    return {
      mode,
      columns,
      visible: placed.slice(0, visibleCount),
      hidden: placed.slice(visibleCount),
    };
  };

  if (room.density === 'micro') {
    // Dot chips: an 8px dot plus 0.05rem padding each side.
    const line = 8 + 1.6;
    const columns = room.cellW >= 30 ? 3 : 2;
    if (fits(placed.length, line, columns)) return all('dots', columns);
    return overflow('dots', columns, line);
  }

  const normalLine = room.tickerSize * 1.2 + 0.7;
  const compactLine = room.tickerSize * 0.86 * 1.1;

  if (fits(placed.length, normalLine, 1)) return all('normal');
  if (fits(placed.length, compactLine, 1)) return all('compact');
  if (fits(placed.length, compactLine, 2)) return all('dense', 2);

  // Even the mini-grid cannot hold the pile: keep the full list in the badge
  // tooltip. The company cards and the portfolio still show every holding.
  return overflow('dense', 2, compactLine);
}
