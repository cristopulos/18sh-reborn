<script lang="ts">
  import { gameState, highlightTarget } from '../stores';
  import { certRuleInfo } from '../rulesProfile';
  import { buildPlayerSummaries, formatMoney } from '../playerSummary';

  /**
   * The players zone of the wall display: one line per player, sorted by net
   * worth. Cash is the biggest number on the page. Certificates sit beside the
   * name and open shorts in the last column.
   *
   * The table is `table-layout: fixed` with a measured column width, so the
   * number of short chips is derived from the space actually available — no
   * horizontal overflow and no clipped chips.
   *
   * `nextPlayer` marks who acts in the stock round, or starts the next one. The
   * mark goes to a second line when the name leaves no room.
   */

  let { nextPlayer = '' }: { nextPlayer?: string } = $props();

  let summaries = $derived(buildPlayerSummaries($gameState));

  let currency = $derived($gameState?.currency ?? '$');

  let showCerts = $derived(summaries.some((s) => s.certLimit > 0));
  let showShorts = $derived(summaries.some((s) => s.shorts.length > 0));

  let certRuleHint = $derived(certRuleInfo($gameState?.rulesProfile));
  let certTitle = $derived(certRuleHint?.title ?? 'Certificates held / certificate limit');

  let highlightedPlayer = $derived(
    $highlightTarget?.kind === 'player' ? $highlightTarget.name : ''
  );

  // The measured table width decides how large the money can be printed and how
  // many shorts fit, so nothing is ever cut off.
  let tableWidth = $state(0);
  const CELL_PADDING = 12;

  /** Largest type (px) at which the longest amount fits its column. */
  function fitSize(amounts: number[]): number {
    const longest = Math.max(1, ...amounts.map((amount) => formatMoney(currency, amount).length));
    return (tableWidth * (showShorts ? 0.18 : 0.26) - CELL_PADDING) / (longest * 0.54);
  }
  let cashFit = $derived(fitSize(summaries.map((s) => s.cash)));
  let totalFit = $derived(fitSize(summaries.map((s) => s.total)));

  type Short = (typeof summaries)[number]['shorts'][number];
  function visibleShorts(shorts: Short[]): Short[] {
    const room = tableWidth * 0.26 - CELL_PADDING;
    const chip = (short: Short) => short.company.length * 8 + 23;
    let used = 0;
    let count = 0;
    while (count < shorts.length) {
      used += chip(shorts[count]) + (count > 0 ? 3 : 0);
      const more = count < shorts.length - 1 ? 18 : 0;
      if (count > 0 && used + more > room) break;
      count++;
    }
    return shorts.slice(0, count);
  }

  function shortTitle(name: string, summary: (typeof summaries)[number]): string {
    const parts = summary.shorts.map((s) => `${s.company} short ${s.count}`);
    if (summary.shortLiability > 0) {
      parts.push(`liability ${currency}${summary.shortLiability.toLocaleString()}`);
    }
    return `${name}: ${parts.join(' · ')}`;
  }
</script>

<div class="players-table-wrap" class:is-few={summaries.length <= 4} class:is-many={summaries.length >= 6} class:has-shorts={showShorts} style={tableWidth > 0 ? `--cash-fit: ${cashFit}px; --total-fit: ${totalFit}px;` : undefined} bind:clientWidth={tableWidth}>
  <table class="players-table">
    <thead>
      <tr>
        <th class="col-name">Player</th>
        <th class="col-money">Cash</th>
        <th class="col-money">Net worth</th>
        {#if showShorts}
          <th class="col-shorts">Shorts</th>
        {/if}
      </tr>
    </thead>
    <tbody>
      {#each summaries as summary (summary.name)}
        {@const player = summary.player}
        {@const isHighlighted = highlightedPlayer === summary.name}
        {@const isBankrupt = player.bankrupt === true}
        {@const isNext = nextPlayer !== '' && nextPlayer === summary.name}
        {@const shortList = visibleShorts(summary.shorts)}
        {@const extraShorts = summary.shorts.length - shortList.length}
        <tr
          class="player-row {isHighlighted ? 'card-flash' : ''} {isBankrupt ? 'is-bankrupt' : ''} {isNext ? 'is-next' : ''}"
        >
          <td class="col-name player-name"><span class="player-dot" style="background-color: {player.color || '#888888'};"></span><span class="player-name-text">{summary.name}</span>{#if showCerts && !isBankrupt}<span
                class="cert-badge {summary.overCertLimit ? 'is-over' : ''}"
                title="{certTitle} — {summary.certCount} of {summary.certLimit}"
              >{summary.certCount}/{summary.certLimit}</span>{/if}{#each summary.overHolding as company}<span
                class="cert-badge is-over"
                title="Holds more than 60% of {company}: must sell first"
              >{company} &gt; 60%</span>{/each}{#if isBankrupt}<span class="bankrupt-tag">out</span>{/if}{#if isNext}<span class="next-badge">{$gameState?.round === 'SR' ? 'Turn' : 'Next SR'}</span>{/if}</td>
          <td class="col-money cash-value">{formatMoney(currency, summary.cash)}</td>
          <td class="col-money total-value">{formatMoney(currency, summary.total)}</td>
          {#if showShorts}
            <td class="col-shorts">
              <div class="shorts-cell" title={shortTitle(summary.name, summary)}>
                {#if summary.shorts.length === 0}
                  <span class="shorts-none">—</span>
                {:else}
                  {#each shortList as short}
                    <span class="short-chip">
                      {short.company}<span class="short-x">×{short.count}</span>
                    </span>
                  {/each}
                  {#if extraShorts > 0}
                    <span class="short-more">+{extraShorts}</span>
                  {/if}
                {/if}
              </div>
            </td>
          {/if}
        </tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .players-table-wrap {
    --cash: 17px;
    --total: 15px;
    --name: 15px;
    min-height: 0;
    flex-shrink: 0;
  }

  /* The big screen: the fewer players, the larger their money. */
  @media (min-width: 1700px) and (min-height: 900px) {
    :global(:root:not(.font-size-small)) .players-table-wrap {
      --cash: 27px;
      --total: 21px;
      --name: 20px;
    }

    :global(:root:not(.font-size-small)) .is-few {
      --cash: 32px;
      --total: 23px;
      --name: 21px;
    }

    :global(:root:not(.font-size-small)) .is-many {
      --cash: 23px;
      --total: 19px;
      --name: 18px;
    }
  }

  .players-table {
    width: 100%;
    border-collapse: collapse;
    table-layout: fixed;
  }

  th {
    padding: 0 6px 2px;
    text-align: left;
    font-size: var(--t-label);
    font-weight: 500;
    color: var(--muted);
    white-space: nowrap;
  }

  th.col-name {
    padding-left: 14px;
  }

  .col-name {
    width: 48%;
  }

  .col-money {
    width: 26%;
    text-align: right;
  }

  .has-shorts .col-name {
    width: 38%;
  }

  .has-shorts .col-money {
    width: 18%;
  }

  .col-shorts {
    width: 26%;
    text-align: left;
  }

  td {
    padding: 3px 6px;
    border-bottom: 1px solid var(--line);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    line-height: 1.15;
  }

  tbody tr:nth-child(odd) {
    background: var(--stripe);
  }

  .player-name {
    font-size: var(--name);
    font-weight: 600;
    white-space: normal;
  }

  /* The player's colour as a bar at the start of the row. */
  .player-dot {
    display: inline-block;
    width: 6px;
    height: 1.4em;
    margin-right: 8px;
    vertical-align: middle;
  }

  .player-name-text {
    vertical-align: middle;
  }

  .cert-badge,
  .bankrupt-tag,
  .next-badge {
    display: inline-block;
    margin-left: 7px;
    vertical-align: middle;
    font-size: var(--t-body);
    font-weight: 500;
    line-height: 1.25;
    white-space: nowrap;
  }

  .cert-badge {
    color: var(--muted);
  }

  .cert-badge.is-over,
  .bankrupt-tag {
    padding: 0 5px;
    border-radius: 3px;
    background: var(--bad);
    color: #fff;
    font-weight: 700;
  }

  .bankrupt-tag {
    background: var(--edge);
    color: var(--page);
  }

  .next-badge {
    padding: 0 5px;
    border-radius: 3px;
    background: var(--lamp);
    color: var(--lamp-ink);
    font-size: max(12.5px, calc(var(--t-label) - 1px));
    font-weight: 700;
  }

  .cash-value {
    font-size: min(var(--cash), var(--cash-fit, 99px));
    font-weight: 700;
  }

  .total-value {
    font-size: min(var(--total), var(--total-fit, 99px));
    font-weight: 600;
    color: var(--muted);
  }

  /* The flex container lives inside the cell: a `display:flex` on the <td>
     itself would take it out of the fixed table layout. */
  .shorts-cell {
    display: flex;
    align-items: center;
    gap: 3px;
    overflow: hidden;
  }

  .short-chip,
  .short-more {
    flex-shrink: 0;
    font-size: max(12px, calc(var(--t-label) - 1px));
    font-weight: 700;
    line-height: 1.25;
  }

  .short-chip {
    padding: 0 3px;
    border: 1px solid var(--down);
    border-radius: 2px;
    color: var(--down);
  }

  .short-x {
    margin-left: 0.1rem;
  }

  .short-more,
  .shorts-none {
    color: var(--muted);
  }

  .player-row.is-bankrupt {
    opacity: 0.88;
  }

  .player-row.is-bankrupt .player-name-text,
  .player-row.is-bankrupt .cash-value,
  .player-row.is-bankrupt .total-value {
    text-decoration: line-through;
    text-decoration-thickness: 1px;
  }

  @media (max-width: 900px) {
    .players-table-wrap {
      --cash: 23px;
      --total: 18px;
      --name: 18px;
    }

    td,
    th {
      padding-inline: 4px;
    }

    .cert-badge,
    .next-badge,
    .bankrupt-tag {
      margin-left: 5px;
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
    outline-offset: -3px;
    animation: card-flash 1.2s ease-in-out 2;
  }

  @media (prefers-reduced-motion: reduce) {
    .card-flash {
      animation: none;
    }
  }
</style>
