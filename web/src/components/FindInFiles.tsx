import React, { useMemo, useState } from 'react';
import { X } from 'lucide-react';
import { FIND_MAX_RESULTS, findInFiles, FindFile } from '../utils/findInFiles';

/** Find-in-files panel of the studio. Every result is rendered as React text. */
export function FindInFiles({
  files,
  onOpen,
  onClose,
}: {
  files: FindFile[];
  onOpen: (path: string, line: number) => void;
  onClose: () => void;
}) {
  const [query, setQuery] = useState('');
  const [caseSensitive, setCaseSensitive] = useState(false);
  const { matches, truncated } = useMemo(() => findInFiles(files, query, caseSensitive), [files, query, caseSensitive]);

  return (
    <div className="studio-find" role="search" aria-label="Find in files" data-testid="find-in-files">
      <div className="studio-find-bar">
        <input
          className="studio-code-input mono"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Escape') onClose();
          }}
          placeholder="Find in files"
          aria-label="Find in files"
          data-testid="find-input"
          autoFocus
        />
        <label className="studio-find-case">
          <input type="checkbox" checked={caseSensitive} onChange={(e) => setCaseSensitive(e.target.checked)} /> Aa
        </label>
        <button type="button" className="studio-code-btn" title="Close search" aria-label="Close search" onClick={onClose}>
          <X size={14} />
        </button>
      </div>
      {query && (
        <div className="studio-find-count tabular" data-testid="find-count">
          {matches.length === 0 ? 'No results' : `${matches.length}${truncated ? '+' : ''} result${matches.length === 1 ? '' : 's'}`}
          {truncated ? ` (first ${FIND_MAX_RESULTS} shown)` : ''}
        </div>
      )}
      {matches.length > 0 && (
        <ul className="studio-find-list" data-testid="find-results">
          {matches.map((m, i) => (
            <li key={`${m.path}:${m.line}:${m.start}:${i}`}>
              <button type="button" className="studio-find-hit" onClick={() => onOpen(m.path, m.line)}>
                <span className="studio-find-loc mono">
                  {m.path}:{m.line}
                </span>
                <span className="studio-find-text mono">
                  {m.text.slice(0, m.start)}
                  <mark>{m.text.slice(m.start, m.end)}</mark>
                  {m.text.slice(m.end)}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
