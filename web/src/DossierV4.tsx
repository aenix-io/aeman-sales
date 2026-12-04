// What the dossiers show since signals v4: the events a company or a person
// of ours will be at, the integrators a company bought through, and an
// integrator's customers as their records name it.

import { useMemo, useState } from "react";

import { salesApi } from "./api";
import { AsyncButton, ConfirmButton, Dialog, Empty, ExternalLink, Field } from "./components";
import { Link, useSales } from "./context";
import { eventDates, eventEnd, eventsOf } from "./events";
import { HelpTip } from "./HelpTip";
import { eventKindLabel, presenceLabel } from "./kinds";
import { companyHref, eventHref } from "./routes";
import type { Company, IntegratorLink } from "./types";

/** EventsSection: the upcoming events the target will be at, the past ones counted. */
export function EventsSection({ companyId, personIds }: { companyId?: string; personIds: readonly string[] }) {
  const { state, today } = useSales();
  const all = eventsOf(state.events, state.signals, { companyId, personIds });
  const upcoming = all.filter((x) => eventEnd(x.event) >= today);
  const past = all.length - upcoming.length;
  if (all.length === 0) {
    return null;
  }
  return (
    <section className="sales-section" aria-label="Upcoming events" data-fb="dossier.events">
      <div className="sales-section-head">
        <h2 className="sales-h2">
          Upcoming events <span className="sales-count">{upcoming.length}</span>
          <HelpTip id="dossier.events" />
        </h2>
        {past > 0 && <span className="sales-muted">{past} past</span>}
      </div>
      {upcoming.length === 0 ? (
        <Empty>None ahead.</Empty>
      ) : (
        <ul className="sales-event-list">
          {upcoming.map(({ event: e, presence }) => (
            <li key={e.id} className="sales-event-line">
              <span className="sales-event-date">{eventDates(e)}</span>
              <Link href={eventHref(e.id)} className="sales-strong">
                {e.name}
              </Link>
              <span className="sales-muted">{[eventKindLabel(e.kind), e.location].filter(Boolean).join(" · ")}</span>
              {presence && <span className="sales-chip">{presenceLabel(presence)}</span>}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/** integratorKey: a stable key of a link in its list. Pure. */
export function integratorKey(l: IntegratorLink, i: number): string {
  return `${l.company_id ?? l.name}:${l.what ?? ""}:${i}`;
}

function AddIntegrator({ company, onClose }: { company: Company; onClose: () => void }) {
  const { state, run } = useSales();
  const integrators = useMemo(
    () => state.companies.filter((c) => c.segment === "integrator" && c.id !== company.id).sort((a, b) => a.name.localeCompare(b.name)),
    [state.companies, company.id],
  );
  const [v, setV] = useState({ company_id: "", name: "", what: "", url: "", at: "" });
  const set = (p: Partial<typeof v>) => setV((o) => ({ ...o, ...p }));
  const ok = !!v.company_id || !!v.name.trim();
  const save = async () => {
    const link: IntegratorLink = {
      company_id: v.company_id || undefined,
      name: v.company_id ? (integrators.find((c) => c.id === v.company_id)?.name ?? "") : v.name.trim(),
      what: v.what.trim() || undefined,
      url: v.url.trim() || undefined,
      at: v.at.trim() || undefined,
    };
    const r = await run(() => salesApi.updateCompany(company.id, { integrators: [...(company.integrators ?? []), link] }));
    if (r.ok) {
      onClose();
    }
  };
  return (
    <Dialog
      title={`${company.name} bought through…`}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>
            Cancel
          </button>
          <AsyncButton className="btn btn-primary" disabled={!ok} onClick={save}>
            Add
          </AsyncButton>
        </>
      }
    >
      <Field label="Tracked integrator">
        <select data-autofocus value={v.company_id} onChange={(e) => set({ company_id: e.target.value })}>
          <option value="">Not tracked: name it below</option>
          {integrators.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </select>
      </Field>
      {!v.company_id && (
        <Field label="Name">
          <input value={v.name} onChange={(e) => set({ name: e.target.value })} />
        </Field>
      )}
      <Field label="What was delivered" wide>
        <input value={v.what} placeholder="OpenShift rollout 2024" onChange={(e) => set({ what: e.target.value })} />
      </Field>
      <Field label="Source">
        <input type="url" value={v.url} onChange={(e) => set({ url: e.target.value })} />
      </Field>
      <Field label="When">
        <input value={v.at} placeholder="2024 or 2024-05" onChange={(e) => set({ at: e.target.value })} />
      </Field>
    </Dialog>
  );
}

/** DeliveredThrough: the integrators a company bought through; a writer adds and removes them. */
export function DeliveredThrough({ company }: { company: Company }) {
  const { canWrite, run, companies } = useSales();
  const [adding, setAdding] = useState(false);
  const links = company.integrators ?? [];
  if (links.length === 0 && !canWrite) {
    return null;
  }
  return (
    <section className="sales-section" aria-label="Delivered through" data-fb="dossier.integrators">
      <div className="sales-section-head">
        <h2 className="sales-h2">
          Delivered through <span className="sales-count">{links.length}</span>
          <HelpTip id="company.integrators" />
        </h2>
        {canWrite && (
          <button type="button" className="btn" onClick={() => setAdding(true)}>
            Add integrator
          </button>
        )}
      </div>
      {links.length === 0 ? (
        <Empty>No integrator known.</Empty>
      ) : (
        <ul className="sales-links">
          {links.map((l, i) => (
            <li key={integratorKey(l, i)}>
              {l.company_id && companies.has(l.company_id) ? (
                <Link href={companyHref(l.company_id)} className="sales-strong">
                  {l.name}
                </Link>
              ) : (
                <span className="sales-strong">{l.name}</span>
              )}
              {l.what && <span> — {l.what}</span>}
              {l.at && <span className="sales-muted"> · {l.at}</span>}
              {l.url && (
                <>
                  {" "}
                  <ExternalLink href={l.url}>source</ExternalLink>
                </>
              )}
              {canWrite && (
                <ConfirmButton
                  label="×"
                  title="Remove this integrator"
                  confirmLabel="Remove?"
                  onConfirm={() => run(() => salesApi.updateCompany(company.id, { integrators: links.filter((_, j) => j !== i) }))}
                />
              )}
            </li>
          ))}
        </ul>
      )}
      {adding && <AddIntegrator company={company} onClose={() => setAdding(false)} />}
    </section>
  );
}

/** CustomersSection: an integrator's customers, as their records name it. */
export function CustomersSection({ company }: { company: Company }) {
  const list = company.customers ?? [];
  if (company.segment !== "integrator" && list.length === 0) {
    return null;
  }
  return (
    <section className="sales-section" aria-label="Customers we know of" data-fb="dossier.customers">
      <h2 className="sales-h2">
        Customers we know of <span className="sales-count">{list.length}</span>
        <HelpTip id="company.customers" />
      </h2>
      {list.length === 0 ? (
        <Empty>No company on the list names it yet.</Empty>
      ) : (
        <ul className="sales-links">
          {list.map((c, i) => (
            <li key={`${c.company_id}:${i}`}>
              <Link href={companyHref(c.company_id)} className="sales-strong">
                {c.name}
              </Link>
              {c.what && <span> — {c.what}</span>}
              {c.at && <span className="sales-muted"> · {c.at}</span>}
              {c.url && (
                <>
                  {" "}
                  <ExternalLink href={c.url}>source</ExternalLink>
                </>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
