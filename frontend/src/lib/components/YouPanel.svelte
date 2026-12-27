<script lang="ts">
  import { gameState } from '../stores';
  import { companyStyle, resolveCompanyColors } from '../companyColors';
  import { buildPlayerSummaries } from '../playerSummary';
  import { BOND, hasBond } from '../rulesProfile';

  /**
   * Phones only: "Who are you?" until a name is picked, then that player's own
   * cash, shares and companies. Read-only; everything here is also shown
   * further down the dashboard.
   */

  interface Props {
    /** The chosen player, or '' to ask. */
    name: string;
    /** The state says this player acts now. */
    myTurn: boolean;
    /** '' when the variant has no map. */
    mapHref: string;
    /** A name, '' for "Not now", null to forget the choice. */
    onChoose: (name: string | null) => void;
  }

  let { name, myTurn, mapHref, onChoose }: Props = $props();

  let players = $derived(Object.values($gameState?.players ?? {}));
  let me = $derived(buildPlayerSummaries($gameState).find((s) => s.name === name));

  let variant = $derived($gameState?.gameVariant ?? '');

  /** What is special about a share you hold (1849, 1860, 1862). */
  function shareNote(ticker: string): string {
    const company = $gameState?.companies?.[ticker];
    if (variant === '1849' && company?.lastCert === name) return 'with the last 20%';
    if (variant === '1860' && $gameState?.options?.fullvalue && !company?.operated) return '';
    if (['1860', '1862'].includes(variant) && company?.trainless) return 'counts half';
    return '';
  }

  let gameOver = $derived($gameState?.gameOver === true);
  let operating = $derived($gameState?.round === 'OR' && !gameOver);
  let activeCompany = $derived(operating ? ($gameState?.activeCompany ?? '') : '');

  let privates = $derived(
    ($gameState?.privates ?? []).filter((p) => p.owner === name && !p.closed)
  );
  let companies = $derived(
    Object.entries($gameState?.companies ?? {}).filter(
      ([, company]) => company.president === name && company.status !== 'LIQUIDATED'
    )
  );

  function money(value: number): string {
    return `${$gameState?.currency ?? '$'}${value.toLocaleString()}`;
  }

  function chipStyle(company: string): string {
    const colors = resolveCompanyColors(
      $gameState?.gameVariant ?? '',
      company,
      $gameState?.companies?.[company]
    );
    return companyStyle(colors);
  }
</script>

<section
  class="you"
  id="zone-you"
  tabindex="-1"
  aria-labelledby="you-title"
  style:--me={me?.player.color ?? '#3498db'}
>
  {#if !me}
    <h2 id="you-title">Who are you?</h2>
    <p class="hint">Pick your name to see your own cash, shares and companies first on this phone.</p>
    <div class="names">
      {#each players as player (player.name)}
        <button class="name-btn" onclick={() => onChoose(player.name)}>
          <span class="dot" style="background-color: {player.color};"></span>
          <span class="wrap">{player.name}</span>
        </button>
      {/each}
    </div>
    <button class="quiet" onclick={() => onChoose('')}>Not now</button>
  {:else}
    <div class="head">
      <h2 id="you-title">
        <span class="kicker">You</span>
        <span class="wrap">{name}</span>
        {#if me.player.bankrupt}<span class="tag is-out">Bankrupt</span>{/if}
      </h2>
      <button class="quiet" onclick={() => onChoose(null)}>Not you?</button>
    </div>

    <div role="status">
      {#if myTurn}
        <p class="turn">
          <strong>Your turn</strong>
          <span>{activeCompany ? `${activeCompany} is operating` : 'Stock round'}</span>
        </p>
      {/if}
    </div>

    <dl class="money">
      <div class="cash">
        <dt>Cash</dt>
        <dd>{money(me.cash)}</dd>
      </div>
      <div>
        <dt>{gameOver ? 'Final score' : 'Net worth'}</dt>
        <dd>{money((gameOver ? $gameState?.finalScores?.[name] : undefined) ?? me.total)}</dd>
      </div>
      {#if me.certLimit > 0}
        <div class:is-over={me.overCertLimit}>
          <dt>Certificates</dt>
          <dd>
            {me.certCount} of {me.certLimit}
            {#if me.overCertLimit}<span class="over">Over the limit</span>{/if}
          </dd>
        </div>
      {/if}
      {#if me.overHolding.length > 0}
        <div class="is-over">
          <dt>Shares</dt>
          <dd>
            {me.overHolding.join(', ')}
            <span class="over">Over 60%</span>
          </dd>
        </div>
      {/if}
    </dl>

    {#if mapHref}
      <a class="map" href={mapHref}>Open the map</a>
    {/if}

    <h3>Your shares</h3>
    {#if me.holdings.length === 0 && me.shorts.length === 0}
      <p class="none">You have no shares.</p>
    {:else}
      <ul>
        {#each me.holdings as holding (holding.company)}
          <li class="holding">
            <span class="chip" style={chipStyle(holding.company)}>{holding.company}</span>
            <span class="pct">{holding.percentage.toFixed(0)}%</span>
            <span class="role">
              {$gameState?.companies?.[holding.company]?.president === name ? 'President' : ''}
              {#if shareNote(holding.company)}<span class="note">{shareNote(holding.company)}</span>{/if}
            </span>
            <span class="num">{money(holding.value)}</span>
          </li>
        {/each}
        {#each me.shorts as short (short.company)}
          <li class="holding">
            <span class="chip" style={chipStyle(short.company)}>{short.company}</span>
            <span class="short">{short.count} sold short</span>
          </li>
        {/each}
      </ul>
    {/if}

    {#if privates.length > 0}
      <h3>Your private companies</h3>
      <ul>
        {#each privates as item (item.name)}
          <li class="private">
            <span class="wrap">{item.name}</span>
            <span class="num">pays {money(item.revenue)}</span>
          </li>
        {/each}
      </ul>
    {/if}

    {#if companies.length > 0}
      <h3>Companies you run</h3>
      <ul>
        {#each companies as [ticker, company] (ticker)}
          <li class="company" class:is-active={ticker === activeCompany}>
            <div class="company-head">
              <span class="chip" style={chipStyle(ticker)}>{ticker}</span>
              {#if ticker === activeCompany}
                <span class="tag is-now">Operating now</span>
              {:else if operating && company.done}
                <span class="tag">Done this round</span>
              {/if}
              {#if variant === '1862'}
                <span class="tag">{company.chartered ? 'Chartered' : 'Unchartered'}</span>
                {#if company.trainless}<span class="tag is-warn">No trains: half value</span>{/if}
              {/if}
              {#if variant === '1860'}
                {#if company.status === 'NATIONALISED'}<span class="tag">Closed</span>{/if}
                {#if company.trainless}<span class="tag is-warn">{company.insolvent ? 'Insolvent: half value' : 'No trains: half value'}</span>{/if}
              {/if}
              {#if company.eToken}<span class="tag">E-token</span>{/if}
              {#if company.status === 'RED'}<span class="tag is-red">Red zone</span>{/if}
            </div>
            <dl class="facts">
              <div><dt>Treasury</dt><dd>{money(company.cash)}</dd></div>
              <div><dt>Share price</dt><dd>{money(company.value)}</dd></div>
              {#if company.lastRevenue > 0}
                <div><dt>Last revenue</dt><dd>{money(company.lastRevenue)}</dd></div>
              {/if}
              {#if company.trains?.length}
                <div><dt>Trains</dt><dd>{company.trains.join(', ')}</dd></div>
              {/if}
              {#if company.tokens}
                <div><dt>Tokens</dt><dd>{company.tokens}</dd></div>
              {/if}
              {#if hasBond($gameState, company)}
                <div><dt>Bond</dt><dd>{money(BOND.value)}</dd></div>
                <div><dt>Interest each OR</dt><dd>{money(BOND.interest)}</dd></div>
              {:else if company.loans}
                <div><dt>Loans</dt><dd>{company.loans}</dd></div>
              {/if}
              {#if company.interestDue}
                <div><dt>Interest due</dt><dd>{money(company.interestDue)}</dd></div>
              {/if}
              {#if company.tokensDue}
                <div><dt>Tokens due</dt><dd>{money(company.tokensDue)}</dd></div>
              {/if}
            </dl>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</section>

<style>
  .you {
    flex-shrink: 0;
    padding: 0.7rem 0.85rem 0.85rem;
    background: #fff;
    border-top: 5px solid var(--me);
    border-radius: 12px;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
    color: #2c3e50;
    /* Jumps must land below the sticky bar. */
    scroll-margin-top: 96px;
  }

  .you:focus {
    outline: none;
  }

  h2,
  h3,
  p,
  dl,
  dd,
  ul {
    margin: 0;
    padding: 0;
  }

  ul {
    list-style: none;
  }

  h2 {
    font-size: 1.35rem;
    font-weight: 800;
    line-height: 1.2;
    min-width: 0;
  }

  h3 {
    margin-top: 1rem;
    padding-bottom: 0.3rem;
    border-bottom: 2px solid #e6eaed;
    font-size: 0.95rem;
    font-weight: 800;
  }

  .wrap {
    min-width: 0;
    overflow-wrap: anywhere;
  }

  .hint,
  .none {
    margin-top: 0.3rem;
    font-size: 0.95rem;
    line-height: 1.4;
    color: #55636a;
  }

  /* --- picking a name ---------------------------------------------------- */
  .names {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 0.7rem;
  }

  /* Two per row; a long name widens its button instead of breaking. */
  .name-btn {
    flex: 1 1 140px;
    max-width: 100%;
    display: flex;
    align-items: center;
    gap: 0.55rem;
    min-height: 48px;
    padding: 0.4rem 0.75rem;
    border: 1px solid #cfd8dd;
    border-radius: 8px;
    background: #f7f9fa;
    color: inherit;
    font: inherit;
    font-weight: 700;
    text-align: left;
    cursor: pointer;
  }

  .name-btn:active {
    background: #e6eaed;
  }

  .name-btn .wrap {
    overflow-wrap: break-word;
  }

  .dot {
    width: 12px;
    height: 12px;
    border-radius: 50%;
    flex-shrink: 0;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.2);
  }

  .quiet {
    flex-shrink: 0;
    min-height: 44px;
    padding: 0 0.5rem;
    margin: 0 -0.5rem;
    border: 0;
    background: none;
    color: #1d5c8a;
    font: inherit;
    font-size: 0.9rem;
    font-weight: 600;
    text-decoration: underline;
    text-underline-offset: 3px;
    cursor: pointer;
  }

  .names + .quiet {
    margin-top: 0.3rem;
    margin-bottom: -0.5rem;
  }

  .name-btn:focus-visible,
  .quiet:focus-visible,
  .map:focus-visible {
    outline: 3px solid #3498db;
    outline-offset: 2px;
  }

  /* --- your numbers ------------------------------------------------------ */
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
  }

  .head h2 {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0 0.5rem;
  }

  .kicker {
    font-weight: 500;
    color: #6d7b82;
  }

  .tag {
    padding: 0.12rem 0.45rem;
    border-radius: 4px;
    background: #eef1f3;
    color: #55636a;
    font-size: 0.78rem;
    font-weight: 700;
    line-height: 1.4;
    white-space: nowrap;
  }

  .tag.is-out {
    background: #5f6b70;
    color: #fff;
  }

  .tag.is-red {
    background: #c0392b;
    color: #fff;
  }

  .tag.is-warn {
    background: #ffe2b8;
    color: #6b3a08;
  }

  .note {
    font-weight: 500;
    color: #55636a;
  }

  .tag.is-now {
    background: #ffd54a;
    color: #241c00;
  }

  .turn {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 0 0.75rem;
    margin: 0.35rem 0 0.2rem;
    padding: 0.55rem 0.75rem;
    border-radius: 8px;
    background: #ffd54a;
    color: #241c00;
    font-size: 0.95rem;
  }

  .turn strong {
    font-size: 1.2rem;
    font-weight: 800;
  }

  dt {
    font-size: 0.8rem;
    color: #5a6a70;
  }

  dd,
  .num,
  .pct {
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-weight: 700;
  }

  .money {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    justify-content: space-between;
    gap: 0.4rem 1rem;
    margin-top: 0.6rem;
  }

  .money dd {
    font-size: 1.1rem;
    line-height: 1.35;
  }

  .money .cash {
    flex: 1 0 100%;
  }

  .money .cash dd {
    font-size: 2.6rem;
    font-weight: 800;
    letter-spacing: -1px;
    line-height: 1.2;
  }

  .is-over dd {
    color: #b03a2e;
  }

  .over {
    display: block;
    font-family: system-ui, sans-serif;
    font-size: 0.8rem;
  }

  .map {
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: 48px;
    margin-top: 0.8rem;
    border-radius: 8px;
    background: #2c3e50;
    color: #fff;
    font-weight: 700;
    text-decoration: none;
  }

  .map:active {
    background: #3d5368;
  }

  /* --- shares, privates, companies --------------------------------------- */
  .holding,
  .private {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: 40px;
    border-bottom: 1px solid #eef1f3;
  }

  .chip {
    flex-shrink: 0;
    min-width: 3.6rem;
    padding: 0.2rem 0.45rem 0.2rem calc(0.45rem + var(--band, 0px));
    border-radius: 5px;
    font-size: 0.95rem;
    font-weight: 800;
    text-align: center;
  }

  .pct {
    min-width: 2.8rem;
    text-align: right;
  }

  .role {
    font-size: 0.85rem;
    font-weight: 600;
    color: #7a5a00;
  }

  .short {
    font-size: 0.9rem;
    font-weight: 600;
    color: #b03a2e;
  }

  .num {
    margin-left: auto;
    white-space: nowrap;
  }

  .private {
    font-size: 0.95rem;
  }

  .company {
    padding: 0.6rem 0;
    border-bottom: 1px solid #eef1f3;
  }

  .company:last-child,
  .holding:last-child,
  .private:last-child {
    border-bottom: 0;
  }

  .company:last-child {
    padding-bottom: 0;
  }

  .company.is-active {
    margin: 0.5rem -0.5rem 0;
    padding: 0.6rem 0.5rem;
    border-radius: 8px;
    background: #fff8df;
    box-shadow: inset 0 0 0 2px #ffd54a;
  }

  .company-head {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.35rem 0.5rem;
  }

  .facts {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(76px, 1fr));
    gap: 0.35rem 0.5rem;
    margin-top: 0.4rem;
  }
</style>
