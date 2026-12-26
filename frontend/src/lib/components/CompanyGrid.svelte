<script lang="ts">
  import { onMount } from 'svelte';
  import { gameState, highlightTarget } from '../stores';
  import type { Company } from '../types';
  import { resolveCompanyColors, type CompanyColorEntry } from '../companyColors';
  import { BOND, formatMarketPrice, hasBond, lastCertHolder, marketCurrency } from '../rulesProfile';

  interface CompanyDisplay {
    name: string;
    company: Company;
    treasuryShares: number;
    colors: CompanyColorEntry;
    presidentColor: string;
    status: '' | 'RED' | 'LIQUIDATED';
    interestAmount: number | null;
    loanDue: number | null;
    loanDueIsNext: boolean;
    distressed: boolean;
    /** 1-based position in the frozen operating queue; null outside it. */
    queuePosition: number | null;
  }

  // The engine never re-sorts mid-round, but it does keep the last OR's queue
  // in the payload through the following stock round, so the queue is only
  // real while the round is OR. Outside OR nothing is badged or re-ordered.
  let orQueue = $derived(
    $gameState?.round === 'OR'
      ? [...new Set(($gameState?.orQueue ?? []).filter(Boolean))]
      : []
  );
  let queueTotal = $derived(orQueue.length);

  let companies = $derived.by((): CompanyDisplay[] => {
    const state = $gameState;
    if (!state) return [];

    const variant = state.gameVariant || '1846';

    const queuePosition = new Map<string, number>();
    orQueue.forEach((name, index) => {
      if (!queuePosition.has(name)) queuePosition.set(name, index + 1);
    });

    const cards: CompanyDisplay[] = Object.entries(state.companies)
      .filter(([, company]) => company.status !== 'LIQUIDATED')
      .map(([name, company]) => {
      // Calculate treasury shares: sum of all shares owned by this company
      const treasuryShares = state.shares
        .filter(share => share.company === name && (share.owner === name || share.owner === 'REDEEMED'))
        .reduce((sum, share) => sum + share.count, 0);

      // Colors: the backend assigns them from the variant rules profile and
      // broadcasts them on the company; the local palette is the fallback for
      // old payloads that omit `color`/`textColor`.
      const colors = resolveCompanyColors(variant, name, company);

      // President name → player palette color (fallback: no dot).
      const presidentColor = company.president
        ? state.players?.[company.president]?.color ?? ''
        : '';

      // Phase E status: only the two known markers get styling; anything else is ignored.
      const status =
        company.status === 'RED' || company.status === 'LIQUIDATED' ? company.status : '';

      // Interest: prefer the backend's computed amount, else loans × current rate.
      let interestAmount: number | null = null;
      if (typeof company.interestDue === 'number') {
        interestAmount = company.interestDue;
      } else if (
        typeof company.loans === 'number' &&
        company.loans > 0 &&
        typeof state.interestRate === 'number'
      ) {
        interestAmount = company.loans * state.interestRate;
      }

      // Debt row (loanState era): what is due now, or — between operating
      // rounds (interestDue 0/absent) — the standing loans × the current rate,
      // which is what the next OR will charge.
      const loans = typeof company.loans === 'number' && company.loans > 0 ? company.loans : 0;
      const dueNow = typeof company.interestDue === 'number' ? company.interestDue : 0;
      const loanRate = state.loanState?.rate ?? 0;
      const loanDue = dueNow > 0 ? dueNow : loans > 0 && loanRate > 0 ? loans * loanRate : null;
      const loanDueIsNext = dueNow <= 0 && loanDue !== null;
      const distressed = dueNow > 0 && company.cash < dueNow;

      return {
        name,
        company,
        treasuryShares,
        colors,
        presidentColor,
        status,
        interestAmount,
        loanDue,
        loanDueIsNext,
        distressed,
        queuePosition: queuePosition.get(name) ?? null
      };
    });

    if (queuePosition.size === 0) return cards;

    // Operating order first, in queue order; everything else (unfloated,
    // RED) keeps the payload's alphabetical order after it. Closed
    // (LIQUIDATED) shells are filtered out above.
    const queued = cards.filter((card) => card.queuePosition !== null);
    const others = cards.filter((card) => card.queuePosition === null);
    queued.sort((a, b) => (a.queuePosition as number) - (b.queuePosition as number));
    return [...queued, ...others];
  });

  let currency = $derived($gameState?.currency ?? '$');

  // Per-variant currency symbol from the rules profile (¥100). Absent → par
  // keeps the state-currency prefix it has always used.
  let priceSymbol = $derived(marketCurrency($gameState?.rulesProfile));

  // Incremental-cap games (18USA, 1846) only use par at IPO: shares are bought
  // from the company at par until it floats, and from then on the market price
  // is the only price. Full-cap variants keep par as a standing market property,
  // and old payloads without a rules profile keep the chip whenever par is set.
  let incrementalCap = $derived(
    ($gameState?.rulesProfile?.floatMode ?? '').toLowerCase() === 'incremental'
  );

  let loanState = $derived($gameState?.loanState ?? null);
  let variant = $derived($gameState?.gameVariant ?? '');

  interface Flag {
    key: string;
    label: string;
    /** For slim and dense cards; the line above the cards explains the signs. */
    short: string;
    title: string;
  }

  /** What is special about a 1849 or 1862 company. */
  function flags(company: Company): Flag[] {
    const out: Flag[] = [];
    const add = (key: string, label: string, short: string, title: string) =>
      out.push({ key, label, short, title });

    if (variant === '1849') {
      const holder = lastCertHolder(company);
      if (holder) {
        add('last', `Last 20%: ${holder}`, `20%: ${holder}`, `The last 20% certificate is with ${holder}`);
      }
      if (company.eToken) add('etoken', 'E-token', 'E', 'Bought an E-token');
    }
    if (variant === '1862') {
      if (!company.par) {
        if (!$gameState?.lnerFormed) {
          add('restart', 'Can start again', 'Can start again', 'Closed or merged; it can be started again');
        }
        return out;
      }
      if (company.receivership) {
        add('receivership', 'Receivership', 'Receivership', 'No president: nobody holds 30%. It operates, but pays no dividends');
      }
      if (company.chartered) {
        add('charter', 'Chartered', 'C', 'Chartered: unsold shares cost par and pay the bank');
      } else {
        add('charter', 'Unchartered', 'U', 'Unchartered: unsold shares cost the market price and pay the company');
      }
      if (company.trainless) {
        add('trainless', 'No trains: half value', '½', 'No trains: its shares count at half price in the final score');
      }
      if (company.tokens) {
        const count = `${company.tokens} station token${company.tokens === 1 ? '' : 's'}`;
        add('tokens', count, `●${company.tokens}`, `Bought ${count}`);
      }
    }
    return out;
  }

  /**
   * Floated = the engine finished the IPO float. The authoritative `floated`
   * flag matters here: `par` already places the token on the market cell while
   * the company is still unfloated (shares are still sold at par), so
   * `marketPos >= 0` alone would hide the chip too early. `operated` and the
   * position are only fallbacks for payloads that omit the flag.
   */
  function isFloated(company: Company): boolean {
    const floated = company.floated;
    if (typeof floated === 'boolean') return floated;
    if (company.operated === true) return true;
    const cell = company.marketCell;
    if (cell && Number.isInteger(cell.row) && Number.isInteger(cell.col) && cell.row >= 0 && cell.col >= 0) {
      return true;
    }
    return typeof company.marketPos === 'number' && company.marketPos >= 0;
  }

  function parPrice(par: number): string {
    return priceSymbol
      ? formatMarketPrice(par, priceSymbol)
      : `${currency}${par.toLocaleString()}`;
  }

  let highlightedCompany = $derived(
    $highlightTarget?.kind === 'company' ? $highlightTarget.name : ''
  );

  // Turn tracking: the engine only marks the operating round's corps, so the
  // spotlight/dim are gated on OR to prevent stale DONE flags dimming cards
  // during a stock round. A finished game has no acting company either — the
  // payload keeps the last OR's ACTIVE flag, which must not stay lit forever.
  let operatingRound = $derived($gameState?.round === 'OR' && $gameState?.gameOver !== true);
  let activeCompany = $derived($gameState?.activeCompany ?? '');

  /**
   * Density ladder for a half-height tile.
   *
   * The corporations tile is exactly half of the centre column, so its height
   * is fixed by the viewport — the grid measures that height and derives the
   * card height from the row count instead of the other way round. Tiers are
   * tried richest-first; the first one whose minimum legible height fits the
   * tile wins, and the cards then stretch to fill the tile exactly.
   *
   *   full     ≥242px wide, 162–240px tall
   *            name + cash/income, president · secured · par chips,
   *            labelled share price / shares / revenue, loans + interest
   *   compact  ≥212px, 112–150px
   *            same fields, tighter type (labels 0.56rem, values ~1.05rem)
   *   slim     ≥180px, 78–112px
   *            line 1: name + cash · line 2: president dot+name, share price
   *            (bold), shares · line 3: revenue + loans badge, no labels
   *            (one legend line above the grid explains the value order)
   *   dense    ≥160px, 60–88px
   *            name + president dot + cash, then the three values inline and
   *            a compact loans badge — no labels, no president name
   *
   * The column count is computed here (not by `auto-fit`) so the row estimate
   * and the rendered grid can never disagree.
   */
  interface Tier {
    key: 'full' | 'compact' | 'slim' | 'dense';
    minWidth: number;
    minHeight: number;
    maxHeight: number;
    maxColumns: number;
  }

  const TIERS: Tier[] = [
    { key: 'full', minWidth: 242, minHeight: 162, maxHeight: 240, maxColumns: 4 },
    { key: 'compact', minWidth: 212, minHeight: 112, maxHeight: 150, maxColumns: 4 },
    { key: 'slim', minWidth: 180, minHeight: 78, maxHeight: 112, maxColumns: 4 },
    { key: 'dense', minWidth: 160, minHeight: 60, maxHeight: 88, maxColumns: 5 },
  ];

  const GAP = 6;
  // Conservative height held back for the one-line dense legend (it measures
  // 10px); the slack only recentres the grid, and keeping 16 leaves every
  // desktop card height exactly where it was before the phone work.
  const LEGEND_HEIGHT = 16;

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

  let layout = $derived.by((): { density: Tier['key']; columns: number; cardHeight: number } => {
    const count = companies.length;
    const width = gridWidth;
    const budget = Math.max(120, (tileHeight || 0) - LEGEND_HEIGHT);

    if (count === 0 || width <= 0) {
      return { density: 'full', columns: 1, cardHeight: 172 };
    }

    if (phoneMode) {
      // Columns by width (1 on a phone, 2 on a tablet-width viewport), then
      // the richest tier that stays legible at the solved column width. The
      // cardHeight figure is unused there — the CSS takes auto rows.
      const columns = Math.max(
        1,
        Math.min(2, Math.floor((width + GAP) / (TIERS[0].minWidth + GAP)))
      );
      const columnWidth = (width - (columns - 1) * GAP) / columns;
      const tier = TIERS.find((t) => columnWidth >= t.minWidth) ?? TIERS[TIERS.length - 1];
      return { density: tier.key, columns, cardHeight: tier.minHeight };
    }

    for (const tier of TIERS) {
      const columns = Math.max(
        1,
        Math.min(tier.maxColumns, Math.floor((width + GAP) / (tier.minWidth + GAP)))
      );
      const rows = Math.ceil(count / columns);
      if (rows * tier.minHeight + (rows - 1) * GAP > budget) continue;

      // Stretch the cards to fill the tile, but never below the tier's legible
      // minimum and never above its maximum (a single row should not become a
      // 400px-tall card).
      const stretch = (budget - (rows - 1) * GAP) / rows;
      const cardHeight = Math.round(Math.max(tier.minHeight, Math.min(tier.maxHeight, stretch)));
      return { density: tier.key, columns, cardHeight };
    }

    // Nothing fits at the tier's preferred column count (small screen + a very
    // large roster): stay on the densest tier and add columns until the rows
    // fit the tile. Cards get narrower; the container query steps the type
    // down with them, so nothing is ever clipped.
    const densest = TIERS[TIERS.length - 1];
    const maxRows = Math.max(1, Math.floor((budget + GAP) / (densest.minHeight + GAP)));
    const columns = Math.max(1, Math.min(8, Math.ceil(count / maxRows)));
    return { density: densest.key, columns, cardHeight: densest.minHeight };
  });

  let density = $derived(layout.density);
  let columns = $derived(layout.columns);
  let cardHeight = $derived(layout.cardHeight);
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
        <span class="sign-legend">C chartered · U unchartered · ● tokens · ½ no trains, half value</span>
      {:else if variant === '1849' && companies.some((c) => c.company.eToken)}
        <span class="sign-legend">E E-token</span>
      {/if}
      share price · shares · revenue
    </div>
  {/if}
  <div
    class="companies"
    data-density={density}
    style="--company-columns: {columns}; --card-height: {cardHeight}px;"
  >
  {#each companies as { name, company, treasuryShares, colors, presidentColor, status, interestAmount, loanDue, loanDueIsNext, distressed, queuePosition }}
    {@const hasPresident = !!company.president}
    {@const secureKnown = typeof company.secure === 'boolean'}
    {@const hasLoans = typeof company.loans === 'number' && company.loans > 0}
    {@const hasPar = typeof company.par === 'number' && company.par > 0}
    {@const showPar = hasPar && !((incrementalCap || (variant === '1862' && !company.chartered)) && isFloated(company))}
    {@const companyFlags = flags(company)}
    {@const bond = hasBond($gameState, company)}
    {@const hasMeta = hasPresident || secureKnown || showPar || queuePosition !== null || companyFlags.length > 0}
    {@const isActive = operatingRound && activeCompany === name}
    {@const isDone = operatingRound && !isActive && company.done === true}
    <div
      class="company-card {highlightedCompany === name ? 'card-flash' : ''} {status === 'RED' ? 'is-red' : ''} {status === 'LIQUIDATED' ? 'is-liquidated' : ''} {isActive ? 'is-active' : ''} {isDone ? 'is-done' : ''} {queuePosition !== null ? 'has-queue' : ''}"
      style="background-color: {colors.background}; color: {colors.text};"
    >
      <div class="company-header" style="border-bottom-color: {colors.text}20;">
        <span class="company-title">
          {#if queuePosition !== null}
            <span
              class="queue-tag tag-inline"
              title="Operating order — #{queuePosition} of {queueTotal}"
              aria-label="Operating order {queuePosition} of {queueTotal}"
            >#{queuePosition}</span>
          {/if}
          <span class="company-name" style="color: {colors.text};">{name}</span>
          {#if status}
            <span class="status-tag status-{status.toLowerCase()}" style="color: {colors.text};">
              {status === 'RED' ? 'RED ZONE' : 'LIQUIDATED'}
            </span>
          {/if}
          {#if isActive}
            <span class="turn-tag active-tag" title="Operating now">
              <span class="turn-glyph" aria-hidden="true">▶</span><span class="turn-word">Active</span>
            </span>
          {:else if isDone}
            <span class="turn-tag done-tag" title="Finished this operating round">
              <span class="turn-glyph" aria-hidden="true">✓</span><span class="turn-word">Done</span>
            </span>
          {/if}
        </span>
        <span class="header-cash" style="color: {colors.text};">
          {#if company.cash === 0 && company.income === 0}
            <span style="color: {colors.text};">—</span>
          {:else}
            {#if company.cash > 0}
              <span class="cash-value">{currency}{company.cash.toLocaleString()}</span>
            {/if}
            {#if company.cash > 0 && company.income > 0}
              <span class="plus"> + </span>
            {/if}
            {#if company.income > 0}
              <span class="income-value">{currency.length > 1 ? currency : ''}{company.income.toLocaleString()}{currency.length > 1 ? '' : currency}</span><span class="per-turn">/t</span>
            {/if}
          {/if}
        </span>
      </div>

      {#if hasMeta}
        <div class="company-meta">
          <!-- Same badge, dropped to the meta line on very narrow cards where
               it would squeeze the ticker into an ellipsis. -->
          {#if queuePosition !== null}
            <span
              class="queue-tag tag-meta"
              title="Operating order — #{queuePosition} of {queueTotal}"
              aria-label="Operating order {queuePosition} of {queueTotal}"
            >#{queuePosition}</span>
          {/if}
          {#if hasPresident}
            <span class="meta-chip president-chip" title="President: {company.president}">
              {#if presidentColor}
                <span class="president-dot" style="background-color: {presidentColor};"></span>
              {/if}
              <span class="president-name">{company.president}</span>
            </span>
          {/if}
          {#if secureKnown}
            {#if company.secure}
              <span class="meta-chip secure-chip is-secure" title="President holds at least 60% — protected from shorts">
                <span class="chip-icon" aria-hidden="true">✓</span> Secured
              </span>
            {:else}
              <span class="meta-chip secure-chip is-unsecured" title="President holds less than 60% — open to a short attack">
                <span class="chip-icon" aria-hidden="true">⚠</span> Unsecured
              </span>
            {/if}
          {/if}
          {#if showPar}
            <span
              class="meta-chip par-chip"
              title={incrementalCap
                ? 'Par price — IPO shares are bought at this price until the company floats'
                : 'IPO par price — the company started on this market cell'}
            >
              <span class="par-label">Par</span>
              <span class="par-value">{parPrice(company.par ?? 0)}</span>
            </span>
          {/if}
          {#each companyFlags as flag (flag.key)}
            <span class="meta-chip flag-chip flag-{flag.key}" title={flag.title}>
              {showLegend ? flag.short : flag.label}
            </span>
          {/each}
        </div>
      {/if}

      <div class="company-stats">
        <div class="stat share-price-stat">
          <span class="label" style="color: {colors.text}cc;">Share Price</span>
          <span class="value share-price-value" style="color: {colors.text};">{currency}{company.value}</span>
        </div>
        <div class="stat shares">
          <span class="label" style="color: {colors.text}cc;">Shares</span>
          <span class="value" style="color: {colors.text};">
            <span class="treasury-count">{treasuryShares > 0 ? treasuryShares : '—'}</span><span class="divider">/</span><span class="share-size">{company.shareSize}</span>
          </span>
        </div>
        <div class="stat revenue-stat">
          <span class="label" style="color: {colors.text}cc;">Revenue</span>
          <span class="value revenue-value" style="color: {colors.text};">{company.lastRevenue > 0 ? `${currency}${company.lastRevenue.toLocaleString()}` : '—'}</span>
        </div>
      </div>

      {#if bond}
        <div
          class="company-loans bond-row"
          title="A bond costs {currency}{BOND.interest} each operating round and takes {currency}{BOND.perShare} off each share in the final score"
          style="border-top-color: {colors.text}20;"
        >
          <span class="loans-label">Bond {currency}{BOND.value}</span>
          <span class="loans-value">{currency}{BOND.interest} each OR</span>
        </div>
      {:else if hasLoans}
        {#if loanState}
          <div
            class="company-loans debt-row {distressed ? 'is-distress' : ''}"
            style="border-top-color: {colors.text}20;"
          >
            <span class="loans-count">
              <span class="loans-label">Loans</span>
              <span class="loan-count">{company.loans}</span>
            </span>
            <span class="loans-amount">
              {#if distressed}<span class="loan-alert" aria-hidden="true">!</span>{/if}
              {#if loanDue !== null}
                {currency}{loanDue.toLocaleString()}<span class="loans-due">{loanDueIsNext ? '/OR next' : 'due'}</span>
              {:else}
                —
              {/if}
            </span>
            <span class="loans-compact">
              {#if distressed}<span class="loan-alert" aria-hidden="true">!</span>{/if}
              {company.loans}L{#if loanDue !== null} · {currency}{loanDue.toLocaleString()}{/if}{#if loanDueIsNext}<span class="loans-due">/next</span>{:else if loanDue !== null}<span class="loans-due">/OR</span>{/if}
            </span>
          </div>
        {:else}
          <div class="company-loans" style="border-top-color: {colors.text}20;">
            <span class="loans-label" style="color: {colors.text}cc;">Loans:</span>
            <span class="loans-value" style="color: {colors.text};">
              <span class="loan-count">{company.loans}</span>
              {#if interestAmount !== null && interestAmount > 0}
                <span class="loans-sep">·</span>
                <span class="loan-interest">Interest due {currency}{interestAmount.toLocaleString()}</span>
              {/if}
            </span>
          </div>
        {/if}
      {/if}
      {#if company.tokensDue}
        <div class="company-loans" style="border-top-color: {colors.text}20;">
          <span class="loans-label" style="color: {colors.text}cc;">Tokens due:</span>
          <span class="loans-value" style="color: {colors.text};">{currency}{company.tokensDue.toLocaleString()}</span>
        </div>
      {/if}
      </div>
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
    font-size: 0.56rem;
    font-weight: 700;
    letter-spacing: 0.6px;
    text-transform: uppercase;
    color: #a7b3b9;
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

  .company-card {
    /* Flex column so a card that is stretched by the ladder centres its content
       instead of leaving a pad of empty space at the bottom. */
    display: flex;
    flex-direction: column;
    justify-content: center;
    /* Lets a card react to its own width (dense cards on small desktops are
       narrower than the type scale assumes). */
    container-type: inline-size;
    background: white;
    border-radius: 10px;
    padding: 0.8rem 0.95rem 0.7rem;
    box-shadow: 0 2px 4px rgba(0, 0, 0, 0.1);
    border-left: 4px solid rgba(0, 0, 0, 0.2);
    transition: transform 0.1s ease, box-shadow 0.1s ease;
    min-width: 0;
  }

  .company-card:hover {
    transform: translateY(-1px);
    box-shadow: 0 4px 8px rgba(0, 0, 0, 0.15);
  }

  /* Phase E status styling */
  .company-card.is-red {
    border: 2px solid #c0392b;
    border-left: 6px solid #c0392b;
    box-shadow: 0 2px 10px rgba(192, 57, 43, 0.28);
  }

  .company-card.is-liquidated {
    filter: grayscale(0.9);
    opacity: 0.55;
    border-left-style: dashed;
  }

  .company-card.is-liquidated:hover {
    transform: none;
    opacity: 0.75;
  }

  /* The operating corporation: a crisp gold ring plus a soft glow.
     `outline` hugs the border box on all four sides — including across the
     4px color strip — and follows the border radius, which the old inset
     shadow did not: it clipped against the strip and read as a detached,
     asymmetric outline. The outline also paints above the card's content, so
     the compact debt pill's 2px overflow cannot break the ring. The grid
     keeps its overflow visible so the ring paints into the tile gap instead
     of being clipped at the tile edge. */
  .company-card.is-active {
    box-shadow: 0 0 14px 2px rgba(255, 193, 7, 0.45);
    outline: 3px solid #ffd54a;
    outline-offset: 0;
    z-index: 1;
  }

  /* Flash highlight (triggered by clicking a matching log entry) */
  @keyframes card-flash {
    0%, 100% {
      box-shadow: 0 2px 4px rgba(0, 0, 0, 0.1);
    }
    40% {
      box-shadow: 0 0 0 4px rgba(52, 152, 219, 0.65);
    }
  }

  .card-flash {
    animation: card-flash 1.2s ease-in-out 2;
  }

  .company-header {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.5rem;
    margin-bottom: 0.4rem;
    padding-bottom: 0.35rem;
    border-bottom: 2px solid;
  }

  .company-title {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    min-width: 0;
  }

  /* A queued card carries one more item in the title row; tighten the gaps
     slightly so the ticker never ellipsizes on a narrow full-tier card
     (1600px, ACTIVE word shown) just because the position badge is there. */
  .company-card.has-queue .company-title {
    gap: 0.26rem;
  }

  .company-name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 1.55rem;
    font-weight: 800;
    letter-spacing: -0.2px;
  }

  .status-tag {
    font-size: 0.6rem;
    font-weight: 800;
    letter-spacing: 0.75px;
    text-transform: uppercase;
    padding: 0.12rem 0.35rem;
    border-radius: 4px;
    border: 1px solid currentColor;
    white-space: nowrap;
  }

  /* Red-zone / liquidated tags sit on the company color, so tint the backdrop only. */
  .status-tag.status-red {
    background: rgba(192, 57, 43, 0.9);
    color: #fff !important;
    border-color: transparent;
  }

  .status-tag.status-liquidated {
    background: rgba(0, 0, 0, 0.35);
    color: #fff !important;
    border-color: transparent;
  }

  /* Operating-round markers. The gold inset ring + glow is the
     across-the-room signal; the tag names it up close. */
  .turn-tag {
    display: inline-flex;
    align-items: center;
    gap: 0.15rem;
    flex-shrink: 0;
    padding: 0.1rem 0.3rem;
    border-radius: 4px;
    font-size: 0.56rem;
    font-weight: 900;
    letter-spacing: 0.6px;
    line-height: 1;
    text-transform: uppercase;
    white-space: nowrap;
  }

  .active-tag {
    background: #ffd54a;
    color: #241c00;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.28);
  }

  /* Done turn signal: the tile keeps its full colors (user rule — no dimming);
     the tag itself is the only accent on the card. The dimmed-chip treatment
     lives on the stock track (MarketPanel). */
  .done-tag {
    background: rgba(0, 0, 0, 0.42);
    color: #fff;
  }

  .turn-check {
    font-size: 0.62rem;
    line-height: 1;
  }

  .turn-glyph {
    font-size: 0.62rem;
    line-height: 1;
  }

  /* Operating-order badge (#1, #2, …). The number is the point, so it is set
     larger than the ACTIVE/DONE tags, in tabular figures, on a dark pill that
     holds contrast on every card color. Neutral ink on purpose: gold stays
     the "operating now" signal and the two never read as the same thing. */
  .queue-tag {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    min-width: 1.5em;
    padding: 0.12rem 0.28rem;
    border-radius: 4px;
    background: rgba(14, 21, 28, 0.82);
    color: #fff;
    box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.45);
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 0.9rem;
    font-weight: 900;
    letter-spacing: -0.2px;
    line-height: 1;
    white-space: nowrap;
  }

  /* One badge per card: beside the ticker while there is room for it, on the
     meta line on the narrowest cards (see the container query below). */
  .queue-tag.tag-meta {
    display: none;
  }

  .header-cash {
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 1.45rem;
    font-weight: 800;
    flex-shrink: 0;
    white-space: nowrap;
  }

  .header-cash .cash-value,
  .header-cash .plus,
  .header-cash .income-value,
  .header-cash .per-turn {
    color: inherit;
  }

  /* President / security meta row */
  .company-meta {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
    margin-bottom: 0.4rem;
  }

  .meta-chip {
    display: inline-flex;
    align-items: center;
    gap: 0.28rem;
    font-size: 0.68rem;
    font-weight: 600;
    line-height: 1;
    padding: 0.18rem 0.4rem;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.88);
    color: #2c3e50;
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.18);
    max-width: 100%;
  }

  .president-name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .president-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    flex-shrink: 0;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.25);
  }

  .chip-icon {
    font-size: 0.8rem;
    line-height: 1;
  }

  .is-secure {
    color: #1e7b46;
    background: rgba(232, 250, 239, 0.95);
  }

  .is-unsecured {
    color: #9a5b00;
    background: rgba(255, 246, 224, 0.95);
  }

  .par-chip {
    color: #1d5c8a;
    background: rgba(255, 255, 255, 0.94);
  }

  /* 1849 and 1862: what is special about this company. */
  .flag-chip {
    flex-shrink: 0;
    font-weight: 700;
    white-space: nowrap;
  }

  .flag-trainless,
  .flag-receivership {
    background: #ffe2b8;
    color: #6b3a08;
  }

  .flag-etoken {
    background: #fff3b0;
    color: #54460a;
  }

  .companies[data-density='slim'] .company-meta,
  .companies[data-density='dense'] .company-meta {
    min-width: 0;
  }

  .companies[data-density='slim'] .company-meta:has(.flag-chip),
  .companies[data-density='dense'] .company-meta:has(.flag-chip) {
    flex-wrap: nowrap;
  }

  .company-meta:has(.flag-chip) .president-chip {
    min-width: 0;
  }

  .sign-legend {
    float: left;
    letter-spacing: 0.2px;
    text-transform: none;
    color: #6d7b82;
  }

  .par-label {
    font-size: 0.6rem;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    opacity: 0.85;
  }

  .par-value {
    font-family: 'SF Mono', Monaco, monospace;
    font-weight: 700;
  }

  .company-stats {
    display: grid;
    grid-template-columns: 1fr 1fr 1fr;
    gap: 0.6rem;
    align-items: start;
  }

  .stat {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .stat .label {
    font-size: 0.68rem;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    margin-bottom: 0.1rem;
    opacity: 0.85;
    white-space: nowrap;
  }

  .stat .value {
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-weight: 700;
    white-space: nowrap;
  }

  .stat.share-price-stat .share-price-value {
    font-size: 1.4rem;
    font-weight: 800;
  }

  .stat.shares .value {
    font-size: 1.3rem;
  }

  .treasury-count {
    font-weight: 800;
  }

  .divider {
    opacity: 0.4;
    margin: 0 0.1em;
  }

  .share-size {
    opacity: 0.8;
  }

  .stat.revenue-stat .revenue-value {
    font-size: 1.3rem;
  }

  /* Loans row: readable numbers, not pips — `LOANS 3` left, `$45 DUE` right.
     Both sides are ≥1rem so the wall display can read them from a distance. */
  .company-loans {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.6rem;
    margin-top: 0.45rem;
    padding-top: 0.35rem;
    border-top: 1px solid;
  }

  .loans-count {
    display: inline-flex;
    align-items: baseline;
    gap: 0.3rem;
    min-width: 0;
  }

  .loans-label {
    font-size: 0.68rem;
    font-weight: 800;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    opacity: 0.85;
  }

  .loan-count {
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 1.05rem;
    font-weight: 800;
    line-height: 1;
  }

  .loans-amount {
    display: inline-flex;
    align-items: baseline;
    gap: 0.2rem;
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 1.05rem;
    font-weight: 800;
    white-space: nowrap;
    flex-shrink: 0;
  }

  .loans-due {
    font-size: 0.58rem;
    font-weight: 700;
    letter-spacing: 0.3px;
    text-transform: uppercase;
    opacity: 0.78;
  }

  /* Compact fallback for slim/dense cards: `3L · $125` in text, never a pip
     strip and never without the amount. */
  .loans-compact {
    display: none;
    align-items: baseline;
    gap: 0.12rem;
    padding: 0.02rem 0.28rem;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.9);
    color: #3a2f0a;
    font-family: 'SF Mono', Monaco, monospace;
    font-variant-numeric: tabular-nums;
    font-size: 0.64rem;
    font-weight: 800;
    white-space: nowrap;
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.16);
  }

  .loan-alert {
    font-weight: 900;
    color: #c0392b;
  }

  /* Distress: cash cannot cover the interest that is due now. */
  .debt-row.is-distress {
    border-top-color: #c0392b !important;
  }

  .debt-row.is-distress .loans-amount {
    background: #c0392b;
    color: #fff;
    padding: 0.02rem 0.3rem;
    border-radius: 4px;
  }

  .debt-row.is-distress .loans-compact {
    background: #c0392b;
    color: #fff;
  }

  .debt-row.is-distress .loan-alert {
    color: #fff;
  }

  /* Legacy row (payloads without loanState) keeps the original typography. */
  .loans-value {
    font-family: 'SF Mono', Monaco, monospace;
    font-weight: 700;
    font-size: 0.85rem;
    text-align: right;
    white-space: nowrap;
  }

  .loans-sep {
    opacity: 0.45;
    margin: 0 0.15rem;
  }

  .loan-interest {
    font-weight: 600;
    opacity: 0.9;
  }

  /* A narrow desktop column still has to hold three stats side by side. */
  @media (max-width: 1500px) {
    .companies[data-density='full'] .stat.share-price-stat .share-price-value,
    .companies[data-density='full'] .stat.revenue-stat .revenue-value {
      font-size: 1.18rem;
    }

    .companies[data-density='full'] .stat.shares .value {
      font-size: 1.1rem;
    }
  }

  /* ── compact cards (7+ corporations) ─────────────────────────────────── */
  .companies[data-density='compact'] {
    gap: 0.45rem;
  }

  .companies[data-density='compact'] .company-card {
    padding: 0.45rem 0.62rem 0.4rem;
  }

  .companies[data-density='compact'] .company-header {
    margin-bottom: 0.25rem;
    padding-bottom: 0.2rem;
  }

  .companies[data-density='compact'] .company-name {
    font-size: 1.15rem;
  }

  .companies[data-density='compact'] .header-cash {
    font-size: 1.1rem;
  }

  .companies[data-density='compact'] .company-meta {
    gap: 0.2rem;
    margin-bottom: 0.25rem;
  }

  .companies[data-density='compact'] .meta-chip {
    font-size: 0.6rem;
    padding: 0.1rem 0.32rem;
    gap: 0.2rem;
  }

  .companies[data-density='compact'] .stat .label {
    font-size: 0.56rem;
    margin-bottom: 0;
  }

  .companies[data-density='compact'] .stat.share-price-stat .share-price-value,
  .companies[data-density='compact'] .stat.revenue-stat .revenue-value {
    font-size: 1.02rem;
  }

  .companies[data-density='compact'] .stat.shares .value {
    font-size: 0.98rem;
  }

  .companies[data-density='compact'] .company-loans {
    margin-top: 0.2rem;
    padding-top: 0.15rem;
  }

  .companies[data-density='compact'] .loans-label,
  .companies[data-density='compact'] .loans-value {
    font-size: 0.66rem;
  }

  .companies[data-density='compact'] .status-tag {
    font-size: 0.52rem;
    padding: 0.06rem 0.24rem;
  }

  .companies[data-density='compact'] .turn-tag {
    font-size: 0.52rem;
    padding: 0.08rem 0.26rem;
    letter-spacing: 0.4px;
  }

  .companies[data-density='compact'] .queue-tag {
    font-size: 0.82rem;
    padding: 0.09rem 0.24rem;
  }

  /* ── slim cards (mid-game: 15+ corporations in a half-height tile) ────── */
  .companies[data-density='slim'] {
    gap: 5px;
  }

  .companies[data-density='slim'] .company-card {
    padding: 0.3rem 0.5rem 0.26rem;
    border-left-width: 3px;
  }

  .companies[data-density='slim'] .company-header {
    margin-bottom: 0.1rem;
    padding-bottom: 0.08rem;
    border-bottom-width: 1px;
  }

  .companies[data-density='slim'] .company-name {
    font-size: 1.02rem;
  }

  .companies[data-density='slim'] .header-cash {
    font-size: 1rem;
  }

  /* Slim keeps the president's name (control at a glance) but drops the
     security/par chips — both are on the rules footer / the market tile. */
  .companies[data-density='slim'] .company-meta {
    gap: 0.15rem;
    margin-bottom: 0.1rem;
  }

  .companies[data-density='slim'] .meta-chip:not(.president-chip, .flag-chip) {
    display: none;
  }

  .companies[data-density='slim'] .meta-chip {
    font-size: 0.64rem;
    padding: 0.05rem 0.26rem;
    gap: 0.18rem;
  }

  .companies[data-density='slim'] .president-dot {
    width: 7px;
    height: 7px;
  }

  .companies[data-density='slim'] .company-stats {
    gap: 0.3rem;
  }

  /* Values only: the one-line legend above the grid carries the labels. */
  .companies[data-density='slim'] .stat .label {
    display: none;
  }

  .companies[data-density='slim'] .stat .value,
  .companies[data-density='slim'] .stat.revenue-stat .revenue-value,
  .companies[data-density='slim'] .stat.shares .value {
    font-size: 0.9rem;
  }

  .companies[data-density='slim'] .stat.share-price-stat .share-price-value {
    font-size: 1rem;
  }

  .companies[data-density='slim'] .company-loans {
    margin-top: 0.1rem;
    padding-top: 0.08rem;
  }

  .companies[data-density='slim'] .loans-label,
  .companies[data-density='slim'] .loans-value {
    font-size: 0.58rem;
    letter-spacing: 0;
  }

  .companies[data-density='slim'] .status-tag {
    display: none;
  }

  .companies[data-density='slim'] .turn-tag {
    font-size: 0.48rem;
    padding: 0.06rem 0.22rem;
    letter-spacing: 0.3px;
    gap: 0.12rem;
  }

  .companies[data-density='slim'] .queue-tag {
    font-size: 0.76rem;
    padding: 0.07rem 0.22rem;
  }

  /* ── dense cards (last resort: many corporations in a short tile) ─────── */
  .companies[data-density='dense'] {
    gap: 0.35rem;
  }

  /* A dense card must hold name + cash, the president chip, the three values
     and the debt row in its tier minimum (60px) — the paddings are shaved to
     a measured fit so a loan-line card never clips top and bottom on a short
     laptop (1366×768 puts 4 rows in a ~290px tile). */
  .companies[data-density='dense'] .company-card {
    padding: 0.22rem 0.45rem 0.16rem;
    border-left-width: 3px;
  }

  .companies[data-density='dense'] .company-header {
    margin-bottom: 0.06rem;
    padding-bottom: 0.06rem;
    border-bottom-width: 1px;
    /* Tighter lines keep name + cash rows inside the 60px tier minimum on a
       4-row laptop tile — normal leading overflows the box by a couple of
       pixels and clips the card's top and bottom. */
    line-height: 1.15;
  }

  .companies[data-density='dense'] .company-name {
    font-size: 1rem;
  }

  .companies[data-density='dense'] .header-cash {
    font-size: 0.98rem;
  }

  /* Dense cards keep only the president: the colour dot is how you read
     ownership at a glance, everything else in the meta row is redundant with
     the rules footer or the market. */
  .companies[data-density='dense'] .company-meta {
    gap: 0.15rem;
    margin-bottom: 0.08rem;
  }

  .companies[data-density='dense'] .meta-chip:not(.president-chip, .flag-chip) {
    display: none;
  }

  .companies[data-density='dense'] .meta-chip {
    font-size: 0.6rem;
    padding: 0.05rem 0.25rem;
    gap: 0.15rem;
  }

  .companies[data-density='dense'] .president-dot {
    width: 7px;
    height: 7px;
  }

  .companies[data-density='dense'] .company-stats {
    gap: 0.25rem;
    line-height: 1.15;
  }

  /* Dense cards drop the per-card labels: the one-line legend above the grid
     explains the value order, so the numbers stay at a readable 1rem. */
  .companies[data-density='dense'] .stat .label {
    display: none;
  }

  .companies[data-density='dense'] .stat .value,
  .companies[data-density='dense'] .stat.share-price-stat .share-price-value,
  .companies[data-density='dense'] .stat.revenue-stat .revenue-value,
  .companies[data-density='dense'] .stat.shares .value {
    font-size: 0.92rem;
  }

  .companies[data-density='dense'] .company-loans {
    margin-top: 0.06rem;
    padding-top: 0.06rem;
    line-height: 1.1;
  }

  .companies[data-density='dense'] .loans-label,
  .companies[data-density='dense'] .loans-value {
    font-size: 0.6rem;
    letter-spacing: 0;
  }

  .companies[data-density='dense'] .status-tag {
    display: none;
  }

  .companies[data-density='dense'] .turn-tag {
    font-size: 0.5rem;
    padding: 0.05rem 0.16rem;
    letter-spacing: 0;
    gap: 0;
  }

  .companies[data-density='dense'] .queue-tag {
    font-size: 0.68rem;
    padding: 0.05rem 0.18rem;
    min-width: 1.45em;
  }

  .companies[data-density='dense'] .turn-word {
    display: none;
  }

  .companies[data-density='dense'] .turn-glyph {
    font-size: 0.6rem;
  }

  /* Narrow *full* cards (a three-across centre column on a 1600px screen):
     tighten the stat labels and the loans line instead of dropping to two
     columns, so the market keeps the height. */
  @container (max-width: 252px) {
    .companies[data-density='full'] .stat .label {
      font-size: 0.58rem;
      letter-spacing: 0.3px;
    }

    .companies[data-density='full'] .loans-value {
      font-size: 0.72rem;
    }

    .companies[data-density='full'] .loans-label {
      font-size: 0.6rem;
    }
  }

  /* Narrowest cards (slim/dense): one type step down instead of letting a stat
     or the debt row overflow. The pips give way to a compact count+amount pill
     — the amount must never disappear. */
  @container (max-width: 185px) {
    /* At these widths the ticker + position badge + turn tag + cash no longer
       share one line without ellipsizing the ticker, so the badge moves to the
       meta line directly underneath instead of shrinking below legibility. */
    .queue-tag.tag-inline {
      display: none;
    }

    .queue-tag.tag-meta {
      display: inline-flex;
      font-size: 0.68rem;
      min-width: 1.4em;
      padding: 0.03rem 0.16rem;
    }

    .companies[data-density='dense'] .stat .value,
    .companies[data-density='dense'] .stat.share-price-stat .share-price-value,
    .companies[data-density='dense'] .stat.revenue-stat .revenue-value,
    .companies[data-density='dense'] .stat.shares .value {
      font-size: 0.8rem;
    }

    .companies[data-density='dense'] .loans-label,
    .companies[data-density='dense'] .loans-value {
      font-size: 0.5rem;
    }

    /* Legacy payloads still drop the long interest tail here; loanState rows
       switch to the compact pill instead. */
    .companies[data-density='dense'] .loans-sep,
    .companies[data-density='dense'] .loan-interest {
      display: none;
    }

    .debt-row .loans-count,
    .debt-row .loans-amount {
      display: none;
    }

    /* Text pill, not pips: `3L · $125` stays readable and keeps the amount. */
    .debt-row .loans-compact {
      display: inline-flex;
      align-items: center;
      padding: 0.01rem 0.24rem;
      font-size: 0.62rem;
    }

    .companies[data-density='dense'] .debt-row .loans-compact {
      font-size: 0.56rem;
      padding: 0.01rem 0.18rem;
    }

    .debt-row .loans-compact .loans-due {
      font-size: 0.5rem;
    }

    .debt-row {
      justify-content: flex-start;
      gap: 0.3rem;
      margin-top: 0;
      padding-top: 0.02rem;
    }

    .companies[data-density='dense'] .company-card {
      padding-top: 0.1rem;
      padding-bottom: 0.1rem;
    }

    .companies[data-density='dense'] .company-header {
      margin-bottom: 0.02rem;
    }

    .companies[data-density='dense'] .company-meta {
      margin-bottom: 0.04rem;
    }
  }
</style>
