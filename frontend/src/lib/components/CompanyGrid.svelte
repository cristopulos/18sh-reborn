<script lang="ts">
  import { onMount } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import CompanyCard from './CompanyCard.svelte';
  import { gameState } from '../stores';
  import { settings } from '../stores/settings';
  import { solveCardLayout } from '../cardLayout';
  import { buildCompanyCards } from '../companyCards';

  /**
   * The corporations tile: measures itself, lets cardLayout.ts pick the card
   * size and lays the cards out. What a card looks like is in CompanyCard.
   */

  let cards = $derived(buildCompanyCards($gameState));
  let variant = $derived($gameState?.gameVariant ?? '');

  let gridWidth = $state(0);
  let tileHeight = $state(0);

  // Phones and other ≤900px widths: the companies tile grows with its content
  // (no height budget), so a height-driven ladder would feed back into itself
  // — cards sized by height would change the tile height which changes the
  // cards. Below 900px the layout is solved by width alone and rows take
  // their natural height.
  let phoneMode = $state(false);

  onMount(() => {
    const query = window.matchMedia('(max-width: 900px)');
    const update = () => {
      phoneMode = query.matches;
    };
    update();
    query.addEventListener('change', update);
    return () => query.removeEventListener('change', update);
  });

  const big = new MediaQuery('(min-width: 1700px) and (min-height: 900px)');

  let layout = $derived(solveCardLayout(cards.length, gridWidth, tileHeight, phoneMode, big.current && $settings.fontSize === 'large'));
  let density = $derived(layout.density);
  let showLegend = $derived(density === 'slim' || density === 'dense');
</script>

<div
  class="companies-root {tileHeight > 0 ? 'measured' : ''}"
  bind:clientWidth={gridWidth}
  bind:clientHeight={tileHeight}
>
  {#if showLegend}
    <div class="dense-legend" aria-hidden="true">
      {#if variant === '1862'}
        <span class="sign-legend">C chartered · U unchartered · R receivership · ● tokens · ½ no trains, half value</span>
      {:else if variant === '1860'}
        <span class="sign-legend">½ no trains, half value</span>
      {:else if variant === '1849' && cards.some((c) => c.company.eToken)}
        <span class="sign-legend">E E-token</span>
      {/if}
      price · shares · revenue
    </div>
  {/if}
  <div
    class="companies"
    data-density={density}
    style="--company-columns: {layout.columns}; --card-height: {layout.cardHeight}px;"
  >
    {#each cards as card}
      <CompanyCard {card} shortFlags={showLegend} />
    {/each}
  </div>
</div>

<style>
  /* Fills the tab panel; cards pack from the top and never need scrolling
     for a normal board (4 columns × 3 rows at 1920px). */
  .companies-root {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    flex: 1;
    min-height: 0;
    min-width: 0;
    /* Clipped until the tile has been measured (the first pass would paint
       every card in one tall column), then visible: the ACTIVE ring is drawn
       outside the card's border box so it hugs the edge, and must not be
       clipped at the tile boundary. */
    overflow: hidden;
  }

  .companies-root.measured {
    overflow: visible;
  }

  .dense-legend {
    flex-shrink: 0;
    font-size: max(0.56rem, var(--type-floor, 0px));
    font-weight: 700;
    letter-spacing: 0.6px;
    text-transform: uppercase;
    color: #65747c;
    text-align: right;
  }

  .companies {
    display: grid;
    grid-template-columns: repeat(var(--company-columns, 3), minmax(0, 1fr));
    /* The ladder has already sized the rows to the tile; fixing their height
       keeps the browser from stretching or squeezing them on its own. */
    grid-auto-rows: var(--card-height, 172px);
    align-content: safe center;
    gap: 6px;
    flex: 1;
    min-height: 0;
    overflow: hidden;
  }

  /* Same reason as .companies-root: the ACTIVE ring paints 3px past the card
     border box, into the grid gap and the tile padding. */
  .companies-root.measured .companies {
    overflow: visible;
  }

  /* Phones (≤900px): the tile grows with its content, so rows take their
     natural height — the ladder's fixed row heights are a desktop device.
     Cards keep their natural content height instead of stretching. */
  @media (max-width: 900px) {
    .companies {
      grid-auto-rows: auto;
      align-content: start;
    }
  }

  .sign-legend {
    float: left;
    letter-spacing: 0.2px;
    text-transform: none;
    color: #6d7b82;
  }

  /* Tighter gaps for the smaller tiers; the cards' own steps are in CompanyCard. */
  .companies[data-density='compact'] {
    gap: 0.45rem;
  }

  .companies[data-density='slim'] {
    gap: 5px;
  }

  .companies[data-density='dense'] {
    gap: 0.35rem;
  }
</style>
