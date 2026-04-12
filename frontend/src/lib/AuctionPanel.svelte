<script lang="ts">
  import { gameState, auctionPrivateCompanies, auctionCurrentPlayer, auctionPendingBids, auctionCommittedCash, auctionCurrentOffer, auctionPaused, auctionActive } from '$lib/stores';
  import type { PrivateCompany, Bid } from '$lib/types';

  // Get current player from game state
  $: currentPlayer = $auctionCurrentPlayer;
  $: isPaused = $auctionPaused;
  $: isActive = $auctionActive;
  $: currentOffer = $auctionCurrentOffer;
  $: privates = $auctionPrivateCompanies;
  $: bids = $auctionPendingBids;
  $: committedCash = $auctionCommittedCash;
  $: priorityDeal = $gameState?.priorityDeal ?? '';
  $: statusMessage = $gameState?.auction?.statusMessage ?? '';

  // Filter to get bids for a specific company
  function getBidsForCompany(companyName: string): Bid[] {
    return bids[companyName] ?? [];
  }

  // Get the highest bid for a company
  function getHighestBid(companyName: string): number {
    const companyBids = bids[companyName] ?? [];
    if (companyBids.length === 0) return 0;
    return Math.max(...companyBids.map(b => b.amount));
  }

  // Get committed cash for a player
  function getCommittedCash(playerName: string): number {
    return committedCash[playerName] ?? 0;
  }

  // Check if company is sold
  function isSold(company: PrivateCompany): boolean {
    return company.owner !== '';
  }

  // Check if company is skipped (not sold)
  function isSkipped(company: PrivateCompany): boolean {
    return company.soldFor === -1;
  }
</script>

{#if isActive}
  <div class="auction-panel">
    <div class="auction-header">
      <h3>Auction Status: 
        {#if isPaused}
          <span class="status-paused">PAUSED - {statusMessage}</span>
        {:else}
          <span class="status-active">Active</span>
        {/if}
      </h3>
    </div>

    <div class="auction-section">
      <h4>Private Companies</h4>
      <table class="companies-table">
        <thead>
          <tr>
            <th>Company</th>
            <th>Face Value</th>
            <th>Revenue</th>
            <th>Status</th>
            <th>Highest Bid</th>
          </tr>
        </thead>
        <tbody>
          {#each privates as company (company.name)}
            <tr class:offered={company.name === currentOffer?.name} class:sold={isSold(company)} class:skipped={isSkipped(company)}>
              <td class="company-name">{company.name}</td>
              <td class="numeric">${company.faceValue}</td>
              <td class="numeric">${company.revenue}</td>
              <td>
                {#if isSold(company)}
                  <span class="badge-sold">Sold to {company.owner} for ${company.soldFor}</span>
                {:else if isSkipped(company)}
                  <span class="badge-skipped">Skipped</span>
                {:else if company.name === currentOffer?.name}
                  <span class="badge-offered">Currently Offered</span>
                {:else}
                  <span class="badge-available">Available</span>
                {/if}
              </td>
              <td class="numeric">
                {#if getHighestBid(company.name) > 0}
                  ${getHighestBid(company.name)}
                {:else}
                  -
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>

    <div class="auction-section">
      <h4>Pending Bids</h4>
      {#if Object.keys(bids).length === 0}
        <p class="no-data">No bids placed yet</p>
      {:else}
        <table class="bids-table">
          <thead>
            <tr>
              <th>Company</th>
              <th>Bidders</th>
            </tr>
          </thead>
          <tbody>
            {#each Object.entries(bids) as [companyName, companyBids] (companyName)}
              <tr>
                <td class="company-name">{companyName}</td>
                <td>
                  {#each companyBids as bid, i}
                    <span class="bid-tag">
                      {bid.player}: ${bid.amount}
                    </span>
                    {#if i < companyBids.length - 1}
                      <span class="bid-separator"> | </span>
                    {/if}
                  {/each}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    </div>

    <div class="auction-section">
      <h4>Committed Cash</h4>
      {#if Object.keys(committedCash).length === 0}
        <p class="no-data">No committed cash</p>
      {:else}
        <div class="committed-cash-grid">
          {#each Object.entries(committedCash) as [player, amount]}
            {#if amount > 0}
              <div class="committed-item">
                <span class="player-name">{player}:</span>
                <span class="amount">${amount}</span>
              </div>
            {/if}
          {/each}
        </div>
      {/if}
    </div>

    <div class="auction-section">
      <h4>Turn Order & Priority</h4>
      <div class="turn-order">
        {#if $gameState?.turnOrder}
          {#each $gameState.turnOrder as player, index}
            <span class:current={player === currentPlayer} class:priority={player === priorityDeal} class="turn-badge">
              {player}
              {#if player === currentPlayer}
                <span class="turn-indicator">(Turn)</span>
              {/if}
              {#if player === priorityDeal}
                <span class="priority-indicator">(PD)</span>
              {/if}
            </span>
            {#if index < $gameState.turnOrder.length - 1}
              <span class="arrow">→</span>
            {/if}
          {/each}
        {/if}
      </div>
    </div>

    {#if isPaused}
      <div class="auction-section resolution-section">
        <h4>Resolution Required</h4>
        <div class="resolution-message">
          <p>{statusMessage}</p>
          <p class="resolution-hint">Use TUI command: <code>resolve &lt;company&gt; &lt;player&gt; &lt;amount&gt;</code></p>
        </div>
      </div>
    {/if}
  </div>
{:else}
  <div class="auction-panel inactive">
    <p class="no-auction">No active auction</p>
    <p class="hint">Start an auction using: <code>start_auction</code></p>
  </div>
{/if}

<style>
  .auction-panel {
    background: var(--surface-2, #1a1a2e);
    border: 1px solid var(--border-color, #2d2d44);
    border-radius: 8px;
    padding: 1rem;
    margin-bottom: 1rem;
  }

  .auction-panel.inactive {
    text-align: center;
    padding: 2rem;
  }

  .auction-header h3 {
    margin: 0 0 1rem 0;
    font-size: 1.25rem;
  }

  .status-active {
    color: #4ade80;
  }

  .status-paused {
    color: #fbbf24;
  }

  .auction-section {
    margin-bottom: 1.5rem;
  }

  .auction-section:last-child {
    margin-bottom: 0;
  }

  .auction-section h4 {
    margin: 0 0 0.75rem 0;
    font-size: 1rem;
    color: var(--text-secondary, #a0a0a0);
    border-bottom: 1px solid var(--border-color, #2d2d44);
    padding-bottom: 0.5rem;
  }

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.9rem;
  }

  th, td {
    padding: 0.5rem 0.75rem;
    text-align: left;
    border-bottom: 1px solid var(--border-color, #2d2d44);
  }

  th {
    font-weight: 600;
    color: var(--text-secondary, #a0a0a0);
  }

  .numeric {
    text-align: right;
    font-family: monospace;
  }

  .company-name {
    font-weight: 600;
  }

  tr.offered {
    background: rgba(59, 130, 246, 0.1);
  }

  tr.sold {
    opacity: 0.7;
  }

  tr.skipped {
    opacity: 0.5;
    text-decoration: line-through;
  }

  .badge-sold {
    background: #22c55e;
    color: white;
    padding: 0.25rem 0.5rem;
    border-radius: 4px;
    font-size: 0.75rem;
    font-weight: 600;
  }

  .badge-skipped {
    background: #6b7280;
    color: white;
    padding: 0.25rem 0.5rem;
    border-radius: 4px;
    font-size: 0.75rem;
  }

  .badge-offered {
    background: #3b82f6;
    color: white;
    padding: 0.25rem 0.5rem;
    border-radius: 4px;
    font-size: 0.75rem;
    font-weight: 600;
    animation: pulse 2s infinite;
  }

  .badge-available {
    background: #374151;
    color: #9ca3af;
    padding: 0.25rem 0.5rem;
    border-radius: 4px;
    font-size: 0.75rem;
  }

  @keyframes pulse {
    0%, 100% { opacity: 1; }
    50% { opacity: 0.7; }
  }

  .bid-tag {
    display: inline-block;
    background: var(--surface-3, #252542);
    padding: 0.25rem 0.5rem;
    border-radius: 4px;
    font-size: 0.85rem;
    margin-right: 0.25rem;
  }

  .bid-separator {
    color: var(--text-secondary, #a0a0a0);
  }

  .committed-cash-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
    gap: 0.5rem;
  }

  .committed-item {
    background: var(--surface-3, #252542);
    padding: 0.5rem 0.75rem;
    border-radius: 4px;
    display: flex;
    justify-content: space-between;
  }

  .committed-item .amount {
    font-family: monospace;
    font-weight: 600;
  }

  .turn-order {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }

  .turn-badge {
    background: var(--surface-3, #252542);
    padding: 0.5rem 0.75rem;
    border-radius: 4px;
    font-size: 0.9rem;
  }

  .turn-badge.current {
    background: #3b82f6;
    color: white;
    font-weight: 600;
  }

  .turn-badge.priority {
    border: 2px solid #fbbf24;
  }

  .turn-badge.current.priority {
    background: linear-gradient(135deg, #3b82f6 50%, #fbbf24 50%);
  }

  .turn-indicator, .priority-indicator {
    font-size: 0.75rem;
    opacity: 0.8;
    margin-left: 0.25rem;
  }

  .arrow {
    color: var(--text-secondary, #a0a0a0);
    font-size: 1.25rem;
  }

  .resolution-section {
    background: rgba(251, 191, 36, 0.1);
    border: 2px solid #fbbf24;
    border-radius: 8px;
    padding: 1rem;
  }

  .resolution-message {
    text-align: center;
  }

  .resolution-message p {
    margin: 0.5rem 0;
  }

  .resolution-hint {
    font-size: 0.9rem;
    color: var(--text-secondary, #a0a0a0);
  }

  .no-data {
    color: var(--text-secondary, #a0a0a0);
    font-style: italic;
    text-align: center;
    padding: 1rem;
  }

  .no-auction {
    font-size: 1.25rem;
    color: var(--text-secondary, #a0a0a0);
    margin-bottom: 0.5rem;
  }

  .hint {
    font-size: 0.9rem;
    color: var(--text-secondary, #a0a0a0);
  }

  code {
    background: var(--surface-3, #252542);
    padding: 0.25rem 0.5rem;
    border-radius: 4px;
    font-family: monospace;
    font-size: 0.85em;
  }

  .player-name {
    font-weight: 600;
  }
</style>
