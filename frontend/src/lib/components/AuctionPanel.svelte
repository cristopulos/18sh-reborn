<script lang="ts">
  import { gameState, auctionCheapestPrivate, auctionUnsoldPrivates, auctionCurrentPlayer, auctionCurrentOffer, auctionStatusMessage } from '../stores.js';

  // Per-variant currency symbol (defaults to '$' for legacy payloads without one).
  let currency = $derived($gameState?.currency ?? '$');
</script>

{#if $gameState?.auction?.active}
  <div class="auction-panel">
    <div class="auction-header">
      <h3>Private Auction</h3>
      <div class="auction-status">
        {#if $gameState.auction.status === 'paused'}
          <span class="status-badge paused">Internal Auction</span>
        {:else}
          <span class="status-badge active">Active</span>
        {/if}
        <span class="turn-info">
          Turn: <strong>{$auctionCurrentPlayer ?? '—'}</strong>
        </span>
        <span class="priority-info">
          Priority: <strong>{$gameState.priorityDeal}</strong>
        </span>
      </div>
    </div>

    {#if $auctionStatusMessage}
      <div class="status-message">
        {$auctionStatusMessage}
      </div>
    {/if}

    <div class="companies-list">
      <h4>Private Companies</h4>
      <div class="companies-grid">
        {#each ($auctionUnsoldPrivates ?? []) as company}
          <div class="company-card" class:cheapest={company.name === $auctionCheapestPrivate?.name} class:has-bids={company.hasBids} class:tied={company.isTied}>
            <div class="company-header">
              <span class="company-name">{company.name}</span>
              {#if company.name === $auctionCheapestPrivate?.name}
                <span class="badge cheapest-badge">Cheapest</span>
              {/if}
              {#if company.isTied}
                <span class="badge tied-badge">Tied</span>
              {:else if company.hasBids}
                <span class="badge bid-badge">Bid</span>
              {/if}
            </div>
            <div class="company-details">
              <div class="face-value">Face: {currency}{company.faceValue}</div>
              {#if company.hasBids}
                <div class="highest-bid">
                  Bid: {currency}{company.highestBid} by {company.highestBidder}
                </div>
              {:else}
                <div class="no-bids">No bids</div>
              {/if}
              {#if company.revenue > 0}
                <div class="revenue">Revenue: {currency}{company.revenue}</div>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    </div>

    {#if Object.keys($gameState.auction.bidderCash).length > 0}
      <div class="committed-cash">
        <h4>Committed Cash</h4>
        <div class="cash-list">
          {#each Object.entries($gameState.auction.bidderCash) as [player, cash]}
            {#if cash > 0}
              <span class="cash-item">{player}: {currency}{cash}</span>
            {/if}
          {/each}
        </div>
      </div>
    {/if}
  </div>
{/if}

<style>
  .auction-panel {
    background: white;
    border-radius: 12px;
    padding: 1rem;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
    margin-bottom: 1rem;
  }

  .auction-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 1rem;
    padding-bottom: 0.75rem;
    border-bottom: 2px solid #e9ecef;
  }

  .auction-header h3 {
    margin: 0;
    font-size: 1.25rem;
    color: #2c3e50;
  }

  .auction-status {
    display: flex;
    gap: 1rem;
    align-items: center;
  }

  .status-badge {
    padding: 0.25rem 0.75rem;
    border-radius: 4px;
    font-size: 0.875rem;
    font-weight: 600;
  }

  .status-badge.active {
    background: #d4edda;
    color: #155724;
  }

  .status-badge.paused {
    background: #fff3cd;
    color: #856404;
  }

  .turn-info, .priority-info {
    font-size: 0.875rem;
    color: #6c757d;
  }

  .status-message {
    background: #e7f3ff;
    border: 1px solid #b3d9ff;
    border-radius: 8px;
    padding: 0.75rem 1rem;
    margin-bottom: 1rem;
    color: #004085;
    font-size: 0.9375rem;
  }

  .companies-list h4 {
    margin: 0 0 0.75rem 0;
    font-size: 1rem;
    color: #495057;
  }

  .companies-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
    gap: 0.75rem;
  }

  .company-card {
    border: 2px solid #e9ecef;
    border-radius: 8px;
    padding: 0.75rem;
    background: #f8f9fa;
    transition: border-color 0.2s, box-shadow 0.2s;
  }

  .company-card.cheapest {
    border-color: #28a745;
    background: #d4edda;
  }

  .company-card.has-bids {
    border-color: #17a2b8;
    background: #d1ecf1;
  }

  .company-card.tied {
    border-color: #ffc107;
    background: #fff3cd;
  }

  .company-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 0.5rem;
  }

  .company-name {
    font-weight: 700;
    color: #2c3e50;
    font-size: 0.9375rem;
  }

  .badge {
    font-size: 0.6875rem;
    padding: 0.125rem 0.375rem;
    border-radius: 3px;
    font-weight: 600;
  }

  .cheapest-badge {
    background: #28a745;
    color: white;
  }

  .bid-badge {
    background: #17a2b8;
    color: white;
  }

  .tied-badge {
    background: #ffc107;
    color: #212529;
  }

  .company-details {
    font-size: 0.875rem;
    color: #6c757d;
  }

  .company-details > div {
    margin-bottom: 0.25rem;
  }

  .highest-bid {
    color: #17a2b8;
    font-weight: 600;
  }

  .committed-cash {
    margin-top: 1rem;
    padding-top: 0.75rem;
    border-top: 1px solid #e9ecef;
  }

  .committed-cash h4 {
    margin: 0 0 0.5rem 0;
    font-size: 0.9375rem;
    color: #495057;
  }

  .cash-list {
    display: flex;
    gap: 0.75rem;
    flex-wrap: wrap;
  }

  .cash-item {
    background: #e9ecef;
    padding: 0.25rem 0.625rem;
    border-radius: 4px;
    font-size: 0.875rem;
    color: #495057;
  }
</style>
