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

  it("lays out the same way every time", () => {
    const a = buildMapNodes(salesState(), "dream100", {}).nodes.map((n) => [n.x, n.y]);
    const b = buildMapNodes(salesState(), "dream100", {}).nodes.map((n) => [n.x, n.y]);
    expect(a).toEqual(b);
  });
});
