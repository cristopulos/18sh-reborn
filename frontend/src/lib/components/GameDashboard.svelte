<script lang="ts">
  import type { GameState } from '../types';
  import PlayerList from './PlayerList.svelte';
  import CompanyGrid from './CompanyGrid.svelte';
  import HoldingsTable from './HoldingsTable.svelte';
  import AuctionPanel from './AuctionPanel.svelte';
  import LogPanel from './LogPanel.svelte';
  import MarketPanel from './MarketPanel.svelte';
  import DraftPanel from './DraftPanel.svelte';
  import { roundTypeLabel } from '../roundLabel';
  import { buildFeatureBadges, buildRuleFacts } from '../rulesProfile';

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
    // 18USA M&A round: always spelled "M&A", never "MA".
    if (state.round === 'MA') {
      return `${roundTypeLabel('MA')} ${state.roundNumber}`;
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

  let auctionActive = $derived(gameState?.auction?.active === true);

  // 1846 private draft: only when the profile enables it *and* the payload has state.
  // Accepts both the planned `draftState` summary and the engine's `draft` block.
  let showDraft = $derived.by(() => {
    const features = gameState?.rulesProfile?.features;
    if (!Array.isArray(features) || !features.includes('draft')) return false;

    const summary = gameState?.draftState;
    const summaryAvailable = summary && Array.isArray(summary.available) ? summary.available.length : 0;
    const summaryTaken = summary?.takenBy ? Object.keys(summary.takenBy).length : 0;

    const engine = gameState?.draft;
    const engineVisible = engine && Array.isArray(engine.visible) ? engine.visible.length : 0;
    const engineDeck = engine && Array.isArray(engine.deck) ? engine.deck.length : 0;

    return summaryAvailable + summaryTaken + engineVisible + engineDeck > 0;
  });

  // Loan pool: 70 loans at up to 4 players, 76 at 5+.
  let loanPoolSize = $derived((gameState?.playerCount ?? 0) >= 5 ? 76 : 70);
  let showLoansTaken = $derived(typeof gameState?.loansTaken === 'number');
  let showInterestRate = $derived(typeof gameState?.interestRate === 'number');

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

<div class="game-dashboard" class:has-notice={showDraft || auctionActive}>
  <header class="dashboard-header">
    <div class="header-left">
      <h1>{displayGameName}</h1>
      {#if round && !gameOver}
        <span class="round-badge">{round}</span>
      {/if}
      {#if gameOver}
        <span class="final-badge">Final</span>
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

  {#if gameState?.gameOver && finalScores.length > 0}
    <section class="game-over-band" aria-label="Game over — final scores">
      <div class="game-over-heading">
        <span class="game-over-kicker">Game over</span>
        <h2>Final scores</h2>
      </div>
      <div class="final-scores-wrap">
        <table class="final-scores">
          <thead>
            <tr>
              <th class="col-rank">#</th>
              <th class="col-player">Player</th>
              <th class="col-money">Cash</th>
              <th class="col-money">Shares</th>
              <th class="col-money">Net worth</th>
            </tr>
          </thead>
          <tbody>
            {#each finalScores as row, index (row.name)}
              <tr class="final-row {index === 0 ? 'is-winner' : ''}">
                <td class="col-rank rank-cell">
                  {#if index === 0}
                    <span class="winner-crown" aria-label="Winner" title="Winner">👑</span>
                  {:else}
                    <span class="rank-number">{index + 1}</span>
                  {/if}
                </td>
                <td class="col-player">
                  <span class="final-player">
                    <span class="final-dot" style="background-color: {row.color};"></span>
                    <span class="final-name">{row.name}</span>
                    {#if row.bankrupt}
                      <span class="final-bankrupt">bankrupt</span>
                    {/if}
                  </span>
                </td>
                <td class="col-money">{currency}{row.cash.toLocaleString()}</td>
                <td class="col-money">{currency}{row.shares.toLocaleString()}</td>
                <td class="col-money net-worth">{currency}{row.netWorth.toLocaleString()}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </section>
  {/if}

  {#if showRulesBand}
    <section class="rules-band" aria-label="Rules in this game">
      <span class="rules-kicker">Rules</span>
      <div class="rules-features">
        {#if rulesFeatures.length > 0}
          {#each rulesFeatures as feature, index (feature.key)}
            {#if index > 0}
              <span class="feature-sep" aria-hidden="true">·</span>
            {/if}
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

  {#if marketRowCount > 0}
    <section class="market-band" aria-label="Stock market">
      <MarketPanel />
    </section>
  {/if}

  {#if !gameState}
    <div class="loading-overlay">
      <div class="loading-content">
        <p class="loading-title">Waiting for game data...</p>
        <p class="loading-hint">Make sure the TUI is running and the game name is correct.</p>
      </div>
    </div>
  {:else}
    <div class="dashboard-content">
      {#if showDraft || auctionActive}
        <div class="notice-stack">
          {#if showDraft}
            <section class="draft-section">
              <DraftPanel />
            </section>
          {/if}

          {#if auctionActive}
            <section class="auction-section">
              <AuctionPanel />
            </section>
          {/if}
        </div>
      {/if}

      <section class="players-section">
        <div class="section-header">
          <h2>Players</h2>
          {#if gameState}
            <div class="bank-stats">
              <span class="bank-info">
                Bank: {currency}{gameState.bankSize.toLocaleString()}
              </span>
              {#if showLoansTaken}
                <span class="bank-stat loans-stat" title="Loans taken / loan pool">
                  Loans taken: {gameState.loansTaken}/{loanPoolSize}
                </span>
              {/if}
              {#if showInterestRate}
                <span class="bank-stat interest-stat" title="Interest charged per loan">
                  Interest rate: {currency}{(gameState.interestRate ?? 0).toLocaleString()}
                </span>
              {/if}
            </div>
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

      <section class="holdings-section">
        <div class="section-header">
          <h2>Share Holdings</h2>
        </div>
        <div class="section-content">
          <HoldingsTable />
        </div>
      </section>

      <section class="log-section">
        <div class="section-header">
          <h2>History</h2>
          {#if gameState?.log?.length}
            <span class="log-count">{gameState.log.length} event{gameState.log.length === 1 ? '' : 's'}</span>
          {/if}
        </div>
        <div class="section-content">
          <LogPanel />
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

  .final-badge {
    background: #e6c96a;
    color: #4a3a10;
    padding: 0.375rem 0.875rem;
    border-radius: 4px;
    font-weight: 800;
    font-size: var(--font-size-base, 1rem);
    letter-spacing: 2px;
    text-transform: uppercase;
  }

  /* Game-over final-scores band */
  .game-over-band {
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    margin: 0.75rem 1rem 0;
    padding: 0.9rem 1.25rem 1rem;
    background: linear-gradient(135deg, #fffdf5 0%, #fdf1cf 100%);
    border: 1px solid #e6c96a;
    border-left: 6px solid #c9a227;
    border-radius: 10px;
    box-shadow: 0 2px 10px rgba(160, 128, 30, 0.15);
  }

  .game-over-heading {
    display: flex;
    align-items: baseline;
    gap: 0.75rem;
    flex-wrap: wrap;
  }

  .game-over-kicker {
    font-size: 0.72rem;
    font-weight: 800;
    letter-spacing: 2px;
    text-transform: uppercase;
    color: #8a6d12;
  }

  .game-over-heading h2 {
    margin: 0;
    font-size: var(--font-size-lg, 1.25rem);
    font-weight: 800;
    color: #3d3208;
  }

  .final-scores-wrap {
    overflow-x: auto;
    max-height: 40vh;
  }

  .final-scores {
    width: 100%;
    border-collapse: collapse;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.95rem;
  }

  .final-scores th {
    text-align: left;
    font-size: 0.72rem;
    letter-spacing: 0.75px;
    text-transform: uppercase;
    color: #8a6d12;
    padding: 0.3rem 0.65rem;
    border-bottom: 1px solid #e6d9a8;
    white-space: nowrap;
  }

  .final-scores td {
    padding: 0.45rem 0.65rem;
    border-bottom: 1px solid rgba(230, 217, 168, 0.7);
    white-space: nowrap;
  }

  .final-scores tbody tr:last-child td {
    border-bottom: none;
  }

  .final-scores .col-rank {
    width: 2.5rem;
    text-align: center;
  }

  .final-scores .col-money {
    text-align: right;
  }

  .final-player {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    font-family: inherit;
    font-weight: 700;
    color: #3d3208;
  }

  .final-dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    flex-shrink: 0;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.2);
  }

  .final-row.is-winner .final-name {
    font-size: 1.05rem;
  }

  .final-row.is-winner td {
    background: rgba(230, 201, 106, 0.22);
  }

  .winner-crown {
    font-size: 1.1rem;
    line-height: 1;
  }

  .rank-number {
    color: #8a6d12;
    font-weight: 700;
  }

  .net-worth {
    font-weight: 800;
    color: #3d3208;
  }

  .final-bankrupt {
    font-family: inherit;
    font-size: 0.62rem;
    font-weight: 800;
    letter-spacing: 0.5px;
    text-transform: uppercase;
    color: #fff;
    background: #7f8c8d;
    border-radius: 4px;
    padding: 0.08rem 0.3rem;
  }

  /* Phase F: rules summary band (features + resolved ruleset facts) */
  .rules-band {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.4rem 0.7rem;
    margin: 0.75rem 1rem 0;
    padding: 0.45rem 0.9rem;
    background: linear-gradient(135deg, #ffffff 0%, #f2f5f7 100%);
    border: 1px solid #dde4e8;
    border-left: 4px solid #34495e;
    border-radius: 8px;
  }

  .rules-kicker {
    font-size: 0.62rem;
    font-weight: 800;
    letter-spacing: 2px;
    text-transform: uppercase;
    color: #7f8c8d;
  }

  .rules-features {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.3rem;
  }

  .feature-pill {
    font-size: 0.74rem;
    font-weight: 700;
    color: #1d5c8a;
    background: rgba(52, 152, 219, 0.12);
    border: 1px solid rgba(52, 152, 219, 0.28);
    padding: 0.12rem 0.5rem;
    border-radius: 999px;
    white-space: nowrap;
  }

  .feature-pill[data-feature='draft'] {
    color: #5b3f7a;
    background: rgba(155, 89, 182, 0.12);
    border-color: rgba(155, 89, 182, 0.3);
  }

  .feature-pill[data-feature='ma'] {
    color: #8a5a12;
    background: rgba(243, 156, 18, 0.14);
    border-color: rgba(243, 156, 18, 0.32);
  }

  .feature-sep {
    color: #b3bcc1;
    font-weight: 700;
    line-height: 1;
  }

  .rules-plain {
    font-size: 0.74rem;
    font-weight: 600;
    color: #7f8c8d;
  }

  .rule-facts {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.3rem;
    margin-left: auto;
    padding-left: 0.7rem;
    border-left: 1px solid #e3e9ec;
  }

  .rule-fact {
    font-size: 0.68rem;
    font-weight: 600;
    color: #5f6b70;
    background: #fff;
    border: 1px solid #e1e7ea;
    padding: 0.1rem 0.45rem;
    border-radius: 4px;
    white-space: nowrap;
  }

  /* Market band: full-width strip above the dashboard grid */
  .market-band {
    flex-shrink: 0;
    margin: 0.5rem 1rem 0;
    min-width: 0;
  }

  .draft-section {
    grid-column: 1 / -1;
    display: flex;
    flex-direction: column;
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
    grid-template-columns: minmax(320px, 38%) 1fr;
    grid-template-rows: 1fr auto auto;
    gap: 1rem;
    padding: 1rem;
    flex: 1;
    overflow: hidden;
  }

  /* Full-width notice stack (draft / auction panels) above the two-column row.
     With a notice panel the dashboard grows past the viewport and the page
     scrolls, so the players/companies sections keep their natural height
     instead of collapsing into the leftover grid row. */
  .notice-stack {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    min-height: 0;
  }

  .game-dashboard.has-notice {
    height: auto;
    min-height: 100vh;
  }

  .game-dashboard.has-notice .dashboard-content {
    display: block;
    flex: none;
    overflow: visible;
  }

  .game-dashboard.has-notice .notice-stack {
    margin-bottom: 0.75rem;
  }

  .game-dashboard.has-notice .players-section,
  .game-dashboard.has-notice .companies-section,
  .game-dashboard.has-notice .holdings-section,
  .game-dashboard.has-notice .log-section {
    margin-bottom: 0.75rem;
    max-height: none;
  }

  .game-dashboard.has-notice .section-content {
    overflow-y: visible;
  }

  /* Keep a long history bounded inside the stacked layout. */
  .game-dashboard.has-notice .log-section .section-content {
    max-height: 60vh;
    overflow-y: auto;
  }

  .auction-section {
    display: flex;
    flex-direction: column;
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

  .log-section {
    grid-column: 1 / -1;
    display: flex;
    flex-direction: column;
    background: white;
    border-radius: 12px;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
    overflow: hidden;
    max-height: 40vh;
  }

  .log-count {
    font-size: var(--font-size-base, 1rem);
    font-weight: 600;
    color: #5a6a5c;
    background: rgba(90, 106, 92, 0.1);
    padding: 0.375rem 0.75rem;
    border-radius: 6px;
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

  .bank-stats {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 0.5rem;
    flex-wrap: wrap;
  }

  .bank-stat {
    font-size: var(--font-size-sm, 0.875rem);
    font-weight: 600;
    padding: 0.375rem 0.65rem;
    border-radius: 6px;
    white-space: nowrap;
  }

  .loans-stat {
    color: #b35c00;
    background: rgba(243, 156, 18, 0.14);
  }

  .interest-stat {
    color: #6c4b8e;
    background: rgba(155, 89, 182, 0.12);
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
      grid-template-columns: 42% 1fr;
    }
  }

  @media (max-width: 900px) {
    /* Single-column stack: let the page scroll instead of each section collapsing
       (a flex/grid section whose body is a scroll container has zero intrinsic height). */
    .dashboard-content {
      display: block;
      overflow-y: auto;
    }

    .auction-section,
    .draft-section,
    .players-section,
    .companies-section,
    .holdings-section,
    .log-section {
      margin-bottom: 0.75rem;
    }

    .notice-stack {
      margin-bottom: 0.75rem;
    }

    .notice-stack .auction-section,
    .notice-stack .draft-section {
      margin-bottom: 0;
    }

    .rules-band,
    .market-band {
      margin: 0.5rem 0.75rem 0;
    }

    .rule-facts {
      margin-left: 0;
      padding-left: 0;
      border-left: none;
      width: 100%;
    }

    .game-over-band {
      margin: 0.5rem 0.75rem 0;
    }

    .final-scores-wrap {
      max-height: none;
    }

    .players-section,
    .companies-section,
    .holdings-section,
    .log-section {
      grid-row: auto;
      max-height: none;
    }

    .section-content {
      overflow-y: visible;
    }

    /* Keep the history bounded so a 200-entry log doesn't stretch the page. */
    .log-section .section-content {
      max-height: 60vh;
      overflow-y: auto;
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

    .game-over-band {
      margin: 0.5rem 0.5rem 0;
      padding: 0.75rem 0.85rem;
    }

    .rules-band {
      margin: 0.5rem 0.5rem 0;
      padding: 0.4rem 0.6rem;
      gap: 0.3rem 0.5rem;
    }

    .feature-pill {
      font-size: 0.68rem;
      padding: 0.1rem 0.42rem;
    }

    .rule-fact {
      font-size: 0.62rem;
      padding: 0.08rem 0.38rem;
    }

    .market-band {
      margin: 0.5rem 0.5rem 0;
    }

    .section-header {
      flex-direction: column;
      align-items: flex-start;
      gap: 0.5rem;
      padding: 0.75rem 0.85rem;
    }

    .bank-stats {
      width: 100%;
      justify-content: flex-start;
      gap: 0.35rem;
    }

    .bank-stat {
      font-size: 0.78rem;
      padding: 0.3rem 0.5rem;
    }

    .final-scores {
      font-size: 0.85rem;
    }

    /* Narrow screens: drop the shares column, net worth is what matters. */
    .final-scores .col-money:nth-child(4),
    .final-scores td:nth-child(4) {
      display: none;
    }
  }
</style>
