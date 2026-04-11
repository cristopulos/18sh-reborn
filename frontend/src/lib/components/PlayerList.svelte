<script lang="ts">
  import type { Player } from '../types';
  import { bankRemaining, gameState } from '../stores';

  // Convert hex color to rgba background with 15% opacity
  function getBackgroundColor(hexColor: string): string {
    // Parse hex color
    const r = parseInt(hexColor.slice(1, 3), 16);
    const g = parseInt(hexColor.slice(3, 5), 16);
    const b = parseInt(hexColor.slice(5, 7), 16);
    return `rgba(${r}, ${g}, ${b}, 0.15)`;
  }

  interface PlayerDisplay {
    name: string;
    player: Player;
    shareValue: number;
    total: number;
  }

  let players = $derived.by(() => {
    const state = $gameState;
    if (!state) return [];

    const result: PlayerDisplay[] = [];

    for (const [name, player] of Object.entries(state.players)) {
      let shareValue = 0;

      for (const share of state.shares) {
        if (share.owner === name) {
          const company = state.companies[share.company];
          if (company) {
            shareValue += company.value * share.count;
          }
        }
      }

      result.push({ name, player, shareValue, total: player.cash + shareValue });
    }

    return result.sort((a, b) => b.total - a.total);
  });

  let currency = $derived($gameState?.currency ?? '$');

  function formatCurrency(value: number): string {
    return value === 0 ? '—' : `${currency}${value.toLocaleString()}`;
  }
</script>

<div class="player-list">
  <h2>Players</h2>
  
  {#if $bankRemaining > 0}
    <div class="bank-status">
      Bank: {currency}{$bankRemaining.toLocaleString()}
    </div>
  {/if}

  <div class="table-container">
    <table class="players-table">
      <thead>
        <tr>
          <th class="col-name">Player</th>
          <th class="col-cash">Cash</th>
          <th class="col-total">Total</th>
          <th class="col-shares">Shares</th>
          <th class="col-income">Income</th>
        </tr>
      </thead>
      <tbody>
        {#each players as { name, player, shareValue, total }}
          {@const bgColor = getBackgroundColor(player.color || '#888888')}
          {@const textColor = player.color || '#666666'}
          <tr class="player-row" style="background-color: {bgColor};">
            <td class="col-name player-name" style="color: {textColor};">{name}</td>
            <td class="col-cash cash-value">{formatCurrency(player.cash)}</td>
            <td class="col-total total-value">{formatCurrency(total)}</td>
            <td class="col-shares shares-value">{formatCurrency(shareValue)}</td>
            <td class="col-income income-value">{player.income > 0 ? `+${currency}${player.income.toLocaleString()}` : '—'}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>

<style>
  .player-list {
    padding: 1.25rem;
    background: #f5f5f5;
    border-radius: 8px;
  }

  h2 {
    margin: 0 0 1rem 0;
    color: #333;
    font-size: 1.4rem;
  }

  .bank-status {
    font-size: 1.2rem;
    font-weight: bold;
    color: #666;
    margin-bottom: 1rem;
    padding: 0.5rem;
    background: white;
    border-radius: 4px;
    text-align: center;
  }

  .table-container {
    overflow-x: auto;
  }

  .players-table {
    width: 100%;
    border-collapse: collapse;
    background: white;
    border-radius: 8px;
    overflow: hidden;
    box-shadow: 0 2px 4px rgba(0, 0, 0, 0.1);
  }

  thead {
    background: #e0e0e0;
  }

  th {
    padding: 0.75rem 1rem;
    text-align: left;
    font-size: 0.9rem;
    font-weight: 600;
    color: #555;
    text-transform: uppercase;
    letter-spacing: 0.5px;
  }

  td {
    padding: 1rem;
    border-bottom: 1px solid #eee;
    font-family: 'SF Mono', Monaco, monospace;
  }

  tr:last-child td {
    border-bottom: none;
  }

  /* Fixed column widths for alignment */
  .col-name {
    width: 120px;
    min-width: 120px;
  }

  .col-cash {
    width: 150px;
    min-width: 150px;
    text-align: right;
  }

  .col-total {
    width: 150px;
    min-width: 150px;
    text-align: right;
  }

  .col-shares {
    width: 120px;
    min-width: 120px;
    text-align: right;
  }

  .col-income {
    width: 100px;
    min-width: 100px;
    text-align: right;
  }

  /* Player name styling */
  .player-name {
    font-family: inherit;
    font-size: 1.1rem;
    font-weight: 600;
    color: #333;
  }

  /* Cash - large and prominent */
  .cash-value {
    font-size: 1.4rem;
    font-weight: 700;
    color: #333;
  }

  /* Total - large with accent color */
  .total-value {
    font-size: 1.3rem;
    font-weight: 700;
    color: #9b59b6;
  }

  /* Shares - medium size */
  .shares-value {
    font-size: 1.1rem;
    font-weight: 600;
    color: #666;
  }

  /* Income - medium size with accent */
  .income-value {
    font-size: 1.1rem;
    font-weight: 600;
    color: #2ecc71;
  }
</style>
