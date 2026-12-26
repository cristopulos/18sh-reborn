/**
 * Round-label formatting shared by the dashboard header, the phone bar and the
 * LogPanel separators.
 *
 * Backend round types are the 18xx short codes: SR, OR, AR and (18USA) MA. The
 * named 18USA rounds are spelled out, never shown as bare tickers:
 *  - MA → "M&A" (so it reads as a round name, not a share ticker),
 *  - AR → "Acquisition".
 */
import type { GameState } from './types';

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

/** The current round as the header and the phone bar show it; '' without a game. */
export function currentRoundLabel(state: GameState | null): string {
  if (!state) return '';
  // Named 18USA rounds are spelled out and always spaced: "M&A 3", "Acquisition 2".
  if (state.round === 'MA' || state.round === 'AR') {
    return `${roundTypeLabel(state.round)} ${state.roundNumber}`;
  }
  // 18USA-style sub-round counter present → "OR 3.2" / "SR 3"; legacy payloads keep the old format.
  if (state.orNumber != null) {
    return state.round === 'OR'
      ? `OR ${state.roundNumber}.${state.orNumber}`
      : `${roundTypeLabel(state.round)} ${state.roundNumber}`;
  }
  return `${roundTypeLabel(state.round)}${state.roundNumber}`;
}
