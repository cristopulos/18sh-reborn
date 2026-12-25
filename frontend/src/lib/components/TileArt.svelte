<script lang="ts">
  import { SIDE, HALF, edgePoint } from '../board';
  import type { Tile } from '../types';

  interface Station {
    name: string;
    background: string;
    text: string;
    /** Reserved for a company that has not started yet. */
    faded?: boolean;
  }
  let { tile, stations = [] }: { tile: Tile; stations?: Station[] } = $props();

  const fills: Record<string, string> = {
    white: '#e3ecd2',
    yellow: '#f5dc5a',
    green: '#7dbb6b',
    brown: '#c08a55',
    gray: '#b9bec4',
    red: '#e08a7d',
  };
  const outline = [
    [SIDE, 0], [SIDE / 2, HALF], [-SIDE / 2, HALF], [-SIDE, 0], [-SIDE / 2, -HALF], [SIDE / 2, -HALF],
  ].join(' ');
  const slotSpots: Record<number, [number, number][]> = {
    1: [[0, 0]],
    2: [[-13, 0], [13, 0]],
    3: [[-13, 7], [13, 7], [0, -15]],
  };

  let tracks = $derived([
    ...(tile.paths ?? []).map(([a, b]) => {
      const from = edgePoint(a);
      const to = edgePoint(b);
      return `M${from.x} ${from.y}Q0 0 ${to.x} ${to.y}`;
    }),
    ...(tile.edges ?? []).map((edge) => {
      const at = edgePoint(edge);
      return `M${at.x} ${at.y}L0 0`;
    }),
  ]);
  // More stations than slots only happens while the map needs correcting.
  let spots = $derived(slotSpots[Math.min(3, Math.max(tile.slots ?? 1, stations.length))]);
</script>

<polygon points={outline} fill={fills[tile.color]} stroke="#5b6470" stroke-width="1.5" />
{#each tracks as d (d)}
  <path {d} fill="none" stroke="#fff" stroke-width="11" />
{/each}
{#each tracks as d (d)}
  <path {d} fill="none" stroke="#20262d" stroke-width="7" />
{/each}
{#if tile.kind === 'city'}
  {#each spots as [x, y], i (i)}
    {@const station = stations[i]}
    <circle
      cx={x} cy={y} r="12.5"
      fill={station && !station.faded ? station.background : '#fff'}
      stroke={station?.faded ? station.background : '#20262d'}
      stroke-width={station?.faded ? 3 : 2}
    />
    {#if station}
      <text {x} y={y + 4} class="station" fill={station.faded ? '#4a535d' : station.text}>{station.name}</text>
    {/if}
  {/each}
{:else if tile.kind === 'town'}
  <circle r="7" fill="#20262d" stroke="#fff" stroke-width="2" />
{/if}
{#if tile.kind === 'offboard'}
  <text y="-6" class="value">{tile.revenue}</text>
{:else if tile.revenue}
  <text y="-25" class="value">{tile.revenue}</text>
{/if}
{#if tile.label}
  <text x="-33" y="5" class="label">{tile.label}</text>
{/if}

<style>
  text {
    text-anchor: middle;
    font-weight: 700;
    pointer-events: none;
    user-select: none;
  }
  .station { font-size: 10.5px; }
  .value, .label {
    fill: #20262d;
    stroke: rgba(255, 255, 255, 0.85);
    stroke-width: 3px;
    paint-order: stroke;
  }
  .value { font-size: 12px; }
  .label { font-size: 14px; }
</style>
