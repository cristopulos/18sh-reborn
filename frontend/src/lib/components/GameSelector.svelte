<script lang="ts">
  import { onMount, onDestroy } from 'svelte';
  import { GameListClient, type ListStatus } from '../gameList';

  interface Props {
    onSelect: (gameName: string) => void;
    host?: string;
    port?: number;
  }

  let { onSelect, host = 'localhost', port = 8080 }: Props = $props();

  let gameName = $state('');
  let error = $state('');
  let selectedGame = $state('');

  // The listing socket is private to this component: the global stores
  // (connectionStatus/errorMessage) must only ever reflect the dashboard
  // client in +page.svelte, never this list request.
  let status = $state<ListStatus>('connecting');
  let games = $state<string[]>([]);

  // Created once with the mount-time host/port, matching the previous
  // behavior: prop changes never retarget a live list socket.
  let listClient: GameListClient | null = null;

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
    listClient = new GameListClient(host, port, (nextGames, nextStatus) => {
      games = nextGames;
      status = nextStatus;
    });
    listClient.connect();
  });

  onDestroy(() => {
    listClient?.destroy();
    listClient = null;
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
    padding: clamp(12px, 4vw, 32px);
    font-size: 18px;
  }

  .selector-card {
    background: var(--panel);
    padding: clamp(16px, 4vw, 32px);
    border-radius: 3px;
    max-width: 560px;
    width: 100%;
  }

  h2 {
    margin: 0 0 4px;
    font-size: 32px;
    font-weight: 700;
    line-height: 1.15;
  }

  h3 {
    margin: 0 0 8px;
    font-size: 20px;
    font-weight: 700;
  }

  .instructions {
    margin: 0 0 10px;
    color: var(--muted);
  }

  .connection-status {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 20px;
    font-size: 17px;
  }

  .status-dot {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--muted);
  }

  .status-dot.connected {
    background: var(--up);
  }

  .status-dot.connecting {
    background: var(--lamp);
    animation: pulse 1.5s infinite;
  }

  .status-dot.error {
    background: var(--down);
  }

  @keyframes pulse {
    0%, 100% { opacity: 1; }
    50% { opacity: 0.4; }
  }

  @media (prefers-reduced-motion: reduce) {
    .status-dot.connecting {
      animation: none;
    }
  }

  .games-list {
    margin-bottom: 24px;
  }

  .games-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(130px, 1fr));
    gap: 6px;
  }

  button {
    min-height: 46px;
    border: 0;
    border-radius: 3px;
    font: inherit;
    font-weight: 700;
    cursor: pointer;
  }

  .game-btn {
    padding: 6px 10px;
    background: var(--stripe);
    color: inherit;
    font-weight: 600;
    text-align: center;
    overflow-wrap: anywhere;
  }

  .game-btn:hover {
    background: var(--line);
  }

  .game-btn.selected {
    background: var(--ink);
    color: var(--page);
  }

  .loading, .no-games {
    margin-bottom: 24px;
    color: var(--muted);
  }

  .no-games p {
    margin: 0;
  }

  .form-container {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .input-group {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }

  input {
    min-height: 46px;
    padding: 0 12px;
    border: 1.5px solid #8296a7;
    border-radius: 3px;
    background: var(--page);
    color: inherit;
    font: inherit;
  }

  input::placeholder {
    color: var(--muted);
    opacity: 1;
  }

  input:focus {
    border-color: var(--focus);
    outline: 2px solid var(--focus);
    outline-offset: 0;
  }

  button.primary {
    background: var(--ink);
    color: var(--page);
  }

  button.primary:hover {
    background: #fff;
  }

  .error {
    color: var(--down);
    font-weight: 600;
  }

  .selector-card > .hint {
    margin-top: 24px;
    padding-top: 16px;
    border-top: 1px solid var(--line);
    color: var(--muted);
    font-size: 17px;
  }

  .hint p {
    margin: 0 0 4px;
  }

  .hint ul {
    margin: 0;
    padding-left: 1.3rem;
  }

  code {
    padding: 0 5px;
    border-radius: 2px;
    background: var(--page);
    color: var(--ink);
    font-family: monospace;
    font-size: 0.9em;
  }
</style>
