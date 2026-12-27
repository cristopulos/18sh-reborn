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
   * One company. The grid sets `data-density` on `.companies` around the
   * cards; the density steps in the styles below hang on that attribute.
   */

  interface Props {
    card: CompanyCardData;
    /** Slim and dense cards: the line above the cards explains the signs. */
    shortFlags: boolean;
  }

  let { card, shortFlags }: Props = $props();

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
  let showPar = $derived(showsPar($gameState, company));
  let flags = $derived(companyFlags($gameState, company));
  let bond = $derived(hasBond($gameState, company));
  let hasMeta = $derived(
    hasPresident || secureKnown || showPar || company.income > 0 || queuePosition !== null || flags.length > 0
  );

  let highlighted = $derived(
    $highlightTarget?.kind === 'company' && $highlightTarget.name === name
  );

  // Turn tracking: the engine only marks the operating round's corps, so the
  // spotlight/dim are gated on OR to prevent stale DONE flags dimming cards
  // during a stock round. A finished game has no acting company either — the
  // payload keeps the last OR's ACTIVE flag, which must not stay lit forever.
  let operatingRound = $derived($gameState?.round === 'OR' && $gameState?.gameOver !== true);
  let isActive = $derived(operatingRound && ($gameState?.activeCompany ?? '') === name);
  let isDone = $derived(operatingRound && !isActive && company.done === true);
</script>

<div
  class="company-card {highlighted ? 'card-flash' : ''} {status === 'RED' ? 'is-red' : ''} {status === 'LIQUIDATED' ? 'is-liquidated' : ''} {isActive ? 'is-active' : ''} {isDone ? 'is-done' : ''} {queuePosition !== null ? 'has-queue' : ''}"
  style={companyStyle(colors, 9)}
>
  <div class="company-header" style="border-bottom-color: {colors.text}20;">
    <span class="company-title">
      {#if queuePosition !== null}
        <span
          class="queue-tag tag-inline"
          title="Operating order — #{queuePosition} of {queueTotal}"
          aria-label="Operating order {queuePosition} of {queueTotal}"
        >#{queuePosition}</span>
      {/if}
      <span class="company-name" style="color: {colors.text};">{name}</span>
      {#if status}
        <span class="status-tag status-{status.toLowerCase()}" style="color: {colors.text};">
          {status === 'RED' ? 'RED ZONE' : 'LIQUIDATED'}
        </span>
      {/if}
      {#if isActive}
        <span class="turn-tag active-tag" title="Operating now">
          <span class="turn-glyph" aria-hidden="true">▶</span><span class="turn-word">Active</span>
        </span>
      {:else if isDone}
        <span class="turn-tag done-tag" title="Finished this operating round">
          <span class="turn-glyph" aria-hidden="true">✓</span><span class="turn-word">Done</span>
        </span>
      {/if}
    </span>
    <span class="header-cash" style="color: {colors.text};">
      {#if company.cash === 0}
        <span style="color: {colors.text};">—</span>
      {:else}
        <span class="cash-value">{currency}{company.cash.toLocaleString()}</span>
      {/if}
    </span>
  </div>

  {#if hasMeta}
    <div class="company-meta">
      <!-- Same badge, dropped to the meta line on very narrow cards where
           it would squeeze the ticker into an ellipsis. -->
      {#if queuePosition !== null}
        <span
          class="queue-tag tag-meta"
          title="Operating order — #{queuePosition} of {queueTotal}"
          aria-label="Operating order {queuePosition} of {queueTotal}"
        >#{queuePosition}</span>
      {/if}
      {#if hasPresident}
        <span class="meta-chip president-chip" title="President: {company.president}">
          {#if presidentColor}
            <span class="president-dot" style="background-color: {presidentColor};"></span>
          {/if}
          <span class="president-name">{company.president}</span>
        </span>
      {/if}
      {#if secureKnown}
        {#if company.secure}
          <span class="meta-chip secure-chip is-secure" title="Nobody else can get more shares than the president, even by buying all that are for sale">
            <span class="chip-icon" aria-hidden="true">✓</span> Secured
          </span>
        {:else}
          <span class="meta-chip secure-chip is-unsecured" title="Another player could still get more shares than the president">
            <span class="chip-icon" aria-hidden="true">⚠</span> Unsecured
          </span>
        {/if}
      {/if}
      {#if showPar}
        <span
          class="meta-chip par-chip"
          title={incrementalCap
            ? 'Par price — IPO shares are bought at this price until the company floats'
            : 'IPO par price — the company started on this market cell'}
        >
          <span class="par-label">Par</span>
          <span class="par-value">{parPrice(company.par ?? 0)}</span>
        </span>
      {/if}
      {#if company.income > 0}
        <span class="meta-chip income-chip" title="Income each operating round from private companies">
          +{currency}{company.income.toLocaleString()}
        </span>
      {/if}
      {#each flags as flag (flag.key)}
        <span class="meta-chip flag-chip flag-{flag.key}" title={flag.title}>
          {shortFlags ? flag.short : flag.label}
        </span>
      {/each}
    </div>
  {/if}

  <div class="company-stats">
    <div class="stat share-price-stat">
      <span class="label" style="color: {colors.text}cc;">Price</span>
      <span class="value share-price-value" style="color: {colors.text};">{currency}{company.value}</span>
    </div>
    <div class="stat shares">
      <span class="label" style="color: {colors.text}cc;">Shares</span>
      <span class="value" style="color: {colors.text};">
        <span class="treasury-count">{treasuryShares > 0 ? treasuryShares : '—'}</span><span class="divider">/</span><span class="share-size">{company.shareSize}</span>
      </span>
    </div>
    <div class="stat revenue-stat">
      <span class="label" style="color: {colors.text}cc;">Revenue</span>
      <span class="value revenue-value" style="color: {colors.text};">{company.lastRevenue > 0 ? `${currency}${company.lastRevenue.toLocaleString()}` : '—'}</span>
    </div>
  </div>

  {#if bond}
    <div
      class="company-loans bond-row"
      title="A bond costs {currency}{BOND.interest} each operating round and takes {currency}{BOND.perShare} off each share in the final score"
      style="border-top-color: {colors.text}20;"
    >
      <span class="loans-label">Bond {currency}{BOND.value}</span>
      <span class="loans-value">{currency}{BOND.interest} each OR</span>
    </div>
  {:else if hasLoans}
    {#if loanState}
      <div
        class="company-loans debt-row {distressed ? 'is-distress' : ''}"
        style="border-top-color: {colors.text}20;"
      >
        <span class="loans-count">
          <span class="loans-label">Loans</span>
          <span class="loan-count">{company.loans}</span>
        </span>
        <span class="loans-amount">
          {#if distressed}<span class="loan-alert" aria-hidden="true">!</span>{/if}
          {#if loanDue !== null}
            {currency}{loanDue.toLocaleString()}<span class="loans-due">{loanDueIsNext ? '/OR next' : 'due'}</span>
          {:else}
            —
          {/if}
        </span>
        <span class="loans-compact">
          {#if distressed}<span class="loan-alert" aria-hidden="true">!</span>{/if}
          {company.loans}L{#if loanDue !== null} · {currency}{loanDue.toLocaleString()}{/if}{#if loanDueIsNext}<span class="loans-due">/next</span>{:else if loanDue !== null}<span class="loans-due">/OR</span>{/if}
        </span>
      </div>
    {:else}
      <div class="company-loans" style="border-top-color: {colors.text}20;">
        <span class="loans-label" style="color: {colors.text}cc;">Loans:</span>
        <span class="loans-value" style="color: {colors.text};">
          <span class="loan-count">{company.loans}</span>
          {#if interestAmount !== null && interestAmount > 0}
            <span class="loans-sep">·</span>
            <span class="loan-interest">Interest due {currency}{interestAmount.toLocaleString()}</span>
          {/if}
        </span>
      </div>
    {/if}
  {/if}
  {#if company.tokensDue}
    <div class="company-loans" style="border-top-color: {colors.text}20;">
      <span class="loans-label" style="color: {colors.text}cc;">Tokens due:</span>
      <span class="loans-value" style="color: {colors.text};">{currency}{company.tokensDue.toLocaleString()}</span>
    </div>
  {/if}
</div>

<style>
  .company-card {
    /* Flex column so a card that is stretched by the ladder centres its content
       instead of leaving a pad of empty space at the bottom. */
    display: flex;
    flex-direction: column;
    justify-content: center;
    /* Lets a card react to its own width (dense cards on small desktops are
       narrower than the type scale assumes). */
    container-type: inline-size;
    background: white;
    border-radius: 10px;
    padding: 0.8rem 0.95rem 0.7rem calc(0.95rem + var(--band, 0px) * 0.6);
    box-shadow: 0 2px 4px rgba(0, 0, 0, 0.1);
    border-left: 4px solid rgba(0, 0, 0, 0.2);
    transition: transform 0.1s ease, box-shadow 0.1s ease;
    min-width: 0;
  }

  .company-card:hover {
    transform: translateY(-1px);
    box-shadow: 0 4px 8px rgba(0, 0, 0, 0.15);
  }

  /* Phase E status styling */
  .company-card.is-red {
    border: 2px solid #c0392b;
    border-left: 6px solid #c0392b;
    box-shadow: 0 2px 10px rgba(192, 57, 43, 0.28);
  }

  .company-card.is-liquidated {
    filter: grayscale(0.9);
    opacity: 0.55;
    border-left-style: dashed;
  }

  .company-card.is-liquidated:hover {
    transform: none;
    opacity: 0.75;
  }

  /* The operating corporation: a crisp gold ring plus a soft glow.
     `outline` hugs the border box on all four sides — including across the
     4px color strip — and follows the border radius, which the old inset
     shadow did not: it clipped against the strip and read as a detached,
     asymmetric outline. The outline also paints above the card's content, so
     the compact debt pill's 2px overflow cannot break the ring. The grid
     keeps its overflow visible so the ring paints into the tile gap instead
     of being clipped at the tile edge. */
  .company-card.is-active {
    box-shadow: 0 0 14px 2px rgba(255, 193, 7, 0.45);
    outline: 3px solid #ffd54a;
    outline-offset: 0;
    z-index: 1;
  }

  /* Flash highlight (triggered by clicking a matching log entry) */
  @keyframes card-flash {
    0%, 100% {
      box-shadow: 0 2px 4px rgba(0, 0, 0, 0.1);
    }
    40% {
      box-shadow: 0 0 0 4px rgba(52, 152, 219, 0.65);
    }
  }

  .card-flash {
    animation: card-flash 1.2s ease-in-out 2;
  }

  .company-header {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.5rem;
    margin-bottom: 0.4rem;
    padding-bottom: 0.35rem;
    border-bottom: 2px solid;
  }

  .company-title {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    min-width: 0;
  }

  /* A queued card carries one more item in the title row; tighten the gaps
     slightly so the ticker never ellipsizes on a narrow full-tier card
     (1600px, ACTIVE word shown) just because the position badge is there. */
  .company-card.has-queue .company-title {
    gap: 0.26rem;
  }

  /* The ticker is what identifies a company: everything beside it gives way first. */
  .company-name {
    flex-shrink: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 1.55rem;
    font-weight: 800;
    letter-spacing: -0.2px;
  }

  .status-tag {
    font-size: max(0.6rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 0.75px;
    text-transform: uppercase;
    padding: 0.12rem 0.35rem;
    border-radius: 4px;
    border: 1px solid currentColor;
    white-space: nowrap;
  }

  /* Red-zone / liquidated tags sit on the company color, so tint the backdrop only. */
  .status-tag.status-red {
    background: rgba(192, 57, 43, 0.9);
    color: #fff !important;
    border-color: transparent;
  }

  .status-tag.status-liquidated {
    background: rgba(0, 0, 0, 0.35);
    color: #fff !important;
    border-color: transparent;
  }

  /* Operating-round markers. The gold inset ring + glow is the
     across-the-room signal; the tag names it up close. */
  .turn-tag {
    display: inline-flex;
    align-items: center;
    gap: 0.15rem;
    flex-shrink: 0;
    padding: 0.1rem 0.3rem;
    border-radius: 4px;
    font-size: max(0.56rem, var(--type-floor, 0px));
    font-weight: 900;
    letter-spacing: 0.6px;
    line-height: 1;
    text-transform: uppercase;
    white-space: nowrap;
  }

  .active-tag {
    background: #ffd54a;
    color: #241c00;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.28);
  }

  /* Done turn signal: the tile keeps its full colors (user rule — no dimming);
     the tag itself is the only accent on the card. The dimmed-chip treatment
     lives on the stock track (MarketPanel). */
  .done-tag {
    background: rgba(0, 0, 0, 0.42);
    color: #fff;
  }

  .turn-check {
    font-size: max(0.62rem, var(--type-floor, 0px));
    line-height: 1;
  }

  .turn-glyph {
    font-size: max(0.62rem, var(--type-floor, 0px));
    line-height: 1;
  }

  /* Operating-order badge (#1, #2, …). The number is the point, so it is set
     larger than the ACTIVE/DONE tags, in tabular figures, on a dark pill that
     holds contrast on every card color. Neutral ink on purpose: gold stays
     the "operating now" signal and the two never read as the same thing. */
  .queue-tag {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    min-width: 1.5em;
    padding: 0.12rem 0.28rem;
    border-radius: 4px;
    background: rgba(14, 21, 28, 0.82);
    color: #fff;
    box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.45);
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 0.9rem;
    font-weight: 900;
    letter-spacing: -0.2px;
    line-height: 1;
    white-space: nowrap;
  }

  /* One badge per card: beside the ticker while there is room for it, on the
     meta line on the narrowest cards (see the container query below). */
  .queue-tag.tag-meta {
    display: none;
  }

  .header-cash {
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 1.45rem;
    font-weight: 800;
    flex-shrink: 0;
    white-space: nowrap;
  }

  .header-cash .cash-value {
    color: inherit;
  }

  .income-chip {
    flex-shrink: 0;
    font-family: 'SF Mono', Monaco, monospace;
    font-weight: 700;
  }

  /* President / security meta row */
  .company-meta {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
    margin-bottom: 0.4rem;
  }

  .meta-chip {
    display: inline-flex;
    align-items: center;
    gap: 0.28rem;
    font-size: max(0.68rem, var(--type-floor, 0px));
    font-weight: 600;
    line-height: 1;
    padding: 0.18rem 0.4rem;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.88);
    color: #2c3e50;
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.18);
    max-width: 100%;
  }

  .president-name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .president-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    flex-shrink: 0;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.25);
  }

  .chip-icon {
    font-size: max(0.8rem, var(--type-floor, 0px));
    line-height: 1;
  }

  .is-secure {
    color: #1e7b46;
    background: rgba(232, 250, 239, 0.95);
  }

  .is-unsecured {
    color: #9a5b00;
    background: rgba(255, 246, 224, 0.95);
  }

  .par-chip {
    color: #1d5c8a;
    background: rgba(255, 255, 255, 0.94);
  }

  /* 1849 and 1862: what is special about this company. */
  .flag-chip {
    flex-shrink: 0;
    font-weight: 700;
    white-space: nowrap;
  }

  .flag-trainless,
  .flag-receivership {
    background: #ffe2b8;
    color: #6b3a08;
  }

  .flag-etoken {
    background: #fff3b0;
    color: #54460a;
  }

  :global(.companies[data-density='slim']) .company-meta,
  :global(.companies[data-density='dense']) .company-meta {
    min-width: 0;
  }

  :global(.companies[data-density='slim']) .company-meta:has(.flag-chip),
  :global(.companies[data-density='dense']) .company-meta:has(.flag-chip) {
    flex-wrap: nowrap;
  }

  .company-meta:has(.flag-chip) .president-chip {
    min-width: 0;
  }

  .par-label {
    font-size: max(0.6rem, var(--type-floor, 0px));
    text-transform: uppercase;
    letter-spacing: 0.5px;
    opacity: 0.85;
  }

  .par-value {
    font-family: 'SF Mono', Monaco, monospace;
    font-weight: 700;
  }

  .company-stats {
    display: grid;
    grid-template-columns: repeat(3, auto);
    justify-content: space-between;
    gap: 0.6rem;
    align-items: start;
  }

  .stat {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .stat .label {
    font-size: max(0.68rem, var(--type-floor, 0px));
    text-transform: uppercase;
    letter-spacing: 0.5px;
    margin-bottom: 0.1rem;
    opacity: 0.85;
    white-space: nowrap;
  }

  .stat .value {
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-weight: 700;
    white-space: nowrap;
  }

  .stat.share-price-stat .share-price-value {
    font-size: 1.4rem;
    font-weight: 800;
  }

  .stat.shares .value {
    font-size: 1.3rem;
  }

  .treasury-count {
    font-weight: 800;
  }

  .divider {
    opacity: 0.4;
    margin: 0 0.1em;
  }

  .share-size {
    opacity: 0.8;
  }

  .stat.revenue-stat .revenue-value {
    font-size: 1.3rem;
  }

  /* Loans row: readable numbers, not pips — `LOANS 3` left, `$45 DUE` right.
     Both sides are ≥1rem so the wall display can read them from a distance. */
  .company-loans {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.6rem;
    margin-top: 0.45rem;
    padding-top: 0.35rem;
    border-top: 1px solid;
  }

  .loans-count {
    display: inline-flex;
    align-items: baseline;
    gap: 0.3rem;
    min-width: 0;
  }

  .loans-label {
    font-size: max(0.68rem, var(--type-floor, 0px));
    font-weight: 800;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    opacity: 0.85;
  }

  .loan-count {
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 1.05rem;
    font-weight: 800;
    line-height: 1;
  }

  .loans-amount {
    display: inline-flex;
    align-items: baseline;
    gap: 0.2rem;
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 1.05rem;
    font-weight: 800;
    white-space: nowrap;
    flex-shrink: 0;
  }

  .loans-due {
    font-size: max(0.58rem, var(--type-floor, 0px));
    font-weight: 700;
    letter-spacing: 0.3px;
    text-transform: uppercase;
    opacity: 0.78;
  }

  /* Compact fallback for slim/dense cards: `3L · $125` in text, never a pip
     strip and never without the amount. */
  .loans-compact {
    display: none;
    align-items: baseline;
    gap: 0.12rem;
    padding: 0.02rem 0.28rem;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.9);
    color: #3a2f0a;
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: max(0.64rem, var(--type-floor, 0px));
    font-weight: 800;
    white-space: nowrap;
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.16);
  }

  .loan-alert {
    font-weight: 900;
    color: #c0392b;
  }

  /* Distress: cash cannot cover the interest that is due now. */
  .debt-row.is-distress {
    border-top-color: #c0392b !important;
  }

  .debt-row.is-distress .loans-amount {
    background: #c0392b;
    color: #fff;
    padding: 0.02rem 0.3rem;
    border-radius: 4px;
  }

  .debt-row.is-distress .loans-compact {
    background: #c0392b;
    color: #fff;
  }

  .debt-row.is-distress .loan-alert {
    color: #fff;
  }

  /* Legacy row (payloads without loanState) keeps the original typography. */
  .loans-value {
    font-family: 'SF Mono', Monaco, monospace;
    font-weight: 700;
    font-size: max(0.85rem, var(--type-floor, 0px));
    text-align: right;
    white-space: nowrap;
  }

  .loans-sep {
    opacity: 0.45;
    margin: 0 0.15rem;
  }

  .loan-interest {
    font-weight: 600;
    opacity: 0.9;
  }

  /* A narrow desktop column still has to hold three stats side by side. */
  @media (max-width: 1500px) {
    :global(.companies[data-density='full']) .stat.share-price-stat .share-price-value,
    :global(.companies[data-density='full']) .stat.revenue-stat .revenue-value {
      font-size: 1.18rem;
    }

    :global(.companies[data-density='full']) .stat.shares .value {
      font-size: 1.1rem;
    }
  }

  /* ── compact cards (7+ corporations) ─────────────────────────────────── */
  :global(.companies[data-density='compact']) .company-card {
    padding: 0.45rem 0.62rem 0.4rem calc(0.62rem + var(--band, 0px) * 0.8);
  }

  :global(.companies[data-density='compact']) .company-header {
    margin-bottom: 0.25rem;
    padding-bottom: 0.2rem;
  }

  :global(.companies[data-density='compact']) .company-name {
    font-size: 1.15rem;
  }

  :global(.companies[data-density='compact']) .header-cash {
    font-size: 1.1rem;
  }

  :global(.companies[data-density='compact']) .company-meta {
    gap: 0.2rem;
    margin-bottom: 0.25rem;
  }

  :global(.companies[data-density='compact']) .meta-chip {
    font-size: max(0.6rem, var(--type-floor, 0px));
    padding: 0.1rem 0.32rem;
    gap: 0.2rem;
  }

  :global(.companies[data-density='compact']) .stat .label {
    font-size: max(0.56rem, var(--type-floor, 0px));
    margin-bottom: 0;
  }

  :global(.companies[data-density='compact']) .stat.share-price-stat .share-price-value,
  :global(.companies[data-density='compact']) .stat.revenue-stat .revenue-value {
    font-size: 1.02rem;
  }

  :global(.companies[data-density='compact']) .stat.shares .value {
    font-size: 0.98rem;
  }

  :global(.companies[data-density='compact']) .company-loans {
    margin-top: 0.2rem;
    padding-top: 0.15rem;
  }

  :global(.companies[data-density='compact']) .loans-label,
  :global(.companies[data-density='compact']) .loans-value {
    font-size: max(0.66rem, var(--type-floor, 0px));
  }

  :global(.companies[data-density='compact']) .status-tag {
    font-size: max(0.52rem, var(--type-floor, 0px));
    padding: 0.06rem 0.24rem;
  }

  :global(.companies[data-density='compact']) .turn-tag {
    font-size: max(0.52rem, var(--type-floor, 0px));
    padding: 0.08rem 0.26rem;
    letter-spacing: 0.4px;
  }

  :global(.companies[data-density='compact']) .queue-tag {
    font-size: max(0.82rem, var(--type-floor, 0px));
    padding: 0.09rem 0.24rem;
  }

  /* ── slim cards (mid-game: 15+ corporations in a half-height tile) ────── */
  :global(.companies[data-density='slim']) .company-card {
    padding: 0.3rem 0.5rem 0.26rem calc(0.5rem + var(--band, 0px) * 0.8);
    border-left-width: 3px;
  }

  :global(.companies[data-density='slim']) .company-header {
    margin-bottom: 0.1rem;
    padding-bottom: 0.08rem;
    border-bottom-width: 1px;
  }

  :global(.companies[data-density='slim']) .company-name {
    font-size: 1.02rem;
  }

  :global(.companies[data-density='slim']) .header-cash {
    font-size: 1rem;
  }

  /* Slim keeps the president's name (control at a glance) but drops the
     security/par chips — both are on the rules footer / the market tile. */
  :global(.companies[data-density='slim']) .company-meta {
    gap: 0.15rem;
    margin-bottom: 0.1rem;
  }

  :global(.companies[data-density='slim']) .meta-chip:not(.president-chip, .flag-chip, .income-chip) {
    display: none;
  }

  :global(.companies[data-density='slim']) .meta-chip {
    font-size: max(0.64rem, var(--type-floor, 0px));
    padding: 0.05rem 0.26rem;
    gap: 0.18rem;
  }

  :global(.companies[data-density='slim']) .president-dot {
    width: 7px;
    height: 7px;
  }

  :global(.companies[data-density='slim']) .company-stats {
    gap: 0.3rem;
  }

  /* Values only: the one-line legend above the grid carries the labels. */
  :global(.companies[data-density='slim']) .stat .label {
    display: none;
  }

  :global(.companies[data-density='slim']) .stat .value,
  :global(.companies[data-density='slim']) .stat.revenue-stat .revenue-value,
  :global(.companies[data-density='slim']) .stat.shares .value {
    font-size: 0.9rem;
  }

  :global(.companies[data-density='slim']) .stat.share-price-stat .share-price-value {
    font-size: 1rem;
  }

  :global(.companies[data-density='slim']) .company-loans {
    margin-top: 0.1rem;
    padding-top: 0.08rem;
  }

  :global(.companies[data-density='slim']) .loans-label,
  :global(.companies[data-density='slim']) .loans-value {
    font-size: max(0.58rem, var(--type-floor, 0px));
    letter-spacing: 0;
  }

  :global(.companies[data-density='slim']) .status-tag {
    display: none;
  }

  :global(.companies[data-density='slim']) .turn-tag {
    font-size: max(0.48rem, var(--type-floor, 0px));
    padding: 0.06rem 0.22rem;
    letter-spacing: 0.3px;
    gap: 0.12rem;
  }

  :global(.companies[data-density='slim']) .queue-tag {
    font-size: max(0.76rem, var(--type-floor, 0px));
    padding: 0.07rem 0.22rem;
  }

  /* ── dense cards (last resort: many corporations in a short tile) ─────── */
  /* A dense card must hold name + cash, the president chip, the three values
     and the debt row in its tier minimum (60px) — the paddings are shaved to
     a measured fit so a loan-line card never clips top and bottom on a short
     laptop (1366×768 puts 4 rows in a ~290px tile). */
  :global(.companies[data-density='dense']) .company-card {
    padding: 0.22rem 0.45rem 0.16rem calc(0.45rem + var(--band, 0px) * 0.8);
    border-left-width: 3px;
  }

  :global(.companies[data-density='dense']) .company-header {
    margin-bottom: 0.06rem;
    padding-bottom: 0.06rem;
    border-bottom-width: 1px;
    /* Tighter lines keep name + cash rows inside the 60px tier minimum on a
       4-row laptop tile — normal leading overflows the box by a couple of
       pixels and clips the card's top and bottom. */
    line-height: 1.15;
  }

  :global(.companies[data-density='dense']) .company-name {
    font-size: 1rem;
  }

  :global(.companies[data-density='dense']) .header-cash {
    font-size: 0.98rem;
  }

  /* Dense cards keep only the president: the colour dot is how you read
     ownership at a glance, everything else in the meta row is redundant with
     the rules footer or the market. */
  :global(.companies[data-density='dense']) .company-meta {
    gap: 0.15rem;
    margin-bottom: 0.08rem;
  }

  :global(.companies[data-density='dense']) .meta-chip:not(.president-chip, .flag-chip, .income-chip) {
    display: none;
  }

  :global(.companies[data-density='dense']) .meta-chip {
    font-size: max(0.6rem, var(--type-floor, 0px));
    padding: 0.05rem 0.25rem;
    gap: 0.15rem;
  }

  :global(.companies[data-density='dense']) .president-dot {
    width: 7px;
    height: 7px;
  }

  :global(.companies[data-density='dense']) .company-stats {
    gap: 0.25rem;
    line-height: 1.15;
  }

  /* Dense cards drop the per-card labels: the one-line legend above the grid
     explains the value order, so the numbers stay at a readable 1rem. */
  :global(.companies[data-density='dense']) .stat .label {
    display: none;
  }

  :global(.companies[data-density='dense']) .stat .value,
  :global(.companies[data-density='dense']) .stat.share-price-stat .share-price-value,
  :global(.companies[data-density='dense']) .stat.revenue-stat .revenue-value,
  :global(.companies[data-density='dense']) .stat.shares .value {
    font-size: 0.92rem;
  }

  :global(.companies[data-density='dense']) .company-loans {
    margin-top: 0.06rem;
    padding-top: 0.06rem;
    line-height: 1.1;
  }

  :global(.companies[data-density='dense']) .loans-label,
  :global(.companies[data-density='dense']) .loans-value {
    font-size: max(0.6rem, var(--type-floor, 0px));
    letter-spacing: 0;
  }

  :global(.companies[data-density='dense']) .status-tag {
    display: none;
  }

  :global(.companies[data-density='dense']) .turn-tag {
    font-size: max(0.5rem, var(--type-floor, 0px));
    padding: 0.05rem 0.16rem;
    letter-spacing: 0;
    gap: 0;
  }

  :global(.companies[data-density='dense']) .queue-tag {
    font-size: max(0.68rem, var(--type-floor, 0px));
    padding: 0.05rem 0.18rem;
    min-width: 1.45em;
  }

  :global(.companies[data-density='dense']) .turn-word {
    display: none;
  }

  :global(.companies[data-density='dense']) .turn-glyph {
    font-size: max(0.6rem, var(--type-floor, 0px));
  }

  /* Narrow *full* cards (a three-across centre column on a 1600px screen):
     tighten the stat labels and the loans line instead of dropping to two
     columns, so the market keeps the height. */
  @container (max-width: 252px) {
    :global(.companies[data-density='full']) .stat .label {
      font-size: max(0.58rem, var(--type-floor, 0px));
      letter-spacing: 0.3px;
    }

    :global(.companies[data-density='full']) .loans-value {
      font-size: max(0.72rem, var(--type-floor, 0px));
    }

    :global(.companies[data-density='full']) .loans-label {
      font-size: max(0.6rem, var(--type-floor, 0px));
    }
  }

  /* Narrow full cards on a big screen: larger type, so the words give way. */
  @media (min-width: 1700px) and (min-height: 900px) {
    :global(:root:not(.font-size-small)) .stat .label {
      letter-spacing: 0;
      text-transform: none;
    }

    @container (max-width: 280px) {
      :global(:root:not(.font-size-small)) .turn-word {
        display: none;
      }

      :global(:root:not(.font-size-small)) .company-stats {
        gap: 0.4rem;
      }

      :global(:root:not(.font-size-small) .companies[data-density='full']) .stat.share-price-stat .share-price-value,
      :global(:root:not(.font-size-small) .companies[data-density='full']) .stat.revenue-stat .revenue-value,
      :global(:root:not(.font-size-small) .companies[data-density='full']) .stat.shares .value {
        font-size: 1.15rem;
      }
    }
  }

  /* Narrowest cards (slim/dense): one type step down instead of letting a stat
     or the debt row overflow. The pips give way to a compact count+amount pill
     — the amount must never disappear. */
  @container (max-width: 185px) {
    /* At these widths the ticker + position badge + turn tag + cash no longer
       share one line without ellipsizing the ticker, so the badge moves to the
       meta line directly underneath instead of shrinking below legibility. */
    .queue-tag.tag-inline {
      display: none;
    }

    .queue-tag.tag-meta {
      display: inline-flex;
      font-size: max(0.68rem, var(--type-floor, 0px));
      min-width: 1.4em;
      padding: 0.03rem 0.16rem;
    }

    :global(.companies[data-density='dense']) .stat .value,
    :global(.companies[data-density='dense']) .stat.share-price-stat .share-price-value,
    :global(.companies[data-density='dense']) .stat.revenue-stat .revenue-value,
    :global(.companies[data-density='dense']) .stat.shares .value {
      font-size: max(0.8rem, var(--type-floor, 0px));
    }

    :global(.companies[data-density='dense']) .loans-label,
    :global(.companies[data-density='dense']) .loans-value {
      font-size: max(0.5rem, var(--type-floor, 0px));
    }

    /* Legacy payloads still drop the long interest tail here; loanState rows
       switch to the compact pill instead. */
    :global(.companies[data-density='dense']) .loans-sep,
    :global(.companies[data-density='dense']) .loan-interest {
      display: none;
    }

    .debt-row .loans-count,
    .debt-row .loans-amount {
      display: none;
    }

    /* Text pill, not pips: `3L · $125` stays readable and keeps the amount. */
    .debt-row .loans-compact {
      display: inline-flex;
      align-items: center;
      padding: 0.01rem 0.24rem;
      font-size: max(0.62rem, var(--type-floor, 0px));
    }

    :global(.companies[data-density='dense']) .debt-row .loans-compact {
      font-size: max(0.56rem, var(--type-floor, 0px));
      padding: 0.01rem 0.18rem;
    }

    .debt-row .loans-compact .loans-due {
      font-size: max(0.5rem, var(--type-floor, 0px));
    }

    /* A big screen has tall dense cards: use the room. */
    @media (min-width: 1700px) and (min-height: 900px) {
      :global(:root:not(.font-size-small) .companies[data-density='dense']) .company-name,
      :global(:root:not(.font-size-small) .companies[data-density='dense']) .header-cash {
        font-size: 1.15rem;
      }

      :global(:root:not(.font-size-small) .companies[data-density='dense']) .stat .value,
      :global(:root:not(.font-size-small) .companies[data-density='dense']) .stat.share-price-stat .share-price-value,
      :global(:root:not(.font-size-small) .companies[data-density='dense']) .stat.revenue-stat .revenue-value,
      :global(:root:not(.font-size-small) .companies[data-density='dense']) .stat.shares .value {
        font-size: 1.05rem;
      }
    }

    .debt-row {
      justify-content: flex-start;
      gap: 0.3rem;
      margin-top: 0;
      padding-top: 0.02rem;
    }

    :global(.companies[data-density='dense']) .company-card {
      padding-top: 0.1rem;
      padding-bottom: 0.1rem;
    }

    :global(.companies[data-density='dense']) .company-header {
      margin-bottom: 0.02rem;
    }

    /* Four lines on the lowest card. */
    :global(.companies[data-density='dense']) .company-card:has(.debt-row) .company-header,
    .company-stats:has(+ .debt-row) {
      padding-bottom: 0;
      line-height: 1;
    }

    :global(.companies[data-density='dense']) .company-meta {
      margin-bottom: 0.04rem;
    }
  }
</style>
