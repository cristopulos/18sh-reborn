<script lang="ts">
  import { gameState } from '../stores';
  import { loanDebtors, loanInterestDue, loanSegments } from '../loanTrack';
  import type { LoanState } from '../types';

  /** Loan pool, rate track and debt per company, below the portfolio. */

  let { loanState }: { loanState: LoanState } = $props();

  let currency = $derived($gameState?.currency ?? '$');
  let segments = $derived(loanSegments($gameState, loanState));
  // Two rows of brackets keep each tile wide enough for a readable rate and
  // count (14 → 7+7, the 12-bracket 5+p ladder → 6+6).
  let bracketColumns = $derived(Math.max(1, Math.ceil(segments.length / 2)));
  let dueTotal = $derived(loanInterestDue($gameState));
  let debtors = $derived(loanDebtors($gameState, loanState));
</script>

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
    font-size: max(0.7rem, var(--type-floor, 0px));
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
    font-size: max(0.62rem, var(--type-floor, 0px));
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
    color: #65747c;
  }

  .bracket-rate {
    font-size: 1.05rem;
    font-weight: 800;
  }

  .bracket-count {
    font-size: max(0.78rem, var(--type-floor, 0px));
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
    font-size: max(0.82rem, var(--type-floor, 0px));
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
    font-size: max(0.6rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 0.8px;
    text-transform: uppercase;
    color: #65747c;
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
    font-size: max(0.85rem, var(--type-floor, 0px));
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
    font-size: max(0.72rem, var(--type-floor, 0px));
    font-weight: 700;
    color: #65747c;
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
    font-size: max(0.55rem, var(--type-floor, 0px));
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
      font-size: max(0.76rem, var(--type-floor, 0px));
      padding: 0.06rem 0.26rem;
    }

    .ledger-name {
      font-size: max(0.8rem, var(--type-floor, 0px));
    }

    .ledger-amount {
      font-size: max(0.84rem, var(--type-floor, 0px));
    }
  }

  @media (max-width: 900px) {
    /* The loan section is no longer squeezed into the players column's slack:
       it grows with its content, and the height-keyed container steps stop
       reacting — size containment would be the wrong axis here. */
    .loan-panel {
      flex: 0 0 auto;
      container-type: inline-size;
      overflow: visible;
    }

    /* The ≤355px width step above hides the per-bracket rates for squeezed
       desktop columns; a phone's full-width panel shows them again. */
    .loan-panel .bracket-rate {
      display: block;
    }
  }
</style>
