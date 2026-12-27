<script lang="ts">
  import { tick } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import DashboardHeader from './DashboardHeader.svelte';
  import PhoneBar from './PhoneBar.svelte';
  import PlayerList from './PlayerList.svelte';
  import FinalStandings from './FinalStandings.svelte';
  import LoanPanel from './LoanPanel.svelte';
  import RulesFooter from './RulesFooter.svelte';
  import CompanyGrid from './CompanyGrid.svelte';
  import HoldingsTable from './HoldingsTable.svelte';
  import BankPool from './BankPool.svelte';
  import LogPanel from './LogPanel.svelte';
  import PrivatesPanel from './PrivatesPanel.svelte';
  import MarketPanel from './MarketPanel.svelte';
  import YouPanel from './YouPanel.svelte';
  import { loanInterestDue, shownLoanState } from '../loanTrack';
  import { isTurnOf, loadMe, saveMe } from '../me';
  import { finalStandings } from '../playerSummary';
  import { startOrder, zoneNotes } from '../rulesProfile';
  import { gameState } from '../stores';

  /**
   * Read-only wall display — no tabs, no interaction.
   *
   * Three permanent zones are on screen at all times:
   *
   *   ┌ players ────────┬ stock market ───────────┬ history ──────┐
   *   │ scoreboard rows │ price board (the height │ newest-first  │
   *   │ portfolio       │ the table leaves)       │ event rail    │
   *   │ loans           ├─────────────────────────┤               │
   *   │ rules footer    │ companies table         │               │
   *   │                 │ (one row per company)   │               │
   *   └─────────────────┴─────────────────────────┴───────────────┘
   *
   * The companies table is as high as its rows and never takes more than its
   * share of the centre column: with 15+ companies the rows get lower
   * (cardLayout.ts). The market gets the rest. Every zone is sized by the viewport:
   * the market solves its own column / row count, the history rail renders
   * exactly the rows that fit. Nothing scrolls and nothing is hidden behind a
   * control.
   */

  interface Props {
    gameName: string;
    mapHref: string;
    onJoin: () => void;
    onRefresh: () => void;
    onShowSettings: () => void;
  }

  let { gameName, mapHref, onJoin, onRefresh, onShowSettings }: Props = $props();

  let displayGameName = $derived($gameState?.gameName ?? gameName);

  let gameOver = $derived($gameState?.gameOver === true);
  let finalScores = $derived(finalStandings($gameState));

  let currency = $derived($gameState?.currency ?? '$');
  let loanState = $derived(shownLoanState($gameState));
  // 1849 bonds also owe interest, but that game shows no loan figures.
  let loansDueTotal = $derived(loanState ? loanInterestDue($gameState) : 0);

  let order = $derived(startOrder($gameState));
  let markedMarket = $derived(Object.keys(zoneNotes($gameState)).length > 0);

  let marketRowCount = $derived.by(() => {
    const rows = $gameState?.marketLayout?.rows;
    return Array.isArray(rows) ? rows.length : 0;
  });

  /** Prices on a one-line market: on a phone they decide how high it is. */
  let priceCount = $derived(marketRowCount === 1 ? ($gameState?.marketLayout?.rows?.[0]?.length ?? 0) : 0);

  let centerHeight = $state(0);

  let playerCount = $derived(Object.keys($gameState?.players ?? {}).length);
  // Count what the grid actually renders: liquidated shells are filtered out
  // by CompanyGrid, so the header must not claim them.
  let companyCount = $derived(
    Object.values($gameState?.companies ?? {}).filter((company) => company.status !== 'LIQUIDATED')
      .length
  );
  let logCount = $derived($gameState?.log?.length ?? 0);

  // Stock-round pointer: shown in EVERY round. During the SR it marks who acts
  // next; afterwards it stays meaningful — the next SR starts with the player
  // after the last one who acted, which is exactly where the pointer rests
  // (the engine never clears it between rounds). Empty until the first
  // `next sr`.
  let nextSRPlayer = $derived($gameState?.nextSRPlayer ?? '');

  // --- "that's me" (phones only) ---------------------------------------------
  const phone = new MediaQuery('max-width: 900px');
  let savedMe = $derived(loadMe(displayGameName));
  // A saved name that has left the game counts as not chosen.
  let me = $derived(phone.current && savedMe && $gameState?.players?.[savedMe] ? savedMe : '');
  let askMe = $derived(phone.current && !me && savedMe !== '' && playerCount > 0);

  let myTurn = $derived(isTurnOf($gameState, me));

  // '' when the variant has no map.
  let shownMapHref = $derived(
    ['1889 Shikkoku', '18USA', '1830', '1846', '1849', '1860', '1862'].includes($gameState?.rulesProfile?.variant ?? '')
      ? mapHref
      : ''
  );

  async function chooseMe(name: string | null) {
    savedMe = name;
    saveMe(displayGameName, name);
    // The tapped button is gone now: move focus to what replaced it.
    await tick();
    const next = document.getElementById(name === '' ? 'ask-me' : 'zone-you');
    next?.scrollIntoView({ block: 'nearest' });
    next?.focus({ preventScroll: true });
  }
</script>

<div class="game-dashboard">
  <DashboardHeader
    gameName={displayGameName}
    mapHref={shownMapHref}
    {onJoin}
    {onRefresh}
    {onShowSettings}
  />

  {#if $gameState}
    <PhoneBar
      {me}
      {myTurn}
      canAsk={phone.current && savedMe === ''}
      onAsk={() => chooseMe(null)}
    />
  {/if}

  {#if !$gameState}
    <div class="loading-overlay">
      <div class="loading-content">
        <p class="loading-title">Waiting for game data...</p>
        <p class="loading-hint">Make sure the TUI is running and the game name is correct.</p>
      </div>
    </div>
  {:else}
    <div class="dashboard-body">
      {#if me || askMe}
        <YouPanel name={me} {myTurn} mapHref={shownMapHref} onChoose={chooseMe} />
      {/if}

      <!-- ── Zone 1: players + portfolio ─────────────────────────────── -->
      <section class="zone-card players-card" id="zone-players" aria-label="Players">
        <div class="zone-head">
          <h2>{gameOver ? 'Final scores' : 'Players'}</h2>
          <span class="zone-chip">{playerCount}</span>
        </div>
        <div class="zone-body" class:has-loan-panel={loanState !== null}>
          {#if gameOver && finalScores.length > 0}
            <FinalStandings rows={finalScores} />
          {:else}
            <PlayerList nextPlayer={nextSRPlayer} />
          {/if}

          <HoldingsTable />

          <PrivatesPanel />

          <BankPool />

          {#if loanState}
            <LoanPanel {loanState} />
          {/if}

          {#if $gameState?.turnOrder?.length}
            <div class="turn-foot">
              <span class="turn-label">Turn</span>
              <span class="turn-list">{($gameState?.turnOrder ?? []).join(' → ')}</span>
              {#if $gameState?.priorityDeal}
                <span class="turn-priority" title="Priority deal — first pick in the next share round">
                  ★ {$gameState?.priorityDeal}
                </span>
              {/if}
            </div>
          {/if}

          <RulesFooter />
        </div>
      </section>

      <!-- ── Zone 2: companies over the market ───────────────────────── -->
      <div class="center-column" bind:clientHeight={centerHeight}>
        {#if marketRowCount > 0}
          <section class="zone-card market-card" class:is-tall={markedMarket} style:--price-lines={Math.ceil(priceCount / 7) || undefined} id="zone-market" aria-label="Stock market">
            <div class="zone-body market-body">
              <MarketPanel />
            </div>
          </section>
        {/if}

        <section class="zone-card companies-card" id="zone-companies" aria-label="Companies">
          <div class="zone-head">
            <h2>Companies</h2>
            {#if order.length > 0}
              <div class="start-order">
                <span class="start-label">Start order</span>
                {#each order as slot (slot.name)}
                  <span class="start-slot is-{slot.status}">{slot.status === 'started' ? '✓' : ''}{slot.name}{slot.status === 'next' ? ' next' : ''}</span>
                {/each}
              </div>
            {/if}
            {#if loansDueTotal > 0}
              <span class="zone-chip">
                {companyCount} cos&nbsp;·&nbsp;{currency}{loansDueTotal.toLocaleString()} due this OR
              </span>
            {:else}
              <span class="zone-chip">{companyCount}</span>
            {/if}
          </div>
          <div class="zone-body">
            {#if companyCount > 0}
              <CompanyGrid columnHeight={centerHeight} />
            {:else}
              <div class="companies-empty">
                <p class="empty-title">No corporations yet</p>
                <p class="empty-hint">Companies and their stock market appear here as soon as the game creates them.</p>
              </div>
            {/if}
          </div>
        </section>
      </div>

      <!-- ── Zone 3: permanent event history ─────────────────────────── -->
      <aside class="zone-card history-card" id="zone-history" aria-label="History">
        <div class="zone-head">
          <h2>History</h2>
          <span class="zone-chip">{logCount} event{logCount === 1 ? '' : 's'}</span>
        </div>
        <div class="zone-body history-body">
          <LogPanel />
        </div>
      </aside>
    </div>
  {/if}
</div>

<style>
  /* --- shell: pinned to the viewport, never scrolls ---------------------- */
  .game-dashboard {
    display: flex;
    flex-direction: column;
    height: 100vh;
    overflow: hidden;
  }

  /* 1849: which company may start next. */
  .start-order {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 2px 10px;
    margin-right: auto;
    font-size: var(--t-body);
    font-weight: 600;
  }

  .start-label {
    color: var(--muted);
    font-weight: 500;
  }

  .start-slot {
    white-space: nowrap;
  }

  .start-slot.is-later {
    color: var(--muted);
  }

  .start-slot.is-next {
    padding: 0 6px;
    border-radius: 3px;
    background: var(--lamp);
    color: var(--lamp-ink);
    font-weight: 700;
  }

  /* --- three-zone mosaic -------------------------------------------------- */
  .dashboard-body {
    display: grid;
    grid-template-columns: clamp(364px, 22vw, 440px) minmax(0, 1fr) clamp(330px, 23.6vw, 470px);
    grid-template-rows: minmax(0, 1fr);
    gap: 8px;
    padding: 6px 8px 8px;
    flex: 1;
    min-height: 0;
  }

  .zone-card {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--panel);
    border-radius: 3px;
    overflow: hidden;
  }

  .zone-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem 1rem;
    padding: 5px 12px 2px;
    flex-shrink: 0;
  }

  .zone-head h2 {
    margin: 0;
    font-size: var(--t-h2);
    font-weight: 700;
  }

  .zone-chip {
    font-size: var(--t-body);
    color: var(--muted);
    white-space: nowrap;
  }

  .zone-body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    padding: 2px 12px 8px;
    overflow: hidden;
  }

  /* Zone 1: players */
  .players-card .zone-body {
    gap: clamp(4px, 0.8vh, 9px);
  }

  /* The loan section sits directly under the portfolio and takes the column's
     slack, so the portfolio stops growing. */
  .players-card .zone-body.has-loan-panel :global(.holdings-block) {
    flex: 0 0 auto;
  }

  /* A game with loans needs the height for the loan track: the repeated column
     titles and the fixed rules make way. */
  @media (min-width: 901px) {
    .has-loan-panel :global(.holdings-table thead),
    .has-loan-panel :global(.rule-facts) {
      display: none;
    }
  }

  /* Zone 2: companies under the market */
  .center-column {
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-height: 0;
    min-width: 0;
  }

  .companies-card {
    flex: 0 0 auto;
  }

  /* Room for the edges of the rows, which run to the sides of the panel. */
  .companies-card .zone-body {
    padding: 0 5px 5px;
    overflow: visible;
  }

  .market-card {
    flex: 1 1 0;
    min-height: 0;
  }

  .market-body {
    padding: 5px 12px 8px;
  }

  .companies-empty {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 4px 7px 12px;
  }

  .empty-title {
    margin: 0;
    font-size: var(--t-name);
    font-weight: 700;
  }

  .empty-hint {
    margin: 0;
    font-size: var(--t-body);
    color: var(--muted);
  }

  /* Zone 3: history */
  .history-body {
    padding: 0 6px 6px;
  }

  /* --- turn order / priority (players zone footer) ----------------------- */
  .turn-foot {
    display: flex;
    align-items: baseline;
    gap: 2px 8px;
    flex-wrap: wrap;
    margin-top: auto;
    padding-top: 5px;
    border-top: 1px solid var(--line);
    font-size: var(--t-body);
    flex-shrink: 0;
  }

  .turn-label {
    font-weight: 700;
  }

  .turn-list {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }

  .turn-priority {
    margin-left: auto;
    font-weight: 600;
    color: var(--lamp);
    white-space: nowrap;
  }

  /* --- loading ----------------------------------------------------------- */
  .loading-overlay {
    display: flex;
    align-items: center;
    justify-content: center;
    flex: 1;
  }

  .loading-content {
    text-align: center;
    padding: 2rem;
  }

  .loading-title {
    font-size: 1.75rem;
    font-weight: 700;
    margin: 0 0 0.5rem 0;
  }

  .loading-hint {
    font-size: 1.1rem;
    color: var(--muted);
    margin: 0;
  }

  /* --- phones and tablets: one column, the page scrolls ------------------- */
  @media (max-width: 900px) {
    .game-dashboard {
      height: auto;
      min-height: 100vh;
      overflow: visible;
    }

    .dashboard-body {
      display: flex;
      flex-direction: column;
    }

    .center-column {
      flex: 0 0 auto;
    }

    /* Reading order on a phone: players, companies, market, history. */
    .center-column .companies-card {
      order: -1;
    }

    /* As high as its prices need at about 50px wide. */
    .market-card {
      flex: 0 0 auto;
      height: calc(var(--price-lines, 6) * 66px + 84px);
    }

    /* The zones of 1849, 1860 and 1862 need a longer explanation. */
    .market-card.is-tall {
      height: calc(var(--price-lines, 6) * 66px + 170px);
    }

    /* A board that scrolls sideways is as high as its rows. */
    .market-card:has(:global(.is-scrolling)) {
      height: auto;
    }

    /* Jump targets must land below the sticky bar, never under it. */
    .zone-card {
      overflow: visible;
      scroll-margin-top: 96px;
    }

    .history-card {
      height: 70vh;
    }
  }
</style>
