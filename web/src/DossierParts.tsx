// What both dossiers show in v2: the two scores with their lines and the
// weeks that moved them, and the content pieces made for the target with
// the response to each.

import { useState } from "react";

import { Chip, Empty, ExternalLink, RelDate } from "./components";
import { useSales } from "./context";
import { ContentForm } from "./forms";
import { HelpTip } from "./HelpTip";
import { CONTENT_KIND_OPTIONS, channelLabel } from "./kinds";
import { ScoreChanges, ScoreLines, useHistory } from "./ScoreLines";
import type { ContentPiece, Touch } from "./types";

export function ScoresSection({ target, warmth, interest }: { target: { company_id?: string; person_id?: string }; warmth: number; interest: number }) {
  const hist = useHistory(target);
  return (
    <section className="sales-section" aria-label="Scores" data-fb="dossier.scores">
      <div className="sales-section-head">
        <h2 className="sales-h2">
          Scores
          <HelpTip id="dossier.scores" />
        </h2>
        <span className="sales-muted">
          Our relationship <strong className="sales-score-now">{Math.round(warmth)}</strong> · their public interest{" "}
          <strong className="sales-score-now">{Math.round(interest)}</strong> <span className="sales-muted">of 100</span>
        </span>
      </div>
      <div className="sales-scores-grid2">
        <ScoreLines points={hist} />
        <div>
          <h3 className="sales-h3">
            What moved them
            <HelpTip id="dossier.what_moved" />
          </h3>
          <ScoreChanges points={hist} />
          {hist && hist.every((p) => p.touches.length + p.signals.length === 0) && <Empty>Nothing in the last 26 weeks.</Empty>}
        </div>
      </div>
    </section>
  );
}

/** response: what the people a piece was made for did with it, in words. Pure. */
export function response(piece: ContentPiece, personIds: readonly string[], touches: readonly Touch[]): { shared: boolean; engaged: boolean } {
  const ids = new Set(personIds);
  const mine = touches.filter((t) => t.content_id === piece.id && (!ids.size || (t.person_id && ids.has(t.person_id))));
  return {
    shared: mine.some((t) => t.kind === "content_shared"),
    engaged: mine.some((t) => t.kind === "content_engaged"),
  };
}

export function ContentSection({
  personId,
  companyId,
  peopleIds = [],
  suggest,
}: {
  personId?: string;
  companyId?: string;
  /** peopleIds: a company's current people, whose pieces count for it too. */
  peopleIds?: string[];
  suggest?: string;
}) {
  const { state, canWrite } = useSales();
  const [adding, setAdding] = useState(false);
  const ids = new Set([personId, ...peopleIds].filter(Boolean) as string[]);
  const pieces = state.content
    .filter((c) => (companyId && c.company_ids?.includes(companyId)) || (c.person_ids ?? []).some((id) => ids.has(id)))
    .sort((a, b) => (b.published_at ?? "9999").localeCompare(a.published_at ?? "9999"));
  const kind = (k: string) => CONTENT_KIND_OPTIONS.find((o) => o.value === k)?.label ?? k;
  return (
    <section className="sales-section" aria-label="Made for them" data-fb="dossier.content">
      <div className="sales-section-head">
        <h2 className="sales-h2">
          Made for them <span className="sales-count">{pieces.length}</span>
          <HelpTip id="dossier.content" />
        </h2>
        {canWrite && (
          <button type="button" className="btn" onClick={() => setAdding(true)}>
            Add a piece
          </button>
        )}
      </div>
      {suggest && <p className="sales-panel-suggest">{suggest}</p>}
      {pieces.length === 0 ? (
        <Empty>No piece has been made for them yet.</Empty>
      ) : (
        <ul className="sales-pieces">
          {pieces.map((c) => {
            const r = response(c, personId ? [personId] : [...ids], state.touches);
            return (
              <li key={c.id}>
                <span className="sales-strong">{c.url ? <ExternalLink href={c.url}>{c.title}</ExternalLink> : c.title}</span>
                <span className="sales-muted">
                  {kind(c.kind)}
                  {c.channel && ` · ${channelLabel(c.channel)}`} ·{" "}
                  {c.published_at ? <RelDate at={c.published_at} /> : "not published yet"}
                </span>
                <span className="sales-pieces-resp">
                  {r.engaged ? <Chip>They engaged</Chip> : r.shared ? <Chip>Shared, no response yet</Chip> : c.published_at ? <Chip>Not shared with them yet</Chip> : null}
                </span>
              </li>
            );
          })}
        </ul>
      )}
      {adding && <ContentForm personIds={personId ? [personId] : []} companyIds={companyId ? [companyId] : []} onClose={() => setAdding(false)} />}
    </section>
  );
}
