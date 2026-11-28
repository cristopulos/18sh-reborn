<script lang="ts">
  import { untrack } from 'svelte';
  import { gameState, logEntries, flashHighlight } from '../stores';
  import { getCompanyColor } from '../companyColors';
  import { roundTypeLabel } from '../roundLabel';
  import type { LogEntry } from '../types';

  // No entry cap: a full 10-company / 15-round game logs 2000–4000+ events and
  // every one of them has to stay inspectable. Rendering cost is bounded by
  // `content-visibility: auto` (see the styles below), which skips layout and
  // paint for history rows outside the viewport. The newest rows (at the top)
  // are exempt: their real heights keep the sticky-top anchor exact.
  const TAIL_RENDERED = 40;

  // Distance (px) from the top that still counts as "watching the newest
  // entry". Inside the slack, new events keep the view pinned to the top;
  // beyond it the viewer is reading older history and nothing may move.
  const TOP_SLACK = 12;

  // Overlay scrollbar: how long the thumb lingers after scroll/touch activity.
  const THUMB_LINGER_MS = 900;

  let variant = $derived($gameState?.gameVariant || '1846');

  interface LogRow {
    entry: LogEntry;
    separator: boolean;
    label: string;
    time: string;
    effects: string;
    dotColor: string;
    kind: 'player' | 'company' | 'system';
    // The newest rows render unconditionally (their measured heights keep the
    // sticky-top anchor exact); older rows opt into content-visibility.
    tail: boolean;
  }

  // Backend sends the log oldest-first; display newest-first (newest at the
  // top) so reading downward walks back through the game. Every entry is
  // rendered — the full game history must stay inspectable.
  let rows = $derived.by((): LogRow[] => {
    const log = $logEntries;
    const tailFrom = log.length - TAIL_RENDERED;
    const out: LogRow[] = [];
    for (let i = log.length - 1; i >= 0; i--) {
      out.push({ ...toRow(log[i]), tail: i >= tailFrom });
    }
    return out;
  });

  let listEl = $state<HTMLDivElement | null>(null);

  // True while the viewport sits at (or within TOP_SLACK of) the newest entry
  // — the top of the rail. New state may only move the rail when this is set.
  let following = $state(true);

  // Overlay thumb geometry + visibility. The native scrollbar is hidden, so
  // nothing is drawn at rest: the thumb fades in on hover, on focus and after
  // a scroll or touch gesture, then fades out again.
  let thumbTop = $state(0);
  let thumbHeight = $state(0);
  let hovering = $state(false);
  let active = $state(false);
  let hideTimer: ReturnType<typeof setTimeout> | undefined;
  // Set while a follow-pin or the "newest" glide writes scrollTop; scroll
  // events fired by our own writes must not be mistaken for the viewer
  // scrolling away.
  let programmatic = false;
  let frame: number | undefined;

  // Viewport anchor for prepended rows: the element + its on-screen top at the
  // last measurement. New entries are inserted ABOVE the history, which would
  // otherwise push the row being read downwards by the new row's height.
  // `overflow-anchor: none` hands that correction to us (see the observer).
  let anchorEl: HTMLElement | null = null;
  let anchorTop = 0;

  let showPill = $derived(!following && thumbHeight > 0);
  let thumbVisible = $derived(thumbHeight > 0 && (hovering || active));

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

  function toRow(entry: LogEntry): Omit<LogRow, 'tail'> {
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

  // Read the rail's geometry: whether the viewport still shows the newest
  // entry and where the overlay thumb belongs. Also remembers the viewport
  // anchor used when new rows are prepended above the history.
  function measure(el: HTMLElement): void {
    const maxScroll = el.scrollHeight - el.clientHeight;
    following = el.scrollTop <= TOP_SLACK;

    const first = el.firstElementChild as HTMLElement | null;
    anchorEl = first;
    anchorTop = first ? first.getBoundingClientRect().top : 0;

    if (maxScroll <= 1) {
      thumbHeight = 0;
      thumbTop = 0;
      return;
    }

    const track = el.clientHeight;
    const height = Math.max(26, Math.round((el.clientHeight / el.scrollHeight) * track));
    thumbHeight = Math.min(height, track);
    const travel = track - thumbHeight;
    thumbTop = maxScroll > 0 ? Math.round((el.scrollTop / maxScroll) * travel) : 0;
  }

  function stopScrollFrame(): void {
    if (frame !== undefined) {
      cancelAnimationFrame(frame);
      frame = undefined;
    }
  }

  // Sticky-top anchor. Unlike the old bottom pin this needs no convergence
  // loop: scrollTop 0 is exact whatever the neighbouring rows measure.
  function pinToTop(el: HTMLElement): void {
    stopScrollFrame();
    programmatic = true;
    el.scrollTop = 0;
    programmatic = false;
    measure(el);
  }

  // The "↑ newest" glide. Short hops stay snappy; a full-history return takes
  // the long glide. The target stays 0, so the landing is exact.
  function glideToTop(el: HTMLElement): void {
    stopScrollFrame();
    programmatic = true;
    const start = el.scrollTop;
    const began = performance.now();
    const duration = Math.min(480, 200 + Math.sqrt(Math.max(0, start)) * 4);

    const step = (now: number): void => {
      const progress = Math.min(1, (now - began) / duration);
      const eased = 1 - Math.pow(1 - progress, 3);
      el.scrollTop = start * (1 - eased);

      if (progress < 1) {
        frame = requestAnimationFrame(step);
        return;
      }

      frame = undefined;
      programmatic = false;
      el.scrollTop = 0;
      measure(el);
    };

    frame = requestAnimationFrame(step);
  }

  function revealThumb(): void {
    if (hideTimer !== undefined) {
      clearTimeout(hideTimer);
      hideTimer = undefined;
    }
    active = true;
    hideTimer = setTimeout(() => {
      active = false;
      hideTimer = undefined;
    }, THUMB_LINGER_MS);
  }

  function onScroll(): void {
    const el = listEl;
    if (!el) return;
    // A scroll event during our own pin/glide is not a viewer scroll.
    if (!programmatic) measure(el);
    revealThumb();
  }

  function onPointerEnter(): void {
    hovering = true;
    if (hideTimer !== undefined) {
      clearTimeout(hideTimer);
      hideTimer = undefined;
    }
  }

  function onPointerLeave(): void {
    hovering = false;
    revealThumb();
  }

  // --- touch: a swipe shows the thumb, then everything settles back ---
  function onTouchStart(): void {
    hovering = true;
    revealThumb();
  }

  function onTouchEnd(): void {
    hovering = false;
    revealThumb();
  }

  function scrollToNewest(): void {
    const el = listEl;
    if (!el) return;
    following = true;
    revealThumb();

    const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    if (reduce) pinToTop(el);
    else glideToTop(el);
  }

  // New events (or a reflow that changes row heights) arrive: show the newest
  // entry only when the viewer is following the top. `following` is read
  // untracked so flipping it (a scroll, or the pill) does not itself scroll.
  $effect(() => {
    void rows;
    const el = listEl;
    if (!el) return;
    if (untrack(() => following)) pinToTop(el);
    else measure(el);
  });

  // Width changes re-wrap every row and therefore change the scroll height;
  // keep a following rail pinned and the thumb in sync.
  $effect(() => {
    const el = listEl;
    if (!el) return;
    const observer = new ResizeObserver(() => {
      if (untrack(() => following)) pinToTop(el);
      else measure(el);
    });
    observer.observe(el);
    return () => observer.disconnect();
  });

  // Rows are prepended above the history, which is exactly where `scrollTop`
  // anchoring matters: a viewer reading old entries must keep the same row in
  // view. Native anchoring is off (`overflow-anchor: none`) so this is the one
  // place that corrects — with the remembered anchor element, not a row count.
  // Svelte can also insert the row a beat after the state effect ran, so the
  // observer doubles as the "row really arrived" signal.
  $effect(() => {
    const el = listEl;
    if (!el) return;
    const observer = new MutationObserver(() => {
      if (!el.isConnected) return;
      if (untrack(() => following)) {
        pinToTop(el);
        return;
      }
      const anchor = anchorEl;
      if (anchor && anchor.isConnected) {
        const shift = anchor.getBoundingClientRect().top - anchorTop;
        if (Math.abs(shift) > 0.5) el.scrollTop += shift;
      }
      measure(el);
    });
    observer.observe(el, { childList: true });
    return () => observer.disconnect();
  });

  $effect(() => () => {
    if (hideTimer !== undefined) clearTimeout(hideTimer);
    stopScrollFrame();
  });
</script>

<div class="log-panel">
  {#if rows.length === 0}
    <div class="log-empty">No events yet.</div>
  {:else}
    <!-- The full history lives here (newest at the top) and the region is
         the only thing on the page that scrolls. Focusable so a keyboard can
         scroll the history without tabbing through every row button. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div
      class="log-entries"
      bind:this={listEl}
      onscroll={onScroll}
      onpointerenter={onPointerEnter}
      onpointerleave={onPointerLeave}
      ontouchstart={onTouchStart}
      ontouchend={onTouchEnd}
      role="log"
      aria-live="off"
      aria-label="Event history"
      tabindex="0"
    >
      {#each rows as row (row.entry.seq)}
        {#if row.separator}
          <div class="log-separator" role="separator">
            <span>{row.label}</span>
          </div>
        {:else}
          <button
            type="button"
            class="log-entry kind-{row.kind}"
            class:is-tail={row.tail}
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

    <!-- Overlay scrollbar: no track, thumb only while the rail is in use. -->
    <div class="log-scrollbar" class:is-visible={thumbVisible} aria-hidden="true">
      <div class="log-thumb" style="height: {thumbHeight}px; transform: translateY({thumbTop}px);"></div>
    </div>

    {#if showPill}
      <button class="log-newest" type="button" onclick={scrollToNewest}>
        <span class="newest-arrow" aria-hidden="true">↑</span>
        <span>newest</span>
      </button>
    {/if}
  {/if}
</div>

<style>
  .log-panel {
    position: relative;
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

  /* The one scroll container in the dashboard. The rail keeps its measured
     flex sizing, so the page itself still never scrolls. The native scrollbar
     is hidden; the overlay below paints the thumb instead. */
  .log-entries {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    overflow-x: hidden;
    overscroll-behavior: contain;
    /* New rows are prepended above the history; the rail compensates itself
       (see the MutationObserver) so the browser's anchoring is switched off
       and cannot double-correct. */
    overflow-anchor: none;
    display: flex;
    flex-direction: column;
    padding: 3px 0;
    scrollbar-width: none;
    -ms-overflow-style: none;
  }

  .log-entries::-webkit-scrollbar {
    width: 0;
    height: 0;
    display: none;
  }

  .log-entries:focus-visible {
    outline: 2px solid #3498db;
    outline-offset: -2px;
    border-radius: 6px;
  }

  .log-scrollbar {
    position: absolute;
    top: 0;
    right: 1px;
    bottom: 0;
    width: 4px;
    pointer-events: none;
    opacity: 0;
    transition: opacity 0.28s ease;
  }

  .log-scrollbar.is-visible {
    opacity: 1;
  }

  .log-thumb {
    position: absolute;
    top: 0;
    left: 0;
    width: 4px;
    border-radius: 999px;
    background: rgba(44, 62, 80, 0.32);
  }

  .log-separator {
    flex: 0 0 26px;
    height: 26px;
    /* Long-game guard: offscreen history skips layout/paint; `auto <size>`
       remembers a measured height so the scroll range is stable. */
    content-visibility: auto;
    contain-intrinsic-size: auto 26px;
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
     when the text wraps. */
  .log-entry {
    flex: 0 0 auto;
    min-height: 42px;
    height: auto;
    /* Long-game guard: only the rows near the viewport are laid out and
       painted, so a 3000-entry history stays cheap to scroll. 64px is the
       measured average row height at the rail's width; once a row has been
       laid out the remembered height replaces the estimate. */
    content-visibility: auto;
    contain-intrinsic-size: auto 64px;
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

  .log-entry.is-tail {
    content-visibility: visible;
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

  /* "↑ newest" return pill: only while the viewer is scrolled down, pinned to
     the rail's TOP edge — that is the direction the button travels, it sits
     over the history being read rather than over the newest rows, and at the
     rail's bottom it would cover the oldest entry the eye just reached. */
  .log-newest {
    position: absolute;
    left: 50%;
    top: 5px;
    z-index: 2;
    display: flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.26rem 0.72rem 0.28rem;
    border: 1px solid rgba(255, 255, 255, 0.16);
    border-radius: 999px;
    background: rgba(44, 62, 80, 0.92);
    color: #f2f6f8;
    font-family: inherit;
    font-size: 0.8rem;
    font-weight: 700;
    letter-spacing: 0.02em;
    line-height: 1;
    cursor: pointer;
    box-shadow: 0 3px 12px rgba(20, 30, 40, 0.3);
    animation: newest-in 0.18s ease-out;
  }

  .log-newest:hover {
    background: rgba(44, 62, 80, 1);
  }

  .log-newest:focus-visible {
    outline: 2px solid #3498db;
    outline-offset: 2px;
  }

  .newest-arrow {
    font-size: 0.95rem;
    line-height: 0.8;
  }

  @keyframes newest-in {
    from {
      opacity: 0;
      transform: translate(-50%, -5px);
    }
    to {
      opacity: 1;
      transform: translate(-50%, 0);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .log-scrollbar {
      transition: none;
    }

    .log-newest {
      animation: none;
    }
  }
</style>
