<script lang="ts">
  import { tick } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import CompanyCard from './CompanyCard.svelte';
  import { gameState } from '../stores';
  import { settings } from '../stores/settings';
  import { companyRowHeight } from '../cardLayout';
  import { buildCompanyCards, companyFlags } from '../companyCards';
  import { hasBond } from '../rulesProfile';

  /**
   * The companies as a departure board: one row each, in operating order, with
   * the same figures under each other. What a row holds is in CompanyCard.
   */

  /** Height of the centre column, which the market shares. */
  let { columnHeight }: { columnHeight: number } = $props();

  let cards = $derived(buildCompanyCards($gameState));
  let variant = $derived($gameState?.gameVariant ?? '');

  let queued = $derived(cards.some((card) => card.queuePosition !== null));
  let debt = $derived(cards.some(({ company }) => (company.loans ?? 0) > 0 || hasBond($gameState, company)));
  let flagged = $derived(cards.some(({ company }) => companyFlags($gameState, company).length > 0));

  const phone = new MediaQuery('max-width: 900px');
  const big = new MediaQuery('(min-width: 1700px) and (min-height: 900px)');

  // full: every word; short: signs with a line that explains them; tight: also
  // a sign for "Secured" and shorter words beside the interest. Measured, because names and flags differ per game.
  const DENSITIES = ['full', 'short', 'tight'] as const;
  let step = $state(0);
  let density = $derived(phone.current ? 'full' : DENSITIES[step]);
  let shortFlags = $derived(density !== 'full');

  let legend = $derived.by(() => {
    if (!shortFlags || !flagged) return '';
    if (variant === '1862') return 'C chartered · U unchartered · R receivership · ● tokens · ½ no trains, half value';
    if (variant === '1860') return '½ no trains, half value';
    if (variant === '1849' && cards.some((c) => c.company.eToken)) return 'E E-token';
    return '';
  });

  let rowHeight = $derived(
    companyRowHeight(cards.length, {
      columnHeight,
      marketRows: $gameState?.marketLayout?.rows?.length ?? 0,
      big: big.current && $settings.fontSize === 'large',
      legend: legend ? 20 : 0,
    })
  );

  let table = $state<HTMLDivElement | null>(null);
  let width = $state(0);

  // Try the full words first and step down while a row has no room for them.
  // All steps run before the browser paints.
  let run = 0;
  async function fit() {
    const mine = ++run;
    for (let next = 0; next < DENSITIES.length; next++) {
      step = next;
      await tick();
      if (mine !== run || !table) return;
      if (table.scrollWidth <= table.clientWidth + 1) return;
    }
  }

  $effect(() => {
    void [cards, width, columnHeight, $settings.fontSize];
    fit();
  });

  // The words are measured again once the font is there.
  $effect(() => {
    document.fonts?.ready.then(fit);
  });

  // Absent columns leave no gap. Every word gets its width first, then the figures
  // take some air (`--air`) and the notes the rest. The tightest step has nothing
  // left to shorten, so there a long name or note is cut instead of a figure.
  const figure = 'minmax(max-content, var(--air))';
  let columns = $derived(
    [
      queued ? '[order] auto' : '',
      `[name] auto [state] auto ${density === 'tight' ? '[president] fit-content(20%) [notes] minmax(0, 1fr)' : '[president] max-content [notes] minmax(max-content, 1fr)'}`,
      `[cash] ${figure} [price] ${figure} [shares] ${figure} [revenue] ${figure}`,
      debt ? `[loans] ${figure} [interest] auto [end]` : '[loans end]',
    ].join(' ')
  );
</script>

{#if legend}
  <p class="sign-legend">{legend}</p>
{/if}
<div
  class="companies"
  class:no-debt={!debt}
  data-density={density}
  style="--row: {rowHeight}px; --columns: {columns};"
  bind:this={table}
  bind:clientWidth={width}
>
  <div class="column-names" aria-hidden="true">
    <span class="at-name">Company</span>
    <span class="at-president">President</span>
    <span class="at-cash">Treasury</span>
    <span class="at-price">Price</span>
    <span class="at-shares">Shares</span>
    <span class="at-revenue">Revenue</span>
    {#if debt}
      <span class="at-loans">Loans</span>
      <span class="at-interest">Interest</span>
    {/if}
  </div>
  {#each cards as card (card.name)}
    <CompanyCard {card} {shortFlags} tight={density === 'tight'} debtColumns={debt} />
  {/each}
</div>

<style>
  .companies {
    display: grid;
    grid-template-columns: var(--columns);
    column-gap: clamp(7px, 0.65vw, 14px);
    --air: 0px;
    --unit: 3.5em;
  }

  .companies[data-density='tight'] {
    column-gap: 5px;
    --unit: 2.3em;
  }

  @media (min-width: 1700px) {
    .companies {
      --air: 76px;
    }
  }

  .column-names {
    grid-column: 1 / -1;
    display: grid;
    grid-template-columns: subgrid;
    padding: 0 11px 2px 7px;
    font-size: var(--t-label);
    color: var(--muted);
    text-align: right;
    white-space: nowrap;
  }

  .at-name {
    grid-column: name / president;
    text-align: left;
  }

  .at-president {
    grid-column: president / cash;
    text-align: left;
  }

  .at-cash {
    grid-column: cash;
  }

  .at-price {
    grid-column: price;
  }

  .at-shares {
    grid-column: shares;
  }

  .at-revenue {
    grid-column: revenue;
  }

  .at-loans {
    grid-column: loans;
  }

  /* Above the amounts, not above "due" and "next OR" beside them. */
  .at-interest {
    grid-column: interest;
    padding-right: var(--unit);
  }

  .sign-legend {
    margin: 0;
    padding: 0 7px 1px;
    font-size: var(--t-label);
    line-height: 1.2;
    color: var(--muted);
  }

  @media (max-width: 900px) {
    .companies {
      grid-template-columns: minmax(0, 1fr);
    }

    .column-names {
      display: none;
    }
  }
</style>
