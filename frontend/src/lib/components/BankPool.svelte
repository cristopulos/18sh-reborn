<script lang="ts">
  import { gameState } from '../stores';
  import { companyStyle, resolveCompanyColors } from '../companyColors';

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
          style={companyStyle(cc)}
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
    gap: 3px;
    flex: 0 0 auto;
    min-height: 0;
    overflow: hidden;
    border-top: 1px solid var(--line);
    padding-top: 4px;
  }

  .bank-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem;
    flex-shrink: 0;
  }

  .bank-head h3 {
    margin: 0;
    font-size: var(--t-h3);
    font-weight: 700;
    white-space: nowrap;
  }

  .bank-hint {
    font-size: var(--t-label);
    color: var(--muted);
    white-space: nowrap;
  }

  .pool-chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 5px;
    min-width: 0;
    padding: 1px;
  }

  .pool-chip {
    display: inline-flex;
    align-items: baseline;
    gap: 5px;
    flex: 0 1 auto;
    min-width: 0;
    max-width: 100%;
    padding: 0 5px 0 calc(5px + var(--band, 0px));
    border-radius: 2px;
    box-shadow: 0 0 0 1px var(--edge);
    font-size: var(--t-body);
    font-weight: 800;
    line-height: 1.25;
  }

  .p-company {
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .p-count {
    flex-shrink: 0;
  }

  /* Laptops: the title shares the line with the shares. */
  @media (min-width: 901px) and (max-height: 840px) {
    .bank-pool {
      flex-direction: row;
      align-items: baseline;
      gap: 0.6rem;
    }

    .bank-hint {
      display: none;
    }
  }
</style>
