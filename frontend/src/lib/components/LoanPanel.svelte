<script lang="ts">
  import { gameState } from '../stores';
  import { loanDebtors, loanInterestDue, loanSegments } from '../loanTrack';
  import type { LoanState } from '../types';

  /** Loan pool, rate track and debt per company, below the portfolio. */

  let { loanState }: { loanState: LoanState } = $props();

  let currency = $derived($gameState?.currency ?? '$');
  let segments = $derived(loanSegments($gameState, loanState));
  let dueTotal = $derived(loanInterestDue($gameState));
  let debtors = $derived(loanDebtors($gameState, loanState));
</script>

<section class="loan-panel" aria-label="Loan pool and rate track">
  <div class="loan-head">
    <h3>Loan pool</h3>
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
  </div>

  <div class="loan-brackets" style="--brackets: {segments.length};">
    {#each segments as segment}
      <span
        class="loan-bracket is-{segment.state}"
      >
        <span class="bracket-rate">{segment.rate}</span>
        <span class="bracket-count">{segment.remaining}L</span>
      </span>
    {/each}
  </div>

  {#if debtors.length > 0}
    <div class="loan-ledger">
      <div class="loan-ledger-head">
        <span>Debt by company</span>
        <span>{currency}{dueTotal.toLocaleString()} due this OR</span>
      </div>
      <div class="loan-ledger-list">
        {#each debtors as debtor (debtor.name)}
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

<style>
  /* Fills what the portfolio leaves. A block that does not fit wraps into a
     second column outside the panel, so a full players column drops the debt
     list first (the companies table has the same figures), then the track,
     and never cuts a line in half. */
  .loan-panel {
    flex: 1 1 0;
    min-height: 0;
    display: flex;
    flex-flow: column wrap;
    align-content: flex-start;
    gap: 6px 24px;
    border-top: 1px solid var(--line);
    padding-top: 4px;
    overflow: hidden;
  }

  .loan-head,
  .loan-brackets,
  .loan-ledger {
    width: 100%;
    flex-shrink: 0;
  }

  .loan-head,
  .loan-hero {
    display: flex;
    align-items: baseline;
    gap: 12px;
    white-space: nowrap;
  }

  .loan-head h3 {
    margin: 0 auto 0 0;
    font-size: var(--t-h3);
    font-weight: 700;
  }

  .loan-rate-value {
    font-size: calc(var(--t-h3) * 1.65);
    font-weight: 700;
    line-height: 1.05;
  }

  .loan-rate-caption {
    font-size: var(--t-body);
    color: var(--muted);
  }

  .loan-next {
    font-size: var(--t-h3);
    font-weight: 600;
  }

  .loan-next.is-warn {
    padding: 0 6px;
    border-radius: 3px;
    background: var(--bad);
    color: #fff;
  }

  .loan-brackets {
    display: grid;
    grid-template-columns: repeat(var(--brackets, 14), minmax(0, 1fr));
    gap: 2px;
  }

  .loan-bracket {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 2px;
    padding: 4px 0;
    background: var(--stripe);
    line-height: 1;
  }

  .bracket-rate {
    font-size: var(--t-body);
    font-weight: 700;
  }

  .bracket-count {
    font-size: max(12px, calc(var(--t-label) - 1px));
  }

  .loan-bracket.is-exhausted {
    background: none;
    box-shadow: inset 0 0 0 1px var(--line);
    color: var(--muted);
  }

  .loan-bracket.is-active {
    background: var(--lamp);
    color: var(--lamp-ink);
  }

  .loan-ledger-head {
    display: flex;
    justify-content: space-between;
    gap: 0.5rem;
    font-size: var(--t-label);
    color: var(--muted);
  }

  .loan-ledger-list {
    columns: 2;
    column-gap: 14px;
    padding: 1px;
  }

  .ledger-row {
    display: flex;
    align-items: baseline;
    gap: 6px;
    break-inside: avoid;
    font-size: var(--t-body);
    line-height: 1.55;
    white-space: nowrap;
  }

  .ledger-dot {
    width: 11px;
    height: 11px;
    border-radius: 2px;
    box-shadow: 0 0 0 1px var(--edge);
    flex-shrink: 0;
  }

  .ledger-name {
    min-width: 2.2em;
    font-weight: 700;
  }

  .ledger-loans,
  .ledger-suffix {
    font-size: max(12px, calc(var(--t-label) - 1px));
    color: var(--muted);
  }

  .ledger-amount {
    margin-left: auto;
    font-weight: 700;
  }

  .ledger-suffix {
    margin-left: 4px;
    font-weight: 500;
  }

  .ledger-alert {
    margin-right: 3px;
  }

  .is-distress .ledger-amount,
  .is-distress .ledger-suffix {
    color: var(--down);
  }

  @media (min-width: 1700px) and (min-height: 900px) {
    :global(:root:not(.font-size-small)) .ledger-row {
      font-size: 17px;
    }
  }

  @media (max-width: 900px) {
    .loan-panel {
      flex: 0 0 auto;
      flex-wrap: nowrap;
      overflow: visible;
    }

    .loan-brackets {
      grid-template-columns: repeat(min(7, var(--brackets, 7)), minmax(0, 1fr));
    }

    .loan-ledger-list {
      columns: 1;
    }

    .ledger-row {
      font-size: 17px;
    }
  }
</style>
