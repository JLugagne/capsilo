import React, { useEffect, useMemo, useRef } from 'react';
import CodeMirror from '@uiw/react-codemirror';
import { html } from '@codemirror/lang-html';
import { css } from '@codemirror/lang-css';
import { javascript } from '@codemirror/lang-javascript';
import { json } from '@codemirror/lang-json';
import { markdown } from '@codemirror/lang-markdown';
import { oneDark } from '@codemirror/theme-one-dark';
import { EditorView, keymap } from '@codemirror/view';
import { Extension } from '@codemirror/state';

const obsidianTheme = EditorView.theme({
  '&': {
    height: '100%',
    backgroundColor: 'var(--code-bg)',
    color: 'var(--code-fg)',
    fontSize: '13px',
    fontFamily: "var(--font-mono)",
  },
  '.cm-scroller': {
    overflow: 'auto',
    fontFamily: "var(--font-mono)",
    lineHeight: '1.6',
  },
  '.cm-gutters': {
    backgroundColor: 'var(--code-bg)',
    borderRight: '1px solid var(--code-border)',
    color: 'var(--code-muted)',
  },
  '.cm-activeLine': {
    backgroundColor: 'color-mix(in srgb, var(--code-fg) 6%, transparent)',
  },
  '.cm-activeLineGutter': {
    backgroundColor: 'color-mix(in srgb, var(--code-fg) 10%, transparent)',
    color: 'var(--code-fg)',
  },
  '&.cm-focused': {
    outline: 'none',
  },
});

function languageForFile(filePath: string): Extension[] {
  const lower = filePath.toLowerCase();
  if (lower.endsWith('.html') || lower.endsWith('.htm') || lower.endsWith('.svg') || lower.endsWith('.xml')) {
    return [html({ autoCloseTags: true, matchClosingTags: true })];
  }
  if (lower.endsWith('.css')) {
    return [css()];
  }
  if (lower.endsWith('.js') || lower.endsWith('.mjs') || lower.endsWith('.jsx')) {
    return [javascript({ jsx: lower.endsWith('.jsx') })];
  }
  if (lower.endsWith('.ts') || lower.endsWith('.tsx')) {
    return [javascript({ typescript: true, jsx: lower.endsWith('.tsx') })];
  }
  if (lower.endsWith('.json') || lower.endsWith('.webmanifest') || lower.endsWith('.map')) {
    return [json()];
  }
  if (lower.endsWith('.md')) {
    return [markdown()];
  }
  return [];
}

export function CodeEditor({
  filePath,
  value,
  readOnly = false,
  height = '100%',
  onChange,
  onSave,
  jumpTo,
}: {
  filePath: string;
  value: string;
  readOnly?: boolean;
  height?: string;
  onChange?: (val: string) => void;
  onSave?: () => void;
  /** Moves the cursor to a 1-based line; a new `tick` re-triggers the jump. */
  jumpTo?: { line: number; tick: number } | null;
}) {
  const viewRef = useRef<EditorView | null>(null);
  const extensions = useMemo(() => {
    const exts: Extension[] = [
      obsidianTheme,
      EditorView.lineWrapping,
      ...languageForFile(filePath),
    ];
    if (onSave) {
      exts.push(
        keymap.of([
          {
            key: 'Mod-s',
            run: () => {
              onSave();
              return true;
            },
          },
        ]),
      );
    }
    return exts;
  }, [filePath, onSave]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view || !jumpTo) return;
    const line = view.state.doc.line(Math.min(Math.max(1, jumpTo.line), view.state.doc.lines));
    view.dispatch({ selection: { anchor: line.from }, effects: EditorView.scrollIntoView(line.from, { y: 'center' }) });
    view.focus();
  }, [jumpTo?.tick, filePath]);

  return (
    <div className="cm-host" style={{ height }}>
      <CodeMirror
        value={value}
        height="100%"
        theme={oneDark}
        readOnly={readOnly}
        editable={!readOnly}
        extensions={extensions}
        onChange={(v) => onChange?.(v)}
        onCreateEditor={(view) => {
          viewRef.current = view;
        }}
        basicSetup={{
          lineNumbers: true,
          highlightActiveLineGutter: true,
          highlightActiveLine: true,
          foldGutter: true,
          bracketMatching: true,
          closeBrackets: true,
          autocompletion: true,
          indentOnInput: true,
          searchKeymap: true,
          tabSize: 2,
        }}
      />
    </div>
  );
}
