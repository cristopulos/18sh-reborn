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

export const auctionStatusMessage = derived(gameState, ($state) => {
  return $state?.auction?.statusMessage ?? '';
});

// Get the current cheapest unsold private with no bids
export const auctionCheapestPrivate = derived(gameState, ($state) => {
  if (!$state?.auction?.active) return null;
  
  // Find first unsold company with no bids
  for (const company of $state.auction.companies) {
    if (company.owner === '' && !$state.auction!.bids[company.name]) {
      return company;
    }
  }
  return null;
});

// Get all unsold privates with their bid status
export const auctionUnsoldPrivates = derived(gameState, ($state) => {
  if (!$state?.auction?.active) return [];
  
  return $state.auction.companies
    .filter(c => c.owner === '')
    .map(c => {
      const companyBids = $state.auction!.bids[c.name] ?? [];
      const highestBid = companyBids.length > 0 
        ? Math.max(...companyBids.map(b => b.amount)) 
        : 0;
      const highestBidders = companyBids.filter(b => b.amount === highestBid).map(b => b.player);
      
      return {
        ...c,
        hasBids: companyBids.length > 0,
        highestBid,
        highestBidder: highestBidders[0] ?? '',
        isTied: highestBidders.length > 1
      };
    });
});
