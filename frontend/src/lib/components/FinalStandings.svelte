<script lang="ts">
  import { gameState } from '../stores';
  import type { FinalScoreRow } from '../playerSummary';

  /** The players zone once the game is over: best score first. */

  let { rows }: { rows: FinalScoreRow[] } = $props();

  let currency = $derived($gameState?.currency ?? '$');
</script>

<ol class="final-list">
  {#each rows as row, index (row.name)}
    <li class="final-row {index === 0 ? 'is-winner' : ''}">
      <span class="final-rank">{index === 0 ? '👑' : index + 1}</span>
      <span class="final-name">
        <span class="player-dot" style="background-color: {row.color};"></span>
        {row.name}
        {#if row.bankrupt}<span class="bankrupt-tag">bankrupt</span>{/if}
      </span>
      <span class="final-net">{currency}{row.netWorth.toLocaleString()}</span>
    </li>
  {/each}
</ol>

<style>
  .final-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    flex-shrink: 0;
  }

  .final-row {
    display: grid;
    grid-template-columns: 1.8rem minmax(0, 1fr) auto;
    align-items: center;
    gap: 8px;
    padding: 4px 8px 4px 4px;
    border-bottom: 1px solid var(--line);
  }

  .final-row:nth-child(even) {
    background: var(--stripe);
  }

  .final-row.is-winner {
    border-radius: 3px;
    background: var(--lamp);
    color: var(--lamp-ink);
  }

  .final-rank {
    font-size: var(--t-name);
    font-weight: 600;
    text-align: center;
  }

  .final-name {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: calc(var(--t-name) + 2px);
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .player-dot {
    width: 6px;
    height: 1.4em;
    flex-shrink: 0;
  }

  .final-net {
    font-size: calc(var(--t-name) * 1.35);
    font-weight: 700;
    line-height: 1.2;
    white-space: nowrap;
  }

  .final-row.is-winner .final-name,
  .final-row.is-winner .final-net {
    font-weight: 800;
  }

  .bankrupt-tag {
    padding: 0 5px;
    border-radius: 3px;
    background: var(--edge);
    color: var(--page);
    font-size: var(--t-label);
    font-weight: 700;
  }
</style>
