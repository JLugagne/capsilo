import React from 'react';
import type { SnippetSegment } from '../api';

/**
 * Renders a server search snippet. Segments are untrusted artefact text: they are only
 * ever React text children, matches wrapped in <mark>, never parsed as HTML.
 */
export function SearchSnippet({ segments }: { segments: SnippetSegment[] }) {
  if (!segments.length) return null;
  return (
    <p className="dash-snippet">
      {segments.map((seg, i) =>
        seg.match ? <mark key={i}>{String(seg.text)}</mark> : <React.Fragment key={i}>{String(seg.text)}</React.Fragment>,
      )}
    </p>
  );
}
