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
    background: rgba(0, 0, 0, 0.5);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 1000;
  }

  .settings-panel {
    background: white;
    border-radius: 12px;
    width: 90%;
    max-width: 500px;
    max-height: 90vh;
    overflow: hidden;
    display: flex;
    flex-direction: column;
    box-shadow: 0 8px 32px rgba(0, 0, 0, 0.2);
  }

  .settings-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 1rem 1.5rem;
    background: #2c3e50;
    color: white;
  }

  .settings-header h3 {
    margin: 0;
    font-size: 1.25rem;
  }

  .close-btn {
    background: none;
    border: none;
    color: white;
    font-size: 1.5rem;
    cursor: pointer;
    padding: 0.25rem 0.5rem;
    line-height: 1;
  }

  .close-btn:hover {
    opacity: 0.8;
  }

  .settings-content {
    padding: 1.5rem;
    overflow-y: auto;
    flex: 1;
  }

  section {
    margin-bottom: 1.5rem;
  }

  section:last-child {
    margin-bottom: 0;
  }

  h4 {
    margin: 0 0 0.75rem 0;
    color: #3498db;
    font-size: 0.9rem;
    text-transform: uppercase;
    letter-spacing: 0.5px;
  }

  .setting-row {
    display: flex;
    justify-content: space-between;
    padding: 0.5rem 0;
    border-bottom: 1px solid #eee;
  }

  .setting-row:last-child {
    border-bottom: none;
  }

  .label {
    color: #666;
  }

  .value {
    font-weight: 600;
    color: #333;
  }

  .hint {
    font-size: 0.8rem;
    color: #999;
    margin: 0.5rem 0 0 0;
    font-style: italic;
  }

  .no-data {
    padding: 2rem;
    text-align: center;
    color: #666;
  }

  .settings-footer {
    padding: 1rem 1.5rem;
    background: #f9f9f9;
    border-top: 1px solid #eee;
  }

  .read-only-note {
    margin: 0;
    font-size: 0.8rem;
    color: #666;
    text-align: center;
  }

  .font-size-toggle {
    background: var(--color-primary, #3498db);
    color: white;
    border: none;
    padding: 0.375rem 0.875rem;
    border-radius: 4px;
    cursor: pointer;
    font-size: 0.9rem;
    font-weight: 500;
    transition: background 0.2s;
  }

  .font-size-toggle:hover {
    background: #2980b9;
  }
</style>
