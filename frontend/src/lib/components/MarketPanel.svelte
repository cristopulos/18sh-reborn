<script lang="ts">
  import { gameState } from '../stores';
  import type { Company, MarketCell } from '../types';
  import { resolveCompanyColors, type CompanyColorEntry } from '../companyColors';
  import {
    formatMarketPrice,
    marketCurrency,
    normalizeZone,
    zoneLabel,
    zoneTitle,
    type ZoneKind,
  } from '../rulesProfile';

  /**
   * Generic stock-market renderer.
   *
   * The backend broadcasts the resolved layout (`marketLayout.rows`) for the
   * variant: one row for linear markets (18USA), several rows for grid markets
   * (1830/1846). Companies sit on their cell via `marketCell` (grids) or
   * `marketPos` (single-row index). Everything is optional and guarded, so an
   * absent/partial payload just renders less.
   */

  interface PlacedCompany {
    name: string;
    colors: CompanyColorEntry;
    value: number;
    par: number;
    red: boolean;
    liquidated: boolean;
  }

  let rows = $derived.by((): MarketCell[][] => {
    const source = $gameState?.marketLayout?.rows;
    if (!Array.isArray(source)) return [];
    return source.map((row) => (Array.isArray(row) ? row : []));
  });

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

  // Per-variant currency from the rules profile: suffix after the value
  // (100¥). Absent → the cells keep printing plain numbers.
  let priceSuffix = $derived(marketCurrency($gameState?.rulesProfile));

  function zoneOf(cell: MarketCell | null | undefined): ZoneKind {
    return normalizeZone(cell?.zone);
  }

  function zoneClass(cell: MarketCell | null | undefined): string {
    const zone = zoneOf(cell);
    return zone ? `zone-${zone}` : 'zone-none';
  }

  function cellValue(cell: MarketCell | null | undefined): string {
    if (typeof cell?.value !== 'number' || !Number.isFinite(cell.value)) return '—';
    return formatMarketPrice(cell.value, priceSuffix);
  }

  /** Price formatting for tooltips: suffix when the profile has a currency, else the state prefix. */
  function price(value: number): string {
    return priceSuffix ? formatMarketPrice(value, priceSuffix) : `${currency}${value.toLocaleString()}`;
  }

  /** Cell a company occupies, or null when it is not on the market. */
  function resolveCell(company: Company): { row: number; col: number } | null {
    const cell = company.marketCell;
    if (
      cell &&
      Number.isInteger(cell.row) &&
      Number.isInteger(cell.col) &&
      cell.row >= 0 &&
      cell.col >= 0 &&
      cell.row < rows.length &&
      cell.col < (rows[cell.row]?.length ?? 0)
    ) {
      return { row: cell.row, col: cell.col };
    }

    const pos = company.marketPos;
    if (typeof pos !== 'number' || pos < 0) return null;

    // Grid markets encode the position as row × 100 + col (GridPosStride).
    if (rows.length > 1 && pos >= 100) {
      const row = Math.floor(pos / 100);
      const col = pos % 100;
      if (row < rows.length && col < (rows[row]?.length ?? 0)) return { row, col };
    }

    // Linear markets (18USA) carry the position as an index into the single row.
    if (rows.length > 0 && pos < (rows[0]?.length ?? 0)) {
      return { row: 0, col: pos };
    }
    return null;
  }

  let companiesOnMarket = $derived.by((): Map<string, PlacedCompany[]> => {
    const map = new Map<string, PlacedCompany[]>();
    const state = $gameState;
    if (!state) return map;
    const variant = state.gameVariant || '1846';

    for (const [name, company] of Object.entries(state.companies ?? {})) {
      const at = resolveCell(company);
      if (!at) continue;
      const key = `${at.row}:${at.col}`;
      const list = map.get(key) ?? [];
      list.push({
        name,
        colors: resolveCompanyColors(variant, name, company),
        value: typeof company.value === 'number' ? company.value : 0,
        par: typeof company.par === 'number' && company.par > 0 ? company.par : 0,
        red: company.status === 'RED',
        liquidated: company.status === 'LIQUIDATED',
      });
      map.set(key, list);
    }

    for (const list of map.values()) list.sort((a, b) => a.name.localeCompare(b.name));
    return map;
  });

  /** Companies with no market cell yet — shown as a muted footer strip. */
  let offMarket = $derived.by((): PlacedCompany[] => {
    const state = $gameState;
    if (!state) return [];
    const variant = state.gameVariant || '1846';
    const placed = new Set<string>();
    for (const list of companiesOnMarket.values()) {
      for (const company of list) placed.add(company.name);
    }
    return Object.entries(state.companies ?? {})
      .filter(([name, company]) => !placed.has(name) && company.status !== 'LIQUIDATED')
      .map(([name, company]) => ({
        name,
        colors: resolveCompanyColors(variant, name, company),
        value: typeof company.value === 'number' ? company.value : 0,
        par: typeof company.par === 'number' && company.par > 0 ? company.par : 0,
        red: company.status === 'RED',
        liquidated: false,
      }))
      .sort((a, b) => a.name.localeCompare(b.name));
  });

  /**
   * A linear market with a company still waiting to par: its par-able cells are
   * outlined so the table shows where it can enter.
   */
  let awaitingPar = $derived.by((): boolean => {
    const state = $gameState;
    if (!state || !isSingleRow) return false;
    const marketType = state.rulesProfile?.marketType ?? 'linear';
    if (marketType !== 'linear') return false;
    return Object.values(state.companies ?? {}).some(
      (company) => resolveCell(company) === null && !(typeof company.par === 'number' && company.par > 0)
    );
  });

  let zonesPresent = $derived.by((): ZoneKind[] => {
    const present = new Set<ZoneKind>();
    for (const row of rows) {
      for (const cell of row) {
        const zone = zoneOf(cell);
        if (zone) present.add(zone);
      }
    }
    const order: ZoneKind[] = [
      'par',
      'safe',
      'close',
      'liquidation',
      'acquisition',
      'endgame',
      'ignore-one-sale',
    ];
    return order.filter((zone) => present.has(zone));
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
    if (zone) parts.push(zoneTitle(zone));
    if (companies.length) parts.push(companies.map((c) => c.name).join(', '));
    return parts.join(' — ');
  }
</script>

<div class="market-panel">
  <div class="market-header">
    <div class="market-title">
      <h2>Stock Market</h2>
      <span class="market-kind">{marketKind}</span>
    </div>
    <div class="market-meta">
      {#if columnCount > 24}
        <span class="scroll-hint" aria-hidden="true">scroll →</span>
      {/if}
      {#if priceSuffix}
        <span class="market-currency" title="Prices are printed with the variant currency as a suffix">
          Prices in {priceSuffix}
        </span>
      {/if}
    </div>
  </div>

  {#if zonesPresent.length > 0}
    <div class="market-legend">
      {#each zonesPresent as zone}
        <span class="legend-item legend-{zone}" data-zone={zone} title={zoneTitle(zone)}>
          <span class="legend-swatch" aria-hidden="true"></span>
          <span class="legend-label">{zoneLabel(zone)}</span>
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

  <div class="market-scroll" data-rows={rows.length} data-columns={columnCount}>
    {#if isSingleRow}
      <div class="market-strip">
        {#each gridRows[0] ?? [] as cell, col}
          {@const placed = companiesOnMarket.get(`0:${col}`) ?? []}
          <div
            class="market-cell {zoneClass(cell)}"
            class:is-par-target={awaitingPar && zoneOf(cell) === 'par'}
            data-row="0"
            data-col={col}
            data-zone={zoneOf(cell) || 'none'}
            data-value={cell?.value ?? ''}
            data-par-target={awaitingPar && zoneOf(cell) === 'par' ? 'true' : 'false'}
            aria-label={cellLabel(cell, 0, col)}
          >
            {#if zoneOf(cell) === 'safe'}
              <span class="zone-badge" title={zoneTitle('safe')} aria-hidden="true">◆</span>
            {:else if zoneOf(cell) === 'endgame'}
              <span class="zone-tag-endgame" title={zoneTitle('endgame')}>END</span>
            {/if}
            {#if zoneOf(cell) === 'ignore-one-sale'}
              <span class="zone-marker-ignore" title={zoneTitle('ignore-one-sale')} aria-hidden="true">–</span>
            {/if}
            <span class="cell-value">{cellValue(cell)}</span>
            {#if placed.length > 0}
              <div class="cell-companies">
                {#each placed as company (company.name)}
                  <span
                    class="company-chip"
                    class:is-red={company.red}
                    class:is-liquidated={company.liquidated}
                    style="background-color: {company.colors.background}; color: {company.colors.text};"
                    title={chipTooltip(company)}
                  >
                    <span class="chip-ticker">{company.name}</span>
                  </span>
                {/each}
              </div>
            {/if}
          </div>
        {/each}
      </div>
    {:else}
      <div class="market-grid" style="--market-columns: {columnCount};">
        {#each gridRows as row, rowIndex}
          {#each row as cell, colIndex}
            {@const placed = companiesOnMarket.get(`${rowIndex}:${colIndex}`) ?? []}
            <div
              class="market-cell {zoneClass(cell)}"
              data-row={rowIndex}
              data-col={colIndex}
              data-zone={zoneOf(cell) || 'none'}
              data-value={cell?.value ?? ''}
              aria-label={cellLabel(cell, rowIndex, colIndex)}
            >
              {#if zoneOf(cell) === 'safe'}
                <span class="zone-badge" title={zoneTitle('safe')} aria-hidden="true">◆</span>
              {:else if zoneOf(cell) === 'endgame'}
                <span class="zone-tag-endgame" title={zoneTitle('endgame')}>END</span>
              {/if}
              {#if zoneOf(cell) === 'ignore-one-sale'}
                <span class="zone-marker-ignore" title={zoneTitle('ignore-one-sale')} aria-hidden="true">–</span>
              {/if}
              <span class="cell-value">{cellValue(cell)}</span>
              {#if placed.length > 0}
                <div class="cell-companies">
                  {#each placed as company (company.name)}
                    <span
                      class="company-chip"
                      class:is-red={company.red}
                      class:is-liquidated={company.liquidated}
                      style="background-color: {company.colors.background}; color: {company.colors.text};"
                      title={chipTooltip(company)}
                    >
                      <span class="chip-ticker">{company.name}</span>
                    </span>
                  {/each}
                </div>
              {/if}
            </div>
          {/each}
        {/each}
      </div>
    {/if}
  </div>

  {#if offMarket.length > 0}
    <div class="off-market">
      <span class="off-market-label">Not on market</span>
      {#each offMarket as company (company.name)}
        <span
          class="off-chip"
          title={chipTooltip(company)}
        >
          <span class="off-swatch" style="background-color: {company.colors.background};"></span>
          <span class="chip-ticker">{company.name}</span>
        </span>
      {/each}
    </div>
  {/if}
</div>

<style>
  .market-panel {
    background: white;
    border-radius: 12px;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
    padding: 0.75rem 0.9rem 0.8rem;
    display: flex;
    flex-direction: column;
    gap: 0.55rem;
    min-width: 0;
  }

  .market-header {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.75rem;
    flex-wrap: wrap;
  }

  .market-title {
    display: flex;
    align-items: baseline;
    gap: 0.6rem;
    min-width: 0;
  }

  .market-title h2 {
    margin: 0;
    font-size: var(--font-size-lg, 1.25rem);
    font-weight: 800;
    color: #2c3e50;
    letter-spacing: 0.2px;
  }

  .market-kind {
    font-size: 0.7rem;
    font-weight: 700;
    letter-spacing: 1px;
    text-transform: uppercase;
    color: #7f8c8d;
    white-space: nowrap;
  }

  .market-meta {
    display: flex;
    align-items: center;
    gap: 0.6rem;
  }

  .scroll-hint {
    font-size: 0.68rem;
    font-weight: 700;
    letter-spacing: 0.6px;
    text-transform: uppercase;
    color: #95a5a6;
  }

  .market-currency {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.72rem;
    font-weight: 600;
    color: #5a6a5c;
    background: rgba(90, 106, 92, 0.09);
    padding: 0.15rem 0.45rem;
    border-radius: 4px;
    white-space: nowrap;
  }

  /* Legend */
  .market-legend {
    display: flex;
    flex-wrap: wrap;
    gap: 0.3rem 0.7rem;
    align-items: center;
  }

  .legend-item {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    font-size: 0.68rem;
    font-weight: 600;
    color: #5f6b70;
    letter-spacing: 0.2px;
  }

  .legend-swatch {
    width: 11px;
    height: 11px;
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
    color: #7f8c8d;
    line-height: 1;
  }

  .legend-outline {
    width: 11px;
    height: 11px;
    border-radius: 3px;
    border: 1px dashed #2980b9;
    flex-shrink: 0;
  }

  /* Scroll shell — horizontal on every viewport, vertical for tall grids */
  .market-scroll {
    overflow-x: auto;
    overflow-y: auto;
    max-height: 34vh;
    padding-bottom: 4px;
    min-width: 0;
  }

  .market-strip {
    display: flex;
    gap: 3px;
    align-items: stretch;
    width: 100%;
    min-width: 100%;
  }

  .market-grid {
    display: grid;
    grid-template-columns: repeat(var(--market-columns, 1), minmax(56px, 1fr));
    gap: 3px;
    width: max-content;
    min-width: 100%;
  }

  /* Cell language: printed value on top, company chips stacked underneath */
  .market-cell {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 3px;
    min-height: 50px;
    padding: 0.42rem 0.3rem 0.32rem;
    border: 1px solid #e3e8ec;
    border-radius: 6px;
    background: #f8fafb;
    color: #2c3e50;
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
  }

  .market-strip .market-cell {
    flex: 1 0 54px;
    max-width: 96px;
  }

  .cell-value {
    font-size: 0.8rem;
    font-weight: 700;
    line-height: 1;
    letter-spacing: -0.2px;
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

  /* Endgame cell: warm gold, stronger than safe, clearly not close/liquidation. */
  .zone-endgame {
    background: linear-gradient(180deg, #ffe7ad 0%, #f5c85c 100%);
    border-color: #d9a520;
    color: #59430a;
    box-shadow: inset 0 3px 0 #c98f14, 0 1px 4px rgba(170, 130, 20, 0.22);
  }

  .zone-endgame .cell-value {
    font-weight: 800;
  }

  /* Ignore-one-sale cell: muted cool tint, deliberately quiet. */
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
    top: 2px;
    right: 3px;
    font-size: 0.46rem;
    line-height: 1;
    color: #b8860b;
  }

  /* In-flow so a 3-digit value never collides with it. */
  .zone-tag-endgame {
    font-size: 0.42rem;
    font-weight: 800;
    letter-spacing: 0.7px;
    line-height: 1;
    color: #7a5207;
    margin-bottom: -1px;
  }

  .zone-marker-ignore {
    position: absolute;
    left: 3px;
    bottom: 2px;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.62rem;
    font-weight: 700;
    line-height: 1;
    color: #5f6b70;
  }

  /* "A company can par here" outline (linear markets, pre-par companies) */
  .market-cell.is-par-target {
    border-style: dashed;
    border-color: #7fb3d5;
  }

  .cell-companies {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 2px;
    width: 100%;
    min-width: 0;
  }

  .company-chip {
    display: block;
    max-width: 100%;
    padding: 0.06rem 0.24rem;
    border-radius: 3px;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.58rem;
    font-weight: 700;
    line-height: 1.25;
    text-align: center;
    letter-spacing: 0.2px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.28);
    cursor: help;
  }

  .company-chip.is-red {
    outline: 1.5px solid #c0392b;
    outline-offset: -1.5px;
  }

  .company-chip.is-liquidated {
    opacity: 0.5;
    text-decoration: line-through;
  }

  /* Footer: companies not yet on the table */
  .off-market {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.35rem;
    padding-top: 0.15rem;
  }

  .off-market-label {
    font-size: 0.66rem;
    font-weight: 700;
    letter-spacing: 0.8px;
    text-transform: uppercase;
    color: #95a5a6;
    margin-right: 0.15rem;
  }

  .off-chip {
    display: inline-flex;
    align-items: center;
    gap: 0.28rem;
    padding: 0.08rem 0.36rem 0.08rem 0.24rem;
    border: 1px solid #cfd8dc;
    border-radius: 999px;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.62rem;
    font-weight: 700;
    color: #4a4a4a;
    background: #fff;
    cursor: help;
  }

  .off-swatch {
    width: 7px;
    height: 7px;
    border-radius: 2px;
    flex-shrink: 0;
  }

  @media (max-width: 900px) {
    .market-scroll {
      max-height: none;
    }

    .market-strip .market-cell {
      flex-basis: 50px;
    }
  }

  @media (max-width: 600px) {
    .market-panel {
      padding: 0.6rem 0.65rem 0.65rem;
      border-radius: 10px;
    }

    .market-title h2 {
      font-size: 1.05rem;
    }

    .market-kind,
    .market-currency {
      font-size: 0.62rem;
    }

    .legend-item {
      font-size: 0.62rem;
    }

    .market-strip .market-cell {
      flex: 1 0 44px;
      max-width: 64px;
      min-height: 46px;
      padding: 0.35rem 0.2rem 0.25rem;
    }

    .cell-value {
      font-size: 0.7rem;
    }

    .company-chip {
      font-size: 0.52rem;
      padding: 0.04rem 0.18rem;
    }

    .market-grid {
      grid-template-columns: repeat(var(--market-columns, 1), minmax(48px, 1fr));
    }
  }
</style>
