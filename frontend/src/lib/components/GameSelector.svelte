<script lang="ts">
  import { onMount, onDestroy } from 'svelte';

  interface Props {
    onSelect: (gameName: string) => void;
    host?: string;
    port?: number;
  }

  let { onSelect, host = 'localhost', port = 8080 }: Props = $props();

  type ListStatus = 'connecting' | 'connected' | 'disconnected' | 'error';

  let gameName = $state('');
  let error = $state('');
  let selectedGame = $state('');

  // The listing socket is private to this component: the global stores
  // (connectionStatus/errorMessage) must only ever reflect the dashboard
  // client in +page.svelte, never this list request.
  let status = $state<ListStatus>('connecting');
  let games = $state<string[]>([]);

  let ws: WebSocket | null = null;
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  let destroyed = false;

  function scheduleReconnect() {
    if (destroyed || reconnectTimer) return;
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null;
      connectListSocket();
    }, 3000);
  }

  function connectListSocket() {
    if (destroyed) return;
    // A live or pending socket already serves the list request; opening a
    // second one would double the list_games traffic per selector mount.
    if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) {
      return;
    }
    status = 'connecting';
    try {
      ws = new WebSocket(`ws://${host}:${port}/ws?game=${encodeURIComponent('_list')}`);
    } catch {
      status = 'error';
      scheduleReconnect();
      return;
    }

    ws.onopen = () => {
      status = 'connected';
      ws?.send(JSON.stringify({ type: 'list_games', payload: null }));
    };

    ws.onmessage = (event) => {
      try {
        const message = JSON.parse(event.data);
        if (message.type === 'games_list' && Array.isArray(message.payload)) {
          games = message.payload;
        }
      } catch {
        // Not JSON — the list socket only cares about games_list frames.
      }
    };

    ws.onclose = () => {
      status = 'disconnected';
      scheduleReconnect();
    };

    ws.onerror = () => {
      status = 'error';
    };
  }

  function submitGame() {
    const nameToUse = selectedGame || gameName.trim();
    if (!nameToUse) {
      error = 'Please enter or select a game name';
      return;
    }
    error = '';
    onSelect(nameToUse);
  }

  function handleSubmit(e: Event) {
    e.preventDefault();
    submitGame();
  }

  function selectGame(name: string) {
    selectedGame = name;
    gameName = name;
    error = '';
  }

  onMount(() => {
    connectListSocket();
  });

  onDestroy(() => {
    destroyed = true;
    if (reconnectTimer) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
    if (ws) {
      // Detach handlers before close so no onclose can arm a reconnect
      // behind our back after the component is gone.
      ws.onopen = null;
      ws.onmessage = null;
      ws.onclose = null;
      ws.onerror = null;
      ws.close();
      ws = null;
    }
  });
</script>

<div class="game-selector">
  <div class="selector-card">
    <h2>Select Game</h2>
    <p class="instructions">
      Select an existing game or enter a game name to connect.
    </p>

    <div class="connection-status" data-status={status}>
      <span class="status-dot" class:connected={status === 'connected'} class:connecting={status === 'connecting'} class:error={status === 'error'}></span>
      <span class="status-text">
        {#if status === 'connecting'}
          Connecting...
        {:else if status === 'connected'}
          Connected
        {:else if status === 'error'}
          Connection Error
        {:else}
          Disconnected
        {/if}
      </span>
    </div>

    {#if games.length > 0}
      <div class="games-list">
        <h3>Saved Games</h3>
        <div class="games-grid">
          {#each games as game}
            <button
              class="game-btn"
              class:selected={selectedGame === game}
              onclick={() => selectGame(game)}
            >
              {game}
            </button>
          {/each}
        </div>
      </div>
    {:else if status === 'connecting'}
      <div class="loading">Loading saved games...</div>
    {:else}
      <div class="no-games">
        <p>No saved games found.</p>
        <p class="hint">Create a game using the TUI first.</p>
      </div>
    {/if}

    <div class="form-container">
      <div class="input-group">
        <label for="gameName">Or enter game name:</label>
        <input
          type="text"
          id="gameName"
          bind:value={gameName}
          placeholder="Enter game name..."
          autocomplete="off"
          onkeydown={(e) => e.key === 'Enter' && submitGame()}
        />
      </div>

      {#if error}
        <div class="error">{error}</div>
      {/if}

      <button type="button" class="primary" onclick={submitGame}>
        {#if selectedGame}
          Load {selectedGame}
        {:else}
          Load Game
        {/if}
      </button>
    </div>
    
    <div class="hint">
      <p><strong>Note:</strong> Games are created via the TUI. Use the TUI to:</p>
      <ul>
        <li>Create new games with <code>player</code> and <code>float</code> commands</li>
        <li>Manage game state (buy, sell, dividends, etc.)</li>
        <li>Use this web view for a clean read-only display</li>
      </ul>
    </div>
  </div>
</div>

<style>
  .game-selector {
    min-height: 100vh;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 2rem;
    background: #f5f5f5;
  }

  .selector-card {
    background: white;
    padding: 2rem;
    border-radius: 12px;
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.1);
    max-width: 500px;
    width: 100%;
  }

  h2 {
    margin: 0 0 1rem 0;
    color: #333;
    text-align: center;
  }

  h3 {
    margin: 0 0 0.75rem 0;
    color: #555;
    font-size: 0.95rem;
    font-weight: 600;
  }

  .instructions {
    color: #666;
    text-align: center;
    margin-bottom: 1rem;
  }

  .connection-status {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    margin-bottom: 1.5rem;
    padding: 0.5rem;
    background: #f9f9f9;
    border-radius: 6px;
    font-size: 0.9rem;
    color: #666;
  }

  .status-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: #95a5a6;
    transition: background-color 0.3s;
  }

  .status-dot.connected {
    background: #2ecc71;
  }

  .status-dot.connecting {
    background: #f39c12;
    animation: pulse 1.5s infinite;
  }

  .status-dot.error {
    background: #e74c3c;
  }

  @keyframes pulse {
    0%, 100% { opacity: 1; }
    50% { opacity: 0.5; }
  }

  .games-list {
    margin-bottom: 1.5rem;
  }

  .games-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
    gap: 0.5rem;
  }

  .game-btn {
    padding: 0.75rem;
    border: 2px solid #ddd;
    background: white;
    border-radius: 6px;
    cursor: pointer;
    font-size: 0.9rem;
    transition: all 0.2s;
    text-align: center;
  }

  .game-btn:hover {
    border-color: #3498db;
    background: #f0f8ff;
  }

  .game-btn.selected {
    border-color: #3498db;
    background: #3498db;
    color: white;
  }

  .loading, .no-games {
    text-align: center;
    padding: 1.5rem;
    color: #666;
    background: #f9f9f9;
    border-radius: 8px;
    margin-bottom: 1.5rem;
  }

  .no-games .hint {
    margin-top: 0.5rem;
    font-size: 0.85rem;
    color: #999;
  }

  .form-container {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .input-group {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  label {
    font-size: 0.9rem;
    color: #555;
    font-weight: 500;
  }

  input {
    padding: 0.75rem;
    border: 2px solid #ddd;
    border-radius: 6px;
    font-size: 1rem;
    transition: border-color 0.2s;
  }

  input:focus {
    outline: none;
    border-color: #3498db;
  }

  button {
    padding: 0.75rem 1.5rem;
    border: none;
    border-radius: 6px;
    font-size: 1rem;
    cursor: pointer;
    transition: all 0.2s;
  }

  button.primary {
    background: #3498db;
    color: white;
  }

  button.primary:hover {
    background: #2980b9;
  }

  .error {
    color: #e74c3c;
    font-size: 0.9rem;
    text-align: center;
  }

  .hint {
    margin-top: 2rem;
    padding-top: 1.5rem;
    border-top: 1px solid #eee;
    color: #666;
    font-size: 0.9rem;
  }

  .hint p {
    margin: 0 0 0.5rem 0;
  }

  .hint ul {
    margin: 0;
    padding-left: 1.5rem;
  }

  .hint li {
    margin: 0.25rem 0;
  }

  code {
    background: #ecf0f1;
    padding: 0.125rem 0.375rem;
    border-radius: 3px;
    font-family: monospace;
    font-size: 0.85em;
  }
</style>
