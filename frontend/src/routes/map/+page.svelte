<script lang="ts">
  import { tick } from 'svelte';
  import { innerHeight, innerWidth } from 'svelte/reactivity/window';
  import { page } from '$app/state';
  import { backendOf } from '$lib/endpoint';
  import { GameWebSocketClient } from '$lib/websocket';
  import { gameState, connectionStatus } from '$lib/stores';
  import { companyStyle, resolveCompanyColors } from '$lib/companyColors';
  import { SIDE, HALF, bonusesOf, candidates, center, edgePoint, edgeSide, homeStop, neighbor, parentOf, redAreas, areaOf, routeColors, segmentPath, stopsOf, tileOn, type Candidate } from '$lib/board';
  import TileArt from '$lib/components/TileArt.svelte';
  import RoutesPanel from '$lib/components/RoutesPanel.svelte';
  import SetupPanel from '$lib/components/SetupPanel.svelte';
  import type { Board, MapDef, MapEdit, MapHex, MapTurn, Placed, Routes, Tile } from '$lib/types';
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
  /** Tiles this page has sent for the open hex and not yet seen come back. */
  let sent: string[] = [];
  let showAll = $state(false);
  let setup = $state(false);
  /** Who earns a bonus added next; '' for everyone. */
  let bonusFor = $state('');
  let picked = $state.raw<MapTurn | null>(null);
  let showMissed = $state(false);

  let mapEl = $state<HTMLDivElement | null>(null);
  /** The one hex Tab stops at; the arrow keys move it. */
  let cursor = $state('');
  /** The game whose map has been scrolled to its starting place. */
  let placedFor = '';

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
    cursor = '';
    placedFor = '';
    gameState.set(null);
    const connection = new GameWebSocketClient(host, port, wanted, (payload, message) => {
      error = message;
      if (!payload) {
        sent = [];
        return;
      }
      if (payload.def) {
        def = payload.def;
        open = null; // a (re)connect may bring a different game
      }
      if (open && board && payload.board) followOthers(board, payload.board);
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

  // 1860 companies that may lay no track still run trains, without a turn on the map.
  let runner = $derived(turn?.company ?? (def?.fromGame && game?.round === 'OR' ? game.activeCompany : undefined));

  let view = $derived.by(() => {
    if (!def) return { box: '0 0 1 1', width: 1, height: 1 };
    const points = def.hexes.map((h) => center(h.coord, def!.pointy, def!.swapAxes));
    const [wide, high] = def.pointy ? [HALF, SIDE] : [SIDE, HALF];
    const left = Math.min(...points.map((p) => p.x)) - wide - 4;
    const top = Math.min(...points.map((p) => p.y)) - high - 4;
    const right = Math.max(...points.map((p) => p.x)) + wide + 4;
    const bottom = Math.max(...points.map((p) => p.y)) + high + 4;
    return { box: `${left} ${top} ${right - left} ${bottom - top}`, width: right - left, height: bottom - top };
  });

  // The window decides the scale, not the room a sheet leaves: a hex keeps its
  // size and place when it is opened. Small screens scroll.
  const HEADER = 64;
  const NOTICES = 60;
  let unvalued = $derived(def?.values && board ? redAreas(def).filter((h) => !board!.values[areaOf(h)]).length : 0);
  let noticed = $derived(missed.length > 0 || unvalued > 0);
  let scale = $derived.by(() => {
    const [w, h] = [innerWidth.current ?? 1280, innerHeight.current ?? 800];
    const smallest = w <= 900 ? 0.77 : Math.min(0.77, 560 / view.height);
    return Math.max(smallest, Math.min(w / view.width, (h - HEADER - (noticed ? NOTICES : 0)) / view.height));
  });

  /** The hex to start at: the home or first station of the company that is operating. */
  function startHex(): string {
    const company = activeTurn?.company ?? (game?.round === 'OR' ? game.activeCompany : '') ?? '';
    const station = Object.keys(board?.tokens ?? {}).find((at) => board!.tokens[at].includes(company));
    const coord = (company && (def?.homes[company] ?? station?.split('/')[0])) || '';
    if (coord) return coord;
    const middle = def!.hexes
      .map((h) => ({ coord: h.coord, at: center(h.coord, def!.pointy, def!.swapAxes) }))
      .sort((a, b) => fromMiddle(a.at) - fromMiddle(b.at));
    return middle[0]?.coord ?? '';
  }

  function fromMiddle(at: { x: number; y: number }): number {
    const [left, top] = view.box.split(' ').map(Number);
    return Math.hypot(at.x - left - view.width / 2, at.y - top - view.height / 2);
  }

  const hexEl = (coord: string) => mapEl?.querySelector<SVGGElement>(`[data-hex="${coord}"]`) ?? null;

  $effect(() => {
    if (!mapEl || !def || !board || !game || placedFor === gameName) return;
    placedFor = gameName;
    cursor = startHex();
    tick().then(() => hexEl(cursor)?.scrollIntoView({ block: 'center', inline: 'center' }));
  });

  // Opening a hex shows its tiles below the map: keep the hex itself in view.
  $effect(() => {
    if (open) hexEl(open.hex.coord)?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  });

  const ARROWS: Record<string, [number, number]> = {
    ArrowUp: [0, -1], ArrowDown: [0, 1], ArrowLeft: [-1, 0], ArrowRight: [1, 0],
  };

  function onHexKey(event: KeyboardEvent, hex: MapHex) {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      openHex(hex);
      return;
    }
    const arrow = ARROWS[event.key];
    if (!arrow || !def) return;
    event.preventDefault();
    const from = center(hex.coord, def.pointy, def.swapAxes);
    let next = '';
    let shortest = Infinity;
    for (const other of def.hexes) {
      const to = center(other.coord, def.pointy, def.swapAxes);
      const along = (to.x - from.x) * arrow[0] + (to.y - from.y) * arrow[1];
      const aside = Math.abs((to.x - from.x) * arrow[1]) + Math.abs((to.y - from.y) * arrow[0]);
      if (along < 1 || aside > along * 1.8) continue;
      if (along + aside * 1.5 < shortest) [next, shortest] = [other.coord, along + aside * 1.5];
    }
    if (!next) return;
    cursor = next;
    const el = hexEl(next);
    el?.focus({ preventScroll: true });
    el?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }

  /** What had the focus before a sheet opened. */
  let before: HTMLElement | SVGElement | null = null;

  /** Moves the focus into a sheet, and back when it closes. */
  function sheetFocus(node: HTMLElement) {
    before = document.activeElement as HTMLElement | null;
    node.querySelector<HTMLElement>('section')?.focus({ preventScroll: true });
    return {
      destroy() {
        if (node.contains(document.activeElement) || document.activeElement === document.body) {
          before?.focus({ preventScroll: true });
        }
      },
    };
  }

  function onEscape(event: KeyboardEvent) {
    if (event.key !== 'Escape') return;
    if (open) open = null;
    else if (setup) setup = false;
    else if (routing !== null) { routing = null; routes = null; }
    else showMissed = false;
  }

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

  const money = (value: number) => `${game?.currency ?? '$'}${value.toLocaleString()}`;
  let companies = $derived(
    Object.keys(def?.homes ?? {}).length
      ? Object.keys(def!.homes)
      : Object.keys(game?.companies ?? {}).filter((name) => game!.companies[name].status !== 'LIQUIDATED').sort()
  );
  /** 1846 Independent Railroads run trains without ever floating. */
  let floated = $derived(
    [
      ...companies.filter((name) => game?.companies[name]?.floated && game.companies[name].status !== 'NATIONALISED'),
      ...companies.filter((name) => board?.homes?.[name] === 'station'),
    ].map((name) => ({ name, ...colors(name) }))
  );
  let privates = $derived(
    Object.values(game?.privates ?? {}).filter((p) => p.owner === routing && !p.closed).map((p) => p.name)
  );
  let quakeReady = $derived.by(() => {
    if (!def?.quakeHex || !board?.newest) return false;
    const newest = def.trains.findIndex((t) => t.name === board!.newest);
    const quake = def.trains.findIndex((t) => t.name === def!.quakeTrain);
    return quake >= 0 && newest >= quake;
  });
  let valueStep = $derived.by(() => {
    if (!def) return 0;
    const i = def.trains.findIndex((t) => t.name === board?.newest);
    return def.trains[i >= 0 ? i : 0]?.step ?? 0;
  });

  function portCount(hex: MapHex, tile: Tile): number {
    if (hex.ports) return hex.ports;
    if (hex.port) return 1;
    if (def?.jointRoutes && hex.tile.color === 'blue') {
      return Math.max(1, stopsOf(tile).filter((s) => s.kind === 'offboard').length);
    }
    return 0;
  }

  let sharedRedEdges = $derived.by(() => {
    if (!def) return [];
    const byCoord = new Map(def.hexes.map((h) => [h.coord, h]));
    const out: { x1: number; y1: number; x2: number; y2: number }[] = [];
    for (const hex of def.hexes) {
      if (hex.tile.color !== 'red') continue;
      for (let edge = 0; edge < 3; edge++) {
        const next = byCoord.get(neighbor(hex.coord, edge, def.pointy, def.swapAxes));
        if (!next || next.tile.color !== 'red') continue;
        if (hex.group && next.group && hex.group !== next.group) continue;
        const at = center(hex.coord, def.pointy, def.swapAxes);
        const [a, b] = edgeSide(edge, def.pointy);
        out.push({ x1: at.x + a.x, y1: at.y + a.y, x2: at.x + b.x, y2: at.y + b.y });
      }
    }
    return out;
  });

  function townHint(tile: Tile): string {
    const towns = stopsOf(tile).filter((s) => s.kind === 'town');
    if (!towns.length) return '';
    const edges = towns.map((s) => [...(s.edges ?? [])].sort((a, b) => a - b).join(''));
    return `${towns.length} town${towns.length > 1 ? 's' : ''} ${edges.join(' / ')}`;
  }

  function countLeft(choice: Candidate, lying: Placed | undefined): number {
    if (!Number.isFinite(choice.left)) return choice.left;
    const hidden = !!choice.tile.id?.includes('_');
    const usesSlot = !!lying && (lying.tile === choice.tile.id ||
      (hidden && parentOf(lying.tile) === parentOf(choice.tile.id!)));
    return choice.left - (usesSlot ? 1 : 0);
  }
  let openTile = $derived(def && board && open ? tileOn(def, open.hex, lying, board.values) : null);
  let cityStops = $derived(
    openTile ? stopsOf(openTile).map((stop, i) => ({ stop, i })).filter(({ stop }) => stop.kind === 'city') : []
  );

  function showRoutes(company: string) {
    if (company !== routing) routes = null;
    routing = company;
    open = null;
    setup = false;
  }

  const placedKey = (p: Placed | undefined) => (p ? `${p.tile}/${p.rot}` : '');

  /** When somebody else changes the open hex, the choices start from their tile. */
  function followOthers(before: Board, after: Board) {
    if (!open) return;
    const coord = open.hex.coord;
    const now = placedKey(after.tiles[coord]);
    const mine = sent.indexOf(now);
    if (mine >= 0) {
      sent = sent.slice(mine + 1);
    } else if (now !== placedKey(before.tiles[coord])) {
      open = { ...open, base: after.tiles[coord] };
    }
  }

  function openHex(hex: MapHex) {
    if (hex.tile.kind === 'offboard' && !def?.values && !def?.bonusValues?.length) return;
    if (hex.tile.color === 'gray' && hex.tile.kind !== 'city') return;
    showAll = false;
    setup = false;
    bonusFor = '';
    sent = [];
    cursor = hex.coord;
    open = { hex, base: board?.tiles[hex.coord], turn, wasEntered: turn?.entered ?? false };
  }

  function lay(placed: Placed | undefined, entered = true) {
    if (!open) return;
    const edit: MapEdit = { op: 'tile', hex: open.hex.coord, tile: placed?.tile ?? '', rot: placed?.rot ?? 0 };
    if (open.turn) edit.turn = { ...open.turn, entered };
    sent = [...sent, placedKey(placed)];
    send(edit);
  }

  function nextRotation(choice: Candidate, rot: number): number {
    return choice.rots[(choice.rots.indexOf(rot) + 1) % choice.rots.length];
  }

  const colors = (company: string) =>
    resolveCompanyColors(game?.rulesProfile?.variant ?? '1889 Shikkoku', company, game?.companies[company]);

  /** Stations on stop `slot` of a hex; all in the first once a hex has one stop. */
  function stations(coord: string, tile: Tile, slot = 0) {
    if (!def || !board) return [];
    const suffix: string[] = [];
    if (slot === 0 && !(tile.more?.length)) {
      for (let n = 2; n < 8; n++) {
        const key = `${coord}/${n}`;
        if (board.tokens[key]?.length) suffix.push(...board.tokens[key]);
      }
    }
    const tokens = slot > 0 ? (board.tokens[`${coord}/${slot + 1}`] ?? []) : [...(board.tokens[coord] ?? []), ...suffix];
    const hex = def.hexes.find((h) => h.coord === coord);
    const homes = hex
      ? Object.keys(def.homes).filter(
          (company) => def!.homes[company] === coord && homeStop(def!, board!, hex, tile, company) === slot
        )
      : [];
    const citySlots = stopsOf(tile)[slot]?.slots || 1;
    // An unfloated 1862 home does not reserve a slot, so it is only a hint while the city is empty.
    const present = (name: string) => game?.companies[name]?.floated || board!.homes?.[name] === 'station';
    const shown = homes.filter((name) => {
      const held = board!.homes?.[name];
      if (held === 'free') return false;
      return present(name) || held === 'removed' || !tokens.length || (!def!.jointRoutes && citySlots > tokens.length);
    });
    return [
      ...shown.map((name) => ({ name, ...colors(name), faded: !present(name) })),
      // A bankrupt 1860 company's stations are turned over until it floats again.
      ...tokens.map((name) => ({ name, ...colors(name), faded: !!def!.fromGame && !present(name) })),
    ];
  }

  const turnName = (t: MapTurn) => `${t.company} · OR ${t.round}.${t.or}`;
</script>

<svelte:window onkeydown={onEscape} />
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
    {#if quakeReady && def?.quakeHex}
      <button
        disabled={!online}
        onclick={() => send({ op: 'quake', hex: def!.quakeHex })}
      >Messina earthquake</button>
    {/if}
    {#if def?.values}
      <button class="right" onclick={() => { setup = !setup; open = null; routing = null; routes = null; }}>Setup</button>
    {/if}
    {#if def && board}
      <button
        class:right={!def.values}
        onclick={() => showRoutes(routing || (floated.find((c) => c.name === runner) ?? floated[0])?.name || '')}
      >{routing && routes ? `${routing} ${money(routes.total)}` : 'Best routes'}</button>
    {/if}
    {#if !online}<span class="offline">Offline, reconnecting…</span>{/if}
  </header>

  {#if missed.length || (unvalued && !setup)}
    <div class="notices">
    {#if missed.length}
    <div class="missed" data-testid="missed">
      {#if missed.length > 1}
        <button aria-expanded={showMissed} onclick={() => (showMissed = !showMissed)}>
          {missed.length} turns without a tile {showMissed ? '▴' : '▾'}
        </button>
      {:else}
        <span>No tile entered:</span>
      {/if}
      {#if missed.length === 1 || showMissed}
        {#each missed as t (turnName(t))}
          <button
            class:selected={picked && sameTurn(t, picked)}
            onclick={() => {
              picked = picked && sameTurn(t, picked) ? null : t;
              showMissed = false;
            }}
          >{turnName(t)}</button>
        {/each}
      {/if}
    </div>
  {/if}
    {#if unvalued && !setup}
      <span>{unvalued} red {unvalued === 1 ? 'area has' : 'areas have'} no value yet. Enter them under Setup.</span>
    {/if}
    </div>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if unsupported}
    <p class="note">This game has no map yet. 1889, 18USA, 1830, 1846, 1849, 1860 and 1862 have maps.</p>
  {:else if def && board}
    <div class="map" bind:this={mapEl}>
      <svg
        viewBox={view.box}
        style={`width:${Math.round(view.width * scale)}px;height:${Math.round(view.height * scale)}px`}
        role="group"
        aria-label="Map. Arrow keys move between hexes, Enter opens one."
      >
        {#each def.hexes as hex (hex.coord)}
          {@const at = center(hex.coord, def.pointy, def.swapAxes)}
          {@const placed = board.tiles[hex.coord]}
          {@const tile = tileOn(def, hex, placed, board.values)}
          {@const ew = hex.ew ?? tile.ew ?? 0}
          <g
            transform={`translate(${at.x} ${at.y})`}
            role="button"
            tabindex={hex.coord === cursor ? 0 : -1}
            data-hex={hex.coord}
            aria-label={`${hex.coord} ${hex.name ?? ''}`.trim()}
            data-tile={placed ? `${placed.tile}/${placed.rot}` : ''}
            onclick={() => openHex(hex)}
            onkeydown={(e) => onHexKey(e, hex)}
          >
            <TileArt {tile} pointy={def.pointy} step={def.jointRoutes || def.haltRoutes ? valueStep : undefined} stations={stopsOf(tile).map((_, i) => stations(hex.coord, tile, i))} />
            {#if ew > 0}
              <text class="ew" x={def.pointy ? 27 : 32} y={def.pointy ? -14 : 5}>+{ew}</text>
            {/if}
            {#each Array(portCount(hex, tile)) as _, p (p)}
              <text class="port" x={-34 + 12 * p} y={def.pointy ? 22 : 24}>⚓</text>
            {/each}
            {#each hex.closed ?? [] as edge (edge)}
              {@const [a, b] = edgeSide(edge, def.pointy)}
              <line class="closed" x1={a.x} y1={a.y} x2={b.x} y2={b.y} />
            {/each}
            {#each hex.costs ?? [] as { edge, cost }, i (i)}
              {@const at = edgePoint(edge, def.pointy)}
              <text class="edge-cost" x={at.x * 0.72} y={at.y * 0.72 + 3}>{cost}</text>
            {/each}
            {#if !placed && hex.cost}<text class="cost" x={def.pointy ? 0 : 20} y={def.pointy ? -33 : -31}>▲{hex.cost}</text>{/if}
            {#each bonusesOf(def, board, hex) as bonus, i (i)}
              {@const c = bonus.company ? colors(bonus.company) : { background: '#fff8d6', text: '#20262d' }}
              <g class="bonus" transform={`translate(27 ${-9 + 13 * i})`}>
                <rect x="-14" y="-6" width="28" height="12" rx="3" fill={c.background} stroke="#20262d" />
                <text y="3.5" fill={c.text}>+{bonus.value}</text>
              </g>
            {/each}
            <text class="name" y={def.pointy ? 30 : 37}>{hex.name ?? (hex.group ? '' : hex.coord)}</text>
            <circle class="cursor" r={HALF - 3} />
            {#if open?.hex.coord === hex.coord}
              <circle r={HALF - 3} fill="none" stroke="#d6336c" stroke-width="4" />
            {/if}
          </g>
        {/each}
        {#each sharedRedEdges as l, i (i)}
          <line class="red-join-cover" x1={l.x1} y1={l.y1} x2={l.x2} y2={l.y2} />
          <line class="red-join" x1={l.x1} y1={l.y1} x2={l.x2} y2={l.y2} />
        {/each}
        {#if routing && routes}
          {#each routes.routes as route, i (i)}
            <g class="route" data-testid="route" stroke={routeColors[i % routeColors.length]}>
              {#each route.track as s, k (k)}
                {@const at = center(s.hex, def.pointy, def.swapAxes)}
                {@const hex = def.hexes.find((h) => h.coord === s.hex)!}
                <path d={segmentPath(s.from, s.to, tileOn(def, hex, board.tiles[s.hex]), def.pointy)} transform={`translate(${at.x} ${at.y})`} />
              {/each}
            </g>
          {/each}
        {/if}
      </svg>
    </div>
  {:else}
    <p class="note">Loading map…</p>
  {/if}

  {#if setup && !open && def && board}
    <div class="sheet-holder" use:sheetFocus>
      <SetupPanel {def} {board} {online} {send} onclose={() => (setup = false)} />
    </div>
  {/if}

  {#if routing !== null && !open && def && board}
    <div class="sheet-holder" use:sheetFocus>
      <RoutesPanel
        {def} {board} {routes} {privates} {money} {online} {send}
        companies={floated}
        company={routing}
        onpick={showRoutes}
        onclose={() => { routing = null; routes = null; }}
      />
    </div>
  {/if}

  {#if open && def && board}
    <div class="sheet-holder" use:sheetFocus>
    <section class="sheet" aria-label="Edit hex" tabindex="-1">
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

      {#if open.hex.tile.color !== 'gray' && open.hex.tile.color !== 'red' && open.hex.tile.color !== 'blue'}
        <div class="tiles">
          {#each choices as choice (choice.tile.id)}
            {@const isLying = lying?.tile === choice.tile.id}
            {@const rot = isLying ? lying!.rot : choice.rots[0]}
            {@const hiddenTile = !!choice.tile.id?.includes('_')}
            {@const left = countLeft(choice, lying)}
            <button
              class="tile"
              class:selected={isLying}
              disabled={!online}
              aria-label={`Tile ${choice.tile.id}`}
              title={`Tile ${choice.tile.id}`}
              onclick={() => lay({ tile: choice.tile.id!, rot: isLying ? nextRotation(choice, rot) : rot })}
            >
              <svg viewBox={`${-SIDE - 2} ${-SIDE - 2} ${2 * SIDE + 4} ${2 * SIDE + 4}`}>
                <TileArt tile={tileOn(def, open.hex, { tile: choice.tile.id!, rot })} pointy={def.pointy} step={def.jointRoutes || def.haltRoutes ? valueStep : undefined} />
              </svg>
              <small>
                {#if hiddenTile}
                  <strong>#{parentOf(choice.tile.id!)}</strong>
                  <span class="hint">{townHint(choice.tile)}</span>
                {:else}
                  #{choice.tile.id}
                {/if}
                {Number.isFinite(left) ? ` · ${left} left` : ''}
              </small>
            </button>
          {:else}
            <p>No tile can be laid here now.</p>
          {/each}
        </div>
        <div class="row">
          <label><input type="checkbox" bind:checked={showAll} /> Show all tiles ({def.values ? 'special tiles, corrections' : 'corrections'})</label>
          {#if lying}
            <button disabled={!online} onclick={() => lay(undefined, open!.wasEntered)}>Remove tile</button>
          {/if}
        </div>
      {/if}

      {#if cityStops.length}
        {#each cityStops as { i }, k (i)}
          <div class="row">
            <span>{cityStops.length > 1 ? `City ${k + 1}:` : 'Stations:'}</span>
            {#each companies.filter((c) => def!.homes[c] !== open!.hex.coord || cityStops.length > 1) as company (company)}
              {@const on = stations(open.hex.coord, openTile!, i).some((s) => s.name === company)}
              {@const c = colors(company)}
              <button
                class="company"
                class:acting={company === open.turn?.company}
                aria-pressed={on}
                disabled={!online}
                style={on ? companyStyle(c) : `border-color:${c.background}`}
                onclick={() => send({ op: 'token', hex: open!.hex.coord, company, on: !on, stop: i })}
              >{company}</button>
            {/each}
          </div>
        {/each}
      {/if}

      {#if def.values && open.hex.tile.color === 'red'}
        <label class="row">
          Value:
          <select
            disabled={!online}
            value={board.values[areaOf(open.hex)] ?? ''}
            onchange={(e) => send({ op: 'value', hex: open!.hex.coord, value: e.currentTarget.value })}
          >
            <option value="">not set</option>
            {#each def.values as value (value)}<option>{value}</option>{/each}
          </select>
        </label>
      {/if}
      {#if def.bonusValues?.length || def.values}
        <div class="row">
          <span>Bonus:</span>
          {#each bonusesOf(def, board, open.hex) as bonus, i (i)}
            <button
              class="placed"
              disabled={!online}
              aria-label={`Remove +${bonus.value}`}
              onclick={() => send({ op: 'bonus', hex: open!.hex.coord, value: bonus.value, company: bonus.company, on: false })}
            >+{bonus.value} {bonus.company ?? ''} ✕</button>
          {/each}
          {#each (def.bonusValues ?? ['10', '20', '10/20']).filter((value) =>
            value !== '40' || !def!.hexes.some((h) => (h.ports ?? 0) === 2) || (open!.hex.ports ?? 0) >= 2
          ) as value (value)}
            <button
              disabled={!online}
              aria-label={`Add +${value}`}
              title={value === '40' ? 'Steamboat: choose a company below' : undefined}
              onclick={() => send({ op: 'bonus', hex: open!.hex.coord, value, company: bonusFor, on: true })}
            >+{value}</button>
          {/each}
          <label>
            for
            <select bind:value={bonusFor}>
              <option value="">everyone</option>
              {#each companies as company (company)}<option>{company}</option>{/each}
            </select>
          </label>
        </div>
      {/if}
    </section>
    </div>
  {/if}
</div>

<style>
  .screen { display: flex; flex-direction: column; height: 100dvh; background: #eef1f3; color: #333; color-scheme: light; --focus: #0b5cad; }
  header, .notices, .missed, .row { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; }
  header { padding: 0.5rem 0.75rem; background: var(--page); color: var(--ink); --focus: #8cc8ff; }
  header a { color: inherit; text-decoration: none; font-size: 1.4rem; padding: 0 0.4rem; }
  header strong { font-size: 1.25rem; font-weight: 700; }
  header button { border-color: transparent; background: var(--stripe); color: inherit; font-weight: 600; }
  .turn { font-size: 1.1rem; font-weight: 600; }
  .offline { color: var(--lamp); font-weight: 600; }
  .notices { column-gap: 1rem; padding: 0.4rem 0.75rem; background: #fff3cd; }
  .error { margin: 0; padding: 0.4rem 0.75rem; background: #f8d7da; color: #842029; }
  .note { padding: 1rem; }
  button {
    min-height: 2.5rem; padding: 0 0.75rem; border: 2px solid #aeb8c2; border-radius: var(--border-radius);
    background: #fff; color: #333; font: inherit; cursor: pointer; touch-action: manipulation;
  }
  select { min-height: 2.5rem; font: inherit; }
  .placed { background: #fff8d6; }
  button:disabled { opacity: 0.5; cursor: default; }
  button.selected { border-color: #d6336c; }
  .map { flex: 1; min-height: 0; overflow: auto; }
  .map svg { display: block; margin: 0 auto; max-width: none; }
  .map .cursor { display: none; fill: none; stroke: #1d5c8a; stroke-width: 5; }
  .map g:focus-visible > .cursor { display: block; }
  .sheet-holder { flex-shrink: 0; }
  .sheet:focus { outline: none; }
  .map g { cursor: pointer; outline: none; }
  .map svg, .tile svg { font-family: var(--font-map); }
  .map text { text-anchor: middle; font-size: 9px; font-weight: 600; pointer-events: none; }
  .map .route { fill: none; stroke-width: 6; stroke-linecap: round; pointer-events: none; }
  .right { margin-left: auto; }
  .map .bonus text { font-size: 8.5px; }
  .map .closed { stroke: #8c2f23; stroke-width: 5; stroke-linecap: round; pointer-events: none; }
  .map .edge-cost {
    fill: #7a2e1e; font-size: 7.5px;
    stroke: rgba(255, 255, 255, 0.9); stroke-width: 2.2px; paint-order: stroke;
  }
  .map .ew, .map .port {
    fill: #20262d; stroke: rgba(255, 255, 255, 0.9); stroke-width: 2.5px; paint-order: stroke;
  }
  .map .ew { font-size: 8.5px; }
  .map .port { font-size: 10.5px; fill: #1f4e6b; }
  .map .red-join-cover { stroke: #e08a7d; stroke-width: 2.8; pointer-events: none; }
  .map .red-join { stroke: rgba(91, 100, 112, 0.35); stroke-width: 0.7; pointer-events: none; }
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
  .tile small { display: flex; flex-wrap: wrap; justify-content: center; gap: 0.25rem; }
  .tile .hint { color: #5b6470; font-size: 0.78em; }
  .company { min-width: 3rem; padding-left: calc(0.75rem + var(--band, 0px)); }
  .company.acting { box-shadow: 0 0 0 3px #d6336c; }
</style>
