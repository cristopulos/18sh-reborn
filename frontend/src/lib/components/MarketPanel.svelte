<script lang="ts">
  import { tick } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { gameState } from '../stores';
  import { companyDotStyle, companyStyle } from '../companyColors';
  import type { MarketCell } from '../types';
  import {
    awaitsPar,
    companiesByCell,
    companiesOffMarket,
    marketRows,
    marketZone,
    zonesOnBoard,
    type PlacedCompany,
  } from '../marketPlacement';
  import {
    SCROLL_CELL,
    gridPriceSize,
    marketDensity,
    planChips,
    planGridChips,
    priceFontSize,
    solveTrack,
    tickerFontSize,
    type ChipPlan,
  } from '../marketSizing';
  import {
    formatMarketPrice,
    marketCurrency,
    zoneLabel,
    zoneNotes,
    zoneTitle,
    type ZoneKind,
  } from '../rulesProfile';

  /**
   * Generic stock-market renderer.
   *
   * The backend broadcasts the resolved layout (`marketLayout.rows`): one row
   * for linear markets (18USA, 1846), several for grid markets (1830, 1889).
   * marketPlacement.ts puts the companies on their cells, and marketSizing.ts
   * fits the board into the measured track area (`clientWidth` ×
   * `clientHeight`). Only a grid market on a phone scrolls, sideways.
   */

  let rows = $derived(marketRows($gameState));

  let columnCount = $derived(rows.reduce((max, row) => Math.max(max, row.length), 0));

  // Pad every row to the widest one so grid cells line up (sparse layouts are allowed).
  let gridRows = $derived.by((): (MarketCell | null)[][] => {
    const cols = columnCount;
    return rows.map((row) => {
      const padded: (MarketCell | null)[] = [];
      for (let col = 0; col < cols; col++) padded.push(row[col] ?? null);
      return padded;
    });
  });

  let isSingleRow = $derived(rows.length === 1);
  let currency = $derived($gameState?.currency ?? '$');

  // Per-variant currency from the rules profile: in front of the value
  // (¥100). Absent → the cells keep printing plain numbers.
  let priceSymbol = $derived(marketCurrency($gameState?.rulesProfile));

  // 1849, 1860 and 1862: every zone carries a mark, and some open later in the game.
  let notes = $derived(zoneNotes($gameState));
  let marked = $derived(Object.keys(notes).length > 0);

  // --- track solving -------------------------------------------------------
  let trackWidth = $state(0);
  let trackHeight = $state(0);

  const phone = new MediaQuery('max-width: 900px');
  const big = new MediaQuery('(min-width: 1700px) and (min-height: 900px)');
  let scrolls = $derived(
    !isSingleRow && phone.current && trackWidth > 0 && trackWidth < columnCount * SCROLL_CELL
  );

  let track = $derived(
    scrolls
      ? { cols: columnCount, rows: rows.length, cellW: SCROLL_CELL, cellH: SCROLL_CELL }
      : solveTrack(rows.length, columnCount, trackWidth, trackHeight)
  );
  let density = $derived(marketDensity(track, marked));
  let priceSize = $derived.by(() => {
    if (isSingleRow) return priceFontSize(track, marked);
    const digits = Math.max(...rows.flat().map((cell) => String(cell.value).length), 1);
    // The symbol is only printed on cells with room for it.
    const symbol = density === 'micro' ? 0 : (priceSymbol?.length ?? 0);
    const size = gridPriceSize(track, digits + symbol);
    return size >= 12 ? size : gridPriceSize(track, digits);
  });
  let tickerSize = $derived(tickerFontSize(priceSize, track));

  // Rounding up would push the first and last line over the edge.
  let cellHeight = $derived(marked ? Math.floor(track.cellH) : Math.round(track.cellH));

  // The currency goes when the longest price would not fit with it.
  let showSymbol = $derived.by(() => {
    if ((!marked && isSingleRow) || track.cellW === 0) return true;
    const longest = Math.max(
      ...rows.flat().map((cell) => formatMarketPrice(cell.value, priceSymbol).length)
    );
    return longest * priceSize * 0.6 <= track.cellW - (isSingleRow ? 6 : 5);
  });

  function chipPlan(placed: PlacedCompany[], cell: MarketCell | null): ChipPlan {
    return (isSingleRow ? planChips : planGridChips)(placed, {
      cellW: track.cellW,
      cellH: cellHeight,
      density,
      priceSize,
      tickerSize,
      hasEndTag: zoneOf(cell) === 'endgame' && !marked,
    });
  }

  function overflowTooltip(hidden: PlacedCompany[]): string {
    return `${hidden.length} more on this cell: ${hidden.map((company) => company.name).join(', ')}`;
  }

  // --- cell helpers --------------------------------------------------------
  function zoneOf(cell: MarketCell | null | undefined): ZoneKind {
    return marketZone($gameState, cell);
  }

  function zoneClass(cell: MarketCell | null | undefined): string {
    const zone = zoneOf(cell);
    return zone ? `zone-${zone}` : 'zone-none';
  }

  function isClosed(cell: MarketCell | null | undefined): boolean {
    const zone = zoneOf(cell);
    return !!zone && notes[zone]?.closed === true;
  }

  function cellValue(cell: MarketCell | null | undefined): string {
    if (typeof cell?.value !== 'number' || !Number.isFinite(cell.value)) return '—';
    // Micro cells cannot fit the currency symbol; the panel header already
    // states which currency the board is printed in.
    if (density === 'micro' && priceSymbol) return cell.value.toLocaleString();
    if (!showSymbol) return String(cell.value);
    return formatMarketPrice(cell.value, priceSymbol);
  }

  /** Price formatting for tooltips: the profile's currency, else the state's. */
  function price(value: number): string {
    return priceSymbol ? formatMarketPrice(value, priceSymbol) : `${currency}${value.toLocaleString()}`;
  }

  let companiesOnMarket = $derived(companiesByCell($gameState, rows));
  let offMarket = $derived(companiesOffMarket($gameState, rows));
  let awaitingPar = $derived(awaitsPar($gameState, rows));
  let zonesPresent = $derived(zonesOnBoard($gameState, rows));

  /** Cells where names are left out or too small to read: the line above the board names them all. */
  let crowded = $derived(
    isSingleRow
      ? []
      : [...companiesOnMarket].flatMap(([key, placed]) => {
          const [row, col] = key.split(':').map(Number);
          const cell = rows[row][col];
          const plan = chipPlan(placed, cell);
          return plan.hidden.length || (placed.length > 1 && (plan.fontSize ?? 12) < (big.current ? 14 : 10.5)) ? [{ key, value: cell.value, placed }] : [];
        })
  );

  let scrollEl = $state<HTMLDivElement | null>(null);
  let scrolledFor = '';

  // Starts where the companies are, or at the par prices before the first one.
  $effect(() => {
    const game = $gameState?.gameName ?? '';
    if (!scrolls || !scrollEl || scrolledFor === game) return;
    scrolledFor = game;
    const el = scrollEl;
    tick().then(() => {
      const cell = el.querySelector<HTMLElement>('.market-cell:has(.company-chip)') ??
        el.querySelector<HTMLElement>('.market-cell[data-zone="par"]');
      if (cell) el.scrollLeft = cell.offsetLeft - (el.clientWidth - cell.offsetWidth) / 2;
    });
  });

  let marketKind = $derived(
    rows.length === 0
      ? ''
      : isSingleRow
        ? `Linear · ${columnCount} cells`
        : `Grid · ${rows.length} × ${columnCount}`
  );

  function chipTooltip(company: PlacedCompany): string {
    const parts = [`${company.name} — ${price(company.value)}`];
    if (company.par > 0) parts.push(`par ${price(company.par)}`);
    if (company.red) parts.push('red zone');
    if (company.liquidated) parts.push('liquidated');
    return parts.join(' · ');
  }

  function cellLabel(cell: MarketCell | null, row: number, col: number): string {
    const where = isSingleRow ? `column ${col + 1}` : `row ${row + 1}, column ${col + 1}`;
    const zone = zoneOf(cell);
    const companies = companiesOnMarket.get(`${row}:${col}`) ?? [];
    const parts = [`${where}: ${cellValue(cell)}`];
    if (zone) parts.push(notes[zone]?.title ?? zoneTitle(zone));
    if (zone && notes[zone]?.closed) parts.push('not open yet');
    if (companies.length) parts.push(companies.map((c) => c.name).join(', '));
    return parts.join(' — ');
  }
</script>

{#snippet zoneMarks(cell: MarketCell | null, occupied: boolean)}
  {@const zone = zoneOf(cell)}
  {@const note = zone ? notes[zone] : undefined}
  {#if note}
    <span class="zone-mark" class:is-hidden={occupied} aria-hidden="true">{note.mark}</span>
  {:else if zone === 'safe'}
    <span class="zone-badge" title={zoneTitle('safe')} aria-hidden="true">◆</span>
  {:else if zone === 'endgame'}
    <span class="zone-tag-endgame" title={zoneTitle('endgame')}>END</span>
  {:else if zone === 'ignore-one-sale'}
    <span class="zone-marker-ignore" title={zoneTitle('ignore-one-sale')} aria-hidden="true">–</span>
  {/if}
{/snippet}

{#snippet marketCell(cell: MarketCell | null, row: number, col: number)}
  {@const placed = companiesOnMarket.get(`${row}:${col}`) ?? []}
  {@const plan = chipPlan(placed, cell)}
  {@const isParTarget = awaitingPar && zoneOf(cell) === 'par'}
  <div
    class="market-cell {zoneClass(cell)}"
    class:is-blank={!cell}
    class:is-closed={isClosed(cell)}
    class:is-par-target={isParTarget}
    data-row={row}
    data-col={col}
    data-zone={zoneOf(cell) || 'none'}
    data-value={cell?.value ?? ''}
    data-par-target={isSingleRow ? (isParTarget ? 'true' : 'false') : undefined}
    aria-label={cellLabel(cell, row, col)}
  >
    {@render zoneMarks(cell, placed.length > 0)}
    {#if cell}
      <span class="cell-value" style={plan.priceSize ? `font-size: ${plan.priceSize}px;` : undefined}>{cellValue(cell)}</span>
    {/if}
    {#if placed.length > 0}
      <div
        class="cell-companies"
        data-mode={plan.mode}
        style="--chip-columns: {plan.columns};{plan.fontSize ? ` --ticker-size: ${plan.fontSize}px;` : ''}"
      >
        {#each plan.visible as company (company.name)}
          <span
            class="company-chip"
            class:is-red={company.red}
            class:is-liquidated={company.liquidated}
            class:is-done={company.done}
            style={companyStyle(company.colors, 4)}
            title={chipTooltip(company)}
          >
            <span class="chip-dot" style="background-color: {company.colors.background};"></span>
            <span class="chip-ticker">{company.name}</span>
            {#if company.done}
              <span class="chip-done" title="Finished this operating round">✓</span>
            {/if}
          </span>
        {/each}
        {#if plan.hidden.length > 0}
          <span
            class="company-chip overflow-chip"
            title={overflowTooltip(plan.hidden)}
            aria-hidden="true"
          >
            +{plan.hidden.length}
          </span>
        {/if}
      </div>
    {/if}
  </div>
{/snippet}

{#snippet legend()}
  {#if zonesPresent.length > 0}
    <div class="market-legend">
      {#each zonesPresent as zone}
        {@const note = zone ? notes[zone] : undefined}
        <span
          class="legend-item legend-{zone}"
          class:is-closed={note?.closed}
          data-zone={zone}
          title={note?.title ?? zoneTitle(zone)}
        >
          <span class="legend-swatch {note ? `zone-${zone}` : ''}" aria-hidden="true">{note?.mark ?? ''}</span>
          <span class="legend-label">{note?.label ?? zoneLabel(zone)}</span>
        </span>
      {/each}
      {#if awaitingPar}
        <span class="legend-item legend-par-target">
          <span class="legend-outline" aria-hidden="true"></span>
          <span class="legend-label">Par available</span>
        </span>
      {/if}
    </div>
  {/if}
{/snippet}

<div
  class="market-panel"
  class:is-marked={marked}
  class:is-grid={!isSingleRow}
  class:is-scrolling={scrolls}
  class:is-short={marked && track.cellH < 34}
  class:is-narrow={track.cellW < 24}
  class:has-yellow-par={!!notes['par-green']}
  data-density={density}
  style="--price-size: {priceSize}px; --ticker-size: {tickerSize}px; --cell-height: {cellHeight}px;"
>
  <div class="market-header">
    {#if marked}
      {@render legend()}
    {:else}
      <span class="market-kind">{marketKind}</span>
      {#if !isSingleRow}{@render legend()}{/if}
    {/if}
    {#if crowded.length > 0}
      <div class="crowded">
        {#each crowded as { key, value, placed } (key)}
          <span class="crowded-cell">
            <span>{price(value)}</span>
            {#each placed as company (company.name)}
              <span class="company-chip" style={companyStyle(company.colors, 4)}>{company.name}</span>
            {/each}
          </span>
        {/each}
      </div>
    {/if}
    <div class="market-meta">
      {#if priceSymbol && priceSymbol !== '$'}
        <span class="market-currency" title="Prices are printed with the variant currency">
          Prices in {priceSymbol}
        </span>
      {/if}
    </div>
  </div>

  {#if !marked && isSingleRow}{@render legend()}{/if}
  {#if scrolls}<p class="swipe-hint">Swipe sideways to see every price.</p>{/if}

  <div
    class="market-scroll"
    data-rows={rows.length}
    data-columns={columnCount}
    bind:this={scrollEl}
    bind:clientWidth={trackWidth}
    bind:clientHeight={trackHeight}
  >
    {#if isSingleRow}
      <div
        class="market-strip"
        style="--strip-columns: {track.cols};"
      >
        {#each gridRows[0] ?? [] as cell, col}
          {@render marketCell(cell, 0, col)}
        {/each}
      </div>
    {:else}
      <div class="market-grid" style="--market-columns: {columnCount};">
        {#each gridRows as row, rowIndex}
          {#each row as cell, colIndex}
            {@render marketCell(cell, rowIndex, colIndex)}
          {/each}
        {/each}
      </div>
    {/if}
  </div>

  {#if offMarket.length > 0}
    <div class="off-market">
      <span class="off-market-label">Not on market</span>
      {#each offMarket as company (company.name)}
        <span class="off-chip" title={chipTooltip(company)}>
          <span class="off-swatch" style={companyDotStyle(company.colors)}></span>
          <span class="chip-ticker">{company.name}</span>
        </span>
      {/each}
    </div>
  {/if}
</div>

<style>
  /* The dashboard renders the surrounding card, so the market only owns its
     content layout and paints on that surface. */
  .market-panel {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    min-width: 0;
    min-height: 0;
    height: 100%;
  }

  .market-header {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem;
    flex-wrap: wrap;
    flex-shrink: 0;
  }

  .market-kind {
    font-size: max(0.72rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 1.2px;
    text-transform: uppercase;
    color: #55636a;
    white-space: nowrap;
  }

  .market-meta {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .market-currency {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: max(0.66rem, var(--type-floor, 0px));
    font-weight: 600;
    color: #5a6a5c;
    background: rgba(90, 106, 92, 0.09);
    padding: 0.1rem 0.4rem;
    border-radius: 4px;
    white-space: nowrap;
  }

  /* Legend */
  .market-legend {
    display: flex;
    flex-wrap: wrap;
    gap: 0.15rem 0.6rem;
    align-items: center;
    flex-shrink: 0;
  }

  .legend-item {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    font-size: max(0.62rem, var(--type-floor, 0px));
    font-weight: 600;
    color: #5f6b70;
  }

  .legend-swatch {
    width: 9px;
    height: 9px;
    border-radius: 3px;
    border: 1px solid rgba(0, 0, 0, 0.14);
    flex-shrink: 0;
  }

  .legend-par .legend-swatch {
    background: linear-gradient(180deg, #eef7ff, #dfeefa);
    border-color: #a9cfea;
    box-shadow: inset 0 2px 0 #3498db;
  }

  .legend-safe .legend-swatch {
    background: linear-gradient(180deg, #fffaf0, #fdf1d7);
    border-color: #e3cb8f;
  }

  .legend-close .legend-swatch {
    background: linear-gradient(180deg, #fff1ee, #f9d9d1);
    border-color: #e5ac9c;
  }

  .legend-liquidation .legend-swatch {
    background: linear-gradient(180deg, #454545, #242424);
    border-color: #111;
  }

  .legend-acquisition .legend-swatch {
    background: linear-gradient(180deg, #f3eefb, #e5d8f5);
    border-color: #c3aee0;
  }

  .legend-endgame .legend-swatch {
    background: linear-gradient(180deg, #ffe7ad, #f5c85c);
    border-color: #d9a520;
    box-shadow: inset 0 2px 0 #c98f14;
  }

  .legend-ignore-one-sale .legend-swatch {
    background: linear-gradient(180deg, #f2f5f6, #e7edef);
    border-color: #ccd7db;
    position: relative;
  }

  .legend-ignore-one-sale .legend-swatch::after {
    content: '–';
    position: absolute;
    inset: -3px 0 0 1px;
    font-size: 9px;
    font-weight: 700;
    color: #65747c;
    line-height: 1;
  }

  .legend-outline {
    width: 9px;
    height: 9px;
    border-radius: 3px;
    border: 1px dashed #2980b9;
    flex-shrink: 0;
  }

  /* The measured, solved track area — never scrolls. */
  .market-scroll {
    flex: 1;
    min-height: 0;
    overflow: hidden;
    display: flex;
  }

  .is-scrolling .market-scroll {
    position: relative;
    flex: none;
    overflow-x: auto;
    -webkit-overflow-scrolling: touch;
  }

  .is-scrolling .market-grid {
    flex: none;
    grid-template-columns: repeat(var(--market-columns, 1), 46px);
  }

  .swipe-hint {
    margin: 0;
    font-size: max(0.85rem, var(--type-floor, 0px));
    color: #55636a;
  }

  .crowded {
    display: flex;
    flex-wrap: wrap;
    gap: 0.15rem 0.7rem;
    margin-left: auto;
  }

  .crowded-cell {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    font-size: max(0.78rem, var(--type-floor, 0px));
    font-weight: 700;
    color: #2c3e50;
  }

  .crowded .company-chip {
    --ticker-size: max(0.75rem, var(--type-floor, 0px));
  }

  .market-strip {
    flex: 1;
    display: grid;
    grid-template-columns: repeat(var(--strip-columns, 12), minmax(0, 1fr));
    grid-auto-rows: var(--cell-height, 88px);
    align-content: center;
    gap: 3px;
    min-height: 0;
  }

  /* Grid markets (1830/1889) keep their printed row/column shape. */
  .market-grid {
    flex: 1;
    display: grid;
    grid-template-columns: repeat(var(--market-columns, 1), minmax(0, 1fr));
    grid-auto-rows: var(--cell-height, 60px);
    align-content: center;
    gap: 3px;
    min-height: 0;
  }

  .market-cell {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 2px;
    min-width: 0;
    min-height: 0;
    padding: 0.1rem 0.15rem;
    border: 1px solid #e3e8ec;
    border-radius: 6px;
    background: #f8fafb;
    color: #2c3e50;
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    overflow: hidden;
  }

  .cell-value {
    flex-shrink: 0;
    position: relative;
    z-index: 1;
    font-size: var(--price-size, 15px);
    font-weight: 700;
    line-height: 1;
    letter-spacing: -0.3px;
    white-space: nowrap;
  }

  .zone-par {
    background: linear-gradient(180deg, #eef7ff 0%, #dfeefa 100%);
    border-color: #a9cfea;
    box-shadow: inset 0 2px 0 #3498db;
  }

  .zone-safe {
    background: linear-gradient(180deg, #fffaf0 0%, #fdf1d7 100%);
    border-color: #e3cb8f;
  }

  .zone-close {
    background: linear-gradient(180deg, #fff1ee 0%, #f9d9d1 100%);
    border-color: #e5ac9c;
    color: #8c3b2a;
  }

  .zone-liquidation {
    background: linear-gradient(180deg, #454545 0%, #242424 100%);
    border-color: #111;
    color: #f2f2f2;
  }

  .zone-acquisition {
    background: linear-gradient(180deg, #f3eefb 0%, #e5d8f5 100%);
    border-color: #c3aee0;
    color: #4a3a63;
  }

  .zone-endgame {
    background: linear-gradient(180deg, #ffe7ad 0%, #f5c85c 100%);
    border-color: #d9a520;
    color: #59430a;
    box-shadow: inset 0 3px 0 #c98f14, 0 1px 4px rgba(170, 130, 20, 0.22);
  }

  .zone-endgame .cell-value {
    font-weight: 800;
  }

  .zone-ignore-one-sale {
    background: linear-gradient(180deg, #f2f5f6 0%, #e7edef 100%);
    border-color: #ccd7db;
    color: #5f6b70;
  }

  .zone-ignore-one-sale .cell-value {
    opacity: 0.85;
  }

  .zone-badge {
    position: absolute;
    top: 1px;
    right: 2px;
    font-size: max(0.42rem, var(--type-floor, 0px));
    line-height: 1;
    color: #b8860b;
  }

  .zone-tag-endgame {
    font-size: max(0.4rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 0.6px;
    line-height: 1;
    color: #7a5207;
  }

  .zone-marker-ignore {
    position: absolute;
    left: 2px;
    bottom: 1px;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: max(0.55rem, var(--type-floor, 0px));
    font-weight: 700;
    line-height: 1;
    color: #5f6b70;
  }

  .market-cell.is-par-target {
    border-style: dashed;
    border-color: #7fb3d5;
  }

  /* Ragged pivot rows are padded with null cells: keep them as quiet empty
     squares so the board shape reads at a glance. */
  .market-cell.is-blank {
    background: #f8fafb;
    border-color: #edf1f3;
    box-shadow: none;
  }

  .cell-companies {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 1px;
    width: 100%;
    min-width: 0;
    min-height: 0;
    /* Last guard only: the per-cell plan should make this a no-op. */
    overflow: hidden;
  }

  /* Occupancy ladder: as a cell fills up, the chips step down one type size so
     the whole pile (price label included) still fits inside the border. */
  .cell-companies[data-mode='compact'] .company-chip,
  .cell-companies[data-mode='dense'] .company-chip {
    font-size: calc(var(--ticker-size, 9px) * 0.86);
    line-height: 1.1;
    padding-block: 0;
    letter-spacing: 0;
  }

  /* Piles wrap into a mini-grid instead of a tall column: two columns for
     tickers, three for colour dots on micro cells. */
  .cell-companies[data-mode='dense'],
  .cell-companies[data-mode='pairs'],
  .cell-companies[data-mode='dots'] {
    display: grid;
    grid-template-columns: repeat(var(--chip-columns, 2), minmax(0, 1fr));
    align-content: center;
    gap: 1px;
  }

  /* Count chip shown only when even the mini-grid cannot hold the pile; its
     tooltip lists the hidden names and the cards/portfolio still show them. */
  .overflow-chip {
    background: #4a5560;
    color: #fff;
    font-weight: 800;
    letter-spacing: 0;
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.3);
  }

  .company-chip {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.15rem;
    max-width: 100%;
    padding: 0.02rem 0.16rem 0.02rem calc(0.16rem + var(--band, 0px));
    border-radius: 3px;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: var(--ticker-size, 9px);
    font-weight: 700;
    line-height: 1.2;
    letter-spacing: 0.2px;
    white-space: nowrap;
    overflow: hidden;
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.28);
    cursor: help;
  }

  .chip-ticker {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* The colour dot is always drawn; it is the only company mark left in
     micro-density cells (see .market-panel[data-density='micro']). */
  .chip-dot {
    display: none;
    width: 5px;
    height: 5px;
    border-radius: 50%;
    flex-shrink: 0;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.35);
  }

  .company-chip.is-red {
    outline: 1.5px solid #c0392b;
    outline-offset: -1.5px;
  }

  .company-chip.is-liquidated {
    opacity: 0.5;
    text-decoration: line-through;
  }

  /* Done this OR: the chip dims and carries a small check — the turn signal
     lives on the stock track, not by repainting the company tile. */
  .company-chip.is-done {
    opacity: 0.55;
  }

  .chip-done {
    flex-shrink: 0;
    font-size: 0.78em;
    font-weight: 900;
    line-height: 1;
    opacity: 0.9;
  }

  /* In the tiniest chip modes there is no room for the check — the dimming
     alone carries the signal. */
  .cell-companies[data-mode='dense'] .chip-done,
  .cell-companies[data-mode='dots'] .chip-done {
    display: none;
  }

  /* Footer: companies not yet on the table */
  .off-market {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.3rem;
    flex-shrink: 0;
  }

  .off-market-label {
    font-size: max(0.58rem, var(--type-floor, 0px));
    font-weight: 800;
    letter-spacing: 0.8px;
    text-transform: uppercase;
    color: #65747c;
  }

  .off-chip {
    display: inline-flex;
    align-items: center;
    gap: 0.22rem;
    padding: 0.04rem 0.3rem 0.04rem 0.2rem;
    border: 1px solid #cfd8dc;
    border-radius: 999px;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: max(0.6rem, var(--type-floor, 0px));
    font-weight: 700;
    color: #4a4a4a;
    background: #fff;
    cursor: help;
  }

  .off-swatch {
    width: 6px;
    height: 6px;
    border-radius: 2px;
    flex-shrink: 0;
  }

  /* ── 1849 and 1862: a mark and a color per zone ──────────────────────── */
  .zone-mark {
    position: absolute;
    top: 2px;
    left: 3px;
    font-size: clamp(7px, calc(var(--price-size, 15px) * 0.6), 10px);
    font-weight: 800;
    line-height: 1;
    letter-spacing: -0.4px;
    opacity: 0.85;
  }

  /* Short cells have no room above the price: the mark goes beside it, or
     makes way for the companies. */
  .is-short .zone-mark {
    position: static;
    align-self: center;
  }

  .is-short .market-cell:not(:has(.cell-companies)) {
    flex-direction: row;
  }

  .is-short .zone-mark.is-hidden {
    display: none;
  }

  .is-marked .market-header {
    align-items: flex-start;
    flex-wrap: nowrap;
  }

  .is-marked .market-legend {
    flex: 1 1 auto;
    min-width: 0;
  }

  .is-marked.is-narrow[data-density='dense'] .company-chip {
    padding-inline: var(--band, 0px) 0;
  }

  /* No room for the check beside the name; the dimming stays. */
  .is-marked.is-narrow .chip-done {
    display: none;
  }

  .is-marked .legend-item {
    gap: 0.3rem;
    font-size: max(0.72rem, var(--type-floor, 0px));
    color: #44525a;
  }

  .is-marked .legend-swatch {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: auto;
    min-width: 15px;
    height: 14px;
    padding: 0 2px;
    border: 1px solid;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 8.5px;
    font-weight: 800;
    line-height: 1;
  }

  .is-marked .zone-par-green {
    background: #cdebc4;
    border-color: #4f9a45;
    color: #1f4d1a;
  }

  .is-marked .zone-par-brown {
    background: #e3c3a0;
    border-color: #935a26;
    color: #4d2b0c;
  }

  .is-marked .zone-blue {
    background: #c3dcf5;
    border-color: #3f86c8;
    color: #133f69;
  }

  .is-marked .zone-repar {
    background: #ffe3c7;
    border-color: #dd9550;
    color: #6b3a08;
  }

  .is-marked .zone-ignore-one {
    background: #eef1f3;
    border-color: #b9c4ca;
    color: #3d4b53;
  }

  .is-marked .zone-ignore-two {
    background: #d6dde1;
    border-color: #97a5ad;
    color: #2f3c44;
  }

  /* 1849 prints its first par cells yellow; blue is another zone there. */
  .is-marked.has-yellow-par .zone-par {
    background: #fff3b0;
    border-color: #cfae1d;
    box-shadow: none;
    color: #54460a;
  }

  .is-marked .is-closed.market-cell,
  .is-marked .is-closed .legend-swatch {
    background-image: repeating-linear-gradient(
      135deg,
      rgba(255, 255, 255, 0.72) 0 4px,
      transparent 4px 7px
    );
    border-style: dashed;
  }

  .is-marked[data-density='dense'] .market-cell {
    padding-inline: 0;
  }

  .is-marked .market-cell.zone-endgame {
    box-shadow: none;
  }

  /* ── density steps ───────────────────────────────────────────────────── */
  .market-panel[data-density='dense'] .cell-value {
    letter-spacing: -0.5px;
  }

  .market-panel[data-density='dense'] .company-chip {
    padding: 0 0.1rem 0 calc(0.1rem + var(--band, 0px));
    letter-spacing: 0;
  }

  /* Grid markets: the ticker is what tells two blue companies apart, so it is
     always there; the cell decides its size. */
  .is-grid .market-cell {
    gap: 1px;
    padding: 0;
  }

  .is-grid .company-chip {
    padding: 0 1px 0 calc(1px + var(--band, 0px));
    border-radius: 2px;
    line-height: 1.1;
    letter-spacing: -0.2px;
    box-shadow: none;
  }

  .is-grid .cell-companies .chip-done,
  .is-grid .zone-tag-endgame {
    display: none;
  }

  /* Below ~36px cells the ticker text no longer fits: the company colour dot
     becomes the marker (the full name stays in the tooltip / aria-label). */
  .market-panel[data-density='micro']:not(.is-grid) .chip-ticker {
    display: none;
  }

  .market-panel[data-density='micro']:not(.is-grid) .chip-dot {
    display: block;
    width: 8px;
    height: 8px;
  }

  .market-panel[data-density='micro']:not(.is-grid) .company-chip {
    padding: 0.05rem;
    background: transparent !important;
    box-shadow: none;
  }

  /* The count chip is the one micro-cell chip that must stay a readable
     surface: dots carry no text, so it keeps its dark fill. */
  .market-panel[data-density='micro'] .overflow-chip {
    background: #4a5560 !important;
    font-size: 7px;
    font-weight: 800;
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.3);
  }

  .market-panel[data-density='micro'] .zone-badge,
  .market-panel[data-density='micro'] .zone-tag-endgame {
    display: none;
  }
</style>
