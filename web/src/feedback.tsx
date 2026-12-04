// Feedback mode: the sales team comments on any element of the interface.
// While it is on, hovering outlines the smallest meaningful element under the
// pointer, a click opens a small comment box anchored to it, and a text
// selection opens one with the quote; the comment stores the element's id
// (its data-fb anchor and a short path), the screen, the visible label and
// the quote — never a screenshot. FeedbackHighlight outlines the element a
// comment was left on (?fb=) and marks its quote (?fbc=).

import { useEffect, useRef, useState } from "react";

import { salesApi } from "./api";
import { AsyncButton } from "./components";
import { useSales } from "./context";
import { cutQuote, fbId, findQuote, PAGE, pickTarget, splitId, type FbNode } from "./fbpath";

/** fbLabel: what an element shows — its aria-label, else its text, trimmed to 80. Pure. */
export function fbLabel(ariaLabel: string | null | undefined, text: string | null | undefined, max = 80): string {
  const raw = (ariaLabel && ariaLabel.trim()) || (text ?? "");
  const t = raw.replace(/\s+/g, " ").trim();
  return t.length > max ? `${t.slice(0, max - 1)}…` : t;
}

/** screenName: a route (path with or without query) in words. Pure. */
export function screenName(route: string): string {
  const path = route.split("?")[0].replace(/^\/x\/sales/, "");
  const parts = path.split("/").filter(Boolean);
  if (parts.length === 0) {
    return "Actions";
  }
  if (parts.length >= 2 && parts[0] === "companies") {
    return "Company dossier";
  }
  if (parts.length >= 2 && parts[0] === "people") {
    return "Person dossier";
  }
  const names: Record<string, string> = {
    today: "Today",
    map: "Map",
    progress: "Progress",
    companies: "Companies",
    people: "People",
    signals: "Signals",
    events: "Events",
    alumni: "Alumni",
    pipeline: "Pipeline",
    feedback: "Feedback",
    import: "Import",
    settings: "Settings",
    help: "Help",
  };
  return names[parts[0]] ?? parts[0];
}

/** withFb: a route with ?fb=<element> added (replacing one), and ?fbc=<comment> when given, so its quote is marked. Pure. */
export function withFb(route: string, element: string, comment?: string): string {
  const [path, qs = ""] = route.split("?");
  const params = new URLSearchParams(qs);
  params.set("fb", element);
  if (comment) {
    params.set("fbc", comment);
  } else {
    params.delete("fbc");
  }
  return `${path}?${params.toString()}`;
}

/** fbTarget: the smallest meaningful element under the pointer, outside the feedback UI itself. */
export function fbTarget(el: Element | null): HTMLElement | null {
  if (!el || el.closest(".sales-fb-ui, .sales-fb-toggle")) {
    return null;
  }
  return pickTarget(el as unknown as FbNode) as unknown as HTMLElement | null;
}

/** resolveFb: the element an id names — its path inside the anchor, else the anchor. */
export function resolveFb(id: string): Element | null {
  const { anchor, selector } = splitId(id);
  const base = anchor === PAGE ? document.body : document.querySelector(`[data-fb="${CSS.escape(anchor)}"]`);
  if (!base || !selector) {
    return base;
  }
  try {
    return base.querySelector(selector) ?? base;
  } catch {
    return base;
  }
}

/** quoteBoxes: the boxes of a quote's text inside an element; none when it is not there. */
function quoteBoxes(el: Element, quote: string): Box[] {
  const nodes: Text[] = [];
  const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  for (let n = walk.nextNode(); n; n = walk.nextNode()) {
    nodes.push(n as Text);
  }
  const span = findQuote(
    nodes.map((n) => n.data),
    quote,
  );
  if (!span) {
    return [];
  }
  const r = document.createRange();
  r.setStart(nodes[span.start[0]], span.start[1]);
  r.setEnd(nodes[span.end[0]], span.end[1]);
  return Array.from(r.getClientRects()).map((b) => ({ top: b.top, left: b.left, width: b.width, height: b.height }));
}

interface Box {
  top: number;
  left: number;
  width: number;
  height: number;
}

function boxOf(el: Element): Box {
  const r = el.getBoundingClientRect();
  return { top: r.top, left: r.left, width: r.width, height: r.height };
}

interface Draft {
  element: string;
  label: string;
  quote?: string;
  box: Box;
}

function draftOf(t: HTMLElement, quote?: string): Draft {
  return { element: fbId(t as unknown as FbNode), label: fbLabel(t.getAttribute("aria-label"), t.textContent), quote, box: boxOf(t) };
}

/** selectionDraft: a comment on the text selected in the page, outside the feedback UI. */
function selectionDraft(): Draft | null {
  const sel = window.getSelection();
  if (!sel || sel.isCollapsed || sel.rangeCount === 0) {
    return null;
  }
  const quote = cutQuote(sel.toString());
  const r = sel.getRangeAt(0);
  const at = r.commonAncestorContainer;
  const t = fbTarget(at.nodeType === 1 ? (at as Element) : at.parentElement);
  if (!quote || !t) {
    return null;
  }
  const d = draftOf(t, quote);
  const b = r.getBoundingClientRect();
  return { ...d, box: { top: b.top, left: b.left, width: b.width, height: b.height } };
}

export function FeedbackLayer() {
  const { run, toast, setFeedbackMode } = useSales();
  const [hover, setHover] = useState<{ id: string; box: Box } | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [text, setText] = useState("");
  const draftRef = useRef(draft);
  draftRef.current = draft;
  // A selection ends in a click; that click is the selection's, not a new comment.
  const skipClick = useRef(false);
  const area = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    const onMove = (e: MouseEvent) => {
      if (draftRef.current) {
        return;
      }
      const t = fbTarget(e.target as Element);
      setHover(t ? { id: fbId(t as unknown as FbNode), box: boxOf(t) } : null);
    };
    const onUp = (e: MouseEvent) => {
      if (draftRef.current || (e.target as Element).closest(".sales-fb-ui, .sales-fb-toggle")) {
        return;
      }
      const d = selectionDraft();
      if (d) {
        skipClick.current = true;
        setText("");
        setHover(null);
        setDraft(d);
      }
    };
    const onClick = (e: MouseEvent) => {
      const el = e.target as Element;
      if (el.closest(".sales-fb-ui, .sales-fb-toggle")) {
        return;
      }
      e.preventDefault();
      e.stopPropagation();
      if (skipClick.current) {
        skipClick.current = false;
        return;
      }
      const t = fbTarget(el);
      if (!t) {
        return;
      }
      setText("");
      setHover(null);
      setDraft(draftOf(t));
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") {
        return;
      }
      if (draftRef.current) {
        setDraft(null);
      } else {
        setFeedbackMode(false);
      }
    };
    document.addEventListener("mousemove", onMove, true);
    document.addEventListener("mouseup", onUp, true);
    document.addEventListener("click", onClick, true);
    window.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousemove", onMove, true);
      document.removeEventListener("mouseup", onUp, true);
      document.removeEventListener("click", onClick, true);
      window.removeEventListener("keydown", onKey);
    };
  }, [setFeedbackMode]);

  useEffect(() => {
    if (draft) {
      area.current?.focus();
    }
  }, [draft]);

  const send = async () => {
    if (!draft || !text.trim()) {
      return;
    }
    const r = await run(() =>
      salesApi.createFeedback({
        element: draft.element,
        route: window.location.pathname + window.location.search,
        label: draft.label,
        quote: draft.quote,
        text: text.trim(),
      }),
    );
    if (r.ok) {
      toast({ text: "Comment sent" });
      setDraft(null);
    }
  };

  // The box sits under the element, or above it near the bottom of the window.
  const boxStyle = (b: Box) => {
    const w = 320;
    const left = Math.max(8, Math.min(window.innerWidth - w - 8, b.left));
    const below = b.top + b.height + 8;
    return below + 200 < window.innerHeight ? { left, top: below, width: w } : { left, bottom: window.innerHeight - b.top + 8, width: w };
  };

  return (
    <div className="sales-fb-ui">
      <div className="sales-fb-banner" role="status">
        Feedback mode: click any part of the screen or select a text to comment on it. Esc leaves.
      </div>
      {hover && !draft && (
        <div className="sales-fb-outline" style={{ top: hover.box.top - 2, left: hover.box.left - 2, width: hover.box.width + 4, height: hover.box.height + 4 }} aria-hidden="true">
          <span className="sales-fb-tag">{hover.id}</span>
        </div>
      )}
      {draft && (
        <>
          <div
            className="sales-fb-outline sales-fb-outline-on"
            style={{ top: draft.box.top - 2, left: draft.box.left - 2, width: draft.box.width + 4, height: draft.box.height + 4 }}
            aria-hidden="true"
          />
          <div className="sales-fb-box" role="dialog" aria-label="Comment on this element" style={boxStyle(draft.box)}>
            <div className="sales-fb-box-head">
              <span className="sales-strong">{draft.label || draft.element}</span>
              <span className="sales-muted sales-fb-id">{draft.element}</span>
            </div>
            {draft.quote && <blockquote className="sales-fb-quote">{draft.quote}</blockquote>}
            <textarea
              ref={area}
              rows={4}
              value={text}
              placeholder="What should change here?"
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
                  e.preventDefault();
                  void send();
                }
              }}
            />
            <div className="sales-fb-box-foot">
              <button type="button" className="btn" onClick={() => setDraft(null)}>
                Cancel
              </button>
              <AsyncButton className="btn btn-primary" disabled={!text.trim()} onClick={send}>
                Send
              </AsyncButton>
            </div>
          </div>
        </>
      )}
    </div>
  );
}

/** FeedbackHighlight: outlines the element named by ?fb= for a few seconds, and marks the quote of the comment named by ?fbc= inside it. */
export function FeedbackHighlight() {
  const { route, state } = useSales();
  const id = route.query.fb;
  const quote = state.feedback.find((f) => f.id === route.query.fbc)?.quote ?? "";
  const [box, setBox] = useState<Box | null>(null);
  const [marks, setMarks] = useState<Box[]>([]);
  useEffect(() => {
    if (!id) {
      setBox(null);
      setMarks([]);
      return;
    }
    let tries = 0;
    let hide = 0;
    const find = window.setInterval(() => {
      const el = resolveFb(id);
      tries++;
      if (el) {
        window.clearInterval(find);
        el.scrollIntoView({ block: "center", behavior: "auto" });
        window.requestAnimationFrame(() => {
          setBox(boxOf(el));
          setMarks(quote ? quoteBoxes(el, quote) : []);
        });
        hide = window.setTimeout(() => {
          setBox(null);
          setMarks([]);
        }, 4000);
      } else if (tries > 20) {
        window.clearInterval(find);
      }
    }, 100);
    return () => {
      window.clearInterval(find);
      window.clearTimeout(hide);
    };
  }, [id, quote]);
  if (!box) {
    return null;
  }
  return (
    <>
      <div
        className="sales-fb-outline sales-fb-outline-on sales-fb-flash"
        style={{ top: box.top - 3, left: box.left - 3, width: box.width + 6, height: box.height + 6 }}
        aria-hidden="true"
      >
        <span className="sales-fb-tag">{id}</span>
      </div>
      {marks.map((m, i) => (
        <div key={i} className="sales-fb-mark" style={{ top: m.top, left: m.left, width: m.width, height: m.height }} aria-hidden="true" />
      ))}
    </>
  );
}
