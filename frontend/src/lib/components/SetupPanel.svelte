<script lang="ts">
  import { areaOf, redAreas } from '../board';
  import type { Board, MapDef, MapEdit } from '../types';

  let { def, board, online, send, onclose }: {
    def: MapDef;
    board: Board;
    online: boolean;
    send: (edit: MapEdit) => void;
    onclose: () => void;
  } = $props();

  let areas = $derived(redAreas(def));
  const name = (coord: string) => def.hexes.find((h) => h.coord === coord)?.name ?? coord;
</script>

<section class="sheet" aria-label="Setup" tabindex="-1">
  <div class="row">
    <strong>Metropolises</strong>
    <button class="close" onclick={onclose}>Close</button>
  </div>
  <div class="row">
    {#each Object.entries(def.metros ?? {}) as [coord, start] (coord)}
      {@const lying = board.tiles[coord]}
      {@const on = !!def.tiles.find((t) => t.id === lying?.tile)?.label}
      <button
        aria-pressed={on}
        class:on
        disabled={!online || (!!lying && lying.tile !== start.tile)}
        onclick={() => send({ op: 'tile', hex: coord, tile: on ? '' : start.tile, rot: start.rot })}
      >{name(coord)}</button>
    {/each}
  </div>
  <strong>Red areas</strong>
  <div class="areas">
    {#each areas as hex (hex.coord)}
      <label>
        {hex.name}
        <select
          disabled={!online}
          value={board.values[areaOf(hex)] ?? ''}
          onchange={(e) => send({ op: 'value', hex: hex.coord, value: e.currentTarget.value })}
        >
          <option value="">not set</option>
          {#each def.values ?? [] as value (value)}<option>{value}</option>{/each}
        </select>
      </label>
    {/each}
  </div>
</section>

<style>
  .sheet {
    display: flex; flex-direction: column; gap: 0.6rem; max-height: 50dvh; overflow-y: auto;
    padding: 0.75rem; background: #fff; box-shadow: 0 -4px 12px rgba(0, 0, 0, 0.2);
  }
  .sheet:focus { outline: none; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; }
  .areas { display: grid; grid-template-columns: repeat(auto-fill, minmax(17rem, 1fr)); gap: 0.5rem 1.5rem; }
  label { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; }
  button, select {
    min-height: 2.5rem; padding: 0 0.6rem; border: 2px solid #aeb8c2; border-radius: var(--border-radius);
    background: #fff; color: #333; font: inherit; cursor: pointer; touch-action: manipulation;
  }
  button:disabled { opacity: 0.5; cursor: default; }
  .on { background: #2c3e50; border-color: #2c3e50; color: #fff; }
  .close { margin-left: auto; }
</style>
