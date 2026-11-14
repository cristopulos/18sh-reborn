<script lang="ts">
  import { gameState } from '../stores';
  import type { DraftPrivateCard } from '../types';

  /**
   * 1846 private draft (presentational).
   *
   * Rendered only when the rules profile enables the `draft` feature and the
   * payload carries draft state. Two shapes are accepted:
   *  - planned summary `draftState: { available, takenBy }`, and
   *  - the engine's `draft: { visible, deck, order, turnIndex }`.
   * No commands are wired here — the backend lane drives the snake order.
   */

  let currency = $derived($gameState?.currency ?? '$');

  let summary = $derived($gameState?.draftState ?? null);
  let engine = $derived($gameState?.draft ?? null);

  interface DraftCard {
    id: string;
    name: string;
    face: number;
    income: number;
  }

  function fromSummary(): DraftCard[] {
    const list = summary?.available;
    if (!Array.isArray(list)) return [];
    return list
      .filter((card) => !!card && typeof card.id === 'string')
      .map((card) => ({
        id: card.id,
        name: typeof card.name === 'string' && card.name.trim() ? card.name : card.id,
        face: typeof card.face === 'number' ? card.face : 0,
        income: typeof card.income === 'number' ? card.income : 0,
      }));
  }

  function fromEngine(): DraftCard[] {
    const list = engine?.visible;
    if (!Array.isArray(list)) return [];
    return list.map((card: DraftPrivateCard, index) => {
      const id = card.name ?? card.fullName ?? `card-${index + 1}`;
      return {
        id,
        name: card.fullName?.trim() ? card.fullName : id,
        face: typeof card.faceValue === 'number' ? card.faceValue : 0,
        income: typeof card.revenue === 'number' ? card.revenue : 0,
      };
    });
  }

  let cards = $derived(summary ? fromSummary() : fromEngine());

  let takenBy = $derived.by((): Array<[string, string]> => {
    const map = summary?.takenBy;
    if (!map || typeof map !== 'object') return [];
    return Object.entries(map)
      .filter((entry): entry is [string, string] => typeof entry[1] === 'string')
      .sort((a, b) => a[0].localeCompare(b[0]));
  });

  let totalCount = $derived(cards.length + takenBy.length);

  // Whose pick it is, when the engine reports the draft order.
  let currentPicker = $derived.by((): string => {
    const order = engine?.order;
    const turn = engine?.turnIndex;
    if (!Array.isArray(order) || order.length === 0 || typeof turn !== 'number') return '';
    return order[turn % order.length] ?? '';
  });

  let progressLabel = $derived(
    takenBy.length > 0
      ? `${takenBy.length}/${totalCount} drafted`
      : `${cards.length} face up`
  );

  let hasDraft = $derived(cards.length > 0 || takenBy.length > 0);
</script>

{#if hasDraft}
  <div class="draft-panel">
    <div class="draft-header">
      <div class="draft-title">
        <h3>Private Draft</h3>
        <span class="draft-mode">Snake order</span>
        {#if currentPicker}
          <span class="draft-turn">To pick: <strong>{currentPicker}</strong></span>
        {/if}
      </div>
      <span class="draft-progress" title="Privates drafted / total">{progressLabel}</span>
    </div>

    <div class="draft-grid">
      {#each cards as priv (priv.id)}
        <div class="draft-card is-available" data-private={priv.id}>
          <span class="draft-card-name">{priv.name}</span>
          <span class="draft-card-stats">
            <span class="face">{currency}{priv.face.toLocaleString()}</span>
            <span class="draft-sep">·</span>
            <span class="income" title="Income paid to the owner each operating round">
              {currency}{priv.income.toLocaleString()}<span class="per-turn">/t</span>
            </span>
          </span>
        </div>
      {/each}

      {#if cards.length === 0}
        <p class="draft-empty">All privates have been drafted.</p>
      {/if}
    </div>

    {#if takenBy.length > 0}
      <div class="draft-taken">
        <span class="taken-label">Taken by</span>
        {#each takenBy as [id, player] (id)}
          <span class="taken-chip" data-private={id}>
            <span class="taken-id">{id}</span>
            <span class="taken-arrow" aria-hidden="true">→</span>
            <span class="taken-player">{player}</span>
          </span>
        {/each}
      </div>
    {/if}
  </div>
{/if}

<style>
  .draft-panel {
    background: white;
    border-radius: 12px;
    padding: 1rem;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .draft-header {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.75rem;
    flex-wrap: wrap;
    padding-bottom: 0.6rem;
    border-bottom: 2px solid #e9ecef;
  }

  .draft-title {
    display: flex;
    align-items: baseline;
    gap: 0.6rem;
    flex-wrap: wrap;
  }

  .draft-title h3 {
    margin: 0;
    font-size: 1.15rem;
    font-weight: 800;
    color: #2c3e50;
  }

  .draft-mode {
    font-size: 0.66rem;
    font-weight: 700;
    letter-spacing: 1px;
    text-transform: uppercase;
    color: #7f8c8d;
  }

  .draft-turn {
    font-size: 0.78rem;
    color: #5b3f7a;
  }

  .draft-turn strong {
    font-weight: 700;
  }

  .draft-progress {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.72rem;
    font-weight: 700;
    color: #6c4b8e;
    background: rgba(155, 89, 182, 0.12);
    padding: 0.2rem 0.5rem;
    border-radius: 4px;
    white-space: nowrap;
  }

  .draft-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(170px, 1fr));
    gap: 0.6rem;
  }

  .draft-card {
    border: 1px solid #e3e8ec;
    border-left: 4px solid #9b59b6;
    border-radius: 8px;
    background: #fbfafd;
    padding: 0.55rem 0.7rem;
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
  }

  .draft-card-name {
    font-size: 0.95rem;
    font-weight: 700;
    color: #2c3e50;
  }

  .draft-card-stats {
    display: inline-flex;
    align-items: baseline;
    gap: 0.3rem;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.8rem;
    color: #5a6a5c;
  }

  .face {
    font-weight: 700;
    color: #2c3e50;
  }

  .draft-sep {
    opacity: 0.4;
  }

  .income {
    color: #1e7b46;
    font-weight: 600;
  }

  .per-turn {
    font-size: 0.68rem;
    opacity: 0.75;
  }

  .draft-empty {
    grid-column: 1 / -1;
    margin: 0;
    padding: 0.75rem 0.25rem;
    color: #7f8c8d;
    font-style: italic;
    font-size: 0.85rem;
  }

  .draft-taken {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.35rem;
    padding-top: 0.35rem;
    border-top: 1px solid #edf0f2;
  }

  .taken-label {
    font-size: 0.66rem;
    font-weight: 700;
    letter-spacing: 0.8px;
    text-transform: uppercase;
    color: #95a5a6;
    margin-right: 0.15rem;
  }

  .taken-chip {
    display: inline-flex;
    align-items: center;
    gap: 0.28rem;
    padding: 0.12rem 0.45rem;
    border-radius: 999px;
    background: rgba(155, 89, 182, 0.1);
    border: 1px solid rgba(155, 89, 182, 0.25);
    font-size: 0.7rem;
    font-weight: 600;
    color: #5b3f7a;
  }

  .taken-id {
    font-family: 'SF Mono', Monaco, monospace;
    font-weight: 700;
  }

  .taken-arrow {
    opacity: 0.5;
  }

  @media (max-width: 600px) {
    .draft-panel {
      padding: 0.7rem 0.75rem;
    }

    .draft-grid {
      grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
      gap: 0.45rem;
    }

    .draft-title h3 {
      font-size: 1rem;
    }

    .draft-card-name {
      font-size: 0.88rem;
    }

    .draft-card-stats {
      font-size: 0.74rem;
    }
  }
</style>
