// stores.ts - Svelte stores for game state

import { writable, derived } from 'svelte/store';
import type { GameState, PlayerValue } from './types';

export const gameState = writable<GameState | null>(null);
export const connectionStatus = writable<'connecting' | 'connected' | 'disconnected' | 'error'>('connecting');
export const errorMessage = writable<string>('');
export const gamesList = writable<string[]>([]);

export const playerValues = derived(gameState, ($state) => {
  if (!$state) return [];

  const values: PlayerValue[] = [];

  for (const [name, player] of Object.entries($state.players)) {
    let shareValue = 0;

    for (const share of $state.shares) {
      if (share.owner === name) {
        const company = $state.companies[share.company];
        if (company) {
          shareValue += company.value * share.count;
        }
      }
    }

    values.push({
      name,
      cash: player.cash,
      shares: shareValue,
      total: player.cash + shareValue,
    });
  }

  return values.sort((a, b) => b.total - a.total);
});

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

// Auction-related derived stores

export const auctionActive = derived(gameState, ($state) => {
  return $state?.auction?.active ?? false;
});

export const auctionPaused = derived(gameState, ($state) => {
  return $state?.auction?.status === 'paused';
});

export const auctionCurrentPlayer = derived(gameState, ($state) => {
  if (!$state?.auction?.active || !$state.turnOrder?.length) return null;
  return $state.turnOrder[$state.auction.turnIndex] ?? null;
});

export const auctionPrivateCompanies = derived(gameState, ($state) => {
  return $state?.auction?.companies ?? [];
});

export const auctionPendingBids = derived(gameState, ($state) => {
  return $state?.auction?.bids ?? {};
});

export const auctionCommittedCash = derived(gameState, ($state) => {
  return $state?.auction?.bidderCash ?? {};
});

export const auctionCurrentOffer = derived(gameState, ($state) => {
  if (!$state?.auction?.currentOffer) return null;
  return $state.auction.companies?.find(c => c.name === $state.auction!.currentOffer) ?? null;
});
