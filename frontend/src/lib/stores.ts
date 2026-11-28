// stores.ts - Svelte stores for game state

import { writable, derived } from 'svelte/store';
import type { GameState, LogEntry } from './types';

export const gameState = writable<GameState | null>(null);
export const connectionStatus = writable<'connecting' | 'connected' | 'disconnected' | 'error'>('connecting');
export const errorMessage = writable<string>('');
export const gamesList = writable<string[]>([]);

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

// --- Short positions ---
// Tolerant to both representations: a separate `shorts: Share[]` structure (new backend)
// or legacy negative Share.count values inside `shares`.

export interface ShortPosition {
  player: string;
  company: string;
  count: number; // always positive
}

export const playerShorts = derived(gameState, ($state) => collectShortPositions($state));

// Total short liability (count × current value) per player, from the separate
// `shorts` structure only. Legacy negative counts inside `shares` already net
// into the share value, so they must not be subtracted again here.
export const playerShortLiability = derived(gameState, ($state): Record<string, number> => {
  const liability: Record<string, number> = {};
  for (const s of $state?.shorts ?? []) {
    if (s.count <= 0 || !$state?.players?.[s.owner]) continue;
    const value = $state.companies?.[s.company]?.value ?? 0;
    liability[s.owner] = (liability[s.owner] ?? 0) + value * s.count;
  }
  return liability;
});

function collectShortPositions($state: GameState | null): ShortPosition[] {
  if (!$state) return [];

  const key = (owner: string, company: string) => `${owner}|${company}`;
  const totals = new Map<string, ShortPosition>();
  const legacyCovered = new Set<string>();

  const addShort = (owner: string, company: string, count: number) => {
    if (!owner || count <= 0) return;
    const k = key(owner, company);
    const existing = totals.get(k);
    if (existing) existing.count += count;
    else totals.set(k, { player: owner, company, count });
  };

  // New representation: separate shorts array.
  for (const s of $state.shorts ?? []) {
    if (s.count > 0) {
      addShort(s.owner, s.company, s.count);
      // Remember coverage so a matching legacy negative count is not double-counted
      // (backend migration should have removed those, but stay tolerant).
      legacyCovered.add(key(s.owner, s.company));
    }
  }

  // Legacy representation: negative counts inside shares.
  for (const s of $state.shares ?? []) {
    if (s.count < 0 && !legacyCovered.has(key(s.owner, s.company))) {
      addShort(s.owner, s.company, -s.count);
    }
  }

  return [...totals.values()].filter((p) => {
    // Only count shorts for known players (companies can't short in this game's rules).
    return !!$state.players[p.player];
  });
}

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
