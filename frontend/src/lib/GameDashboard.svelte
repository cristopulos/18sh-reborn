<script lang="ts">
  import type { GameState } from '../types';
  import PlayerList from './PlayerList.svelte';
  import CompanyGrid from './CompanyGrid.svelte';
  import HoldingsTable from './HoldingsTable.svelte';
  import AuctionPanel from './AuctionPanel.svelte';

  interface Props {
    gameState: GameState | null;
    gameName: string;
    connectionStatus: string;
    onRefresh: () => void;
    onShowSettings: () => void;
  }

  let { gameState, gameName, connectionStatus, onRefresh, onShowSettings }: Props = $props();

  function getStatusColor(status: string): string {
    switch (status) {
      case 'connected': return '#2ecc71';
      case 'connecting': return '#f39c12';
      case 'disconnected': return '#95a5a6';
      case 'error': return '#e74c3c';
      default: return '#95a5a6';
    }
  }

  function getStatusText(status: string): string {
    switch (status) {
      case 'connected': return 'Connected';
      case 'connecting': return 'Connecting...';
      case 'disconnected': return 'Disconnected';
      case 'error': return 'Error';
      default: return status;
    }
  }

  let displayGameName = $derived(gameState?.gameName ?? gameName);
  let round = $derived(gameState ? `${gameState.round}${gameState.roundNumber}` : '');
  let currency = $derived(gameState?.currency ?? '$');
</script>

<div class="game-dashboard">
  <header class="dashboard-header">
    <div class="header-left">
      <h1>{displayGameName}</h1>
      {#if round}
        <span class="round-badge">{round}</span>
      {/if}
    </div>
    
    <div class="header-right">
      <button class="icon-btn" onclick={onRefresh} title="Refresh connection">
        <span class="refresh-icon">↻</span>
      </button>
      <button class="icon-btn" onclick={onShowSettings} title="Settings">
        <span class="settings-icon">⚙</span>
      </button>
      <div class="connection-status" style="color: {getStatusColor(connectionStatus)}">
        <span class="status-dot"></span>
        <span class="status-text">{getStatusText(connectionStatus)}</span>
      </div>
    </div>
  </header>

  {#if !gameState}
    <div class="loading-overlay">
      <div class="loading-content">
        <p class="loading-title">Waiting for game data...</p>
        <p class="loading-hint">Make sure the TUI is running and the game name is correct.</p>
      </div>
    </div>
  {:else}
    <div class="dashboard-content">
      <section class="players-section">
        <div class="section-header">
          <h2>Players</h2>
          {#if gameState}
            <span class="bank-info">
              Bank: {currency}{gameState.bankSize.toLocaleString()}
            </span>
          {/if}
        </div>
        <div class="section-content">
          <PlayerList />
        </div>
      </section>

      <section class="companies-section">
        <div class="section-header">
          <h2>Companies</h2>
        </div>
        <div class="section-content">
          <CompanyGrid />
        </div>
      </section>

      <section class="auction-section">
        <div class="section-header">
          <h2>Initial Auction</h2>
        </div>
        <div class="section-content">
          <AuctionPanel />
        </div>
      </section>

      <section class="holdings-section">
        <div class="section-header">
          <h2>Share Holdings</h2>
        </div>
        <div class="section-content">
          <HoldingsTable />
        </div>
      </section>
    </div>
  {/if}
</div>

<style>
  .game-dashboard {
    display: flex;
    flex-direction: column;
    height: 100vh;
    background: #f5f5f5;
  }

  .dashboard-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.75rem 1.5rem;
    background: #2c3e50;
    color: white;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.2);
    flex-shrink: 0;
  }

  .header-left {
    display: flex;
    align-items: center;
    gap: 1rem;
  }

  .header-left h1 {
    margin: 0;
    font-size: var(--font-size-xl, 1.75rem);
    font-weight: 700;
    color: #ecf0f1;
  }

  .round-badge {
    background: var(--color-primary, #3498db);
    color: white;
    padding: 0.375rem 0.875rem;
    border-radius: 4px;
    font-weight: 700;
    font-size: var(--font-size-lg, 1.25rem);
  }

  .header-right {
    display: flex;
    align-items: center;
    gap: 0.75rem;
  }

  .icon-btn {
    background: rgba(255, 255, 255, 0.15);
    border: none;
    color: white;
    padding: 0.5rem;
    border-radius: 6px;
    cursor: pointer;
    font-size: var(--font-size-lg, 1.25rem);
    line-height: 1;
    transition: background 0.2s, transform 0.1s;
    display: flex;
    align-items: center;
    justify-content: center;
    width: 2.5rem;
    height: 2.5rem;
  }

  .icon-btn:hover {
    background: rgba(255, 255, 255, 0.25);
    transform: scale(1.05);
  }

  .icon-btn:active {
    transform: scale(0.95);
  }

  .connection-status {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font-size: var(--font-size-base, 1rem);
    font-weight: 500;
    padding: 0.5rem 0.75rem;
    background: rgba(255, 255, 255, 0.1);
    border-radius: 6px;
  }

  .status-dot {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: currentColor;
    box-shadow: 0 0 8px currentColor;
  }

  .dashboard-content {
    display: grid;
    grid-template-columns: minmax(320px, 35%) 1fr;
    grid-template-rows: 1fr auto;
    gap: 1rem;
    padding: 1rem;
    flex: 1;
    overflow: hidden;
  }

  .players-section {
    grid-row: 1 / 2;
    display: flex;
    flex-direction: column;
    background: white;
    border-radius: 12px;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
    overflow: hidden;
  }

  .companies-section {
    grid-row: 1 / 2;
    display: flex;
    flex-direction: column;
    background: white;
    border-radius: 12px;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
    overflow: hidden;
  }

  .auction-section {
    grid-row: 2 / 3;
    display: flex;
    flex-direction: column;
    background: white;
    border-radius: 12px;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
    overflow: hidden;
    max-height: 40vh;
  }

  .holdings-section {
    grid-column: 1 / -1;
    display: flex;
    flex-direction: column;
    background: white;
    border-radius: 12px;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
    overflow: hidden;
    max-height: 30vh;
  }

  .section-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.875rem 1.25rem;
    background: linear-gradient(135deg, #f8f9fa 0%, #e9ecef 100%);
    border-bottom: 2px solid #dee2e6;
    flex-shrink: 0;
  }

  .section-header h2 {
    margin: 0;
    font-size: var(--font-size-lg, 1.25rem);
    font-weight: 700;
    color: #2c3e50;
  }

  .bank-info {
    font-size: var(--font-size-base, 1rem);
    font-weight: 600;
    color: #27ae60;
    background: rgba(39, 174, 96, 0.1);
    padding: 0.375rem 0.75rem;
    border-radius: 6px;
  }

  .section-content {
    flex: 1;
    overflow-y: auto;
    padding: 0.75rem;
  }

  .loading-overlay {
    display: flex;
    align-items: center;
    justify-content: center;
    flex: 1;
    background: white;
  }

  .loading-content {
    text-align: center;
    padding: 2rem;
  }

  .loading-title {
    font-size: var(--font-size-xl, 1.5rem);
    font-weight: 600;
    color: #2c3e50;
    margin: 0 0 0.5rem 0;
  }

  .loading-hint {
    font-size: var(--font-size-base, 1rem);
    color: #7f8c8d;
    margin: 0;
  }

  /* Responsive adjustments */
  @media (max-width: 1200px) {
    .dashboard-content {
      grid-template-columns: 40% 1fr;
    }
  }

  @media (max-width: 900px) {
    .dashboard-content {
      grid-template-columns: 1fr;
      grid-template-rows: auto auto auto auto;
      overflow-y: auto;
    }

    .players-section,
    .companies-section,
    .auction-section {
      grid-row: auto;
      max-height: 50vh;
    }

    .holdings-section {
      max-height: none;
    }
  }

  @media (max-width: 600px) {
    .dashboard-header {
      flex-direction: column;
      gap: 0.75rem;
      padding: 0.75rem 1rem;
    }

    .header-left h1 {
      font-size: 1.25rem;
    }

    .dashboard-content {
      padding: 0.5rem;
      gap: 0.5rem;
    }
  }
</style>
