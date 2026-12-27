<script lang="ts">
  import { gameState, highlightTarget } from '../stores';
  import { certRuleInfo } from '../rulesProfile';
  import { hexToRgbaBackground, playerInk } from '../companyColors';
  import { buildPlayerSummaries, formatMoney } from '../playerSummary';

  /**
   * The players zone of the wall display: one line per player, sorted by net
   * worth. Cash and net worth are the big numbers; certificates sit as a small
   * badge next to the name and open shorts as chips in the last column, so a
   * short position never adds a second line to the table.
   *
   * The table is `table-layout: fixed` with a measured column width, so the
   * number of short chips is derived from the space actually available — no
   * horizontal overflow and no clipped chips.
   *
   * `nextPlayer` (only set during a stock round) marks that player's row with a
   * gold accent and a "Next" chip under the name: the name cell is too narrow in
   * the 1280px layout for an inline chip beside the certificates.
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

  // Measured table width drives the short-chip budget (the last column is 30%).
  let tableWidth = $state(0);
  const CHIP_PX = 54;
  let visibleShorts = $derived(
    Math.max(1, Math.floor((tableWidth * 0.28 - 8) / CHIP_PX))
  );

  // Money type scales with the measured column so the widest realistic figure
  // ("$100,000") never has to be truncated.
  let moneySize = $derived(
    Math.max(0.9, Math.min(1.06, tableWidth / 400))
  );

  function shortTitle(name: string, summary: (typeof summaries)[number]): string {
    const parts = summary.shorts.map((s) => `${s.company} short ${s.count}`);
    if (summary.shortLiability > 0) {
      parts.push(`liability ${currency}${summary.shortLiability.toLocaleString()}`);
    }
    return `${name}: ${parts.join(' · ')}`;
  }
</script>

<div class="players-table-wrap" bind:clientWidth={tableWidth} style="--money-size: {moneySize.toFixed(2)}rem;">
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
        {@const bgColor = hexToRgbaBackground(player.color || '#888888')}
        {@const dotColor = player.color || '#666666'}
        {@const textColor = playerInk(dotColor)}
        {@const isHighlighted = highlightedPlayer === summary.name}
        {@const isBankrupt = player.bankrupt === true}
        {@const isNext = nextPlayer !== '' && nextPlayer === summary.name}
        {@const shortList = summary.shorts.slice(0, visibleShorts)}
        {@const extraShorts = summary.shorts.length - shortList.length}
        <tr
          class="player-row {isHighlighted ? 'card-flash' : ''} {isBankrupt ? 'is-bankrupt' : ''} {isNext ? 'is-next' : ''}"
          style="background-color: {bgColor};"
        >
          <td class="col-name player-name" style="color: {textColor};"><span class="player-dot" style="background-color: {dotColor};"></span><span class="player-name-text">{summary.name}</span>{#if showCerts && !isBankrupt}<span
                class="cert-badge {summary.overCertLimit ? 'is-over' : ''}"
                title="{certTitle} — {summary.certCount} of {summary.certLimit}"
              >{summary.certCount}/{summary.certLimit}</span>{/if}{#each summary.overHolding as company}<span
                class="cert-badge is-over"
                title="Holds more than 60% of {company}: must sell first"
              >{company} &gt; 60%</span>{/each}{#if isBankrupt}<span class="bankrupt-tag">out</span>{/if}{#if isNext}<span class="next-badge">
              <span class="next-arrow" aria-hidden="true">▶</span>{$gameState?.round === 'SR' ? 'Turn' : 'Next SR'}
            </span>{/if}</td>
          <td class="col-money cash-value">{formatMoney(currency, summary.cash)}</td>
          <td class="col-money total-value">{formatMoney(currency, summary.total)}</td>
          {#if showShorts}
            <td class="col-shorts">
              <div class="shorts-cell" title={shortTitle(summary.name, summary)}>
                {#if summary.shorts.length === 0}
                  <span class="shorts-none">—</span>
                {:else}
                  {#each shortList as short}
                    <span class="short-chip" style="border-color: {textColor}; color: {textColor};">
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
    min-height: 0;
    flex-shrink: 0;
  }

  .players-table {
    width: 100%;
    border-collapse: collapse;
    table-layout: fixed;
    background: white;
  }

  thead {
    background: #eef1f3;
  }

  th {
    padding: 0.3rem 0.35rem;
    text-align: left;
    font-size: max(0.68rem, var(--type-floor, 0px));
    font-weight: 800;
    color: #5a6a70;
    text-transform: uppercase;
    letter-spacing: 0.6px;
    white-space: nowrap;
    border-bottom: 2px solid #dde3e7;
  }

  .col-name {
    width: 28%;
  }

  .col-money {
    width: 22%;
    text-align: right;
  }

  .col-shorts {
    width: 28%;
    text-align: left;
  }

  td {
    padding: 0.45rem 0.3rem;
    border-bottom: 1px solid #eceff1;
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  tbody tr:last-child td {
    border-bottom: none;
  }

  .player-name {
    font-family: inherit;
    font-size: 0.9rem;
    font-weight: 700;
    color: #333;
  }

  .player-dot {
    display: inline-block;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    margin-right: 0.22rem;
    vertical-align: 1px;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.22);
  }

  .player-name-text {
    vertical-align: middle;
  }

  /* Certificates as a compact badge beside the name */
  .cert-badge {
    display: inline-block;
    margin-left: 0.22rem;
    padding: 0.02rem 0.2rem;
    border-radius: 4px;
    background: rgba(44, 62, 80, 0.09);
    color: #55636a;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: max(0.6rem, var(--type-floor, 0px));
    font-weight: 700;
    vertical-align: 1px;
  }

  .cert-badge.is-over {
    background: #e74c3c;
    color: #fff;
  }

  .cash-value {
    font-size: var(--money-size, 1.02rem);
    font-weight: 700;
    color: #2c3e50;
  }

  .total-value {
    font-size: var(--money-size, 1.02rem);
    font-weight: 800;
    color: #8e44ad;
  }

  /* Shorts: inline chips only, never a sub-row.
     The flex container lives inside the cell — a `display:flex` on the <td>
     itself would take it out of the fixed table layout and collapse the column. */
  .shorts-cell {
    font-family: inherit;
    display: flex;
    align-items: center;
    gap: 0.2rem;
    overflow: hidden;
  }

  .short-chip {
    display: inline-block;
    flex-shrink: 0;
    padding: 0.04rem 0.28rem;
    border: 1px solid;
    border-radius: 999px;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: max(0.68rem, var(--type-floor, 0px));
    font-weight: 700;
    line-height: 1.25;
    background: rgba(255, 255, 255, 0.75);
  }

  .short-x {
    font-weight: 800;
    margin-left: 0.1rem;
  }

  .short-more {
    flex-shrink: 0;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: max(0.66rem, var(--type-floor, 0px));
    font-weight: 700;
    color: #b35c00;
    background: rgba(243, 156, 18, 0.16);
    border-radius: 999px;
    padding: 0.04rem 0.28rem;
  }

  .shorts-none {
    color: #b6c0c5;
  }

  .player-row.is-bankrupt {
    opacity: 0.55;
  }

  /* Stock-round pointer: a gold edge on the row plus a compact "Next" chip
     under the name. The chip has its own line because the 1280px name column
     has no room beside the certificate badge. */
  .player-row.is-next {
    background-image: linear-gradient(90deg, #ffd54a 0 4px, transparent 4px);
  }

  .next-badge {
    display: block;
    width: fit-content;
    margin: 2px 0 0 0.22rem;
    padding: 0.04rem 0.3rem;
    border-radius: 3px;
    background: #ffd54a;
    color: #241c00;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: max(0.56rem, var(--type-floor, 0px));
    font-weight: 900;
    letter-spacing: 0.6px;
    line-height: 1.2;
    text-transform: uppercase;
    white-space: nowrap;
  }

  .next-arrow {
    font-size: max(0.6rem, var(--type-floor, 0px));
    line-height: 1;
  }

  .player-row.is-bankrupt .player-name-text,
  .player-row.is-bankrupt .cash-value,
  .player-row.is-bankrupt .total-value {
    text-decoration: line-through;
    text-decoration-thickness: 1px;
  }

  .bankrupt-tag {
    display: inline-block;
    margin-left: 0.25rem;
    vertical-align: 1px;
    font-family: inherit;
    font-size: max(0.56rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 0.4px;
    text-transform: uppercase;
    color: #fff;
    background: #7f8c8d;
    border-radius: 4px;
    padding: 0.04rem 0.24rem;
  }

  /* Narrower desktops: give the name column the extra room it needs. */
  @media (max-width: 1400px) {
    .col-name {
      width: 30%;
    }

    .col-shorts {
      width: 26%;
    }
  }

  @keyframes card-flash {
    0%, 100% {
      box-shadow: none;
    }
    40% {
      box-shadow: inset 0 0 0 2px rgba(52, 152, 219, 0.7);
    }
  }

  .card-flash {
    animation: card-flash 1.2s ease-in-out 2;
  }
</style>
