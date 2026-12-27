// board.ts - hex geometry and tile rules for the map page
import type { Board, Bonus, MapDef, MapHex, Placed, Tile, TileStop } from './types';

/** Hex side length in SVG units, and half the height of a hex. */
export const SIDE = 50;
export const HALF = (SIDE * Math.sqrt(3)) / 2;

/** Letter and number steps across each edge, clockwise from the bottom, or from the lower left on pointy maps. */
const flatSteps = [[0, 2], [-1, 1], [-1, -1], [0, -2], [1, -1], [1, 1]];
const pointySteps = [[1, -1], [0, -2], [-1, -1], [-1, 1], [0, 2], [1, 1]];

const nextColor: Record<string, string> = { white: 'yellow', yellow: 'green', green: 'brown', brown: 'gray' };
const colorOrder = ['white', 'yellow', 'green', 'brown', 'gray'];
const swappedFlatSteps = [[2, 0], [1, -1], [-1, -1], [-2, 0], [-1, 1], [1, 1]];

/** Letter index: A is 0 and lower-case a is -1 (1849). */
function letterIndex(letter: string): number {
  const c = letter.charCodeAt(0);
  return c >= 97 && c <= 122 ? -(c - 96) : c - 65;
}

function letterName(index: number): string {
  return String.fromCharCode(index >= 0 ? 65 + index : 97 + (-index - 1));
}

export function center(coord: string, pointy = false, swap = false): { x: number; y: number } {
  const letter = letterIndex(coord[0]);
  const number = Number(coord.slice(1));
  if (pointy) return { x: number * HALF, y: letter * SIDE * 1.5 };
  if (swap) return { x: number * SIDE * 1.5, y: letter * HALF };
  return { x: letter * SIDE * 1.5, y: number * HALF };
}

export function edgePoint(edge: number, pointy = false): { x: number; y: number } {
  const angle = (((pointy ? 120 : 90) + 60 * edge) * Math.PI) / 180;
  return { x: HALF * Math.cos(angle), y: HALF * Math.sin(angle) };
}

/** The two ends of the hex side at `edge`. */
export function edgeSide(edge: number, pointy = false): [{ x: number; y: number }, { x: number; y: number }] {
  const at = edgePoint(edge, pointy);
  const len = Math.hypot(at.x, at.y) || 1;
  const tx = (-at.y / len) * (SIDE / 2);
  const ty = (at.x / len) * (SIDE / 2);
  return [{ x: at.x - tx, y: at.y - ty }, { x: at.x + tx, y: at.y + ty }];
}

export function neighbor(coord: string, edge: number, pointy = false, swap = false): string {
  const [dl, dn] = (pointy ? pointySteps : swap ? swappedFlatSteps : flatSteps)[edge];
  return letterName(letterIndex(coord[0]) + dl) + (Number(coord.slice(1)) + dn);
}

/** The stops of a tile, the first one included. */
export function stopsOf(tile: Tile): TileStop[] {
  return [
    {
      kind: tile.kind, revenue: tile.revenue, slots: tile.slots, edges: tile.edges,
      narrow: tile.narrow, dual: tile.dual, group: tile.group,
    },
    ...(tile.more ?? []),
  ];
}

/** The stop on a home hex where the company's home station sits. */
export function homeStop(def: MapDef, board: Board, hex: MapHex, tile: Tile, company: string): number {
  const saved = board.homeStops?.[company];
  if (saved !== undefined) return saved;
  const base = def.homeStop?.[company] ?? 0;
  const oldStops = stopsOf(hex.tile);
  if (base < 0 || base >= oldStops.length) return base;
  const newStops = stopsOf(tile);
  if (newStops.length === 1) return 0;
  const oldEdges = oldStops[base].edges ?? [];
  let best = -1;
  let score = 0;
  newStops.forEach((stop, i) => {
    const n = oldEdges.filter((e) => stop.edges?.includes(e)).length;
    if (n > score) {
      best = i;
      score = n;
    }
  });
  if (best < 0) return base < newStops.length ? base : 0;
  return best;
}

/** The tile number without its hidden version suffix (16 for 16_1a). */
export function parentOf(id: string): string {
  const cut = id.indexOf('_');
  return cut >= 0 ? id.slice(0, cut) : id;
}

export function rotate(tile: Tile, rot: number): Tile {
  const turn = (edge: number) => (edge + rot) % 6;
  const turnEdges = (edges?: number[]) => edges?.map(turn);
  const turnPaths = (paths?: [number, number][]) => paths?.map(([a, b]) => [turn(a), turn(b)] as [number, number]);
  return {
    ...tile,
    edges: turnEdges(tile.edges),
    narrow: turnEdges(tile.narrow),
    dual: turnEdges(tile.dual),
    more: tile.more?.map((s) => ({ ...s, edges: turnEdges(s.edges), narrow: turnEdges(s.narrow), dual: turnEdges(s.dual) })),
    paths: turnPaths(tile.paths),
    narrowPaths: turnPaths(tile.narrowPaths),
    dualPaths: turnPaths(tile.dualPaths),
  };
}

export function exits(tile: Tile): Set<number> {
  return new Set([
    ...stopsOf(tile).flatMap((s) => s.edges ?? []),
    ...(tile.paths ?? []).flat(),
  ]);
}

function pairIn(ps: [number, number][] | undefined, a: number, b: number): boolean {
  return !!ps?.some(([x, y]) => (x === a && y === b) || (x === b && y === a));
}

export type Gauge = 'normal' | 'narrow' | 'dual';

export function pathGauge(tile: Tile, pair: [number, number]): Gauge {
  if (pairIn(tile.narrowPaths, pair[0], pair[1])) return 'narrow';
  if (pairIn(tile.dualPaths, pair[0], pair[1])) return 'dual';
  return 'normal';
}

export function edgeGauge(stop: TileStop, edge: number): Gauge {
  if (stop.narrow?.includes(edge)) return 'narrow';
  if (stop.dual?.includes(edge)) return 'dual';
  return 'normal';
}

/** The track as comparable segments, whatever order it is listed in. */
function segments(tile: Tile): string[] {
  return [
    ...stopsOf(tile).flatMap((s) => (s.edges ?? []).map((e) => `e:${e}:${edgeGauge(s, e)}`)),
    ...(tile.paths ?? []).map(([a, b]) => `p:${Math.min(a, b)}-${Math.max(a, b)}:${pathGauge(tile, [a, b])}`),
  ].sort();
}

function gaugeFits(oldG: string, newG: string): boolean {
  if (oldG === 'normal') return newG === 'normal' || newG === 'dual';
  if (oldG === 'narrow') return newG === 'narrow' || newG === 'dual';
  return newG === 'dual';
}

/** The name under which a red area's value is kept. */
export const areaOf = (hex: MapHex) => hex.group ?? hex.coord;

/** One hex for each red area, the one with its name. */
export function redAreas(def: MapDef): MapHex[] {
  return def.hexes.filter((h) => h.tile.color === 'red' && h.name);
}

/** The bonus tokens of a hex's area, including old saves kept per hex. */
export function bonusesOf(def: MapDef, board: Board, hex: MapHex): Bonus[] {
  const area = areaOf(hex);
  if (!hex.group) return board.bonuses[hex.coord] ?? [];
  const keys = new Set([area]);
  for (const h of def.hexes) if (areaOf(h) === area) keys.add(h.coord);
  return [...keys].flatMap((k) => board.bonuses[k] ?? []);
}

/** Where each stop of a tile is drawn. */
export function stopPoints(tile: Tile, pointy = false): { x: number; y: number }[] {
  const stops = stopsOf(tile);
  if (stops.length <= 1) return [{ x: 0, y: 0 }];
  if (stops.length === 3 && tile.joins?.length === 2) {
    // Cowes (1860): city, town and halt in one line, the halt towards its edge.
    const to = edgePoint(stops[2].edges?.[0] ?? 0, pointy);
    const step = 21 / Math.hypot(to.x, to.y);
    return [-1, 0, 1].map((n) => ({ x: to.x * step * n, y: to.y * step * n }));
  }
  if (stops.length === 4) {
    return [
      { x: -11, y: -10 }, { x: 11, y: -10 },
      { x: -11, y: 11 }, { x: 11, y: 11 },
    ];
  }
  // Drawn apart towards the edges each stop belongs to.
  const dirs = stops.map((s) => {
    const sides = (s.edges ?? []).map((e) => edgePoint(e, pointy));
    const x = sides.reduce((sum, p) => sum + p.x, 0) / Math.max(1, sides.length);
    const y = sides.reduce((sum, p) => sum + p.y, 0) / Math.max(1, sides.length);
    return { x, y };
  });
  if (stops.length === 2) {
    let dx = dirs[1].x - dirs[0].x;
    let dy = dirs[1].y - dirs[0].y;
    let len = Math.hypot(dx, dy);
    if (len < 12) {
      dx = pointy ? 1 : 0;
      dy = pointy ? 0 : 1;
      len = 1;
    }
    const d = 14 / len;
    return [
      { x: -dx * d, y: -dy * d },
      { x: dx * d, y: dy * d },
    ];
  }
  const radius = stops.length === 3 ? 15 : 16;
  return stops.map((_, i) => {
    const angle = (Math.PI * 2 * i) / stops.length - Math.PI / 2;
    return { x: Math.cos(angle) * radius, y: Math.sin(angle) * radius };
  });
}

export function stopPoint(tile: Tile, stop = 0, pointy = false): { x: number; y: number } {
  return stopPoints(tile, pointy)[stop] ?? { x: 0, y: 0 };
}

/** The stop edge `edge` leads to, or -1 for plain track. */
export function edgeStop(tile: Tile, edge: number): number {
  return stopsOf(tile).findIndex((s) => (s.edges ?? []).includes(edge));
}

/** Large stations of a tile, and its villages: small stations and halts (1860). */
function stations1860(tile: Tile): [number, number] {
  const kinds = stopsOf(tile).map((s) => s.kind);
  return [kinds.filter((k) => k === 'city').length, kinds.filter((k) => k === 'town' || k === 'halt').length];
}

/** Whether the tile can go on a hex at all. */
function canGoOn(def: MapDef, tile: Tile, hex: MapHex): boolean {
  if (hex.tile.color === 'gray' || hex.tile.color === 'red' || hex.tile.color === 'blue') return false;
  if (def.upgradeMode === '1860') {
    if (tile.label || hex.tile.label) return tile.label === hex.tile.label;
    return stations1860(tile).join() === stations1860(hex.tile).join();
  }
  if (tile.hex && tile.hex !== hex.coord) return false;
  if (tile.fits) return hex.tile.color === 'white' && (tile.fits === 'any' || hex.tile.kind === 'city');
  return (tile.kind ?? '') === (hex.tile.kind ?? '');
}

/** Colours that may be laid over `from`. From phase 5, 18USA cities start green and plain track may skip colours. */
function nextColors(def: MapDef, board: Board, from: Tile): string[] {
  if (board.tracksClosed) return []; // the Southern Railway lays no more track (1860)
  const newest = def.trains.find((t) => t.name === board.newest) ?? def.trains[0];
  if (newest?.colors?.length) {
    const next = nextColor[from.color];
    return next && newest.colors.includes(next) ? [next] : [];
  }
  if (!def.values) return [nextColor[from.color]];
  // The map only knows the newest train on it. Phase 3 can also begin at the
  // end of the 2nd operating round, so an unset or 2/2+ newest train (step 0)
  // may already be in phase 3: offer green rather than none.
  const step = Math.max(def.trains.find((t) => t.name === board.newest)?.step ?? 0, 1);
  // Green is available from phase 3, brown from phase 5 and gray from phase 7.
  const available = (color: string) =>
    color === 'yellow' ||
    (color === 'green' && step >= 1) ||
    (color === 'brown' && step >= 2) ||
    (color === 'gray' && step >= 3);
  if (from.kind === 'city') {
    if (from.color === 'white') return step >= 2 ? ['green'] : ['yellow'];
    const next = nextColor[from.color];
    return next && available(next) ? [next] : [];
  }
  const at = colorOrder.indexOf(from.color);
  return colorOrder.filter((c, i) => i > at && available(c) && (step >= 2 || i === at + 1));
}

/** Whether a closed border prevents track crossing between a hex and its neighbour. */
export function closedEdge(def: MapDef, coord: string, edge: number): boolean {
  const here = def.hexes.find((h) => h.coord === coord);
  if (here?.closed?.includes(edge)) return true;
  const next = def.hexes.find((h) => h.coord === neighbor(coord, edge, def.pointy, def.swapAxes));
  return !!next?.closed?.includes((edge + 3) % 6);
}

const sortedEdges = (edges?: number[]) => [...(edges ?? [])].sort((a, b) => a - b);
const ctEdges = (tile: Tile) =>
  stopsOf(tile)
    .filter((s) => s.kind === 'city' || s.kind === 'town')
    .map((s) => sortedEdges(s.edges));
const edgeKey = (edges: number[]) => edges.join(',');

/** 1862: a hidden town tile of the same shape with one more town. */
function addingTown1862(from: Tile, tile: Tile): boolean {
  if (!from.id || !tile.id || !tile.id.includes('_')) return false;
  if (parentOf(from.id) !== parentOf(tile.id)) return false;
  const was = ctEdges(from).length;
  const now = ctEdges(tile).length;
  return was > 0 && now === was + 1;
}

/** 1862 labels: same label, or the named hex's relabel upgrade (Ipswich, Harwich). */
function labelFits1862(def: MapDef, hex: MapHex, from: Tile, tile: Tile): boolean {
  if ((tile.label ?? '') === (from.label ?? '')) return true;
  return !!def.labelChanges?.some(
    (c) => c.hex === hex.coord && c.from === (from.label ?? '') && c.to === (tile.label ?? '')
  );
}

/** 1862 legal rotation for a tile that only adds a town (step/track.rb). */
function addingTownRotation1862(def: MapDef, hex: MapHex, from: Tile, turned: Tile): boolean {
  const oldCt = ctEdges(from);
  const newCt = ctEdges(turned);
  if (newCt.length !== oldCt.length + 1) return false;
  const oldKeys = new Set(oldCt.map(edgeKey));
  const newKeys = new Set(newCt.map(edgeKey));
  if (![...oldKeys].every((k) => newKeys.has(k))) return false;
  const flatOld = oldCt.flat();
  const flatNew = newCt.flat();
  const oldExits = [...exits(from)];
  const newExits = [...exits(turned)];
  const oldSimple = oldExits.filter((e) => !flatOld.includes(e));
  const newSimple = newExits.filter((e) => !flatNew.includes(e));
  const simpleDiff = oldSimple.filter((e) => !newSimple.includes(e));
  const extra = newCt.filter((ct) => !oldKeys.has(edgeKey(ct))).flat();
  if (!extra.every((e) => simpleDiff.includes(e))) return false;
  if (!simpleDiff.every((e) => extra.includes(e))) return false;
  return newExits.every((edge) => {
    if (closedEdge(def, hex.coord, edge)) return false;
    const next = neighbor(hex.coord, edge, def.pointy, def.swapAxes);
    return def.hexes.some((h) => h.coord === next);
  });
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
  const fromStops = stopsOf(from);
  const kept = (tile: Tile, track: string[]) => {
    const have = new Map<string, string[]>();
    for (const s of track) {
      const cut = s.lastIndexOf(':');
      const base = s.slice(0, cut);
      (have.get(base) ?? have.set(base, []).get(base)!).push(s.slice(cut + 1));
    }
    const ok = old.every((s) => {
      const cut = s.lastIndexOf(':');
      const base = s.slice(0, cut);
      const g = s.slice(cut + 1);
      return (have.get(base) ?? []).some((ng) => gaugeFits(g, ng));
    });
    if (!ok) return false;
    if (from.label || def.upgradeMode === '1860') return true; // 1860: canGoOn counts the stations
    const toStops = stopsOf(tile);
    for (const kind of ['city', 'town']) {
      if (fromStops.filter((s) => (s.kind ?? '') === kind).length !== toStops.filter((s) => (s.kind ?? '') === kind).length) return false;
    }
    return true;
  };
  const byCoord = new Map(def.hexes.map((h) => [h.coord, h]));
  const facing = Array.from({ length: 6 }, (_, edge) => {
    if (closedEdge(def, hex.coord, edge)) return { open: false, joins: false };
    const next = byCoord.get(neighbor(hex.coord, edge, def.pointy, def.swapAxes));
    if (!next) return { open: false, joins: false };
    const joins = exits(tileOn(def, next, board.tiles[next.coord])).has((edge + 3) % 6);
    const fixed = next.tile.color === 'gray' || next.tile.color === 'red' || next.tile.color === 'blue';
    return { open: joins || !fixed, joins };
  });

  const colors = nextColors(def, board, from);
  const own = def.tiles.filter((t) => t.hex === hex.coord).map((t) => t.color);
  const is1862 = def.upgradeMode === '1862';
  const newest = def.trains.find((t) => t.name === board.newest) ?? def.trains[0];
  const phaseColors = newest?.colors ?? [];

  const result: (Candidate & { score: number })[] = [];
  for (const tile of def.tiles) {
    if (!canGoOn(def, tile, hex)) continue;
    const adding = is1862 && addingTown1862(from, tile);
    if (!all) {
      if (is1862) {
        if (!phaseColors.includes(tile.color)) continue;
        if (!adding && nextColor[from.color] !== tile.color) continue;
      } else if (!colors.includes(tile.color)) continue;
      if (own.includes(tile.color) && !tile.hex) continue;
      if (is1862 ? !labelFits1862(def, hex, from, tile) : (tile.label ?? '') !== (from.label ?? '')) continue;
      if (tile.port && !hex.port) continue;
    }
    const seen = new Set<string>();
    const fits: { rot: number; score: number }[] = [];
    for (let rot = 0; rot < (tile.fixed && !all ? 1 : 6); rot++) {
      const turned = rotate(tile, rot);
      const track = segments(turned);
      if (seen.has(track.join())) continue; // looks the same as an earlier rotation
      const sides = [...exits(turned)];
      if (!all) {
        if (is1862 && adding) {
          if (!addingTownRotation1862(def, hex, from, turned)) continue;
        } else if (!(kept(turned, track) && sides.every((e) => facing[e].open))) continue;
      }
      seen.add(track.join());
      fits.push({ rot, score: sides.filter((e) => facing[e].joins).length });
    }
    if (!fits.length) continue;
    fits.sort((a, b) => b.score - a.score || a.rot - b.rot);
    const hidden = !!tile.id?.includes('_');
    const parent = hidden ? parentOf(tile.id!) : '';
    const total = hidden ? (def.tiles.find((t) => t.id === parent)?.count ?? tile.count) : tile.count;
    const used = Object.entries(board.tiles).filter(([coord, placed]) =>
      coord !== hex.coord && (hidden ? parentOf(placed.tile) === parent : placed.tile === tile.id)
    ).length;
    const left = (total ?? Infinity) - used;
    if (!all && left <= 0) continue;
    result.push({ tile, rots: fits.map((f) => f.rot), left, score: fits[0].score });
  }
  if (!all && def.values && from.kind === 'city' && !from.label) {
    // 18USA 12.2.2: normal cities upgraded to brown use the brown city tile
    // with as many exits as will fit.
    const brown = result.filter((c) => c.tile.kind === 'city' && c.tile.color === 'brown' && !c.tile.label);
    if (brown.length > 1) {
      const most = Math.max(...brown.map((c) => exits(c.tile).size));
      for (let i = result.length - 1; i >= 0; i--) {
        const tile = result[i].tile;
        if (tile.kind === 'city' && tile.color === 'brown' && !tile.label && exits(tile).size < most) result.splice(i, 1);
      }
    }
  }
  return result.sort((a, b) => b.score - a.score);
}

/** Colours of the first, second, … train's route. */
export const routeColors = ['#e6007e', '#0057ff', '#ff6a00', '#7a1fd1', '#00a3a3', '#5b3a1e'];

/** Route track on one hex as an SVG path; it stops short of the stop's circle. */
export function segmentPath(from: number, to: number, tile: Tile, pointy = false): string {
  if (from <= -10 && to <= -10) {
    const a = stopPoint(tile, -10 - from, pointy);
    const b = stopPoint(tile, -10 - to, pointy);
    return `M${a.x} ${a.y}L${b.x} ${b.y}`;
  }
  if (from >= 0 && to >= 0) {
    const a = edgePoint(from, pointy);
    const b = edgePoint(to, pointy);
    return `M${a.x} ${a.y}Q0 0 ${b.x} ${b.y}`;
  }
  const edge = Math.max(from, to);
  const at = edgePoint(edge, pointy);
  const stop = stopPoint(tile, Math.max(0, edgeStop(tile, edge)), pointy);
  return `M${at.x} ${at.y}L${stop.x + (at.x - stop.x) * 0.3} ${stop.y + (at.y - stop.y) * 0.3}`;
}
