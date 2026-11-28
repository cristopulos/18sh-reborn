<script lang="ts">
  import { gameState } from '../stores';
  import { hexToRgbaBackground } from '../companyColors';
  import { buildPlayerSummaries, formatMoney } from '../playerSummary';

  /**
   * Portfolio block of the players zone: one line per player with the long
   * positions as inline chips. The number of chips is derived from the measured
   * block width, so a company-heavy portfolio collapses into a "+N" chip
   * instead of widening the table.
   *
   * The percentages and the per-holding value live in the chip tooltip; the
   * column only carries the share count, which is what the eye needs.
   */

  let summaries = $derived(buildPlayerSummaries($gameState));
  let currency = $derived($gameState?.currency ?? '$');

  let blockWidth = $state(0);
  const CHIP_PX = 58;

  // Name column ≈ 34%, value column ≈ 16% → the remainder holds the chips.
  let visibleChips = $derived(Math.max(1, Math.floor((blockWidth * 0.5 - 6) / CHIP_PX)));
</script>

<div class="holdings-block" bind:clientWidth={blockWidth}>
  <div class="holdings-head">
    <h3>Portfolio</h3>
    <span class="holdings-hint">long positions</span>
  </div>

  <table class="holdings-table">
    <thead>
      <tr>
        <th class="col-name">Player</th>
        <th class="col-holdings">Shares</th>
        <th class="col-value">Value</th>
      </tr>
    </thead>
    <tbody>
      {#each summaries as summary (summary.name)}
        {@const color = summary.player.color || '#888888'}
        {@const visible = summary.holdings.slice(0, visibleChips)}
        {@const hidden = summary.holdings.length - visible.length}
        <tr style="background-color: {hexToRgbaBackground(color)};">
          <td class="col-name">
            <div class="pname-cell">
              <span class="pdot" style="background-color: {color};"></span>
              <span class="pname" style="color: {color};">{summary.name}</span>
            </div>
          </td>
          <td class="col-holdings">
            <div class="chips">
              {#if visible.length === 0}
                <span class="none">No shares</span>
              {:else}
                {#each visible as holding (holding.company)}
                  <span
                    class="holding-chip"
                    title="{holding.company}: {holding.count} shares · {holding.percentage.toFixed(0)}% of the company · {currency}{holding.value.toLocaleString()}"
                  >
                    <span class="h-company">{holding.company}</span>
                    <span class="h-count">×{holding.count}</span>
                  </span>
                {/each}
                {#if hidden > 0}
                  <span
                    class="more"
                    title={summary.holdings
                      .slice(visible.length)
                      .map((h) => `${h.company} ×${h.count}`)
                      .join(', ')}
                  >
                    +{hidden}
                  </span>
                {/if}
              {/if}
            </div>
          </td>
          <td class="col-value">{formatMoney(currency, summary.holdingsValue)}</td>
        </tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .holdings-block {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    overflow: hidden;
    border-top: 1px solid #e6eaed;
    padding-top: 0.35rem;
  }

  .holdings-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0 0.1rem 0.25rem;
    flex-shrink: 0;
  }

  .holdings-head h3 {
    margin: 0;
    font-size: 0.68rem;
    font-weight: 800;
    letter-spacing: 1.2px;
    text-transform: uppercase;
    color: #55636a;
  }

  .holdings-hint {
    font-size: 0.6rem;
    color: #a7b3b9;
    white-space: nowrap;
  }

  .holdings-table {
    width: 100%;
    border-collapse: collapse;
    table-layout: fixed;
    min-height: 0;
  }

  th {
    text-align: left;
    font-size: 0.62rem;
    font-weight: 800;
    letter-spacing: 0.5px;
    text-transform: uppercase;
    color: #7f8c8d;
    padding: 0.15rem 0.3rem;
    border-bottom: 1px solid #e6eaed;
    white-space: nowrap;
  }

  td {
    padding: 0.3rem;
    border-bottom: 1px solid #eef1f3;
    white-space: nowrap;
    overflow: hidden;
  }

  tbody tr:last-child td {
    border-bottom: none;
  }

  .col-name {
    width: 34%;
  }

  .col-value {
    width: 16%;
    text-align: right;
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-weight: 700;
    font-size: 0.92rem;
    color: #2c3e50;
  }

  /* Inner wrapper: flexing a <td> would break the fixed table layout. */
  .pname-cell {
    display: flex;
    align-items: baseline;
    gap: 0.3rem;
    min-width: 0;
  }

  .pdot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    flex-shrink: 0;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.2);
  }

  .pname {
    font-weight: 700;
    font-size: 0.82rem;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .chips {
    display: flex;
    align-items: center;
    gap: 0.2rem;
    overflow: hidden;
  }

  .holding-chip {
    display: inline-flex;
    align-items: baseline;
    gap: 0.2rem;
    flex-shrink: 0;
    padding: 0.05rem 0.32rem;
    border-radius: 999px;
    background: #fff;
    border: 1px solid #dde3e7;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.7rem;
    line-height: 1.3;
  }

  .h-company {
    font-weight: 700;
    color: #2c3e50;
  }

  .h-count {
    font-weight: 600;
    color: #5f6b70;
  }

  .more {
    flex-shrink: 0;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.68rem;
    font-weight: 700;
    color: #6d7b82;
    padding: 0.05rem 0.3rem;
    border-radius: 999px;
    background: #eef1f3;
  }

  .none {
    color: #b6c0c5;
    font-style: italic;
    font-size: 0.78rem;
  }
</style>
