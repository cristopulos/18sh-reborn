<script lang="ts">
  import { gameState } from '../stores';
  import { companyStyle, hexToRgbaBackground, playerInk, resolveCompanyColors } from '../companyColors';
  import { buildPlayerSummaries, formatMoney } from '../playerSummary';

  /**
   * Portfolio block of the players zone: one line per player with every long
   * position as an inline chip. The chips wrap onto as many lines as the
   * portfolio needs — a holding is prominent enough that it is never
   * abbreviated to a "+N" chip — and the row grows with them.
   *
   * The percentages and the per-holding value live in the chip tooltip; the
   * column only carries the share count, which is what the eye needs.
   *
   * A company this player presides over gets a gold "P" badge and a gold
   * hairline on its chip, so control is readable without opening a tooltip.
   */

  let summaries = $derived(buildPlayerSummaries($gameState));
  let currency = $derived($gameState?.currency ?? '$');

  function isPresident(player: string, company: string): boolean {
    return $gameState?.companies?.[company]?.president === player;
  }

  // One density step, in the spirit of the card ladder (cardLayout.ts): a player with a
  // long book gets smaller chips and a narrower name column so every chip
  // still fits the tile instead of being clipped.
  let maxHoldings = $derived(
    summaries.reduce((max, summary) => Math.max(max, summary.holdings.length), 0)
  );
  let density = $derived(maxHoldings >= 5 ? 'tight' : 'normal');
</script>

<div class="holdings-block" data-density={density}>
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
        <tr style="background-color: {hexToRgbaBackground(color)};">
          <td class="col-name">
            <div class="pname-cell">
              <span class="pdot" style="background-color: {color};"></span>
              <span class="pname" style="color: {playerInk(color)};" title={summary.name}>{summary.name}</span>
            </div>
          </td>
          <td class="col-holdings">
            <div class="chips">
              {#if summary.holdings.length === 0}
                <span class="none">No shares</span>
              {:else}
                {#each summary.holdings as holding (holding.company)}
                  {@const presides = isPresident(summary.name, holding.company)}
                  {@const cc = resolveCompanyColors(
                    $gameState?.gameVariant ?? '',
                    holding.company,
                    $gameState?.companies?.[holding.company]
                  )}
                  <span
                    class="holding-chip"
                    class:is-president={presides}
                    style={companyStyle(cc)}
                    title="{holding.company}: {holding.count} shares · {holding.percentage.toFixed(0)}% of the company · {currency}{holding.value.toLocaleString()}{presides ? ` — President of ${holding.company}` : ''}"
                  >
                    {#if presides}
                      <span
                        class="p-badge"
                        title="President of {holding.company}"
                        aria-label="President of {holding.company}"
                      >P</span>
                    {/if}
                    <span class="h-company">{holding.company}</span>
                    <span class="h-count">×{holding.count}</span>
                  </span>
                {/each}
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
    font-size: max(0.68rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 1.2px;
    text-transform: uppercase;
    color: #55636a;
  }

  .holdings-hint {
    font-size: max(0.6rem, var(--type-floor, 0px));
    color: #65747c;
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
    font-size: max(0.62rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 0.5px;
    text-transform: uppercase;
    color: #65747c;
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

  /* Player names are short; the money is right-aligned and needs the room
     for a five-figure value, so the name column gives way, not the chips. */
  .col-name {
    width: 28%;
  }

  .col-value {
    width: 22%;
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
    font-size: max(0.82rem, var(--type-floor, 0px));
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.16rem 0.2rem;
    min-width: 0;
  }

  .holding-chip {
    display: inline-flex;
    align-items: baseline;
    gap: 0.22rem;
    flex: 0 1 auto;
    min-width: 0;
    max-width: 100%;
    padding: 0.05rem 0.32rem 0.05rem calc(0.32rem + var(--band, 0px));
    border-radius: 999px;
    /* Background + text come inline from the company's colors (same palette
       as the company cards), so each chip is distinguishable at wall distance. */
    border: 1px solid rgba(0, 0, 0, 0.18);
    font-family: 'SF Mono', Monaco, monospace;
    font-size: max(0.7rem, var(--type-floor, 0px));
    line-height: 1.3;
  }

  /* President chip: the company's own colors plus a gold hairline and the
     small "P" badge — control reads at a glance without a tooltip. */
  .holding-chip.is-president {
    border-color: #e7bf4a;
    box-shadow: inset 0 0 0 1px rgba(231, 191, 74, 0.35);
  }

  .p-badge {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    align-self: center;
    width: 0.85rem;
    height: 0.85rem;
    border-radius: 3px;
    background: #edc23f;
    color: #402f04;
    font-size: max(0.55rem, var(--type-floor, 0px));
    font-weight: 900;
    line-height: 1;
    flex: 0 0 auto;
  }

  .h-company {
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 700;
    /* Inherit the chip's company text color; opacity drops the weight so the
       ticker and count separate without a fixed grey. */
    color: inherit;
  }

  .h-count {
    flex-shrink: 0;
    font-weight: 600;
    color: inherit;
    opacity: 0.78;
  }

  .none {
    color: #b6c0c5;
    font-style: italic;
    font-size: max(0.78rem, var(--type-floor, 0px));
  }

  /* ── tight portfolio (a player holds five or more companies) ───────────── */
  .holdings-block[data-density='tight'] td {
    padding: 0.24rem 0.3rem;
  }

  .holdings-block[data-density='tight'] .col-name {
    width: 24%;
  }

  .holdings-block[data-density='tight'] .col-value {
    width: 22%;
    font-size: 0.88rem;
  }

  .holdings-block[data-density='tight'] .chips {
    gap: 0.12rem 0.18rem;
  }

  .holdings-block[data-density='tight'] .holding-chip {
    gap: 0.16rem;
    padding: 0.03rem 0.27rem 0.03rem calc(0.27rem + var(--band, 0px));
    font-size: max(0.66rem, var(--type-floor, 0px));
    line-height: 1.25;
  }

  .holdings-block[data-density='tight'] .p-badge {
    width: 0.78rem;
    height: 0.78rem;
    font-size: max(0.5rem, var(--type-floor, 0px));
  }
</style>
