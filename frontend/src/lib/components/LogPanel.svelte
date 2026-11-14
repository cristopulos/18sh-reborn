<script lang="ts">
  import { gameState, logEntries, flashHighlight } from '../stores';
  import { getCompanyColor } from '../companyColors';
  import { roundTypeLabel } from '../roundLabel';
  import type { LogEntry } from '../types';

  // Perf cap: render at most this many entries (newest first).
  const MAX_RENDERED = 200;

  let variant = $derived($gameState?.gameVariant || '1846');

  interface LogRow {
    entry: LogEntry;
    separator: boolean;
    label: string;
    time: string;
    dotColor: string;
    kind: 'player' | 'company' | 'system';
  }

  // Backend sends the log newest-last; display newest-first.
  let rows = $derived.by((): LogRow[] => {
    const log = $logEntries;
    const out: LogRow[] = [];
    for (let i = log.length - 1; i >= 0 && out.length < MAX_RENDERED; i--) {
      out.push(toRow(log[i]));
    }
    return out;
  });

  function isRoundBoundary(entry: LogEntry): boolean {
    if (!entry.actor) return true;
    const cmd = (entry.command ?? '').trim().toLowerCase();
    return cmd === 'next sr' || cmd === 'next or' || cmd === 'next ma';
  }

  function roundLabel(entry: LogEntry): string {
    const roundType = (entry.round || $gameState?.round || '').toUpperCase();
    // MA is the 18USA merger/acquisition round — displayed as "M&A", matching the
    // dashboard badge (see lib/roundLabel.ts).
    if (roundType === 'MA') {
      return `${roundTypeLabel('MA')} ${entry.roundNumber}`;
    }
    if (roundType === 'OR') {
      const orNumber = entry.orNumber ?? $gameState?.orNumber ?? 1;
      return `OR ${entry.roundNumber}.${orNumber}`;
    }
    return `${roundTypeLabel(roundType)} ${entry.roundNumber}`;
  }

  function shortTime(raw: string | undefined): string {
    if (!raw) return '';
    // Backend timestamps may be full timestamps; show the last chunk ("15:04" from "2006-01-02 15:04").
    const parts = raw.trim().split(/[\sT]+/);
    return parts[parts.length - 1] ?? raw;
  }

  function dotFor(entry: LogEntry): { color: string; kind: 'player' | 'company' | 'system' } {
    const state = $gameState;
    const actor = entry.actor;
    if (!actor) return { color: 'transparent', kind: 'system' };

    // Player colors come from the state palette.
    const playerColor = state?.players?.[actor]?.color;
    if (playerColor) return { color: playerColor, kind: 'player' };

    // Company variant colors come from the shared color map.
    const companyColor = getCompanyColor(variant, actor);
    if (companyColor) return { color: companyColor.background, kind: 'company' };

    return { color: '#888888', kind: state?.companies?.[actor] ? 'company' : 'system' };
  }

  function toRow(entry: LogEntry): LogRow {
    const separator = isRoundBoundary(entry);
    const dot = separator ? { color: 'transparent', kind: 'system' as const } : dotFor(entry);
    return {
      entry,
      separator,
      label: separator ? `— ${roundLabel(entry)} —` : '',
      time: shortTime(entry.time),
      dotColor: dot.color,
      kind: dot.kind,
    };
  }

  function onEntryClick(row: LogRow): void {
    const actor = row.entry.actor;
    if (!actor || row.separator) return;
    if (row.kind === 'player') {
      flashHighlight('player', actor);
    } else if (row.kind === 'company') {
      flashHighlight('company', actor);
    }
  }

  // Keep the newest entry visible when new events arrive and the user is already at the top.
  let listEl: HTMLDivElement | undefined = $state();
  let lastSeq = 0;
  $effect(() => {
    const newest = $logEntries[$logEntries.length - 1]?.seq ?? 0;
    if (newest !== lastSeq) {
      lastSeq = newest;
      if (listEl && listEl.scrollTop < 24) listEl.scrollTop = 0;
    }
  });
</script>

<div class="log-panel">
  {#if rows.length === 0}
    <div class="log-empty">No events yet.</div>
  {:else}
    <div class="log-entries" bind:this={listEl}>
      {#each rows as row (row.entry.seq)}
        {#if row.separator}
          <div class="log-separator" role="separator">
            <span>{row.label}</span>
          </div>
        {:else}
          <button
            type="button"
            class="log-entry kind-{row.kind}"
            onclick={() => onEntryClick(row)}
            title="Highlight {row.kind === 'company' ? 'company' : 'player'} {row.entry.actor}"
          >
            <span class="entry-dot" style="background-color: {row.dotColor};"></span>
            <span class="entry-time">{row.time}</span>
            <span class="entry-actor">{row.entry.actor}</span>
            <span class="entry-summary">{row.entry.summary}</span>
            {#if row.entry.effects?.length}
              <span class="entry-effects">{row.entry.effects.join(' · ')}</span>
            {/if}
          </button>
        {/if}
      {/each}
    </div>
  {/if}
</div>

<style>
  .log-panel {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
  }

  .log-empty {
    padding: 1rem;
    color: #7f8c8d;
    font-size: 0.95rem;
    text-align: center;
  }

  .log-entries {
    flex: 1;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 0.25rem;
  }

  /* Round boundary separators */
  .log-separator {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    margin: 0.5rem 0.25rem 0.35rem;
    color: #2c3e50;
    font-weight: 700;
    font-size: 0.85rem;
    letter-spacing: 0.5px;
    white-space: nowrap;
    user-select: none;
  }

  .log-separator::before,
  .log-separator::after {
    content: '';
    height: 1px;
    background: #b9c4cc;
    flex: 1;
  }

  .log-separator span {
    flex-shrink: 0;
  }

  /* Log rows */
  .log-entry {
    display: grid;
    grid-template-columns: auto auto minmax(70px, auto) 1fr;
    grid-template-areas:
      'dot time actor summary'
      '. effects effects effects';
    align-items: baseline;
    column-gap: 0.6rem;
    padding: 0.4rem 0.5rem;
    background: transparent;
    border: none;
    border-radius: 6px;
    cursor: pointer;
    text-align: left;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.9rem;
    color: #333;
    width: 100%;
    transition: background-color 0.15s ease;
  }

  .log-entry:hover {
    background: rgba(44, 62, 80, 0.07);
  }

  .log-entry:focus-visible {
    outline: 2px solid #3498db;
    outline-offset: -2px;
  }

  .entry-dot {
    grid-area: dot;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    align-self: center;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.15);
  }

  .entry-time {
    grid-area: time;
    color: #95a5a6;
    font-size: 0.8rem;
    white-space: nowrap;
  }

  .entry-actor {
    grid-area: actor;
    font-weight: 700;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .kind-player .entry-actor {
    color: #2c3e50;
  }

  .kind-company .entry-actor {
    color: #5a6a5c;
  }

  .entry-summary {
    grid-area: summary;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .entry-effects {
    grid-area: effects;
    color: #95a5a6;
    font-size: 0.78rem;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    margin-top: 0.15rem;
  }

  /* Narrow screens: drop the fixed actor column so summaries stay readable */
  @media (max-width: 600px) {
    .log-entry {
      grid-template-columns: auto auto 1fr;
      grid-template-areas:
        'dot time summary'
        '. actor actor'
        '. effects effects';
    }
  }
</style>
