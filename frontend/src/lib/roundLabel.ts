/**
 * Round-label formatting shared by the dashboard header and the LogPanel separators.
 *
 * Backend round types are the 18xx short codes: SR, OR and (18USA) MA. MA is the
 * merger/acquisition round and is always shown as "M&A" — never "MA" — so it reads
 * as a round name rather than a ticker.
 */
export function roundTypeLabel(round: string | undefined | null): string {
  const type = (round ?? '').toUpperCase();
  if (type === 'MA') return 'M&A';
  return type;
}

/** `MA 2` → `M&A 2`; SR/OR render as-is. */
export function formatRound(round: string | undefined | null, roundNumber: number): string {
  return `${roundTypeLabel(round)} ${roundNumber}`;
}
