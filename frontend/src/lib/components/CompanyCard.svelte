<script lang="ts">
  import { gameState, highlightTarget } from '../stores';
  import {
    companyFlags,
    isIncrementalCap,
    operatingQueue,
    showsPar,
    type CompanyCardData,
  } from '../companyCards';
  import { companyStyle } from '../companyColors';
  import { BOND, formatMarketPrice, hasBond, marketCurrency } from '../rulesProfile';

  /**
   * One company: a row of the companies table, on a phone two or three lines.
   * CompanyGrid owns the columns and the row height; the type size follows.
   */

  interface Props {
    card: CompanyCardData;
    /** No room for the full words: a line above the table explains the signs. */
    shortFlags: boolean;
    /** Hardly any room at all: the shortest words. */
    tight: boolean;
    /** Some company has debt, so the table has columns for it. */
    debtColumns: boolean;
  }

  let { card, shortFlags, tight, debtColumns }: Props = $props();

  let {
    name,
    company,
    treasuryShares,
    colors,
    presidentColor,
    status,
    interestAmount,
    loanDue,
    loanDueIsNext,
    distressed,
    queuePosition,
  } = $derived(card);

  let currency = $derived($gameState?.currency ?? '$');
  let loanState = $derived($gameState?.loanState ?? null);
  let incrementalCap = $derived(isIncrementalCap($gameState));
  let queueTotal = $derived(operatingQueue($gameState).length);

  // Per-variant currency symbol from the rules profile (¥100). Absent → par
  // keeps the state-currency prefix it has always used.
  let priceSymbol = $derived(marketCurrency($gameState?.rulesProfile));

  function parPrice(par: number): string {
    return priceSymbol
      ? formatMarketPrice(par, priceSymbol)
      : `${currency}${par.toLocaleString()}`;
  }

  let hasPresident = $derived(!!company.president);
  let secureKnown = $derived(typeof company.secure === 'boolean');
  let hasLoans = $derived(typeof company.loans === 'number' && company.loans > 0);
  // Payloads without a loan block only know the interest of this round.
  let amountDue = $derived(loanState ? loanDue : interestAmount || null);
  let showPar = $derived(showsPar($gameState, company));
  let flags = $derived(companyFlags($gameState, company));
  let bond = $derived(hasBond($gameState, company));
  let hasMeta = $derived(
    hasPresident || secureKnown || showPar || company.income > 0 || !!company.tokensDue || flags.length > 0
  );

  /** When the interest is paid; phones print it above the amount. */
  let dueWord = $derived(loanState && loanDueIsNext ? 'next OR' : 'due');

  let highlighted = $derived(
    $highlightTarget?.kind === 'company' && $highlightTarget.name === name
  );

  // Turn tracking: the engine only marks the operating round's corps, so the
  // marks are gated on OR to prevent stale DONE flags on the rows
  // during a stock round. A finished game has no acting company either — the
  // payload keeps the last OR's ACTIVE flag, which must not stay lit forever.
  let operatingRound = $derived($gameState?.round === 'OR' && $gameState?.gameOver !== true);
  let isActive = $derived(operatingRound && ($gameState?.activeCompany ?? '') === name);
  let isDone = $derived(operatingRound && !isActive && company.done === true);
</script>

<div
  class="company-card"
  class:card-flash={highlighted}
  class:is-red={status === 'RED'}
  class:is-liquidated={status === 'LIQUIDATED'}
  class:is-active={isActive}
  class:is-done={isDone}
>
  {#if queuePosition !== null}
    <span class="queue-tag" title="Operating order: {queuePosition} of {queueTotal}">
      <span class="visually-hidden">Operating order</span>{queuePosition}
    </span>
  {/if}

  <span class="company-name" style={companyStyle(colors, 6)}>{name}</span>

  <span class="company-state">
    {#if isActive}
      <span class="turn-tag active-tag" title="Operating now">Now</span>
    {:else if isDone}
      <span class="turn-tag done-tag" title="Finished this operating round">
        <span aria-hidden="true">✓</span><span class="visually-hidden">Done</span>
      </span>
    {/if}
    {#if status}
      <span class="status-tag status-{status.toLowerCase()}">{status === 'RED' ? (tight ? 'RED' : 'RED ZONE') : 'LIQUIDATED'}</span>
    {/if}
  </span>

  {#if hasMeta}
    <div class="company-meta">
      {#if hasPresident}
        <span class="president-chip" title="President: {company.president}">
          {#if presidentColor}
            <span class="president-dot" style="background-color: {presidentColor};"></span>
          {/if}
          <span class="president-name">{company.president}</span>
        </span>
      {/if}
      <span class="company-notes">
        {#if company.tokensDue}
          <span class="tokens-due" title="Still to pay for station tokens">{tight ? 'Tokens' : 'Tokens due'} {currency}{company.tokensDue.toLocaleString()}</span>
        {/if}
        {#if secureKnown}
          {#if company.secure}
            <span class="secure-chip is-secure" title="Nobody else can get more shares than the president, even by buying all that are for sale">
              <span class="chip-icon" aria-hidden="true">✓</span><span class="secure-word">Secured</span>
            </span>
          {:else}
            <span class="secure-chip is-unsecured" title="Another player could still get more shares than the president">
              <span class="chip-icon" aria-hidden="true">⚠</span><span class="secure-word">Unsecured</span>
            </span>
          {/if}
        {/if}
        {#if showPar}
          <span
            class="par-chip"
            title={incrementalCap
              ? 'Par price: IPO shares are bought at this price until the company floats'
              : 'IPO par price: the company started on this market cell'}
          >Par <span class="par-value">{parPrice(company.par ?? 0)}</span></span>
        {/if}
        {#if company.income > 0}
          <span class="income-chip" title="Income each operating round from private companies">+{currency}{company.income.toLocaleString()}</span>
        {/if}
        {#each flags as flag (flag.key)}
          <span class="flag-chip flag-{flag.key}" title={flag.title}>{shortFlags ? flag.short : flag.label}</span>
        {/each}
      </span>
    </div>
  {/if}

  <span class="header-cash">
    <span class="visually-hidden">Treasury</span>
    {#if company.cash === 0}—{:else}<span class="cash-value">{currency}{company.cash.toLocaleString()}</span>{/if}
  </span>

  <div class="company-stats">
    <div class="stat share-price-stat">
      <span class="label">Price</span>
      <span class="value share-price-value">{currency}{company.value}</span>
    </div>
    <div class="stat shares" title="Shares in the treasury, of all its shares">
      <span class="label">Shares</span>
      <span class="value"><span class="treasury-count">{treasuryShares > 0 ? treasuryShares : '—'}</span><span class="divider">/</span><span class="share-size">{company.shareSize}</span></span>
    </div>
    <div class="stat revenue-stat">
      <span class="label">Revenue</span>
      <span class="value revenue-value">{company.lastRevenue > 0 ? `${currency}${company.lastRevenue.toLocaleString()}` : '—'}</span>
    </div>
  </div>

  {#if bond}
    <div
      class="company-loans bond-row"
      title="A bond costs {currency}{BOND.interest} each operating round and takes {currency}{BOND.perShare} off each share in the final score"
    >
      <span class="stat loans">Bond {currency}{BOND.value}</span>
      <span class="stat interest loans-amount">{currency}{BOND.interest} <span class="loans-due">{tight ? '/OR' : 'each OR'}</span></span>
    </div>
  {:else if hasLoans}
    <div class="company-loans" class:is-distress={distressed} title={distressed ? 'The treasury cannot pay this interest' : undefined}>
      <div class="stat loans">
        <span class="label">Loans</span>
        <span class="value loan-count">{company.loans}</span>
      </div>
      {#if amountDue !== null}
        <div class="stat interest">
          <span class="label">Interest {dueWord}</span>
          <span class="value loans-amount">{#if distressed}<span class="loan-alert" aria-hidden="true">!</span>{/if}{currency}{amountDue.toLocaleString()}<span class="loans-due">{tight ? dueWord.replace(' OR', '') : dueWord}</span></span>
        </div>
      {/if}
    </div>
  {:else if debtColumns}
    <span class="no-loans" aria-hidden="true">—</span>
  {/if}
</div>

<style>
  /* The columns are CompanyGrid's named lines. Every size hangs on the row
     height, so twenty companies give lower rows and smaller type, not fewer
     figures. */
  .company-card {
    --text: clamp(11px, calc(var(--row) * 0.6), 19px);
    --figure: clamp(11px, calc(var(--row) * 0.62), 22px);
    --small: clamp(10.5px, calc(var(--row) * 0.56), 15px);
    position: relative;
    grid-column: 1 / -1;
    display: grid;
    grid-template-columns: subgrid;
    align-items: center;
    height: var(--row);
    padding: 0 10px 0 6px;
    border: 1px solid transparent;
    border-radius: 3px;
    font-size: var(--text);
    font-weight: 600;
    line-height: 1.15;
    white-space: nowrap;
  }

  .company-card:nth-child(even) {
    background: var(--stripe);
  }

  .queue-tag {
    grid-column: order;
    text-align: right;
    color: var(--muted);
  }

  .company-name {
    grid-column: name;
    padding: 0 6px 0 calc(6px + var(--band, 0px));
    border-radius: 3px;
    box-shadow: 0 0 0 1.5px var(--edge);
    font-size: clamp(11.5px, calc(var(--row) * 0.6), 20px);
    font-weight: 800;
    line-height: 1.22;
    text-align: center;
  }

  .company-state {
    grid-column: state;
    display: flex;
    align-items: center;
    gap: 5px;
  }

  .turn-tag {
    font-size: var(--small);
    font-weight: 700;
  }

  .done-tag {
    color: var(--muted);
  }

  .status-tag {
    padding: 0 5px;
    border-radius: 3px;
    background: #c0392b;
    color: #fff;
    font-size: clamp(10.5px, calc(var(--row) * 0.56), 14px);
    font-weight: 700;
  }

  .company-meta {
    grid-column: president / cash;
    display: grid;
    grid-template-columns: subgrid;
    align-items: center;
    min-width: 0;
  }

  .president-chip {
    grid-column: president;
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  .president-dot {
    flex-shrink: 0;
    width: 0.58em;
    height: 0.58em;
    border-radius: 50%;
  }

  .president-name {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .company-notes {
    grid-column: notes;
    display: flex;
    align-items: baseline;
    gap: 0.65em;
    min-width: 0;
    overflow: hidden;
    font-size: var(--small);
    font-weight: 500;
    color: var(--muted);
  }

  .company-notes > * {
    flex-shrink: 0;
  }

  .chip-icon {
    display: none;
  }

  .is-unsecured {
    color: var(--ink);
    font-weight: 700;
  }

  .flag-trainless,
  .flag-receivership,
  .flag-restart,
  .tokens-due {
    color: var(--down);
    font-weight: 600;
  }

  .header-cash {
    grid-column: cash;
    font-size: var(--figure);
    font-weight: 700;
    text-align: right;
  }

  .company-stats,
  .company-loans {
    display: grid;
    grid-template-columns: subgrid;
    align-items: center;
  }

  .company-stats {
    grid-column: price / loans;
  }

  .company-loans {
    grid-column: loans / end;
  }

  .no-loans {
    grid-column: loans;
    text-align: right;
    color: var(--muted);
  }

  .stat {
    text-align: right;
  }

  .share-price-value {
    font-size: var(--figure);
    font-weight: 700;
  }

  .divider {
    margin: 0 0.2em;
    color: var(--muted);
  }

  .loans-amount {
    display: block;
    padding-left: 0.4em;
    border-radius: 3px;
  }

  .loan-alert {
    margin-right: 0.3em;
  }

  /* One width for "due" and "next OR", so the amounts line up. */
  .loans-due {
    display: inline-block;
    min-width: var(--unit);
    padding-left: 0.35em;
    font-size: var(--small);
    font-weight: 500;
    text-align: left;
  }

  .is-distress .loans-amount {
    background: var(--bad);
    color: #fff;
  }

  /* The lamp: the company that operates now. */
  .company-card.is-active {
    background: var(--lamp);
    color: var(--lamp-ink);
  }

  .is-active .queue-tag,
  .is-active .company-notes,
  .is-active .company-notes > *,
  .is-active .divider,
  .is-active .no-loans {
    color: inherit;
  }

  .is-active .company-name {
    box-shadow: 0 0 0 1.5px var(--lamp-ink);
  }

  .is-active .president-dot {
    box-shadow: 0 0 0 1.5px var(--lamp-ink);
  }

  .company-card.is-red {
    border-color: #c0392b;
  }

  /* The price, shares and revenue names stand above the table. */
  @media (min-width: 901px) {
    .label {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }

    /* The narrowest screens: the sign alone, the word is in the tooltip. */
    :global(.companies[data-density='tight']) .secure-word {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }

    :global(.companies[data-density='tight']) .company-card {
      --text: clamp(11px, calc(var(--row) * 0.6), 15px);
      --figure: clamp(11px, calc(var(--row) * 0.62), 16px);
      --small: clamp(10.5px, calc(var(--row) * 0.56), 13px);
    }

    :global(.companies[data-density='tight']) .company-name {
      font-size: clamp(11.5px, calc(var(--row) * 0.6), 16px);
    }

    :global(.companies[data-density='tight']) .chip-icon {
      display: inline;
    }
  }

  /* Phones: name, president and treasury, then the figures under their names. */
  @media (max-width: 900px) {
    .company-card {
      --text: 18px;
      --figure: 19px;
      --small: 15px;
      grid-template-columns: 20px minmax(64px, auto) auto minmax(0, 1fr) auto;
      grid-template-areas:
        'order name state meta cash'
        '. stats stats stats stats';
      align-items: start;
      gap: 5px 8px;
      height: auto;
      padding: 9px 10px 10px 4px;
    }

    .queue-tag {
      grid-area: order;
      font-size: 16px;
      line-height: 1.5;
    }

    .company-name {
      grid-area: name;
      font-size: 19px;
    }

    .company-state {
      grid-area: state;
      min-height: 23px;
    }

    .company-meta {
      grid-area: meta;
      display: flex;
      flex-wrap: wrap;
      gap: 0 8px;
      min-height: 23px;
    }

    .company-notes {
      flex-wrap: wrap;
      gap: 0 8px;
    }

    .header-cash {
      grid-area: cash;
      font-size: 23px;
      line-height: 1.05;
    }

    /* Both groups share the second line: 3 figures, then the 2 of the debt. */
    .company-stats,
    .company-loans {
      grid-area: stats;
      grid-template-columns: 1fr 1.15fr 1.1fr 0.8fr 1.9fr;
      column-gap: 6px;
      align-items: end;
    }

    :global(.companies.no-debt) .company-stats {
      grid-template-columns: repeat(3, 1fr);
    }

    .company-loans .loans {
      grid-column: 4;
    }

    .company-loans .interest {
      grid-column: 5;
    }

    .stat {
      display: flex;
      flex-direction: column;
      min-width: 0;
      text-align: left;
    }

    .label {
      font-size: 14px;
      font-weight: 500;
      color: var(--muted);
    }

    .is-active .label {
      color: inherit;
    }

    /* The words stand above the amount here. */
    .loans-due {
      display: none;
    }

    .loans-amount {
      padding-left: 0;
    }

    /* A bond says it all in its own words. */
    .bond-row {
      font-size: 16px;
    }

    .bond-row .stat {
      display: block;
    }

    .bond-row .loans-due {
      display: inline;
      padding: 0;
    }

    :global(.companies:has(.bond-row)) .company-stats,
    .bond-row {
      grid-template-columns: 1fr 1fr 1fr 1.6fr 1.75fr;
    }

    .is-distress .loans-amount {
      width: fit-content;
      padding: 0 5px;
      margin-left: -5px;
    }

    .no-loans {
      display: none;
    }
  }

  @keyframes card-flash {
    0%,
    100% {
      outline-color: transparent;
    }

    40% {
      outline-color: var(--focus);
    }
  }

  .card-flash {
    outline: 3px solid var(--focus);
    outline-offset: -1px;
    animation: card-flash 1.2s ease-in-out 2;
  }

  /* Without motion the edge simply stands while the row is marked. */
  @media (prefers-reduced-motion: reduce) {
    .card-flash {
      animation: none;
    }
  }
</style>
