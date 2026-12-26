import React, { forwardRef, useEffect, useImperativeHandle, useRef, useState } from 'react';
import { api, Mention } from '../api';

/** Picked mentions travel as user ids; the server drops users without access. */
export function mentionIds(body: string, picked: Mention[]): string[] {
  const ids = new Set<string>();
  for (const m of picked) {
    if (body.includes(`@${m.display_name}`)) ids.add(m.user_id);
  }
  return [...ids];
}

interface MentionInputProps {
  artefactId: string;
  value: string;
  onChange: (value: string) => void;
  picked: Mention[];
  onPick: (m: Mention) => void;
  multiline?: boolean;
  className?: string;
  placeholder?: string;
  autoFocus?: boolean;
  required?: boolean;
}

type Field = HTMLTextAreaElement | HTMLInputElement;

function activeQuery(text: string, caret: number): { start: number; query: string } | null {
  const before = text.slice(0, caret);
  const at = before.lastIndexOf('@');
  if (at < 0) return null;
  if (at > 0 && !/\s/.test(before[at - 1])) return null;
  const query = before.slice(at + 1);
  if (query.length > 40 || /[\n@]/.test(query) || /\s{2}/.test(query)) return null;
  return { start: at, query };
}

export const MentionInput = forwardRef<Field | null, MentionInputProps>(function MentionInput(
  { artefactId, value, onChange, picked, onPick, multiline, className, placeholder, autoFocus, required },
  ref,
) {
  const fieldRef = useRef<Field | null>(null);
  useImperativeHandle(ref, () => fieldRef.current as Field, []);
  const [query, setQuery] = useState<{ start: number; query: string } | null>(null);
  const [candidates, setCandidates] = useState<Mention[]>([]);
  const [highlight, setHighlight] = useState(0);

  useEffect(() => {
    if (!query) {
      setCandidates([]);
      return;
    }
    let cancelled = false;
    const timer = window.setTimeout(() => {
      api
        .mentionCandidates(artefactId, query.query.trim())
        .then((list) => {
          if (!cancelled) {
            setCandidates(list);
            setHighlight(0);
          }
        })
        .catch(() => !cancelled && setCandidates([]));
    }, 150);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [artefactId, query?.start, query?.query]);

  const refresh = (text: string, caret: number | null) => setQuery(caret == null ? null : activeQuery(text, caret));

  const choose = (m: Mention) => {
    if (!query) return;
    const caret = fieldRef.current?.selectionStart ?? value.length;
    const insert = `@${m.display_name} `;
    const next = value.slice(0, query.start) + insert + value.slice(caret);
    onChange(next);
    if (!picked.some((p) => p.user_id === m.user_id)) onPick(m);
    setQuery(null);
    const pos = query.start + insert.length;
    window.requestAnimationFrame(() => {
      fieldRef.current?.focus();
      fieldRef.current?.setSelectionRange(pos, pos);
    });
  };

  const onKeyDown = (e: React.KeyboardEvent<Field>) => {
    if (!query || candidates.length === 0) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      const delta = e.key === 'ArrowDown' ? 1 : -1;
      setHighlight((h) => (h + delta + candidates.length) % candidates.length);
    } else if (e.key === 'Enter' || e.key === 'Tab') {
      e.preventDefault();
      choose(candidates[highlight]);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      setQuery(null);
    }
  };

  const common = {
    className,
    placeholder,
    autoFocus,
    required,
    value,
    onKeyDown,
    onChange: (e: React.ChangeEvent<Field>) => {
      onChange(e.target.value);
      refresh(e.target.value, e.target.selectionStart);
    },
    onClick: (e: React.MouseEvent<Field>) => refresh(value, e.currentTarget.selectionStart),
    onBlur: () => window.setTimeout(() => setQuery(null), 150),
    'aria-autocomplete': 'list' as const,
  };

  return (
    <div className="mention-wrap">
      {multiline ? (
        <textarea ref={(el) => { fieldRef.current = el; }} {...common} />
      ) : (
        <input ref={(el) => { fieldRef.current = el; }} {...common} />
      )}
      {query && candidates.length > 0 && (
        <ul className="mention-list" role="listbox" data-testid="mention-list">
          {candidates.map((m, i) => (
            <li
              key={m.user_id}
              role="option"
              aria-selected={i === highlight}
              className={i === highlight ? 'active' : ''}
              onMouseDown={(e) => {
                e.preventDefault();
                choose(m);
              }}
            >
              @{m.display_name}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
});
