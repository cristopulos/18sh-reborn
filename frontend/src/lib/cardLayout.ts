// cardLayout.ts - how many columns of company cards fit the tile, and how tall.

/**
 * Density ladder for a half-height tile.
 *
 * The corporations tile is exactly half of the centre column, so its height
 * is fixed by the viewport — the grid measures that height and derives the
 * card height from the row count instead of the other way round. Tiers are
 * tried richest-first; the first one whose minimum legible height fits the
 * tile wins, and the cards then stretch to fill the tile exactly.
 *
 *   full     ≥242px wide, 162–240px tall
 *            name + cash/income, president · secured · par chips,
 *            labelled share price / shares / revenue, loans + interest
 *   compact  ≥212px, 112–150px
 *            same fields, tighter type (labels 0.56rem, values ~1.05rem)
 *   slim     ≥180px, 78–112px
 *            line 1: name + cash · line 2: president dot+name, share price
 *            (bold), shares · line 3: revenue + loans badge, no labels
 *            (one legend line above the grid explains the value order)
 *   dense    ≥160px, 60–88px
 *            name + president dot + cash, then the three values inline and
 *            a compact loans badge — no labels, no president name
 *
 * The column count is computed here (not by `auto-fit`) so the row estimate
 * and the rendered grid can never disagree.
 */
export type CardDensity = 'full' | 'compact' | 'slim' | 'dense';

interface Tier {
  key: CardDensity;
  minWidth: number;
  minHeight: number;
  maxHeight: number;
  maxColumns: number;
}

const TIERS: Tier[] = [
  { key: 'full', minWidth: 242, minHeight: 162, maxHeight: 240, maxColumns: 4 },
  { key: 'compact', minWidth: 212, minHeight: 112, maxHeight: 150, maxColumns: 4 },
  { key: 'slim', minWidth: 180, minHeight: 78, maxHeight: 112, maxColumns: 4 },
  { key: 'dense', minWidth: 160, minHeight: 60, maxHeight: 88, maxColumns: 5 },
];

/** For the larger type of a big screen (`--type-floor` in app.css). */
const BIG_TIERS: Tier[] = [
  { key: 'full', minWidth: 226, minHeight: 166, maxHeight: 240, maxColumns: 4 },
  { key: 'compact', minWidth: 212, minHeight: 134, maxHeight: 166, maxColumns: 4 },
  { key: 'slim', minWidth: 180, minHeight: 92, maxHeight: 134, maxColumns: 4 },
  { key: 'dense', minWidth: 160, minHeight: 74, maxHeight: 104, maxColumns: 5 },
];

const GAP = 6;
// Conservative height held back for the one-line dense legend (it measures
// 10px); the slack only recentres the grid, and keeping 16 leaves every
// desktop card height exactly where it was before the phone work.
const LEGEND_HEIGHT = 16;

export interface CardLayout {
  density: CardDensity;
  columns: number;
  cardHeight: number;
}

/**
 * Lays `count` cards out in a tile of `width` × `height` px. With
 * `byWidthOnly` (phones) the height is ignored: the tile grows with the cards.
 */
export function solveCardLayout(
  count: number,
  width: number,
  height: number,
  byWidthOnly: boolean,
  big = false
): CardLayout {
  const budget = Math.max(120, (height || 0) - LEGEND_HEIGHT);

  if (count === 0 || width <= 0) {
    return { density: 'full', columns: 1, cardHeight: 172 };
  }

  if (byWidthOnly) {
    // Columns by width (1 on a phone, 2 on a tablet-width viewport), then
    // the richest tier that stays legible at the solved column width. The
    // cardHeight figure is unused there — the CSS takes auto rows.
    const columns = Math.max(
      1,
      Math.min(2, Math.floor((width + GAP) / (TIERS[0].minWidth + GAP)))
    );
    const columnWidth = (width - (columns - 1) * GAP) / columns;
    const tier = TIERS.find((t) => columnWidth >= t.minWidth) ?? TIERS[TIERS.length - 1];
    return { density: tier.key, columns, cardHeight: tier.minHeight };
  }

  for (const tier of big ? BIG_TIERS : TIERS) {
    const columns = Math.max(
      1,
      Math.min(tier.maxColumns, Math.floor((width + GAP) / (tier.minWidth + GAP)))
    );
    const rows = Math.ceil(count / columns);
    if (rows * tier.minHeight + (rows - 1) * GAP > budget) continue;

    // Stretch the cards to fill the tile, but never below the tier's legible
    // minimum and never above its maximum (a single row should not become a
    // 400px-tall card).
    const stretch = (budget - (rows - 1) * GAP) / rows;
    const cardHeight = Math.round(Math.max(tier.minHeight, Math.min(tier.maxHeight, stretch)));
    return { density: tier.key, columns, cardHeight };
  }

  // Nothing fits at the tier's preferred column count (small screen + a very
  // large roster): stay on the densest tier and add columns until the rows
  // fit the tile. Cards get narrower; the container query steps the type
  // down with them, so nothing is ever clipped.
  const densest = TIERS[TIERS.length - 1];
  const maxRows = Math.max(1, Math.floor((budget + GAP) / (densest.minHeight + GAP)));
  const columns = Math.max(1, Math.min(8, Math.ceil(count / maxRows)));
  return { density: densest.key, columns, cardHeight: densest.minHeight };
}
