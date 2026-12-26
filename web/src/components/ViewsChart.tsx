import React, { useCallback, useEffect, useRef, useState } from 'react';
import { BarChart3, Maximize2, RefreshCw, X } from 'lucide-react';
import '../styles/views.css';
import { api, DailyViews } from '../api';

type Notify = (msg: string, kind?: 'ok' | 'error') => void;

const RANGES = [7, 30, 90, 365] as const;

/** Bar chart drawn as plain SVG elements; every label is React text. */
function Bars({ days, height }: { days: DailyViews[]; height: number }) {
  const max = Math.max(1, ...days.map((d) => d.views));
  const width = Math.max(days.length * 8, 240);
  const barW = width / Math.max(days.length, 1);
  return (
    <svg
      className="views-svg"
      viewBox={`0 0 ${width} ${height}`}
      preserveAspectRatio="none"
      role="img"
      aria-label={`Daily views over ${days.length} days`}
      data-testid="views-svg"
    >
      {days.map((d, i) => {
        const h = d.views === 0 ? 1 : Math.max(2, (d.views / max) * (height - 4));
        return (
          <rect
            key={d.day}
            x={i * barW + barW * 0.15}
            y={height - h}
            width={barW * 0.7}
            height={h}
            className={d.views === 0 ? 'views-bar views-bar-empty' : 'views-bar'}
          >
            <title>{`${d.day}: ${d.views} view${d.views === 1 ? '' : 's'}`}</title>
          </rect>
        );
      })}
    </svg>
  );
}

/**
 * Owner-only daily view counts (successful render exchanges; no viewer data exists).
 * The chart can be zoomed to another range and opened fullscreen.
 */
export function ViewsChart({ artefactId, notify }: { artefactId: string; notify: Notify }) {
  const [range, setRange] = useState<number>(30);
  const [days, setDays] = useState<DailyViews[] | null>(null);
  const [total, setTotal] = useState(0);
  const [fullscreen, setFullscreen] = useState(false);
  const [busy, setBusy] = useState(false);
  const notifyRef = useRef(notify);
  notifyRef.current = notify;

  const load = useCallback(async () => {
    setBusy(true);
    try {
      const st = await api.getViews(artefactId, range);
      setDays(st.days);
      setTotal(st.total);
    } catch (e) {
      notifyRef.current((e as Error).message, 'error');
      setDays([]);
    } finally {
      setBusy(false);
    }
  }, [artefactId, range]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (!fullscreen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setFullscreen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [fullscreen]);

  const rangePicker = (
    <div className="views-ranges" role="group" aria-label="Zoom: number of days">
      {RANGES.map((r) => (
        <button
          key={r}
          type="button"
          className={`btn btn-sm ${range === r ? 'btn-primary' : 'btn-ghost'}`}
          onClick={() => setRange(r)}
          aria-pressed={range === r}
          data-testid={`views-range-${r}`}
        >
          {r === 365 ? '1y' : `${r}d`}
        </button>
      ))}
    </div>
  );

  const first = days && days.length > 0 ? days[0].day : '';
  const last = days && days.length > 0 ? days[days.length - 1].day : '';

  return (
    <div className="views-panel" data-testid="views-panel">
      <div className="row between">
        <strong className="activity-title">
          <BarChart3 size={14} /> Views
          <span className="pill tabular" data-testid="views-total">{total}</span>
        </strong>
        <div className="row" style={{ gap: 4 }}>
          <button type="button" className="btn btn-ghost btn-sm" onClick={() => void load()} disabled={busy} title="Refresh">
            <RefreshCw size={12} />
          </button>
          <button
            type="button"
            className="btn btn-ghost btn-sm"
            onClick={() => setFullscreen(true)}
            title="Open the chart fullscreen"
            data-testid="views-fullscreen"
          >
            <Maximize2 size={12} />
          </button>
        </div>
      </div>
      {rangePicker}
      {days === null ? (
        <span className="activity-empty">Loading…</span>
      ) : (
        <>
          <Bars days={days} height={60} />
          <div className="views-axis tabular">
            <span>{first}</span>
            <span>{last}</span>
          </div>
        </>
      )}
      <p className="activity-hint">One view per opening of the artefact. No IP address, browser or visitor identifier is stored.</p>

      {fullscreen && days && (
        <div className="modal-backdrop" onClick={() => setFullscreen(false)}>
          <div
            className="modal col views-modal"
            role="dialog"
            aria-label="Views chart"
            onClick={(e) => e.stopPropagation()}
            data-testid="views-modal"
          >
            <div className="row between">
              <strong className="activity-title">
                <BarChart3 size={16} /> Views over {range} days
                <span className="pill tabular">{total}</span>
              </strong>
              <button type="button" className="btn btn-ghost btn-icon" onClick={() => setFullscreen(false)} title="Close">
                <X size={15} />
              </button>
            </div>
            {rangePicker}
            <Bars days={days} height={320} />
            <div className="views-axis tabular">
              <span>{first}</span>
              <span>{last}</span>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
