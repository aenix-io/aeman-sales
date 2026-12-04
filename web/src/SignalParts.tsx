// The parts every signal row shares: its urgency mark (a flame for act now,
// an ember for worth a touch, a dot for background), the person it names,
// and a tender's particulars with the action that makes its buyer a company.

import { useMemo, useState } from "react";

import { salesApi } from "./api";
import { AsyncButton, Dialog, Empty } from "./components";
import { Link, useSales } from "./context";
import { eventDates } from "./events";
import { absoluteDate, dayDiff } from "./format";
import { presenceLabel, urgencyLabel, urgencyOf } from "./kinds";
import { eventHref, personHref } from "./routes";
import { deadlineTone } from "./tables";
import type { Person, Signal } from "./types";

function Flame() {
  return (
    <svg viewBox="0 0 16 16" width="18" height="18" aria-hidden="true" focusable="false">
      <path
        d="M8.2 1c.4 2.1 2.4 3.3 3.5 5.2 1.4 2.5.6 5.9-2.2 7.3-.2-1.4-1-2.4-2-3.1-.4 1.3-1.2 2.1-2.4 2.6C3.4 11.9 2.9 9.6 3.9 7.8c.4.9 1 1.5 1.8 1.7C5.2 6.5 6.4 3.3 8.2 1z"
        fill="currentColor"
      />
    </svg>
  );
}

function Ember() {
  return (
    <svg viewBox="0 0 16 16" width="15" height="15" aria-hidden="true" focusable="false">
      <path d="M8 3.2c1.6 1.7 3.6 3.3 3.6 5.8A3.6 3.6 0 0 1 8 12.6 3.6 3.6 0 0 1 4.4 9c0-2.5 2-4.1 3.6-5.8z" fill="currentColor" />
      <circle cx="8" cy="9.4" r="1.4" fill="var(--sales-urg-core, #fff3)" />
    </svg>
  );
}

/** UrgencyMark: a signal's urgency, in words for the screen reader and the tooltip. */
export function UrgencyMark({ signal }: { signal: Pick<Signal, "urgency" | "relevance"> }) {
  const u = urgencyOf(signal);
  const label = urgencyLabel(u);
  return (
    <span className={`sales-urg sales-urg-${u}`} role="img" aria-label={label} title={label}>
      {u === 3 ? <Flame /> : u === 2 ? <Ember /> : <span className="sales-urg-dot" />}
      {u >= 2 && <span className="sales-urg-word" aria-hidden="true">{label}</span>}
    </span>
  );
}

/** PersonChoice: a person to pick, by name, title and company. */
function PersonChoice({ p, onPick }: { p: Person; onPick: (p: Person) => Promise<unknown> }) {
  const { companies } = useSales();
  const co = p.company_id ? companies.get(p.company_id)?.name : p.employer;
  return (
    <li>
      <AsyncButton className="sales-linklike sales-pick" onClick={() => onPick(p)}>
        <span className="sales-strong">{p.name}</span>
        {(p.title || co) && <span className="sales-muted"> · {[p.title, co].filter(Boolean).join(", ")}</span>}
      </AsyncButton>
    </li>
  );
}

/** LinkPersonDialog: ties a signal to a tracked person — the company's people first, a search across everyone below. */
function LinkPersonDialog({ signal, onClose }: { signal: Signal; onClose: () => void }) {
  const { state, run, toast } = useSales();
  const [q, setQ] = useState(signal.person_name ?? "");
  const own = useMemo(
    () => state.people.filter((p) => signal.company_id && p.company_id === signal.company_id).sort((a, b) => a.name.localeCompare(b.name)),
    [state.people, signal.company_id],
  );
  const needle = q.trim().toLowerCase();
  const found = needle
    ? state.people.filter((p) => !own.includes(p) && p.name.toLowerCase().includes(needle)).slice(0, 20)
    : [];
  const pick = async (p: Person) => {
    const r = await run(() => salesApi.linkSignalPerson(signal.id, p.id));
    if (r.ok) {
      toast({ text: `Linked to ${p.name}` });
      onClose();
    }
  };
  return (
    <Dialog title={`Who is ${signal.person_name ?? "this"}?`} onClose={onClose}>
      {own.length > 0 && (
        <section aria-label="People of the company">
          <h3 className="sales-h3">People of the company</h3>
          <ul className="sales-pick-list">
            {own.map((p) => (
              <PersonChoice key={p.id} p={p} onPick={pick} />
            ))}
          </ul>
        </section>
      )}
      <label className="sales-field sales-field-wide">
        <span className="sales-field-label">Search everyone</span>
        <input data-autofocus value={q} onChange={(e) => setQ(e.target.value)} />
      </label>
      {needle && (found.length === 0 ? <Empty>Nobody else by that name.</Empty> : (
        <ul className="sales-pick-list">
          {found.map((p) => (
            <PersonChoice key={p.id} p={p} onPick={pick} />
          ))}
        </ul>
      ))}
    </Dialog>
  );
}

/** SignalPerson: the person a signal is tied to — a chip to their dossier, or the bare name with a way to link it. */
export function SignalPerson({ signal }: { signal: Signal }) {
  const { people, canWrite } = useSales();
  const [linking, setLinking] = useState(false);
  const p = signal.person_id ? people.get(signal.person_id) : undefined;
  if (p) {
    return (
      <Link href={personHref(p.id)} className="sales-person-chip">
        <span className="sales-strong">{p.name}</span>
        {p.title && <span className="sales-muted"> · {p.title}</span>}
      </Link>
    );
  }
  if (!signal.person_name) {
    return null;
  }
  return (
    <span className="sales-person-chip sales-person-chip-loose">
      <span className="sales-muted" title="Not in the list">
        {signal.person_name}
      </span>
      {canWrite && (
        <button type="button" className="sales-linklike sales-chip-action" onClick={() => setLinking(true)}>
          Link
        </button>
      )}
      {linking && <LinkPersonDialog signal={signal} onClose={() => setLinking(false)} />}
    </span>
  );
}

/** daysLeft: a tender's days until its deadline — the server's, else counted from today. Pure. */
export function daysLeft(s: Pick<Signal, "days_left" | "deadline">, today: string): number | undefined {
  if (s.days_left !== undefined) {
    return s.days_left;
  }
  return s.deadline ? dayDiff(today, s.deadline) : undefined;
}

/** deadlineText: "closes today", "closes in 9 days", "closed". Pure. */
export function deadlineText(left: number): string {
  if (left < 0) {
    return "closed";
  }
  if (left === 0) {
    return "closes today";
  }
  return left === 1 ? "closes tomorrow" : `closes in ${left} days`;
}

/** TenderFacts: a tender's buyer, platform, deadline with the days left, value and lots. */
export function TenderFacts({ signal }: { signal: Signal }) {
  const { today } = useSales();
  if (signal.category !== "tender") {
    return null;
  }
  const left = daysLeft(signal, today);
  return (
    <span className="sales-tender">
      {signal.buyer && <span>{signal.buyer}</span>}
      {signal.platform && (
        <span className="sales-muted">
          {signal.platform}
          {signal.notice_id ? ` ${signal.notice_id}` : ""}
        </span>
      )}
      {signal.deadline && left !== undefined && (
        <span className={`sales-deadline sales-deadline-${deadlineTone(left)}`} title={absoluteDate(signal.deadline)}>
          Deadline {signal.deadline} · {deadlineText(left)}
        </span>
      )}
      {signal.value && <span>{signal.value}</span>}
      {signal.lots && <span className="sales-muted">{signal.lots}</span>}
    </span>
  );
}

/** AddBuyer: makes the buyer of a tender without a tracked company a company, and links the tender. */
export function AddBuyer({ signal }: { signal: Signal }) {
  const { canWrite, run, toast } = useSales();
  if (!canWrite || signal.category !== "tender" || signal.company_id || !signal.buyer) {
    return null;
  }
  return (
    <AsyncButton
      className="btn sales-btn-sm"
      onClick={async () => {
        const r = await run(() => salesApi.addTenderBuyer(signal.id));
        if (r.ok) {
          toast({ text: r.value.created ? `${r.value.company.name} added` : `Linked to ${r.value.company.name}` });
        }
      }}
    >
      Add as company
    </AsyncButton>
  );
}

/** EventPresence: "speaking at <event> · <dates, place>" — the event linked to its entry on the Events tab. */
export function EventPresence({ signal }: { signal: Signal }) {
  const { state } = useSales();
  if (!signal.event_id) {
    return null;
  }
  const e = state.events.find((x) => x.id === signal.event_id);
  if (!e) {
    return <span className="sales-presence">{signal.title}</span>;
  }
  const where = [eventDates(e), e.location].filter(Boolean).join(", ");
  return (
    <span className="sales-presence">
      {presenceLabel(signal.presence ?? "attending").toLowerCase()} at{" "}
      <Link href={eventHref(e.id)} className="sales-strong">
        {e.name}
      </Link>
      <span className="sales-muted"> · {where}</span>
    </span>
  );
}
