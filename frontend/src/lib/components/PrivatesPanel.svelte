<script lang="ts">
  import { companyStyle, playerInk, resolveCompanyColors } from '../companyColors';
  import { gameState } from '../stores';
  import type { PrivateCompany } from '../types';

  /** Who owns which private company: players first, then companies. */

  let owners = $derived.by(() => {
    const byOwner = new Map<string, PrivateCompany[]>();
    for (const item of $gameState?.privates ?? []) {
      if (!item.owner || item.closed) continue;
      byOwner.set(item.owner, [...(byOwner.get(item.owner) ?? []), item]);
    }
    const isPlayer = (name: string) => !!$gameState?.players?.[name];
    return [...byOwner].sort(([a], [b]) => Number(isPlayer(b)) - Number(isPlayer(a)) || a.localeCompare(b));
  });

  let currency = $derived($gameState?.currency ?? '$');

  const title = (item: PrivateCompany) =>
    `${item.fullName || item.name}: pays ${currency}${item.revenue.toLocaleString()} each operating round`;
</script>

{#if owners.length > 0}
  <section class="privates" aria-label="Private companies">
    <h3>Private companies</h3>
    <ul>
      {#each owners as [owner, items] (owner)}
        {@const player = $gameState?.players?.[owner]}
        <li>
          {#if player}
            <span class="dot" style="background-color: {player.color};"></span>
            <span class="owner" style="color: {playerInk(player.color)};">{owner}</span>
          {:else}
            <span
              class="ticker"
              style={companyStyle(resolveCompanyColors($gameState?.gameVariant ?? '', owner, $gameState?.companies?.[owner]))}
            >{owner}</span>
          {/if}
          {#each items as item (item.name)}
            <span class="private" title={title(item)}>{item.name}</span>
          {/each}
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  .privates {
    flex-shrink: 0;
    border-top: 1px solid #e6eaed;
    padding-top: 0.35rem;
  }

  h3 {
    margin: 0 0.1rem 0.2rem;
    font-size: max(0.68rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 1.2px;
    text-transform: uppercase;
    color: #55636a;
  }

  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 0.2rem 0.75rem;
    margin: 0;
    padding: 0 0.1rem;
    list-style: none;
  }

  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.2rem;
    min-width: 0;
    font-size: max(0.8rem, var(--type-floor, 0px));
  }

  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.2);
  }

  .owner {
    margin-right: 0.1rem;
    font-weight: 700;
  }

  .ticker,
  .private {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: max(0.72rem, var(--type-floor, 0px));
    font-weight: 700;
    line-height: 1.35;
    white-space: nowrap;
  }

  .ticker {
    padding: 0.03rem 0.32rem 0.03rem calc(0.32rem + var(--band, 0px));
    border-radius: 999px;
    border: 1px solid rgba(0, 0, 0, 0.18);
  }

  .private {
    padding: 0.03rem 0.3rem;
    border: 1px solid #c3ced5;
    border-radius: 3px;
    background: #fff;
    color: #2c3e50;
  }

  /* Laptops: the title shares the line with the owners. */
  @media (min-width: 901px) and (max-height: 840px) {
    .privates {
      display: flex;
      align-items: baseline;
      gap: 0.5rem;
    }

    h3 {
      flex-shrink: 0;
      letter-spacing: 0.4px;
    }
  }
</style>
