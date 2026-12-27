<script lang="ts">
  import { bankRemaining, bankUnlimited, connectionStatus, gameState } from '../stores';
  import { shownLoanState } from '../loanTrack';
  import { currentRoundLabel } from '../roundLabel';
  import { stageLabel, stageTitle } from '../rulesProfile';

  /** Dark bar at the top: game, round, bank and loan figures, page buttons. */

  interface Props {
    gameName: string;
    /** '' when the variant has no map. */
    mapHref: string;
    onJoin: () => void;
    onRefresh: () => void;
    onShowSettings: () => void;
  }

  let { gameName, mapHref, onJoin, onRefresh, onShowSettings }: Props = $props();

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

  let gameOver = $derived($gameState?.gameOver === true);
  let round = $derived(currentRoundLabel($gameState));
  let stage = $derived(stageLabel($gameState));
  let currency = $derived($gameState?.currency ?? '$');
  let loanState = $derived(shownLoanState($gameState));
</script>

<header class="dashboard-header">
  <div class="header-left">
    <h1>{gameName}</h1>
    {#if round && !gameOver}
      <span class="round-badge">{round}</span>
      {#if stage}<span class="stage-badge" title={stageTitle($gameState)}>{stage}</span>{/if}
    {/if}
    {#if gameOver}
      <span class="final-badge">Final</span>
    {/if}

    {#if $gameState}
      <div class="header-stats">
        <span class="hstat hstat-bank" title="Cash still in the bank">
          {#if $bankUnlimited}
            Bank: unlimited
          {:else if $gameState?.bankSize === 0}
            Bank: not set
          {:else}
            Bank {currency}{$bankRemaining.toLocaleString(undefined, { maximumFractionDigits: 0 })}
          {/if}
        </span>
        {#if loanState}
          <span class="hstat hstat-loans loan-meter">
            <span class="loan-meter-label">Loans</span>
            <span class="loan-meter-rate">
              {currency}{loanState.rate}<span class="loan-meter-per">/loan</span>
            </span>
            {#if loanState.loansToNextRate <= 0 && loanState.nextRate <= loanState.rate}
              <span class="loan-meter-next is-cap">AT CAP</span>
            {:else if loanState.loansToNextRate <= 0}
              <span class="loan-meter-next" class:is-warn={true}>next {currency}{loanState.nextRate}</span>
            {:else}
              <span
                class="loan-meter-next"
                class:is-warn={loanState.loansToNextRate === 1}
              >{loanState.loansToNextRate}→{currency}{loanState.nextRate}</span>
            {/if}
          </span>
        {/if}
      </div>
    {/if}
  </div>

  <div class="header-right">
    {#if mapHref}
      <a class="map-link" href={mapHref}>Map</a>
    {/if}
    <button class="map-link" onclick={onJoin}>Join</button>
    <button class="icon-btn" onclick={onRefresh} title="Refresh connection" aria-label="Refresh connection">
      <span class="refresh-icon">↻</span>
    </button>
    <button class="icon-btn" onclick={onShowSettings} title="Settings" aria-label="Settings">
      <span class="settings-icon">⚙</span>
    </button>
    <div class="connection-status" style="color: {getStatusColor($connectionStatus)}">
      <span class="status-dot"></span>
      <span class="status-text">{getStatusText($connectionStatus)}</span>
    </div>
  </div>
</header>

<style>
  .dashboard-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 1rem;
    padding: 0.4rem 0.9rem;
    background: #2c3e50;
    color: white;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.2);
    flex-shrink: 0;
  }

  .header-left {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    min-width: 0;
    flex-wrap: wrap;
  }

  .header-left h1 {
    margin: 0;
    font-size: 1.4rem;
    font-weight: 800;
    color: #ecf0f1;
    letter-spacing: -0.2px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .round-badge {
    background: #3498db;
    color: white;
    padding: 0.2rem 0.7rem;
    border-radius: 4px;
    font-weight: 800;
    font-size: 1.05rem;
    letter-spacing: 0.3px;
    white-space: nowrap;
  }

  /* 1849 phase, or the LNER in 1862. The phone bar has its own copy. */
  .stage-badge {
    flex-shrink: 0;
    background: #ecf0f1;
    color: #2c3e50;
    padding: 0.2rem 0.6rem;
    border-radius: 4px;
    font-weight: 800;
    font-size: 0.95rem;
    white-space: nowrap;
  }

  .final-badge {
    background: #e6c96a;
    color: #4a3a10;
    padding: 0.2rem 0.7rem;
    border-radius: 4px;
    font-weight: 800;
    font-size: max(0.8rem, var(--type-floor, 0px));
    letter-spacing: 2px;
    text-transform: uppercase;
  }

  .header-stats {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    flex-wrap: wrap;
  }

  .hstat {
    font-size: max(0.8rem, var(--type-floor, 0px));
    font-weight: 700;
    padding: 0.16rem 0.5rem;
    border-radius: 5px;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }

  .hstat-bank {
    color: #a7f3c9;
    background: rgba(46, 204, 113, 0.16);
  }

  .hstat-loans {
    color: #ffd9a3;
    background: rgba(243, 156, 18, 0.18);
  }

  /* Header loan chip: current rate and the next step only — loan counts live
     on the bracket segments in the players column. */
  .loan-meter {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.14rem 0.45rem;
  }

  .loan-meter-label {
    font-size: max(0.6rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 0.7px;
    text-transform: uppercase;
    opacity: 0.85;
  }

  .loan-meter-rate {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.9rem;
    font-weight: 800;
    font-variant-numeric: tabular-nums;
  }

  .loan-meter-per {
    font-size: max(0.56rem, var(--type-floor, 0px));
    font-weight: 700;
    opacity: 0.8;
  }

  .loan-meter-next {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: max(0.7rem, var(--type-floor, 0px));
    font-weight: 800;
    background: rgba(255, 255, 255, 0.16);
    padding: 0.04rem 0.28rem;
    border-radius: 4px;
  }

  .loan-meter-next.is-warn {
    background: #c0392b;
    color: #fff;
  }

  .loan-meter-next.is-cap {
    background: #2c3e50;
    color: #fff;
  }

  .header-right {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-shrink: 0;
  }

  .icon-btn {
    background: rgba(255, 255, 255, 0.15);
    border: none;
    color: white;
    padding: 0;
    border-radius: 6px;
    cursor: pointer;
    font-size: 1.05rem;
    line-height: 1;
    transition: background 0.2s, transform 0.1s;
    display: flex;
    align-items: center;
    justify-content: center;
    width: 2rem;
    height: 2rem;
  }

  .icon-btn:hover {
    background: rgba(255, 255, 255, 0.28);
    transform: scale(1.05);
  }

  .map-link {
    padding: 0.35rem 0.7rem;
    color: #fff;
    font: inherit;
    font-weight: 600;
    text-decoration: none;
    cursor: pointer;
    border: 0;
    background: rgba(255, 255, 255, 0.15);
    border-radius: 6px;
  }

  .icon-btn:active {
    transform: scale(0.95);
  }

  .connection-status {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    font-size: max(0.85rem, var(--type-floor, 0px));
    font-weight: 600;
    padding: 0.3rem 0.6rem;
    background: rgba(255, 255, 255, 0.1);
    border-radius: 6px;
    white-space: nowrap;
  }

  .status-dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    background: currentColor;
    box-shadow: 0 0 8px currentColor;
  }

  @media (max-width: 900px) {
    .dashboard-header {
      flex-wrap: wrap;
      gap: 0.5rem;
    }

    /* The phone bar shows it. */
    .stage-badge {
      display: none;
    }
  }

  @media (max-width: 600px) {
    .header-left h1 {
      font-size: 1.15rem;
    }
  }
</style>
