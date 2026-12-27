<script lang="ts">
  import { SIDE, HALF, edgePoint, stopPoints, stopsOf } from '../board';
  import type { CompanyColorEntry } from '../companyColors';
  import type { Tile } from '../types';

  interface Station extends CompanyColorEntry {
    name: string;
    /** Reserved for a company that has not started yet. */
    faded?: boolean;
  }
  let { tile, stations = [], pointy = false, step }: {
    tile: Tile; stations?: Station[][]; pointy?: boolean; step?: number;
  } = $props();

  const fills: Record<string, string> = {
    white: '#e3ecd2',
    yellow: '#f5dc5a',
    green: '#7dbb6b',
    brown: '#c08a55',
    gray: '#b9bec4',
    red: '#e08a7d',
    blue: '#9cc4dd',
  };
  const corners = [[SIDE, 0], [SIDE / 2, HALF], [-SIDE / 2, HALF], [-SIDE, 0], [-SIDE / 2, -HALF], [SIDE / 2, -HALF]];
  let outline = $derived(corners.map(([x, y]) => (pointy ? [y, x] : [x, y])).join(' '));
  const slotSpots: Record<number, [number, number][]> = {
    1: [[0, 0]],
    2: [[-13, 0], [13, 0]],
    3: [[-13, 7], [13, 7], [0, -15]],
    4: [[-13, -13], [13, -13], [-13, 13], [13, 13]],
  };
  const compactSpots: Record<number, [number, number][]> = {
    1: [[0, 0]],
    2: [[-6, 0], [6, 0]],
    3: [[-6, 4], [6, 4], [0, -7]],
    4: [[-5, -5], [5, -5], [-5, 5], [5, 5]],
  };

  let stops = $derived(stopsOf(tile));
  let points = $derived(stopPoints(tile, pointy));
  const gaugeOfEdge = (stop: any, edge: number) =>
    stop.narrow?.includes(edge) ? 'narrow' : stop.dual?.includes(edge) ? 'dual' : 'normal';
  const gaugeOfPath = (a: number, b: number) =>
    tile.narrowPaths?.some(([x, y]) => (x === a && y === b) || (x === b && y === a)) ? 'narrow'
      : tile.dualPaths?.some(([x, y]) => (x === a && y === b) || (x === b && y === a)) ? 'dual' : 'normal';
  let tracks = $derived([
    ...(tile.paths ?? []).filter(([a, b]) => a !== b).map(([a, b]) => {
      const from = edgePoint(a, pointy);
      const to = edgePoint(b, pointy);
      return { d: `M${from.x} ${from.y}Q0 0 ${to.x} ${to.y}`, gauge: gaugeOfPath(a, b) };
    }),
    ...stops.flatMap((stop, i) =>
      (stop.edges ?? []).map((edge) => {
        const at = edgePoint(edge, pointy);
        const point = points[i] ?? { x: 0, y: 0 };
        return { d: `M${at.x} ${at.y}L${point.x} ${point.y}`, gauge: gaugeOfEdge(stop, edge) };
      })
    ),
    ...(tile.joins ?? []).map(([a, b]) => ({
      d: `M${points[a].x} ${points[a].y}L${points[b].x} ${points[b].y}`, gauge: 'normal',
    })),
  ]);
  let multi = $derived(stops.length > 1);
  let radius = $derived(stops.length >= 4 ? 8.5 : multi ? 10 : 12.5);
  let circleStops = $derived(
    stops.map((stop, i) => {
      const there = stations[i] ?? [];
      if (stop.kind === 'city') {
        const slots = Math.min(4, Math.max(stop.slots ?? 1, there.length, 1));
        const spots = (multi ? compactSpots : slotSpots)[slots];
        const point = points[i] ?? { x: 0, y: 0 };
        return {
          kind: 'city' as const,
          slots: spots.map(([x, y], k) => ({ x: point.x + x, y: point.y + y, station: there[k] as Station | undefined })),
        };
      }
      if (stop.kind === 'town' || stop.kind === 'halt') {
        return { kind: stop.kind, point: points[i] ?? { x: 0, y: 0 } };
      }
      return null;
    })
  );
  function shownRevenue(revenue?: string): string | undefined {
    if (!revenue || step === undefined) return revenue;
    const parts = revenue.split('/');
    return parts[Math.max(0, Math.min(step, parts.length - 1))];
  }
  let values = $derived(
    stops
      .map((stop, i) => ({ value: shownRevenue(stop.revenue), point: points[i] ?? { x: 0, y: 0 }, kind: stop.kind }))
      .filter((v) => v.value)
  );
</script>

<polygon points={outline} fill={fills[tile.color]} stroke="#5b6470" stroke-width="1.5" />
{#each tracks as { d } (d)}
  <path {d} fill="none" stroke="#fff" stroke-width="11" />
{/each}
{#each tracks as { d, gauge } (d)}
  {#if gauge === 'narrow'}
    <path {d} fill="none" stroke="#20262d" stroke-width="7" stroke-dasharray="8 6" />
  {:else if gauge === 'dual'}
    <path {d} fill="none" stroke="#20262d" stroke-width="7" />
    <path {d} fill="none" stroke="#fff" stroke-width="3" stroke-dasharray="4 6" />
  {:else}
    <path {d} fill="none" stroke="#20262d" stroke-width="7" />
  {/if}
{/each}
{#each circleStops as stop, i (i)}
  {#if stop?.kind === 'city'}
    {#each stop.slots as { x, y, station }, k (k)}
      <circle
        cx={x} cy={y} r={radius}
        fill={station && !station.faded ? station.background : '#fff'}
        stroke={station?.faded ? station.background : '#20262d'}
        stroke-width={station?.faded ? 3 : 2}
      />
      {#if station?.band && !station.faded}
        <circle
          class="band" cx={x} cy={y} r={radius - 2.2} stroke={station.band.color}
          stroke-width={station.band.kind === 'double' ? 1 : 2.4}
          stroke-dasharray={station.band.kind === 'striped' ? '3 3' : undefined}
        />
      {/if}
      {#if station}
        <text {x} y={y + (multi ? 3 : 4)} class="station" style={multi ? 'font-size:8.5px' : ''} fill={station.faded ? '#4a535d' : station.text}>{station.name}</text>
      {/if}
    {/each}
  {:else if stop?.kind === 'town'}
    <circle cx={stop.point.x} cy={stop.point.y} r={multi ? 6 : 7} fill="#20262d" stroke="#fff" stroke-width="2" />
  {:else if stop?.kind === 'halt'}
    <circle cx={stop.point.x} cy={stop.point.y} r="7" fill="#b9bec4" stroke="#20262d" stroke-width="1.5" />
    <text x={stop.point.x} y={stop.point.y + 3.5} class="halt">£</text>
  {/if}
{/each}
{#if !multi && values.length}
  {#if values[0].kind === 'offboard'}
    <text y="-6" class="value">{values[0].value}</text>
  {:else}
    <text y="-25" class="value">{values[0].value}</text>
  {/if}
{:else if multi}
  {#if values.length && values.every((v) => v.value === values[0].value)}
    <text y="-27" class="value">{values[0].value}</text>
  {:else}
    {#each values as v, i (i)}
      <text
        x={v.point.x}
        y={v.point.y + (v.kind === 'offboard' ? 4 : v.point.y >= 0 ? 14 : -10)}
        class="value multi-value"
      >{v.value}</text>
    {/each}
  {/if}
{/if}
{#if tile.label}
  <text x={pointy ? -27 : -33} y={pointy ? -14 : 5} class="label">{tile.label}</text>
{/if}

<style>
  text {
    text-anchor: middle;
    font-weight: 700;
    pointer-events: none;
    user-select: none;
  }
  .band { fill: none; pointer-events: none; }
  .station { font-size: 10.5px; }
  .halt { font-size: 9.5px; fill: #20262d; }
  .value, .label {
    fill: #20262d;
    stroke: rgba(255, 255, 255, 0.85);
    stroke-width: 3px;
    paint-order: stroke;
  }
  .value { font-size: 12px; }
  .multi-value { font-size: 9.5px; }
  .label { font-size: 14px; }
</style>
