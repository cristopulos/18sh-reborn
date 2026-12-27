<script lang="ts">
  import { tick, untrack } from 'svelte';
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
    marketDensity,
    planChips,
    priceFits,
    priceFontSize,
    solveTrack,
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
  /** Length of the longest price, with or without its currency. */
  let digits = $derived(Math.max(1, ...rows.flat().map((cell) => String(cell.value).length)));
  let symbolLength = $derived(
    Math.max(1, ...rows.flat().map((cell) => formatMarketPrice(cell.value, priceSymbol).length)) - digits
  );
  let priceSize = $derived.by(() => {
    // The symbol is only printed on cells with room for it.
    const size = priceFontSize(track, digits + (density === 'micro' ? 0 : symbolLength));
    return size >= 12 ? size : priceFontSize(track, digits);
  });

  // Rounding up would push the first and last line over the edge.
  let cellHeight = $derived(Math.floor(track.cellH));

  // The currency goes when the longest price would not fit with it.
  let showSymbol = $derived(track.cellW === 0 || priceFits(track, digits + symbolLength, priceSize));

  // On a big screen a ticker is 14px or it is named above the board.
  let smallestTicker = $derived(big.current ? (isSingleRow ? 14 : 12) : 8.5);
  let wantedTicker = $derived(big.current ? 14 : Math.max(9, Math.min(12, priceSize * 0.8)));
  let hasEndTag = $derived(isSingleRow && !marked);

  function chipPlan(placed: PlacedCompany[], cell: MarketCell | null): ChipPlan {
    return planChips(placed, {
      cellW: track.cellW,
      cellH: cellHeight,
      density: isSingleRow || density !== 'micro' ? density : 'dense',
      priceSize,
      wanted: wantedTicker,
      smallest: smallestTicker,
      smallestPrice: big.current ? 14 : scrolls ? 12 : 10,
      tagHeight: hasEndTag && zoneOf(cell) === 'endgame' ? (big.current ? 15 : 11) : 0,
    });
  }

  /** The company that operates now: its price lights up. */
  let activeCompany = $derived(
    $gameState?.round === 'OR' && $gameState?.gameOver !== true ? ($gameState?.activeCompany ?? '') : ''
  );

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
  let crowdedNow = $derived(
    density === 'micro' && isSingleRow
      ? []
      : [...companiesOnMarket].flatMap(([key, placed]) => {
          const [row, col] = key.split(':').map(Number);
          const cell = rows[row][col];
          const plan = chipPlan(placed, cell);
          return plan.hidden.length || (placed.length > 1 && plan.fontSize < (big.current ? 14 : 10.5)) ? [key] : [];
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

  // That line takes height from the board, and a smaller board can solve to wider
  // cells that no longer need it. So a cell stays listed until a company moves
  // or the panel changes size; otherwise the two would keep swapping.
  let panelHeight = $state(0);
  let listed = $state.raw(new Set<string>());
  let listedFor = '';
  $effect(() => {
    const board = JSON.stringify([
      panelHeight,
      trackWidth,
      [...companiesOnMarket].map(([key, placed]) => [key, placed.map((company) => company.name)]),
    ]);
    const now = crowdedNow;
    untrack(() => {
      const before = board === listedFor ? listed : new Set<string>();
      listedFor = board;
      if (before !== listed || now.some((key) => !before.has(key))) listed = new Set([...before, ...now]);
    });
  });
  let crowded = $derived(
    [...companiesOnMarket].flatMap(([key, placed]) => {
      const [row, col] = key.split(':').map(Number);
      return listed.has(key) || crowdedNow.includes(key) ? [{ key, value: rows[row][col].value, placed }] : [];
    })
  );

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
  {:else if zone === 'endgame' && hasEndTag}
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
    class:is-occupied={placed.length > 0}
    class:is-now={placed.some((company) => company.name === activeCompany)}
    data-row={row}
    data-col={col}
    data-zone={zoneOf(cell) || 'none'}
    data-value={cell?.value ?? ''}
    data-par-target={isSingleRow ? (isParTarget ? 'true' : 'false') : undefined}
    aria-label={cellLabel(cell, row, col)}
  >
    {@render zoneMarks(cell, placed.length > 0)}
    {#if cell}
      <span class="cell-value" style={plan.priceSize !== priceSize ? `font-size: ${plan.priceSize}px;` : undefined}>{cellValue(cell)}</span>
    {/if}
    {#if placed.length > 0}
      <div
        class="cell-companies"
        data-mode={plan.mode}
        style="--chip-columns: {plan.columns}; --ticker-size: {plan.fontSize}px;"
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
          <span class="legend-swatch zone-{zone}" aria-hidden="true">{note?.mark ?? ''}</span>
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
  bind:clientHeight={panelHeight}
  class:is-marked={marked}
  class:is-grid={!isSingleRow}
  class:is-scrolling={scrolls}
  class:is-short={marked && track.cellH < 34}
  class:is-narrow={track.cellW < 24}
  class:is-wide={track.cellW >= 48}
  class:is-roomy={track.cellW >= 72 && track.cellH >= 48}
  class:has-yellow-par={!!notes['par-green']}
  data-density={density}
  style="--price-size: {priceSize}px; --cell-height: {cellHeight}px;"
>
  <div class="market-header">
    {#if marked}
      {@render legend()}
    {:else}
      <span class="market-kind">{marketKind}</span>
      {@render legend()}
    {/if}
    {#if priceSymbol && priceSymbol !== '$'}
      <span class="market-currency" title="Prices are printed with the variant currency">
        Prices in {priceSymbol}
      </span>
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
  </div>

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
  /* The dashboard renders the surrounding panel, so the market only owns its
     content layout and paints on that surface. */
  .market-panel {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
    min-height: 0;
    height: 100%;
  }

  .market-header {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 2px 18px;
    flex-wrap: wrap;
    flex-shrink: 0;
  }

  .market-kind {
    margin-right: auto;
    font-size: var(--t-h2);
    font-weight: 700;
    line-height: 1.2;
    white-space: nowrap;
  }

  .market-currency {
    font-size: var(--t-label);
    color: var(--muted);
    white-space: nowrap;
  }

  /* Legend */
  .market-legend {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 14px;
    align-items: baseline;
  }

  .legend-item {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: var(--t-label);
    color: var(--muted);
    white-space: nowrap;
  }

  .legend-swatch {
    flex-shrink: 0;
    width: 14px;
    height: 13px;
  }

  .legend-outline {
    width: 13px;
    height: 13px;
    border: 1.5px dashed var(--ink);
    flex-shrink: 0;
  }

  /* The measured, solved track area. */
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
    font-size: var(--t-label);
    color: var(--muted);
  }

  /* Prices with more companies than their cell can name. */
  .crowded {
    display: flex;
    flex-wrap: wrap;
    gap: 3px 14px;
    margin-left: auto;
  }

  .crowded-cell {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 3px;
    font-size: var(--t-body);
    font-weight: 700;
  }

  .crowded .company-chip {
    --ticker-size: max(12px, calc(var(--t-label) - 1px));
    box-shadow: 0 0 0 1px var(--edge);
  }

  .market-strip,
  .market-grid {
    flex: 1;
    display: grid;
    grid-template-columns: repeat(var(--strip-columns, 12), minmax(0, 1fr));
    grid-auto-rows: var(--cell-height, 88px);
    align-content: center;
    gap: 3px;
    min-height: 0;
  }

  /* Grid markets keep their printed row/column shape. */
  .market-grid {
    grid-template-columns: repeat(var(--market-columns, 1), minmax(0, 1fr));
  }

  /* ── cells ───────────────────────────────────────────────────────────────
     Empty prices stay quiet; a price with a company on it lights up. A zone is
     the colour of the cell plus a brighter strip on top, and the strip stays
     when the cell lights up. */
  .market-cell {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 1px;
    min-width: 0;
    min-height: 0;
    padding: 2px 1px 1px;
    border-radius: 2px;
    background: var(--stripe);
    color: var(--muted);
    overflow: hidden;
  }

  .zone-par {
    --zone: #2f4c69;
    --strip: #74b4ea;
  }

  .zone-safe {
    --zone: #55512f;
    --strip: #dcc75c;
  }

  .zone-close {
    --zone: #5e3537;
    --strip: #f3937f;
  }

  .zone-liquidation {
    --zone: #0c1218;
    --strip: #6d7a85;
  }

  .zone-acquisition {
    --zone: #4f4468;
    --strip: #bca5ea;
  }

  .zone-endgame {
    --zone: #6b5010;
    --strip: #ffc83d;
  }

  .zone-ignore-one-sale,
  .zone-ignore-one {
    --zone: #3a4e5e;
    --strip: #90a5b4;
  }

  .zone-ignore-two {
    --zone: #4a6070;
    --strip: #cbd8e1;
  }

  .zone-par-green {
    --zone: #2a5a35;
    --strip: #7fd487;
  }

  .zone-par-brown {
    --zone: #5f4228;
    --strip: #dba068;
  }

  .zone-blue {
    --zone: #25517e;
    --strip: #7cbcf5;
  }

  .zone-repar {
    --zone: #63401f;
    --strip: #ffb067;
  }

  /* 1849 prints its first par cells yellow; blue is another zone there. */
  .has-yellow-par .zone-par {
    --zone: #5a5220;
    --strip: #f2dc4e;
  }

  .market-cell:not(.zone-none):not(.is-blank),
  .legend-swatch[class*='zone-'] {
    background: linear-gradient(180deg, var(--strip) 0 2px, var(--zone) 2px) var(--zone);
    color: #edf3f7;
  }

  .market-cell.zone-liquidation:not(.is-occupied) {
    color: #f2f2f2;
  }

  /* Ragged grid rows are padded: the board shape reads without cells there. */
  .market-cell.is-blank {
    background: none;
    box-shadow: inset 0 0 0 1px var(--stripe);
  }

  /* 1849: a zone that opens in a later phase. */
  .market-cell.is-closed:not(.is-occupied),
  .is-closed .legend-swatch[class*='zone-'] {
    background: repeating-linear-gradient(135deg, var(--page) 0 3px, var(--zone) 3px 8px) var(--zone);
  }

  .market-cell.is-par-target {
    outline: 1.5px dashed var(--ink);
    outline-offset: -2px;
  }

  .market-cell.is-occupied,
  .market-cell.is-occupied:not(.zone-none) {
    background: linear-gradient(180deg, var(--strip, var(--ink)) 0 2px, var(--ink) 2px) var(--ink);
    color: var(--lamp-ink);
  }

  .market-cell.is-now,
  .market-cell.is-now:not(.zone-none) {
    background: linear-gradient(180deg, var(--strip, var(--lamp)) 0 2px, var(--lamp) 2px) var(--lamp);
  }

  .cell-value {
    flex-shrink: 0;
    font-size: var(--price-size, 15px);
    font-weight: 600;
    line-height: 1;
    white-space: nowrap;
  }

  .is-occupied .cell-value {
    font-weight: 800;
  }

  .zone-badge {
    position: absolute;
    top: 3px;
    right: 3px;
    font-size: clamp(9px, calc(var(--cell-height) * 0.2), 14px);
    line-height: 1;
    color: #f1e6bd;
  }

  .is-occupied .zone-badge {
    color: #7a5c00;
  }

  .zone-tag-endgame {
    font-size: max(10px, calc(var(--t-label) - 1px));
    font-weight: 700;
    line-height: 1;
  }

  .zone-marker-ignore {
    position: absolute;
    left: 3px;
    bottom: 1px;
    font-size: var(--t-label);
    line-height: 1;
  }

  /* ── companies on a cell ─────────────────────────────────────────────── */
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

  /* Side by side, each as wide as its name. */
  .cell-companies[data-mode='wrap'] {
    flex-flow: row wrap;
    justify-content: center;
    gap: 1px 2px;
  }

  .cell-companies[data-mode='dots'] {
    display: grid;
    grid-template-columns: repeat(var(--chip-columns, 2), minmax(0, 1fr));
    justify-items: center;
  }

  .company-chip {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 1px;
    max-width: 100%;
    padding: 0 2px 0 calc(2px + var(--band, 0px));
    border-radius: 2px;
    font-size: var(--ticker-size, 12px);
    font-weight: 800;
    line-height: 1.1;
    white-space: nowrap;
    overflow: hidden;
    cursor: help;
  }

  .overflow-chip {
    background: #3d5061;
    color: #fff;
  }

  .chip-ticker {
    min-width: 0;
    overflow: hidden;
    text-overflow: clip;
  }

  .chip-dot {
    display: none;
  }

  .company-chip.is-red {
    outline: 1.5px solid #c0392b;
    outline-offset: -1.5px;
  }

  .company-chip.is-liquidated {
    opacity: 0.5;
    text-decoration: line-through;
  }

  .chip-done {
    flex-shrink: 0;
    line-height: 1;
  }

  /* No room for a ticker: the company colour is the marker, the names are in
     the tooltip and the label. A company that is done fades. */
  [data-mode='dots'] .company-chip:not(.overflow-chip) {
    padding: 0.8px;
    background: transparent !important;
  }

  [data-mode='dots'] .chip-dot {
    display: block;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    box-shadow: 0 0 0 1px rgb(0 0 0 / 0.4);
  }

  [data-mode='dots'] .chip-ticker,
  [data-mode='dots'] .chip-done {
    display: none;
  }

  [data-mode='dots'] .is-done .chip-dot {
    opacity: 0.5;
  }

  /* Footer: companies not yet on the table */
  .off-market {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 3px 12px;
    flex-shrink: 0;
    font-size: var(--t-body);
  }

  .off-market-label {
    color: var(--muted);
  }

  .off-chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-weight: 700;
    cursor: help;
  }

  .off-swatch {
    width: 11px;
    height: 11px;
    border-radius: 2px;
    box-shadow: 0 0 0 1px var(--edge);
    flex-shrink: 0;
  }

  /* ── 1849, 1860 and 1862: a mark per zone ────────────────────────────── */
  .zone-mark {
    position: absolute;
    top: 4px;
    left: 3px;
    font-size: clamp(9px, calc(var(--price-size, 15px) * 0.66), 14px);
    font-weight: 700;
    line-height: 1;
  }

  /* On a small lit cell the strip and the legend tell the zone; the companies
     need the room. */
  .market-panel:not(.is-roomy) .zone-mark.is-hidden {
    display: none;
  }

  /* Short cells: the mark stands in line, beside the price or, in a narrow
     cell, right above it. */
  .is-short .zone-mark {
    position: static;
  }

  .is-short.is-wide .market-cell:not(.is-occupied) {
    flex-direction: row;
    gap: 3px;
  }

  .is-marked .market-legend {
    flex: 1 1 0;
    min-width: 60%;
  }

  .is-marked .legend-swatch {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: auto;
    min-width: 18px;
    height: 1.3em;
    padding: 2px 3px 0;
    font-size: max(11px, calc(var(--t-label) - 1px));
    font-weight: 700;
    line-height: 1;
  }

  @media (min-width: 1700px) and (min-height: 900px) {
    :global(:root:not(.font-size-small)) .zone-mark,
    :global(:root:not(.font-size-small)) .zone-badge,
    :global(:root:not(.font-size-small)) .overflow-chip {
      font-size: 14px;
    }
  }

  /* Many narrow columns: every pixel goes to the letters. */
  .is-narrow .market-cell {
    padding-inline: 0;
  }
</style>
