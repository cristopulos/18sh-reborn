<script lang="ts">
  import { gameState, logEntries, flashHighlight } from '../stores';
  import { getCompanyColor } from '../companyColors';
  import { roundTypeLabel } from '../roundLabel';
  import type { LogEntry } from '../types';

  // Perf cap: never build more than this many rows.
  const MAX_RENDERED = 200;

  // Minimum entry-row height (dot + one summary line). Rows grow taller when a
  // summary or an effects line wraps; the rail keeps as many whole rows as the
  // measured panel allows and never needs a scrollbar.
  const ROW_MIN = 42;

  let variant = $derived($gameState?.gameVariant || '1846');

  interface LogRow {
    entry: LogEntry;
    separator: boolean;
    label: string;
    time: string;
    effects: string;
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

  // Height of the rail body, measured by the browser (bind:clientHeight); the
  // width is measured too because wrapping changes how tall the rows get.
  let panelHeight = $state(0);
  let panelWidth = $state(0);
  let listEl = $state<HTMLDivElement | null>(null);
  let fittedHeight = $state(0);

  // Upper bound on how many rows can possibly fit, at the minimum row height.
  let capacity = $derived(Math.max(1, Math.floor((panelHeight - 6) / ROW_MIN)));
  let candidates = $derived(rows.slice(0, capacity));

  // After the candidates are in the DOM, keep the newest whole rows that fit
  // the measured rail. Clipping at a row boundary means the panel never ends on
  // half a line, and no scrollbar is introduced.
  $effect(() => {
    void candidates;
    void panelWidth;

    const el = listEl;
    if (!el || panelHeight <= 0) {
      if (fittedHeight !== 0) fittedHeight = 0;
      return;
    }

    // Top padding only: the box's bottom edge becomes the clip line, so the
    // next (unrendered-in-view) row cannot peek into the bottom padding.
    let used = 3;
    for (const child of el.children) {
      // Fractional heights: offsetHeight rounds each row and the rounding adds
      // up until the last row is clipped by a pixel.
      const height = (child as HTMLElement).getBoundingClientRect().height;
      if (used + height > panelHeight) break;
      used += height;
    }
    const fitted = Math.ceil(used);
    if (fitted !== fittedHeight) fittedHeight = fitted;
  });

  function isRoundBoundary(entry: LogEntry): boolean {
    const cmd = (entry.command ?? '').trim().toLowerCase();
    // Undo entries carry no actor but are messages ("Undone: …"), not round separators.
    if (cmd === 'undo') return false;
    if (!entry.actor) return true;
    return cmd === 'next sr' || cmd === 'next or' || cmd === 'next ma' || cmd === 'next ar';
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
      effects: (entry.effects ?? []).join(' · '),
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

  function tooltip(row: LogRow): string {
    const parts = [row.time, row.entry.command, row.effects].filter(Boolean);
    return parts.join(' · ');
  }
</script>

<div
  class="log-panel"
  bind:clientHeight={panelHeight}
  bind:clientWidth={panelWidth}
>
  {#if rows.length === 0}
    <div class="log-empty">No events yet.</div>
  {:else}
    <div
      class="log-entries"
      bind:this={listEl}
      style={fittedHeight > 0 ? `max-height: ${fittedHeight}px;` : ''}
    >
      {#each candidates as row (row.entry.seq)}
        {#if row.separator}
          <div class="log-separator" role="separator">
            <span>{row.label}</span>
          </div>
        {:else}
          <button
            type="button"
            class="log-entry kind-{row.kind}"
            onclick={() => onEntryClick(row)}
            title={tooltip(row) || `Highlight ${row.entry.actor}`}
          >
            <span class="entry-dot" style="background-color: {row.dotColor};"></span>
            <span class="entry-actor">{row.entry.actor}</span>
            <span class="entry-summary">{row.entry.summary}</span>
            {#if row.effects}
              <span class="entry-effects">{row.effects}</span>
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
    flex: 1;
    min-height: 0;
  }

  .log-empty {
    padding: 1rem;
    color: #7f8c8d;
    font-size: 0.95rem;
    text-align: center;
  }

  /* Rows grow with their text and the list is trimmed by whole rows, never by
     a scrollbar. The measured max-height (inline style) ends the list on a row
     boundary; older entries simply stay unrendered. */
  .log-entries {
    flex: 1;
    min-height: 0;
    max-height: 100%;
    overflow: hidden;
    display: flex;
    flex-direction: column;
    padding: 3px 0;
  }

  .log-separator {
    flex: 0 0 26px;
    height: 26px;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    color: #2c3e50;
    font-weight: 700;
    font-size: 0.72rem;
    letter-spacing: 0.4px;
    white-space: nowrap;
    user-select: none;
  }

  .log-separator::before,
  .log-separator::after {
    content: '';
    height: 1px;
    background: #c3ced5;
    flex: 1;
  }

  .log-separator span {
    flex-shrink: 0;
  }

  /* Log rows: dot + actor + summary on the first line(s), cash/price effects
     underneath in a muted second block. Rows are at least 42px tall and grow
     when the text wraps; the rail measures them and keeps only whole rows. */
  .log-entry {
    flex: 0 0 auto;
    min-height: 42px;
    height: auto;
    display: grid;
    grid-template-columns: 9px minmax(48px, 90px) minmax(0, 1fr);
    grid-template-areas:
      'dot actor summary'
      '. effects effects';
    align-content: center;
    align-items: center;
    column-gap: 0.45rem;
    row-gap: 1px;
    padding: 0.2rem 0.4rem;
    background: transparent;
    border: none;
    border-radius: 5px;
    cursor: pointer;
    text-align: left;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 0.88rem;
    color: #333;
    width: 100%;
    overflow: hidden;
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
    width: 9px;
    height: 9px;
    border-radius: 50%;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.15);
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
    min-width: 0;
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .entry-effects {
    grid-area: effects;
    min-width: 0;
    color: #9aa7ad;
    font-size: 0.75rem;
    white-space: normal;
    overflow-wrap: anywhere;
  }
</style>
