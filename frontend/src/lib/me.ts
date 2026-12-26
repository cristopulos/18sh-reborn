/**
 * Which player this phone belongs to, remembered per game in the browser.
 *
 * null = not chosen yet, '' = "Not now", anything else = the player's name.
 * Storage can be blocked (private mode): the choice then lasts until reload.
 */
import type { GameState } from './types';

const storageKey = (game: string) => `18sh-me:${game}`;

export function loadMe(game: string): string | null {
  try {
    return localStorage.getItem(storageKey(game));
  } catch {
    return null;
  }
}

export function saveMe(game: string, name: string | null): void {
  try {
    if (name === null) localStorage.removeItem(storageKey(game));
    else localStorage.setItem(storageKey(game), name);
  } catch {
    // Nothing to do: the page keeps the choice in memory.
  }
}

/**
 * Only what the state says outright: the president of the company operating
 * now, or the stock-round pointer. Merger rounds broadcast no turn.
 */
export function isTurnOf(state: GameState | null, name: string): boolean {
  if (!state || !name || state.gameOver === true || state.players[name].bankrupt) return false;
  if (state.round === 'OR') return state.companies?.[state.activeCompany ?? '']?.president === name;
  return state.round === 'SR' && state.nextSRPlayer === name;
}
