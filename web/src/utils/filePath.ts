/**
 * Client-side mirror of the server's NormalizeFilePath rules, used by the studio rename
 * and move dialog. The server stays authoritative and re-validates on publish.
 */

const MAX_PATH_LENGTH = 255;

/** Returns the normalized path, or an English error message when the path is invalid. */
export function validateFilePath(raw: string, existing: string[], current: string): { path: string } | { error: string } {
  const p = raw.trim();
  if (!p) return { error: 'The path cannot be empty.' };
  if (p.length > MAX_PATH_LENGTH) return { error: 'The path is too long (255 characters max).' };
  if (/[\\\u0000]/.test(p)) return { error: 'The path cannot contain backslashes.' };
  if (p.startsWith('/')) return { error: 'Use a relative path (no leading slash).' };
  for (const seg of p.split('/')) {
    if (seg === '' || seg === '.' || seg === '..') return { error: 'The path cannot contain empty, "." or ".." segments.' };
  }
  if (p.startsWith('_')) return { error: 'Paths starting with "_" are reserved.' };
  if (p !== current && existing.includes(p)) return { error: 'A file with this path already exists.' };
  return { path: p };
}
