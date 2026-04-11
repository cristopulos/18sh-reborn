<script lang="ts">
  import { gameState } from '../stores';
  import type { Company } from '../types';
  import { getCompanyColor, getDefaultColors, type CompanyColorEntry } from '../companyColors';

  interface CompanyDisplay {
    name: string;
    company: Company;
    treasuryShares: number;
    colors: CompanyColorEntry;
  }

  let companies = $derived.by(() => {
    const state = $gameState;
    if (!state) return [];

    const variant = state.gameVariant || '1846';

    return Object.entries(state.companies).map(([name, company]) => {
      // Calculate treasury shares: sum of all shares owned by this company
      const treasuryShares = state.shares
        .filter(share => share.owner === name && share.company === name)
        .reduce((sum, share) => sum + share.count, 0);
      
      // Get company colors based on game variant
      const colors = getCompanyColor(variant, name) || getDefaultColors();
      
      return {
        name,
        company,
        treasuryShares,
        colors
      };
    });
  });

  let currency = $derived($gameState?.currency ?? '$');
</script>

<div class="company-grid">
  <h2>Companies</h2>

  <div class="companies">
    {#each companies as { name, company, treasuryShares, colors }}
      <div 
        class="company-card" 
        style="background-color: {colors.background}; color: {colors.text};"
      >
        <div class="company-header" style="border-bottom-color: {colors.text}20;">
          <span class="company-name" style="color: {colors.text};">{name}</span>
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

  .company-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 1rem;
    padding-bottom: 0.75rem;
    border-bottom: 2px solid;
  }

  .company-name {
    font-size: 1.5rem;
    font-weight: bold;
  }

  .header-cash {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 1.5rem;
    font-weight: 700;
  }

  .header-cash .cash-value,
  .header-cash .plus,
  .header-cash .income-value,
  .header-cash .per-turn {
    color: inherit;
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
</style>
