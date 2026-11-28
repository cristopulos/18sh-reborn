<script lang="ts">
  import type { GameState } from '../types';
  import PlayerList from './PlayerList.svelte';
  import CompanyGrid from './CompanyGrid.svelte';
  import HoldingsTable from './HoldingsTable.svelte';
  import LogPanel from './LogPanel.svelte';
  import MarketPanel from './MarketPanel.svelte';
  import { bankRemaining } from '../stores';
  import { roundTypeLabel } from '../roundLabel';
  import { buildFeatureBadges, buildRuleFacts } from '../rulesProfile';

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

  let gameOver = $derived(gameState?.gameOver === true);

  let round = $derived.by(() => {
    const state = gameState;
    if (!state) return '';
    // Named 18USA rounds are spelled out and always spaced: "M&A 3", "Acquisition 2".
    if (state.round === 'MA' || state.round === 'AR') {
      return `${roundTypeLabel(state.round)} ${state.roundNumber}`;
    }
    // 18USA-style sub-round counter present → "OR 3.2" / "SR 3"; legacy payloads keep the old format.
    if (state.orNumber != null) {
      return state.round === 'OR'
        ? `OR ${state.roundNumber}.${state.orNumber}`
        : `${roundTypeLabel(state.round)} ${state.roundNumber}`;
    }
    return `${roundTypeLabel(state.round)}${state.roundNumber}`;
  });

  let currency = $derived(gameState?.currency ?? '$');

  // --- Phase F: rules profile band -----------------------------------------
  // Absent profile (tracker-mode / old payloads) renders nothing at all.

  let rulesProfile = $derived(gameState?.rulesProfile ?? null);

  let rulesFeatures = $derived(buildFeatureBadges(rulesProfile?.features));
  let ruleFacts = $derived(buildRuleFacts(rulesProfile));

  // A tracker-mode profile (marketType 'none', no features, no cert/presidency
  // rules) has nothing to say — keep those games exactly as they look today.
  let showRulesBand = $derived.by(() => {
    if (!rulesProfile) return false;
    if (rulesFeatures.length > 0) return true;
    // More than the bare market fact means the variant has a real ruleset.
    return ruleFacts.length > 1;
  });

  let marketRowCount = $derived.by(() => {
    const rows = gameState?.marketLayout?.rows;
    return Array.isArray(rows) ? rows.length : 0;
  });

  // Loan pool: 70 loans at up to 4 players, 76 at 5+.
  let loanPoolSize = $derived((gameState?.playerCount ?? 0) >= 5 ? 76 : 70);
  let showLoansTaken = $derived(typeof gameState?.loansTaken === 'number');
  let showInterestRate = $derived(typeof gameState?.interestRate === 'number');

  let playerCount = $derived(Object.keys(gameState?.players ?? {}).length);
  let companyCount = $derived(Object.keys(gameState?.companies ?? {}).length);
  let logCount = $derived(gameState?.log?.length ?? 0);

  interface FinalScoreRow {
    name: string;
    netWorth: number;
    cash: number;
    shares: number;
    color: string;
    bankrupt: boolean;
  }

  // Final scores sorted best-first; only rendered when the backend reports gameOver.
  let finalScores = $derived.by((): FinalScoreRow[] => {
    const state = gameState;
    if (!state?.gameOver || !state.finalScores) return [];

    return Object.entries(state.finalScores)
      .map(([name, netWorth]) => {
        const player = state.players?.[name];
        const cash = player?.cash ?? 0;
        return {
          name,
          netWorth,
          cash,
          // Net worth − cash = share value net of short liabilities.
          shares: netWorth - cash,
          color: player?.color ?? '#888888',
          bankrupt: player?.bankrupt === true,
        };
      })
      .sort((a, b) => b.netWorth - a.netWorth);
  });
</script>

<div class="game-dashboard">
  <header class="dashboard-header">
    <div class="header-left">
      <h1>{displayGameName}</h1>
      {#if round && !gameOver}
        <span class="round-badge">{round}</span>
      {/if}
      {#if gameOver}
        <span class="final-badge">Final</span>
      {/if}

      {#if gameState}
        <div class="header-stats">
          <span class="hstat hstat-bank" title="Cash still in the bank">
            Bank {currency}{$bankRemaining.toLocaleString(undefined, { maximumFractionDigits: 0 })}
          </span>
          {#if showLoansTaken}
            <span class="hstat hstat-loans" title="Loans taken / loan pool">
              Loans {gameState.loansTaken}/{loanPoolSize}
            </span>
          {/if}
          {#if showInterestRate}
            <span class="hstat hstat-interest" title="Interest charged per loan">
              Interest {currency}{(gameState.interestRate ?? 0).toLocaleString()}
            </span>
          {/if}
        </div>
      {/if}
    </div>

    <div class="header-right">
      <button class="icon-btn" onclick={onRefresh} title="Refresh connection" aria-label="Refresh connection">
        <span class="refresh-icon">↻</span>
      </button>
      <button class="icon-btn" onclick={onShowSettings} title="Settings" aria-label="Settings">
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
    <div class="dashboard-body">
      <!-- ── Zone 1: players + portfolio ─────────────────────────────── -->
      <section class="zone-card players-card" aria-label="Players">
        <div class="zone-head">
          <h2>{gameOver ? 'Final scores' : 'Players'}</h2>
          <span class="zone-chip">{playerCount}</span>
        </div>
        <div class="zone-body">
          {#if gameOver && finalScores.length > 0}
            <ol class="final-list">
              {#each finalScores as row, index (row.name)}
                <li class="final-row {index === 0 ? 'is-winner' : ''}">
                  <span class="final-rank">{index === 0 ? '👑' : index + 1}</span>
                  <span class="final-name" style="color: {row.color};">
                    <span class="player-dot" style="background-color: {row.color};"></span>
                    {row.name}
                    {#if row.bankrupt}<span class="bankrupt-tag">bankrupt</span>{/if}
                  </span>
                  <span class="final-net">{currency}{row.netWorth.toLocaleString()}</span>
                </li>
              {/each}
            </ol>
          {:else}
            <PlayerList />
          {/if}

          <HoldingsTable />

          {#if gameState.turnOrder?.length}
            <div class="turn-foot">
              <span class="turn-label">Turn</span>
              <span class="turn-list">{gameState.turnOrder.join(' → ')}</span>
              {#if gameState.priorityDeal}
                <span class="turn-priority" title="Priority deal — first pick in the next share round">
                  ★ {gameState.priorityDeal}
                </span>
              {/if}
            </div>
          {/if}

          {#if showRulesBand}
            <section class="rules-foot" aria-label="Rules in this game">
              <span class="rules-kicker">Rules</span>
              <div class="rules-features">
                {#if rulesFeatures.length > 0}
                  {#each rulesFeatures as feature (feature.key)}
                    <span class="feature-pill" data-feature={feature.key} title={feature.title}>{feature.label}</span>
                  {/each}
                {:else}
                  <span class="rules-plain">Standard rules</span>
                {/if}
              </div>
              {#if ruleFacts.length > 0}
                <div class="rule-facts">
                  {#each ruleFacts as fact (fact.key)}
                    <span class="rule-fact" data-fact={fact.key} title={fact.title}>{fact.label}</span>
                  {/each}
                </div>
              {/if}
            </section>
          {/if}
        </div>
      </section>

      <!-- ── Zone 2: companies over the market ───────────────────────── -->
      <div class="center-column">
        {#if marketRowCount > 0}
          <section class="zone-card market-card" aria-label="Stock market">
            <div class="zone-body market-body">
              <MarketPanel />
            </div>
          </section>
        {/if}

        <section class="zone-card companies-card" aria-label="Companies">
          <div class="zone-head">
            <h2>Companies</h2>
            <span class="zone-chip">{companyCount}</span>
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
      <aside class="zone-card history-card" aria-label="History">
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

  /* --- header ------------------------------------------------------------ */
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

  .final-badge {
    background: #e6c96a;
    color: #4a3a10;
    padding: 0.2rem 0.7rem;
    border-radius: 4px;
    font-weight: 800;
    font-size: 0.8rem;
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
    font-size: 0.8rem;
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

  .hstat-interest {
    color: #ddc4f5;
    background: rgba(155, 89, 182, 0.2);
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

  .icon-btn:active {
    transform: scale(0.95);
  }

  .connection-status {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.85rem;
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
    font-size: 0.82rem;
    font-weight: 800;
    letter-spacing: 1.4px;
    text-transform: uppercase;
    color: #2c3e50;
  }

  .zone-chip {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.7rem;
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
    color: #8798a0;
  }

  .empty-hint {
    margin: 0;
    max-width: 34ch;
    font-size: 0.85rem;
    color: #a7b3b9;
  }

  /* Zone 3: history */
  .history-body {
    padding: 0.15rem 0.3rem 0.25rem;
  }

  /* --- final standings (players zone, game over) ------------------------- */
  .final-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
    flex-shrink: 0;
  }

  .final-row {
    display: grid;
    grid-template-columns: 1.6rem minmax(0, 1fr) auto;
    align-items: baseline;
    gap: 0.45rem;
    padding: 0.4rem 0.35rem;
    border-radius: 6px;
    background: #f7f9fa;
  }

  .final-row.is-winner {
    background: linear-gradient(90deg, rgba(230, 201, 106, 0.35), rgba(230, 201, 106, 0.12));
  }

  .final-rank {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.85rem;
    font-weight: 800;
    color: #8a6d12;
    text-align: center;
  }

  .final-name {
    display: flex;
    align-items: baseline;
    gap: 0.35rem;
    font-size: 1rem;
    font-weight: 800;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .final-row.is-winner .final-name {
    font-size: 1.08rem;
  }

  .player-dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    flex-shrink: 0;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.2);
  }

  .final-net {
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 1.15rem;
    font-weight: 800;
    color: #2c3e50;
    white-space: nowrap;
  }

  .bankrupt-tag {
    font-size: 0.55rem;
    font-weight: 800;
    letter-spacing: 0.5px;
    text-transform: uppercase;
    color: #fff;
    background: #7f8c8d;
    border-radius: 4px;
    padding: 0.06rem 0.26rem;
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
    font-size: 0.56rem;
    font-weight: 800;
    letter-spacing: 1.4px;
    text-transform: uppercase;
    color: #95a5a6;
  }

  .turn-list {
    font-size: 0.72rem;
    font-weight: 600;
    color: #55636a;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }

  .turn-priority {
    margin-left: auto;
    font-size: 0.68rem;
    font-weight: 800;
    color: #8a6d12;
    background: rgba(230, 201, 106, 0.28);
    border-radius: 4px;
    padding: 0.04rem 0.32rem;
    white-space: nowrap;
  }

  /* --- rules footer (bottom of the players zone) ------------------------- */
  .rules-foot {
    margin-top: auto;
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.25rem 0.4rem;
    padding-top: 0.4rem;
    border-top: 1px solid #edf0f2;
    flex-shrink: 0;
  }

  .rules-kicker {
    font-size: 0.56rem;
    font-weight: 800;
    letter-spacing: 1.4px;
    text-transform: uppercase;
    color: #95a5a6;
  }

  .rules-features {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.2rem;
  }

  .feature-pill {
    font-size: 0.64rem;
    font-weight: 700;
    color: #1d5c8a;
    background: rgba(52, 152, 219, 0.12);
    border: 1px solid rgba(52, 152, 219, 0.28);
    padding: 0.02rem 0.35rem;
    border-radius: 999px;
    white-space: nowrap;
  }

  .feature-pill[data-feature='ma'] {
    color: #8a5a12;
    background: rgba(243, 156, 18, 0.14);
    border-color: rgba(243, 156, 18, 0.32);
  }

  .rules-plain {
    font-size: 0.64rem;
    font-weight: 600;
    color: #7f8c8d;
  }

  .rule-facts {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.2rem;
    width: 100%;
  }

  .rule-fact {
    font-size: 0.6rem;
    font-weight: 600;
    color: #5f6b70;
    background: #f6f8f9;
    border: 1px solid #e6ebee;
    padding: 0.02rem 0.32rem;
    border-radius: 4px;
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
    color: #7f8c8d;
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

  /* Short viewports: the rules footer is the first thing to go, so the
     scoreboard and portfolio keep their full row height. */
  @media (max-height: 840px) {
    .rules-foot {
      display: none;
    }
  }

  /* --- below fullHD the page may scroll again (deliberate fallback) ------- */
  @media (max-width: 900px) {
    .game-dashboard {
      height: auto;
      min-height: 100vh;
      overflow: visible;
    }

    .dashboard-header {
      flex-wrap: wrap;
      gap: 0.5rem;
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

    .market-card,
    .companies-card {
      flex: 0 0 auto;
      height: 46vh;
      min-height: 340px;
    }

    .zone-card {
      overflow: visible;
    }

    .history-card {
      height: 60vh;
    }

    .rules-foot {
      display: flex;
    }
  }

  @media (max-width: 600px) {
    .header-left h1 {
      font-size: 1.15rem;
    }

    .header-stats {
      display: none;
    }
  }
</style>
