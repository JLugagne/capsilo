/**
 * Vanity slug helpers. The server is authoritative (it also rejects reserved names);
 * these only mirror its shape rules so the UI can explain problems before saving.
 */
export const MIN_SLUG_LENGTH = 3;
export const MAX_SLUG_LENGTH = 64;

const SLUG_RE = /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$/;
const UUID_LIKE_RE = /^[0-9a-f]{8}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{12}$/;
const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

/** Path segment of `/a/<segment>` that may be a slug (anything else is not looked up). */
export const SLUG_ROUTE_RE = /^\/a\/([A-Za-z0-9-]{3,64})\/?$/;

export function normalizeSlug(raw: string): string {
  return raw.trim().toLowerCase();
}

/** A human explanation of why raw cannot be a slug, or null when its shape is valid. */
export function slugProblem(raw: string): string | null {
  const s = normalizeSlug(raw);
  if (s.length < MIN_SLUG_LENGTH || s.length > MAX_SLUG_LENGTH) {
    return `Use ${MIN_SLUG_LENGTH} to ${MAX_SLUG_LENGTH} characters.`;
  }
  if (!SLUG_RE.test(s)) {
    return 'Use lowercase letters, digits and dashes, starting and ending with a letter or digit.';
  }
  if (UUID_LIKE_RE.test(s)) {
    return 'A slug cannot look like an artefact id.';
  }
  return null;
}

/** True for a canonical lowercase UUID, the only id shape the SPA ever navigates to. */
export function isArtefactId(id: unknown): id is string {
  return typeof id === 'string' && UUID_RE.test(id);
}

/** A slug suggestion derived from a title (ASCII letters and digits only). */
export function suggestSlug(title: string): string {
  const s = title
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, MAX_SLUG_LENGTH)
    .replace(/-+$/g, '');
  return slugProblem(s) === null ? s : '';
}
