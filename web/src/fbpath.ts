// Where a comment of feedback mode sits: the smallest meaningful element
// under the pointer, named by the nearest data-fb anchor and a short CSS path
// from it, found again later by that name, and the quote marked inside it.
// Pure over a minimal element shape, so the rules are testable without a DOM.

/** FbNode: the part of a DOM element the rules read. */
export interface FbNode {
  tagName: string;
  className?: string | { baseVal: string };
  parentElement: FbNode | null;
  previousElementSibling: FbNode | null;
  getAttribute(name: string): string | null;
  childNodes?: ArrayLike<{ nodeType: number; textContent: string | null }>;
}

/** The anchor of an id when no data-fb element encloses the target. */
export const PAGE = "page";
/** At most this many steps from the anchor to the element. */
export const MAX_STEPS = 5;
/** A quote is cut to this many characters. */
export const MAX_QUOTE = 300;
const SEP = " > ";

const MEANINGFUL = new Set([
  "p", "h1", "h2", "h3", "h4", "h5", "h6", "td", "th", "li", "dt", "dd", "button", "a", "input", "select", "textarea",
  "label", "summary", "img", "code", "pre", "blockquote", "figcaption", "caption", "legend", "option",
  "svg", "g", "circle", "rect", "path", "text", "line", "polygon", "ellipse",
]);
const CHIP = /(^|[\s-])(chip|badge|tag|pill)(\s|$|-)/;

function classOf(n: FbNode): string {
  const c = n.className;
  return (typeof c === "string" ? c : (c?.baseVal ?? "")).trim();
}

function ownText(n: FbNode): boolean {
  const kids = n.childNodes;
  if (!kids) {
    return false;
  }
  for (let i = 0; i < kids.length; i++) {
    if (kids[i].nodeType === 3 && (kids[i].textContent ?? "").trim() !== "") {
      return true;
    }
  }
  return false;
}

/** meaningful: an element a comment can name — a text block, a cell, a chip, a control, a heading, an SVG node, or an anchor. */
export function meaningful(n: FbNode): boolean {
  const tag = n.tagName.toLowerCase();
  return MEANINGFUL.has(tag) || CHIP.test(classOf(n)) || n.getAttribute("data-fb") !== null || ownText(n);
}

/** pickTarget: the smallest meaningful element at or above the one under the pointer. */
export function pickTarget(n: FbNode | null): FbNode | null {
  for (let x = n; x; x = x.parentElement) {
    if (x.tagName.toLowerCase() === "body" || x.tagName.toLowerCase() === "html") {
      return null;
    }
    if (meaningful(x)) {
      return x;
    }
  }
  return null;
}

function step(n: FbNode): string {
  const tag = n.tagName.toLowerCase();
  let nth = 1;
  for (let s = n.previousElementSibling; s; s = s.previousElementSibling) {
    if (s.tagName.toLowerCase() === tag) {
      nth++;
    }
  }
  const cls = classOf(n)
    .split(/\s+/)
    .find((c) => /^[a-zA-Z][\w-]*$/.test(c) && !c.startsWith("sales-fb") && !c.startsWith("sales-urg"));
  return `${tag}${cls ? `.${cls}` : ""}:nth-of-type(${nth})`;
}

/** fbId: "<nearest data-fb or page> > <path of at most five steps>"; the anchor alone when the element is the anchor. */
export function fbId(n: FbNode): string {
  const steps: string[] = [];
  let x: FbNode | null = n;
  let anchor = PAGE;
  while (x) {
    const fb = x.getAttribute("data-fb");
    if (fb !== null) {
      anchor = fb;
      break;
    }
    const tag = x.tagName.toLowerCase();
    if (tag === "body" || tag === "html") {
      break;
    }
    steps.unshift(step(x));
    x = x.parentElement;
  }
  if (steps.length === 0) {
    return anchor;
  }
  const deep = steps.length > MAX_STEPS;
  const path = steps.slice(-MAX_STEPS).join(SEP);
  // A path cut short is found among the anchor's descendants, not its children.
  return `${anchor}${SEP}${deep ? "… " : ""}${path}`;
}

/** splitId: an id's anchor and the selector of its path inside it ("" for the anchor itself). Old ids are anchors. */
export function splitId(id: string): { anchor: string; selector: string } {
  const i = id.indexOf(SEP);
  if (i < 0) {
    return { anchor: id, selector: "" };
  }
  const path = id.slice(i + SEP.length);
  return path.startsWith("… ") ? { anchor: id.slice(0, i), selector: path.slice(2) } : { anchor: id.slice(0, i), selector: `:scope${SEP}${path}` };
}

/** cutQuote: a selection as a quote — spaces collapsed, at most 300 characters. */
export function cutQuote(text: string): string {
  const t = text.replace(/\s+/g, " ").trim();
  return t.length > MAX_QUOTE ? t.slice(0, MAX_QUOTE - 1) + "…" : t;
}

/** QuoteSpan: where a quote lies across a run of text nodes: node index and offset at each end. */
export interface QuoteSpan {
  start: [number, number];
  end: [number, number];
}

/** findQuote: the span of a quote in text nodes, whitespace compared loosely; null when it is not there. */
export function findQuote(texts: readonly string[], quote: string): QuoteSpan | null {
  const q = quote.replace(/…$/, "").replace(/\s+/g, " ").trim();
  if (!q) {
    return null;
  }
  // Collapse the joined text, remembering where each kept character came from.
  let flat = "";
  const from: [number, number][] = [];
  let space = true;
  texts.forEach((t, ni) => {
    for (let ci = 0; ci < t.length; ci++) {
      const ch = /\s/.test(t[ci]) ? " " : t[ci];
      if (ch === " " && space) {
        continue;
      }
      space = ch === " ";
      flat += ch;
      from.push([ni, ci]);
    }
  });
  const at = flat.indexOf(q);
  if (at < 0) {
    return null;
  }
  const last = from[at + q.length - 1];
  return { start: from[at], end: [last[0], last[1] + 1] };
}
