// The fetch wrapper for /api/x/sales: JSON in and out, problem+json errors
// turned into a SalesError whose `detail` is what a toast shows.

import type {
  CompanyInput,
  ContentInput,
  ContentPiece,
  Feedback,
  FeedbackInput,
  ScorePoint,
  EventInput,
  ImportInput,
  ImportResult,
  MoveInput,
  PassInput,
  PersonInput,
  PipelineReport,
  Progress,
  ProgressActivity,
  PushInput,
  PushResult,
  SalesState,
  Settings,
  SignalInput,
  Touch,
  TouchInput,
  Draft,
  DraftInput,
  MailboxView,
  Playbook,
  PlaybookCheck,
  PlanItem,
  SendResult,
  Template,
} from "./types";

export class SalesError extends Error {
  readonly status: number;
  readonly title: string;
  readonly detail: string;
  readonly code: string;

  constructor(status: number, title: string, detail: string, code: string) {
    super(detail || title || `HTTP ${status}`);
    this.name = "SalesError";
    this.status = status;
    this.title = title;
    this.detail = detail;
    this.code = code;
  }
}

/** problemOf: the error a failed response stands for — its problem+json when
 *  it carries one, else the status line. */
export function problemOf(status: number, statusText: string, body: string): SalesError {
  try {
    const p = JSON.parse(body) as { title?: unknown; detail?: unknown; code?: unknown };
    if (p && typeof p === "object") {
      const title = typeof p.title === "string" ? p.title : statusText;
      const detail = typeof p.detail === "string" && p.detail ? p.detail : title;
      const code = typeof p.code === "string" ? p.code : "";
      return new SalesError(status, title, detail || `HTTP ${status}`, code);
    }
  } catch {
    // not JSON
  }
  const text = body.trim().slice(0, 200);
  return new SalesError(status, statusText, text || statusText || `HTTP ${status}`, "");
}

type Fetch = typeof fetch;

export async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  fetchImpl: Fetch = fetch,
): Promise<T> {
  const init: RequestInit = { method, headers: { Accept: "application/json" }, credentials: "same-origin" };
  if (body !== undefined) {
    init.body = JSON.stringify(body);
    init.headers = { ...init.headers, "Content-Type": "application/json" };
  }
  let res: Response;
  try {
    res = await fetchImpl(path, init);
  } catch (e) {
    throw new SalesError(0, "Network error", e instanceof Error ? e.message : "The server did not answer.", "network");
  }
  const text = await res.text();
  if (!res.ok) {
    throw problemOf(res.status, res.statusText, text);
  }
  return (text ? JSON.parse(text) : undefined) as T;
}

const enc = encodeURIComponent;

export const salesApi = {
  state: () => request<SalesState>("GET", "/api/x/sales/state").then(normalizeState),

  createCompany: (body: CompanyInput) => request<unknown>("POST", "/api/x/sales/companies", body),
  updateCompany: (id: string, body: CompanyInput) => request<unknown>("PATCH", `/api/x/sales/companies/${enc(id)}`, body),
  deleteCompany: (id: string) => request<unknown>("DELETE", `/api/x/sales/companies/${enc(id)}`),
  pass: (id: string, body: PassInput) => request<unknown>("POST", `/api/x/sales/companies/${enc(id)}/pass`, body),
  push: (id: string, body: PushInput) => request<PushResult>("POST", `/api/x/sales/companies/${enc(id)}/push`, body),

  createPerson: (body: PersonInput) => request<unknown>("POST", "/api/x/sales/people", body),
  updatePerson: (id: string, body: PersonInput) => request<unknown>("PATCH", `/api/x/sales/people/${enc(id)}`, body),
  deletePerson: (id: string) => request<unknown>("DELETE", `/api/x/sales/people/${enc(id)}`),
  movePerson: (id: string, body: MoveInput) => request<unknown>("POST", `/api/x/sales/people/${enc(id)}/move`, body),

  logTouch: (body: TouchInput) => request<Touch>("POST", "/api/x/sales/touches", body),
  deleteTouch: (id: string) => request<unknown>("DELETE", `/api/x/sales/touches/${enc(id)}`),

  createSignal: (body: SignalInput) => request<unknown>("POST", "/api/x/sales/signals", body),
  updateSignal: (id: string, body: Partial<SignalInput>) => request<unknown>("PATCH", `/api/x/sales/signals/${enc(id)}`, body),
  deleteSignal: (id: string) => request<unknown>("DELETE", `/api/x/sales/signals/${enc(id)}`),

  createEvent: (body: EventInput) => request<unknown>("POST", "/api/x/sales/events", body),
  updateEvent: (id: string, body: Partial<EventInput>) => request<unknown>("PATCH", `/api/x/sales/events/${enc(id)}`, body),
  deleteEvent: (id: string) => request<unknown>("DELETE", `/api/x/sales/events/${enc(id)}`),

  updateSettings: (body: Partial<Settings>) => request<unknown>("PATCH", "/api/x/sales/settings", body),
  importCsv: (body: ImportInput) => request<ImportResult>("POST", "/api/x/sales/import", body),
  /** progress: the weekly series of a segment ("" = every segment). */
  progress: (segment: string, weeks = 12) =>
    request<Progress>(
      "GET",
      `/api/x/sales/progress?${new URLSearchParams({ ...(segment ? { segment } : {}), weeks: String(weeks) }).toString()}`,
    ).then(normalizeProgress),
  history: (target: { company_id?: string; person_id?: string }, weeks = 26) =>
    request<ScorePoint[]>(
      "GET",
      `/api/x/sales/history?${new URLSearchParams({ ...target, weeks: String(weeks) } as Record<string, string>).toString()}`,
    ).then((h) => list(h)),
  createContent: (body: ContentInput) => request<ContentPiece>("POST", "/api/x/sales/content", body),
  updateContent: (id: string, body: ContentInput) => request<ContentPiece>("PATCH", `/api/x/sales/content/${enc(id)}`, body),
  deleteContent: (id: string) => request<unknown>("DELETE", `/api/x/sales/content/${enc(id)}`),
  createFeedback: (body: FeedbackInput) => request<Feedback>("POST", "/api/x/sales/feedback", body),
  replyFeedback: (id: string, text: string) => request<Feedback>("POST", `/api/x/sales/feedback/${enc(id)}/replies`, { text }),
  setFeedbackStatus: (id: string, status: Feedback["status"], reply = "") =>
    request<Feedback>("PATCH", `/api/x/sales/feedback/${enc(id)}`, { status, reply }),
  // ---- v3 ----
  enrichCompany: (id: string, source: string, dryRun = false) =>
    request<{ credits: number; filled: string[]; dry_run: boolean }>("POST", `/api/x/sales/enrich/companies/${enc(id)}`, { source, dry_run: dryRun }),
  connectMailbox: (email: string) => request<{ url: string }>("POST", "/api/x/sales/mailboxes/connect", { email }),
  updateMailbox: (id: string, body: { paused?: boolean; daily_cap?: number; name?: string }) =>
    request<MailboxView>("PATCH", `/api/x/sales/mailboxes/${enc(id)}`, body),
  removeMailbox: (id: string) => request<unknown>("DELETE", `/api/x/sales/mailboxes/${enc(id)}`),
  refreshMailboxes: () => request<unknown>("POST", "/api/x/sales/mailboxes/refresh"),
  playbook: (id: string) => request<PlaybookCheck>("GET", `/api/x/sales/playbooks/${enc(id)}`),
  checkPlaybook: (id: string, yaml: string) => request<PlaybookCheck>("POST", "/api/x/sales/playbooks/check", { id, yaml }),
  savePlaybook: (id: string, yaml: string) => request<Playbook>("PUT", `/api/x/sales/playbooks/${enc(id)}`, { yaml }),
  deletePlaybook: (id: string) => request<unknown>("DELETE", `/api/x/sales/playbooks/${enc(id)}`),
  saveTemplate: (id: string, body: { subject: string; body: string }) => request<Template>("PUT", `/api/x/sales/templates/${enc(id)}`, body),
  approveTemplate: (id: string) => request<Template>("POST", `/api/x/sales/templates/${enc(id)}/approve`),
  deleteTemplate: (id: string) => request<unknown>("DELETE", `/api/x/sales/templates/${enc(id)}`),
  sequence: (company: string, action: "start" | "pause" | "resume" | "switch" | "task-done", body: { playbook?: string; person_id?: string; reason?: string } = {}) =>
    request<unknown>("POST", `/api/x/sales/sequences/${enc(company)}/${action}`, body),
  tick: () => request<unknown>("POST", "/api/x/sales/sequences/tick"),
  plan: (days = 7) => request<PlanItem[]>("GET", `/api/x/sales/sequences/plan?days=${days}`).then((p) => list(p)),
  editDraft: (id: string, body: DraftInput) => request<Draft>("PATCH", `/api/x/sales/drafts/${enc(id)}`, body),
  approveDraft: (id: string, body: DraftInput = {}) => request<SendResult>("POST", `/api/x/sales/drafts/${enc(id)}/approve`, body),
  skipDraft: (id: string) => request<Draft>("POST", `/api/x/sales/drafts/${enc(id)}/skip`),
  devReply: (draftId: string, kind: string, text: string) =>
    request<unknown>("POST", "/api/x/sales/dev/reply", { draft_id: draftId, kind, text }),
  pipeline: (refresh = false) =>
    request<PipelineReport>("GET", refresh ? "/api/x/sales/pipeline?refresh=1" : "/api/x/sales/pipeline"),
};

/** noAccess: the state answer that means this account has no sales seat. */
export function isNoAccess(e: unknown): boolean {
  return e instanceof SalesError && (e.status === 403 || e.status === 404);
}

/** isPipedriveOff: the pipeline answer that means Pipedrive is not connected. */
export function isPipedriveOff(e: unknown): boolean {
  return e instanceof SalesError && (e.status === 409 || e.status === 412) && e.code === "pipedriveNotConfigured";
}

// ---- tolerance: a list the server left out (or sent as null) is an empty one ----

const list = <T,>(v: readonly T[] | null | undefined): T[] => (Array.isArray(v) ? [...v] : []);

const NO_TARGETS: SalesState["settings"]["weekly_targets"] = { touches: 0, connections: 0, guest_invites: 0, offers: 0, meetings: 0 };

/** normalizeState: the state with every list present, so a screen never
 *  trips over a missing one. Values are the server's; nothing is derived. */
export function normalizeState(s: SalesState): SalesState {
  const today = s.today ?? ({} as SalesState["today"]);
  const settings = s.settings ?? ({} as SalesState["settings"]);
  return {
    ...s,
    settings: {
      ...settings,
      pipedrive: settings.pipedrive ?? {},
      weekly_targets: { ...NO_TARGETS, ...(settings.weekly_targets ?? {}) },
      people_per_company: settings.people_per_company || 4,
      mail: settings.mail ?? { daily_cap: 40, ramp_start: 5, ramp_per_day: 3, warmup_floor: 70 },
      enrichment: settings.enrichment ?? { monthly_credits: 0 },
    },
    companies: list(s.companies).map((c) => ({
      ...c,
      attention: list(c.attention),
      tags: c.tags ?? undefined,
      warmth: c.warmth ?? 0,
      interest: c.interest ?? 0,
      size: c.size ?? 50,
      covered: c.covered ?? 0,
      coverage_target: c.coverage_target ?? 4,
      suggest_piece: !!c.suggest_piece,
    })),
    people: list(s.people).map((p) => ({
      ...p,
      attention: list(p.attention),
      offer_reasons: list(p.offer_reasons),
      history: p.history ?? undefined,
      guest_invited: !!p.guest_invited,
      category: p.category ?? "other",
      warmth: p.warmth ?? 0,
      interest: p.interest ?? 0,
      size: p.size ?? 25,
      suggest_piece: !!p.suggest_piece,
    })),
    touches: list(s.touches),
    signals: list(s.signals),
    events: list(s.events),
    content: list(s.content),
    feedback: list(s.feedback).map((f) => ({ ...f, replies: list(f.replies) })),
    actions: list(s.actions).map((g) => ({ ...g, items: list(g.items).map((i) => ({ ...i, reasons: list(i.reasons) })) })),
    segments: list(s.segments),
    playbooks: list(s.playbooks).map((p) => ({ ...p, roles: list(p.roles), steps: list(p.steps), on: p.on ?? {}, applies_to: p.applies_to ?? {} })),
    templates: list(s.templates),
    sequences: list(s.sequences).map((q) => ({ ...q, history: list(q.history), round: q.round ?? 0 })),
    drafts: list(s.drafts),
    mailboxes: list(s.mailboxes),
    credits: s.credits ?? { budget: 0, spent: 0, left: 0 },
    connectors: s.connectors ?? {
      crm: { configured: false, webhooks: false },
      enrichers: [],
      mail: { configured: false, can_connect: false },
      warmup: { configured: false },
      linkedin: "manual",
    },
    today: {
      ...today,
      batch: list(today.batch),
      ready: list(today.ready),
      quiet: list(today.quiet),
      offers: list(today.offers).map((o) => ({ ...o, reasons: list(o.reasons) })),
    },
  };
}

const NO_ACTIVITY: ProgressActivity = {
  our_touches: 0,
  reactions: 0,
  connect_sent: 0,
  connected: 0,
  guest_invites: 0,
  guests: 0,
  offers: 0,
  replies: 0,
  meetings: 0,
  pushed: 0,
};

export function normalizeProgress(p: Progress): Progress {
  return {
    ...p,
    weeks: list(p.weeks).map((w) => ({
      ...w,
      people: { ...(w.people ?? {}) } as Progress["weeks"][number]["people"],
      companies: w.companies ?? {},
      activity: { ...NO_ACTIVITY, ...(w.activity ?? {}) },
      advanced: w.advanced ?? 0,
    })),
    now: { ...p.now, by_stage: { ...(p.now?.by_stage ?? {}) } as Progress["now"]["by_stage"] },
    pace: list(p.pace),
    movers: list(p.movers),
  };
}
