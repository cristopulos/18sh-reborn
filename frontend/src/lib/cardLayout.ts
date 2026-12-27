// cardLayout.ts - how high the rows of the companies table are.

/** Title, column names and padding of the companies panel. */
const CHROME = 52;
const BIG_CHROME = 64;

/** Still one line of type that can be read on a laptop. */
const MIN_ROW = 16;

export interface RowRoom {
  /** Height of the centre column, shared with the market. */
  columnHeight: number;
  /** Rows of prices on the market; 0 when the game has none. */
  marketRows: number;
  /** A big screen with the large type (`app.css`). */
  big: boolean;
  /** Height of the line that explains the short signs; 0 without it. */
  legend: number;
}

/**
 * One row per company, all of them always on screen. Up to about thirteen
 * companies get the full row; with more the rows get lower and the type
 * follows (CompanyCard). The table never takes more than its share of the
 * column, and a short table leaves the rest to the market.
 */
export function companyRowHeight(count: number, room: RowRoom): number {
  const max = room.big ? 37 : 30;
  if (count === 0 || room.columnHeight <= 0) return max;
  // A printed grid market has its own number of rows to fit.
  const share = room.marketRows === 0 ? 1 : room.marketRows > 1 ? 0.47 : 0.57;
  const height = room.columnHeight * share - (room.big ? BIG_CHROME : CHROME) - room.legend;
  return Math.max(MIN_ROW, Math.min(max, Math.floor((height / count) * 2) / 2));
}
