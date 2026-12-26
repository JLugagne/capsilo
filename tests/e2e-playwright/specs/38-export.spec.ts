import { test, expect, type BrowserContext, type Download, type Page, type TestInfo } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { ALICE, APP_URL, BOB, CleanupTracker, EVE, createArtefactAPI, loginContext, type DevUser } from '../helpers/api';

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';

function browserUser(testInfo: TestInfo): DevUser {
  if (testInfo.project.name === 'firefox') return BOB;
  if (testInfo.project.name === 'webkit') return EVE;
  return ALICE;
}

test.describe('38 — PDF/PPTX export', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  async function createFromTemplate(page: Page, context: BrowserContext, template: string, title: string) {
    const catalogue = await context.request.get(`${APP_URL}/api/v1/templates`);
    expect(catalogue.status()).toBe(200);
    const entry = ((await catalogue.json()) as { key: string; db_enabled: boolean }[]).find((t) => t.key === template);
    expect(entry, `template ${template} is in the catalogue`).toBeTruthy();
    const res = await context.request.post(`${APP_URL}/api/v1/artefacts`, { data: { template, title, db_enabled: entry!.db_enabled } });
    expect(res.status(), await res.text()).toBe(201);
    const body = await res.json();
    tracker.trackArtefact(body.artefact.id);
    await page.goto(`${APP_URL}/a/${body.artefact.id}`, { waitUntil: 'networkidle' });
    return { id: body.artefact.id as string, frame: page.frameLocator(FRAME) };
  }

  async function downloadHead(download: Download): Promise<{ head: string; bytes: Buffer }> {
    const path = await download.path();
    expect(path, 'the download is saved').toBeTruthy();
    const bytes = await readFile(path!);
    return { head: bytes.subarray(0, 5).toString('latin1'), bytes };
  }

  async function exportFromToolbar(page: Page, format: 'pdf' | 'pptx'): Promise<Download> {
    const button = page.getByTestId('viewer-export-button');
    await expect(button).toBeEnabled({ timeout: 20_000 });
    await button.click();
    const downloadPromise = page.waitForEvent('download', { timeout: 60_000 });
    await page.getByTestId(format === 'pdf' ? 'viewer-export-pdf' : 'viewer-export-pptx').click();
    const download = await downloadPromise;
    await expect(button).toBeEnabled({ timeout: 20_000 });
    return download;
  }

  async function eventActions(context: BrowserContext, id: string): Promise<{ action: string; details?: Record<string, string> }[]> {
    const res = await context.request.get(`${APP_URL}/api/v1/artefacts/${id}/events`);
    expect(res.status()).toBe(200);
    return ((await res.json()) as { items: { action: string; details?: Record<string, string> }[] }).items;
  }

  test('the document template Print / PDF button downloads a PDF from the sandboxed frame', async ({ page, context }, testInfo) => {
    const ignoredPrint: string[] = [];
    page.on('console', (msg) => {
      if (/Ignored call to 'print\(\)'/.test(msg.text())) ignoredPrint.push(msg.text());
    });
    await loginContext(context, browserUser(testInfo));
    const { frame } = await createFromTemplate(page, context, 'document', 'PW export document');
    const button = frame.locator('#print');
    await expect(button).toBeVisible({ timeout: 20_000 });

    const downloadPromise = page.waitForEvent('download', { timeout: 30_000 });
    await button.click();
    const download = await downloadPromise.catch(async (err: Error) => {
      if (ignoredPrint.length) {
        await testInfo.attach('ignored-print-console', { body: ignoredPrint.join('\n'), contentType: 'text/plain' });
      }
      throw err;
    });

    const path = await download.path();
    expect(path, 'the download is saved').toBeTruthy();
    const { readFile } = await import('node:fs/promises');
    const head = (await readFile(path!)).subarray(0, 5).toString('latin1');
    expect(head).toBe('%PDF-');
    expect(download.suggestedFilename()).toMatch(/\.pdf$/i);
    expect(ignoredPrint).toEqual([]);
  });

  test('the viewer Export menu downloads the current page as an A4 PDF and records it', async ({ page, context }, testInfo) => {
    await loginContext(context, browserUser(testInfo));
    const sections = Array.from({ length: 30 }, (_, i) => `<section><h2>Section ${i + 1}</h2><p>${'Lorem ipsum dolor sit amet. '.repeat(30)}</p></section>`).join('');
    const art = await createArtefactAPI(context, tracker, {
      title: 'PW export page',
      files: [{ path: 'index.html', mime_type: 'text/html', content: `<!doctype html><html><body><h1 id="t">Long page</h1>${sections}</body></html>` }],
    });
    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    await expect(page.frameLocator(FRAME).locator('#t')).toHaveText('Long page', { timeout: 20_000 });

    await page.getByTestId('viewer-export-button').click();
    await expect(page.getByTestId('viewer-export-pdf')).toBeVisible();
    await expect(page.getByTestId('viewer-export-pptx'), 'no PowerPoint for a page that is not a deck').toHaveCount(0);
    await page.keyboard.press('Escape');

    const download = await exportFromToolbar(page, 'pdf');
    const { head } = await downloadHead(download);
    expect(head).toBe('%PDF-');
    expect(download.suggestedFilename()).toBe('PW export page.pdf');

    const events = await eventActions(context, art.id);
    const recorded = events.find((e) => e.action === 'export.pdf');
    expect(recorded, 'the export is in the event log').toBeTruthy();
    expect(recorded!.details).toMatchObject({ page: 'main', mode: 'browser' });
  });

  test('an HTML deck exports one PDF page per slide and a PowerPoint deck', async ({ page, context }, testInfo) => {
    await loginContext(context, browserUser(testInfo));
    const { frame } = await createFromTemplate(page, context, 'presentation', 'PW export deck');
    await expect(frame.locator('section.slide').first()).toBeAttached({ timeout: 20_000 });

    const pdf = await exportFromToolbar(page, 'pdf');
    const { head: pdfHead, bytes: pdfBytes } = await downloadHead(pdf);
    expect(pdfHead).toBe('%PDF-');
    const pageCount = (pdfBytes.toString('latin1').match(/\/Type\s*\/Page[^s]/g) || []).length;
    expect(pageCount, 'one PDF page per slide').toBe(await frame.locator('section.slide').count());

    const pptx = await exportFromToolbar(page, 'pptx');
    const { head } = await downloadHead(pptx);
    expect(head.slice(0, 2)).toBe('PK');
    expect(pptx.suggestedFilename()).toBe('PW export deck.pptx');
  });

  test('a slides.json presentation downloads as an editable PowerPoint built by the server', async ({ page, context }, testInfo) => {
    await loginContext(context, browserUser(testInfo));
    const art = await createArtefactAPI(context, tracker, {
      kind: 'presentation',
      title: 'PW slides deck',
      files: [{
        path: 'slides.json',
        content: JSON.stringify({ theme: 'midnight', slides: [
          { layout: 'title', title: 'Editable deck', subtitle: 'from slides.json' },
          { layout: 'content', title: 'Agenda', bodyHtml: '<ul><li>One</li><li>Two</li></ul>', notes: 'Speaker notes' },
        ] }),
      }],
    });
    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    const download = await exportFromToolbar(page, 'pptx');
    const { head, bytes } = await downloadHead(download);
    expect(head.slice(0, 2)).toBe('PK');
    expect(download.suggestedFilename()).toBe('PW slides deck.pptx');
    const names = bytes.toString('latin1');
    expect(names, 'two native slides').toContain('ppt/slides/slide2.xml');
    expect(names).not.toContain('ppt/slides/slide3.xml');
    expect(names, 'speaker notes are kept').toContain('ppt/notesSlides/notesSlide2.xml');
    expect(names, 'slides are not pictures').not.toContain('ppt/media/');

    const events = await eventActions(context, art.id);
    expect(events.find((e) => e.action === 'export.pptx')?.details).toMatchObject({ mode: 'editable' });
  });

  test('anonymous public-link visitors get no Export menu and the SDK refuses', async ({ page, context, browser }, testInfo) => {
    await loginContext(context, browserUser(testInfo));
    const { id } = await createFromTemplate(page, context, 'document', 'PW export public');
    const pub = await context.request.put(`${APP_URL}/api/v1/artefacts/${id}/public-access`, { data: { public_access: 'read', org_access: 'none' } });
    expect(pub.status(), await pub.text()).toBe(200);

    const anonCtx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      const anon = await anonCtx.newPage();
      const downloads: Download[] = [];
      anon.on('download', (d) => downloads.push(d));
      await anon.goto(`${APP_URL}/a/${id}`, { waitUntil: 'networkidle' });
      const button = anon.frameLocator(FRAME).locator('#print');
      await expect(button).toBeVisible({ timeout: 20_000 });
      await expect(anon.getByTestId('viewer-export-button')).toHaveCount(0);

      await button.click();
      await expect(button).toHaveText('Sign in to export', { timeout: 10_000 });
      const refused = await anon.frameLocator(FRAME).locator('body').evaluate(async () => {
        const sdk = (window as unknown as { __artefact: { export: (f: string) => Promise<unknown> } }).__artefact;
        return sdk.export('pdf').then(() => 'resolved', (e: { code?: string }) => e.code || 'rejected');
      });
      expect(refused).toBe('SIGN_IN_REQUIRED');
      const invalid = await anon.frameLocator(FRAME).locator('body').evaluate(async () => {
        const sdk = (window as unknown as { __artefact: { export: (f: string) => Promise<unknown> } }).__artefact;
        return sdk.export('docx').then(() => 'resolved', (e: { code?: string }) => e.code || 'rejected');
      });
      expect(invalid).toBe('INVALID_ARGUMENT');
      expect(downloads).toEqual([]);
    } finally {
      await anonCtx.close();
    }

    const events = await eventActions(context, id);
    expect(events.filter((e) => e.action.startsWith('export.')), 'refused exports are not recorded').toEqual([]);
  });
});
