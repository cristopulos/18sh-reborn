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
  style:--me={me?.player.color ?? '#8cc8ff'}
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
    padding: 8px 12px 12px;
    background: var(--panel);
    border-top: 6px solid var(--me);
    border-radius: 3px;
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
    font-size: 26px;
    font-weight: 700;
    line-height: 1.2;
    min-width: 0;
  }

  h3 {
    margin-top: 1rem;
    padding-bottom: 4px;
    border-bottom: 1px solid var(--line);
    font-size: 18px;
    font-weight: 700;
  }

  .wrap {
    min-width: 0;
    overflow-wrap: anywhere;
  }

  .hint,
  .none {
    margin-top: 4px;
    font-size: 17px;
    line-height: 1.35;
    color: var(--muted);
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
    gap: 10px;
    min-height: 48px;
    padding: 6px 12px;
    border: 0;
    border-radius: 3px;
    background: var(--stripe);
    color: inherit;
    font: inherit;
    font-size: 19px;
    font-weight: 600;
    text-align: left;
    cursor: pointer;
  }

  .name-btn:active {
    background: var(--line);
  }

  .name-btn .wrap {
    overflow-wrap: break-word;
  }

  .dot {
    width: 6px;
    height: 26px;
    flex-shrink: 0;
  }

  .quiet {
    flex-shrink: 0;
    min-height: 44px;
    padding: 0 0.5rem;
    margin: 0 -0.5rem;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-size: 17px;
    text-decoration: underline;
    text-underline-offset: 3px;
    cursor: pointer;
  }

  .names + .quiet {
    margin-top: 0.3rem;
    margin-bottom: -0.5rem;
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
    color: var(--muted);
  }

  .tag {
    color: var(--muted);
    font-size: 16px;
    font-weight: 600;
    line-height: 1.35;
    white-space: nowrap;
  }

  .tag.is-out,
  .tag.is-red,
  .tag.is-now {
    padding: 0 6px;
    border-radius: 3px;
  }

  .tag.is-out {
    background: var(--edge);
    color: var(--page);
  }

  .tag.is-red {
    background: #c0392b;
    color: #fff;
  }

  .tag.is-warn {
    color: var(--down);
  }

  .tag.is-now {
    background: var(--lamp-ink);
    color: #fff;
  }

  .turn {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 0 0.75rem;
    margin-bottom: 4px;
    padding: 6px 10px;
    border-radius: 3px;
    background: var(--lamp);
    color: var(--lamp-ink);
    font-size: 17px;
    font-weight: 600;
  }

  .turn strong {
    font-size: 21px;
    font-weight: 700;
  }

  dt {
    font-size: 15px;
    color: var(--muted);
  }

  dd {
    font-size: 20px;
    font-weight: 700;
    line-height: 1.2;
  }

  .num,
  .pct {
    font-size: 19px;
    font-weight: 700;
  }

  .money {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 6px 18px;
    margin-top: 8px;
  }

  .money dd {
    font-size: 22px;
  }

  .money .cash {
    flex: 1 1 auto;
  }

  .money .cash dd {
    font-size: 48px;
    font-weight: 800;
    line-height: 1;
  }

  .is-over dd {
    color: var(--down);
  }

  .over {
    display: block;
    font-size: 15px;
    font-weight: 600;
  }

  .map {
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: 48px;
    margin-top: 0.8rem;
    border-radius: 3px;
    background: var(--stripe);
    box-shadow: inset 0 0 0 1px var(--line);
    color: inherit;
    font-size: 18px;
    font-weight: 600;
    text-decoration: none;
  }

  .map:active {
    background: var(--line);
  }

  /* --- shares, privates, companies --------------------------------------- */
  .holding,
  .private {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: 40px;
    border-bottom: 1px solid var(--line);
    font-size: 18px;
  }

  .chip {
    flex-shrink: 0;
    min-width: 62px;
    padding: 1px 7px 1px calc(7px + var(--band, 0px));
    border-radius: 2px;
    box-shadow: 0 0 0 1.5px var(--edge);
    font-size: 18px;
    font-weight: 800;
    text-align: center;
  }

  .pct {
    min-width: 2.5em;
    text-align: right;
  }

  .role,
  .note {
    font-size: 17px;
    font-weight: 500;
    color: var(--muted);
  }

  .short {
    font-weight: 600;
    color: var(--down);
  }

  .num {
    margin-left: auto;
    white-space: nowrap;
  }

  .company {
    padding: 10px 0;
    border-bottom: 1px solid var(--line);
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
    margin: 8px -8px 0;
    padding: 10px 8px;
    border-bottom: 0;
    border-radius: 3px;
    background: var(--lamp);
    color: var(--lamp-ink);
  }

  .is-active dt,
  .is-active .tag:not(.is-now, .is-red) {
    color: inherit;
  }

  .is-active .chip {
    box-shadow: 0 0 0 1.5px var(--lamp-ink);
  }

  .company-head {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 5px 9px;
  }

  .facts {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(84px, 1fr));
    gap: 5px 8px;
    margin-top: 6px;
  }
</style>
