import { describe, expect, it } from "vitest";

import { countTicks, stack } from "./chartgeom";
import {
  NAMES_ZOOM,
  PEOPLE_ZOOM,
  WORLD,
  arcPath,
  clampZoom,
  collide,
  companyRadius,
  cullLabels,
  fitTransform,
  initials,
  logoUrl,
  nearestInDirection,
  personRadius,
  ringAround,
  toScreen,
  toWorld,
  worldOf,
  zoomAt,
  type Circle,
} from "./mapgeom";

describe("worldOf: scores to the plane", () => {
  it("puts warmth along x (cold left) and interest up y (loud on top)", () => {
    expect(worldOf(0, 0)).toEqual({ x: 0, y: WORLD.h });
    expect(worldOf(100, 100)).toEqual({ x: WORLD.w, y: 0 });
    expect(worldOf(50, 50)).toEqual({ x: WORLD.w / 2, y: WORLD.h / 2 });
  });

  it("clamps scores outside 0–100", () => {
    expect(worldOf(-5, 140)).toEqual({ x: 0, y: 0 });
  });
});

describe("radii", () => {
  it("grows a company's area with its size, smallest and largest fixed", () => {
    expect(companyRadius(0)).toBe(3);
    expect(companyRadius(100)).toBe(10);
    // area, not radius, is proportional to size
    const a = (r: number) => (r - 3) ** 2;
    expect(a(companyRadius(25)) / a(companyRadius(100))).toBeCloseTo(0.25, 1);
  });

  it("keeps people smaller than companies", () => {
    expect(personRadius(100)).toBeLessThan(companyRadius(100));
    expect(personRadius(0)).toBeGreaterThanOrEqual(3);
    expect(personRadius(100)).toBeLessThanOrEqual(companyRadius(100));
  });
});

describe("collide", () => {
  const circles = (): Circle[] => [
    { id: "a", x: 100, y: 100, r: 10 },
    { id: "b", x: 100, y: 100, r: 10 },
    { id: "c", x: 105, y: 100, r: 10 },
    { id: "far", x: 600, y: 300, r: 10 },
  ];

  it("separates overlapping circles", () => {
    const out = collide(circles());
    for (let i = 0; i < out.length; i++) {
      for (let j = i + 1; j < out.length; j++) {
        const d = Math.hypot(out[i].x - out[j].x, out[i].y - out[j].y);
        expect(d).toBeGreaterThanOrEqual(out[i].r + out[j].r - 0.5);
      }
    }
  });

  it("is deterministic and independent of the input order", () => {
    const a = collide(circles());
    const b = collide([...circles()].reverse());
    const byId = (xs: Circle[]) => Object.fromEntries(xs.map((c) => [c.id, [c.x, c.y]]));
    expect(byId(a)).toEqual(byId(b));
    expect(byId(collide(circles()))).toEqual(byId(a));
  });

  it("leaves a circle that overlaps nothing where it was", () => {
    const far = collide(circles()).find((c) => c.id === "far")!;
    expect(far).toMatchObject({ x: 600, y: 300 });
  });

  it("nudges by little: a crowd stays near its anchor", () => {
    for (const c of collide(circles())) {
      if (c.id !== "far") {
        expect(Math.hypot(c.x - 102, c.y - 100)).toBeLessThan(40);
      }
    }
  });

  it("keeps circles inside the plane", () => {
    const out = collide([
      { id: "a", x: 0, y: 0, r: 10 },
      { id: "b", x: 0, y: 0, r: 10 },
    ]);
    for (const c of out) {
      expect(c.x).toBeGreaterThanOrEqual(c.r);
      expect(c.y).toBeGreaterThanOrEqual(c.r);
    }
  });

  it("takes an empty list", () => {
    expect(collide([])).toEqual([]);
  });
});

describe("the viewport", () => {
  it("fits the plane into the view with a margin, centred", () => {
    const t = fitTransform({ x0: 0, y0: 0, x1: WORLD.w, y1: WORLD.h }, 1200, 800, 40);
    const tl = toScreen(t, 0, 0);
    const br = toScreen(t, WORLD.w, WORLD.h);
    expect(tl.x).toBeGreaterThanOrEqual(39.9);
    expect(br.x).toBeLessThanOrEqual(1160.1);
    expect(tl.y).toBeGreaterThanOrEqual(39.9);
    expect(br.y).toBeLessThanOrEqual(760.1);
    expect((tl.x + br.x) / 2).toBeCloseTo(600);
  });

  it("zooms around the pointer: the point under it stays put", () => {
    const t = { k: 1, tx: 10, ty: 20 };
    const before = toWorld(t, 300, 200);
    const z = zoomAt(t, 2, 300, 200);
    expect(z.k).toBe(2);
    const after = toWorld(z, 300, 200);
    expect(after.x).toBeCloseTo(before.x);
    expect(after.y).toBeCloseTo(before.y);
  });

  it("clamps the zoom", () => {
    expect(clampZoom(0.01)).toBe(0.5);
    expect(clampZoom(99)).toBe(12);
    expect(zoomAt({ k: 12, tx: 0, ty: 0 }, 2, 0, 0).k).toBe(12);
  });

  it("shows people past one threshold and their names past a higher one", () => {
    expect(PEOPLE_ZOOM).toBeGreaterThan(1);
    expect(NAMES_ZOOM).toBeGreaterThan(PEOPLE_ZOOM);
  });
});

describe("ringAround", () => {
  it("places n dots evenly on a ring from the top, clockwise", () => {
    const p = ringAround(100, 100, 20, 4);
    expect(p[0].x).toBeCloseTo(100);
    expect(p[0].y).toBeCloseTo(80);
    expect(p[1].x).toBeCloseTo(120);
    expect(p[1].y).toBeCloseTo(100);
  });

  it("takes none", () => {
    expect(ringAround(0, 0, 10, 0)).toEqual([]);
  });
});

describe("arcPath: the coverage arc", () => {
  it("draws nothing at zero and a full ring at or past the target", () => {
    expect(arcPath(0, 0, 10, 0)).toBe("");
    expect(arcPath(0, 0, 10, 1)).toContain("A10,10");
    expect(arcPath(0, 0, 10, 2)).toBe(arcPath(0, 0, 10, 1));
  });

  it("takes the long way round past half", () => {
    expect(arcPath(0, 0, 10, 0.75)).toContain(" 0 1 1 ");
    expect(arcPath(0, 0, 10, 0.25)).toContain(" 0 0 1 ");
  });
});

describe("cullLabels", () => {
  it("keeps the most important label of two that overlap", () => {
    const kept = cullLabels([
      { id: "low", x: 0, y: 0, w: 50, h: 12, priority: 2 },
      { id: "high", x: 10, y: 4, w: 50, h: 12, priority: 1 },
      { id: "apart", x: 200, y: 0, w: 50, h: 12, priority: 3 },
    ]);
    expect([...kept].sort()).toEqual(["apart", "high"]);
  });

  it("breaks ties by id, so it never flickers", () => {
    const a = cullLabels([
      { id: "b", x: 0, y: 0, w: 10, h: 10, priority: 1 },
      { id: "a", x: 0, y: 0, w: 10, h: 10, priority: 1 },
    ]);
    expect([...a]).toEqual(["a"]);
  });
});

describe("nearestInDirection", () => {
  const pts = [
    { id: "o", x: 0, y: 0 },
    { id: "right", x: 50, y: 5 },
    { id: "farRight", x: 200, y: 0 },
    { id: "up", x: 0, y: -40 },
    { id: "diag", x: 30, y: -30 },
  ];

  it("moves to the closest node roughly that way", () => {
    expect(nearestInDirection(pts, "o", "right")).toBe("right");
    expect(nearestInDirection(pts, "o", "up")).toBe("up");
    expect(nearestInDirection(pts, "right", "left")).toBe("o");
    expect(nearestInDirection(pts, "o", "right")).not.toBe("farRight");
  });

  it("stays when nothing lies that way", () => {
    expect(nearestInDirection(pts, "o", "down")).toBe("o");
  });
});

describe("initials and logos (kept from the constellations)", () => {
  it("takes two letters", () => {
    expect(initials("Acme Cloud")).toBe("AC");
    expect(initials("Gamma")).toBe("GA");
    expect(initials("")).toBe("?");
  });

  it("asks the favicon service for a bare host", () => {
    expect(logoUrl("https://www.acme.io/x")).toBe("https://icons.duckduckgo.com/ip3/www.acme.io.ico");
    expect(logoUrl(undefined)).toBeUndefined();
  });
});

describe("chart helpers still used by the pipeline", () => {
  it("counts and stacks", () => {
    expect(countTicks(3, 4)).toEqual([0, 1, 2, 3]);
    expect(stack([1, 2])).toEqual([
      { y0: 0, y1: 1 },
      { y0: 1, y1: 3 },
    ]);
  });
});
