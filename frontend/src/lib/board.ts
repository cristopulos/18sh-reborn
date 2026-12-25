// board.ts - hex geometry and tile rules for the map page
import type { Board, MapDef, MapHex, Placed, Tile } from './types';

/** Hex side length in SVG units, and half the height of a hex. */
export const SIDE = 50;
export const HALF = (SIDE * Math.sqrt(3)) / 2;

/** Column and row steps across each edge, from the bottom clockwise. */
const steps = [[0, 2], [-1, 1], [-1, -1], [0, -2], [1, -1], [1, 1]];

const nextColor: Record<string, string> = { white: 'yellow', yellow: 'green', green: 'brown' };

export function center(coord: string): { x: number; y: number } {
  return { x: (coord.charCodeAt(0) - 65) * SIDE * 1.5, y: Number(coord.slice(1)) * HALF };
}

export function edgePoint(edge: number): { x: number; y: number } {
  const angle = ((90 + 60 * edge) * Math.PI) / 180;
  return { x: HALF * Math.cos(angle), y: HALF * Math.sin(angle) };
}

export function neighbor(coord: string, edge: number): string {
  const [column, row] = steps[edge];
  return String.fromCharCode(coord.charCodeAt(0) + column) + (Number(coord.slice(1)) + row);
}

export function rotate(tile: Tile, rot: number): Tile {
  const turn = (edge: number) => (edge + rot) % 6;
  return {
    ...tile,
    edges: tile.edges?.map(turn),
    paths: tile.paths?.map(([a, b]) => [turn(a), turn(b)]),
  };
}

export function exits(tile: Tile): Set<number> {
  return new Set([...(tile.edges ?? []), ...(tile.paths ?? []).flat()]);
}

/** The track as comparable segments, whatever order it is listed in. */
function segments(tile: Tile): string[] {
  return [
    ...(tile.edges ?? []).map(String),
    ...(tile.paths ?? []).map(([a, b]) => `${Math.min(a, b)}-${Math.max(a, b)}`),
  ].sort();
}

/** The tile showing on a hex when `placed` lies there (nothing: the printed one). */
export function tileOn(def: MapDef, hex: MapHex, placed: Placed | undefined): Tile {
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
  const byCoord = new Map(def.hexes.map((h) => [h.coord, h]));
  const facing = Array.from({ length: 6 }, (_, edge) => {
    const next = byCoord.get(neighbor(hex.coord, edge));
    if (!next) return { open: false, joins: false };
    const joins = exits(tileOn(def, next, board.tiles[next.coord])).has((edge + 3) % 6);
    const fixed = next.tile.color === 'gray' || next.tile.color === 'red';
    return { open: joins || !fixed, joins };
  });

  const result: (Candidate & { score: number })[] = [];
  for (const tile of def.tiles) {
    if ((tile.kind ?? '') !== (hex.tile.kind ?? '')) continue;
    if (!all) {
      if (tile.color !== nextColor[from.color]) continue;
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
      if (!all && !(old.every((s) => track.includes(s)) && sides.every((e) => facing[e].open))) continue;
      seen.add(track.join());
      fits.push({ rot, score: sides.filter((e) => facing[e].joins).length });
    }
    if (!fits.length) continue;
    fits.sort((a, b) => b.score - a.score || a.rot - b.rot);
    const used = Object.entries(board.tiles).filter(
      ([coord, placed]) => coord !== hex.coord && placed.tile === tile.id
    ).length;
    const left = (tile.count ?? 0) - used;
    if (!all && left <= 0) continue;
    result.push({ tile, rots: fits.map((f) => f.rot), left, score: fits[0].score });
  }
  return result.sort((a, b) => b.score - a.score);
}

/** Colours of the first, second, … train's route. */
export const routeColors = ['#e6007e', '#0057ff', '#ff6a00', '#7a1fd1', '#00a3a3', '#5b3a1e'];

/** Route track on one hex as an SVG path; it stops short of the stop's circle. */
export function segmentPath(from: number, to: number): string {
  if (from >= 0 && to >= 0) {
    const a = edgePoint(from);
    const b = edgePoint(to);
    return `M${a.x} ${a.y}Q0 0 ${b.x} ${b.y}`;
  }
  const at = edgePoint(Math.max(from, to));
  return `M${at.x} ${at.y}L${at.x * 0.3} ${at.y * 0.3}`;
}
