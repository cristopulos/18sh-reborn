// marketSizing.ts - how large the market cells, prices and company chips are.
//
// Sizing contract (no scrolling, ever):
//  - a linear track solves its column count so the cells are as large and as
//    square as the area allows, then wraps onto exactly that many lines;
//  - a grid market keeps its printed shape and shrinks its cells to fit;
//  - on a phone a grid market keeps cells of a readable size and scrolls
//    sideways instead (the one exception to the rule above);
//  - the company chips take the room the price leaves: under each other when
//    they can be read that way, else side by side, else some of them become a
//    "+N" badge and the line above the board names everyone on that price;
//  - cells too small for any ticker show dots in the company colours.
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

/** Cell size of a grid market that scrolls sideways on a phone. */
export const SCROLL_CELL = 46;

/** Barlow Semi Condensed ExtraBold: width of a digit, times the font size. */
const DIGIT_W = 0.55;

/** Price size: `digits` is the length of the longest price on the board. */
export function priceFontSize(track: Track, digits: number): number {
  if (track.cellW === 0) return 15;
  const size = Math.min((track.cellW - 6) / (digits * DIGIT_W), track.cellH * 0.36);
  return Math.floor(Math.min(21, Math.max(9, size)));
}

export function priceFits(track: Track, digits: number, priceSize: number): boolean {
  return digits * DIGIT_W * priceSize <= track.cellW - 5;
}

/** Colour strip on top of a cell (2px), and 1px of air at the bottom. */
const CELL_EDGES = 3;
const CHIP_GAP = 1;
const CHIP_LINE = 1.1;
/** 2px beside the letters on both sides; the band is as in `companyStyle(…, 4)`. */
const CHIP_PAD = 4;
const BAND = 4;
const CHECK_W = 0.62;

const LETTERS: Record<string, number> = { I: 0.26, M: 0.65, W: 0.81, '&': 0.61 };

/** Width of a ticker, times the font size. */
function tickerWidth(name: string): number {
  return [...name].reduce((sum, letter) => sum + (LETTERS[letter] ?? 0.56), 0);
}

function chipWidth(company: PlacedCompany, size: number): number {
  return (
    (tickerWidth(company.name) + (company.done ? CHECK_W : 0)) * size +
    CHIP_PAD +
    (company.done ? 1 : 0) +
    (company.colors.band ? BAND : 0)
  );
}

export type ChipMode = 'stack' | 'wrap' | 'dots';

export interface ChipPlan {
  mode: ChipMode;
  columns: number;
  fontSize: number;
  priceSize: number;
  visible: PlacedCompany[];
  hidden: PlacedCompany[];
}

/** What the solved track leaves for the chips in one cell. */
export interface ChipRoom {
  cellW: number;
  cellH: number;
  density: MarketDensity;
  priceSize: number;
  /** Size a ticker should have before the names go side by side. */
  wanted: number;
  /** The smallest ticker that can still be read. */
  smallest: number;
  smallestPrice: number;
  /** Height of the END tag below the price. */
  tagHeight: number;
}

/**
 * The plan is computed per cell, because every cell has its own number of
 * companies. The check of a company that has operated counts as a letter, so
 * it is never the part that goes.
 */
export function planChips(placed: PlacedCompany[], room: ChipRoom): ChipPlan {
  const plan = (mode: ChipMode, fontSize: number, priceSize: number, shown = placed.length): ChipPlan => ({
    mode,
    columns: 1,
    fontSize,
    priceSize,
    visible: placed.slice(0, shown),
    hidden: placed.slice(shown),
  });

  // Before the track is measured there is nothing on screen yet.
  if (placed.length === 0 || room.cellH <= 0 || room.cellW <= 0) {
    return plan('stack', room.wanted, room.priceSize);
  }

  if (room.density === 'micro') {
    const line = 8 + 1.6;
    const columns = room.cellW >= 30 ? 3 : 2;
    const lines = Math.max(1, Math.floor((room.cellH - CELL_EDGES - room.priceSize - 1) / (line + CHIP_GAP)));
    const slots = lines * columns;
    return {
      ...plan('dots', 8, room.priceSize, placed.length <= slots ? placed.length : slots - 1),
      columns,
    };
  }

  const width = room.cellW - 2;
  const widest = (size: number) => Math.max(...placed.map((company) => chipWidth(company, size)));
  const heightFor = (price: number) => room.cellH - CELL_EDGES - price - 1 - room.tagHeight;
  const largest = Math.max(room.wanted, Math.min(16, room.priceSize * 0.8, room.cellH * 0.32));
  /** From the largest size down in half pixels, the first that passes. */
  const search = (passes: (size: number) => boolean): number => {
    for (let size = Math.floor(largest * 2) / 2; size >= room.smallest; size -= 0.5) if (passes(size)) return size;
    return 0;
  };

  const stackSize = (count: number, price: number) =>
    search((size) => widest(size) <= width && count * size * CHIP_LINE + (count - 1) * CHIP_GAP <= heightFor(price));
  const wrapSize = (price: number) =>
    search((size) => {
      let lines = 1;
      let used = 0;
      for (const company of placed) {
        const chip = chipWidth(company, size);
        if (chip > width) return false;
        if (used > 0 && used + 2 + chip > width) {
          lines++;
          used = chip;
        } else {
          used += (used > 0 ? 2 : 0) + chip;
        }
      }
      return lines * size * CHIP_LINE + (lines - 1) * CHIP_GAP <= heightFor(price);
    });

  // A crowded cell prints its price smaller before it hides anyone.
  const smallPrice = Math.min(room.priceSize, room.smallestPrice);
  const options = [
    { mode: 'stack' as const, price: room.priceSize, size: stackSize(placed.length, room.priceSize) },
    { mode: 'wrap' as const, price: room.priceSize, size: wrapSize(room.priceSize) },
    { mode: 'stack' as const, price: smallPrice, size: stackSize(placed.length, smallPrice) },
    { mode: 'wrap' as const, price: smallPrice, size: wrapSize(smallPrice) },
  ];
  const best =
    options.find((option) => option.size >= room.wanted) ??
    options.reduce((a, b) => (b.size > a.size ? b : a));
  if (best.size > 0) return plan(best.mode, best.size, best.price);

  // The last line becomes the "+N" badge when not everyone fits.
  const lines = Math.max(
    1,
    Math.floor((heightFor(smallPrice) + CHIP_GAP) / (room.smallest * CHIP_LINE + CHIP_GAP))
  );
  return plan('stack', room.smallest, smallPrice, placed.length === 1 ? 1 : Math.min(lines, placed.length) - 1);
}
