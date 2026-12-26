import React from 'react';

type TileKind =
  | 'kanban'
  | 'chart'
  | 'slides'
  | 'notebook'
  | 'board'
  | 'mindmap'
  | 'poll'
  | 'sheet'
  | 'retro'
  | 'roadmap'
  | 'status'
  | 'quiz';

const TITLES: Record<TileKind, string> = {
  kanban: 'Kanban board',
  chart: 'Revenue dashboard',
  slides: 'Quarterly review',
  notebook: 'Notebook',
  board: 'Whiteboard',
  mindmap: 'Mind map',
  poll: 'Team poll',
  sheet: 'Spreadsheet',
  retro: 'Sprint retro',
  roadmap: 'Roadmap',
  status: 'Status page',
  quiz: 'Onboarding quiz',
};

const COLUMNS: TileKind[][] = [
  ['kanban', 'notebook', 'roadmap'],
  ['chart', 'board', 'status'],
  ['slides', 'poll', 'sheet'],
  ['mindmap', 'retro', 'quiz'],
];

function TileBody({ kind }: { kind: TileKind }) {
  switch (kind) {
    case 'kanban':
      return (
        <div className="ls-kanban">
          {[3, 2, 2].map((n, c) => (
            <div key={c} className="ls-kanban-col">
              {Array.from({ length: n }, (_, i) => (
                <span key={i} className={`ls-card ls-tone-${(c + i) % 3}`} />
              ))}
            </div>
          ))}
        </div>
      );
    case 'chart':
      return (
        <div className="ls-chart">
          <div className="ls-chart-head">
            <strong>€1.24M</strong>
            <span className="ls-pill ls-pill-up">+18%</span>
          </div>
          <div className="ls-bars">
            {[38, 56, 47, 70, 62, 92].map((h, i) => (
              <span key={i} style={{ height: `${h}%` }} />
            ))}
          </div>
        </div>
      );
    case 'slides':
      return (
        <div className="ls-slides">
          <div className="ls-slide-main">
            <span className="ls-line ls-line-strong" style={{ width: '62%' }} />
            <span className="ls-line" style={{ width: '44%' }} />
            <div className="ls-slide-dots">
              <i />
              <i />
              <i />
            </div>
          </div>
          <div className="ls-slide-strip">
            <span />
            <span />
            <span />
          </div>
        </div>
      );
    case 'notebook':
      return (
        <div className="ls-notebook">
          <code>
            <b>rate</b> = 0.07
          </code>
          <svg viewBox="0 0 100 40" preserveAspectRatio="none">
            <polyline points="0,38 15,35 30,31 45,26 60,20 75,13 90,6 100,2" />
          </svg>
        </div>
      );
    case 'board':
      return (
        <div className="ls-board">
          <span className="ls-note ls-tone-0" style={{ left: '8%', top: '12%', transform: 'rotate(-4deg)' }} />
          <span className="ls-note ls-tone-1" style={{ left: '52%', top: '8%', transform: 'rotate(3deg)' }} />
          <span className="ls-note ls-tone-2" style={{ left: '30%', top: '50%', transform: 'rotate(-1deg)' }} />
          <span className="ls-cursor" style={{ left: '70%', top: '60%' }} />
        </div>
      );
    case 'mindmap':
      return (
        <svg className="ls-mindmap" viewBox="0 0 120 70">
          <line x1="60" y1="35" x2="20" y2="14" />
          <line x1="60" y1="35" x2="22" y2="56" />
          <line x1="60" y1="35" x2="100" y2="14" />
          <line x1="60" y1="35" x2="98" y2="56" />
          <circle className="ls-node-root" cx="60" cy="35" r="9" />
          <circle cx="20" cy="14" r="5" />
          <circle cx="22" cy="56" r="5" />
          <circle cx="100" cy="14" r="5" />
          <circle cx="98" cy="56" r="5" />
        </svg>
      );
    case 'poll':
      return (
        <div className="ls-poll">
          {[72, 48, 21].map((w, i) => (
            <div key={i} className="ls-poll-row">
              <span className={`ls-poll-bar ls-tone-${i}`} style={{ width: `${w}%` }} />
              <em>{w}%</em>
            </div>
          ))}
        </div>
      );
    case 'sheet':
      return (
        <div className="ls-sheet">
          {Array.from({ length: 15 }, (_, i) => (
            <span key={i} className={i === 7 ? 'ls-cell-active' : i < 3 ? 'ls-cell-head' : undefined} />
          ))}
        </div>
      );
    case 'retro':
      return (
        <div className="ls-retro">
          {[0, 1, 2].map((c) => (
            <div key={c} className={`ls-retro-col ls-tone-${c}`}>
              <span />
              <span />
            </div>
          ))}
        </div>
      );
    case 'roadmap':
      return (
        <div className="ls-roadmap">
          {[
            [0, 45],
            [25, 40],
            [50, 35],
            [35, 55],
          ].map(([l, w], i) => (
            <span key={i} className={`ls-tone-${i % 3}`} style={{ marginLeft: `${l}%`, width: `${w}%` }} />
          ))}
        </div>
      );
    case 'status':
      return (
        <div className="ls-status">
          {['API', 'Renderer', 'Database'].map((s) => (
            <div key={s} className="ls-status-row">
              <i />
              <span>{s}</span>
            </div>
          ))}
        </div>
      );
    case 'quiz':
      return (
        <div className="ls-quiz">
          <span className="ls-line ls-line-strong" style={{ width: '70%' }} />
          <span className="ls-choice" />
          <span className="ls-choice ls-choice-ok" />
          <span className="ls-choice" />
        </div>
      );
  }
}

function Tile({ kind }: { kind: TileKind }) {
  return (
    <div className={`ls-tile ls-tile-${kind}`}>
      <div className="ls-tile-body">
        <TileBody kind={kind} />
      </div>
      <div className="ls-tile-title">{TITLES[kind]}</div>
    </div>
  );
}

/** Decorative wall of template thumbnails shown beside the sign-in form; hidden from assistive technology. */
export function LoginShowcase() {
  return (
    <aside className="login-aside" aria-hidden="true">
      <div className="ls-halo ls-halo-a" />
      <div className="ls-halo ls-halo-b" />
      <div className="ls-halo ls-halo-c" />
      <div className="ls-wall">
        {COLUMNS.map((col, c) => (
          <div key={c} className={`ls-col ls-col-${c}`}>
            <div className="ls-track">
              {[...col, ...col].map((kind, i) => (
                <Tile key={i} kind={kind} />
              ))}
            </div>
          </div>
        ))}
      </div>
    </aside>
  );
}
