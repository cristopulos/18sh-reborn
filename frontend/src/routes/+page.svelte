<script lang="ts">
  import { onMount, onDestroy } from 'svelte';
  import { page } from '$app/stores';
  import { goto } from '$app/navigation';
  import { GameWebSocketClient } from '../lib/websocket';
  import { gameState, connectionStatus, errorMessage } from '../lib/stores';
  import { settings } from '../lib/stores/settings';
  import GameSelector from '../lib/components/GameSelector.svelte';
  import GameDashboard from '../lib/components/GameDashboard.svelte';
  import SettingsPanel from '../lib/components/SettingsPanel.svelte';

  import '../app.css';

  let wsClient: GameWebSocketClient | null = $state(null);
  let showSettings = $state(false);

  // Get game name from URL path or query param
  let gameName = $derived($page.params.game ?? $page.url.searchParams.get('game') ?? '');
  let wsHost = $derived($page.url.searchParams.get('host') ?? 'localhost');
  let wsPort = $derived(parseInt($page.url.searchParams.get('port') ?? '8080', 10));
  let hasGameParam = $derived(!!gameName);

  async function connectToGame(name: string) {
    console.log('[DEBUG +page] connectToGame called with:', name);
    
    // Update URL with new game name using SvelteKit navigation
    const currentUrl = new URL($page.url);
    currentUrl.searchParams.set('game', name);
    console.log('[DEBUG +page] Navigating to:', currentUrl.toString());
    
    // Use SvelteKit goto for client-side navigation
    await goto(currentUrl.toString(), { replaceState: false });
  }

  function refreshConnection() {
    wsClient?.forceReconnect();
  }

  onMount(() => {
    // Initialize settings (applies font size from localStorage)
    settings.init();
    
    if (gameName) {
      wsClient = new GameWebSocketClient(wsHost, wsPort, gameName);
      wsClient.connect();
    }
  });

  onDestroy(() => {
    wsClient?.disconnect();
  });
</script>

{#if !hasGameParam}
  <GameSelector onSelect={connectToGame} host={wsHost} port={wsPort} />
{:else}
  <GameDashboard
    gameState={$gameState}
    {gameName}
    connectionStatus={$connectionStatus}
    onRefresh={refreshConnection}
    onShowSettings={() => showSettings = true}
  />

  {#if showSettings}
    <SettingsPanel 
      gameState={$gameState} 
      onClose={() => showSettings = false} 
    />
  {/if}
{/if}
