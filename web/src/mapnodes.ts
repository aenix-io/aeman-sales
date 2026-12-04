// What the map draws for one category, pure: the nodes (companies, or the
// people of a person-centred category and its organisations), each at the
// server's (warmth, interest) with a radius from the server's size, filtered
// by the map's filters, then nudged apart by the collision pass. Nothing here
// derives a score, a stage or an attention code.

import { REGIONS, SECTORS, companyRegion, companySector, personRegion, personSector, type Region, type Sector } from "./facets";
import { attentionRank } from "./kinds";
import { WORLD, collide, companyRadius, personRadius, worldOf } from "./mapgeom";
import type { Attention, Company, CompanyStage, Person, PersonStage, SegmentInfo } from "./types";

export interface MapFilters {
  /** attn: "" everything, "any" anything wanted, or one code. */
  attn?: string;
  stage?: string;
  owner?: string;
  /** region, sector: "" everything, else one facet value (see facets.ts). */
  region?: string;
  sector?: string;
}

export interface MapNode {
  key: string; // c:<id> or p:<id>
  kind: "company" | "person";
  id: string;
  name: string;
  stage: CompanyStage | PersonStage;
  attention: Attention[];
  warmth: number;
  interest: number;
  size: number;
  owner?: string;
  /** ax, ay: where the scores put it; x, y: after the collision pass. */
  ax: number;
  ay: number;
  x: number;
  y: number;
  r: number;
  /** priority: lower draws its label first and comes first in the Tab order. */
  priority: number;
  covered?: number;
  target?: number;
  /** people: a company's current people (drawn around it when zoomed in). */
  people: Person[];
  subtitle?: string;
  region: Region;
  sector: Sector;
  /** cellW: set for a node of the cold grid, the width of its cell (world units), its label's room. */
  cellW?: number;
}

/** MapNodes: what the map draws, and what it keeps off the plane. */
export interface MapNodes {
  personCentred: boolean;
  /** nodes: on the plane, laid out. */
  nodes: MapNode[];
  /** cold: how many nodes have no relationship and no public interest yet (laid out as a grid). */
  cold: number;
  /** facet counts over the category after every filter but the facet's own. */
  regionCounts: Record<Region, number>;
  sectorCounts: Record<Sector, number>;
}

function wanted(list: readonly Attention[], attn: string | undefined): boolean {
  if (!attn) {
    return true;
  }
  return attn === "any" ? list.length > 0 : list.includes(attn as Attention);
}

function owned(owner: string | undefined, want: string | undefined): boolean {
  return !want || owner === want;
}

/** buildMapNodes: the nodes of a category, laid out. */
export function buildMapNodes(
  state: { companies: readonly Company[]; people: readonly Person[]; segments: readonly SegmentInfo[] },
  cat: string,
  f: MapFilters,
): MapNodes {
  const personCentred = state.segments.find((s) => s.id === cat)?.person_centred ?? false;
  const peopleOf = new Map<string, Person[]>();
  const companyById = new Map(state.companies.map((c) => [c.id, c]));
  for (const p of state.people) {
    if (p.company_id && !p.alumni) {
      peopleOf.set(p.company_id, [...(peopleOf.get(p.company_id) ?? []), p]);
    }
  }
  const nodes: Omit<MapNode, "x" | "y">[] = [];
  for (const c of state.companies) {
    if (c.parked || c.stage === "parked" || c.segment !== cat) {
      continue;
    }
    if (!wanted(c.attention, f.attn) || (f.stage && !personCentred && c.stage !== f.stage) || !owned(c.owner, f.owner)) {
      continue;
    }
    if (personCentred && f.stage) {
      continue; // the stage filter speaks of people here
    }
    const at = worldOf(c.warmth, c.interest);
    nodes.push({
      key: `c:${c.id}`,
      kind: "company",
      id: c.id,
      name: c.name,
      stage: c.stage,
      attention: c.attention,
      warmth: c.warmth,
      interest: c.interest,
      size: c.size,
      owner: c.owner,
      ax: at.x,
      ay: at.y,
      r: companyRadius(c.size),
      priority: attentionRank(c.attention) * 1000 - c.size,
      covered: personCentred ? undefined : c.covered,
      target: personCentred ? undefined : c.coverage_target,
      people: personCentred ? [] : (peopleOf.get(c.id) ?? []),
      subtitle: c.industry,
      region: companyRegion(c),
      sector: companySector(c),
    });
  }
  if (personCentred) {
    for (const p of state.people) {
      if (p.category !== cat || p.alumni) {
        continue;
      }
      if (!wanted(p.attention, f.attn) || (f.stage && p.stage !== f.stage) || !owned(p.owner, f.owner)) {
        continue;
      }
      const at = worldOf(p.warmth, p.interest);
      nodes.push({
        key: `p:${p.id}`,
        kind: "person",
        id: p.id,
        name: p.name,
        stage: p.stage,
        attention: p.attention,
        warmth: p.warmth,
        interest: p.interest,
        size: p.size,
        owner: p.owner,
        ax: at.x,
        ay: at.y,
        r: personRadius(p.size),
        priority: attentionRank(p.attention) * 1000 - p.size,
        people: [],
        subtitle: (p.company_id && companyById.get(p.company_id)?.name) || p.employer || p.title,
        region: personRegion(p, p.company_id ? companyById.get(p.company_id) : undefined),
        sector: personSector(p, p.company_id ? companyById.get(p.company_id) : undefined),
      });
    }
  }
  const regionCounts = Object.fromEntries(REGIONS.map((r) => [r, 0])) as Record<Region, number>;
  const sectorCounts = Object.fromEntries(SECTORS.map((s) => [s, 0])) as Record<Sector, number>;
  for (const n of nodes) {
    if (!f.sector || n.sector === f.sector) {
      regionCounts[n.region]++;
    }
    if (!f.region || n.region === f.region) {
      sectorCounts[n.sector]++;
    }
  }
  const kept = nodes.filter((n) => (!f.region || n.region === f.region) && (!f.sector || n.sector === f.sector));
  const isCold = (n: (typeof kept)[number]) => n.warmth <= 0 && n.interest <= 0;
  const moving = kept.filter((n) => !isCold(n));
  const placed = new Map(collide(moving.map((n) => ({ id: n.key, x: n.ax, y: n.ay, r: n.r + 1.5 }))).map((c) => [c.id, c]));
  const order = (a: MapNode, b: MapNode) => a.priority - b.priority || a.name.localeCompare(b.name, undefined, { sensitivity: "base" });
  const grid = coldGrid(kept.filter(isCold));
  return {
    personCentred,
    nodes: [
      ...moving.map((n) => ({ ...n, x: placed.get(n.key)?.x ?? n.ax, y: placed.get(n.key)?.y ?? n.ay })),
      ...grid,
    ].sort(order),
    cold: grid.length,
    regionCounts,
    sectorCounts,
  };
}

/**
 * coldGrid: nodes with no relationship and no interest yet all score (0, 0);
 * left to the collision pass they would smear across the plane. They are laid
 * out instead as an even grid in the cold, quiet quadrant (bottom left),
 * grouped by sector, biggest first, so each one stays visible and clickable.
 */
export function coldGrid<T extends Omit<MapNode, "x" | "y">>(cold: readonly T[]): (T & { x: number; y: number })[] {
  if (cold.length === 0) {
    return [];
  }
  // The bottom half of the plane, in cells about five times wider than tall:
  // room for a dot and its name.
  // A strip on the left stays free for the nodes that have just started to
  // move (a first signal puts them at relationship 0, low interest).
  const left = 90;
  const w = WORLD.w - left;
  const h = WORLD.h / 2;
  const cols = Math.max(1, Math.ceil(Math.sqrt((cold.length * w) / (5 * h))));
  const cellW = w / cols;
  const rows = Math.ceil(cold.length / cols);
  const cellH = Math.min(cellW / 2.5, h / rows);
  const sorted = [...cold].sort(
    (a, b) => a.sector.localeCompare(b.sector) || b.size - a.size || a.name.localeCompare(b.name, undefined, { sensitivity: "base" }),
  );
  return sorted.map((n, i) => {
    const r = Math.max(2, Math.min(n.r, cellH / 2 - 1.5));
    const x = left + (i % cols) * cellW + r + 2;
    const y = WORLD.h - cellH / 2 - Math.floor(i / cols) * cellH;
    return { ...n, r, ax: x, ay: y, x, y, cellW };
  });
}
