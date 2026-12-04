// The sales module's address: /<screen>[/<id>] plus the filters in the
// query string. Pure; SalesApp pushes and pops these through history.

export type View =
  | "actions"
  | "today"
  | "map"
  | "progress"
  | "companies"
  | "company"
  | "people"
  | "person"
  | "signals"
  | "events"
  | "alumni"
  | "pipeline"
  | "import"
  | "feedback"
  | "sequences"
  | "mailboxes"
  | "settings"
  | "access"
  | "help";

export type Tab = Exclude<View, "company" | "person" | "today">;

export interface Route {
  view: View;
  id?: string;
  query: Record<string, string>;
}

export const TABS: readonly { tab: Tab; label: string }[] = [
  { tab: "actions", label: "Actions" },
  { tab: "map", label: "Map" },
  { tab: "progress", label: "Progress" },
  { tab: "companies", label: "Companies" },
  { tab: "people", label: "People" },
  { tab: "signals", label: "Signals" },
  { tab: "events", label: "Events" },
  { tab: "alumni", label: "Alumni" },
  { tab: "pipeline", label: "Pipeline" },
  { tab: "sequences", label: "Sequences" },
  { tab: "mailboxes", label: "Mailboxes" },
  { tab: "feedback", label: "Feedback" },
  { tab: "help", label: "Help" },
  { tab: "import", label: "Import" },
  { tab: "settings", label: "Settings" },
  { tab: "access", label: "Access" },
];

/** The tabs under the header's Admin menu: setup, not daily work. */
export const ADMIN_TABS: ReadonlySet<Tab> = new Set<Tab>(["mailboxes", "import", "settings", "access"]);

/** today: the old landing, now a section of Actions; its address still works. */
const LISTS = new Set<string>(["today", "map", "progress", "companies", "people", "signals", "events", "alumni", "pipeline", "feedback", "import", "settings", "sequences", "mailboxes", "access", "help"]);

/** SALES_BASE: all screens live at the standalone origin root. */
export const SALES_BASE = "";

/** isSalesPath: whether the page address belongs to the sales module. */
export function isSalesPath(pathname: string): boolean {
  return pathname === SALES_BASE || pathname.startsWith(`${SALES_BASE}/`);
}

export function parseRoute(pathname: string, search: string): Route {
  const query: Record<string, string> = {};
  new URLSearchParams(search).forEach((v, k) => {
    query[k] = v;
  });
  const rest = pathname.startsWith(SALES_BASE) ? pathname.slice(SALES_BASE.length) : pathname;
  const parts = rest.split("/").filter(Boolean);
  if (parts.length === 1 && LISTS.has(parts[0])) {
    return { view: parts[0] as View, query };
  }
  if (parts.length === 2 && (parts[0] === "companies" || parts[0] === "people")) {
    let id = parts[1];
    try {
      id = decodeURIComponent(id);
    } catch {
      // keep it raw
    }
    return { view: parts[0] === "companies" ? "company" : "person", id, query };
  }
  return { view: "actions", query: parts.length === 0 ? query : {} };
}

export function routeHref(route: Route): string {
  let path = SALES_BASE;
  switch (route.view) {
    case "actions":
      path += "/";
      break;
    case "company":
      path += `/companies/${encodeURIComponent(route.id ?? "")}`;
      break;
    case "person":
      path += `/people/${encodeURIComponent(route.id ?? "")}`;
      break;
    default:
      path += `/${route.view}`;
  }
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(route.query)) {
    if (v !== "" && v !== undefined) {
      params.set(k, v);
    }
  }
  const qs = params.toString();
  return qs ? `${path}?${qs}` : path;
}

/** withQuery: the same route with some filters set (non-empty) or cleared (""). */
export function withQuery(route: Route, patch: Record<string, string | undefined>): Route {
  const query = { ...route.query };
  for (const [k, v] of Object.entries(patch)) {
    if (v === undefined || v === "") {
      delete query[k];
    } else {
      query[k] = v;
    }
  }
  return { ...route, query };
}

export function tabOf(view: View): Tab {
  if (view === "company") {
    return "companies";
  }
  if (view === "person") {
    return "people";
  }
  if (view === "today") {
    return "actions";
  }
  return view;
}

export function companyHref(id: string): string {
  return routeHref({ view: "company", id, query: {} });
}

export function personHref(id: string): string {
  return routeHref({ view: "person", id, query: {} });
}

/** eventHref: the Events tab with one event marked (?e=). */
export function eventHref(id: string): string {
  return routeHref({ view: "events", query: { e: id } });
}

/** dealUrl: a Pipedrive deal's page under the account's address (state.pipedrive.url). */
export function dealUrl(base: string | undefined, dealId: number | undefined): string | undefined {
  if (!base || !dealId) {
    return undefined;
  }
  return `${base.replace(/\/+$/, "")}/deal/${dealId}`;
}

/** The side panel's address: ?panel=c:<id> for a company, p:<id> for a person. */
export type PanelRef = { kind: "company" | "person"; id: string };

export function parsePanel(v: string | undefined): PanelRef | undefined {
  if (!v || v.length < 3 || v[1] !== ":" || (v[0] !== "c" && v[0] !== "p")) {
    return undefined;
  }
  return { kind: v[0] === "c" ? "company" : "person", id: v.slice(2) };
}

export function panelValue(kind: "company" | "person", id: string): string {
  return `${kind === "company" ? "c" : "p"}:${id}`;
}
