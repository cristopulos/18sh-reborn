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
   *   │ scoreboard rows │ price board (half the   │ newest-first  │
   *   │ portfolio       │ centre column)          │ event rail    │
   *   │ rules footer    ├─────────────────────────┤               │
   *   │                 │ corporations (half)     │               │
   *   │                 │                         │               │
   *   └─────────────────┴─────────────────────────┴───────────────┘
   *
   * The market and the corporations split the centre column 50/50: the market
   * keeps its resolved board in the top tile, the company grid fills the bottom
   * tile. The company density ladder is driven by the measured height of that
   * tile, so 15+ corporations get shorter cards instead of stealing space from
   * the price board. Every zone is sized by the viewport:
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
      <div class="center-column">
        {#if marketRowCount > 0}
          <section class="zone-card market-card" class:is-tall={markedMarket} class:is-grid={marketRowCount > 1} id="zone-market" aria-label="Stock market">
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
              <CompanyGrid />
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
    background: #eef1f3;
    overflow: hidden;
  }

  /* 1849: which company may start next. */
  .start-order {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.2rem 0.3rem;
    margin-right: auto;
    font-size: max(0.74rem, var(--type-floor, 0px));
    font-weight: 700;
    color: #55636a;
  }

  .start-label {
    margin-right: 0.15rem;
    font-weight: 600;
  }

  .start-slot {
    padding: 0.06rem 0.35rem;
    border-radius: 4px;
    white-space: nowrap;
  }

  .start-slot.is-later {
    background: #eef1f3;
  }

  .start-slot.is-next {
    background: #ffd54a;
    color: #241c00;
  }

  /* --- three-zone mosaic -------------------------------------------------- */
  .dashboard-body {
    display: grid;
    grid-template-columns: minmax(396px, 23%) minmax(0, 1fr) clamp(360px, 26vw, 520px);
    grid-template-rows: minmax(0, 1fr);
    gap: 8px;
    padding: 8px;
    flex: 1;
    min-height: 0;
  }

  .zone-card {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: #fff;
    border-radius: 12px;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
    overflow: hidden;
  }

  .zone-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.4rem 0.7rem 0.35rem;
    border-bottom: 1px solid #e6eaed;
    flex-shrink: 0;
  }

  .zone-head h2 {
    margin: 0;
    font-size: max(0.82rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 1.4px;
    text-transform: uppercase;
    color: #2c3e50;
  }

  .zone-chip {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: max(0.7rem, var(--type-floor, 0px));
    font-weight: 700;
    color: #6d7b82;
    background: #eef1f3;
    padding: 0.08rem 0.4rem;
    border-radius: 4px;
    white-space: nowrap;
  }

  .zone-body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    padding: 0.45rem 0.55rem;
    overflow: hidden;
  }

  /* Zone 1: players */
  .players-card .zone-body {
    gap: 0.35rem;
  }

  /* The loan section sits directly under the portfolio and takes the column's
     slack. That only works if the portfolio stops growing: its block is the
     flex filler today. Scoped to the loan case so old payloads keep the
     pinned-footer column exactly as before. */
  .players-card .zone-body.has-loan-panel :global(.holdings-block) {
    flex: 0 0 auto;
  }

  /* A game with loans needs the height for the loan track: on a big screen the
     repeated column titles and the fixed rules make way. */
  @media (min-width: 901px) {
    .has-loan-panel :global(.holdings-table thead),
    .has-loan-panel :global(.rule-facts) {
      display: none;
    }
  }

  @media (min-width: 901px) and (max-height: 840px) {
    .has-loan-panel :global(.players-table td) {
      padding-block: 0.25rem;
    }

    .has-loan-panel :global(.holdings-table td) {
      padding-block: 0.18rem;
    }
  }

  /* Zone 2: companies over market */
  .center-column {
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-height: 0;
    min-width: 0;
  }

  /* Equal tiles: the price board and the corporations each take half of the
     centre column. The cards' density ladder is driven by the measured tile
     height, so the split never changes with the number of corporations. */
  .companies-card {
    flex: 1 1 0;
    min-height: 0;
  }

  .companies-card .zone-body {
    padding: 0.5rem 0.55rem;
  }

  .market-card {
    flex: 1 1 0;
    min-height: 0;
  }

  /* Eleven rows of prices need more height than eight companies do. */
  .market-card.is-grid {
    flex-grow: 1.35;
  }

  .market-body {
    padding: 0.45rem 0.55rem 0.5rem;
  }

  /* Pre-game / tracker mode: the companies tile is always on screen, so an
     empty roster gets a centred placeholder instead of a blank card. */
  .companies-empty {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    text-align: center;
    gap: 0.35rem;
  }

  .empty-title {
    margin: 0;
    font-size: 1.15rem;
    font-weight: 800;
    color: #65747c;
  }

  .empty-hint {
    margin: 0;
    max-width: 34ch;
    font-size: max(0.85rem, var(--type-floor, 0px));
    color: #65747c;
  }

  /* Zone 3: history */
  .history-body {
    padding: 0.15rem 0.3rem 0.25rem;
  }

  /* --- turn order / priority (players zone footer) ----------------------- */
  .turn-foot {
    display: flex;
    align-items: baseline;
    gap: 0.35rem;
    flex-wrap: wrap;
    padding-top: 0.35rem;
    border-top: 1px solid #edf0f2;
    flex-shrink: 0;
  }

  .turn-label {
    font-size: max(0.56rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 1.4px;
    text-transform: uppercase;
    color: #65747c;
  }

  .turn-list {
    font-size: max(0.72rem, var(--type-floor, 0px));
    font-weight: 600;
    color: #55636a;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }

  .turn-priority {
    margin-left: auto;
    font-size: max(0.68rem, var(--type-floor, 0px));
    font-weight: 800;
    color: #8a6d12;
    background: rgba(230, 201, 106, 0.28);
    border-radius: 4px;
    padding: 0.04rem 0.32rem;
    white-space: nowrap;
  }

  /* --- loading ----------------------------------------------------------- */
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
    font-size: 1.5rem;
    font-weight: 600;
    color: #2c3e50;
    margin: 0 0 0.5rem 0;
  }

  .loading-hint {
    font-size: 1rem;
    color: #65747c;
    margin: 0;
  }

  /* --- narrower desktops -------------------------------------------------- */
  @media (max-width: 1400px) {
    .dashboard-body {
      grid-template-columns: minmax(364px, 26%) minmax(0, 1fr) minmax(340px, 25%);
    }

    .zone-head h2 {
      letter-spacing: 1px;
    }
  }

  /* --- below fullHD the page may scroll again (deliberate fallback) ------- */
  @media (max-width: 900px) {
    .game-dashboard {
      height: auto;
      min-height: 100vh;
      overflow: visible;
    }

    .dashboard-body {
      display: flex;
      flex-direction: column;
      padding: 8px;
    }

    /* Below 900px the mosaic stacks: give each tile a real height instead of
       letting the 50/50 desktop flex basis collapse them to their headers. */
    .center-column {
      flex: 0 0 auto;
    }

    /* Reading order on a phone: players, companies, market, history. The DOM
       order (players / market+companies / history) matches everything except
       the market/companies pair, which CSS order swaps. */
    .center-column .companies-card {
      order: -1;
    }

    /* The price board keeps its pinned tile; the companies tile grows with its
       content instead (the density ladder solves by width on phones), so 11
       cards render at a readable size rather than squeezed into 46vh. */
    .market-card {
      flex: 0 0 auto;
      height: 46vh;
      min-height: 340px;
    }

    /* Taller cells, so two companies on one price keep their names. */
    .market-card.is-tall {
      height: 60vh;
      min-height: 480px;
    }

    /* A board that scrolls sideways is as high as its rows. */
    .market-card:has(:global(.is-scrolling)) {
      height: auto;
      min-height: 0;
    }

    .companies-card {
      flex: 0 0 auto;
      height: auto;
      min-height: 340px;
    }

    /* Visible overflow for the ACTIVE ring; jump targets must land below the
       sticky bar, never under it. */
    .zone-card {
      overflow: visible;
      scroll-margin-top: 96px;
    }

    .history-card {
      height: 60vh;
    }
  }
</style>
