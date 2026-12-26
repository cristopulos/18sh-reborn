<script lang="ts">
  import { tick } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import PlayerList from './PlayerList.svelte';
  import CompanyGrid from './CompanyGrid.svelte';
  import HoldingsTable from './HoldingsTable.svelte';
  import BankPool from './BankPool.svelte';
  import LogPanel from './LogPanel.svelte';
  import MarketPanel from './MarketPanel.svelte';
  import YouPanel from './YouPanel.svelte';
  import { loadMe, saveMe } from '../me';
  import { bankRemaining, connectionStatus, gameState } from '../stores';
  import { roundTypeLabel } from '../roundLabel';
  import {
    buildFeatureBadges,
    buildOptionBadges,
    buildRuleFacts,
    stageLabel,
    stageTitle,
    startOrder,
    zoneNotes,
  } from '../rulesProfile';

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

  let displayGameName = $derived($gameState?.gameName ?? gameName);

  let gameOver = $derived($gameState?.gameOver === true);

  let round = $derived.by(() => {
    const state = $gameState;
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

  let currency = $derived($gameState?.currency ?? '$');

  // --- Phase F: rules profile band -----------------------------------------
  // Absent profile (tracker-mode / old payloads) renders nothing at all.

  let rulesProfile = $derived($gameState?.rulesProfile ?? null);

  // 1849 options sit with the other optional rules; 1849 and 1862 have no others.
  let options = $derived(buildOptionBadges($gameState));
  let rulesFeatures = $derived([...options, ...buildFeatureBadges(rulesProfile?.features)]);
  let stage = $derived(stageLabel($gameState));
  let order = $derived(startOrder($gameState));
  let markedMarket = $derived(Object.keys(zoneNotes($gameState)).length > 0);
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

  // --- phone sticky bar ------------------------------------------------------
  // The bar is phones-only (CSS below): round chip, who is acting and jump
  // links. Desktop keeps the pinned header and renders nothing here.
  let actingCompany = $derived($gameState?.activeCompany ?? '');
  let actingCompanyColor = $derived(
    actingCompany ? ($gameState?.companies?.[actingCompany]?.color ?? '#888888') : '#888888'
  );
  let actingPresident = $derived(
    actingCompany ? ($gameState?.companies?.[actingCompany]?.president ?? '') : ''
  );

  // --- "that's me" (phones only) ---------------------------------------------
  const phone = new MediaQuery('max-width: 900px');
  let savedMe = $derived(loadMe(displayGameName));
  // A saved name that has left the game counts as not chosen.
  let me = $derived(phone.current && savedMe && $gameState?.players?.[savedMe] ? savedMe : '');
  let askMe = $derived(phone.current && !me && savedMe !== '' && playerCount > 0);

  // Only what the state says outright: the president of the company operating
  // now, or the stock-round pointer. Merger rounds broadcast no turn.
  let myTurn = $derived.by(() => {
    const state = $gameState;
    if (!me || gameOver || state?.players[me].bankrupt) return false;
    if (state?.round === 'OR') return actingPresident === me;
    return state?.round === 'SR' && nextSRPlayer === me;
  });

  let hasMap = $derived(
    ['1889 Shikkoku', '18USA', '1830', '1846', '1849', '1862'].includes($gameState?.rulesProfile?.variant ?? '')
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

  // --- loan track (broadcast loanState; nothing is re-derived without it) ---
  // Every game carries a loan block, but only variants with loans show it.
  let loanState = $derived(
    rulesProfile && !rulesProfile.features?.includes('loans') ? null : ($gameState?.loanState ?? null)
  );

  // Loans in the pool. The state counter is authoritative when present; the
  // rate track is only used if an older payload omits it.
  let loansTaken = $derived.by(() => {
    if (!loanState) return 0;
    const state = $gameState;
    if (typeof state?.loansTaken === 'number') return state.loansTaken;

    const brackets = (loanState.brackets ?? []).filter((n) => typeof n === 'number' && n > 0);
    const step = loanState.nextRate > loanState.rate ? loanState.nextRate - loanState.rate : 0;
    if (step <= 0 || brackets.length === 0) {
      return loanState.loansToNextRate === 0 ? loanState.poolSize : 0;
    }
    const index = Math.round(loanState.rate / step) - 1;
    const end = brackets[Math.max(0, Math.min(index, brackets.length - 1))];
    return Math.max(0, Math.min(loanState.poolSize, end - loanState.loansToNextRate));
  });

  interface LoanSegment {
    rate: number;
    span: number;
    state: 'exhausted' | 'active' | 'future';
    takenInBracket: number;
    remaining: number;
  }

  // One segment per rate step. Widths follow the bracket spans (a 5-loan
  // bracket is as wide as its share of the pool); states drive the colour.
  let loanSegments = $derived.by((): LoanSegment[] => {
    const ls = loanState;
    if (!ls) return [];
    const brackets = (ls.brackets ?? [])
      .filter((n) => typeof n === 'number' && n > 0)
      .sort((a, b) => a - b);
    if (brackets.length === 0) return [];

    // Uniform step ladder: nextRate − rate, or rate / segments at the cap.
    const step =
      ls.nextRate > ls.rate ? ls.nextRate - ls.rate : Math.max(1, Math.round(ls.rate / brackets.length));
    const taken = loansTaken;
    const activeIndex = brackets.findIndex((end) => taken < end);

    return brackets.map((end, index) => {
      const prev = index === 0 ? 0 : brackets[index - 1];
      const takenInBracket = Math.max(0, Math.min(taken - prev, end - prev));
      const state: LoanSegment['state'] =
        taken >= end ? 'exhausted' : index === activeIndex ? 'active' : 'future';
      return {
        rate: step * (index + 1),
        span: end - prev,
        state,
        takenInBracket,
        remaining: Math.max(0, end - prev - takenInBracket),
      };
    });
  });

  // Two rows of brackets keep each tile wide enough for a readable rate and
  // count (14 → 7+7, the 12-bracket 5+p ladder → 6+6).
  let bracketColumns = $derived(Math.max(1, Math.ceil(loanSegments.length / 2)));
  let loansDueTotal = $derived.by(() => {
    if (!loanState) return 0;
    let total = 0;
    for (const company of Object.values($gameState?.companies ?? {})) {
      if (typeof company.interestDue === 'number' && company.interestDue > 0) {
        total += company.interestDue;
      }
    }
    return total;
  });

  interface LoanDebtor {
    name: string;
    loans: number;
    amount: number;
    isNext: boolean;
    distressed: boolean;
    color: string;
  }

  // Per-company debt ledger for the players-column loan section: only corps
  // with loans, biggest amount first. Amounts mirror the card rows (due now or
  // loans × current rate between ORs).
  let loanDebtors = $derived.by((): LoanDebtor[] => {
    const ls = loanState;
    if (!ls) return [];
    const out: LoanDebtor[] = [];
    for (const [name, company] of Object.entries($gameState?.companies ?? {})) {
      const loans = typeof company.loans === 'number' && company.loans > 0 ? company.loans : 0;
      if (loans === 0) continue;
      const dueNow = typeof company.interestDue === 'number' ? company.interestDue : 0;
      out.push({
        name,
        loans,
        amount: dueNow > 0 ? dueNow : loans * ls.rate,
        isNext: dueNow <= 0,
        distressed: dueNow > 0 && company.cash < dueNow,
        color: company.color || '#888888',
      });
    }
    return out.sort((a, b) => b.amount - a.amount || a.name.localeCompare(b.name));
  });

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
    const state = $gameState;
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
        {#if stage}<span class="stage-badge" title={stageTitle($gameState)}>{stage}</span>{/if}
      {/if}
      {#if gameOver}
        <span class="final-badge">Final</span>
      {/if}

      {#if $gameState}
        <div class="header-stats">
          <span class="hstat hstat-bank" title="Cash still in the bank">
            Bank {currency}{$bankRemaining.toLocaleString(undefined, { maximumFractionDigits: 0 })}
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
      {#if hasMap}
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

  {#if $gameState}
    <!-- Phones only (see the media query in the styles): round, actor and
         section jumps. The 44px rows are the tap targets. -->
    <nav class="phone-bar" aria-label="Round and section navigation">
      <div class="phone-bar-row" class:is-mine={myTurn}>
        <span class="phone-round" class:is-final={gameOver}>{gameOver ? 'Final' : round}</span>
        {#if stage && !gameOver}<span class="stage-badge">{stage}</span>{/if}
        {#if !gameOver}
          {#if myTurn}
            <span class="phone-actor">
              <span class="my-turn">Your turn</span>
              {#if $gameState.round === 'OR'}
                <span class="actor-dot" style="background-color: {actingCompanyColor};"></span>
                <span class="actor-name">{actingCompany}</span>
              {/if}
            </span>
          {:else if actingCompany}
            <span class="phone-actor">
              <span class="actor-dot" style="background-color: {actingCompanyColor};"></span>
              <span class="actor-name">{actingCompany}</span>
              {#if actingPresident}<span class="actor-pres">{actingPresident}</span>{/if}
            </span>
          {:else if nextSRPlayer}
            <span class="phone-actor">
              <span class="actor-label">Next SR</span>
              <span class="actor-name">{nextSRPlayer}</span>
            </span>
          {/if}
        {/if}
        {#if me}
          <a class="phone-me" href="#zone-you">You</a>
        {:else if phone.current && savedMe === ''}
          <button class="phone-me" id="ask-me" onclick={() => chooseMe(null)}>Who are you?</button>
        {/if}
      </div>
      <div class="phone-jumps">
        <a href="#zone-players">Players</a>
        <a href="#zone-companies">Companies</a>
        {#if marketRowCount > 0}<a href="#zone-market">Market</a>{/if}
        <a href="#zone-history">History</a>
      </div>
    </nav>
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
        <YouPanel name={me} {myTurn} mapHref={hasMap ? mapHref : ''} onChoose={chooseMe} />
      {/if}

      <!-- ── Zone 1: players + portfolio ─────────────────────────────── -->
      <section class="zone-card players-card" id="zone-players" aria-label="Players">
        <div class="zone-head">
          <h2>{gameOver ? 'Final scores' : 'Players'}</h2>
          <span class="zone-chip">{playerCount}</span>
        </div>
        <div class="zone-body" class:has-loan-panel={loanState !== null}>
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
            <PlayerList nextPlayer={nextSRPlayer} />
          {/if}

          <HoldingsTable />

          <BankPool />

          {#if loanState}
            <section class="loan-panel" aria-label="Loan pool and rate track">
              <div class="loan-head">
                <h3>Loan pool</h3>
              </div>

              <div class="loan-hero">
                <span class="loan-rate">
                  <span class="loan-rate-value">{currency}{loanState.rate}</span>
                  <span class="loan-rate-caption">per loan</span>
                </span>
                {#if loanState.loansToNextRate <= 0 && loanState.nextRate <= loanState.rate}
                  <span class="loan-next is-cap">AT CAP</span>
                {:else if loanState.loansToNextRate <= 0}
                  <span class="loan-next" class:is-warn={true}>next {currency}{loanState.nextRate}</span>
                {:else}
                  <span
                    class="loan-next"
                    class:is-warn={loanState.loansToNextRate === 1}
                  >{loanState.loansToNextRate} → {currency}{loanState.nextRate}</span>
                {/if}
              </div>

              <div class="loan-brackets" style="--bracket-columns: {bracketColumns};">
                {#each loanSegments as segment}
                  <span
                    class="loan-bracket is-{segment.state}"
                  >
                    <span class="bracket-rate">{segment.rate}</span>
                    <span class="bracket-count">{segment.remaining}L</span>
                  </span>
                {/each}
              </div>

              {#if loanDebtors.length > 0}
                <div class="loan-ledger">
                  <div class="loan-ledger-head">
                    <span>Debt by company</span>
                    <span>{currency}{loansDueTotal.toLocaleString()} due this OR</span>
                  </div>
                  <div class="loan-ledger-list">
                    {#each loanDebtors as debtor (debtor.name)}
                      <div class="ledger-row" class:is-distress={debtor.distressed}>
                        <span class="ledger-dot" style="background-color: {debtor.color};"></span>
                        <span class="ledger-name">{debtor.name}</span>
                        <span class="ledger-loans">{debtor.loans} loan{debtor.loans === 1 ? '' : 's'}</span>
                        <span class="ledger-amount">
                          {#if debtor.distressed}<span class="ledger-alert" aria-hidden="true">!</span>{/if}
                          {currency}{debtor.amount.toLocaleString()}<span class="ledger-suffix">{debtor.isNext ? '/OR next' : 'due'}</span>
                        </span>
                      </div>
                    {/each}
                  </div>
                </div>
              {/if}
            </section>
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

          {#if showRulesBand}
            <section class="rules-foot" class:has-options={options.length > 0} aria-label="Rules in this game">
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
          <section class="zone-card market-card" class:is-tall={markedMarket} id="zone-market" aria-label="Stock market">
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

  /* 1849 phase, or the LNER in 1862. */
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

  /* 1849: which company may start next. */
  .start-order {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.2rem 0.3rem;
    margin-right: auto;
    font-size: 0.74rem;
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

  /* Header loan chip: current rate and the next step only — loan counts live
     on the bracket segments in the players column. */
  .loan-meter {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.14rem 0.45rem;
  }

  .loan-meter-label {
    font-size: 0.6rem;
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
    font-size: 0.56rem;
    font-weight: 700;
    opacity: 0.8;
  }

  .loan-meter-next {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.7rem;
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

  /* --- phone sticky bar (hidden on desktop, the header carries everything) */
  .phone-bar {
    display: none;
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

  /* The loan section sits directly under the portfolio and takes the column's
     slack. That only works if the portfolio stops growing: its block is the
     flex filler today. Scoped to the loan case so old payloads keep the
     pinned-footer column exactly as before. */
  .players-card .zone-body.has-loan-panel :global(.holdings-block) {
    flex: 0 0 auto;
  }

  .loan-panel {
    flex: 1 1 auto;
    min-height: 0;
    container-type: size;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.5rem 0.55rem 0.55rem;
    border-top: 1px solid #e6eaed;
    background: linear-gradient(180deg, #fffdf6, #ffffff);
    overflow: hidden;
  }

  .loan-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem;
    flex-shrink: 0;
  }

  .loan-head h3 {
    margin: 0;
    font-size: 0.7rem;
    font-weight: 800;
    letter-spacing: 1.2px;
    text-transform: uppercase;
    color: #55636a;
  }

  .loan-hero {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-shrink: 0;
  }

  .loan-rate {
    display: flex;
    align-items: baseline;
    gap: 0.4rem;
    flex-shrink: 0;
  }

  .loan-rate-value {
    display: inline-block;
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 2.9rem;
    font-weight: 800;
    line-height: 1.15;
    color: #2c3e50;
  }

  .loan-rate-caption {
    font-size: 0.62rem;
    font-weight: 800;
    letter-spacing: 1px;
    text-transform: uppercase;
    color: #9a8a6a;
  }

  .loan-next {
    margin-left: auto;
    flex-shrink: 0;
    padding: 0.28rem 0.6rem;
    border-radius: 6px;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 1rem;
    font-weight: 800;
    color: #8a5a00;
    background: #fff3d6;
    white-space: nowrap;
  }

  .loan-next.is-warn {
    background: #c0392b;
    color: #fff;
  }

  .loan-next.is-cap {
    background: #2c3e50;
    color: #fff;
  }

  .loan-brackets {
    display: grid;
    grid-template-columns: repeat(var(--bracket-columns, 7), minmax(0, 1fr));
    gap: 6px 2px;
    min-width: 0;
    flex-shrink: 0;
  }

  .loan-bracket {
    min-width: 0;
    min-height: 46px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
    border-radius: 5px;
    padding: 2px 1px;
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    line-height: 1;
    background: #eef1f3;
    color: #8798a0;
  }

  .bracket-rate {
    font-size: 1.05rem;
    font-weight: 800;
  }

  .bracket-count {
    font-size: 0.78rem;
    font-weight: 800;
    letter-spacing: 0.2px;
  }

  .loan-bracket.is-exhausted {
    background: #f6dfb3;
    color: #8a6a1f;
  }

  .loan-bracket.is-active {
    background: #f5b301;
    color: #241c00;
    outline: 2px solid #b26a00;
    outline-offset: -2px;
    z-index: 1;
  }

  .loan-bracket.is-active .bracket-rate {
    font-size: 1.12rem;
    font-weight: 800;
  }

  .loan-bracket.is-active .bracket-count {
    font-size: 0.82rem;
    font-weight: 900;
  }

  /* Debt ledger: the per-company tally that the extra room affords. */
  .loan-ledger {
    flex: 1 1 auto;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    padding-top: 0.4rem;
    border-top: 1px solid #eef1f3;
    overflow: hidden;
  }

  .loan-ledger-head {
    display: flex;
    justify-content: space-between;
    gap: 0.5rem;
    font-size: 0.6rem;
    font-weight: 800;
    letter-spacing: 0.8px;
    text-transform: uppercase;
    color: #8798a0;
    flex-shrink: 0;
  }

  .loan-ledger-list {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-height: 0;
  }

  .ledger-row {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    min-width: 0;
    padding: 0.18rem 0.3rem;
    border-radius: 4px;
    font-size: 0.85rem;
  }

  .ledger-row:nth-child(odd) {
    background: rgba(44, 62, 80, 0.035);
  }

  .ledger-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    flex-shrink: 0;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.15);
  }

  .ledger-name {
    font-weight: 800;
    color: #2c3e50;
    flex-shrink: 0;
  }

  .ledger-loans {
    font-size: 0.72rem;
    font-weight: 700;
    color: #95a5a6;
    white-space: nowrap;
    flex-shrink: 0;
  }

  .ledger-amount {
    margin-left: auto;
    display: inline-flex;
    align-items: baseline;
    gap: 0.2rem;
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 0.92rem;
    font-weight: 800;
    color: #2c3e50;
    white-space: nowrap;
    flex-shrink: 0;
  }

  .ledger-suffix {
    font-size: 0.55rem;
    font-weight: 700;
    letter-spacing: 0.3px;
    text-transform: uppercase;
    opacity: 0.7;
  }

  .ledger-alert {
    font-weight: 900;
    color: #b03a2e;
  }

  .ledger-row.is-distress {
    background: #fbeae7;
  }

  .ledger-row.is-distress .ledger-name,
  .ledger-row.is-distress .ledger-amount {
    color: #b03a2e;
  }

  /* Squeezed players column (a huge portfolio): shed the loan section from the
     bottom up instead of clipping it. Real games never reach the last step. */
  @container (max-height: 240px) {
    .loan-ledger {
      display: none;
    }
  }

  @container (max-height: 160px) {
    .loan-brackets {
      display: none;
    }
  }

  @container (max-height: 90px) {
    .loan-head {
      display: none;
    }

    .loan-rate-value {
      font-size: 1.9rem;
    }
  }

  @container (max-height: 48px) {
    .loan-hero {
      display: none;
    }
  }

  /* A short section (1366/1280): the two rows stay, the rate labels go and the
     tiles shrink to one line so the counts and the ledger still fit. */
  @container (max-height: 470px) {
    .bracket-rate {
      display: none;
    }

    .loan-brackets {
      gap: 4px 2px;
    }

    .loan-bracket {
      min-height: 28px;
      gap: 0;
    }

    .bracket-count,
    .loan-bracket.is-active .bracket-count {
      font-size: 0.95rem;
    }

    .loan-rate-value {
      font-size: 2.5rem;
    }
  }

  /* Short players column (1366/1280, or a long roster): the counts never
     leave; only the per-segment rate labels are dropped, the big numeral
     carries the rate. Tiles become single-line and the ledger tightens so all
     debtor rows stay inside the section. */
  @container (max-width: 355px) {
    .bracket-rate {
      display: none;
    }

    .loan-brackets {
      gap: 4px 2px;
    }

    .loan-bracket {
      min-height: 28px;
      gap: 0;
    }

    .bracket-count,
    .loan-bracket.is-active .bracket-count {
      font-size: 0.95rem;
    }

    .loan-rate-value {
      font-size: 2.5rem;
    }

    .loan-panel {
      gap: 0.4rem;
    }

    .loan-ledger {
      gap: 0.15rem;
    }

    .ledger-row {
      font-size: 0.76rem;
      padding: 0.06rem 0.26rem;
    }

    .ledger-name {
      font-size: 0.8rem;
    }

    .ledger-amount {
      font-size: 0.84rem;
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
    .rules-foot:not(.has-options) {
      display: none;
    }

    .has-options .rule-facts {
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

    /* Sticky bar: round + actor above, jump links below; both rows are
       44px-high tap targets. */
    .phone-bar {
      display: flex;
      flex-direction: column;
      position: sticky;
      top: 0;
      z-index: 30;
      background: #2c3e50;
      color: #ecf0f1;
      box-shadow: 0 2px 8px rgba(0, 0, 0, 0.28);
      flex-shrink: 0;
    }

    .phone-bar-row {
      display: flex;
      align-items: center;
      gap: 0.55rem;
      min-height: 44px;
      padding: 0.25rem 0.7rem;
      min-width: 0;
    }

    .phone-round {
      flex-shrink: 0;
      background: #3498db;
      color: #fff;
      padding: 0.2rem 0.6rem;
      border-radius: 4px;
      font-weight: 800;
      font-size: 0.95rem;
      letter-spacing: 0.3px;
      white-space: nowrap;
    }

    .phone-round.is-final {
      background: #e6c96a;
      color: #4a3a10;
    }

    /* The bar below shows it. */
    .dashboard-header .stage-badge {
      display: none;
    }

    .phone-bar .stage-badge {
      padding: 0.2rem 0.4rem;
      font-size: 0.85rem;
    }

    .phone-actor {
      display: flex;
      align-items: center;
      gap: 0.4rem;
      min-width: 0;
      font-size: 0.95rem;
    }

    .actor-label {
      flex-shrink: 0;
      font-size: 0.6rem;
      font-weight: 800;
      letter-spacing: 0.8px;
      text-transform: uppercase;
      color: #b9c7d1;
    }

    .actor-dot {
      width: 10px;
      height: 10px;
      border-radius: 50%;
      flex-shrink: 0;
      box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.35);
    }

    .actor-name {
      font-family: 'SF Mono', Monaco, monospace;
      font-weight: 800;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
      min-width: 0;
    }

    /* A long president name gives way, never the ticker. */
    .actor-dot + .actor-name {
      flex-shrink: 0;
    }

    .actor-pres {
      font-size: 0.78rem;
      font-weight: 600;
      color: #b9c7d1;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
      min-width: 0;
    }

    /* Gold like the "Next" chip and the active company's ring. */
    .phone-bar-row.is-mine {
      background: #ffd54a;
      color: #241c00;
    }

    .phone-bar-row.is-mine .phone-round {
      background: #2c3e50;
    }

    .my-turn {
      flex-shrink: 0;
      font-weight: 800;
    }

    .phone-me {
      display: flex;
      align-items: center;
      flex-shrink: 0;
      min-height: 44px;
      margin: -0.25rem -0.7rem -0.25rem auto;
      padding: 0 0.9rem;
      border: 0;
      background: none;
      color: inherit;
      font: inherit;
      font-size: 0.9rem;
      font-weight: 700;
      text-decoration: underline;
      text-underline-offset: 3px;
      cursor: pointer;
    }

    .phone-jumps {
      display: flex;
      border-top: 1px solid rgba(255, 255, 255, 0.14);
    }

    .phone-jumps a {
      flex: 1;
      display: flex;
      align-items: center;
      justify-content: center;
      min-height: 44px;
      color: #ecf0f1;
      text-decoration: none;
      font-size: 0.72rem;
      font-weight: 700;
      letter-spacing: 0.6px;
      text-transform: uppercase;
    }

    .phone-jumps a + a {
      border-left: 1px solid rgba(255, 255, 255, 0.14);
    }

    .phone-jumps a:active {
      background: rgba(255, 255, 255, 0.16);
    }

    /* The loan section is no longer squeezed into the players column's slack:
       it grows with its content, and the height-keyed container steps stop
       reacting — size containment would be the wrong axis here. */
    .loan-panel {
      flex: 0 0 auto;
      container-type: inline-size;
      overflow: visible;
    }

    /* The ≤355px width step below hides the per-bracket rates for squeezed
       desktop columns; a phone's full-width panel shows them again. */
    .loan-panel .bracket-rate {
      display: block;
    }

    .rules-foot {
      display: flex;
    }

    .has-options .rule-facts {
      display: flex;
    }
  }

  @media (max-width: 600px) {
    .header-left h1 {
      font-size: 1.15rem;
    }
  }

  /* The bar adds no motion of its own; keep it that way when the user asks
     for reduced motion. */
  @media (prefers-reduced-motion: reduce) {
    .phone-bar,
    .phone-jumps a {
      transition: none;
      animation: none;
    }
  }
</style>
