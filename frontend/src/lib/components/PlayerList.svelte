<script lang="ts">
  import type { Player } from '../types';
  import { bankRemaining, gameState, playerShorts, playerShortLiability, highlightTarget } from '../stores';
  import { certRuleInfo } from '../rulesProfile';
  import { hexToRgbaBackground } from '../companyColors';

  interface ShortDisplay {
    company: string;
    count: number;
  }

  interface PlayerDisplay {
    name: string;
    player: Player;
    shareValue: number;
    total: number;
    shorts: ShortDisplay[];
    shortLiability: number;
    certCount: number;
    overCertLimit: boolean;
  }

  // Certificate limit (Phase E). Absent or 0 → the whole cert column is hidden, so old
  // payloads keep the exact five-column layout.
  let certLimit = $derived.by(() => {
    const limit = $gameState?.certLimit;
    return typeof limit === 'number' && limit > 0 ? limit : 0;
  });
  let showCerts = $derived(certLimit > 0);
  let colSpan = $derived(showCerts ? 6 : 5);

  // Cert rule wording (Phase F). The counting itself stays backend-side
  // (`certCounts` already reflects the variant); this only explains the column.
  let certRuleHint = $derived(certRuleInfo($gameState?.rulesProfile));

  let certTitle = $derived(
    certRuleHint?.title ?? 'Certificates held / certificate limit'
  );

  // Shorts come from either a separate `shorts` structure (new backend) or legacy
  // negative Share.count values inside `shares` — both handled here.
  let shortsByPlayer = $derived.by(() => {
    const map = new Map<string, ShortDisplay[]>();
    for (const short of $playerShorts) {
      const list = map.get(short.player) ?? [];
      list.push({ company: short.company, count: short.count });
      map.set(short.player, list);
    }
    return map;
  });

  let players = $derived.by(() => {
    const state = $gameState;
    if (!state) return [];

    const result: PlayerDisplay[] = [];

    // (owner|company) pairs already carried by the `shorts` structure, so the
    // matching legacy negative share counts are not netted in a second time.
    const legacyCovered = new Set(
      (state.shorts ?? [])
        .filter((s) => s.count > 0)
        .map((s) => `${s.owner}|${s.company}`)
    );

    for (const [name, player] of Object.entries(state.players)) {
      let shareValue = 0;

      for (const share of state.shares ?? []) {
        if (share.owner === name) {
          const company = state.companies?.[share.company];
          if (company) {
            // Legacy short positions arrive as negative counts and net in here.
            // Skip a legacy negative count that is also present in `shorts` —
            // its liability is subtracted below exactly once (same dedupe as
            // collectShortPositions in stores.ts), otherwise it counts twice.
            if (
              (share.count ?? 0) < 0 &&
              legacyCovered.has(`${share.owner}|${share.company}`)
            ) {
              continue;
            }
            shareValue += company.value * (share.count ?? 0);
          }
        }
      }

      // Shorts from the separate `shorts` structure are liabilities; legacy
      // negative counts above already netted out.
      const shortLiability = $playerShortLiability[name] ?? 0;
      shareValue -= shortLiability;

      const certCount = state.certCounts?.[name] ?? 0;

      result.push({
        name,
        player,
        shareValue,
        total: player.cash + shareValue,
        shorts: shortsByPlayer.get(name) ?? [],
        shortLiability,
        certCount,
        overCertLimit: certLimit > 0 && certCount > certLimit,
      });
    }

    return result.sort((a, b) => b.total - a.total);
  });

  let currency = $derived($gameState?.currency ?? '$');

  let highlightedPlayer = $derived(
    $highlightTarget?.kind === 'player' ? $highlightTarget.name : ''
  );

  function formatCurrency(value: number): string {
    return value === 0 ? '—' : `${currency}${value.toLocaleString()}`;
  }
</script>

<div class="player-list">
  <h2>Players</h2>
  
  {#if $bankRemaining > 0}
    <div class="bank-status">
      Bank: {currency}{$bankRemaining.toLocaleString()}
    </div>
  {/if}

  <div class="table-container">
    <table class="players-table">
      <thead>
        <tr>
          <th class="col-name">Player</th>
          <th class="col-cash">Cash</th>
          <th class="col-total">Total</th>
          <th class="col-shares">Shares</th>
          <th class="col-income">Income</th>
          {#if showCerts}
            <th class="col-certs" title={certTitle}>
              Certs{#if certRuleHint}<span class="cert-rule-badge">{certRuleHint.badge}</span>{/if}
            </th>
          {/if}
        </tr>
      </thead>
      <tbody>
        {#each players as { name, player, shareValue, total, shorts, shortLiability, certCount, overCertLimit }}
          {@const bgColor = hexToRgbaBackground(player.color || '#888888')}
          {@const textColor = player.color || '#666666'}
          {@const isHighlighted = highlightedPlayer === name}
          {@const isBankrupt = player.bankrupt === true}
          <tr
            class="player-row {isHighlighted ? 'card-flash' : ''} {isBankrupt ? 'is-bankrupt' : ''}"
            style="background-color: {bgColor};"
          >
            <td class="col-name player-name" style="color: {textColor};">
              <span class="player-name-text">{name}</span>
              {#if isBankrupt}
                <span class="bankrupt-tag">Bankrupt</span>
              {/if}
            </td>
            <td class="col-cash cash-value">{formatCurrency(player.cash)}</td>
            <td class="col-total total-value">{formatCurrency(total)}</td>
            <td class="col-shares shares-value">{formatCurrency(shareValue)}</td>
            <td class="col-income income-value">{player.income > 0 ? `+${currency}${player.income.toLocaleString()}` : '—'}</td>
            {#if showCerts}
              <td
                class="col-certs certs-value {overCertLimit ? 'is-over-limit' : ''}"
                title={overCertLimit ? 'Over the certificate limit' : 'Certificates held'}
              >
                <span class="cert-count">{certCount}</span><span class="cert-divider">/</span><span class="cert-limit">{certLimit}</span>
              </td>
            {/if}
          </tr>
          {#if shorts.length > 0}
            <tr class="short-row {isHighlighted ? 'card-flash' : ''}" style="background-color: {bgColor};">
              <td colspan={colSpan} class="short-cell">
                <span class="short-badge" style="color: {textColor}; border-color: {textColor};">short</span>
                {#each shorts as s, i}{#if i > 0}<span class="short-sep">·</span>{/if}<span class="short-pos">{s.company} ×{s.count}</span>{/each}
                <span class="short-liability">({currency}-{shortLiability.toLocaleString()})</span>
              </td>
            </tr>
          {/if}
        {/each}
      </tbody>
    </table>
  </div>
</div>

<style>
  .player-list {
    padding: 1.25rem;
    background: #f5f5f5;
    border-radius: 8px;
  }

  h2 {
    margin: 0 0 1rem 0;
    color: #333;
    font-size: 1.4rem;
  }

  .bank-status {
    font-size: 1.2rem;
    font-weight: bold;
    color: #666;
    margin-bottom: 1rem;
    padding: 0.5rem;
    background: white;
    border-radius: 4px;
    text-align: center;
  }

  .table-container {
    overflow-x: auto;
  }

  .players-table {
    width: 100%;
    border-collapse: collapse;
    background: white;
    border-radius: 8px;
    overflow: hidden;
    box-shadow: 0 2px 4px rgba(0, 0, 0, 0.1);
  }

  thead {
    background: #e0e0e0;
  }

  th {
    padding: 0.55rem;
    text-align: left;
    font-size: 0.9rem;
    font-weight: 600;
    color: #555;
    text-transform: uppercase;
    letter-spacing: 0.5px;
  }

  td {
    padding: 0.8rem 0.6rem;
    border-bottom: 1px solid #eee;
    font-family: 'SF Mono', Monaco, monospace;
    white-space: nowrap;
  }

  tr:last-child td {
    border-bottom: none;
  }

  /* Column alignment: money columns size to their content (no fixed min-widths) so the
     cert column fits beside them instead of pushing the table into horizontal scroll. */
  .col-name {
    width: 1%;
    min-width: 96px;
    white-space: nowrap;
  }

  .col-cash,
  .col-total,
  .col-shares,
  .col-income,
  .col-certs {
    text-align: right;
    white-space: nowrap;
  }

  .col-certs {
    min-width: 64px;
  }

  /* Phase F: variant cert-rule note in the column header */
  .cert-rule-badge {
    display: inline-block;
    margin-left: 0.3rem;
    padding: 0.05rem 0.3rem;
    border-radius: 3px;
    background: rgba(52, 152, 219, 0.14);
    color: #1d5c8a;
    font-size: 0.55rem;
    font-weight: 800;
    letter-spacing: 0.3px;
    text-transform: uppercase;
    white-space: nowrap;
    vertical-align: middle;
  }

  /* Player name styling */
  .player-name {
    font-family: inherit;
    font-size: 1.1rem;
    font-weight: 600;
    color: #333;
  }

  .player-name-text {
    vertical-align: middle;
  }

  /* Cash - large and prominent */
  .cash-value {
    font-size: 1.4rem;
    font-weight: 700;
    color: #333;
  }

  /* Total - large with accent color */
  .total-value {
    font-size: 1.3rem;
    font-weight: 700;
    color: #9b59b6;
  }

  /* Shares - medium size */
  .shares-value {
    font-size: 1.1rem;
    font-weight: 600;
    color: #666;
  }

  /* Income - medium size with accent */
  .income-value {
    font-size: 1.1rem;
    font-weight: 600;
    color: #2ecc71;
  }

  /* Certificates */
  .certs-value {
    font-size: 1.1rem;
    font-weight: 600;
    color: #555;
    white-space: nowrap;
  }

  .cert-divider {
    opacity: 0.4;
    margin: 0 0.1rem;
  }

  .cert-limit {
    opacity: 0.75;
  }

  .certs-value.is-over-limit {
    color: #e74c3c;
    font-weight: 800;
    background: rgba(231, 76, 60, 0.12);
  }

  /* Bankrupt player — muted and struck through */
  .player-row.is-bankrupt {
    opacity: 0.55;
  }

  .player-row.is-bankrupt .player-name-text,
  .player-row.is-bankrupt .cash-value,
  .player-row.is-bankrupt .total-value,
  .player-row.is-bankrupt .shares-value,
  .player-row.is-bankrupt .income-value,
  .player-row.is-bankrupt .certs-value {
    text-decoration: line-through;
    text-decoration-thickness: 1px;
  }

  .bankrupt-tag {
    display: inline-block;
    margin-left: 0.4rem;
    vertical-align: middle;
    font-size: 0.62rem;
    font-weight: 800;
    letter-spacing: 0.6px;
    text-transform: uppercase;
    color: #fff;
    background: #7f8c8d;
    border-radius: 4px;
    padding: 0.1rem 0.35rem;
    text-decoration: none;
  }

  /* Short exposure sub-row */
  .short-row td {
    border-bottom: 1px solid #eee;
    padding: 0.4rem 0.55rem 0.75rem;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.85rem;
  }

  .short-row + tr.player-row td {
    border-top: none;
  }

  .short-cell {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
    color: #555;
  }

  .short-badge {
    font-size: 0.7rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    border: 1px solid;
    border-radius: 4px;
    padding: 0.05rem 0.4rem;
    opacity: 0.85;
  }

  .short-sep {
    opacity: 0.4;
  }

  .short-liability {
    color: #e74c3c;
    margin-left: 0.25rem;
  }

  /* Flash highlight (triggered by clicking a matching log entry) */
  @keyframes card-flash {
    0%, 100% {
      box-shadow: none;
    }
    40% {
      box-shadow: 0 0 0 4px rgba(52, 152, 219, 0.65);
    }
  }

  .card-flash {
    animation: card-flash 1.2s ease-in-out 2;
  }

  /* Narrow desktop band (901–1200px): the players panel keeps a 42% column, so tighten
     the table instead of letting the cert column scroll out of view. */
  @media (max-width: 1200px) {
    td {
      padding: 0.45rem 0.4rem;
    }

    th {
      padding: 0.45rem 0.4rem;
      font-size: 0.72rem;
    }

    .col-name {
      min-width: 64px;
    }

    .player-name {
      font-size: 0.95rem;
    }

    .cash-value {
      font-size: 1.1rem;
    }

    .total-value {
      font-size: 1.05rem;
    }

    .shares-value,
    .income-value {
      font-size: 0.9rem;
    }

    .certs-value {
      font-size: 0.85rem;
    }

    .col-certs {
      min-width: 46px;
    }

    /* The rules band already spells out the cert rule on narrow layouts. */
    .cert-rule-badge {
      display: none;
    }
  }

  @media (max-width: 600px) {
    .player-list {
      padding: 0.75rem;
    }

    td {
      padding: 0.4rem 0.25rem;
    }

    th {
      padding: 0.4rem 0.25rem;
      letter-spacing: 0.2px;
    }

    .col-name {
      min-width: 60px;
      padding-left: 0.4rem;
      white-space: normal;
    }

    /* Let the bankrupt tag wrap under the name instead of widening the column. */
    .bankrupt-tag {
      margin-left: 0.25rem;
      padding: 0.08rem 0.25rem;
      font-size: 0.55rem;
      letter-spacing: 0.3px;
    }

    .player-name {
      font-size: 0.9rem;
    }

    .cash-value {
      font-size: 1rem;
    }

    .total-value {
      font-size: 0.95rem;
    }

    .shares-value,
    .income-value {
      font-size: 0.8rem;
    }

    .certs-value {
      font-size: 0.75rem;
    }
  }
</style>
