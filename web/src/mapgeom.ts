// Geometry of the map, pure and deterministic: the plane (warmth along x,
// interest up y — the server's scores), node radii by size, the collision
// pass that nudges overlapping nodes apart, the viewport (fit, zoom around a
// point), rings of people around a company, the coverage arc, label culling
// and keyboard moves to the nearest node in a direction. Presentation only:
// every number placed here comes from the server.

/** The plane in world units: the size it is drawn at a zoom of 1. */
export const WORLD = { w: 1000, h: 560 } as const;

/** Past PEOPLE_ZOOM a company's people appear around it; past NAMES_ZOOM their names. */
export const PEOPLE_ZOOM = 1.6;
export const NAMES_ZOOM = 2.6;
export const MIN_ZOOM = 0.5;
export const MAX_ZOOM = 12;

export interface Point {
  x: number;
  y: number;
}

const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v));
const round2 = (v: number) => Math.round(v * 100) / 100;

/** worldOf: where scores (0–100 each) sit on the plane. */
export function worldOf(warmth: number, interest: number): Point {
  return { x: (clamp(warmth, 0, 100) / 100) * WORLD.w, y: WORLD.h - (clamp(interest, 0, 100) / 100) * WORLD.h };
}

/** companyRadius: a bubble whose area (above the smallest) grows with size 0–100. */
export function companyRadius(size: number): number {
  return round2(5 + 11 * Math.sqrt(clamp(size, 0, 100) / 100));
}

/** personRadius: a person's node, by seniority size 0–100. */
export function personRadius(size: number): number {
  return round2(3 + 6 * Math.sqrt(clamp(size, 0, 100) / 100));
}

/** dotRadius: a person's dot on the ring around their company. */
export function dotRadius(size: number): number {
  return round2(3 + 3 * Math.sqrt(clamp(size, 0, 100) / 100));
}

export interface Circle {
  id: string;
  x: number;
  y: number;
  r: number;
}

/** A stable pseudo-random angle for two ids, so coincident nodes part the same way every time. */
function hashAngle(a: string, b: string): number {
  let h = 2166136261;
  for (const ch of `${a}|${b}`) {
    h ^= ch.charCodeAt(0);
    h = Math.imul(h, 16777619);
  }
  return ((h >>> 0) % 3600) / 3600 * 2 * Math.PI;
}

/** collide: a few rounds of pairwise separation (plus a gap), each node
 *  pulled gently back to its anchor and kept inside the plane. The order of
 *  the input does not matter: nodes are processed by id. */
export function collide(input: readonly Circle[], gap = 2, rounds = 60): Circle[] {
  const nodes = [...input].sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0)).map((c) => ({ ...c, ax: c.x, ay: c.y }));
  for (let round = 0; round < rounds; round++) {
    let moved = false;
    for (let i = 0; i < nodes.length; i++) {
      for (let j = i + 1; j < nodes.length; j++) {
        const a = nodes[i];
        const b = nodes[j];
        let dx = b.x - a.x;
        let dy = b.y - a.y;
        let d = Math.hypot(dx, dy);
        const want = a.r + b.r + gap;
        if (d >= want) {
          continue;
        }
        if (d < 1e-6) {
          const ang = hashAngle(a.id, b.id);
          dx = Math.cos(ang);
          dy = Math.sin(ang);
          d = 1;
        } else {
          dx /= d;
          dy /= d;
        }
        const push = (want - (d < 1e-6 ? 0 : Math.hypot(b.x - a.x, b.y - a.y))) / 2;
        a.x -= dx * push;
        a.y -= dy * push;
        b.x += dx * push;
        b.y += dy * push;
        moved = true;
      }
    }
    // Inside the plane, the whole mark: a node at a score of 0 or 100
    // is drawn just inside the edge rather than cut by it.
    for (const n of nodes) {
      n.x = clamp(n.x, Math.min(n.r, WORLD.w / 2), WORLD.w - Math.min(n.r, WORLD.w / 2));
      n.y = clamp(n.y, Math.min(n.r, WORLD.h / 2), WORLD.h - Math.min(n.r, WORLD.h / 2));
    }
    if (!moved) {
      break;
    }
    // A weak pull home keeps a crowd close to where its scores put it.
    if (round < rounds - 10) {
      for (const n of nodes) {
        n.x += (n.ax - n.x) * 0.02;
        n.y += (n.ay - n.y) * 0.02;
      }
    }
  }
  return nodes.map(({ id, x, y, r }) => ({ id, x: round2(x), y: round2(y), r }));
}

// ---- the viewport: screen = world × k + t ----

export interface Transform {
  k: number;
  tx: number;
  ty: number;
}

export function clampZoom(k: number): number {
  return clamp(k, MIN_ZOOM, MAX_ZOOM);
}

export function toScreen(t: Transform, x: number, y: number): Point {
  return { x: x * t.k + t.tx, y: y * t.k + t.ty };
}

export function toWorld(t: Transform, sx: number, sy: number): Point {
  return { x: (sx - t.tx) / t.k, y: (sy - t.ty) / t.k };
}

/** fitTransform: the bounds as large as the view allows, with a margin, centred. */
export function fitTransform(b: { x0: number; y0: number; x1: number; y1: number }, viewW: number, viewH: number, pad: number): Transform {
  const w = Math.max(1, b.x1 - b.x0);
  const h = Math.max(1, b.y1 - b.y0);
  const k = clampZoom(Math.min((viewW - 2 * pad) / w, (viewH - 2 * pad) / h));
  return { k, tx: (viewW - w * k) / 2 - b.x0 * k, ty: (viewH - h * k) / 2 - b.y0 * k };
}

/** zoomAt: zoom by a factor keeping the world point under (sx, sy) in place. */
export function zoomAt(t: Transform, factor: number, sx: number, sy: number): Transform {
  const k = clampZoom(t.k * factor);
  const w = toWorld(t, sx, sy);
  return { k, tx: sx - w.x * k, ty: sy - w.y * k };
}

/** centreOn: the same zoom with a world point in the middle of the view. */
export function centreOn(t: Transform, x: number, y: number, viewW: number, viewH: number): Transform {
  return { k: t.k, tx: viewW / 2 - x * t.k, ty: viewH / 2 - y * t.k };
}

/** ringAround: n points evenly on a circle, from the top, clockwise. */
export function ringAround(cx: number, cy: number, r: number, n: number): Point[] {
  const out: Point[] = [];
  for (let i = 0; i < n; i++) {
    const a = (2 * Math.PI * i) / n;
    out.push({ x: round2(cx + r * Math.sin(a)), y: round2(cy - r * Math.cos(a)) });
  }
  return out;
}

/** arcPath: the coverage arc — a share (covered / target, capped at 1) of a
 *  circle, from the top clockwise. */
export function arcPath(cx: number, cy: number, r: number, share: number): string {
  const f = clamp(share, 0, 1);
  if (f <= 0) {
    return "";
  }
  if (f >= 1) {
    // Two half arcs: one arc cannot end where it starts.
    return `M${round2(cx)},${round2(cy - r)}A${r},${r} 0 1 1 ${round2(cx)},${round2(cy + r)}A${r},${r} 0 1 1 ${round2(cx)},${round2(cy - r)}`;
  }
  const a = 2 * Math.PI * f;
  const x = cx + r * Math.sin(a);
  const y = cy - r * Math.cos(a);
  return `M${round2(cx)},${round2(cy - r)}A${r},${r} 0 ${f > 0.5 ? 1 : 0} 1 ${round2(x)},${round2(y)}`;
}

export interface LabelBox {
  id: string;
  x: number;
  y: number;
  w: number;
  h: number;
  /** priority: lower is more important. */
  priority: number;
}

/** cullLabels: the labels that fit without overlapping, most important first. */
export function cullLabels(boxes: readonly LabelBox[]): Set<string> {
  const order = [...boxes].sort((a, b) => a.priority - b.priority || (a.id < b.id ? -1 : 1));
  const kept: LabelBox[] = [];
  for (const b of order) {
    if (!kept.some((k) => b.x < k.x + k.w && k.x < b.x + b.w && b.y < k.y + k.h && k.y < b.y + b.h)) {
      kept.push(b);
    }
  }
  return new Set(kept.map((k) => k.id));
}

export type Direction = "left" | "right" | "up" | "down";

const DIRS: Record<Direction, Point> = { left: { x: -1, y: 0 }, right: { x: 1, y: 0 }, up: { x: 0, y: -1 }, down: { x: 0, y: 1 } };

/** nearestInDirection: the node closest to `from` within 60° of a direction
 *  (straighter wins over nearer when close); `from` itself when none. */
export function nearestInDirection(points: readonly ({ id: string } & Point)[], from: string, dir: Direction): string {
  const o = points.find((p) => p.id === from);
  if (!o) {
    return points[0]?.id ?? from;
  }
  const d = DIRS[dir];
  let best = from;
  let bestScore = Infinity;
  for (const p of points) {
    if (p.id === from) {
      continue;
    }
    const dx = p.x - o.x;
    const dy = p.y - o.y;
    const dist = Math.hypot(dx, dy);
    if (dist < 1e-6) {
      continue;
    }
    const cos = (dx * d.x + dy * d.y) / dist;
    if (cos < 0.5) {
      continue;
    }
    const score = dist * (2 - cos);
    if (score < bestScore) {
      bestScore = score;
      best = p.id;
    }
  }
  return best;
}

/** initials: up to two letters for a company. */
export function initials(name: string): string {
  const words = name
    .replace(/[^\p{L}\p{N}\s]/gu, " ")
    .split(/\s+/)
    .filter(Boolean);
  if (words.length === 0) {
    return "?";
  }
  if (words.length === 1) {
    return words[0].slice(0, 2).toUpperCase();
  }
  return (words[0][0] + words[1][0]).toUpperCase();
}

/** logoUrl: the favicon service's address for a domain (a bare host, a URL, or nothing). */
export function logoUrl(domain: string | undefined): string | undefined {
  const host = (domain ?? "")
    .trim()
    .replace(/^https?:\/\//i, "")
    .replace(/\/.*$/, "")
    .toLowerCase();
  return host ? `https://icons.duckduckgo.com/ip3/${host}.ico` : undefined;
}
