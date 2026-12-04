import { describe, expect, it } from "vitest";

import { salesState } from "./fixture";
import { WORLD } from "./mapgeom";
import { buildMapNodes } from "./mapnodes";

describe("buildMapNodes", () => {
  it("draws the companies of a company-based category, never a parked one, attention first", () => {
    const { personCentred, nodes } = buildMapNodes(salesState(), "dream100", {});
    expect(personCentred).toBe(false);
    expect(nodes.map((n) => n.name)).toEqual(["Delta Compute", "Acme Cloud", "Gamma Hosting"]);
    expect(nodes[1]).toMatchObject({ kind: "company", covered: 1, target: 4 });
    expect(nodes[0].people).toHaveLength(14);
  });

  it("draws the people of a person-centred category as nodes of their own", () => {
    const { personCentred, nodes } = buildMapNodes(salesState(), "science", {});
    expect(personCentred).toBe(true);
    expect(nodes).toHaveLength(1);
    expect(nodes[0]).toMatchObject({ kind: "person", name: "Ada Lindqvist", subtitle: "Uppsala Institute" });
  });

  it("places by the server's scores and filters by attention, stage and owner", () => {
    const s = salesState();
    const acme = buildMapNodes(s, "dream100", {}).nodes.find((n) => n.id === "c1")!;
    expect(acme.ax).toBeCloseTo(450);
    expect(acme.ay).toBeCloseTo(WORLD.h * 0.38);
    expect(buildMapNodes(s, "dream100", { attn: "push" }).nodes.map((n) => n.id)).toEqual(["c4"]);
    expect(buildMapNodes(s, "dream100", { stage: "research" }).nodes.map((n) => n.id)).toEqual(["c3"]);
    expect(buildMapNodes(s, "dream100", { owner: "nobody" }).nodes).toHaveLength(0);
  });

  it("lays nodes with no relationship and no interest out as a labelled grid in the bottom half, all of them", () => {
    const s = salesState();
    const base = s.companies.find((c) => c.id === "c3")!;
    for (let i = 0; i < 40; i++) {
      s.companies.push({ ...base, id: `z${i}`, name: `Zero ${i}`, warmth: 0, interest: 0, size: i });
    }
    const m = buildMapNodes(s, "dream100", {});
    const zeros = m.nodes.filter((n) => n.id.startsWith("z"));
    expect(zeros).toHaveLength(40);
    expect(m.cold).toBe(40);
    for (const n of zeros) {
      expect(n.x).toBeLessThanOrEqual(WORLD.w);
      expect(n.y).toBeGreaterThanOrEqual(WORLD.h / 2);
      expect(n.cellW).toBeGreaterThan(n.r * 4);
    }
    const spots = new Set(zeros.map((n) => `${Math.round(n.x)},${Math.round(n.y)}`));
    expect(spots.size).toBe(40);
  });

  it("filters by region and sector and counts each facet without its own filter", () => {
    const s = salesState();
    const base = s.companies.find((c) => c.id === "c3")!;
    s.companies.push(
      { ...base, id: "r1", name: "Bank EU", tags: ["region:eu", "sub:bank"], warmth: 10, interest: 10 },
      { ...base, id: "r2", name: "Gov US", tags: ["region:us", "sub:gov"], warmth: 20, interest: 10 },
      { ...base, id: "r3", name: "Gov UAE", tags: ["region:uae"], industry: "government administration", warmth: 30, interest: 10 },
    );
    const eu = buildMapNodes(s, "dream100", { region: "eu" });
    expect(eu.nodes.map((n) => n.id)).toContain("r1");
    expect(eu.nodes.map((n) => n.id)).not.toContain("r2");
    const gov = buildMapNodes(s, "dream100", { sector: "gov" });
    expect(gov.nodes.map((n) => n.id).sort()).toEqual(["r2", "r3"]);
    expect(gov.regionCounts).toMatchObject({ na: 1, me: 1, eu: 0 });
    expect(gov.sectorCounts.finance).toBe(1);
  });

  it("lays out the same way every time", () => {
    const a = buildMapNodes(salesState(), "dream100", {}).nodes.map((n) => [n.x, n.y]);
    const b = buildMapNodes(salesState(), "dream100", {}).nodes.map((n) => [n.x, n.y]);
    expect(a).toEqual(b);
  });
});
