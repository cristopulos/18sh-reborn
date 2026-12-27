<script lang="ts">
  import { modal } from '../modal';
  import type { JoinInfo } from '../types';

  let { info, onClose }: { info: JoinInfo | null; onClose: () => void } = $props();

  let size = $derived(info?.qr.length ?? 0);
  let modules = $derived(
    (info?.qr ?? [])
      .flatMap((row, y) => [...row].map((cell, x) => (cell === '1' ? `M${x} ${y}h1v1h-1z` : '')))
      .join('')
  );
</script>

<div
  class="overlay"
  role="dialog"
  aria-modal="true"
  aria-label="Join on your phone"
  tabindex="-1"
  onclick={(e) => e.target === e.currentTarget && onClose()}
  onkeydown={(e) => e.key === 'Escape' && onClose()}
  use:modal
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
    background: rgb(8 14 20 / 0.72);
  }
  .panel {
    display: flex; flex-direction: column; align-items: center; gap: 0.75rem; padding: 1.25rem;
    max-width: 95vw; max-height: 95vh; overflow: auto; background: var(--panel); border-radius: 3px;
    box-shadow: 0 0 0 1px var(--line), 0 12px 40px rgb(0 0 0 / 0.5); font-size: 18px;
  }
  h2, p { margin: 0; }
  h2 { font-size: 26px; font-weight: 700; }
  svg { width: min(70vh, 80vw); height: auto; }
  a { color: inherit; font-size: 20px; font-weight: 700; overflow-wrap: anywhere; }
  .warning { padding: 0.4rem 0.75rem; border-radius: 3px; background: var(--lamp); color: var(--lamp-ink); font-weight: 600; }
  button {
    min-height: 44px; padding: 0 1.5rem; border: 0; border-radius: 3px; background: var(--ink); color: var(--page);
    font: inherit; font-weight: 700; cursor: pointer;
  }
  button:hover { background: #fff; }
</style>
