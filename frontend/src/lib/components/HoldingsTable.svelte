<script lang="ts">
  import { gameState } from '../stores';
  import { companyStyle, resolveCompanyColors } from '../companyColors';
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
   * A company this player presides over gets a yellow "P" on its chip, so
   * control is readable without opening a tooltip.
   */

  let summaries = $derived(buildPlayerSummaries($gameState));
  let currency = $derived($gameState?.currency ?? '$');

  function isPresident(player: string, company: string): boolean {
    return $gameState?.companies?.[company]?.president === player;
  }

  // Many players with long books need smaller chips, so every chip still fits
  // the column. On a phone the page is as long as it needs to be.
  let holdingCount = $derived(summaries.reduce((sum, summary) => sum + summary.holdings.length, 0));
  let density = $derived(summaries.length >= 6 || holdingCount > 20 ? 'tight' : 'normal');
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
        <tr>
          <td class="col-name">
            <div class="pname-cell">
              <span class="pdot" style="background-color: {color};"></span>
              <span class="pname" title={summary.name}>{summary.name}</span>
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
    --chip: 13px;
    --name: 14px;
    --value: 14.5px;
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    overflow: hidden;
    border-top: 1px solid var(--line);
    padding-top: 4px;
  }

  @media (min-width: 1700px) and (min-height: 900px) {
    :global(:root:not(.font-size-small)) .holdings-block {
      --chip: 19px;
      --name: 19px;
      --value: 20px;
    }

    :global(:root:not(.font-size-small)) .holdings-block[data-density='tight'] {
      --chip: 16px;
      --name: 17px;
      --value: 18px;
    }
  }

  .holdings-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem;
    padding-bottom: 1px;
    flex-shrink: 0;
  }

  .holdings-head h3 {
    margin: 0;
    font-size: var(--t-h3);
    font-weight: 700;
  }

  .holdings-hint {
    font-size: var(--t-label);
    color: var(--muted);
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
    font-size: var(--t-label);
    font-weight: 500;
    color: var(--muted);
    padding: 1px 0;
    white-space: nowrap;
  }

  td {
    padding: 4px 0;
    border-bottom: 1px solid var(--line);
    white-space: nowrap;
    overflow: hidden;
  }

  .holdings-block[data-density='tight'] td {
    padding: 3px 0;
  }

  tbody tr:last-child td {
    border-bottom: none;
  }

  .col-name {
    width: 25%;
  }

  .col-value {
    width: 16%;
    text-align: right;
  }

  td.col-value {
    font-weight: 600;
    font-size: var(--value);
    color: var(--muted);
  }

  /* Inner wrapper: flexing a <td> would break the fixed table layout. */
  .pname-cell {
    display: flex;
    align-items: center;
    gap: 5px;
    min-width: 0;
  }

  .pdot {
    width: 6px;
    height: 1.1em;
    flex-shrink: 0;
  }

  .pname {
    font-weight: 600;
    font-size: var(--name);
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 5px;
    min-width: 0;
    padding: 1px;
  }

  .holding-chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    flex: 0 1 auto;
    min-width: 0;
    max-width: 100%;
    padding: 0 5px 0 calc(5px + var(--band, 0px));
    border-radius: 2px;
    box-shadow: 0 0 0 1px var(--edge);
    font-size: var(--chip);
    font-weight: 800;
    line-height: 1.25;
  }

  .p-badge {
    flex: 0 0 auto;
    min-width: 0.95em;
    margin-left: -2px;
    background: var(--lamp);
    color: var(--lamp-ink);
    font-size: max(12px, 0.85em);
    line-height: 1.15;
    text-align: center;
  }

  .h-company {
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .h-count {
    flex-shrink: 0;
  }

  .none {
    color: var(--muted);
    font-size: var(--t-body);
  }

  @media (min-width: 1700px) and (min-height: 900px) {
    :global(:root:not(.font-size-small)) .p-badge {
      font-size: max(14px, 0.85em);
    }
  }

  @media (max-width: 900px) {
    .holdings-block,
    .holdings-block[data-density='tight'] {
      --chip: 17px;
      --name: 17px;
      --value: 18px;
    }

    .p-badge {
      font-size: 14px;
    }

    .col-value {
      width: 18%;
    }
  }
</style>
