<script lang="ts">
  import { gameState } from '../stores';
  import { playerInk } from '../companyColors';
  import type { FinalScoreRow } from '../playerSummary';

  /** The players zone once the game is over: best score first. */

  let { rows }: { rows: FinalScoreRow[] } = $props();

  let currency = $derived($gameState?.currency ?? '$');
</script>

<ol class="final-list">
  {#each rows as row, index (row.name)}
    <li class="final-row {index === 0 ? 'is-winner' : ''}">
      <span class="final-rank">{index === 0 ? '👑' : index + 1}</span>
      <span class="final-name" style="color: {playerInk(row.color)};">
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
    gap: 2px;
    flex-shrink: 0;
  }

  .final-row {
    display: grid;
    grid-template-columns: 1.6rem minmax(0, 1fr) auto;
    align-items: baseline;
    gap: 0.45rem;
    padding: 0.4rem 0.35rem;
    border-radius: 6px;
    background: #f7f9fa;
  }

  .final-row.is-winner {
    background: linear-gradient(90deg, rgba(230, 201, 106, 0.35), rgba(230, 201, 106, 0.12));
  }

  .final-rank {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: max(0.85rem, var(--type-floor, 0px));
    font-weight: 800;
    color: #8a6d12;
    text-align: center;
  }

  .final-name {
    display: flex;
    align-items: baseline;
    gap: 0.35rem;
    font-size: 1rem;
    font-weight: 800;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .final-row.is-winner .final-name {
    font-size: 1.08rem;
  }

  .player-dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    flex-shrink: 0;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.2);
  }

  .final-net {
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 1.15rem;
    font-weight: 800;
    color: #2c3e50;
    white-space: nowrap;
  }

  .bankrupt-tag {
    font-size: max(0.55rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 0.5px;
    text-transform: uppercase;
    color: #fff;
    background: #7f8c8d;
    border-radius: 4px;
    padding: 0.06rem 0.26rem;
  }
</style>
