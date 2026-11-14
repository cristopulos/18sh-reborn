<script lang="ts">
  import { gameState, highlightTarget } from '../stores';
  import type { Company } from '../types';
  import { resolveCompanyColors, type CompanyColorEntry } from '../companyColors';
  import { formatMarketPrice, marketCurrency } from '../rulesProfile';

  interface CompanyDisplay {
    name: string;
    company: Company;
    treasuryShares: number;
    colors: CompanyColorEntry;
    presidentColor: string;
    status: '' | 'RED' | 'LIQUIDATED';
    interestAmount: number | null;
  }

  let companies = $derived.by((): CompanyDisplay[] => {
    const state = $gameState;
    if (!state) return [];

    const variant = state.gameVariant || '1846';

    return Object.entries(state.companies).map(([name, company]) => {
      // Calculate treasury shares: sum of all shares owned by this company
      const treasuryShares = state.shares
        .filter(share => share.owner === name && share.company === name)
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

      return {
        name,
        company,
        treasuryShares,
        colors,
        presidentColor,
        status,
        interestAmount
      };
    });
  });

  let currency = $derived($gameState?.currency ?? '$');

  // Per-variant currency suffix from the rules profile (100¥). Absent → par
  // keeps the state-currency prefix it has always used.
  let priceSuffix = $derived(marketCurrency($gameState?.rulesProfile));

  function parPrice(par: number): string {
    return priceSuffix
      ? formatMarketPrice(par, priceSuffix)
      : `${currency}${par.toLocaleString()}`;
  }

  // Phase F: capitalization wording follows the resolved rules profile.
  interface FloatHint {
    label: string;
    title: string;
  }

  let floatHint = $derived.by((): FloatHint | null => {
    switch ($gameState?.rulesProfile?.floatMode) {
      case 'full':
        return {
          label: 'Full cap',
          title: 'Full capitalization — floats at 60% sold; the treasury receives 10× par at float',
        };
      case 'incremental':
        return {
          label: 'Incremental',
          title: 'Incremental capitalization — floats at 60% sold; treasury shares are issued as they are bought',
        };
      default:
        return null;
    }
  });

  let highlightedCompany = $derived(
    $highlightTarget?.kind === 'company' ? $highlightTarget.name : ''
  );
</script>

<div class="company-grid">
  <h2>Companies</h2>

  <div class="companies">
    {#each companies as { name, company, treasuryShares, colors, presidentColor, status, interestAmount }}
      {@const hasPresident = !!company.president}
      {@const secureKnown = typeof company.secure === 'boolean'}
      {@const hasLoans = typeof company.loans === 'number' && company.loans > 0}
      {@const hasPar = typeof company.par === 'number' && company.par > 0}
      {@const hasMeta = hasPresident || secureKnown || hasPar || floatHint !== null}
      <div
        class="company-card {highlightedCompany === name ? 'card-flash' : ''} {status === 'RED' ? 'is-red' : ''} {status === 'LIQUIDATED' ? 'is-liquidated' : ''}"
        style="background-color: {colors.background}; color: {colors.text};"
      >
        <div class="company-header" style="border-bottom-color: {colors.text}20;">
          <span class="company-title">
            <span class="company-name" style="color: {colors.text};">{name}</span>
            {#if status}
              <span class="status-tag status-{status.toLowerCase()}" style="color: {colors.text};">
                {status === 'RED' ? 'RED ZONE' : 'LIQUIDATED'}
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
                <span class="income-value">{company.income.toLocaleString()}{currency}</span><span class="per-turn">/t</span>
              {/if}
            {/if}
          </span>
        </div>

        {#if hasMeta}
          <div class="company-meta">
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
            {#if hasPar}
              <span class="meta-chip par-chip" title="IPO par price — the company started on this market cell">
                <span class="par-label">Par</span>
                <span class="par-value">{parPrice(company.par ?? 0)}</span>
              </span>
            {/if}
            {#if floatHint}
              <span class="meta-chip float-chip" title={floatHint.title}>{floatHint.label}</span>
            {/if}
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
              <span class="treasury-count">{treasuryShares > 0 ? treasuryShares : '—'}</span>
              <span class="divider">/</span>
              <span class="share-size">{company.shareSize}</span>
            </span>
          </div>
          <div class="stat revenue-stat">
            <span class="label" style="color: {colors.text}cc;">Revenue</span>
            <span class="value revenue-value" style="color: {colors.text};">{company.lastRevenue > 0 ? `${currency}${company.lastRevenue.toLocaleString()}` : '—'}</span>
          </div>
        </div>

        {#if hasLoans}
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
      </div>
    {/each}
  </div>
</div>

<style>
  .company-grid {
    padding: 1.25rem;
  }

  h2 {
    margin: 0 0 1rem 0;
    color: #333;
    font-size: 1.4rem;
  }

  .companies {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
    gap: 1rem;
  }

  .company-card {
    background: white;
    border-radius: 8px;
    padding: 1.25rem;
    box-shadow: 0 2px 4px rgba(0, 0, 0, 0.1);
    border-left: 4px solid rgba(0, 0, 0, 0.2);
    transition: transform 0.1s ease, box-shadow 0.1s ease;
  }

  .company-card:hover {
    transform: translateY(-2px);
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
    box-shadow: 0 2px 4px rgba(0, 0, 0, 0.1);
    opacity: 0.75;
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
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 1rem;
    padding-bottom: 0.75rem;
    border-bottom: 2px solid;
  }

  .company-title {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-width: 0;
  }

  .company-name {
    font-size: 1.5rem;
    font-weight: bold;
  }

  .status-tag {
    font-size: 0.65rem;
    font-weight: 800;
    letter-spacing: 0.75px;
    text-transform: uppercase;
    padding: 0.15rem 0.4rem;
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

  .header-cash {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 1.5rem;
    font-weight: 700;
    flex-shrink: 0;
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
    gap: 0.4rem;
    margin: -0.25rem 0 0.85rem;
  }

  .meta-chip {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    font-size: 0.78rem;
    font-weight: 600;
    line-height: 1;
    padding: 0.3rem 0.55rem;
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
    width: 9px;
    height: 9px;
    border-radius: 50%;
    flex-shrink: 0;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.25);
  }

  .chip-icon {
    font-size: 0.85rem;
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

  /* Phase F: par price + capitalization wording (opaque so they stay legible on
     any company background, including payload-assigned colors) */
  .par-chip {
    color: #1d5c8a;
    background: rgba(255, 255, 255, 0.94);
  }

  .par-label {
    font-size: 0.66rem;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    opacity: 0.85;
  }

  .par-value {
    font-family: 'SF Mono', Monaco, monospace;
    font-weight: 700;
  }

  .float-chip {
    color: #4f5b60;
    background: rgba(255, 255, 255, 0.82);
    font-weight: 600;
  }

  .company-stats {
    display: grid;
    grid-template-columns: 1fr 1fr 1fr;
    gap: 1rem;
    align-items: start;
  }

  .stat {
    display: flex;
    flex-direction: column;
  }

  .stat .label {
    font-size: 0.85rem;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    margin-bottom: 0.25rem;
    opacity: 0.8;
  }

  .stat .value {
    font-family: 'SF Mono', Monaco, monospace;
    font-weight: 600;
  }

  /* Share Price - prominent in stats section */
  .stat.share-price-stat .share-price-value {
    font-size: 1.4rem;
    font-weight: 700;
  }

  /* Shares combined - treasury / total */
  .stat.shares .value {
    font-size: 1.3rem;
    font-weight: 600;
  }

  .treasury-count {
    font-weight: 700;
  }

  .divider {
    opacity: 0.4;
  }

  .share-size {
    opacity: 0.8;
  }

  /* Revenue - prominent */
  .stat.revenue-stat .revenue-value {
    font-size: 1.3rem;
    font-weight: 700;
  }

  /* Loans row */
  .company-loans {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.75rem;
    margin-top: 0.9rem;
    padding-top: 0.6rem;
    border-top: 1px solid;
  }

  .loans-label {
    font-size: 0.78rem;
    text-transform: uppercase;
    letter-spacing: 0.5px;
  }

  .loans-value {
    font-family: 'SF Mono', Monaco, monospace;
    font-weight: 700;
    font-size: 0.95rem;
    text-align: right;
  }

  .loans-sep {
    opacity: 0.45;
    margin: 0 0.2rem;
  }

  .loan-interest {
    font-weight: 600;
    opacity: 0.9;
  }

  @media (max-width: 600px) {
    .company-grid {
      padding: 0.75rem;
    }

    .companies {
      grid-template-columns: 1fr;
    }

    .company-card {
      padding: 1rem;
    }

    .company-name {
      font-size: 1.25rem;
    }

    .header-cash {
      font-size: 1.25rem;
    }

    .meta-chip {
      font-size: 0.7rem;
      padding: 0.25rem 0.45rem;
    }
  }
</style>
