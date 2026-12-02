// An approval row of Actions: a sequence's email as it will go — to whom,
// the subject, the body with the paragraph written for this person — with
// its last edits, "Approve and send" and "Skip". Nothing is sent without
// this button, except an approved template's unedited fill on an auto step.

import { useState } from "react";

import { salesApi } from "./api";
import { AsyncButton } from "./components";
import { useSales } from "./context";
import type { ActionItem } from "./types";

/** bodyParts: the body around its {{personal}} line, to draw the paragraph in place. */
export function bodyParts(body: string): { before: string; after: string; hasSlot: boolean } {
  const lines = body.split("\n");
  const i = lines.findIndex((l) => /\{\{\s*personal\s*\}\}/.test(l));
  if (i < 0) {
    return { before: body, after: "", hasSlot: false };
  }
  return { before: lines.slice(0, i).join("\n"), after: lines.slice(i + 1).join("\n"), hasSlot: true };
}

export function DraftRow({ item, name, where, onDone }: { item: ActionItem; name: string; where: string; onDone: (what: string) => void }) {
  const { state, canWrite, run, toast, openPanel } = useSales();
  const draft = state.drafts.find((d) => d.id === item.draft_id);
  const [editing, setEditing] = useState(false);
  const [subject, setSubject] = useState(draft?.subject ?? "");
  const [body, setBody] = useState(draft?.body ?? "");
  const [personal, setPersonal] = useState(draft?.personal ?? "");
  if (!draft) {
    return null;
  }
  const seq = state.sequences.find((q) => q.company_id === draft.company_id);
  const parts = bodyParts(editing ? body : draft.body);
  const edits = editing ? { subject, body, personal } : { personal };
  const approve = async () => {
    const r = await run(() => salesApi.approveDraft(draft.id, edits));
    if (r.ok) {
      toast({ text: r.value.sent ? `Sent to ${draft.to}` : `Approved; it goes when it can: ${r.value.waiting ?? "the mailbox is busy"}` });
      onDone(r.value.sent ? "Sent" : "Approved");
    }
  };
  return (
    <li className="sales-act-row sales-draft" data-fb="actions.row.approve" aria-label={`Email to ${name}: ${draft.subject}`}>
      <div className="sales-act-who">
        <button type="button" className="sales-linklike sales-strong" onClick={() => openPanel("person", draft.person_id)}>
          {name}
        </button>
        <span className="sales-muted">{where}</span>
        {seq && <span className="sales-muted sales-draft-seq">{seq.playbook_name} · {draft.step}</span>}
      </div>
      <div className="sales-draft-mail">
        <div className="sales-draft-head">
          <span className="sales-muted">To</span> {draft.to}
        </div>
        {editing ? (
          <input className="sales-draft-subject" aria-label="Subject" value={subject} onChange={(e) => setSubject(e.target.value)} />
        ) : (
          <div className="sales-draft-subject sales-strong">{draft.subject}</div>
        )}
        {editing ? (
          <textarea className="sales-draft-body" aria-label="Body" rows={8} value={body} onChange={(e) => setBody(e.target.value)} />
        ) : (
          <div className="sales-draft-body">
            {parts.before && <p>{parts.before}</p>}
            {parts.hasSlot && (
              <textarea
                className="sales-draft-personal"
                aria-label="The paragraph for this person"
                placeholder="A paragraph for this person (Claude may propose one); left empty, the line is dropped"
                rows={3}
                value={personal}
                readOnly={!canWrite}
                onChange={(e) => setPersonal(e.target.value)}
              />
            )}
            {parts.after && <p>{parts.after}</p>}
          </div>
        )}
        {draft.missing && draft.missing.length > 0 && <p className="sales-draft-missing">Fill in before sending: {draft.missing.join(", ")}</p>}
        {draft.error && <p className="sales-draft-missing">{draft.error}</p>}
      </div>
      {canWrite && (
        <div className="sales-act-buttons">
          <AsyncButton className="btn btn-primary sales-btn-sm" onClick={approve} fb="actions.approve.send">
            Approve and send
          </AsyncButton>
          <button type="button" className="btn sales-btn-sm" aria-pressed={editing} onClick={() => setEditing(!editing)}>
            {editing ? "Keep the template's text" : "Edit the text"}
          </button>
          <AsyncButton
            className="btn sales-btn-sm"
            onClick={async () => {
              const r = await run(() => salesApi.skipDraft(draft.id));
              if (r.ok) {
                onDone("Skipped");
              }
            }}
          >
            Skip
          </AsyncButton>
        </div>
      )}
    </li>
  );
}
