<script lang="ts">
  import { settings } from '../stores/settings';
  import { gameState } from '../stores';
  import { modal } from '../modal';
  
  interface Props {
    onClose: () => void;
  }

  let { onClose }: Props = $props();

  // Re-stamped on every state broadcast: the panel only renders while a game
  // state exists, so a plain derived replaces the old side-effecting $effect.
  let lastUpdated = $derived.by(() => {
    void $gameState;
    return new Date().toLocaleTimeString();
  });

  function toggleFontSize() {
    settings.toggleFontSize();
  }

  function getRoundingLabel(method: string): string {
    switch (method) {
      case 'up': return 'Round Up';
      case '1837': return '1837 Rules';
      default: return 'Default';
    }
  }
</script>

<div
  class="settings-overlay"
  role="dialog"
  aria-modal="true"
  aria-labelledby="settings-panel-title"
  tabindex="-1"
  onclick={(e) => {
    // Click-outside-to-close: only a direct click on the backdrop itself.
    if (e.target === e.currentTarget) onClose();
  }}
  onkeydown={(e) => {
    if (e.key === 'Escape') onClose();
  }}
  use:modal
>
  <div class="settings-panel">
    <div class="settings-header">
      <h3 id="settings-panel-title">Game Settings</h3>
      <button class="close-btn" aria-label="Close" onclick={onClose}>×</button>
    </div>

    {#if $gameState}
      <div class="settings-content">
        <section>
          <h4>Game Info</h4>
          <div class="setting-row">
            <span class="label">Game Name:</span>
            <span class="value">{$gameState?.gameName}</span>
          </div>
          <div class="setting-row">
            <span class="label">Current Round:</span>
            <span class="value">{$gameState?.round} {$gameState?.roundNumber}</span>
          </div>
          <div class="setting-row">
            <span class="label">Currency:</span>
            <span class="value">{$gameState?.currency}</span>
          </div>
        </section>

        <section>
          <h4>Bank Settings</h4>
          <div class="setting-row">
            <span class="label">Bank Size:</span>
            <span class="value">{$gameState.bankSize ? `${$gameState.currency}${$gameState.bankSize.toLocaleString()}` : $gameState.gameVariant === '18USA' ? 'Unlimited' : 'Not set'}</span>
          </div>
          <div class="setting-row">
            <span class="label">Company Credits:</span>
            <span class="value">{$gameState?.companyCredits ? 'On' : 'Off'}</span>
          </div>
          <p class="hint">
            Company Credits {$gameState?.companyCredits ? 'excludes' : 'includes'} company treasury in bank calculation.
          </p>
        </section>

        <section>
          <h4>Dividend Settings</h4>
          <div class="setting-row">
            <span class="label">Rounding Method:</span>
            <span class="value">{getRoundingLabel($gameState?.roundingMethod ?? '')}</span>
          </div>
          <p class="hint">
            How half dividends are rounded when distributed.
          </p>
        </section>

        <section>
          <h4>Share Settings</h4>
          <div class="setting-row">
            <span class="label">Shares to Bank:</span>
            <span class="value">{$gameState?.sharesToBank ? 'On' : 'Off'}</span>
          </div>
          <p class="hint">
            New shares from splits go to {$gameState?.sharesToBank ? 'bank' : 'company treasury'}.
          </p>
        </section>

        <section>
          <h4>Display Settings</h4>
          <div class="setting-row">
            <span class="label">Font Size:</span>
            <button class="font-size-toggle" onclick={toggleFontSize}>
              {$settings.fontSize === 'large' ? 'Large (Default)' : 'Small'}
            </button>
          </div>
          <p class="hint">
            Large font size is optimized for viewing on a separate monitor.
          </p>
        </section>

        <section>
          <h4>Status</h4>
          <div class="setting-row">
            <span class="label">Last Update:</span>
            <span class="value">{lastUpdated}</span>
          </div>
          <div class="setting-row">
            <span class="label">Players:</span>
            <span class="value">{Object.keys($gameState?.players ?? {}).length}</span>
          </div>
          <div class="setting-row">
            <span class="label">Companies:</span>
            <span class="value">{Object.keys($gameState?.companies ?? {}).length}</span>
          </div>
        </section>
      </div>
    {:else}
      <div class="no-data">
        <p>No game data available.</p>
      </div>
    {/if}

    <div class="settings-footer">
      <p class="read-only-note">
        These settings are read-only. Use the TUI to modify game state.
      </p>
    </div>
  </div>
</div>

<style>
  .settings-overlay {
    position: fixed;
    inset: 0;
    background: rgb(8 14 20 / 0.72);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 1000;
  }

  .settings-panel {
    background: var(--panel);
    border-radius: 3px;
    width: 90%;
    max-width: 500px;
    max-height: 90vh;
    overflow: hidden;
    display: flex;
    flex-direction: column;
    box-shadow: 0 0 0 1px var(--line), 0 12px 40px rgb(0 0 0 / 0.5);
    font-size: 17px;
  }

  .settings-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 10px 12px 10px 20px;
    border-bottom: 1px solid var(--line);
  }

  .settings-header h3 {
    margin: 0;
    font-size: 22px;
    font-weight: 700;
  }

  .close-btn {
    width: 40px;
    height: 40px;
    border: none;
    border-radius: 3px;
    background: none;
    color: inherit;
    font: inherit;
    font-size: 28px;
    line-height: 1;
    cursor: pointer;
  }

  .close-btn:hover {
    background: var(--stripe);
  }

  .settings-content {
    padding: 14px 20px;
    overflow-y: auto;
    flex: 1;
  }

  section {
    margin-bottom: 18px;
  }

  section:last-child {
    margin-bottom: 0;
  }

  h4 {
    margin: 0 0 2px;
    font-size: 19px;
    font-weight: 700;
  }

  .setting-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 1rem;
    padding: 6px 0;
    border-bottom: 1px solid var(--line);
  }

  .label {
    color: var(--muted);
  }

  .value {
    font-weight: 600;
    text-align: right;
    overflow-wrap: anywhere;
  }

  .hint,
  .read-only-note {
    margin: 5px 0 0;
    font-size: 15px;
    color: var(--muted);
  }

  .no-data {
    padding: 2rem;
    text-align: center;
    color: var(--muted);
  }

  .settings-footer {
    padding: 6px 20px 12px;
    border-top: 1px solid var(--line);
  }

  .font-size-toggle {
    min-height: 36px;
    padding: 0 14px;
    border: none;
    border-radius: 3px;
    background: var(--ink);
    color: var(--page);
    font: inherit;
    font-weight: 700;
    cursor: pointer;
  }

  .font-size-toggle:hover {
    background: #fff;
  }
</style>
