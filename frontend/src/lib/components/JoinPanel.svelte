<script lang="ts">
  import type { JoinInfo } from '../types';

  let { info, onClose }: { info: JoinInfo | null; onClose: () => void } = $props();

  let size = $derived(info?.qr.length ?? 0);
  let modules = $derived(
    (info?.qr ?? [])
      .flatMap((row, y) => [...row].map((cell, x) => (cell === '1' ? `M${x} ${y}h1v1h-1z` : '')))
      .join('')
  );
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onClose()} />

<!-- svelte-ignore a11y_click_events_have_key_events -->
<div
  class="overlay"
  role="dialog"
  aria-modal="true"
  aria-label="Join on your phone"
  tabindex="-1"
  onclick={(e) => e.target === e.currentTarget && onClose()}
>
  <div class="panel">
    <h2>Scan to join</h2>
    {#if info}
      <svg viewBox={`-4 -4 ${size + 8} ${size + 8}`} role="img" aria-label="QR code" shape-rendering="crispEdges">
        <rect x="-4" y="-4" width={size + 8} height={size + 8} fill="#fff" />
        <path d={modules} fill="#000" />
      </svg>
      <a href={info.url}>{info.url}</a>
      {#if info.warning}<p class="warning">{info.warning}</p>{/if}
      <p>Phones must be on the same Wi-Fi.</p>
    {:else}
      <p>Loading…</p>
    {/if}
    <button onclick={onClose}>Close</button>
  </div>
</div>

<style>
  .overlay {
    position: fixed; inset: 0; z-index: 1000; display: flex; align-items: center; justify-content: center;
    background: rgba(0, 0, 0, 0.5);
  }
  .panel {
    display: flex; flex-direction: column; align-items: center; gap: 0.75rem; padding: 1.25rem;
    max-width: 95vw; max-height: 95vh; overflow: auto; background: #fff; border-radius: var(--border-radius);
  }
  h2, p { margin: 0; }
  svg { width: min(70vh, 80vw); height: auto; }
  a { font-weight: 600; overflow-wrap: anywhere; }
  .warning { padding: 0.4rem 0.75rem; background: #fff3cd; }
  button { min-height: 2.5rem; padding: 0 1.25rem; font: inherit; cursor: pointer; }
</style>
