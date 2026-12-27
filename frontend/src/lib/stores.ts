// stores.ts - Svelte stores for game state

import { writable, derived } from 'svelte/store';
import type { GameState, JoinInfo, LogEntry } from './types';

export const gameState = writable<GameState | null>(null);
export const connectionStatus = writable<'connecting' | 'connected' | 'disconnected' | 'error'>('connecting');
export const errorMessage = writable<string>('');
/** Set by the backend's answer to a `join` request. */
export const joinInfo = writable<JoinInfo | null>(null);

// Event log — fed by the WebSocket state handler via gameState (newest last from backend).
export const logEntries = derived(gameState, ($state) => ($state?.log ?? []) as LogEntry[]);

// --- Card highlight (used by LogPanel to flash a player/company card on click) ---

export interface HighlightTarget {
  kind: 'player' | 'company';
  name: string;
}

export const highlightTarget = writable<HighlightTarget | null>(null);

let highlightTimer: ReturnType<typeof setTimeout> | undefined;

/** Flash a player or company card for a short moment. */
export function flashHighlight(kind: 'player' | 'company', name: string): void {
  highlightTarget.set({ kind, name });
  if (highlightTimer) clearTimeout(highlightTimer);
  highlightTimer = setTimeout(() => highlightTarget.set(null), 2500);
}

/** 18USA, and 1860 after nationalisation: the bank cannot run out. Other
 * variants show a bank size of 0 as "not set". */
export const bankUnlimited = derived(
  gameState,
  ($state) =>
    ($state?.gameVariant === '18USA' && $state?.bankSize === 0) || !!$state?.nationalised
);

export const bankRemaining = derived(gameState, ($state) => {
  if (!$state || $state.bankSize === 0) return 0;

  let playerCash = 0;
  for (const player of Object.values($state.players)) {
    playerCash += player.cash;
  }

  if (!$state.companyCredits) {
    for (const company of Object.values($state.companies)) {
      playerCash += company.cash;
    }
  }

  return $state.bankSize - playerCash;
});
