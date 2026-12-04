import { describe, expect, it } from "vitest";

import { cutQuote, fbId, findQuote, meaningful, pickTarget, splitId, type FbNode } from "./fbpath";

// A small tree of fake elements: enough of the DOM for the rules.
interface Fake extends FbNode {
  kids: Fake[];
  attrs: Record<string, string>;
}

function el(tag: string, attrs: Record<string, string> = {}, kids: (Fake | string)[] = []): Fake {
  const n: Fake = {
    tagName: tag.toUpperCase(),
    className: attrs.class ?? "",
    attrs,
    kids: [],
    parentElement: null,
    previousElementSibling: null,
    getAttribute: (name) => (name in attrs ? attrs[name] : null),
    childNodes: kids.map((k) => (typeof k === "string" ? { nodeType: 3, textContent: k } : { nodeType: 1, textContent: null })),
  };
  let prev: Fake | null = null;
  for (const k of kids) {
    if (typeof k !== "string") {
      k.parentElement = n;
      k.previousElementSibling = prev;
      prev = k;
      n.kids.push(k);
    }
  }
  return n;
}

describe("the feedback target", () => {
  const cell = el("td", { class: "num sales-fb-x" }, ["42"]);
  const row2 = el("tr", {}, [el("td", {}, ["a"]), el("td", {}, ["b"]), cell]);
  const table = el("table", { "data-fb": "companies.table" }, [el("tbody", {}, [el("tr", {}, []), row2])]);
  const body = el("body", {}, [el("div", {}, [table])]);
  void body;

  it("is the smallest meaningful element under the pointer", () => {
    const inner = el("span", {}, []);
    const chip = el("span", { class: "sales-chip" }, [inner]);
    el("div", {}, [chip]);
    expect(pickTarget(inner)).toBe(chip);
    expect(pickTarget(cell)).toBe(cell);
    expect(meaningful(el("div", {}, ["text"]))).toBe(true);
    expect(meaningful(el("div", {}, ["  "]))).toBe(false);
    expect(meaningful(el("circle"))).toBe(true);
  });

  it("is named by its anchor and a short path of tags, classes and places", () => {
    expect(fbId(cell)).toBe("companies.table > tbody:nth-of-type(1) > tr:nth-of-type(2) > td.num:nth-of-type(3)");
    expect(fbId(table)).toBe("companies.table");
  });

  it("falls back to the page and cuts a deep path to five steps", () => {
    let leaf = el("b", {}, ["x"]);
    let n: Fake = leaf;
    for (let i = 0; i < 6; i++) {
      n = el("div", {}, [n]);
    }
    el("body", {}, [n]);
    const id = fbId(leaf);
    expect(id.startsWith("page > … ")).toBe(true);
    expect(id.split(" > ")).toHaveLength(6);
    leaf = el("p", {}, ["y"]);
    el("body", {}, [leaf]);
    expect(fbId(leaf)).toBe("page > p:nth-of-type(1)");
  });

  it("splits an id back into its anchor and a selector; an old id is an anchor", () => {
    expect(splitId("map.axis.x")).toEqual({ anchor: "map.axis.x", selector: "" });
    expect(splitId("t > tr:nth-of-type(2) > td:nth-of-type(1)")).toEqual({ anchor: "t", selector: ":scope > tr:nth-of-type(2) > td:nth-of-type(1)" });
    expect(splitId("page > … div:nth-of-type(1) > b:nth-of-type(1)")).toEqual({ anchor: "page", selector: "div:nth-of-type(1) > b:nth-of-type(1)" });
  });
});

describe("the quote", () => {
  it("is the selection with spaces collapsed, at most 300 characters", () => {
    expect(cutQuote("  Our \n relationship  ")).toBe("Our relationship");
    const long = cutQuote("x".repeat(400));
    expect(long).toHaveLength(300);
    expect(long.endsWith("…")).toBe(true);
  });

  it("is found across text nodes, whitespace compared loosely", () => {
    expect(findQuote(["Hello ", "big  world", "!"], "big world")).toEqual({ start: [1, 0], end: [1, 10] });
    expect(findQuote(["Our rela", "tionship →"], "Our relationship")).toEqual({ start: [0, 0], end: [1, 8] });
    expect(findQuote(["abc"], "xyz")).toBeNull();
    expect(findQuote(["abc"], "")).toBeNull();
  });
});
