/**
 * Round-label formatting shared by the dashboard header and the LogPanel separators.
 *
 * Backend round types are the 18xx short codes: SR, OR, AR and (18USA) MA. The
 * named 18USA rounds are spelled out, never shown as bare tickers:
 *  - MA → "M&A" (so it reads as a round name, not a share ticker),
 *  - AR → "Acquisition".
 */
export function roundTypeLabel(round: string | undefined | null): string {
  const type = (round ?? '').toUpperCase();
  if (type === 'MA') return 'M&A';
  if (type === 'AR') return 'Acquisition';
  return type;
}

/** `MA 2` → `M&A 2`, `AR 2` → `Acquisition 2`; SR/OR render as-is. */
export function formatRound(round: string | undefined | null, roundNumber: number): string {
  return `${roundTypeLabel(round)} ${roundNumber}`;
}
