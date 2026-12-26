/** Find-in-files across the studio's in-memory text files. Pure and synchronous. */

export interface FindFile {
  path: string;
  content?: string;
  is_binary?: boolean;
}

export interface FindMatch {
  path: string;
  /** 1-based line number. */
  line: number;
  /** The matched line, truncated for display. */
  text: string;
  /** Match offsets inside `text`. */
  start: number;
  end: number;
}

export const FIND_MAX_RESULTS = 500;
const LINE_DISPLAY_MAX = 200;

export function findInFiles(files: FindFile[], query: string, caseSensitive: boolean): { matches: FindMatch[]; truncated: boolean } {
  const matches: FindMatch[] = [];
  if (!query) return { matches, truncated: false };
  const needle = caseSensitive ? query : query.toLowerCase();
  for (const f of files) {
    if (f.is_binary || typeof f.content !== 'string') continue;
    const lines = f.content.split('\n');
    for (let i = 0; i < lines.length; i++) {
      const hay = caseSensitive ? lines[i] : lines[i].toLowerCase();
      let from = 0;
      for (;;) {
        const at = hay.indexOf(needle, from);
        if (at < 0) break;
        if (matches.length >= FIND_MAX_RESULTS) return { matches, truncated: true };
        const windowStart = Math.max(0, at - 40);
        const text = lines[i].slice(windowStart, windowStart + LINE_DISPLAY_MAX);
        const start = at - windowStart;
        matches.push({ path: f.path, line: i + 1, text, start, end: Math.min(text.length, start + needle.length) });
        from = at + Math.max(1, needle.length);
      }
    }
  }
  return { matches, truncated: false };
}
