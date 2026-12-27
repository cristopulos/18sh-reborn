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
    <div class="connection-status is-{$connectionStatus}">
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
    padding: 7px 14px 1px;
    flex-shrink: 0;
  }

  .header-left {
    display: flex;
    align-items: center;
    gap: 4px 14px;
    min-width: 0;
    flex-wrap: wrap;
  }

  .header-left h1 {
    margin: 0;
    font-size: 26px;
    font-weight: 700;
    line-height: 1.15;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .round-badge,
  .stage-badge,
  .final-badge {
    flex-shrink: 0;
    padding: 0 10px;
    border-radius: 3px;
    font-size: 22px;
    font-weight: 700;
    line-height: 1.25;
    white-space: nowrap;
  }

  .round-badge {
    background: var(--ink);
    color: var(--page);
  }

  /* 1849 phase, or the LNER in 1862. The phone bar has its own copy. */
  .stage-badge {
    box-shadow: inset 0 0 0 1.5px var(--edge);
  }

  .final-badge {
    background: var(--lamp);
    color: var(--lamp-ink);
  }

  .header-stats {
    display: flex;
    align-items: baseline;
    gap: 2px 20px;
    flex-wrap: wrap;
    font-size: 18px;
    font-weight: 600;
    white-space: nowrap;
  }

  /* Current rate and the next step only: the loan counts are in the players
     column. */
  .loan-meter {
    display: inline-flex;
    align-items: baseline;
    gap: 6px;
  }

  .loan-meter-next {
    color: var(--muted);
  }

  .loan-meter-next.is-warn {
    padding: 0 6px;
    border-radius: 3px;
    background: var(--bad);
    color: #fff;
  }

  .header-right {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-shrink: 0;
  }

  .map-link,
  .icon-btn {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 33px;
    padding: 0 11px;
    border: 0;
    border-radius: 3px;
    background: var(--stripe);
    color: var(--ink);
    font: inherit;
    font-size: 17px;
    font-weight: 600;
    line-height: 1;
    text-decoration: none;
    cursor: pointer;
  }

  .icon-btn {
    width: 33px;
    padding: 0;
  }

  .map-link:hover,
  .icon-btn:hover {
    background: var(--line);
  }

  .connection-status {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 3px 8px;
    border-radius: 3px;
    color: var(--up);
    font-size: 16px;
    white-space: nowrap;
  }

  .connection-status.is-connecting {
    color: var(--lamp);
  }

  /* The figures on the board may be old: this must not be missed. */
  .connection-status.is-disconnected,
  .connection-status.is-error {
    background: var(--bad);
    color: #fff;
    font-weight: 700;
  }

  .status-dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    background: currentColor;
  }

  @media (max-width: 900px) {
    .dashboard-header {
      flex-wrap: wrap;
      gap: 8px;
      padding: 8px 12px;
    }

    .header-left {
      gap: 4px 10px;
    }

    /* The phone bar shows it. */
    .stage-badge {
      display: none;
    }

    .map-link,
    .icon-btn {
      height: 40px;
    }

    .icon-btn {
      width: 40px;
    }
  }
</style>
