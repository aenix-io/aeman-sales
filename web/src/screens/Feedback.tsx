// Feedback: the sales team's comments on the interface, by screen and
// status — each with its replies, the actions to answer and close it, and a
// way to see the element it was left on.

import { useState } from "react";

import { salesApi } from "../api";
import { AsyncButton, Chip, Empty, RelDate, Segmented } from "../components";
import { useSales } from "../context";
import { screenName, withFb } from "../feedback";
import { HelpTip } from "../HelpTip";
import type { Feedback, FeedbackStatus } from "../types";

type Filter = FeedbackStatus | "all";

const STATUS_LABEL: Record<FeedbackStatus, string> = { open: "Open", done: "Done", wontfix: "Won't fix" };

function Comment({ f }: { f: Feedback }) {
  const { canWrite, run, navigate, toast } = useSales();
  const [replying, setReplying] = useState(false);
  const [text, setText] = useState("");
  const reply = async () => {
    const r = await run(() => salesApi.replyFeedback(f.id, text.trim()));
    if (r.ok) {
      setText("");
      setReplying(false);
      toast({ text: "Reply sent" });
    }
  };
  const status = (s: FeedbackStatus) => run(() => salesApi.setFeedbackStatus(f.id, s));
  return (
    <li className="sales-fb-item" data-fb="feedback.comment">
      <div className="sales-fb-item-head">
        <span className="sales-strong">{f.label || f.element}</span>
        <span className="sales-muted sales-fb-id">{f.element}</span>
        <span className={`sales-fb-status-${f.status}`}>
          <Chip>{STATUS_LABEL[f.status] ?? f.status}</Chip>
        </span>
        <span className="sales-muted">
          {f.author} · <RelDate at={f.at} />
        </span>
      </div>
      {f.quote && <blockquote className="sales-fb-quote">{f.quote}</blockquote>}
      <p className="sales-fb-text">{f.text}</p>
      {f.replies.length > 0 && (
        <ul className="sales-fb-replies" aria-label="Replies">
          {f.replies.map((r, i) => (
            <li key={i}>
              <span className="sales-strong">{r.by}</span> <span className="sales-muted">· <RelDate at={r.at} /></span> — {r.text}
            </li>
          ))}
        </ul>
      )}
      <div className="sales-fb-actions">
        <button type="button" className="btn sales-btn-sm" data-fb="feedback.show" onClick={() => navigate(withFb(f.route || "/", f.element, f.id))}>
          Show on screen
        </button>
        {canWrite && (
          <>
            {!replying && (
              <button type="button" className="btn sales-btn-sm" data-fb="feedback.reply" onClick={() => setReplying(true)}>
                Reply
              </button>
            )}
            {f.status === "open" ? (
              <>
                <AsyncButton className="btn sales-btn-sm" onClick={() => status("done")}>
                  Done
                </AsyncButton>
                <AsyncButton className="btn sales-btn-sm" onClick={() => status("wontfix")}>
                  Won't fix
                </AsyncButton>
              </>
            ) : (
              <AsyncButton className="btn sales-btn-sm" onClick={() => status("open")}>
                Reopen
              </AsyncButton>
            )}
          </>
        )}
      </div>
      {replying && (
        <div className="sales-fb-reply">
          <textarea rows={3} aria-label="Reply" value={text} onChange={(e) => setText(e.target.value)} autoFocus />
          <div className="sales-fb-actions">
            <AsyncButton className="btn btn-primary sales-btn-sm" disabled={!text.trim()} onClick={reply}>
              Send reply
            </AsyncButton>
            <button type="button" className="btn sales-btn-sm" onClick={() => setReplying(false)}>
              Cancel
            </button>
          </div>
        </div>
      )}
    </li>
  );
}

export function FeedbackScreen() {
  const { state, route, setQuery } = useSales();
  const filter = (["open", "done", "wontfix", "all"].includes(route.query.status) ? route.query.status : "open") as Filter;
  const rows = [...state.feedback]
    .filter((f) => filter === "all" || f.status === filter)
    .sort((a, b) => b.at.localeCompare(a.at));
  const groups = new Map<string, Feedback[]>();
  for (const f of rows) {
    const k = screenName(f.route || "/");
    groups.set(k, [...(groups.get(k) ?? []), f]);
  }
  const count = (s: FeedbackStatus) => state.feedback.filter((f) => f.status === s).length;
  return (
    <div className="sales-page" data-fb="feedback">
      <div className="sales-filters" data-fb="feedback.filters">
        <HelpTip id="nav.feedback" className="help-screen" />
        <Segmented<Filter>
          label="Status"
          value={filter}
          onChange={(v) => setQuery({ status: v === "open" ? "" : v })}
          options={[
            { value: "open", label: `Open ${count("open")}` },
            { value: "done", label: `Done ${count("done")}` },
            { value: "wontfix", label: `Won't fix ${count("wontfix")}` },
            { value: "all", label: "All" },
          ]}
        />
        <HelpTip id="feedback.status" />
        <span className="sales-filters-end sales-muted">
          Turn on Feedback in the header (Shift+F) and click any part of the screen to comment on it.
          <HelpTip id="feedback.show" />
        </span>
      </div>
      {rows.length === 0 ? (
        <Empty>{filter === "open" ? "No open comments." : "No comments here."}</Empty>
      ) : (
        [...groups.entries()].map(([screen, list]) => (
          <section key={screen} className="sales-fb-screen" aria-label={screen} data-fb="feedback.screen">
            <h2 className="sales-h2">
              {screen} <span className="sales-count">{list.length}</span>
            </h2>
            <ul className="sales-fb-list">
              {list.map((f) => (
                <Comment key={f.id} f={f} />
              ))}
            </ul>
          </section>
        ))
      )}
    </div>
  );
}
