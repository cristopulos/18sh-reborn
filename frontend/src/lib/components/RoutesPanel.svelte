<script lang="ts">
  import { companyStyle, type CompanyColorEntry } from '../companyColors';
  import { routeColors } from '../board';
  import type { Board, MapDef, MapEdit, Routes } from '../types';

  let { def, board, companies, company, routes, privates, money, online, send, onpick, onclose }: {
    def: MapDef;
    board: Board;
    companies: ({ name: string } & CompanyColorEntry)[];
    company: string;
    routes: Routes | null;
    /** Private companies the company owns in the tracker. */
    privates: string[];
    money: (value: number) => string;
    online: boolean;
    send: (edit: MapEdit) => void;
    onpick: (company: string) => void;
    onclose: () => void;
  } = $props();

  let newest = $derived(def.trains.findIndex((t) => t.name === board.newest));
  const isObsolete = (t: { obsolete?: string }) =>
    !!t.obsolete && newest >= def.trains.findIndex((o) => o.name === t.obsolete);
  let usable = $derived(
    def.trains.filter(
      (t) => !t.car && (!t.rusts || newest < def.trains.findIndex((o) => o.name === t.rusts)) && !isObsolete(t)
    )
  );
  const kind = (name: string) => def.trains.find((t) => t.name === name);
  const isUsable = (name: string) => usable.some((t) => t.name === name);
  let owned = $derived(
    (board.trains[company] ?? []).filter(
      (name) => isUsable(name) || kind(name)?.lingers || kind(name)?.car || (kind(name) && isObsolete(kind(name)!))
    )
  );
  let cars = $derived(def.trains.filter((t) => t.car && !owned.includes(t.name)));
  // A printed home counts by itself; other companies start where their first station lies.
  let hasStation = $derived(
    Object.values(board.tokens).some((names) => names.includes(company)) ||
      (!!def.homes[company] && !['free', 'removed'].includes(board.homes?.[company] ?? ''))
  );
  /** An insolvent 1860 company leases a train; it must not have one of its own. */
  let lease = $derived(owned.length ? undefined : board.leases?.[company]);
  let runs = $derived(owned.length > 0 || !!lease);
  const eraNames = { southern: 'Southern Railway', british: 'British Rail' };
  const powerNames: Record<string, string> = {
    P17: 'Great Northern', P19: 'Union Switch', P30: 'Double Heading', MAIL: 'Mail Contract',
    LONDON: 'London rail link',
  };
  const groupNames: Record<string, string> = {
    North0: 'North', North1: 'North', North: 'North', NorthEast: 'North East',
    East: 'East', Denmark: 'Denmark', Holland: 'Holland', Midlands: 'Midlands',
    West: 'The West', London: 'London',
  };
  const place = (coord: string) => {
    const hex = def.hexes.find((h) => h.coord === coord);
    if (!hex) return coord;
    if (hex.name) return hex.name;
    return def.jointRoutes && hex.group ? (groupNames[hex.group] ?? hex.group) : coord;
  };
</script>

<section class="sheet" aria-label="Best routes" tabindex="-1">
  <div class="row">
    {#each companies as c (c.name)}
      <button
        aria-pressed={c.name === company}
        style={c.name === company ? companyStyle(c) : `border-color:${c.background}`}
        onclick={() => onpick(c.name)}
      >{c.name}</button>
    {:else}
      <span>No company has floated yet.</span>
    {/each}
    <button class="close" onclick={onclose}>Close</button>
  </div>

  {#if company}
    {#if def.fromGame}
      <p data-testid="trains">
        {#if owned.length}Trains: <strong>{owned.join(', ')}</strong>
        {:else if lease}No train: leases a <strong>{lease}</strong>
        {:else}No train{/if}
      </p>
    {:else}
      <div class="row">
        <span>Trains:</span>
        {#each owned as name, i (i)}
          <button
            class="owned"
            disabled={!online}
            aria-label={`Remove ${name}-train`}
            onclick={() => send({ op: 'train', company, train: name, on: false })}
          >{kind(name)?.car ? 'Pullman' : name}{isUsable(name) || kind(name)?.car ? '' : ' (last run)'} ✕</button>
        {/each}
        <span>Add:</span>
        {#each usable as train (train.name)}
          <button
            disabled={!online}
            aria-label={`Add ${train.name}-train`}
            onclick={() => send({ op: 'train', company, train: train.name, on: true })}
          >+{train.name}</button>
        {/each}
        {#each cars as car (car.name)}
          <button disabled={!online} onclick={() => send({ op: 'train', company, train: car.name, on: true })}>+Pullman</button>
        {/each}
      </div>
    {/if}
    {#if def.powers}
      <div class="row">
        <span>Private companies:</span>
        {#each def.powers as power (power)}
          {@const on = privates.includes(power) || (board.powers[company] ?? []).includes(power)}
          <button
            class:owned={on}
            aria-pressed={on}
            disabled={!online || privates.includes(power)}
            onclick={() => send({ op: 'power', company, value: power, on: !on })}
          >{power} {powerNames[power]}</button>
        {/each}
      </div>
    {/if}

    {#if !hasStation}
      <p class="missing" role="status">
        <strong>{company} has no home station on the map, so it cannot run a route.</strong>
        Close this, tap the hex of its home city, then tap {company} next to “Stations”.
      </p>
    {:else if routes && runs}
      <ol>
        {#each routes.routes as route, i (i)}
          <li>
            <span class="swatch" style={`background:${routeColors[i % routeColors.length]}`}></span>
            <strong>{route.train}</strong>
            {#if route.stops.length}
              <strong>{money(route.value)}</strong>
              {#if route.subsidy}<em>{money(route.subsidy)} subsidy (treasury)</em>{/if}
              <span>{route.stops.map(place).join(' – ')}</span>
              {#if route.passed?.length}<em>passes {route.passed.map(place).join(', ')}</em>{/if}
              {#if route.pullman}<em>with Pullman</em>{/if}
              {#if route.skips}<em>skips {place(route.skips)}</em>{/if}
              {#if route.extra}<em>one extra stop</em>{/if}
              {#if route.mail}<em>Mail Contract</em>{/if}
            {:else}
              <span>no route</span>
            {/if}
          </li>
        {/each}
      </ol>
      <p data-testid="total">
        <strong>Total {money(routes.total)}</strong>
        {#if def.jointRoutes || def.haltRoutes || routes.subsidy !== undefined || routes.revenue !== undefined}
          <span class="split">
            Revenue {money(routes.revenue ?? routes.total - (routes.subsidy ?? 0))} · Subsidy {money(routes.subsidy ?? 0)}
          </span>
        {/if}
      </p>
      {#if routes.leased}<p>Leased train: the company keeps this revenue and pays no dividend.</p>{/if}
      {#if !routes.proven}<p class="warning">Time ran out: a better combination may exist.</p>{/if}
    {/if}
  {/if}

  {#if def.fromGame}
    <p data-testid="stage">
      {board.era ? eraNames[board.era] : `Newest train: ${board.newest || 'none yet'}`}.
      Trains are entered in the terminal.
    </p>
  {:else}
    <label>
      Newest train bought by anyone:
      <select
        disabled={!online}
        value={newest < 0 ? def.trains[0].name : board.newest}
        onchange={(e) => send({ op: 'newest', train: e.currentTarget.value })}
      >
        {#each def.trains.filter((t) => !t.car) as train (train.name)}<option>{train.name}</option>{/each}
      </select>
    </label>
  {/if}
</section>

<style>
  .sheet {
    display: flex; flex-direction: column; gap: 0.6rem; max-height: 50dvh; overflow-y: auto;
    padding: 0.75rem; background: #fff; box-shadow: 0 -4px 12px rgba(0, 0, 0, 0.2);
  }
  .sheet:focus { outline: none; }
  .missing { padding: 0.6rem 0.75rem; border-radius: var(--border-radius); background: #fff3cd; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; }
  button, select {
    min-height: 2.5rem; min-width: 2.75rem; padding: 0 0.6rem 0 calc(0.6rem + var(--band, 0px)); border: 2px solid #aeb8c2;
    border-radius: var(--border-radius); background: #fff; color: #333; font: inherit;
    cursor: pointer; touch-action: manipulation;
  }
  button:disabled { opacity: 0.5; cursor: default; }
  .owned { background: #2c3e50; border-color: #2c3e50; color: #fff; }
  .close { margin-left: auto; }
  ol { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.3rem; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; }
  .swatch { width: 1.5rem; height: 0.5rem; border-radius: 0.25rem; }
  p { margin: 0; }
  .warning { color: #8a5a00; }
  .split { margin-left: 0.75rem; }
</style>
