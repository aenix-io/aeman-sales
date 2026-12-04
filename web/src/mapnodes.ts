// What the map draws for one category, pure: the nodes (companies, or the
// people of a person-centred category and its organisations), each at the
// server's (warmth, interest) with a radius from the server's size, filtered
// by the map's filters, then nudged apart by the collision pass. Nothing here
// derives a score, a stage or an attention code.

import { REGIONS, SECTORS, companyRegion, companySector, personRegion, personSector, type Region, type Sector } from "./facets";
import { attentionRank } from "./kinds";
import { collide, companyRadius, personRadius, worldOf } from "./mapgeom";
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
}

/** MapNodes: what the map draws, and what it keeps off the plane. */
export interface MapNodes {
  personCentred: boolean;
  /** nodes: on the plane, laid out. */
  nodes: MapNode[];
  /**
   * still: nodes with no relationship and no public interest yet. They would
   * all sit on the plane's corner and the collision pass would smear them
   * across it, so the map lists them beside the plane instead.
   */
  still: MapNode[];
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
  const isStill = (n: (typeof kept)[number]) => n.warmth <= 0 && n.interest <= 0;
  const onPlane = kept.filter((n) => !isStill(n));
  const placed = new Map(collide(onPlane.map((n) => ({ id: n.key, x: n.ax, y: n.ay, r: n.r + 1.5 }))).map((c) => [c.id, c]));
  const order = (a: MapNode, b: MapNode) => a.priority - b.priority || a.name.localeCompare(b.name, undefined, { sensitivity: "base" });
  return {
    personCentred,
    nodes: onPlane.map((n) => ({ ...n, x: placed.get(n.key)?.x ?? n.ax, y: placed.get(n.key)?.y ?? n.ay })).sort(order),
    still: kept
      .filter(isStill)
      .map((n) => ({ ...n, x: n.ax, y: n.ay }))
      .sort((a, b) => b.size - a.size || a.name.localeCompare(b.name, undefined, { sensitivity: "base" })),
    regionCounts,
    sectorCounts,
  };
}
