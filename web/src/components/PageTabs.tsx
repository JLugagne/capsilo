import React, { useRef } from 'react';
import { Plus } from 'lucide-react';
import '../styles/pages.css';
import { Page } from '../api';

/**
 * Tab bar of a multi-page artefact (WAI-ARIA tabs: arrow keys, Home and End move the
 * focus and select). Titles are untrusted text, rendered as React text only.
 */
export function PageTabs({
  pages,
  current,
  onSelect,
  onAdd,
  label = 'Pages',
}: {
  pages: Page[];
  current: string;
  onSelect: (slug: string) => void;
  /** Shown to editors: opens the "add page" flow. */
  onAdd?: () => void;
  label?: string;
}) {
  const refs = useRef<(HTMLButtonElement | null)[]>([]);

  const move = (from: number, to: number) => {
    const n = pages.length;
    if (n === 0) return;
    const i = ((to % n) + n) % n;
    if (i === from) return;
    refs.current[i]?.focus();
    onSelect(pages[i].slug);
  };

  return (
    <div className="page-tabs" data-testid="page-tabs">
      <div className="page-tabs-list" role="tablist" aria-label={label}>
        {pages.map((p, i) => {
          const selected = p.slug === current;
          return (
            <button
              key={p.slug}
              ref={(el) => {
                refs.current[i] = el;
              }}
              type="button"
              role="tab"
              aria-selected={selected}
              tabIndex={selected ? 0 : -1}
              className={`page-tab ${selected ? 'active' : ''}`}
              title={p.title}
              data-testid="page-tab"
              data-slug={p.slug}
              onClick={() => onSelect(p.slug)}
              onKeyDown={(e) => {
                if (e.key === 'ArrowRight') {
                  e.preventDefault();
                  move(i, i + 1);
                } else if (e.key === 'ArrowLeft') {
                  e.preventDefault();
                  move(i, i - 1);
                } else if (e.key === 'Home') {
                  e.preventDefault();
                  move(i, 0);
                } else if (e.key === 'End') {
                  e.preventDefault();
                  move(i, pages.length - 1);
                }
              }}
            >
              <span className="page-tab-label">{p.title || p.slug}</span>
            </button>
          );
        })}
      </div>
      {onAdd && (
        <button type="button" className="page-tab-add" onClick={onAdd} title="Add a page" aria-label="Add a page" data-testid="page-add">
          <Plus size={13} /> Page
        </button>
      )}
    </div>
  );
}
