<script lang="ts">
  import { gameState } from '../stores';
  import { resolveCompanyColors } from '../companyColors';

  /**
   * Bank-pool block of the players zone: shares owned by the bank ('POOL'),
   * one chip per company in the company's own palette — the same chip grammar
   * as the portfolio, so "who holds what" reads as one continuous story.
   *
   * Hidden entirely while the pool is empty: an always-on placeholder would
   * burn vertical space in a column that already carries the loan panel.
   * Values live in the tooltip; the chip carries the count, which is what the
   * eye needs at wall distance.
   */

  interface PoolEntry {
    company: string;
    count: number;
    /** Per-share market value, for the tooltip total. */
    value: number;
  }

  // POOL entries aggregated per company (multiple records tolerated), in the
  // order the backend reports the companies. Only positive long counts show —
  // bank shorts are a separate structure and the pool never holds them.
  let entries = $derived.by((): PoolEntry[] => {
    const state = $gameState;
    if (!state?.shares) return [];

    const counts = new Map<string, number>();
    for (const share of state.shares) {
      if (share.owner !== 'POOL' || !(share.count > 0)) continue;
      if (!state.companies?.[share.company]) continue;
      counts.set(share.company, (counts.get(share.company) ?? 0) + share.count);
    }

    const out: PoolEntry[] = [];
    for (const share of state.shares) {
      if (share.owner !== 'POOL') continue;
      if (!counts.has(share.company)) continue;
      out.push({
        company: share.company,
        count: counts.get(share.company) ?? 0,
        value: state.companies[share.company].value ?? 0,
      });
      counts.delete(share.company);
    }
    return out;
  });

  let currency = $derived($gameState?.currency ?? '$');
</script>

{#if entries.length > 0}
  <div class="bank-pool">
    <div class="bank-head">
      <h3>Bank pool</h3>
      <span class="bank-hint">buyable at market price</span>
    </div>
    <div class="pool-chips">
      {#each entries as entry (entry.company)}
        {@const cc = resolveCompanyColors(
          $gameState?.gameVariant ?? '',
          entry.company,
          $gameState?.companies?.[entry.company]
        )}
        <span
          class="pool-chip"
          style="background-color: {cc.background}; color: {cc.text};"
          title="{entry.company}: {entry.count} shares in the bank pool · {currency}{entry.value.toLocaleString()} each · {currency}{(entry.count * entry.value).toLocaleString()} total"
        >
          <span class="p-company">{entry.company}</span>
          <span class="p-count">×{entry.count}</span>
        </span>
      {/each}
    </div>
  </div>
{/if}

<style>
  .bank-pool {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    flex: 0 0 auto;
    min-height: 0;
    overflow: hidden;
    border-top: 1px solid #e6eaed;
    padding-top: 0.35rem;
  }

  .bank-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0 0.1rem;
    flex-shrink: 0;
  }

  .bank-head h3 {
    margin: 0;
    font-size: 0.68rem;
    font-weight: 800;
    letter-spacing: 1.2px;
    text-transform: uppercase;
    color: #55636a;
  }

  .bank-hint {
    font-size: 0.6rem;
    color: #a7b3b9;
    white-space: nowrap;
  }

  .pool-chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.16rem 0.2rem;
    min-width: 0;
  }

  .pool-chip {
    display: inline-flex;
    align-items: baseline;
    gap: 0.22rem;
    flex: 0 1 auto;
    min-width: 0;
    max-width: 100%;
    padding: 0.05rem 0.32rem;
    border-radius: 999px;
    border: 1px solid rgba(0, 0, 0, 0.18);
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.7rem;
    line-height: 1.3;
  }

  .p-company {
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 700;
    color: inherit;
  }

  .p-count {
    flex-shrink: 0;
    font-weight: 600;
    color: inherit;
    opacity: 0.78;
  }
</style>
