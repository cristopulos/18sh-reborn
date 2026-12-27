<script lang="ts">
  import { companyStyle, resolveCompanyColors } from '../companyColors';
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
            <span class="owner">{owner}</span>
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
    border-top: 1px solid var(--line);
    padding-top: 4px;
  }

  h3 {
    margin: 0 0 2px;
    font-size: var(--t-h3);
    font-weight: 700;
  }

  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 3px 14px;
    margin: 0;
    padding: 1px;
    list-style: none;
  }

  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 3px 5px;
    min-width: 0;
    font-size: var(--t-body);
  }

  .dot {
    width: 6px;
    height: 1.1em;
  }

  .owner {
    font-weight: 600;
  }

  .ticker,
  .private {
    line-height: 1.3;
    white-space: nowrap;
  }

  .ticker {
    padding: 0 5px 0 calc(5px + var(--band, 0px));
    border-radius: 2px;
    box-shadow: 0 0 0 1px var(--edge);
    font-weight: 800;
  }

  .private {
    padding: 0 5px;
    border-radius: 2px;
    background: var(--stripe);
    font-weight: 600;
  }

  /* Laptops: the title shares the line with the owners. */
  @media (min-width: 901px) and (max-height: 840px) {
    .privates {
      display: flex;
      align-items: baseline;
      gap: 0.6rem;
    }

    h3 {
      flex-shrink: 0;
    }
  }
</style>
