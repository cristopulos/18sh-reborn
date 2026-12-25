<script lang="ts">
  import { page } from '$app/state';
  import { backendOf } from '$lib/endpoint';
  import { GameWebSocketClient } from '$lib/websocket';
  import { gameState, connectionStatus } from '$lib/stores';
  import { resolveCompanyColors } from '$lib/companyColors';
  import { SIDE, HALF, candidates, center, routeColors, segmentPath, tileOn, type Candidate } from '$lib/board';
  import TileArt from '$lib/components/TileArt.svelte';
  import RoutesPanel from '$lib/components/RoutesPanel.svelte';
  import type { Board, MapDef, MapEdit, MapHex, MapTurn, Placed, Routes } from '$lib/types';
  import '../../app.css';

  // Without ?game= the page follows the game open in the TUI.
  let wanted = $derived(page.url.searchParams.get('game') ?? '');
  let backend = $derived(backendOf(page.url));
  let host = $derived(backend.host);
  let port = $derived(backend.port);
  let client: GameWebSocketClient | null = null;
  let def = $state.raw<MapDef | null>(null);
  let board = $state.raw<Board | null>(null);
  let unsupported = $state(false);
  let error = $state('');

  /** The hex being edited, with what lay there and whose turn it was on opening. */
  let open = $state.raw<{ hex: MapHex; base: Placed | undefined; turn: MapTurn | null; wasEntered: boolean } | null>(null);
  let showAll = $state(false);
  let picked = $state.raw<MapTurn | null>(null);

  /** The company whose best routes are drawn; '' when none has floated. */
  let routing = $state<string | null>(null);
  let routes = $state.raw<Routes | null>(null);

  // Asks again after every change to the map, so tiles and trains can be tried out.
  $effect(() => {
    if (board && routing) client?.send(JSON.stringify({ type: 'routes', payload: { company: routing } }));
  });

  $effect(() => {
    def = null;
    routing = null;
    routes = null;
    board = null;
    open = null;
    gameState.set(null);
    const connection = new GameWebSocketClient(host, port, wanted, (payload, message) => {
      error = message;
      if (!payload) return;
      if (payload.def) {
        def = payload.def;
        open = null; // a (re)connect may bring a different game
      }
      board = payload.board ?? null;
      unsupported = !payload.board;
    }, (found) => {
      if (found.company === routing) routes = found;
    });
    client = connection;
    connection.connect();
    return () => {
      connection.disconnect();
      client = null;
    };
  });

  const sameTurn = (a: MapTurn, b: MapTurn) => a.round === b.round && a.or === b.or && a.company === b.company;

  let game = $derived($gameState);
  let gameName = $derived(game?.gameName ?? wanted);
  let dashboard = $derived.by(() => {
    const query = new URLSearchParams(page.url.searchParams);
    if (gameName) query.set('game', gameName);
    return `/?${query}`;
  });
  let online = $derived($connectionStatus === 'connected');
  const isCurrentOR = (t: MapTurn) =>
    game?.round === 'OR' && t.round === game.roundNumber && t.or === (game.orNumber ?? 0);
  let activeTurn = $derived(board?.turns.find((t) => isCurrentOR(t) && t.company === game?.activeCompany) ?? null);
  let missed = $derived(
    (board?.turns ?? []).filter(
      (t) => !t.entered && (!isCurrentOR(t) || game?.companies[t.company]?.done === true)
    )
  );
  // Follows the operating company unless a missed turn is being filled in.
  let turn = $derived(missed.find((t) => picked && sameTurn(t, picked)) ?? activeTurn);

  let view = $derived.by(() => {
    if (!def) return '0 0 1 1';
    const points = def.hexes.map((h) => center(h.coord));
    const left = Math.min(...points.map((p) => p.x)) - SIDE - 4;
    const top = Math.min(...points.map((p) => p.y)) - HALF - 4;
    const right = Math.max(...points.map((p) => p.x)) + SIDE + 4;
    const bottom = Math.max(...points.map((p) => p.y)) + HALF + 4;
    return `${left} ${top} ${right - left} ${bottom - top}`;
  });

  let choices = $derived(def && board && open ? candidates(def, board, open.hex, open.base, showAll) : []);
  let lying = $derived(open ? board?.tiles[open.hex.coord] : undefined);
  let changed = $derived(
    !!open && (lying?.tile !== open.base?.tile || lying?.rot !== open.base?.rot)
  );
  let currentChoice = $derived(choices.find((c) => c.tile.id === lying?.tile));

  function send(edit: MapEdit) {
    error = '';
    client?.send(JSON.stringify({ type: 'map_edit', payload: edit }));
  }

  const money = (value: number) => `${game?.currency ?? '¥'}${value.toLocaleString()}`;
  let floated = $derived(
    Object.keys(def?.homes ?? {})
      .filter((name) => game?.companies[name]?.floated)
      .map((name) => ({ name, ...colors(name) }))
  );

  function showRoutes(company: string) {
    if (company !== routing) routes = null;
    routing = company;
    open = null;
  }

  function openHex(hex: MapHex) {
    if (hex.tile.color === 'red' || (hex.tile.color === 'gray' && hex.tile.kind !== 'city')) return;
    showAll = false;
    open = { hex, base: board?.tiles[hex.coord], turn, wasEntered: turn?.entered ?? false };
  }

  function lay(placed: Placed | undefined, entered = true) {
    if (!open) return;
    const edit: MapEdit = { op: 'tile', hex: open.hex.coord, tile: placed?.tile ?? '', rot: placed?.rot ?? 0 };
    if (open.turn) edit.turn = { ...open.turn, entered };
    send(edit);
  }

  function nextRotation(choice: Candidate, rot: number): number {
    return choice.rots[(choice.rots.indexOf(rot) + 1) % choice.rots.length];
  }

  const colors = (company: string) =>
    resolveCompanyColors(game?.rulesProfile?.variant ?? '1889 Shikkoku', company, game?.companies[company]);

  function stations(coord: string) {
    if (!def || !board) return [];
    const homes = Object.keys(def.homes).filter((company) => def!.homes[company] === coord);
    return [
      ...homes.map((name) => ({ name, ...colors(name), faded: !game?.companies[name]?.floated })),
      ...(board.tokens[coord] ?? []).map((name) => ({ name, ...colors(name) })),
    ];
  }

  const turnName = (t: MapTurn) => `${t.company} · OR ${t.round}.${t.or}`;
</script>

<svelte:head><title>{gameName} map</title></svelte:head>

<div class="screen">
  <header>
    <a href={dashboard} aria-label="Back to the dashboard">←</a>
    <strong>{gameName || 'Map'}</strong>
    {#if turn}
      <span class="turn" data-testid="turn">{turnName(turn)}{turn.entered ? ' ✓' : ''}</span>
      {#if !turn.entered}
        <button disabled={!online} onclick={() => send({ op: 'turn', turn: { ...turn!, entered: true } })}>No tile laid</button>
      {/if}
    {/if}
    {#if def && board}
      <button
        class="routes"
        onclick={() => showRoutes(routing || (floated.find((c) => c.name === turn?.company) ?? floated[0])?.name || '')}
      >{routing && routes ? `${routing} ${money(routes.total)}` : 'Best routes'}</button>
    {/if}
    {#if !online}<span class="offline">Offline, reconnecting…</span>{/if}
  </header>

  {#if missed.length}
    <div class="missed" data-testid="missed">
      <span>No tile entered:</span>
      {#each missed as t (turnName(t))}
        <button
          class:selected={picked && sameTurn(t, picked)}
          onclick={() => (picked = picked && sameTurn(t, picked) ? null : t)}
        >{turnName(t)}</button>
      {/each}
    </div>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if unsupported}
    <p class="note">This game has no map yet. Only 1889 does.</p>
  {:else if def && board}
    <div class="map">
      <svg viewBox={view} role="group" aria-label="Map">
        {#each def.hexes as hex (hex.coord)}
          {@const at = center(hex.coord)}
          {@const placed = board.tiles[hex.coord]}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <g
            transform={`translate(${at.x} ${at.y})`}
            role="button"
            tabindex="-1"
            aria-label={`${hex.coord} ${hex.name ?? ''}`.trim()}
            data-tile={placed ? `${placed.tile}/${placed.rot}` : ''}
            onclick={() => openHex(hex)}
          >
            <TileArt tile={tileOn(def, hex, placed)} stations={stations(hex.coord)} />
            {#if !placed && hex.cost}<text class="cost" x="20" y="-31">▲{hex.cost}</text>{/if}
            <text class="name" y="37">{hex.name ?? hex.coord}</text>
            {#if open?.hex.coord === hex.coord}
              <circle r={HALF - 3} fill="none" stroke="#d6336c" stroke-width="4" />
            {/if}
          </g>
        {/each}
        {#if routing && routes}
          {#each routes.routes as route, i (i)}
            <g class="route" data-testid="route" stroke={routeColors[i % routeColors.length]}>
              {#each route.track as s, k (k)}
                {@const at = center(s.hex)}
                <path d={segmentPath(s.from, s.to)} transform={`translate(${at.x} ${at.y})`} />
              {/each}
            </g>
          {/each}
        {/if}
      </svg>
    </div>
  {:else}
    <p class="note">Loading map…</p>
  {/if}

  {#if routing !== null && !open && def && board}
    <RoutesPanel
      {def} {board} {routes} {money} {online} {send}
      companies={floated}
      company={routing}
      onpick={showRoutes}
      onclose={() => { routing = null; routes = null; }}
    />
  {/if}

  {#if open && def && board}
    <section class="sheet" aria-label="Edit hex">
      <div class="row">
        <strong>{open.hex.coord} {open.hex.name ?? ''}</strong>
        {#if changed && currentChoice && lying && currentChoice.rots.length > 1}
          <button
            disabled={!online}
            onclick={() => lay({ tile: lying!.tile, rot: nextRotation(currentChoice!, lying!.rot) })}
          >⟳ Rotate</button>
        {/if}
        {#if changed}
          <button disabled={!online} onclick={() => lay(open!.base, open!.wasEntered)}>Undo</button>
        {/if}
        <button class="done" onclick={() => (open = null)}>Close</button>
      </div>

      {#if open.hex.tile.color !== 'gray'}
        <div class="tiles">
          {#each choices as choice (choice.tile.id)}
            {@const isLying = lying?.tile === choice.tile.id}
            {@const rot = isLying ? lying!.rot : choice.rots[0]}
            <button
              class="tile"
              class:selected={isLying}
              disabled={!online}
              aria-label={`Tile ${choice.tile.id}`}
              onclick={() => lay({ tile: choice.tile.id!, rot: isLying ? nextRotation(choice, rot) : rot })}
            >
              <svg viewBox={`${-SIDE - 2} ${-HALF - 2} ${2 * SIDE + 4} ${2 * HALF + 4}`}>
                <TileArt tile={tileOn(def, open.hex, { tile: choice.tile.id!, rot })} />
              </svg>
              <small>#{choice.tile.id} · {choice.left - (isLying ? 1 : 0)} left</small>
            </button>
          {:else}
            <p>No tile can be laid here now.</p>
          {/each}
        </div>
        <div class="row">
          <label><input type="checkbox" bind:checked={showAll} /> Show all tiles (corrections)</label>
          {#if lying}
            <button disabled={!online} onclick={() => lay(undefined, open!.wasEntered)}>Remove tile</button>
          {/if}
        </div>
      {/if}

      {#if open.hex.tile.kind === 'city'}
        <div class="row">
          <span>Stations:</span>
          {#each Object.keys(def.homes).filter((c) => def!.homes[c] !== open!.hex.coord) as company (company)}
            {@const on = (board.tokens[open.hex.coord] ?? []).includes(company)}
            {@const c = colors(company)}
            <button
              class="company"
              class:acting={company === open.turn?.company}
              aria-pressed={on}
              disabled={!online}
              style={on ? `background:${c.background};color:${c.text}` : `border-color:${c.background}`}
              onclick={() => send({ op: 'token', hex: open!.hex.coord, company, on: !on })}
            >{company}</button>
          {/each}
        </div>
      {/if}
    </section>
  {/if}
</div>

<style>
  .screen { display: flex; flex-direction: column; height: 100dvh; background: #eef1f3; }
  header, .missed, .row { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; }
  header { padding: 0.5rem 0.75rem; background: #2c3e50; color: #fff; }
  header a { color: #fff; text-decoration: none; font-size: 1.4rem; padding: 0 0.4rem; }
  .turn { font-weight: 600; }
  .offline { color: #ffd479; }
  .missed { padding: 0.4rem 0.75rem; background: #fff3cd; }
  .error { margin: 0; padding: 0.4rem 0.75rem; background: #f8d7da; color: #842029; }
  .note { padding: 1rem; }
  button {
    min-height: 2.5rem; padding: 0 0.75rem; border: 2px solid #aeb8c2; border-radius: var(--border-radius);
    background: #fff; color: #333; font: inherit; cursor: pointer; touch-action: manipulation;
  }
  button:disabled { opacity: 0.5; cursor: default; }
  button.selected { border-color: #d6336c; }
  .map { flex: 1; min-height: 0; overflow: auto; }
  .map svg { display: block; width: 100%; min-width: 720px; max-height: 100%; min-height: 560px; }
  .map g { cursor: pointer; outline: none; }
  .map text { text-anchor: middle; font-size: 9px; font-weight: 600; pointer-events: none; }
  .map .route { fill: none; stroke-width: 6; stroke-linecap: round; pointer-events: none; }
  .routes { margin-left: auto; }
  .name { fill: #20262d; stroke: rgba(255, 255, 255, 0.85); stroke-width: 2.5px; paint-order: stroke; }
  .cost { fill: #6b4f2a; }
  .sheet {
    display: flex; flex-direction: column; gap: 0.6rem; max-height: 50dvh; overflow-y: auto;
    padding: 0.75rem; background: #fff; box-shadow: 0 -4px 12px rgba(0, 0, 0, 0.2);
  }
  .done { margin-left: auto; }
  .tiles { display: flex; gap: 0.5rem; overflow-x: auto; flex-shrink: 0; }
  .tiles p { margin: 0; }
  .tile { flex: 0 0 6.5rem; padding: 0.3rem; }
  .tile svg { display: block; width: 100%; }
  .company { min-width: 3rem; }
  .company.acting { box-shadow: 0 0 0 3px #d6336c; }
</style>
