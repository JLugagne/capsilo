import type { Page } from '@playwright/test';

export const PORT = Number(process.env.PREVIEW_PORT || 4599);

export type Role = 'read' | 'contribute' | 'editor' | 'owner';

export interface OpenOptions {
  theme?: 'light' | 'dark' | 'auto';
  role?: Role;
  anon?: boolean;
  seed?: Record<string, Record<string, unknown>>;
  /** hold: __artefact.export() stays pending until window.__oaHoldExport() is called. */
  exportMode?: 'hold';
}

export function urlFor(name: string, opts: OpenOptions = {}): string {
  const q = new URLSearchParams({ theme: opts.theme || 'light', role: opts.role || 'owner' });
  if (opts.anon) q.set('anon', '1');
  if (opts.exportMode) q.set('export', opts.exportMode);
  return `http://${name}.localhost:${PORT}/?${q}`;
}

// Optional operator libraries (CAPSILO_RUNTIME__EXTRA_LIBS_DIR) that templates probe for and
// degrade without: their 404 is the expected "not installed" answer.
const OPTIONAL_LIBS = /\/cdn\/libs\/duckdb-wasm@/;

/**
 * Opens a template on its own origin with an empty store, optionally seeded with
 * documents ({ collection: { id: data } }), and returns the errors seen so far:
 * uncaught exceptions, console errors and failed HTTP responses.
 */
export async function openTemplate(page: Page, name: string, opts: OpenOptions = {}): Promise<string[]> {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('console', (m) => {
    if (m.type() === 'error' && !m.text().startsWith('Failed to load resource')) errors.push(m.text());
  });
  page.on('response', (r) => {
    if (r.status() >= 400 && !OPTIONAL_LIBS.test(r.url())) errors.push(`HTTP ${r.status()} ${r.url()}`);
  });
  await page.goto(urlFor(name, opts));
  await page.evaluate((seed) => {
    (window as unknown as { __oaResetDB: () => void }).__oaResetDB();
    if (!seed) return;
    const db: Record<string, Record<string, unknown>> = {};
    const now = new Date().toISOString();
    for (const [collection, docs] of Object.entries(seed)) {
      db[collection] = {};
      for (const [id, data] of Object.entries(docs)) {
        db[collection][id] = { id, collection, data, version: 1, created_at: now, updated_at: now, created_by: 'u-alice' };
      }
    }
    localStorage.setItem('__oa_stub_db', JSON.stringify(db));
  }, opts.seed || null);
  await page.reload({ waitUntil: 'networkidle' });
  return errors;
}

/** Makes the next matching artefactDB write reject with the given status and code. */
export async function failNextWrite(page: Page, collection: string, op: 'put' | 'delete', status: number, code: string): Promise<void> {
  await page.evaluate(([c, o, s, k]) => {
    (window as unknown as { __oaFailNext: (c: string, o: string, s: number, k: string) => void }).__oaFailNext(c, o, s, k);
  }, [collection, op, status, code] as [string, string, number, string]);
}

/** Simulates the host pushing a new user theme over the bridge. */
export async function setTheme(page: Page, theme: 'light' | 'dark'): Promise<void> {
  await page.evaluate((t) => (window as unknown as { __oaSetTheme: (t: string) => void }).__oaSetTheme(t), theme);
}

/** Horizontal overflow of the document in CSS pixels (0 when nothing sticks out). */
export async function horizontalOverflow(page: Page): Promise<number> {
  return page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
}

export async function bodyBackground(page: Page): Promise<string> {
  return page.evaluate(() => getComputedStyle(document.body).backgroundColor);
}

/** Formats the template passed to window.__artefact.export, in call order. */
export async function exportCalls(page: Page): Promise<string[]> {
  return page.evaluate(() => (window as unknown as { __oaExports: string[] }).__oaExports.slice());
}
