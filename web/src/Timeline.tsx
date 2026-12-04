// A dossier's timeline: touches and signals merged, newest first.

import type { ReactNode } from "react";

import { salesApi } from "./api";
import { ConfirmButton, Empty, ExternalLink, RelDate, Segmented } from "./components";
import { Link, useSales } from "./context";
import { HelpTip } from "./HelpTip";
import { categoryLabel, isTheirs, kindLabel, urgencyOf } from "./kinds";
import { companyHref, personHref } from "./routes";
import { AddBuyer, EventPresence, SignalPerson, TenderFacts, UrgencyMark } from "./SignalParts";
import { timeline, type TimelineFilter } from "./tables";
import type { Signal, Touch } from "./types";

export function Timeline({
  touches,
  signals,
  showPerson = true,
  showCompany = false,
  action,
}: {
  touches: readonly Touch[];
  signals: readonly Signal[];
  showPerson?: boolean;
  showCompany?: boolean;
  action?: ReactNode;
}) {
  const { route, setQuery, people, companies, canWrite, run } = useSales();
  const filter = (["all", "touches", "signals"].includes(route.query.tl) ? route.query.tl : "all") as TimelineFilter;
  const items = timeline(touches, signals, filter);
  return (
    <section className="sales-section" aria-label="Timeline" data-fb="timeline">
      <div className="sales-section-head">
        <h2 className="sales-h2">
          Timeline
          <HelpTip id="dossier.timeline" />
        </h2>
        <span className="sales-section-tools">
        <Segmented
          label="Show"
          value={filter}
          onChange={(v) => setQuery({ tl: v === "all" ? "" : v })}
          options={[
            { value: "all", label: "All" },
            { value: "touches", label: "Touches" },
            { value: "signals", label: "Signals" },
          ]}
        />
        {action}
        </span>
      </div>
      {items.length === 0 ? (
        <Empty>Nothing on record yet.</Empty>
      ) : (
        <ol className="sales-timeline" data-fb="timeline.items">
          {items.map((it) => {
            if (it.type === "touch") {
              const t = it.item;
              const p = t.person_id ? people.get(t.person_id) : undefined;
              const co = t.company_id ? companies.get(t.company_id) : undefined;
              return (
                <li key={`t-${t.id}`} className={`sales-tl-item sales-tl-touch${isTheirs(t.kind) ? " sales-tl-theirs" : ""}`}>
                  <span className="sales-tl-date">
                    <RelDate at={t.at} />
                  </span>
                  <span className="sales-tl-side">{isTheirs(t.kind) ? "They" : (t.by ?? "We")}</span>
                  <span className="sales-tl-body">
                    <span className="sales-strong">{kindLabel(t.kind)}</span>
                    {showPerson && p && (
                      <>
                        {" · "}
                        <Link href={personHref(p.id)}>{p.name}</Link>
                      </>
                    )}
                    {showCompany && co && (
                      <>
                        {" · "}
                        <Link href={companyHref(co.id)}>{co.name}</Link>
                      </>
                    )}
                    {t.note && <span className="sales-muted"> — {t.note}</span>}
                    {t.url && (
                      <>
                        {" "}
                        <ExternalLink href={t.url}>link</ExternalLink>
                      </>
                    )}
                  </span>
                  {canWrite && (
                    <ConfirmButton
                      label="×"
                      title="Delete this touch"
                      onConfirm={() => run(() => salesApi.deleteTouch(t.id))}
                    />
                  )}
                </li>
              );
            }
            const s = it.item;
            const co = showCompany && s.company_id ? companies.get(s.company_id) : undefined;
            return (
              <li key={`s-${s.id}`} className={`sales-tl-item sales-tl-signal sales-urg-row-${urgencyOf(s)}`}>
                <span className="sales-tl-date">
                  <RelDate at={s.at} />
                </span>
                <span className="sales-tl-side">{categoryLabel(s.category)}</span>
                <span className="sales-tl-body">
                  {s.event_id ? <EventPresence signal={s} /> : s.url ? <ExternalLink href={s.url}>{s.title}</ExternalLink> : <span>{s.title}</span>}
                  {co && (
                    <>
                      {" · "}
                      <Link href={companyHref(co.id)}>{co.name}</Link>
                    </>
                  )}
                  {showPerson && (s.person_id || s.person_name) && <> <SignalPerson signal={s} /></>}
                  <TenderFacts signal={s} />
                  <AddBuyer signal={s} />
                  {s.summary && <span className="sales-tl-summary">{s.summary}</span>}
                </span>
                <UrgencyMark signal={s} />
              </li>
            );
          })}
        </ol>
      )}
    </section>
  );
}
