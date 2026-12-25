<script lang="ts">
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { GameWebSocketClient } from '../lib/websocket';
  import { backendOf } from '../lib/endpoint';
  import { joinInfo } from '../lib/stores';
  import { settings } from '../lib/stores/settings';
  import GameSelector from '../lib/components/GameSelector.svelte';
  import GameDashboard from '../lib/components/GameDashboard.svelte';
  import JoinPanel from '../lib/components/JoinPanel.svelte';
  import SettingsPanel from '../lib/components/SettingsPanel.svelte';

  import '../app.css';

  // Not $state: only used in event handlers, and writing it inside the
  // $effect below would re-trigger that effect (it reads gameName etc.).
  let wsClient: GameWebSocketClient | null = null;
  let showSettings = $state(false);
  let showJoin = $state(false);

  // Get game name from URL path or query param
  let gameName = $derived(page.params.game ?? page.url.searchParams.get('game') ?? '');
  let backend = $derived(backendOf(page.url));
  let wsHost = $derived(backend.host);
  let wsPort = $derived(backend.port);
  let hasGameParam = $derived(!!gameName);

  async function connectToGame(name: string) {
    // Update URL with new game name using SvelteKit navigation
    const currentUrl = new URL(page.url);
    currentUrl.searchParams.set('game', name);

    // Use SvelteKit goto for client-side navigation
    await goto(currentUrl.toString(), { replaceState: false });
  }

  function refreshConnection() {
    wsClient?.forceReconnect();
  }

  function openJoin() {
    joinInfo.set(null);
    showJoin = true;
    wsClient?.send(JSON.stringify({ type: 'join' }));
  }

  onMount(() => {
    // Initialize settings (applies font size from localStorage)
    settings.init();
  });

  // Re-run whenever the selected game (or ws host/port) changes: on SPA
  // navigation from the game selector the component is reused, so onMount
  // would never re-run and no client would be created for the new game.
  $effect(() => {
    if (gameName) {
      // Tear down any previous client before connecting the new one.
      wsClient?.disconnect();
      const client = new GameWebSocketClient(wsHost, wsPort, gameName);
      wsClient = client;
      client.connect();

      return () => {
        client.disconnect();
        if (wsClient === client) wsClient = null;
      };
    } else {
      // Back to the game selector: dispose the client.
      wsClient?.disconnect();
      wsClient = null;
    }
  });
</script>

{#if !hasGameParam}
  <GameSelector onSelect={connectToGame} host={wsHost} port={wsPort} />
{:else}
  <GameDashboard
    {gameName}
    mapHref={`/map${page.url.search}`}
    onJoin={openJoin}
    onRefresh={refreshConnection}
    onShowSettings={() => showSettings = true}
  />

  {#if showJoin}
    <JoinPanel info={$joinInfo} onClose={() => (showJoin = false)} />
  {/if}

  {#if showSettings}
    <SettingsPanel 
      onClose={() => showSettings = false} 
    />
  {/if}
{/if}
