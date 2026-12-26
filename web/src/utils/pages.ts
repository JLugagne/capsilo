import { CommentItem, Page } from '../api';

/** Shape of a page slug, as enforced by the server. */
export const PAGE_SLUG_RE = /^[a-z0-9](?:[a-z0-9]|-[a-z0-9]){0,31}$/;
/** Directory of a non-root page; the root page has an empty dir. */
export const PAGE_DIR_RE = /^pages\/[a-z0-9](?:[a-z0-9]|-[a-z0-9]){0,31}$/;

export function isPageSlug(v: unknown): v is string {
  return typeof v === 'string' && PAGE_SLUG_RE.test(v);
}

/**
 * The page directory to put in a render URL: "" for the root page, pages/<slug> when it
 * has the exact expected shape, null for anything else (never interpolate it).
 */
export function safePageDir(dir: unknown): string | null {
  if (dir === '') return '';
  return typeof dir === 'string' && PAGE_DIR_RE.test(dir) ? dir : null;
}

/** Pages with a valid slug and dir only: the server is trusted, but URLs are built from them. */
export function usablePages(pages: Page[] | undefined | null): Page[] {
  if (!Array.isArray(pages)) return [];
  return pages.filter((p) => p && isPageSlug(p.slug) && safePageDir(p.dir) !== null);
}

/**
 * The page served at the bundle root and named by comments without a page: the root
 * page, or the first page when there is none.
 */
export function defaultPage(pages: Page[]): Page | undefined {
  return pages.find((p) => p.dir === '') ?? pages[0];
}

/** Page slug a thread belongs to; replies go through their root (they share its page). */
export function commentPageSlug(c: CommentItem, pages: Page[]): string {
  if (c.page && isPageSlug(c.page)) return c.page;
  return defaultPage(pages)?.slug ?? '';
}

/** Comments (roots and replies) of the page slug. */
export function commentsOfPage(comments: CommentItem[], pages: Page[], slug: string): CommentItem[] {
  if (pages.length <= 1) return comments;
  const rootPage = new Map<string, string>();
  for (const c of comments) if (!c.parent_id) rootPage.set(c.id, commentPageSlug(c, pages));
  return comments.filter((c) => (c.parent_id ? rootPage.get(c.parent_id) ?? commentPageSlug(c, pages) : rootPage.get(c.id)) === slug);
}

/** Page owning a bundle path: the page whose directory contains it, else the root page. */
export function pageOfPath(path: string, pages: Page[]): Page | undefined {
  return pages.find((p) => p.dir !== '' && path.startsWith(`${p.dir}/`)) ?? pages.find((p) => p.dir === '');
}

/**
 * Pages reported by the renderer (`pages` of /_r/<id>/_auth/exchange and /_auth/me).
 * Invalid entries are dropped: the slug must match the slug shape and dir be "" or
 * exactly pages/<slug>. Titles are kept as plain text only.
 */
export function parseSessionPages(raw: unknown): Page[] {
  if (!Array.isArray(raw)) return [];
  const out: Page[] = [];
  for (const item of raw.slice(0, 50)) {
    if (!item || typeof item !== 'object') continue;
    const { slug, title, dir } = item as Record<string, unknown>;
    if (!isPageSlug(slug) || out.some((p) => p.slug === slug)) continue;
    if (dir !== '' && !(typeof dir === 'string' && PAGE_DIR_RE.test(dir) && dir === `pages/${slug}`)) continue;
    if (dir === '' && out.some((p) => p.dir === '')) continue;
    out.push({
      slug,
      title: typeof title === 'string' && title.trim() ? title.slice(0, 120) : slug,
      dir: dir as string,
      kind: 'code',
      entry_file: '',
    });
  }
  return out;
}
