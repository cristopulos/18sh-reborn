<script lang="ts">
  import { routeColors } from '../board';
  import type { Board, MapDef, MapEdit, Routes } from '../types';

  let { def, board, companies, company, routes, money, online, send, onpick, onclose }: {
    def: MapDef;
    board: Board;
    companies: { name: string; background: string; text: string }[];
    company: string;
    routes: Routes | null;
    money: (value: number) => string;
    online: boolean;
    send: (edit: MapEdit) => void;
    onpick: (company: string) => void;
    onclose: () => void;
  } = $props();

  let newest = $derived(def.trains.findIndex((t) => t.name === board.newest));
  let usable = $derived(
    def.trains.filter((t) => !t.rusts || newest < def.trains.findIndex((o) => o.name === t.rusts))
  );
  let owned = $derived((board.trains[company] ?? []).filter((name) => usable.some((t) => t.name === name)));
  const place = (coord: string) => def.hexes.find((h) => h.coord === coord)?.name ?? coord;
</script>

<section class="sheet" aria-label="Best routes">
  <div class="row">
    {#each companies as c (c.name)}
      <button
        aria-pressed={c.name === company}
        style={c.name === company ? `background:${c.background};color:${c.text}` : `border-color:${c.background}`}
        onclick={() => onpick(c.name)}
      >{c.name}</button>
    {:else}
      <span>No company has floated yet.</span>
    {/each}
    <button class="close" onclick={onclose}>Close</button>
  </div>

  {#if company}
    <div class="row">
      <span>Trains:</span>
      {#each owned as name, i (i)}
        <button
          class="owned"
          disabled={!online}
          aria-label={`Remove ${name}-train`}
          onclick={() => send({ op: 'train', company, train: name, on: false })}
        >{name} ✕</button>
      {/each}
      <span>Add:</span>
      {#each usable as train (train.name)}
        <button
          disabled={!online}
          aria-label={`Add ${train.name}-train`}
          onclick={() => send({ op: 'train', company, train: train.name, on: true })}
        >+{train.name}</button>
      {/each}
    </div>

    {#if routes && owned.length}
      <ol>
        {#each routes.routes as route, i (i)}
          <li>
            <span class="swatch" style={`background:${routeColors[i % routeColors.length]}`}></span>
            <strong>{route.train}</strong>
            {#if route.stops.length}
              <strong>{money(route.value)}</strong>
              <span>{route.stops.map(place).join(' – ')}</span>
            {:else}
              <span>no route</span>
            {/if}
          </li>
        {/each}
      </ol>
      <p data-testid="total"><strong>Total {money(routes.total)}</strong></p>
      {#if !routes.proven}<p class="warning">Time ran out: a better combination may exist.</p>{/if}
    {/if}
  {/if}

  <label>
    Newest train bought by anyone:
    <select
      disabled={!online}
      value={newest < 0 ? def.trains[0].name : board.newest}
      onchange={(e) => send({ op: 'newest', train: e.currentTarget.value })}
    >
      {#each def.trains as train (train.name)}<option>{train.name}</option>{/each}
    </select>
  </label>
</section>

<style>
  .sheet {
    display: flex; flex-direction: column; gap: 0.6rem; max-height: 50dvh; overflow-y: auto;
    padding: 0.75rem; background: #fff; box-shadow: 0 -4px 12px rgba(0, 0, 0, 0.2);
  }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; }
  button, select {
    min-height: 2.5rem; min-width: 2.75rem; padding: 0 0.6rem; border: 2px solid #aeb8c2;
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
</style>
