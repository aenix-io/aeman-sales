// One category at a time: the segmented control at the top of the tables,
// the map and Actions. The choice lives in the address (?cat=) and is
// remembered for the next visit; `[` and `]` step through the categories.

import { useEffect } from "react";

import { useSales } from "./context";
import { HelpTip } from "./HelpTip";
import { segmentPlural } from "./kinds";
import type { Segment } from "./types";

const KEY = "sales.category";
export const ALL = "all";

function storage(): Storage | null {
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

/** pickCategory: the address's category, else the remembered one, else the
 *  first; "all" only where it is allowed. Pure. */
export function pickCategory(fromQuery: string | undefined, remembered: string | null, order: readonly string[], allowAll: boolean): string {
  const ok = (v: string | null | undefined): v is string => !!v && (order.includes(v) || (allowAll && v === ALL));
  if (ok(fromQuery)) {
    return fromQuery;
  }
  if (ok(remembered)) {
    return remembered;
  }
  return order[0] ?? "dream100";
}

/** stepCategory: the next (+1) or previous (-1) category, wrapping. Pure. */
export function stepCategory(current: string, delta: number, order: readonly string[]): string {
  const i = order.indexOf(current);
  const n = order.length;
  if (n === 0) {
    return current;
  }
  return order[(((i < 0 ? 0 : i) + delta) % n + n) % n];
}

/** useCategory: the category of the screen and its setter. */
export function useCategory(allowAll = false): [string, (c: string) => void] {
  const { state, route, setQuery } = useSales();
  const order = state.segments.length ? state.segments.map((s) => s.id) : ["dream100"];
  const cat = pickCategory(route.query.cat, typeof window === "undefined" ? null : (storage()?.getItem(KEY) ?? null), order, allowAll);
  const set = (c: string) => {
    if (c !== ALL) {
      storage()?.setItem(KEY, c);
    }
    setQuery({ cat: c });
  };
  return [cat, set];
}

/** isPersonCentred: the server's word on whether a category's people stand on their own. */
export function isPersonCentred(segments: readonly { id: Segment; person_centred: boolean }[], cat: string): boolean {
  return segments.find((s) => s.id === cat)?.person_centred ?? false;
}

export function CategoryBar({ value, onChange, allowAll = false, counts }: {
  value: string;
  onChange: (c: string) => void;
  allowAll?: boolean;
  counts?: Record<string, number>;
}) {
  const { state } = useSales();
  const order = [...state.segments.map((s) => s.id as string), ...(allowAll ? [ALL] : [])];
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = document.activeElement as HTMLElement | null;
      if (e.metaKey || e.ctrlKey || e.altKey || (el && (/^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName) || el.isContentEditable))) {
        return;
      }
      if (e.key === "[" || e.key === "]") {
        e.preventDefault();
        onChange(stepCategory(value, e.key === "]" ? 1 : -1, order));
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });
  return (
    <div className="sales-seg sales-catbar" role="group" aria-label="Category" data-fb="category-bar">
      {order.map((c) => (
        <button
          key={c}
          type="button"
          className={c === value ? "sales-seg-on" : undefined}
          aria-pressed={c === value}
          onClick={() => onChange(c)}
          title={c === value ? undefined : "[ and ] step through the categories"}
        >
          {c === ALL ? "All categories" : segmentPlural(c)}
          {counts && counts[c] !== undefined && <span className="sales-catbar-n">{counts[c]}</span>}
        </button>
      ))}
      <HelpTip id="common.category" />
    </div>
  );
}
