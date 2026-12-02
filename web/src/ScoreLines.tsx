// The two score lines of a company or a person: warmth (our relationship)
// and interest (their public interest) at the end of each of the last 26
// weeks, on one 0–100 scale, with a crosshair that snaps to the week and
// lists what changed them. The numbers are the server's (GET /history).

import { useEffect, useMemo, useRef, useState } from "react";

import { salesApi } from "./api";
import { Empty, RelDate } from "./components";
import { useSales } from "./context";
import { absoluteDate } from "./format";
import { categoryLabel, kindLabel } from "./kinds";
import type { ScorePoint } from "./types";

/** useHistory: the score history of one target; null while loading. */
export function useHistory(target: { company_id?: string; person_id?: string }): ScorePoint[] | null {
  const { state } = useSales();
  const key = target.company_id ? `c:${target.company_id}` : `p:${target.person_id ?? ""}`;
  const [hist, setHist] = useState<{ key: string; points: ScorePoint[] } | null>(null);
  // Refetch when the state changes (a touch logged moves this week's point).
  const stamp = state.touches.length + state.signals.length * 7919;
  useEffect(() => {
    let alive = true;
    salesApi
      .history(target)
      .then((points) => alive && setHist({ key, points }))
      .catch(() => alive && setHist({ key, points: [] }));
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, stamp]);
  return hist && hist.key === key ? hist.points : null;
}

export interface LineGeom {
  x: (i: number) => number;
  y: (v: number) => number;
  path: (vals: readonly number[]) => string;
  nearest: (px: number) => number;
}

/** lineGeom: the plot's scales — weeks evenly across, 0–100 bottom to top. Pure. */
export function lineGeom(n: number, left: number, width: number, top: number, height: number): LineGeom {
  const step = n > 1 ? width / (n - 1) : 0;
  const x = (i: number) => left + i * step;
  const y = (v: number) => top + height - (Math.max(0, Math.min(100, v)) / 100) * height;
  return {
    x,
    y,
    path: (vals) => vals.map((v, i) => `${i === 0 ? "M" : "L"}${round(x(i))},${round(y(v))}`).join(""),
    nearest: (px) => (n <= 1 ? 0 : Math.max(0, Math.min(n - 1, Math.round((px - left) / step)))),
  };
}

function round(v: number) {
  return Math.round(v * 10) / 10;
}

const W = 520;
const H = 150;
const PAD = { l: 30, r: 74, t: 10, b: 22 };

export function ScoreLines({ points, compact = false }: { points: ScorePoint[] | null; compact?: boolean }) {
  const [hover, setHover] = useState<number | null>(null);
  const svg = useRef<SVGSVGElement>(null);
  const w = compact ? 320 : W;
  const h = compact ? 120 : H;
  const g = useMemo(() => lineGeom(points?.length ?? 0, PAD.l, w - PAD.l - PAD.r, PAD.t, h - PAD.t - PAD.b), [points, w, h]);
  if (points === null) {
    return <p className="sales-muted sales-scores-loading">Loading the score lines…</p>;
  }
  if (points.length === 0) {
    return <Empty>No history yet.</Empty>;
  }
  const last = points[points.length - 1];
  const hp = hover !== null ? points[hover] : undefined;
  const move = (clientX: number) => {
    const r = svg.current?.getBoundingClientRect();
    if (!r || r.width === 0) {
      return;
    }
    setHover(g.nearest(((clientX - r.left) / r.width) * w));
  };
  const warmthLabelY = g.y(last.warmth);
  let interestLabelY = g.y(last.interest);
  if (Math.abs(interestLabelY - warmthLabelY) < 12) {
    interestLabelY = warmthLabelY + (last.interest < last.warmth ? 12 : -12);
  }
  return (
    <figure className="sales-scores" data-fb="score-lines">
      <div className="sales-scores-legend" aria-hidden="true">
        <span><i className="sales-key sales-key-warmth" />Our relationship (warmth)</span>
        <span><i className="sales-key sales-key-interest" />Their public interest</span>
      </div>
      <div className="sales-scores-plot">
        <svg
          ref={svg}
          viewBox={`0 0 ${w} ${h}`}
          width="100%"
          role="img"
          aria-label={`Warmth now ${last.warmth}, interest now ${last.interest}; ${points.length} weeks`}
          tabIndex={0}
          onPointerMove={(e) => move(e.clientX)}
          onPointerLeave={() => setHover(null)}
          onFocus={() => setHover(points.length - 1)}
          onBlur={() => setHover(null)}
          onKeyDown={(e) => {
            if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
              e.preventDefault();
              setHover((i) => Math.max(0, Math.min(points.length - 1, (i ?? points.length - 1) + (e.key === "ArrowRight" ? 1 : -1))));
            }
          }}
        >
          {[0, 50, 100].map((t) => (
            <g key={t}>
              <line className="sales-scores-grid" x1={PAD.l} x2={w - PAD.r} y1={g.y(t)} y2={g.y(t)} />
              <text className="sales-scores-tick" x={PAD.l - 6} y={g.y(t)} dy="0.32em" textAnchor="end">
                {t}
              </text>
            </g>
          ))}
          <text className="sales-scores-tick" x={PAD.l} y={h - 4}>
            {absoluteDate(points[0].week_start)}
          </text>
          <text className="sales-scores-tick" x={w - PAD.r} y={h - 4} textAnchor="end">
            this week
          </text>
          <path className="sales-scores-line sales-scores-warmth" d={g.path(points.map((p) => p.warmth))} />
          <path className="sales-scores-line sales-scores-interest" d={g.path(points.map((p) => p.interest))} />
          <circle className="sales-scores-end sales-scores-warmth-dot" cx={g.x(points.length - 1)} cy={g.y(last.warmth)} r={4} />
          <circle className="sales-scores-end sales-scores-interest-dot" cx={g.x(points.length - 1)} cy={g.y(last.interest)} r={4} />
          <text className="sales-scores-label" x={w - PAD.r + 8} y={warmthLabelY} dy="0.32em">
            warmth {Math.round(last.warmth)}
          </text>
          <text className="sales-scores-label" x={w - PAD.r + 8} y={interestLabelY} dy="0.32em">
            interest {Math.round(last.interest)}
          </text>
          {hover !== null && (
            <line className="sales-scores-cross" x1={g.x(hover)} x2={g.x(hover)} y1={PAD.t} y2={h - PAD.b} />
          )}
        </svg>
        {hp && (
          <div className="sales-tooltip sales-scores-tip" role="status" style={{ left: `${(g.x(hover ?? 0) / w) * 100}%` }}>
            <div className="sales-muted">
              Week of {absoluteDate(hp.week_start)}
            </div>
            <div>
              <strong>{Math.round(hp.warmth)}</strong> <span className="sales-muted">warmth</span> · <strong>{Math.round(hp.interest)}</strong>{" "}
              <span className="sales-muted">interest</span>
            </div>
            {(hp.touches.length > 0 || hp.signals.length > 0) && (
              <div className="sales-muted">
                {hp.touches.length} {hp.touches.length === 1 ? "touch" : "touches"}, {hp.signals.length} {hp.signals.length === 1 ? "signal" : "signals"}
              </div>
            )}
          </div>
        )}
      </div>
    </figure>
  );
}

/** ScoreChanges: the weeks that moved the lines, newest first, with their touches and signals. */
export function ScoreChanges({ points, limit = 6 }: { points: ScorePoint[] | null; limit?: number }) {
  const { state, people } = useSales();
  if (!points) {
    return null;
  }
  const touches = new Map(state.touches.map((t) => [t.id, t]));
  const signals = new Map(state.signals.map((s) => [s.id, s]));
  const weeks = points
    .map((p, i) => ({ p, prev: i > 0 ? points[i - 1] : undefined }))
    .filter(({ p }) => p.touches.length + p.signals.length > 0)
    .reverse()
    .slice(0, limit);
  if (weeks.length === 0) {
    return null;
  }
  const delta = (a: number, b: number | undefined) => {
    const d = Math.round(a - (b ?? 0));
    return d === 0 ? "±0" : d > 0 ? `+${d}` : `${d}`;
  };
  return (
    <ol className="sales-score-changes" data-fb="score-changes">
      {weeks.map(({ p, prev }) => (
        <li key={p.week_start}>
          <div className="sales-score-week">
            <span className="sales-strong">Week of {absoluteDate(p.week_start)}</span>
            <span className="sales-muted">
              warmth {delta(p.warmth, prev?.warmth)} · interest {delta(p.interest, prev?.interest)}
            </span>
          </div>
          <ul>
            {p.touches.map((id) => {
              const t = touches.get(id);
              return t ? (
                <li key={id}>
                  <RelDate at={t.at} /> · {kindLabel(t.kind)}
                  {t.person_id && people.get(t.person_id) ? <span className="sales-muted"> · {people.get(t.person_id)?.name}</span> : null}
                </li>
              ) : null;
            })}
            {p.signals.map((id) => {
              const s = signals.get(id);
              return s ? (
                <li key={id}>
                  <RelDate at={s.at} /> · {categoryLabel(s.category)}: {s.title}
                </li>
              ) : null;
            })}
          </ul>
        </li>
      ))}
    </ol>
  );
}
