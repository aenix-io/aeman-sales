import { describe, expect, it } from "vitest";

import { ADMIN_TABS, dealUrl, isSalesPath, panelValue, parsePanel, parseRoute, routeHref, TABS, tabOf, withQuery } from "./routes";

// The module's address is its state: every screen and every filter lives in
// /... and its query string, so a view can be linked and the back
// button walks the screens.
describe("parseRoute", () => {
  it("reads  (and /) as Actions, the landing tab, and keeps /today working", () => {
    expect(parseRoute("", "")).toEqual({ view: "actions", query: {} });
    expect(parseRoute("/", "")).toEqual({ view: "actions", query: {} });
    expect(parseRoute("/today", "").view).toBe("today");
    expect(tabOf("today")).toBe("actions");
  });

  it("reads the side panel's address", () => {
    expect(parsePanel("c:01J")).toEqual({ kind: "company", id: "01J" });
    expect(parsePanel("p:x")).toEqual({ kind: "person", id: "x" });
    expect(parsePanel("q:x")).toBeUndefined();
    expect(parsePanel(undefined)).toBeUndefined();
    expect(panelValue("person", "x")).toBe("p:x");
  });

  it("reads every list screen by its name", () => {
    for (const view of ["map", "progress", "companies", "people", "signals", "alumni", "pipeline", "feedback", "import", "settings"]) {
      expect(parseRoute(`/${view}`, "").view).toBe(view);
    }
  });

  it("reads a dossier as the list's name plus the id", () => {
    expect(parseRoute("/companies/01JABC", "")).toEqual({ view: "company", id: "01JABC", query: {} });
    expect(parseRoute("/people/01JXYZ/", "")).toEqual({ view: "person", id: "01JXYZ", query: {} });
  });

  it("decodes an id that needed escaping", () => {
    expect(parseRoute("/people/a%20b", "").id).toBe("a b");
  });

  it("carries the filters of the query string", () => {
    expect(parseRoute("/companies", "?segment=dream100&quiet=1").query).toEqual({
      segment: "dream100",
      quiet: "1",
    });
  });

  it("falls back to Actions for an address it does not know rather than an empty page", () => {
    expect(parseRoute("/nope", "").view).toBe("actions");
    expect(parseRoute("/signals/123", "").view).toBe("actions");
  });
});

describe("routeHref", () => {
  it("builds the address back from a route", () => {
    expect(routeHref({ view: "actions", query: {} })).toBe("/");
    expect(routeHref({ view: "today", query: {} })).toBe("/today");
    expect(routeHref({ view: "people", query: {} })).toBe("/people");
    expect(routeHref({ view: "company", id: "01JABC", query: {} })).toBe("/companies/01JABC");
  });

  it("drops empty filters from the query string", () => {
    expect(routeHref({ view: "companies", query: { segment: "dream100", stage: "" } })).toBe(
      "/companies?segment=dream100",
    );
  });

  it("round-trips through parseRoute", () => {
    const href = routeHref({ view: "signals", query: { category: "appearance", period: "30" } });
    const [path, search] = href.split("?");
    expect(parseRoute(path, `?${search}`)).toEqual({
      view: "signals",
      query: { category: "appearance", period: "30" },
    });
  });

  it("escapes an id with odd characters", () => {
    expect(routeHref({ view: "person", id: "a b", query: {} })).toBe("/people/a%20b");
  });
});

describe("withQuery", () => {
  it("sets and clears filters without touching the others", () => {
    const r = { view: "people" as const, query: { stage: "ready", role: "champion" } };
    expect(withQuery(r, { stage: "", q: "anna" }).query).toEqual({ role: "champion", q: "anna" });
  });
});

describe("TABS", () => {
  it("lands on Actions, then Map and Progress", () => {
    expect(TABS.slice(0, 4).map((t) => t.tab)).toEqual(["actions", "map", "progress", "companies"]);
  });

  it("ends the daily tabs with Help, before the Admin menu", () => {
    const daily = TABS.filter((t) => !ADMIN_TABS.has(t.tab)).map((t) => t.tab);
    expect(daily[daily.length - 1]).toBe("help");
  });
});

describe("the Help page's address", () => {
  it("parses /help and writes it back", () => {
    expect(parseRoute("/help", "")).toEqual({ view: "help", query: {} });
    expect(routeHref({ view: "help", query: {} })).toBe("/help");
  });
});

describe("tabOf", () => {
  it("lights the list's tab while one of its dossiers is open", () => {
    expect(tabOf("company")).toBe("companies");
    expect(tabOf("person")).toBe("people");
    expect(tabOf("pipeline")).toBe("pipeline");
  });
});

describe("isSalesPath", () => {
  it("claims  and everything under it, not a lookalike", () => {
    expect(isSalesPath("")).toBe(true);
    expect(isSalesPath("/people/1")).toBe(true);
    expect(isSalesPath("force")).toBe(false);
    expect(isSalesPath("/sales")).toBe(true);
    expect(isSalesPath("/")).toBe(true);
  });
});

describe("dealUrl", () => {
  it("joins the account's address and the deal id, with or without a trailing slash", () => {
    expect(dealUrl("https://acme.pipedrive.com", 42)).toBe("https://acme.pipedrive.com/deal/42");
    expect(dealUrl("https://acme.pipedrive.com/", 42)).toBe("https://acme.pipedrive.com/deal/42");
  });

  it("is nothing without an address or a deal", () => {
    expect(dealUrl(undefined, 42)).toBeUndefined();
    expect(dealUrl("https://acme.pipedrive.com", undefined)).toBeUndefined();
  });
});
