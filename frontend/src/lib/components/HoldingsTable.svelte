<script lang="ts">
  import { gameState } from '../stores';

  // Convert hex color to rgba background with 15% opacity
  function getBackgroundColor(hexColor: string): string {
    // Parse hex color
    const r = parseInt(hexColor.slice(1, 3), 16);
    const g = parseInt(hexColor.slice(3, 5), 16);
    const b = parseInt(hexColor.slice(5, 7), 16);
    return `rgba(${r}, ${g}, ${b}, 0.15)`;
  }

  interface PlayerHolding {
    company: string;
    count: number;
    percentage: number;
    value: number;
  }

  interface PlayerCard {
    name: string;
    holdings: PlayerHolding[];
    totalValue: number;
  }

  let playerCards = $derived.by(() => {
    const state = $gameState;
    if (!state) return [];

    const playerNames = Object.keys(state.players);
    const cards: PlayerCard[] = [];

    for (const playerName of playerNames) {
      const holdings: PlayerHolding[] = [];
      let totalValue = 0;

      for (const share of state.shares) {
        // Only include if owner is a player (not company, not POOL)
        if (share.owner === playerName) {
          const company = state.companies[share.company];
          if (company) {
            const value = share.count * company.value;
            holdings.push({
              company: share.company,
              count: share.count,
              percentage: Math.abs(share.count) / company.shareSize * 100,
              value,
            });
            totalValue += value;
          }
        }
      }

      cards.push({ name: playerName, holdings, totalValue });
    }

    // Sort by total value descending
    return cards.sort((a, b) => b.totalValue - a.totalValue);
  });

  let currency = $derived($gameState?.currency ?? '$');
</script>

<div class="holdings-strip">
  {#each playerCards as card}
    {@const playerColor = $gameState?.players[card.name]?.color || '#888888'}
    {@const bgColor = getBackgroundColor(playerColor)}
    <div class="player-card" style="border-top: 4px solid {playerColor};">
      <div class="card-header" style="background-color: {bgColor};">
        <h3 style="color: {playerColor};">{card.name}</h3>
        <span class="total-value" style="color: {playerColor};">
          {currency}{card.totalValue.toLocaleString()}
        </span>
      </div>
      
      <div class="holdings-list">
        {#if card.holdings.length === 0}
          <p class="no-shares">No Shares</p>
        {:else}
          {#each card.holdings as holding}
            <div class="holding-row" class:short={holding.count < 0}>
              <span class="company">{holding.company}</span>
              <span class="count">{holding.count > 0 ? '+' : ''}{holding.count}</span>
              <span class="pct">{holding.percentage.toFixed(0)}%</span>
              <span class="value">{currency}{holding.value.toLocaleString()}</span>
            </div>
          {/each}
        {/if}
      </div>
    </div>
  {/each}
</div>

<style>
  .holdings-strip {
    display: flex;
    flex-direction: row;
    gap: 1rem;
    padding: 1rem;
    overflow-x: auto;
    min-height: 200px;
    align-items: stretch;
  }

  .player-card {
    min-width: 200px;
    max-width: 240px;
    background: white;
    border-radius: 8px;
    box-shadow: 0 2px 4px rgba(0,0,0,0.1);
    display: flex;
    flex-direction: column;
    flex-shrink: 0;
  }

  .card-header {
    padding: 0.75rem 1rem;
    border-radius: 8px 8px 0 0;
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .card-header h3 {
    margin: 0;
    font-size: 1rem;
    font-weight: 600;
  }

  .total-value {
    font-size: 1.1rem;
    font-weight: bold;
  }

  .holdings-list {
    padding: 0.75rem;
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    overflow-y: auto;
  }

  .holding-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.4rem 0.5rem;
    background: #f8f9fa;
    border-radius: 4px;
    font-size: 0.85rem;
    gap: 0.5rem;
  }

  .holding-row.short {
    background: #ffebee;
  }

  .company {
    font-weight: 500;
    min-width: 45px;
    flex-shrink: 0;
  }

  .count {
    font-family: monospace;
    font-weight: 600;
    min-width: 30px;
    text-align: center;
  }

  .holding-row.short .count {
    color: #c62828;
  }

  .pct {
    color: #666;
    min-width: 35px;
    text-align: right;
    font-size: 0.8rem;
  }

  .value {
    font-family: monospace;
    min-width: 60px;
    text-align: right;
    font-weight: 500;
  }

  .no-shares {
    color: #999;
    font-style: italic;
    text-align: center;
    padding: 1.5rem 0.5rem;
    margin: 0;
  }

  /* Scrollbar styling */
  .holdings-strip::-webkit-scrollbar {
    height: 8px;
  }

  .holdings-strip::-webkit-scrollbar-track {
    background: #f1f1f1;
    border-radius: 4px;
  }

  .holdings-strip::-webkit-scrollbar-thumb {
    background: #c1c1c1;
    border-radius: 4px;
  }

  .holdings-strip::-webkit-scrollbar-thumb:hover {
    background: #a8a8a8;
  }
</style>
