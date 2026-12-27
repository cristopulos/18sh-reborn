/**
 * Company color mappings for different 18xx game variants.
 * Colors are based on the reference from 18sh-display.
 * Uses a softer, more muted palette for better display comfort.
 */

export interface CompanyColorEntry {
  background: string;
  text: string;
  /** Set for companies whose main color looks like another one's. */
  band?: CompanyBand;
}

/** A band in the company's second color, as on the printed tokens. */
export interface CompanyBand {
  color: string;
  kind: BandKind;
}

type BandKind = 'solid' | 'striped' | 'double';

// 1846 (and others) - default game - softer palette
const colors1846: Record<string, CompanyColorEntry> = {
  GT: { background: '#D9A066', text: '#3D3D3D' },
  PRR: { background: '#C45C5C', text: '#FFFFFF' },
  'B&O': { background: '#4A6FA5', text: '#FFFFFF' },
  B_O: { background: '#4A6FA5', text: '#FFFFFF' },
  BO: { background: '#4A6FA5', text: '#FFFFFF' },
  ERIE: { background: '#E6D96B', text: '#3D3D3D' },
  IC: { background: '#4A7C59', text: '#FFFFFF' },
  'C&O': { background: '#A8C5D9', text: '#3D3D3D' },
  C_O: { background: '#A8C5D9', text: '#3D3D3D' },
  CO: { background: '#A8C5D9', text: '#3D3D3D' },
  NYC: { background: '#3D4852', text: '#FFFFFF' },
};

// 18USA - official liveries
// Official tickers (Phase A2, U14): ATSF, B&O, C&O, DRG, GN, IC, KCS, MILW, MKT, MP,
// NYC, N&W, NP, PRR, SP, SR, SLSF, TP, UP, WP.
// Colors from tobymao/18xx g_18_usa/entities.rb (extracted 2026-11-29), CSS
// names resolved to hex; black text ink rendered as the palette's #3D3D3D.
// Must stay in sync with backend-go/internal/domain/game/rules_profile.go
// (variantPalettes["18USA"])!
const colors18USA: Record<string, CompanyColorEntry> = {
  ATSF: { background: '#7090c9', text: '#FFFFFF' },
  'B&O': { background: '#025aaa', text: '#FFFFFF' },
  'C&O': { background: '#ADD8E6', text: '#3D3D3D' },
  DRG: { background: '#A0522D', text: '#FFFFFF' },
  GN: { background: '#87CEFA', text: '#3D3D3D' },
  IC: { background: '#32763f', text: '#FFFFFF' },
  KCS: { background: '#FF0000', text: '#FFFFFF' },
  MILW: { background: '#808080', text: '#FFFFFF' },
  MKT: { background: '#018471', text: '#FFFFFF' },
  MP: { background: '#4B0082', text: '#FFFFFF' },
  NYC: { background: '#110a0c', text: '#FFFFFF' },
  'N&W': { background: '#8B0000', text: '#FFFFFF' },
  NP: { background: '#000000', text: '#FFFFFF' },
  PRR: { background: '#9ACD32', text: '#3D3D3D' },
  SP: { background: '#f48221', text: '#FFFFFF' },
  SR: { background: '#228B22', text: '#FFFFFF' },
  SLSF: { background: '#d02020', text: '#FFFFFF' },
  TP: { background: '#800080', text: '#FFFFFF' },
  UP: { background: '#FFD700', text: '#3D3D3D' },
  WP: { background: '#A52A2A', text: '#FFFFFF' },

  // Legacy aliases so existing saved games still colorize
  CO: { background: '#ADD8E6', text: '#3D3D3D' },     // → C&O
  C_O: { background: '#ADD8E6', text: '#3D3D3D' },    // → C&O
  BO: { background: '#025aaa', text: '#FFFFFF' },     // → B&O
  B_O: { background: '#025aaa', text: '#FFFFFF' },    // → B&O
  PR: { background: '#9ACD32', text: '#3D3D3D' },     // → PRR
  GNR: { background: '#87CEFA', text: '#3D3D3D' },
  GR: { background: '#87CEFA', text: '#3D3D3D' },     // → GN (engine logo spelling)
  NW: { background: '#8B0000', text: '#FFFFFF' },     // → N&W (engine logo spelling)
  'AT&SF': { background: '#7090c9', text: '#FFFFFF' }, // → ATSF (printed spelling)
  MKTR: { background: '#018471', text: '#FFFFFF' },
  SPR: { background: '#f48221', text: '#FFFFFF' },
  MPR: { background: '#4B0082', text: '#FFFFFF' },
  SLSFR: { background: '#d02020', text: '#FFFFFF' },
  WPR: { background: '#A52A2A', text: '#FFFFFF' },
  KCSR: { background: '#FF0000', text: '#FFFFFF' },
  TPR: { background: '#800080', text: '#FFFFFF' },
  UPR: { background: '#FFD700', text: '#3D3D3D' },
  NPR: { background: '#000000', text: '#FFFFFF' },
  NWR: { background: '#8B0000', text: '#FFFFFF' },
  ICR: { background: '#32763f', text: '#FFFFFF' },
};

// 18Mex - softer palette
const colors18Mex: Record<string, CompanyColorEntry> = {
  NRM: { background: '#7A9A5A', text: '#FFFFFF' },
  CPR: { background: '#B55A5A', text: '#FFFFFF' },
  PR: { background: '#E6D96B', text: '#3D3D3D' },
  MCR: { background: '#3D4852', text: '#FFFFFF' },
  MR: { background: '#8A8A8A', text: '#FFFFFF' },
  SPRM: { background: '#5A9AC0', text: '#FFFFFF' },
  TMR: { background: '#C08A5A', text: '#FFFFFF' },
  URY: { background: '#8A4A5A', text: '#FFFFFF' },
  IR: { background: '#3D4852', text: '#FFFFFF' },
  SB: { background: '#3D4852', text: '#FFFFFF' },
  SER: { background: '#3D4852', text: '#FFFFFF' },
};

// 1849 (Sicily) - softer palette
const colors1849: Record<string, CompanyColorEntry> = {
  AFG: { background: '#B86A5A', text: '#FFFFFF' },
  ATA: { background: '#5A8A5C', text: '#3D3D3D' },
  CTL: { background: '#E6D96B', text: '#3D3D3D' },
  IFT: { background: '#4A5A7A', text: '#FFFFFF' },
  RCS: { background: '#C08A6A', text: '#3D3D3D' },
  SFA: { background: '#A86A8A', text: '#3D3D3D' },
};

// 1860 (Isle of Wight) - colors of the printed companies.
// Must stay in sync with backend-go/internal/domain/game/rules_profile.go
// (variantPalettes["1860"]).
const colors1860: Record<string, CompanyColorEntry> = {
  'C&N': { background: '#00BFFF', text: '#000000' },
  IOW: { background: '#FF0000', text: '#FFFFFF' },
  IWNJ: { background: '#000000', text: '#FFFFFF' },
  FYN: { background: '#008000', text: '#FFFFFF' },
  NGSTL: { background: '#FFFF00', text: '#000000' },
  'BHI&R': { background: '#8B008B', text: '#FFFFFF' },
  'S&C': { background: '#00008B', text: '#FFFFFF' },
  'VY&SC': { background: '#9ACD32', text: '#000000' },

  // Printed spellings.
  NGStL: { background: '#FFFF00', text: '#000000' },
  VYSC: { background: '#9ACD32', text: '#000000' },
};

// 1862 - softer palette
const colors1862: Record<string, CompanyColorEntry> = {
  LH: { background: '#A8C5D9', text: '#9A4A5A' },
  NB: { background: '#B8B5A8', text: '#B06A4A' },
  WVR: { background: '#8A6A8A', text: '#C09AAA' },
  YN: { background: '#3D4842', text: '#B06A5A' },
  LE: { background: '#B05A6A', text: '#E6D96B' },
  ESR: { background: '#5A6A5C', text: '#9AB09A' },
  LD: { background: '#B86A5A', text: '#5A5A7A' },
  ECR: { background: '#4A5A7A', text: '#8A6A8A' },
  EUR: { background: '#B05A6A', text: '#8A4A6A' },
  ENR: { background: '#E6D9A8', text: '#4A8A9A' },
  FDR: { background: '#C09A7A', text: '#A84A5A' },
  NGC: { background: '#E6D9A8', text: '#4A4A3D' },
  EH: { background: '#E6E6A8', text: '#B86A5A' },
  WSTI: { background: '#8A5A7A', text: '#E6D98A' },
  NS: { background: '#A8C5D9', text: '#6A5A8A' },
  IB: { background: '#3D4842', text: '#B8B5A8' },
  NE: { background: '#B8B5A8', text: '#5A6A5C' },
  WF: { background: '#4A8A5C', text: '#B8C59A' },
  WNR: { background: '#B8A88A', text: '#A84A5A' },
  SVR: { background: '#B0A08A', text: '#5A6A5C' },
};

// 1830 - softer palette
const colors1830: Record<string, CompanyColorEntry> = {
  PRR: { background: '#4A8A5C', text: '#3D3D3D' },
  NYC: { background: '#3D4852', text: '#FFFFFF' },
  'C&O': { background: '#4A6FA5', text: '#E6D96B' },
  CO: { background: '#4A6FA5', text: '#E6D96B' },
  C_O: { background: '#4A6FA5', text: '#E6D96B' },
  'B&O': { background: '#4A6FA5', text: '#FFFFFF' },
  BO: { background: '#4A6FA5', text: '#FFFFFF' },
  B_O: { background: '#4A6FA5', text: '#FFFFFF' },
  CPR: { background: '#A05060', text: '#E6D96B' },
  NYNH: { background: '#8A4A4A', text: '#FFFFFF' },
  NNH: { background: '#8A4A4A', text: '#FFFFFF' },
  'B&M': { background: '#9AB85A', text: '#3D3D3D' },
  ERIE: { background: '#E6D96B', text: '#3D3D3D' },
};

// 1889 Shikkoku - official livery colors.
// Must stay in sync with backend-go/internal/domain/game/rules_profile.go
// (variantPalettes["1889 Shikkoku"]).
const colors1889: Record<string, CompanyColorEntry> = {
  // Official tickers: AR Awa, IR Iyo, SR Sanuki, KO Takamatsu & Kotohira,
  // TR Tosa Electric, KU Tosa Kuroshio, UR Uwajima.
  AR: { background: '#37383A', text: '#FFFFFF' },
  IR: { background: '#F48221', text: '#3D3D3D' },
  SR: { background: '#76A042', text: '#FFFFFF' },
  KO: { background: '#D81E3E', text: '#FFFFFF' },
  TR: { background: '#00A993', text: '#3D3D3D' },
  KU: { background: '#0189D1', text: '#FFFFFF' },
  UR: { background: '#6F533E', text: '#FFFFFF' },

  // Legacy aliases from the pre-promotion palette (old saves).
  SAN: { background: '#76A042', text: '#FFFFFF' },
  IYO: { background: '#F48221', text: '#3D3D3D' },
  TAKA: { background: '#D81E3E', text: '#FFFFFF' },
  TER: { background: '#00A993', text: '#3D3D3D' },
  TKR: { background: '#0189D1', text: '#FFFFFF' },
  AWA: { background: '#37383A', text: '#FFFFFF' },
  UWA: { background: '#6F533E', text: '#FFFFFF' },
};

// Export all color maps
export const companyColorMaps: Record<string, Record<string, CompanyColorEntry>> = {
  '1846': colors1846,
  '18USA': colors18USA,
  '18Mex': colors18Mex,
  '1849': colors1849,
  '1860': colors1860,
  '1862': colors1862,
  '1830': colors1830,
  '1889 Shikkoku': colors1889,
};

// Default fallback colors - softer
const defaultColors: CompanyColorEntry = {
  background: '#E8E8E8',
  text: '#4A4A4A',
};

/**
 * Get color mapping for a specific company in a specific game variant.
 * @param variant - The game variant (e.g., '1846', '18USA')
 * @param companyName - The company abbreviation (e.g., 'PRR', 'B&O')
 * @returns CompanyColorEntry or null if not found
 */
export function getCompanyColor(
  variant: string,
  companyName: string
): CompanyColorEntry | null {
  const variantMap = companyColorMaps[variant];
  if (!variantMap) {
    return null;
  }

  // Try exact match first
  if (variantMap[companyName]) {
    return variantMap[companyName];
  }

  // Try normalized name (uppercase)
  const normalizedName = companyName.toUpperCase();
  if (variantMap[normalizedName]) {
    return variantMap[normalizedName];
  }

  return null;
}

/**
 * Get all company colors for a specific game variant.
 * @param variant - The game variant
 * @returns Record of company name to color entry, or empty object if variant not found
 */
export function getCompanyColors(variant: string): Record<string, CompanyColorEntry> {
  return companyColorMaps[variant] || {};
}

/**
 * Get the default fallback colors for unknown companies.
 */
export function getDefaultColors(): CompanyColorEntry {
  return { ...defaultColors };
}

/** Minimal shape needed to resolve a company's display colors. */
export interface CompanyColorInput {
  color?: string;
  textColor?: string;
}

function normalizeHex(value: string): string {
  return value.trim().replace(/^#?/, '#');
}

function isUsableHex(value: unknown): value is string {
  return typeof value === 'string' && /^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/i.test(normalizeHex(value));
}

/** Sane fallback for row/card tinting when a color is missing or malformed. */
const fallbackTintHex = '#888888';

/**
 * Convert a hex color into an `rgba(r, g, b, alpha)` background string.
 *
 * Validates the hex format first (3- or 6-digit, optional leading '#') and
 * falls back to a sane default for anything else — the previous inline copies
 * of this helper produced `rgba(NaN, …)` for non-6-digit values.
 */
export function hexToRgbaBackground(hexColor: string | null | undefined, alpha = 0.15): string {
  const toRgb = (hex: string): [number, number, number] => {
    let h = hex.slice(1);
    if (h.length === 3) h = h.split('').map((c) => c + c).join('');
    return [
      parseInt(h.slice(0, 2), 16),
      parseInt(h.slice(2, 4), 16),
      parseInt(h.slice(4, 6), 16),
    ];
  };

  const raw = typeof hexColor === 'string' ? normalizeHex(hexColor) : '';
  const [r, g, b] = toRgb(isUsableHex(raw) ? raw : fallbackTintHex);
  return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

/**
 * Pick a readable text color for a background hex (WCAG-ish luminance).
 * Dark ink matches the palette's '#3D3D3D', light ink is white.
 */
export function contrastText(backgroundHex: string): string {
  if (!isUsableHex(backgroundHex)) return defaultColors.text;
  let hex = normalizeHex(backgroundHex).slice(1);
  if (hex.length === 3) {
    hex = hex.split('').map((c) => c + c).join('');
  }
  const r = parseInt(hex.slice(0, 2), 16) / 255;
  const g = parseInt(hex.slice(2, 4), 16) / 255;
  const b = parseInt(hex.slice(4, 6), 16) / 255;
  const luminance = 0.299 * r + 0.587 * g + 0.114 * b;
  return luminance > 0.6 ? '#3D3D3D' : '#FFFFFF';
}

/** WCAG contrast ratio of two hex colors. */
function contrast(a: string, b: string): number {
  const [light, dark] = [a, b]
    .map((hex) => {
      const digits = normalizeHex(hex).slice(1).replace(/^(.)(.)(.)$/, '$1$1$2$2$3$3');
      const [r, g, blue] = [0, 2, 4].map((at) => {
        const c = parseInt(digits.slice(at, at + 2), 16) / 255;
        return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
      });
      return 0.2126 * r + 0.7152 * g + 0.0722 * blue;
    })
    .sort((x, y) => y - x);
  return (light + 0.05) / (dark + 0.05);
}

/**
 * Companies that share (nearly) the same main color. The colors stay as
 * printed; each company in a group gets a differently drawn band in its
 * second color, the color of its letters.
 */
const BANDS: Record<string, Record<string, BandKind>> = {
  '1830': {
    'B&O': 'solid', BO: 'solid', B_O: 'solid',
    'C&O': 'striped', CO: 'striped', C_O: 'striped',
  },
  '1860': { IWNJ: 'solid', 'S&C': 'striped' },
  '1862': {
    LH: 'solid', NS: 'striped',
    NB: 'solid', NE: 'striped',
    LE: 'striped', EUR: 'solid',
    YN: 'solid', IB: 'striped',
    ENR: 'solid', NGC: 'striped', EH: 'double',
    WNR: 'solid', SVR: 'striped',
  },
  '18USA': { NYC: 'solid', NP: 'striped', NPR: 'striped' },
  '18Mex': { IR: 'solid', SB: 'striped', SER: 'double' },
};

function mix(from: string, to: string, share: number): string {
  const parts = (hex: string) => {
    const digits = normalizeHex(hex).slice(1).replace(/^(.)(.)(.)$/, '$1$1$2$2$3$3');
    return [0, 2, 4].map((at) => parseInt(digits.slice(at, at + 2), 16));
  };
  const target = parts(to);
  return `#${parts(from)
    .map((c, i) => Math.round(c + (target[i] - c) * share).toString(16).padStart(2, '0'))
    .join('')}`;
}

const READABLE = 4.5;
/** Enough for black or white letters that cannot get any darker or lighter. */
const ACCEPTABLE = 3.5;

/**
 * The text color itself when it can be read on the background, else the
 * nearest shade of it that can: light letters get lighter, dark ones darker.
 * Only when that does not help do they change sides.
 */
export function readableText(background: string, text: string): string {
  const lighter = contrast(text, '#000000') > contrast(background, '#000000');
  const [own, other] = lighter ? ['#FFFFFF', '#000000'] : ['#000000', '#FFFFFF'];
  for (const end of [own, other]) {
    for (let step = 0; step <= 20; step++) {
      const shade = step === 0 ? text : mix(text, end, step / 20);
      if (contrast(background, shade) >= READABLE) return shade;
    }
    if (contrast(background, end) >= ACCEPTABLE) return end;
  }
  return own;
}

/**
 * Resolve a company's display colors.
 *
 * The backend now assigns colors from the variant rules profile and broadcasts
 * them on the company (`color` / `textColor`); those win when present. Old
 * payloads omit both, so the local variant palette remains the fallback.
 */
export function resolveCompanyColors(
  variant: string,
  companyName: string,
  company?: CompanyColorInput | null
): CompanyColorEntry {
  const printed = getCompanyColor(variant, companyName);
  const fallback = printed ?? defaultColors;
  const rawBackground = company?.color;
  const rawText = company?.textColor;
  const hasBackground = isUsableHex(rawBackground);
  const background = hasBackground ? normalizeHex(rawBackground) : fallback.background;
  const second = isUsableHex(rawText)
    ? normalizeHex(rawText)
    : hasBackground
      ? contrastText(background)
      : fallback.text;
  const text = readableText(background, second);

  const kind = BANDS[variant]?.[companyName.toUpperCase()];
  // A color set by hand no longer looks like the other company's.
  if (!kind || background.toLowerCase() !== printed?.background.toLowerCase()) return { background, text };
  return { background, text, band: { kind, color: contrast(background, second) >= 2 ? second : text } };
}

/** Inline style of a chip, card or button in the company's colors. `--band` is the width to keep free. */
export function companyStyle({ background, text, band }: CompanyColorEntry, width = 6): string {
  const base = `background-color: ${background}; color: ${text};`;
  if (!band) return base;
  const third = width / 3;
  const image = {
    solid: `linear-gradient(${band.color}, ${band.color})`,
    striped: `repeating-linear-gradient(180deg, ${band.color} 0 ${width / 2}px, transparent 0 ${width}px)`,
    double: `linear-gradient(90deg, ${band.color} ${third}px, transparent 0 ${2 * third}px, ${band.color} 0)`,
  }[band.kind];
  return `${base} background-image: ${image}; background-size: ${width}px 100%; background-repeat: no-repeat; --band: ${width}px;`;
}

/** A player's color dark enough for their name on the light tables. */
export function playerInk(color: string): string {
  return readableText('#e4e8eb', isUsableHex(color) ? normalizeHex(color) : defaultColors.text);
}

/** Inline style of a small dot: two halves for a company with a band. */
export function companyDotStyle({ background, band }: CompanyColorEntry): string {
  return band
    ? `background: linear-gradient(90deg, ${background} 50%, ${band.color} 50%);`
    : `background-color: ${background};`;
}

/**
 * Check if a game variant has color mappings defined.
 * @param variant - The game variant to check
 */
export function hasVariantColors(variant: string): boolean {
  return variant in companyColorMaps;
}
