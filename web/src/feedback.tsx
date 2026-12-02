// Feedback mode: the sales team comments on any element of the interface.
// While it is on, hovering outlines the nearest element marked data-fb, a
// click opens a small comment box anchored to it; the comment stores the
// element's id, the screen and its visible label — never a screenshot.
// FeedbackHighlight outlines the element a comment was left on (?fb=).

import { useEffect, useRef, useState } from "react";

import { salesApi } from "./api";
import { AsyncButton } from "./components";
import { useSales } from "./context";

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
    alumni: "Alumni",
    pipeline: "Pipeline",
    feedback: "Feedback",
    import: "Import",
    settings: "Settings",
  };
  return names[parts[0]] ?? parts[0];
}

/** withFb: a route with ?fb=<element> added (replacing one). Pure. */
export function withFb(route: string, element: string): string {
  const [path, qs = ""] = route.split("?");
  const params = new URLSearchParams(qs);
  params.set("fb", element);
  return `${path}?${params.toString()}`;
}

/** fbTarget: the nearest element marked data-fb, outside the feedback UI itself. */
export function fbTarget(el: Element | null): HTMLElement | null {
  if (!el || el.closest(".sales-fb-ui, .sales-fb-toggle")) {
    return null;
  }
  return el.closest<HTMLElement>("[data-fb]");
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
  box: Box;
}

export function FeedbackLayer() {
  const { run, toast, setFeedbackMode } = useSales();
  const [hover, setHover] = useState<{ id: string; box: Box } | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [text, setText] = useState("");
  const draftRef = useRef(draft);
  draftRef.current = draft;
  const area = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    const onMove = (e: MouseEvent) => {
      if (draftRef.current) {
        return;
      }
      const t = fbTarget(e.target as Element);
      setHover(t ? { id: t.dataset.fb ?? "", box: boxOf(t) } : null);
    };
    const onClick = (e: MouseEvent) => {
      const el = e.target as Element;
      if (el.closest(".sales-fb-ui, .sales-fb-toggle")) {
        return;
      }
      const t = fbTarget(el);
      e.preventDefault();
      e.stopPropagation();
      if (!t) {
        return;
      }
      setText("");
      setHover(null);
      setDraft({ element: t.dataset.fb ?? "", label: fbLabel(t.getAttribute("aria-label"), t.textContent), box: boxOf(t) });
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
    document.addEventListener("click", onClick, true);
    window.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousemove", onMove, true);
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
        Feedback mode: click any part of the screen to comment on it. Esc leaves.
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

/** FeedbackHighlight: outlines the element named by ?fb= for a few seconds. */
export function FeedbackHighlight() {
  const { route } = useSales();
  const id = route.query.fb;
  const [box, setBox] = useState<Box | null>(null);
  useEffect(() => {
    if (!id) {
      setBox(null);
      return;
    }
    let tries = 0;
    let hide = 0;
    const find = window.setInterval(() => {
      const el = document.querySelector(`[data-fb="${CSS.escape(id)}"]`);
      tries++;
      if (el) {
        window.clearInterval(find);
        el.scrollIntoView({ block: "center", behavior: "auto" });
        window.requestAnimationFrame(() => setBox(boxOf(el)));
        hide = window.setTimeout(() => setBox(null), 4000);
      } else if (tries > 20) {
        window.clearInterval(find);
      }
    }, 100);
    return () => {
      window.clearInterval(find);
      window.clearTimeout(hide);
    };
  }, [id]);
  if (!box) {
    return null;
  }
  return (
    <div
      className="sales-fb-outline sales-fb-outline-on sales-fb-flash"
      style={{ top: box.top - 3, left: box.left - 3, width: box.width + 6, height: box.height + 6 }}
      aria-hidden="true"
    >
      <span className="sales-fb-tag">{id}</span>
    </div>
  );
}
