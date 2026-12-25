// board.ts - hex geometry and tile rules for the map page
import type { Board, MapDef, MapHex, Placed, Tile } from './types';

/** Hex side length in SVG units, and half the height of a hex. */
export const SIDE = 50;
export const HALF = (SIDE * Math.sqrt(3)) / 2;

/** Letter and number steps across each edge, clockwise from the bottom, or from the lower left on pointy maps. */
const flatSteps = [[0, 2], [-1, 1], [-1, -1], [0, -2], [1, -1], [1, 1]];
const pointySteps = [[1, -1], [0, -2], [-1, -1], [-1, 1], [0, 2], [1, 1]];

const nextColor: Record<string, string> = { white: 'yellow', yellow: 'green', green: 'brown', brown: 'gray' };
const colorOrder = ['white', 'yellow', 'green', 'brown', 'gray'];

export function center(coord: string, pointy = false): { x: number; y: number } {
  if (pointy) return { x: Number(coord.slice(1)) * HALF, y: (coord.charCodeAt(0) - 65) * SIDE * 1.5 };
  return { x: (coord.charCodeAt(0) - 65) * SIDE * 1.5, y: Number(coord.slice(1)) * HALF };
}

export function edgePoint(edge: number, pointy = false): { x: number; y: number } {
  const angle = (((pointy ? 120 : 90) + 60 * edge) * Math.PI) / 180;
  return { x: HALF * Math.cos(angle), y: HALF * Math.sin(angle) };
}

export function neighbor(coord: string, edge: number, pointy = false): string {
  const [letter, number] = (pointy ? pointySteps : flatSteps)[edge];
  return String.fromCharCode(coord.charCodeAt(0) + letter) + (Number(coord.slice(1)) + number);
}

export function rotate(tile: Tile, rot: number): Tile {
  const turn = (edge: number) => (edge + rot) % 6;
  return {
    ...tile,
    edges: tile.edges?.map(turn),
    second: tile.second?.map(turn),
    paths: tile.paths?.map(([a, b]) => [turn(a), turn(b)]),
  };
}

export function exits(tile: Tile): Set<number> {
  return new Set([...(tile.edges ?? []), ...(tile.second ?? []), ...(tile.paths ?? []).flat()]);
}

/** The track as comparable segments, whatever order it is listed in. */
function segments(tile: Tile): string[] {
  return [
    ...(tile.edges ?? []).map(String),
    ...(tile.second ?? []).map((e) => `second ${e}`),
    ...(tile.paths ?? []).map(([a, b]) => `${Math.min(a, b)}-${Math.max(a, b)}`),
  ].sort();
}

/** The name under which a red area's value is kept. */
export const areaOf = (hex: MapHex) => hex.group ?? hex.coord;

/** One hex for each red area, the one with its name. */
export function redAreas(def: MapDef): MapHex[] {
  return def.hexes.filter((h) => h.tile.color === 'red' && h.name);
}

/** Where the stop joined by an edge is drawn: two separate cities move apart. */
export function stopPoint(tile: Tile, second: boolean, pointy = false): { x: number; y: number } {
  if (!tile.second?.length) return { x: 0, y: 0 };
  const sides = tile.second.map((e) => edgePoint(e, pointy));
  const scale = (second ? 0.5 : -0.3) / sides.length;
  return { x: scale * sides.reduce((sum, p) => sum + p.x, 0), y: scale * sides.reduce((sum, p) => sum + p.y, 0) };
}

/** Whether the tile can go on a hex at all. */
function canGoOn(tile: Tile, hex: MapHex): boolean {
  if (tile.hex && tile.hex !== hex.coord) return false;
  if (tile.fits) return hex.tile.color === 'white' && (tile.fits === 'any' || hex.tile.kind === 'city');
  return (tile.kind ?? '') === (hex.tile.kind ?? '');
}

/** Colours that may be laid over `from`. From phase 5, 18USA cities start green and plain track may skip colours. */
function nextColors(def: MapDef, board: Board, from: Tile): string[] {
  const step = def.trains.find((t) => t.name === board.newest)?.step ?? 0;
  if (!def.values || step < 2) return [nextColor[from.color]];
  if (from.kind === 'city') return [from.color === 'white' ? 'green' : nextColor[from.color]];
  return colorOrder.slice(colorOrder.indexOf(from.color) + 1, step + 2);
}

/** The tile showing on a hex when `placed` lies there (nothing: the printed one). */
export function tileOn(
  def: MapDef, hex: MapHex, placed: Placed | undefined, values: Record<string, string> = {}
): Tile {
  if (hex.tile.color === 'red' && def.values) {
    return { ...hex.tile, revenue: hex.name ? values[areaOf(hex)] || '?' : '' };
  }
  const tile = placed && def.tiles.find((t) => t.id === placed.tile);
  return tile ? rotate(tile, placed.rot) : hex.tile;
}

export interface Candidate {
  tile: Tile;
  /** Allowed rotations, the ones joining most neighbouring track first. */
  rots: number[];
  left: number;
}

/**
 * Tiles that can go on `hex` over `base`. With `all`, every tile that fits the
 * hex in every rotation, for corrections.
 */
export function candidates(
  def: MapDef,
  board: Board,
  hex: MapHex,
  base: Placed | undefined,
  all = false
): Candidate[] {
  const from = tileOn(def, hex, base);
  const old = segments(from);
  // Two cities may become one, which then has all their track.
  const kept = (tile: Tile, track: string[]) =>
    old.every((s) => track.includes(s) || (!tile.second?.length && track.includes(s.replace('second ', ''))));
  const byCoord = new Map(def.hexes.map((h) => [h.coord, h]));
  const facing = Array.from({ length: 6 }, (_, edge) => {
    const next = byCoord.get(neighbor(hex.coord, edge, def.pointy));
    if (!next) return { open: false, joins: false };
    const joins = exits(tileOn(def, next, board.tiles[next.coord])).has((edge + 3) % 6);
    const fixed = next.tile.color === 'gray' || next.tile.color === 'red';
    return { open: joins || !fixed, joins };
  });

  const colors = nextColors(def, board, from);
  const own = def.tiles.filter((t) => t.hex === hex.coord).map((t) => t.color);

  const result: (Candidate & { score: number })[] = [];
  for (const tile of def.tiles) {
    if (!canGoOn(tile, hex)) continue;
    if (!all) {
      if (!colors.includes(tile.color)) continue;
      if (own.includes(tile.color) && !tile.hex) continue;
      if ((tile.label ?? '') !== (from.label ?? '')) continue;
      if (tile.port && !hex.port) continue;
    }
    const seen = new Set<string>();
    const fits: { rot: number; score: number }[] = [];
    for (let rot = 0; rot < 6; rot++) {
      const turned = rotate(tile, rot);
      const track = segments(turned);
      if (seen.has(track.join())) continue; // looks the same as an earlier rotation
      const sides = [...exits(turned)];
      if (!all && !(kept(turned, track) && sides.every((e) => facing[e].open))) continue;
      seen.add(track.join());
      fits.push({ rot, score: sides.filter((e) => facing[e].joins).length });
    }
    if (!fits.length) continue;
    fits.sort((a, b) => b.score - a.score || a.rot - b.rot);
    const used = Object.entries(board.tiles).filter(
      ([coord, placed]) => coord !== hex.coord && placed.tile === tile.id
    ).length;
    const left = (tile.count ?? Infinity) - used;
    if (!all && left <= 0) continue;
    result.push({ tile, rots: fits.map((f) => f.rot), left, score: fits[0].score });
  }
  return result.sort((a, b) => b.score - a.score);
}

/** Colours of the first, second, … train's route. */
export const routeColors = ['#e6007e', '#0057ff', '#ff6a00', '#7a1fd1', '#00a3a3', '#5b3a1e'];

/** Route track on one hex as an SVG path; it stops short of the stop's circle. */
export function segmentPath(from: number, to: number, tile: Tile, pointy = false): string {
  if (from >= 0 && to >= 0) {
    const a = edgePoint(from, pointy);
    const b = edgePoint(to, pointy);
    return `M${a.x} ${a.y}Q0 0 ${b.x} ${b.y}`;
  }
  const edge = Math.max(from, to);
  const at = edgePoint(edge, pointy);
  const stop = stopPoint(tile, tile.second?.includes(edge) ?? false, pointy);
  return `M${at.x} ${at.y}L${stop.x + (at.x - stop.x) * 0.3} ${stop.y + (at.y - stop.y) * 0.3}`;
}
